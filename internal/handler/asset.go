package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"ITAssetPro/config"
	"ITAssetPro/internal/license"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"
	"ITAssetPro/web"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// AssetHandler 资产处理器
type AssetHandler struct{}

var assetChangeCompareKeys = []string{"responsible", "department", "location", "cpu", "memory", "storage", "gpu"}

type assetAnomaly struct {
	Flag  string `json:"flag"`
	Label string `json:"label"`
}

type assetAnomalyContext struct {
	regionsByPrefix          map[string]model.PersonnelRegion
	regionsByName            map[string]model.PersonnelRegion
	normalizedDepartmentByID map[int64]int64
}

func hasAnomalyFlag(items []assetAnomaly, flag string) bool {
	flag = strings.TrimSpace(flag)
	if flag == "" {
		return false
	}
	for _, item := range items {
		if item.Flag == flag {
			return true
		}
	}
	return false
}

func buildAssetAnomalyContext() assetAnomalyContext {
	ctx := assetAnomalyContext{
		regionsByPrefix:          make(map[string]model.PersonnelRegion),
		regionsByName:            make(map[string]model.PersonnelRegion),
		normalizedDepartmentByID: make(map[int64]int64),
	}
	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		logger.Error("buildAssetAnomalyContext: load personnel regions failed:", "error", err)
		return ctx
	}
	for _, raw := range regions {
		region := raw
		if region.DepartmentID < 0 {
			region.DepartmentID = 0
		}
		if prefix := strings.ToUpper(strings.TrimSpace(region.CodePrefix)); prefix != "" {
			ctx.regionsByPrefix[prefix] = region
		}
		if name := strings.ToLower(strings.TrimSpace(region.Name)); name != "" {
			ctx.regionsByName[name] = region
		}
	}
	return ctx
}

func isActiveManagedITAssetStatus(status string) bool {
	switch strings.TrimSpace(status) {
	case model.ITAssetStatusIdle,
		model.ITAssetStatusInUse,
		model.ITAssetStatusPendingAccept,
		model.ITAssetStatusPendingReturn,
		model.ITAssetStatusMaintenance:
		return true
	default:
		return false
	}
}

func buildITAssetAnomalies(asset model.ITAsset, ctx assetAnomalyContext) []assetAnomaly {
	result := make([]assetAnomaly, 0, 2)

	if asset.ResponsibleUserID != nil &&
		asset.ResponsibleUser != nil &&
		(asset.ResponsibleUser.WeComDepartedAt != nil || asset.ResponsibleUser.Status != model.UserStatusActive) &&
		isActiveManagedITAssetStatus(asset.Status) {
		anomaly := assetAnomaly{
			Flag:  "responsible_user_inactive",
			Label: "责任人离职",
		}
		if asset.ResponsibleUser.WeComDepartedAt != nil {
			anomaly.Flag = "responsible_user_departed"
			anomaly.Label = "责任人已离职 · 设备待交接"
		}
		result = append(result, anomaly)
	}

	region := detectAssetRegion(asset, ctx)
	if region.DepartmentID > 0 && asset.ResponsibleDepartmentID != nil {
		left := normalizeDepartmentIDForAnomaly(*asset.ResponsibleDepartmentID, ctx.normalizedDepartmentByID)
		right := normalizeDepartmentIDForAnomaly(region.DepartmentID, ctx.normalizedDepartmentByID)
		if left > 0 && right > 0 && left != right {
			result = append(result, assetAnomaly{
				Flag:  "region_department_mismatch",
				Label: "区域归属异常",
			})
		}
	}

	return result
}

func detectAssetRegion(asset model.ITAsset, ctx assetAnomalyContext) model.PersonnelRegion {
	prefixes := make([]string, 0, len(ctx.regionsByPrefix))
	for prefix := range ctx.regionsByPrefix {
		if trimmed := strings.TrimSpace(prefix); trimmed != "" {
			prefixes = append(prefixes, trimmed)
		}
	}
	if matched := extractAssetRegionPrefix(asset.AssetNo, prefixes); matched != "" {
		if region, ok := ctx.regionsByPrefix[matched]; ok {
			return region
		}
	}
	location := strings.TrimSpace(asset.Location)
	if location != "" {
		if region, ok := ctx.regionsByName[location]; ok {
			return region
		}
	}
	return model.PersonnelRegion{}
}

func extractAssetRegionPrefix(assetNo string, prefixes []string) string {
	trimmed := strings.TrimSpace(assetNo)
	if trimmed == "" || len(prefixes) == 0 {
		return ""
	}
	sort.Slice(prefixes, func(i, j int) bool {
		if len(prefixes[i]) == len(prefixes[j]) {
			return prefixes[i] < prefixes[j]
		}
		return len(prefixes[i]) > len(prefixes[j])
	})
	for _, prefix := range prefixes {
		if prefix != "" && strings.Contains(trimmed, prefix) {
			return prefix
		}
	}
	return ""
}

func normalizeDepartmentIDForAnomaly(deptID int64, cache map[int64]int64) int64 {
	if deptID <= 0 {
		return 0
	}
	if cache != nil {
		if normalized, ok := cache[deptID]; ok && normalized > 0 {
			return normalized
		}
	}
	if model.DB == nil {
		return deptID
	}
	normalized := deptID
	if ancestors, err := model.GetDepartmentAncestorIDs(deptID); err == nil && len(ancestors) >= 2 {
		normalized = ancestors[len(ancestors)-2]
	}
	if cache != nil {
		cache[deptID] = normalized
	}
	return normalized
}

func currentPrintOperator(c *gin.Context) (int64, string) {
	uid := middleware.GetCurrentUserID(c)
	name := ""
	if user, _ := middleware.GetCurrentUser(c); user != nil {
		name = strings.TrimSpace(user.RealName)
		if name == "" {
			name = strings.TrimSpace(user.Username)
		}
	}
	return uid, name
}

func loadPrintedRecordSet(printType string, recordIDs []string) (map[string]struct{}, error) {
	printed := make(map[string]struct{})
	recordMap, err := model.LoadPrintRecordMap(printType, recordIDs)
	if err != nil {
		return nil, err
	}
	for rid := range recordMap {
		printed[rid] = struct{}{}
	}
	return printed, nil
}

func assetChangeExportColumns() []assetExportField {
	cols := make([]assetExportField, 0, len(assetExportFieldsDefault)+2)
	cols = append(cols, assetExportFieldsDefault...)
	cols = append(cols,
		assetExportField{Key: "change_time", Label: "变更时间"},
		assetExportField{Key: "remark", Label: "变更内容"},
	)
	return cols
}

func assetChangeCompareFieldOptions() []model.LabelFieldSetting {
	fieldMap := model.AssetChangeFieldMap()
	opts := make([]model.LabelFieldSetting, 0, len(assetChangeCompareKeys))
	for _, key := range assetChangeCompareKeys {
		label := strings.TrimSpace(fieldMap[key])
		if label == "" {
			label = key
		}
		opts = append(opts, model.LabelFieldSetting{Key: key, Label: label})
	}
	return opts
}

// enrichOutboundRow 补全出库打印行缺失字段（从表单数据兜底）
func enrichOutboundRow(row AssetOutboundPrintRow) AssetOutboundPrintRow {
	fd := row.FormData
	if fd == nil {
		return row
	}

	getStr := func(m map[string]interface{}, key string) string {
		if v, ok := m[key]; ok {
			switch val := v.(type) {
			case string:
				return strings.TrimSpace(val)
			case float64:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case float32:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case int:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case int64:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		}
		return ""
	}

	// 顶层字段兜底
	if row.AssignerRole == "" {
		row.AssignerRole = getStr(fd, "assigner_role")
		if row.AssignerRole == "" {
			row.AssignerRole = getStr(fd, "assigner")
		}
	}
	if row.AssignerUser == "" {
		row.AssignerUser = getStr(fd, "assigner_user")
		if row.AssignerUser == "" {
			row.AssignerUser = getStr(fd, "assigner_name")
		}
	}
	if row.ConfirmMethod == "" {
		row.ConfirmMethod = getStr(fd, "confirm_method")
	}
	if row.ConfirmMethod == "" {
		row.ConfirmMethod = getStr(fd, "receive_confirm_method")
	}
	if row.PurchaseOrderNo == "" {
		row.PurchaseOrderNo = getStr(fd, "purchase_order_no")
	}
	if row.PurchaseOrderNo == "" {
		row.PurchaseOrderNo = getStr(fd, "purchase_order")
	}
	if row.AcceptanceOrderNo == "" {
		row.AcceptanceOrderNo = getStr(fd, "acceptance_order_no")
	}
	if row.AcceptanceOrderNo == "" {
		row.AcceptanceOrderNo = getStr(fd, "acceptance_order")
	}
	if row.Remark == "" {
		row.Remark = getStr(fd, "remark")
	}
	if row.Remark == "" {
		row.Remark = getStr(fd, "comment")
	}
	if row.ReceivedAt == "" {
		row.ReceivedAt = getStr(fd, "received_at")
	}
	if row.Location == "" {
		row.Location = getStr(fd, "location")
	}
	if row.Name == "" {
		row.Name = getStr(fd, "name")
		if row.Name == "" {
			row.Name = getStr(fd, "asset_name")
		}
	}
	if row.AssetNo == "" {
		row.AssetNo = getStr(fd, "asset_no")
		if row.AssetNo == "" {
			row.AssetNo = getStr(fd, "asset_code")
		}
	}
	if row.Model == "" {
		row.Model = getStr(fd, "model")
		if row.Model == "" {
			row.Model = getStr(fd, "spec")
		}
	}
	if row.Brand == "" {
		row.Brand = getStr(fd, "brand")
	}
	if row.SN == "" {
		row.SN = getStr(fd, "sn")
		if row.SN == "" {
			row.SN = getStr(fd, "serial_no")
		}
	}
	if row.Category == "" {
		row.Category = getStr(fd, "category")
	}
	if row.Quantity == 0 {
		if q, err := strconv.Atoi(getStr(fd, "quantity")); err == nil && q > 0 {
			row.Quantity = q
		}
	}

	// IT分配详情兜底（it_assign_details 列表）
	if details, ok := fd["it_assign_details"].([]interface{}); ok {
		for _, item := range details {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if row.AssignerRole == "" {
				row.AssignerRole = getStr(m, "assigner_role")
			}
			if row.AssignerUser == "" {
				row.AssignerUser = getStr(m, "assigner_user")
			}
			if row.ConfirmMethod == "" {
				row.ConfirmMethod = getStr(m, "confirm_method")
			}
			if row.Remark == "" {
				row.Remark = getStr(m, "remark")
			}
			if row.Location == "" {
				row.Location = getStr(m, "location")
			}
			if row.ReceivedAt == "" {
				row.ReceivedAt = getStr(m, "received_at")
			}
			if row.Name == "" {
				row.Name = getStr(m, "name")
				if row.Name == "" {
					row.Name = getStr(m, "asset_name")
				}
			}
			if row.AssetNo == "" {
				row.AssetNo = getStr(m, "asset_no")
				if row.AssetNo == "" {
					row.AssetNo = getStr(m, "asset_code")
				}
			}
			if row.Model == "" {
				row.Model = getStr(m, "model")
				if row.Model == "" {
					row.Model = getStr(m, "spec")
				}
			}
			if row.Brand == "" {
				row.Brand = getStr(m, "brand")
			}
			if row.SN == "" {
				row.SN = getStr(m, "sn")
				if row.SN == "" {
					row.SN = getStr(m, "serial_no")
				}
			}
			if row.Category == "" {
				row.Category = getStr(m, "category")
			}
			if row.Quantity == 0 {
				if q, err := strconv.Atoi(getStr(m, "quantity")); err == nil && q > 0 {
					row.Quantity = q
				}
			}
			// 优先使用第一条明细
			break
		}
	}

	// 资产领用详情兜底（asset_receive_details 列表）
	if details, ok := fd["asset_receive_details"].([]interface{}); ok {
		for _, item := range details {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if row.AssignerRole == "" {
				row.AssignerRole = getStr(m, "assigner_role")
			}
			if row.AssignerUser == "" {
				row.AssignerUser = getStr(m, "assigner_user")
			}
			if row.ConfirmMethod == "" {
				row.ConfirmMethod = getStr(m, "confirm_method")
			}
			if row.PurchaseOrderNo == "" {
				row.PurchaseOrderNo = getStr(m, "purchase_order_no")
			}
			if row.AcceptanceOrderNo == "" {
				row.AcceptanceOrderNo = getStr(m, "acceptance_order_no")
			}
			if row.Remark == "" {
				row.Remark = getStr(m, "remark")
			}
			if row.Location == "" {
				row.Location = getStr(m, "location")
			}
			if row.ReceivedAt == "" {
				row.ReceivedAt = getStr(m, "received_at")
			}
			if row.Name == "" {
				row.Name = getStr(m, "name")
				if row.Name == "" {
					row.Name = getStr(m, "asset_name")
				}
			}
			if row.AssetNo == "" {
				row.AssetNo = getStr(m, "asset_no")
				if row.AssetNo == "" {
					row.AssetNo = getStr(m, "asset_code")
				}
			}
			if row.Model == "" {
				row.Model = getStr(m, "model")
				if row.Model == "" {
					row.Model = getStr(m, "spec")
				}
			}
			if row.Brand == "" {
				row.Brand = getStr(m, "brand")
			}
			if row.SN == "" {
				row.SN = getStr(m, "sn")
				if row.SN == "" {
					row.SN = getStr(m, "serial_no")
				}
			}
			if row.Category == "" {
				row.Category = getStr(m, "category")
			}
			if row.Quantity == 0 {
				if q, err := strconv.Atoi(getStr(m, "quantity")); err == nil && q > 0 {
					row.Quantity = q
				}
			}
			// 优先使用第一条明细
			break
		}
	}

	return row
}

func allocationReturnConflict(db *gorm.DB, asset *model.ITAsset) (string, error) {
	if db == nil || asset == nil || asset.ID <= 0 {
		return "", nil
	}

	var workflow model.WorkflowInstance
	err := db.Select("id").
		Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeReturn, asset.ID, model.WorkflowStatusPending).
		Order("created_at ASC").
		First(&workflow).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	if err == nil {
		return fmt.Sprintf("资产正在回收流程#%s中，请先处理该流程后再分配", workflow.DisplayNo()), nil
	}
	if asset.Status == model.ITAssetStatusPendingReturn {
		return "资产正在回收处理中，请先完成或终止回收后再分配", nil
	}
	return "", nil
}

// AllocateBatch 批量分配资产（同一领用人/位置）
func (h *AssetHandler) AllocateBatch(c *gin.Context) {
	if !hasAssignPermission(c) {
		util.Forbidden(c, "无权限分配资产")
		return
	}

	scopedDeptIDs, scoped := getITEngineerScopedDepartmentIDs(c)
	scopeSet := map[int64]struct{}{}
	companyWideScope := false
	assignableScope := getAssignableUserScopeSetting()
	if scoped {
		for _, did := range scopedDeptIDs {
			if did <= 0 {
				continue
			}
			scopeSet[did] = struct{}{}
		}
		companyWideScope = hasCompanyWideAssetScope(scopedDeptIDs)
	}

	var req AllocateBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if len(req.AssetIDs) == 0 {
		util.BadRequest(c, "请至少选择一台资产")
		return
	}
	userID := req.UserID.Int64()
	if userID <= 0 {
		util.BadRequest(c, "请选择合法的领用人")
		return
	}
	location := strings.TrimSpace(req.Location)
	if location == "" {
		util.BadRequest(c, "请填写存放位置")
		return
	}
	if !enforceAssignableLocationScope(c, location) {
		return
	}
	ownership := normalizeOwnership(req.Ownership)

	// 去重资产ID
	assetIDSet := make(map[int64]struct{})
	assetIDs := make([]int64, 0, len(req.AssetIDs))
	for _, id := range req.AssetIDs {
		v := id.Int64()
		if v <= 0 {
			continue
		}
		if _, ok := assetIDSet[v]; ok {
			continue
		}
		assetIDSet[v] = struct{}{}
		assetIDs = append(assetIDs, v)
	}
	if len(assetIDs) == 0 {
		util.BadRequest(c, "未选择有效资产")
		return
	}

	// 加载目标用户及部门
	var targetUser model.User
	if err := model.DB.Preload("Department").First(&targetUser, userID).Error; err != nil {
		util.BadRequest(c, "指定的用户不存在")
		return
	}
	if targetUser.WeComDepartedAt != nil {
		util.BadRequest(c, "指定的用户已离职，请选择在职员工")
		return
	}
	deptID := req.DepartmentID.Int64()
	if deptID <= 0 {
		if resolvedDeptID, ok := resolveAssignableDepartmentIDForUser(&targetUser, scopedDeptIDs); ok {
			deptID = resolvedDeptID
		}
	}
	if deptID <= 0 {
		util.BadRequest(c, "该用户未分配部门，请先在用户管理中同步企业微信数据")
		return
	}
	if !userBelongsToDepartmentScope(targetUser.ID, targetUser.DepartmentID, []int64{deptID}) {
		util.BadRequest(c, "目标部门不属于指定用户")
		return
	}

	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeAssetReceive); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	// 批量处理
	tx := model.DB.Begin()
	var assets []model.ITAsset
	for _, aid := range assetIDs {
		var asset model.ITAsset
		if err := tx.First(&asset, aid).Error; err != nil {
			tx.Rollback()
			util.NotFound(c, fmt.Sprintf("资产不存在: %d", aid))
			return
		}
		hasPositionManager, isPositionManager, err := service.AssetAssignmentPositionAuthority(tx, asset.Location, operatorID)
		if err != nil {
			tx.Rollback()
			util.InternalError(c, "校验资产存放位置负责人失败: "+err.Error())
			return
		}
		if !canViewAllAssets(c) && hasPositionManager && !isPositionManager {
			tx.Rollback()
			util.Forbidden(c, "仅允许操作自己负责存放位置的资产")
			return
		}
		if !hasPositionManager && !canViewAllAssets(c) {
			if !enforceAssignableTargetUserScope(c, &targetUser) {
				tx.Rollback()
				return
			}
			if scoped && assignableScope == "department" {
				if _, ok := scopeSet[deptID]; !ok {
					tx.Rollback()
					util.Forbidden(c, "仅允许分配本部门资产")
					return
				}
			}
			if scoped && !companyWideScope && !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
				tx.Rollback()
				util.Forbidden(c, "仅允许操作被管理部门人员资产")
				return
			}
		}
		if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
			if !assetBelongsToScopedLocations(scopedLocations, &asset) && !locationMatchesScopedNames(location, scopedLocations) {
				tx.Rollback()
				util.Forbidden(c, "仅允许操作自己负责存放位置的资产")
				return
			}
		}
		if asset.Status == model.ITAssetStatusScrapped || asset.Status == model.ITAssetStatusDisposed {
			tx.Rollback()
			util.BadRequest(c, fmt.Sprintf("资产已报废，不能分配: %s", asset.AssetNo))
			return
		}
		if asset.Status == model.ITAssetStatusMaintenance {
			tx.Rollback()
			util.BadRequest(c, fmt.Sprintf("资产维修中，不能分配: %s", asset.AssetNo))
			return
		}
		if message, operationErr := allocationReturnConflict(tx, &asset); operationErr != nil {
			tx.Rollback()
			util.InternalError(c, "校验资产回收流程失败: "+operationErr.Error())
			return
		} else if message != "" {
			tx.Rollback()
			util.BadRequest(c, fmt.Sprintf("%s：%s", asset.AssetNo, message))
			return
		}

		fromUserID := asset.ResponsibleUserID
		fromDeptID := asset.ResponsibleDepartmentID

		// 若在用或待领用，记录取消/强制回收流水；待归还资产已在前置校验中阻断。
		if asset.Status == model.ITAssetStatusInUse || asset.Status == model.ITAssetStatusPendingAccept {
			var recallReason, recallRemark string
			if asset.Status == model.ITAssetStatusPendingAccept {
				// 待领用：原领用人信息在 PendingUserID/PendingDepartmentID 上
				fromUserID = asset.PendingUserID
				fromDeptID = asset.PendingDepartmentID
				recallReason = "取消领用（重新分配）"
				recallRemark = "批量分配：资产待领用状态被重新分配，原领用记录取消"
			} else {
				recallReason = "强制回收（重新分配）"
				recallRemark = "批量分配强制回收"
			}
			recallFlow := model.ITAssetFlow{
				ID:         util.GenerateID(),
				AssetID:    asset.ID,
				FlowType:   model.ITFlowTypeReturn,
				FromUserID: fromUserID,
				FromDeptID: fromDeptID,
				OperatorID: operatorID,
				Reason:     recallReason,
				Remark:     recallRemark,
			}
			tx.Create(&recallFlow)
			if asset.Status == model.ITAssetStatusPendingAccept {
				asset.PendingUserID = nil
				asset.PendingDepartmentID = nil
				asset.PendingLocation = ""
			} else {
				asset.ResponsibleUserID = nil
				asset.ResponsibleDepartmentID = nil
				asset.ReturnRequestedByID = nil
				asset.ReturnRequestRemark = ""
				asset.ReturnRequestedAt = nil
			}
		}

		asset.PendingUserID = &userID
		asset.PendingDepartmentID = &deptID
		asset.PendingLocation = location
		asset.Status = model.ITAssetStatusPendingAccept
		asset.Ownership = ownership
		if operationErr := tx.Save(&asset).Error; operationErr != nil {
			tx.Rollback()
			util.InternalError(c, "分配资产失败: "+operationErr.Error())
			return
		}

		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   model.ITFlowTypeOutbound,
			FromUserID: fromUserID,
			ToUserID:   &userID,
			FromDeptID: fromDeptID,
			ToDeptID:   &deptID,
			OperatorID: operatorID,
			Reason:     "批量资产分配",
			Remark:     req.Remark,
		}
		tx.Create(&flow)

		// 创建资产领用工作流（asset_receive），便于出库打印列表识别
		wfID, err := model.GenerateWorkflowID(tx)
		if err == nil {
			totalSteps, pendingStep, pendingRole, firstStepRole := assetReceiveWorkflowMeta()
			workflowCurrentStep := pendingStep
			workflowCurrentRole := pendingRole
			if workflowCurrentStep > totalSteps {
				workflowCurrentStep = totalSteps
			}
			if strings.TrimSpace(workflowCurrentRole) == "" {
				workflowCurrentRole = model.RoleEmployee
			}
			workflow := model.WorkflowInstance{
				ID:           wfID,
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeAssetReceive,
				BusinessID:   asset.ID,
				CurrentStep:  workflowCurrentStep,
				TotalSteps:   totalSteps,
				CurrentRole:  workflowCurrentRole,
				Status:       model.WorkflowStatusPending,
				InitiatorID:  operatorID,
				FormData: model.FormData{
					"asset_id":           asset.ID,
					"asset_no":           asset.AssetNo,
					"asset_name":         asset.Name,
					"asset_model":        asset.Model,
					"asset_brand":        asset.Brand,
					"asset_sn":           asset.SN,
					"asset_category":     asset.Category,
					"asset_location":     asset.Location,
					"pending_user_id":    userID,
					"pending_department": deptID,
					"pending_location":   location,
					"asset_ownership":    ownership,
				},
			}
			if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
				tx.Rollback()
				util.BadRequest(c, err.Error())
				return
			}
			model.SetWorkflowCurrentStep(&workflow, workflowCurrentStep)
			workflowCurrentStep = workflow.CurrentStep
			if err := tx.Create(&workflow).Error; err == nil && workflowCurrentStep > 1 {
				stepRole := strings.TrimSpace(firstStepRole)
				if stepRole == "" {
					stepRole = model.RoleITEngineer
				}
				step := model.WorkflowStep{
					ID:         util.GenerateID(),
					InstanceID: workflow.ID,
					StepNo:     1,
					Role:       stepRole,
					HandlerID:  &operatorID,
					Action:     model.StepActionApprove,
					Comment:    "批量分配发起",
					HandledAt:  func() *time.Time { t := time.Now(); return &t }(),
				}
				tx.Create(&step)
			}
		}

		assets = append(assets, asset)
	}

	if err := tx.Commit().Error; err != nil {
		util.InternalError(c, "提交失败: "+err.Error())
		return
	}

	// 创建批量事件
	batchEventID := ""
	if len(assets) > 0 {
		if id, err := createBatchReceiveEvent(userID, assetIDs); err == nil {
			batchEventID = id
		}
	}

	// 通知（批量卡片）
	if notifier := service.GetTodoNotifier(); notifier != nil {
		assetPtrs := make([]*model.ITAsset, 0, len(assets))
		for i := range assets {
			assetCopy := assets[i]
			assetCopy.ResponsibleUserID = &userID
			assetPtrs = append(assetPtrs, &assetCopy)
		}
		go notifier.NotifyAssetsAssignedBatch(context.Background(), assetPtrs, batchEventID)
	}

	util.SuccessWithMessage(c, fmt.Sprintf("已提交批量分配，共 %d 件，等待对方确认", len(assets)), gin.H{"batch_event_id": batchEventID})
}

// createBatchReceiveEvent 创建批量领用事件，返回事件ID
func createBatchReceiveEvent(targetUserID int64, assetIDs []int64) (string, error) {
	if targetUserID == 0 || len(assetIDs) == 0 {
		return "", fmt.Errorf("invalid batch event params")
	}
	buf, _ := json.Marshal(assetIDs)
	now := time.Now()
	rn := rand.Intn(10000)
	eventID := fmt.Sprintf("%s%04d", now.Format("20060102150405"), rn)
	record := model.AssetReceiveBatchEvent{
		EventID:      eventID,
		TargetUserID: targetUserID,
		AssetIDs:     string(buf),
		ExpiresAt:    now.Add(24 * time.Hour),
	}
	if err := model.DB.Create(&record).Error; err != nil {
		return "", err
	}
	return eventID, nil
}

func normalizeOwnership(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case model.ITAssetOwnershipPersonal:
		return model.ITAssetOwnershipPersonal
	default:
		return model.ITAssetOwnershipPublic
	}
}

func applyWorkflowDateRangeFilter(query *gorm.DB, column string, start string, end string) *gorm.DB {
	if query == nil {
		return query
	}

	const (
		dateLayout     = "2006-01-02"
		dateTimeLayout = "2006-01-02 15:04:05"
	)
	if s := strings.TrimSpace(start); s != "" {
		if startAt, err := time.ParseInLocation(dateLayout, s, time.Local); err == nil {
			query = query.Where(
				fmt.Sprintf("datetime(%s) >= datetime(?)", column),
				startAt.Format(dateTimeLayout),
			)
		}
	}
	if e := strings.TrimSpace(end); e != "" {
		if endAt, err := time.ParseInLocation(dateLayout, e, time.Local); err == nil {
			query = query.Where(
				fmt.Sprintf("datetime(%s) < datetime(?)", column),
				endAt.AddDate(0, 0, 1).Format(dateTimeLayout),
			)
		}
	}

	return query
}

func acceptancePurchaseGroupKey(row AcceptancePrintRow) string {
	candidates := []string{
		strings.TrimSpace(row.PurchaseRequestNo),
		formDataString(row.FormData, "purchase_request_no"),
		formDataArrayFirstString(row.FormData, "asset_list", "purchase_request_no"),
		formDataArrayFirstString(row.FormData, "asset_receive_details", "purchase_request_no"),
		formDataString(row.FormData, "purchase_order_no"),
		strings.TrimSpace(row.WorkflowNo),
		strings.TrimSpace(row.ID),
	}
	for _, candidate := range candidates {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func workflowBatchPrefix(workflowID string) string {
	trimmed := strings.TrimSpace(workflowID)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) >= 12 {
		return trimmed[:12]
	}
	return trimmed
}

func acceptanceBatchGroupKeyForWorkflow(row AcceptancePrintRow, workflowID string) string {
	trimmedWorkflowID := strings.TrimSpace(workflowID)
	if trimmedWorkflowID == "" {
		trimmedWorkflowID = strings.TrimSpace(row.WorkflowNo)
	}
	prefix := workflowBatchPrefix(trimmedWorkflowID)
	purchaseKey := strings.TrimSpace(acceptancePurchaseGroupKey(row))
	if purchaseKey == "" {
		if prefix != "" {
			return prefix
		}
		return trimmedWorkflowID
	}
	if prefix == "" {
		return purchaseKey
	}
	return prefix + "|" + purchaseKey
}

func acceptanceBatchGroupKey(row AcceptancePrintRow) string {
	workflowID, _ := splitWorkflowDetailID(row.ID)
	return acceptanceBatchGroupKeyForWorkflow(row, workflowID)
}

// ListAssetOutboundPrint 列出固定资产出库可打印列表（基于资产分配流程）
func (h *AssetHandler) ListAssetOutboundPrint(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	status := strings.TrimSpace(c.DefaultQuery("status", "pending"))
	keyword := strings.TrimSpace(c.DefaultQuery("keyword", ""))
	start := strings.TrimSpace(c.Query("start"))
	end := strings.TrimSpace(c.Query("end"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	completedStatuses := []string{model.WorkflowStatusApproved, model.WorkflowStatusCompleted}

	query := model.DB.Table("workflow_instances wi").
		Select(`wi.id as id, wi.id as workflow_no, wi.id as receive_workflow_no, a.asset_no, a.name, a.category, a.model, a.brand, a.sn,
			a.location, d.name as responsible_department, COALESCE(NULLIF(TRIM(u.real_name), ''), u.username, '') as responsible_user,
			(SELECT COALESCE(NULLIF(TRIM(s.role), ''), '') FROM workflow_steps s WHERE s.instance_id = wi.id AND s.step_no = 0 ORDER BY s.handled_at DESC LIMIT 1) as assigner_role,
			(SELECT COALESCE(NULLIF(TRIM(u2.real_name), ''), u2.username, '') FROM workflow_steps s LEFT JOIN users u2 ON u2.id = s.handler_id WHERE s.instance_id = wi.id AND s.step_no = 0 ORDER BY s.handled_at DESC LIMIT 1) as assigner_user,
			(SELECT COALESCE(NULLIF(TRIM(u6.real_name), ''), u6.username, '') FROM workflow_steps s LEFT JOIN users u6 ON u6.id = s.handler_id WHERE s.instance_id = wi.id AND s.step_no = 1 ORDER BY s.handled_at DESC LIMIT 1) as dispatch_handler,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.step_no = 1 ORDER BY s.handled_at DESC LIMIT 1) as dispatch_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(u3.real_name), ''), u3.username, '') FROM workflow_steps s LEFT JOIN users u3 ON u3.id = s.handler_id WHERE s.instance_id = wi.id AND s.role = 'asset_admin' ORDER BY s.handled_at DESC LIMIT 1) as asset_admin_handler,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.role = 'asset_admin' ORDER BY s.handled_at DESC LIMIT 1) as asset_admin_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(u4.real_name), ''), u4.username, '') FROM workflow_steps s LEFT JOIN users u4 ON u4.id = s.handler_id WHERE s.instance_id = wi.id AND s.role = 'it_engineer' ORDER BY s.handled_at DESC LIMIT 1) as it_handler,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.role = 'it_engineer' ORDER BY s.handled_at DESC LIMIT 1) as it_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(u5.real_name), ''), u5.username, '') FROM workflow_steps s LEFT JOIN users u5 ON u5.id = s.handler_id WHERE s.instance_id = wi.id AND s.role = 'employee' ORDER BY s.handled_at DESC LIMIT 1) as receiver_confirm,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.role = 'employee' ORDER BY s.handled_at DESC LIMIT 1) as receiver_confirmed_at,
			strftime('%Y-%m-%d %H:%M', wi.updated_at) as received_at, '' as confirm_method, a.purchase_order_no, '' as acceptance_order_no, '' as remark, 1 as quantity,
			wi.form_data as form_data`).
		Joins("LEFT JOIN it_assets a ON a.id = wi.business_id").
		Joins("LEFT JOIN departments d ON d.id = a.responsible_department_id").
		Joins("LEFT JOIN users u ON u.id = a.responsible_user_id").
		Where("wi.business_type = ?", model.BusinessTypeAssetReceive).
		Where("wi.status IN ?", completedStatuses).
		Where(`NOT EXISTS (
			SELECT 1 FROM workflow_instances wi_prev
			WHERE wi_prev.business_type = ?
				AND wi_prev.business_id = wi.business_id
				AND wi_prev.status IN ?
				AND (wi_prev.created_at < wi.created_at OR (wi_prev.created_at = wi.created_at AND wi_prev.id < wi.id))
		)`, model.BusinessTypeAssetReceive, completedStatuses)

	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("wi.id LIKE ? OR a.asset_no LIKE ? OR a.name LIKE ?", like, like, like)
	}
	query = applyWorkflowDateRangeFilter(query, "wi.updated_at", start, end)

	var rows []AssetOutboundPrintRow
	query.Order("wi.updated_at DESC").Scan(&rows)
	for i := range rows {
		rows[i] = enrichOutboundRow(rows[i])
		rows[i].CategoryLabel = acceptanceCategoryLabel(rows[i].Category)
	}

	rowIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		id := strings.TrimSpace(row.ID)
		if id != "" {
			rowIDs = append(rowIDs, id)
		}
	}
	printedSet, err := loadPrintedRecordSet(model.PrintTypeAssetOutbound, rowIDs)
	if err != nil {
		util.InternalError(c, "加载打印状态失败: "+err.Error())
		return
	}
	for i := range rows {
		_, rows[i].Printed = printedSet[strings.TrimSpace(rows[i].ID)]
	}

	var filtered []AssetOutboundPrintRow
	switch status {
	case "printed":
		filteredRows := make([]AssetOutboundPrintRow, 0, len(rows))
		for _, row := range rows {
			if row.Printed {
				filteredRows = append(filteredRows, row)
			}
		}
		filtered = filteredRows
	case "pending":
		filteredRows := make([]AssetOutboundPrintRow, 0, len(rows))
		for _, row := range rows {
			if !row.Printed {
				filteredRows = append(filteredRows, row)
			}
		}
		filtered = filteredRows
	case "":
		filtered = rows
	default:
		filtered = []AssetOutboundPrintRow{}
	}

	total := int64(len(filtered))
	startIdx := (page - 1) * pageSize
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	endIdx := startIdx + pageSize
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	items := filtered[startIdx:endIdx]

	totalPages := 1
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(pageSize)))
	}

	util.Success(c, gin.H{
		"items":       items,
		"total":       total,
		"total_pages": totalPages,
	})
}

// ExportAssetOutboundPrint 生成出库单 PDF
func (h *AssetHandler) ExportAssetOutboundPrint(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		util.BadRequest(c, "请选择要打印的出库单")
		return
	}

	var rows []AssetOutboundPrintRow
	completedStatuses := []string{model.WorkflowStatusApproved, model.WorkflowStatusCompleted}
	model.DB.Table("workflow_instances wi").
		Select(`wi.id as id, wi.id as workflow_no, wi.id as receive_workflow_no, a.asset_no, a.name, a.category, a.model, a.brand, a.sn,
			a.location, d.name as responsible_department, COALESCE(NULLIF(TRIM(u.real_name), ''), u.username, '') as responsible_user,
			(SELECT COALESCE(NULLIF(TRIM(s.role), ''), '') FROM workflow_steps s WHERE s.instance_id = wi.id AND s.step_no = 0 ORDER BY s.handled_at DESC LIMIT 1) as assigner_role,
			(SELECT COALESCE(NULLIF(TRIM(u2.real_name), ''), u2.username, '') FROM workflow_steps s LEFT JOIN users u2 ON u2.id = s.handler_id WHERE s.instance_id = wi.id AND s.step_no = 0 ORDER BY s.handled_at DESC LIMIT 1) as assigner_user,
			(SELECT COALESCE(NULLIF(TRIM(u6.real_name), ''), u6.username, '') FROM workflow_steps s LEFT JOIN users u6 ON u6.id = s.handler_id WHERE s.instance_id = wi.id AND s.step_no = 1 ORDER BY s.handled_at DESC LIMIT 1) as dispatch_handler,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.step_no = 1 ORDER BY s.handled_at DESC LIMIT 1) as dispatch_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(u3.real_name), ''), u3.username, '') FROM workflow_steps s LEFT JOIN users u3 ON u3.id = s.handler_id WHERE s.instance_id = wi.id AND s.role = 'asset_admin' ORDER BY s.handled_at DESC LIMIT 1) as asset_admin_handler,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.role = 'asset_admin' ORDER BY s.handled_at DESC LIMIT 1) as asset_admin_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(u4.real_name), ''), u4.username, '') FROM workflow_steps s LEFT JOIN users u4 ON u4.id = s.handler_id WHERE s.instance_id = wi.id AND s.role = 'it_engineer' ORDER BY s.handled_at DESC LIMIT 1) as it_handler,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.role = 'it_engineer' ORDER BY s.handled_at DESC LIMIT 1) as it_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(u5.real_name), ''), u5.username, '') FROM workflow_steps s LEFT JOIN users u5 ON u5.id = s.handler_id WHERE s.instance_id = wi.id AND s.role = 'employee' ORDER BY s.handled_at DESC LIMIT 1) as receiver_confirm,
			(SELECT s.handled_at FROM workflow_steps s WHERE s.instance_id = wi.id AND s.role = 'employee' ORDER BY s.handled_at DESC LIMIT 1) as receiver_confirmed_at,
			strftime('%Y-%m-%d %H:%M', wi.updated_at) as received_at, '' as confirm_method, a.purchase_order_no, '' as acceptance_order_no, '' as remark, 1 as quantity,
			wi.form_data as form_data`).
		Joins("LEFT JOIN it_assets a ON a.id = wi.business_id").
		Joins("LEFT JOIN departments d ON d.id = a.responsible_department_id").
		Joins("LEFT JOIN users u ON u.id = a.responsible_user_id").
		Where("wi.business_type = ?", model.BusinessTypeAssetReceive).
		Where("wi.status IN ?", completedStatuses).
		Where(`NOT EXISTS (
			SELECT 1 FROM workflow_instances wi_prev
			WHERE wi_prev.business_type = ?
				AND wi_prev.business_id = wi.business_id
				AND wi_prev.status IN ?
				AND (wi_prev.created_at < wi.created_at OR (wi_prev.created_at = wi.created_at AND wi_prev.id < wi.id))
		)`, model.BusinessTypeAssetReceive, completedStatuses).
		Where("wi.id IN ?", req.IDs).
		Scan(&rows)

	if len(rows) == 0 {
		util.BadRequest(c, "未找到可打印的记录")
		return
	}

	tpl := model.DefaultAssetOutboundTemplate()
	if err := model.GetJSONSetting(model.SettingPrintAssetOutboundTemplate, &tpl); err != nil {
		logger.Error("ExportAssetOutboundPrint: load template failed:, use default", "error", err)

	}
	if model.IsLegacyAssetOutboundTemplate(tpl) {
		tpl = model.DefaultAssetOutboundTemplate()
	}
	tpl = model.NormalizeLabelTemplateWithDefaults(tpl, model.AcceptanceDefaultPage)
	tpl = sanitizePrintTemplateForPDF(tpl)
	page := tpl.Page
	leftMargin := 8.0
	topMargin := 8.0
	if page.Width <= leftMargin*2 {
		leftMargin = math.Max(2, page.Width/12)
	}
	if page.Height <= topMargin*2 {
		topMargin = math.Max(2, page.Height/12)
	}

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		OrientationStr: "P",
		UnitStr:        "mm",
		Size:           gofpdf.SizeType{Wd: page.Width, Ht: page.Height},
	})
	pdf.SetMargins(leftMargin, topMargin, leftMargin)
	pdf.SetAutoPageBreak(false, 0)

	fontName := "sourcehansans"
	fontLoaded := false
	if data, err := web.FS.ReadFile("static/fonts/SourceHanSansSC-Regular.otf"); err == nil {
		pdf.AddUTF8FontFromBytes(fontName, "", data)
		if err := pdf.Error(); err == nil {
			fontLoaded = true
		} else {
			pdf.SetError(nil)
		}
	}
	if !fontLoaded {
		candidates := []string{
			filepath.Join(".", "web", "static", "fonts", "SourceHanSansSC-Regular.otf"),
		}
		if exe, err := os.Executable(); err == nil {
			exeDir := filepath.Dir(exe)
			candidates = append([]string{filepath.Join(exeDir, "web", "static", "fonts", "SourceHanSansSC-Regular.otf")}, candidates...)
		}
		for _, fp := range candidates {
			// #nosec G304 -- candidates point at app-bundled static font directory.
			data, err := os.ReadFile(fp)
			if err != nil {
				continue
			}
			pdf.AddUTF8FontFromBytes(fontName, "", data)
			if err := pdf.Error(); err != nil {
				pdf.SetError(nil)
				continue
			}
			fontLoaded = true
			break
		}
	}
	if !fontLoaded {
		fontName = "Helvetica"
		pdf.SetError(nil)
	}

	for i := range rows {
		rows[i] = enrichOutboundRow(rows[i])
		row := rows[i]
		// 为明细表预留空间（单资产也展示明细表）
		detailReserved := 0.0
		detailRows := []AssetOutboundPrintRow{row}
		if len(detailRows) > 0 {
			// header + rows (8mm per row) + spacing
			detailReserved = float64(len(detailRows)+1)*8 + 6
		}

		pdf.AddPage()
		pdf.SetFont(fontName, "", 11)
		if err := pdf.Error(); err != nil {
			pdf.SetError(nil)
			pdf.SetFont("Helvetica", "", 11)
			fontName = "Helvetica"
		}

		grid := tpl.Grid
		gridLeft := leftMargin
		gridTop := topMargin
		gridWidth := page.Width - leftMargin*2
		gridHeight := page.Height - topMargin*2 - detailReserved
		if gridHeight < page.Height*0.35 {
			gridHeight = page.Height * 0.35
		}
		if grid.Rows > 0 && grid.Cols > 0 {
			rowH := gridHeight / float64(grid.Rows)
			colW := gridWidth / float64(grid.Cols)

			borderMode := strings.ToLower(strings.TrimSpace(tpl.Border))
			if borderMode == "all" || borderMode == "outer" {
				pdf.Rect(gridLeft, gridTop, gridWidth, gridHeight, "D")
			}
			for r := 0; r < grid.Rows; r++ {
				for cIdx := 0; cIdx < grid.Cols; cIdx++ {
					cell := grid.Cells[r][cIdx]
					if cell.Hidden || strings.EqualFold(cell.Type, "empty") {
						continue
					}
					x := gridLeft + float64(cIdx)*colW
					y := gridTop + float64(r)*rowH
					w := colW * float64(maxInt(cell.ColSpan, 1))
					h := rowH * float64(maxInt(cell.RowSpan, 1))
					if borderMode != "none" {
						pdf.Rect(x, y, w, h, "D")
					}
					switch strings.ToLower(strings.TrimSpace(cell.Type)) {
					case "field":
						setPDFCellFont(pdf, fontName, cell, 11)
						val := formatOutboundField(row, cell.Key)
						label := strings.TrimSpace(cell.Label)
						if label == "" {
							label = formatAcceptanceLabel(cell.Key)
						}
						content := strings.TrimSpace(fmt.Sprintf("%s：%s", label, val))
						drawPDFCellText(pdf, x, y, w, h, content, alignToPDF(cell.Align), cell.Bold)
					case "text":
						setPDFCellFont(pdf, fontName, cell, 11)
						text := strings.TrimSpace(cell.Label)
						drawPDFCellText(pdf, x, y, w, h, text, alignToPDF(cell.Align), cell.Bold)
					}
				}
			}
		}

		// 明细表（表尾）
		if len(detailRows) > 0 {
			headerY := gridTop + gridHeight + 4
			colWidths := []float64{
				gridWidth * 0.16, // 资产编号
				gridWidth * 0.24, // 资产名称
				gridWidth * 0.20, // 规格型号
				gridWidth * 0.16, // 品牌
				gridWidth * 0.14, // 数量
				gridWidth * 0.10, // 序号
			}
			colX := make([]float64, len(colWidths))
			curX := gridLeft
			for i := range colWidths {
				colX[i] = curX
				curX += colWidths[i]
			}

			pdf.SetFont(fontName, "", 10)
			rowHeight := 8.0
			titles := []string{"资产编号", "资产名称", "规格型号", "品牌", "数量", "序号"}
			for idx, title := range titles {
				x := colX[idx]
				w := colWidths[idx]
				pdf.Rect(x, headerY, w, rowHeight, "D")
				pdf.SetXY(x, headerY)
				pdf.CellFormat(w, rowHeight, title, "", 0, "C", false, 0, "")
			}
			y := headerY + rowHeight
			for idx, d := range detailRows {
				cells := []string{
					strings.TrimSpace(d.AssetNo),
					strings.TrimSpace(d.Name),
					strings.TrimSpace(d.Model),
					strings.TrimSpace(d.Brand),
					fmt.Sprintf("%d", func(q int) int {
						if q == 0 {
							return 1
						}
						return q
					}(d.Quantity)),
					fmt.Sprintf("%d", idx+1),
				}
				for cIdx, content := range cells {
					x := colX[cIdx]
					w := colWidths[cIdx]
					pdf.Rect(x, y, w, rowHeight, "D")
					align := "L"
					maxLines := 1
					if cIdx <= 3 {
						maxLines = 2
					}
					if cIdx >= len(cells)-2 {
						align = "C"
					}
					drawPDFCellTextWithMaxLines(pdf, x, y, w, rowHeight, strings.TrimSpace(content), align, false, maxLines)
				}
				y += rowHeight
			}
			pdf.SetFont(fontName, "", 11)
		}

		if i < len(rows)-1 {
			pdf.Ln(4)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		util.InternalError(c, "生成 PDF 失败: "+err.Error())
		return
	}
	uid, uname := currentPrintOperator(c)
	if err := model.UpsertPrintRecords(model.PrintTypeAssetOutbound, req.IDs, uid, uname); err != nil {
		util.InternalError(c, "保存打印记录失败: "+err.Error())
		return
	}

	filename := url.QueryEscape("固定资产出库单.pdf")
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", filename))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

func formatAcceptanceField(row AcceptancePrintRow, key string) string {
	getFromFD := func(fd model.FormData, k string) string {
		if fd == nil {
			return ""
		}
		if v, ok := fd[k]; ok {
			switch val := v.(type) {
			case string:
				return strings.TrimSpace(val)
			case float64:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case float32:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case int:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case int64:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		}
		return ""
	}

	switch key {
	case "workflow_no":
		return safeStr(row.WorkflowNo)
	case "accept_workflow_no":
		if v := safeStr(row.AcceptWorkflowNo); v != "" {
			return v
		}
		return safeStr(row.WorkflowNo)
	case "purchase_handler":
		return safeStr(row.PurchaseHandler)
	case "purchase_handled_at":
		return formatYMD(row.PurchaseHandledAt)
	case "purchase_comment":
		return safeStr(row.PurchaseComment)
	case "accept_handler":
		if v := getFromFD(row.FormData, "accept_handler"); v != "" {
			return v
		}
		if v := safeStr(row.PurchaseHandler); v != "" {
			return v
		}
		return safeStr(row.AssetAdminHandler)
	case "accept_handled_at":
		if v := getFromFD(row.FormData, "accept_handled_at"); v != "" {
			return formatYMD(v)
		}
		if v := formatYMD(row.PurchaseHandledAt); v != "" {
			return v
		}
		return formatYMD(row.AssetAdminHandledAt)
	case "asset_admin_handler", "asset_handler":
		return safeStr(row.AssetAdminHandler)
	case "asset_admin_handled_at", "asset_handled_at":
		return formatYMD(row.AssetAdminHandledAt)
	case "asset_admin_comment":
		return safeStr(row.AssetAdminComment)
	case "it_handler":
		return safeStr(row.ITHandler)
	case "it_handled_at":
		return formatYMD(row.ITHandledAt)
	case "it_comment":
		return safeStr(row.ITComment)
	case "finance_handler":
		return safeStr(row.FinanceHandler)
	case "finance_handled_at":
		return formatYMD(row.FinanceHandledAt)
	case "finance_comment":
		return safeStr(row.FinanceComment)
	case "finish_time":
		return safeStr(row.FinishTime)
	case "accept_content":
		return safeStr(row.AcceptContent)
	case "asset_name", "name", "asset":
		return safeStr(row.AssetName)
	case "asset_code", "asset_no":
		if v := safeStr(row.AssetCode); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "asset_no", "asset_code"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "asset_no", "asset_code"); v != "" {
			return v
		}
		return safeStr(row.AssetCode)
	case "model", "asset_model", "device_model":
		if v := safeStr(row.Model); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "model", "asset_model", "device_model"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "model", "asset_model", "device_model"); v != "" {
			return v
		}
		return safeStr(row.Model)
	case "brand":
		if v := safeStr(row.Brand); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "brand"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "brand"); v != "" {
			return v
		}
		return formDataString(row.FormData, "brand")
	case "category", "asset_category", "device_category":
		if v := safeStr(row.Category); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "category", "asset_category", "device_category"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "category", "asset_category", "device_category"); v != "" {
			return acceptanceCategoryLabel(v)
		}
		return safeStr(row.Category)
	case "category_label":
		return acceptanceCategoryLabel(row.Category)
	case "sn", "factory_no", "serial_no", "serial_number", "device_sn":
		if v := safeStr(row.SN); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "sn", "factory_no", "serial_no", "serial_number", "device_sn"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "sn", "factory_no", "serial_no", "serial_number", "device_sn"); v != "" {
			return v
		}
		return formDataString(row.FormData, "sn", "factory_no", "serial_no", "serial_number", "device_sn")
	case "finance_asset_no":
		if v := safeStr(row.FinanceAssetNo); v != "" {
			return v
		}
		if v := getFromFD(row.FormData, "finance_asset_no"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "finance_asset_no"); v != "" {
			return v
		}
		return formDataArrayFirstString(row.FormData, "asset_list", "finance_asset_no")
	case "invoice_no":
		if v := safeStr(row.InvoiceNo); v != "" {
			return v
		}
		if v := getFromFD(row.FormData, "invoice_no"); v != "" {
			return v
		}
		if v := getFromFD(row.FormData, "invoice_number"); v != "" {
			return v
		}
		return formDataArrayFirstString(row.FormData, "asset_list", "invoice_no", "invoice_number")
	case "warranty_end_date":
		if v := safeStr(row.WarrantyEndDate); v != "" {
			return formatYMD(v)
		}
		if v := getFromFD(row.FormData, "warranty_end_date"); v != "" {
			return formatYMD(v)
		}
		return formatYMD(formDataArrayFirstString(row.FormData, "asset_list", "warranty_end_date"))
	case "price", "unit_price", "purchase_price":
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "price", "unit_price", "purchase_price"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f == 0 {
					return ""
				}
				return fmt.Sprintf("%.2f", f)
			}
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "price", "unit_price", "purchase_price"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f == 0 {
					return ""
				}
				return fmt.Sprintf("%.2f", f)
			}
			return v
		}
		if v := getFromFD(row.FormData, "price"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f == 0 {
					return ""
				}
				return fmt.Sprintf("%.2f", f)
			}
			return v
		}
		return ""
	case "accept_date", "accepted_at":
		return safeStr(row.AcceptedAt)
	case "quantity":
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "quantity"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "quantity"); v != "" {
			return v
		}
		return "1"
	case "remark":
		if v := formDataArrayFirstString(row.FormData, "asset_receive_details", "remark"); v != "" {
			return v
		}
		if v := formDataArrayFirstString(row.FormData, "asset_list", "remark"); v != "" {
			return v
		}
		return ""
	case "check_appearance", "check_attachment", "check_config", "check_safety", "check_aftersale", "check_function", "check_performance", "check_compatibility", "check_other":
		return getFromFD(row.FormData, key)
	case "contract_no":
		if v := safeStr(row.ContractNo); v != "" {
			return v
		}
		if v := getFromFD(row.FormData, "contract_no"); v != "" {
			return v
		}
		return getFromFD(row.FormData, "contract_name")
	case "purchase_request_no":
		if v := safeStr(row.PurchaseRequestNo); v != "" {
			return v
		}
		if v := getFromFD(row.FormData, "purchase_request_no"); v != "" {
			return v
		}
		return formDataArrayFirstString(row.FormData, "asset_list", "purchase_request_no")
	case "contract_name", "purchase_order_no", "supplier", "supplier_address", "supplier_contact", "supplier_phone", "accept_unit_name", "purchase_user", "initiator", "accept_user":
		if v := getFromFD(row.FormData, key); v != "" {
			return v
		}
		return ""
	case "asset_info_line", "asset_info":
		return formatAcceptanceAssetInfoLine(row)
	default:
		if v := getFromFD(row.FormData, key); v != "" {
			return v
		}
		return ""
	}
}

func formatAcceptanceAssetInfoLine(row AcceptancePrintRow) string {
	parts := make([]string, 0, 6)
	for _, key := range []string{"asset_no", "category_label", "model", "sn", "brand", "warranty_end_date"} {
		if v := strings.TrimSpace(formatAcceptanceField(row, key)); v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " - ")
}

// formatMultipleAssetsField 格式化多个资产的字段信息，用于在转固单上显示多行资产详情
func formatMultipleAssetsField(rows []AcceptancePrintRow, key string) string {
	if len(rows) == 0 {
		return ""
	}
	normKey := strings.ToLower(strings.TrimSpace(key))
	if len(rows) == 1 && !isAcceptanceAggregatedAssetLineField(normKey) {
		return formatAcceptanceField(rows[0], key)
	}
	var lines []string
	if isAcceptanceAggregatedAssetLineField(normKey) {
		for i, row := range rows {
			line := strings.TrimSpace(formatAcceptanceAssetInfoLine(row))
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, line))
		}
		for i := len(lines); i < 6; i++ {
			lines = append(lines, fmt.Sprintf("%d.", i+1))
		}
		return strings.Join(lines, "\n")
	}

	for i, row := range rows {
		val := formatAcceptanceField(row, key)
		if val != "" {
			// 对于主要字段，添加序号以便区分
			if normKey == "asset_code" || normKey == "asset_no" || normKey == "asset_name" || normKey == "name" || normKey == "model" || normKey == "sn" || normKey == "category" || normKey == "brand" || normKey == "warranty_end_date" || normKey == "category_label" {
				lines = append(lines, fmt.Sprintf("%d. %s", i+1, val))
			} else {
				lines = append(lines, val)
			}
		}
	}

	if len(lines) == 0 {
		return ""
	}

	// 如果是资产编码等关键字段，用换行符连接；其他字段用逗号连接
	if normKey == "asset_code" || normKey == "asset_no" || normKey == "asset_name" || normKey == "name" || normKey == "model" || normKey == "sn" || normKey == "category" {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines, ", ")
}

func isAcceptanceAggregatedAssetLineField(key string) bool {
	norm := strings.ToLower(strings.TrimSpace(key))
	return norm == "asset_info_line" || norm == "asset_info"
}

func acceptanceDetailRowsPerPageFromTemplate(tpl model.LabelTemplateSetting, fallback int) int {
	if fallback < 1 {
		fallback = 1
	}

	rows := 0
	for r := 0; r < tpl.Grid.Rows; r++ {
		if r >= len(tpl.Grid.Cells) {
			break
		}
		for c := 0; c < tpl.Grid.Cols; c++ {
			if c >= len(tpl.Grid.Cells[r]) {
				break
			}
			cell := tpl.Grid.Cells[r][c]
			if cell.Hidden || !strings.EqualFold(strings.TrimSpace(cell.Type), "field") {
				continue
			}
			if !isAcceptanceAggregatedAssetLineField(cell.Key) {
				continue
			}
			span := maxInt(cell.RowSpan, 1)
			if span > rows {
				rows = span
			}
		}
	}

	if rows <= 0 {
		rows = fallback
	}
	if rows > 64 {
		rows = 64
	}
	return rows
}

func drawAcceptanceAssetInfoTable(pdf *gofpdf.Fpdf, fontName string, x, y, w float64, rows []AcceptancePrintRow, startNo int, headerHeight, rowHeight float64) {
	if w <= 0 || len(rows) == 0 {
		return
	}
	if headerHeight <= 0 {
		headerHeight = 7
	}
	if rowHeight <= 0 {
		rowHeight = 7
	}

	cols := []struct {
		label string
		key   string
		align string
		ratio float64
	}{
		{label: "序号", key: "__no__", align: "center", ratio: 0.08},
		{label: "资产编码", key: "asset_no", align: "left", ratio: 0.20},
		{label: "资产类别", key: "category_label", align: "left", ratio: 0.14},
		{label: "资产型号", key: "model", align: "left", ratio: 0.16},
		{label: "序列号", key: "sn", align: "left", ratio: 0.18},
		{label: "品牌", key: "brand", align: "left", ratio: 0.12},
		{label: "保修日期", key: "warranty_end_date", align: "center", ratio: 0.12},
	}

	setPDFCellFont(pdf, fontName, model.LabelCell{Bold: true}, 10)
	cx := x
	for _, col := range cols {
		cw := w * col.ratio
		pdf.Rect(cx, y, cw, headerHeight, "D")
		drawPDFCellTextWithMaxLines(pdf, cx, y, cw, headerHeight, col.label, alignToPDF(col.align), true, 1)
		cx += cw
	}

	for idx, row := range rows {
		rTop := y + headerHeight + float64(idx)*rowHeight
		cx = x
		for _, col := range cols {
			cw := w * col.ratio
			pdf.Rect(cx, rTop, cw, rowHeight, "D")
			text := ""
			if col.key == "__no__" {
				text = fmt.Sprintf("%d", startNo+idx)
			} else {
				text = formatAcceptanceField(row, col.key)
			}
			setPDFCellFont(pdf, fontName, model.LabelCell{}, 9)
			drawPDFCellTextWithMaxLines(pdf, cx, rTop, cw, rowHeight, strings.TrimSpace(text), alignToPDF(col.align), false, 1)
			cx += cw
		}
	}
}

func formatYMD(val string) string {
	v := strings.TrimSpace(val)
	if v == "" {
		return ""
	}
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if len(v) >= 10 {
		return v[:10]
	}
	return v
}

func formatOutboundField(row AssetOutboundPrintRow, key string) string {
	fd := row.FormData
	fdStr := func(k string) string {
		if fd == nil {
			return ""
		}
		if v, ok := fd[k]; ok {
			switch val := v.(type) {
			case string:
				return strings.TrimSpace(val)
			case float64:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case float32:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case int:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			case int64:
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		}
		return ""
	}
	first := func(vals ...string) string {
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	firstDate := func(vals ...string) string {
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				return formatYMD(v)
			}
		}
		return ""
	}

	switch key {
	case "workflow_no":
		return safeStr(row.WorkflowNo)
	case "receive_workflow_no":
		return safeStr(row.ReceiveWorkflowNo)
	case "asset_no":
		return safeStr(row.AssetNo)
	case "name":
		return safeStr(row.Name)
	case "category":
		return acceptanceCategoryLabel(row.Category)
	case "category_label":
		return acceptanceCategoryLabel(row.Category)
	case "model":
		return safeStr(row.Model)
	case "brand":
		return safeStr(row.Brand)
	case "sn":
		return safeStr(row.SN)
	case "quantity":
		if row.Quantity == 0 {
			return "1"
		}
		return fmt.Sprintf("%d", row.Quantity)
	case "responsible_department":
		return safeStr(row.ResponsibleDepartment)
	case "responsible_user":
		return safeStr(row.ResponsibleUser)
	case "location":
		return safeStr(row.Location)
	case "assigner_role":
		return safeStr(row.AssignerRole)
	case "assigner_user":
		return safeStr(row.AssignerUser)
	case "outbound_time", "outbound_at":
		return firstDate(row.ReceivedAt, fdStr("outbound_time"), fdStr("received_at"))
	case "received_at":
		return safeStr(row.ReceivedAt)
	case "confirm_method":
		return safeStr(row.ConfirmMethod)
	case "purchase_order_no":
		return safeStr(row.PurchaseOrderNo)
	case "acceptance_order_no":
		return safeStr(row.AcceptanceOrderNo)
	case "remark":
		return safeStr(row.Remark)
	case "initiator_handler":
		return first(row.AssignerUser, row.DispatchHandler, fdStr("initiator_handler"), fdStr("assigner_user"), fdStr("assigner_name"))
	case "initiator_handled_at":
		return firstDate(row.DispatchHandledAt, row.ReceivedAt, fdStr("initiator_handled_at"), fdStr("assigner_handled_at"), fdStr("received_at"))
	case "dispatch_handler":
		return first(row.DispatchHandler, fdStr("dispatch_handler"), row.AssignerUser)
	case "dispatch_handled_at":
		return firstDate(row.DispatchHandledAt, fdStr("dispatch_handled_at"), row.ReceivedAt)
	case "asset_admin_handler":
		return first(row.AssetAdminHandler, row.DispatchHandler, fdStr("asset_admin_handler"), row.AssignerUser, fdStr("assigner_user"), fdStr("assigner_name"))
	case "asset_admin_handled_at":
		return firstDate(row.AssetAdminHandledAt, row.DispatchHandledAt, fdStr("asset_admin_handled_at"), row.ReceivedAt, fdStr("assigner_handled_at"), fdStr("received_at"))
	case "it_handler":
		return first(row.ITHandler, row.DispatchHandler, fdStr("it_handler"), row.AssignerUser, fdStr("assigner_user"))
	case "it_handled_at":
		return firstDate(row.ITHandledAt, row.DispatchHandledAt, fdStr("it_handled_at"), row.ReceivedAt, fdStr("received_at"))
	case "receive_handler":
		return first(row.ReceiverConfirm, fdStr("receive_handler"), fdStr("receiver_confirm"), fdStr("confirm_user"), row.ResponsibleUser)
	case "receive_handled_at":
		return firstDate(row.ReceiverConfirmedAt, fdStr("receive_handled_at"), fdStr("receiver_confirmed_at"), fdStr("confirm_time"), row.ReceivedAt, fdStr("received_at"))
	case "receiver_confirm":
		return first(row.ReceiverConfirm, fdStr("receiver_confirm"), fdStr("confirm_user"), row.ResponsibleUser)
	case "receiver_confirmed_at":
		return firstDate(row.ReceiverConfirmedAt, fdStr("receiver_confirmed_at"), fdStr("confirm_time"), row.ReceivedAt, fdStr("received_at"))
	default:
		return ""
	}
}

func formatAcceptanceLabel(key string) string {
	for _, options := range [][]model.LabelFieldSetting{
		model.AcceptanceCapitalizationFieldOptions,
		model.AssetOutboundFieldOptions,
		model.LabelFieldOptions,
	} {
		for _, item := range options {
			if strings.EqualFold(strings.TrimSpace(item.Key), strings.TrimSpace(key)) {
				return item.Label
			}
		}
	}
	return key
}

// CreateScrapWorkflowRequest 创建处置/报废请求
type CreateScrapWorkflowRequest struct {
	ScrapReason  string `json:"scrap_reason" binding:"required"`
	DisposalType string `json:"disposal_type"`
}

// CreateScrapWorkflow 创建处置/报废流程（支持多种处置方式）
func (h *AssetHandler) CreateScrapWorkflow(c *gin.Context) {
	assetIdentifier := c.Param("id")

	var asset model.ITAsset
	if err := loadAssetByIdentifier(assetIdentifier, model.DB, &asset); err != nil || asset.ID == 0 {
		util.NotFound(c, "资产不存在")
		return
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if !assetBelongsToScopedLocations(scopedLocations, &asset) {
			util.Forbidden(c, "仅允许处理自己负责存放位置的资产")
			return
		}
	}

	var req CreateScrapWorkflowRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	scrapReason := strings.TrimSpace(req.ScrapReason)
	if scrapReason == "" {
		util.BadRequest(c, "处置原因不能为空")
		return
	}

	disposalType := strings.TrimSpace(req.DisposalType)
	allowedTypes := map[string]bool{"": true, "scrap": true, "sell": true, "return_supplier": true, "transfer_customer": true}
	if !allowedTypes[disposalType] {
		util.BadRequest(c, "处置方式不支持，请选择报废/出售/归还供应商/移交客户")
		return
	}

	// 防重复：同一资产只能有一个进行中的处置/报废流程
	var existingCount int64
	model.DB.Model(&model.WorkflowInstance{}).
		Where("business_type = ? AND status = ? AND business_id = ?", model.BusinessTypeScrap, model.WorkflowStatusPending, asset.ID).
		Count(&existingCount)
	if existingCount > 0 {
		util.BadRequest(c, "该资产已有进行中的处置流程")
		return
	}
	if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeScrap); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}

	userID := middleware.GetCurrentUserID(c)
	workflowDeptID := int64(0)
	// 多部门用户由前端选择处理部门，此处取用户选择或资产部门
	allUserDeptIDs, _ := model.GetUserAllDepartmentIDs(userID)
	if len(allUserDeptIDs) == 1 {
		workflowDeptID = allUserDeptIDs[0]
	}
	if workflowDeptID == 0 && asset.ResponsibleDepartmentID != nil {
		workflowDeptID = *asset.ResponsibleDepartmentID
	}
	if workflowDeptID == 0 && len(allUserDeptIDs) > 0 {
		workflowDeptID = allUserDeptIDs[0]
	}
	workflow := model.WorkflowInstance{
		ID:           workflowID,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeScrap,
		BusinessID:   asset.ID,
		CurrentStep:  1,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  userID,
		FormData: model.FormData{
			"asset_id":       asset.ID,
			"department_id":  fmt.Sprintf("%d", workflowDeptID),
			"asset_no":       asset.AssetNo,
			"scrap_reason":   scrapReason,
			"disposal_type":  disposalType,
			"asset_snapshot": gin.H{"asset_no": asset.AssetNo, "name": asset.Name, "status": asset.Status},
		},
	}
	if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	if err := model.DB.Create(&workflow).Error; err != nil {
		util.InternalError(c, "创建处置流程失败: "+err.Error())
		return
	}

	// 创建发起步骤记录（step 1）
	now := time.Now()
	step := model.WorkflowStep{
		ID:         util.GenerateID(),
		InstanceID: workflow.ID,
		StepNo:     1,
		Role:       model.RoleEmployee,
		HandlerID:  &userID,
		Action:     model.StepActionApprove,
		Comment:    "提交处置申请",
		HandledAt:  &now,
	}
	model.DB.Create(&step)

	// 进入下一步，严格按流程模板
	model.SetWorkflowCurrentStep(&workflow, 2)
	model.DB.Save(&workflow)

	LogOperationWithDetail(
		c,
		model.OpTypeWorkflowCreate,
		"workflow",
		workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("创建资产处置申请（流程#%s）：资产%s（%s），原因：%s，方式：%s", workflow.DisplayNo(), asset.AssetNo, asset.Name, scrapReason, func() string {
			if disposalType == "" {
				return "报废"
			}
			return disposalType
		}()),
		gin.H{
			"workflow_id":    workflow.ID,
			"business_type":  workflow.BusinessType,
			"asset_id":       asset.ID,
			"asset_no":       asset.AssetNo,
			"initiator_id":   userID,
			"scrap_reason":   scrapReason,
			"disposal_type":  disposalType,
			"next_step":      workflow.CurrentStep,
			"next_step_role": workflow.CurrentRole,
		},
	)

	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflow.ID)
		}
	})

	util.SuccessWithMessage(c, "处置申请已提交，等待审批", workflow)
}

// NewAssetHandler 创建资产处理器
func NewAssetHandler() *AssetHandler {
	return &AssetHandler{}
}

var viewAllAssetRoles = map[string]bool{}

func getITEngineerScopedDepartmentIDs(c *gin.Context) ([]int64, bool) {
	roles := middleware.GetCurrentRoles(c)
	for _, r := range roles {
		if viewAllAssetRoles[r] {
			return nil, false
		}
	}
	if role := middleware.GetCurrentRole(c); role != "" && viewAllAssetRoles[role] {
		return nil, false
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return nil, false
	}
	scopedSet := map[int64]struct{}{}
	roleScoped, roleErr := model.GetUserRoleScopedDepartmentIDs(userID, []string{model.RoleAssetAdmin, model.RoleITEngineer, model.RolePurchase, model.RoleFinance})
	if roleErr == nil {
		for _, id := range roleScoped {
			if id > 0 {
				scopedSet[id] = struct{}{}
			}
		}
	}
	handled, _, itErr := model.ResolveDepartmentITEngineerScopeForUser(userID)
	if itErr == nil {
		for _, id := range handled {
			if id > 0 {
				scopedSet[id] = struct{}{}
			}
		}
	}
	if len(scopedSet) == 0 {
		return nil, false
	}
	seen := map[int64]struct{}{}
	scopedDeptIDs := make([]int64, 0, len(scopedSet))
	for id := range scopedSet {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		scopedDeptIDs = append(scopedDeptIDs, id)
	}
	if len(scopedDeptIDs) == 0 {
		return nil, false
	}
	return scopedDeptIDs, true
}

func getLocationScopedNames(c *gin.Context) ([]model.LocationAccessScope, bool) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return nil, false
	}
	roles := middleware.GetCurrentRoles(c)
	if len(roles) == 0 {
		if role := strings.TrimSpace(middleware.GetCurrentRole(c)); role != "" {
			roles = []string{role}
		}
	}
	return model.GetUserScopedLocationRules(userID, roles)
}

func assetBelongsToScopedLocations(locations []model.LocationAccessScope, asset *model.ITAsset) bool {
	if asset == nil || len(locations) == 0 {
		return false
	}
	return locationMatchesScopedNames(asset.Location, locations) || locationMatchesScopedNames(asset.PendingLocation, locations)
}

func locationMatchesScopedNames(location string, scoped []model.LocationAccessScope) bool {
	location = strings.TrimSpace(location)
	if location == "" || len(scoped) == 0 {
		return false
	}
	locationLower := strings.ToLower(location)
	for _, scope := range scoped {
		name := strings.TrimSpace(scope.Name)
		if name == "" {
			continue
		}
		nameLower := strings.ToLower(name)
		if locationLower == nameLower || strings.HasPrefix(locationLower, nameLower+"-") {
			excluded := false
			for _, child := range scope.Exclude {
				child = strings.TrimSpace(child)
				if child == "" {
					continue
				}
				childLower := strings.ToLower(child)
				if locationLower == childLower || strings.HasPrefix(locationLower, childLower+"-") {
					excluded = true
					break
				}
			}
			if excluded {
				continue
			}
			return true
		}
	}
	return false
}

func applyLocationScopeQuery(query *gorm.DB, locations []model.LocationAccessScope) *gorm.DB {
	if query == nil || len(locations) == 0 {
		return query
	}
	clauses := make([]string, 0, len(locations))
	args := make([]interface{}, 0)
	for _, scope := range locations {
		location := strings.TrimSpace(scope.Name)
		if location == "" {
			continue
		}
		parts := []string{"(it_assets.location = ? OR it_assets.location LIKE ? OR it_assets.pending_location = ? OR it_assets.pending_location LIKE ?)"}
		args = append(args, location, location+"-%", location, location+"-%")
		for _, excluded := range scope.Exclude {
			excluded = strings.TrimSpace(excluded)
			if excluded == "" {
				continue
			}
			parts = append(parts, "it_assets.location <> ? AND it_assets.location NOT LIKE ? AND it_assets.pending_location <> ? AND it_assets.pending_location NOT LIKE ?")
			args = append(args, excluded, excluded+"-%", excluded, excluded+"-%")
		}
		clauses = append(clauses, "("+strings.Join(parts, " AND ")+")")
	}
	if len(clauses) == 0 {
		return query.Where("1 = 0")
	}
	return query.Where("("+strings.Join(clauses, " OR ")+")", args...)
}

func getAssignableUserScopeSetting() string {
	scopeVal, _ := model.GetSettingValue("permission.assignable_user_scope")
	scope := strings.TrimSpace(strings.ToLower(scopeVal))
	if scope != "all" {
		scope = "department"
	}
	return scope
}

func assignmentOptionsPositionScope(c *gin.Context) (bool, bool) {
	raw, provided := c.Request.URL.Query()["asset_ids"]
	if !provided {
		return false, true
	}
	if !hasAssignPermission(c) {
		util.Forbidden(c, "无权限分配资产")
		return false, false
	}
	if len(raw) != 1 || strings.TrimSpace(raw[0]) == "" {
		util.BadRequest(c, "请选择合法的资产")
		return false, false
	}
	parts := strings.Split(raw[0], ",")
	if len(parts) > 200 {
		util.BadRequest(c, "一次最多选择 200 件资产")
		return false, false
	}
	allManaged := true
	seen := map[int64]struct{}{}
	for _, part := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id <= 0 {
			util.BadRequest(c, "请选择合法的资产")
			return false, false
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		var asset model.ITAsset
		if operationErr := model.DB.Select("id", "location").First(&asset, id).Error; operationErr != nil {
			if errors.Is(operationErr, gorm.ErrRecordNotFound) {
				util.NotFound(c, "资产不存在")
			} else {
				util.InternalError(c, "加载资产失败: "+operationErr.Error())
			}
			return false, false
		}
		if canViewAllAssets(c) {
			continue
		}
		hasManager, isManager, err := service.AssetAssignmentPositionAuthority(model.DB, asset.Location, middleware.GetCurrentUserID(c))
		if err != nil {
			util.InternalError(c, "校验资产存放位置负责人失败: "+err.Error())
			return false, false
		}
		if hasManager && !isManager {
			util.Forbidden(c, "仅允许操作自己负责存放位置的资产")
			return false, false
		}
		if !hasManager {
			allManaged = false
		}
	}
	return allManaged, true
}

func enforceAssignableTargetUserScope(c *gin.Context, targetUser *model.User) bool {
	if targetUser == nil {
		util.BadRequest(c, "目标用户不存在")
		return false
	}
	if canViewAllAssets(c) {
		return true
	}
	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
		if !userBelongsToDepartmentScope(targetUser.ID, targetUser.DepartmentID, scopedDeptIDs) {
			util.Forbidden(c, "仅可选择被管理部门范围内的目标用户")
			return false
		}
		return true
	}

	scope := getAssignableUserScopeSetting()
	if scope != "department" {
		return true
	}

	currentUID := middleware.GetCurrentUserID(c)
	if currentUID == 0 {
		util.Unauthorized(c, "请先登录")
		return false
	}

	var me model.User
	if err := model.DB.Select("id, department_id").First(&me, currentUID).Error; err != nil {
		util.InternalError(c, "加载用户信息失败: "+err.Error())
		return false
	}
	if me.DepartmentID == nil || *me.DepartmentID == 0 {
		util.Forbidden(c, "未分配部门，无法选择目标用户")
		return false
	}

	deptIDs, err := getDepartmentSubtreeIDs(*me.DepartmentID)
	if err != nil {
		util.InternalError(c, "加载部门信息失败: "+err.Error())
		return false
	}
	if len(deptIDs) == 0 {
		util.Forbidden(c, "暂无可选择的同部门成员")
		return false
	}

	if !userBelongsToDepartmentScope(targetUser.ID, targetUser.DepartmentID, deptIDs) {
		util.Forbidden(c, "仅可选择本部门及子部门成员")
		return false
	}

	return true
}

func enforceAssignableLocationScope(c *gin.Context, location string) bool {
	if canViewAllAssets(c) {
		return true
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if !locationMatchesScopedNames(location, scopedLocations) {
			util.Forbidden(c, "仅允许选择自己负责的存放位置")
			return false
		}
	}
	return true
}

func userBelongsToDepartmentScope(userID int64, primaryDeptID *int64, scopedDeptIDs []int64) bool {
	if userID <= 0 || len(scopedDeptIDs) == 0 {
		return false
	}
	if primaryDeptID != nil && containsDepartmentID(scopedDeptIDs, *primaryDeptID) {
		return true
	}
	var matched int64
	if err := model.DB.Model(&model.UserDepartmentAssignment{}).
		Where("user_id = ? AND department_id IN ?", userID, scopedDeptIDs).
		Count(&matched).Error; err != nil {
		return false
	}
	return matched > 0
}

func resolveAssignableDepartmentIDForUser(targetUser *model.User, scopedDeptIDs []int64) (int64, bool) {
	if targetUser == nil {
		return 0, false
	}
	if len(scopedDeptIDs) == 0 {
		if targetUser.DepartmentID != nil && *targetUser.DepartmentID > 0 {
			return *targetUser.DepartmentID, true
		}
		return 0, false
	}
	if targetUser.DepartmentID != nil && containsDepartmentID(scopedDeptIDs, *targetUser.DepartmentID) {
		return *targetUser.DepartmentID, true
	}
	var deptID int64
	if err := model.DB.Model(&model.UserDepartmentAssignment{}).
		Where("user_id = ? AND department_id IN ?", targetUser.ID, scopedDeptIDs).
		Order("department_id ASC").
		Limit(1).
		Pluck("department_id", &deptID).Error; err == nil && deptID > 0 {
		return deptID, true
	}
	if targetUser.DepartmentID != nil && *targetUser.DepartmentID > 0 {
		return *targetUser.DepartmentID, true
	}
	return 0, false
}

func containsDepartmentID(deptIDs []int64, deptID int64) bool {
	if deptID <= 0 || len(deptIDs) == 0 {
		return false
	}
	for _, id := range deptIDs {
		if id == deptID {
			return true
		}
	}
	return false
}

func canDeleteAsset(c *gin.Context) bool {
	if !hasAssetDeletePermission(c) {
		return false
	}
	if middleware.GetCurrentUserID(c) <= 0 {
		return false
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		var assetID int64
		if idStr := strings.TrimSpace(c.Param("id")); idStr != "" {
			assetID, _ = strconv.ParseInt(idStr, 10, 64)
		}
		if assetID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("location", "pending_location").First(&asset, assetID).Error; err == nil {
				if !assetBelongsToScopedLocations(scopedLocations, &asset) {
					return false
				}
			}
		}
	}
	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok {
		var assetID int64
		if idStr := strings.TrimSpace(c.Param("id")); idStr != "" {
			assetID, _ = strconv.ParseInt(idStr, 10, 64)
		}
		if assetID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id, pending_department_id, responsible_user_id, pending_user_id").First(&asset, assetID).Error; err == nil {
				if !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
					return false
				}
			}
		}
	}
	return true
}

func assetBelongsToScopedDepartmentsByIDs(scopedDeptIDs []int64, responsibleDeptID, pendingDeptID, responsibleUserID, pendingUserID *int64) bool {
	if len(scopedDeptIDs) == 0 {
		return false
	}
	if responsibleDeptID != nil && containsDepartmentID(scopedDeptIDs, *responsibleDeptID) {
		return true
	}
	if pendingDeptID != nil && containsDepartmentID(scopedDeptIDs, *pendingDeptID) {
		return true
	}

	userIDs := make([]int64, 0, 2)
	if responsibleUserID != nil && *responsibleUserID > 0 {
		userIDs = append(userIDs, *responsibleUserID)
	}
	if pendingUserID != nil && *pendingUserID > 0 {
		if responsibleUserID == nil || *pendingUserID != *responsibleUserID {
			userIDs = append(userIDs, *pendingUserID)
		}
	}
	if len(userIDs) == 0 {
		return false
	}

	var matched int64
	if err := model.DB.Model(&model.User{}).
		Where("id IN ? AND department_id IN ?", userIDs, scopedDeptIDs).
		Count(&matched).Error; err != nil {
		return false
	}
	if matched > 0 {
		return true
	}
	// Also check user_department_assignments (many-to-many)
	var assignedMatched int64
	if err := model.DB.Model(&model.UserDepartmentAssignment{}).
		Where("user_id IN ? AND department_id IN ?", userIDs, scopedDeptIDs).
		Count(&assignedMatched).Error; err != nil {
		return false
	}
	return assignedMatched > 0
}

func assetBelongsToScopedDepartments(scopedDeptIDs []int64, asset *model.ITAsset) bool {
	if asset == nil {
		return false
	}
	return assetBelongsToScopedDepartmentsByIDs(
		scopedDeptIDs,
		asset.ResponsibleDepartmentID,
		asset.PendingDepartmentID,
		asset.ResponsibleUserID,
		asset.PendingUserID,
	)
}

func hasCompanyWideAssetScope(scopedDeptIDs []int64) bool {
	if len(scopedDeptIDs) == 0 {
		return false
	}
	var departments []model.Department
	if err := model.DB.Select("id", "parent_id").Where("id IN ?", scopedDeptIDs).Find(&departments).Error; err != nil {
		return false
	}
	for _, dept := range departments {
		if dept.ParentID == nil || *dept.ParentID == 0 {
			return true
		}
	}
	return false
}

// canViewAllAssets checks whether any current role grants full asset visibility.
func canViewAllAssets(c *gin.Context) bool {
	roles := middleware.GetCurrentRoles(c)
	roleSet := make(map[string]struct{}, len(roles)+1)
	for _, r := range roles {
		r = strings.TrimSpace(r)
		if r != "" {
			roleSet[r] = struct{}{}
		}
	}
	if primary := strings.TrimSpace(middleware.GetCurrentRole(c)); primary != "" {
		roleSet[primary] = struct{}{}
	}

	if _, ok := roleSet[model.RoleAdmin]; ok {
		return true
	}
	return false
}

func canViewAssetAnomalies(c *gin.Context) bool {
	roles := middleware.GetCurrentRoles(c)
	roleSet := make(map[string]struct{}, len(roles)+1)
	for _, r := range roles {
		r = strings.TrimSpace(r)
		if r != "" {
			roleSet[r] = struct{}{}
		}
	}
	if primary := strings.TrimSpace(middleware.GetCurrentRole(c)); primary != "" {
		roleSet[primary] = struct{}{}
	}

	for _, role := range []string{model.RoleAdmin, model.RoleAssetAdmin, model.RoleITEngineer} {
		if _, ok := roleSet[role]; ok {
			return true
		}
	}
	return false
}

const roleScopedITEngineer = "scoped_it_engineer"

var defaultAssignRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
}

var defaultExportRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
	model.RolePurchase:   true,
	model.RoleFinance:    true,
}

var defaultImportRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
}

var defaultEditRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
}

var defaultDeleteRoles = map[string]bool{
	model.RoleAdmin: true,
}

var defaultDashboardFinanceTrendRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RolePurchase:   true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
	model.RoleFinance:    true,
}

var defaultDashboardDepartmentCostRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RolePurchase:   true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
	model.RoleFinance:    true,
}

var defaultDashboardRecordRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RolePurchase:   true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	roleScopedITEngineer: true,
	model.RoleFinance:    true,
}

var defaultSupplierManageRoles = map[string]bool{
	model.RoleAdmin:    true,
	model.RolePurchase: true,
}

var defaultPrintRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RolePurchase:   true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
	model.RoleFinance:    true,
}

var defaultRepairHandleRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RoleITEngineer: true,
}

var defaultReturnApproveRoles = map[string]bool{
	model.RoleAdmin:      true,
	model.RoleAssetAdmin: true,
	model.RoleITEngineer: true,
}

const guestViewAssetDetailSettingKey = "permission.guest_view_asset_detail"
const assetEditUserIDsSettingKey = "permission.asset_edit_user_ids"
const assetEditRolesSettingKey = "permission.asset_edit_roles"
const assetDeleteRolesSettingKey = "permission.asset_delete_roles"
const assignRolesSettingKey = "permission.assign_roles"
const exportRolesSettingKey = "permission.export_roles"
const importRolesSettingKey = "permission.import_roles"
const dashboardFinanceTrendRolesSettingKey = "permission.dashboard_finance_trend_roles"
const dashboardDepartmentCostRolesSettingKey = "permission.dashboard_department_cost_roles"
const dashboardRecordRolesSettingKey = "permission.dashboard_record_roles"
const supplierManageRolesSettingKey = "permission.supplier_manage_roles"
const printRolesSettingKey = "permission.print_roles"
const repairHandleRolesSettingKey = "permission.repair_handle_roles"
const returnApproveRolesSettingKey = "permission.return_approve_roles"

func roleSetFromSetting(settingKey string, defaultSet map[string]bool) map[string]bool {
	val, err := model.GetSettingValue(settingKey)
	if err != nil {
		return defaultSet
	}
	val = strings.TrimSpace(val)
	if val == "" {
		return defaultSet
	}
	var list []string
	if err := json.Unmarshal([]byte(val), &list); err != nil {
		return defaultSet
	}
	parsed := make(map[string]bool)
	for _, raw := range list {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		parsed[s] = true
	}
	if len(parsed) == 0 {
		return defaultSet
	}
	return parsed
}

func hasPermissionByRoles(c *gin.Context, settingKey string, defaultRoles map[string]bool) bool {
	roles := middleware.GetCurrentRoles(c)
	roleSet := roleSetFromSetting(settingKey, defaultRoles)
	isScopedIT := false
	if roleSet[roleScopedITEngineer] {
		if _, ok := getITEngineerScopedDepartmentIDs(c); ok {
			isScopedIT = true
		}
	}
	for _, r := range roles {
		if roleSet[r] {
			return true
		}
	}
	primary := middleware.GetCurrentRole(c)
	if roleSet[primary] {
		return true
	}
	return isScopedIT
}

func hasAssignPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, assignRolesSettingKey, defaultAssignRoles)
}

func hasAssetEditRolePermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, assetEditRolesSettingKey, defaultEditRoles)
}

func hasAssetDeletePermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, assetDeleteRolesSettingKey, defaultDeleteRoles)
}

func hasExportPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, exportRolesSettingKey, defaultExportRoles)
}

func hasImportPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, importRolesSettingKey, defaultImportRoles)
}

func hasSupplierManagePermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, supplierManageRolesSettingKey, defaultSupplierManageRoles)
}

func hasPrintPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, printRolesSettingKey, defaultPrintRoles)
}

func hasRepairHandlePermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, repairHandleRolesSettingKey, defaultRepairHandleRoles)
}

func isReturnApproveRole(role string) bool {
	roleSet := roleSetFromSetting(returnApproveRolesSettingKey, defaultReturnApproveRoles)
	return roleSet[role]
}

func parseSettingBool(value string, defaultValue bool) bool {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return defaultValue
	}
	switch trimmed {
	case "1", "true", "yes", "y", "on", "enabled":
		return true
	case "0", "false", "no", "n", "off", "disabled":
		return false
	default:
		return defaultValue
	}
}

func parseSettingStringIDList(value string) []int64 {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	trimmed = strings.TrimPrefix(trimmed, "[")
	trimmed = strings.TrimSuffix(trimmed, "]")
	trimmed = strings.ReplaceAll(trimmed, "\"", "")
	parts := strings.Split(trimmed, ",")
	result := make([]int64, 0, len(parts))
	seen := map[int64]struct{}{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func collectAcceptanceAssetsFromCreatedAssets(fd model.FormData) []AcceptanceAssetDetail {
	rawIDs, ok := fd["created_asset_ids"]
	if !ok || rawIDs == nil {
		return nil
	}

	parseID := func(value interface{}) int64 {
		switch v := value.(type) {
		case int64:
			if v > 0 {
				return v
			}
		case int:
			if v > 0 {
				return int64(v)
			}
		case float64:
			if v > 0 {
				return int64(v)
			}
		case string:
			if parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && parsed > 0 {
				return parsed
			}
		}
		return 0
	}
	parseIDSlice := func(value interface{}) []int64 {
		switch arr := value.(type) {
		case []int64:
			ids := make([]int64, 0, len(arr))
			for _, item := range arr {
				ids = append(ids, parseID(item))
			}
			return ids
		case []string:
			ids := make([]int64, 0, len(arr))
			for _, item := range arr {
				ids = append(ids, parseID(item))
			}
			return ids
		case []interface{}:
			ids := make([]int64, 0, len(arr))
			for _, item := range arr {
				ids = append(ids, parseID(item))
			}
			return ids
		}
		return nil
	}

	createdIDs := parseIDSlice(rawIDs)
	if len(createdIDs) == 0 {
		return nil
	}
	queryIDs := make([]int64, 0, len(createdIDs))
	for _, id := range createdIDs {
		if id > 0 {
			queryIDs = append(queryIDs, id)
		}
	}
	if len(queryIDs) == 0 || model.DB == nil {
		return nil
	}

	var assets []model.ITAsset
	if err := model.DB.Where("id IN ?", queryIDs).Find(&assets).Error; err != nil || len(assets) == 0 {
		return nil
	}

	assetByID := make(map[int64]model.ITAsset, len(assets))
	for _, a := range assets {
		assetByID[a.ID] = a
	}

	result := make([]AcceptanceAssetDetail, len(createdIDs))
	for idx, id := range createdIDs {
		a, ok := assetByID[id]
		if !ok {
			continue
		}
		result[idx] = AcceptanceAssetDetail{
			AssetNo:           strings.TrimSpace(a.AssetNo),
			Category:          acceptanceCategoryLabel(strings.TrimSpace(a.Category)),
			Model:             strings.TrimSpace(a.Model),
			SN:                strings.TrimSpace(a.SN),
			Brand:             strings.TrimSpace(a.Brand),
			WarrantyEndDate:   formatDate(a.WarrantyEndDate),
			Price:             a.PurchasePrice,
			PurchaseRequestNo: strings.TrimSpace(a.PurchaseRequestNo),
		}
	}

	return result
}

func collectAcceptanceAssetsForPrint(fd model.FormData) []AcceptanceAssetDetail {
	// 按采购入库行项目生成明细，保证打印行数与采购填写行数一致；
	// 已创建资产是当前主数据，存在时覆盖身份字段和保修日期。
	details := collectAcceptanceAssets(fd)
	created := collectAcceptanceAssetsFromCreatedAssets(fd)

	// 调试日志
	logger.Debug("[DEBUG] collectAcceptanceAssetsForPrint: details= created=", "data", len(details), len(created))

	if len(created) == 0 {
		return details
	}
	if len(details) == 0 {
		return created
	}
	for i := range details {
		if i >= len(created) {
			break
		}
		if v := strings.TrimSpace(created[i].AssetNo); v != "" {
			details[i].AssetNo = v
		}
		if v := strings.TrimSpace(created[i].Category); v != "" {
			details[i].Category = v
		}
		if v := strings.TrimSpace(created[i].Model); v != "" {
			details[i].Model = v
		}
		if v := strings.TrimSpace(created[i].SN); v != "" {
			details[i].SN = v
		}
		if v := strings.TrimSpace(created[i].Brand); v != "" {
			details[i].Brand = v
		}
		if v := strings.TrimSpace(created[i].WarrantyEndDate); v != "" {
			details[i].WarrantyEndDate = v
		}
		if details[i].Price == 0 {
			details[i].Price = created[i].Price
		}
		if v := strings.TrimSpace(created[i].PurchaseRequestNo); v != "" {
			details[i].PurchaseRequestNo = v
		}
	}
	if len(details) < len(created) {
		details = append(details, created[len(details):]...)
	}

	logger.Debug("[DEBUG] collectAcceptanceAssetsForPrint: final=", "data", len(details))
	return details
}

type workflowDetailSelection struct {
	WorkflowID  string
	DetailIndex int // -1 表示该工作流选择全部明细
}

func formDataString(fd model.FormData, keys ...string) string {
	if fd == nil {
		return ""
	}
	for _, key := range keys {
		v, ok := fd[key]
		if !ok || v == nil {
			continue
		}
		switch val := v.(type) {
		case string:
			if trimmed := strings.TrimSpace(val); trimmed != "" {
				return trimmed
			}
		case float64:
			if val != 0 {
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		case float32:
			if val != 0 {
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		case int:
			if val != 0 {
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		case int64:
			if val != 0 {
				return strings.TrimSpace(fmt.Sprintf("%v", val))
			}
		}
	}
	return ""
}

func formDataArrayFirstString(fd model.FormData, arrayKey string, keys ...string) string {
	if fd == nil || strings.TrimSpace(arrayKey) == "" || len(keys) == 0 {
		return ""
	}
	raw, ok := fd[arrayKey]
	if !ok || raw == nil {
		return ""
	}
	items, ok := raw.([]interface{})
	if !ok || len(items) == 0 {
		return ""
	}
	for _, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok || obj == nil {
			continue
		}
		for _, key := range keys {
			v, exists := obj[key]
			if !exists || v == nil {
				continue
			}
			switch val := v.(type) {
			case string:
				if trimmed := strings.TrimSpace(val); trimmed != "" {
					return trimmed
				}
			case float64:
				if val != 0 {
					return strings.TrimSpace(fmt.Sprintf("%v", val))
				}
			case float32:
				if val != 0 {
					return strings.TrimSpace(fmt.Sprintf("%v", val))
				}
			case int:
				if val != 0 {
					return strings.TrimSpace(fmt.Sprintf("%v", val))
				}
			case int64:
				if val != 0 {
					return strings.TrimSpace(fmt.Sprintf("%v", val))
				}
			}
		}
	}
	return ""
}

func containsKeywordMatch(keyword string, values ...string) bool {
	needle := strings.ToLower(strings.TrimSpace(keyword))
	if needle == "" {
		return true
	}
	for _, value := range values {
		if strings.Contains(strings.ToLower(strings.TrimSpace(value)), needle) {
			return true
		}
	}
	return false
}

func containsAcceptanceDetailKeywordMatch(keyword string, details []AcceptanceAssetDetail) bool {
	needle := strings.ToLower(strings.TrimSpace(keyword))
	if needle == "" {
		return true
	}
	for _, detail := range details {
		if containsKeywordMatch(
			needle,
			detail.AssetNo,
			detail.Category,
			detail.Model,
			detail.SN,
			detail.PurchaseRequestNo,
		) {
			return true
		}
	}
	return false
}

func splitWorkflowDetailID(raw string) (workflowID string, detailIndex int) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", -1
	}
	parts := strings.SplitN(trimmed, "#", 2)
	workflowID = strings.TrimSpace(parts[0])
	if workflowID == "" {
		return "", -1
	}
	if len(parts) == 2 {
		if idx, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && idx > 0 {
			return workflowID, idx - 1
		}
	}
	return workflowID, -1
}

func parseWorkflowDetailSelections(ids []string) []workflowDetailSelection {
	if len(ids) == 0 {
		return nil
	}
	result := make([]workflowDetailSelection, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		workflowID, detailIdx := splitWorkflowDetailID(raw)
		if workflowID == "" {
			continue
		}
		key := workflowID + "#" + strconv.Itoa(detailIdx)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, workflowDetailSelection{WorkflowID: workflowID, DetailIndex: detailIdx})
	}
	return result
}

func selectedDetailIndexesForWorkflow(selections []workflowDetailSelection, workflowID string, detailCount int) []int {
	if detailCount <= 0 {
		return nil
	}
	if len(selections) == 0 {
		indexes := make([]int, 0, detailCount)
		for i := 0; i < detailCount; i++ {
			indexes = append(indexes, i)
		}
		return indexes
	}

	selectedAll := false
	indexSet := make(map[int]struct{}, detailCount)
	for _, sel := range selections {
		if sel.WorkflowID != workflowID {
			continue
		}
		if sel.DetailIndex < 0 {
			selectedAll = true
			break
		}
		if sel.DetailIndex < detailCount {
			indexSet[sel.DetailIndex] = struct{}{}
		}
	}

	if selectedAll {
		indexes := make([]int, 0, detailCount)
		for i := 0; i < detailCount; i++ {
			indexes = append(indexes, i)
		}
		return indexes
	}

	if len(indexSet) == 0 {
		return nil
	}

	indexes := make([]int, 0, len(indexSet))
	for idx := range indexSet {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)
	return indexes
}

func workflowIDsFromSelections(selections []workflowDetailSelection) []string {
	if len(selections) == 0 {
		return nil
	}
	ids := make([]string, 0, len(selections))
	seen := make(map[string]struct{}, len(selections))
	for _, sel := range selections {
		if sel.WorkflowID == "" {
			continue
		}
		if _, ok := seen[sel.WorkflowID]; ok {
			continue
		}
		seen[sel.WorkflowID] = struct{}{}
		ids = append(ids, sel.WorkflowID)
	}
	return ids
}

func expandAcceptanceRowsByDetails(base AcceptancePrintRow) []AcceptancePrintRow {
	details := collectAcceptanceAssetsForPrint(base.FormData)
	hasAssetDetails := len(details) > 0
	if len(details) == 0 {
		details = []AcceptanceAssetDetail{{}}
	}
	rows := make([]AcceptancePrintRow, 0, len(details))
	for idx, detail := range details {
		row := base
		row.ID = fmt.Sprintf("%s#%d", strings.TrimSpace(base.ID), idx+1)
		row.AcceptWorkflowNo = strings.TrimSpace(base.AcceptWorkflowNo)
		if row.AcceptWorkflowNo == "" {
			row.AcceptWorkflowNo = strings.TrimSpace(base.WorkflowNo)
		}
		row.AssetCode = strings.TrimSpace(detail.AssetNo)
		row.Category = strings.TrimSpace(detail.Category)
		row.Model = strings.TrimSpace(detail.Model)
		row.SN = strings.TrimSpace(detail.SN)
		if hasAssetDetails {
			row.Brand = strings.TrimSpace(detail.Brand)
			row.WarrantyEndDate = strings.TrimSpace(detail.WarrantyEndDate)
		}
		if row.Brand == "" {
			row.Brand = formDataString(base.FormData, "brand")
		}
		if row.FinanceAssetNo == "" {
			row.FinanceAssetNo = formDataString(base.FormData, "finance_asset_no")
		}
		if row.FinanceAssetNo == "" {
			row.FinanceAssetNo = row.AssetCode
		}
		if row.InvoiceNo == "" {
			row.InvoiceNo = formDataString(base.FormData, "invoice_no", "invoice_number")
		}
		if row.ContractNo == "" {
			row.ContractNo = formDataString(base.FormData, "contract_no", "contract_name")
		}
		if row.PurchaseRequestNo == "" {
			row.PurchaseRequestNo = formDataString(base.FormData, "purchase_request_no")
		}
		if row.PurchaseRequestNo == "" {
			row.PurchaseRequestNo = strings.TrimSpace(detail.PurchaseRequestNo)
		}
		if row.PurchaseRequestNo == "" {
			row.PurchaseRequestNo = formDataArrayFirstString(base.FormData, "asset_list", "purchase_request_no")
		}
		if row.PurchaseRequestNo == "" {
			row.PurchaseRequestNo = formDataArrayFirstString(base.FormData, "asset_receive_details", "purchase_request_no")
		}
		if row.WarrantyEndDate == "" {
			row.WarrantyEndDate = formDataString(base.FormData, "warranty_end_date")
		}
		if row.AssetName == "" {
			row.AssetName = strings.TrimSpace(row.Model)
		}
		if row.AssetName == "" {
			row.AssetName = formDataString(base.FormData, "asset_name", "name", "asset_title")
		}
		if row.AssetName == "" {
			row.AssetName = fmt.Sprintf("资产%d", idx+1)
		}
		rows = append(rows, row)
	}
	return rows
}

func canEditAsset(c *gin.Context) bool {
	if !hasAssetEditRolePermission(c) {
		return false
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return false
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		var assetID int64
		if idStr := strings.TrimSpace(c.Param("id")); idStr != "" {
			assetID, _ = strconv.ParseInt(idStr, 10, 64)
		}
		if assetID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("location", "pending_location").First(&asset, assetID).Error; err == nil {
				if !assetBelongsToScopedLocations(scopedLocations, &asset) {
					return false
				}
			}
		}
	}
	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok {
		var assetID int64
		if idStr := strings.TrimSpace(c.Param("id")); idStr != "" {
			assetID, _ = strconv.ParseInt(idStr, 10, 64)
		}
		if assetID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id, pending_department_id, responsible_user_id, pending_user_id").First(&asset, assetID).Error; err == nil {
				if !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
					return false
				}
			}
		}
	}
	value, err := model.GetSettingValue(assetEditUserIDsSettingKey)
	if err != nil {
		return true
	}
	allowedIDs := parseSettingStringIDList(value)
	if len(allowedIDs) == 0 {
		return true
	}
	for _, id := range allowedIDs {
		if id == userID {
			return true
		}
	}
	return false
}

var assetStatusSearchAliases = map[string][]string{
	"闲置":    {model.ITAssetStatusIdle},
	"待接受":   {model.ITAssetStatusPendingAccept},
	"待归还":   {model.ITAssetStatusPendingReturn},
	"待确认归还": {model.ITAssetStatusPendingReturn},
	"在用":    {model.ITAssetStatusInUse},
	"维修中":   {model.ITAssetStatusMaintenance},
	"已报废":   {model.ITAssetStatusScrapped},
}

func resolveAssetSearchAliases(keyword string) ([]string, []string) {
	trimmed := strings.TrimSpace(keyword)
	compact := strings.Join(strings.Fields(trimmed), "")
	if compact == "" {
		return nil, nil
	}
	compactLower := strings.ToLower(compact)

	catSet := make(map[string]struct{})
	statusSet := make(map[string]struct{})
	categoryOptions := model.AssetCategoryOptions()
	for _, cat := range categoryOptions {
		value := strings.TrimSpace(cat.Value)
		if value == "" {
			continue
		}
		labelCompact := strings.Join(strings.Fields(strings.TrimSpace(cat.Label)), "")
		labelMatched := labelCompact != "" && strings.Contains(compact, labelCompact)
		valueMatched := strings.Contains(compactLower, strings.ToLower(value))
		descCompact := strings.Join(strings.Fields(strings.TrimSpace(cat.Description)), "")
		descMatched := descCompact != "" && strings.Contains(compact, descCompact)
		if labelMatched || valueMatched || descMatched {
			catSet[value] = struct{}{}
		}
	}
	for alias, codes := range assetStatusSearchAliases {
		if strings.Contains(compact, alias) {
			for _, code := range codes {
				statusSet[code] = struct{}{}
			}
		}
	}

	categoryCodes := make([]string, 0, len(catSet))
	for code := range catSet {
		categoryCodes = append(categoryCodes, code)
	}
	statuses := make([]string, 0, len(statusSet))
	for code := range statusSet {
		statuses = append(statuses, code)
	}
	return categoryCodes, statuses
}

func parseAssetWarrantyYearsKeyword(keyword string) (int, bool) {
	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" {
		return 0, false
	}
	trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "年"))
	if trimmed == "" {
		return 0, false
	}
	years, err := strconv.Atoi(trimmed)
	if err != nil || years < 0 {
		return 0, false
	}
	return years, true
}

func applyITAssetTextFilter(query *gorm.DB, column string, value string) *gorm.DB {
	value = strings.TrimSpace(value)
	if value == "" {
		return query
	}
	return query.Where(column+" LIKE ?", "%"+value+"%")
}

func applyITAssetDateFilter(query *gorm.DB, column string, value string) *gorm.DB {
	value = strings.TrimSpace(value)
	if value == "" {
		return query
	}
	return query.Where("CAST("+column+" AS TEXT) LIKE ?", "%"+value+"%")
}

func applyITAssetColumnFilters(query *gorm.DB, c *gin.Context) *gorm.DB {
	textFilters := map[string]string{
		"asset_no":            "it_assets.asset_no",
		"model":               "it_assets.model",
		"sn":                  "it_assets.sn",
		"brand":               "it_assets.brand",
		"location":            "it_assets.location",
		"contract_no":         "it_assets.contract_no",
		"supplier":            "it_assets.supplier",
		"purchase_request_no": "it_assets.purchase_request_no",
		"finance_asset_no":    "it_assets.finance_asset_no",
		"invoice_no":          "it_assets.invoice_no",
	}
	for param, column := range textFilters {
		query = applyITAssetTextFilter(query, column, c.Query(param))
	}

	for param, jsonPath := range map[string]string{
		"cpu":     "$.cpu",
		"memory":  "$.memory",
		"storage": "$.storage",
		"gpu":     "$.gpu",
	} {
		if value := strings.TrimSpace(c.Query(param)); value != "" {
			query = query.Where("json_extract(it_assets.specifications, ?) LIKE ?", jsonPath, "%"+value+"%")
		}
	}

	if value := strings.TrimSpace(c.Query("category_keyword")); value != "" {
		like := "%" + value + "%"
		categoryCodes, _ := resolveAssetSearchAliases(value)
		if len(categoryCodes) > 0 {
			query = query.Where("(it_assets.category LIKE ? OR it_assets.category IN ?)", like, categoryCodes)
		} else {
			query = query.Where("it_assets.category LIKE ?", like)
		}
	}
	if value := strings.TrimSpace(c.Query("ownership")); value != "" {
		query = query.Where("it_assets.ownership = ?", value)
	}
	if value := strings.TrimSpace(c.Query("responsible")); value != "" {
		like := "%" + value + "%"
		query = query.Where(`(EXISTS (
			SELECT 1 FROM users u
			WHERE u.id = it_assets.responsible_user_id
			AND (u.real_name LIKE ? OR u.username LIKE ?)
		) OR EXISTS (
			SELECT 1 FROM users u
			WHERE u.id = it_assets.pending_user_id
			AND (u.real_name LIKE ? OR u.username LIKE ?)
		))`, like, like, like, like)
	}
	if value := strings.TrimSpace(c.Query("department")); value != "" {
		like := "%" + value + "%"
		query = query.Where(`(EXISTS (
			SELECT 1 FROM departments d
			WHERE d.id = it_assets.responsible_department_id
			AND (d.name LIKE ? OR d.code LIKE ?)
		) OR EXISTS (
			SELECT 1 FROM departments d
			WHERE d.id = it_assets.pending_department_id
			AND (d.name LIKE ? OR d.code LIKE ?)
		))`, like, like, like, like)
	}
	if value := strings.TrimSpace(c.Query("warranty_years")); value != "" {
		query = query.Where("CAST(it_assets.warranty_years AS TEXT) LIKE ?", "%"+strings.TrimSuffix(value, "年")+"%")
	}
	if value := strings.TrimSpace(c.Query("original_value")); value != "" {
		query = query.Where("CAST(it_assets.original_value AS TEXT) LIKE ?", "%"+value+"%")
	}
	if value := strings.TrimSpace(c.Query("net_value")); value != "" {
		query = query.Where("CAST(it_assets.net_value AS TEXT) LIKE ?", "%"+value+"%")
	}
	query = applyITAssetDateFilter(query, "it_assets.warranty_end_date", c.Query("warranty_end_date"))
	query = applyITAssetDateFilter(query, "it_assets.inbound_date", c.Query("inbound_date"))

	return query
}

// loadAssetByIdentifier 支持通过资产编号或ID加载资产
func loadAssetByIdentifier(identifier string, base *gorm.DB, asset *model.ITAsset) error {
	identifier = strings.TrimSpace(identifier)
	if unescaped, err := url.PathUnescape(identifier); err == nil {
		identifier = strings.TrimSpace(unescaped)
	}

	assetNo := identifier
	if assetNo != "" {
		tx := base.Where("asset_no = ?", assetNo).Limit(1).Find(asset)
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected > 0 {
			return nil
		}
	}

	if id, convErr := strconv.ParseInt(strings.TrimSpace(identifier), 10, 64); convErr == nil {
		tx := base.Where("id = ?", id).Limit(1).Find(asset)
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected > 0 {
			return nil
		}
	}

	return gorm.ErrRecordNotFound
}

// ListPage 资产列表页面
func (h *AssetHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")

	var roles []string
	if list, ok := rolesVal.([]string); ok {
		roles = list
	} else if roleStr, ok := role.(string); ok && roleStr != "" {
		roles = []string{roleStr}
	}
	rolesCSV := strings.Join(roles, ",")
	canEditAsset := canEditAsset(c)
	canDeleteAsset := hasAssetDeletePermission(c)

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	canAssign := hasAssignPermission(c)
	canExport := hasExportPermission(c)
	canImport := hasImportPermission(c)
	canViewAnomalies := canViewAssetAnomalies(c)
	categories := make([]model.AssetCategory, 0)
	for _, category := range model.AssetCategoryOptions() {
		if strings.TrimSpace(category.Value) == "" {
			continue
		}
		assetType := strings.TrimSpace(category.AssetType)
		if assetType == "" || strings.EqualFold(assetType, model.AssetTypeIT) {
			categories = append(categories, category)
		}
	}

	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok {
		if user.Department != nil && !containsDepartmentID(scopedDeptIDs, user.Department.ID) {
			if len(scopedDeptIDs) == 1 {
				deptID := scopedDeptIDs[0]
				c.Set("asset_scope_department_id", deptID)
				var dept model.Department
				if err := model.DB.First(&dept, deptID).Error; err == nil {
					user.Department = &dept
				}
			}
		}
	}

	c.HTML(http.StatusOK, "assets_index.html", gin.H{
		// ...
		"title":                    util.TitleWithSystemName("资产管理"),
		"page_title":               "资产管理",
		"user":                     user,
		"role":                     role,
		"roles":                    roles,
		"roles_csv":                rolesCSV,
		"can_edit_asset":           canEditAsset,
		"can_delete_asset":         canDeleteAsset,
		"can_assign":               canAssign,
		"can_export":               canExport,
		"can_import":               canImport,
		"can_view_asset_anomalies": canViewAnomalies,
		"categories":               categories,
	})
}

// AcceptancePrintRow 验收入库打印列表行
type AcceptancePrintRow struct {
	ID                  string         `json:"id"`
	WorkflowNo          string         `json:"workflow_no"`
	AcceptWorkflowNo    string         `json:"accept_workflow_no"`
	StartedAt           string         `json:"started_at"`
	AssetName           string         `json:"asset_name"`
	AssetCode           string         `json:"asset_code"`
	Model               string         `json:"model"`
	Category            string         `json:"category"`
	Brand               string         `json:"brand"`
	SN                  string         `json:"sn"`
	FinanceAssetNo      string         `json:"finance_asset_no"`
	InvoiceNo           string         `json:"invoice_no"`
	ContractNo          string         `json:"contract_no"`
	PurchaseRequestNo   string         `json:"purchase_request_no"`
	WarrantyEndDate     string         `json:"warranty_end_date"`
	AcceptedAt          string         `json:"accepted_at"`
	PurchaseHandler     string         `json:"purchase_handler"`
	PurchaseHandledAt   string         `json:"purchase_handled_at"`
	PurchaseComment     string         `json:"purchase_comment"`
	AssetAdminHandler   string         `json:"asset_admin_handler"`
	AssetAdminHandledAt string         `json:"asset_admin_handled_at"`
	AssetAdminComment   string         `json:"asset_admin_comment"`
	ITHandler           string         `json:"it_handler"`
	ITHandledAt         string         `json:"it_handled_at"`
	ITComment           string         `json:"it_comment"`
	FinanceHandler      string         `json:"finance_handler"`
	FinanceHandledAt    string         `json:"finance_handled_at"`
	FinanceComment      string         `json:"finance_comment"`
	AcceptContent       string         `json:"accept_content"`
	FinishTime          string         `json:"finish_time"`
	FormData            model.FormData `json:"-"`
	Printed             bool           `json:"printed"`
}

// AcceptanceAssetDetail 明细表行
type AcceptanceAssetDetail struct {
	AssetNo           string
	Category          string
	Model             string
	SN                string
	Brand             string
	WarrantyEndDate   string
	Price             float64
	PurchaseRequestNo string
}

func computeAcceptanceContent(fd model.FormData) string {
	labels := []struct {
		key   string
		label string
	}{
		{"check_appearance", "外观检查"},
		{"check_attachment", "附件和文档检查"},
		{"check_config", "型号和配置检查"},
		{"check_safety", "安全性检查"},
		{"check_aftersale", "售后维护"},
		{"check_function", "功能测试"},
		{"check_performance", "性能测试"},
		{"check_compatibility", "兼容性测试"},
		{"check_other", "其他检查"},
	}
	parts := make([]string, 0, len(labels))
	for _, item := range labels {
		if v, ok := fd[item.key]; ok {
			str := fmt.Sprintf("%v", v)
			if strings.TrimSpace(str) != "" {
				parts = append(parts, fmt.Sprintf("%s：%s", item.label, str))
			}
		}
	}
	return strings.Join(parts, "\n")
}

func acceptanceCategoryLabel(val string) string {
	v := strings.TrimSpace(val)
	if v == "" {
		return ""
	}
	for _, cat := range model.AssetCategoryOptions() {
		if strings.EqualFold(cat.Value, v) {
			if strings.TrimSpace(cat.Label) != "" {
				return cat.Label
			}
			break
		}
	}
	return val
}

func collectAcceptanceAssets(fd model.FormData) []AcceptanceAssetDetail {
	normalizeSlice := func(value interface{}) []interface{} {
		switch arr := value.(type) {
		case []interface{}:
			return arr
		case []map[string]interface{}:
			out := make([]interface{}, 0, len(arr))
			for _, item := range arr {
				out = append(out, item)
			}
			return out
		default:
			return nil
		}
	}

	getStr := func(m map[string]interface{}, key string) string {
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
			if n, ok := v.(json.Number); ok {
				return strings.TrimSpace(n.String())
			}
			if f, ok := v.(float64); ok {
				return strings.TrimSpace(fmt.Sprintf("%v", f))
			}
		}
		return ""
	}
	getFloat := func(m map[string]interface{}, key string) float64 {
		if v, ok := m[key]; ok {
			switch val := v.(type) {
			case float64:
				return val
			case float32:
				return float64(val)
			case int:
				return float64(val)
			case int64:
				return float64(val)
			case string:
				if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
					return f
				}
			}
		}
		return 0
	}

	assetList := normalizeSlice(fd["asset_list"])
	receiveDetails := normalizeSlice(fd["asset_receive_details"])
	idx := 0
	result := make([]AcceptanceAssetDetail, 0)

	logger.Debug("[DEBUG] collectAcceptanceAssets: assetList= receiveDetails=", "data", len(assetList), len(receiveDetails))

	for _, item := range assetList {
		row, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		rowCategory := acceptanceCategoryLabel(getStr(row, "category"))
		price := getFloat(row, "price")

		// 获取数量，如果未指定则默认为1
		quantity := 1
		if qty, ok := row["quantity"]; ok {
			switch v := qty.(type) {
			case int:
				quantity = v
			case int64:
				quantity = int(v)
			case float64:
				quantity = int(v)
			case json.Number:
				if parsed, err := v.Int64(); err == nil {
					quantity = int(parsed)
				}
			}
		}
		if quantity < 1 {
			quantity = 1
		}

		logger.Debug("[DEBUG] collectAcceptanceAssets: item quantity=%d category=", "data", quantity, rowCategory)

		// 根据数量创建多行，每行对应一个资产
		for i := 0; i < quantity; i++ {
			var detail map[string]interface{}
			detailIdx := idx + i
			if detailIdx < len(receiveDetails) {
				if m, ok := receiveDetails[detailIdx].(map[string]interface{}); ok {
					detail = m
				}
			}

			category := acceptanceCategoryLabel(getStr(detail, "category"))
			if category == "" {
				category = acceptanceCategoryLabel(getStr(detail, "asset_category"))
			}
			if category == "" {
				category = acceptanceCategoryLabel(getStr(detail, "device_category"))
			}
			if category == "" {
				category = rowCategory
			}

			model := getStr(detail, "model")
			if model == "" {
				model = getStr(row, "model")
			}
			brand := getStr(detail, "brand")
			if brand == "" {
				brand = getStr(row, "brand")
			}
			warrantyEndDate := getStr(detail, "warranty_end_date")
			if warrantyEndDate == "" {
				warrantyEndDate = getStr(row, "warranty_end_date")
			}
			sn := getStr(detail, "sn")
			assetNo := getStr(detail, "asset_no")
			purchaseRequestNo := getStr(detail, "purchase_request_no")
			if purchaseRequestNo == "" {
				purchaseRequestNo = getStr(row, "purchase_request_no")
			}

			result = append(result, AcceptanceAssetDetail{
				AssetNo:           assetNo,
				Category:          category,
				Model:             model,
				SN:                sn,
				Brand:             brand,
				WarrantyEndDate:   warrantyEndDate,
				Price:             price,
				PurchaseRequestNo: purchaseRequestNo,
			})
		}
		idx += quantity
	}

	logger.Debug("[DEBUG] collectAcceptanceAssets: result=", "data", len(result))
	return result
}

// AssetOutboundPrintRow 固定资产出库打印列表行
type AssetOutboundPrintRow struct {
	ID                    string         `json:"id"`
	WorkflowNo            string         `json:"workflow_no"`
	ReceiveWorkflowNo     string         `json:"receive_workflow_no"`
	AssetNo               string         `json:"asset_no"`
	Name                  string         `json:"name"`
	Category              string         `json:"category"`
	CategoryLabel         string         `json:"category_label"`
	Model                 string         `json:"model"`
	Brand                 string         `json:"brand"`
	SN                    string         `json:"sn"`
	Quantity              int            `json:"quantity"`
	ResponsibleDepartment string         `json:"responsible_department"`
	ResponsibleUser       string         `json:"responsible_user"`
	Location              string         `json:"location"`
	AssignerRole          string         `json:"assigner_role"`
	AssignerUser          string         `json:"assigner_user"`
	DispatchHandler       string         `json:"dispatch_handler"`
	DispatchHandledAt     string         `json:"dispatch_handled_at"`
	ReceivedAt            string         `json:"received_at"`
	ConfirmMethod         string         `json:"confirm_method"`
	PurchaseOrderNo       string         `json:"purchase_order_no"`
	AcceptanceOrderNo     string         `json:"acceptance_order_no"`
	AssetAdminHandler     string         `json:"asset_admin_handler"`
	AssetAdminHandledAt   string         `json:"asset_admin_handled_at"`
	ITHandler             string         `json:"it_handler"`
	ITHandledAt           string         `json:"it_handled_at"`
	ReceiverConfirm       string         `json:"receiver_confirm"`
	ReceiverConfirmedAt   string         `json:"receiver_confirmed_at"`
	Remark                string         `json:"remark"`
	Printed               bool           `json:"printed"`
	FormData              model.FormData `json:"-" gorm:"column:form_data"`
}

// ListAcceptanceCapitalizationPrint 列出验收转固可打印列表（基于采购入库流程）
func (h *AssetHandler) ListAcceptanceCapitalizationPrint(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	status := strings.TrimSpace(c.DefaultQuery("status", "pending"))
	keyword := strings.TrimSpace(c.DefaultQuery("keyword", ""))
	start := strings.TrimSpace(c.Query("start"))
	end := strings.TrimSpace(c.Query("end"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	query := model.DB.Table("workflow_instances wi").
		Select(`wi.id as id, wi.id as workflow_no, wi.id as accept_workflow_no, wi.created_at as started_at, COALESCE(NULLIF(TRIM(a.model), ''), a.name) as asset_name, a.asset_no as asset_code, a.model as model, a.category as category, a.brand as brand, a.sn as sn, a.finance_asset_no as finance_asset_no, a.invoice_no as invoice_no, a.contract_no as contract_no, a.purchase_request_no as purchase_request_no, CAST(a.warranty_end_date AS TEXT) as warranty_end_date, wi.updated_at as accepted_at, wi.updated_at as finish_time, wi.form_data as form_data,
			(SELECT COALESCE(u1.real_name, u1.username) FROM workflow_steps s1 LEFT JOIN users u1 ON u1.id = s1.handler_id WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_handler,
			(SELECT s1.handled_at FROM workflow_steps s1 WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s1.comment), ''), CASE s1.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s1 WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_comment,
			(SELECT COALESCE(u2.real_name, u2.username) FROM workflow_steps s2 LEFT JOIN users u2 ON u2.id = s2.handler_id WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_handler,
			(SELECT s2.handled_at FROM workflow_steps s2 WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s2.comment), ''), CASE s2.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s2 WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_comment,
			(SELECT COALESCE(u3.real_name, u3.username) FROM workflow_steps s3 LEFT JOIN users u3 ON u3.id = s3.handler_id WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_handler,
			(SELECT s3.handled_at FROM workflow_steps s3 WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s3.comment), ''), CASE s3.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s3 WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_comment,
			(SELECT COALESCE(u4.real_name, u4.username) FROM workflow_steps s4 LEFT JOIN users u4 ON u4.id = s4.handler_id WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_handler,
			(SELECT s4.handled_at FROM workflow_steps s4 WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s4.comment), ''), CASE s4.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s4 WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_comment`).
		Joins("LEFT JOIN it_assets a ON a.id = wi.business_id").
		Where("wi.business_type = ?", model.BusinessTypePurchaseEntry).
		Where("(wi.status IN ? OR (wi.status = ? AND wi.current_step >= ?))", []string{model.WorkflowStatusApproved, model.WorkflowStatusCompleted}, model.WorkflowStatusPending, 4)
	query = applyWorkflowDateRangeFilter(query, "wi.updated_at", start, end)

	var baseRows []AcceptancePrintRow
	query.Order("wi.updated_at DESC").Scan(&baseRows)

	type acceptanceListGroup struct {
		Row        AcceptancePrintRow
		AssetCount int
		FirstAsset string
	}
	groupedByBatch := make(map[string]*acceptanceListGroup)
	groupOrder := make([]string, 0)
	for i := range baseRows {
		baseRows[i].Printed = false
		assetCount := 1
		firstAssetNo := strings.TrimSpace(baseRows[i].AssetCode)
		details := []AcceptanceAssetDetail{}
		if baseRows[i].FormData != nil {
			baseRows[i].AcceptContent = computeAcceptanceContent(baseRows[i].FormData)
			details = collectAcceptanceAssetsForPrint(baseRows[i].FormData)
			if len(details) > 0 {
				assetCount = len(details)
				firstAssetNo = strings.TrimSpace(details[0].AssetNo)
				if len(details) > 1 {
					if firstAssetNo == "" {
						firstAssetNo = "多资产"
					}
					baseRows[i].AssetCode = fmt.Sprintf("%s 等%d项", firstAssetNo, len(details))
				} else if strings.TrimSpace(baseRows[i].AssetCode) == "" {
					baseRows[i].AssetCode = firstAssetNo
				}
				if firstAssetNo != "" {
					firstAssetNo = strings.TrimSpace(details[0].AssetNo)
				}
			}
		}
		if baseRows[i].StartedAt != "" {
			if t, err := time.Parse(time.RFC3339, baseRows[i].StartedAt); err == nil {
				baseRows[i].StartedAt = t.Format("2006-01-02 15:04")
			}
		}
		if baseRows[i].AcceptedAt != "" {
			if t, err := time.Parse(time.RFC3339, baseRows[i].AcceptedAt); err == nil {
				baseRows[i].AcceptedAt = t.Format("2006-01-02 15:04")
			}
		}
		if baseRows[i].FinishTime != "" {
			if t, err := time.Parse(time.RFC3339, baseRows[i].FinishTime); err == nil {
				baseRows[i].FinishTime = t.Format("2006-01-02 15:04")
			}
		}
		if !containsKeywordMatch(keyword, baseRows[i].WorkflowNo, baseRows[i].AssetCode, baseRows[i].AssetName, baseRows[i].Model, baseRows[i].Category, baseRows[i].Brand, baseRows[i].SN, baseRows[i].PurchaseRequestNo, baseRows[i].ContractNo) &&
			!containsAcceptanceDetailKeywordMatch(keyword, details) {
			continue
		}
		batchKey := acceptanceBatchGroupKeyForWorkflow(baseRows[i], baseRows[i].WorkflowNo)
		group, exists := groupedByBatch[batchKey]
		if !exists {
			group = &acceptanceListGroup{Row: baseRows[i]}
			groupedByBatch[batchKey] = group
			groupOrder = append(groupOrder, batchKey)
		}
		group.AssetCount += maxInt(assetCount, 1)
		if group.FirstAsset == "" && strings.TrimSpace(firstAssetNo) != "" {
			group.FirstAsset = strings.TrimSpace(firstAssetNo)
		}
	}

	filteredByKeyword := make([]AcceptancePrintRow, 0, len(groupOrder))
	for _, key := range groupOrder {
		group := groupedByBatch[key]
		if group == nil {
			continue
		}
		row := group.Row
		if group.AssetCount > 1 {
			first := strings.TrimSpace(group.FirstAsset)
			if first == "" {
				first = "多资产"
			}
			row.AssetCode = fmt.Sprintf("%s 等%d项", first, group.AssetCount)
		} else if strings.TrimSpace(row.AssetCode) == "" {
			row.AssetCode = strings.TrimSpace(group.FirstAsset)
		}
		filteredByKeyword = append(filteredByKeyword, row)
	}
	filteredIDs := make([]string, 0, len(filteredByKeyword))
	for _, row := range filteredByKeyword {
		id := strings.TrimSpace(row.ID)
		if id != "" {
			filteredIDs = append(filteredIDs, id)
		}
	}
	printedSet, err := loadPrintedRecordSet(model.PrintTypeAcceptance, filteredIDs)
	if err != nil {
		util.InternalError(c, "加载打印状态失败: "+err.Error())
		return
	}
	for i := range filteredByKeyword {
		_, filteredByKeyword[i].Printed = printedSet[strings.TrimSpace(filteredByKeyword[i].ID)]
	}

	filtered := filteredByKeyword
	switch status {
	case "printed":
		printedRows := make([]AcceptancePrintRow, 0, len(filteredByKeyword))
		for _, row := range filteredByKeyword {
			if row.Printed {
				printedRows = append(printedRows, row)
			}
		}
		filtered = printedRows
	case "pending":
		pendingRows := make([]AcceptancePrintRow, 0, len(filteredByKeyword))
		for _, row := range filteredByKeyword {
			if !row.Printed {
				pendingRows = append(pendingRows, row)
			}
		}
		filtered = pendingRows
	case "":
		filtered = filteredByKeyword
	default:
		filtered = []AcceptancePrintRow{}
	}

	total := int64(len(filtered))
	totalPages := 1
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(pageSize)))
	}
	startIdx := (page - 1) * pageSize
	if startIdx < 0 {
		startIdx = 0
	}
	endIdx := startIdx + pageSize
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	items := filtered[startIdx:endIdx]

	util.Success(c, gin.H{
		"items":       items,
		"total":       total,
		"total_pages": totalPages,
	})
}

// ExportAcceptanceCapitalizationPrint 生成验收转固单 PDF
func (h *AssetHandler) ExportAcceptanceCapitalizationPrint(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		util.BadRequest(c, "请选择要打印的验收转固单")
		return
	}
	selections := parseWorkflowDetailSelections(req.IDs)
	workflowIDs := workflowIDsFromSelections(selections)
	if len(workflowIDs) == 0 {
		util.BadRequest(c, "请选择要打印的验收转固单")
		return
	}

	var baseRows []AcceptancePrintRow
	model.DB.Table("workflow_instances wi").
		Select(`wi.id as id, wi.id as workflow_no, wi.id as accept_workflow_no, COALESCE(NULLIF(TRIM(a.model), ''), a.name) as asset_name, a.asset_no as asset_code, a.model as model, a.category as category, a.brand as brand, a.sn as sn, a.finance_asset_no as finance_asset_no, a.invoice_no as invoice_no, a.contract_no as contract_no, a.purchase_request_no as purchase_request_no, CAST(a.warranty_end_date AS TEXT) as warranty_end_date, wi.updated_at as accepted_at, wi.updated_at as finish_time, wi.form_data as form_data,
			(SELECT COALESCE(u1.real_name, u1.username) FROM workflow_steps s1 LEFT JOIN users u1 ON u1.id = s1.handler_id WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_handler,
			(SELECT s1.handled_at FROM workflow_steps s1 WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s1.comment), ''), CASE s1.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s1 WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_comment,
			(SELECT COALESCE(u2.real_name, u2.username) FROM workflow_steps s2 LEFT JOIN users u2 ON u2.id = s2.handler_id WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_handler,
			(SELECT s2.handled_at FROM workflow_steps s2 WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s2.comment), ''), CASE s2.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s2 WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_comment,
			(SELECT COALESCE(u3.real_name, u3.username) FROM workflow_steps s3 LEFT JOIN users u3 ON u3.id = s3.handler_id WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_handler,
			(SELECT s3.handled_at FROM workflow_steps s3 WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s3.comment), ''), CASE s3.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s3 WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_comment,
			(SELECT COALESCE(u4.real_name, u4.username) FROM workflow_steps s4 LEFT JOIN users u4 ON u4.id = s4.handler_id WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_handler,
			(SELECT s4.handled_at FROM workflow_steps s4 WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s4.comment), ''), CASE s4.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s4 WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_comment`).
		Joins("LEFT JOIN it_assets a ON a.id = wi.business_id").
		Where("wi.business_type = ?", model.BusinessTypePurchaseEntry).
		Where("wi.id IN ?", workflowIDs).
		Scan(&baseRows)

	baseByID := make(map[string]AcceptancePrintRow, len(baseRows))
	for _, row := range baseRows {
		baseByID[strings.TrimSpace(row.ID)] = row
	}

	rows := make([]AcceptancePrintRow, 0, len(workflowIDs))
	for _, workflowID := range workflowIDs {
		base, ok := baseByID[workflowID]
		if !ok {
			continue
		}
		expandedRows := expandAcceptanceRowsByDetails(base)
		indexes := selectedDetailIndexesForWorkflow(selections, workflowID, len(expandedRows))
		if len(indexes) == 0 {
			indexes = selectedDetailIndexesForWorkflow([]workflowDetailSelection{{WorkflowID: workflowID, DetailIndex: -1}}, workflowID, len(expandedRows))
		}
		for _, idx := range indexes {
			if idx >= 0 && idx < len(expandedRows) {
				rows = append(rows, expandedRows[idx])
			}
		}
	}

	selectedBatchKeySet := make(map[string]struct{})
	selectedPrefixSet := make(map[string]struct{})
	for _, workflowID := range workflowIDs {
		if prefix := workflowBatchPrefix(workflowID); prefix != "" {
			selectedPrefixSet[prefix] = struct{}{}
		}
	}
	for _, row := range rows {
		if key := strings.TrimSpace(acceptanceBatchGroupKey(row)); key != "" {
			selectedBatchKeySet[key] = struct{}{}
		}
	}

	if len(selectedBatchKeySet) > 0 && len(selectedPrefixSet) > 0 {
		selectClause := `wi.id as id, wi.id as workflow_no, wi.id as accept_workflow_no, COALESCE(NULLIF(TRIM(a.model), ''), a.name) as asset_name, a.asset_no as asset_code, a.model as model, a.category as category, a.brand as brand, a.sn as sn, a.finance_asset_no as finance_asset_no, a.invoice_no as invoice_no, a.contract_no as contract_no, a.purchase_request_no as purchase_request_no, CAST(a.warranty_end_date AS TEXT) as warranty_end_date, wi.updated_at as accepted_at, wi.updated_at as finish_time, wi.form_data as form_data,
			(SELECT COALESCE(u1.real_name, u1.username) FROM workflow_steps s1 LEFT JOIN users u1 ON u1.id = s1.handler_id WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_handler,
			(SELECT s1.handled_at FROM workflow_steps s1 WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s1.comment), ''), CASE s1.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s1 WHERE s1.instance_id = wi.id AND s1.step_no = 1 ORDER BY s1.handled_at DESC LIMIT 1) AS purchase_comment,
			(SELECT COALESCE(u2.real_name, u2.username) FROM workflow_steps s2 LEFT JOIN users u2 ON u2.id = s2.handler_id WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_handler,
			(SELECT s2.handled_at FROM workflow_steps s2 WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s2.comment), ''), CASE s2.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s2 WHERE s2.instance_id = wi.id AND s2.step_no = 2 ORDER BY s2.handled_at DESC LIMIT 1) AS asset_admin_comment,
			(SELECT COALESCE(u3.real_name, u3.username) FROM workflow_steps s3 LEFT JOIN users u3 ON u3.id = s3.handler_id WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_handler,
			(SELECT s3.handled_at FROM workflow_steps s3 WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s3.comment), ''), CASE s3.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s3 WHERE s3.instance_id = wi.id AND (s3.role = 'it_engineer' OR (COALESCE(TRIM(s3.role), '') = '' AND s3.step_no = 3)) ORDER BY s3.handled_at DESC LIMIT 1) AS it_comment,
			(SELECT COALESCE(u4.real_name, u4.username) FROM workflow_steps s4 LEFT JOIN users u4 ON u4.id = s4.handler_id WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_handler,
			(SELECT s4.handled_at FROM workflow_steps s4 WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_handled_at,
			(SELECT COALESCE(NULLIF(TRIM(s4.comment), ''), CASE s4.action WHEN 'approve' THEN '通过' WHEN 'reject' THEN '拒绝' ELSE '' END) FROM workflow_steps s4 WHERE s4.instance_id = wi.id AND (s4.role = 'finance' OR (COALESCE(TRIM(s4.role), '') = '' AND s4.step_no IN (4, 5))) ORDER BY s4.handled_at DESC LIMIT 1) AS finance_comment`

		for prefix := range selectedPrefixSet {
			var siblingBases []AcceptancePrintRow
			model.DB.Table("workflow_instances wi").
				Select(selectClause).
				Joins("LEFT JOIN it_assets a ON a.id = wi.business_id").
				Where("wi.business_type = ?", model.BusinessTypePurchaseEntry).
				Where("wi.status IN ?", []string{model.WorkflowStatusApproved, model.WorkflowStatusCompleted}).
				Where("wi.id LIKE ?", prefix+"%").
				Scan(&siblingBases)
			for _, sibling := range siblingBases {
				wid := strings.TrimSpace(sibling.ID)
				if wid == "" {
					continue
				}
				baseByID[wid] = sibling
			}
		}

		rowByID := make(map[string]AcceptancePrintRow)
		for _, row := range rows {
			rowByID[strings.TrimSpace(row.ID)] = row
		}
		for workflowID, base := range baseByID {
			expandedRows := expandAcceptanceRowsByDetails(base)
			for _, row := range expandedRows {
				batchKey := acceptanceBatchGroupKeyForWorkflow(row, workflowID)
				if _, ok := selectedBatchKeySet[batchKey]; !ok {
					continue
				}
				rowByID[strings.TrimSpace(row.ID)] = row
			}
		}
		rows = make([]AcceptancePrintRow, 0, len(rowByID))
		for _, row := range rowByID {
			rows = append(rows, row)
		}
		sort.SliceStable(rows, func(i, j int) bool {
			leftKey := acceptanceBatchGroupKey(rows[i])
			rightKey := acceptanceBatchGroupKey(rows[j])
			if leftKey != rightKey {
				return leftKey < rightKey
			}
			leftWorkflowID, leftDetail := splitWorkflowDetailID(rows[i].ID)
			rightWorkflowID, rightDetail := splitWorkflowDetailID(rows[j].ID)
			if leftWorkflowID != rightWorkflowID {
				return leftWorkflowID < rightWorkflowID
			}
			return leftDetail < rightDetail
		})
	}

	for i := range rows {
		if rows[i].FormData != nil {
			rows[i].AcceptContent = computeAcceptanceContent(rows[i].FormData)
		}
		if rows[i].AcceptedAt != "" {
			if t, err := time.Parse(time.RFC3339, rows[i].AcceptedAt); err == nil {
				rows[i].AcceptedAt = t.Format("2006-01-02 15:04")
			}
		}
	}

	if len(rows) == 0 {
		util.BadRequest(c, "未找到可打印的记录")
		return
	}

	// 加载验收转固模板（表格模式）
	tpl := model.DefaultAcceptanceCapitalizationTemplate()
	if err := model.GetJSONSetting(model.SettingPrintAcceptanceCapitalizationTemplate, &tpl); err != nil {
		logger.Error("ExportAcceptanceCapitalizationPrint: load template failed:, use default", "error", err)

	}
	if tpl.Grid.Rows <= 0 || tpl.Grid.Cols <= 0 || len(tpl.Grid.Cells) == 0 || model.IsLegacyAcceptanceCapitalizationTemplate(tpl) {
		tpl = model.DefaultAcceptanceCapitalizationTemplate()
	}
	tpl = model.NormalizeLabelTemplateWithDefaults(tpl, model.AcceptanceDefaultPage)
	tpl = sanitizePrintTemplateForPDF(tpl)
	maxDetailRowsPerPage := acceptanceDetailRowsPerPageFromTemplate(tpl, 8)
	page := tpl.Page
	leftMargin := 8.0
	topMargin := 8.0
	if page.Width <= leftMargin*2 {
		leftMargin = math.Max(2, page.Width/12)
	}
	if page.Height <= topMargin*2 {
		topMargin = math.Max(2, page.Height/12)
	}

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		OrientationStr: "P",
		UnitStr:        "mm",
		Size:           gofpdf.SizeType{Wd: page.Width, Ht: page.Height},
	})
	pdf.SetMargins(leftMargin, topMargin, leftMargin)
	pdf.SetAutoPageBreak(false, 0)

	// 加载中文字体，优先使用内嵌 SourceHanSans，失败回退到系统路径，再回退 Helvetica
	fontName := "sourcehansans"
	fontLoaded := false
	if data, err := web.FS.ReadFile("static/fonts/SourceHanSansSC-Regular.otf"); err == nil {
		pdf.AddUTF8FontFromBytes(fontName, "", data)
		if err := pdf.Error(); err == nil {
			fontLoaded = true
		} else {
			pdf.SetError(nil)
		}
	}
	if !fontLoaded {
		candidates := []string{
			filepath.Join(".", "web", "static", "fonts", "SourceHanSansSC-Regular.otf"),
		}
		if exe, err := os.Executable(); err == nil {
			exeDir := filepath.Dir(exe)
			candidates = append([]string{filepath.Join(exeDir, "web", "static", "fonts", "SourceHanSansSC-Regular.otf")}, candidates...)
		}
		for _, fp := range candidates {
			// #nosec G304 -- candidates point at app-bundled static font directory.
			data, err := os.ReadFile(fp)
			if err != nil {
				continue
			}
			pdf.AddUTF8FontFromBytes(fontName, "", data)
			if err := pdf.Error(); err != nil {
				pdf.SetError(nil)
				continue
			}
			fontLoaded = true
			break
		}
	}
	if !fontLoaded {
		fontName = "Helvetica"
		pdf.SetError(nil)
	}

	// 按批次聚合：同次提交同采购申请单生成一页，流程内多资产按行展示
	groupedByBatch := make(map[string][]AcceptancePrintRow)
	batchOrder := make([]string, 0)
	for _, row := range rows {
		batchKey := acceptanceBatchGroupKey(row)
		if _, exists := groupedByBatch[batchKey]; !exists {
			batchOrder = append(batchOrder, batchKey)
		}
		groupedByBatch[batchKey] = append(groupedByBatch[batchKey], row)
	}

	for _, batchKey := range batchOrder {
		purchaseRows := groupedByBatch[batchKey]
		if len(purchaseRows) == 0 {
			continue
		}

		detailSpacing := 4.0
		detailHeaderHeight := 7.0
		detailRowHeight := 7.0
		grid := tpl.Grid
		gridLeft := leftMargin
		gridTop := topMargin
		gridWidth := page.Width - leftMargin*2
		maxDetailArea := page.Height * 0.45
		detailArea := detailSpacing + detailHeaderHeight + detailRowHeight*float64(len(purchaseRows))
		if detailArea > maxDetailArea {
			detailArea = maxDetailArea
		}
		gridHeight := page.Height - topMargin*2 - detailArea
		if gridHeight < page.Height*0.35 {
			gridHeight = page.Height * 0.35
		}
		availableDetailHeight := page.Height - topMargin*2 - gridHeight - detailSpacing
		rowsPerPage := len(purchaseRows)
		if availableDetailHeight > detailHeaderHeight {
			rowsPerPage = int(math.Floor((availableDetailHeight - detailHeaderHeight) / detailRowHeight))
		}
		if rowsPerPage < 1 {
			rowsPerPage = 1
		}
		if rowsPerPage > maxDetailRowsPerPage {
			rowsPerPage = maxDetailRowsPerPage
		}

		for start := 0; start < len(purchaseRows); start += rowsPerPage {
			end := start + rowsPerPage
			if end > len(purchaseRows) {
				end = len(purchaseRows)
			}
			pageDetailRows := purchaseRows[start:end]

			pdf.AddPage()
			pdf.SetFont(fontName, "", 11)
			if err := pdf.Error(); err != nil {
				pdf.SetError(nil)
				pdf.SetFont("Helvetica", "", 11)
				fontName = "Helvetica"
			}

			if grid.Rows > 0 && grid.Cols > 0 {
				rowH := gridHeight / float64(grid.Rows)
				colW := gridWidth / float64(grid.Cols)

				borderMode := strings.ToLower(strings.TrimSpace(tpl.Border))
				if borderMode == "all" || borderMode == "outer" {
					pdf.Rect(gridLeft, gridTop, gridWidth, gridHeight, "D")
				}
				for r := 0; r < grid.Rows; r++ {
					for cIdx := 0; cIdx < grid.Cols; cIdx++ {
						cell := grid.Cells[r][cIdx]
						if cell.Hidden || strings.EqualFold(cell.Type, "empty") {
							continue
						}
						x := gridLeft + float64(cIdx)*colW
						y := gridTop + float64(r)*rowH
						w := colW * float64(maxInt(cell.ColSpan, 1))
						h := rowH * float64(maxInt(cell.RowSpan, 1))
						if borderMode != "none" {
							pdf.Rect(x, y, w, h, "D")
						}
						switch strings.ToLower(strings.TrimSpace(cell.Type)) {
						case "field":
							if isAcceptanceAggregatedAssetLineField(cell.Key) {
								continue
							}
							setPDFCellFont(pdf, fontName, cell, 11)
							val := formatAcceptanceField(pageDetailRows[0], cell.Key)
							if isAcceptanceDetailPlaceholderField(cell) && (len(pageDetailRows) > 1 || strings.TrimSpace(cell.Label) == "") {
								val = formatMultipleAssetsField(pageDetailRows, cell.Key)
								maxLines := minInt(maxInt(maxInt(len(pageDetailRows), 1), maxInt(cell.RowSpan, 1)), 16)
								drawPDFCellTextWithMaxLines(pdf, x, y, w, h, strings.TrimSpace(val), alignToPDF(cell.Align), cell.Bold, maxLines)
								continue
							}
							label := strings.TrimSpace(cell.Label)
							if label == "" {
								label = formatAcceptanceLabel(cell.Key)
							}
							content := strings.TrimSpace(fmt.Sprintf("%s：%s", label, val))
							drawPDFCellText(pdf, x, y, w, h, content, alignToPDF(cell.Align), cell.Bold)
						case "text":
							setPDFCellFont(pdf, fontName, cell, 11)
							text := strings.TrimSpace(cell.Label)
							drawPDFCellText(pdf, x, y, w, h, text, alignToPDF(cell.Align), cell.Bold)
						default:
							// skip unsupported types for acceptance
						}
					}
				}
			}

			detailTop := gridTop + gridHeight + detailSpacing
			drawAcceptanceAssetInfoTable(pdf, fontName, gridLeft, detailTop, gridWidth, pageDetailRows, start+1, detailHeaderHeight, detailRowHeight)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		util.InternalError(c, "生成 PDF 失败: "+err.Error())
		return
	}
	uid, uname := currentPrintOperator(c)
	if err := model.UpsertPrintRecords(model.PrintTypeAcceptance, req.IDs, uid, uname); err != nil {
		util.InternalError(c, "保存打印记录失败: "+err.Error())
		return
	}

	filename := url.QueryEscape("验收转固单.pdf")
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", filename))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

// PrintIndexPage 打印管理入口页（资产标签与验收转固打印）
func (h *AssetHandler) PrintIndexPage(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	userID, _ := c.Get("user_id")
	roleVal, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")

	var roles []string
	if list, ok := rolesVal.([]string); ok {
		roles = list
	} else if roleStr, ok := roleVal.(string); ok && roleStr != "" {
		roles = []string{roleStr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "print_index.html", gin.H{
		"title":      util.TitleWithSystemName("打印管理"),
		"page_title": "打印管理",
		"user":       user,
		"role":       roleVal,
		"roles":      roles,
		"roles_str":  rolesStr,
	})
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func alignToPDF(align string) string {
	switch strings.ToLower(strings.TrimSpace(align)) {
	case "center":
		return "C"
	case "right":
		return "R"
	default:
		// 明确指定左对齐，避免空值导致回退行为不一致
		return "L"
	}
}

func isAcceptanceDetailPlaceholderField(cell model.LabelCell) bool {
	if strings.ToLower(strings.TrimSpace(cell.Type)) != "field" {
		return false
	}
	key := strings.ToLower(strings.TrimSpace(cell.Key))
	switch key {
	case "asset_no", "asset_code", "name", "asset_name", "model", "category", "category_label", "sn", "brand", "warranty_end_date", "quantity", "remark", "price", "unit_price", "purchase_price", "asset_info_line", "asset_info":
		return true
	default:
		return false
	}
}

func sanitizePrintTemplateForPDF(tpl model.LabelTemplateSetting) model.LabelTemplateSetting {
	tpl.Title = sanitizePDFText(tpl.Title)
	tpl.Subtitle = sanitizePDFText(tpl.Subtitle)
	for r := 0; r < tpl.Grid.Rows; r++ {
		if r >= len(tpl.Grid.Cells) {
			break
		}
		for c := 0; c < tpl.Grid.Cols; c++ {
			if c >= len(tpl.Grid.Cells[r]) {
				break
			}
			cell := tpl.Grid.Cells[r][c]
			cell.Label = sanitizePDFText(cell.Label)
			tpl.Grid.Cells[r][c] = cell
		}
	}
	return tpl
}

func sanitizePDFText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	replacer := strings.NewReplacer(
		"\uFFFD", "",
		"━", "-",
		"✅", "",
		"📋", "",
		"📦", "",
		"👥", "",
		"🛒", "",
		"💻", "",
		"💰", "",
		"🔍", "",
		"✍", "",
		"🏢", "",
		"💼", "",
		"📤", "",
		"👤", "",
		"📝", "",
		"👨", "",
		"👩", "",
		"‍", "",
		"️", "",
	)
	s = replacer.Replace(s)

	out := make([]rune, 0, len(s))
	for _, r := range s {
		if unicode.IsControl(r) {
			continue
		}
		if (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) {
			continue
		}
		out = append(out, r)
	}

	return strings.TrimSpace(string(out))
}

func effectiveCellFontSize(cell model.LabelCell, fallback float64) float64 {
	size := cell.FontSize
	if size <= 0 {
		size = fallback
	}
	if size < 5 {
		size = 5
	}
	if size > 24 {
		size = 24
	}
	return size
}

func setPDFCellFont(pdf *gofpdf.Fpdf, fontName string, cell model.LabelCell, fallback float64) {
	size := effectiveCellFontSize(cell, fallback)
	pdf.SetFont(fontName, "", size)
	if err := pdf.Error(); err == nil {
		return
	}
	pdf.SetError(nil)
	pdf.SetFont(fontName, "", size)
	if err := pdf.Error(); err == nil {
		return
	}
	pdf.SetError(nil)
	pdf.SetFont("Helvetica", "", size)
}

func fitPDFTextWithEllipsis(pdf *gofpdf.Fpdf, text string, maxWidth float64) string {
	content := strings.TrimSpace(text)
	if content == "" || maxWidth <= 0 {
		return ""
	}
	if pdf.GetStringWidth(content) <= maxWidth {
		return content
	}
	ellipsis := "..."
	if pdf.GetStringWidth(ellipsis) > maxWidth {
		return ""
	}
	runes := []rune(content)
	lo, hi := 0, len(runes)
	best := 0
	for lo <= hi {
		mid := (lo + hi) / 2
		candidate := string(runes[:mid]) + ellipsis
		if pdf.GetStringWidth(candidate) <= maxWidth {
			best = mid
			lo = mid + 1
			continue
		}
		hi = mid - 1
	}
	return string(runes[:best]) + ellipsis
}

func wrapPDFTextByWidth(pdf *gofpdf.Fpdf, text string, maxWidth float64) []string {
	content := strings.TrimSpace(text)
	if content == "" || maxWidth <= 0 {
		return nil
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")

	runes := []rune(content)
	lines := make([]string, 0, 2)
	current := make([]rune, 0, len(runes))

	flushCurrent := func() {
		if len(current) == 0 {
			return
		}
		line := strings.TrimSpace(string(current))
		if line != "" {
			lines = append(lines, line)
		}
		current = current[:0]
	}

	for _, r := range runes {
		if r == '\n' {
			flushCurrent()
			continue
		}
		candidate := append(current, r)
		if len(current) == 0 || pdf.GetStringWidth(string(candidate)) <= maxWidth {
			current = candidate
			continue
		}
		flushCurrent()
		current = append(current, r)
	}
	flushCurrent()

	return lines
}

func limitWrappedPDFLines(pdf *gofpdf.Fpdf, lines []string, maxWidth float64, maxLines int) []string {
	if len(lines) == 0 || maxLines <= 0 || len(lines) <= maxLines {
		return lines
	}
	if maxLines == 1 {
		return []string{fitPDFTextWithEllipsis(pdf, strings.Join(lines, ""), maxWidth)}
	}
	head := make([]string, 0, maxLines)
	head = append(head, lines[:maxLines-1]...)
	tail := strings.Join(lines[maxLines-1:], "")
	head = append(head, fitPDFTextWithEllipsis(pdf, tail, maxWidth))
	return head
}

func drawPDFCellTextWithMaxLines(pdf *gofpdf.Fpdf, x, y, w, h float64, text, align string, bold bool, maxLines int) {
	if w <= 0 || h <= 0 {
		return
	}
	const horizontalPadding = 0.2
	maxTextWidth := w - horizontalPadding*2
	if maxTextWidth <= 0 {
		return
	}

	if maxLines <= 1 {
		content := fitPDFTextWithEllipsis(pdf, text, maxTextWidth)
		if content == "" {
			return
		}
		pdf.ClipRect(x, y, w, h, false)
		pdf.SetXY(x+horizontalPadding, y)
		pdf.CellFormat(maxTextWidth, h, content, "", 0, align, false, 0, "")
		if bold {
			pdf.SetXY(x+horizontalPadding+0.12, y)
			pdf.CellFormat(maxTextWidth, h, content, "", 0, align, false, 0, "")
		}
		pdf.ClipEnd()
		return
	}

	lines := wrapPDFTextByWidth(pdf, text, maxTextWidth)
	lines = limitWrappedPDFLines(pdf, lines, maxTextWidth, maxLines)
	if len(lines) == 0 {
		return
	}

	lineHeight := h / float64(len(lines))
	if lineHeight > 3.2 {
		lineHeight = 3.2
	}
	totalHeight := lineHeight * float64(len(lines))
	startY := y + (h-totalHeight)/2

	pdf.ClipRect(x, y, w, h, false)
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lineY := startY + float64(i)*lineHeight
		pdf.SetXY(x+horizontalPadding, lineY)
		pdf.CellFormat(maxTextWidth, lineHeight, line, "", 0, align, false, 0, "")
		if bold {
			pdf.SetXY(x+horizontalPadding+0.12, lineY)
			pdf.CellFormat(maxTextWidth, lineHeight, line, "", 0, align, false, 0, "")
		}
	}
	pdf.ClipEnd()
}

func drawPDFCellText(pdf *gofpdf.Fpdf, x, y, w, h float64, text, align string, bold bool) {
	drawPDFCellTextWithMaxLines(pdf, x, y, w, h, text, align, bold, 1)
}

// LabelData 导出资产标签PDF（60x40，单页单标签，可多页）
func (h *AssetHandler) LabelData(c *gin.Context) {
	idsParam := strings.TrimSpace(c.Query("ids"))
	category := strings.TrimSpace(c.Query("category"))
	userID := middleware.GetCurrentUserID(c)

	query := buildAssetListQuery(c)
	if userID == 0 {
		util.Forbidden(c, "无法识别当前用户")
		return
	}

	privilegedRoles := map[string]struct{}{
		model.RoleAdmin:      {},
		model.RolePurchase:   {},
		model.RoleAssetAdmin: {},
		model.RoleITEngineer: {},
		model.RoleFinance:    {},
	}
	isPrivileged := false
	for _, r := range middleware.GetCurrentRoles(c) {
		if _, ok := privilegedRoles[r]; ok {
			isPrivileged = true
			break
		}
	}
	if !isPrivileged {
		query = query.Where("responsible_user_id = ? OR pending_user_id = ?", userID, userID)
	}
	if category != "" {
		query = query.Where("category = ?", category)
	}

	if idsParam != "" {
		parts := strings.Split(idsParam, ",")
		var ids []int64
		for _, p := range parts {
			if id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			util.BadRequest(c, "请选择要打印的资产")
			return
		}
		query = query.Where("id IN ?", ids)
	}

	var assets []model.ITAsset
	query.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Order("created_at DESC").
		Find(&assets)
	if len(assets) > 1 {
		uniq := make([]model.ITAsset, 0, len(assets))
		seen := make(map[int64]struct{}, len(assets))
		for _, item := range assets {
			if _, ok := seen[item.ID]; ok {
				continue
			}
			seen[item.ID] = struct{}{}
			uniq = append(uniq, item)
		}
		assets = uniq
	}

	if len(assets) == 0 {
		util.BadRequest(c, "未找到可打印的资产")
		return
	}

	if deptPaths, err := model.LoadDepartmentFullPathMap(); err == nil {
		for i := range assets {
			if assets[i].ResponsibleDepartment != nil {
				if path, ok := deptPaths[assets[i].ResponsibleDepartment.ID]; ok {
					assets[i].ResponsibleDepartment.FullPath = path
				}
			}
			if assets[i].PendingDepartment != nil {
				if path, ok := deptPaths[assets[i].PendingDepartment.ID]; ok {
					assets[i].PendingDepartment.FullPath = path
				}
			}
			if assets[i].ResponsibleUser != nil && len(assets[i].ResponsibleUser.Departments) > 0 {
				for j := range assets[i].ResponsibleUser.Departments {
					if path, ok := deptPaths[assets[i].ResponsibleUser.Departments[j].ID]; ok {
						assets[i].ResponsibleUser.Departments[j].FullPath = path
					}
				}
			}
			if assets[i].PendingUser != nil && len(assets[i].PendingUser.Departments) > 0 {
				for j := range assets[i].PendingUser.Departments {
					if path, ok := deptPaths[assets[i].PendingUser.Departments[j].ID]; ok {
						assets[i].PendingUser.Departments[j].FullPath = path
					}
				}
			}
		}
	}

	cfg := config.GetConfig()
	baseURL, _ := model.GetSettingValue("server.base_url")
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			scheme := "http"
			if c.Request.TLS != nil {
				scheme = "https"
			}
			host := strings.TrimSpace(c.Request.Host)
			if host == "" {
				host = fmt.Sprintf("localhost:%d", cfg.Server.Port)
			}
			baseURL = fmt.Sprintf("%s://%s", scheme, host)
		}
	}

	tpl := model.DefaultLabelTemplate()
	if err := model.GetJSONSetting(model.SettingPrintLabelTemplate, &tpl); err != nil {
		logger.Error("LabelData: load template failed:, use default", "error", err)

	}
	if model.IsLegacyLabelTemplate(tpl) {
		tpl = model.DefaultLabelTemplate()
	}
	tpl = model.NormalizeLabelTemplateWithDefaults(tpl, model.LabelDefaultPage)
	tpl = sanitizePrintTemplateForPDF(tpl)

	page := tpl.Page
	leftMargin := 0.0
	topMargin := 0.0

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		OrientationStr: "P",
		UnitStr:        "mm",
		Size:           gofpdf.SizeType{Wd: page.Width, Ht: page.Height},
	})
	pdf.SetMargins(leftMargin, topMargin, leftMargin)
	pdf.SetAutoPageBreak(false, 0)

	// 加载中文字体（优先 OTF），兼容不同运行目录与嵌入资源
	fontName := "sourcehansans"
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	fontCandidates := []string{
		filepath.Join(exeDir, "web", "static", "fonts", "SourceHanSansSC-Regular.otf"),
		filepath.Join(".", "web", "static", "fonts", "SourceHanSansSC-Regular.otf"),
	}
	// 优先使用嵌入的静态字体，失败再回落到外部路径
	loadedFont := false
	if data, err := web.FS.ReadFile("static/fonts/SourceHanSansSC-Regular.otf"); err == nil {
		pdf.AddUTF8FontFromBytes(fontName, "", data)
		if err := pdf.Error(); err == nil {
			logger.Info("LabelData: font loaded from embedded static/fonts/SourceHanSansSC-Regular.otf")

			loadedFont = true
		} else {
			logger.Error("LabelData: load embedded font failed:", "error", err)

			pdf.SetError(nil)
		}
	}
	if !loadedFont {
		for _, fp := range fontCandidates {
			absFP := fp
			if !filepath.IsAbs(absFP) {
				if tmp, err := filepath.Abs(absFP); err == nil {
					absFP = tmp
				}
			}
			// #nosec G304 -- fontCandidates are app-bundled static font paths under web/static/fonts.
			data, err := os.ReadFile(absFP)
			if err != nil {
				continue
			}
			pdf.AddUTF8FontFromBytes(fontName, "", data)
			if err := pdf.Error(); err != nil {
				logger.Error("LabelData: load font failed (%s):", "data", absFP, "error", err)

				pdf.SetError(nil)
				continue
			}
			logger.Info("LabelData: font loaded from", "data", absFP)

			loadedFont = true
			break
		}
	}
	if !loadedFont {
		fontName = "Helvetica"
		pdf.SetError(nil)
	}

	for i, asset := range assets {
		pdf.AddPage()
		// 字体（同一 Regular 样式，避免缺少 B 样式导致报错）
		pdf.SetFont(fontName, "", 9)
		if err := pdf.Error(); err != nil {
			logger.Error("LabelData: set font failed:, fallback Helvetica", "error", err)

			pdf.SetError(nil)
			pdf.SetFont("Helvetica", "", 9)
			fontName = "Helvetica"
		}
		// 表格布局模式（无标题区域，整页使用）
		grid := tpl.Grid
		gridLeft := leftMargin
		gridTop := topMargin
		gridWidth := page.Width - leftMargin*2
		gridHeight := page.Height - topMargin*2
		if grid.Rows > 0 {
			rowH := gridHeight / float64(grid.Rows)
			colW := gridWidth / float64(grid.Cols)

			borderMode := strings.ToLower(strings.TrimSpace(tpl.Border))
			if borderMode == "all" || borderMode == "outer" {
				// 外框
				pdf.Rect(gridLeft, gridTop, gridWidth, gridHeight, "D")
			}

			baseFontSize := 6.6
			pdf.SetFont(fontName, "", baseFontSize)
			if err := pdf.Error(); err != nil {
				pdf.SetError(nil)
				pdf.SetFont("Helvetica", "", baseFontSize)
				fontName = "Helvetica"
			}

			for r := 0; r < grid.Rows; r++ {
				for c := 0; c < grid.Cols; c++ {
					cell := grid.Cells[r][c]
					if cell.Hidden || strings.EqualFold(cell.Type, "empty") {
						continue
					}
					x := gridLeft + float64(c)*colW
					y := gridTop + float64(r)*rowH
					w := colW * float64(maxInt(cell.ColSpan, 1))
					h := rowH * float64(maxInt(cell.RowSpan, 1))
					if borderMode != "none" {
						pdf.Rect(x, y, w, h, "D")
					}
					switch strings.ToLower(strings.TrimSpace(cell.Type)) {
					case "field":
						setPDFCellFont(pdf, fontName, cell, baseFontSize)
						val := sanitizePDFText(formatLabelField(asset, cell.Key))
						label := strings.TrimSpace(cell.Label)
						if label == "" {
							label = sanitizePDFText(formatLabelLabel(cell.Key))
						}
						row := sanitizePDFText(fmt.Sprintf("%s：%s", label, val))
						maxLines := 1
						if h >= 5.5 {
							maxLines = 2
						}
						drawPDFCellTextWithMaxLines(pdf, x, y, w, h, row, alignToPDF(cell.Align), cell.Bold, maxLines)
					case "text":
						setPDFCellFont(pdf, fontName, cell, baseFontSize)
						text := sanitizePDFText(cell.Label)
						drawPDFCellText(pdf, x, y, w, h, text, alignToPDF(cell.Align), cell.Bold)
					case "qr":
						qrImgW := w
						qrImgH := h
						qrSize := int(math.Max(96, math.Max(w, h)*8)) // 提升生成分辨率，避免放大后发虚
						qrData, err := util.GenerateAssetQRCode(baseURL, asset.AssetNo, qrSize)
						if err == nil && qrData != "" {
							if idx := strings.Index(qrData, ","); idx > 0 {
								qrData = qrData[idx+1:]
							}
							bin, err := base64.StdEncoding.DecodeString(qrData)
							if err == nil {
								imgName := fmt.Sprintf("qr-%d", i)
								pdf.RegisterImageOptionsReader(
									imgName,
									gofpdf.ImageOptions{ImageType: "png", ReadDpi: true},
									bytes.NewReader(bin),
								)
								pdf.ImageOptions(
									imgName,
									x, y, qrImgW, qrImgH,
									false,
									gofpdf.ImageOptions{ImageType: "png", ReadDpi: true},
									0, "",
								)
							}
						}
					default:
						// skip
					}
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := pdf.Error(); err != nil {
		logger.Error("LabelData: pdf error before output:", "error", err)

		pdf.SetError(nil)
	}
	if err := pdf.Output(&buf); err != nil {
		util.InternalError(c, "生成标签失败: "+err.Error())
		return
	}
	labelRecordIDs := make([]string, 0, len(assets))
	for _, asset := range assets {
		if asset.ID > 0 {
			labelRecordIDs = append(labelRecordIDs, strconv.FormatInt(asset.ID, 10))
		}
	}
	uid, uname := currentPrintOperator(c)
	if err := model.UpsertPrintRecords(model.PrintTypeAssetLabel, labelRecordIDs, uid, uname); err != nil {
		util.InternalError(c, "保存打印记录失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeAssetExport,
		"asset",
		"-",
		"资产标签",
		fmt.Sprintf("导出资产标签：%d条", len(assets)),
		gin.H{
			"row_count": len(assets),
			"filters": gin.H{
				"ids":       idsParam,
				"category":  category,
				"keyword":   strings.TrimSpace(c.Query("keyword")),
				"status":    strings.TrimSpace(c.Query("status")),
				"warranty":  strings.TrimSpace(c.Query("warranty")),
				"resp_dept": strings.TrimSpace(c.Query("responsible_department_id")),
			},
		},
	)

	filename := url.QueryEscape("资产标签.pdf")
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", filename))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

func formatLabelField(asset model.ITAsset, key string) string {
	switch key {
	case "asset_no":
		return safeStr(asset.AssetNo)
	case "name":
		if v := safeStr(asset.GetCategoryName()); v != "" {
			return v
		}
		return safeStr(asset.Name)
	case "brand":
		return safeStr(asset.Brand)
	case "model":
		return safeStr(asset.Model)
	case "sn":
		return safeStr(asset.SN)
	case "category", "category_label":
		return acceptanceCategoryLabel(asset.Category)
	case "status":
		return safeStr(asset.GetStatusName())
	case "ownership":
		return safeStr(asset.GetOwnershipName())
	case "responsible_department":
		return formatDeptName(asset.ResponsibleDepartment)
	case "responsible_user":
		return formatUserName(asset.ResponsibleUser)
	case "pending_department":
		return formatDeptName(asset.PendingDepartment)
	case "pending_user":
		return formatUserName(asset.PendingUser)
	case "location":
		return safeStr(asset.Location)
	case "pending_location":
		return safeStr(asset.PendingLocation)
	case "purchase_date":
		if asset.PurchaseDate != nil {
			return asset.PurchaseDate.Format("2006-01-02")
		}
		return ""
	case "purchase_price":
		if asset.PurchasePrice > 0 {
			return fmt.Sprintf("%.2f", asset.PurchasePrice)
		}
		return ""
	case "supplier":
		return safeStr(asset.Supplier)
	case "warranty_years":
		if asset.WarrantyYears > 0 {
			return strconv.Itoa(asset.WarrantyYears)
		}
		return ""
	case "warranty_end_date":
		if asset.WarrantyEndDate != nil {
			return asset.WarrantyEndDate.Format("2006-01-02")
		}
		return ""
	case "finance_asset_no":
		return safeStr(asset.FinanceAssetNo)
	case "original_value":
		if asset.OriginalValue > 0 {
			return fmt.Sprintf("%.2f", asset.OriginalValue)
		}
		return ""
	case "depreciation_years":
		if asset.DepreciationYears > 0 {
			return strconv.Itoa(asset.DepreciationYears)
		}
		return ""
	case "net_value":
		if asset.NetValue > 0 {
			return fmt.Sprintf("%.2f", asset.NetValue)
		}
		return ""
	case "contract_no":
		return safeStr(asset.ContractNo)
	case "purchase_order_no":
		return safeStr(asset.PurchaseOrderNo)
	case "purchase_request_no":
		return safeStr(asset.PurchaseRequestNo)
	case "created_at":
		return asset.CreatedAt.Format("2006-01-02")
	case "updated_at":
		return asset.UpdatedAt.Format("2006-01-02")
	default:
		return ""
	}
}

func formatLabelLabel(key string) string {
	m := model.LabelFieldOptionMap()
	if v, ok := m[key]; ok {
		return v
	}
	return strings.TrimSpace(key)
}

func safeStr(s string) string {
	return strings.TrimSpace(s)
}

func formatDeptName(dept *model.Department) string {
	if dept == nil {
		return ""
	}
	if strings.TrimSpace(dept.FullPath) != "" {
		return safeStr(dept.FullPath)
	}
	return safeStr(dept.Name)
}

func formatUserName(user *model.User) string {
	if user == nil {
		return ""
	}
	if strings.TrimSpace(user.RealName) != "" {
		return safeStr(user.RealName)
	}
	return safeStr(user.Username)
}

func (h *AssetHandler) DetailPage(c *gin.Context) {
	identifier := c.Param("id")

	isScanMode := false
	if scanVal := strings.TrimSpace(c.Query("scan")); scanVal != "" {
		if scanVal == "1" || strings.EqualFold(scanVal, "true") || strings.EqualFold(scanVal, "yes") {
			isScanMode = true
		}
	}

	role := "guest"
	var roles []string
	var user *model.User

	if roleVal, exists := c.Get("role"); exists {
		if roleStr, ok := roleVal.(string); ok && roleStr != "" {
			role = roleStr
		}
	}
	if rolesVal, exists := c.Get("roles"); exists {
		if list, ok := rolesVal.([]string); ok && len(list) > 0 {
			roles = list
		}
	}
	if len(roles) == 0 && role != "" {
		roles = []string{role}
	}

	if userIDVal, exists := c.Get("user_id"); exists {
		if userID, ok := userIDVal.(int64); ok && userID != 0 {
			var currentUser model.User
			if err := model.DB.Preload("Department").First(&currentUser, userID).Error; err == nil {
				user = &currentUser
			}
		}
	}

	if user == nil {
		user = &model.User{RealName: "访客"}
	}

	if role == "guest" {
		allow := true
		value, err := model.GetSettingValue(guestViewAssetDetailSettingKey)
		if err == nil {
			allow = parseSettingBool(value, true)
		}
		if !allow {
			c.Redirect(http.StatusFound, "/login")
			return
		}
	}

	var asset model.ITAsset
	baseQuery := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		Preload("ReturnRequestedBy")
	if err := loadAssetByIdentifier(identifier, baseQuery, &asset); err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "资产不存在",
			"message": "未找到指定的资产",
		})
		return
	}
	if !canViewAllAssets(c) {
		if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
			if !assetBelongsToScopedLocations(scopedLocations, &asset) {
				c.HTML(http.StatusForbidden, "error.html", gin.H{
					"title":   "无权限访问",
					"message": "仅可查看自己负责存放位置的资产",
				})
				return
			}
		} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && !hasCompanyWideAssetScope(scopedDeptIDs) {
			if !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
				c.HTML(http.StatusForbidden, "error.html", gin.H{
					"title":   "无权限访问",
					"message": "仅可查看本部门资产",
				})
				return
			}
		}
	}
	assetPtr := &asset
	if assetPtr.WarrantyEndDate == nil && assetPtr.WarrantyYears > 0 && !assetPtr.CreatedAt.IsZero() {
		fallbackEnd := assetPtr.CreatedAt.AddDate(assetPtr.WarrantyYears, 0, 0)
		assetPtr.WarrantyEndDate = &fallbackEnd
	}

	// 获取资产流转记录
	var flows []model.ITAssetFlow
	model.DB.Where("asset_id = ?", asset.ID).
		Preload("FromUser").Preload("ToUser").Preload("Operator").
		Order("created_at DESC").Limit(10).Find(&flows)

	// 最近一次维修申请
	var lastRepair model.ITRepairOrder
	var lastRepairPtr *model.ITRepairOrder
	repairTx := model.DB.Where("asset_id = ?", asset.ID).
		Preload("Applicant").Preload("Handler").
		Order("created_at DESC").
		Limit(1).
		Find(&lastRepair)
	if err := repairTx.Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Error("DetailPage: load last repair failed (asset=%d):", "data", asset.ID, "error", err)

		}
	} else if repairTx.RowsAffected > 0 {
		lastRepairPtr = &lastRepair
	}

	var repairHistory []model.ITRepairOrder
	model.DB.Where("asset_id = ?", asset.ID).
		Preload("Applicant").Preload("Handler").
		Order("created_at DESC").
		Limit(20).
		Find(&repairHistory)

	var repairLogs []model.OperationLog
	model.DB.Where(
		"target_name = ? AND op_type IN ?",
		asset.AssetNo,
		[]string{model.OpTypeRepairCreate, model.OpTypeRepairHandle, model.OpTypeUpgradeCreate, model.OpTypeUpgradeHandle},
	).
		Preload("User").
		Order("created_at DESC").
		Limit(50).
		Find(&repairLogs)

	inboundFlowNo := "-"
	var inboundWorkflow model.WorkflowInstance
	if err := model.DB.Select("id").
		Where("business_type = ? AND business_id = ?", model.BusinessTypePurchaseEntry, asset.ID).
		Order("created_at DESC").
		First(&inboundWorkflow).Error; err == nil {
		if flowNo := strings.TrimSpace(inboundWorkflow.DisplayNo()); flowNo != "" {
			inboundFlowNo = flowNo
		}
	}

	warrantyEndDisplay := "-"
	if assetPtr.WarrantyEndDate != nil {
		warrantyEndDisplay = assetPtr.WarrantyEndDate.Format("2006-01-02")
	}

	// 生成二维码
	cfg := config.GetConfig()
	baseURL, _ := model.GetSettingValue("server.base_url")
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
	}
	qrCode, _ := util.GenerateAssetQRCode(baseURL, asset.AssetNo, 200)

	c.HTML(http.StatusOK, "assets_detail.html", gin.H{
		"title":                assetPtr.Name + " - 资产详情",
		"page_title":           "资产详情",
		"user":                 user,
		"role":                 role,
		"roles":                roles,
		"asset":                assetPtr,
		"inbound_flow_no":      inboundFlowNo,
		"flows":                flows,
		"last_repair":          lastRepairPtr,
		"repair_history":       repairHistory,
		"repair_logs":          repairLogs,
		"warranty_end_display": warrantyEndDisplay,
		"qr_code":              qrCode,
		"scan_mode":            isScanMode,
		"can_delete_asset":     canDeleteAsset(c),
		"departed_owner_alert": canViewAssetAnomalies(c) && hasAnomalyFlag(buildITAssetAnomalies(asset, assetAnomalyContext{}), "responsible_user_departed"),
	})
}

// List 资产列表API
func (h *AssetHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	status := c.Query("status")
	printType := strings.TrimSpace(c.Query("print_type"))
	printStatus := strings.TrimSpace(strings.ToLower(c.Query("print_status")))
	keyword := strings.TrimSpace(c.Query("keyword"))
	category := strings.TrimSpace(c.Query("category"))
	// 支持 legacy department_id 与推荐的 responsible_department_id
	departmentIDStr := strings.TrimSpace(c.Query("department_id"))
	respDeptIDStr := strings.TrimSpace(c.Query("responsible_department_id"))
	if respDeptIDStr == "" {
		respDeptIDStr = departmentIDStr
	}
	warrantyScope := strings.TrimSpace(strings.ToLower(c.Query("warranty")))
	assetLevel := strings.TrimSpace(strings.ToLower(c.Query("asset_level")))
	isFixed := strings.TrimSpace(c.Query("is_fixed"))
	anomalyOnly := strings.TrimSpace(c.Query("anomaly_only")) == "1"
	userID := middleware.GetCurrentUserID(c)
	canViewAnomalies := canViewAssetAnomalies(c)
	if anomalyOnly && !canViewAnomalies {
		util.Forbidden(c, "无权限查看异常资产")
		return
	}
	if page < 1 {
		page = 1
	}
	switch pageSize {
	case 50, 200, 500:
	default:
		pageSize = 50
	}

	query := model.DB.Model(&model.ITAsset{})

	// 筛选条件
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if category != "" {
		query = query.Where("category = ?", category)
	}
	switch assetLevel {
	case model.AssetLevelFixed, model.AssetLevelLowValue:
		query = query.Where("asset_level = ?", assetLevel)
	}
	switch isFixed {
	case "1", "true":
		query = query.Where("is_fixed_asset = ?", true)
	case "0", "false":
		query = query.Where("is_fixed_asset = ?", false)
	}
	if printType == model.PrintTypeAssetLabel {
		switch printStatus {
		case "printed":
			query = query.Where("EXISTS (SELECT 1 FROM print_records pr WHERE pr.print_type = ? AND pr.record_id = CAST(it_assets.id AS TEXT))", model.PrintTypeAssetLabel)
		case "pending":
			query = query.Where("NOT EXISTS (SELECT 1 FROM print_records pr WHERE pr.print_type = ? AND pr.record_id = CAST(it_assets.id AS TEXT))", model.PrintTypeAssetLabel)
		}
	}
	if respDeptIDStr != "" {
		if deptID, err := strconv.ParseInt(respDeptIDStr, 10, 64); err == nil && deptID > 0 {
			query = query.Where("responsible_department_id = ?", deptID)
		}
	}
	switch warrantyScope {
	case "expiring_90":
		now := time.Now()
		upper := now.AddDate(0, 0, 90)
		query = query.Where("warranty_end_date IS NOT NULL AND warranty_end_date BETWEEN ? AND ?", now, upper)
	case "expired":
		now := time.Now()
		query = query.Where("warranty_end_date IS NOT NULL AND warranty_end_date < ?", now)
	case "normal":
		// 正常：有质保截止且未来，或无质保信息
		now := time.Now()
		query = query.Where("(warranty_end_date IS NULL) OR (warranty_end_date >= ?)", now)
	}
	query = applyITAssetColumnFilters(query, c)
	if keyword != "" {
		var exactAssetNoCount int64
		model.DB.Model(&model.ITAsset{}).Where("asset_no = ?", keyword).Count(&exactAssetNoCount)
		if exactAssetNoCount > 0 {
			query = query.Where("it_assets.asset_no = ?", keyword)
		} else {
			like := "%" + keyword + "%"
			categoryCodes, statusCodes := resolveAssetSearchAliases(keyword)
			clauses := []string{
				`it_assets.name LIKE ? OR it_assets.asset_no LIKE ? OR it_assets.sn LIKE ? OR it_assets.brand LIKE ? OR it_assets.model LIKE ? OR it_assets.category LIKE ? OR it_assets.status LIKE ? OR it_assets.location LIKE ? OR it_assets.contract_no LIKE ? OR it_assets.supplier LIKE ? OR it_assets.purchase_order_no LIKE ? OR it_assets.purchase_request_no LIKE ? OR it_assets.finance_asset_no LIKE ? OR it_assets.invoice_no LIKE ? OR it_assets.specifications LIKE ? OR json_extract(it_assets.specifications, '$.cpu') LIKE ? OR json_extract(it_assets.specifications, '$.memory') LIKE ? OR ru.real_name LIKE ? OR ru.username LIKE ? OR rd.name LIKE ? OR pu.real_name LIKE ? OR pu.username LIKE ? OR pd.name LIKE ?`,
			}
			args := []interface{}{like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like}
			if len(categoryCodes) > 0 {
				clauses = append(clauses, "it_assets.category IN ?")
				args = append(args, categoryCodes)
			}
			if len(statusCodes) > 0 {
				clauses = append(clauses, "it_assets.status IN ?")
				args = append(args, statusCodes)
			}
			if years, ok := parseAssetWarrantyYearsKeyword(keyword); ok {
				clauses = append(clauses, "it_assets.warranty_years = ?")
				args = append(args, years)
			}
			whereSQL := "(" + strings.Join(clauses, " OR ") + ")"
			query = query.
				Joins("LEFT JOIN users ru ON ru.id = it_assets.responsible_user_id").
				Joins("LEFT JOIN departments rd ON rd.id = it_assets.responsible_department_id").
				Joins("LEFT JOIN users pu ON pu.id = it_assets.pending_user_id").
				Joins("LEFT JOIN departments pd ON pd.id = it_assets.pending_department_id").
				Where(whereSQL, args...)
		}
	}

	if !canViewAllAssets(c) {
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
			query = applyLocationScopeQuery(query, scopedLocations)
		} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			if !hasCompanyWideAssetScope(scopedDeptIDs) {
				scopedUserIDs, _ := model.GetUserIDsInDepartmentScope(scopedDeptIDs)
				query = query.Where(
					"(responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN ? OR pending_user_id IN ? OR (it_assets.status = ? AND it_assets.responsible_department_id IS NULL AND it_assets.pending_department_id IS NULL AND it_assets.responsible_user_id IS NULL AND it_assets.pending_user_id IS NULL AND it_assets.id IN (SELECT DISTINCT af.asset_id FROM it_asset_flows af WHERE af.flow_type = ? AND af.operator_id IN ?)))",
					scopedDeptIDs,
					scopedDeptIDs,
					scopedUserIDs,
					scopedUserIDs,
					model.ITAssetStatusIdle,
					model.ITFlowTypeInbound,
					scopedUserIDs,
				)
			}
		} else {
			query = query.Where("responsible_user_id = ? OR pending_user_id = ?", userID, userID)
		}
	}

	// 获取总数
	var total int64
	countQuery := query
	if keyword != "" {
		countQuery = countQuery.Distinct("it_assets.id")
	}
	countQuery.Count(&total)

	// 分页查询
	var assets []model.ITAsset
	dataQuery := query
	if keyword != "" {
		dataQuery = dataQuery.Select("it_assets.*")
	}
	if !anomalyOnly {
		dataQuery = dataQuery.Offset((page - 1) * pageSize).Limit(pageSize)
	}
	dataQuery.Preload("ResponsibleUser").Preload("ResponsibleUser.Department").Preload("ResponsibleUser.Departments").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingUser.Department").Preload("PendingUser.Departments").Preload("PendingDepartment").
		Preload("ReturnRequestedBy").
		Order("created_at DESC").Find(&assets)

	if deptPaths, err := model.LoadDepartmentFullPathMap(); err == nil {
		for i := range assets {
			if assets[i].ResponsibleDepartment != nil {
				if path, ok := deptPaths[assets[i].ResponsibleDepartment.ID]; ok {
					assets[i].ResponsibleDepartment.FullPath = path
				}
			}
			if assets[i].PendingDepartment != nil {
				if path, ok := deptPaths[assets[i].PendingDepartment.ID]; ok {
					assets[i].PendingDepartment.FullPath = path
				}
			}
			for _, user := range []*model.User{assets[i].ResponsibleUser, assets[i].PendingUser} {
				if user == nil {
					continue
				}
				if user.Department != nil {
					user.Department.FullPath = deptPaths[user.Department.ID]
				}
				for j := range user.Departments {
					user.Departments[j].FullPath = deptPaths[user.Departments[j].ID]
				}
			}
		}
	}

	categoryLabelMap := make(map[string]string)
	for _, cat := range model.AssetCategoryOptions() {
		value := strings.TrimSpace(cat.Value)
		label := strings.TrimSpace(cat.Label)
		if value != "" && label != "" {
			categoryLabelMap[value] = label
		}
	}

	// 将ID转换为字符串，避免JavaScript大整数精度丢失
	type AssetWithStringID struct {
		model.ITAsset
		IDStr         string   `json:"id_str"`
		CategoryLabel string   `json:"category_label"`
		Printed       bool     `json:"printed"`
		HasAnomaly    bool     `json:"has_anomaly,omitempty"`
		AnomalyFlags  []string `json:"anomaly_flags,omitempty"`
		AnomalyLabels []string `json:"anomaly_labels,omitempty"`
	}
	printedMap := make(map[string]model.PrintRecord)
	if printType == model.PrintTypeAssetLabel {
		recordIDs := make([]string, 0, len(assets))
		for _, a := range assets {
			recordIDs = append(recordIDs, strconv.FormatInt(a.ID, 10))
		}
		if recMap, err := model.LoadPrintRecordMap(model.PrintTypeAssetLabel, recordIDs); err == nil {
			printedMap = recMap
		} else {
			util.InternalError(c, "加载打印状态失败: "+err.Error())
			return
		}
	}
	response := make([]AssetWithStringID, 0, len(assets))
	anomalyCtx := assetAnomalyContext{}
	if canViewAnomalies {
		anomalyCtx = buildAssetAnomalyContext()
	}
	for _, a := range assets {
		idStr := strconv.FormatInt(a.ID, 10)
		label := categoryLabelMap[a.Category]
		if label == "" {
			label = a.GetCategoryName()
		}
		item := AssetWithStringID{
			ITAsset:       a,
			IDStr:         idStr,
			CategoryLabel: label,
			Printed:       printType == model.PrintTypeAssetLabel && printedMap[idStr].RecordID != "",
		}
		if canViewAnomalies {
			anomalies := buildITAssetAnomalies(a, anomalyCtx)
			if anomalyOnly && len(anomalies) == 0 {
				continue
			}
			if len(anomalies) > 0 {
				item.HasAnomaly = true
				item.AnomalyFlags = make([]string, 0, len(anomalies))
				item.AnomalyLabels = make([]string, 0, len(anomalies))
				for _, anomaly := range anomalies {
					item.AnomalyFlags = append(item.AnomalyFlags, anomaly.Flag)
					item.AnomalyLabels = append(item.AnomalyLabels, anomaly.Label)
				}
			}
		}
		response = append(response, item)
	}
	if anomalyOnly && canViewAnomalies {
		total = int64(len(response))
		start := (page - 1) * pageSize
		if start > len(response) {
			start = len(response)
		}
		end := start + pageSize
		if end > len(response) {
			end = len(response)
		}
		response = response[start:end]
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// GetPendingReturns 获取待确认归还的资产列表
func (h *AssetHandler) GetPendingReturns(c *gin.Context) {
	role := middleware.GetCurrentRole(c)
	if !isReturnApproveRole(role) {
		util.Forbidden(c, "无权限查看归还待办")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	if page < 1 {
		page = 1
	}
	switch pageSize {
	case 50, 200, 500:
	default:
		pageSize = 50
	}

	query := model.DB.Model(&model.ITAsset{}).
		Where("status = ?", model.ITAssetStatusPendingReturn)
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		query = applyLocationScopeQuery(query, scopedLocations)
	} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
		if !hasCompanyWideAssetScope(scopedDeptIDs) {
			scopedUserIDs, _ := model.GetUserIDsInDepartmentScope(scopedDeptIDs)
			query = query.Where(
				"(responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN ? OR pending_user_id IN ?)",
				scopedDeptIDs,
				scopedDeptIDs,
				scopedUserIDs,
				scopedUserIDs,
			)
		}
	}

	var total int64
	query.Count(&total)

	var assets []model.ITAsset
	query.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		Preload("ReturnRequestedBy").
		Order("CASE WHEN return_requested_at IS NULL THEN 1 ELSE 0 END, return_requested_at ASC, updated_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&assets)

	// 将ID转换为字符串，避免JavaScript大整数精度丢失
	type AssetWithStringID struct {
		model.ITAsset
		IDStr string `json:"id_str"`
	}
	response := make([]AssetWithStringID, len(assets))
	for i, a := range assets {
		response[i] = AssetWithStringID{
			ITAsset: a,
			IDStr:   fmt.Sprintf("%d", a.ID),
		}
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// GetPendingAccept 获取当前用户待接受的资产列表
func (h *AssetHandler) GetPendingAccept(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var assets []model.ITAsset
	model.DB.Where("status = ? AND pending_user_id = ?", model.ITAssetStatusPendingAccept, userID).
		Preload("PendingDepartment").
		Order("updated_at DESC").
		Find(&assets)

	// 预先加载该用户的未过期批量领用事件，并构建 asset_id -> event_id 映射
	batchEventMap := make(map[int64]string)
	var batchEvents []model.AssetReceiveBatchEvent
	now := time.Now()
	model.DB.Where("target_user_id = ? AND used_at IS NULL AND expires_at > ?", userID, now).Find(&batchEvents)
	for _, ev := range batchEvents {
		var ids []int64
		if err := json.Unmarshal([]byte(ev.AssetIDs), &ids); err != nil {
			continue
		}
		for _, aid := range ids {
			if aid == 0 {
				continue
			}
			if _, exists := batchEventMap[aid]; !exists {
				batchEventMap[aid] = ev.EventID
			}
		}
	}

	// 将ID转换为字符串，避免JavaScript大整数精度丢失
	type AssetWithStringID struct {
		model.ITAsset
		IDStr        string `json:"id_str"`
		BatchEventID string `json:"batch_event_id,omitempty"`
	}
	response := make([]AssetWithStringID, len(assets))
	for i, a := range assets {
		response[i] = AssetWithStringID{
			ITAsset:      a,
			IDStr:        fmt.Sprintf("%d", a.ID),
			BatchEventID: batchEventMap[a.ID],
		}
	}

	util.Success(c, response)
}

// Get 获取单个资产
func (h *AssetHandler) Get(c *gin.Context) {
	identifier := c.Param("id")

	var asset model.ITAsset
	baseQuery := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		Preload("ReturnRequestedBy")
	if err := loadAssetByIdentifier(identifier, baseQuery, &asset); err != nil {
		util.NotFound(c, "资产不存在")
		return
	}
	if !canViewAllAssets(c) {
		if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
			if !assetBelongsToScopedLocations(scopedLocations, &asset) {
				util.Forbidden(c, "仅可查看自己负责存放位置的资产")
				return
			}
		} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && !hasCompanyWideAssetScope(scopedDeptIDs) {
			if !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
				util.Forbidden(c, "仅可查看本部门资产")
				return
			}
		}
	}

	util.Success(c, asset)
}

func parseAssetNoSeqByPrefix(assetNo, prefix string) int {
	normalizedAssetNo := strings.ToUpper(strings.TrimSpace(assetNo))
	normalizedPrefix := strings.ToUpper(strings.TrimSpace(prefix))
	if normalizedAssetNo == "" || normalizedPrefix == "" {
		return 0
	}
	if !strings.HasPrefix(normalizedAssetNo, normalizedPrefix) {
		return 0
	}
	tail := strings.TrimSpace(normalizedAssetNo[len(normalizedPrefix):])
	if len(tail) != 4 {
		return 0
	}
	parsed, err := strconv.Atoi(tail)
	if err != nil || parsed <= 0 {
		return 0
	}
	return parsed
}

func collectAssetNoSeqsFromWorkflowFormData(fd model.FormData, prefix string, usedSeqs map[int]struct{}) {
	if len(fd) == 0 || usedSeqs == nil {
		return
	}
	addSeq := func(v interface{}) {
		seq := parseAssetNoSeqByPrefix(fmt.Sprintf("%v", v), prefix)
		if seq > 0 {
			usedSeqs[seq] = struct{}{}
		}
	}
	if v, ok := fd["asset_no"]; ok {
		addSeq(v)
	}
	rawDetails, ok := fd["asset_receive_details"]
	if !ok || rawDetails == nil {
		return
	}
	details, ok := rawDetails.([]interface{})
	if !ok {
		return
	}
	for _, item := range details {
		detail, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if v, exists := detail["asset_no"]; exists {
			addSeq(v)
		}
	}
}

func collectWorkflowReservedAssetNoSeqs(prefix string, usedSeqs map[int]struct{}, excludeWorkflowID string) error {
	normalizedPrefix := strings.ToUpper(strings.TrimSpace(prefix))
	if normalizedPrefix == "" || usedSeqs == nil {
		return nil
	}
	var workflows []model.WorkflowInstance
	query := model.DB.Model(&model.WorkflowInstance{}).
		Select("id", "form_data").
		Where("business_type = ? AND status = ? AND form_data LIKE ?", model.BusinessTypePurchaseEntry, model.WorkflowStatusPending, "%"+normalizedPrefix+"%")
	if workflowID := strings.TrimSpace(excludeWorkflowID); workflowID != "" {
		query = query.Where("id <> ?", workflowID)
	}
	err := query.Find(&workflows).Error
	if err != nil {
		return err
	}
	for _, workflow := range workflows {
		collectAssetNoSeqsFromWorkflowFormData(workflow.FormData, normalizedPrefix, usedSeqs)
	}
	return nil
}

func findSmallestAvailableAssetNoSeq(usedSeqs map[int]struct{}) int {
	for seq := 1; ; seq++ {
		if _, exists := usedSeqs[seq]; !exists {
			return seq
		}
	}
}

type assetModelSuggestionRecord struct {
	Model string `json:"model"`
	Brand string `json:"brand"`
}

// GetAssetModelSuggestions 根据关键词查询已有资产型号建议，并附带品牌
func (h *AssetHandler) GetAssetModelSuggestions(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	limit := 20
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 {
			if n > 50 {
				limit = 50
			} else {
				limit = n
			}
		}
	}

	query := model.DB.Model(&model.ITAsset{}).
		Select("model, brand, updated_at").
		Where("COALESCE(TRIM(model), '') <> ''")

	if keyword != "" {
		query = query.Where("LOWER(model) LIKE ?", "%"+strings.ToLower(keyword)+"%")
	}

	var rows []assetModelSuggestionRecord
	if err := query.Order("updated_at DESC").Limit(200).Scan(&rows).Error; err != nil {
		util.InternalError(c, "查询型号建议失败: "+err.Error())
		return
	}

	seen := make(map[string]struct{})
	suggestions := make([]assetModelSuggestionRecord, 0, limit)
	for _, row := range rows {
		modelName := strings.TrimSpace(row.Model)
		if modelName == "" {
			continue
		}
		key := strings.ToLower(modelName)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		suggestions = append(suggestions, assetModelSuggestionRecord{
			Model: modelName,
			Brand: strings.TrimSpace(row.Brand),
		})
		if len(suggestions) >= limit {
			break
		}
	}

	util.Success(c, gin.H{"items": suggestions})
}

// GetAssetCodeSuggestion 根据区域和资产类别生成建议资产编码
func (h *AssetHandler) GetAssetCodeSuggestion(c *gin.Context) {
	regionName := strings.TrimSpace(c.Query("region"))
	category := strings.TrimSpace(c.Query("category"))
	workflowID := strings.TrimSpace(c.Query("workflow_id"))
	if regionName == "" {
		util.BadRequest(c, "区域不能为空")
		return
	}
	if category == "" {
		util.BadRequest(c, "资产类别不能为空")
		return
	}
	categoryCode := util.GetCategoryCode(strings.ToUpper(category))

	departmentCode := "0000"
	regions, err := model.LoadPersonnelRegions()
	if err == nil {
		for _, item := range regions {
			if strings.EqualFold(strings.TrimSpace(item.Name), regionName) {
				if trimmed := strings.ToUpper(strings.TrimSpace(item.CodePrefix)); trimmed != "" {
					departmentCode = trimmed
				}
				break
			}
		}
	}

	year := time.Now().Year()
	encodedYear := year + 2008
	prefix := fmt.Sprintf("TY-%s-%d%s", categoryCode, encodedYear, departmentCode)

	usedSeqs := make(map[int]struct{})
	var existingAssetNos []string
	queryErr := model.DB.Unscoped().
		Model(&model.ITAsset{}).
		Where("asset_no LIKE ?", prefix+"%").
		Pluck("asset_no", &existingAssetNos).Error
	if queryErr != nil {
		util.InternalError(c, "查询资产编码失败: "+queryErr.Error())
		return
	}
	for _, existingAssetNo := range existingAssetNos {
		if seq := parseAssetNoSeqByPrefix(existingAssetNo, prefix); seq > 0 {
			usedSeqs[seq] = struct{}{}
		}
	}

	if err := collectWorkflowReservedAssetNoSeqs(prefix, usedSeqs, workflowID); err == nil {
	} else {
		logger.Error("GetAssetCodeSuggestion: failed to scan workflow reserved asset_no by prefix:", "data", prefix, "error", err)

	}

	nextSeq := findSmallestAvailableAssetNoSeq(usedSeqs)
	assetNo := fmt.Sprintf("%s%04d", prefix, nextSeq)
	util.Success(c, gin.H{
		"asset_no":    assetNo,
		"region":      regionName,
		"code_prefix": departmentCode,
		"category":    categoryCode,
	})
}

// CreateRequest 创建资产请求
type CreateAssetRequest struct {
	Category       string               `json:"category" binding:"required"`
	Ownership      string               `json:"ownership"`
	Name           string               `json:"name" binding:"required"`
	Brand          string               `json:"brand"`
	Model          string               `json:"model"`
	SN             string               `json:"sn"`
	Specifications model.Specifications `json:"specifications"`
	PurchaseDate   string               `json:"purchase_date"`
	PurchasePrice  float64              `json:"purchase_price"`
	Supplier       string               `json:"supplier"`
	WarrantyYears  int                  `json:"warranty_years"`
	Location       string               `json:"location"`
}

// Create 创建资产
func (h *AssetHandler) Create(c *gin.Context) {
	var req CreateAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 检查资产额度
	if err := license.CheckAssetQuota(); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	// 生成资产编号
	assetNo := util.GenerateAssetNo(req.Category)

	ownership := normalizeOwnership(req.Ownership)
	location := strings.TrimSpace(req.Location)
	if !enforceAssignableLocationScope(c, location) {
		return
	}
	userID := middleware.GetCurrentUserID(c)
	var creatorDeptID *int64
	if userID > 0 {
		if deptID, err := model.GetUserDepartmentID(userID); err == nil && deptID > 0 {
			creatorDeptID = &deptID
		}
	}

	asset := model.ITAsset{
		ID:                      util.GenerateID(),
		AssetNo:                 assetNo,
		Category:                req.Category,
		Ownership:               ownership,
		Name:                    req.Name,
		Brand:                   req.Brand,
		Model:                   req.Model,
		SN:                      req.SN,
		Specifications:          req.Specifications,
		PurchasePrice:           req.PurchasePrice,
		Supplier:                req.Supplier,
		WarrantyYears:           req.WarrantyYears,
		Location:                location,
		Status:                  model.ITAssetStatusIdle,
		ResponsibleDepartmentID: creatorDeptID,
	}

	// 解析采购日期
	if req.PurchaseDate != "" {
		if t, err := time.Parse("2006-01-02", req.PurchaseDate); err == nil {
			asset.PurchaseDate = &t
			// 计算保修到期日
			if req.WarrantyYears > 0 {
				warrantyEnd := t.AddDate(req.WarrantyYears, 0, 0)
				asset.WarrantyEndDate = &warrantyEnd
			}
		}
	}

	if err := model.DB.Create(&asset).Error; err != nil {
		util.InternalError(c, "创建资产失败: "+err.Error())
		return
	}

	// 记录流转
	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeInbound,
		OperatorID: userID,
		Reason:     "新资产入库",
	}
	model.DB.Create(&flow)

	util.SuccessWithMessage(c, "资产创建成功", asset)
}

// UpdateRequest 更新资产请求
type UpdateAssetRequest struct {
	AssetNo                 string                `json:"asset_no"`
	Category                string                `json:"category"`
	Name                    string                `json:"name"`
	Brand                   string                `json:"brand"`
	Model                   string                `json:"model"`
	SN                      string                `json:"sn"`
	Specifications          *model.Specifications `json:"specifications"`
	Location                string                `json:"location"`
	Status                  string                `json:"status"`
	ResponsibleUserID       *util.FlexInt64       `json:"responsible_user_id"`
	ResponsibleDepartmentID *util.FlexInt64       `json:"responsible_department_id"`
	Ownership               string                `json:"ownership"`
	ContractNo              string                `json:"contract_no"`
	Supplier                string                `json:"supplier"`
	WarrantyYears           *int                  `json:"warranty_years"`
	WarrantyEndDate         string                `json:"warranty_end_date"`
	PurchaseRequestNo       string                `json:"purchase_request_no"`
	FinanceAssetNo          string                `json:"finance_asset_no"`
	OriginalValue           *float64              `json:"original_value"`
	DepreciationYears       *int                  `json:"depreciation_years"`
	NetValue                *float64              `json:"net_value"`
	InvoiceNo               string                `json:"invoice_no"`
	InboundDate             string                `json:"inbound_date"`
}

// Update 更新资产
func (h *AssetHandler) Update(c *gin.Context) {
	id := c.Param("id")
	if !canEditAsset(c) {
		util.Forbidden(c, "无权限编辑资产")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)

	var asset model.ITAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if !assetBelongsToScopedLocations(scopedLocations, &asset) {
			util.Forbidden(c, "仅允许编辑自己负责存放位置的资产")
			return
		}
	}
	before := asset

	var req UpdateAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 更新字段
	updates := map[string]interface{}{}
	if assetNo := strings.TrimSpace(req.AssetNo); assetNo != "" {
		if assetNo != strings.TrimSpace(asset.AssetNo) {
			var conflictCount int64
			if err := model.DB.Unscoped().
				Model(&model.ITAsset{}).
				Where("asset_no = ? AND id <> ?", assetNo, asset.ID).
				Count(&conflictCount).Error; err != nil {
				util.InternalError(c, "检查资产编码失败: "+err.Error())
				return
			}
			if conflictCount > 0 {
				util.BadRequest(c, "资产编码已存在: "+assetNo)
				return
			}
		}
		updates["asset_no"] = assetNo
	}
	if req.Category != "" {
		updates["category"] = req.Category
	}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Brand != "" {
		updates["brand"] = req.Brand
	}
	if req.Model != "" {
		updates["model"] = req.Model
	}
	if req.SN != "" {
		updates["sn"] = req.SN
	}
	if req.Specifications != nil {
		updates["specifications"] = *req.Specifications
	}
	if req.Location != "" {
		location := strings.TrimSpace(req.Location)
		if !enforceAssignableLocationScope(c, location) {
			return
		}
		updates["location"] = location
	}
	if req.Status != "" {
		updates["status"] = req.Status
	}
	if req.ResponsibleUserID != nil {
		if userID := req.ResponsibleUserID.Int64(); userID > 0 {
			// Existing departed owners must remain editable while awaiting recovery.
			if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != userID {
				var recipient model.User
				if err := model.DB.First(&recipient, userID).Error; err != nil {
					util.BadRequest(c, "指定的用户不存在")
					return
				}
				if recipient.WeComDepartedAt != nil {
					util.BadRequest(c, "指定的用户已离职，请选择在职员工")
					return
				}
			}
			updates["responsible_user_id"] = userID
		}
	}
	if req.ResponsibleDepartmentID != nil {
		if departmentID := req.ResponsibleDepartmentID.Int64(); departmentID > 0 {
			updates["responsible_department_id"] = departmentID
		}
	}
	if strings.TrimSpace(req.Ownership) != "" {
		updates["ownership"] = normalizeOwnership(req.Ownership)
	}
	if req.ContractNo != "" {
		updates["contract_no"] = req.ContractNo
	}
	if req.Supplier != "" {
		updates["supplier"] = req.Supplier
	}
	if req.WarrantyYears != nil {
		updates["warranty_years"] = *req.WarrantyYears
	}
	if strings.TrimSpace(req.WarrantyEndDate) != "" {
		if parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.WarrantyEndDate)); err != nil {
			util.BadRequest(c, "保修到期日期格式错误，应为YYYY-MM-DD")
			return
		} else {
			updates["warranty_end_date"] = &parsed
		}
	}
	if req.PurchaseRequestNo != "" {
		updates["purchase_request_no"] = req.PurchaseRequestNo
	}
	if req.FinanceAssetNo != "" {
		updates["finance_asset_no"] = req.FinanceAssetNo
	}
	if req.OriginalValue != nil {
		updates["original_value"] = *req.OriginalValue
	}
	if req.DepreciationYears != nil {
		updates["depreciation_years"] = *req.DepreciationYears
	}
	if req.NetValue != nil {
		updates["net_value"] = *req.NetValue
	}
	if strings.TrimSpace(req.InvoiceNo) != "" {
		updates["invoice_no"] = strings.TrimSpace(req.InvoiceNo)
	}
	if strings.TrimSpace(req.InboundDate) != "" {
		if parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.InboundDate)); err != nil {
			util.BadRequest(c, "入库时间格式错误，应为YYYY-MM-DD")
			return
		} else {
			updates["inbound_date"] = &parsed
		}
	}

	if len(updates) == 0 {
		util.SuccessWithMessage(c, "资产更新成功", asset)
		return
	}

	if err := model.DB.Model(&asset).Updates(updates).Error; err != nil {
		util.InternalError(c, "更新资产失败: "+err.Error())
		return
	}

	var updated model.ITAsset
	model.DB.First(&updated, asset.ID)

	changeItems := make([]gin.H, 0)
	changeLabels := make([]string, 0)
	addChange := func(field string, beforeVal interface{}, afterVal interface{}, label string) {
		if fmt.Sprintf("%v", beforeVal) == fmt.Sprintf("%v", afterVal) {
			return
		}
		changeItems = append(changeItems, gin.H{
			"field":  field,
			"before": beforeVal,
			"after":  afterVal,
			"label":  label,
		})
		if label != "" {
			changeLabels = append(changeLabels, label)
		}
	}

	addChange("asset_no", before.AssetNo, updated.AssetNo, "资产编码")
	addChange("category", before.Category, updated.Category, "类别")
	addChange("name", before.Name, updated.Name, "名称")
	addChange("brand", before.Brand, updated.Brand, "品牌")
	addChange("model", before.Model, updated.Model, "型号")
	addChange("sn", before.SN, updated.SN, "序列号")
	addChange("location", before.Location, updated.Location, "存放位置")
	addChange("status", before.Status, updated.Status, "状态")
	addChange("ownership", before.Ownership, updated.Ownership, "资产归属")
	resolveUserName := func(uid *int64) string {
		if uid == nil {
			return "无"
		}
		var u model.User
		if err := model.DB.Select("real_name, username").First(&u, *uid).Error; err != nil {
			return fmt.Sprintf("ID:%d", *uid)
		}
		if u.RealName != "" {
			return u.RealName
		}
		return u.Username
	}
	resolveDeptName := func(did *int64) string {
		if did == nil {
			return "无"
		}
		var d model.Department
		if err := model.DB.Select("name").First(&d, *did).Error; err != nil {
			return fmt.Sprintf("ID:%d", *did)
		}
		return d.Name
	}
	addChange("responsible_user_id", resolveUserName(before.ResponsibleUserID), resolveUserName(updated.ResponsibleUserID), "责任人")
	addChange("responsible_department_id", resolveDeptName(before.ResponsibleDepartmentID), resolveDeptName(updated.ResponsibleDepartmentID), "领用部门")
	addChange("contract_no", before.ContractNo, updated.ContractNo, "合同编号")
	addChange("supplier", before.Supplier, updated.Supplier, "供应商")
	addChange("warranty_years", before.WarrantyYears, updated.WarrantyYears, "保修年限")
	addChange("purchase_request_no", before.PurchaseRequestNo, updated.PurchaseRequestNo, "采购申请单")
	addChange("finance_asset_no", before.FinanceAssetNo, updated.FinanceAssetNo, "财务资产编号")
	addChange("original_value", before.OriginalValue, updated.OriginalValue, "原值")
	addChange("depreciation_years", before.DepreciationYears, updated.DepreciationYears, "折旧年限")
	addChange("net_value", before.NetValue, updated.NetValue, "净值")
	addChange("invoice_no", before.InvoiceNo, updated.InvoiceNo, "发票号")
	addChange("spec.cpu", before.Specifications.CPU, updated.Specifications.CPU, "CPU")
	addChange("spec.memory", before.Specifications.Memory, updated.Specifications.Memory, "内存")
	addChange("spec.storage", before.Specifications.Storage, updated.Specifications.Storage, "存储")
	addChange("spec.gpu", before.Specifications.GPU, updated.Specifications.GPU, "显卡")

	if before.InboundDate == nil && updated.InboundDate != nil {
		addChange("inbound_date", "", updated.InboundDate.Format("2006-01-02"), "入库时间")
	} else if before.InboundDate != nil && updated.InboundDate == nil {
		addChange("inbound_date", before.InboundDate.Format("2006-01-02"), "", "入库时间")
	} else if before.InboundDate != nil && updated.InboundDate != nil {
		addChange("inbound_date", before.InboundDate.Format("2006-01-02"), updated.InboundDate.Format("2006-01-02"), "入库时间")
	}

	if before.WarrantyEndDate == nil && updated.WarrantyEndDate != nil {
		addChange("warranty_end_date", "", updated.WarrantyEndDate.Format("2006-01-02"), "保修到期")
	} else if before.WarrantyEndDate != nil && updated.WarrantyEndDate == nil {
		addChange("warranty_end_date", before.WarrantyEndDate.Format("2006-01-02"), "", "保修到期")
	} else if before.WarrantyEndDate != nil && updated.WarrantyEndDate != nil {
		addChange("warranty_end_date", before.WarrantyEndDate.Format("2006-01-02"), updated.WarrantyEndDate.Format("2006-01-02"), "保修到期")
	}

	var reason string
	if len(changeLabels) == 0 {
		reason = "资产信息更新"
	} else {
		reason = "信息更新：" + strings.Join(changeLabels, "、")
	}
	if len([]rune(reason)) > 480 {
		runes := []rune(reason)
		reason = string(runes[:480])
	}

	remarkParts := make([]string, 0, len(changeItems))
	for _, ch := range changeItems {
		remarkParts = append(remarkParts, fmt.Sprintf("%s：%v → %v", ch["label"], ch["before"], ch["after"]))
	}
	remark := strings.Join(remarkParts, "\n")
	if len([]rune(remark)) > 4000 {
		remark = string([]rune(remark)[:4000])
	}

	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    updated.ID,
		FlowType:   model.ITFlowTypeUpdate,
		OperatorID: operatorID,
		Reason:     reason,
		Remark:     remark,
	}
	model.DB.Create(&flow)

	LogOperationWithDetail(
		c,
		model.OpTypeAssetUpdate,
		"asset",
		updated.ID,
		updated.AssetNo,
		fmt.Sprintf("更新资产：%s（%s）", updated.AssetNo, reason),
		gin.H{
			"asset_id":    updated.ID,
			"asset_no":    updated.AssetNo,
			"operator_id": operatorID,
			"changes":     changeItems,
		},
	)

	util.SuccessWithMessage(c, "资产更新成功", updated)
}

// Delete 删除资产
func (h *AssetHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if !canDeleteAsset(c) {
		util.Forbidden(c, "无权限删除资产")
		return
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return
	}

	originalAssetNo := strings.TrimSpace(asset.AssetNo)
	originalAssetName := strings.TrimSpace(asset.Name)

	tx := model.DB.Begin()
	if tx.Error != nil {
		util.InternalError(c, "删除资产失败: "+tx.Error.Error())
		return
	}

	suffix := fmt.Sprintf("%d-%d", asset.ID, time.Now().UnixNano())
	updates := map[string]interface{}{}
	if strings.TrimSpace(asset.AssetNo) != "" {
		updates["asset_no"] = "DELETED-" + suffix
	}
	if strings.TrimSpace(asset.SN) != "" {
		updates["sn"] = "DELETED-" + suffix
	}
	if len(updates) > 0 {
		if err := tx.Model(&asset).Updates(updates).Error; err != nil {
			tx.Rollback()
			util.InternalError(c, "删除资产失败: "+err.Error())
			return
		}
	}

	if err := tx.Delete(&asset).Error; err != nil {
		tx.Rollback()
		util.InternalError(c, "删除资产失败: "+err.Error())
		return
	}
	if err := tx.Commit().Error; err != nil {
		util.InternalError(c, "删除资产失败: "+err.Error())
		return
	}

	assetLabel := originalAssetNo
	if assetLabel == "" {
		assetLabel = fmt.Sprintf("%d", asset.ID)
	}
	assetName := originalAssetName
	if assetName == "" {
		assetName = "-"
	}
	LogOperationWithDetail(
		c,
		model.OpTypeAssetDelete,
		"asset",
		asset.ID,
		assetLabel,
		fmt.Sprintf("删除资产：%s（%s）", assetLabel, assetName),
		gin.H{
			"asset_id":    asset.ID,
			"asset_no":    assetLabel,
			"asset_name":  assetName,
			"operator_id": middleware.GetCurrentUserID(c),
		},
	)

	util.SuccessWithMessage(c, "资产删除成功", nil)
}

// AllocateRequest 分配资产请求
type AllocateRequest struct {
	UserID       util.FlexInt64 `json:"user_id" binding:"required"`
	DepartmentID util.FlexInt64 `json:"department_id"` // 可选，如果不提供则自动从用户信息获取
	Location     string         `json:"location"`
	Ownership    string         `json:"ownership"`
	Remark       string         `json:"remark"`
}

// AllocateBatchRequest 批量分配资产请求
type AllocateBatchRequest struct {
	AssetIDs     []util.FlexInt64 `json:"asset_ids" binding:"required"`
	UserID       util.FlexInt64   `json:"user_id" binding:"required"`
	DepartmentID util.FlexInt64   `json:"department_id"`
	Location     string           `json:"location"`
	Ownership    string           `json:"ownership"`
	Remark       string           `json:"remark"`
}

// ReturnRequest 归还申请
type ReturnRequest struct {
	Remark       string `json:"remark"`
	DepartmentID *int64 `json:"department_id"`
}

// ConfirmReturnRequest 归还确认
type ConfirmReturnRequest struct {
	Location string `json:"location"`
	Remark   string `json:"remark"`
}

func assetReceiveWorkflowMeta() (totalSteps int, pendingStep int, pendingRole string, firstStepRole string) {
	totalSteps = 2
	pendingRole = model.RoleEmployee
	firstStepRole = model.RoleITEngineer
	if tpl, err := model.GetWorkflowTemplateByBusinessType(model.BusinessTypeAssetReceive); err == nil && tpl != nil && len(tpl.Steps) > 0 {
		totalSteps = len(tpl.Steps)
		for _, step := range tpl.Steps {
			role := strings.TrimSpace(step.Role)
			switch step.StepNo {
			case 1:
				if role != "" {
					firstStepRole = role
				}
			case 2:
				if role != "" {
					pendingRole = role
				}
			}
		}
	}
	if totalSteps < 1 {
		totalSteps = 1
	}
	if totalSteps < 2 {
		pendingStep = totalSteps
		if pendingStep == 0 {
			pendingStep = 1
		}
		if strings.TrimSpace(firstStepRole) != "" {
			pendingRole = firstStepRole
		}
	} else {
		pendingStep = 2
		if strings.TrimSpace(pendingRole) == "" {
			pendingRole = model.RoleEmployee
		}
	}
	if strings.TrimSpace(firstStepRole) == "" {
		firstStepRole = model.RoleITEngineer
	}
	return
}

func getDepartmentSubtreeIDs(rootID int64) ([]int64, error) {
	if rootID <= 0 {
		return nil, nil
	}
	var depts []model.Department
	if err := model.DB.Select("id", "parent_id").Find(&depts).Error; err != nil {
		return nil, err
	}
	children := make(map[int64][]int64, len(depts))
	for i := range depts {
		pid := int64(0)
		if depts[i].ParentID != nil {
			pid = *depts[i].ParentID
		}
		children[pid] = append(children[pid], depts[i].ID)
	}
	result := make([]int64, 0, len(depts))
	seen := map[int64]struct{}{}
	var dfs func(id int64)
	dfs = func(id int64) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		result = append(result, id)
		for _, child := range children[id] {
			dfs(child)
		}
	}
	dfs(rootID)
	return result, nil
}

func resolveAssetActionActor(c *gin.Context) (service.ActorContext, error) {
	if c == nil || c.Request == nil {
		return service.ActorContext{}, service.NewUnauthenticatedAIError(errors.New("request context is required"))
	}
	return service.NewDatabaseActorResolver(model.DB).Resolve(
		c.Request.Context(),
		middleware.GetCurrentUserID(c),
		0,
		strings.TrimSpace(c.GetHeader(middleware.RequestIDHeader)),
		c.ClientIP(),
		c.Request.UserAgent(),
	)
}

func respondAssetActionError(c *gin.Context, err error, fallback string) {
	var actionErr *service.AIError
	if !errors.As(err, &actionErr) {
		util.InternalError(c, fallback)
		return
	}
	message := fallback
	if actionErr.Cause != nil && actionErr.Code != service.AIErrorCodeDependencyBadGateway && actionErr.Code != service.AIErrorCodeDependencyTimeout {
		message = actionErr.Cause.Error()
	}
	switch actionErr.Code {
	case service.AIErrorCodeUnauthenticated:
		util.Unauthorized(c, "请先登录")
	case service.AIErrorCodeForbidden:
		util.Forbidden(c, message)
	case service.AIErrorCodeNotFound:
		util.NotFound(c, "资产不存在")
	case service.AIErrorCodeInvalidArgument, service.AIErrorCodeClarification, service.AIErrorCodeConflict, service.AIErrorCodeGone:
		util.BadRequest(c, message)
	default:
		util.InternalError(c, fallback)
	}
}

// Allocate 分配资产（在用资产可强制回收后再分配，待归还资产必须先结束回收流程）
func (h *AssetHandler) Allocate(c *gin.Context) {
	var req AllocateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	assetID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || assetID <= 0 {
		util.NotFound(c, "资产不存在")
		return
	}
	actor, err := resolveAssetActionActor(c)
	if err != nil {
		respondAssetActionError(c, err, "加载操作人信息失败")
		return
	}
	var departmentID *int64
	if id := req.DepartmentID.Int64(); id > 0 {
		departmentID = &id
	}
	_, err = service.NewAssetActionService(model.DB).AssignTrustedHTTP(c.Request.Context(), actor, service.AssignAssetInput{
		AssetID: assetID, TargetUserID: req.UserID.Int64(), DepartmentID: departmentID,
		Location: req.Location, Ownership: req.Ownership, Remark: req.Remark,
	})
	if err != nil {
		respondAssetActionError(c, err, "分配资产失败")
		return
	}
	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		util.InternalError(c, "加载分配结果失败")
		return
	}
	util.SuccessWithMessage(c, "资产分配已提交，等待用户确认", asset)
}

// Accept 接受资产
func (h *AssetHandler) Accept(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return
	}

	if asset.Status != model.ITAssetStatusPendingAccept || asset.PendingUserID == nil {
		util.BadRequest(c, "该资产无需接受")
		return
	}

	if *asset.PendingUserID != userID {
		util.Forbidden(c, "仅被分配人可以接受资产")
		return
	}
	var recipient model.User
	if err := model.DB.First(&recipient, userID).Error; err != nil || recipient.WeComDepartedAt != nil {
		util.BadRequest(c, "领用人已离职或不存在，请联系管理员重新分配")
		return
	}

	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID

	asset.ResponsibleUserID = asset.PendingUserID
	asset.ResponsibleDepartmentID = asset.PendingDepartmentID
	asset.Location = asset.PendingLocation
	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.Status = model.ITAssetStatusInUse

	if err := model.DB.Save(&asset).Error; err != nil {
		util.InternalError(c, "接受资产失败: "+err.Error())
		return
	}
	if err := service.SyncPendingInventoryTaskAssigneesForAsset(c.Request.Context(), asset.ID); err != nil {
		util.InternalError(c, "同步盘点任务责任人失败: "+err.Error())
		return
	}

	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeOutbound,
		FromUserID: fromUserID,
		ToUserID:   &userID,
		FromDeptID: fromDeptID,
		ToDeptID:   asset.ResponsibleDepartmentID,
		OperatorID: userID,
		Reason:     "资产接受确认",
	}
	model.DB.Create(&flow)

	LogOperationWithDetail(
		c,
		model.OpTypeAssetAccept,
		"asset",
		asset.ID,
		asset.AssetNo,
		fmt.Sprintf("接受资产：%s（领用确认）", asset.AssetNo),
		gin.H{
			"asset_id":           asset.ID,
			"asset_no":           asset.AssetNo,
			"from_user_id":       fromUserID,
			"from_department_id": fromDeptID,
			"to_user_id":         userID,
			"to_department_id":   asset.ResponsibleDepartmentID,
			"location":           asset.Location,
			"new_status":         asset.Status,
			"operator_id":        userID,
		},
	)

	util.SuccessWithMessage(c, "资产已接受", asset)
}

// RequestReturn 发起归还申请
func (h *AssetHandler) RequestReturn(c *gin.Context) {
	var req ReturnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if errors.Is(err, io.EOF) {
			req = ReturnRequest{}
		} else {
			util.BadRequest(c, "参数错误: "+err.Error())
			return
		}
	}
	assetID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || assetID <= 0 {
		util.NotFound(c, "资产不存在")
		return
	}
	actor, err := resolveAssetActionActor(c)
	if err != nil {
		respondAssetActionError(c, err, "加载操作人信息失败")
		return
	}
	_, err = service.NewAssetActionService(model.DB).RequestReturnTrustedHTTP(c.Request.Context(), actor, service.RequestAssetReturnInput{
		AssetID: assetID, DepartmentID: req.DepartmentID, Remark: req.Remark,
	})
	if err != nil {
		respondAssetActionError(c, err, "提交归还申请失败")
		return
	}
	var asset model.ITAsset
	if err := model.DB.Preload("ResponsibleUser").First(&asset, assetID).Error; err != nil {
		util.InternalError(c, "加载归还申请结果失败")
		return
	}
	util.SuccessWithMessage(c, "归还申请已提交，等待管理员确认", asset)
}

// ConfirmReturn 确认归还入库
func (h *AssetHandler) ConfirmReturn(c *gin.Context) {
	idStr := c.Param("id")
	role := middleware.GetCurrentRole(c)
	if !isReturnApproveRole(role) {
		util.Forbidden(c, "无权限确认归还")
		return
	}
	userID := middleware.GetCurrentUserID(c)

	// 解析资产ID，支持字符串形式的大整数
	assetID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的资产ID")
		return
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return
	}

	if asset.Status != model.ITAssetStatusPendingReturn || asset.ReturnRequestedByID == nil {
		util.BadRequest(c, "该资产暂无待确认的归还申请")
		return
	}
	if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != *asset.ReturnRequestedByID {
		util.BadRequest(c, "该归还申请已失效：资产责任人已发生变化")
		return
	}
	if asset.PendingUserID != nil || asset.PendingDepartmentID != nil || strings.TrimSpace(asset.PendingLocation) != "" {
		util.BadRequest(c, "该归还申请已失效：资产已有新的待领用分配")
		return
	}

	var req ConfirmReturnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	location := strings.TrimSpace(req.Location)
	if location == "" {
		util.BadRequest(c, "请填写归库后的存放位置")
		return
	}
	if !enforceAssignableLocationScope(c, location) {
		return
	}
	remark := strings.TrimSpace(req.Remark)
	requestedByID := asset.ReturnRequestedByID

	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID
	operatorDeptID := int64(0)
	if userID > 0 {
		if deptID, err := model.GetUserDepartmentID(userID); err == nil && deptID > 0 {
			operatorDeptID = deptID
		}
	}

	asset.ResponsibleUserID = nil
	asset.ResponsibleDepartmentID = nil
	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.Location = location
	asset.Status = model.ITAssetStatusIdle
	asset.ReturnRequestedByID = nil
	asset.ReturnRequestRemark = ""
	asset.ReturnRequestedAt = nil
	if operatorDeptID > 0 {
		asset.ResponsibleDepartmentID = &operatorDeptID
	}

	if err := model.DB.Save(&asset).Error; err != nil {
		util.InternalError(c, "归还确认失败: "+err.Error())
		return
	}

	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeReturn,
		FromUserID: fromUserID,
		FromDeptID: fromDeptID,
		OperatorID: userID,
		Reason:     "归还确认入库",
		Remark:     remark,
	}
	model.DB.Create(&flow)

	// 同步更新归还工作流状态为已完成
	model.DB.Model(&model.WorkflowInstance{}).
		Where("business_type = ? AND business_id = ? AND status = ?",
			model.BusinessTypeReturn, asset.ID, model.WorkflowStatusPending).
		Updates(map[string]interface{}{
			"status":       model.WorkflowStatusCompleted,
			"current_role": "",
		})

	requesterDetail := gin.H{}
	if requestedByID != nil {
		var requester model.User
		model.DB.Select("id", "username", "real_name").First(&requester, *requestedByID)
		requesterDetail = gin.H{"id": requester.ID, "username": requester.Username, "real_name": requester.RealName}
	}

	LogOperationWithDetail(
		c,
		model.OpTypeAssetReturn,
		"asset",
		asset.ID,
		asset.AssetNo,
		fmt.Sprintf("确认归还入库：%s（归库位置：%s）", asset.AssetNo, location),
		gin.H{
			"asset_id":         asset.ID,
			"asset_no":         asset.AssetNo,
			"return_location":  location,
			"remark":           remark,
			"previous_user_id": fromUserID,
			"previous_dept_id": fromDeptID,
			"requester_id":     requestedByID,
			"requester":        requesterDetail,
			"new_status":       asset.Status,
			"operator_id":      userID,
		},
	)

	util.SuccessWithMessage(c, "资产归还已确认", asset)
}

// TransferRequest 资产转移请求
type TransferRequest struct {
	TargetUserID       util.FlexInt64 `json:"target_user_id" binding:"required"`
	TargetDepartmentID util.FlexInt64 `json:"target_department_id"`
	TargetLocation     string         `json:"target_location"`
	Remark             string         `json:"remark"`
}

// RequestTransfer 发起资产转移申请
func (h *AssetHandler) RequestTransfer(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var asset model.ITAsset
	if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&asset, id).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return
	}

	// 检查权限：仅当前责任人或管理员可以发起转移
	role := middleware.GetCurrentRole(c)
	canTransfer := false
	if asset.ResponsibleUserID != nil && *asset.ResponsibleUserID == userID {
		canTransfer = true
	}
	if role == model.RoleAdmin || role == model.RoleAssetAdmin || role == model.RoleITEngineer {
		canTransfer = true
	}
	if !canTransfer {
		util.Forbidden(c, "仅当前责任人或管理员可以发起转移")
		return
	}

	// 检查资产状态
	if asset.Status != model.ITAssetStatusInUse {
		util.BadRequest(c, "仅在用资产可以转移")
		return
	}

	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	targetUserID := req.TargetUserID.Int64()
	if targetUserID <= 0 {
		util.BadRequest(c, "请选择合法的目标用户")
		return
	}
	targetLocation := strings.TrimSpace(req.TargetLocation)
	if targetLocation == "" {
		util.BadRequest(c, "请选择目标存放位置")
		return
	}
	if !enforceAssignableLocationScope(c, targetLocation) {
		return
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if !assetBelongsToScopedLocations(scopedLocations, &asset) && !locationMatchesScopedNames(targetLocation, scopedLocations) {
			util.Forbidden(c, "仅允许操作自己负责存放位置的资产")
			return
		}
	}

	// 验证目标用户
	var targetUser model.User
	if err := model.DB.Preload("Department").First(&targetUser, targetUserID).Error; err != nil {
		util.BadRequest(c, "目标用户不存在")
		return
	}
	if !enforceAssignableTargetUserScope(c, &targetUser) {
		return
	}

	// 设置目标部门（优先使用当前可分配范围内的部门）
	var targetDeptID *int64
	if reqDeptID := req.TargetDepartmentID.Int64(); reqDeptID > 0 {
		targetDeptID = &reqDeptID
	} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok {
		if resolvedDeptID, matched := resolveAssignableDepartmentIDForUser(&targetUser, scopedDeptIDs); matched {
			targetDeptID = &resolvedDeptID
		}
	} else if targetUser.DepartmentID != nil {
		targetDeptID = targetUser.DepartmentID
	}

	// 检查是否已有进行中的转移
	if asset.Status == model.ITAssetStatusPendingAccept && asset.PendingUserID != nil {
		util.BadRequest(c, "该资产已有进行中的分配/转移流程")
		return
	}
	if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeTransfer); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	operatorID := userID

	// 更新资产状态为待接受
	asset.PendingUserID = &targetUserID
	asset.PendingDepartmentID = targetDeptID
	asset.PendingLocation = targetLocation
	asset.Status = model.ITAssetStatusPendingAccept

	if err := model.DB.Save(&asset).Error; err != nil {
		util.InternalError(c, "更新资产状态失败: "+err.Error())
		return
	}

	// 记录转移流程
	transferFlow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   model.ITFlowTypeTransfer,
		FromUserID: asset.ResponsibleUserID,
		ToUserID:   &targetUserID,
		FromDeptID: asset.ResponsibleDepartmentID,
		ToDeptID:   targetDeptID,
		OperatorID: operatorID,
		Reason:     "资产转移",
		Remark:     req.Remark,
	}
	model.DB.Create(&transferFlow)

	// 创建转移工作流
	wfID, err := model.GenerateWorkflowID(model.DB)
	if err == nil {
		totalSteps := 2
		pendingStep := 2
		pendingRole := model.RoleEmployee
		firstStepRole := model.RoleEmployee
		if tpl, tplErr := model.GetWorkflowTemplateByBusinessType(model.BusinessTypeTransfer); tplErr == nil && tpl != nil && len(tpl.Steps) > 0 {
			totalSteps = len(tpl.Steps)
			for _, step := range tpl.Steps {
				stepRole := strings.TrimSpace(step.Role)
				switch step.StepNo {
				case 1:
					if stepRole != "" {
						firstStepRole = stepRole
					}
				case 2:
					if stepRole != "" {
						pendingRole = stepRole
					}
				}
			}
		}
		if totalSteps < 1 {
			totalSteps = 1
		}
		if totalSteps < 2 {
			pendingStep = totalSteps
			if pendingStep <= 0 {
				pendingStep = 1
			}
			pendingRole = firstStepRole
		}
		if strings.TrimSpace(pendingRole) == "" {
			pendingRole = model.RoleEmployee
		}

		workflow := model.WorkflowInstance{
			ID:           wfID,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeTransfer,
			BusinessID:   asset.ID,
			CurrentStep:  pendingStep,
			TotalSteps:   totalSteps,
			CurrentRole:  pendingRole,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  operatorID,
			FormData: model.FormData{
				"asset_id":             asset.ID,
				"asset_no":             asset.AssetNo,
				"from_user_id":         asset.ResponsibleUserID,
				"target_user_id":       targetUserID,
				"target_user_name":     targetUser.RealName,
				"target_username":      targetUser.Username,
				"to_user_id":           targetUserID,
				"from_department_id":   asset.ResponsibleDepartmentID,
				"target_department_id": targetDeptID,
				"target_department_name": func() string {
					if targetUser.Department != nil {
						return targetUser.Department.Name
					}
					return ""
				}(),
				"to_department_id": targetDeptID,
				"target_location":  targetLocation,
				"remark":           req.Remark,
			},
		}
		if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
			util.BadRequest(c, err.Error())
			return
		}
		model.SetWorkflowCurrentStep(&workflow, pendingStep)
		pendingStep = workflow.CurrentStep
		if err := model.DB.Create(&workflow).Error; err != nil {
			wfID = ""
		} else if pendingStep > 1 {
			stepRole := strings.TrimSpace(firstStepRole)
			if stepRole == "" {
				stepRole = model.RoleEmployee
			}
			now := time.Now()
			step := model.WorkflowStep{
				ID:         util.GenerateID(),
				InstanceID: workflow.ID,
				StepNo:     1,
				Role:       stepRole,
				HandlerID:  &operatorID,
				Action:     model.StepActionApprove,
				Comment:    "发起资产转移",
				HandledAt:  &now,
			}
			model.DB.Create(&step)
		}
	}

	// 通知目标用户
	if strings.TrimSpace(wfID) != "" {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			go notifier.NotifyWorkflowAssigned(context.Background(), wfID)
		}
	}

	toUserDisplay := strings.TrimSpace(targetUser.RealName)
	if toUserDisplay == "" {
		toUserDisplay = strings.TrimSpace(targetUser.Username)
	}
	if toUserDisplay == "" {
		toUserDisplay = fmt.Sprintf("%d", targetUserID)
	}
	logTargetType := "asset"
	var logTargetID interface{} = asset.ID
	logTargetName := asset.AssetNo
	if strings.TrimSpace(wfID) != "" {
		logTargetType = "workflow"
		logTargetID = wfID
		logTargetName = fmt.Sprintf("流程#%s", wfID)
	}
	LogOperationWithDetail(
		c,
		model.OpTypeAssetTransfer,
		logTargetType,
		logTargetID,
		logTargetName,
		fmt.Sprintf("发起资产转移申请：%s -> %s", asset.AssetNo, toUserDisplay),
		gin.H{
			"workflow_id":         wfID,
			"asset_id":            asset.ID,
			"asset_no":            asset.AssetNo,
			"from_user_id":        asset.ResponsibleUserID,
			"from_department_id":  asset.ResponsibleDepartmentID,
			"to_user_id":          targetUserID,
			"to_department_id":    targetDeptID,
			"target_location":     targetLocation,
			"remark":              req.Remark,
			"operator_id":         operatorID,
			"target_user_display": toUserDisplay,
		},
	)

	util.SuccessWithMessage(c, "转移申请已提交，等待目标用户确认", gin.H{
		"workflow_id": wfID,
		"target_user": targetUser.RealName,
	})
}

// GetFlows 获取资产流转记录
func (h *AssetHandler) GetFlows(c *gin.Context) {
	id := c.Param("id")

	if !canViewAllAssets(c) {
		if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("location", "pending_location").First(&asset, id).Error; err != nil {
				util.NotFound(c, "资产不存在")
				return
			}
			if !assetBelongsToScopedLocations(scopedLocations, &asset) {
				util.Forbidden(c, "仅可查看自己负责存放位置的资产")
				return
			}
		} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && !hasCompanyWideAssetScope(scopedDeptIDs) {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id, pending_department_id, responsible_user_id, pending_user_id").First(&asset, id).Error; err != nil {
				util.NotFound(c, "资产不存在")
				return
			}
			if !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
				util.Forbidden(c, "仅可查看本部门资产")
				return
			}
		}
	}

	var flows []model.ITAssetFlow
	model.DB.Where("asset_id = ?", id).
		Preload("FromUser").Preload("ToUser").Preload("FromDept").Preload("ToDept").Preload("Operator").
		Order("created_at DESC").Find(&flows)

	util.Success(c, flows)
}

// AssignableUser 可分配用户（ID 为字符串避免 JS 精度丢失）
type AssignableUser struct {
	ID           string  `json:"id"`
	Username     string  `json:"username"`
	RealName     string  `json:"real_name"`
	DepartmentID *string `json:"department_id,omitempty"`
}

// GetAssignableUsers 获取可分配的用户列表
func (h *AssetHandler) GetAssignableUsers(c *gin.Context) {
	// 权限：
	// 统一按照权限配置 permission.assignable_user_scope 控制：
	// - all        → 全量
	// - department → 仅同部门（含子部门）
	// 默认为 department
	scope := getAssignableUserScopeSetting()
	positionManaged, valid := assignmentOptionsPositionScope(c)
	if !valid {
		return
	}
	if positionManaged {
		scope = "all"
	}

	query := model.DB.Preload("Department").Where("status = ? AND wecom_departed_at IS NULL", model.UserStatusActive)
	allowedDeptIDs := make([]int64, 0)
	if scope == "department" {
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			allowedDeptIDs = append(allowedDeptIDs, scopedDeptIDs...)
			userIDs, err := model.GetUserIDsInDepartmentScope(scopedDeptIDs)
			if err != nil {
				util.InternalError(c, "加载可分配用户失败: "+err.Error())
				return
			}
			if len(userIDs) == 0 {
				util.Success(c, gin.H{"users": []AssignableUser{}, "scope": scope})
				return
			}
			query = query.Where("id IN ?", userIDs)
		} else {
			currentUID := middleware.GetCurrentUserID(c)
			if currentUID == 0 {
				util.Unauthorized(c, "请先登录")
				return
			}
			var me model.User
			if err := model.DB.Select("id, department_id").First(&me, currentUID).Error; err != nil {
				util.InternalError(c, "加载用户信息失败: "+err.Error())
				return
			}
			if me.DepartmentID == nil || *me.DepartmentID == 0 {
				util.Forbidden(c, "未分配部门，无法获取可选择用户")
				return
			}
			ids, err := getDepartmentSubtreeIDs(*me.DepartmentID)
			if err != nil {
				util.InternalError(c, "加载部门信息失败: "+err.Error())
				return
			}
			if len(ids) == 0 {
				util.Forbidden(c, "暂无可选择的同部门成员")
				return
			}
			allowedDeptIDs = append(allowedDeptIDs, ids...)
			userIDs, err := model.GetUserIDsInDepartmentScope(ids)
			if err != nil {
				util.InternalError(c, "加载可分配用户失败: "+err.Error())
				return
			}
			if len(userIDs) == 0 {
				util.Success(c, gin.H{"users": []AssignableUser{}, "scope": scope})
				return
			}
			query = query.Where("id IN ?", userIDs)
		}
	}

	var users []model.User
	if err := query.Order("real_name ASC, username ASC").Find(&users).Error; err != nil {
		util.InternalError(c, "获取用户列表失败: "+err.Error())
		return
	}

	allowedDeptSet := map[int64]struct{}{}
	if len(allowedDeptIDs) > 0 {
		for _, deptID := range allowedDeptIDs {
			if deptID > 0 {
				allowedDeptSet[deptID] = struct{}{}
			}
		}
	}

	assignedDeptByUser := map[int64]int64{}
	if len(allowedDeptSet) > 0 && len(users) > 0 {
		userIDs := make([]int64, 0, len(users))
		for i := range users {
			if users[i].ID > 0 {
				userIDs = append(userIDs, users[i].ID)
			}
		}
		allowedDeptList := make([]int64, 0, len(allowedDeptSet))
		for deptID := range allowedDeptSet {
			allowedDeptList = append(allowedDeptList, deptID)
		}
		sort.Slice(allowedDeptList, func(i, j int) bool { return allowedDeptList[i] < allowedDeptList[j] })
		if len(userIDs) > 0 && len(allowedDeptList) > 0 {
			var links []model.UserDepartmentAssignment
			_ = model.DB.Select("user_id", "department_id").
				Where("user_id IN ? AND department_id IN ?", userIDs, allowedDeptList).
				Order("department_id ASC").
				Find(&links).Error
			for _, link := range links {
				if _, exists := assignedDeptByUser[link.UserID]; !exists {
					assignedDeptByUser[link.UserID] = link.DepartmentID
				}
			}
		}
	}

	// 转换为字符串 ID 避免 JavaScript 大整数精度丢失
	result := make([]AssignableUser, len(users))
	for i, u := range users {
		result[i] = AssignableUser{
			ID:       fmt.Sprintf("%d", u.ID),
			Username: u.Username,
			RealName: u.RealName,
		}
		if len(allowedDeptSet) == 0 {
			if u.DepartmentID != nil {
				deptIDStr := fmt.Sprintf("%d", *u.DepartmentID)
				result[i].DepartmentID = &deptIDStr
			}
			continue
		}
		selectedDeptID := int64(0)
		if u.DepartmentID != nil {
			if _, ok := allowedDeptSet[*u.DepartmentID]; ok {
				selectedDeptID = *u.DepartmentID
			}
		}
		if selectedDeptID == 0 {
			if assignedDeptID, ok := assignedDeptByUser[u.ID]; ok {
				selectedDeptID = assignedDeptID
			}
		}
		if selectedDeptID > 0 {
			deptIDStr := fmt.Sprintf("%d", selectedDeptID)
			result[i].DepartmentID = &deptIDStr
		}
	}

	util.Success(c, gin.H{"users": result, "scope": scope})
}

// ExportAssetChange 导出资产变更表（基于快照对比）
// 请求可带 begin/end（RFC3339 或 2006-01-02）；若未提供则使用上次导出结束时间作为 begin，end=当前时间。
func (h *AssetHandler) ExportAssetChange(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	var req struct {
		Period string   `json:"period"` // 已废弃，兼容旧前端
		Begin  string   `json:"begin"`
		End    string   `json:"end"`
		Fields []string `json:"fields"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 确定时间段
	now := time.Now()
	reqBegin, reqEnd := parseOptionalTime(req.Begin), parseOptionalTime(req.End)
	explicitRangeRequested := !reqBegin.IsZero() && !reqEnd.IsZero()
	begin, end := reqBegin, reqEnd
	history := model.LoadAssetChangeHistory()
	pending := model.LoadAssetChangePending()
	if begin.IsZero() || end.IsZero() {
		if pending && len(history) > 0 && begin.IsZero() && end.IsZero() {
			// 使用“获取待打印”时生成的快照区间
			last := history[len(history)-1]
			begin = last.StartAt
			end = last.EndAt
		}
		if begin.IsZero() && len(history) > 0 {
			last := history[len(history)-1]
			begin = last.EndAt
		}
		if begin.IsZero() {
			begin = now.AddDate(0, -1, 0) // 默认近1个月
		}
		if end.IsZero() {
			end = now
		}
	}
	if !begin.Before(end) {
		util.BadRequest(c, "开始时间需早于结束时间")
		return
	}

	// 资产变更表复用/assets导出字段结构，末尾附加变更信息列
	cols := assetChangeExportColumns()

	// 目标结束时刻快照：优先复用历史快照，保证已打印可重打且结果稳定
	currentAtEnd, err := loadSnapshotsAtOrBefore("custom", end)
	if err != nil {
		util.InternalError(c, "读取结束时刻快照失败: "+err.Error())
		return
	}
	// 兼容旧历史：部分历史记录 end 可能早于快照落库时间（毫秒/秒级），放宽一次容错窗口
	if explicitRangeRequested && len(currentAtEnd) == 0 {
		currentAtEnd, err = loadSnapshotsAtOrBefore("custom", end.Add(5*time.Minute))
		if err != nil {
			util.InternalError(c, "读取结束时刻快照失败: "+err.Error())
			return
		}
	}
	currentSnaps := snapshotsMapToRows(currentAtEnd)
	usingLiveCurrent := false
	if len(currentSnaps) == 0 {
		if explicitRangeRequested {
			util.BadRequest(c, "未找到该时间段的快照，无法重打")
			return
		}
		currentSnaps, err = buildAssetSnapshots("custom")
		if err != nil {
			util.InternalError(c, "生成快照失败: "+err.Error())
			return
		}
		usingLiveCurrent = true
	}

	// 上期快照
	prevSnaps, err := loadPreviousSnapshots("custom", begin)
	if err != nil {
		util.InternalError(c, "读取上一期快照失败: "+err.Error())
		return
	}

	// 固定比较责任人/部门/位置/CPU/内存/存储/显卡，满足资产变更业务要求
	keySet := make(map[string]bool, len(assetChangeCompareKeys))
	for _, key := range assetChangeCompareKeys {
		keySet[key] = true
	}
	changes := diffSnapshots(prevSnaps, currentSnaps, end, keySet)

	// 仅在使用实时资产生成快照时保存基线
	if usingLiveCurrent {
		if err := saveSnapshots(currentSnaps); err != nil {
			logger.Warn("saveSnapshots warn:", "error", err)

		}
	}

	// 导出 Excel
	f := excelize.NewFile()
	sheet := "资产变更表"
	idx, _ := f.NewSheet(sheet)
	if exportErr := f.DeleteSheet("Sheet1"); exportErr != nil {
		util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
		return
	}
	f.SetActiveSheet(idx)
	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	changedStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Color: "FF0000"}})
	for i, col := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if exportErr := f.SetCellValue(sheet, cell, col.Label); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheet, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		colName, _ := excelize.ColumnNumberToName(i + 1)
		if exportErr := f.SetColWidth(sheet, colName, colName, 18); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}
	for rowIdx, ch := range changes {
		row := rowIdx + 2
		rowChanged := len(ch.Changed) > 0
		for colIdx, col := range cols {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, row)
			if exportErr := f.SetCellValue(sheet, cell, ch.ValueByKey(col.Key)); exportErr != nil {
				util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
				return
			}
			if rowChanged || (ch.Changed != nil && ch.Changed[col.Key]) {
				if exportErr := f.SetCellStyle(sheet, cell, cell, changedStyle); exportErr != nil {
					util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
					return
				}
			}
		}
	}
	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		util.InternalError(c, "导出失败: "+err.Error())
		return
	}
	fileName := url.QueryEscape("资产变更_" + begin.Format("20060102") + "_" + end.Format("20060102") + ".xlsx")
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Header("X-Asset-Change-Begin", begin.Format(time.RFC3339))
	c.Header("X-Asset-Change-End", end.Format(time.RFC3339))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())

	// 指定时间段重打：不改动历史和待打印状态
	if explicitRangeRequested {
		return
	}

	// 记录历史（异步感知即可）
	operator, _ := middleware.GetCurrentUser(c)
	printedBy := ""
	if operator != nil {
		printedBy = operator.RealName
		if strings.TrimSpace(printedBy) == "" {
			printedBy = operator.Username
		}
	}

	records := history
	if pending && len(records) > 0 {
		// pending 模式：保持获取时生成的区间，仅补充打印信息
		lastIdx := len(records) - 1
		records[lastIdx].PrintedBy = printedBy
		records[lastIdx].PrintedAt = now
		if err := model.SaveAssetChangeHistory(records); err != nil {
			logger.Error("save asset change history failed:", "error", err)

		}
	} else {
		records = append(records, model.AssetChangeHistoryRecord{StartAt: begin, EndAt: end, CreatedAt: now, SnapshotAt: end, PrintedBy: printedBy, PrintedAt: now})
		if err := model.SaveAssetChangeHistory(records); err != nil {
			logger.Error("save asset change history failed:", "error", err)

		}
	}
	if err := model.SaveAssetChangePending(false); err != nil {
		logger.Error("save asset change pending failed:", "error", err)

	}
}

func parseOptionalTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t
	}
	return time.Time{}
}

// GetAssetChangeHistory 获取导出历史
func (h *AssetHandler) GetAssetChangeHistory(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	history := model.LoadAssetChangeHistory()
	pending := model.LoadAssetChangePending()
	util.Success(c, gin.H{
		"history": history,
		"pending": pending,
	})
}

// SetAssetChangePending 设置待打印状态
func (h *AssetHandler) SetAssetChangePending(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	var req struct {
		Pending bool `json:"pending"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	history := model.LoadAssetChangeHistory()
	pendingBefore := model.LoadAssetChangePending()
	now := time.Now()
	if req.Pending {
		// 先确定上一次快照时间，保证本次快照时间严格递增（避免同秒导致区间重叠）
		lastSnapshotAt := time.Time{}
		if len(history) > 0 {
			last := history[len(history)-1]
			if !last.SnapshotAt.IsZero() {
				lastSnapshotAt = last.SnapshotAt
			} else if !last.EndAt.IsZero() {
				lastSnapshotAt = last.EndAt
			}
		}

		// 生成当前快照并保存
		snaps, err := buildAssetSnapshots("custom")
		if err != nil {
			util.InternalError(c, "生成快照失败: "+err.Error())
			return
		}
		if len(snaps) > 0 {
			snapshotAt := snaps[0].Snap.GeneratedAt
			if snapshotAt.IsZero() {
				snapshotAt = now
			}
			if !lastSnapshotAt.IsZero() && !snapshotAt.After(lastSnapshotAt) {
				snapshotAt = lastSnapshotAt.Add(time.Second)
			}
			for i := range snaps {
				snaps[i].Snap.GeneratedAt = snapshotAt
			}
		}
		if err := saveSnapshots(snaps); err != nil {
			util.InternalError(c, "保存快照失败: "+err.Error())
			return
		}
		snapshotAt := now
		if len(snaps) > 0 && !snaps[0].Snap.GeneratedAt.IsZero() {
			snapshotAt = snaps[0].Snap.GeneratedAt
		}
		// 记录一次待打印区间，起点为上次快照时间（若无则当前时刻）
		begin := snapshotAt
		if !lastSnapshotAt.IsZero() {
			begin = lastSnapshotAt
		}
		end := snapshotAt
		if !end.After(begin) {
			end = begin.Add(time.Second)
		}
		newRecord := model.AssetChangeHistoryRecord{StartAt: begin, EndAt: end, CreatedAt: now, SnapshotAt: snapshotAt}
		if pendingBefore && len(history) > 0 && history[len(history)-1].PrintedAt.IsZero() {
			history[len(history)-1] = newRecord
		} else {
			history = append(history, newRecord)
		}
		if err := model.SaveAssetChangeHistory(history); err != nil {
			util.InternalError(c, "保存导出历史失败: "+err.Error())
			return
		}
	}
	if err := model.SaveAssetChangePending(req.Pending); err != nil {
		util.InternalError(c, "保存待打印状态失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "更新成功", gin.H{"pending": req.Pending, "history": history})
}

type snapshotWithKey struct {
	Key  string
	Snap model.AssetSnapshot
}

func buildAssetSnapshots(period string) ([]snapshotWithKey, error) {
	var assets []model.ITAsset
	if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").Find(&assets).Error; err != nil {
		return nil, err
	}
	now := time.Now()
	result := make([]snapshotWithKey, 0, len(assets))
	for _, a := range assets {
		key := fmt.Sprintf("%d", a.ID)
		result = append(result, snapshotWithKey{
			Key: key,
			Snap: model.AssetSnapshot{
				ID:                  util.GenerateID(),
				Period:              period,
				GeneratedAt:         now,
				AssetID:             a.ID,
				AssetNo:             a.AssetNo,
				Name:                a.Name,
				Model:               a.Model,
				Category:            a.Category,
				SN:                  a.SN,
				Brand:               a.Brand,
				Location:            a.Location,
				Ownership:           a.Ownership,
				CPU:                 a.Specifications.CPU,
				Memory:              a.Specifications.Memory,
				Storage:             a.Specifications.Storage,
				GPU:                 a.Specifications.GPU,
				ContractNo:          a.ContractNo,
				Supplier:            a.Supplier,
				WarrantyYears:       a.WarrantyYears,
				WarrantyEndDate:     a.WarrantyEndDate,
				PurchaseRequestNo:   a.PurchaseRequestNo,
				FinanceAssetNo:      a.FinanceAssetNo,
				OriginalValue:       a.OriginalValue,
				NetValue:            a.NetValue,
				ResponsibleUserID:   a.ResponsibleUserID,
				ResponsibleUserName: safeUserName(a.ResponsibleUser),
				ResponsibleDeptID:   a.ResponsibleDepartmentID,
				ResponsibleDeptName: safeDeptName(a.ResponsibleDepartment),
				Status:              a.Status,
				StatusName:          a.GetStatusName(),
			},
		})
	}
	return result, nil
}

func saveSnapshots(snaps []snapshotWithKey) error {
	if len(snaps) == 0 {
		return nil
	}
	recs := make([]model.AssetSnapshot, 0, len(snaps))
	for _, s := range snaps {
		recs = append(recs, s.Snap)
	}
	// SQLite 默认变量上限较小，资产量大时整批插入会触发 "too many SQL variables"
	return model.DB.CreateInBatches(recs, 100).Error
}

func loadSnapshotsAtOrBefore(period string, at time.Time) (map[string]model.AssetSnapshot, error) {
	var snaps []model.AssetSnapshot
	if err := model.DB.Where("period = ? AND generated_at <= ?", period, at).
		Order("generated_at DESC").
		Limit(100000).
		Find(&snaps).Error; err != nil {
		return nil, err
	}
	mp := make(map[string]model.AssetSnapshot, len(snaps))
	for _, s := range snaps {
		key := fmt.Sprintf("%d", s.AssetID)
		if _, ok := mp[key]; !ok {
			mp[key] = s
		}
	}
	return mp, nil
}

func snapshotsMapToRows(snaps map[string]model.AssetSnapshot) []snapshotWithKey {
	if len(snaps) == 0 {
		return nil
	}
	keys := make([]string, 0, len(snaps))
	for k := range snaps {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		idI, errI := strconv.ParseInt(keys[i], 10, 64)
		idJ, errJ := strconv.ParseInt(keys[j], 10, 64)
		if errI == nil && errJ == nil {
			return idI < idJ
		}
		return keys[i] < keys[j]
	})
	out := make([]snapshotWithKey, 0, len(keys))
	for _, key := range keys {
		out = append(out, snapshotWithKey{Key: key, Snap: snaps[key]})
	}
	return out
}

// 上期：最近一条同周期且生成时间早于或等于 start（包含上次导出时的基线）
func loadPreviousSnapshots(period string, start time.Time) (map[string]model.AssetSnapshot, error) {
	var snaps []model.AssetSnapshot
	if err := model.DB.Where("period = ? AND generated_at <= ?", period, start).
		Order("generated_at DESC").
		Limit(100000).
		Find(&snaps).Error; err != nil {
		return nil, err
	}
	mp := make(map[string]model.AssetSnapshot, len(snaps))
	for _, s := range snaps {
		key := fmt.Sprintf("%d", s.AssetID)
		if _, ok := mp[key]; !ok {
			mp[key] = s
		}
	}
	return mp, nil
}

type assetChangeRow struct {
	AssetNo           string
	Model             string
	Category          string
	SN                string
	Brand             string
	Status            string
	Responsible       string
	Department        string
	Location          string
	Ownership         string
	CPU               string
	Memory            string
	Storage           string
	GPU               string
	ContractNo        string
	Supplier          string
	WarrantyYears     string
	WarrantyEnd       string
	PurchaseRequestNo string
	FinanceAssetNo    string
	OriginalValue     string
	NetValue          string
	ChangeTime        string
	Remark            string
	Changed           map[string]bool
}

func (r assetChangeRow) ValueByKey(key string) interface{} {
	switch key {
	case "asset_no":
		return r.AssetNo
	case "model":
		return r.Model
	case "category":
		return r.Category
	case "sn":
		return r.SN
	case "brand":
		return r.Brand
	case "status":
		return r.Status
	case "responsible":
		return r.Responsible
	case "department":
		return r.Department
	case "location":
		return r.Location
	case "ownership":
		return r.Ownership
	case "cpu":
		return r.CPU
	case "memory":
		return r.Memory
	case "storage":
		return r.Storage
	case "gpu":
		return r.GPU
	case "contract_no":
		return r.ContractNo
	case "supplier":
		return r.Supplier
	case "warranty_years":
		return r.WarrantyYears
	case "warranty_end":
		return r.WarrantyEnd
	case "purchase_request_no":
		return r.PurchaseRequestNo
	case "finance_asset_no":
		return r.FinanceAssetNo
	case "original_value":
		return r.OriginalValue
	case "net_value":
		return r.NetValue
	case "change_time":
		return r.ChangeTime
	case "remark":
		return r.Remark
	default:
		return ""
	}
}

func ownershipName(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case model.ITAssetOwnershipPersonal:
		return "个人资产"
	case model.ITAssetOwnershipPublic:
		fallthrough
	default:
		return "公共资产"
	}
}

func diffSnapshots(prev map[string]model.AssetSnapshot, curr []snapshotWithKey, end time.Time, keySet map[string]bool) []assetChangeRow {
	rows := make([]assetChangeRow, 0)
	fm := model.AssetChangeFieldMap()
	for _, cur := range curr {
		p, ok := prev[cur.Key]
		if !ok {
			rows = append(rows, assetChangeRow{
				AssetNo:       cur.Snap.AssetNo,
				Model:         cur.Snap.Model,
				Category:      cur.Snap.Category,
				SN:            cur.Snap.SN,
				Brand:         cur.Snap.Brand,
				Status:        cur.Snap.StatusName,
				Responsible:   cur.Snap.ResponsibleUserName,
				Department:    cur.Snap.ResponsibleDeptName,
				Location:      cur.Snap.Location,
				Ownership:     ownershipName(cur.Snap.Ownership),
				CPU:           cur.Snap.CPU,
				Memory:        cur.Snap.Memory,
				Storage:       cur.Snap.Storage,
				GPU:           cur.Snap.GPU,
				ContractNo:    cur.Snap.ContractNo,
				Supplier:      cur.Snap.Supplier,
				WarrantyYears: fmt.Sprintf("%d", cur.Snap.WarrantyYears),
				WarrantyEnd: func() string {
					if cur.Snap.WarrantyEndDate == nil {
						return ""
					}
					return cur.Snap.WarrantyEndDate.Format("2006-01-02")
				}(),
				PurchaseRequestNo: cur.Snap.PurchaseRequestNo,
				FinanceAssetNo:    cur.Snap.FinanceAssetNo,
				OriginalValue:     fmt.Sprintf("%.2f", cur.Snap.OriginalValue),
				NetValue:          fmt.Sprintf("%.2f", cur.Snap.NetValue),
				ChangeTime:        end.Add(-time.Second).Format("2006-01-02 15:04"),
				Remark:            "新增",
				Changed: func() map[string]bool {
					mp := make(map[string]bool)
					for k := range keySet {
						mp[k] = true
					}
					return mp
				}(),
			})
			continue
		}

		row := assetChangeRow{
			AssetNo:       cur.Snap.AssetNo,
			Model:         cur.Snap.Model,
			Category:      cur.Snap.Category,
			SN:            cur.Snap.SN,
			Brand:         cur.Snap.Brand,
			Status:        cur.Snap.StatusName,
			Responsible:   cur.Snap.ResponsibleUserName,
			Department:    cur.Snap.ResponsibleDeptName,
			Location:      cur.Snap.Location,
			Ownership:     ownershipName(cur.Snap.Ownership),
			CPU:           cur.Snap.CPU,
			Memory:        cur.Snap.Memory,
			Storage:       cur.Snap.Storage,
			GPU:           cur.Snap.GPU,
			ContractNo:    cur.Snap.ContractNo,
			Supplier:      cur.Snap.Supplier,
			WarrantyYears: fmt.Sprintf("%d", cur.Snap.WarrantyYears),
			WarrantyEnd: func() string {
				if cur.Snap.WarrantyEndDate == nil {
					return ""
				}
				return cur.Snap.WarrantyEndDate.Format("2006-01-02")
			}(),
			PurchaseRequestNo: cur.Snap.PurchaseRequestNo,
			FinanceAssetNo:    cur.Snap.FinanceAssetNo,
			OriginalValue:     fmt.Sprintf("%.2f", cur.Snap.OriginalValue),
			NetValue:          fmt.Sprintf("%.2f", cur.Snap.NetValue),
			ChangeTime:        end.Add(-time.Second).Format("2006-01-02 15:04"),
			Changed:           map[string]bool{},
		}

		changes := make([]string, 0)
		compare := func(key string, oldVal interface{}, newVal interface{}) {
			if !keySet[key] {
				return
			}
			oldStr := fmt.Sprintf("%v", oldVal)
			newStr := fmt.Sprintf("%v", newVal)
			if strings.TrimSpace(oldStr) != strings.TrimSpace(newStr) {
				row.Changed[key] = true
				label := fm[key]
				if label == "" {
					label = key
				}
				changes = append(changes, fmt.Sprintf("%s: %s -> %s", label, oldStr, newStr))
			}
		}

		compare("model", p.Model, cur.Snap.Model)
		compare("category", p.Category, cur.Snap.Category)
		compare("sn", p.SN, cur.Snap.SN)
		compare("brand", p.Brand, cur.Snap.Brand)
		compare("status", p.StatusName, cur.Snap.StatusName)
		compare("responsible", p.ResponsibleUserName, cur.Snap.ResponsibleUserName)
		compare("department", p.ResponsibleDeptName, cur.Snap.ResponsibleDeptName)
		compare("location", p.Location, cur.Snap.Location)
		compare("ownership", ownershipName(p.Ownership), ownershipName(cur.Snap.Ownership))
		compare("cpu", p.CPU, cur.Snap.CPU)
		compare("memory", p.Memory, cur.Snap.Memory)
		compare("storage", p.Storage, cur.Snap.Storage)
		compare("gpu", p.GPU, cur.Snap.GPU)
		compare("contract_no", p.ContractNo, cur.Snap.ContractNo)
		compare("supplier", p.Supplier, cur.Snap.Supplier)
		compare("warranty_years", p.WarrantyYears, cur.Snap.WarrantyYears)
		compare("warranty_end", func() string {
			if p.WarrantyEndDate == nil {
				return ""
			}
			return p.WarrantyEndDate.Format("2006-01-02")
		}(), func() string {
			if cur.Snap.WarrantyEndDate == nil {
				return ""
			}
			return cur.Snap.WarrantyEndDate.Format("2006-01-02")
		}())
		compare("purchase_request_no", p.PurchaseRequestNo, cur.Snap.PurchaseRequestNo)
		compare("finance_asset_no", p.FinanceAssetNo, cur.Snap.FinanceAssetNo)
		compare("original_value", fmt.Sprintf("%.2f", p.OriginalValue), fmt.Sprintf("%.2f", cur.Snap.OriginalValue))
		compare("net_value", fmt.Sprintf("%.2f", p.NetValue), fmt.Sprintf("%.2f", cur.Snap.NetValue))

		// 有变更则记录备注并标红；无变更不输出，避免“无变更也统计有变更”
		if len(changes) > 0 {
			row.Remark = strings.Join(changes, "; ")
			row.ChangeTime = end.Add(-time.Second).Format("2006-01-02 15:04")
			rows = append(rows, row)
		}
	}
	return rows
}

// AssignableDepartment 可分配部门（ID 为字符串避免 JS 精度丢失）
type AssignableDepartment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GetAssignableDepartments 获取可分配的部门列表
func (h *AssetHandler) GetAssignableDepartments(c *gin.Context) {
	scope := getAssignableUserScopeSetting()
	positionManaged, valid := assignmentOptionsPositionScope(c)
	if !valid {
		return
	}
	if positionManaged {
		scope = "all"
	}
	query := model.DB.Order("name ASC, id ASC")
	if scope == "department" {
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = query.Where("id IN ?", scopedDeptIDs)
		} else {
			currentUID := middleware.GetCurrentUserID(c)
			if currentUID == 0 {
				util.Unauthorized(c, "请先登录")
				return
			}

			var me model.User
			if err := model.DB.Select("id, department_id").First(&me, currentUID).Error; err != nil {
				util.InternalError(c, "加载用户信息失败: "+err.Error())
				return
			}
			if me.DepartmentID == nil || *me.DepartmentID == 0 {
				util.Forbidden(c, "未分配部门，无法获取可选择部门")
				return
			}

			ids, err := getDepartmentSubtreeIDs(*me.DepartmentID)
			if err != nil {
				util.InternalError(c, "加载部门信息失败: "+err.Error())
				return
			}
			if len(ids) == 0 {
				util.Forbidden(c, "暂无可选择的同部门范围")
				return
			}
			query = query.Where("id IN ?", ids)
		}
	}

	var departments []model.Department
	if err := query.Find(&departments).Error; err != nil {
		util.InternalError(c, "获取部门列表失败: "+err.Error())
		return
	}

	// 转换为字符串 ID 避免 JavaScript 大整数精度丢失
	result := make([]AssignableDepartment, len(departments))
	for i, d := range departments {
		result[i] = AssignableDepartment{
			ID:   fmt.Sprintf("%d", d.ID),
			Name: d.Name,
		}
	}

	util.Success(c, result)
}
