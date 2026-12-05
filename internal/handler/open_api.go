package handler

import (
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// OpenAPIHandler 开放 API 处理器
type OpenAPIHandler struct{}

// NewOpenAPIHandler 创建 OpenAPI Handler
func NewOpenAPIHandler() *OpenAPIHandler {
	return &OpenAPIHandler{}
}

func apiAssetCategoryAccess(c *gin.Context) (model.StringList, bool) {
	categories := middleware.GetAPIKeyAssetCategories(c)
	if len(categories) == 0 {
		util.Forbidden(c, "该 API Key 未配置可访问的资产类别")
		return nil, false
	}
	return categories, true
}

func apiAssetCategoryAllowed(categories model.StringList, category string) bool {
	key := model.APIKey{AssetCategories: categories}
	return key.IsAssetCategoryAllowed(category)
}

func applyAPIAssetCategoryFilter(query *gorm.DB, categories model.StringList) *gorm.DB {
	for _, category := range categories {
		if category == "*" {
			return query
		}
	}
	return query.Where("category IN ?", []string(categories))
}

// ---- GET 查询接口 ----

// ListAssets 资产列表
func (h *OpenAPIHandler) ListAssets(c *gin.Context) {
	categories, ok := apiAssetCategoryAccess(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := applyAPIAssetCategoryFilter(model.DB.Model(&model.ITAsset{}), categories)
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if category := strings.TrimSpace(c.Query("category")); category != "" {
		if !apiAssetCategoryAllowed(categories, category) {
			util.Forbidden(c, "该 API Key 无权访问此资产类别")
			return
		}
		query = query.Where("category = ?", category)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR asset_no LIKE ? OR sn LIKE ? OR brand LIKE ? OR model LIKE ?", like, like, like, like, like)
	}
	if location := strings.TrimSpace(c.Query("location")); location != "" {
		query = query.Where("location LIKE ?", "%"+location+"%")
	}
	if ownership := strings.TrimSpace(c.Query("ownership")); ownership != "" {
		query = query.Where("ownership = ?", ownership)
	}

	var total int64
	query.Count(&total)

	var assets []model.ITAsset
	if err := query.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&assets).Error; err != nil {
		util.Error(c, 500, "查询资产失败: "+err.Error())
		return
	}
	util.SuccessPage(c, assets, total, page, pageSize)
}

// GetAsset 资产详情
func (h *OpenAPIHandler) GetAsset(c *gin.Context) {
	categories, ok := apiAssetCategoryAccess(c)
	if !ok {
		return
	}
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的资产 ID")
		return
	}

	var asset model.ITAsset
	if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		First(&asset, id).Error; err != nil {
		util.Error(c, 404, "资产不存在")
		return
	}
	if !apiAssetCategoryAllowed(categories, asset.Category) {
		util.Forbidden(c, "该 API Key 无权访问此资产类别")
		return
	}
	util.Success(c, asset)
}

// GetAssetBySN returns one IT asset by serial number.
func (h *OpenAPIHandler) GetAssetBySN(c *gin.Context) {
	asset, _, ok := loadAPIAccessibleAssetBySN(c)
	if !ok {
		return
	}
	util.Success(c, asset)
}

// CountAssets 资产计数
func (h *OpenAPIHandler) CountAssets(c *gin.Context) {
	categories, ok := apiAssetCategoryAccess(c)
	if !ok {
		return
	}
	query := applyAPIAssetCategoryFilter(model.DB.Model(&model.ITAsset{}), categories)
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if category := strings.TrimSpace(c.Query("category")); category != "" {
		if !apiAssetCategoryAllowed(categories, category) {
			util.Forbidden(c, "该 API Key 无权访问此资产类别")
			return
		}
		query = query.Where("category = ?", category)
	}

	var total int64
	query.Count(&total)
	util.Success(c, map[string]interface{}{"total": total})
}

type openAPIAssignee struct {
	ID       string `json:"id"`
	RealName string `json:"real_name"`
}

type openAPIAssigneeHistoryItem struct {
	FlowType     string           `json:"flow_type"`
	FlowTypeName string           `json:"flow_type_name"`
	FromUser     *openAPIAssignee `json:"from_user"`
	ToUser       *openAPIAssignee `json:"to_user"`
	CreatedAt    time.Time        `json:"created_at"`
}

// ListAssetAssigneeHistory returns only assignee-related changes for an asset.
func (h *OpenAPIHandler) ListAssetAssigneeHistory(c *gin.Context) {
	asset, _, ok := loadAPIAccessibleAssetBySN(c)
	if !ok {
		return
	}
	var flows []model.ITAssetFlow
	if err := model.DB.Preload("FromUser").Preload("ToUser").
		Where("asset_id = ? AND (from_user_id IS NOT NULL OR to_user_id IS NOT NULL)", asset.ID).
		Order("created_at DESC, id DESC").Find(&flows).Error; err != nil {
		util.InternalError(c, "查询领用人历史失败")
		return
	}
	items := make([]openAPIAssigneeHistoryItem, 0, len(flows))
	for i := range flows {
		flow := &flows[i]
		item := openAPIAssigneeHistoryItem{
			FlowType: flow.FlowType, FlowTypeName: flow.GetFlowTypeName(), CreatedAt: flow.CreatedAt,
		}
		if flow.FromUser != nil {
			item.FromUser = &openAPIAssignee{ID: strconv.FormatInt(flow.FromUser.ID, 10), RealName: flow.FromUser.RealName}
		}
		if flow.ToUser != nil {
			item.ToUser = &openAPIAssignee{ID: strconv.FormatInt(flow.ToUser.ID, 10), RealName: flow.ToUser.RealName}
		}
		items = append(items, item)
	}
	util.Success(c, map[string]interface{}{
		"asset_no": asset.AssetNo,
		"sn":       asset.SN,
		"category": asset.Category,
		"items":    items,
	})
}

// UpdateAssetSpecificationsBySN updates only the four supported hardware fields.
func (h *OpenAPIHandler) UpdateAssetSpecificationsBySN(c *gin.Context) {
	asset, _, ok := loadAPIAccessibleAssetBySN(c)
	if !ok {
		return
	}
	var input struct {
		CPU     *string `json:"cpu"`
		Memory  *string `json:"memory"`
		Storage *string `json:"storage"`
		GPU     *string `json:"gpu"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.BadRequest(c, "请求参数无效")
		return
	}
	if input.CPU == nil && input.Memory == nil && input.Storage == nil && input.GPU == nil {
		util.BadRequest(c, "至少提供 cpu、memory、storage、gpu 中的一个字段")
		return
	}
	for name, value := range map[string]*string{
		"cpu": input.CPU, "memory": input.Memory, "storage": input.Storage, "gpu": input.GPU,
	} {
		if value != nil && len(strings.TrimSpace(*value)) > 500 {
			util.BadRequest(c, name+" 长度不能超过 500 个字符")
			return
		}
	}
	specifications := asset.Specifications
	if input.CPU != nil {
		specifications.CPU = strings.TrimSpace(*input.CPU)
	}
	if input.Memory != nil {
		specifications.Memory = strings.TrimSpace(*input.Memory)
	}
	if input.Storage != nil {
		specifications.Storage = strings.TrimSpace(*input.Storage)
	}
	if input.GPU != nil {
		specifications.GPU = strings.TrimSpace(*input.GPU)
	}
	if err := model.DB.Model(&asset).Updates(map[string]interface{}{
		"specifications": specifications,
		"updated_at":     time.Now(),
	}).Error; err != nil {
		util.InternalError(c, "回写硬件规格失败")
		return
	}
	asset.Specifications = specifications
	util.SuccessWithMessage(c, "硬件规格已更新", map[string]interface{}{
		"asset_no":       asset.AssetNo,
		"sn":             asset.SN,
		"category":       asset.Category,
		"specifications": specifications,
	})
}

func loadAPIAccessibleAssetBySN(c *gin.Context) (*model.ITAsset, model.StringList, bool) {
	categories, ok := apiAssetCategoryAccess(c)
	if !ok {
		return nil, nil, false
	}
	sn := strings.TrimSpace(c.Param("sn"))
	if sn == "" {
		util.BadRequest(c, "SN 不能为空")
		return nil, nil, false
	}
	var asset model.ITAsset
	if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").Where("sn = ?", sn).First(&asset).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return nil, nil, false
	}
	if !apiAssetCategoryAllowed(categories, asset.Category) {
		util.Forbidden(c, "该 API Key 无权访问此资产类别")
		return nil, nil, false
	}
	return &asset, categories, true
}

// ListFlows 资产流程列表
func (h *OpenAPIHandler) ListFlows(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.AssetFlow{})
	if assetID := c.Query("asset_id"); assetID != "" {
		if aid, err := strconv.ParseInt(assetID, 10, 64); err == nil && aid > 0 {
			query = query.Where("asset_id = ?", aid)
		}
	}

	var total int64
	query.Count(&total)

	var flows []model.AssetFlow
	if err := query.Preload("Asset").Preload("FromUser").Preload("ToUser").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&flows).Error; err != nil {
		util.Error(c, 500, "查询流程失败")
		return
	}
	util.SuccessPage(c, flows, total, page, pageSize)
}

// FlowStats 流程统计
func (h *OpenAPIHandler) FlowStats(c *gin.Context) {
	type row struct {
		FlowType string
		Cnt      int64
	}
	var rows []row
	model.DB.Model(&model.AssetFlow{}).Select("flow_type, count(*) as cnt").Group("flow_type").Find(&rows)

	var total int64
	model.DB.Model(&model.AssetFlow{}).Count(&total)

	byType := map[string]interface{}{}
	for _, r := range rows {
		label := (&model.AssetFlow{FlowType: r.FlowType}).GetFlowTypeName()
		if label == "" {
			label = r.FlowType
		}
		byType[label] = r.Cnt
	}
	util.Success(c, map[string]interface{}{"total": total, "by_type": byType})
}

// ListRepairs 维修列表
func (h *OpenAPIHandler) ListRepairs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := model.DB.Model(&model.RepairRequest{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}

	var total int64
	query.Count(&total)

	var repairs []model.RepairRequest
	if err := query.Preload("Applicant").Preload("Asset").
		Order("created_at DESC").Limit(limit).Find(&repairs).Error; err != nil {
		util.Error(c, 500, "查询维修工单失败")
		return
	}
	util.Success(c, map[string]interface{}{"total": total, "items": repairs})
}

// RepairStats 维修统计
func (h *OpenAPIHandler) RepairStats(c *gin.Context) {
	var total, pending, processing, completed, rejected int64
	model.DB.Model(&model.RepairRequest{}).Count(&total)
	model.DB.Model(&model.RepairRequest{}).Where("status = ?", "pending").Count(&pending)
	model.DB.Model(&model.RepairRequest{}).Where("status = ?", "processing").Count(&processing)
	model.DB.Model(&model.RepairRequest{}).Where("status = ?", "completed").Count(&completed)
	model.DB.Model(&model.RepairRequest{}).Where("status = ?", "rejected").Count(&rejected)
	util.Success(c, map[string]interface{}{
		"total": total, "pending": pending, "processing": processing,
		"completed": completed, "rejected": rejected,
	})
}

// ListDepartments 部门列表
func (h *OpenAPIHandler) ListDepartments(c *gin.Context) {
	var depts []model.Department
	if err := model.DB.Order("id ASC").Find(&depts).Error; err != nil {
		util.Error(c, 500, "查询部门失败")
		return
	}
	util.Success(c, map[string]interface{}{"total": len(depts), "items": depts})
}

// ListUsers 用户列表
func (h *OpenAPIHandler) ListUsers(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	query := model.DB.Model(&model.User{}).Where("status = ?", model.UserStatusActive)
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("real_name LIKE ? OR username LIKE ?", like, like)
	}
	if role := strings.TrimSpace(c.Query("role")); role != "" {
		query = query.Where("role = ?", role)
	}

	var total int64
	query.Count(&total)

	var users []model.User
	if err := query.Preload("Department").Order("id ASC").Limit(limit).Find(&users).Error; err != nil {
		util.Error(c, 500, "查询用户失败")
		return
	}
	util.Success(c, map[string]interface{}{"total": total, "items": users})
}

// ListSuppliers 供应商列表
func (h *OpenAPIHandler) ListSuppliers(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	query := model.DB.Model(&model.Supplier{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR contact LIKE ?", like, like)
	}
	var total int64
	query.Count(&total)

	var suppliers []model.Supplier
	if err := query.Order("updated_at DESC").Limit(limit).Find(&suppliers).Error; err != nil {
		util.Error(c, 500, "查询供应商失败")
		return
	}
	util.Success(c, map[string]interface{}{"total": total, "items": suppliers})
}

// ListInventoryPlans 盘点计划
func (h *OpenAPIHandler) ListInventoryPlans(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit <= 0 || limit > 20 {
		limit = 10
	}
	query := model.DB.Model(&model.InventoryPlan{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	var plans []model.InventoryPlan
	if err := query.Preload("CreatedBy").Order("created_at DESC").Limit(limit).Find(&plans).Error; err != nil {
		util.Error(c, 500, "查询盘点计划失败")
		return
	}
	util.Success(c, map[string]interface{}{"items": plans})
}

// InventoryStats 盘点统计
func (h *OpenAPIHandler) InventoryStats(c *gin.Context) {
	planID, _ := strconv.ParseInt(c.Query("plan_id"), 10, 64)
	if planID == 0 {
		var latest model.InventoryPlan
		if err := model.DB.Order("created_at DESC").First(&latest).Error; err == nil {
			planID = latest.ID
		}
	}
	if planID == 0 {
		util.Success(c, map[string]interface{}{"message": "暂无盘点计划"})
		return
	}

	var taskTotal, taskCompleted, taskPending int64
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ?", planID).Count(&taskTotal)
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ? AND status = ?", planID, "completed").Count(&taskCompleted)
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ? AND status = ?", planID, "pending").Count(&taskPending)

	util.Success(c, map[string]interface{}{
		"plan_id": planID, "task_total": taskTotal,
		"completed": taskCompleted, "pending": taskPending,
	})
}

// FinanceTrend 财务趋势
func (h *OpenAPIHandler) FinanceTrend(c *gin.Context) {
	now := time.Now()
	startDate := now.AddDate(0, -11, 0)
	startDate = time.Date(startDate.Year(), startDate.Month(), 1, 0, 0, 0, 0, now.Location())
	endDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	type financeAsset struct {
		OriginalValue     float64
		DepreciationYears int
		PurchaseDate      *time.Time
		CreatedAt         time.Time
	}
	var assets []financeAsset
	model.DB.Model(&model.Asset{}).
		Select("original_value, depreciation_years, purchase_date, created_at").
		Where("original_value > 0").Find(&assets)

	points := make([]map[string]interface{}, 0)
	for cursor := startDate; !cursor.After(endDate); cursor = cursor.AddDate(0, 1, 0) {
		monthEnd := cursor.AddDate(0, 1, 0)
		var totalValue, totalRemain float64
		for _, a := range assets {
			effectiveDate := a.CreatedAt
			if a.PurchaseDate != nil {
				effectiveDate = *a.PurchaseDate
			}
			if effectiveDate.After(monthEnd) || a.OriginalValue <= 0 {
				continue
			}
			depMonths := a.DepreciationYears * 12
			monthsElapsed := (monthEnd.Year()-effectiveDate.Year())*12 + int(monthEnd.Month()-effectiveDate.Month())
			if monthsElapsed < 0 {
				continue
			}
			depreciation := 0.0
			if depMonths > 0 {
				depreciation = (float64(monthsElapsed) / float64(depMonths)) * a.OriginalValue
				if depreciation > a.OriginalValue {
					depreciation = a.OriginalValue
				}
			}
			remaining := a.OriginalValue - depreciation
			if remaining < 0 {
				remaining = 0
			}
			totalValue += a.OriginalValue
			totalRemain += remaining
		}
		points = append(points, map[string]interface{}{
			"month":     cursor.Format("2006-01"),
			"total":     totalValue,
			"remaining": totalRemain,
		})
	}
	util.Success(c, map[string]interface{}{"items": points})
}

// DataPanel 数据面板
func (h *OpenAPIHandler) DataPanel(c *gin.Context) {
	var totalAssets, totalDepts int64
	model.DB.Model(&model.Asset{}).Count(&totalAssets)
	model.DB.Model(&model.Department{}).Count(&totalDepts)
	util.Success(c, map[string]interface{}{
		"total_assets":      totalAssets,
		"total_departments": totalDepts,
	})
}

// ListEndpoints 端点发现
func (h *OpenAPIHandler) ListEndpoints(c *gin.Context) {
	endpoints := []map[string]interface{}{
		// 资产
		{"method": "GET", "path": "/open/v1/assets", "scope": "assets:read", "description": "资产列表", "group": "资产管理"},
		{"method": "GET", "path": "/open/v1/assets/:id", "scope": "assets:read", "description": "资产详情", "group": "资产管理"},
		{"method": "GET", "path": "/open/v1/assets/count", "scope": "assets:read", "description": "资产计数", "group": "资产管理"},
		{"method": "GET", "path": "/open/v1/assets/by-sn/:sn", "scope": model.ScopeAssetsRead, "description": "按序列号查询资产", "group": "资产管理"},
		{"method": "GET", "path": "/open/v1/assets/by-sn/:sn/assignee-history", "scope": model.ScopeAssetAssigneeHistoryRead, "description": "按序列号查询领用人变化历史", "group": "资产管理"},
		{"method": "PUT", "path": "/open/v1/assets/by-sn/:sn/specifications", "scope": model.ScopeAssetSpecificationsWrite, "description": "按序列号回写硬件规格", "group": "资产管理"},
		{"method": "GET", "path": "/open/v1/flows", "scope": "flows:read", "description": "流程列表", "group": "资产管理"},
		{"method": "GET", "path": "/open/v1/flows/stats", "scope": "flows:read", "description": "流程统计", "group": "资产管理"},
		{"method": "POST", "path": "/open/v1/push/asset", "scope": "assets:write", "description": "推送资产数据", "group": "资产管理"},
		// 维修
		{"method": "GET", "path": "/open/v1/repairs", "scope": "repairs:read", "description": "维修列表", "group": "维修管理"},
		{"method": "GET", "path": "/open/v1/repairs/stats", "scope": "repairs:read", "description": "维修统计", "group": "维修管理"},
		{"method": "POST", "path": "/open/v1/push/repair", "scope": "repairs:write", "description": "推送维修工单", "group": "维修管理"},
		// 通用资产
		{"method": "GET", "path": "/open/v1/general/items", "scope": "general:read", "description": "通用资产列表", "group": "通用资产"},
		{"method": "GET", "path": "/open/v1/general/orders", "scope": "general:read", "description": "通用资产订单", "group": "通用资产"},
		{"method": "POST", "path": "/open/v1/push/general-item", "scope": "general:write", "description": "推送通用资产", "group": "通用资产"},
		// 无形资产
		{"method": "GET", "path": "/open/v1/intangible-assets", "scope": "intangible:read", "description": "无形资产列表", "group": "无形资产"},
		{"method": "GET", "path": "/open/v1/intangible-assets/expiring", "scope": "intangible:read", "description": "即将到期", "group": "无形资产"},
		{"method": "POST", "path": "/open/v1/push/intangible-asset", "scope": "intangible:write", "description": "推送无形资产", "group": "无形资产"},
		// 行政资产
		{"method": "GET", "path": "/open/v1/admin-assets", "scope": "admin_asset:read", "description": "行政资产列表", "group": "行政资产"},
		{"method": "POST", "path": "/open/v1/push/admin-asset", "scope": "admin_asset:write", "description": "推送行政资产", "group": "行政资产"},
		// 组织
		{"method": "GET", "path": "/open/v1/departments", "scope": "departments:read", "description": "部门列表", "group": "组织架构"},
		{"method": "GET", "path": "/open/v1/users", "scope": "users:read", "description": "用户列表", "group": "组织架构"},
		// 供应商
		{"method": "GET", "path": "/open/v1/suppliers", "scope": "suppliers:read", "description": "供应商列表", "group": "供应商"},
		{"method": "POST", "path": "/open/v1/push/supplier", "scope": "suppliers:write", "description": "推送供应商", "group": "供应商"},
		// 盘点
		{"method": "GET", "path": "/open/v1/inventory/plans", "scope": "inventory:read", "description": "盘点计划", "group": "库存盘点"},
		{"method": "GET", "path": "/open/v1/inventory/stats", "scope": "inventory:read", "description": "盘点统计", "group": "库存盘点"},
		// 工作流
		{"method": "GET", "path": "/open/v1/workflows/pending", "scope": "workflows:read", "description": "待办列表", "group": "工作流"},
		{"method": "GET", "path": "/open/v1/workflows/stats", "scope": "workflows:read", "description": "工作流统计", "group": "工作流"},
		// 类别
		{"method": "GET", "path": "/open/v1/categories", "scope": "categories:read", "description": "资产类别", "group": "系统配置"},
		// 统计
		{"method": "GET", "path": "/open/v1/dashboard/finance-trend", "scope": "dashboard:read", "description": "财务趋势", "group": "统计报表"},
		{"method": "GET", "path": "/open/v1/dashboard/data-panel", "scope": "dashboard:read", "description": "数据面板", "group": "统计报表"},
		// 日志
		{"method": "GET", "path": "/open/v1/logs", "scope": "logs:read", "description": "操作日志", "group": "系统配置"},
		// 通用推送
		{"method": "POST", "path": "/open/v1/push/raw", "scope": "push:data", "description": "推送原始 JSON", "group": "数据推送"},
		// 设备查询
		{"method": "GET", "path": "/open/v1/device/:sn", "scope": "device:lookup", "description": "查询设备硬件信息（代理）", "group": "设备查询"},
		{"method": "POST", "path": "/open/v1/device/:sn/sync", "scope": "device:lookup", "description": "同步设备硬件信息到资产", "group": "设备查询"},
	}
	util.Success(c, map[string]interface{}{"items": endpoints})
}

// ---- POST 推送接口 ----

// PushAsset 推送资产数据
func (h *OpenAPIHandler) PushAsset(c *gin.Context) {
	categories, ok := apiAssetCategoryAccess(c)
	if !ok {
		return
	}
	var input struct {
		AssetNo       string  `json:"asset_no"`
		Name          string  `json:"name"`
		Category      string  `json:"category"`
		Brand         string  `json:"brand"`
		Model         string  `json:"model"`
		SN            string  `json:"sn"`
		Status        string  `json:"status"`
		Location      string  `json:"location"`
		Supplier      string  `json:"supplier"`
		PurchasePrice float64 `json:"purchase_price"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(input.AssetNo) == "" && strings.TrimSpace(input.Name) == "" {
		util.Error(c, 400, "asset_no 和 name 至少提供一个")
		return
	}

	// 如果提供了 asset_no，尝试更新已有资产
	if input.AssetNo != "" {
		var existing model.ITAsset
		if err := model.DB.Where("asset_no = ?", input.AssetNo).First(&existing).Error; err == nil {
			if !apiAssetCategoryAllowed(categories, existing.Category) {
				util.Forbidden(c, "该 API Key 无权更新此资产类别")
				return
			}
			updates := map[string]interface{}{}
			if input.Name != "" {
				updates["name"] = input.Name
			}
			if input.Status != "" {
				updates["status"] = input.Status
			}
			if input.Location != "" {
				updates["location"] = input.Location
			}
			if input.Brand != "" {
				updates["brand"] = input.Brand
			}
			if input.Model != "" {
				updates["model"] = input.Model
			}
			if len(updates) > 0 {
				model.DB.Model(&existing).Updates(updates)
			}
			util.Success(c, map[string]interface{}{"action": "updated", "id": existing.ID, "asset_no": existing.AssetNo})
			return
		}
	}

	// 创建新资产
	input.Category = strings.TrimSpace(input.Category)
	if input.Category == "" {
		util.BadRequest(c, "创建资产必须提供 category")
		return
	}
	if !apiAssetCategoryAllowed(categories, input.Category) {
		util.Forbidden(c, "该 API Key 无权创建此资产类别")
		return
	}
	if err := license.CheckAssetQuota(); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	status := input.Status
	if status == "" {
		status = "idle"
	}
	asset := model.ITAsset{
		ID:            util.GenerateID(),
		AssetNo:       input.AssetNo,
		Name:          input.Name,
		Category:      input.Category,
		Brand:         input.Brand,
		Model:         input.Model,
		SN:            input.SN,
		Status:        status,
		Location:      input.Location,
		Supplier:      input.Supplier,
		PurchasePrice: input.PurchasePrice,
	}
	if err := model.DB.Create(&asset).Error; err != nil {
		util.Error(c, 500, "创建资产失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"action": "created", "id": asset.ID, "asset_no": asset.AssetNo})
}

// PushRepair 推送维修工单
func (h *OpenAPIHandler) PushRepair(c *gin.Context) {
	var input struct {
		AssetID     int64  `json:"asset_id"`
		AssetNo     string `json:"asset_no"`
		Description string `json:"description"`
		ApplicantID int64  `json:"applicant_id"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}

	// 查找资产
	var asset model.Asset
	if input.AssetID > 0 {
		if err := model.DB.First(&asset, input.AssetID).Error; err != nil {
			util.Error(c, 404, "资产不存在")
			return
		}
	} else if input.AssetNo != "" {
		if err := model.DB.Where("asset_no = ?", input.AssetNo).First(&asset).Error; err != nil {
			util.Error(c, 404, "资产不存在: "+input.AssetNo)
			return
		}
	} else {
		util.Error(c, 400, "asset_id 或 asset_no 至少提供一个")
		return
	}

	repair := model.RepairRequest{
		AssetID:          asset.ID,
		FaultDescription: input.Description,
		Status:           "pending",
	}
	if input.ApplicantID > 0 {
		repair.ApplicantID = input.ApplicantID
	}

	if err := model.DB.Create(&repair).Error; err != nil {
		util.Error(c, 500, "创建维修工单失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"action": "created", "id": repair.ID})
}

// PushRawData 推送原始 JSON 数据（暂存到日志）
func (h *OpenAPIHandler) PushRawData(c *gin.Context) {
	var input struct {
		Source  string      `json:"source"`
		Payload interface{} `json:"payload"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if input.Source == "" {
		input.Source = "unknown"
	}

	// 记录到操作日志
	keyID := middleware.GetAPIKeyID(c)
	model.DB.Create(&model.OperationLog{
		UserID:      0,
		OpType:      "api_push_raw",
		TargetName:  input.Source,
		Description: "API 推送原始数据",
	})

	util.Success(c, map[string]interface{}{
		"action":     "accepted",
		"source":     input.Source,
		"api_key_id": keyID,
	})
}
