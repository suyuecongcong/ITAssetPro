package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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

// GeneralAssetHandler 通用资产处理器
// lint ignore for struct naming consistency with other handlers
//
//nolint:revive
type GeneralAssetHandler struct{}

func NewGeneralAssetHandler() *GeneralAssetHandler {
	return &GeneralAssetHandler{}
}

// ListPage 通用资产页面
func (h *GeneralAssetHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if role != "" {
		roles = []string{role}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	canManage := hasGeneralAssetManagePermission(c)

	c.HTML(http.StatusOK, "general_assets.html", gin.H{
		"title":      util.TitleWithSystemName("通用资产"),
		"page_title": "通用资产",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"can_manage": canManage,
	})
}

type GeneralItemRequest struct {
	Category    string               `json:"category"`
	Name        string               `json:"name"`
	Brand       string               `json:"brand"`
	Model       string               `json:"model"`
	Unit        string               `json:"unit"`
	Attributes  model.JSONAttributes `json:"attributes"`
	Description string               `json:"description"`
	Enabled     *bool                `json:"enabled"`
}

type GeneralStockAdjustRequest struct {
	ItemID   util.FlexInt64 `json:"item_id"`
	Delta    int            `json:"delta"`
	Remark   string         `json:"remark"`
	Operator string         `json:"operator"`
}

type GeneralOrderItemRequest struct {
	ItemID   util.FlexInt64 `json:"item_id"`
	Quantity int            `json:"quantity"`
	Remark   string         `json:"remark"`
}

type GeneralOrderRequest struct {
	Remark string                    `json:"remark"`
	Items  []GeneralOrderItemRequest `json:"items"`
}

type GeneralAssignOrderRequest struct {
	TargetUserID util.FlexInt64            `json:"target_user_id"`
	Remark       string                    `json:"remark"`
	Items        []GeneralOrderItemRequest `json:"items"`
}

type GeneralOrderApproveItem struct {
	ItemID           util.FlexInt64 `json:"item_id"`
	ApprovedQuantity int            `json:"approved_quantity"`
	Remark           string         `json:"remark"`
}

func hasGeneralAssetManagePermission(c *gin.Context) bool {
	roles := middleware.GetCurrentRoles(c)
	role := middleware.GetCurrentRole(c)
	checker := func(r string) bool {
		return r == model.RoleAdmin || r == model.RoleITEngineer
	}
	if checker(role) {
		return true
	}
	for _, r := range roles {
		if checker(r) {
			return true
		}
	}
	return false
}

func hasGeneralAssetViewAllPermission(c *gin.Context) bool {
	roles := append(middleware.GetCurrentRoles(c), middleware.GetCurrentRole(c))
	for _, role := range roles {
		if role == model.RoleAdmin {
			return true
		}
	}
	return false
}

func normalizeGeneralAssetScopeDepartmentIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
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

func collectGeneralAssetDepartmentAncestorIDs(departmentID int64) ([]int64, error) {
	if departmentID <= 0 {
		return nil, nil
	}
	var departments []model.Department
	if err := model.DB.Select("id", "parent_id").Find(&departments).Error; err != nil {
		return nil, err
	}
	parentByID := make(map[int64]int64, len(departments))
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		if dept.ParentID != nil {
			parentByID[dept.ID] = *dept.ParentID
			continue
		}
		parentByID[dept.ID] = 0
	}
	ids := make([]int64, 0, 4)
	visited := make(map[int64]struct{}, 4)
	current := departmentID
	for current > 0 {
		if _, ok := visited[current]; ok {
			break
		}
		visited[current] = struct{}{}
		ids = append(ids, current)
		parentID, ok := parentByID[current]
		if !ok || parentID <= 0 {
			break
		}
		current = parentID
	}
	return ids, nil
}

func resolveGeneralAssetMemberScopeDepartmentIDs(departmentID int64) ([]int64, error) {
	if departmentID <= 0 {
		return nil, nil
	}
	ancestorIDs, err := collectGeneralAssetDepartmentAncestorIDs(departmentID)
	if err != nil {
		return nil, err
	}

	scopeIDs := make([]int64, 0, len(ancestorIDs)+1)
	scopeIDs = append(scopeIDs, departmentID)
	scopeIDs = append(scopeIDs, ancestorIDs...)

	var assignments []model.DepartmentITEngineerAssignment
	if len(ancestorIDs) > 0 {
		if err := model.DB.Where("department_id IN ?", ancestorIDs).Find(&assignments).Error; err != nil {
			return nil, err
		}
	}
	itUserIDs := make([]int64, 0, len(assignments))
	for _, assignment := range assignments {
		if assignment.UserID > 0 {
			itUserIDs = append(itUserIDs, assignment.UserID)
		}
	}
	itUserIDs = normalizeGeneralAssetScopeDepartmentIDs(itUserIDs)

	if len(itUserIDs) > 0 {
		var users []model.User
		if err := model.DB.Select("id", "department_id").Where("id IN ? AND status = ?", itUserIDs, model.UserStatusActive).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			if user.DepartmentID != nil && *user.DepartmentID > 0 {
				scopeIDs = append(scopeIDs, *user.DepartmentID)
			}
		}
	}

	return normalizeGeneralAssetScopeDepartmentIDs(scopeIDs), nil
}

func resolveGeneralAssetScope(c *gin.Context) ([]int64, bool, error) {
	if hasGeneralAssetViewAllPermission(c) {
		return nil, false, nil
	}
	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok {
		scopedDeptIDs = normalizeGeneralAssetScopeDepartmentIDs(scopedDeptIDs)
		if len(scopedDeptIDs) == 0 {
			return nil, true, nil
		}
		return scopedDeptIDs, true, nil
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return nil, true, nil
	}
	var user model.User
	if err := model.DB.Select("department_id").First(&user, userID).Error; err != nil {
		return nil, true, err
	}
	if user.DepartmentID == nil || *user.DepartmentID <= 0 {
		return nil, true, nil
	}
	scopeIDs, err := resolveGeneralAssetMemberScopeDepartmentIDs(*user.DepartmentID)
	if err != nil {
		return nil, true, err
	}
	if len(scopeIDs) == 0 {
		return nil, true, nil
	}
	return scopeIDs, true, nil
}

// ListItems 通用资产列表
func (h *GeneralAssetHandler) ListItems(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	enabledStr := strings.TrimSpace(c.Query("enabled"))
	category := strings.TrimSpace(c.Query("category"))
	if page < 1 {
		page = 1
	}
	switch pageSize {
	case 50, 200, 500:
	default:
		pageSize = 50
	}

	query := model.DB.Model(&model.GeneralItem{})
	if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "加载部门范围失败: "+err.Error())
		return
	} else if scoped {
		if len(scopeIDs) == 0 {
			util.SuccessPage(c, []gin.H{}, 0, page, pageSize)
			return
		}
		query = query.Where("department_id IN ?", scopeIDs)
	}
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR brand LIKE ? OR model LIKE ? OR description LIKE ?", like, like, like, like)
	}
	if enabledStr != "" {
		if enabledStr == "true" || enabledStr == "1" {
			query = query.Where("enabled = ?", true)
		} else if enabledStr == "false" || enabledStr == "0" {
			query = query.Where("enabled = ?", false)
		}
	} else if !hasGeneralAssetManagePermission(c) {
		query = query.Where("enabled = ?", true)
	}

	var total int64
	query.Count(&total)

	var items []model.GeneralItem
	query.Order("updated_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items)

	itemIDs := make([]int64, 0, len(items))
	for _, item := range items {
		itemIDs = append(itemIDs, item.ID)
	}
	stockMap := map[int64]model.GeneralStock{}
	if len(itemIDs) > 0 {
		var stocks []model.GeneralStock
		model.DB.Where("item_id IN ?", itemIDs).Find(&stocks)
		for _, s := range stocks {
			stockMap[s.ItemID] = s
		}
	}

	type ItemWithStock struct {
		model.GeneralItem
		StockQuantity int `json:"stock_quantity"`
		SafetyStock   int `json:"safety_stock"`
	}
	response := make([]ItemWithStock, 0, len(items))
	for _, item := range items {
		stock := stockMap[item.ID]
		response = append(response, ItemWithStock{
			GeneralItem:   item,
			StockQuantity: stock.StockQuantity,
			SafetyStock:   stock.SafetyStock,
		})
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// CreateItem 创建通用资产
func (h *GeneralAssetHandler) CreateItem(c *gin.Context) {
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限创建通用资产")
		return
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var user model.User
	if err := model.DB.Select("department_id").First(&user, userID).Error; err != nil {
		util.InternalError(c, "加载部门失败: "+err.Error())
		return
	}
	var req GeneralItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Category) == "" || strings.TrimSpace(req.Name) == "" {
		util.BadRequest(c, "分类和名称不能为空")
		return
	}
	var category model.AssetCategory
	if err := model.DB.Where("asset_type = ? AND value = ?", model.AssetTypeGeneral, strings.TrimSpace(req.Category)).First(&category).Error; err != nil {
		util.BadRequest(c, "通用资产分类不存在")
		return
	}
	if err := category.ValidateItemAttributes(req.Attributes); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	item := model.GeneralItem{
		ID:           util.GenerateID(),
		DepartmentID: user.DepartmentID,
		Category:     strings.TrimSpace(req.Category),
		Name:         strings.TrimSpace(req.Name),
		Brand:        strings.TrimSpace(req.Brand),
		Model:        strings.TrimSpace(req.Model),
		Unit:         strings.TrimSpace(req.Unit),
		Attributes:   req.Attributes,
		Description:  strings.TrimSpace(req.Description),
		Enabled:      enabled,
	}
	if err := model.DB.Create(&item).Error; err != nil {
		util.InternalError(c, "创建失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "创建成功", item)
}

// UpdateItem 更新通用资产
func (h *GeneralAssetHandler) UpdateItem(c *gin.Context) {
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限更新通用资产")
		return
	}
	id := c.Param("id")
	var item model.GeneralItem
	if err := model.DB.First(&item, id).Error; err != nil {
		util.NotFound(c, "通用资产不存在")
		return
	}
	if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "校验部门范围失败: "+err.Error())
		return
	} else if scoped {
		allowed := false
		for _, did := range scopeIDs {
			if item.DepartmentID != nil && did == *item.DepartmentID {
				allowed = true
				break
			}
		}
		if !allowed {
			util.Forbidden(c, "无权限更新该部门的通用资产")
			return
		}
	}
	var req GeneralItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	categoryValue := item.Category
	if strings.TrimSpace(req.Category) != "" {
		categoryValue = strings.TrimSpace(req.Category)
	}
	var category model.AssetCategory
	if err := model.DB.Where("asset_type = ? AND value = ?", model.AssetTypeGeneral, categoryValue).First(&category).Error; err != nil {
		util.BadRequest(c, "通用资产分类不存在")
		return
	}
	attributes := item.Attributes
	if req.Attributes != nil {
		attributes = req.Attributes
	}
	if err := category.ValidateItemAttributes(attributes); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	item.Category = categoryValue
	item.Attributes = attributes
	if strings.TrimSpace(req.Name) != "" {
		item.Name = strings.TrimSpace(req.Name)
	}
	if req.Brand != "" {
		item.Brand = strings.TrimSpace(req.Brand)
	}
	if req.Model != "" {
		item.Model = strings.TrimSpace(req.Model)
	}
	if req.Unit != "" {
		item.Unit = strings.TrimSpace(req.Unit)
	}
	if req.Description != "" {
		item.Description = strings.TrimSpace(req.Description)
	}
	if req.Enabled != nil {
		item.Enabled = *req.Enabled
	}
	if err := model.DB.Save(&item).Error; err != nil {
		util.InternalError(c, "更新失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "更新成功", item)
}

// AdjustStock 手动调整通用资产库存
func (h *GeneralAssetHandler) AdjustStock(c *gin.Context) {
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限调整库存")
		return
	}
	var req GeneralStockAdjustRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	itemID := req.ItemID.Int64()
	if itemID <= 0 || req.Delta == 0 {
		util.BadRequest(c, "请提供有效的资产和调整数量")
		return
	}
	remark := strings.TrimSpace(req.Remark)
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var item model.GeneralItem
	if err := model.DB.First(&item, itemID).Error; err != nil {
		util.NotFound(c, "通用资产不存在")
		return
	}
	if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "校验部门范围失败: "+err.Error())
		return
	} else if scoped {
		allowed := false
		for _, did := range scopeIDs {
			if item.DepartmentID != nil && did == *item.DepartmentID {
				allowed = true
				break
			}
		}
		if !allowed {
			util.Forbidden(c, "无权限调整该部门通用资产库存")
			return
		}
	}

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var stock model.GeneralStock
		err := tx.Where("item_id = ?", itemID).First(&stock).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				stock = model.GeneralStock{ID: util.GenerateID(), ItemID: itemID, StockQuantity: 0}
				if operationErr := tx.Create(&stock).Error; operationErr != nil {
					return operationErr
				}
			} else {
				return err
			}
		}
		newQty := stock.StockQuantity + req.Delta
		if newQty < 0 {
			return fmt.Errorf("库存不足")
		}
		if err := tx.Model(&stock).Update("stock_quantity", newQty).Error; err != nil {
			return err
		}
		flow := model.GeneralFlow{
			ID:         util.GenerateID(),
			ItemID:     itemID,
			FlowType:   model.GeneralFlowTypeAdjust,
			Quantity:   req.Delta,
			OperatorID: operatorID,
			Remark:     remark,
		}
		if err := tx.Create(&flow).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		util.InternalError(c, "库存调整失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "库存已调整", nil)
}

// CreateApplyOrder 提交通用资产领用申请
func (h *GeneralAssetHandler) CreateApplyOrder(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var user model.User
	if err := model.DB.Select("id", "department_id").First(&user, userID).Error; err != nil {
		util.InternalError(c, "加载用户信息失败: "+err.Error())
		return
	}
	var req GeneralOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if len(req.Items) == 0 {
		util.BadRequest(c, "请至少选择一项资产")
		return
	}

	itemIDs := make([]int64, 0, len(req.Items))
	itemQty := make(map[int64]int)
	for _, item := range req.Items {
		id := item.ItemID.Int64()
		if id <= 0 || item.Quantity <= 0 {
			util.BadRequest(c, "资产明细无效")
			return
		}
		itemIDs = append(itemIDs, id)
		itemQty[id] += item.Quantity
	}

	var items []model.GeneralItem
	if err := model.DB.Where("id IN ?", itemIDs).Find(&items).Error; err != nil {
		util.InternalError(c, "加载资产失败: "+err.Error())
		return
	}
	if len(items) != len(itemQty) {
		util.BadRequest(c, "包含不存在的资产")
		return
	}
	scopeIDs, scoped, err := resolveGeneralAssetScope(c)
	if err != nil {
		util.InternalError(c, "校验部门范围失败: "+err.Error())
		return
	}
	for _, it := range items {
		if !it.Enabled {
			util.BadRequest(c, fmt.Sprintf("%s 已停用", it.Name))
			return
		}
		if scoped {
			allowed := false
			for _, did := range scopeIDs {
				if it.DepartmentID != nil && did == *it.DepartmentID {
					allowed = true
					break
				}
			}
			if !allowed {
				util.Forbidden(c, "仅允许申请本部门范围内通用资产")
				return
			}
		}
	}

	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	orderNo := workflowID
	remark := strings.TrimSpace(req.Remark)
	if operationErr := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeGeneralApply); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}

	order := model.GeneralOrder{
		ID:          util.GenerateID(),
		OrderNo:     orderNo,
		OrderType:   model.GeneralOrderTypeApply,
		Status:      model.GeneralOrderStatusPending,
		ApplicantID: userID,
		WorkflowID:  workflowID,
		Remark:      remark,
	}

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if operationErr := tx.Create(&order).Error; operationErr != nil {
			return operationErr
		}
		for _, reqItem := range req.Items {
			id := reqItem.ItemID.Int64()
			item := model.GeneralOrderItem{
				ID:               util.GenerateID(),
				OrderID:          order.ID,
				ItemID:           id,
				Quantity:         reqItem.Quantity,
				ApprovedQuantity: reqItem.Quantity,
				Remark:           strings.TrimSpace(reqItem.Remark),
			}
			if operationErr := tx.Create(&item).Error; operationErr != nil {
				return operationErr
			}
		}
		deptID := int64(0)
		if user.DepartmentID != nil {
			deptID = *user.DepartmentID
		}
		workflow := model.WorkflowInstance{
			ID:           workflowID,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeGeneralApply,
			BusinessID:   order.ID,
			CurrentStep:  1,
			TotalSteps:   2,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  userID,
			FormData: model.FormData{
				"order_id":      order.ID,
				"order_no":      orderNo,
				"order_type":    model.GeneralOrderTypeApply,
				"remark":        remark,
				"department_id": deptID,
			},
		}
		if operationErr := model.ApplyWorkflowTemplateToNewInstance(&workflow); operationErr != nil {
			return operationErr
		}
		if operationErr := tx.Create(&workflow).Error; operationErr != nil {
			return operationErr
		}
		now := time.Now()
		step := model.WorkflowStep{
			ID:         util.GenerateID(),
			InstanceID: workflow.ID,
			StepNo:     1,
			Role:       model.RoleEmployee,
			HandlerID:  &userID,
			Action:     model.StepActionApprove,
			Comment:    "提交领用申请",
			HandledAt:  &now,
		}
		if operationErr := tx.Create(&step).Error; operationErr != nil {
			return operationErr
		}
		model.SetWorkflowCurrentStep(&workflow, 2)
		return tx.Save(&workflow).Error
	})
	if err != nil {
		util.InternalError(c, "创建申请失败: "+err.Error())
		return
	}

	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflowID)
		}
	})

	util.SuccessWithMessage(c, "领用申请已提交", order)
}

// CreateAssignOrder 提交通用资产分配申请（管理员/IT）
func (h *GeneralAssetHandler) CreateAssignOrder(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限分配通用资产")
		return
	}
	var req GeneralAssignOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if len(req.Items) == 0 {
		util.BadRequest(c, "请至少选择一项资产")
		return
	}
	targetUserID := req.TargetUserID.Int64()
	if targetUserID <= 0 {
		util.BadRequest(c, "请选择领用人")
		return
	}
	var targetUser model.User
	if err := model.DB.Select("id", "department_id").First(&targetUser, targetUserID).Error; err != nil {
		util.BadRequest(c, "领用人不存在")
		return
	}

	itemIDs := make([]int64, 0, len(req.Items))
	itemQty := make(map[int64]int)
	for _, item := range req.Items {
		id := item.ItemID.Int64()
		if id <= 0 || item.Quantity <= 0 {
			util.BadRequest(c, "资产明细无效")
			return
		}
		itemIDs = append(itemIDs, id)
		itemQty[id] += item.Quantity
	}

	var items []model.GeneralItem
	if err := model.DB.Where("id IN ?", itemIDs).Find(&items).Error; err != nil {
		util.InternalError(c, "加载资产失败: "+err.Error())
		return
	}
	if len(items) != len(itemQty) {
		util.BadRequest(c, "包含不存在的资产")
		return
	}
	if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "校验部门范围失败: "+err.Error())
		return
	} else if scoped {
		for _, it := range items {
			if !it.Enabled {
				util.BadRequest(c, fmt.Sprintf("%s 已停用", it.Name))
				return
			}
			allowed := false
			for _, did := range scopeIDs {
				if it.DepartmentID != nil && did == *it.DepartmentID {
					allowed = true
					break
				}
			}
			if !allowed {
				util.Forbidden(c, "仅允许分配本部门范围内通用资产")
				return
			}
		}
	}

	var stocks []model.GeneralStock
	if err := model.DB.Where("item_id IN ?", itemIDs).Find(&stocks).Error; err != nil {
		util.InternalError(c, "加载库存失败: "+err.Error())
		return
	}
	stockMap := map[int64]model.GeneralStock{}
	for _, stock := range stocks {
		stockMap[stock.ItemID] = stock
	}
	for _, it := range items {
		stock, ok := stockMap[it.ID]
		if !ok {
			util.BadRequest(c, fmt.Sprintf("%s 库存不存在", it.Name))
			return
		}
		if stock.StockQuantity < itemQty[it.ID] {
			util.BadRequest(c, fmt.Sprintf("%s 库存不足", it.Name))
			return
		}
	}

	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	orderNo := workflowID
	remark := strings.TrimSpace(req.Remark)
	if operationErr := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeGeneralAssign); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}

	order := model.GeneralOrder{
		ID:          util.GenerateID(),
		OrderNo:     orderNo,
		OrderType:   model.GeneralOrderTypeAssign,
		Status:      model.GeneralOrderStatusPending,
		ApplicantID: targetUserID,
		WorkflowID:  workflowID,
		Remark:      remark,
	}

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if operationErr := tx.Create(&order).Error; operationErr != nil {
			return operationErr
		}
		for _, reqItem := range req.Items {
			item := model.GeneralOrderItem{
				ID:               util.GenerateID(),
				OrderID:          order.ID,
				ItemID:           reqItem.ItemID.Int64(),
				Quantity:         reqItem.Quantity,
				ApprovedQuantity: reqItem.Quantity,
				Remark:           strings.TrimSpace(reqItem.Remark),
			}
			if operationErr := tx.Create(&item).Error; operationErr != nil {
				return operationErr
			}
		}
		deptID := int64(0)
		if targetUser.DepartmentID != nil {
			deptID = *targetUser.DepartmentID
		}
		workflow := model.WorkflowInstance{
			ID:           workflowID,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeGeneralAssign,
			BusinessID:   order.ID,
			CurrentStep:  1,
			TotalSteps:   2,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  operatorID,
			FormData: model.FormData{
				"order_id":       order.ID,
				"order_no":       orderNo,
				"order_type":     model.GeneralOrderTypeAssign,
				"remark":         remark,
				"department_id":  deptID,
				"target_user_id": targetUserID,
			},
		}
		if operationErr := model.ApplyWorkflowTemplateToNewInstance(&workflow); operationErr != nil {
			return operationErr
		}
		if operationErr := tx.Create(&workflow).Error; operationErr != nil {
			return operationErr
		}
		now := time.Now()
		step := model.WorkflowStep{
			ID:         util.GenerateID(),
			InstanceID: workflow.ID,
			StepNo:     1,
			Role:       model.RoleITEngineer,
			HandlerID:  &operatorID,
			Action:     model.StepActionApprove,
			Comment:    "IT分配",
			HandledAt:  &now,
		}
		if operationErr := tx.Create(&step).Error; operationErr != nil {
			return operationErr
		}
		model.SetWorkflowCurrentStep(&workflow, 2)
		return tx.Save(&workflow).Error
	})
	if err != nil {
		util.InternalError(c, "创建分配申请失败: "+err.Error())
		return
	}

	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflowID)
		}
	})

	util.SuccessWithMessage(c, "分配申请已提交", order)
}

// CreateReturnOrder 提交通用资产退回申请
func (h *GeneralAssetHandler) CreateReturnOrder(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var user model.User
	if err := model.DB.Select("id", "department_id").First(&user, userID).Error; err != nil {
		util.InternalError(c, "加载用户信息失败: "+err.Error())
		return
	}
	var req GeneralOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if len(req.Items) == 0 {
		util.BadRequest(c, "请至少选择一项资产")
		return
	}

	requestQty := make(map[int64]int)
	for _, item := range req.Items {
		id := item.ItemID.Int64()
		if id <= 0 || item.Quantity <= 0 {
			util.BadRequest(c, "资产明细无效")
			return
		}
		requestQty[id] += item.Quantity
	}

	if err := validateGeneralReturnQuantities(userID, requestQty); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	orderNo := workflowID
	remark := strings.TrimSpace(req.Remark)
	if operationErr := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeGeneralReturn); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}

	order := model.GeneralOrder{
		ID:          util.GenerateID(),
		OrderNo:     orderNo,
		OrderType:   model.GeneralOrderTypeReturn,
		Status:      model.GeneralOrderStatusPending,
		ApplicantID: userID,
		WorkflowID:  workflowID,
		Remark:      remark,
	}

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if operationErr := tx.Create(&order).Error; operationErr != nil {
			return operationErr
		}
		for _, reqItem := range req.Items {
			item := model.GeneralOrderItem{
				ID:               util.GenerateID(),
				OrderID:          order.ID,
				ItemID:           reqItem.ItemID.Int64(),
				Quantity:         reqItem.Quantity,
				ApprovedQuantity: reqItem.Quantity,
				Remark:           strings.TrimSpace(reqItem.Remark),
			}
			if operationErr := tx.Create(&item).Error; operationErr != nil {
				return operationErr
			}
		}
		deptID := int64(0)
		if user.DepartmentID != nil {
			deptID = *user.DepartmentID
		}
		workflow := model.WorkflowInstance{
			ID:           workflowID,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeGeneralReturn,
			BusinessID:   order.ID,
			CurrentStep:  1,
			TotalSteps:   2,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  userID,
			FormData: model.FormData{
				"order_id":      order.ID,
				"order_no":      orderNo,
				"order_type":    model.GeneralOrderTypeReturn,
				"remark":        remark,
				"department_id": deptID,
			},
		}
		if operationErr := model.ApplyWorkflowTemplateToNewInstance(&workflow); operationErr != nil {
			return operationErr
		}
		if operationErr := tx.Create(&workflow).Error; operationErr != nil {
			return operationErr
		}
		now := time.Now()
		step := model.WorkflowStep{
			ID:         util.GenerateID(),
			InstanceID: workflow.ID,
			StepNo:     1,
			Role:       model.RoleEmployee,
			HandlerID:  &userID,
			Action:     model.StepActionApprove,
			Comment:    "提交退回申请",
			HandledAt:  &now,
		}
		if operationErr := tx.Create(&step).Error; operationErr != nil {
			return operationErr
		}
		model.SetWorkflowCurrentStep(&workflow, 2)
		return tx.Save(&workflow).Error
	})
	if err != nil {
		util.InternalError(c, "创建退回申请失败: "+err.Error())
		return
	}

	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflowID)
		}
	})

	util.SuccessWithMessage(c, "退回申请已提交", order)
}

// ListOrders 通用资产申请单列表
func (h *GeneralAssetHandler) ListOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	orderType := strings.TrimSpace(c.Query("order_type"))
	status := strings.TrimSpace(c.Query("status"))
	deptKeyword := strings.TrimSpace(c.Query("department"))
	userKeyword := strings.TrimSpace(c.Query("user"))
	itemKeyword := strings.TrimSpace(c.Query("item"))
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	if page < 1 {
		page = 1
	}
	switch pageSize {
	case 50, 200, 500:
	default:
		pageSize = 50
	}

	query := model.DB.Model(&model.GeneralOrder{})
	if orderType != "" {
		query = query.Where("order_type = ?", orderType)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if deptKeyword != "" || userKeyword != "" {
		query = query.Joins("LEFT JOIN users ON users.id = general_orders.applicant_id")
	}
	if deptKeyword != "" {
		like := "%" + deptKeyword + "%"
		query = query.Joins("LEFT JOIN departments ON departments.id = users.department_id")
		query = query.Where("departments.name LIKE ?", like)
	}
	if userKeyword != "" {
		like := "%" + userKeyword + "%"
		query = query.Where("users.real_name LIKE ? OR users.username LIKE ?", like, like)
	}
	if itemKeyword != "" {
		like := "%" + itemKeyword + "%"
		query = query.Joins("LEFT JOIN general_order_items ON general_order_items.order_id = general_orders.id")
		query = query.Joins("LEFT JOIN general_items ON general_items.id = general_order_items.item_id")
		query = query.Where("general_items.name LIKE ?", like)
	}
	if startDate != "" {
		query = query.Where("general_orders.created_at >= ?", startDate+" 00:00:00")
	}
	if endDate != "" {
		query = query.Where("general_orders.created_at <= ?", endDate+" 23:59:59")
	}

	if !hasGeneralAssetManagePermission(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无权限查看")
			return
		}
		query = query.Where("applicant_id = ?", userID)
	} else if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "加载部门范围失败: "+err.Error())
		return
	} else if scoped {
		if len(scopeIDs) == 0 {
			util.SuccessPage(c, []model.GeneralOrder{}, 0, page, pageSize)
			return
		}
		sub := model.DB.Model(&model.User{}).Select("id").Where("department_id IN ?", scopeIDs)
		query = query.Where("applicant_id IN (?)", sub)
	}

	var total int64
	query.Count(&total)
	var orders []model.GeneralOrder
	query.Preload("Applicant").Preload("Applicant.Department").Preload("Items").Preload("Items.Item").Order("created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&orders)

	util.SuccessPage(c, orders, total, page, pageSize)
}

// GetOrder 通用资产申请单详情
func (h *GeneralAssetHandler) GetOrder(c *gin.Context) {
	id := c.Param("id")
	var order model.GeneralOrder
	if err := model.DB.Preload("Applicant").Preload("Items").Preload("Items.Item").First(&order, id).Error; err != nil {
		util.NotFound(c, "申请单不存在")
		return
	}
	if !hasGeneralAssetManagePermission(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 || order.ApplicantID != userID {
			util.Forbidden(c, "无权限查看")
			return
		}
	} else if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "加载部门范围失败: "+err.Error())
		return
	} else if scoped {
		var applicant model.User
		if err := model.DB.Select("department_id").First(&applicant, order.ApplicantID).Error; err != nil {
			util.InternalError(c, "加载申请人部门失败: "+err.Error())
			return
		}
		allowed := false
		for _, did := range scopeIDs {
			if applicant.DepartmentID != nil && did == *applicant.DepartmentID {
				allowed = true
				break
			}
		}
		if !allowed {
			util.Forbidden(c, "无权限查看该部门申请")
			return
		}
	}
	util.Success(c, order)
}

// GetMyHoldings 获取当前用户通用资产占用
func (h *GeneralAssetHandler) GetMyHoldings(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	items, err := listGeneralHoldingsForUser(userID)
	if err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, items)
}

// GetUserHoldings 获取指定用户通用资产占用（管理员）
func (h *GeneralAssetHandler) GetUserHoldings(c *gin.Context) {
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限查看")
		return
	}
	userIDStr := c.Param("id")
	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil || userID <= 0 {
		util.BadRequest(c, "无效用户")
		return
	}
	items, err := listGeneralHoldingsForUser(userID)
	if err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, items)
}

func listGeneralHoldingsForUser(userID int64) ([]gin.H, error) {
	if userID <= 0 {
		return nil, nil
	}
	rows, err := summarizeGeneralHoldings(userID)
	if err != nil {
		return nil, err
	}
	itemIDs := make([]int64, 0, len(rows))
	qtyMap := map[int64]int{}
	for _, row := range rows {
		if row.Quantity <= 0 {
			continue
		}
		itemIDs = append(itemIDs, row.ItemID)
		qtyMap[row.ItemID] = row.Quantity
	}
	if len(itemIDs) == 0 {
		return []gin.H{}, nil
	}
	var items []model.GeneralItem
	if err := model.DB.Where("id IN ?", itemIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	resp := make([]gin.H, 0, len(items))
	for _, item := range items {
		qty := qtyMap[item.ID]
		if qty <= 0 {
			continue
		}
		resp = append(resp, gin.H{
			"item_id":  item.ID,
			"category": item.Category,
			"name":     item.Name,
			"brand":    item.Brand,
			"model":    item.Model,
			"unit":     item.Unit,
			"quantity": qty,
			"item":     item,
		})
	}
	return resp, nil
}

type generalHoldingRow struct {
	ItemID   int64
	Quantity int
}

func summarizeGeneralHoldings(userID int64) ([]generalHoldingRow, error) {
	rows := make([]generalHoldingRow, 0)
	if userID <= 0 {
		return rows, nil
	}
	err := model.DB.Model(&model.GeneralFlow{}).
		Select("item_id, SUM(CASE WHEN flow_type = ? THEN quantity WHEN flow_type = ? THEN -quantity ELSE 0 END) AS quantity",
			model.GeneralFlowTypeIssue, model.GeneralFlowTypeReturn).
		Where("user_id = ?", userID).
		Group("item_id").
		Scan(&rows).Error
	return rows, err
}

type GeneralScrapRequest struct {
	ItemID   util.FlexInt64   `json:"item_id" binding:"required"`
	Quantity int              `json:"quantity"`
	BatchIDs []util.FlexInt64 `json:"batch_ids"`
	UnitIDs  []util.FlexInt64 `json:"unit_ids"`
	Reason   string           `json:"reason"`
}

// CreateScrapWorkflow 发起通用资产报废流程
func (h *GeneralAssetHandler) CreateScrapWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	if !hasGeneralAssetManagePermission(c) {
		util.Forbidden(c, "无权限发起通用资产报废")
		return
	}
	var req GeneralScrapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	itemID := req.ItemID.Int64()
	if itemID <= 0 || req.Quantity <= 0 {
		util.BadRequest(c, "请选择物品并填写有效报废数量")
		return
	}
	var item model.GeneralItem
	if err := model.DB.First(&item, itemID).Error; err != nil {
		util.NotFound(c, "通用资产不存在")
		return
	}
	if scopeIDs, scoped, err := resolveGeneralAssetScope(c); err != nil {
		util.InternalError(c, "校验资产范围失败: "+err.Error())
		return
	} else if scoped && !generalDepartmentInScope(item.DepartmentID, scopeIDs) {
		util.Forbidden(c, "无权限报废该通用资产")
		return
	}
	profile := model.AssetCategory{Value: item.Category, TrackingMode: model.GeneralTrackingBulk}
	if err := model.DB.Where("value = ?", item.Category).First(&profile).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		util.InternalError(c, "加载分类失败: "+err.Error())
		return
	}
	if err := validateGeneralOutboundSelection(item, profile, GeneralLifecycleOutboundItemRequest{
		ItemID: req.ItemID, Quantity: req.Quantity, BatchIDs: req.BatchIDs, UnitIDs: req.UnitIDs,
	}); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeGeneralScrap); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	quantity := req.Quantity
	reason := strings.TrimSpace(req.Reason)
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		workflow := model.WorkflowInstance{
			ID:           workflowID,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeGeneralScrap,
			BusinessID:   item.ID,
			CurrentStep:  1,
			TotalSteps:   2,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  operatorID,
			FormData: model.FormData{
				"item_id":   item.ID,
				"item_name": item.Name,
				"quantity":  quantity,
				"batch_ids": flexIDsToInt64(req.BatchIDs),
				"unit_ids":  flexIDsToInt64(req.UnitIDs),
				"reason":    reason,
			},
		}
		if operationErr := model.ApplyWorkflowTemplateToNewInstance(&workflow); operationErr != nil {
			return operationErr
		}
		if operationErr := tx.Create(&workflow).Error; operationErr != nil {
			return operationErr
		}
		now := time.Now()
		step := model.WorkflowStep{
			ID:         util.GenerateID(),
			InstanceID: workflow.ID,
			StepNo:     1,
			Role:       model.RoleITEngineer,
			HandlerID:  &operatorID,
			Action:     model.StepActionApprove,
			Comment:    "发起通用资产报废",
			HandledAt:  &now,
		}
		if operationErr := tx.Create(&step).Error; operationErr != nil {
			return operationErr
		}
		model.SetWorkflowCurrentStep(&workflow, 2)
		return tx.Save(&workflow).Error
	})
	if err != nil {
		util.InternalError(c, "创建报废流程失败: "+err.Error())
		return
	}
	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowAssigned(context.Background(), workflowID)
		}
	})
	util.SuccessWithMessage(c, "报废流程已提交", gin.H{"workflow_id": workflowID})
}

// Scrap 报废通用资产
func (h *GeneralAssetHandler) Scrap(c *gin.Context) {
	// 保留旧路由兼容历史客户端，但所有报废都必须进入审批流程。
	h.CreateScrapWorkflow(c)
}

func validateGeneralReturnQuantities(userID int64, requestQty map[int64]int) error {
	if len(requestQty) == 0 {
		return fmt.Errorf("退回明细为空")
	}
	rows, err := summarizeGeneralHoldings(userID)
	if err != nil {
		return err
	}
	available := map[int64]int{}
	for _, row := range rows {
		available[row.ItemID] = row.Quantity
	}
	for itemID, qty := range requestQty {
		if available[itemID] < qty {
			return fmt.Errorf("资产 %d 可退数量不足", itemID)
		}
	}
	return nil
}
