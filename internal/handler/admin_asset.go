package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminAssetHandler 行政资产处理器
type AdminAssetHandler struct{}

// NewAdminAssetHandler 创建行政资产处理器
func NewAdminAssetHandler() *AdminAssetHandler {
	return &AdminAssetHandler{}
}

// --- 权限检查 ---

func hasAdminAssetPermission(c *gin.Context) bool {
	role := middleware.GetCurrentRole(c)
	if role == model.RoleAdmin || role == model.RoleAssetAdmin {
		return true
	}
	roles := middleware.GetCurrentRoles(c)
	for _, r := range roles {
		if r == model.RoleAdmin || r == model.RoleAssetAdmin {
			return true
		}
	}
	return false
}

func isValidAdminAssetStatus(status string) bool {
	switch status {
	case model.AssetStatusIdle, model.AssetStatusInUse, model.AssetStatusScrapped, model.AssetStatusDisposed:
		return true
	default:
		return false
	}
}

// --- 请求结构体 ---

type CreateAdminAssetRequest struct {
	AssetNo         string  `json:"asset_no"`
	Category        string  `json:"category" binding:"required"`
	Name            string  `json:"name" binding:"required"`
	Brand           string  `json:"brand"`
	Model           string  `json:"model"`
	Color           string  `json:"color"`
	Size            string  `json:"size"`
	PurchaseDate    string  `json:"purchase_date"`
	PurchasePrice   float64 `json:"purchase_price"`
	SupplierID      *int64  `json:"supplier_id"`
	FinanceAssetNo  string  `json:"finance_asset_no"`
	OriginalValue   float64 `json:"original_value"`
	NetValue        float64 `json:"net_value"`
	Status          string  `json:"status"`
	Location        string  `json:"location"`
	Material        string  `json:"material"`
	LocationDetail  string  `json:"location_detail"`
	SN              string  `json:"sn"`
	WarrantyEndDate string  `json:"warranty_end_date"`
	PlateNumber     string  `json:"plate_number"`
	EngineNo        string  `json:"engine_no"`
	InsuranceDate   string  `json:"insurance_date"`
	PowerRating     string  `json:"power_rating"`
	Remark          string  `json:"remark"`
}

type UpdateAdminAssetRequest struct {
	AssetNo         string   `json:"asset_no"`
	Category        string   `json:"category"`
	Name            string   `json:"name"`
	Brand           string   `json:"brand"`
	Model           string   `json:"model"`
	Color           string   `json:"color"`
	Size            string   `json:"size"`
	PurchaseDate    string   `json:"purchase_date"`
	PurchasePrice   *float64 `json:"purchase_price"`
	SupplierID      *int64   `json:"supplier_id"`
	FinanceAssetNo  string   `json:"finance_asset_no"`
	OriginalValue   *float64 `json:"original_value"`
	NetValue        *float64 `json:"net_value"`
	Status          string   `json:"status"`
	Location        string   `json:"location"`
	Material        string   `json:"material"`
	LocationDetail  string   `json:"location_detail"`
	SN              string   `json:"sn"`
	WarrantyEndDate string   `json:"warranty_end_date"`
	PlateNumber     string   `json:"plate_number"`
	EngineNo        string   `json:"engine_no"`
	InsuranceDate   string   `json:"insurance_date"`
	PowerRating     string   `json:"power_rating"`
	Remark          string   `json:"remark"`
}

type CreateAdminConsumableRequest struct {
	Category    string `json:"category" binding:"required"`
	Name        string `json:"name" binding:"required"`
	Brand       string `json:"brand"`
	Model       string `json:"model"`
	Unit        string `json:"unit"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
	Returnable  bool   `json:"returnable"`
	Repairable  bool   `json:"repairable"`
	StockQty    int    `json:"stock_quantity"`
	SafetyStock int    `json:"safety_stock"`
}

type UpdateAdminConsumableRequest struct {
	Category    string `json:"category"`
	Name        string `json:"name"`
	Brand       string `json:"brand"`
	Model       string `json:"model"`
	Unit        string `json:"unit"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
	Returnable  *bool  `json:"returnable"`
	Repairable  *bool  `json:"repairable"`
}

type AdjustAdminConsumableStockRequest struct {
	ItemID util.FlexInt64 `json:"item_id" binding:"required"`
	Delta  int            `json:"delta" binding:"required"`
	Remark string         `json:"remark"`
}

// --- AdminAsset 端点 ---

// List 行政固定资产列表
func (h *AdminAssetHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	category := strings.TrimSpace(c.Query("category"))
	status := strings.TrimSpace(c.Query("status"))
	location := strings.TrimSpace(c.Query("location"))
	assetLevel := strings.TrimSpace(strings.ToLower(c.Query("asset_level")))
	isFixed := strings.TrimSpace(c.Query("is_fixed"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}

	query := model.DB.Model(&model.AdminAsset{})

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
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if location != "" {
		like := "%" + location + "%"
		query = query.Where("location LIKE ?", like)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR asset_no LIKE ? OR brand LIKE ? OR model LIKE ? OR finance_asset_no LIKE ?", like, like, like, like, like)
	}

	var total int64
	query.Count(&total)

	var assets []model.AdminAsset
	query.Order("updated_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&assets)

	type adminAssetListItem struct {
		model.AdminAsset
		ResponsibleUserName       string `json:"responsible_user_name"`
		ResponsibleDepartmentName string `json:"responsible_department_name"`
	}
	userIDs := make([]int64, 0, len(assets))
	departmentIDs := make([]int64, 0, len(assets))
	for _, asset := range assets {
		if asset.ResponsibleUserID != nil {
			userIDs = append(userIDs, *asset.ResponsibleUserID)
		}
		if asset.ResponsibleDeptID != nil {
			departmentIDs = append(departmentIDs, *asset.ResponsibleDeptID)
		}
	}
	userNames := map[int64]string{}
	if len(userIDs) > 0 {
		var users []model.User
		model.DB.Select("id", "username", "real_name").Where("id IN ?", userIDs).Find(&users)
		for _, user := range users {
			name := strings.TrimSpace(user.RealName)
			if name == "" {
				name = strings.TrimSpace(user.Username)
			}
			userNames[user.ID] = name
		}
	}
	departmentNames := map[int64]string{}
	if len(departmentIDs) > 0 {
		var departments []model.Department
		model.DB.Select("id", "name").Where("id IN ?", departmentIDs).Find(&departments)
		for _, department := range departments {
			departmentNames[department.ID] = department.Name
		}
	}
	response := make([]adminAssetListItem, 0, len(assets))
	for _, asset := range assets {
		item := adminAssetListItem{AdminAsset: asset}
		if asset.ResponsibleUserID != nil {
			item.ResponsibleUserName = userNames[*asset.ResponsibleUserID]
		}
		if asset.ResponsibleDeptID != nil {
			item.ResponsibleDepartmentName = departmentNames[*asset.ResponsibleDeptID]
		}
		response = append(response, item)
	}
	util.SuccessPage(c, response, total, page, pageSize)
}

// Get 获取单个行政固定资产
func (h *AdminAssetHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var asset model.AdminAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "行政资产不存在")
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, asset)
}

// Create 创建行政固定资产
func (h *AdminAssetHandler) Create(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限创建行政资产")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var req CreateAdminAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	assetNo := strings.TrimSpace(req.AssetNo)
	if assetNo == "" {
		assetNo = fmt.Sprintf("XZ-%d", util.GenerateID())
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = model.AssetStatusIdle
	} else if !isValidAdminAssetStatus(status) {
		util.BadRequest(c, "无效的资产状态: "+status)
		return
	}

	asset := model.AdminAsset{
		ID:             util.GenerateID(),
		AssetNo:        assetNo,
		Category:       strings.TrimSpace(req.Category),
		Name:           strings.TrimSpace(req.Name),
		Brand:          strings.TrimSpace(req.Brand),
		Model:          strings.TrimSpace(req.Model),
		Color:          strings.TrimSpace(req.Color),
		Size:           strings.TrimSpace(req.Size),
		PurchasePrice:  req.PurchasePrice,
		SupplierID:     req.SupplierID,
		FinanceAssetNo: strings.TrimSpace(req.FinanceAssetNo),
		OriginalValue:  req.OriginalValue,
		NetValue:       req.NetValue,
		Status:         status,
		Location:       strings.TrimSpace(req.Location),
		Material:       strings.TrimSpace(req.Material),
		LocationDetail: strings.TrimSpace(req.LocationDetail),
		SN:             strings.TrimSpace(req.SN),
		PlateNumber:    strings.TrimSpace(req.PlateNumber),
		EngineNo:       strings.TrimSpace(req.EngineNo),
		PowerRating:    strings.TrimSpace(req.PowerRating),
		Remark:         strings.TrimSpace(req.Remark),
	}

	if req.PurchaseDate != "" {
		if t, err := parseTimeFlexible(req.PurchaseDate); err == nil {
			asset.PurchaseDate = &t
		}
	}
	if req.WarrantyEndDate != "" {
		if t, err := parseTimeFlexible(req.WarrantyEndDate); err == nil {
			asset.WarrantyEndDate = &t
		}
	}
	if req.InsuranceDate != "" {
		if t, err := parseTimeFlexible(req.InsuranceDate); err == nil {
			asset.InsuranceDate = &t
		}
	}

	if err := model.DB.Create(&asset).Error; err != nil {
		util.InternalError(c, "创建失败: "+err.Error())
		return
	}

	// 记录入库流水
	flow := model.AdminAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   "inbound",
		OperatorID: operatorID,
		Reason:     "新资产入库",
	}
	model.DB.Create(&flow)

	util.SuccessWithMessage(c, "创建成功", asset)
}

// Update 更新行政固定资产
func (h *AdminAssetHandler) Update(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限更新行政资产")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	id := c.Param("id")
	var asset model.AdminAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "行政资产不存在")
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	var req UpdateAdminAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Status) != "" {
		util.BadRequest(c, "资产状态只能通过业务流程变更")
		return
	}

	updates := map[string]interface{}{}
	if assetNo := strings.TrimSpace(req.AssetNo); assetNo != "" && assetNo != asset.AssetNo {
		// 检查唯一性
		var conflict int64
		model.DB.Unscoped().Model(&model.AdminAsset{}).Where("asset_no = ? AND id <> ?", assetNo, asset.ID).Count(&conflict)
		if conflict > 0 {
			util.BadRequest(c, "资产编号已存在: "+assetNo)
			return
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
	if req.Color != "" {
		updates["color"] = req.Color
	}
	if req.Size != "" {
		updates["size"] = req.Size
	}
	if req.PurchasePrice != nil {
		updates["purchase_price"] = *req.PurchasePrice
	}
	if req.SupplierID != nil {
		updates["supplier_id"] = *req.SupplierID
	}
	if req.FinanceAssetNo != "" {
		updates["finance_asset_no"] = req.FinanceAssetNo
	}
	if req.OriginalValue != nil {
		updates["original_value"] = *req.OriginalValue
	}
	if req.NetValue != nil {
		updates["net_value"] = *req.NetValue
	}
	// 生命周期状态只能由入库、下发、退回、维修和报废流程改变。
	if req.Location != "" {
		updates["location"] = req.Location
	}
	if req.Material != "" {
		updates["material"] = req.Material
	}
	if req.LocationDetail != "" {
		updates["location_detail"] = req.LocationDetail
	}
	if req.SN != "" {
		updates["sn"] = req.SN
	}
	if req.PlateNumber != "" {
		updates["plate_number"] = req.PlateNumber
	}
	if req.EngineNo != "" {
		updates["engine_no"] = req.EngineNo
	}
	if req.PowerRating != "" {
		updates["power_rating"] = req.PowerRating
	}
	if warrantyEndStr := strings.TrimSpace(req.WarrantyEndDate); warrantyEndStr != "" {
		if t, err := parseTimeFlexible(warrantyEndStr); err == nil {
			updates["warranty_end_date"] = &t
		}
	}
	if insuranceStr := strings.TrimSpace(req.InsuranceDate); insuranceStr != "" {
		if t, err := parseTimeFlexible(insuranceStr); err == nil {
			updates["insurance_date"] = &t
		}
	}
	if req.Remark != "" {
		updates["remark"] = req.Remark
	}

	if len(updates) == 0 {
		util.SuccessWithMessage(c, "更新成功", asset)
		return
	}

	if err := model.DB.Model(&asset).Updates(updates).Error; err != nil {
		util.InternalError(c, "更新失败: "+err.Error())
		return
	}

	// 记录变更流水
	flow := model.AdminAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    asset.ID,
		FlowType:   "update",
		OperatorID: operatorID,
		Reason:     "信息更新",
	}
	model.DB.Create(&flow)

	model.DB.First(&asset, asset.ID)
	util.SuccessWithMessage(c, "更新成功", asset)
}

// Delete 软删除行政固定资产
func (h *AdminAssetHandler) Delete(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限删除行政资产")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	id := c.Param("id")
	var asset model.AdminAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "行政资产不存在")
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	if err := model.DB.Delete(&asset).Error; err != nil {
		util.InternalError(c, "删除失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "删除成功", nil)
}

// ListPage 行政资产页面
func (h *AdminAssetHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	username, _ := c.Get("username")
	roleValue, _ := c.Get("role")
	role, _ := roleValue.(string)
	roles := middleware.GetCurrentRoles(c)
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	canManage := containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin)

	c.HTML(http.StatusOK, "admin_assets.html", gin.H{
		"title":      util.TitleWithSystemName("行政资产"),
		"page_title": "行政资产",
		"user":       user,
		"username":   username,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"can_manage": canManage,
	})
}

// CreateInboundWorkflow 发起行政固定资产入库流程
func (h *AdminAssetHandler) CreateInboundWorkflow(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限发起行政资产入库")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req CreateAdminAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Category) == "" || strings.TrimSpace(req.Name) == "" {
		util.BadRequest(c, "类别和名称不能为空")
		return
	}
	if req.PurchasePrice < model.GetAssetLowValueThreshold() {
		util.BadRequest(c, fmt.Sprintf("行政资产入库单价不得低于 %.0f 元，低值耗材请走行政耗材入库", model.GetAssetLowValueThreshold()))
		return
	}
	formData := model.FormData{
		"asset_no":          strings.TrimSpace(req.AssetNo),
		"category":          strings.TrimSpace(req.Category),
		"name":              strings.TrimSpace(req.Name),
		"brand":             strings.TrimSpace(req.Brand),
		"model":             strings.TrimSpace(req.Model),
		"color":             strings.TrimSpace(req.Color),
		"size":              strings.TrimSpace(req.Size),
		"purchase_date":     strings.TrimSpace(req.PurchaseDate),
		"purchase_price":    req.PurchasePrice,
		"supplier_id":       req.SupplierID,
		"finance_asset_no":  strings.TrimSpace(req.FinanceAssetNo),
		"original_value":    req.OriginalValue,
		"net_value":         req.NetValue,
		"location":          strings.TrimSpace(req.Location),
		"material":          strings.TrimSpace(req.Material),
		"location_detail":   strings.TrimSpace(req.LocationDetail),
		"sn":                strings.TrimSpace(req.SN),
		"warranty_end_date": strings.TrimSpace(req.WarrantyEndDate),
		"plate_number":      strings.TrimSpace(req.PlateNumber),
		"engine_no":         strings.TrimSpace(req.EngineNo),
		"insurance_date":    strings.TrimSpace(req.InsuranceDate),
		"power_rating":      strings.TrimSpace(req.PowerRating),
		"remark":            strings.TrimSpace(req.Remark),
	}
	// 按单价分流：单价 ≥ 固定资产阈值（默认 4000）走标准行政入库（含财务建卡）；
	// 低于阈值走行政低值入库（1000 ≤ 单价 < 4000，不流转财务）
	businessType := model.BusinessTypeAdminInbound
	if !model.IsFixedAssetPrice(req.PurchasePrice) {
		businessType = model.BusinessTypeAdminInboundLowValue
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, businessType, 0, operatorID, formData, model.RolePurchase, "发起行政资产入库")
	if err != nil {
		util.InternalError(c, "创建入库流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "入库流程已提交", gin.H{"workflow_id": workflowID, "business_type": businessType})
}

func (h *AdminAssetHandler) CheckoutFixedWorkflow(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限发起行政资产下发")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	var req FixedCheckoutRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}
	targetUserID := req.UserID.Int64()
	if targetUserID <= 0 {
		util.BadRequest(c, "请选择领用人")
		return
	}
	var asset model.AdminAsset
	if operationErr := model.DB.First(&asset, assetID).Error; operationErr != nil {
		util.NotFound(c, "行政资产不存在")
		return
	}
	if asset.Status != "idle" {
		util.BadRequest(c, "只有闲置行政资产可以下发")
		return
	}
	formData := model.FormData{
		"asset_id":       assetID,
		"target_user_id": targetUserID,
		"remark":         strings.TrimSpace(req.Remark),
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminCheckout, assetID, operatorID, formData, model.RoleAssetAdmin, "发起行政资产下发")
	if err != nil {
		util.InternalError(c, "创建下发流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "下发流程已提交", gin.H{"workflow_id": workflowID})
}

func (h *AdminAssetHandler) ReturnFixedWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	var req FixedReturnRequest
	_ = c.ShouldBindJSON(&req)
	var asset model.AdminAsset
	if operationErr := model.DB.First(&asset, assetID).Error; operationErr != nil {
		util.NotFound(c, "行政资产不存在")
		return
	}
	if asset.Status != "in_use" {
		util.BadRequest(c, "只有在用行政资产可以退回")
		return
	}
	if !hasAdminAssetPermission(c) && (asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != operatorID) {
		util.Forbidden(c, "只能退回本人负责的行政资产")
		return
	}
	formData := model.FormData{
		"asset_id": assetID,
		"remark":   strings.TrimSpace(req.Remark),
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminReturn, assetID, operatorID, formData, model.RoleEmployee, "发起行政资产归还")
	if err != nil {
		util.InternalError(c, "创建归还流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "归还流程已提交", gin.H{"workflow_id": workflowID})
}

func (h *AdminAssetHandler) ScrapFixedWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	var asset model.AdminAsset
	if operationErr := model.DB.First(&asset, assetID).Error; operationErr != nil {
		util.NotFound(c, "行政资产不存在")
		return
	}
	if asset.Status == "in_use" {
		util.BadRequest(c, "在用行政资产必须先退回验收，不能直接报废")
		return
	}
	if asset.Status == "scrapped" || asset.Status == "disposed" {
		util.BadRequest(c, "该行政资产已报废或处置")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		util.BadRequest(c, "请填写报废原因")
		return
	}
	formData := model.FormData{
		"asset_id": assetID,
		"reason":   strings.TrimSpace(req.Reason),
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminScrap, assetID, operatorID, formData, model.RoleEmployee, "发起行政资产报废")
	if err != nil {
		util.InternalError(c, "创建报废流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "报废流程已提交", gin.H{"workflow_id": workflowID})
}

// --- AdminConsumableItem 端点 ---

// ListConsumables 行政耗材列表
func (h *AdminAssetHandler) ListConsumables(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	category := strings.TrimSpace(c.Query("category"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}

	query := model.DB.Model(&model.AdminConsumableItem{})

	if category != "" {
		query = query.Where("category = ?", category)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR brand LIKE ? OR model LIKE ? OR description LIKE ?", like, like, like, like)
	}

	var total int64
	query.Count(&total)

	var items []model.AdminConsumableItem
	query.Order("updated_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items)

	// 附带库存信息
	itemIDs := make([]int64, 0, len(items))
	for _, item := range items {
		itemIDs = append(itemIDs, item.ID)
	}
	stockMap := map[int64]model.AdminConsumableStock{}
	if len(itemIDs) > 0 {
		var stocks []model.AdminConsumableStock
		model.DB.Where("item_id IN ?", itemIDs).Find(&stocks)
		for _, s := range stocks {
			stockMap[s.ItemID] = s
		}
	}

	type ItemWithStock struct {
		model.AdminConsumableItem
		StockQuantity int `json:"stock_quantity"`
		SafetyStock   int `json:"safety_stock"`
	}
	response := make([]ItemWithStock, 0, len(items))
	for _, item := range items {
		stock := stockMap[item.ID]
		response = append(response, ItemWithStock{
			AdminConsumableItem: item,
			StockQuantity:       stock.StockQuantity,
			SafetyStock:         stock.SafetyStock,
		})
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// CreateConsumable 创建行政耗材
func (h *AdminAssetHandler) CreateConsumable(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限创建行政耗材")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var req CreateAdminConsumableRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.StockQty != 0 {
		util.BadRequest(c, "创建物品只建立基础资料，初始库存请走采购入库流程")
		return
	}
	if req.Repairable && !req.Returnable {
		util.BadRequest(c, "可维修耗材必须同时设置为可退回")
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	item := model.AdminConsumableItem{
		ID:          util.GenerateID(),
		Category:    strings.TrimSpace(req.Category),
		Name:        strings.TrimSpace(req.Name),
		Brand:       strings.TrimSpace(req.Brand),
		Model:       strings.TrimSpace(req.Model),
		Unit:        strings.TrimSpace(req.Unit),
		Description: strings.TrimSpace(req.Description),
		Enabled:     enabled,
		Returnable:  req.Returnable,
		Repairable:  req.Repairable,
	}

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&item).Error; err != nil {
			return err
		}

		stock := model.AdminConsumableStock{
			ID:            util.GenerateID(),
			ItemID:        item.ID,
			StockQuantity: 0,
			SafetyStock:   req.SafetyStock,
		}
		if err := tx.Create(&stock).Error; err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		util.InternalError(c, "创建失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "创建成功", item)
}

// UpdateConsumable 更新行政耗材
func (h *AdminAssetHandler) UpdateConsumable(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限更新行政耗材")
		return
	}

	id := c.Param("id")
	var item model.AdminConsumableItem
	if err := model.DB.First(&item, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "行政耗材不存在")
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	var req UpdateAdminConsumableRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.Category != "" {
		item.Category = strings.TrimSpace(req.Category)
	}
	if req.Name != "" {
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
	if req.Returnable != nil {
		item.Returnable = *req.Returnable
	}
	if req.Repairable != nil {
		item.Repairable = *req.Repairable
	}
	if item.Repairable && !item.Returnable {
		util.BadRequest(c, "可维修耗材必须同时设置为可退回")
		return
	}

	if err := model.DB.Save(&item).Error; err != nil {
		util.InternalError(c, "更新失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "更新成功", item)
}

// AdjustConsumableStock 调整行政耗材库存
func (h *AdminAssetHandler) AdjustConsumableStock(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限调整库存")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var req AdjustAdminConsumableStockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	itemID := req.ItemID.Int64()
	if itemID <= 0 || req.Delta == 0 {
		util.BadRequest(c, "请提供有效的耗材和调整数量")
		return
	}
	remark := strings.TrimSpace(req.Remark)
	if remark == "" {
		util.BadRequest(c, "库存调整必须填写原因")
		return
	}

	var item model.AdminConsumableItem
	if err := model.DB.First(&item, itemID).Error; err != nil {
		util.NotFound(c, "行政耗材不存在")
		return
	}

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var stock model.AdminConsumableStock
		err := tx.Where("item_id = ?", itemID).First(&stock).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				stock = model.AdminConsumableStock{
					ID:            util.GenerateID(),
					ItemID:        itemID,
					StockQuantity: 0,
					SafetyStock:   0,
				}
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
		flow := model.AdminConsumableFlow{
			ID:         util.GenerateID(),
			ItemID:     itemID,
			FlowType:   "adjust",
			OperatorID: operatorID,
			Quantity:   req.Delta,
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

// parseTimeFlexible 灵活解析时间字符串
func parseTimeFlexible(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty date")
	}
	// 尝试常见日期格式
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析日期: %s", s)
}

// --- 固定资产领用 ---
type FixedCheckoutRequest struct {
	UserID util.FlexInt64 `json:"user_id" binding:"required"`
	Remark string         `json:"remark"`
}

func (h *AdminAssetHandler) CheckoutFixed(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	var req FixedCheckoutRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}
	userID := req.UserID.Int64()
	if userID <= 0 {
		util.BadRequest(c, "请选择领用人")
		return
	}

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var asset model.AdminAsset
		if operationErr := tx.First(&asset, assetID).Error; operationErr != nil {
			return operationErr
		}
		if asset.Status != "idle" {
			return fmt.Errorf("资产当前状态 %s 不可领用", asset.Status)
		}
		if operationErr := tx.Model(&asset).Updates(map[string]interface{}{
			"status":              "in_use",
			"responsible_user_id": userID,
		}).Error; operationErr != nil {
			return operationErr
		}
		flow := model.AdminAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    assetID,
			FlowType:   "checkout",
			ToUserID:   &userID,
			OperatorID: operatorID,
			Remark:     strings.TrimSpace(req.Remark),
		}
		return tx.Create(&flow).Error
	})
	if err != nil {
		util.InternalError(c, "领用失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "领用成功", nil)
}

// --- 固定资产退回 ---
type FixedReturnRequest struct {
	Remark string `json:"remark"`
}

func (h *AdminAssetHandler) ReturnFixed(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	var req FixedReturnRequest
	_ = c.ShouldBindJSON(&req)

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var asset model.AdminAsset
		if operationErr := tx.First(&asset, assetID).Error; operationErr != nil {
			return operationErr
		}
		if asset.Status != "in_use" {
			return fmt.Errorf("资产当前状态 %s 不可退回", asset.Status)
		}
		if operationErr := tx.Model(&asset).Updates(map[string]interface{}{
			"status":              "idle",
			"responsible_user_id": nil,
		}).Error; operationErr != nil {
			return operationErr
		}
		flow := model.AdminAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    assetID,
			FlowType:   "return",
			FromUserID: asset.ResponsibleUserID,
			OperatorID: operatorID,
			Remark:     strings.TrimSpace(req.Remark),
		}
		return tx.Create(&flow).Error
	})
	if err != nil {
		util.InternalError(c, "退回失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "退回成功", nil)
}

// --- 耗材领用 ---
type ConsumableCheckoutRequest struct {
	UserID   util.FlexInt64 `json:"user_id" binding:"required"`
	ItemID   util.FlexInt64 `json:"item_id" binding:"required"`
	Quantity int            `json:"quantity" binding:"required"`
	Remark   string         `json:"remark"`
}

func (h *AdminAssetHandler) CheckoutConsumable(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限发起行政耗材领用")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req ConsumableCheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	userID := req.UserID.Int64()
	itemID := req.ItemID.Int64()
	if userID <= 0 {
		util.BadRequest(c, "请选择领用人")
		return
	}
	if itemID <= 0 {
		util.BadRequest(c, "请选择物品")
		return
	}
	if req.Quantity <= 0 {
		util.BadRequest(c, "领用数量必须大于0")
		return
	}

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var stock model.AdminConsumableStock
		if err := tx.Where("item_id = ?", itemID).First(&stock).Error; err != nil {
			return fmt.Errorf("库存记录不存在")
		}
		if stock.StockQuantity < req.Quantity {
			return fmt.Errorf("库存不足，当前库存 %d", stock.StockQuantity)
		}
		if err := tx.Model(&stock).Update("stock_quantity", stock.StockQuantity-req.Quantity).Error; err != nil {
			return err
		}
		flow := model.AdminConsumableFlow{
			ID:         util.GenerateID(),
			ItemID:     itemID,
			FlowType:   "checkout",
			UserID:     &userID,
			OperatorID: operatorID,
			Quantity:   -req.Quantity,
			Remark:     strings.TrimSpace(req.Remark),
		}
		return tx.Create(&flow).Error
	})
	if err != nil {
		util.InternalError(c, "领用失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "领用成功", nil)
}

func (h *AdminAssetHandler) CheckoutConsumableWorkflow(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限发起行政耗材领用")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req ConsumableCheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	itemID := req.ItemID.Int64()
	userID := req.UserID.Int64()
	if itemID <= 0 || userID <= 0 || req.Quantity <= 0 {
		util.BadRequest(c, "请选择物品、领用人和有效数量")
		return
	}
	formData := model.FormData{
		"item_id":        itemID,
		"target_user_id": userID,
		"quantity":       req.Quantity,
		"remark":         strings.TrimSpace(req.Remark),
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminConsumableApply, itemID, operatorID, formData, model.RoleEmployee, "发起行政耗材领用")
	if err != nil {
		util.InternalError(c, "创建领用流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "领用流程已提交", gin.H{"workflow_id": workflowID})
}

type consumableInboundRequest struct {
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unit_price"`
	Remark    string  `json:"remark"`
}

// InboundConsumableWorkflow 发起采购入库，库存只在验收通过后增加。
func (h *AdminAssetHandler) InboundConsumableWorkflow(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限发起行政耗材采购入库")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	itemID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if operatorID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	if err != nil || itemID <= 0 {
		util.BadRequest(c, "无效的耗材ID")
		return
	}
	var req consumableInboundRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil || req.Quantity <= 0 || req.UnitPrice < 0 {
		util.BadRequest(c, "请输入有效的入库数量和单价")
		return
	}
	var item model.AdminConsumableItem
	if operationErr := model.DB.First(&item, itemID).Error; operationErr != nil {
		util.NotFound(c, "行政耗材不存在")
		return
	}
	if !item.Enabled {
		util.BadRequest(c, "已停用的耗材不能采购入库")
		return
	}
	formData := model.FormData{"item_id": itemID, "quantity": req.Quantity, "unit_price": req.UnitPrice, "remark": strings.TrimSpace(req.Remark)}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminConsumableInbound, itemID, operatorID, formData, model.RoleAssetAdmin, "发起行政耗材采购入库")
	if err != nil {
		util.InternalError(c, "创建采购入库流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "采购入库流程已提交，验收通过后入账", gin.H{"workflow_id": workflowID})
}

type consumableReturnRequest struct {
	UserID      util.FlexInt64 `json:"user_id"`
	Quantity    int            `json:"quantity"`
	Disposition string         `json:"disposition"`
	Remark      string         `json:"remark"`
}

// ReturnConsumableWorkflow 发起可退回耗材的退回验收流程。
func (h *AdminAssetHandler) ReturnConsumableWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	itemID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if operatorID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	if err != nil || itemID <= 0 {
		util.BadRequest(c, "无效的耗材ID")
		return
	}
	var req consumableReturnRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil || req.Quantity <= 0 {
		util.BadRequest(c, "退回数量必须大于0")
		return
	}
	var item model.AdminConsumableItem
	if operationErr := model.DB.First(&item, itemID).Error; operationErr != nil {
		util.NotFound(c, "行政耗材不存在")
		return
	}
	if !item.Returnable {
		util.BadRequest(c, "该耗材领用后不支持退回")
		return
	}
	targetUserID := req.UserID.Int64()
	if targetUserID <= 0 || !hasAdminAssetPermission(c) {
		targetUserID = operatorID
	}
	disposition := strings.TrimSpace(req.Disposition)
	if disposition == "" {
		disposition = "restock"
	}
	if disposition != "restock" && disposition != "repair" && disposition != "scrap" && disposition != "missing" {
		util.BadRequest(c, "退回去向必须是重新入库、维修、报废或缺失")
		return
	}
	if disposition == "repair" && !item.Repairable {
		util.BadRequest(c, "该耗材不支持维修分流")
		return
	}
	var holding int64
	if operationErr := model.DB.Model(&model.AdminConsumableFlow{}).
		Select("COALESCE(SUM(CASE WHEN flow_type = 'checkout' THEN -quantity WHEN flow_type = 'return' THEN -quantity ELSE 0 END), 0)").
		Where("item_id = ? AND user_id = ?", itemID, targetUserID).Scan(&holding).Error; operationErr != nil {
		util.InternalError(c, "查询领用数量失败: "+operationErr.Error())
		return
	}
	if holding < int64(req.Quantity) {
		util.BadRequest(c, fmt.Sprintf("退回数量超过该用户持有数量，当前可退 %d", holding))
		return
	}
	formData := model.FormData{"item_id": itemID, "target_user_id": targetUserID, "quantity": req.Quantity, "disposition": disposition, "remark": strings.TrimSpace(req.Remark)}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminConsumableReturn, itemID, operatorID, formData, model.RoleEmployee, "发起行政耗材退回")
	if err != nil {
		util.InternalError(c, "创建退回流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "退回流程已提交，等待验收分流", gin.H{"workflow_id": workflowID})
}

func (h *AdminAssetHandler) ScrapConsumableWorkflow(c *gin.Context) {
	if !hasAdminAssetPermission(c) {
		util.Forbidden(c, "无权限发起行政耗材报废")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req struct {
		ItemID   util.FlexInt64 `json:"item_id" binding:"required"`
		Quantity int            `json:"quantity"`
		Reason   string         `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	itemID := req.ItemID.Int64()
	if itemID <= 0 {
		util.BadRequest(c, "请选择物品")
		return
	}
	formData := model.FormData{
		"item_id":  itemID,
		"quantity": req.Quantity,
		"reason":   strings.TrimSpace(req.Reason),
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeAdmin, model.BusinessTypeAdminConsumableScrap, itemID, operatorID, formData, model.RoleAssetAdmin, "发起行政耗材报废")
	if err != nil {
		util.InternalError(c, "创建报废流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "报废流程已提交", gin.H{"workflow_id": workflowID})
}

// --- 流水记录 ---
func (h *AdminAssetHandler) ListFlows(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	assetType := c.Query("asset_type")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}

	if assetType == "consumable" {
		query := model.DB.Model(&model.AdminConsumableFlow{})
		var total int64
		query.Count(&total)
		var flows []model.AdminConsumableFlow
		query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&flows)
		util.SuccessPage(c, flows, total, page, pageSize)
	} else {
		query := model.DB.Model(&model.AdminAssetFlow{})
		var total int64
		query.Count(&total)
		var flows []model.AdminAssetFlow
		query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&flows)
		util.SuccessPage(c, flows, total, page, pageSize)
	}
}
