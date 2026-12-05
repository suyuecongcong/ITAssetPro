package handler

import (
	"errors"
	"fmt"
	"math"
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

// IntangibleAssetHandler 无形资产处理器
type IntangibleAssetHandler struct{}

// NewIntangibleAssetHandler 创建无形资产处理器
func NewIntangibleAssetHandler() *IntangibleAssetHandler {
	return &IntangibleAssetHandler{}
}

// 无形资产状态常量
const (
	IntangibleStatusIdle     = "idle"
	IntangibleStatusInUse    = "in_use"
	IntangibleStatusExpired  = "expired"
	IntangibleStatusScrapped = "scrapped"
	IntangibleStatusDisposed = "disposed"
)

// 无形资产分类
var intangibleCategoryLabels = map[string]string{
	"software_license": "软件许可",
	"patent":           "专利",
	"trademark":        "商标",
	"domain":           "域名",
	"copyright":        "版权",
	"account":          "账号资产",
	"membership":       "会员资产",
}

func hasIntangibleManagePermission(c *gin.Context) bool {
	roles := middleware.GetCurrentRoles(c)
	roles = append(roles, middleware.GetCurrentRole(c))
	for _, role := range roles {
		if role == model.RoleAdmin || role == model.RoleAssetAdmin {
			return true
		}
	}
	return false
}

type intangibleActiveAssignment struct {
	ItemID                int64  `json:"item_id"`
	AssetID               int64  `json:"asset_id"`
	RemainingQuantity     int    `json:"remaining_quantity"`
	TargetUserID          *int64 `json:"target_user_id"`
	TargetDepartmentID    *int64 `json:"target_department_id"`
	TargetStorageLocation string `json:"target_storage_location"`
}

func loadIntangibleActiveAssignments(db *gorm.DB, assetIDs []int64) ([]intangibleActiveAssignment, error) {
	if len(assetIDs) == 0 {
		return nil, nil
	}
	var rows []intangibleActiveAssignment
	err := db.Table("intangible_outbound_order_items AS oi").
		Select("oi.id AS item_id, oi.asset_id, (oi.assigned_quantity - oi.returned_quantity) AS remaining_quantity, o.target_user_id, o.target_department_id, o.target_storage_location").
		Joins("JOIN intangible_outbound_orders AS o ON o.id = oi.order_id").
		Where("oi.asset_id IN ? AND oi.assigned_quantity > oi.returned_quantity AND o.status = ?", assetIDs, model.WorkflowStatusCompleted).
		Order("oi.created_at ASC").Scan(&rows).Error
	return rows, err
}

func intangibleAssignmentSummaries(db *gorm.DB, assetIDs []int64) (map[int64]string, error) {
	rows, err := loadIntangibleActiveAssignments(db, assetIDs)
	if err != nil {
		return nil, err
	}
	userIDs, departmentIDs := []int64{}, []int64{}
	for _, row := range rows {
		if row.TargetUserID != nil {
			userIDs = append(userIDs, *row.TargetUserID)
		}
		if row.TargetDepartmentID != nil {
			departmentIDs = append(departmentIDs, *row.TargetDepartmentID)
		}
	}
	userNames, departmentNames := map[int64]string{}, map[int64]string{}
	if len(userIDs) > 0 {
		var users []model.User
		if err := db.Select("id", "username", "real_name").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			name := strings.TrimSpace(user.RealName)
			if name == "" {
				name = user.Username
			}
			userNames[user.ID] = name
		}
	}
	if len(departmentIDs) > 0 {
		var departments []model.Department
		if err := db.Select("id", "name").Where("id IN ?", departmentIDs).Find(&departments).Error; err != nil {
			return nil, err
		}
		for _, department := range departments {
			departmentNames[department.ID] = department.Name
		}
	}
	parts := map[int64][]string{}
	for _, row := range rows {
		name := row.TargetStorageLocation
		if row.TargetUserID != nil {
			name = userNames[*row.TargetUserID]
		} else if row.TargetDepartmentID != nil {
			name = departmentNames[*row.TargetDepartmentID]
		}
		if strings.TrimSpace(name) == "" {
			name = "未知去向"
		}
		parts[row.AssetID] = append(parts[row.AssetID], fmt.Sprintf("%s×%d", name, row.RemainingQuantity))
	}
	result := map[int64]string{}
	for assetID, values := range parts {
		result[assetID] = strings.Join(values, "、")
	}
	return result, nil
}

// getIntangibleCategoryLabel 获取分类中文标签
func getIntangibleCategoryLabel(code string) string {
	if label, ok := intangibleCategoryLabels[code]; ok {
		return label
	}
	return code
}

// getIntangibleStatusLabel 获取状态中文标签
func getIntangibleStatusLabel(code string) string {
	switch code {
	case IntangibleStatusIdle:
		return "闲置"
	case IntangibleStatusInUse:
		return "在用"
	case IntangibleStatusExpired:
		return "已到期"
	case IntangibleStatusScrapped, IntangibleStatusDisposed:
		return "已报废"
	default:
		return code
	}
}

// List 无形资产列表API
func (h *IntangibleAssetHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	category := strings.TrimSpace(c.Query("category"))
	status := strings.TrimSpace(c.Query("status"))
	keyword := strings.TrimSpace(c.Query("keyword"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.IntangibleAsset{})

	if category != "" {
		query = query.Where("category = ?", category)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where(
			"name LIKE ? OR asset_no LIKE ? OR license_key LIKE ? OR registration_no LIKE ? OR version LIKE ? OR description LIKE ?",
			like, like, like, like, like, like,
		)
	}

	var total int64
	query.Count(&total)

	var assets []model.IntangibleAsset
	query.
		Preload("ResponsibleUser").
		Preload("ResponsibleDepartment").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&assets)

	// 将ID转换为字符串，避免JavaScript大整数精度丢失，并附加分类/状态标签
	type IntangibleWithStringID struct {
		model.IntangibleAsset
		IDStr             string `json:"id_str"`
		CategoryLabel     string `json:"category_label"`
		StatusLabel       string `json:"status_label"`
		AssignmentSummary string `json:"assignment_summary"`
		AvailableQuantity int    `json:"available_quantity"`
	}
	assetIDs := make([]int64, 0, len(assets))
	for _, asset := range assets {
		assetIDs = append(assetIDs, asset.ID)
	}
	summaries, err := intangibleAssignmentSummaries(model.DB, assetIDs)
	if err != nil {
		util.InternalError(c, "查询授权去向失败: "+err.Error())
		return
	}

	response := make([]IntangibleWithStringID, len(assets))
	for i, a := range assets {
		summary := summaries[a.ID]
		if summary == "" && a.ResponsibleUser != nil {
			summary = strings.TrimSpace(a.ResponsibleUser.RealName)
			if summary == "" {
				summary = a.ResponsibleUser.Username
			}
		} else if summary == "" && a.ResponsibleDepartment != nil {
			summary = a.ResponsibleDepartment.Name
		} else if summary == "" {
			summary = a.ResponsibleStorageLocation
		}
		response[i] = IntangibleWithStringID{
			IntangibleAsset:   a,
			IDStr:             strconv.FormatInt(a.ID, 10),
			CategoryLabel:     getIntangibleCategoryLabel(a.Category),
			StatusLabel:       getIntangibleStatusLabel(a.Status),
			AssignmentSummary: summary,
			AvailableQuantity: a.LicensedQuantity - a.AssignedQuantity,
		}
		if response[i].AccountPassword != "" {
			response[i].AccountPassword = util.MaskPassword(response[i].AccountPassword)
		}
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// Get 获取单个无形资产
func (h *IntangibleAssetHandler) Get(c *gin.Context) {
	id := c.Param("id")

	var asset model.IntangibleAsset
	if err := model.DB.
		Preload("ResponsibleUser").
		Preload("ResponsibleDepartment").
		First(&asset, id).Error; err != nil {
		util.NotFound(c, "无形资产不存在")
		return
	}

	if asset.AccountPassword != "" {
		asset.AccountPassword = util.MaskPassword(asset.AccountPassword)
	}

	type IntangibleWithMeta struct {
		model.IntangibleAsset
		IDStr             string `json:"id_str"`
		CategoryLabel     string `json:"category_label"`
		StatusLabel       string `json:"status_label"`
		AssignmentSummary string `json:"assignment_summary"`
		AvailableQuantity int    `json:"available_quantity"`
	}
	summaries, err := intangibleAssignmentSummaries(model.DB, []int64{asset.ID})
	if err != nil {
		util.InternalError(c, "查询授权去向失败: "+err.Error())
		return
	}

	summary := summaries[asset.ID]
	if summary == "" && asset.ResponsibleUser != nil {
		summary = strings.TrimSpace(asset.ResponsibleUser.RealName)
		if summary == "" {
			summary = asset.ResponsibleUser.Username
		}
	} else if summary == "" && asset.ResponsibleDepartment != nil {
		summary = asset.ResponsibleDepartment.Name
	} else if summary == "" {
		summary = asset.ResponsibleStorageLocation
	}
	util.Success(c, IntangibleWithMeta{
		IntangibleAsset:   asset,
		IDStr:             strconv.FormatInt(asset.ID, 10),
		CategoryLabel:     getIntangibleCategoryLabel(asset.Category),
		StatusLabel:       getIntangibleStatusLabel(asset.Status),
		AssignmentSummary: summary,
		AvailableQuantity: asset.LicensedQuantity - asset.AssignedQuantity,
	})
}

// CreateIntangibleAssetRequest 创建无形资产请求
type CreateIntangibleAssetRequest struct {
	AssetNo             string  `json:"asset_no"`
	Category            string  `json:"category" binding:"required"`
	Name                string  `json:"name" binding:"required"`
	Version             string  `json:"version"`
	Description         string  `json:"description"`
	LicenseKey          string  `json:"license_key"`
	RegistrationNo      string  `json:"registration_no"`
	Registrar           string  `json:"registrar"`
	RegisteredDate      string  `json:"registered_date"`
	ExpiryDate          string  `json:"expiry_date"`
	LicensedQuantity    int     `json:"licensed_quantity"`
	AssignedQuantity    int     `json:"assigned_quantity"`
	Scope               string  `json:"scope"`
	PurchaseDate        string  `json:"purchase_date"`
	PurchasePrice       float64 `json:"purchase_price"`
	SupplierID          *int64  `json:"supplier_id"`
	Status              string  `json:"status"`
	ResponsibleUserID   *int64  `json:"responsible_user_id"`
	ResponsibleDeptID   *int64  `json:"responsible_dept_id"`
	AccountUsername     string  `json:"account_username"`
	AccountPassword     string  `json:"account_password"`
	AccountBalance      float64 `json:"account_balance"`
	BoundPhone          string  `json:"bound_phone"`
	BoundEmail          string  `json:"bound_email"`
	MembershipLevel     string  `json:"membership_level"`
	MembershipStartDate string  `json:"membership_start_date"`
	RemainingCredits    int     `json:"remaining_credits"`
	Remark              string  `json:"remark"`
}

// Create 创建无形资产
func (h *IntangibleAssetHandler) Create(c *gin.Context) {
	var req CreateIntangibleAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.AssignedQuantity < 0 || req.LicensedQuantity < 0 || req.AssignedQuantity > req.LicensedQuantity {
		util.BadRequest(c, "授权数量必须为非负数且已分配数量不能超过许可数量")
		return
	}

	// 检查资产编号唯一性
	var conflictCount int64
	model.DB.Unscoped().Model(&model.IntangibleAsset{}).
		Where("asset_no = ?", strings.TrimSpace(req.AssetNo)).
		Count(&conflictCount)
	if conflictCount > 0 {
		util.BadRequest(c, "资产编号已存在: "+req.AssetNo)
		return
	}

	// 验证分类
	validCategories := map[string]bool{
		"software_license": true,
		"patent":           true,
		"trademark":        true,
		"domain":           true,
		"copyright":        true,
		"account":          true,
		"membership":       true,
	}
	if !validCategories[req.Category] {
		util.BadRequest(c, "无效的无形资产分类: "+req.Category)
		return
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = IntangibleStatusIdle
	}

	asset := model.IntangibleAsset{
		ID:                util.GenerateID(),
		AssetNo:           strings.TrimSpace(req.AssetNo),
		Category:          req.Category,
		Name:              strings.TrimSpace(req.Name),
		Version:           strings.TrimSpace(req.Version),
		Description:       strings.TrimSpace(req.Description),
		LicenseKey:        strings.TrimSpace(req.LicenseKey),
		RegistrationNo:    strings.TrimSpace(req.RegistrationNo),
		Registrar:         strings.TrimSpace(req.Registrar),
		LicensedQuantity:  req.LicensedQuantity,
		AssignedQuantity:  req.AssignedQuantity,
		Scope:             strings.TrimSpace(req.Scope),
		PurchasePrice:     req.PurchasePrice,
		SupplierID:        req.SupplierID,
		Status:            status,
		ResponsibleUserID: req.ResponsibleUserID,
		ResponsibleDeptID: req.ResponsibleDeptID,
		AccountUsername:   strings.TrimSpace(req.AccountUsername),
		AccountBalance:    req.AccountBalance,
		BoundPhone:        strings.TrimSpace(req.BoundPhone),
		BoundEmail:        strings.TrimSpace(req.BoundEmail),
		MembershipLevel:   strings.TrimSpace(req.MembershipLevel),
		RemainingCredits:  req.RemainingCredits,
		Remark:            strings.TrimSpace(req.Remark),
	}

	// 解析日期
	if req.RegisteredDate != "" {
		if t, err := time.Parse("2006-01-02", req.RegisteredDate); err == nil {
			asset.RegisteredDate = &t
		}
	}
	if req.ExpiryDate != "" {
		if t, err := time.Parse("2006-01-02", req.ExpiryDate); err == nil {
			asset.ExpiryDate = &t
		}
	}
	if req.PurchaseDate != "" {
		if t, err := time.Parse("2006-01-02", req.PurchaseDate); err == nil {
			asset.PurchaseDate = &t
		}
	}

	// 密码加密
	if req.AccountPassword != "" {
		encrypted, err := util.EncryptAES(strings.TrimSpace(req.AccountPassword))
		if err != nil {
			util.InternalError(c, "密码加密失败")
			return
		}
		asset.AccountPassword = encrypted
	}
	// 会员开始日期
	if req.MembershipStartDate != "" {
		if t, err := time.Parse("2006-01-02", req.MembershipStartDate); err == nil {
			asset.MembershipStartDate = &t
		}
	}

	if err := model.DB.Create(&asset).Error; err != nil {
		util.InternalError(c, "创建无形资产失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "无形资产创建成功", asset)
}

func (h *IntangibleAssetHandler) CreateInboundWorkflow(c *gin.Context) {
	if !hasIntangibleManagePermission(c) {
		util.Forbidden(c, "无权限发起无形资产入库")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req CreateIntangibleAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Category) == "" || strings.TrimSpace(req.Name) == "" {
		util.BadRequest(c, "类别和名称不能为空")
		return
	}
	if _, ok := intangibleCategoryLabels[strings.TrimSpace(req.Category)]; !ok {
		util.BadRequest(c, "无效的无形资产分类")
		return
	}
	if assetNo := strings.TrimSpace(req.AssetNo); assetNo != "" {
		var count int64
		if err := model.DB.Unscoped().Model(&model.IntangibleAsset{}).Where("asset_no = ?", assetNo).Count(&count).Error; err != nil {
			util.InternalError(c, "检查资产编号失败: "+err.Error())
			return
		}
		if count > 0 {
			util.BadRequest(c, "资产编号已存在: "+assetNo)
			return
		}
	}
	if req.LicensedQuantity <= 0 {
		req.LicensedQuantity = 1
	}
	formData := model.FormData{
		"asset_no":              strings.TrimSpace(req.AssetNo),
		"category":              strings.TrimSpace(req.Category),
		"name":                  strings.TrimSpace(req.Name),
		"version":               strings.TrimSpace(req.Version),
		"description":           strings.TrimSpace(req.Description),
		"license_key":           strings.TrimSpace(req.LicenseKey),
		"registration_no":       strings.TrimSpace(req.RegistrationNo),
		"registrar":             strings.TrimSpace(req.Registrar),
		"registered_date":       strings.TrimSpace(req.RegisteredDate),
		"expiry_date":           strings.TrimSpace(req.ExpiryDate),
		"licensed_quantity":     req.LicensedQuantity,
		"scope":                 strings.TrimSpace(req.Scope),
		"purchase_date":         strings.TrimSpace(req.PurchaseDate),
		"purchase_price":        req.PurchasePrice,
		"supplier_id":           req.SupplierID,
		"account_username":      strings.TrimSpace(req.AccountUsername),
		"account_balance":       req.AccountBalance,
		"bound_phone":           strings.TrimSpace(req.BoundPhone),
		"bound_email":           strings.TrimSpace(req.BoundEmail),
		"membership_level":      strings.TrimSpace(req.MembershipLevel),
		"membership_start_date": strings.TrimSpace(req.MembershipStartDate),
		"remaining_credits":     req.RemainingCredits,
		"remark":                strings.TrimSpace(req.Remark),
	}
	if strings.TrimSpace(req.AccountPassword) != "" {
		encrypted, err := util.EncryptAES(strings.TrimSpace(req.AccountPassword))
		if err != nil {
			util.InternalError(c, "账号密码加密失败")
			return
		}
		formData["account_password_encrypted"] = encrypted
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeIntangible, model.BusinessTypeIntangibleInbound, 0, operatorID, formData, model.RolePurchase, "发起无形资产入库")
	if err != nil {
		util.InternalError(c, "创建入库流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "入库流程已提交", gin.H{"workflow_id": workflowID})
}

type IntangibleAssignWorkflowRequest struct {
	TargetUserID          util.FlexInt64 `json:"target_user_id"`
	TargetDepartmentID    util.FlexInt64 `json:"target_department_id"`
	TargetStorageLocation string         `json:"target_storage_location"`
	AssignedQuantity      int            `json:"assigned_quantity"`
	Remark                string         `json:"remark"`
}

func (h *IntangibleAssetHandler) AssignWorkflow(c *gin.Context) {
	if !hasIntangibleManagePermission(c) {
		util.Forbidden(c, "无权限发起无形资产授权")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效资产ID")
		return
	}
	var req IntangibleAssignWorkflowRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}
	qty := req.AssignedQuantity
	if qty <= 0 {
		util.BadRequest(c, "授权数量必须大于0")
		return
	}
	targetUserID := req.TargetUserID.Int64()
	targetDepartmentID := req.TargetDepartmentID.Int64()
	targetStorageLocation := strings.TrimSpace(req.TargetStorageLocation)
	targetCount := 0
	if targetUserID > 0 {
		targetCount++
	}
	if targetDepartmentID > 0 {
		targetCount++
	}
	if targetStorageLocation != "" {
		targetCount++
	}
	if targetCount != 1 {
		util.BadRequest(c, "授权必须且只能选择人员、部门或存放位置之一")
		return
	}
	var asset model.IntangibleAsset
	if operationErr := model.DB.First(&asset, assetID).Error; operationErr != nil {
		util.NotFound(c, "无形资产不存在")
		return
	}
	if asset.Status == IntangibleStatusDisposed || asset.Status == IntangibleStatusScrapped || asset.Status == IntangibleStatusExpired {
		util.BadRequest(c, "已到期或已注销资产不能授权")
		return
	}
	if asset.LicensedQuantity-asset.AssignedQuantity < qty {
		util.BadRequest(c, fmt.Sprintf("可授权数量不足，当前可用 %d", asset.LicensedQuantity-asset.AssignedQuantity))
		return
	}
	if operationErr := validateIntangibleTarget(targetUserID, targetDepartmentID, targetStorageLocation); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}
	if !enforceIntangibleTargetScope(c, targetUserID, targetDepartmentID, targetStorageLocation) {
		return
	}
	formData := model.FormData{
		"asset_id":                assetID,
		"target_user_id":          targetUserID,
		"target_department_id":    targetDepartmentID,
		"target_storage_location": targetStorageLocation,
		"assigned_quantity":       qty,
		"remark":                  strings.TrimSpace(req.Remark),
	}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeIntangible, model.BusinessTypeIntangibleAssign, assetID, operatorID, formData, model.RoleAssetAdmin, "发起无形资产授权")
	if err != nil {
		util.InternalError(c, "创建授权流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "授权流程已提交", gin.H{"workflow_id": workflowID})
}

func validateIntangibleTarget(userID, departmentID int64, storageLocation string) error {
	var count int64
	if userID > 0 {
		if err := model.DB.Model(&model.User{}).Where("id = ? AND status = ?", userID, model.UserStatusActive).Count(&count).Error; err != nil {
			return err
		}
	} else if departmentID > 0 {
		if err := model.DB.Model(&model.Department{}).Where("id = ?", departmentID).Count(&count).Error; err != nil {
			return err
		}
	} else {
		locations, err := model.LoadPersonnelStorageLocations()
		if err != nil {
			return err
		}
		for _, location := range locations {
			if location.Name == storageLocation {
				count = 1
				break
			}
		}
	}
	if count != 1 {
		return errors.New("授权去向不存在或不可用")
	}
	return nil
}

func enforceIntangibleTargetScope(c *gin.Context, userID, departmentID int64, storageLocation string) bool {
	switch {
	case userID > 0:
		var user model.User
		if err := model.DB.Select("id", "department_id").First(&user, userID).Error; err != nil {
			util.BadRequest(c, "目标用户不存在")
			return false
		}
		return enforceAssignableTargetUserScope(c, &user)
	case departmentID > 0:
		scopeIDs, scoped, err := resolveGeneralAssetScope(c)
		if err != nil {
			util.InternalError(c, "加载部门范围失败: "+err.Error())
			return false
		}
		if scoped && !containsDepartmentID(scopeIDs, departmentID) {
			util.Forbidden(c, "仅可选择被管理部门范围内的去向")
			return false
		}
	case storageLocation != "":
		return enforceAssignableLocationScope(c, storageLocation)
	}
	return true
}

func (h *IntangibleAssetHandler) ListAllocations(c *gin.Context) {
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效资产ID")
		return
	}
	rows, err := loadIntangibleActiveAssignments(model.DB, []int64{assetID})
	if err != nil {
		util.InternalError(c, "查询授权明细失败: "+err.Error())
		return
	}
	type allocationResponse struct {
		intangibleActiveAssignment
		TargetName string `json:"target_name"`
		TargetType string `json:"target_type"`
	}
	result := make([]allocationResponse, 0, len(rows))
	operatorID := middleware.GetCurrentUserID(c)
	manageAll := hasIntangibleManagePermission(c)
	for _, row := range rows {
		if !manageAll && (row.TargetUserID == nil || *row.TargetUserID != operatorID) {
			continue
		}
		response := allocationResponse{intangibleActiveAssignment: row}
		if row.TargetUserID != nil {
			response.TargetType = "user"
			var user model.User
			if model.DB.Select("username", "real_name").First(&user, *row.TargetUserID).Error == nil {
				response.TargetName = strings.TrimSpace(user.RealName)
				if response.TargetName == "" {
					response.TargetName = user.Username
				}
			}
		} else if row.TargetDepartmentID != nil {
			response.TargetType = "department"
			var department model.Department
			if model.DB.Select("name").First(&department, *row.TargetDepartmentID).Error == nil {
				response.TargetName = department.Name
			}
		} else {
			response.TargetType = "storage_location"
			response.TargetName = row.TargetStorageLocation
		}
		if strings.TrimSpace(response.TargetName) == "" {
			response.TargetType = "legacy"
			response.TargetName = "历史未标明去向"
		}
		result = append(result, response)
	}
	util.Success(c, result)
}

func (h *IntangibleAssetHandler) ReturnWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效资产ID")
		return
	}
	var req struct {
		AllocationItemID util.FlexInt64 `json:"allocation_item_id"`
		ReturnedQuantity int            `json:"returned_quantity"`
		Remark           string         `json:"remark"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.ReturnedQuantity <= 0 {
		util.BadRequest(c, "回收数量必须大于0")
		return
	}
	allocationItemID := req.AllocationItemID.Int64()
	if allocationItemID <= 0 {
		rows, operationErr := loadIntangibleActiveAssignments(model.DB, []int64{assetID})
		if operationErr != nil {
			util.InternalError(c, "查询授权明细失败: "+operationErr.Error())
			return
		}
		if len(rows) != 1 {
			util.BadRequest(c, "存在多条授权，请选择要回收的具体人员、部门或位置")
			return
		}
		allocationItemID = rows[0].ItemID
	}
	var allocation model.IntangibleOutboundOrderItem
	if operationErr := model.DB.First(&allocation, allocationItemID).Error; operationErr != nil || allocation.AssetID != assetID {
		util.BadRequest(c, "授权明细不存在")
		return
	}
	if req.ReturnedQuantity > allocation.AssignedQuantity-allocation.ReturnedQuantity {
		util.BadRequest(c, "回收数量超过该去向剩余授权数量")
		return
	}
	if !hasIntangibleManagePermission(c) {
		var order model.IntangibleOutboundOrder
		if operationErr := model.DB.First(&order, allocation.OrderID).Error; operationErr != nil || order.TargetUserID == nil || *order.TargetUserID != operatorID {
			util.Forbidden(c, "只能回收本人名下授权")
			return
		}
	}
	formData := model.FormData{"asset_id": assetID, "allocation_item_id": allocationItemID, "returned_quantity": req.ReturnedQuantity, "remark": strings.TrimSpace(req.Remark)}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeIntangible, model.BusinessTypeIntangibleReturn, assetID, operatorID, formData, model.RoleEmployee, "发起无形资产回收")
	if err != nil {
		util.InternalError(c, "创建回收流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "回收流程已提交", gin.H{"workflow_id": workflowID})
}

func (h *IntangibleAssetHandler) ScrapWorkflow(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效资产ID")
		return
	}
	var req struct {
		ScrapQuantity int    `json:"scrap_quantity"`
		Reason        string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	if !hasIntangibleManagePermission(c) {
		util.Forbidden(c, "无权限发起无形资产注销")
		return
	}
	var asset model.IntangibleAsset
	if operationErr := model.DB.First(&asset, assetID).Error; operationErr != nil {
		util.NotFound(c, "无形资产不存在")
		return
	}
	available := asset.LicensedQuantity - asset.AssignedQuantity
	if req.ScrapQuantity <= 0 {
		req.ScrapQuantity = available
	}
	if req.ScrapQuantity <= 0 || req.ScrapQuantity > available {
		util.BadRequest(c, fmt.Sprintf("注销数量超过未占用数量，当前可注销 %d", available))
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		util.BadRequest(c, "请填写注销原因")
		return
	}
	formData := model.FormData{"asset_id": assetID, "scrap_quantity": req.ScrapQuantity, "reason": strings.TrimSpace(req.Reason)}
	workflowID, err := createLifecycleWorkflow(model.AssetTypeIntangible, model.BusinessTypeIntangibleScrap, assetID, operatorID, formData, model.RoleEmployee, "发起无形资产注销")
	if err != nil {
		util.InternalError(c, "创建注销流程失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "注销流程已提交", gin.H{"workflow_id": workflowID})
}

// UpdateIntangibleAssetRequest 更新无形资产请求
type UpdateIntangibleAssetRequest struct {
	AssetNo             string   `json:"asset_no"`
	Category            string   `json:"category"`
	Name                string   `json:"name"`
	Version             string   `json:"version"`
	Description         string   `json:"description"`
	LicenseKey          string   `json:"license_key"`
	RegistrationNo      string   `json:"registration_no"`
	Registrar           string   `json:"registrar"`
	RegisteredDate      string   `json:"registered_date"`
	ExpiryDate          string   `json:"expiry_date"`
	LicensedQuantity    *int     `json:"licensed_quantity"`
	AssignedQuantity    *int     `json:"assigned_quantity"`
	Scope               string   `json:"scope"`
	PurchaseDate        string   `json:"purchase_date"`
	PurchasePrice       *float64 `json:"purchase_price"`
	SupplierID          *int64   `json:"supplier_id"`
	Status              string   `json:"status"`
	ResponsibleUserID   *int64   `json:"responsible_user_id"`
	ResponsibleDeptID   *int64   `json:"responsible_dept_id"`
	AccountUsername     string   `json:"account_username"`
	AccountPassword     string   `json:"account_password"`
	AccountBalance      *float64 `json:"account_balance"`
	BoundPhone          string   `json:"bound_phone"`
	BoundEmail          string   `json:"bound_email"`
	MembershipLevel     string   `json:"membership_level"`
	MembershipStartDate string   `json:"membership_start_date"`
	RemainingCredits    *int     `json:"remaining_credits"`
	Remark              string   `json:"remark"`
}

// Update 更新无形资产
func (h *IntangibleAssetHandler) Update(c *gin.Context) {
	if !hasIntangibleManagePermission(c) {
		util.Forbidden(c, "无权限更新无形资产")
		return
	}
	id := c.Param("id")

	var asset model.IntangibleAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		util.NotFound(c, "无形资产不存在")
		return
	}

	var req UpdateIntangibleAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	licensedQuantity := asset.LicensedQuantity
	assignedQuantity := asset.AssignedQuantity
	if req.LicensedQuantity != nil {
		licensedQuantity = *req.LicensedQuantity
	}
	if req.AssignedQuantity != nil {
		assignedQuantity = *req.AssignedQuantity
	}
	if assignedQuantity < 0 || licensedQuantity < 0 || assignedQuantity > licensedQuantity {
		util.BadRequest(c, "授权数量必须为非负数且已分配数量不能超过许可数量")
		return
	}

	updates := map[string]interface{}{}

	if assetNo := strings.TrimSpace(req.AssetNo); assetNo != "" {
		if assetNo != strings.TrimSpace(asset.AssetNo) {
			var conflictCount int64
			model.DB.Unscoped().Model(&model.IntangibleAsset{}).
				Where("asset_no = ? AND id <> ?", assetNo, asset.ID).
				Count(&conflictCount)
			if conflictCount > 0 {
				util.BadRequest(c, "资产编号已存在: "+assetNo)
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
	if req.Version != "" {
		updates["version"] = req.Version
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.LicenseKey != "" {
		updates["license_key"] = req.LicenseKey
	}
	if req.RegistrationNo != "" {
		updates["registration_no"] = req.RegistrationNo
	}
	if req.Registrar != "" {
		updates["registrar"] = req.Registrar
	}
	if req.Scope != "" {
		updates["scope"] = req.Scope
	}
	// 状态、责任去向和授权数量只能由授权、回收、到期及注销流程维护。
	if req.Remark != "" {
		updates["remark"] = req.Remark
	}
	if req.PurchasePrice != nil {
		updates["purchase_price"] = *req.PurchasePrice
	}
	if req.SupplierID != nil {
		updates["supplier_id"] = req.SupplierID
	}
	if req.LicensedQuantity != nil {
		updates["licensed_quantity"] = *req.LicensedQuantity
	}
	if req.AssignedQuantity != nil {
		updates["assigned_quantity"] = *req.AssignedQuantity
	}

	// 解析日期字段
	if registeredDateStr := strings.TrimSpace(req.RegisteredDate); registeredDateStr != "" {
		if t, err := time.Parse("2006-01-02", registeredDateStr); err == nil {
			updates["registered_date"] = &t
		}
	}
	if expiryDateStr := strings.TrimSpace(req.ExpiryDate); expiryDateStr != "" {
		if t, err := time.Parse("2006-01-02", expiryDateStr); err == nil {
			updates["expiry_date"] = &t
		}
	}
	if purchaseDateStr := strings.TrimSpace(req.PurchaseDate); purchaseDateStr != "" {
		if t, err := time.Parse("2006-01-02", purchaseDateStr); err == nil {
			updates["purchase_date"] = &t
		}
	}

	if req.AccountUsername != "" {
		updates["account_username"] = req.AccountUsername
	}
	if req.AccountPassword != "" {
		encrypted, err := util.EncryptAES(req.AccountPassword)
		if err != nil {
			util.InternalError(c, "密码加密失败")
			return
		}
		updates["account_password"] = encrypted
	}
	if req.AccountBalance != nil {
		updates["account_balance"] = *req.AccountBalance
	}
	if req.BoundPhone != "" {
		updates["bound_phone"] = req.BoundPhone
	}
	if req.BoundEmail != "" {
		updates["bound_email"] = req.BoundEmail
	}
	if req.MembershipLevel != "" {
		updates["membership_level"] = req.MembershipLevel
	}
	if req.RemainingCredits != nil {
		updates["remaining_credits"] = *req.RemainingCredits
	}
	if membershipStartStr := strings.TrimSpace(req.MembershipStartDate); membershipStartStr != "" {
		if t, err := time.Parse("2006-01-02", membershipStartStr); err == nil {
			updates["membership_start_date"] = &t
		}
	}

	if len(updates) == 0 {
		util.SuccessWithMessage(c, "无形资产更新成功", asset)
		return
	}

	if err := model.DB.Model(&asset).Updates(updates).Error; err != nil {
		util.InternalError(c, "更新无形资产失败: "+err.Error())
		return
	}

	var updated model.IntangibleAsset
	model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&updated, asset.ID)

	util.SuccessWithMessage(c, "无形资产更新成功", updated)
}

// Delete 软删除无形资产
func (h *IntangibleAssetHandler) Delete(c *gin.Context) {
	id := c.Param("id")

	var asset model.IntangibleAsset
	if err := model.DB.First(&asset, id).Error; err != nil {
		util.NotFound(c, "无形资产不存在")
		return
	}

	if err := model.DB.Delete(&asset).Error; err != nil {
		util.InternalError(c, "删除无形资产失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "无形资产删除成功", nil)
}

// ListPage 无形资产页面
func (h *IntangibleAssetHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	username, _ := c.Get("username")
	roleValue, _ := c.Get("role")
	role, _ := roleValue.(string)
	roles := middleware.GetCurrentRoles(c)
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "intangible_assets.html", gin.H{
		"title":      util.TitleWithSystemName("无形资产"),
		"page_title": "无形资产",
		"user":       user,
		"username":   username,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"roles_csv":  rolesStr,
	})
}

// GetExpiringSoon 获取即将到期的无形资产列表（用于仪表盘提醒）
func (h *IntangibleAssetHandler) GetExpiringSoon(c *gin.Context) {
	daysStr := c.DefaultQuery("days", "90")
	days, err := strconv.Atoi(daysStr)
	if err != nil || days <= 0 {
		days = 90
	}
	if days > 365 {
		days = 365
	}

	now := time.Now()
	upper := now.AddDate(0, 0, days)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.IntangibleAsset{}).
		Where("expiry_date IS NOT NULL AND expiry_date BETWEEN ? AND ? AND status <> ?", now, upper, IntangibleStatusScrapped)

	var total int64
	query.Count(&total)

	var assets []model.IntangibleAsset
	query.
		Preload("ResponsibleUser").
		Preload("ResponsibleDepartment").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("expiry_date ASC").
		Find(&assets)

	type ExpiringAsset struct {
		model.IntangibleAsset
		IDStr         string `json:"id_str"`
		CategoryLabel string `json:"category_label"`
		StatusLabel   string `json:"status_label"`
		DaysRemaining int    `json:"days_remaining"`
	}

	response := make([]ExpiringAsset, len(assets))
	for i, a := range assets {
		daysRemaining := int(math.Ceil(a.ExpiryDate.Sub(now).Hours() / 24))
		if daysRemaining < 0 {
			daysRemaining = 0
		}
		response[i] = ExpiringAsset{
			IntangibleAsset: a,
			IDStr:           strconv.FormatInt(a.ID, 10),
			CategoryLabel:   getIntangibleCategoryLabel(a.Category),
			StatusLabel:     getIntangibleStatusLabel(a.Status),
			DaysRemaining:   daysRemaining,
		}
	}

	util.SuccessPage(c, response, total, page, pageSize)
}
