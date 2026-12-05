package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
)

func workflowEffectLog(ctx context.Context, db *gorm.DB, actor ActorContext, opType, targetType, targetID, targetName, description string, detail any) error {
	_, err := (&OperationLogWriter{DB: db}).Write(ctx, actor, opType, targetType, targetID, targetName, description, detail)
	return err
}

func completeScrapWorkflow(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID == 0 {
		if v, ok := workflow.FormData["asset_id"]; ok {
			if ids := toInt64Slice(v); len(ids) > 0 {
				assetID = ids[0]
			}
			if assetID == 0 {
				assetID = toInt64Value(v)
			}
		}
	}
	if assetID <= 0 {
		return fmt.Errorf("missing asset_id")
	}

	var assetNo string
	var reasonText string
	disposalType := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["disposal_type"]))
	if disposalType == "<nil>" {
		disposalType = ""
	}
	if disposalType == "" {
		disposalType = "scrap"
	}
	getDisposalLabel := func(t string) string {
		switch t {
		case "sell":
			return "出售"
		case "return_supplier":
			return "归还供应商"
		case "transfer_customer":
			return "移交客户"
		default:
			return "报废"
		}
	}
	if err := workflowActionAtomic(db, func(tx *gorm.DB) error {
		var asset model.ITAsset
		if err := tx.Preload("ResponsibleUser").First(&asset, assetID).Error; err != nil {
			return err
		}
		assetNo = strings.TrimSpace(asset.AssetNo)

		// 处置完成后清空责任人与待分配信息，避免列表继续显示旧责任人
		// 状态统一设置为已处置
		if err := tx.Model(&asset).Updates(map[string]interface{}{
			"status":                    model.ITAssetStatusDisposed,
			"responsible_user_id":       nil,
			"responsible_department_id": nil,
			"pending_user_id":           nil,
			"pending_department_id":     nil,
			"pending_location":          "",
		}).Error; err != nil {
			return err
		}

		reason := fmt.Sprintf("资产处置（%s）", getDisposalLabel(disposalType))
		reasonText = strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["scrap_reason"]))
		remark := reasonText
		if len(remark) > 1500 {
			r := []rune(remark)
			remark = string(r[:1500])
		}

		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   model.ITFlowTypeScrap,
			FromUserID: asset.ResponsibleUserID,
			FromDeptID: asset.ResponsibleDepartmentID,
			OperatorID: actor.UserID,
			Reason:     reason,
			Remark:     fmt.Sprintf("方式：%s；原因：%s", getDisposalLabel(disposalType), remark),
		}
		if err := tx.Create(&flow).Error; err != nil {
			return err
		}

		return nil
	}); err != nil {
		return err
	}

	if strings.TrimSpace(assetNo) == "" {
		assetNo = fmt.Sprintf("%d", assetID)
	}
	if err := workflowEffectLog(
		ctx,
		db,
		actor,
		model.OpTypeAssetDispose,
		"workflow",
		workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("资产处置（流程#%s）：%s（方式：%s，原因：%s）", workflow.DisplayNo(), assetNo, getDisposalLabel(disposalType), strings.TrimSpace(reasonText)),
		map[string]any{
			"workflow_id":          workflow.ID,
			"business_type":        workflow.BusinessType,
			"asset_id":             assetID,
			"asset_no":             assetNo,
			"operator_id":          actor.UserID,
			"scrap_reason":         strings.TrimSpace(reasonText),
			"disposal_type":        disposalType,
			"disposal_label":       getDisposalLabel(disposalType),
			"workflow_status":      workflow.Status,
			"removed_responsible":  true,
			"removed_pending_info": true,
		},
	); err != nil {
		return err
	}
	return nil
}

func completeAssetReceiveWorkflow(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID == 0 && workflow.FormData != nil {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	if assetID == 0 {
		return fmt.Errorf("asset_id missing in workflow")
	}
	var asset model.ITAsset
	if err := db.First(&asset, assetID).Error; err != nil {
		return fmt.Errorf("load asset failed: %w", err)
	}

	pendingUserID := toInt64Value(workflow.FormData["pending_user_id"])
	pendingDeptID := toInt64Value(workflow.FormData["pending_department"])
	location := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["pending_location"]))
	correction := normalizeAssetReceiveCorrectionFormData(workflow.FormData)

	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID
	updatedFields := make([]string, 0)

	if pendingUserID > 0 {
		var recipient model.User
		if err := db.First(&recipient, pendingUserID).Error; err != nil {
			return fmt.Errorf("领用人不存在: %w", err)
		}
		if recipient.WeComDepartedAt != nil {
			return fmt.Errorf("领用人已离职，请重新分配资产")
		}
		asset.ResponsibleUserID = &pendingUserID
	}
	if pendingDeptID > 0 {
		asset.ResponsibleDepartmentID = &pendingDeptID
	}
	if value, ok := correction["name"].(string); ok && strings.TrimSpace(value) != "" {
		asset.Name = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "name")
	}
	if value, ok := correction["brand"].(string); ok && strings.TrimSpace(value) != "" {
		asset.Brand = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "brand")
	}
	if value, ok := correction["model"].(string); ok && strings.TrimSpace(value) != "" {
		asset.Model = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "model")
	}
	if value, ok := correction["sn"].(string); ok && strings.TrimSpace(value) != "" {
		asset.SN = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "sn")
	}

	specs := asset.Specifications
	if value, ok := correction["cpu"].(string); ok && strings.TrimSpace(value) != "" {
		specs.CPU = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "cpu")
	}
	if value, ok := correction["memory"].(string); ok && strings.TrimSpace(value) != "" {
		specs.Memory = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "memory")
	}
	if value, ok := correction["storage"].(string); ok && strings.TrimSpace(value) != "" {
		specs.Storage = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "storage")
	}
	if value, ok := correction["gpu"].(string); ok && strings.TrimSpace(value) != "" {
		specs.GPU = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "gpu")
	}
	if value, ok := correction["other"].(string); ok && strings.TrimSpace(value) != "" {
		specs.Other = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "other")
	}
	asset.Specifications = specs

	if value, ok := correction["location"].(string); ok && strings.TrimSpace(value) != "" {
		asset.Location = strings.TrimSpace(value)
		updatedFields = append(updatedFields, "location")
	} else if location != "" {
		asset.Location = location
	} else if asset.PendingLocation != "" {
		asset.Location = asset.PendingLocation
	}
	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.Status = model.ITAssetStatusInUse

	if err := db.Save(&asset).Error; err != nil {
		return fmt.Errorf("update asset failed: %w", err)
	}

	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeOutbound,
		FromUserID: fromUserID,
		ToUserID:   asset.ResponsibleUserID,
		FromDeptID: fromDeptID,
		ToDeptID:   asset.ResponsibleDepartmentID,
		OperatorID: pendingUserID,
		Reason:     "资产接受确认（工作流）",
	}
	if err := db.Create(&flow).Error; err != nil {
		return fmt.Errorf("create asset receive flow failed: %w", err)
	}

	if err := workflowEffectLog(
		ctx,
		db,
		actor,
		model.OpTypeAssetAccept,
		"workflow",
		workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("接受资产（流程#%s）：%s（领用确认）", workflow.DisplayNo(), asset.AssetNo),
		map[string]any{
			"workflow_id":              workflow.ID,
			"workflow_status":          workflow.Status,
			"asset_id":                 asset.ID,
			"asset_no":                 asset.AssetNo,
			"asset_receive_correction": correction,
			"updated_fields":           updatedFields,
			"from_user_id":             fromUserID,
			"from_department_id":       fromDeptID,
			"to_user_id":               pendingUserID,
			"to_department_id":         asset.ResponsibleDepartmentID,
			"location":                 asset.Location,
			"new_status":               asset.Status,
			"operator_id":              pendingUserID,
		},
	); err != nil {
		return err
	}
	return nil
}

// completeRepairWorkflow 完成维修/扩容流程
func completeRepairWorkflow(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, formData map[string]interface{}) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	operatorID := actor.UserID

	// 获取维修申请ID
	var repairID int64
	if v, ok := workflow.FormData["repair_id"]; ok {
		repairID = toInt64Value(v)
	}
	if repairID <= 0 {
		return fmt.Errorf("missing repair_id")
	}

	// 获取资产ID（优先从FormData获取，因为BusinessID存的是repair_id）
	var assetID int64
	if v, ok := workflow.FormData["asset_id"]; ok {
		assetID = toInt64Value(v)
	}
	if assetID == 0 {
		assetID = workflow.BusinessID
	}

	var assetNo string
	var handleResult string
	requestCategory := "repair"
	if cat, ok := workflow.FormData["request_category"].(string); ok {
		requestCategory = cat
	}

	if err := workflowActionAtomic(db, func(tx *gorm.DB) error {
		// 更新维修申请状态
		var repair model.ITRepairOrder
		if err := tx.First(&repair, repairID).Error; err != nil {
			return err
		}

		// 以维修记录为准确保资产/类别等信息正确
		if repair.AssetID > 0 {
			assetID = repair.AssetID
		}
		if strings.TrimSpace(repair.RequestCategory) != "" {
			requestCategory = repair.RequestCategory
		}

		repair.Status = model.ITOrderStatusCompleted
		repair.HandlerID = &operatorID
		now := time.Now()
		repair.HandledAt = &now

		if result, ok := formData["handle_result"]; ok {
			handleResult = strings.TrimSpace(fmt.Sprintf("%v", result))
			repair.HandleResult = handleResult
		}

		if err := tx.Save(&repair).Error; err != nil {
			return err
		}

		// 更新资产规格（如果有）
		if assetID > 0 {
			var asset model.ITAsset
			if err := tx.First(&asset, assetID).Error; err != nil {
				return err
			}
			assetNo = asset.AssetNo
			if asset.Status == model.ITAssetStatusMaintenance {
				if err := tx.Model(&asset).Update("status", model.ITAssetStatusInUse).Error; err != nil {
					return err
				}
			}

			// 规格信息存储在 Specifications JSON 字段中，需要更新整个对象
			specs := asset.Specifications
			specUpdated := false
			if cpu, ok := formData["update_cpu"].(string); ok && strings.TrimSpace(cpu) != "" {
				specs.CPU = strings.TrimSpace(cpu)
				repair.UpdateCPU = strings.TrimSpace(cpu)
				specUpdated = true
			}
			if memory, ok := formData["update_memory"].(string); ok && strings.TrimSpace(memory) != "" {
				specs.Memory = strings.TrimSpace(memory)
				repair.UpdateMemory = strings.TrimSpace(memory)
				specUpdated = true
			}
			if storage, ok := formData["update_storage"].(string); ok && strings.TrimSpace(storage) != "" {
				specs.Storage = strings.TrimSpace(storage)
				repair.UpdateStorage = strings.TrimSpace(storage)
				specUpdated = true
			}
			if gpu, ok := formData["update_gpu"].(string); ok && strings.TrimSpace(gpu) != "" {
				specs.GPU = strings.TrimSpace(gpu)
				repair.UpdateGPU = strings.TrimSpace(gpu)
				specUpdated = true
			}

			if specUpdated {
				if err := tx.Model(&asset).Update("specifications", specs).Error; err != nil {
					return err
				}

				// 如果未填写处理结果，则根据规格更新自动生成处理结果
				if strings.TrimSpace(handleResult) == "" {
					specInfo := []string{}
					if repair.UpdateCPU != "" {
						specInfo = append(specInfo, "CPU: "+repair.UpdateCPU)
					}
					if repair.UpdateMemory != "" {
						specInfo = append(specInfo, "内存: "+repair.UpdateMemory)
					}
					if repair.UpdateStorage != "" {
						specInfo = append(specInfo, "存储: "+repair.UpdateStorage)
					}
					if repair.UpdateGPU != "" {
						specInfo = append(specInfo, "GPU: "+repair.UpdateGPU)
					}
					if len(specInfo) > 0 {
						handleResult = "更新规格: " + strings.Join(specInfo, ", ")
						repair.HandleResult = handleResult
					}
				}

				// 保存更新后的维修记录
				if err := tx.Save(&repair).Error; err != nil {
					return err
				}
			}

			// 创建资产流转记录
			flowType := model.ITFlowTypeRepair
			reason := "维修完成"
			if requestCategory == model.ITRepairCategoryUpgrade {
				reason = "扩容完成"
			}
			flow := model.ITAssetFlow{
				ID:         util.GenerateID(),
				AssetID:    asset.ID,
				FlowType:   flowType,
				OperatorID: actor.UserID,
				Reason:     reason,
				Remark:     handleResult,
			}
			if err := tx.Create(&flow).Error; err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return err
	}

	categoryName := "维修"
	if requestCategory == model.ITRepairCategoryUpgrade {
		categoryName = "扩容"
	}
	if err := workflowEffectLog(
		ctx,
		db,
		actor,
		model.OpTypeWorkflowHandle,
		"workflow",
		workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("%s完成（流程#%s）：%s（处理结果：%s）", categoryName, workflow.DisplayNo(), assetNo, strings.TrimSpace(handleResult)),
		map[string]any{
			"workflow_id":      workflow.ID,
			"business_type":    workflow.BusinessType,
			"repair_id":        repairID,
			"asset_id":         assetID,
			"asset_no":         assetNo,
			"request_category": requestCategory,
			"operator_id":      actor.UserID,
			"handle_result":    strings.TrimSpace(handleResult),
			"workflow_status":  workflow.Status,
		},
	); err != nil {
		return err
	}
	return nil
}

// completeReturnWorkflow 完成归还流程

func completeITReturnBoundComponents(tx *gorm.DB, workflow *model.WorkflowInstance, operatorID int64, formData map[string]interface{}, assetID int64) error {
	var components []model.GeneralAssetAllocation
	if err := tx.Preload("Item").Preload("Batch").Preload("Unit").
		Where("target_type = ? AND target_it_asset_id = ? AND status = ?", model.GeneralTargetITAsset, assetID, model.GeneralAllocationStatusActive).
		Order("id ASC").Find(&components).Error; err != nil {
		return err
	}
	if len(components) == 0 {
		if len(normalizeGeneralWorkflowAssetList(formData["component_inspections"])) > 0 {
			return fmt.Errorf("该主机没有待验收的绑定组件")
		}
		return nil
	}
	decisions, err := parseGeneralInspectionDecisionsForKey(formData, "component_inspections")
	if err != nil {
		return fmt.Errorf("主机绑定组件必须逐项验收分流: %w", err)
	}
	expected := make(map[int64]int, len(components))
	for _, component := range components {
		expected[component.ID] = component.Quantity
	}
	actual := make(map[int64]int, len(decisions))
	for _, decision := range decisions {
		if _, exists := expected[decision.AllocationID]; !exists {
			return fmt.Errorf("验收包含不属于该主机的绑定组件")
		}
		actual[decision.AllocationID] += decision.Quantity
		if inspectionDecisionErr := validateGeneralInspectionDecision(tx, decision); inspectionDecisionErr != nil {
			return inspectionDecisionErr
		}
	}
	for allocationID, quantity := range expected {
		if actual[allocationID] != quantity {
			return fmt.Errorf("绑定组件%d必须完成全部%d件验收分流", allocationID, quantity)
		}
	}

	var order model.GeneralReturnOrder
	err = tx.Where("workflow_id = ?", workflow.ID).First(&order).Error
	if err == nil && order.Status == model.GeneralOrderStatusCompleted {
		return nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		order = model.GeneralReturnOrder{
			ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.GeneralOrderStatusPending,
			ReturnerID: workflow.InitiatorID, WorkflowID: workflow.ID, Remark: "随IT设备回收绑定组件",
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		for _, component := range components {
			allocationID := component.ID
			row := model.GeneralReturnOrderItem{
				ID: util.GenerateID(), OrderID: order.ID, ItemID: component.ItemID, ItemName: component.Item.Name,
				BatchID: component.BatchID, UnitID: component.UnitID, AllocationID: &allocationID, Quantity: component.Quantity,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
	}
	if err := NewGeneralInventoryService(tx).PostInspection(GeneralInspectionPosting{
		PostingKey: workflow.ID + ":components", ReturnOrderID: order.ID, OperatorID: operatorID, Items: decisions,
	}); err != nil {
		return err
	}
	return tx.Model(&order).Updates(map[string]interface{}{
		"status": model.GeneralOrderStatusCompleted, "handler_id": operatorID,
	}).Error
}

// createAssetFromWorkflow 从工作流创建资产

func normalizeAssetReceiveCorrectionFormData(formData map[string]interface{}) model.FormData {
	if len(formData) == 0 {
		return nil
	}

	source := formData
	if raw, ok := formData["asset_receive_correction"]; ok && raw != nil {
		switch typed := raw.(type) {
		case map[string]interface{}:
			source = typed
		case model.FormData:
			converted := make(map[string]interface{}, len(typed))
			for k, v := range typed {
				converted[k] = v
			}
			source = converted
		}
	}

	pickText := func(keys ...string) string {
		for _, key := range keys {
			if key == "" {
				continue
			}
			if val, ok := source[key]; ok {
				if text := toTrimmedStringValue(val); text != "" {
					return text
				}
			}
		}
		return ""
	}

	pickSpecText := func(primaryKeys []string, fallbackKeys []string) string {
		toList := func(raw interface{}) []string {
			result := make([]string, 0)
			switch typed := raw.(type) {
			case []string:
				for _, item := range typed {
					if text := strings.TrimSpace(item); text != "" {
						result = append(result, text)
					}
				}
			case []interface{}:
				for _, item := range typed {
					if text := toTrimmedStringValue(item); text != "" {
						result = append(result, text)
					}
				}
			default:
				if text := toTrimmedStringValue(raw); text != "" {
					if strings.Contains(text, "\n") {
						for _, part := range strings.Split(text, "\n") {
							if item := strings.TrimSpace(part); item != "" {
								result = append(result, item)
							}
						}
					} else if strings.Contains(text, "+") {
						for _, part := range strings.Split(text, "+") {
							if item := strings.TrimSpace(part); item != "" {
								result = append(result, item)
							}
						}
					} else {
						result = append(result, text)
					}
				}
			}
			return result
		}

		join := func(values []string) string {
			if len(values) == 0 {
				return ""
			}
			return strings.Join(values, "+")
		}

		for _, key := range primaryKeys {
			if key == "" {
				continue
			}
			if val, ok := source[key]; ok {
				if text := join(toList(val)); text != "" {
					return text
				}
			}
		}

		for _, key := range fallbackKeys {
			if key == "" {
				continue
			}
			if val, ok := source[key]; ok {
				if text := toTrimmedStringValue(val); text != "" {
					return text
				}
			}
		}

		return ""
	}

	correction := model.FormData{}
	if value := pickText("name", "asset_name"); value != "" {
		correction["name"] = value
	}
	if value := pickText("brand", "asset_brand"); value != "" {
		correction["brand"] = value
	}
	if value := pickText("model", "asset_model"); value != "" {
		correction["model"] = value
	}
	if value := pickText("sn", "asset_sn"); value != "" {
		correction["sn"] = value
	}
	if value := pickText("location", "pending_location", "asset_location"); value != "" {
		correction["location"] = value
	}
	if value := pickText("cpu", "update_cpu"); value != "" {
		correction["cpu"] = value
	}
	if value := pickSpecText([]string{"memory_list"}, []string{"memory", "update_memory"}); value != "" {
		correction["memory"] = value
	}
	if value := pickSpecText([]string{"storage_list"}, []string{"storage", "update_storage"}); value != "" {
		correction["storage"] = value
	}
	if value := pickText("gpu", "update_gpu"); value != "" {
		correction["gpu"] = value
	}
	if value := pickText("other", "update_other"); value != "" {
		correction["other"] = value
	}

	if len(correction) == 0 {
		return nil
	}
	return correction
}
