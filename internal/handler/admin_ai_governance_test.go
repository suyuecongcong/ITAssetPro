package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/handler"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/router"
	"ITAssetPro/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type governanceResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func openGovernanceHandlerDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "admin-ai-governance.db")), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open governance database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AppSetting{}, &model.ToolDefinition{}, &model.AIToolVersion{},
		&model.AIToolAuditLog{}, &model.AIActionProposal{},
	); err != nil {
		t.Fatalf("migrate governance database: %v", err)
	}
	previous := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = previous
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func governanceRouter(t *testing.T, role string, userID int64) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", role)
		c.Set("roles", []string{role})
		c.Set("user_id", userID)
		c.Next()
	})
	adminGroup := r.Group("")
	adminGroup.Use(middleware.RoleAuth(model.RoleAdmin))
	h := handler.NewAdminHandler()
	bind := func(name string) gin.HandlerFunc {
		return func(c *gin.Context) {
			method := reflect.ValueOf(h).MethodByName(name)
			if !method.IsValid() {
				t.Fatalf("AdminHandler.%s is not implemented", name)
			}
			method.Call([]reflect.Value{reflect.ValueOf(c)})
		}
	}
	adminGroup.GET("/admin/api/ai-tools", bind("ListAITools"))
	adminGroup.POST("/admin/api/ai-tools/:id/versions", bind("CreateAIToolVersion"))
	adminGroup.POST("/admin/api/ai-tool-versions/:id/approve", bind("ApproveAIToolVersion"))
	adminGroup.POST("/admin/api/ai-tool-versions/:id/reject", bind("RejectAIToolVersion"))
	adminGroup.POST("/admin/api/ai-tools/:id/enable", bind("EnableAITool"))
	adminGroup.POST("/admin/api/ai-tools/:id/disable", bind("DisableAITool"))
	adminGroup.GET("/admin/api/ai-tool-settings", bind("GetAIToolSettings"))
	adminGroup.PUT("/admin/api/ai-tool-settings", bind("UpdateAIToolSettings"))
	adminGroup.GET("/admin/api/ai-tool-audits", bind("ListAIToolAudits"))
	return r
}

func governanceRequest(t *testing.T, r http.Handler, method, target string, payload any) (*httptest.ResponseRecorder, governanceResponse) {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	req := httptest.NewRequest(method, target, &body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var response governanceResponse
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response %s: %v", rec.Body.String(), err)
		}
	}
	return rec, response
}

func governanceRawRequest(t *testing.T, r http.Handler, method, target, payload string) (*httptest.ResponseRecorder, governanceResponse) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var response governanceResponse
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode raw response %s: %v", rec.Body.String(), err)
		}
	}
	return rec, response
}

func createLogicalTool(t *testing.T, db *gorm.DB, key string) model.ToolDefinition {
	t.Helper()
	tool := model.ToolDefinition{
		Name: key, Title: "Governed tool", Description: "test logical tool",
		Endpoint: "/legacy/only", Method: http.MethodGet, Enabled: true, AIEnabled: true,
	}
	if err := db.Create(&tool).Error; err != nil {
		t.Fatalf("create logical tool: %v", err)
	}
	return tool
}

func validVersionPayload(implementationKey string) map[string]any {
	return map[string]any{
		"implementation_key":    implementationKey,
		"operation_type":        model.AIToolOperationRead,
		"risk_level":            model.AIToolRiskNormal,
		"required_permissions":  []string{"asset.self.read"},
		"input_schema":          map[string]any{"type": "object", "properties": map[string]any{"limit": map[string]any{"type": "integer"}}, "required": []string{}, "additionalProperties": false},
		"parameter_policy":      map[string]any{"allowed": []string{"limit"}, "required": []string{}},
		"output_policy":         map[string]any{"allow": []string{"asset_no"}, "max_items": 50},
		"confirmation_required": false,
	}
}

func validVersionModel(implementationKey string) model.AIToolVersion {
	return model.AIToolVersion{
		ImplementationKey: implementationKey, OperationType: model.AIToolOperationRead,
		RiskLevel: model.AIToolRiskNormal, RequiredPermissions: `["asset.self.read"]`,
		InputSchema:     `{"type":"object","properties":{"limit":{"type":"integer"}},"required":[],"additionalProperties":false}`,
		ParameterPolicy: `{"allowed":["limit"],"required":[]}`,
		OutputPolicy:    `{"allow":["asset_no"],"max_items":50}`,
	}
}

func createPendingVersion(t *testing.T, db *gorm.DB, tool model.ToolDefinition, implementationKey string) model.AIToolVersion {
	t.Helper()
	version, err := model.CreateAIToolVersion(db, tool.ID, 71, validVersionModel(implementationKey))
	if err != nil {
		t.Fatalf("create pending version: %v", err)
	}
	return *version
}

func TestAdminAIToolGovernance(t *testing.T) {
	t.Run("normal/admin creates a pending version for a compiled logical tool", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		rec, response := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 81), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tools/%d/versions", tool.ID), validVersionPayload("asset.my.list"))
		if rec.Code != http.StatusOK || response.Code != 0 {
			t.Fatalf("create status=%d response=%s", rec.Code, rec.Body.String())
		}
		var version model.AIToolVersion
		if err := db.First(&version).Error; err != nil {
			t.Fatalf("load created version: %v", err)
		}
		if version.ReviewStatus != model.AIToolReviewPendingReview || version.CreatedBy != 81 || version.ToolDefinitionID != tool.ID {
			t.Fatalf("created version=%#v", version)
		}
	})

	t.Run("normal/admin approves a policy-valid pending version and activates it", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		rec, response := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 82), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
		if rec.Code != http.StatusOK || response.Code != 0 {
			t.Fatalf("approve status=%d response=%s", rec.Code, rec.Body.String())
		}
		if err := db.First(&tool, tool.ID).Error; err != nil {
			t.Fatalf("reload tool: %v", err)
		}
		if tool.ActiveVersionID == nil || *tool.ActiveVersionID != version.ID {
			t.Fatalf("active version=%v want %d", tool.ActiveVersionID, version.ID)
		}
	})

	t.Run("normal/admin rejection requires and accepts a reason", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		r := governanceRouter(t, model.RoleAdmin, 83)
		rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/reject", version.ID), map[string]any{"reason": ""})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("blank rejection reason status=%d body=%s", rec.Code, rec.Body.String())
		}
		rec, response := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/reject", version.ID), map[string]any{"reason": "output policy too broad"})
		if rec.Code != http.StatusOK || response.Code != 0 {
			t.Fatalf("reject status=%d response=%s", rec.Code, rec.Body.String())
		}
		if err := db.First(&version, version.ID).Error; err != nil || version.ReviewStatus != model.AIToolReviewRejected {
			t.Fatalf("rejected version=%#v err=%v", version, err)
		}
	})

	t.Run("boundary/editing an approved tool creates pending and preserves active", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		active := createPendingVersion(t, db, tool, tool.Name)
		if _, err := model.ReviewAIToolVersion(db, active.ID, 90, model.AIToolReviewApproved); err != nil {
			t.Fatalf("approve initial version: %v", err)
		}
		payload := validVersionPayload(tool.Name)
		payload["risk_level"] = model.AIToolRiskSensitive
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 84), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tools/%d/versions", tool.ID), payload)
		if rec.Code != http.StatusOK {
			t.Fatalf("edit status=%d body=%s", rec.Code, rec.Body.String())
		}
		var versions []model.AIToolVersion
		if err := db.Where("tool_definition_id = ?", tool.ID).Order("version").Find(&versions).Error; err != nil {
			t.Fatalf("load versions: %v", err)
		}
		if len(versions) != 2 || versions[1].ReviewStatus != model.AIToolReviewPendingReview {
			t.Fatalf("versions=%#v", versions)
		}
		if err := db.First(&tool, tool.ID).Error; err != nil || tool.ActiveVersionID == nil || *tool.ActiveVersionID != active.ID {
			t.Fatalf("active changed after edit: %#v err=%v", tool, err)
		}
	})

	t.Run("boundary/single tool disable immediately removes discovery and enable restores it", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		if _, err := model.ReviewAIToolVersion(db, version.ID, 90, model.AIToolReviewApproved); err != nil {
			t.Fatalf("approve version: %v", err)
		}
		r := governanceRouter(t, model.RoleAdmin, 85)
		rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tools/%d/disable", tool.ID), map[string]any{"confirmed": true})
		if rec.Code != http.StatusOK {
			t.Fatalf("disable status=%d body=%s", rec.Code, rec.Body.String())
		}
		actor := service.ActorContext{UserID: 500, EffectiveRoles: []string{model.RoleEmployee}, AuthenticatedAt: time.Now()}
		found, err := service.NewAIToolCatalog(db, &service.AIPolicyEngine{}).Discover(context.Background(), actor, "", 10)
		if err != nil || len(found) != 0 {
			t.Fatalf("disabled discovery=%#v err=%v", found, err)
		}
		rec, _ = governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tools/%d/enable", tool.ID), map[string]any{})
		if rec.Code != http.StatusOK {
			t.Fatalf("enable status=%d body=%s", rec.Code, rec.Body.String())
		}
		found, err = service.NewAIToolCatalog(db, &service.AIPolicyEngine{}).Discover(context.Background(), actor, "", 10)
		if err != nil || len(found) != 1 {
			t.Fatalf("enabled discovery=%#v err=%v", found, err)
		}
	})

	t.Run("boundary/global write defaults false and admin change roundtrips through DB", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		r := governanceRouter(t, model.RoleAdmin, 86)
		rec, response := governanceRequest(t, r, http.MethodGet, "/admin/api/ai-tool-settings", nil)
		if rec.Code != http.StatusOK || !strings.Contains(string(response.Data), `"write_enabled":false`) {
			t.Fatalf("default settings status=%d body=%s", rec.Code, rec.Body.String())
		}
		rec, _ = governanceRequest(t, r, http.MethodPut, "/admin/api/ai-tool-settings", map[string]any{"read_enabled": true, "write_enabled": true})
		if rec.Code != http.StatusOK {
			t.Fatalf("update settings status=%d body=%s", rec.Code, rec.Body.String())
		}
		settings, err := service.LoadAIToolSettings(db)
		if err != nil || !settings.ReadEnabled || !settings.WriteEnabled {
			t.Fatalf("settings=%#v err=%v", settings, err)
		}
	})

	t.Run("error/non-admin cannot access any governance endpoint", func(t *testing.T) {
		_ = openGovernanceHandlerDB(t)
		r := governanceRouter(t, model.RoleEmployee, 87)
		cases := []struct{ method, path string }{
			{http.MethodGet, "/admin/api/ai-tools"},
			{http.MethodPost, "/admin/api/ai-tools/1/versions"},
			{http.MethodPost, "/admin/api/ai-tool-versions/1/approve"},
			{http.MethodPost, "/admin/api/ai-tool-versions/1/reject"},
			{http.MethodPost, "/admin/api/ai-tools/1/enable"},
			{http.MethodPost, "/admin/api/ai-tools/1/disable"},
			{http.MethodGet, "/admin/api/ai-tool-settings"},
			{http.MethodPut, "/admin/api/ai-tool-settings"},
			{http.MethodGet, "/admin/api/ai-tool-audits"},
		}
		for _, tc := range cases {
			rec, _ := governanceRequest(t, r, tc.method, tc.path, map[string]any{})
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s status=%d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("error/arbitrary executable endpoint fields are rejected", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		payload := validVersionPayload(tool.Name)
		payload["endpoint"] = "https://attacker.invalid/run"
		payload["method"] = http.MethodPost
		payload["headers"] = map[string]string{"Authorization": "secret"}
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 88), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tools/%d/versions", tool.ID), payload)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("arbitrary endpoint status=%d body=%s", rec.Code, rec.Body.String())
		}
		var count int64
		_ = db.Model(&model.AIToolVersion{}).Count(&count).Error
		if count != 0 {
			t.Fatalf("arbitrary endpoint persisted %d versions", count)
		}
	})

	t.Run("error/unknown compiled implementation key is rejected", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 89), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tools/%d/versions", tool.ID), validVersionPayload("shell.exec"))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown implementation status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("error/write version without confirmation is rejected", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.return.request")
		payload := validVersionPayload(tool.Name)
		payload["operation_type"] = model.AIToolOperationWrite
		payload["required_permissions"] = []string{"asset.return.self"}
		payload["confirmation_required"] = false
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 90), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tools/%d/versions", tool.ID), payload)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unconfirmed write status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("error/approval rejects policy-invalid pending version", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		draft := validVersionModel(tool.Name)
		draft.ParameterPolicy = `{"allowed":["url"],"required":[]}`
		version, err := model.CreateAIToolVersion(db, tool.ID, 91, draft)
		if err != nil {
			t.Fatalf("create structurally valid draft: %v", err)
		}
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 92), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid policy approval status=%d body=%s", rec.Code, rec.Body.String())
		}
		if err := db.First(version, version.ID).Error; err != nil || version.ReviewStatus != model.AIToolReviewPendingReview {
			t.Fatalf("invalid version mutated=%#v err=%v", version, err)
		}
	})

	t.Run("boundary/approval accepts a valid policy with required runtime parameters", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		draft := validVersionModel(tool.Name)
		draft.InputSchema = `{"type":"object","properties":{"limit":{"type":"integer"}},"required":["limit"],"additionalProperties":false}`
		draft.ParameterPolicy = `{"allowed":["limit"],"required":["limit"]}`
		version, err := model.CreateAIToolVersion(db, tool.ID, 93, draft)
		if err != nil {
			t.Fatalf("create required-parameter draft: %v", err)
		}
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 94), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
		if rec.Code != http.StatusOK {
			t.Fatalf("valid required policy approval status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("error/stale review CAS rolls back and preserves the full conflicting row", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		reviewer := int64(501)
		reviewedAt := time.Date(2026, 9, 9, 10, 11, 12, 0, time.UTC)
		result := db.Set("allow_ai_tool_version_review", true).Model(&model.AIToolVersion{}).
			Where("id = ? AND review_status = ?", version.ID, model.AIToolReviewPendingReview).
			Updates(map[string]any{"review_status": model.AIToolReviewRejected, "reviewed_by": reviewer, "reviewed_at": reviewedAt})
		if result.Error != nil || result.RowsAffected != 1 {
			t.Fatalf("install concurrent review: rows=%d err=%v", result.RowsAffected, result.Error)
		}
		var conflicting model.AIToolVersion
		if err := db.First(&conflicting, version.ID).Error; err != nil {
			t.Fatalf("load conflicting row: %v", err)
		}
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 502), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
		if rec.Code != http.StatusConflict {
			t.Fatalf("stale approval status=%d body=%s", rec.Code, rec.Body.String())
		}
		var after model.AIToolVersion
		if err := db.First(&after, version.ID).Error; err != nil {
			t.Fatalf("load row after stale approval: %v", err)
		}
		if !reflect.DeepEqual(conflicting, after) {
			t.Fatalf("conflicting row changed\nbefore=%#v\nafter=%#v", conflicting, after)
		}
		if err := db.First(&tool, tool.ID).Error; err != nil || tool.ActiveVersionID != nil {
			t.Fatalf("stale approval partially activated tool=%#v err=%v", tool, err)
		}
	})

	t.Run("error/legacy delete disables referenced logical tool instead of deleting it", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		if err := db.Create(&model.AIToolAuditLog{TraceID: "audit-ref", UserID: 1, ToolKey: tool.Name, ToolVersion: version.Version, CreatedAt: time.Now()}).Error; err != nil {
			t.Fatalf("create audit reference: %v", err)
		}
		gin.SetMode(gin.TestMode)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/admin/api/tool-definitions/%d", tool.ID), nil)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(tool.ID, 10)}}
		handler.NewAdminHandler().DeleteToolDefinition(c)
		if rec.Code != http.StatusOK {
			t.Fatalf("legacy delete status=%d body=%s", rec.Code, rec.Body.String())
		}
		var preserved model.ToolDefinition
		if err := db.First(&preserved, tool.ID).Error; err != nil {
			t.Fatalf("referenced tool was deleted: %v", err)
		}
		if preserved.AIEnabled {
			t.Fatalf("referenced tool remained AI-enabled: %#v", preserved)
		}
	})

	t.Run("boundary/list reports active and pending versions without legacy executable fields", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		active := createPendingVersion(t, db, tool, tool.Name)
		if _, err := model.ReviewAIToolVersion(db, active.ID, 99, model.AIToolReviewApproved); err != nil {
			t.Fatalf("approve active: %v", err)
		}
		_ = createPendingVersion(t, db, tool, tool.Name)
		rec, response := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 93), http.MethodGet, "/admin/api/ai-tools?status=pending_review", nil)
		if rec.Code != http.StatusOK || !strings.Contains(string(response.Data), `"active_version"`) || !strings.Contains(string(response.Data), `"pending_versions"`) {
			t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
		}
		if strings.Contains(string(response.Data), `"endpoint"`) || strings.Contains(string(response.Data), `"method"`) {
			t.Fatalf("list exposed legacy executable fields: %s", response.Data)
		}
	})
}

func TestAdminAIToolGovernanceFixRound2(t *testing.T) {
	approveRaw := func(t *testing.T, body string) (*httptest.ResponseRecorder, model.AIToolVersion) {
		t.Helper()
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		rec, _ := governanceRawRequest(t, governanceRouter(t, model.RoleAdmin, 8101), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), body)
		var persisted model.AIToolVersion
		if err := db.First(&persisted, version.ID).Error; err != nil {
			t.Fatalf("reload reviewed version: %v", err)
		}
		return rec, persisted
	}

	t.Run("normal/approval accepts exactly one empty JSON object", func(t *testing.T) {
		rec, version := approveRaw(t, `{}`)
		if rec.Code != http.StatusOK || version.ReviewStatus != model.AIToolReviewApproved {
			t.Fatalf("exact empty object status=%d version=%#v body=%s", rec.Code, version, rec.Body.String())
		}
	})

	deleteTool := func(t *testing.T, id int64) *httptest.ResponseRecorder {
		t.Helper()
		gin.SetMode(gin.TestMode)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/admin/api/tool-definitions/%d", id), nil)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(id, 10)}}
		handler.NewAdminHandler().DeleteToolDefinition(c)
		return rec
	}

	t.Run("normal/legacy delete always returns an auditable soft-disable result", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		rec := deleteTool(t, tool.ID)
		var persisted model.ToolDefinition
		err := db.First(&persisted, tool.ID).Error
		if rec.Code != http.StatusOK || err != nil || persisted.Enabled || persisted.AIEnabled {
			t.Fatalf("soft-disable status=%d tool=%#v err=%v body=%s", rec.Code, persisted, err, rec.Body.String())
		}
		var response governanceResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode soft-disable response: %v", err)
		}
		var data map[string]any
		if err := json.Unmarshal(response.Data, &data); err != nil || data["id"] != strconv.FormatInt(tool.ID, 10) || data["action"] != "disabled" {
			t.Fatalf("auditable soft-disable response=%s err=%v", rec.Body.String(), err)
		}
	})

	t.Run("boundary/repeated legacy delete is idempotent", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		first := deleteTool(t, tool.ID)
		second := deleteTool(t, tool.ID)
		var persisted model.ToolDefinition
		err := db.First(&persisted, tool.ID).Error
		if first.Code != http.StatusOK || second.Code != http.StatusOK || err != nil || persisted.Enabled || persisted.AIEnabled {
			t.Fatalf("idempotent disable first=%d second=%d tool=%#v err=%v", first.Code, second.Code, persisted, err)
		}
	})

	t.Run("boundary/soft disable preserves versions and audit evidence", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		audit := model.AIToolAuditLog{TraceID: "round-two-evidence", ToolKey: tool.Name, ToolVersion: version.Version, CreatedAt: time.Now().UTC()}
		if err := db.Create(&audit).Error; err != nil {
			t.Fatalf("create audit evidence: %v", err)
		}
		if rec := deleteTool(t, tool.ID); rec.Code != http.StatusOK {
			t.Fatalf("soft-disable status=%d body=%s", rec.Code, rec.Body.String())
		}
		var toolCount, versionCount, auditCount int64
		_ = db.Model(&model.ToolDefinition{}).Where("id = ?", tool.ID).Count(&toolCount).Error
		_ = db.Model(&model.AIToolVersion{}).Where("id = ?", version.ID).Count(&versionCount).Error
		_ = db.Model(&model.AIToolAuditLog{}).Where("id = ?", audit.ID).Count(&auditCount).Error
		if toolCount != 1 || versionCount != 1 || auditCount != 1 {
			t.Fatalf("retained tool/version/audit counts=%d/%d/%d", toolCount, versionCount, auditCount)
		}
	})

	t.Run("boundary/a version can be created after a legacy soft disable", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		if rec := deleteTool(t, tool.ID); rec.Code != http.StatusOK {
			t.Fatalf("soft-disable status=%d body=%s", rec.Code, rec.Body.String())
		}
		version, err := model.CreateAIToolVersion(db, tool.ID, 8102, validVersionModel(tool.Name))
		if err != nil || version.ToolDefinitionID != tool.ID {
			t.Fatalf("create version after soft-disable version=%#v err=%v", version, err)
		}
	})

	contractCase := func(t *testing.T, mutate func(*model.AIToolVersion)) {
		t.Helper()
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		draft := validVersionModel(tool.Name)
		mutate(&draft)
		version, err := model.CreateAIToolVersion(db, tool.ID, 8103, draft)
		if err != nil {
			t.Fatalf("create contract draft: %v", err)
		}
		rec, _ := governanceRawRequest(t, governanceRouter(t, model.RoleAdmin, 8104), http.MethodPost,
			fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), `{}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid contract status=%d body=%s", rec.Code, rec.Body.String())
		}
		var persisted model.AIToolVersion
		if err := db.First(&persisted, version.ID).Error; err != nil || persisted.ReviewStatus != model.AIToolReviewPendingReview {
			t.Fatalf("invalid contract reviewed version=%#v err=%v", persisted, err)
		}
	}

	t.Run("error/approval rejects a schema missing additionalProperties", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) {
			version.InputSchema = `{"type":"object","properties":{"limit":{"type":"integer"}},"required":[]}`
		})
	})

	t.Run("error/approval rejects a schema allowing additionalProperties", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) {
			version.InputSchema = `{"type":"object","properties":{"limit":{"type":"integer"}},"required":[],"additionalProperties":true}`
		})
	})

	t.Run("error/approval rejects schema required absent from policy required", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) {
			version.InputSchema = `{"type":"object","properties":{"limit":{"type":"integer"}},"required":["limit"],"additionalProperties":false}`
		})
	})

	t.Run("error/approval rejects policy required absent from schema required", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) {
			version.ParameterPolicy = `{"allowed":["limit"],"required":["limit"]}`
		})
	})

	t.Run("error/approval rejects schema required absent from policy allowed", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) {
			version.InputSchema = `{"type":"object","properties":{"limit":{"type":"integer"}},"required":["limit"],"additionalProperties":false}`
			version.ParameterPolicy = `{"allowed":[],"required":["limit"]}`
		})
	})

	t.Run("error/approval rejects a null parameter policy", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) { version.ParameterPolicy = `null` })
	})

	invalidBodies := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"JSON null", "null"},
		{"malformed JSON", `{"`},
		{"array", `[]`},
		{"string scalar", `"approve"`},
		{"number scalar", `1`},
		{"boolean scalar", `true`},
		{"non-empty object", `{"confirm":true}`},
		{"trailing JSON", `{} {}`},
	}
	for _, tc := range invalidBodies {
		t.Run("error/approval rejects "+tc.name, func(t *testing.T) {
			rec, version := approveRaw(t, tc.body)
			if rec.Code != http.StatusBadRequest || version.ReviewStatus != model.AIToolReviewPendingReview {
				t.Fatalf("body %q status=%d version=%#v response=%s", tc.body, rec.Code, version, rec.Body.String())
			}
		})
	}
}

func TestAdminAIToolAudit(t *testing.T) {
	t.Run("normal/lists sanitized rows using every supported filter", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		createdAt := time.Date(2026, 9, 9, 8, 0, 0, 0, time.UTC)
		rows := []model.AIToolAuditLog{
			{TraceID: "visible", UserID: 321, EffectiveRoles: `["admin"]`, ToolKey: "asset.my.list", ToolVersion: 2, OperationType: "read", ResourceType: "it_asset", ResourceID: "A-7", SanitizedParams: `{"secret":"must-not-leak"}`, PolicyDecision: "allowed", ExecutionStatus: "succeeded", ResultReference: "result-7", ClientIP: "192.0.2.44", UserAgent: "private-agent", CreatedAt: createdAt},
			{TraceID: "filtered", UserID: 999, ToolKey: "workflow.my.pending", OperationType: "read", ResourceType: "workflow", ResourceID: "W-8", ExecutionStatus: "failed", CreatedAt: createdAt.Add(time.Hour)},
		}
		if err := db.Create(&rows).Error; err != nil {
			t.Fatalf("create audit rows: %v", err)
		}
		target := "/admin/api/ai-tool-audits?user_id=321&tool=asset.my.list&action=read&resource=A-7&result=succeeded&from=2026-09-09T07%3A00%3A00Z&to=2026-09-09T09%3A00%3A00Z"
		rec, response := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 94), http.MethodGet, target, nil)
		if rec.Code != http.StatusOK || !strings.Contains(string(response.Data), `"trace_id":"visible"`) || strings.Contains(string(response.Data), "filtered") {
			t.Fatalf("filtered audits status=%d body=%s", rec.Code, rec.Body.String())
		}
		for _, secret := range []string{"must-not-leak", "192.0.2.44", "private-agent", "effective_roles", "sanitized_params", "client_ip", "user_agent"} {
			if strings.Contains(rec.Body.String(), secret) {
				t.Fatalf("audit response leaked %q: %s", secret, rec.Body.String())
			}
		}
	})

	t.Run("boundary/invalid time filter is rejected", func(t *testing.T) {
		_ = openGovernanceHandlerDB(t)
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 95), http.MethodGet, "/admin/api/ai-tool-audits?from=yesterday", nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid time status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("error/audit mutation routes do not exist", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		r := gin.New()
		router.SetupRouter(r)
		for _, route := range r.Routes() {
			if strings.Contains(route.Path, "/admin/api/ai-tool-audits") && route.Method != http.MethodGet {
				t.Fatalf("unexpected audit mutation route: %s %s", route.Method, route.Path)
			}
		}
	})
}

func TestAdminAIToolGovernanceFixRound1(t *testing.T) {
	t.Run("normal/approved and enabled seeded default becomes discoverable", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		if err := model.EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("seed governed defaults: %v", err)
		}
		var tool model.ToolDefinition
		if err := db.Where("name = ?", "asset.my.list").First(&tool).Error; err != nil {
			t.Fatalf("load seeded logical tool: %v", err)
		}
		if tool.Enabled || tool.AIEnabled {
			t.Fatalf("seeded logical tool must start disabled: enabled=%v ai_enabled=%v", tool.Enabled, tool.AIEnabled)
		}
		var version model.AIToolVersion
		if err := db.Where("tool_definition_id = ?", tool.ID).First(&version).Error; err != nil {
			t.Fatalf("load seeded version: %v", err)
		}
		r := governanceRouter(t, model.RoleAdmin, 7001)
		if rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{}); rec.Code != http.StatusOK {
			t.Fatalf("approve seeded version status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tools/%d/enable", tool.ID), map[string]any{}); rec.Code != http.StatusOK {
			t.Fatalf("enable seeded tool status=%d body=%s", rec.Code, rec.Body.String())
		}
		actor := service.ActorContext{UserID: 7002, EffectiveRoles: []string{model.RoleEmployee}, AuthenticatedAt: time.Now().UTC()}
		found, err := service.NewAIToolCatalog(db, &service.AIPolicyEngine{}).Discover(context.Background(), actor, "asset", 10)
		if err != nil || len(found) != 1 || found[0].ToolKey != "asset.my.list" {
			t.Fatalf("seeded enabled discovery=%#v err=%v", found, err)
		}
	})

	t.Run("normal/all seeded defaults carry approvable compiled contracts", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		if err := model.EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("seed governed defaults: %v", err)
		}
		var versions []model.AIToolVersion
		if err := db.Order("id ASC").Find(&versions).Error; err != nil {
			t.Fatalf("load seeded versions: %v", err)
		}
		if len(versions) < 15 {
			t.Fatalf("seeded version count=%d", len(versions))
		}
		r := governanceRouter(t, model.RoleAdmin, 7003)
		for _, version := range versions {
			rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
			if rec.Code != http.StatusOK {
				t.Fatalf("approve seeded %s status=%d body=%s", version.ImplementationKey, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("normal/rejection reason persists and is exposed after reload", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		r := governanceRouter(t, model.RoleAdmin, 7004)
		if rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/reject", version.ID), map[string]any{"reason": "contract mismatch"}); rec.Code != http.StatusOK {
			t.Fatalf("reject status=%d body=%s", rec.Code, rec.Body.String())
		}
		rec, response := governanceRequest(t, r, http.MethodGet, "/admin/api/ai-tools?status=rejected", nil)
		if rec.Code != http.StatusOK || !strings.Contains(string(response.Data), `"review_reason":"contract mismatch"`) {
			t.Fatalf("persisted rejection reason status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("boundary/admin governance DTO identifiers are decimal strings", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		r := governanceRouter(t, model.RoleAdmin, 900719925474099)
		approveRec, approveResponse := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
		if approveRec.Code != http.StatusOK {
			t.Fatalf("approve status=%d body=%s", approveRec.Code, approveRec.Body.String())
		}
		var approved map[string]any
		if err := json.Unmarshal(approveResponse.Data, &approved); err != nil {
			t.Fatalf("decode approve data: %v", err)
		}
		approvedVersion, _ := approved["version"].(map[string]any)
		for _, key := range []string{"id", "tool_definition_id", "created_by", "reviewed_by"} {
			if _, ok := approvedVersion[key].(string); !ok {
				t.Fatalf("approve identifier %s=%#v (%T), want decimal string", key, approvedVersion[key], approvedVersion[key])
			}
		}
		listRec, listResponse := governanceRequest(t, r, http.MethodGet, "/admin/api/ai-tools", nil)
		if listRec.Code != http.StatusOK {
			t.Fatalf("tool list status=%d body=%s", listRec.Code, listRec.Body.String())
		}
		var listed []map[string]any
		if err := json.Unmarshal(listResponse.Data, &listed); err != nil || len(listed) != 1 {
			t.Fatalf("decode tool list=%#v err=%v", listed, err)
		}
		active, _ := listed[0]["active_version"].(map[string]any)
		for label, value := range map[string]any{"tool.id": listed[0]["id"], "active.id": active["id"], "active.created_by": active["created_by"], "active.reviewed_by": active["reviewed_by"]} {
			if _, ok := value.(string); !ok {
				t.Fatalf("list identifier %s=%#v (%T), want decimal string", label, value, value)
			}
		}
		createRec, createResponse := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tools/%d/versions", tool.ID), validVersionPayload(tool.Name))
		if createRec.Code != http.StatusOK {
			t.Fatalf("create version status=%d body=%s", createRec.Code, createRec.Body.String())
		}
		var created map[string]any
		if err := json.Unmarshal(createResponse.Data, &created); err != nil {
			t.Fatalf("decode created version: %v", err)
		}
		for _, key := range []string{"id", "tool_definition_id", "created_by"} {
			if _, ok := created[key].(string); !ok {
				t.Fatalf("create identifier %s=%#v (%T), want decimal string", key, created[key], created[key])
			}
		}
		audit := model.AIToolAuditLog{TraceID: "string-id", UserID: 900719925474098, ToolKey: tool.Name, ToolVersion: 1, OperationType: "read", CreatedAt: time.Now().UTC()}
		if err := db.Create(&audit).Error; err != nil {
			t.Fatalf("create audit: %v", err)
		}
		auditRec, auditResponse := governanceRequest(t, r, http.MethodGet, "/admin/api/ai-tool-audits", nil)
		if auditRec.Code != http.StatusOK {
			t.Fatalf("audit list status=%d body=%s", auditRec.Code, auditRec.Body.String())
		}
		var audits []map[string]any
		if err := json.Unmarshal(auditResponse.Data, &audits); err != nil || len(audits) != 1 {
			t.Fatalf("decode audits=%#v err=%v", audits, err)
		}
		for _, key := range []string{"id", "user_id"} {
			if _, ok := audits[0][key].(string); !ok {
				t.Fatalf("audit identifier %s=%#v (%T), want decimal string", key, audits[0][key], audits[0][key])
			}
		}
	})

	t.Run("boundary/renaming a referenced logical tool cannot orphan evidence on legacy delete", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		audit := model.AIToolAuditLog{TraceID: "stable-reference", UserID: 7009, ToolKey: tool.Name, ToolVersion: version.Version, CreatedAt: time.Now().UTC()}
		if err := db.Create(&audit).Error; err != nil {
			t.Fatalf("create stable audit evidence: %v", err)
		}
		if err := db.Model(&model.ToolDefinition{}).Where("id = ?", tool.ID).Update("name", "asset.my.list.renamed").Error; err != nil {
			t.Fatalf("rename logical tool: %v", err)
		}
		gin.SetMode(gin.TestMode)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/admin/api/tool-definitions/%d", tool.ID), nil)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(tool.ID, 10)}}
		handler.NewAdminHandler().DeleteToolDefinition(c)
		var preserved model.ToolDefinition
		err := db.First(&preserved, tool.ID).Error
		if rec.Code != http.StatusOK || err != nil || preserved.Enabled || preserved.AIEnabled {
			t.Fatalf("renamed referenced delete status=%d tool=%#v err=%v body=%s", rec.Code, preserved, err, rec.Body.String())
		}
		var auditCount int64
		if countErr := db.Model(&model.AIToolAuditLog{}).Where("id = ?", audit.ID).Count(&auditCount).Error; countErr != nil || auditCount != 1 {
			t.Fatalf("stable evidence count=%d err=%v", auditCount, countErr)
		}
	})

	t.Run("boundary/versioned logical tool is disabled rather than hard deleted without evidence", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		_ = createPendingVersion(t, db, tool, tool.Name)
		gin.SetMode(gin.TestMode)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/admin/api/tool-definitions/%d", tool.ID), nil)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(tool.ID, 10)}}
		handler.NewAdminHandler().DeleteToolDefinition(c)
		var preserved model.ToolDefinition
		err := db.First(&preserved, tool.ID).Error
		if rec.Code != http.StatusOK || err != nil || preserved.Enabled || preserved.AIEnabled {
			t.Fatalf("versioned delete status=%d tool=%#v err=%v body=%s", rec.Code, preserved, err, rec.Body.String())
		}
	})

	t.Run("boundary/direct audit update is rejected and full row is unchanged", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		row := model.AIToolAuditLog{TraceID: "immutable-update", UserID: 7010, ToolKey: "asset.my.list", ToolVersion: 1, OperationType: "read", ExecutionStatus: "succeeded", CreatedAt: time.Now().UTC()}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("create audit: %v", err)
		}
		before := row
		if err := db.Model(&row).Update("execution_status", "failed").Error; err == nil {
			t.Fatal("direct audit update unexpectedly succeeded")
		}
		var after model.AIToolAuditLog
		if err := db.First(&after, row.ID).Error; err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("audit row changed\nbefore=%#v\nafter=%#v\nerr=%v", before, after, err)
		}
	})

	t.Run("boundary/direct audit delete is rejected and row remains", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		row := model.AIToolAuditLog{TraceID: "immutable-delete", UserID: 7011, ToolKey: "asset.my.list", ToolVersion: 1, CreatedAt: time.Now().UTC()}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("create audit: %v", err)
		}
		if err := db.Delete(&row).Error; err == nil {
			t.Fatal("direct audit delete unexpectedly succeeded")
		}
		var count int64
		if err := db.Model(&model.AIToolAuditLog{}).Where("id = ?", row.ID).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("audit row count=%d err=%v", count, err)
		}
	})

	t.Run("boundary/stale rejection preserves the first reason and full reviewed row", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		r := governanceRouter(t, model.RoleAdmin, 7012)
		if rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/reject", version.ID), map[string]any{"reason": "first reason"}); rec.Code != http.StatusOK {
			t.Fatalf("first reject status=%d body=%s", rec.Code, rec.Body.String())
		}
		var before model.AIToolVersion
		if err := db.First(&before, version.ID).Error; err != nil {
			t.Fatalf("load first reviewed row: %v", err)
		}
		rec, _ := governanceRequest(t, r, http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/reject", version.ID), map[string]any{"reason": "stale overwrite"})
		if rec.Code != http.StatusConflict {
			t.Fatalf("stale reject status=%d body=%s", rec.Code, rec.Body.String())
		}
		var after model.AIToolVersion
		if err := db.First(&after, version.ID).Error; err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("stale rejection changed full row\nbefore=%#v\nafter=%#v\nerr=%v", before, after, err)
		}
		listRec, listResponse := governanceRequest(t, r, http.MethodGet, "/admin/api/ai-tools?status=rejected", nil)
		if listRec.Code != http.StatusOK || !strings.Contains(string(listResponse.Data), `"review_reason":"first reason"`) || strings.Contains(string(listResponse.Data), "stale overwrite") {
			t.Fatalf("stale reason persistence status=%d body=%s", listRec.Code, listRec.Body.String())
		}
	})

	t.Run("error/approval rejects unknown executable fields in its body", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		payload := map[string]any{"url": "https://attacker.invalid", "method": "POST", "headers": map[string]string{"Authorization": "secret"}, "sql": "DROP TABLE assets"}
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 7020), http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), payload)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown approval body status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("error/approval rejects malformed JSON body without reviewing", func(t *testing.T) {
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		version := createPendingVersion(t, db, tool, tool.Name)
		rec, _ := governanceRawRequest(t, governanceRouter(t, model.RoleAdmin, 7021), http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), `{"url":`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("malformed approval body status=%d body=%s", rec.Code, rec.Body.String())
		}
		var after model.AIToolVersion
		if err := db.First(&after, version.ID).Error; err != nil || after.ReviewStatus != model.AIToolReviewPendingReview {
			t.Fatalf("malformed approval reviewed row=%#v err=%v", after, err)
		}
	})

	contractCase := func(t *testing.T, mutate func(*model.AIToolVersion)) {
		t.Helper()
		db := openGovernanceHandlerDB(t)
		tool := createLogicalTool(t, db, "asset.my.list")
		draft := validVersionModel(tool.Name)
		mutate(&draft)
		version, err := model.CreateAIToolVersion(db, tool.ID, 7022, draft)
		if err != nil {
			t.Fatalf("create structurally valid contract draft: %v", err)
		}
		rec, _ := governanceRequest(t, governanceRouter(t, model.RoleAdmin, 7023), http.MethodPost, fmt.Sprintf("/admin/api/ai-tool-versions/%d/approve", version.ID), map[string]any{})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid compiled contract status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	t.Run("error/approval rejects an implementation-incompatible input schema", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) { version.InputSchema = `{"type":"array"}` })
	})

	t.Run("error/approval rejects parameters absent from the reviewed input schema", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) {
			version.ParameterPolicy = `{"allowed":["not_compiled"],"required":[]}`
		})
	})

	t.Run("error/approval rejects an empty output allowlist", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) { version.OutputPolicy = `{}` })
	})

	t.Run("error/approval rejects unknown output fields", func(t *testing.T) {
		contractCase(t, func(version *model.AIToolVersion) { version.OutputPolicy = `{"allow":["password"],"max_items":10}` })
	})
}
