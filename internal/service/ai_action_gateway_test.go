package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const (
	gatewayDefaultParameterPolicy = `{"allowed":["asset_no","category","department_id","id","keyword","limit","location","query","status","workflow_id"],"required":[]}`
	gatewayDefaultOutputPolicy    = `{"allow":["asset_no","name","category","brand","model","status"],"max_items":50}`
)

type gatewayToolFixture struct {
	Key                  string
	ImplementationKey    string
	Permission           string
	ParameterPolicy      string
	OutputPolicy         string
	Enabled              bool
	AIEnabled            bool
	Active               bool
	ReviewStatus         string
	OperationType        string
	ConfirmationRequired bool
}

func openAIGatewayTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ai-gateway.db")), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open gateway test database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AppSetting{},
		&model.ToolDefinition{},
		&model.AIToolVersion{},
		&model.AIToolAuditLog{},
		&model.AIActionProposal{},
		&model.ITAsset{},
	); err != nil {
		t.Fatalf("migrate gateway test database: %v", err)
	}
	if sqlDB, sqlErr := db.DB(); sqlErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	return db
}

func gatewayActor(userID int64, roles ...string) ActorContext {
	return ActorContext{
		UserID:           userID,
		SessionID:        91,
		EffectiveRoles:   append([]string(nil), roles...),
		AuthenticatedAt:  time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC),
		RequestID:        "request-gateway",
		ClientIP:         "192.0.2.10",
		UserAgent:        "gateway-test-agent",
		DepartmentScopes: []int64{7},
	}
}

func createGatewayTool(t *testing.T, db *gorm.DB, fixture gatewayToolFixture) (model.ToolDefinition, model.AIToolVersion) {
	t.Helper()
	if fixture.Key == "" {
		fixture.Key = "asset.my.list"
	}
	if fixture.ImplementationKey == "" {
		fixture.ImplementationKey = fixture.Key
	}
	if fixture.Permission == "" {
		fixture.Permission = "asset.self.read"
	}
	if fixture.ParameterPolicy == "" {
		fixture.ParameterPolicy = gatewayDefaultParameterPolicy
	}
	if fixture.OutputPolicy == "" {
		fixture.OutputPolicy = gatewayDefaultOutputPolicy
	}
	if fixture.ReviewStatus == "" {
		fixture.ReviewStatus = model.AIToolReviewApproved
	}
	if fixture.OperationType == "" {
		fixture.OperationType = model.AIToolOperationRead
	}
	tool := model.ToolDefinition{
		Name: fixture.Key, Title: fixture.Key, Description: "Gateway fixture " + fixture.Key,
		Enabled: fixture.Enabled, AIEnabled: fixture.AIEnabled,
	}
	if err := db.Create(&tool).Error; err != nil {
		t.Fatalf("create logical tool %q: %v", fixture.Key, err)
	}
	if err := db.Model(&model.ToolDefinition{}).Where("id = ?", tool.ID).Updates(map[string]any{
		"enabled": fixture.Enabled, "ai_enabled": fixture.AIEnabled,
	}).Error; err != nil {
		t.Fatalf("persist logical tool switches %q: %v", fixture.Key, err)
	}
	tool.Enabled = fixture.Enabled
	tool.AIEnabled = fixture.AIEnabled
	version := model.AIToolVersion{
		ToolDefinitionID: tool.ID, Version: 1, ImplementationKey: fixture.ImplementationKey,
		OperationType: fixture.OperationType, RiskLevel: model.AIToolRiskNormal,
		RequiredPermissions: fmt.Sprintf(`[%q]`, fixture.Permission), InputSchema: `{"type":"object"}`,
		ParameterPolicy: fixture.ParameterPolicy, OutputPolicy: fixture.OutputPolicy,
		ConfirmationRequired: fixture.ConfirmationRequired, ReviewStatus: fixture.ReviewStatus, CreatedBy: 1,
	}
	if err := db.Create(&version).Error; err != nil {
		t.Fatalf("create tool version %q: %v", fixture.Key, err)
	}
	if fixture.Active {
		if err := db.Model(&model.ToolDefinition{}).Where("id = ?", tool.ID).Update("active_version_id", version.ID).Error; err != nil {
			t.Fatalf("activate tool %q: %v", fixture.Key, err)
		}
		tool.ActiveVersionID = &version.ID
	}
	return tool, version
}

func newGatewayUnderTest(db *gorm.DB) (*AIActionGateway, *AIToolRegistry) {
	asset := &AIAssetQueryService{DB: db}
	workflow := &AIWorkflowQueryService{DB: db}
	registry := NewAIToolRegistry(asset, workflow)
	return NewAIActionGateway(db, registry, &AIPolicyEngine{}), registry
}

func assertGatewayAIError(t *testing.T, err error, code string) *AIError {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want %q", code)
	}
	var aiErr *AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("error %T = %v, want *AIError", err, err)
	}
	if aiErr.Code != code {
		t.Fatalf("AI error code = %q, want %q", aiErr.Code, code)
	}
	return aiErr
}

func gatewayPayloadJSON(t *testing.T, payload any) any {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal gateway payload: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode gateway payload: %v", err)
	}
	return decoded
}

func TestAIActionGateway(t *testing.T) {
	t.Run("normal/approved enabled active read executes static implementation", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		ownerID := int64(41)
		asset := model.ITAsset{AssetNo: "IT-GATEWAY-1", Name: "Gateway laptop", SN: "SN-GATEWAY-1", Category: model.CategoryLaptop, Status: model.ITAssetStatusInUse, ResponsibleUserID: &ownerID}
		if err := db.Create(&asset).Error; err != nil {
			t.Fatalf("create assigned asset: %v", err)
		}
		gateway, _ := newGatewayUnderTest(db)

		result, err := gateway.ExecuteRead(context.Background(), gatewayActor(ownerID, model.RoleEmployee), "asset.my.list", map[string]any{"limit": 10})
		if err != nil {
			t.Fatalf("execute governed read: %v", err)
		}
		items, ok := gatewayPayloadJSON(t, result.Payload).([]any)
		if !ok || len(items) != 1 || items[0].(map[string]any)["asset_no"] != "IT-GATEWAY-1" {
			t.Fatalf("gateway payload = %#v, want assigned asset", result.Payload)
		}
	})

	t.Run("normal/success and denial create sanitized audits", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		actor := gatewayActor(42, model.RoleEmployee)
		if _, err := gateway.ExecuteRead(context.Background(), actor, "asset.my.list", map[string]any{"keyword": "raw-private-keyword"}); err != nil {
			t.Fatalf("execute audited success: %v", err)
		}
		if _, err := gateway.ExecuteRead(context.Background(), actor, "unknown.tool", map[string]any{"password": "raw-private-password"}); err == nil {
			t.Fatal("unknown tool error = nil")
		}

		var audits []model.AIToolAuditLog
		if err := db.Order("id ASC").Find(&audits).Error; err != nil {
			t.Fatalf("load audits: %v", err)
		}
		if len(audits) != 2 || audits[0].ExecutionStatus != "succeeded" || audits[1].ExecutionStatus != "rejected" {
			t.Fatalf("audits = %#v, want succeeded then rejected", audits)
		}
		encoded, _ := json.Marshal(audits)
		for _, secret := range []string{"raw-private-keyword", "raw-private-password", "IT-GATEWAY"} {
			if strings.Contains(string(encoded), secret) {
				t.Fatalf("audit leaked %q: %s", secret, encoded)
			}
		}
	})

	t.Run("boundary/output uses field allowlist and row cap", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{
			Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true,
			OutputPolicy: `{"allow":["asset_no","name"],"max_items":2}`,
		})
		gateway, registry := newGatewayUnderTest(db)
		registry.executors["asset.my.list"] = func(context.Context, ActorContext, map[string]any) (any, error) {
			return []map[string]any{
				{"asset_no": "A-1", "name": "one", "serial_number": "SECRET-1"},
				{"asset_no": "A-2", "name": "two", "serial_number": "SECRET-2"},
				{"asset_no": "A-3", "name": "three", "serial_number": "SECRET-3"},
			}, nil
		}

		result, err := gateway.ExecuteRead(context.Background(), gatewayActor(43, model.RoleEmployee), "asset.my.list", nil)
		if err != nil {
			t.Fatalf("execute capped read: %v", err)
		}
		items := gatewayPayloadJSON(t, result.Payload).([]any)
		if len(items) != 2 {
			t.Fatalf("result rows = %d, want 2", len(items))
		}
		if _, leaked := items[0].(map[string]any)["serial_number"]; leaked {
			t.Fatalf("unallowlisted field leaked: %#v", items[0])
		}
	})

	t.Run("boundary/read never creates an action proposal", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		if _, err := gateway.ExecuteRead(context.Background(), gatewayActor(44, model.RoleEmployee), "asset.my.list", nil); err != nil {
			t.Fatalf("execute read: %v", err)
		}
		var proposals int64
		if err := db.Model(&model.AIActionProposal{}).Count(&proposals).Error; err != nil {
			t.Fatalf("count proposals: %v", err)
		}
		if proposals != 0 {
			t.Fatalf("read proposals = %d, want 0", proposals)
		}
	})

	t.Run("error/unknown tool is denied without calling compiled code", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		gateway, registry := newGatewayUnderTest(db)
		called := false
		for key := range registry.executors {
			registry.executors[key] = func(context.Context, ActorContext, map[string]any) (any, error) {
				called = true
				return nil, nil
			}
		}
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(45, model.RoleEmployee), "unknown.tool", nil)
		assertGatewayAIError(t, err, AIErrorCodeNotFound)
		if called {
			t.Fatal("compiled executor was called for unknown logical tool")
		}
	})

	t.Run("error/legacy tool without approved active version is denied", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		legacy := model.ToolDefinition{Name: "asset.my.list", Title: "legacy", Enabled: true, AIEnabled: true}
		if err := db.Create(&legacy).Error; err != nil {
			t.Fatalf("create legacy tool: %v", err)
		}
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(46, model.RoleEmployee), legacy.Name, nil)
		assertGatewayAIError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/disabled logical tool is denied", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: false, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(47, model.RoleEmployee), "asset.my.list", nil)
		assertGatewayAIError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/global read switch denies enabled tool", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		if err := db.Create(&model.AppSetting{Key: AIToolReadEnabledSettingKey, Value: "false"}).Error; err != nil {
			t.Fatalf("disable read switch: %v", err)
		}
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(48, model.RoleEmployee), "asset.my.list", nil)
		assertGatewayAIError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/missing static implementation is denied", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", ImplementationKey: "dynamic.database.executor", Enabled: true, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(49, model.RoleEmployee), "asset.my.list", nil)
		assertGatewayAIError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/model identity and nested scope parameters cannot broaden access", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		actor := gatewayActor(50, model.RoleEmployee)
		inputs := []map[string]any{
			{"responsible_user_id": 999},
			{"roles": []any{model.RoleAdmin}},
			{"filter": map[string]any{"department_scopes": []any{999}}},
			{"items": []any{map[string]any{"location_scopes": []any{"everywhere"}}}},
		}
		for i, raw := range inputs {
			_, err := gateway.ExecuteRead(context.Background(), actor, "asset.my.list", raw)
			assertGatewayAIError(t, err, AIErrorCodeInvalidArgument)
			if rawText := fmt.Sprint(raw); strings.Contains(rawText, strconv.FormatInt(actor.UserID, 10)) && i == 0 {
				t.Fatalf("test input unexpectedly used actor identity: %v", raw)
			}
		}
	})

	t.Run("error/malformed parameters create safe rejected audit", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(51, model.RoleEmployee), "asset.my.list", map[string]any{"limit": "raw-malformed-limit"})
		assertGatewayAIError(t, err, AIErrorCodeInvalidArgument)

		var audit model.AIToolAuditLog
		if err := db.Order("id DESC").First(&audit).Error; err != nil {
			t.Fatalf("load rejected audit: %v", err)
		}
		encoded, _ := json.Marshal(audit)
		if audit.ExecutionStatus != "rejected" || audit.ErrorCode != AIErrorCodeInvalidArgument || strings.Contains(string(encoded), "raw-malformed-limit") {
			t.Fatalf("unsafe malformed audit = %s", encoded)
		}
	})

	t.Run("boundary/persisted switch change applies on next request", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		gateway, _ := newGatewayUnderTest(db)
		actor := gatewayActor(52, model.RoleEmployee)
		if _, err := gateway.ExecuteRead(context.Background(), actor, "asset.my.list", nil); err != nil {
			t.Fatalf("initial enabled read: %v", err)
		}
		if err := db.Create(&model.AppSetting{Key: AIToolReadEnabledSettingKey, Value: "false"}).Error; err != nil {
			t.Fatalf("persist kill switch: %v", err)
		}
		_, err := gateway.ExecuteRead(context.Background(), actor, "asset.my.list", nil)
		assertGatewayAIError(t, err, AIErrorCodeForbidden)
	})
}

func TestAIToolCatalog(t *testing.T) {
	t.Run("normal/discovery returns only actor-authorized tools", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Permission: "asset.self.read", Enabled: true, AIEnabled: true, Active: true})
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.scoped.list", Permission: "asset.scope.read", Enabled: true, AIEnabled: true, Active: true})
		catalog := NewAIToolCatalog(db, &AIPolicyEngine{})

		descriptors, err := catalog.Discover(context.Background(), gatewayActor(61, model.RoleEmployee), "asset", 10)
		if err != nil {
			t.Fatalf("discover employee tools: %v", err)
		}
		if len(descriptors) != 1 || descriptors[0].ToolKey != "asset.my.list" {
			t.Fatalf("employee descriptors = %#v, want only asset.my.list", descriptors)
		}
	})

	t.Run("boundary/approved version that is not active is undiscoverable", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		tool, active := createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		nonActive := active
		nonActive.ID = 0
		nonActive.Version = 2
		nonActive.ImplementationKey = "asset.my.detail"
		if err := db.Create(&nonActive).Error; err != nil {
			t.Fatalf("create approved non-active version: %v", err)
		}
		if tool.ActiveVersionID == nil || *tool.ActiveVersionID != active.ID {
			t.Fatal("fixture did not retain first active version")
		}

		descriptors, err := NewAIToolCatalog(db, &AIPolicyEngine{}).Discover(context.Background(), gatewayActor(62, model.RoleEmployee), "asset", 10)
		if err != nil {
			t.Fatalf("discover active version: %v", err)
		}
		if len(descriptors) != 1 || descriptors[0].Version != 1 || descriptors[0].ImplementationKey != "asset.my.list" {
			t.Fatalf("descriptors = %#v, want only active v1", descriptors)
		}
	})

	t.Run("boundary/discovery enforces requested result cap", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		for _, key := range []string{"asset.my.list", "asset.my.detail", "asset.my.assignment_history"} {
			createGatewayTool(t, db, gatewayToolFixture{Key: key, Enabled: true, AIEnabled: true, Active: true})
		}
		descriptors, err := NewAIToolCatalog(db, &AIPolicyEngine{}).Discover(context.Background(), gatewayActor(63, model.RoleEmployee), "asset", 2)
		if err != nil {
			t.Fatalf("discover capped tools: %v", err)
		}
		if len(descriptors) != 2 {
			t.Fatalf("descriptor count = %d, want 2", len(descriptors))
		}
	})

	t.Run("error/unavailable database fails closed", func(t *testing.T) {
		_, err := NewAIToolCatalog(nil, &AIPolicyEngine{}).Discover(context.Background(), gatewayActor(64, model.RoleEmployee), "asset", 10)
		assertGatewayAIError(t, err, AIErrorCodeDependencyBadGateway)
	})

	t.Run("boundary/vector synchronization source contains only approved active descriptors", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.detail", Enabled: true, AIEnabled: true, Active: false})
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.scoped.list", Enabled: true, AIEnabled: true, Active: true, ReviewStatus: model.AIToolReviewPendingReview})

		docs, err := loadApprovedAIToolVectorDocuments(context.Background(), db)
		if err != nil {
			t.Fatalf("load vector sync descriptors: %v", err)
		}
		if len(docs) != 1 || docs[0].Metadata["name"] != "asset.my.list" || docs[0].Metadata["implementation_key"] != "asset.my.list" {
			t.Fatalf("vector sync docs = %#v, want only approved active asset.my.list", docs)
		}
	})
}

func TestAIToolSettings(t *testing.T) {
	t.Run("boundary/missing settings default reads on and writes off", func(t *testing.T) {
		settings, err := LoadAIToolSettings(openAIGatewayTestDB(t))
		if err != nil {
			t.Fatalf("load default settings: %v", err)
		}
		if !settings.ReadEnabled || settings.WriteEnabled {
			t.Fatalf("settings = %#v, want read=true write=false", settings)
		}
	})

	t.Run("error/malformed persisted setting is rejected", func(t *testing.T) {
		db := openAIGatewayTestDB(t)
		if err := db.Create(&model.AppSetting{Key: AIToolReadEnabledSettingKey, Value: "sometimes"}).Error; err != nil {
			t.Fatalf("create malformed setting: %v", err)
		}
		_, err := LoadAIToolSettings(db)
		assertGatewayAIError(t, err, AIErrorCodeDependencyBadGateway)
	})
}

func TestAIToolRegistry(t *testing.T) {
	want := []string{
		"asset.assignable.departments", "asset.assignable.locations", "asset.assignable.users",
		"asset.my.assignment_history", "asset.my.detail", "asset.my.flow_history", "asset.my.list",
		"asset.scoped.detail", "asset.scoped.list", "workflow.my.detail", "workflow.my.pending",
	}
	registry := NewAIToolRegistry(&AIAssetQueryService{}, &AIWorkflowQueryService{})
	got := make([]string, 0, len(registry.executors))
	for key := range registry.executors {
		got = append(got, key)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("registry keys = %v, want exact static set %v", got, want)
	}
	for _, key := range want {
		if executor, ok := registry.Lookup(key); !ok || executor == nil {
			t.Fatalf("Lookup(%q) = %v/%v, want compiled executor", key, executor, ok)
		}
	}
	if _, ok := registry.Lookup("asset.assign"); ok {
		t.Fatal("write implementation must not be registered in Task 4")
	}
}

func TestAIActionGatewayRuntimeRouting(t *testing.T) {
	t.Run("normal/asset reference rule selects governed self detail", func(t *testing.T) {
		call := ruleBasedToolSelection("请查 IT-ROUTE-101 的配置", 71)
		if call == nil || call.Tool != "asset.my.detail" || call.Params["asset_no"] != "IT-ROUTE-101" {
			t.Fatalf("rule call = %#v, want governed self detail", call)
		}
	})

	t.Run("boundary/self list rule does not inject actor identity", func(t *testing.T) {
		call := ruleBasedToolSelection("我名下有哪些设备", 72)
		if call == nil || call.Tool != "asset.my.list" {
			t.Fatalf("rule call = %#v, want governed self list", call)
		}
		if _, exists := call.Params["responsible_user_id"]; exists {
			t.Fatalf("rule call contains model-controlled actor identity: %#v", call.Params)
		}
	})

	t.Run("boundary/governed detail passes subject validation", func(t *testing.T) {
		call := &ToolCall{Tool: "asset.my.detail", Params: map[string]interface{}{"asset_no": "IT-ROUTE-102"}}
		if !validateToolCall(call, "IT-ROUTE-102 配置") {
			t.Fatal("governed detail was rejected by legacy subject validation")
		}
	})
}
