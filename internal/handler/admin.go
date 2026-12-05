package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// AdminHandler 管理面板处理器
type AdminHandler struct{}

// KnowledgeBasePage 知识库管理页面
func (h *AdminHandler) KnowledgeBasePage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "admin_knowledge_base.html", gin.H{
		"title":      util.TitleWithSystemName("知识库"),
		"page_title": "知识库管理",
		"user":       user,
		"role":       role,
	})
}

// ListKnowledgeBase 获取知识库列表
func (h *AdminHandler) ListKnowledgeBase(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	if keyword != "" {
		entries, err := model.SearchKnowledgeBase(keyword)
		if err != nil {
			util.InternalError(c, "搜索知识库失败: "+err.Error())
			return
		}
		util.Success(c, entries)
		return
	}
	entries, err := model.LoadKnowledgeBase()
	if err != nil {
		util.InternalError(c, "加载知识库失败: "+err.Error())
		return
	}
	util.Success(c, entries)
}

// UpsertKnowledgeBase 创建/更新知识库条目
func (h *AdminHandler) UpsertKnowledgeBase(c *gin.Context) {
	var req struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		Content string `json:"content"`
		Tags    string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Content) == "" {
		util.BadRequest(c, "标题与内容不能为空")
		return
	}
	if paramID, err := util.ParseIDParam(c, "id"); err == nil && paramID > 0 {
		req.ID = paramID
	}
	entry := model.KnowledgeBaseEntry{
		ID:      req.ID,
		Title:   req.Title,
		Content: req.Content,
		Tags:    req.Tags,
	}
	result, err := model.UpsertKnowledgeBaseEntry(entry)
	if err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}
	// 同步到向量数据库
	service.SyncSingleKnowledgeEntry(c.Request.Context(), result)
	util.Success(c, result)
}

// DeleteKnowledgeBase 删除知识库条目
func (h *AdminHandler) DeleteKnowledgeBase(c *gin.Context) {
	id, err := util.ParseIDParam(c, "id")
	if err != nil || id <= 0 {
		util.BadRequest(c, "参数错误")
		return
	}
	if err := model.DeleteKnowledgeBaseEntry(id); err != nil {
		util.InternalError(c, "删除失败: "+err.Error())
		return
	}
	// 从向量数据库删除
	service.DeleteKnowledgeEntryFromVector(c.Request.Context(), id)
	util.Success(c, gin.H{"id": id})
}

// RefreshKnowledgeBaseEmbeddings 重新生成知识库向量
func (h *AdminHandler) RefreshKnowledgeBaseEmbeddings(c *gin.Context) {
	updated, err := service.RefreshKnowledgeBaseEmbeddings(c.Request.Context())
	if err != nil {
		util.InternalError(c, "刷新失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "已刷新", gin.H{"updated": updated})
}

// GetPrintAssetChangeTemplate 获取资产变更表模板
func (h *AdminHandler) GetPrintAssetChangeTemplate(c *gin.Context) {
	if !hasPrintPermission(c) {
		util.Forbidden(c, "无权限访问打印功能")
		return
	}
	fields := make([]string, 0, len(assetChangeCompareKeys))
	fields = append(fields, assetChangeCompareKeys...)
	util.Success(c, gin.H{
		"template": gin.H{"fields": fields},
		"options":  assetChangeCompareFieldOptions(),
	})
}

// UpdatePrintAssetChangeTemplate 保存资产变更表模板
func (h *AdminHandler) UpdatePrintAssetChangeTemplate(c *gin.Context) {
	util.SuccessWithMessage(c, "资产变更表已复用资产导出字段，无需单独模板配置", gin.H{
		"template": gin.H{"fields": assetChangeCompareKeys},
		"options":  assetChangeCompareFieldOptions(),
	})
}

// GetRoleLabels 获取角色标签
func (h *AdminHandler) GetRoleLabels(c *gin.Context) {
	labels := model.SpecialRoleLabels()
	util.Success(c, labels)
}

// UpdateRoleLabels 更新角色标签
func (h *AdminHandler) UpdateRoleLabels(c *gin.Context) {
	var req RoleLabelsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	updated, err := model.UpdateRoleLabels(req.Labels)
	if err != nil {
		util.InternalError(c, "保存角色标签失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeRoleLabel,
		"role",
		"labels",
		"角色标签",
		"更新角色标签",
		gin.H{"labels": updated},
	)

	util.SuccessWithMessage(c, "角色标签已更新", updated)
}

// PrintLabelTemplatePage 打印模板设置页面
func (h *AdminHandler) PrintLabelTemplatePage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "admin_print_settings.html", gin.H{
		"title":      util.TitleWithSystemName("打印设置"),
		"page_title": "打印设置",
		"user":       user,
		"role":       role,
	})
}

// GetPrintLabelTemplate 获取打印模板配置
func (h *AdminHandler) GetPrintLabelTemplate(c *gin.Context) {
	var tpl model.LabelTemplateSetting
	if err := model.GetJSONSetting(model.SettingPrintLabelTemplate, &tpl); err != nil {
		util.InternalError(c, "读取打印模板失败: "+err.Error())
		return
	}
	if model.IsLegacyLabelTemplate(tpl) {
		tpl = model.DefaultLabelTemplate()
	}
	tpl = model.NormalizeLabelTemplateWithDefaults(tpl, model.LabelDefaultPage)
	util.Success(c, gin.H{
		"template": tpl,
		"options":  model.LabelFieldOptions,
	})
}

// GetPrintAcceptanceCapitalizationTemplate 获取验收转固打印模板配置
func (h *AdminHandler) GetPrintAcceptanceCapitalizationTemplate(c *gin.Context) {
	var tpl model.LabelTemplateSetting
	if err := model.GetJSONSetting(model.SettingPrintAcceptanceCapitalizationTemplate, &tpl); err != nil {
		util.InternalError(c, "读取验收转固模板失败: "+err.Error())
		return
	}
	if tpl.Grid.Rows <= 0 || tpl.Grid.Cols <= 0 || len(tpl.Grid.Cells) == 0 || model.IsLegacyAcceptanceCapitalizationTemplate(tpl) {
		tpl = model.DefaultAcceptanceCapitalizationTemplate()
	}
	tpl = model.NormalizeLabelTemplateWithDefaults(tpl, model.AcceptanceDefaultPage)
	util.Success(c, gin.H{
		"template": tpl,
		"options":  model.AcceptanceCapitalizationFieldOptions,
	})
}

// GetPrintAssetOutboundTemplate 获取固定资产出库模板配置
func (h *AdminHandler) GetPrintAssetOutboundTemplate(c *gin.Context) {
	var tpl model.LabelTemplateSetting
	if err := model.GetJSONSetting(model.SettingPrintAssetOutboundTemplate, &tpl); err != nil {
		util.InternalError(c, "读取固定资产出库模板失败: "+err.Error())
		return
	}
	if tpl.Grid.Rows <= 0 || tpl.Grid.Cols <= 0 || len(tpl.Grid.Cells) == 0 || model.IsLegacyAssetOutboundTemplate(tpl) {
		tpl = model.DefaultAssetOutboundTemplate()
	}
	tpl = model.NormalizeLabelTemplateWithDefaults(tpl, model.AcceptanceDefaultPage)
	util.Success(c, gin.H{
		"template": tpl,
		"options":  model.AssetOutboundFieldOptions,
	})
}

// UpdatePrintLabelTemplate 更新打印模板配置
func (h *AdminHandler) UpdatePrintLabelTemplate(c *gin.Context) {
	var req model.LabelTemplateSetting
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	req = model.NormalizeLabelTemplateWithDefaults(req, model.LabelDefaultPage)
	if req.Grid.Rows <= 0 || req.Grid.Cols <= 0 {
		util.BadRequest(c, "请至少保留一行一列")
		return
	}
	hasContent := false
	for r := 0; r < req.Grid.Rows && !hasContent; r++ {
		for c := 0; c < req.Grid.Cols; c++ {
			cell := req.Grid.Cells[r][c]
			if cell.Hidden || cell.Type == "empty" {
				continue
			}
			hasContent = true
			break
		}
	}
	if !hasContent {
		util.BadRequest(c, "请至少添加一个单元格内容")
		return
	}

	if err := model.SetJSONSetting(model.SettingPrintLabelTemplate, req); err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "保存成功", gin.H{"template": req})
}

// UpdatePrintAcceptanceCapitalizationTemplate 更新验收转固模板配置
func (h *AdminHandler) UpdatePrintAcceptanceCapitalizationTemplate(c *gin.Context) {
	var req model.LabelTemplateSetting
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	req = model.NormalizeLabelTemplateWithDefaults(req, model.AcceptanceDefaultPage)
	if req.Grid.Rows <= 0 || req.Grid.Cols <= 0 {
		util.BadRequest(c, "请至少保留一行一列")
		return
	}
	hasContent := false
	for r := 0; r < req.Grid.Rows && !hasContent; r++ {
		for c := 0; c < req.Grid.Cols; c++ {
			cell := req.Grid.Cells[r][c]
			if cell.Hidden || cell.Type == "empty" {
				continue
			}
			hasContent = true
			break
		}
	}
	if !hasContent {
		util.BadRequest(c, "请至少添加一个单元格内容")
		return
	}

	if err := model.SetJSONSetting(model.SettingPrintAcceptanceCapitalizationTemplate, req); err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "保存成功", gin.H{"template": req})
}

// UpdatePrintAssetOutboundTemplate 更新固定资产出库模板配置
func (h *AdminHandler) UpdatePrintAssetOutboundTemplate(c *gin.Context) {
	var req model.LabelTemplateSetting
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	req = model.NormalizeLabelTemplateWithDefaults(req, model.AcceptanceDefaultPage)
	if req.Grid.Rows <= 0 || req.Grid.Cols <= 0 {
		util.BadRequest(c, "请至少保留一行一列")
		return
	}
	hasContent := false
	for r := 0; r < req.Grid.Rows && !hasContent; r++ {
		for c := 0; c < req.Grid.Cols; c++ {
			cell := req.Grid.Cells[r][c]
			if cell.Hidden || cell.Type == "empty" {
				continue
			}
			hasContent = true
			break
		}
	}
	if !hasContent {
		util.BadRequest(c, "请至少添加一个单元格内容")
		return
	}

	if err := model.SetJSONSetting(model.SettingPrintAssetOutboundTemplate, req); err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "保存成功", gin.H{"template": req})
}

// RestoreDefaultAcceptanceCapitalizationTemplate restores the default acceptance capitalization template
func (h *AdminHandler) RestoreDefaultAcceptanceCapitalizationTemplate(c *gin.Context) {
	defaultTemplate := model.DefaultAcceptanceCapitalizationTemplate()

	if err := model.SetJSONSetting(model.SettingPrintAcceptanceCapitalizationTemplate, defaultTemplate); err != nil {
		util.InternalError(c, "Failed to restore default template: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "Default template restored successfully", gin.H{"template": defaultTemplate})
}

type ServerSettingsResponse struct {
	BaseURL        string `json:"base_url"`
	WeComAutoLogin bool   `json:"wecom_auto_login"`
	WeComOAuth     bool   `json:"wecom_oauth_login"`
	PasswordEnable bool   `json:"password_enabled"`
	WeComWebLogin  bool   `json:"wecom_web_login"`
	SystemName     string `json:"system_name,omitempty"`
}

type UpdateServerSettingsRequest struct {
	BaseURL        string `json:"base_url" binding:"required"`
	WeComAutoLogin *bool  `json:"wecom_auto_login"`
	WeComOAuth     *bool  `json:"wecom_oauth_login"`
	PasswordEnable *bool  `json:"password_enabled"`
	WeComWebLogin  *bool  `json:"wecom_web_login"`
	SystemName     string `json:"system_name"`
}

type DatabaseSettingsResponse struct {
	Mode             string     `json:"mode"`
	SQLiteFile       string     `json:"sqlite_file"`
	PostgresHost     string     `json:"postgres_host"`
	PostgresPort     int        `json:"postgres_port"`
	PostgresUsername string     `json:"postgres_username"`
	PostgresPassword string     `json:"postgres_password"`
	PostgresDatabase string     `json:"postgres_database"`
	LastLatencyMS    float64    `json:"last_latency_ms"`
	LastLatencyAt    *time.Time `json:"last_latency_at"`
	CurrentLatencyMS float64    `json:"current_latency_ms"`
	ActiveMode       string     `json:"active_mode"`
	NeedsRestart     bool       `json:"needs_restart"`
	Message          string     `json:"message,omitempty"`
}

type UpdateDatabaseSettingsRequest struct {
	Mode             string `json:"mode" binding:"required"`
	SQLiteFile       string `json:"sqlite_file"`
	PostgresHost     string `json:"postgres_host"`
	PostgresPort     int    `json:"postgres_port"`
	PostgresUsername string `json:"postgres_username"`
	PostgresPassword string `json:"postgres_password"`
	PostgresDatabase string `json:"postgres_database"`
}

type PermissionSettingsResponse struct {
	GuestViewAssetDetail         bool     `json:"guest_view_asset_detail"`
	AssetEditUserIDs             []string `json:"asset_edit_user_ids"`
	AssetEditRoles               []string `json:"asset_edit_roles"`
	AssetDeleteRoles             []string `json:"asset_delete_roles"`
	DashboardRedirectScope       string   `json:"dashboard_redirect_scope"`
	FinanceTrendScope            string   `json:"finance_trend_scope"`
	DashboardFinanceTrendRoles   []string `json:"dashboard_finance_trend_roles"`
	DashboardDepartmentCostRoles []string `json:"dashboard_department_cost_roles"`
	DashboardRecordRoles         []string `json:"dashboard_record_roles"`
	AssignableUserScope          string   `json:"assignable_user_scope"`
	IdleTimeoutMinutes           int      `json:"idle_timeout_minutes"`
	AssignRoles                  []string `json:"assign_roles"`
	ExportRoles                  []string `json:"export_roles"`
	ImportRoles                  []string `json:"import_roles"`
	SupplierManageRoles          []string `json:"supplier_manage_roles"`
	PrintRoles                   []string `json:"print_roles"`
	RepairHandleRoles            []string `json:"repair_handle_roles"`
	ReturnApproveRoles           []string `json:"return_approve_roles"`
}

type UpdatePermissionSettingsRequest struct {
	GuestViewAssetDetail         *bool              `json:"guest_view_asset_detail"`
	AssetEditUserIDs             FlexibleStringList `json:"asset_edit_user_ids"`
	AssetEditRoles               FlexibleStringList `json:"asset_edit_roles"`
	AssetDeleteRoles             FlexibleStringList `json:"asset_delete_roles"`
	DashboardRedirectScope       *string            `json:"dashboard_redirect_scope"`
	FinanceTrendScope            *string            `json:"finance_trend_scope"`
	DashboardFinanceTrendRoles   FlexibleStringList `json:"dashboard_finance_trend_roles"`
	DashboardDepartmentCostRoles FlexibleStringList `json:"dashboard_department_cost_roles"`
	DashboardRecordRoles         FlexibleStringList `json:"dashboard_record_roles"`
	AssignableUserScope          *string            `json:"assignable_user_scope"`
	IdleTimeoutMinutes           *int               `json:"idle_timeout_minutes"`
	AssignRoles                  FlexibleStringList `json:"assign_roles"`
	ExportRoles                  FlexibleStringList `json:"export_roles"`
	ImportRoles                  FlexibleStringList `json:"import_roles"`
	SupplierManageRoles          FlexibleStringList `json:"supplier_manage_roles"`
	PrintRoles                   FlexibleStringList `json:"print_roles"`
	RepairHandleRoles            FlexibleStringList `json:"repair_handle_roles"`
	ReturnApproveRoles           FlexibleStringList `json:"return_approve_roles"`
}

// CreateCategoryRequest 创建类别请求
type CreateCategoryRequest struct {
	Label       string `json:"label" binding:"required"`
	Value       string `json:"value" binding:"required"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
	SortOrder   *int   `json:"sort_order"`
}

// UpdateCategoryRequest 更新类别请求
type UpdateCategoryRequest struct {
	Label       string `json:"label" binding:"required"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
	SortOrder   *int   `json:"sort_order"`
}

// NotificationSettingRequest 待办通知配置请求
type NotificationSettingRequest struct {
	Name            string   `json:"name" binding:"required"`
	TriggerType     string   `json:"trigger_type" binding:"required"`
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"interval_minutes"`
	OverdueMinutes  int      `json:"overdue_minutes"`
	TargetRoles     []string `json:"target_roles"`
	TargetUserIDs   []int64  `json:"target_user_ids"`
	WebhookURL      string   `json:"webhook_url"`
}

// NotificationSettingResponse 响应结构
type NotificationSettingResponse struct {
	ID              int64       `json:"id"`
	Name            string      `json:"name"`
	TriggerType     string      `json:"trigger_type"`
	Enabled         bool        `json:"enabled"`
	IntervalMinutes int         `json:"interval_minutes"`
	OverdueMinutes  int         `json:"overdue_minutes"`
	TargetRoles     []string    `json:"target_roles"`
	TargetUserIDs   []int64     `json:"target_user_ids"`
	WebhookURL      string      `json:"webhook_url"`
	LastRunAt       *time.Time  `json:"last_run_at"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	TargetUsers     []UserBasic `json:"target_users"`
}

// UserBasic 精简用户信息
type UserBasic struct {
	ID         int64  `json:"id"`
	RealName   string `json:"real_name"`
	Username   string `json:"username"`
	Department string `json:"department"`
}

var allowedNotificationTriggerTypes = []string{
	model.TodoTriggerOverdue,
	model.TodoTriggerInventoryOverdue,
	model.TodoTriggerInventoryAssigned,
}

var triggerTypeLabels = map[string]string{
	model.TodoTriggerImmediate:               "即时提醒",
	model.TodoTriggerOverdue:                 "逾期提醒",
	model.TodoTriggerWarrantyExpiring:        "质保到期提醒",
	model.TodoTriggerPurchaseEntryAssetAdmin: "采购入库-资产接收提醒",
	model.TodoTriggerPurchaseEntryITEngineer: "采购入库-IT确认提醒",
	model.TodoTriggerPurchaseEntryFinance:    "采购入库-财务建卡提醒",
	model.TodoTriggerScrapITEngineer:         "报废-IT评估提醒",
	model.TodoTriggerScrapAssetAdmin:         "报废-资产管理员提醒",
	model.TodoTriggerScrapFinance:            "报废-财务确认提醒",
	model.TodoTriggerScrapPurchase:           "报废-采购处理提醒",
	model.TodoTriggerRepairCreated:           "维修申请提醒",
	model.TodoTriggerUpgradeCreated:          "扩容申请提醒",
	model.TodoTriggerAssetAssigned:           "资产分配提醒",
	model.TodoTriggerAssetReceiveConfirmed:   "资产领用确认提醒",
	model.TodoTriggerAssetReceiveCanceled:    "资产领用取消提醒",
	model.TodoTriggerAssetReturnCreated:      "资产回收提醒",
	model.TodoTriggerTransferCompleted:       "资产转移完成提醒",
	model.TodoTriggerPurchaseEntryCompleted:  "采购入库完成提醒",
	model.TodoTriggerInventoryOverdue:        "盘点任务逾期提醒",
	model.TodoTriggerInventoryAssigned:       "盘点任务下发提醒",
}

// ListCategories 获取资产类别列表
func (h *AdminHandler) ListCategories(c *gin.Context) {
	var categories []model.AssetCategory
	model.DB.Order("sort_order ASC, id ASC").Find(&categories)
	util.Success(c, categories)
}

// CreateCategory 新增资产类别
func (h *AdminHandler) CreateCategory(c *gin.Context) {
	var req CreateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	label := strings.TrimSpace(req.Label)
	value := normalizeCategoryValue(req.Value)
	if label == "" || value == "" {
		util.BadRequest(c, "显示名称和值不能为空")
		return
	}

	if categoryValueExists(value, 0) {
		util.BadRequest(c, "Value 已存在，请使用其他值")
		return
	}

	sortOrder := 100
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}

	category := model.AssetCategory{
		Label:       label,
		Value:       value,
		Description: strings.TrimSpace(req.Description),
		Scope:       strings.TrimSpace(req.Scope),
		SortOrder:   sortOrder,
	}

	if err := model.DB.Create(&category).Error; err != nil {
		util.InternalError(c, "创建类别失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "创建成功", category)
}

// UpdateCategory 更新资产类别
func (h *AdminHandler) UpdateCategory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的类别ID")
		return
	}

	var req UpdateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	var category model.AssetCategory
	if err := model.DB.First(&category, id).Error; err != nil {
		util.NotFound(c, "类别不存在")
		return
	}

	label := strings.TrimSpace(req.Label)
	if label == "" {
		util.BadRequest(c, "显示名称不能为空")
		return
	}

	if !category.BuiltIn {
		value := strings.TrimSpace(req.Value)
		if value != "" {
			normalized := normalizeCategoryValue(value)
			if normalized == "" {
				util.BadRequest(c, "Value 不合法")
				return
			}
			if normalized != category.Value && categoryValueExists(normalized, category.ID) {
				util.BadRequest(c, "Value 已存在，请使用其他值")
				return
			}
			category.Value = normalized
		}
	} else if strings.TrimSpace(req.Value) != "" && normalizeCategoryValue(req.Value) != category.Value {
		util.BadRequest(c, "内置类别不允许修改 Value")
		return
	}

	category.Label = label
	category.Description = strings.TrimSpace(req.Description)
	category.Scope = strings.TrimSpace(req.Scope)
	if req.SortOrder != nil {
		category.SortOrder = *req.SortOrder
	}

	if err := model.DB.Save(&category).Error; err != nil {
		util.InternalError(c, "更新类别失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "更新成功", category)
}

// DeleteCategory 删除资产类别
func (h *AdminHandler) DeleteCategory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的类别ID")
		return
	}

	var category model.AssetCategory
	if err := model.DB.First(&category, id).Error; err != nil {
		util.NotFound(c, "类别不存在")
		return
	}

	if category.BuiltIn {
		util.BadRequest(c, "内置类别不允许删除")
		return
	}

	if err := model.DB.Delete(&category).Error; err != nil {
		util.InternalError(c, "删除类别失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "删除成功", gin.H{"id": id})
}

// NewAdminHandler 创建管理面板处理器
func NewAdminHandler() *AdminHandler {
	return &AdminHandler{}
}

func (h *AdminHandler) GetServerSettings(c *gin.Context) {
	baseURL, err := model.GetSettingValue("server.base_url")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		cfg := config.GetConfig()
		baseURL = strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
	}
	autoLoginVal, err := model.GetSettingValue("wecom.auto_login")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	autoLoginVal = strings.TrimSpace(strings.ToLower(autoLoginVal))
	autoLogin := autoLoginVal == "1" || autoLoginVal == "true" || autoLoginVal == "yes" || autoLoginVal == "on"

	wecomOAuth := true
	if oauthVal, err := model.GetSettingValue("wecom.oauth_login"); err == nil && strings.TrimSpace(oauthVal) != "" {
		v := strings.TrimSpace(strings.ToLower(oauthVal))
		wecomOAuth = v == "1" || v == "true" || v == "yes" || v == "on" || v == "enabled"
	}

	passwordEnabled := true
	if pwdVal, err := model.GetSettingValue("auth.password_enabled"); err == nil && strings.TrimSpace(pwdVal) != "" {
		v := strings.TrimSpace(strings.ToLower(pwdVal))
		passwordEnabled = v == "1" || v == "true" || v == "yes" || v == "on" || v == "enabled"
	}
	wecomWebLogin := true
	if webVal, err := model.GetSettingValue("wecom.web_login"); err == nil && strings.TrimSpace(webVal) != "" {
		v := strings.TrimSpace(strings.ToLower(webVal))
		wecomWebLogin = v == "1" || v == "true" || v == "yes" || v == "on" || v == "enabled"
	}

	util.Success(c, ServerSettingsResponse{
		BaseURL:        strings.TrimRight(baseURL, "/"),
		WeComAutoLogin: autoLogin,
		WeComOAuth:     wecomOAuth,
		PasswordEnable: passwordEnabled,
		WeComWebLogin:  wecomWebLogin,
		SystemName:     util.GetSystemName(),
	})
}

func (h *AdminHandler) GetDatabaseSettings(c *gin.Context) {
	cfg := config.GetConfig()
	settings, err := model.LoadDatabaseSettings()
	if err != nil {
		util.InternalError(c, "获取数据库配置失败: "+err.Error())
		return
	}
	activeMode := strings.ToLower(cfg.Database.Type)
	resp := DatabaseSettingsResponse{
		Mode:       "sqlite",
		SQLiteFile: strings.TrimSpace(cfg.Database.SQLiteFile),
		ActiveMode: activeMode,
	}
	if settings != nil {
		resp.Mode = settings.Mode
		resp.SQLiteFile = settings.SQLiteFile
		resp.PostgresHost = settings.PostgresHost
		resp.PostgresPort = settings.PostgresPort
		resp.PostgresUsername = settings.PostgresUsername
		if settings.PostgresPassword != "" {
			resp.PostgresPassword = "****"
		}
		resp.PostgresDatabase = settings.PostgresDatabase
		resp.LastLatencyMS = settings.LastLatencyMS
		resp.LastLatencyAt = settings.LastLatencyAt
	}
	if strings.EqualFold(resp.Mode, "postgresql") && resp.PostgresHost != "" {
		targetCfg := cfg.Database
		targetCfg.Type = "postgresql"
		targetCfg.Host = resp.PostgresHost
		targetCfg.Port = resp.PostgresPort
		targetCfg.Username = resp.PostgresUsername
		targetCfg.Password = resp.PostgresPassword
		targetCfg.Database = resp.PostgresDatabase
		if testDB, err := model.OpenDatabase(&targetCfg); err == nil {
			if latency, err := model.MeasureDBLatency(testDB); err == nil {
				resp.CurrentLatencyMS = latency
			}
			_ = model.CloseDatabase(testDB)
		}
	}
	resp.NeedsRestart = !strings.EqualFold(resp.Mode, activeMode)
	util.Success(c, resp)
}

func (h *AdminHandler) UpdateDatabaseSettings(c *gin.Context) {
	var req UpdateDatabaseSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	cfg := config.GetConfig()
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "sqlite"
	}
	now := time.Now()
	settings := &model.DatabaseSettings{
		Mode:       mode,
		SQLiteFile: strings.TrimSpace(req.SQLiteFile),
	}
	if settings.SQLiteFile == "" {
		settings.SQLiteFile = cfg.Database.SQLiteFile
	}
	resp := DatabaseSettingsResponse{
		Mode:       settings.Mode,
		SQLiteFile: settings.SQLiteFile,
		ActiveMode: strings.ToLower(cfg.Database.Type),
	}
	var detail gin.H
	switch mode {
	case "sqlite":
		settings.PostgresHost = ""
		settings.PostgresPort = 0
		settings.PostgresUsername = ""
		settings.PostgresPassword = ""
		settings.PostgresDatabase = ""
		settings.LastLatencyMS = 0
		settings.LastLatencyAt = nil
	default:
		settings.Mode = "postgresql"
		settings.PostgresHost = strings.TrimSpace(req.PostgresHost)
		settings.PostgresUsername = strings.TrimSpace(req.PostgresUsername)
		settings.PostgresPassword = req.PostgresPassword
		settings.PostgresDatabase = strings.TrimSpace(req.PostgresDatabase)
		settings.PostgresPort = req.PostgresPort
		if settings.PostgresPort == 0 {
			settings.PostgresPort = 5432
		}
		if settings.PostgresHost == "" || settings.PostgresUsername == "" || settings.PostgresDatabase == "" {
			util.BadRequest(c, "PostgreSQL 配置不完整")
			return
		}
		targetCfg := cfg.Database
		targetCfg.Type = "postgresql"
		targetCfg.Host = settings.PostgresHost
		targetCfg.Port = settings.PostgresPort
		targetCfg.Username = settings.PostgresUsername
		targetCfg.Password = settings.PostgresPassword
		targetCfg.Database = settings.PostgresDatabase
		remoteDB, err := model.OpenDatabase(&targetCfg)
		if err != nil {
			util.BadRequest(c, "连接远程数据库失败: "+err.Error())
			return
		}
		defer func() {
			// Closing the temporary probe connection cannot change its measured result.
			_ = model.CloseDatabase(remoteDB)
		}()
		latency, err := model.MeasureDBLatency(remoteDB)
		if err != nil {
			util.BadRequest(c, "远程数据库延迟检测失败: "+err.Error())
			return
		}
		if err := model.SyncDatabaseData(model.DB, remoteDB); err != nil {
			util.InternalError(c, "同步数据到远程数据库失败: "+err.Error())
			return
		}
		settings.LastLatencyMS = latency
		settings.LastLatencyAt = &now
		resp.PostgresHost = settings.PostgresHost
		resp.PostgresPort = settings.PostgresPort
		resp.PostgresUsername = settings.PostgresUsername
		if settings.PostgresPassword != "" {
			resp.PostgresPassword = "****"
		}
		resp.PostgresDatabase = settings.PostgresDatabase
		resp.LastLatencyMS = settings.LastLatencyMS
		resp.LastLatencyAt = settings.LastLatencyAt
		resp.CurrentLatencyMS = latency
		resp.Message = "已完成同步，请手动重启服务以切换到远程数据库"
		detail = gin.H{
			"mode":      "postgresql",
			"host":      settings.PostgresHost,
			"port":      settings.PostgresPort,
			"username":  settings.PostgresUsername,
			"database":  settings.PostgresDatabase,
			"latencyMs": latency,
		}
	}
	if err := model.SaveDatabaseSettings(settings); err != nil {
		util.InternalError(c, "保存配置失败: "+err.Error())
		return
	}
	resp.NeedsRestart = !strings.EqualFold(resp.Mode, resp.ActiveMode)
	if resp.Message == "" {
		resp.Message = "配置已保存，请手动重启服务以应用更改"
	}
	LogOperationWithDetail(
		c,
		model.OpTypeDBConfig,
		"setting",
		"database",
		"数据库配置",
		"更新数据库配置",
		detail,
	)
	util.SuccessWithMessage(c, "保存成功", resp)
}

// hasActiveAdminUser 检查是否存在至少一名可用的管理员账号
func hasActiveAdminUser() bool {
	var count int64
	model.DB.Model(&model.DepartmentRoleAssignment{}).
		Joins("JOIN users ON users.id = department_role_assignments.user_id").
		Where("department_role_assignments.role = ? AND users.status = ?", model.RoleAdmin, model.UserStatusActive).
		Count(&count)
	return count > 0
}

func (h *AdminHandler) UpdateServerSettings(c *gin.Context) {
	var req UpdateServerSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	baseURL := strings.TrimSpace(req.BaseURL)
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		util.BadRequest(c, "BaseURL 不能为空")
		return
	}
	if !strings.HasPrefix(strings.ToLower(baseURL), "http://") && !strings.HasPrefix(strings.ToLower(baseURL), "https://") {
		util.BadRequest(c, "BaseURL 必须以 http:// 或 https:// 开头")
		return
	}

	// 当关闭密码登录时，至少需要有一个可登录的管理员用户
	if req.PasswordEnable != nil && !*req.PasswordEnable {
		if !hasActiveAdminUser() {
			util.BadRequest(c, "关闭密码登录前请在“角色分配”中设置至少一名管理员用户，否则将无法登录系统")
			return
		}
	}
	if err := model.SetSettingValue("server.base_url", baseURL); err != nil {
		util.InternalError(c, "保存配置失败: "+err.Error())
		return
	}
	if req.WeComAutoLogin != nil {
		if err := model.SetSettingValue("wecom.auto_login", strconv.FormatBool(*req.WeComAutoLogin)); err != nil {
			util.InternalError(c, "保存失败: "+err.Error())
			return
		}
	}
	if req.PasswordEnable != nil {
		if err := model.SetSettingValue("auth.password_enabled", strconv.FormatBool(*req.PasswordEnable)); err != nil {
			util.InternalError(c, "保存失败: "+err.Error())
			return
		}
	}
	if req.WeComWebLogin != nil {
		if err := model.SetSettingValue("wecom.web_login", strconv.FormatBool(*req.WeComWebLogin)); err != nil {
			util.InternalError(c, "保存失败: "+err.Error())
			return
		}
	}
	if req.WeComOAuth != nil {
		if err := model.SetSettingValue("wecom.oauth_login", strconv.FormatBool(*req.WeComOAuth)); err != nil {
			util.InternalError(c, "保存失败: "+err.Error())
			return
		}
	}
	if strings.TrimSpace(req.SystemName) != "" {
		if err := util.SetSystemName(req.SystemName); err != nil {
			util.InternalError(c, "保存失败: "+err.Error())
			return
		}
	}

	resp := ServerSettingsResponse{
		BaseURL:        baseURL,
		WeComAutoLogin: req.WeComAutoLogin != nil && *req.WeComAutoLogin,
		SystemName:     util.GetSystemName(),
	}
	if req.WeComAutoLogin != nil {
		resp.WeComAutoLogin = *req.WeComAutoLogin
	} else {
		val, _ := model.GetSettingValue("wecom.auto_login")
		val = strings.TrimSpace(strings.ToLower(val))
		resp.WeComAutoLogin = val == "1" || val == "true" || val == "yes" || val == "on"
	}
	if req.WeComOAuth != nil {
		resp.WeComOAuth = *req.WeComOAuth
	} else {
		val, _ := model.GetSettingValue("wecom.oauth_login")
		val = strings.TrimSpace(strings.ToLower(val))
		if val == "" {
			resp.WeComOAuth = true
		} else {
			resp.WeComOAuth = val == "1" || val == "true" || val == "yes" || val == "on" || val == "enabled"
		}
	}
	if req.PasswordEnable != nil {
		resp.PasswordEnable = *req.PasswordEnable
	} else {
		val, _ := model.GetSettingValue("auth.password_enabled")
		val = strings.TrimSpace(strings.ToLower(val))
		if val == "" {
			resp.PasswordEnable = true
		} else {
			resp.PasswordEnable = val == "1" || val == "true" || val == "yes" || val == "on" || val == "enabled"
		}
	}
	if req.WeComWebLogin != nil {
		resp.WeComWebLogin = *req.WeComWebLogin
	} else {
		val, _ := model.GetSettingValue("wecom.web_login")
		val = strings.TrimSpace(strings.ToLower(val))
		if val == "" {
			resp.WeComWebLogin = true
		} else {
			resp.WeComWebLogin = val == "1" || val == "true" || val == "yes" || val == "on" || val == "enabled"
		}
	}
	util.SuccessWithMessage(c, "保存成功", resp)
}

var defaultRolePasswords = map[string]string{
	model.RolePurchase:   "purchase123",
	model.RoleAssetAdmin: "assetadmin123",
	model.RoleITEngineer: "itengineer123",
	model.RoleFinance:    "finance123",
}

type roleCardMeta struct {
	Key         string
	Label       string
	Description string
	Gradient    string
}

var roleCards = []roleCardMeta{
	{Key: model.RolePurchase, Label: "采购", Description: "负责发起采购申请与审核采购单", Gradient: "from-amber-500 via-orange-400 to-yellow-400"},
	{Key: model.RoleAssetAdmin, Label: "资产管理员", Description: "负责资产入库、分配与台账维护", Gradient: "from-sky-500 via-blue-500 to-indigo-500"},
	{Key: model.RoleITEngineer, Label: "IT工程师", Description: "负责设备调配、维修与技术支持", Gradient: "from-fuchsia-600 via-purple-500 to-indigo-500"},
	{Key: model.RoleFinance, Label: "财务", Description: "负责资产建卡、折旧与费用管理", Gradient: "from-emerald-500 via-green-500 to-lime-400"},
}

// UserWithID 在JSON中同时返回字符串形式的ID，避免前端精度丢失
type UserWithID struct {
	model.User
	IDStr string `json:"id_str"`
}

type roleCardSummary struct {
	Key          string
	Label        string
	Description  string
	Gradient     string
	Count        int64
	GaugePercent float64
}

// ResetRolePasswordRequest 重置角色密码请求
type ResetRolePasswordRequest struct {
	Password string `json:"password"`
}

// RoleLabelsRequest 更新角色标签请求
type RoleLabelsRequest struct {
	Labels map[string]string `json:"labels"`
}

// Index 管理面板页面
func (h *AdminHandler) Index(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	labels := model.SpecialRoleLabels()

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var roleStats []roleCardSummary
	for _, card := range roleCards {
		if lbl, ok := labels[card.Key]; ok && strings.TrimSpace(lbl) != "" {
			card.Label = lbl
		}
		var count int64
		model.DB.Model(&model.User{}).Where("role = ?", card.Key).Count(&count)
		gauge := float64(count) * 5
		if gauge > 100 {
			gauge = 100
		}
		roleStats = append(roleStats, roleCardSummary{
			Key:          card.Key,
			Label:        card.Label,
			Description:  card.Description,
			Gradient:     card.Gradient,
			Count:        count,
			GaugePercent: gauge,
		})
	}

	var recentUsers []model.User
	model.DB.
		Preload("Department").
		Order("updated_at DESC").
		Limit(6).
		Find(&recentUsers)

	c.HTML(http.StatusOK, "admin_index.html", gin.H{
		"title":        util.TitleWithSystemName("管理面板"),
		"page_title":   "系统管理面板",
		"user":         user,
		"role":         role,
		"role_stats":   roleStats,
		"recent_users": recentUsers,
	})
}

// CategoryPage 资产类别管理
func (h *AdminHandler) CategoryPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	categories := model.AssetCategoryOptions()

	c.HTML(http.StatusOK, "admin_categories.html", gin.H{
		"title":      util.TitleWithSystemName("资产类别管理"),
		"page_title": "资产类别管理",
		"user":       user,
		"role":       role,
		"categories": categories,
	})
}

// WeComSyncPage 企业微信成员同步页面
func (h *AdminHandler) WeComSyncPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "admin_wecom_sync.html", gin.H{
		"title":      util.TitleWithSystemName("企业微信成员同步"),
		"page_title": "企业微信成员同步",
		"user":       user,
		"role":       role,
	})
}

// NotificationSettingsPage 待办通知设置页面
func (h *AdminHandler) NotificationSettingsPage(c *gin.Context) {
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

	triggerTypes := make([]gin.H, 0, len(allowedNotificationTriggerTypes))
	for _, key := range allowedNotificationTriggerTypes {
		label := triggerTypeLabels[key]
		if label == "" {
			label = key
		}
		triggerTypes = append(triggerTypes, gin.H{"value": key, "label": label})
	}

	labels := model.SpecialRoleLabels()
	roleOptions := []gin.H{
		{"value": model.RolePurchase, "label": labels[model.RolePurchase]},
		{"value": model.RoleAssetAdmin, "label": labels[model.RoleAssetAdmin]},
		{"value": model.RoleITEngineer, "label": labels[model.RoleITEngineer]},
		{"value": model.RoleFinance, "label": labels[model.RoleFinance]},
	}

	c.HTML(http.StatusOK, "admin_notifications.html", gin.H{
		"title":         util.TitleWithSystemName("待办通知设置"),
		"page_title":    "待办通知设置",
		"user":          user,
		"role":          role,
		"roles":         roles,
		"roles_str":     rolesStr,
		"trigger_types": triggerTypes,
		"role_options":  roleOptions,
	})
}

// MessageQueuePage 消息队列日志页面
func (h *AdminHandler) MessageQueuePage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	triggerTypes := []gin.H{}
	for key, label := range triggerTypeLabels {
		triggerTypes = append(triggerTypes, gin.H{"value": key, "label": label})
	}

	c.HTML(http.StatusOK, "admin_message_queue.html", gin.H{
		"title":         util.TitleWithSystemName("消息队列"),
		"page_title":    "企业微信通知队列",
		"user":          user,
		"role":          role,
		"trigger_types": triggerTypes,
	})
}

// DatabaseSettingsPage 数据库配置管理页面
func (h *AdminHandler) DatabaseSettingsPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	defaultSQLite := config.GetConfig().Database.SQLiteFile

	c.HTML(http.StatusOK, "admin_database.html", gin.H{
		"title":          util.TitleWithSystemName("数据库配置"),
		"page_title":     "数据库配置",
		"user":           user,
		"role":           role,
		"default_sqlite": strings.TrimSpace(defaultSQLite),
	})
}

func (h *AdminHandler) PermissionsPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "admin_permissions.html", gin.H{
		"title":      util.TitleWithSystemName("权限设置"),
		"page_title": "权限设置",
		"user":       user,
		"role":       role,
	})
}

func (h *AdminHandler) GetPermissions(c *gin.Context) {
	guestViewVal, err := model.GetSettingValue("permission.guest_view_asset_detail")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	guestView := true
	guestViewVal = strings.TrimSpace(strings.ToLower(guestViewVal))
	if guestViewVal != "" {
		guestView = guestViewVal == "1" || guestViewVal == "true" || guestViewVal == "yes" || guestViewVal == "on"
	}

	assetEditVal, err := model.GetSettingValue("permission.asset_edit_user_ids")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	assetEditVal = strings.TrimSpace(assetEditVal)
	assetEditRolesVal, err := model.GetSettingValue(assetEditRolesSettingKey)
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	assetEditRolesVal = strings.TrimSpace(assetEditRolesVal)
	assetDeleteRolesVal, err := model.GetSettingValue(assetDeleteRolesSettingKey)
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	assetDeleteRolesVal = strings.TrimSpace(assetDeleteRolesVal)

	redirectScopeVal, err := model.GetSettingValue("permission.dashboard_redirect_scope")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	redirectScope := "admins"
	redirectScopeVal = strings.TrimSpace(strings.ToLower(redirectScopeVal))
	if redirectScopeVal == "all" {
		redirectScope = "all"
	}

	trendScopeVal, err := model.GetSettingValue("permission.finance_trend_scope")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	financeTrendScope := "admins"
	trendScopeVal = strings.TrimSpace(strings.ToLower(trendScopeVal))
	if trendScopeVal == "all" {
		financeTrendScope = "all"
	}

	assignableScopeVal, err := model.GetSettingValue("permission.assignable_user_scope")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	assignableScope := strings.TrimSpace(strings.ToLower(assignableScopeVal))
	if assignableScope != "all" {
		assignableScope = "department"
	}

	idleTimeoutVal, err := model.GetSettingValue("permission.idle_timeout_minutes")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	idleTimeoutMinutes, _ := strconv.Atoi(strings.TrimSpace(idleTimeoutVal))
	if idleTimeoutMinutes < 0 {
		idleTimeoutMinutes = 0
	}

	var parsed FlexibleStringList
	if assetEditVal != "" {
		if operationErr := json.Unmarshal([]byte(assetEditVal), &parsed); operationErr != nil {
			parsed = nil
		}
	}

	assignRolesVal, err := model.GetSettingValue("permission.assign_roles")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	assignRolesVal = strings.TrimSpace(assignRolesVal)
	var assignRoles FlexibleStringList
	if assignRolesVal != "" {
		if operationErr := json.Unmarshal([]byte(assignRolesVal), &assignRoles); operationErr != nil {
			assignRoles = nil
		}
	}

	exportRolesVal, err := model.GetSettingValue("permission.export_roles")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	exportRolesVal = strings.TrimSpace(exportRolesVal)
	var exportRoles FlexibleStringList
	if exportRolesVal != "" {
		if operationErr := json.Unmarshal([]byte(exportRolesVal), &exportRoles); operationErr != nil {
			exportRoles = nil
		}
	}

	importRolesVal, err := model.GetSettingValue("permission.import_roles")
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	importRolesVal = strings.TrimSpace(importRolesVal)
	var importRoles FlexibleStringList
	if importRolesVal != "" {
		if operationErr := json.Unmarshal([]byte(importRolesVal), &importRoles); operationErr != nil {
			importRoles = nil
		}
	}

	financeTrendRolesVal, err := model.GetSettingValue(dashboardFinanceTrendRolesSettingKey)
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	financeTrendRolesVal = strings.TrimSpace(financeTrendRolesVal)
	var financeTrendRoles FlexibleStringList
	if financeTrendRolesVal != "" {
		if operationErr := json.Unmarshal([]byte(financeTrendRolesVal), &financeTrendRoles); operationErr != nil {
			financeTrendRoles = nil
		}
	}

	departmentCostRolesVal, err := model.GetSettingValue(dashboardDepartmentCostRolesSettingKey)
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	departmentCostRolesVal = strings.TrimSpace(departmentCostRolesVal)
	var departmentCostRoles FlexibleStringList
	if departmentCostRolesVal != "" {
		if operationErr := json.Unmarshal([]byte(departmentCostRolesVal), &departmentCostRoles); operationErr != nil {
			departmentCostRoles = nil
		}
	}

	dashboardRecordRolesVal, err := model.GetSettingValue(dashboardRecordRolesSettingKey)
	if err != nil {
		util.InternalError(c, "获取配置失败: "+err.Error())
		return
	}
	dashboardRecordRolesVal = strings.TrimSpace(dashboardRecordRolesVal)
	var dashboardRecordRoles FlexibleStringList
	if dashboardRecordRolesVal != "" {
		if err := json.Unmarshal([]byte(dashboardRecordRolesVal), &dashboardRecordRoles); err != nil {
			dashboardRecordRoles = nil
		}
	}

	var assetEditRoles FlexibleStringList
	if assetEditRolesVal != "" {
		if err := json.Unmarshal([]byte(assetEditRolesVal), &assetEditRoles); err != nil {
			assetEditRoles = nil
		}
	}
	var assetDeleteRoles FlexibleStringList
	if assetDeleteRolesVal != "" {
		if err := json.Unmarshal([]byte(assetDeleteRolesVal), &assetDeleteRoles); err != nil {
			assetDeleteRoles = nil
		}
	}

	toRoleList := func(roleSet map[string]bool) []string {
		list := make([]string, 0, len(roleSet))
		for role := range roleSet {
			if strings.TrimSpace(role) == "" {
				continue
			}
			list = append(list, role)
		}
		sort.Strings(list)
		return list
	}

	if len(assignRoles) == 0 {
		assignRoles = FlexibleStringList(toRoleList(defaultAssignRoles))
	}
	if len(exportRoles) == 0 {
		exportRoles = FlexibleStringList(toRoleList(defaultExportRoles))
	}
	if len(importRoles) == 0 {
		importRoles = FlexibleStringList(toRoleList(defaultImportRoles))
	}
	if len(assetEditRoles) == 0 {
		assetEditRoles = FlexibleStringList(toRoleList(defaultEditRoles))
	}
	if len(assetDeleteRoles) == 0 {
		assetDeleteRoles = FlexibleStringList(toRoleList(defaultDeleteRoles))
	}
	if len(financeTrendRoles) == 0 {
		financeTrendRoles = FlexibleStringList(toRoleList(defaultDashboardFinanceTrendRoles))
	}
	if len(departmentCostRoles) == 0 {
		departmentCostRoles = FlexibleStringList(toRoleList(defaultDashboardDepartmentCostRoles))
	}
	if len(dashboardRecordRoles) == 0 {
		dashboardRecordRoles = FlexibleStringList(toRoleList(defaultDashboardRecordRoles))
	}

	// 供应商管理权限
	supplierManageRolesVal, _ := model.GetSettingValue(supplierManageRolesSettingKey)
	var supplierManageRoles FlexibleStringList
	if supplierManageRolesVal = strings.TrimSpace(supplierManageRolesVal); supplierManageRolesVal != "" {
		if decodeErr := json.Unmarshal([]byte(supplierManageRolesVal), &supplierManageRoles); decodeErr != nil {
			supplierManageRoles = nil // Invalid stored settings use the default roles below.
		}
	}
	if len(supplierManageRoles) == 0 {
		supplierManageRoles = FlexibleStringList(toRoleList(defaultSupplierManageRoles))
	}

	// 打印权限
	printRolesVal, _ := model.GetSettingValue(printRolesSettingKey)
	var printRoles FlexibleStringList
	if printRolesVal = strings.TrimSpace(printRolesVal); printRolesVal != "" {
		if decodeErr := json.Unmarshal([]byte(printRolesVal), &printRoles); decodeErr != nil {
			printRoles = nil // Invalid stored settings use the default roles below.
		}
	}
	if len(printRoles) == 0 {
		printRoles = FlexibleStringList(toRoleList(defaultPrintRoles))
	}

	// 维修处理权限
	repairHandleRolesVal, _ := model.GetSettingValue(repairHandleRolesSettingKey)
	var repairHandleRoles FlexibleStringList
	if repairHandleRolesVal = strings.TrimSpace(repairHandleRolesVal); repairHandleRolesVal != "" {
		if decodeErr := json.Unmarshal([]byte(repairHandleRolesVal), &repairHandleRoles); decodeErr != nil {
			repairHandleRoles = nil // Invalid stored settings use the default roles below.
		}
	}
	if len(repairHandleRoles) == 0 {
		repairHandleRoles = FlexibleStringList(toRoleList(defaultRepairHandleRoles))
	}

	// 归还审批权限
	returnApproveRolesVal, _ := model.GetSettingValue(returnApproveRolesSettingKey)
	var returnApproveRolesList FlexibleStringList
	if returnApproveRolesVal = strings.TrimSpace(returnApproveRolesVal); returnApproveRolesVal != "" {
		if decodeErr := json.Unmarshal([]byte(returnApproveRolesVal), &returnApproveRolesList); decodeErr != nil {
			returnApproveRolesList = nil // Invalid stored settings use the default roles below.
		}
	}
	if len(returnApproveRolesList) == 0 {
		returnApproveRolesList = FlexibleStringList(toRoleList(defaultReturnApproveRoles))
	}

	util.Success(c, PermissionSettingsResponse{
		GuestViewAssetDetail:         guestView,
		AssetEditUserIDs:             []string(parsed),
		AssetEditRoles:               []string(assetEditRoles),
		AssetDeleteRoles:             []string(assetDeleteRoles),
		DashboardRedirectScope:       redirectScope,
		FinanceTrendScope:            financeTrendScope,
		DashboardFinanceTrendRoles:   []string(financeTrendRoles),
		DashboardDepartmentCostRoles: []string(departmentCostRoles),
		DashboardRecordRoles:         []string(dashboardRecordRoles),
		AssignableUserScope:          assignableScope,
		IdleTimeoutMinutes:           idleTimeoutMinutes,
		AssignRoles:                  []string(assignRoles),
		ExportRoles:                  []string(exportRoles),
		ImportRoles:                  []string(importRoles),
		SupplierManageRoles:          []string(supplierManageRoles),
		PrintRoles:                   []string(printRoles),
		RepairHandleRoles:            []string(repairHandleRoles),
		ReturnApproveRoles:           []string(returnApproveRolesList),
	})
}

func (h *AdminHandler) UpdatePermissions(c *gin.Context) {
	beforeGuestVal, _ := model.GetSettingValue("permission.guest_view_asset_detail")
	beforeEditVal, _ := model.GetSettingValue("permission.asset_edit_user_ids")
	beforeEditRolesVal, _ := model.GetSettingValue(assetEditRolesSettingKey)
	beforeDeleteRolesVal, _ := model.GetSettingValue(assetDeleteRolesSettingKey)
	beforeRedirectVal, _ := model.GetSettingValue("permission.dashboard_redirect_scope")
	beforeTrendScopeVal, _ := model.GetSettingValue("permission.finance_trend_scope")
	beforeDashboardFinanceTrendRolesVal, _ := model.GetSettingValue(dashboardFinanceTrendRolesSettingKey)
	beforeDashboardDepartmentCostRolesVal, _ := model.GetSettingValue(dashboardDepartmentCostRolesSettingKey)
	beforeDashboardRecordRolesVal, _ := model.GetSettingValue(dashboardRecordRolesSettingKey)
	beforeAssignableScopeVal, _ := model.GetSettingValue("permission.assignable_user_scope")
	beforeIdleTimeoutVal, _ := model.GetSettingValue("permission.idle_timeout_minutes")
	beforeAssignRolesVal, _ := model.GetSettingValue("permission.assign_roles")
	beforeExportRolesVal, _ := model.GetSettingValue("permission.export_roles")
	beforeImportRolesVal, _ := model.GetSettingValue("permission.import_roles")
	beforeSupplierManageRolesVal, _ := model.GetSettingValue(supplierManageRolesSettingKey)
	beforePrintRolesVal, _ := model.GetSettingValue(printRolesSettingKey)
	beforeRepairHandleRolesVal, _ := model.GetSettingValue(repairHandleRolesSettingKey)
	beforeReturnApproveRolesVal, _ := model.GetSettingValue(returnApproveRolesSettingKey)

	var req UpdatePermissionSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.GuestViewAssetDetail != nil {
		val := "true"
		if !*req.GuestViewAssetDetail {
			val = "false"
		}
		if err := model.SetSettingValue("permission.guest_view_asset_detail", val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.AssetEditUserIDs != nil {
		filtered := make([]string, 0, len(req.AssetEditUserIDs))
		seen := map[string]struct{}{}
		for _, raw := range req.AssetEditUserIDs {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			if _, err := strconv.ParseInt(raw, 10, 64); err != nil {
				continue
			}
			if _, ok := seen[raw]; ok {
				continue
			}
			seen[raw] = struct{}{}
			filtered = append(filtered, raw)
		}
		sort.Slice(filtered, func(i, j int) bool {
			a, _ := strconv.ParseInt(filtered[i], 10, 64)
			b, _ := strconv.ParseInt(filtered[j], 10, 64)
			return a < b
		})
		payload, _ := json.Marshal(filtered)
		if err := model.SetSettingValue("permission.asset_edit_user_ids", string(payload)); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.DashboardRedirectScope != nil {
		scope := strings.TrimSpace(strings.ToLower(*req.DashboardRedirectScope))
		if scope != "all" {
			scope = "admins"
		}
		if err := model.SetSettingValue("permission.dashboard_redirect_scope", scope); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.FinanceTrendScope != nil {
		scope := strings.TrimSpace(strings.ToLower(*req.FinanceTrendScope))
		if scope != "all" {
			scope = "admins"
		}
		if err := model.SetSettingValue("permission.finance_trend_scope", scope); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.AssignableUserScope != nil {
		scope := strings.TrimSpace(strings.ToLower(*req.AssignableUserScope))
		if scope != "all" {
			scope = "department"
		}
		if err := model.SetSettingValue("permission.assignable_user_scope", scope); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.IdleTimeoutMinutes != nil {
		minutes := *req.IdleTimeoutMinutes
		if minutes < 0 {
			minutes = 0
		}
		if minutes == 0 {
			if err := model.DeleteSetting("permission.idle_timeout_minutes"); err != nil {
				util.InternalError(c, "保存配置失败: "+err.Error())
				return
			}
		} else {
			if err := model.SetSettingValue("permission.idle_timeout_minutes", strconv.Itoa(minutes)); err != nil {
				util.InternalError(c, "保存配置失败: "+err.Error())
				return
			}
		}
	}

	serializeRoleList := func(list FlexibleStringList) (string, error) {
		filtered := make([]string, 0, len(list))
		seen := map[string]struct{}{}
		for _, raw := range list {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			if _, ok := seen[raw]; ok {
				continue
			}
			seen[raw] = struct{}{}
			filtered = append(filtered, raw)
		}
		sort.Strings(filtered)
		payload, err := json.Marshal(filtered)
		if err != nil {
			return "", err
		}
		return string(payload), nil
	}

	if req.AssignRoles != nil {
		val, err := serializeRoleList(req.AssignRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue("permission.assign_roles", val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.ExportRoles != nil {
		val, err := serializeRoleList(req.ExportRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue("permission.export_roles", val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.ImportRoles != nil {
		val, err := serializeRoleList(req.ImportRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue("permission.import_roles", val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.AssetEditRoles != nil {
		val, err := serializeRoleList(req.AssetEditRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue(assetEditRolesSettingKey, val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.AssetDeleteRoles != nil {
		val, err := serializeRoleList(req.AssetDeleteRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue(assetDeleteRolesSettingKey, val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.DashboardFinanceTrendRoles != nil {
		val, err := serializeRoleList(req.DashboardFinanceTrendRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue(dashboardFinanceTrendRolesSettingKey, val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.DashboardDepartmentCostRoles != nil {
		val, err := serializeRoleList(req.DashboardDepartmentCostRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue(dashboardDepartmentCostRolesSettingKey, val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	if req.DashboardRecordRoles != nil {
		val, err := serializeRoleList(req.DashboardRecordRoles)
		if err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
		if err := model.SetSettingValue(dashboardRecordRolesSettingKey, val); err != nil {
			util.InternalError(c, "保存配置失败: "+err.Error())
			return
		}
	}

	afterGuestVal, _ := model.GetSettingValue("permission.guest_view_asset_detail")
	afterEditVal, _ := model.GetSettingValue("permission.asset_edit_user_ids")
	afterEditRolesVal, _ := model.GetSettingValue(assetEditRolesSettingKey)
	afterDeleteRolesVal, _ := model.GetSettingValue(assetDeleteRolesSettingKey)
	afterRedirectVal, _ := model.GetSettingValue("permission.dashboard_redirect_scope")
	afterTrendScopeVal, _ := model.GetSettingValue("permission.finance_trend_scope")
	afterDashboardFinanceTrendRolesVal, _ := model.GetSettingValue(dashboardFinanceTrendRolesSettingKey)
	afterDashboardDepartmentCostRolesVal, _ := model.GetSettingValue(dashboardDepartmentCostRolesSettingKey)
	afterDashboardRecordRolesVal, _ := model.GetSettingValue(dashboardRecordRolesSettingKey)
	afterAssignableScopeVal, _ := model.GetSettingValue("permission.assignable_user_scope")
	afterIdleTimeoutVal, _ := model.GetSettingValue("permission.idle_timeout_minutes")
	afterAssignRolesVal, _ := model.GetSettingValue("permission.assign_roles")
	afterExportRolesVal, _ := model.GetSettingValue("permission.export_roles")
	afterImportRolesVal, _ := model.GetSettingValue("permission.import_roles")
	afterSupplierManageRolesVal, _ := model.GetSettingValue(supplierManageRolesSettingKey)
	afterPrintRolesVal, _ := model.GetSettingValue(printRolesSettingKey)
	afterRepairHandleRolesVal, _ := model.GetSettingValue(repairHandleRolesSettingKey)
	afterReturnApproveRolesVal, _ := model.GetSettingValue(returnApproveRolesSettingKey)

	LogOperationWithDetail(
		c,
		model.OpTypeUserUpdate,
		"setting",
		"permission",
		"权限设置",
		"更新权限设置",
		gin.H{
			"before": gin.H{
				"permission.guest_view_asset_detail":         beforeGuestVal,
				"permission.asset_edit_user_ids":             beforeEditVal,
				"permission.asset_edit_roles":                beforeEditRolesVal,
				"permission.asset_delete_roles":              beforeDeleteRolesVal,
				"permission.dashboard_redirect_scope":        beforeRedirectVal,
				"permission.finance_trend_scope":             beforeTrendScopeVal,
				"permission.dashboard_finance_trend_roles":   beforeDashboardFinanceTrendRolesVal,
				"permission.dashboard_department_cost_roles": beforeDashboardDepartmentCostRolesVal,
				"permission.dashboard_record_roles":          beforeDashboardRecordRolesVal,
				"permission.assignable_user_scope":           beforeAssignableScopeVal,
				"permission.idle_timeout_minutes":            beforeIdleTimeoutVal,
				"permission.assign_roles":                    beforeAssignRolesVal,
				"permission.export_roles":                    beforeExportRolesVal,
				"permission.import_roles":                    beforeImportRolesVal,
				"permission.supplier_manage_roles":           beforeSupplierManageRolesVal,
				"permission.print_roles":                     beforePrintRolesVal,
				"permission.repair_handle_roles":             beforeRepairHandleRolesVal,
				"permission.return_approve_roles":            beforeReturnApproveRolesVal,
			},
			"after": gin.H{
				"permission.guest_view_asset_detail":         afterGuestVal,
				"permission.asset_edit_user_ids":             afterEditVal,
				"permission.asset_edit_roles":                afterEditRolesVal,
				"permission.asset_delete_roles":              afterDeleteRolesVal,
				"permission.dashboard_redirect_scope":        afterRedirectVal,
				"permission.finance_trend_scope":             afterTrendScopeVal,
				"permission.dashboard_finance_trend_roles":   afterDashboardFinanceTrendRolesVal,
				"permission.dashboard_department_cost_roles": afterDashboardDepartmentCostRolesVal,
				"permission.dashboard_record_roles":          afterDashboardRecordRolesVal,
				"permission.assignable_user_scope":           afterAssignableScopeVal,
				"permission.idle_timeout_minutes":            afterIdleTimeoutVal,
				"permission.assign_roles":                    afterAssignRolesVal,
				"permission.export_roles":                    afterExportRolesVal,
				"permission.import_roles":                    afterImportRolesVal,
				"permission.supplier_manage_roles":           afterSupplierManageRolesVal,
				"permission.print_roles":                     afterPrintRolesVal, "permission.repair_handle_roles": afterRepairHandleRolesVal, "permission.return_approve_roles": afterReturnApproveRolesVal},
		},
	)

	h.GetPermissions(c)
}

// ListNotificationSettings 获取待办通知配置列表
func (h *AdminHandler) ListNotificationSettings(c *gin.Context) {
	var settings []model.TodoNotificationSetting
	model.DB.Where("trigger_type IN ?", allowedNotificationTriggerTypes).Order("id ASC").Find(&settings)
	resp := make([]NotificationSettingResponse, len(settings))
	for i := range settings {
		resp[i] = h.buildNotificationSettingResponse(&settings[i])
	}
	util.Success(c, resp)
}

type NotificationLogResponse struct {
	ID             int64       `json:"id"`
	SettingID      int64       `json:"setting_id"`
	TriggerType    string      `json:"trigger_type"`
	WorkflowID     string      `json:"workflow_id"`
	Role           string      `json:"role"`
	Recipients     string      `json:"recipients"`
	Channel        string      `json:"channel"`
	Status         string      `json:"status"`
	ErrorMsg       string      `json:"error_msg"`
	CreatedAt      time.Time   `json:"created_at"`
	RecipientUsers []UserBasic `json:"recipient_users"`
}

func (h *AdminHandler) ListNotificationLogs(c *gin.Context) {
	settingID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的配置ID")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}

	query := model.DB.Model(&model.NotificationLog{}).Where("setting_id = ?", settingID)
	var total int64
	query.Count(&total)

	var logs []model.NotificationLog
	query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs)

	// 收集收件人（仅 wechat 渠道需要反查用户）
	wxIDsSet := map[string]struct{}{}
	idSet := map[int64]struct{}{}
	for i := range logs {
		if logs[i].Channel != model.NotificationChannelWeChat {
			continue
		}
		parts := strings.FieldsFunc(logs[i].Recipients, func(r rune) bool { return r == '|' || r == ',' })
		for _, p := range parts {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			wxIDsSet[p] = struct{}{}
			if idVal, err := strconv.ParseInt(p, 10, 64); err == nil && idVal > 0 {
				idSet[idVal] = struct{}{}
			}
		}
	}

	wxIDs := make([]string, 0, len(wxIDsSet))
	for id := range wxIDsSet {
		wxIDs = append(wxIDs, id)
	}

	userByWxID := map[string]model.User{}
	userByID := map[int64]model.User{}
	if len(wxIDs) > 0 {
		// 1) 通过 wx_users 绑定表查 user_id
		var wxUsers []model.WxUser
		model.DB.Where("LOWER(wx_user_id) IN ?", wxIDs).Find(&wxUsers)
		boundUserIDs := make([]int64, 0, len(wxUsers))
		boundWxByUserID := map[int64]string{}
		for _, wx := range wxUsers {
			if wx.UserID == 0 || strings.TrimSpace(wx.WxUserID) == "" {
				continue
			}
			boundUserIDs = append(boundUserIDs, wx.UserID)
			boundWxByUserID[wx.UserID] = strings.ToLower(wx.WxUserID)
		}
		if len(boundUserIDs) > 0 {
			var users []model.User
			model.DB.Preload("Department").Where("id IN ?", boundUserIDs).Find(&users)
			for _, u := range users {
				wxid := boundWxByUserID[u.ID]
				if strings.TrimSpace(wxid) == "" {
					continue
				}
				userByWxID[wxid] = u
			}
		}

		// 2) 直接从 users.wx_userid / username 兜底匹配
		var users2 []model.User
		model.DB.Preload("Department").Where("LOWER(wx_user_id) IN ? OR LOWER(username) IN ?", wxIDs, wxIDs).Find(&users2)
		for _, u := range users2 {
			if u.WxUserID != "" {
				if _, ok := userByWxID[u.WxUserID]; !ok {
					userByWxID[strings.ToLower(u.WxUserID)] = u
				}
			}
			if u.Username != "" {
				if _, ok := userByWxID[u.Username]; !ok {
					userByWxID[strings.ToLower(u.Username)] = u
				}
			}
			userByID[u.ID] = u
		}
	}
	// 3) 直接通过数字 ID 兜底
	if len(idSet) > 0 {
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		var users []model.User
		model.DB.Preload("Department").Where("id IN ?", ids).Find(&users)
		for _, u := range users {
			userByID[u.ID] = u
		}
	}

	resp := make([]NotificationLogResponse, 0, len(logs))
	for i := range logs {
		row := NotificationLogResponse{
			ID:          logs[i].ID,
			SettingID:   logs[i].SettingID,
			TriggerType: logs[i].TriggerType,
			WorkflowID:  logs[i].WorkflowID,
			Role:        logs[i].Role,
			Recipients:  logs[i].Recipients,
			Channel:     logs[i].Channel,
			Status:      logs[i].Status,
			ErrorMsg:    logs[i].ErrorMsg,
			CreatedAt:   logs[i].CreatedAt,
		}
		if logs[i].Channel == model.NotificationChannelWeChat {
			parts := strings.FieldsFunc(logs[i].Recipients, func(r rune) bool { return r == '|' || r == ',' })
			seen := map[int64]struct{}{}
			for _, p := range parts {
				p = strings.ToLower(strings.TrimSpace(p))
				if p == "" {
					continue
				}
				if u, ok := userByWxID[p]; ok {
					if _, dup := seen[u.ID]; dup {
						continue
					}
					seen[u.ID] = struct{}{}
					deptName := ""
					if u.Department != nil {
						deptName = u.Department.Name
					}
					row.RecipientUsers = append(row.RecipientUsers, UserBasic{ID: u.ID, RealName: u.RealName, Username: u.Username, Department: deptName})
					continue
				}
				if idVal, err := strconv.ParseInt(p, 10, 64); err == nil && idVal > 0 {
					if u, ok := userByID[idVal]; ok {
						if _, dup := seen[u.ID]; dup {
							continue
						}
						seen[u.ID] = struct{}{}
						deptName := ""
						if u.Department != nil {
							deptName = u.Department.Name
						}
						row.RecipientUsers = append(row.RecipientUsers, UserBasic{ID: u.ID, RealName: u.RealName, Username: u.Username, Department: deptName})
					}
				}
			}
			// 用收件人姓名覆盖角色列，便于界面直接显示处理人
			if len(row.RecipientUsers) > 0 {
				names := make([]string, 0, len(row.RecipientUsers))
				for _, u := range row.RecipientUsers {
					name := strings.TrimSpace(u.RealName)
					if name == "" {
						name = strings.TrimSpace(u.Username)
					}
					if name == "" {
						name = fmt.Sprintf("%d", u.ID)
					}
					names = append(names, name)
				}
				row.Role = strings.Join(names, ", ")
			}
		}
		resp = append(resp, row)
	}

	util.SuccessPage(c, resp, total, page, pageSize)
}

// ListMessageQueueTemplates 企业微信模板预览
func (h *AdminHandler) ListMessageQueueTemplates(c *gin.Context) {
	util.Success(c, service.BuildWeComTemplatePreviews(""))
}

// ListMessageQueueLogs 全局消息队列日志（仅企业微信渠道）
func (h *AdminHandler) ListMessageQueueLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 500 {
		pageSize = 50
	}

	trigger := strings.TrimSpace(c.Query("trigger_type"))
	status := strings.TrimSpace(c.Query("status"))
	keyword := strings.TrimSpace(c.Query("q"))

	query := model.DB.Model(&model.NotificationLog{}).Where("channel = ?", model.NotificationChannelWeChat)
	if trigger != "" {
		query = query.Where("trigger_type = ?", trigger)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		query = query.Where("recipients LIKE ? OR workflow_id LIKE ? OR role LIKE ?", kw, kw, kw)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "获取日志失败: "+err.Error())
		return
	}

	var logs []model.NotificationLog
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error; err != nil {
		util.InternalError(c, "获取日志失败: "+err.Error())
		return
	}

	// 解析企业微信收件人到用户
	wxIDsSet := map[string]struct{}{}
	idSet := map[int64]struct{}{}
	for i := range logs {
		parts := strings.FieldsFunc(logs[i].Recipients, func(r rune) bool { return r == '|' || r == ',' })
		for _, p := range parts {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			wxIDsSet[p] = struct{}{}
			if idVal, err := strconv.ParseInt(p, 10, 64); err == nil && idVal > 0 {
				idSet[idVal] = struct{}{}
			}
		}
	}
	wxIDs := make([]string, 0, len(wxIDsSet))
	for id := range wxIDsSet {
		wxIDs = append(wxIDs, id)
	}
	userByWxID := map[string]model.User{}
	userByID := map[int64]model.User{}
	if len(wxIDs) > 0 {
		var wxUsers []model.WxUser
		model.DB.Where("LOWER(wx_user_id) IN ?", wxIDs).Find(&wxUsers)
		boundUserIDs := make([]int64, 0, len(wxUsers))
		boundWxByUserID := map[int64]string{}
		for _, wx := range wxUsers {
			wxid := strings.ToLower(strings.TrimSpace(wx.WxUserID))
			if wx.UserID == 0 || wxid == "" {
				continue
			}
			boundUserIDs = append(boundUserIDs, wx.UserID)
			boundWxByUserID[wx.UserID] = wxid
		}
		if len(boundUserIDs) > 0 {
			var users []model.User
			model.DB.Preload("Department").Where("id IN ?", boundUserIDs).Find(&users)
			for _, u := range users {
				wxid := boundWxByUserID[u.ID]
				if strings.TrimSpace(wxid) == "" {
					continue
				}
				userByWxID[wxid] = u
			}
		}

		var users2 []model.User
		model.DB.Preload("Department").Where("LOWER(wx_user_id) IN ? OR LOWER(username) IN ?", wxIDs, wxIDs).Find(&users2)
		for _, u := range users2 {
			if u.WxUserID != "" {
				key := strings.ToLower(u.WxUserID)
				if _, ok := userByWxID[key]; !ok {
					userByWxID[key] = u
				}
			}
			if u.Username != "" {
				key := strings.ToLower(u.Username)
				if _, ok := userByWxID[key]; !ok {
					userByWxID[key] = u
				}
			}
			userByID[u.ID] = u
		}
	}
	if len(idSet) > 0 {
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		var users []model.User
		model.DB.Preload("Department").Where("id IN ?", ids).Find(&users)
		for _, u := range users {
			userByID[u.ID] = u
		}
	}

	resp := make([]NotificationLogResponse, 0, len(logs))
	for i := range logs {
		row := NotificationLogResponse{
			ID:          logs[i].ID,
			SettingID:   logs[i].SettingID,
			TriggerType: logs[i].TriggerType,
			WorkflowID:  logs[i].WorkflowID,
			Role:        logs[i].Role,
			Recipients:  logs[i].Recipients,
			Channel:     logs[i].Channel,
			Status:      logs[i].Status,
			ErrorMsg:    logs[i].ErrorMsg,
			CreatedAt:   logs[i].CreatedAt,
		}
		if logs[i].Channel == model.NotificationChannelWeChat {
			parts := strings.FieldsFunc(logs[i].Recipients, func(r rune) bool { return r == '|' || r == ',' })
			seen := map[int64]struct{}{}
			for _, p := range parts {
				p = strings.ToLower(strings.TrimSpace(p))
				if p == "" {
					continue
				}
				if u, ok := userByWxID[p]; ok {
					if _, exists := seen[u.ID]; exists {
						continue
					}
					seen[u.ID] = struct{}{}
					dept := ""
					if u.Department != nil {
						dept = u.Department.Name
					}
					row.RecipientUsers = append(row.RecipientUsers, UserBasic{ID: u.ID, RealName: u.RealName, Username: u.Username, Department: dept})
					continue
				}
				if idVal, err := strconv.ParseInt(p, 10, 64); err == nil && idVal > 0 {
					if u, ok := userByID[idVal]; ok {
						if _, exists := seen[u.ID]; exists {
							continue
						}
						seen[u.ID] = struct{}{}
						dept := ""
						if u.Department != nil {
							dept = u.Department.Name
						}
						row.RecipientUsers = append(row.RecipientUsers, UserBasic{ID: u.ID, RealName: u.RealName, Username: u.Username, Department: dept})
					}
				}
			}
		}
		resp = append(resp, row)
	}

	util.SuccessPage(c, resp, total, page, pageSize)
}

// CreateNotificationSetting 新建待办通知配置
func (h *AdminHandler) CreateNotificationSetting(c *gin.Context) {
	var req NotificationSettingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	setting, err := h.makeNotificationSetting(&req, nil)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	if err := model.DB.Create(setting).Error; err != nil {
		util.InternalError(c, "创建配置失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "创建成功", h.buildNotificationSettingResponse(setting))
}

// UpdateNotificationSetting 更新待办通知配置
func (h *AdminHandler) UpdateNotificationSetting(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的配置ID")
		return
	}

	var setting model.TodoNotificationSetting
	if operationErr := model.DB.First(&setting, id).Error; operationErr != nil {
		util.NotFound(c, "配置不存在")
		return
	}

	var req NotificationSettingRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}

	updated, err := h.makeNotificationSetting(&req, &setting)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	updated.ID = setting.ID
	updated.CreatedAt = setting.CreatedAt

	// 使用Select明确指定要更新的字段，确保bool零值(false)也能被更新
	if err := model.DB.Model(&setting).Select("name", "trigger_type", "enabled", "interval_minutes", "overdue_minutes", "target_roles", "target_user_ids", "webhook_url").Updates(updated).Error; err != nil {
		util.InternalError(c, "更新配置失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "更新成功", h.buildNotificationSettingResponse(updated))
}

// DeleteNotificationSetting 删除待办通知配置
func (h *AdminHandler) DeleteNotificationSetting(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的配置ID")
		return
	}

	if err := model.DB.Delete(&model.TodoNotificationSetting{}, id).Error; err != nil {
		util.InternalError(c, "删除配置失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "删除成功", gin.H{"id": id})
}

// ResetRolePassword 重置指定角色用户的密码
func (h *AdminHandler) ResetRolePassword(c *gin.Context) {
	role := c.Param("role")
	defaultPassword, ok := defaultRolePasswords[role]
	if !ok {
		util.BadRequest(c, "不支持的角色类型")
		return
	}

	var req ResetRolePasswordRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			util.BadRequest(c, "参数错误: "+err.Error())
			return
		}
	}

	password := strings.TrimSpace(req.Password)
	if password == "" {
		password = defaultPassword
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		util.InternalError(c, "密码加密失败: "+err.Error())
		return
	}

	tx := model.DB.Model(&model.User{}).
		Where("role = ?", role).
		Update("password_hash", string(passwordHash))
	if tx.Error != nil {
		util.InternalError(c, "密码重置失败: "+tx.Error.Error())
		return
	}

	util.SuccessWithMessage(c, "密码重置成功", gin.H{
		"role":    role,
		"updated": tx.RowsAffected,
	})
}

func normalizeCategoryValue(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.ToUpper(trimmed)
	trimmed = strings.ReplaceAll(trimmed, " ", "_")
	return trimmed
}

func categoryValueExists(value string, excludeID int64) bool {
	var count int64
	query := model.DB.Model(&model.AssetCategory{}).Where("value = ?", value)
	if excludeID > 0 {
		query = query.Where("id <> ?", excludeID)
	}
	query.Count(&count)
	return count > 0
}

// makeNotificationSetting 从请求构建配置对象
func (h *AdminHandler) makeNotificationSetting(req *NotificationSettingRequest, existing *model.TodoNotificationSetting) (*model.TodoNotificationSetting, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("名称不能为空")
	}
	triggerType := strings.TrimSpace(req.TriggerType)
	allowed := false
	for _, key := range allowedNotificationTriggerTypes {
		if triggerType == key {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("无效的触发类型")
	}
	intervalMinutes := req.IntervalMinutes
	if intervalMinutes < 0 {
		intervalMinutes = 0
	}
	overdueMinutes := req.OverdueMinutes
	if triggerType == model.TodoTriggerOverdue {
		if overdueMinutes <= 0 {
			return nil, fmt.Errorf("逾期阈值（分钟）必须大于0")
		}
	} else {
		overdueMinutes = 0
	}
	setting := &model.TodoNotificationSetting{
		Name:            name,
		TriggerType:     triggerType,
		Enabled:         req.Enabled,
		IntervalMinutes: intervalMinutes,
		OverdueMinutes:  overdueMinutes,
		TargetRoles:     model.StringList(req.TargetRoles),
		TargetUserIDs:   model.Int64List(req.TargetUserIDs),
		WebhookURL:      strings.TrimSpace(req.WebhookURL),
	}
	if existing != nil {
		setting.LastRunAt = existing.LastRunAt
	}
	return setting, nil
}

// buildNotificationSettingResponse 构建响应对象
func (h *AdminHandler) buildNotificationSettingResponse(setting *model.TodoNotificationSetting) NotificationSettingResponse {
	resp := NotificationSettingResponse{
		ID:              setting.ID,
		Name:            setting.Name,
		TriggerType:     setting.TriggerType,
		Enabled:         setting.Enabled,
		IntervalMinutes: setting.IntervalMinutes,
		OverdueMinutes:  setting.OverdueMinutes,
		TargetRoles:     []string(setting.TargetRoles),
		TargetUserIDs:   []int64(setting.TargetUserIDs),
		WebhookURL:      setting.WebhookURL,
		LastRunAt:       setting.LastRunAt,
		CreatedAt:       setting.CreatedAt,
		UpdatedAt:       setting.UpdatedAt,
		TargetUsers:     []UserBasic{},
	}
	if len(setting.TargetUserIDs) > 0 {
		var users []model.User
		model.DB.Preload("Department").Where("id IN ?", []int64(setting.TargetUserIDs)).Find(&users)
		for _, u := range users {
			deptName := ""
			if u.Department != nil {
				deptName = u.Department.Name
			}
			resp.TargetUsers = append(resp.TargetUsers, UserBasic{
				ID:         u.ID,
				RealName:   u.RealName,
				Username:   u.Username,
				Department: deptName,
			})
		}
	}
	return resp
}

// LogsPage 操作日志页面
func (h *AdminHandler) LogsPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "admin_logs.html", gin.H{
		"title":      util.TitleWithSystemName("操作日志"),
		"page_title": "操作日志",
		"user":       user,
		"role":       role,
	})
}

// ListLogs 获取操作日志列表
func (h *AdminHandler) ListLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	opType := c.Query("op_type")
	userRole := c.Query("user_role")
	keyword := c.Query("keyword")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}

	query := model.DB.Model(&model.OperationLog{})

	if opType != "" {
		query = query.Where("op_type = ?", opType)
	}
	if userRole != "" {
		query = query.Where("user_role = ?", userRole)
	}
	if keyword != "" {
		likeKeyword := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR target_name LIKE ? OR description LIKE ? OR detail LIKE ?", likeKeyword, likeKeyword, likeKeyword, likeKeyword)
	}
	if startDate != "" {
		query = query.Where("created_at >= ?", startDate+" 00:00:00")
	}
	if endDate != "" {
		query = query.Where("created_at <= ?", endDate+" 23:59:59")
	}

	var total int64
	query.Count(&total)

	var logs []model.OperationLog
	query.Preload("User").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&logs)

	// 构建响应
	type LogResponse struct {
		model.OperationLog
		OpTypeName   string `json:"op_type_name"`
		UserRoleName string `json:"user_role_name"`
	}

	result := make([]LogResponse, len(logs))
	for i, log := range logs {
		result[i] = LogResponse{
			OperationLog: log,
			OpTypeName:   log.GetOpTypeName(),
			UserRoleName: log.GetUserRoleName(),
		}
	}

	util.SuccessPage(c, result, total, page, pageSize)
}

// GetLogOpTypes 获取操作类型列表
func (h *AdminHandler) GetLogOpTypes(c *gin.Context) {
	opTypes := []gin.H{
		{"value": model.OpTypeAssetCreate, "label": "资产创建"},
		{"value": model.OpTypeAssetUpdate, "label": "资产更新"},
		{"value": model.OpTypeAssetDelete, "label": "资产删除"},
		{"value": model.OpTypeAssetAllocate, "label": "资产分配"},
		{"value": model.OpTypeAssetAccept, "label": "资产接受"},
		{"value": model.OpTypeAssetReturn, "label": "资产归还"},
		{"value": model.OpTypeAssetTransfer, "label": "资产转移"},
		{"value": model.OpTypeAssetDispose, "label": "资产处置"},
		{"value": model.OpTypeAssetExport, "label": "台账导出"},
		{"value": model.OpTypeAssetImport, "label": "资产导入"},
		{"value": model.OpTypeRepairCreate, "label": "维修申请"},
		{"value": model.OpTypeRepairHandle, "label": "维修处理"},
		{"value": model.OpTypeUpgradeCreate, "label": "扩容申请"},
		{"value": model.OpTypeUpgradeHandle, "label": "扩容处理"},
		{"value": model.OpTypeWorkflowCreate, "label": "流程创建"},
		{"value": model.OpTypeWorkflowHandle, "label": "流程处理"},
		{"value": model.OpTypeUserCreate, "label": "用户创建"},
		{"value": model.OpTypeUserUpdate, "label": "用户更新"},
		{"value": model.OpTypeUserDelete, "label": "用户删除"},
		{"value": model.OpTypeRoleAssign, "label": "角色分配"},
		{"value": model.OpTypeWeComSyncUsers, "label": "企微成员同步"},
		{"value": model.OpTypeLogin, "label": "用户登录"},
	}
	util.Success(c, opTypes)
}

// GetLogRoles 获取角色列表
func (h *AdminHandler) GetLogRoles(c *gin.Context) {
	roles := []gin.H{
		{"value": model.RoleAdmin, "label": "系统管理员"},
		{"value": model.RolePurchase, "label": "采购"},
		{"value": model.RoleAssetAdmin, "label": "资产管理员"},
		{"value": model.RoleITEngineer, "label": "IT工程师"},
		{"value": model.RoleFinance, "label": "财务"},
		{"value": model.RoleEmployee, "label": "普通员工"},
	}
	util.Success(c, roles)
}

// maskAPIKey 隐藏API Key的部分内容
func maskAPIKey(key string) string {
	if key == "" {
		return ""
	}
	if len(key) > 8 {
		return key[:4] + "****" + key[len(key)-4:]
	}
	return "****"
}

// GetAIConfig 获取AI配置
func (h *AdminHandler) GetAIConfig(c *gin.Context) {
	config := util.GetAIConfig()
	config.LLM.APIKey = maskAPIKey(config.LLM.APIKey)
	config.Intent.APIKey = maskAPIKey(config.Intent.APIKey)
	config.Vector.APIKey = maskAPIKey(config.Vector.APIKey)
	util.Success(c, config)
}

// UpdateAIConfig 更新AI配置
func (h *AdminHandler) UpdateAIConfig(c *gin.Context) {
	var req util.AIConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 验证LLM必填字段
	if req.LLM.BaseURL == "" || req.LLM.Model == "" {
		util.BadRequest(c, "大语言模型的 Base URL 和模型名称为必填项")
		return
	}

	// 验证URL格式
	for _, ep := range []struct {
		name string
		url  string
	}{
		{"大语言模型", req.LLM.BaseURL},
		{"意图AI", req.Intent.BaseURL},
		{"向量AI", req.Vector.BaseURL},
	} {
		if ep.url != "" && !strings.HasPrefix(ep.url, "http://") && !strings.HasPrefix(ep.url, "https://") {
			util.BadRequest(c, ep.name+" Base URL必须以http://或https://开头")
			return
		}
	}

	// 验证超时时间
	if req.TimeoutSeconds <= 0 || req.TimeoutSeconds > 600 {
		req.TimeoutSeconds = 15
	}

	// 验证最大上下文数量
	if req.MaxContext <= 0 || req.MaxContext > 20 {
		req.MaxContext = 6
	}

	// 如果API Key是掩码值（含****），保留原值
	oldConfig := util.GetAIConfig()
	if strings.Contains(req.LLM.APIKey, "****") {
		req.LLM.APIKey = oldConfig.LLM.APIKey
	}
	if strings.Contains(req.Intent.APIKey, "****") {
		req.Intent.APIKey = oldConfig.Intent.APIKey
	}
	if strings.Contains(req.Vector.APIKey, "****") {
		req.Vector.APIKey = oldConfig.Vector.APIKey
	}

	// 更新配置
	if err := util.UpdateAIConfig(req); err != nil {
		util.InternalError(c, "保存配置失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		"更新AI配置",
		"ai_config",
		"system",
		"AI服务配置",
		"更新了AI服务配置",
		gin.H{
			"llm_model":       req.LLM.Model,
			"intent_model":    req.Intent.Model,
			"vector_model":    req.Vector.Model,
			"timeout_seconds": req.TimeoutSeconds,
			"enable_vector":   req.EnableVector,
			"max_context":     req.MaxContext,
			"allow_all_data":  req.AllowAllData,
		},
	)

	util.SuccessWithMessage(c, "配置保存成功", req)
}

// TestAIConfig 测试AI连接（按类型）
func (h *AdminHandler) TestAIConfig(c *gin.Context) {
	var req struct {
		Type    string `json:"type"`
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
		Model   string `json:"model"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 如果API Key是掩码值，从已有配置中获取
	if strings.Contains(req.APIKey, "****") {
		oldConfig := util.GetAIConfig()
		switch req.Type {
		case "intent":
			req.APIKey = oldConfig.Intent.APIKey
		case "vector":
			req.APIKey = oldConfig.Vector.APIKey
		default:
			req.APIKey = oldConfig.LLM.APIKey
		}
	}

	if req.BaseURL == "" || req.Model == "" {
		util.BadRequest(c, "Base URL 和模型名称为必填项")
		return
	}

	timeout := 15 * time.Second
	client := &http.Client{Timeout: timeout}

	// 向量AI测试嵌入接口，其余测试chat接口
	var testURL string
	var payloadBytes []byte
	var err error

	if req.Type == "vector" {
		testURL = strings.TrimSuffix(req.BaseURL, "/") + "/embeddings"
		payload := map[string]interface{}{
			"model": req.Model,
			"input": "测试连接",
		}
		payloadBytes, err = json.Marshal(payload)
	} else {
		testURL = strings.TrimSuffix(req.BaseURL, "/") + "/chat/completions"
		payload := map[string]interface{}{
			"model": req.Model,
			"messages": []map[string]string{
				{"role": "user", "content": "测试连接"},
			},
			"max_tokens": 5,
		}
		payloadBytes, err = json.Marshal(payload)
	}
	if err != nil {
		util.InternalError(c, "构建测试请求失败: "+err.Error())
		return
	}

	// SSRF 防护：校验目标 URL
	if operationErr := util.ValidateURL(testURL); operationErr != nil {
		util.BadRequest(c, "目标地址不安全: "+operationErr.Error())
		return
	}

	reqHTTP, err := http.NewRequest("POST", testURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		util.InternalError(c, "创建测试请求失败: "+err.Error())
		return
	}

	reqHTTP.Header.Set("Content-Type", "application/json")
	if req.APIKey != "" {
		reqHTTP.Header.Set("Authorization", "Bearer "+req.APIKey)
	}

	resp, err := client.Do(reqHTTP)
	if err != nil {
		util.InternalError(c, "连接测试失败: "+err.Error())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		util.InternalError(c, fmt.Sprintf("连接测试失败，状态码: %d, 响应: %s", resp.StatusCode, string(bodyBytes)))
		return
	}

	labels := map[string]string{"llm": "大语言模型", "intent": "意图AI", "vector": "向量AI"}
	label := labels[req.Type]
	if label == "" {
		label = "AI"
	}
	util.SuccessWithMessage(c, label+"连接测试成功", nil)
}
