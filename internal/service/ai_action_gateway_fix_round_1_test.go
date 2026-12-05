package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"

	chromem "github.com/philippgille/chromem-go"
	"gorm.io/gorm"
)

func openAIGatewayFixDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := openAIGatewayTestDB(t)
	if err := db.AutoMigrate(
		&model.User{},
		&model.Department{},
		&model.UserDepartmentAssignment{},
		&model.ITAssetFlow{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
	); err != nil {
		t.Fatalf("migrate Fix Round 1 database: %v", err)
	}
	return db
}

func useAIGatewayFixModelDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	previous := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previous })
}

func useAIGatewayFixVectorDB(t *testing.T, embedding chromem.EmbeddingFunc) *chromem.Collection {
	t.Helper()
	if embedding == nil {
		embedding = func(context.Context, string) ([]float32, error) { return []float32{1}, nil }
	}
	db := chromem.NewDB()
	collection, err := db.GetOrCreateCollection(collectionTools, nil, embedding)
	if err != nil {
		t.Fatalf("create Fix Round 1 tool collection: %v", err)
	}
	chromemMu.Lock()
	previous := chromemDB
	chromemDB = db
	chromemMu.Unlock()
	t.Cleanup(func() {
		chromemMu.Lock()
		chromemDB = previous
		chromemMu.Unlock()
	})
	return collection
}

func addFixVectorDocument(t *testing.T, collection *chromem.Collection, id string) {
	t.Helper()
	if err := collection.AddDocument(context.Background(), chromem.Document{
		ID: id, Content: "legacy", Embedding: []float32{1}, Metadata: map[string]string{"name": "legacy.tool"},
	}); err != nil {
		t.Fatalf("add vector document %q: %v", id, err)
	}
}

func assertFixVectorReconciled(t *testing.T, collection *chromem.Collection) {
	t.Helper()
	if got := collection.Count(); got != 1 {
		t.Fatalf("tool vector count = %d, want exactly one authoritative descriptor", got)
	}
	if _, err := collection.GetByID(context.Background(), "ai_tool_asset.my.list_v1"); err != nil {
		t.Fatalf("approved descriptor missing after reconciliation: %v", err)
	}
	for _, staleID := range []string{"legacy-stale", "legacy-other", "tool_999"} {
		if _, err := collection.GetByID(context.Background(), staleID); err == nil {
			t.Fatalf("stale vector %q survived reconciliation", staleID)
		}
	}
}

func seedFixGatewayDomain(t *testing.T, db *gorm.DB, actorID int64) ActorContext {
	t.Helper()
	department := model.Department{ID: 7, Name: "Engineering", Code: "ENG-FIX"}
	if err := db.Create(&department).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	users := []model.User{
		{ID: actorID, Username: "fix-admin", PasswordHash: "x", RealName: "Fix Admin", Role: model.RoleAdmin, DepartmentID: &department.ID, Status: model.UserStatusActive},
		{ID: actorID + 1, Username: "fix-candidate", PasswordHash: "x", RealName: "Fix Candidate", Role: model.RoleEmployee, DepartmentID: &department.ID, Status: model.UserStatusActive},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	warranty := time.Date(2027, 9, 10, 0, 0, 0, 0, time.UTC)
	asset := model.ITAsset{
		ID: 501, AssetNo: "IT-FIX-501", Name: "Governed workstation", Category: model.CategoryWST,
		Brand: "Reviewed", Model: "DTO", SN: "SAFE-SERIAL", Status: model.ITAssetStatusInUse,
		Location: "HQ-A", ResponsibleUserID: &actorID, ResponsibleDepartmentID: &department.ID,
		WarrantyEndDate: &warranty,
		Specifications:  model.Specifications{CPU: "CPU", Memory: "32GB", Storage: "1TB", GPU: "GPU", Other: "os:ReviewedOS"},
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}
	flow := model.ITAssetFlow{
		AssetID: asset.ID, FlowType: model.ITFlowTypeOutbound, FromUserID: &actorID, ToUserID: &actorID,
		OperatorID: actorID, Reason: "sensitive reason", Remark: "sensitive remark", CreatedAt: time.Date(2026, 9, 10, 1, 0, 0, 0, time.UTC),
	}
	if err := db.Create(&flow).Error; err != nil {
		t.Fatalf("create asset flow: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID: "WF-FIX-501", BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 1,
		CurrentRole: model.RoleAdmin, TotalSteps: 1, Status: model.WorkflowStatusPending,
		InitiatorID: actorID, CreatedAt: time.Date(2026, 9, 10, 2, 0, 0, 0, time.UTC),
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	step := model.WorkflowStep{
		InstanceID: workflow.ID, StepNo: 1, Role: model.RoleAdmin, HandlerID: &actorID,
		Action: model.StepActionApprove, Comment: "nested-sensitive-comment", CreatedAt: time.Date(2026, 9, 10, 2, 5, 0, 0, time.UTC),
	}
	if err := db.Create(&step).Error; err != nil {
		t.Fatalf("create workflow step: %v", err)
	}
	actor := gatewayActor(actorID, model.RoleAdmin)
	actor.GlobalDepartmentScope = true
	actor.GlobalLocationScope = true
	return actor
}

func TestAIActionGatewayFixRound1RegistryDTOs(t *testing.T) {
	db := openAIGatewayFixDB(t)
	useAIGatewayFixModelDB(t, db)
	actor := seedFixGatewayDomain(t, db, 801)

	type toolCase struct {
		key        string
		permission string
		params     map[string]any
		policy     string
		wantTop    []string
		list       bool
		wantNested []string
	}
	cases := []toolCase{
		{"asset.my.list", "asset.self.read", nil, `{"allow":["asset_no","name","category","brand","model","status"],"max_items":10}`, []string{"asset_no", "name", "category", "brand", "model", "status"}, true, nil},
		{"asset.my.detail", "asset.self.read", map[string]any{"asset_no": "IT-FIX-501"}, `{"allow":["asset_no","name","category","brand","model","serial_number","cpu","memory","disk","gpu","os","warranty_expiry","status"],"max_items":10}`, []string{"asset_no", "serial_number", "cpu", "warranty_expiry"}, false, nil},
		{"asset.my.assignment_history", "asset.self.read", map[string]any{"asset_no": "IT-FIX-501"}, `{"allow":["asset_no","event_type","at"],"max_items":10}`, []string{"asset_no", "event_type", "at"}, true, nil},
		{"asset.my.flow_history", "asset.self.read", map[string]any{"asset_no": "IT-FIX-501"}, `{"allow":["asset_no","flow_type","from","to","at"],"max_items":10}`, []string{"asset_no", "flow_type", "from", "to", "at"}, true, nil},
		{"asset.scoped.list", "asset.scope.read", nil, `{"allow":["asset_no","name","category","brand","model","status"],"max_items":10}`, []string{"asset_no", "name", "status"}, true, nil},
		{"asset.scoped.detail", "asset.scope.read", map[string]any{"asset_no": "IT-FIX-501"}, `{"allow":["asset_no","name","category","brand","model","serial_number","cpu","memory","disk","gpu","os","warranty_expiry","status"],"max_items":10}`, []string{"asset_no", "serial_number", "cpu"}, false, nil},
		{"asset.assignable.users", "asset.assign", nil, `{"allow":["id","username","real_name","department_id"],"max_items":10}`, []string{"id", "username", "real_name", "department_id"}, true, nil},
		{"asset.assignable.departments", "asset.assign", nil, `{"allow":["id","name"],"max_items":10}`, []string{"id", "name"}, true, nil},
		{"asset.assignable.locations", "asset.assign", nil, `{"allow":["location"],"max_items":10}`, []string{"location"}, true, nil},
		{"workflow.my.pending", "workflow.self.read", nil, `{"allow":["id","business_type","current_step","current_role","status","created_at"],"max_items":10}`, []string{"id", "business_type", "current_step", "current_role", "status", "created_at"}, true, nil},
		{"workflow.my.detail", "workflow.self.read", map[string]any{"workflow_id": "WF-FIX-501"}, `{"allow":["id","business_type","current_step","current_role","total_steps","status","created_at","updated_at","steps.step_no","steps.role","steps.action","steps.handled_at","steps.created_at"],"max_items":10}`, []string{"id", "business_type", "total_steps", "steps"}, false, []string{"step_no", "role", "action", "created_at"}},
	}
	for _, item := range cases {
		createGatewayTool(t, db, gatewayToolFixture{
			Key: item.key, Permission: item.permission, OutputPolicy: item.policy,
			Enabled: true, AIEnabled: true, Active: true,
		})
	}
	gateway, _ := newGatewayUnderTest(db)

	for _, item := range cases {
		item := item
		t.Run("normal/"+item.key, func(t *testing.T) {
			result, err := gateway.ExecuteRead(context.Background(), actor, item.key, item.params)
			if err != nil {
				t.Fatalf("execute %s: %v", item.key, err)
			}
			decoded := gatewayPayloadJSON(t, result.Payload)
			var object map[string]any
			if item.list {
				list, ok := decoded.([]any)
				if !ok || len(list) == 0 {
					t.Fatalf("%s payload = %#v, want non-empty list", item.key, decoded)
				}
				object, _ = list[0].(map[string]any)
			} else {
				object, _ = decoded.(map[string]any)
			}
			if object == nil {
				t.Fatalf("%s payload = %#v, want object", item.key, decoded)
			}
			for _, field := range item.wantTop {
				if _, ok := object[field]; !ok {
					t.Fatalf("%s omitted legal DTO field %q: %#v", item.key, field, object)
				}
			}
			if _, leaked := object["password_hash"]; leaked {
				t.Fatalf("%s leaked an unknown sensitive field: %#v", item.key, object)
			}
			if len(item.wantNested) > 0 {
				steps, ok := object["steps"].([]any)
				if !ok || len(steps) == 0 {
					t.Fatalf("%s nested steps = %#v", item.key, object["steps"])
				}
				step, _ := steps[0].(map[string]any)
				for _, field := range item.wantNested {
					if _, ok := step[field]; !ok {
						t.Fatalf("%s omitted nested legal field %q: %#v", item.key, field, step)
					}
				}
				if _, leaked := step["comment"]; leaked {
					t.Fatalf("%s leaked nested sensitive comment: %#v", item.key, step)
				}
			}
		})
	}
}

func TestAIActionGatewayFixRound1NestedProjection(t *testing.T) {
	db := openAIGatewayFixDB(t)
	createGatewayTool(t, db, gatewayToolFixture{
		Key: "workflow.my.detail", Permission: "workflow.self.read", Enabled: true, AIEnabled: true, Active: true,
		OutputPolicy: `{"allow":["id","steps.step_no","steps.role"],"max_items":10}`,
	})
	gateway, registry := newGatewayUnderTest(db)
	registry.executors["workflow.my.detail"] = func(context.Context, ActorContext, map[string]any) (any, error) {
		return map[string]any{
			"id": "WF-NESTED", "internal": "top-secret",
			"steps": []map[string]any{{"step_no": 1, "role": "admin", "comment": "nested-secret", "token": "nested-token"}},
		}, nil
	}
	result, err := gateway.ExecuteRead(context.Background(), gatewayActor(802, model.RoleAdmin), "workflow.my.detail", map[string]any{"workflow_id": "WF-NESTED"})
	if err != nil {
		t.Fatalf("execute nested projection: %v", err)
	}
	encoded, _ := json.Marshal(result.Payload)
	text := string(encoded)
	for _, secret := range []string{"top-secret", "nested-secret", "nested-token", "comment", "token"} {
		if strings.Contains(text, secret) {
			t.Fatalf("nested projection leaked %q: %s", secret, text)
		}
	}
	if !strings.Contains(text, `"step_no":1`) || !strings.Contains(text, `"role":"admin"`) {
		t.Fatalf("nested projection omitted reviewed fields: %s", text)
	}
}

func TestAIActionGatewayFixRound1VectorReconcileEntrypoints(t *testing.T) {
	entrypoints := []struct {
		name string
		run  func(context.Context)
	}{
		{"normal/startup refresh", func(ctx context.Context) { _, _ = RefreshToolDefinitionEmbeddings(ctx) }},
		{"normal/scheduled service", func(ctx context.Context) { _, _ = syncToolDefinitionsToChromem(ctx) }},
		{"boundary/admin single update", func(ctx context.Context) {
			SyncSingleToolDefinition(ctx, model.ToolDefinition{ID: 999, Name: "legacy.tool", Title: "Legacy", Enabled: true})
			WaitNotifyIdle()
		}},
		{"boundary/admin delete", func(ctx context.Context) {
			DeleteToolDefinitionFromVector(ctx, 999)
			WaitNotifyIdle()
		}},
	}
	for _, entrypoint := range entrypoints {
		entrypoint := entrypoint
		t.Run(entrypoint.name, func(t *testing.T) {
			db := openAIGatewayFixDB(t)
			useAIGatewayFixModelDB(t, db)
			createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
			collection := useAIGatewayFixVectorDB(t, nil)
			addFixVectorDocument(t, collection, "legacy-stale")
			addFixVectorDocument(t, collection, "legacy-other")

			entrypoint.run(context.Background())

			assertFixVectorReconciled(t, collection)
		})
	}
}

func TestAIActionGatewayFixRound1VectorEmptySetDeletesStale(t *testing.T) {
	db := openAIGatewayFixDB(t)
	useAIGatewayFixModelDB(t, db)
	collection := useAIGatewayFixVectorDB(t, nil)
	addFixVectorDocument(t, collection, "legacy-stale")

	count, err := RefreshToolDefinitionEmbeddings(context.Background())
	if err != nil {
		t.Fatalf("refresh empty approved set: %v", err)
	}
	if count != 0 || collection.Count() != 0 {
		t.Fatalf("empty approved set returned count=%d collection=%d, want both zero", count, collection.Count())
	}
}

func TestAIActionGatewayFixRound1VectorBatchFailureReturnsError(t *testing.T) {
	db := openAIGatewayFixDB(t)
	useAIGatewayFixModelDB(t, db)
	createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
	sentinel := errors.New("fix-vector-batch-failure")
	useAIGatewayFixVectorDB(t, func(context.Context, string) ([]float32, error) { return nil, sentinel })

	count, err := syncToolDefinitionsToChromem(context.Background())
	if err == nil || !strings.Contains(err.Error(), sentinel.Error()) {
		t.Fatalf("sync result count=%d err=%v, want batch failure", count, err)
	}
}

func TestAIActionGatewayFixRound1AdminVectorEntrypointsReturnErrors(t *testing.T) {
	for name, fn := range map[string]any{
		"SyncSingleToolDefinition":       SyncSingleToolDefinition,
		"DeleteToolDefinitionFromVector": DeleteToolDefinitionFromVector,
	} {
		t.Run("error/"+name, func(t *testing.T) {
			typeOf := reflect.TypeOf(fn)
			if typeOf.NumOut() != 2 || typeOf.Out(0).Kind() != reflect.Int || typeOf.Out(1) != reflect.TypeOf((*error)(nil)).Elem() {
				t.Fatalf("%s outputs = %v, want (int, error) so admin callers cannot hide sync failures", name, typeOf)
			}
		})
	}
}

func TestAIActionGatewayFixRound1RuntimePromptRejectsLegacySelection(t *testing.T) {
	var systemPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode intent request: %v", err)
		}
		if len(request.Messages) > 0 {
			systemPrompt = request.Messages[0].Content
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"tool\":\"assets_count\",\"params\":{},\"reason\":\"legacy\"}"}}]}`))
	}))
	defer server.Close()
	cfg := &config.Config{AI: config.AIConfig{Intent: config.OpenAIEndpoint{BaseURL: server.URL, Model: "intent-test"}, TimeoutSeconds: 2}}
	toolDocs := []string{"工具:My assets\n标识:asset.my.list\n描述:Governed\n参数:{}"}

	call, err := inferToolCall(context.Background(), cfg, "我有多少资产", toolDocs, 900, &chatUserInfo{Username: "actor", DisplayName: "Actor"}, "")
	if err != nil {
		t.Fatalf("infer tool call: %v", err)
	}
	if call != nil {
		t.Fatalf("model-selected legacy key was accepted: %#v", call)
	}
	for _, forbidden := range []string{"responsible_user_id", "assets_count", "assets_list", "asset_detail", "my_assets_list", "my_assets_count"} {
		if strings.Contains(systemPrompt, forbidden) {
			t.Fatalf("runtime prompt contains forbidden legacy instruction %q", forbidden)
		}
	}
	if !strings.Contains(systemPrompt, "asset.my.list") {
		t.Fatalf("runtime prompt omitted actor-pruned governed descriptor: %s", systemPrompt)
	}
}

func TestAIActionGatewayFixRound1RuntimeRulesUseOnlyStaticKeys(t *testing.T) {
	questions := []string{
		"闲置资产有多少台", "今年采购了多少台设备", "最近一次盘点", "最近操作日志", "待办审批列表",
		"我名下有哪些设备", "请查 IT-FIX-501 的配置",
	}
	for _, question := range questions {
		t.Run("boundary/"+question, func(t *testing.T) {
			call := ruleBasedToolSelection(question, 901)
			if call != nil && !isStaticReadImplementationKey(call.Tool) {
				t.Fatalf("rule selected non-governed key %q for %q", call.Tool, question)
			}
		})
	}
	legacy := &ToolCall{Tool: "assets_list", Params: map[string]any{}}
	enrichToolCallParams(legacy, "我名下有哪些设备", 901)
	if _, exists := legacy.Params["responsible_user_id"]; exists {
		t.Fatalf("runtime enrichment injected actor identity: %#v", legacy)
	}
	if legacy.Tool != "assets_list" {
		t.Fatalf("runtime enrichment mapped a legacy key to another legacy key: %#v", legacy)
	}
}

func TestAIActionGatewayFixRound1AuditFailureIsExplicit(t *testing.T) {
	t.Run("error/allowed audit write failure", func(t *testing.T) {
		db := openAIGatewayFixDB(t)
		createGatewayTool(t, db, gatewayToolFixture{Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true})
		if err := db.Migrator().DropTable(&model.AIToolAuditLog{}); err != nil {
			t.Fatalf("drop audit table: %v", err)
		}
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(910, model.RoleEmployee), "asset.my.list", map[string]any{"keyword": "private-audit-value"})
		assertGatewayAIError(t, err, AIErrorCodeDependencyBadGateway)
		if text := err.Error(); strings.Contains(text, "ai_tool_audit_logs") || strings.Contains(text, "private-audit-value") {
			t.Fatalf("allowed audit failure leaked raw details: %s", text)
		}
	})

	t.Run("error/denied audit write failure", func(t *testing.T) {
		db := openAIGatewayFixDB(t)
		if err := db.Migrator().DropTable(&model.AIToolAuditLog{}); err != nil {
			t.Fatalf("drop audit table: %v", err)
		}
		gateway, _ := newGatewayUnderTest(db)
		_, err := gateway.ExecuteRead(context.Background(), gatewayActor(911, model.RoleEmployee), "private.unknown.tool", map[string]any{"secret": "private-denial-value"})
		assertGatewayAIError(t, err, AIErrorCodeDependencyBadGateway)
		if text := err.Error(); strings.Contains(text, "private.unknown.tool") || strings.Contains(text, "private-denial-value") || strings.Contains(text, "ai_tool_audit_logs") {
			t.Fatalf("denied audit failure leaked raw details: %s", text)
		}
	})
}

func TestAIActionGatewayFixRound1ConfirmationReadExcluded(t *testing.T) {
	db := openAIGatewayFixDB(t)
	createGatewayTool(t, db, gatewayToolFixture{
		Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true,
		ConfirmationRequired: true,
	})
	actor := gatewayActor(920, model.RoleEmployee)
	descriptors, err := NewAIToolCatalog(db, &AIPolicyEngine{}).Discover(context.Background(), actor, "asset", 10)
	if err != nil {
		t.Fatalf("discover confirmation-required read: %v", err)
	}
	if len(descriptors) != 0 {
		t.Fatalf("catalog exposed confirmation-required read: %#v", descriptors)
	}
	docs, err := loadApprovedAIToolVectorDocuments(context.Background(), db)
	if err != nil {
		t.Fatalf("load confirmation-required vectors: %v", err)
	}
	if len(docs) != 0 {
		t.Fatalf("vector source exposed confirmation-required read: %#v", docs)
	}
}
