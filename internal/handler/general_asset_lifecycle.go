package handler

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GeneralLifecycleOutboundItemRequest struct {
	ItemID   util.FlexInt64   `json:"item_id"`
	Quantity int              `json:"quantity"`
	BatchIDs []util.FlexInt64 `json:"batch_ids"`
	UnitIDs  []util.FlexInt64 `json:"unit_ids"`
	Remark   string           `json:"remark"`
}

type GeneralLifecycleOutboundRequest struct {
	TargetType            string                                `json:"target_type"`
	TargetUserID          util.FlexInt64                        `json:"target_user_id"`
	TargetDepartmentID    util.FlexInt64                        `json:"target_department_id"`
	TargetStorageLocation string                                `json:"target_storage_location"`
	TargetITAssetID       util.FlexInt64                        `json:"target_it_asset_id"`
	Items                 []GeneralLifecycleOutboundItemRequest `json:"items"`
	Remark                string                                `json:"remark"`
}

type GeneralLifecycleReturnItemRequest struct {
	AllocationID util.FlexInt64 `json:"allocation_id"`
	Quantity     int            `json:"quantity"`
}

type GeneralLifecycleReturnRequest struct {
	Items  []GeneralLifecycleReturnItemRequest `json:"items"`
	Remark string                              `json:"remark"`
}

func (h *GeneralAssetHandler) CreateOutboundWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req GeneralLifecycleOutboundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	target, err := validateGeneralLifecycleTarget(req)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	if !hasGeneralAssetManagePermission(c) && (target.Type != model.GeneralTargetUser || target.UserID != operatorID) {
		util.Forbidden(c, "仅可为本人发起通用资产领用")
		return
	}
	if len(req.Items) == 0 {
		util.BadRequest(c, "请至少选择一项资产")
		return
	}
	if operationErr := validateGeneralLifecycleTargetExists(target); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}
	if !enforceGeneralLifecycleTargetScope(c, target) {
		return
	}

	validatedItems, err := validateGeneralOutboundItems(c, req.Items, target.Type)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	if operationErr := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeGeneralAssign); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}
	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	order := model.GeneralOutboundOrder{
		ID: util.GenerateID(), OrderNo: workflowID, Status: model.GeneralOrderStatusPending,
		ApplicantID: operatorID, TargetType: target.Type, WorkflowID: workflowID,
		TargetUserID: positiveHandlerInt64Pointer(target.UserID), TargetDepartmentID: positiveHandlerInt64Pointer(target.DepartmentID),
		TargetStorageLocation: target.StorageLocation, TargetITAssetID: positiveHandlerInt64Pointer(target.ITAssetID),
		Remark: strings.TrimSpace(req.Remark),
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if operationErr := tx.Create(&order).Error; operationErr != nil {
			return operationErr
		}
		for _, item := range validatedItems {
			row := model.GeneralOutboundOrderItem{
				ID: util.GenerateID(), OrderID: order.ID, ItemID: item.item.ID, ItemName: item.item.Name,
				Quantity: item.request.Quantity, ApprovedQuantity: item.request.Quantity,
				BatchIDs: model.Int64List(flexIDsToInt64(item.request.BatchIDs)), UnitIDs: model.Int64List(flexIDsToInt64(item.request.UnitIDs)),
				Remark: strings.TrimSpace(item.request.Remark),
			}
			if operationErr := tx.Create(&row).Error; operationErr != nil {
				return operationErr
			}
		}
		workflow := model.WorkflowInstance{
			ID: workflowID, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeGeneralAssign,
			BusinessID: order.ID, CurrentStep: 1, Status: model.WorkflowStatusPending, InitiatorID: operatorID,
			FormData: model.FormData{
				"order_id": order.ID, "order_no": order.OrderNo, "order_model": "general_outbound",
				"target_type": target.Type, "target_user_id": target.UserID, "target_department_id": target.DepartmentID,
				"target_storage_location": target.StorageLocation, "target_it_asset_id": target.ITAssetID,
			},
		}
		if operationErr := model.ApplyWorkflowTemplateToNewInstance(&workflow); operationErr != nil {
			return operationErr
		}
		if target.Type != model.GeneralTargetUser {
			workflow.TotalSteps = 1
		}
		return tx.Create(&workflow).Error
	})
	if err != nil {
		util.InternalError(c, "创建出库流程失败: "+err.Error())
		return
	}
	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflowID)
		}
	})
	util.SuccessWithMessage(c, "出库流程已提交", order)
}

func (h *GeneralAssetHandler) CreateReturnWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req GeneralLifecycleReturnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if len(req.Items) == 0 {
		util.BadRequest(c, "请至少选择一项待退资产")
		return
	}
	allocations, err := validateGeneralReturnAllocations(c, req.Items, operatorID)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	if operationErr := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeGeneralReturn); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}
	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	order := model.GeneralReturnOrder{
		ID: util.GenerateID(), OrderNo: workflowID, Status: model.GeneralOrderStatusPending,
		ReturnerID: operatorID, WorkflowID: workflowID, Remark: strings.TrimSpace(req.Remark),
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if operationErr := tx.Create(&order).Error; operationErr != nil {
			return operationErr
		}
		for index, allocation := range allocations {
			allocationID := allocation.ID
			row := model.GeneralReturnOrderItem{
				ID: util.GenerateID(), OrderID: order.ID, ItemID: allocation.ItemID, ItemName: allocation.Item.Name,
				BatchID: allocation.BatchID, UnitID: allocation.UnitID, AllocationID: &allocationID, Quantity: req.Items[index].Quantity,
			}
			if operationErr := tx.Create(&row).Error; operationErr != nil {
				return operationErr
			}
		}
		workflow := model.WorkflowInstance{
			ID: workflowID, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeGeneralReturn,
			BusinessID: order.ID, CurrentStep: 1, Status: model.WorkflowStatusPending, InitiatorID: operatorID,
			FormData: model.FormData{
				"order_id": order.ID, "order_no": order.OrderNo, "order_model": "general_return_inspection", "remark": order.Remark,
			},
		}
		if operationErr := model.ApplyWorkflowTemplateToNewInstance(&workflow); operationErr != nil {
			return operationErr
		}
		model.SetWorkflowCurrentStep(&workflow, 2)
		if operationErr := tx.Create(&workflow).Error; operationErr != nil {
			return operationErr
		}
		now := time.Now()
		return tx.Create(&model.WorkflowStep{
			ID: util.GenerateID(), InstanceID: workflow.ID, StepNo: 1, Role: model.RoleEmployee,
			HandlerID: &operatorID, Action: model.StepActionApprove, Comment: "提交退回验收", HandledAt: &now,
		}).Error
	})
	if err != nil {
		util.InternalError(c, "创建退回验收流程失败: "+err.Error())
		return
	}
	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflowID)
		}
	})
	util.SuccessWithMessage(c, "退回申请已提交，等待IT验收", order)
}

func validateGeneralReturnAllocations(c *gin.Context, requests []GeneralLifecycleReturnItemRequest, operatorID int64) ([]model.GeneralAssetAllocation, error) {
	manageAll := hasGeneralAssetManagePermission(c)
	seen := make(map[int64]struct{}, len(requests))
	result := make([]model.GeneralAssetAllocation, 0, len(requests))
	for _, request := range requests {
		allocationID := request.AllocationID.Int64()
		if allocationID <= 0 || request.Quantity <= 0 {
			return nil, errors.New("退回明细无效")
		}
		if _, duplicated := seen[allocationID]; duplicated {
			return nil, errors.New("同一分配记录不能重复提交")
		}
		seen[allocationID] = struct{}{}
		var allocation model.GeneralAssetAllocation
		if err := model.DB.Preload("Item").First(&allocation, allocationID).Error; err != nil {
			return nil, errors.New("待退资产不存在")
		}
		if allocation.Status != model.GeneralAllocationStatusActive || request.Quantity > allocation.Quantity {
			return nil, errors.New("待退数量超过当前持有数量")
		}
		var pendingQuantity int
		if err := model.DB.Model(&model.GeneralReturnOrderItem{}).
			Joins("JOIN general_return_orders ON general_return_orders.id = general_return_order_items.order_id").
			Where("general_return_order_items.allocation_id = ? AND general_return_orders.status = ?", allocationID, model.GeneralOrderStatusPending).
			Select("COALESCE(SUM(general_return_order_items.quantity), 0)").Scan(&pendingQuantity).Error; err != nil {
			return nil, err
		}
		if request.Quantity > allocation.Quantity-pendingQuantity {
			return nil, errors.New("该资产已有待验收退回单，可退数量不足")
		}
		if !manageAll && (allocation.TargetType != model.GeneralTargetUser || allocation.TargetUserID == nil || *allocation.TargetUserID != operatorID) {
			return nil, errors.New("无权限退回该资产")
		}
		profile := model.AssetCategory{Returnable: true}
		var storedProfile model.AssetCategory
		if err := model.DB.Where("value = ?", allocation.Item.Category).First(&storedProfile).Error; err == nil {
			profile = storedProfile
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if !profile.Returnable {
			return nil, fmt.Errorf("%s不可退回", allocation.Item.Name)
		}
		result = append(result, allocation)
	}
	return result, nil
}

type validatedGeneralOutboundItem struct {
	request GeneralLifecycleOutboundItemRequest
	item    model.GeneralItem
	profile model.AssetCategory
}

func validateGeneralOutboundItems(c *gin.Context, requests []GeneralLifecycleOutboundItemRequest, targetType string) ([]validatedGeneralOutboundItem, error) {
	scopeIDs, scoped, err := resolveGeneralAssetScope(c)
	if err != nil {
		return nil, fmt.Errorf("校验资产范围失败: %w", err)
	}
	seen := make(map[int64]struct{}, len(requests))
	validated := make([]validatedGeneralOutboundItem, 0, len(requests))
	for _, request := range requests {
		itemID := request.ItemID.Int64()
		if itemID <= 0 || request.Quantity <= 0 {
			return nil, errors.New("资产明细无效")
		}
		if _, duplicated := seen[itemID]; duplicated {
			return nil, errors.New("同一物料不能重复提交")
		}
		seen[itemID] = struct{}{}
		var item model.GeneralItem
		if err := model.DB.First(&item, itemID).Error; err != nil {
			return nil, errors.New("通用资产不存在")
		}
		if !item.Enabled {
			return nil, fmt.Errorf("%s已停用", item.Name)
		}
		if scoped && !generalDepartmentInScope(item.DepartmentID, scopeIDs) {
			return nil, fmt.Errorf("无权限操作%s", item.Name)
		}
		profile := model.AssetCategory{Value: item.Category, TrackingMode: model.GeneralTrackingBulk, IssueTargetTypes: model.StringList{model.GeneralTargetUser, model.GeneralTargetDepartment, model.GeneralTargetStorageLocation}}
		var storedProfile model.AssetCategory
		if err := model.DB.Where("value = ?", item.Category).First(&storedProfile).Error; err == nil {
			profile = storedProfile
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if !generalCategoryAllowsTarget(profile, targetType) {
			return nil, fmt.Errorf("%s不允许绑定到该去向", item.Name)
		}
		if err := validateGeneralOutboundSelection(item, profile, request); err != nil {
			return nil, err
		}
		validated = append(validated, validatedGeneralOutboundItem{request: request, item: item, profile: profile})
	}
	return validated, nil
}

func validateGeneralOutboundSelection(item model.GeneralItem, profile model.AssetCategory, request GeneralLifecycleOutboundItemRequest) error {
	if profile.TrackingMode == model.GeneralTrackingSerial {
		unitIDs := flexIDsToInt64(request.UnitIDs)
		if len(unitIDs) != request.Quantity {
			return fmt.Errorf("%s必须选择与数量一致的单件", item.Name)
		}
		var count int64
		if err := model.DB.Model(&model.GeneralAssetUnit{}).
			Where("id IN ? AND item_id = ? AND status = ?", unitIDs, item.ID, model.GeneralUnitStatusInStock).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(unitIDs)) {
			return fmt.Errorf("%s包含不可出库的单件", item.Name)
		}
	} else {
		if len(request.UnitIDs) > 0 {
			return fmt.Errorf("%s按数量管理，不能选择单件", item.Name)
		}
		query := model.DB.Model(&model.GeneralStockBatch{}).Where("item_id = ?", item.ID)
		if batchIDs := flexIDsToInt64(request.BatchIDs); len(batchIDs) > 0 {
			query = query.Where("id IN ?", batchIDs)
		}
		var available int
		if err := query.Select("COALESCE(SUM(available_quantity), 0)").Scan(&available).Error; err != nil {
			return err
		}
		if available < request.Quantity {
			return fmt.Errorf("%s库存不足", item.Name)
		}
	}
	return nil
}

func validateGeneralLifecycleTarget(req GeneralLifecycleOutboundRequest) (service.GeneralTarget, error) {
	target := service.GeneralTarget{
		Type: strings.TrimSpace(req.TargetType), UserID: req.TargetUserID.Int64(), DepartmentID: req.TargetDepartmentID.Int64(),
		StorageLocation: strings.TrimSpace(req.TargetStorageLocation), ITAssetID: req.TargetITAssetID.Int64(),
	}
	targetCount := 0
	if target.UserID > 0 {
		targetCount++
	}
	if target.DepartmentID > 0 {
		targetCount++
	}
	if target.StorageLocation != "" {
		targetCount++
	}
	if target.ITAssetID > 0 {
		targetCount++
	}
	if targetCount != 1 {
		return target, errors.New("只能指定一个出库去向")
	}
	switch target.Type {
	case model.GeneralTargetUser:
		if target.UserID <= 0 {
			return target, errors.New("请选择领用人")
		}
	case model.GeneralTargetDepartment:
		if target.DepartmentID <= 0 {
			return target, errors.New("请选择部门")
		}
	case model.GeneralTargetStorageLocation:
		if target.StorageLocation == "" {
			return target, errors.New("请选择存放位置")
		}
	case model.GeneralTargetITAsset:
		if target.ITAssetID <= 0 {
			return target, errors.New("请选择IT设备")
		}
	default:
		return target, errors.New("不支持的出库去向")
	}
	return target, nil
}

func validateGeneralLifecycleTargetExists(target service.GeneralTarget) error {
	var count int64
	switch target.Type {
	case model.GeneralTargetUser:
		if err := model.DB.Model(&model.User{}).Where("id = ? AND status = ?", target.UserID, model.UserStatusActive).Count(&count).Error; err != nil {
			return err
		}
	case model.GeneralTargetDepartment:
		if err := model.DB.Model(&model.Department{}).Where("id = ?", target.DepartmentID).Count(&count).Error; err != nil {
			return err
		}
	case model.GeneralTargetStorageLocation:
		locations, err := model.LoadPersonnelStorageLocations()
		if err != nil {
			return err
		}
		for _, location := range locations {
			if location.Name == target.StorageLocation {
				count = 1
				break
			}
		}
	case model.GeneralTargetITAsset:
		if err := model.DB.Model(&model.ITAsset{}).Where("id = ? AND status <> ?", target.ITAssetID, model.ITAssetStatusDisposed).Count(&count).Error; err != nil {
			return err
		}
	}
	if count != 1 {
		return errors.New("出库去向不存在或不可用")
	}
	return nil
}

func enforceGeneralLifecycleTargetScope(c *gin.Context, target service.GeneralTarget) bool {
	switch target.Type {
	case model.GeneralTargetUser:
		var user model.User
		if err := model.DB.Select("id", "department_id").First(&user, target.UserID).Error; err != nil {
			util.BadRequest(c, "目标用户不存在")
			return false
		}
		return enforceAssignableTargetUserScope(c, &user)
	case model.GeneralTargetDepartment:
		scopeIDs, scoped, err := resolveGeneralAssetScope(c)
		if err != nil {
			util.InternalError(c, "加载部门范围失败: "+err.Error())
			return false
		}
		if scoped && !containsDepartmentID(scopeIDs, target.DepartmentID) {
			util.Forbidden(c, "仅可选择被管理部门范围内的去向")
			return false
		}
	case model.GeneralTargetStorageLocation:
		return enforceAssignableLocationScope(c, target.StorageLocation)
	case model.GeneralTargetITAsset:
		var asset model.ITAsset
		if err := model.DB.First(&asset, target.ITAssetID).Error; err != nil {
			util.BadRequest(c, "目标IT设备不存在")
			return false
		}
		if scopedDeptIDs, scoped := getITEngineerScopedDepartmentIDs(c); scoped && len(scopedDeptIDs) > 0 && !hasCompanyWideAssetScope(scopedDeptIDs) && !assetBelongsToScopedDepartments(scopedDeptIDs, &asset) {
			util.Forbidden(c, "仅可绑定被管理部门范围内的IT设备")
			return false
		}
		if scopedLocations, scoped := getLocationScopedNames(c); scoped && len(scopedLocations) > 0 && !assetBelongsToScopedLocations(scopedLocations, &asset) {
			util.Forbidden(c, "仅可绑定自己负责存放位置的IT设备")
			return false
		}
	}
	return true
}

func generalCategoryAllowsTarget(profile model.AssetCategory, targetType string) bool {
	for _, allowed := range profile.IssueTargetTypes {
		if allowed == targetType {
			return true
		}
	}
	return false
}

func generalDepartmentInScope(departmentID *int64, scopeIDs []int64) bool {
	if departmentID == nil {
		return false
	}
	for _, scopeID := range scopeIDs {
		if scopeID == *departmentID {
			return true
		}
	}
	return false
}

func flexIDsToInt64(values []util.FlexInt64) []int64 {
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value.Int64() > 0 {
			result = append(result, value.Int64())
		}
	}
	return result
}

func positiveHandlerInt64Pointer(value int64) *int64 {
	if value <= 0 {
		return nil
	}
	return &value
}

func (h *GeneralAssetHandler) ListCategories(c *gin.Context) {
	var categories []model.AssetCategory
	if err := model.DB.Where("asset_type = ?", model.AssetTypeGeneral).Order("sort_order ASC, id ASC").Find(&categories).Error; err != nil {
		util.InternalError(c, "加载分类失败: "+err.Error())
		return
	}
	util.Success(c, categories)
}

func (h *GeneralAssetHandler) GetCategorySchema(c *gin.Context) {
	var category model.AssetCategory
	if err := model.DB.Where("asset_type = ? AND value = ?", model.AssetTypeGeneral, strings.TrimSpace(c.Param("value"))).First(&category).Error; err != nil {
		util.NotFound(c, "分类不存在")
		return
	}
	util.Success(c, category)
}

func (h *GeneralAssetHandler) ListBatches(c *gin.Context) {
	h.listGeneralLifecycleRows(c, &[]model.GeneralStockBatch{}, "item_id")
}

func (h *GeneralAssetHandler) ListUnits(c *gin.Context) {
	h.listGeneralLifecycleRows(c, &[]model.GeneralAssetUnit{}, "item_id")
}

func (h *GeneralAssetHandler) ListAllocations(c *gin.Context) {
	itemID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || itemID <= 0 {
		util.BadRequest(c, "资产ID无效")
		return
	}
	query := model.DB.Preload("Item").Preload("Batch").Preload("Unit").Where("item_id = ?", itemID)
	if hasGeneralAssetManagePermission(c) {
		if err := authorizeGeneralLifecycleItem(c, itemID); err != nil {
			writeGeneralLifecycleAuthorizationError(c, err)
			return
		}
	} else {
		userID := middleware.GetCurrentUserID(c)
		if userID <= 0 {
			util.Unauthorized(c, "请先登录")
			return
		}
		query = query.Where("target_type = ? AND target_user_id = ?", model.GeneralTargetUser, userID)
	}
	var rows []model.GeneralAssetAllocation
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		util.InternalError(c, "加载分配记录失败: "+err.Error())
		return
	}
	util.Success(c, rows)
}

func (h *GeneralAssetHandler) listGeneralLifecycleRows(c *gin.Context, destination interface{}, column string) {
	itemID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || itemID <= 0 {
		util.BadRequest(c, "资产ID无效")
		return
	}
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限查看库存明细")
		return
	}
	if err := authorizeGeneralLifecycleItem(c, itemID); err != nil {
		writeGeneralLifecycleAuthorizationError(c, err)
		return
	}
	if err := model.DB.Where(column+" = ?", itemID).Order("created_at DESC").Find(destination).Error; err != nil {
		util.InternalError(c, "加载资产明细失败: "+err.Error())
		return
	}
	util.Success(c, destination)
}

func (h *GeneralAssetHandler) ListITBoundComponents(c *gin.Context) {
	itAssetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || itAssetID <= 0 {
		util.BadRequest(c, "IT设备ID无效")
		return
	}
	var asset model.ITAsset
	if operationErr := model.DB.First(&asset, itAssetID).Error; operationErr != nil {
		util.NotFound(c, "IT设备不存在")
		return
	}
	if !hasGeneralAssetManagePermission(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID <= 0 || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != userID {
			util.Forbidden(c, "无权限查看该IT设备绑定组件")
			return
		}
	}
	rows, err := service.NewGeneralInventoryService(model.DB).ListITBoundComponents(itAssetID)
	if err != nil {
		util.InternalError(c, "加载绑定组件失败: "+err.Error())
		return
	}
	util.Success(c, rows)
}

func authorizeGeneralLifecycleItem(c *gin.Context, itemID int64) error {
	var item model.GeneralItem
	if err := model.DB.First(&item, itemID).Error; err != nil {
		return err
	}
	scopeIDs, scoped, err := resolveGeneralAssetScope(c)
	if err != nil {
		return err
	}
	if scoped && !generalDepartmentInScope(item.DepartmentID, scopeIDs) {
		return errGeneralLifecycleOutOfScope
	}
	return nil
}

var errGeneralLifecycleOutOfScope = errors.New("general lifecycle item out of scope")

func writeGeneralLifecycleAuthorizationError(c *gin.Context, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		util.NotFound(c, "通用资产不存在")
		return
	}
	if errors.Is(err, errGeneralLifecycleOutOfScope) {
		util.Forbidden(c, "无权限查看该通用资产")
		return
	}
	util.InternalError(c, "校验资产范围失败: "+err.Error())
}

func (h *WorkflowHandler) completeGeneralInspectionReturnWorkflow(workflow *model.WorkflowInstance, operatorID int64, formData map[string]interface{}) error {
	if workflow == nil || operatorID <= 0 {
		return errors.New("退回验收参数无效")
	}
	decisions, err := parseGeneralInspectionDecisions(formData)
	if err != nil {
		return err
	}
	return model.DB.Transaction(func(tx *gorm.DB) error {
		var order model.GeneralReturnOrder
		if err := tx.Preload("Items").First(&order, workflow.BusinessID).Error; err != nil {
			return err
		}
		if order.Status == model.GeneralOrderStatusCompleted {
			return nil
		}
		if order.Status != model.GeneralOrderStatusPending || len(order.Items) == 0 {
			return errors.New("退回单状态无效")
		}
		expected := make(map[int64]int, len(order.Items))
		for _, item := range order.Items {
			if item.AllocationID == nil || *item.AllocationID <= 0 || item.Disposition != "" {
				return errors.New("退回单验收明细无效")
			}
			expected[*item.AllocationID] += item.Quantity
		}
		actual := make(map[int64]int, len(decisions))
		for _, decision := range decisions {
			if _, exists := expected[decision.AllocationID]; !exists {
				return errors.New("验收包含不属于本退回单的资产")
			}
			actual[decision.AllocationID] += decision.Quantity
			if err := validateGeneralInspectionDecision(tx, decision); err != nil {
				return err
			}
		}
		for allocationID, quantity := range expected {
			if actual[allocationID] != quantity {
				return fmt.Errorf("分配记录%d必须完成全部%d件验收分流", allocationID, quantity)
			}
		}
		if err := service.NewGeneralInventoryService(tx).PostInspection(service.GeneralInspectionPosting{
			PostingKey: workflow.ID + ":inspection", ReturnOrderID: order.ID, OperatorID: operatorID, Items: decisions,
		}); err != nil {
			return err
		}
		return tx.Model(&order).Updates(map[string]interface{}{
			"status": model.GeneralOrderStatusCompleted, "handler_id": operatorID,
		}).Error
	})
}

func parseGeneralInspectionDecisions(formData map[string]interface{}) ([]service.GeneralInspectionItem, error) {
	return parseGeneralInspectionDecisionsForKey(formData, "inspection_items")
}

func parseGeneralInspectionDecisionsForKey(formData map[string]interface{}, key string) ([]service.GeneralInspectionItem, error) {
	if formData == nil {
		return nil, errors.New("必须填写逐项验收结果")
	}
	rows := normalizeGeneralWorkflowAssetList(formData[key])
	if len(rows) == 0 {
		return nil, errors.New("必须填写逐项验收结果")
	}
	decisions := make([]service.GeneralInspectionItem, 0, len(rows))
	for _, row := range rows {
		decision := service.GeneralInspectionItem{
			AllocationID: toInt64Value(row["allocation_id"]), Quantity: int(formDataFloat64(row, "quantity")),
			Disposition: toTrimmedStringValue(row["disposition"]), ConditionReport: toTrimmedStringValue(row["condition_report"]),
			TargetStorageLocation: toTrimmedStringValue(row["target_storage_location"]), Photos: generalInspectionPhotos(row["inspection_photos"]),
		}
		if decision.AllocationID <= 0 || decision.Quantity <= 0 || decision.Disposition == "" {
			return nil, errors.New("验收明细不完整")
		}
		decisions = append(decisions, decision)
	}
	return decisions, nil
}

func generalInspectionPhotos(raw interface{}) []string {
	photos := make([]string, 0)
	switch values := raw.(type) {
	case []interface{}:
		for _, value := range values {
			if photo := toTrimmedStringValue(value); photo != "" {
				photos = append(photos, photo)
			}
		}
	case []string:
		for _, value := range values {
			if photo := strings.TrimSpace(value); photo != "" {
				photos = append(photos, photo)
			}
		}
	}
	return photos
}

func validateGeneralInspectionDecision(tx *gorm.DB, decision service.GeneralInspectionItem) error {
	switch decision.Disposition {
	case model.GeneralDispositionRestock:
		if strings.TrimSpace(decision.TargetStorageLocation) == "" {
			return errors.New("重新入库必须选择存放位置")
		}
		locations, err := model.LoadPersonnelStorageLocations()
		if err != nil {
			return err
		}
		found := false
		for _, location := range locations {
			if location.Name == decision.TargetStorageLocation {
				found = true
				break
			}
		}
		if !found {
			return errors.New("重新入库的存放位置不存在")
		}
	case model.GeneralDispositionRepair:
		var allocation model.GeneralAssetAllocation
		if err := tx.Preload("Item").First(&allocation, decision.AllocationID).Error; err != nil {
			return err
		}
		var category model.AssetCategory
		if err := tx.Where("value = ?", allocation.Item.Category).First(&category).Error; err == nil && !category.Repairable {
			return fmt.Errorf("%s不可转维修", allocation.Item.Name)
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	case model.GeneralDispositionScrap, model.GeneralDispositionMissing, model.GeneralDispositionKeepBound:
	default:
		return errors.New("不支持的验收去向")
	}
	return nil
}
