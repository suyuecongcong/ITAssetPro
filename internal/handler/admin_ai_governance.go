package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type adminAIToolVersionInput struct {
	ImplementationKey    string          `json:"implementation_key"`
	OperationType        string          `json:"operation_type"`
	RiskLevel            string          `json:"risk_level"`
	RequiredPermissions  []string        `json:"required_permissions"`
	InputSchema          json.RawMessage `json:"input_schema"`
	ParameterPolicy      json.RawMessage `json:"parameter_policy"`
	OutputPolicy         json.RawMessage `json:"output_policy"`
	ConfirmationRequired bool            `json:"confirmation_required"`
}

type adminAIToolVersionView struct {
	ID                   string         `json:"id"`
	ToolDefinitionID     string         `json:"tool_definition_id"`
	Version              int            `json:"version"`
	ImplementationKey    string         `json:"implementation_key"`
	OperationType        string         `json:"operation_type"`
	RiskLevel            string         `json:"risk_level"`
	RequiredPermissions  []string       `json:"required_permissions"`
	InputSchema          map[string]any `json:"input_schema"`
	ParameterPolicy      map[string]any `json:"parameter_policy"`
	OutputPolicy         map[string]any `json:"output_policy"`
	ConfirmationRequired bool           `json:"confirmation_required"`
	ReviewStatus         string         `json:"review_status"`
	ReviewedBy           *string        `json:"reviewed_by"`
	ReviewedAt           *time.Time     `json:"reviewed_at"`
	ReviewReason         string         `json:"review_reason"`
	CreatedBy            string         `json:"created_by"`
	CreatedAt            time.Time      `json:"created_at"`
}

type adminAIToolView struct {
	ID              string                   `json:"id"`
	LogicalKey      string                   `json:"logical_key"`
	Title           string                   `json:"title"`
	Description     string                   `json:"description"`
	AIEnabled       bool                     `json:"ai_enabled"`
	ActiveVersion   *adminAIToolVersionView  `json:"active_version"`
	PendingVersions []adminAIToolVersionView `json:"pending_versions"`
	OtherVersions   []adminAIToolVersionView `json:"other_versions"`
}

func decodeAdminJSON(c *gin.Context, target any) error {
	decoder := json.NewDecoder(io.LimitReader(c.Request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON")
		}
		return err
	}
	return nil
}

func decodeEmptyAdminJSONObject(c *gin.Context) error {
	var request map[string]json.RawMessage
	if err := decodeAdminJSON(c, &request); err != nil {
		return err
	}
	if request == nil || len(request) != 0 {
		return fmt.Errorf("approval body must be an empty JSON object")
	}
	return nil
}

func currentAdminUserID(c *gin.Context) (int64, bool) {
	value, ok := c.Get("user_id")
	if !ok {
		return 0, false
	}
	switch typed := value.(type) {
	case int64:
		return typed, typed > 0
	case int:
		return int64(typed), typed > 0
	case uint:
		return int64(typed), typed > 0
	default:
		return 0, false
	}
}

func adminAIToolVersionFromInput(input adminAIToolVersionInput) (model.AIToolVersion, error) {
	permissions, err := json.Marshal(input.RequiredPermissions)
	if err != nil {
		return model.AIToolVersion{}, err
	}
	version := model.AIToolVersion{
		ImplementationKey:    strings.TrimSpace(input.ImplementationKey),
		OperationType:        strings.TrimSpace(input.OperationType),
		RiskLevel:            strings.TrimSpace(input.RiskLevel),
		RequiredPermissions:  string(permissions),
		InputSchema:          string(input.InputSchema),
		ParameterPolicy:      string(input.ParameterPolicy),
		OutputPolicy:         string(input.OutputPolicy),
		ConfirmationRequired: input.ConfirmationRequired,
	}
	if !service.IsCompiledAIToolImplementation(version.ImplementationKey, version.OperationType) {
		return model.AIToolVersion{}, fmt.Errorf("implementation_key is not registered for operation_type")
	}
	return version, nil
}

func validateAdminAIToolPolicy(version model.AIToolVersion) error {
	if err := service.ValidateCompiledAIToolContract(version); err != nil {
		return err
	}
	actor := service.ActorContext{
		UserID:           1,
		EffectiveRoles:   []string{model.RoleAdmin, model.RoleAssetAdmin, model.RoleITEngineer, model.RoleEmployee},
		ScopedITEngineer: true,
		AuthenticatedAt:  time.Now().UTC(),
	}
	decision := (&service.AIPolicyEngine{}).AuthorizeTool(actor, version)
	if !decision.Allowed {
		return fmt.Errorf("required permission policy is invalid: %s", decision.Reason)
	}
	if _, err := (&service.AIPolicyEngine{}).ValidateParameters(version, map[string]any{}); err != nil {
		var aiErr *service.AIError
		if !errors.As(err, &aiErr) || aiErr.Code != service.AIErrorCodeClarification {
			return fmt.Errorf("parameter policy is invalid: %w", err)
		}
	}
	return nil
}

// CreateAIToolVersion creates an immutable pending snapshot for a known logical tool.
func (h *AdminHandler) CreateAIToolVersion(c *gin.Context) {
	logicalID, err := util.ParseIDParam(c, "id")
	if err != nil || logicalID <= 0 {
		util.BadRequest(c, "参数错误")
		return
	}
	creatorID, ok := currentAdminUserID(c)
	if !ok {
		util.Unauthorized(c, "请先登录")
		return
	}
	var input adminAIToolVersionInput
	if operationErr := decodeAdminJSON(c, &input); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}
	draft, err := adminAIToolVersionFromInput(input)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	version, err := model.CreateAIToolVersion(model.DB, logicalID, creatorID, draft)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	util.Success(c, decodeVersionView(*version))
}

// ApproveAIToolVersion validates the compiled mapping and policy before CAS review.
func (h *AdminHandler) ApproveAIToolVersion(c *gin.Context) {
	if err := decodeEmptyAdminJSONObject(c); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	h.reviewAIToolVersion(c, model.AIToolReviewApproved, "")
}

// RejectAIToolVersion rejects a pending version with a required human reason.
func (h *AdminHandler) RejectAIToolVersion(c *gin.Context) {
	var request struct {
		Reason string `json:"reason"`
	}
	if err := decodeAdminJSON(c, &request); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if request.Reason == "" {
		util.BadRequest(c, "拒绝原因不能为空")
		return
	}
	h.reviewAIToolVersion(c, model.AIToolReviewRejected, request.Reason)
}

func (h *AdminHandler) reviewAIToolVersion(c *gin.Context, decision, reason string) {
	versionID, err := util.ParseIDParam(c, "id")
	if err != nil || versionID <= 0 {
		util.BadRequest(c, "参数错误")
		return
	}
	reviewerID, ok := currentAdminUserID(c)
	if !ok {
		util.Unauthorized(c, "请先登录")
		return
	}
	var version model.AIToolVersion
	if operationErr := model.DB.First(&version, versionID).Error; operationErr != nil {
		if errors.Is(operationErr, gorm.ErrRecordNotFound) {
			util.NotFound(c, "工具版本不存在")
			return
		}
		util.InternalError(c, "加载工具版本失败")
		return
	}
	if decision == model.AIToolReviewApproved {
		if operationErr := validateAdminAIToolPolicy(version); operationErr != nil {
			util.BadRequest(c, operationErr.Error())
			return
		}
	}
	reviewed, err := model.ReviewAIToolVersionWithReason(model.DB, versionID, reviewerID, decision, reason)
	if err != nil {
		if strings.Contains(err.Error(), "transition") || strings.Contains(err.Error(), "conflict") || strings.Contains(err.Error(), "not active") {
			c.JSON(http.StatusConflict, util.Response{Code: http.StatusConflict, Message: "工具版本已被其他审核操作更新"})
			return
		}
		util.BadRequest(c, err.Error())
		return
	}
	util.Success(c, gin.H{"version": decodeVersionView(*reviewed), "reason": reason})
}

func setAIToolEnabled(c *gin.Context, enabled bool) {
	id, err := util.ParseIDParam(c, "id")
	if err != nil || id <= 0 {
		util.BadRequest(c, "参数错误")
		return
	}
	if !enabled {
		var request struct {
			Confirmed bool `json:"confirmed"`
		}
		if err := decodeAdminJSON(c, &request); err != nil || !request.Confirmed {
			util.BadRequest(c, "停用工具需要明确确认")
			return
		}
	}
	result := model.DB.Model(&model.ToolDefinition{}).Where("id = ?", id).Updates(map[string]any{"enabled": enabled, "ai_enabled": enabled})
	if result.Error != nil {
		util.InternalError(c, "更新工具开关失败")
		return
	}
	if result.RowsAffected != 1 {
		util.NotFound(c, "工具不存在")
		return
	}
	util.Success(c, gin.H{"id": strconv.FormatInt(id, 10), "ai_enabled": enabled})
}

// EnableAITool enables discovery for one governed logical tool.
func (h *AdminHandler) EnableAITool(c *gin.Context) { setAIToolEnabled(c, true) }

// DisableAITool disables discovery for one governed logical tool.
func (h *AdminHandler) DisableAITool(c *gin.Context) { setAIToolEnabled(c, false) }

// GetAIToolSettings returns runtime kill-switch values with secure defaults.
func (h *AdminHandler) GetAIToolSettings(c *gin.Context) {
	settings, err := service.LoadAIToolSettings(model.DB)
	if err != nil {
		util.InternalError(c, "加载 AI 工具开关失败")
		return
	}
	util.Success(c, gin.H{"read_enabled": settings.ReadEnabled, "write_enabled": settings.WriteEnabled})
}

// UpdateAIToolSettings persists both global kill switches atomically.
func (h *AdminHandler) UpdateAIToolSettings(c *gin.Context) {
	var request struct {
		ReadEnabled  *bool `json:"read_enabled"`
		WriteEnabled *bool `json:"write_enabled"`
	}
	if err := decodeAdminJSON(c, &request); err != nil || request.ReadEnabled == nil || request.WriteEnabled == nil {
		util.BadRequest(c, "read_enabled 与 write_enabled 必须为布尔值")
		return
	}
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		rows := []model.AppSetting{
			{Key: service.AIToolReadEnabledSettingKey, Value: strconv.FormatBool(*request.ReadEnabled)},
			{Key: service.AIToolWriteEnabledSettingKey, Value: strconv.FormatBool(*request.WriteEnabled)},
		}
		for _, row := range rows {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		util.InternalError(c, "保存 AI 工具开关失败")
		return
	}
	util.Success(c, gin.H{"read_enabled": *request.ReadEnabled, "write_enabled": *request.WriteEnabled})
}

func decodeVersionView(version model.AIToolVersion) adminAIToolVersionView {
	var reviewedBy *string
	if version.ReviewedBy != nil {
		value := strconv.FormatInt(*version.ReviewedBy, 10)
		reviewedBy = &value
	}
	view := adminAIToolVersionView{
		ID: strconv.FormatInt(version.ID, 10), ToolDefinitionID: strconv.FormatInt(version.ToolDefinitionID, 10), Version: version.Version,
		ImplementationKey: version.ImplementationKey, OperationType: version.OperationType,
		RiskLevel: version.RiskLevel, ConfirmationRequired: version.ConfirmationRequired,
		ReviewStatus: version.ReviewStatus, ReviewedBy: reviewedBy, ReviewedAt: version.ReviewedAt,
		ReviewReason: version.ReviewReason, CreatedBy: strconv.FormatInt(version.CreatedBy, 10), CreatedAt: version.CreatedAt,
	}
	_ = json.Unmarshal([]byte(version.RequiredPermissions), &view.RequiredPermissions)
	_ = json.Unmarshal([]byte(version.InputSchema), &view.InputSchema)
	_ = json.Unmarshal([]byte(version.ParameterPolicy), &view.ParameterPolicy)
	_ = json.Unmarshal([]byte(version.OutputPolicy), &view.OutputPolicy)
	return view
}

// ListAITools lists logical tools with immutable version snapshots.
func (h *AdminHandler) ListAITools(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	if status != "" && status != model.AIToolReviewPendingReview && status != model.AIToolReviewApproved && status != model.AIToolReviewRejected {
		util.BadRequest(c, "不支持的审核状态")
		return
	}
	var tools []model.ToolDefinition
	query := model.DB.Model(&model.ToolDefinition{})
	if status != "" {
		query = query.Where("EXISTS (SELECT 1 FROM ai_tool_versions v WHERE v.tool_definition_id = tool_definitions.id AND v.review_status = ?)", status)
	}
	if err := query.Order("name ASC").Find(&tools).Error; err != nil {
		util.InternalError(c, "加载 AI 工具失败")
		return
	}
	views := make([]adminAIToolView, 0, len(tools))
	for _, tool := range tools {
		var versions []model.AIToolVersion
		if err := model.DB.Where("tool_definition_id = ?", tool.ID).Order("version DESC").Find(&versions).Error; err != nil {
			util.InternalError(c, "加载 AI 工具版本失败")
			return
		}
		view := adminAIToolView{
			ID: strconv.FormatInt(tool.ID, 10), LogicalKey: tool.Name, Title: tool.Title,
			Description: tool.Description, AIEnabled: tool.AIEnabled,
			PendingVersions: make([]adminAIToolVersionView, 0), OtherVersions: make([]adminAIToolVersionView, 0),
		}
		for _, version := range versions {
			versionView := decodeVersionView(version)
			if tool.ActiveVersionID != nil && version.ID == *tool.ActiveVersionID {
				active := versionView
				view.ActiveVersion = &active
			} else if version.ReviewStatus == model.AIToolReviewPendingReview {
				view.PendingVersions = append(view.PendingVersions, versionView)
			} else {
				view.OtherVersions = append(view.OtherVersions, versionView)
			}
		}
		views = append(views, view)
	}
	util.Success(c, views)
}

type adminAIToolAuditView struct {
	ID              string    `json:"id"`
	TraceID         string    `json:"trace_id"`
	UserID          string    `json:"user_id"`
	ToolKey         string    `json:"tool_key"`
	ToolVersion     int       `json:"tool_version"`
	OperationType   string    `json:"operation_type"`
	ResourceType    string    `json:"resource_type"`
	ResourceID      string    `json:"resource_id"`
	PolicyDecision  string    `json:"policy_decision"`
	ExecutionStatus string    `json:"execution_status"`
	ResultReference string    `json:"result_reference"`
	ErrorCode       string    `json:"error_code"`
	CreatedAt       time.Time `json:"created_at"`
}

func parseAuditTime(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// ListAIToolAudits returns an immutable, sanitized projection of audit evidence.
func (h *AdminHandler) ListAIToolAudits(c *gin.Context) {
	from, err := parseAuditTime(c.Query("from"))
	if err != nil {
		util.BadRequest(c, "from 必须为 RFC3339 时间")
		return
	}
	to, err := parseAuditTime(c.Query("to"))
	if err != nil || (from != nil && to != nil && from.After(*to)) {
		util.BadRequest(c, "to 必须为有效且不早于 from 的 RFC3339 时间")
		return
	}
	query := model.DB.Model(&model.AIToolAuditLog{})
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		userID, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || userID <= 0 {
			util.BadRequest(c, "user_id 无效")
			return
		}
		query = query.Where("user_id = ?", userID)
	}
	if value := strings.TrimSpace(c.Query("tool")); value != "" {
		query = query.Where("tool_key = ?", value)
	}
	if value := strings.TrimSpace(c.Query("action")); value != "" {
		query = query.Where("operation_type = ?", value)
	}
	if value := strings.TrimSpace(c.Query("resource")); value != "" {
		query = query.Where("resource_type = ? OR resource_id = ?", value, value)
	}
	if value := strings.TrimSpace(c.Query("result")); value != "" {
		query = query.Where("execution_status = ? OR policy_decision = ?", value, value)
	}
	if from != nil {
		query = query.Where("created_at >= ?", *from)
	}
	if to != nil {
		query = query.Where("created_at <= ?", *to)
	}
	var rows []model.AIToolAuditLog
	if err := query.Order("created_at DESC, id DESC").Limit(200).Find(&rows).Error; err != nil {
		util.InternalError(c, "加载 AI 工具审计失败")
		return
	}
	views := make([]adminAIToolAuditView, 0, len(rows))
	for _, row := range rows {
		views = append(views, adminAIToolAuditView{
			ID: strconv.FormatInt(row.ID, 10), TraceID: row.TraceID, UserID: strconv.FormatInt(row.UserID, 10),
			ToolKey: row.ToolKey, ToolVersion: row.ToolVersion, OperationType: row.OperationType,
			ResourceType: row.ResourceType, ResourceID: row.ResourceID,
			PolicyDecision: row.PolicyDecision, ExecutionStatus: row.ExecutionStatus,
			ResultReference: row.ResultReference, ErrorCode: row.ErrorCode, CreatedAt: row.CreatedAt,
		})
	}
	util.Success(c, views)
}
