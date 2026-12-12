package service

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
)

func int64SliceToStringSlice(ids []int64) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		result = append(result, strconv.FormatInt(id, 10))
	}
	return result
}

func generatePurchaseAssetNo(db *gorm.DB, category string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(category))
	if code == "" || len(code) > 3 {
		code = "OT"
	}
	year := time.Now().Format("2006")
	key := fmt.Sprintf("asset_no_seq_%s_%s", year, code)
	var setting model.AppSetting
	var sequence int64
	if err := db.Where("key = ?", key).First(&setting).Error; err == nil {
		sequence, _ = strconv.ParseInt(setting.Value, 10, 64)
	}
	sequence++
	if setting.Key == "" {
		setting.Key = key
	}
	setting.Value = strconv.FormatInt(sequence, 10)
	if err := db.Save(&setting).Error; err != nil {
		return "", fmt.Errorf("save asset number sequence: %w", err)
	}
	return fmt.Sprintf("ZC-%s-%s-%08d", year, code, sequence), nil
}

func validatePurchaseReceiveAssetNos(db *gorm.DB, formData model.FormData, currentWorkflowID string) error {
	if formData == nil {
		return nil
	}
	rawDetails, ok := formData["asset_receive_details"]
	if !ok {
		return nil
	}
	details, ok := rawDetails.([]interface{})
	if !ok {
		return fmt.Errorf("资产接收明细格式错误")
	}
	if len(details) == 0 {
		return fmt.Errorf("资产接收明细不能为空")
	}

	assetNoSet := make(map[string]int)
	snSet := make(map[string]int)
	assetNoUpperSet := make(map[string]string)
	snUpperSet := make(map[string]string)
	for idx, raw := range details {
		detail, ok := raw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("第%d条资产明细格式错误", idx+1)
		}
		assetNo := strings.TrimSpace(fmt.Sprintf("%v", detail["asset_no"]))
		sn := strings.TrimSpace(fmt.Sprintf("%v", detail["sn"]))
		category := strings.TrimSpace(fmt.Sprintf("%v", detail["category"]))
		if assetNo == "" {
			return fmt.Errorf("第%d条资产缺少资产编码", idx+1)
		}
		if sn == "" {
			return fmt.Errorf("第%d条资产缺少SN", idx+1)
		}
		if category == "" {
			return fmt.Errorf("第%d条资产缺少资产类别", idx+1)
		}
		assetNoKey := strings.ToUpper(assetNo)
		if first, exists := assetNoSet[assetNoKey]; exists {
			return fmt.Errorf("第%d条与第%d条资产编码重复: %s", first, idx+1, assetNo)
		}
		assetNoSet[assetNoKey] = idx + 1
		if _, exists := assetNoUpperSet[assetNoKey]; !exists {
			assetNoUpperSet[assetNoKey] = assetNo
		}

		snKey := strings.ToUpper(sn)
		if first, exists := snSet[snKey]; exists {
			return fmt.Errorf("第%d条与第%d条SN重复: %s", first, idx+1, sn)
		}
		snSet[snKey] = idx + 1
		if _, exists := snUpperSet[snKey]; !exists {
			snUpperSet[snKey] = sn
		}
	}

	assetNoUpperKeys := make([]string, 0, len(assetNoUpperSet))
	for key := range assetNoUpperSet {
		assetNoUpperKeys = append(assetNoUpperKeys, key)
	}
	snUpperKeys := make([]string, 0, len(snUpperSet))
	for key := range snUpperSet {
		snUpperKeys = append(snUpperKeys, key)
	}

	var exists []string
	if err := db.Unscoped().Model(&model.ITAsset{}).
		Where("inbound_withdrawn = false OR deleted_at IS NULL").
		Where("UPPER(asset_no) IN ?", assetNoUpperKeys).
		Order("asset_no ASC").
		Limit(1).
		Pluck("asset_no", &exists).Error; err != nil {
		return fmt.Errorf("检查资产编码失败: %w", err)
	}
	if len(exists) > 0 {
		return fmt.Errorf("资产编码已存在: %s", strings.TrimSpace(exists[0]))
	}

	exists = nil
	if err := db.Unscoped().Model(&model.ITAsset{}).
		Where("inbound_withdrawn = false OR deleted_at IS NULL").
		Where("sn <> ''").
		Where("UPPER(sn) IN ?", snUpperKeys).
		Order("sn ASC").
		Limit(1).
		Pluck("sn", &exists).Error; err != nil {
		return fmt.Errorf("检查SN失败: %w", err)
	}
	if len(exists) > 0 {
		return fmt.Errorf("SN已存在: %s", strings.TrimSpace(exists[0]))
	}

	query := db.Model(&model.WorkflowInstance{}).
		Select("id", "form_data").
		Where("business_type = ? AND status = ?", model.BusinessTypePurchaseEntry, model.WorkflowStatusPending)
	if workflowID := strings.TrimSpace(currentWorkflowID); workflowID != "" {
		query = query.Where("id <> ?", workflowID)
	}
	var reservedWorkflows []model.WorkflowInstance
	if err := query.Find(&reservedWorkflows).Error; err != nil {
		return fmt.Errorf("检查流程占用编码失败: %w", err)
	}
	for _, reservedWorkflow := range reservedWorkflows {
		rawReservedDetails, ok := reservedWorkflow.FormData["asset_receive_details"]
		if !ok || rawReservedDetails == nil {
			continue
		}
		reservedDetails, ok := rawReservedDetails.([]interface{})
		if !ok {
			continue
		}
		for _, rawReserved := range reservedDetails {
			reservedDetail, ok := rawReserved.(map[string]interface{})
			if !ok {
				continue
			}
			reservedAssetNo := strings.TrimSpace(fmt.Sprintf("%v", reservedDetail["asset_no"]))
			if reservedAssetNo != "" {
				if conflictAssetNo, exists := assetNoUpperSet[strings.ToUpper(reservedAssetNo)]; exists {
					return fmt.Errorf("资产编码已被进行中流程占用: %s", conflictAssetNo)
				}
			}
			reservedSN := strings.TrimSpace(fmt.Sprintf("%v", reservedDetail["sn"]))
			if reservedSN != "" {
				if conflictSN, exists := snUpperSet[strings.ToUpper(reservedSN)]; exists {
					return fmt.Errorf("SN已被进行中流程占用: %s", conflictSN)
				}
			}
		}
	}

	return nil
}

func validatePurchaseReceiveAssetDepartments(formData model.FormData) error {
	if formData == nil {
		return fmt.Errorf("资产清单不能为空")
	}
	rawAssets, ok := formData["asset_list"]
	if !ok || rawAssets == nil {
		return fmt.Errorf("资产清单不能为空")
	}
	assetList, ok := rawAssets.([]interface{})
	if !ok {
		return fmt.Errorf("资产清单格式错误")
	}
	if len(assetList) == 0 {
		return fmt.Errorf("资产清单不能为空")
	}
	for idx, raw := range assetList {
		item, ok := raw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("资产清单第%d行格式错误", idx+1)
		}
		if toInt64Value(item["department_id"]) <= 0 {
			return fmt.Errorf("资产清单第%d行需要选择部门", idx+1)
		}
	}
	return nil
}

// completeTransferWorkflow 完成资产转移流程：将 pending 信息落地为在用

func createAssetFromWorkflowIdle(db *gorm.DB, workflow *model.WorkflowInstance) error {
	if db == nil {
		return fmt.Errorf("create purchase assets: database is nil")
	}
	if workflow == nil || workflow.FormData == nil {
		return fmt.Errorf("create purchase assets: workflow form data is missing")
	}
	formData := workflow.FormData
	purchaseDeptNormalizeCache := make(map[int64]int64)
	departmentLabelResolveCache := make(map[string]int64)
	regionalDeptResolveCache := make(map[string]int64)
	departmentPathsByID := map[int64]string{}
	departmentPathsLoaded := false
	personnelRegions := make([]model.PersonnelRegion, 0)
	personnelRegionsLoaded := false

	findDepartmentByNameWithRoot := func(name string, fallbackDeptID int64) int64 {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return 0
		}
		rootID := int64(0)
		if fallbackDeptID > 0 {
			if rid, err := model.GetDepartmentRootIDWithDB(db, fallbackDeptID); err == nil && rid > 0 {
				rootID = rid
			}
		}
		cacheKey := fmt.Sprintf("%s|%d", strings.ToLower(trimmed), rootID)
		if cached, ok := regionalDeptResolveCache[cacheKey]; ok {
			return cached
		}

		var dept model.Department
		query := db.Select("id")
		if rootID > 0 {
			query = query.Where("parent_id = ?", rootID)
		}
		if err := query.Where("LOWER(name) = ?", strings.ToLower(trimmed)).Take(&dept).Error; err == nil && dept.ID > 0 {
			regionalDeptResolveCache[cacheKey] = dept.ID
			return dept.ID
		}

		if err := db.Select("id").Where("LOWER(name) = ?", strings.ToLower(trimmed)).Take(&dept).Error; err == nil && dept.ID > 0 {
			regionalDeptResolveCache[cacheKey] = dept.ID
			return dept.ID
		}

		regionalDeptResolveCache[cacheKey] = 0
		return 0
	}

	resolveDepartmentIDByRegionLabel := func(regionLabel string, fallbackDeptID int64) int64 {
		label := strings.TrimSpace(regionLabel)
		if label == "" {
			return 0
		}
		if !personnelRegionsLoaded {
			if regions, err := model.LoadPersonnelRegionsWithDB(db); err == nil {
				personnelRegions = regions
			}
			personnelRegionsLoaded = true
		}
		if len(personnelRegions) == 0 {
			return 0
		}

		codePrefix := ""
		for _, region := range personnelRegions {
			if strings.EqualFold(strings.TrimSpace(region.Name), label) {
				codePrefix = strings.ToUpper(strings.TrimSpace(region.CodePrefix))
				break
			}
		}
		if codePrefix == "" {
			return 0
		}

		switch codePrefix {
		case "0512":
			if fallbackDeptID > 0 {
				if rid, err := model.GetDepartmentRootIDWithDB(db, fallbackDeptID); err == nil && rid > 0 {
					return rid
				}
				return fallbackDeptID
			}
			return 0
		case "0021":
			return findDepartmentByNameWithRoot("东部区域公司", fallbackDeptID)
		case "0010", "0024":
			return findDepartmentByNameWithRoot("北方区域公司", fallbackDeptID)
		case "0755":
			return findDepartmentByNameWithRoot("南方区域公司", fallbackDeptID)
		case "0028", "0029", "0027":
			return findDepartmentByNameWithRoot("西部区域公司", fallbackDeptID)
		default:
			return 0
		}
	}

	resolveDepartmentIDByLabel := func(raw string) int64 {
		label := strings.TrimSpace(raw)
		if label == "" {
			return 0
		}
		key := strings.ToLower(label)
		if cached, ok := departmentLabelResolveCache[key]; ok {
			return cached
		}
		if parsed, err := strconv.ParseInt(label, 10, 64); err == nil && parsed > 0 {
			departmentLabelResolveCache[key] = parsed
			return parsed
		}

		var dept model.Department
		if err := db.Select("id").Where("LOWER(name) = ?", key).Take(&dept).Error; err == nil && dept.ID > 0 {
			departmentLabelResolveCache[key] = dept.ID
			return dept.ID
		}

		if !departmentPathsLoaded {
			if paths, err := model.LoadDepartmentFullPathMapWithDB(db); err == nil && len(paths) > 0 {
				departmentPathsByID = paths
			}
			departmentPathsLoaded = true
		}
		for id, path := range departmentPathsByID {
			if strings.EqualFold(strings.TrimSpace(path), label) {
				departmentLabelResolveCache[key] = id
				return id
			}
		}

		departmentLabelResolveCache[key] = 0
		return 0
	}

	resolveReceiveDetailDepartmentID := func(detail map[string]interface{}, fallbackDeptID int64) int64 {
		if detail == nil {
			return 0
		}
		idKeys := []string{"responsible_department_id", "department_id", "pending_department_id", "to_department_id", "target_department_id"}
		for _, key := range idKeys {
			if deptID := toInt64Value(detail[key]); deptID > 0 {
				return deptID
			}
		}

		nameKeys := []string{"responsible_department_name", "department_name", "department", "pending_department_name", "location"}
		for _, key := range nameKeys {
			if value, ok := detail[key].(string); ok {
				if key == "location" {
					if deptID := resolveDepartmentIDByRegionLabel(value, fallbackDeptID); deptID > 0 {
						return deptID
					}
				}
				if deptID := resolveDepartmentIDByLabel(value); deptID > 0 {
					return deptID
				}
			}
		}
		return 0
	}

	// 获取资产列表
	assetList, ok := formData["asset_list"].([]interface{})
	if !ok {
		return fmt.Errorf("create purchase assets: asset_list is missing")
	}

	// 计算实际创建资产总数（考虑 quantity 字段）
	totalCount := 0
	for _, item := range assetList {
		if assetData, ok := item.(map[string]interface{}); ok {
			qty := 1
			if q := formDataFloat64(assetData, "quantity"); q > 0 {
				qty = int(q)
			}
			totalCount += qty
		}
	}

	receiveDetails, _ := formData["asset_receive_details"].([]interface{})
	if totalCount <= 0 {
		return fmt.Errorf("create purchase assets: asset_list has no assets")
	}
	if len(receiveDetails) != totalCount {
		return fmt.Errorf("create purchase assets: asset_list expands to %d assets but asset_receive_details has %d", totalCount, len(receiveDetails))
	}

	getDetail := func(list []interface{}, index int) map[string]interface{} {
		if index < len(list) {
			if detail, ok := list[index].(map[string]interface{}); ok {
				return detail
			}
		}
		return nil
	}

	detailIndex := 0
	createdCount := 0
	createdAssetIDs := make([]int64, 0)

	for _, item := range assetList {
		assetData, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		baseCategory, _ := assetData["category"].(string)
		name, _ := assetData["name"].(string)
		quantity := 1
		if q := formDataFloat64(assetData, "quantity"); q > 0 {
			quantity = int(q)
		}
		price := formDataFloat64(assetData, "price")

		for i := 0; i < quantity; i++ {
			receiveDetail := getDetail(receiveDetails, detailIndex)
			// 资产管理员可能在接收页面修改了类别，优先使用receiveDetail中的category
			category := baseCategory
			if receiveDetail != nil {
				if detailCategory, ok := receiveDetail["category"].(string); ok && detailCategory != "" {
					category = detailCategory
				}
			}
			assetNo := ""
			if receiveDetail != nil {
				if customAssetNo, ok := receiveDetail["asset_no"].(string); ok && customAssetNo != "" {
					assetNo = customAssetNo
				}
			}
			if assetNo == "" {
				var err error
				assetNo, err = generatePurchaseAssetNo(db, category)
				if err != nil {
					return err
				}
			}

			// 创建资产，状态为闲置
			now := time.Now()
			assetLevel := model.ResolveAssetLevelWithDB(db, price)
			asset := model.ITAsset{
				ID:            util.GenerateID(),
				AssetNo:       assetNo,
				Category:      category,
				Name:          name,
				PurchasePrice: price,
				Status:        model.ITAssetStatusIdle, // 闲置状态
				InboundDate:   &now,
				AssetLevel:    assetLevel,
				IsFixedAsset:  assetLevel == model.AssetLevelFixed,
			}
			fallbackDeptID := toInt64Value(assetData["department_id"])
			resolvedDeptID := fallbackDeptID
			if resolvedDeptID == 0 && receiveDetail != nil {
				resolvedDeptID = resolveReceiveDetailDepartmentID(receiveDetail, fallbackDeptID)
			}
			if resolvedDeptID > 0 {
				if normalizedDeptID := normalizePurchaseIdleAssetDepartmentID(db, resolvedDeptID, purchaseDeptNormalizeCache); normalizedDeptID > 0 {
					d := normalizedDeptID
					asset.ResponsibleDepartmentID = &d
				}
			}

			specs := model.Specifications{}
			if receiveDetail != nil {
				if cpu, ok := receiveDetail["cpu"].(string); ok {
					specs.CPU = cpu
				}
				if memory, ok := receiveDetail["memory"].(string); ok {
					specs.Memory = memory
				}
				if storage, ok := receiveDetail["storage"].(string); ok {
					specs.Storage = storage
				}
				if gpu, ok := receiveDetail["gpu"].(string); ok {
					specs.GPU = gpu
				}
				if other, ok := receiveDetail["other_spec"].(string); ok {
					specs.Other = other
				}
				if brand, ok := receiveDetail["brand"].(string); ok {
					asset.Brand = brand
				}
				if modelStr, ok := receiveDetail["model"].(string); ok {
					asset.Model = modelStr
				}
				if sn, ok := receiveDetail["sn"].(string); ok {
					asset.SN = sn
				}
			}
			asset.Specifications = specs
			if years := int(toInt64Value(assetData["warranty_years"])); years > 0 {
				asset.WarrantyYears = years
				base := workflow.CreatedAt
				endDate := base.AddDate(years, 0, 0)
				asset.WarrantyEndDate = &endDate
			}
			if purchaseReq := strings.TrimSpace(fmt.Sprintf("%v", assetData["purchase_request_no"])); purchaseReq != "" && purchaseReq != "<nil>" {
				asset.PurchaseRequestNo = purchaseReq
			}
			detailIndex++
			// 采购流程创建闲置资产时也需要写入合同/供应商等默认信息
			fillAssetDefaultsFromFormData(&asset, workflow)
			if asset.ResponsibleDepartmentID != nil {
				normalizedDeptID := normalizePurchaseIdleAssetDepartmentID(db, *asset.ResponsibleDepartmentID, purchaseDeptNormalizeCache)
				if normalizedDeptID > 0 {
					d := normalizedDeptID
					asset.ResponsibleDepartmentID = &d
				}
			}

			if err := db.Create(&asset).Error; err != nil {
				return fmt.Errorf("create purchase asset %s: %w", asset.AssetNo, err)
			}
			createdCount++
			createdAssetIDs = append(createdAssetIDs, asset.ID)
		}
	}
	if len(createdAssetIDs) != totalCount {
		return fmt.Errorf("create purchase assets: created %d of %d assets", len(createdAssetIDs), totalCount)
	}
	// 存储为字符串数组，避免 Snowflake ID 超过 float64 精度范围导致 JSON 反序列化时精度丢失
	workflow.FormData["created_asset_ids"] = int64SliceToStringSlice(createdAssetIDs)
	// 兼容打印/查询：将第一个资产ID落到 business_id，便于关联资产信息
	if workflow.BusinessID == 0 {
		workflow.BusinessID = createdAssetIDs[0]
	}
	if err := db.Save(workflow).Error; err != nil {
		return fmt.Errorf("save purchase workflow asset linkage: %w", err)
	}
	return nil
}

// buildPurchaseEntryStep2ResponseData 构造采购入库第2步「资产接收」通过后的成功响应 data。
// created_asset_ids 以 []string 透传，沿用 FormData 中已有的精度安全约定（避免 Snowflake ID 超 float64 精度），
// 供前端弹窗「打印标签」按钮拼接 /print?ids= 使用。

func createInboundFlowsAndUpdateITSpecs(db *gorm.DB, workflow *model.WorkflowInstance) ([]model.ITAsset, error) {
	if db == nil {
		return nil, fmt.Errorf("create inbound flows: database is nil")
	}
	if workflow == nil || workflow.FormData == nil {
		return nil, fmt.Errorf("create inbound flows: workflow form data is missing")
	}
	formData := workflow.FormData

	// 获取步骤2创建的资产ID列表
	createdAssetIDs := toInt64Slice(formData["created_asset_ids"])
	if len(createdAssetIDs) == 0 {
		return nil, fmt.Errorf("create inbound flows for workflow %s: no created assets found", workflow.ID)
	}

	// Prefer the current IT approval payload while preserving historical
	// asset_receive_details compatibility.
	receiveDetails, _ := formData["it_assign_details"].([]interface{})
	if len(receiveDetails) == 0 {
		receiveDetails, _ = formData["asset_receive_details"].([]interface{})
	}

	getDetail := func(list []interface{}, index int) map[string]interface{} {
		if index < len(list) {
			if detail, ok := list[index].(map[string]interface{}); ok {
				return detail
			}
		}
		return nil
	}

	assignedAssets := make([]model.ITAsset, 0, len(createdAssetIDs))
	for i, assetID := range createdAssetIDs {
		var asset model.ITAsset
		if err := db.First(&asset, assetID).Error; err != nil {
			return nil, fmt.Errorf("load created asset %d for workflow %s: %w", assetID, workflow.ID, err)
		}

		detail := getDetail(receiveDetails, i)

		// 更新IT规格信息
		if detail != nil {
			specs := asset.Specifications
			if cpu, ok := detail["cpu"].(string); ok {
				specs.CPU = cpu
			}
			if memory, ok := detail["memory"].(string); ok {
				specs.Memory = memory
			}
			if storage, ok := detail["storage"].(string); ok {
				specs.Storage = storage
			}
			if gpu, ok := detail["gpu"].(string); ok {
				specs.GPU = gpu
			}
			if other, ok := detail["other_spec"].(string); ok {
				specs.Other = other
			}
			asset.Specifications = specs

			// IT工程师可能更新品牌/型号/SN
			if brand, ok := detail["brand"].(string); ok && brand != "" {
				asset.Brand = brand
			}
			if modelStr, ok := detail["model"].(string); ok && modelStr != "" {
				asset.Model = modelStr
			}
			if sn, ok := detail["sn"].(string); ok && sn != "" {
				asset.SN = sn
			}
		}

		if err := db.Save(&asset).Error; err != nil {
			return nil, fmt.Errorf("update created asset %d for workflow %s: %w", assetID, workflow.ID, err)
		}

		// Retry safely when an older attempt already committed this inbound flow.
		var existingFlow model.ITAssetFlow
		err := db.Where("asset_id = ? AND flow_type = ? AND reason = ?", asset.ID, model.ITFlowTypeInbound, "采购入库").
			First(&existingFlow).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			flow := model.ITAssetFlow{
				ID:         util.GenerateID(),
				AssetID:    asset.ID,
				FlowType:   model.ITFlowTypeInbound,
				ToUserID:   asset.ResponsibleUserID,
				ToDeptID:   asset.ResponsibleDepartmentID,
				OperatorID: workflow.InitiatorID,
				Reason:     "采购入库",
			}
			if createErr := db.Create(&flow).Error; createErr != nil {
				return nil, fmt.Errorf("create inbound flow for asset %d in workflow %s: %w", assetID, workflow.ID, createErr)
			}
		} else if err != nil {
			return nil, fmt.Errorf("check inbound flow for asset %d in workflow %s: %w", assetID, workflow.ID, err)
		}
		assignedAssets = append(assignedAssets, asset)
	}
	return assignedAssets, nil
}

func fillAssetDefaultsFromFormData(asset *model.ITAsset, workflow *model.WorkflowInstance) {
	if asset == nil || workflow == nil {
		return
	}
	formData := workflow.FormData
	getString := func(key string) string {
		if v, ok := formData[key]; ok {
			switch val := v.(type) {
			case string:
				return strings.TrimSpace(val)
			default:
				return strings.TrimSpace(fmt.Sprintf("%v", v))
			}
		}
		return ""
	}
	getInt := func(key string) int {
		if v, ok := formData[key]; ok {
			switch val := v.(type) {
			case int:
				return val
			case int64:
				return int(val)
			case float64:
				return int(val)
			case string:
				if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil {
					return n
				}
			}
		}
		return 0
	}

	if supplier := getString("supplier"); supplier != "" {
		asset.Supplier = supplier
	}
	if years := getInt("warranty_years"); years > 0 {
		asset.WarrantyYears = years
		base := workflow.CreatedAt
		endDate := base.AddDate(years, 0, 0)
		asset.WarrantyEndDate = &endDate
	}
	if contractNo := getString("contract_no"); contractNo != "" {
		asset.ContractNo = contractNo
	}
	if purchaseReq := getString("purchase_request_no"); purchaseReq != "" {
		asset.PurchaseRequestNo = purchaseReq
	}
	if asset.Brand == "" {
		if brand, ok := formData["brand"].(string); ok {
			asset.Brand = brand
		}
	}
	if asset.Model == "" {
		if modelStr, ok := formData["model"].(string); ok {
			asset.Model = modelStr
		}
	}
	if asset.SN == "" {
		if sn, ok := formData["sn"].(string); ok {
			asset.SN = sn
		}
	}
	if asset.Location == "" {
		if location, ok := formData["location"].(string); ok {
			asset.Location = location
		}
	}
	if asset.ResponsibleUserID == nil {
		if uid, ok := formData["responsible_user_id"]; ok {
			id := toInt64Value(uid)
			if id > 0 {
				asset.ResponsibleUserID = &id
			}
		}
	}
	if asset.ResponsibleDepartmentID == nil {
		if did, ok := formData["responsible_department_id"]; ok {
			didInt := toInt64Value(did)
			if didInt > 0 {
				asset.ResponsibleDepartmentID = &didInt
			}
		}
	}
	if asset.FinanceAssetNo == "" {
		if financeNo, ok := formData["finance_asset_no"].(string); ok {
			asset.FinanceAssetNo = financeNo
		}
	}
	if asset.OriginalValue == 0 {
		if _, ok := formData["original_value"]; ok {
			asset.OriginalValue = formDataFloat64(formData, "original_value")
		}
	}
	if asset.DepreciationYears == 0 {
		if _, ok := formData["depreciation_years"]; ok {
			asset.DepreciationYears = int(formDataFloat64(formData, "depreciation_years"))
		}
	}
	if asset.NetValue == 0 {
		if _, ok := formData["net_value"]; ok {
			asset.NetValue = formDataFloat64(formData, "net_value")
		}
	}
}

func normalizePurchaseIdleAssetDepartmentID(db *gorm.DB, deptID int64, cache map[int64]int64) int64 {
	if deptID <= 0 {
		return 0
	}
	if cache != nil {
		if normalized, ok := cache[deptID]; ok {
			return normalized
		}
	}

	normalized := deptID
	if ancestors, err := model.GetDepartmentAncestorIDsWithDB(db, deptID); err == nil {
		if len(ancestors) >= 2 {
			normalized = ancestors[len(ancestors)-2]
		}
	}

	if cache != nil {
		cache[deptID] = normalized
	}
	return normalized
}

// GetWorkflow 获取工作流详情

func generateAcceptanceCapitalizationForPrint(db *gorm.DB, workflow *model.WorkflowInstance) error {
	if db == nil {
		return fmt.Errorf("generate acceptance capitalization print: database is nil")
	}
	if workflow == nil {
		return fmt.Errorf("generate acceptance capitalization print: workflow is nil")
	}
	// Only generate for purchase entry workflows that have completed IT step
	if workflow.BusinessType != model.BusinessTypePurchaseEntry {
		return nil
	}

	// Get created asset IDs from form data
	assetIDs := toInt64Slice(workflow.FormData["created_asset_ids"])
	if len(assetIDs) == 0 {
		return fmt.Errorf("no created assets found for workflow %s", workflow.ID)
	}

	acceptHandler, err := getWorkflowStepHandler(db, workflow.ID, 2)
	if err != nil {
		return err
	}
	acceptHandledAt, err := getWorkflowStepHandledAt(db, workflow.ID, 2)
	if err != nil {
		return err
	}
	purchaseHandler, err := getWorkflowStepHandler(db, workflow.ID, 1)
	if err != nil {
		return err
	}
	purchaseHandledAt, err := getWorkflowStepHandledAt(db, workflow.ID, 1)
	if err != nil {
		return err
	}
	itHandler, err := getWorkflowStepHandler(db, workflow.ID, 3)
	if err != nil {
		return err
	}
	itHandledAt, err := getWorkflowStepHandledAt(db, workflow.ID, 3)
	if err != nil {
		return err
	}

	// Create print records for each asset
	for _, assetID := range assetIDs {
		var asset model.ITAsset
		if err := db.First(&asset, assetID).Error; err != nil {
			return fmt.Errorf("load asset %d for acceptance print workflow %s: %w", assetID, workflow.ID, err)
		}

		// Create acceptance capitalization print record
		idHash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", workflow.ID, assetID)))
		printRecord := model.AcceptanceCapitalizationPrint{
			ID:                  fmt.Sprintf("acp-%x", idHash[:20]),
			WorkflowID:          workflow.ID,
			WorkflowNo:          workflow.DisplayNo(),
			AssetID:             assetID,
			AssetNo:             asset.AssetNo,
			PurchaseRequestNo:   getFormDataString(workflow.FormData, "purchase_request_no"),
			AcceptWorkflowNo:    workflow.DisplayNo(),
			Supplier:            getFormDataString(workflow.FormData, "supplier"),
			SupplierAddress:     getFormDataString(workflow.FormData, "supplier_address"),
			SupplierContact:     getFormDataString(workflow.FormData, "supplier_contact"),
			SupplierPhone:       getFormDataString(workflow.FormData, "supplier_phone"),
			CheckAppearance:     getFormDataString(workflow.FormData, "check_appearance"),
			CheckAttachment:     getFormDataString(workflow.FormData, "check_attachment"),
			CheckConfig:         getFormDataString(workflow.FormData, "check_config"),
			CheckSafety:         getFormDataString(workflow.FormData, "check_safety"),
			CheckAftersale:      getFormDataString(workflow.FormData, "check_aftersale"),
			CheckFunction:       getFormDataString(workflow.FormData, "check_function"),
			CheckPerformance:    getFormDataString(workflow.FormData, "check_performance"),
			CheckCompatibility:  getFormDataString(workflow.FormData, "check_compatibility"),
			CheckOther:          getFormDataString(workflow.FormData, "check_other"),
			AcceptHandler:       acceptHandler,
			AcceptHandledAt:     acceptHandledAt,
			PurchaseHandler:     purchaseHandler,
			PurchaseHandledAt:   purchaseHandledAt,
			AssetAdminHandler:   acceptHandler,
			AssetAdminHandledAt: acceptHandledAt,
			ITHandler:           itHandler,
			ITHandledAt:         itHandledAt,
			CategoryLabel:       asset.Category,
			Model:               asset.Model,
			SN:                  asset.SN,
			Brand:               asset.Brand,
			WarrantyEndDate:     formatDate(asset.WarrantyEndDate),
			AssetInfoLine:       generateAssetInfoLine(asset),
			Remark:              getFormDataString(workflow.FormData, "remark"),
			CreatedAt:           time.Now(),
		}

		// Replace any legacy/random-ID row for this workflow/asset pair. The
		// deterministic primary key keeps retries from producing duplicates.
		if err := db.Where("workflow_id = ? AND asset_id = ?", workflow.ID, assetID).
			Delete(&model.AcceptanceCapitalizationPrint{}).Error; err != nil {
			return fmt.Errorf("remove stale acceptance print for asset %d in workflow %s: %w", assetID, workflow.ID, err)
		}
		if err := db.Create(&printRecord).Error; err != nil {
			return fmt.Errorf("create acceptance print for asset %d in workflow %s: %w", assetID, workflow.ID, err)
		}
	}

	return nil
}

// Helper functions for generateAcceptanceCapitalizationForPrint
func getFormDataString(formData model.FormData, key string) string {
	if formData == nil {
		return ""
	}
	if value, ok := formData[key]; ok {
		return strings.TrimSpace(fmt.Sprintf("%v", value))
	}
	return ""
}

func getWorkflowStepHandler(db *gorm.DB, workflowID string, stepNo int) (string, error) {
	var step model.WorkflowStep
	err := db.Where("instance_id = ? AND step_no = ?", workflowID, stepNo).
		Order("handled_at DESC").First(&step).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && step.HandlerID == nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load workflow %s step %d handler metadata: %w", workflowID, stepNo, err)
	}

	var user model.User
	if err := db.Select("real_name, username").First(&user, *step.HandlerID).Error; err != nil {
		return "", fmt.Errorf("load workflow %s step %d handler user %d: %w", workflowID, stepNo, *step.HandlerID, err)
	}
	name := strings.TrimSpace(user.RealName)
	if name == "" {
		name = strings.TrimSpace(user.Username)
	}
	return name, nil
}

func getWorkflowStepHandledAt(db *gorm.DB, workflowID string, stepNo int) (string, error) {
	var step model.WorkflowStep
	err := db.Where("instance_id = ? AND step_no = ?", workflowID, stepNo).
		Order("handled_at DESC").First(&step).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && step.HandledAt == nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load workflow %s step %d handled-at metadata: %w", workflowID, stepNo, err)
	}
	return step.HandledAt.Format("2006-01-02 15:04"), nil
}

func generateAssetInfoLine(asset model.ITAsset) string {
	parts := []string{
		strings.TrimSpace(asset.AssetNo),
		strings.TrimSpace(asset.Category),
		strings.TrimSpace(asset.Model),
		strings.TrimSpace(asset.SN),
		strings.TrimSpace(asset.Brand),
	}

	// Add warranty date if available
	if asset.WarrantyEndDate != nil {
		parts = append(parts, asset.WarrantyEndDate.Format("2006-01-02"))
	}

	// Filter out empty parts and join with " - "
	var filteredParts []string
	for _, part := range parts {
		if part != "" {
			filteredParts = append(filteredParts, part)
		}
	}

	return strings.Join(filteredParts, " - ")
}

func formatDate(date *time.Time) string {
	if date == nil {
		return ""
	}
	return date.Format("2006-01-02")
}

func updateAssetFinanceInfo(db *gorm.DB, workflow *model.WorkflowInstance, _ int64) error {
	if db == nil || workflow == nil {
		return errors.New("purchase finance workflow is unavailable")
	}
	financeDetails, ok := workflow.FormData["finance_card_details"].([]interface{})
	if !ok || len(financeDetails) == 0 {
		return nil
	}
	createdIDs := toInt64Slice(workflow.FormData["created_asset_ids"])
	var assets []model.ITAsset
	if len(createdIDs) > 0 {
		var unordered []model.ITAsset
		if err := db.Where("id IN ?", createdIDs).Find(&unordered).Error; err != nil {
			return err
		}
		byID := make(map[int64]model.ITAsset, len(unordered))
		for _, asset := range unordered {
			byID[asset.ID] = asset
		}
		for _, id := range createdIDs {
			if asset, exists := byID[id]; exists {
				assets = append(assets, asset)
			}
		}
	} else {
		query := db.Model(&model.ITAsset{})
		for key, column := range map[string]string{
			"contract_no": "contract_no", "purchase_request_no": "purchase_request_no", "purchase_order_no": "purchase_order_no",
		} {
			if value := strings.TrimSpace(workflowFormString(workflow.FormData[key])); value != "" {
				query = query.Where(column+" = ?", value)
			}
		}
		if err := query.Order("created_at ASC").Find(&assets).Error; err != nil {
			return err
		}
	}
	for index, raw := range financeDetails {
		if index >= len(assets) {
			break
		}
		detail, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		asset := &assets[index]
		now := time.Now()
		updates := map[string]interface{}{}
		if asset.PurchaseDate == nil {
			updates["purchase_date"] = now
		}
		originalValue := asset.OriginalValue
		if value := strings.TrimSpace(workflowFormString(detail["finance_asset_no"])); value != "" {
			updates["finance_asset_no"] = value
		}
		if value := formDataFloat64(detail, "original_value"); value > 0 {
			originalValue = value
			updates["original_value"] = value
		}
		depreciationYears := asset.DepreciationYears
		if value := int(formDataFloat64(detail, "depreciation_years")); value > 0 {
			depreciationYears = value
			updates["depreciation_years"] = value
		}
		if _, exists := detail["net_value"]; exists {
			updates["net_value"] = formDataFloat64(detail, "net_value")
		} else if originalValue > 0 && depreciationYears > 0 {
			purchaseDate := now
			if asset.PurchaseDate != nil {
				purchaseDate = *asset.PurchaseDate
			}
			updates["net_value"] = calculateAssetNetValueByDepreciation(originalValue, depreciationYears, purchaseDate, now)
		}
		if value := strings.TrimSpace(workflowFormString(detail["invoice_no"])); value != "" {
			updates["invoice_no"] = value
		}
		if len(updates) > 0 {
			if err := db.Model(asset).Updates(updates).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func calculateAssetNetValueByDepreciation(originalValue float64, depreciationYears int, purchaseDate, asOf time.Time) float64 {
	if originalValue <= 0 {
		return 0
	}
	if depreciationYears <= 0 {
		return roundFinanceAmount(originalValue)
	}
	yearFrom, monthFrom, dayFrom := purchaseDate.Date()
	yearTo, monthTo, dayTo := asOf.Date()
	months := (yearTo-yearFrom)*12 + int(monthTo-monthFrom)
	if dayTo < dayFrom {
		months--
	}
	if months < 0 {
		months = 0
	}
	totalMonths := depreciationYears * 12
	if months > totalMonths {
		months = totalMonths
	}
	return roundFinanceAmount(originalValue * (1 - float64(months)/float64(totalMonths)))
}

func roundFinanceAmount(value float64) float64 {
	return float64(int64(value*100+0.5)) / 100
}
