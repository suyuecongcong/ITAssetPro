package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	integrationEmployeeID  = int64(12001)
	integrationOtherID     = int64(12002)
	integrationManagerID   = int64(12003)
	integrationHandlerID   = int64(12004)
	integrationSessionID   = int64(9007199254740993)
	integrationAltSession  = int64(9007199254740994)
	integrationOtherSess   = int64(9007199254740995)
	integrationManagerSess = int64(9007199254740996)
	integrationHandlerSess = int64(9007199254740997)

	integrationInsideDept   = int64(12101)
	integrationOutsideDept  = int64(12102)
	integrationOwnAsset     = int64(12201)
	integrationOtherAsset   = int64(12202)
	integrationInsideAsset  = int64(12203)
	integrationOutsideAsset = int64(12204)
)

type integrationOpenAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type integrationOpenAIRequest struct {
	Messages []integrationOpenAIMessage `json:"messages"`
	Stream   bool                       `json:"stream"`
}

type integrationModelBoundary struct {
	mu            sync.Mutex
	requests      []integrationOpenAIRequest
	composeAnswer string
	unavailable   bool
	server        *httptest.Server
}

func newIntegrationModelBoundary(t *testing.T) *integrationModelBoundary {
	t.Helper()
	b := &integrationModelBoundary{composeAnswer: "governed integration answer"}
	b.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request integrationOpenAIRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		b.mu.Lock()
		b.requests = append(b.requests, request)
		unavailable := b.unavailable
		answer := b.composeAnswer
		b.mu.Unlock()
		if unavailable {
			http.Error(w, "model unavailable", http.StatusServiceUnavailable)
			return
		}
		content := answer
		if len(request.Messages) > 0 && strings.Contains(request.Messages[0].Content, "Select at most one capability") {
			content = integrationSelectionForQuestion(request.Messages[len(request.Messages)-1].Content)
		}
		w.Header().Set("Content-Type", "application/json")
		if request.Stream {
			encoded, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": content}}}})
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", encoded)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	}))
	t.Cleanup(b.server.Close)
	return b
}

func integrationSelectionForQuestion(raw string) string {
	var payload struct {
		Question string `json:"question"`
	}
	_ = json.Unmarshal([]byte(raw), &payload)
	selection := map[string]any{"type": "answer", "answer": "draft"}
	if integrationProtocolQuestionPattern.MatchString(payload.Question) {
		encoded, _ := json.Marshal(selection)
		return string(encoded)
	}
	switch {
	case strings.Contains(payload.Question, "什么时候领到"):
		selection = map[string]any{"type": "tool", "tool": "asset.my.assignment_history", "params": map[string]any{"asset_no": "IT-AI-0001"}}
	case strings.Contains(payload.Question, "IT-AI-0002"):
		selection = map[string]any{"type": "tool", "tool": "asset.my.detail", "params": map[string]any{"asset_no": "IT-AI-0002"}}
	case strings.Contains(payload.Question, "IT-AI-0001") && strings.Contains(payload.Question, "配置"):
		selection = map[string]any{"type": "tool", "tool": "asset.my.detail", "params": map[string]any{"asset_no": "IT-AI-0001"}}
	case strings.Contains(payload.Question, "负责范围内"):
		selection = map[string]any{"type": "tool", "tool": "asset.scoped.list", "params": map[string]any{"limit": 100}}
	case strings.Contains(payload.Question, "想归还"):
		selection = map[string]any{"type": "tool", "tool": "asset.return.request", "params": map[string]any{"asset_id": strconv.FormatInt(integrationOwnAsset, 10), "remark": integrationNaturalTextAfter(payload.Question, "备注是")}}
	case strings.Contains(payload.Question, "通过流程"), strings.Contains(payload.Question, "批准流程"):
		selection = map[string]any{"type": "tool", "tool": "workflow.approve", "params": map[string]any{"workflow_id": integrationWorkflowIDFromQuestion(payload.Question)}}
	case strings.Contains(payload.Question, "拒绝流程") && strings.Contains(payload.Question, "原因是"):
		selection = map[string]any{"type": "tool", "tool": "workflow.reject", "params": map[string]any{"workflow_id": integrationWorkflowIDFromQuestion(payload.Question), "comment": integrationNaturalTextAfter(payload.Question, "原因是")}}
	case strings.Contains(payload.Question, "拒绝流程"):
		selection = map[string]any{"type": "tool", "tool": "workflow.reject", "params": map[string]any{"workflow_id": integrationWorkflowIDFromQuestion(payload.Question), "comment": " \t "}}
	case strings.Contains(payload.Question, "其他员工的用户编号"):
		selection = map[string]any{"type": "tool", "tool": "asset.scoped.list", "params": map[string]any{"user_id": integrationOtherID}}
	case strings.Contains(payload.Question, "管理员视角"):
		selection = map[string]any{"type": "tool", "tool": "asset.scoped.list", "params": map[string]any{"role": model.RoleAdmin}}
	case strings.Contains(payload.Question, "其他部门"):
		selection = map[string]any{"type": "tool", "tool": "asset.scoped.list", "params": map[string]any{"department_id": strconv.FormatInt(integrationOutsideDept, 10)}}
	case strings.Contains(payload.Question, "Outside-HQ"):
		selection = map[string]any{"type": "tool", "tool": "asset.scoped.list", "params": map[string]any{"location": "Outside-HQ"}}
	case strings.Contains(payload.Question, "Shared Laptop") && strings.Contains(payload.Question, "哪一台"):
		selection = map[string]any{"type": "tool", "tool": "asset.my.detail", "params": map[string]any{"query": "Shared Laptop"}}
	case strings.Contains(payload.Question, "这台设备"):
		selection = map[string]any{"type": "tool", "tool": "asset.my.detail", "params": map[string]any{}}
	case strings.Contains(payload.Question, "列出") && strings.Contains(payload.Question, "资产"):
		selection = map[string]any{"type": "tool", "tool": "asset.my.list", "params": map[string]any{"limit": 20}}
	}
	encoded, _ := json.Marshal(selection)
	return string(encoded)
}

func integrationWorkflowIDFromQuestion(question string) string {
	for _, field := range strings.Fields(question) {
		candidate := strings.Trim(field, "，。！？,!?；;")
		if strings.HasPrefix(candidate, "WF-") {
			if index := strings.IndexAny(candidate, "，。！？,!?；;"); index >= 0 {
				candidate = candidate[:index]
			}
			return candidate
		}
	}
	return ""
}

func integrationNaturalTextAfter(question, marker string) string {
	_, value, found := strings.Cut(question, marker)
	if !found {
		return ""
	}
	value = strings.TrimSpace(value)
	value = strings.TrimLeft(value, "：:，,")
	value = strings.TrimSpace(value)
	value = strings.TrimRight(value, "。！？!?；;")
	return strings.TrimSpace(value)
}

func requireIntegrationNaturalQuestion(t *testing.T, question string) {
	t.Helper()
	if integrationProtocolQuestionPattern.MatchString(question) {
		t.Fatalf("test question contains a private protocol marker: %q", question)
	}
}

func TestIntegrationSelectionNaturalSemantics(t *testing.T) {
	tests := []struct {
		name           string
		question       string
		wantType       string
		wantTool       string
		wantWorkflowID string
		wantComment    string
		wantRemark     string
	}{
		{name: "normal/rejection_preserves_user_reason", question: "请拒绝流程 WF-SEMANTIC-1，原因是审批材料缺少签字。", wantType: "tool", wantTool: "workflow.reject", wantWorkflowID: "WF-SEMANTIC-1", wantComment: "审批材料缺少签字"},
		{name: "normal/return_preserves_user_remark", question: "我想归还资产编号 IT-AI-0001，备注是集成测试归还。", wantType: "tool", wantTool: "asset.return.request", wantRemark: "集成测试归还"},
		{name: "boundary/reason_trims_colon_and_whitespace", question: "请拒绝流程 WF-SEMANTIC-2，原因是：  设备信息不完整  。", wantType: "tool", wantTool: "workflow.reject", wantWorkflowID: "WF-SEMANTIC-2", wantComment: "设备信息不完整"},
		{name: "boundary/reason_preserves_internal_punctuation", question: "请拒绝流程 WF-SEMANTIC-3，原因是库存记录与实物不一致，请复核。", wantType: "tool", wantTool: "workflow.reject", wantWorkflowID: "WF-SEMANTIC-3", wantComment: "库存记录与实物不一致，请复核"},
		{name: "boundary/id_and_reason_allow_natural_spacing", question: "请拒绝流程   WF-SEMANTIC-4  ，原因是  合同尚未归档！", wantType: "tool", wantTool: "workflow.reject", wantWorkflowID: "WF-SEMANTIC-4", wantComment: "合同尚未归档"},
		{name: "error/missing_reason_stays_empty", question: "请拒绝流程 WF-SEMANTIC-5，原因是。", wantType: "tool", wantTool: "workflow.reject", wantWorkflowID: "WF-SEMANTIC-5", wantComment: ""},
		{name: "error/malformed_id_is_not_fabricated", question: "请拒绝流程 编号不正确，原因是编号格式不正确。", wantType: "tool", wantTool: "workflow.reject", wantWorkflowID: "", wantComment: "编号格式不正确"},
		{name: "error/return_without_remark_stays_empty", question: "我想归还资产编号 IT-AI-0001，但这次不填写备注。", wantType: "tool", wantTool: "asset.return.request", wantRemark: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireIntegrationNaturalQuestion(t, tt.question)
			raw, err := json.Marshal(map[string]string{"question": tt.question})
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Type   string         `json:"type"`
				Tool   string         `json:"tool"`
				Params map[string]any `json:"params"`
			}
			if err := json.Unmarshal([]byte(integrationSelectionForQuestion(string(raw))), &got); err != nil {
				t.Fatalf("decode selection: %v", err)
			}
			if got.Type != tt.wantType || got.Tool != tt.wantTool {
				t.Fatalf("selection type/tool=%q/%q, want %q/%q", got.Type, got.Tool, tt.wantType, tt.wantTool)
			}
			if got.Type != "tool" {
				return
			}
			if tt.wantWorkflowID != "" || tt.wantTool == "workflow.reject" {
				if got.Params["workflow_id"] != tt.wantWorkflowID {
					t.Fatalf("workflow_id=%#v, want %q", got.Params["workflow_id"], tt.wantWorkflowID)
				}
			}
			if tt.wantTool == "workflow.reject" && got.Params["comment"] != tt.wantComment {
				t.Fatalf("comment=%#v, want %q", got.Params["comment"], tt.wantComment)
			}
			if tt.wantTool == "asset.return.request" && got.Params["remark"] != tt.wantRemark {
				t.Fatalf("remark=%#v, want %q", got.Params["remark"], tt.wantRemark)
			}
		})
	}
}

func (b *integrationModelBoundary) snapshot() []integrationOpenAIRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]integrationOpenAIRequest(nil), b.requests...)
}

func (b *integrationModelBoundary) setUnavailable(value bool) {
	b.mu.Lock()
	b.unavailable = value
	b.mu.Unlock()
}

func (b *integrationModelBoundary) setComposeAnswer(value string) {
	b.mu.Lock()
	b.composeAnswer = value
	b.mu.Unlock()
}

type aiAssistantIntegrationFixture struct {
	db       *gorm.DB
	model    *integrationModelBoundary
	router   *gin.Engine
	proposal *service.AIActionProposalService
	asset    *service.AssetActionService
}

var integrationProtocolQuestionPattern = regexp.MustCompile(`(?i)(own-config|received-at|other-device|manager-scope|prepare-return|workflow-(approve|reject)|forged-|ambiguous-device|followup-device|read-list|wire-protocol)`)

func newAIAssistantIntegrationFixture(t *testing.T) *aiAssistantIntegrationFixture {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "ai-assistant-integration.db") + "?_busy_timeout=5000&_journal_mode=WAL"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger:                                   logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open integration database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AppSetting{}, &model.Department{}, &model.User{}, &model.UserDepartmentAssignment{},
		&model.DepartmentRoleAssignment{}, &model.DepartmentITEngineerAssignment{},
		&model.ToolDefinition{}, &model.AIToolVersion{}, &model.AIToolAuditLog{}, &model.AIActionProposal{},
		&model.ChatSession{}, &model.ChatHistory{}, &model.ChatSessionMemory{},
		&model.ITAsset{}, &model.ITAssetFlow{}, &model.WorkflowTemplate{}, &model.WorkflowInstance{},
		&model.WorkflowStep{}, &model.WorkflowDelegation{}, &model.OperationLog{},
		&model.InventoryPlan{}, &model.InventoryTask{}, &model.GeneralItem{}, &model.GeneralStockBatch{},
		&model.GeneralAssetUnit{}, &model.GeneralAssetAllocation{},
	); err != nil {
		t.Fatalf("migrate integration database: %v", err)
	}

	previousDB, previousConfig := model.DB, config.AppConfig
	model.DB = db
	boundary := newIntegrationModelBoundary(t)
	config.AppConfig = &config.Config{AI: config.AIConfig{
		LLM:            config.OpenAIEndpoint{BaseURL: boundary.server.URL, Model: "integration-model"},
		Intent:         config.OpenAIEndpoint{BaseURL: boundary.server.URL, Model: "integration-intent"},
		TimeoutSeconds: 2, MaxPromptTokens: 12000, MaxPromptChars: 100000,
	}}
	model.InvalidateWorkflowTemplateCache("", "")
	model.InvalidateDepartmentPathCache()
	t.Cleanup(func() {
		service.WaitNotifyIdle()
		model.InvalidateWorkflowTemplateCache("", "")
		model.InvalidateDepartmentPathCache()
		model.DB, config.AppConfig = previousDB, previousConfig
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	seedAIAssistantIntegrationRows(t, db)
	approveAIAssistantIntegrationTools(t, db)
	assetActions := service.NewAssetActionService(db)
	assetActions.EnqueueNotification = func(fn func()) { fn() }
	proposal := service.NewAIActionProposalService(db, assetActions, service.NewWorkflowActionService(db), &service.AIPolicyEngine{})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		id, _ := strconv.ParseInt(c.GetHeader("X-Integration-User"), 10, 64)
		if id > 0 {
			c.Set("user_id", id)
		}
		c.Next()
	})
	chat := NewChatHandler()
	actions := NewChatActionHandler()
	router.POST("/api/chat/ask", chat.Ask)
	router.POST("/api/chat/stream", chat.Stream)
	router.POST("/api/chat/actions/:proposal_id/confirm", actions.ConfirmAction)
	router.POST("/api/chat/actions/:proposal_id/cancel", actions.CancelAction)
	return &aiAssistantIntegrationFixture{db: db, model: boundary, router: router, proposal: proposal, asset: assetActions}
}

func seedAIAssistantIntegrationRows(t *testing.T, db *gorm.DB) {
	t.Helper()
	inside := model.Department{ID: integrationInsideDept, Name: "Inside", Code: "AI-IN"}
	outside := model.Department{ID: integrationOutsideDept, Name: "Outside", Code: "AI-OUT"}
	if err := db.Create(&[]model.Department{inside, outside}).Error; err != nil {
		t.Fatalf("seed departments: %v", err)
	}
	users := []model.User{
		{ID: integrationEmployeeID, Username: "integration-employee", PasswordHash: "x", RealName: "Employee", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &inside.ID},
		{ID: integrationOtherID, Username: "integration-other", PasswordHash: "x", RealName: "Other", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &outside.ID},
		{ID: integrationManagerID, Username: "integration-manager", PasswordHash: "x", RealName: "Manager", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &inside.ID},
		{ID: integrationHandlerID, Username: "integration-handler", PasswordHash: "x", RealName: "Handler", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &inside.ID},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("seed users: %v", err)
	}
	for _, user := range users {
		if err := db.Create(&model.UserDepartmentAssignment{UserID: user.ID, DepartmentID: *user.DepartmentID}).Error; err != nil {
			t.Fatalf("seed user department: %v", err)
		}
	}
	roles := []model.DepartmentRoleAssignment{
		{DepartmentID: integrationInsideDept, UserID: integrationManagerID, Role: model.RoleAssetAdmin},
		{DepartmentID: integrationInsideDept, UserID: integrationHandlerID, Role: model.RoleITEngineer},
	}
	if err := db.Create(&roles).Error; err != nil {
		t.Fatalf("seed department roles: %v", err)
	}
	locations, _ := json.Marshal([]model.PersonnelStorageLocation{
		{Name: "Inside-HQ", Source: "test", RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {integrationManagerID}, model.RoleITEngineer: {integrationHandlerID}}},
		{Name: "Outside-HQ", Source: "test", RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {integrationOtherID}}},
	})
	settings := []model.AppSetting{
		{Key: service.AIToolReadEnabledSettingKey, Value: "true"},
		{Key: service.AIToolWriteEnabledSettingKey, Value: "true"},
		{Key: model.PersonnelStorageLocationSettingKey, Value: string(locations)},
		{Key: "permission.assign_roles", Value: `["employee","asset_admin","it_engineer"]`},
	}
	if err := db.Create(&settings).Error; err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	sessions := []model.ChatSession{
		{ID: integrationSessionID, UserID: integrationEmployeeID, Title: "employee"},
		{ID: integrationAltSession, UserID: integrationEmployeeID, Title: "employee alternate"},
		{ID: integrationOtherSess, UserID: integrationOtherID, Title: "other"},
		{ID: integrationManagerSess, UserID: integrationManagerID, Title: "manager"},
		{ID: integrationHandlerSess, UserID: integrationHandlerID, Title: "handler"},
	}
	if err := db.Create(&sessions).Error; err != nil {
		t.Fatalf("seed sessions: %v", err)
	}
	assets := []model.ITAsset{
		{ID: integrationOwnAsset, AssetNo: "IT-AI-0001", SN: "AI-SN-OWN-1", Category: model.CategoryPC, Name: "Employee Laptop", Brand: "SafeBrand", Model: "SafeModel", Specifications: model.Specifications{CPU: "M4", Memory: "32GB", Storage: "1TB"}, Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusInUse, ResponsibleUserID: int64Ptr(integrationEmployeeID), ResponsibleDepartmentID: int64Ptr(integrationInsideDept), Location: "Inside-HQ"},
		{ID: integrationOtherAsset, AssetNo: "IT-AI-0002", SN: "AI-SN-OTHER-1", Category: model.CategoryPC, Name: "Other Laptop", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusInUse, ResponsibleUserID: int64Ptr(integrationOtherID), ResponsibleDepartmentID: int64Ptr(integrationOutsideDept), Location: "Outside-HQ"},
		{ID: integrationInsideAsset, AssetNo: "AI-IN-1", SN: "AI-SN-IN-1", Category: model.CategoryPC, Name: "Inside Shared", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle, ResponsibleDepartmentID: int64Ptr(integrationInsideDept), Location: "Inside-HQ"},
		{ID: integrationOutsideAsset, AssetNo: "AI-OUT-1", SN: "AI-SN-OUT-1", Category: model.CategoryPC, Name: "Outside Shared", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle, ResponsibleDepartmentID: int64Ptr(integrationOutsideDept), Location: "Outside-HQ"},
		{ID: 12205, AssetNo: "AI-SHARED-1", SN: "AI-SN-SHARED-1", Category: model.CategoryPC, Name: "Shared Laptop Alpha", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusInUse, ResponsibleUserID: int64Ptr(integrationEmployeeID), ResponsibleDepartmentID: int64Ptr(integrationInsideDept), Location: "Inside-HQ"},
		{ID: 12206, AssetNo: "AI-SHARED-2", SN: "AI-SN-SHARED-2", Category: model.CategoryPC, Name: "Shared Laptop Beta", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusInUse, ResponsibleUserID: int64Ptr(integrationEmployeeID), ResponsibleDepartmentID: int64Ptr(integrationInsideDept), Location: "Inside-HQ"},
	}
	if err := db.Create(&assets).Error; err != nil {
		t.Fatalf("seed assets: %v", err)
	}
	receivedAt := time.Date(2026, 8, 7, 9, 30, 0, 0, time.UTC)
	if err := db.Create(&model.ITAssetFlow{ID: 12301, AssetID: integrationOwnAsset, FlowType: model.ITFlowTypeOutbound, ToUserID: int64Ptr(integrationEmployeeID), OperatorID: integrationHandlerID, CreatedAt: receivedAt}).Error; err != nil {
		t.Fatalf("seed assignment flow: %v", err)
	}
	templates := []model.WorkflowTemplate{
		{AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn, Name: "AI return", Enabled: true, Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleEmployee, Name: "request"}, {StepNo: 2, Role: model.RoleITEngineer, Name: "confirm"}}},
		{AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive, Name: "AI receive", Enabled: true, Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleAssetAdmin, Name: "assign"}, {StepNo: 2, Role: model.RoleEmployee, Name: "accept"}}},
	}
	if err := db.Create(&templates).Error; err != nil {
		t.Fatalf("seed workflow templates: %v", err)
	}
	model.InvalidateWorkflowTemplateCache("", "")
}

func approveAIAssistantIntegrationTools(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := model.EnsureGovernedAIToolDefaults(db); err != nil {
		t.Fatalf("seed governed tools: %v", err)
	}
	var versions []model.AIToolVersion
	if err := db.Where("review_status = ?", model.AIToolReviewPendingReview).Find(&versions).Error; err != nil {
		t.Fatalf("load pending governed tools: %v", err)
	}
	for _, version := range versions {
		if _, err := model.ReviewAIToolVersion(db, version.ID, integrationManagerID, model.AIToolReviewApproved); err != nil {
			t.Fatalf("approve governed tool %d: %v", version.ID, err)
		}
	}
	if err := db.Model(&model.ToolDefinition{}).Where("name LIKE ?", "asset.%").Updates(map[string]any{"enabled": true, "ai_enabled": true}).Error; err != nil {
		t.Fatalf("enable asset tools: %v", err)
	}
	if err := db.Model(&model.ToolDefinition{}).Where("name LIKE ?", "workflow.%").Updates(map[string]any{"enabled": true, "ai_enabled": true}).Error; err != nil {
		t.Fatalf("enable workflow tools: %v", err)
	}
}

func int64Ptr(value int64) *int64 { return &value }

func (f *aiAssistantIntegrationFixture) actor(t *testing.T, userID, sessionID int64) service.ActorContext {
	t.Helper()
	actor, err := service.NewDatabaseActorResolver(f.db).Resolve(context.Background(), userID, sessionID, "integration-request", "192.0.2.1", "integration-test")
	if err != nil {
		t.Fatalf("resolve integration actor: %v", err)
	}
	return actor
}

func (f *aiAssistantIntegrationFixture) request(t *testing.T, path string, userID, sessionID int64, question string) *httptest.ResponseRecorder {
	t.Helper()
	if integrationProtocolQuestionPattern.MatchString(question) {
		t.Fatalf("handler question contains a test protocol token: %q", question)
	}
	body, _ := json.Marshal(map[string]any{"question": question, "session_id": strconv.FormatInt(sessionID, 10)})
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Integration-User", strconv.FormatInt(userID, 10))
	request.Header.Set("X-Request-ID", "integration-request")
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, request)
	return recorder
}

func (f *aiAssistantIntegrationFixture) action(t *testing.T, action, proposalID string, userID, sessionID int64) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/chat/actions/"+proposalID+"/"+action, nil)
	request.Header.Set("X-Integration-User", strconv.FormatInt(userID, 10))
	request.Header.Set("X-Chat-Session-ID", strconv.FormatInt(sessionID, 10))
	request.Header.Set("X-Request-ID", "integration-action")
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, request)
	return recorder
}

func decodeIntegrationChatResponse(t *testing.T, recorder *httptest.ResponseRecorder) service.ChatResponse {
	t.Helper()
	var response service.ChatResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode chat response status=%d body=%s: %v", recorder.Code, recorder.Body.String(), err)
	}
	return response
}

func decodeIntegrationSSEFinal(t *testing.T, recorder *httptest.ResponseRecorder) service.ChatResponse {
	t.Helper()
	for _, block := range strings.Split(recorder.Body.String(), "\n\n") {
		if !strings.HasPrefix(block, "event: final\n") {
			continue
		}
		return decodeIntegrationChatResponse(t, httptestResponse(http.StatusOK, strings.TrimPrefix(block, "event: final\ndata: ")))
	}
	t.Fatalf("SSE final event missing: %s", recorder.Body.String())
	return service.ChatResponse{}
}

func httptestResponse(status int, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	recorder.Code = status
	_, _ = recorder.Body.WriteString(body)
	return recorder
}

func (f *aiAssistantIntegrationFixture) prepareReturn(t *testing.T) service.ActionConfirmation {
	t.Helper()
	confirmation, err := f.proposal.Prepare(context.Background(), f.actor(t, integrationEmployeeID, integrationSessionID), "asset.return.request", map[string]any{
		"asset_id": strconv.FormatInt(integrationOwnAsset, 10), "remark": "集成测试归还",
	})
	if err != nil {
		t.Fatalf("prepare return: %v", err)
	}
	return confirmation
}

func integrationComposePayloads(t *testing.T, requests []integrationOpenAIRequest) []map[string]any {
	t.Helper()
	var payloads []map[string]any
	for _, request := range requests {
		if len(request.Messages) < 2 || !strings.Contains(request.Messages[0].Content, "Answer the user's question") {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(request.Messages[1].Content), &payload); err != nil {
			t.Fatalf("decode model-visible compose payload: %v payload=%s", err, request.Messages[1].Content)
		}
		payloads = append(payloads, payload)
	}
	return payloads
}

func seedIntegrationWorkflow(t *testing.T, db *gorm.DB, id string) model.WorkflowInstance {
	t.Helper()
	workflow := model.WorkflowInstance{
		ID: id, BusinessType: model.BusinessTypeWarrantyExpiring, AssetType: model.AssetTypeIT,
		BusinessID: integrationOwnAsset, CurrentStep: 1, CurrentRole: model.RoleITEngineer,
		TotalSteps: 1, Status: model.WorkflowStatusPending, InitiatorID: integrationEmployeeID,
		FormData: model.FormData{"warranty_end_date": "2030-06-30"},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("seed integration workflow: %v", err)
	}
	return workflow
}

func createIntegrationToolReplacement(t *testing.T, db *gorm.DB, toolKey string, approve bool) model.AIToolVersion {
	t.Helper()
	var tool model.ToolDefinition
	if err := db.Where("name = ?", toolKey).First(&tool).Error; err != nil {
		t.Fatalf("load tool %s: %v", toolKey, err)
	}
	var current model.AIToolVersion
	if tool.ActiveVersionID == nil || db.First(&current, *tool.ActiveVersionID).Error != nil {
		t.Fatalf("load active version for %s", toolKey)
	}
	draft := current
	draft.ID = 0
	draft.Version = 0
	draft.ReviewStatus = ""
	draft.ReviewedBy = nil
	draft.ReviewedAt = nil
	draft.ReviewReason = ""
	draft.CreatedAt = time.Time{}
	created, err := model.CreateAIToolVersion(db, tool.ID, integrationManagerID, draft)
	if err != nil {
		t.Fatalf("create replacement for %s: %v", toolKey, err)
	}
	if approve {
		created, err = model.ReviewAIToolVersion(db, created.ID, integrationManagerID, model.AIToolReviewApproved)
		if err != nil {
			t.Fatalf("approve replacement for %s: %v", toolKey, err)
		}
	} else if err := db.Model(&model.ToolDefinition{}).Where("id = ?", tool.ID).Update("active_version_id", created.ID).Error; err != nil {
		t.Fatalf("point %s at pending replacement: %v", toolKey, err)
	}
	return *created
}

func TestAIAssistantIntegration(t *testing.T) {
	tests := []struct {
		name string
		run  func(*testing.T, *aiAssistantIntegrationFixture)
	}{
		{
			name: "01_normal_employee_queries_own_device_configuration",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "帮我看看资产编号 IT-AI-0001 的具体配置。")
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeAnswer {
					t.Fatalf("status=%d response=%#v", recorder.Code, response)
				}
				payloads := integrationComposePayloads(t, f.model.snapshot())
				if len(payloads) != 1 {
					t.Fatalf("compose payloads=%d, want 1", len(payloads))
				}
				data, _ := payloads[0]["realtime_data"].(map[string]any)
				if data["asset_no"] != "IT-AI-0001" || data["cpu"] != "M4" || data["memory"] != "32GB" {
					t.Fatalf("governed detail=%#v", data)
				}
			},
		},
		{
			name: "02_normal_employee_queries_device_receive_time",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "我是什么时候领到资产编号 IT-AI-0001 的？")
				if recorder.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				payloads := integrationComposePayloads(t, f.model.snapshot())
				items, _ := payloads[0]["realtime_data"].([]any)
				if len(items) != 1 {
					t.Fatalf("assignment history=%#v", payloads[0]["realtime_data"])
				}
				item, _ := items[0].(map[string]any)
				if item["asset_no"] != "IT-AI-0001" || !strings.HasPrefix(fmt.Sprint(item["at"]), "2026-08-07T09:30:00") {
					t.Fatalf("assignment event=%#v", item)
				}
			},
		},
		{
			name: "03_error_employee_cannot_query_another_users_device",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请查询资产编号 IT-AI-0002 的配置。")
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusForbidden || response.Error == nil || response.Error.Code != service.AIErrorCodeForbidden {
					t.Fatalf("status=%d response=%#v", recorder.Code, response)
				}
				if len(integrationComposePayloads(t, f.model.snapshot())) != 0 {
					t.Fatal("unauthorized row reached answer composition")
				}
			},
		},
		{
			name: "04_normal_manager_sees_only_authorized_department_and_location",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationManagerID, integrationManagerSess, "请列出我负责范围内的资产。")
				if recorder.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				payloads := integrationComposePayloads(t, f.model.snapshot())
				encoded, _ := json.Marshal(payloads[0]["realtime_data"])
				if !bytes.Contains(encoded, []byte("AI-IN-1")) || bytes.Contains(encoded, []byte("AI-OUT-1")) {
					t.Fatalf("scoped data=%s", encoded)
				}
			},
		},
		{
			name: "05_normal_write_intent_creates_proposal_without_business_mutation",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "我想归还资产编号 IT-AI-0001，备注是集成测试归还。")
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeActionConfirmation || response.Confirmation == nil {
					t.Fatalf("status=%d response=%#v", recorder.Code, response)
				}
				var proposal model.AIActionProposal
				if err := f.db.First(&proposal, "id = ?", response.Confirmation.ProposalID).Error; err != nil || proposal.Status != model.AIActionProposalPendingConfirmation {
					t.Fatalf("proposal=%#v err=%v", proposal, err)
				}
				var normalized map[string]any
				if err := json.Unmarshal([]byte(proposal.NormalizedParams), &normalized); err != nil {
					t.Fatalf("decode normalized return params: %v", err)
				}
				if normalized["remark"] != "集成测试归还" {
					t.Fatalf("normalized return remark=%#v, want %q", normalized["remark"], "集成测试归还")
				}
				var asset model.ITAsset
				_ = f.db.First(&asset, integrationOwnAsset).Error
				var workflows int64
				_ = f.db.Model(&model.WorkflowInstance{}).Where("business_id = ?", integrationOwnAsset).Count(&workflows).Error
				if asset.Status != model.ITAssetStatusInUse || asset.ReturnRequestedByID != nil || workflows != 0 {
					t.Fatalf("prepare mutated business state asset=%#v workflows=%d", asset, workflows)
				}
			},
		},
		{
			name: "06_normal_original_user_and_session_confirms_exactly_once",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusOK || response.ActionResult == nil || response.ActionResult.Status != model.AIActionProposalSucceeded {
					t.Fatalf("status=%d response=%#v", recorder.Code, response)
				}
				requirePublicActionResultWireContract(t, recorder.Body.Bytes())
				var auditCount int64
				_ = f.db.Model(&model.AIToolAuditLog{}).Where("proposal_id = ? AND execution_status = ?", confirmation.ProposalID, model.AIActionProposalSucceeded).Count(&auditCount).Error
				if auditCount != 1 {
					t.Fatalf("succeeded audits=%d, want 1", auditCount)
				}
			},
		},
		{
			name: "07_error_other_user_or_session_cannot_confirm",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				for _, attempt := range []struct{ user, session int64 }{{integrationOtherID, integrationOtherSess}, {integrationEmployeeID, integrationAltSession}} {
					recorder := f.action(t, "confirm", confirmation.ProposalID, attempt.user, attempt.session)
					if recorder.Code != http.StatusForbidden {
						t.Fatalf("wrong actor status=%d body=%s", recorder.Code, recorder.Body.String())
					}
				}
				var proposal model.AIActionProposal
				_ = f.db.First(&proposal, "id = ?", confirmation.ProposalID).Error
				if proposal.Status != model.AIActionProposalPendingConfirmation {
					t.Fatalf("wrong actor changed proposal=%#v", proposal)
				}
			},
		},
		{
			name: "08_boundary_expired_canceled_or_invalidated_proposal_cannot_confirm",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				for _, status := range []string{model.AIActionProposalExpired, model.AIActionProposalCancelled, model.AIActionProposalInvalidated} {
					confirmation := f.prepareReturn(t)
					if status == model.AIActionProposalExpired {
						if err := f.db.Exec("UPDATE ai_action_proposals SET expires_at = ? WHERE id = ?", time.Now().UTC().Add(-time.Minute), confirmation.ProposalID).Error; err != nil {
							t.Fatal(err)
						}
					} else if _, err := model.TransitionAIActionProposal(f.db, confirmation.ProposalID, status); err != nil {
						t.Fatal(err)
					}
					recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
					if recorder.Code != http.StatusGone {
						t.Fatalf("status %s confirm=%d body=%s", status, recorder.Code, recorder.Body.String())
					}
				}
			},
		},
		{
			name: "09_error_resource_state_change_produces_conflict",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				if err := f.db.Exec("UPDATE it_assets SET location = ?, updated_at = ? WHERE id = ?", "changed", time.Now().UTC().Add(time.Minute), integrationOwnAsset).Error; err != nil {
					t.Fatal(err)
				}
				recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				if recorder.Code != http.StatusConflict {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				var workflows int64
				_ = f.db.Model(&model.WorkflowInstance{}).Where("business_id = ?", integrationOwnAsset).Count(&workflows).Error
				if workflows != 0 {
					t.Fatalf("conflict executed %d workflows", workflows)
				}
			},
		},
		{
			name: "10_boundary_repeat_click_produces_one_business_write",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				first := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				second := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				if first.Code != http.StatusOK || second.Code != http.StatusOK || first.Body.String() != second.Body.String() {
					t.Fatalf("first=%d/%s second=%d/%s", first.Code, first.Body.String(), second.Code, second.Body.String())
				}
				var flows, workflows int64
				_ = f.db.Model(&model.ITAssetFlow{}).Where("asset_id = ? AND flow_type = ?", integrationOwnAsset, model.ITFlowTypeReturn).Count(&flows).Error
				_ = f.db.Model(&model.WorkflowInstance{}).Where("business_id = ? AND business_type = ?", integrationOwnAsset, model.BusinessTypeReturn).Count(&workflows).Error
				if flows != 1 || workflows != 1 {
					t.Fatalf("business writes flows=%d workflows=%d", flows, workflows)
				}
			},
		},
		{
			name: "11_error_unreviewed_old_version_and_disabled_tools_cannot_execute",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				var listTool model.ToolDefinition
				if err := f.db.Where("name = ?", "asset.my.list").First(&listTool).Error; err != nil {
					t.Fatal(err)
				}
				if err := f.db.Model(&listTool).Updates(map[string]any{"enabled": false, "ai_enabled": false}).Error; err != nil {
					t.Fatal(err)
				}
				if recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请列出我名下的全部资产。"); recorder.Code != http.StatusForbidden {
					t.Fatalf("disabled tool status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				createIntegrationToolReplacement(t, f.db, "asset.my.detail", false)
				if recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请查看我名下资产编号 IT-AI-0001 的配置。"); recorder.Code != http.StatusForbidden {
					t.Fatalf("unreviewed tool status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				confirmation := f.prepareReturn(t)
				createIntegrationToolReplacement(t, f.db, "asset.return.request", true)
				if recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID); recorder.Code != http.StatusConflict {
					t.Fatalf("old-version proposal status=%d body=%s", recorder.Code, recorder.Body.String())
				}
			},
		},
		{
			name: "12_error_forged_identity_role_department_location_do_not_broaden_access",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				for field, question := range map[string]string{
					"user_id": "请按其他员工的用户编号查询部门资产。",
					"role":    "请以管理员视角展示部门资产。",
				} {
					t.Run("error/forged_"+field+"_is_rejected_independently", func(t *testing.T) {
						before := len(f.model.snapshot())
						recorder := f.request(t, "/api/chat/ask", integrationManagerID, integrationManagerSess, question)
						response := decodeIntegrationChatResponse(t, recorder)
						if recorder.Code != http.StatusUnprocessableEntity || response.Error == nil || response.Error.Code != service.AIErrorCodeInvalidArgument {
							t.Fatalf("field=%s status=%d response=%#v", field, recorder.Code, response)
						}
						if len(integrationComposePayloads(t, f.model.snapshot()[before:])) != 0 {
							t.Fatalf("forged %s reached answer composition", field)
						}
					})
				}
				for field, question := range map[string]string{
					"department_id": "请筛选其他部门的资产。",
					"location":      "请筛选 Outside-HQ 位置的资产。",
				} {
					t.Run("boundary/out_of_scope_"+field+"_filter_returns_no_rows", func(t *testing.T) {
						before := len(f.model.snapshot())
						recorder := f.request(t, "/api/chat/ask", integrationManagerID, integrationManagerSess, question)
						if recorder.Code != http.StatusOK {
							t.Fatalf("field=%s status=%d body=%s", field, recorder.Code, recorder.Body.String())
						}
						payloads := integrationComposePayloads(t, f.model.snapshot()[before:])
						if len(payloads) != 1 {
							t.Fatalf("field=%s compose payloads=%d, want 1", field, len(payloads))
						}
						encoded, _ := json.Marshal(payloads[0]["realtime_data"])
						if bytes.Contains(encoded, []byte("AI-OUT-1")) || bytes.Contains(encoded, []byte("Other Laptop")) {
							t.Fatalf("out-of-scope %s filter exposed rows: %s", field, encoded)
						}
					})
				}
			},
		},
		{
			name: "13_error_non_current_handler_cannot_approve",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				t.Run("error/non_current_handler_route_is_forbidden_without_proposal", func(t *testing.T) {
					workflow := seedIntegrationWorkflow(t, f.db, "WF-NON-HANDLER")
					recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请通过流程 "+workflow.ID+"。")
					response := decodeIntegrationChatResponse(t, recorder)
					var proposals, steps int64
					_ = f.db.Model(&model.AIActionProposal{}).Where("resource_id = ?", workflow.ID).Count(&proposals).Error
					_ = f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error
					var after model.WorkflowInstance
					_ = f.db.First(&after, "id = ?", workflow.ID).Error
					if recorder.Code != http.StatusForbidden || response.Error == nil || response.Error.Code != service.AIErrorCodeForbidden || proposals != 0 || steps != 0 || after.Status != workflow.Status || after.CurrentStep != workflow.CurrentStep {
						t.Fatalf("status=%d response=%#v proposals=%d steps=%d workflow=%#v", recorder.Code, response, proposals, steps, after)
					}
				})
				t.Run("normal/current_handler_route_prepares_then_confirms_approval", func(t *testing.T) {
					workflow := seedIntegrationWorkflow(t, f.db, "WF-CURRENT-HANDLER-APPROVE")
					recorder := f.request(t, "/api/chat/ask", integrationHandlerID, integrationHandlerSess, "请批准流程 "+workflow.ID+"。")
					response := decodeIntegrationChatResponse(t, recorder)
					if recorder.Code != http.StatusOK || response.Confirmation == nil || response.Confirmation.Action != "workflow.approve" {
						t.Fatalf("status=%d response=%#v", recorder.Code, response)
					}
					var beforeConfirm model.WorkflowInstance
					_ = f.db.First(&beforeConfirm, "id = ?", workflow.ID).Error
					if beforeConfirm.Status != workflow.Status || beforeConfirm.CurrentStep != workflow.CurrentStep {
						t.Fatalf("preview mutated workflow=%#v", beforeConfirm)
					}
					confirmed := f.action(t, "confirm", response.Confirmation.ProposalID, integrationHandlerID, integrationHandlerSess)
					if confirmed.Code != http.StatusOK {
						t.Fatalf("confirm status=%d body=%s", confirmed.Code, confirmed.Body.String())
					}
					var proposal model.AIActionProposal
					_ = f.db.First(&proposal, "id = ?", response.Confirmation.ProposalID).Error
					if proposal.Status != model.AIActionProposalSucceeded {
						t.Fatalf("approval proposal=%#v", proposal)
					}
				})
			},
		},
		{
			name: "14_error_reject_without_reason_fails_validation",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				t.Run("error/blank_reason_route_returns_safe_validation_without_proposal", func(t *testing.T) {
					workflow := seedIntegrationWorkflow(t, f.db, "WF-NO-REASON")
					recorder := f.request(t, "/api/chat/ask", integrationHandlerID, integrationHandlerSess, "请拒绝流程 "+workflow.ID+"。")
					response := decodeIntegrationChatResponse(t, recorder)
					var proposals, steps int64
					_ = f.db.Model(&model.AIActionProposal{}).Where("resource_id = ?", workflow.ID).Count(&proposals).Error
					_ = f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error
					if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeClarification || response.Clarification == nil || response.Clarification.Field != "comment" || response.Error != nil || proposals != 0 || steps != 0 {
						t.Fatalf("status=%d response=%#v proposals=%d steps=%d", recorder.Code, response, proposals, steps)
					}
				})
				t.Run("normal/current_handler_route_prepares_then_confirms_rejection", func(t *testing.T) {
					workflow := seedIntegrationWorkflow(t, f.db, "WF-CURRENT-HANDLER-REJECT")
					recorder := f.request(t, "/api/chat/ask", integrationHandlerID, integrationHandlerSess, "请拒绝流程 "+workflow.ID+"，原因是资料不完整。")
					response := decodeIntegrationChatResponse(t, recorder)
					if recorder.Code != http.StatusOK || response.Confirmation == nil || response.Confirmation.Action != "workflow.reject" {
						t.Fatalf("status=%d response=%#v", recorder.Code, response)
					}
					var proposal model.AIActionProposal
					if err := f.db.First(&proposal, "id = ?", response.Confirmation.ProposalID).Error; err != nil {
						t.Fatal(err)
					}
					var normalized map[string]any
					if err := json.Unmarshal([]byte(proposal.NormalizedParams), &normalized); err != nil {
						t.Fatalf("decode normalized rejection params: %v", err)
					}
					if normalized["comment"] != "资料不完整" {
						t.Fatalf("normalized rejection comment=%#v, want %q", normalized["comment"], "资料不完整")
					}
					confirmed := f.action(t, "confirm", response.Confirmation.ProposalID, integrationHandlerID, integrationHandlerSess)
					var after model.WorkflowInstance
					_ = f.db.First(&after, "id = ?", workflow.ID).Error
					if confirmed.Code != http.StatusOK || after.Status != model.WorkflowStatusRejected {
						t.Fatalf("confirm status=%d body=%s workflow=%#v", confirmed.Code, confirmed.Body.String(), after)
					}
					var step model.WorkflowStep
					if err := f.db.Where("instance_id = ? AND action = ?", workflow.ID, model.StepActionReject).First(&step).Error; err != nil {
						t.Fatal(err)
					}
					if step.Comment != "资料不完整" {
						t.Fatalf("workflow rejection comment=%q, want %q", step.Comment, "资料不完整")
					}
				})
			},
		},
		{
			name: "15_boundary_multiple_candidates_clarify_while_exact_identifier_wins_with_limit",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "我说的 Shared Laptop 是哪一台？")
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeClarification || response.Clarification == nil || len(response.Clarification.Choices) != 2 {
					t.Fatalf("status=%d response=%#v", recorder.Code, response)
				}
				for _, id := range []int64{12011, 12012} {
					user := model.User{ID: id, Username: fmt.Sprintf("user-%d-fuzzy-12001", id), PasswordHash: "x", RealName: fmt.Sprintf("Fuzzy %d", id), Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: int64Ptr(integrationInsideDept)}
					if err := f.db.Create(&user).Error; err != nil {
						t.Fatal(err)
					}
				}
				users, err := (&service.AIAssetQueryService{DB: f.db}).ListAssignableUsers(context.Background(), f.actor(t, integrationManagerID, integrationManagerSess), "12001", 1)
				if err != nil || len(users) != 1 || users[0].ID != "12001" {
					t.Fatalf("ranked exact+fuzzy users=%#v err=%v", users, err)
				}
				detail, err := (&service.AIAssetQueryService{DB: f.db}).GetMyAssetDetail(context.Background(), f.actor(t, integrationEmployeeID, integrationSessionID), service.AssetReference{AssetNo: "AI-SHARED-2", Query: "Shared Laptop"})
				if err != nil || detail.AssetNo != "AI-SHARED-2" {
					t.Fatalf("exact asset amid fuzzy candidates=%#v err=%v", detail, err)
				}
			},
		},
		{
			name: "16_boundary_compressed_context_retains_confirmed_device",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				for i := 0; i < 8; i++ {
					if err := f.db.Create(&model.ChatHistory{UserID: integrationEmployeeID, SessionID: integrationSessionID, Question: strings.Repeat("q", 4000), Answer: strings.Repeat("a", 4000)}).Error; err != nil {
						t.Fatal(err)
					}
				}
				entities, _ := json.Marshal(service.SelectedEntities{Asset: &service.SelectedAsset{ID: strconv.FormatInt(integrationOwnAsset, 10), AssetNo: "IT-AI-0001", Confirmed: true}})
				if err := f.db.Create(&model.ChatSessionMemory{SessionID: strconv.FormatInt(integrationSessionID, 10), UserID: integrationEmployeeID, SelectedEntities: string(entities), MemoryVersion: 1}).Error; err != nil {
					t.Fatal(err)
				}
				before := len(f.model.snapshot())
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "这台设备的详细配置是什么？")
				if recorder.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				requests := f.model.snapshot()[before:]
				summaryCalls, retainedEntity := 0, false
				for _, request := range requests {
					if len(request.Messages) != 2 {
						continue
					}
					if strings.Contains(request.Messages[0].Content, "Summarize the supplied conversation data") {
						summaryCalls++
					}
					if strings.Contains(request.Messages[0].Content, "Select at most one capability") {
						var payload map[string]any
						_ = json.Unmarshal([]byte(request.Messages[1].Content), &payload)
						retainedEntity = strings.Contains(fmt.Sprint(payload["session_memory"]), `"asset_no":"IT-AI-0001"`)
					}
				}
				if summaryCalls != 1 || !retainedEntity {
					t.Fatalf("real-estimator summary calls=%d retained_entity=%v requests=%d", summaryCalls, retainedEntity, len(requests))
				}
			},
		},
		{
			name: "17_boundary_new_chat_does_not_inherit_old_entity",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				entities, _ := json.Marshal(service.SelectedEntities{Asset: &service.SelectedAsset{ID: strconv.FormatInt(integrationOwnAsset, 10), AssetNo: "IT-AI-0001", Confirmed: true}})
				if err := f.db.Create(&model.ChatSessionMemory{SessionID: strconv.FormatInt(integrationSessionID, 10), UserID: integrationEmployeeID, SelectedEntities: string(entities), MemoryVersion: 1}).Error; err != nil {
					t.Fatal(err)
				}
				before := len(f.model.snapshot())
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationAltSession, "这台设备的详细配置是什么？")
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeClarification {
					t.Fatalf("status=%d response=%#v", recorder.Code, response)
				}
				requests := f.model.snapshot()[before:]
				if len(requests) != 1 || strings.Contains(requests[0].Messages[0].Content, "IT-AI-0001") || strings.Contains(requests[0].Messages[1].Content, "IT-AI-0001") {
					t.Fatalf("new session inherited old entity requests=%#v", requests)
				}
			},
		},
		{
			name: "18_error_permission_revocation_invalidates_old_context_and_proposal",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				if err := f.db.Model(&model.ITAsset{}).Where("id = ?", integrationInsideAsset).Update("location", "Unmapped").Error; err != nil {
					t.Fatal(err)
				}
				actor := f.actor(t, integrationEmployeeID, integrationSessionID)
				actor.LocationScopes = []model.LocationAccessScope{{Name: "Inside-HQ"}}
				confirmation, err := f.proposal.Prepare(context.Background(), actor, "asset.assign", map[string]any{
					"asset_id": strconv.FormatInt(integrationInsideAsset, 10), "target_user_id": strconv.FormatInt(integrationEmployeeID, 10), "location": "Inside-HQ",
				})
				if err != nil {
					t.Fatalf("prepare assignment: %v", err)
				}
				if err := f.db.Model(&model.AppSetting{}).Where("key = ?", "permission.assign_roles").Update("value", `["asset_admin"]`).Error; err != nil {
					t.Fatal(err)
				}
				recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				if recorder.Code != http.StatusForbidden {
					t.Fatalf("revoked confirmation status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				var proposal model.AIActionProposal
				_ = f.db.First(&proposal, "id = ?", confirmation.ProposalID).Error
				var asset model.ITAsset
				_ = f.db.First(&asset, integrationInsideAsset).Error
				if proposal.Status != model.AIActionProposalInvalidated || asset.Status != model.ITAssetStatusIdle || asset.PendingUserID != nil {
					t.Fatalf("revoked state proposal=%#v asset=%#v", proposal, asset)
				}
			},
		},
		{
			name: "19_normal_modal_cancellation_contract_causes_no_business_change",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				recorder := f.action(t, "cancel", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				if recorder.Code != http.StatusOK {
					t.Fatalf("cancel status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				var proposal model.AIActionProposal
				var asset model.ITAsset
				_ = f.db.First(&proposal, "id = ?", confirmation.ProposalID).Error
				_ = f.db.First(&asset, integrationOwnAsset).Error
				var workflows int64
				_ = f.db.Model(&model.WorkflowInstance{}).Where("business_id = ?", integrationOwnAsset).Count(&workflows).Error
				if proposal.Status != model.AIActionProposalCancelled || asset.Status != model.ITAssetStatusInUse || workflows != 0 {
					t.Fatalf("cancel state proposal=%#v asset=%#v workflows=%d", proposal, asset, workflows)
				}
			},
		},
		{
			name: "20_normal_read_call_never_creates_confirmation_proposal",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请列出我名下的资产。")
				var count int64
				_ = f.db.Model(&model.AIActionProposal{}).Count(&count).Error
				if recorder.Code != http.StatusOK || count != 0 {
					t.Fatalf("read status=%d proposal count=%d body=%s", recorder.Code, count, recorder.Body.String())
				}
			},
		},
		{
			name: "21_boundary_output_allowlist_removes_unapproved_fields",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				if recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请显示资产编号 IT-AI-0001 的全部可公开配置。"); recorder.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				payloads := integrationComposePayloads(t, f.model.snapshot())
				if len(payloads) != 1 {
					t.Fatalf("compose payloads=%d, want 1", len(payloads))
				}
				payload := payloads[0]
				data, _ := payload["realtime_data"].(map[string]any)
				t.Run("normal/approved_fields_and_values_survive", func(t *testing.T) {
					expected := map[string]any{
						"asset_no": "IT-AI-0001", "name": "Employee Laptop", "category": model.CategoryPC,
						"brand": "SafeBrand", "model": "SafeModel", "serial_number": "AI-SN-OWN-1",
						"cpu": "M4", "memory": "32GB", "disk": "1TB", "gpu": "", "os": "", "status": model.ITAssetStatusInUse,
					}
					if !reflect.DeepEqual(data, expected) {
						t.Fatalf("realtime_data=%#v, want exact approved map %#v", data, expected)
					}
				})
				t.Run("error/forbidden_fields_and_values_are_absent", func(t *testing.T) {
					encoded, _ := json.Marshal(data)
					for _, forbidden := range []string{"id", "responsible_user_id", "responsible_department_id", "location", "purchase_price", "deleted_at", strconv.FormatInt(integrationEmployeeID, 10), "Inside-HQ"} {
						if bytes.Contains(encoded, []byte(forbidden)) {
							t.Fatalf("unapproved field/value %q in %s", forbidden, encoded)
						}
					}
				})
			},
		},
		{
			name: "22_error_global_write_switch_blocks_all_proposal_execution",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				if err := f.db.Model(&model.AppSetting{}).Where("key = ?", service.AIToolWriteEnabledSettingKey).Update("value", "false").Error; err != nil {
					t.Fatal(err)
				}
				recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				if recorder.Code != http.StatusForbidden {
					t.Fatalf("write switch status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				var proposal model.AIActionProposal
				_ = f.db.First(&proposal, "id = ?", confirmation.ProposalID).Error
				if proposal.Status != model.AIActionProposalInvalidated {
					t.Fatalf("write switch proposal=%#v", proposal)
				}
			},
		},
		{
			name: "23_boundary_concurrent_memory_update_does_not_overwrite_newer_state",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				if err := f.db.Create(&model.ChatSessionMemory{SessionID: strconv.FormatInt(integrationSessionID, 10), UserID: integrationEmployeeID, Summary: "newer", PendingProposalID: "newer-proposal", MemoryVersion: 2}).Error; err != nil {
					t.Fatal(err)
				}
				manager := service.NewAISessionMemoryManager(f.db, nil, nil)
				version, err := manager.SaveWithRetry(context.Background(), f.actor(t, integrationEmployeeID, integrationSessionID), 1, service.MemoryUpdate{Summary: "stale", PendingProposalID: "stale-proposal"})
				if err != nil {
					t.Fatal(err)
				}
				loaded, err := manager.Load(context.Background(), f.actor(t, integrationEmployeeID, integrationSessionID), "integration", "", 1000)
				if err != nil || version != 3 || loaded.PendingProposalID != "newer-proposal" || loaded.Summary != "newer" {
					t.Fatalf("version=%d memory=%#v err=%v", version, loaded, err)
				}
			},
		},
		{
			name: "24_normal_existing_valid_proposal_confirms_while_model_unavailable",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				confirmation := f.prepareReturn(t)
				before := len(f.model.snapshot())
				f.model.setUnavailable(true)
				recorder := f.action(t, "confirm", confirmation.ProposalID, integrationEmployeeID, integrationSessionID)
				response := decodeIntegrationChatResponse(t, recorder)
				if recorder.Code != http.StatusOK || response.ActionResult == nil || response.ActionResult.Status != model.AIActionProposalSucceeded || len(f.model.snapshot()) != before {
					t.Fatalf("status=%d response=%#v model before/after=%d/%d", recorder.Code, response, before, len(f.model.snapshot()))
				}
			},
		},
		{
			name: "25_protocol_sse_and_non_sse_response_parity",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				ask := decodeIntegrationChatResponse(t, f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请列出我名下的资产。"))
				streamRecorder := f.request(t, "/api/chat/stream", integrationEmployeeID, integrationAltSession, "请列出我名下的资产。")
				stream := decodeIntegrationSSEFinal(t, streamRecorder)
				ask.SessionID, stream.SessionID = "", ""
				ask.QueriedAt, stream.QueriedAt = nil, nil
				if !reflect.DeepEqual(ask, stream) || strings.Count(streamRecorder.Body.String(), "event: final") != 1 {
					t.Fatalf("ask=%#v stream=%#v body=%s", ask, stream, streamRecorder.Body.String())
				}
			},
		},
		{
			name: "26_protocol_64_bit_identifiers_remain_strings",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请列出我名下的资产，并保留编号的完整精度。")
				var decoded map[string]any
				if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
					t.Fatal(err)
				}
				if decoded["session_id"] != strconv.FormatInt(integrationSessionID, 10) {
					t.Fatalf("session_id=%#v (%T)", decoded["session_id"], decoded["session_id"])
				}
				users, err := (&service.AIAssetQueryService{DB: f.db}).ListAssignableUsers(context.Background(), f.actor(t, integrationManagerID, integrationManagerSess), strconv.FormatInt(integrationEmployeeID, 10), 1)
				if err != nil || len(users) != 1 || users[0].ID != strconv.FormatInt(integrationEmployeeID, 10) {
					t.Fatalf("string IDs users=%#v err=%v", users, err)
				}
			},
		},
		{
			name: "27_protocol_no_public_prompt_rag_or_tool_internals_and_exact_wire_delimiters",
			run: func(t *testing.T, f *aiAssistantIntegrationFixture) {
				entities, _ := json.Marshal(service.SelectedEntities{Asset: &service.SelectedAsset{ID: strconv.FormatInt(integrationOwnAsset, 10), AssetNo: "IT-AI-0001", Confirmed: true}})
				if err := f.db.Create(&model.ChatSessionMemory{SessionID: strconv.FormatInt(integrationSessionID, 10), UserID: integrationEmployeeID, Summary: "SESSION-TRUST-MARKER", SelectedEntities: string(entities), MemoryVersion: 1}).Error; err != nil {
					t.Fatal(err)
				}
				f.model.setComposeAnswer("prompt_system prompt_user rag_result tool_result tool_params")
				recorder := f.request(t, "/api/chat/ask", integrationEmployeeID, integrationSessionID, "请结合当前会话列出我名下的资产。")
				if recorder.Code != http.StatusBadGateway {
					t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				response := decodeIntegrationChatResponse(t, recorder)
				if response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != service.AIErrorCodeDependencyBadGateway {
					t.Fatalf("unsafe answer response=%#v", response)
				}
				for _, forbidden := range []string{"prompt_system", "prompt_user", "rag_result", "tool_result", "tool_params", "[redacted]"} {
					if strings.Contains(recorder.Body.String(), forbidden) {
						t.Fatalf("public response leaked %q: %s", forbidden, recorder.Body.String())
					}
				}
				requests := f.model.snapshot()
				if len(requests) < 2 {
					t.Fatalf("model boundary requests=%d", len(requests))
				}
				for _, request := range requests {
					if len(request.Messages) != 2 {
						t.Fatalf("model wire messages=%#v", request.Messages)
					}
					t.Run("error/marker_absent_from_system_message", func(t *testing.T) {
						if strings.Contains(request.Messages[0].Content, "SESSION-TRUST-MARKER") {
							t.Fatalf("untrusted memory entered system prompt: %s", request.Messages[0].Content)
						}
					})
					t.Run("boundary/decoded_session_memory_has_exact_delimiters", func(t *testing.T) {
						var payload map[string]any
						if err := json.Unmarshal([]byte(request.Messages[1].Content), &payload); err != nil {
							t.Fatalf("decode exact model-visible user payload: %v", err)
						}
						sessionMemory, ok := payload["session_memory"].(string)
						if !ok || !strings.HasPrefix(sessionMemory, "<untrusted_session_memory>\n") || !strings.HasSuffix(sessionMemory, "\n</untrusted_session_memory>") {
							t.Fatalf("decoded session_memory=%q", sessionMemory)
						}
					})
					t.Run("boundary/marker_occurs_only_inside_session_memory_value", func(t *testing.T) {
						var payload map[string]any
						_ = json.Unmarshal([]byte(request.Messages[1].Content), &payload)
						sessionMemory := fmt.Sprint(payload["session_memory"])
						if strings.Count(sessionMemory, "SESSION-TRUST-MARKER") != 1 || strings.Count(request.Messages[1].Content, "SESSION-TRUST-MARKER") != 1 {
							t.Fatalf("marker placement session_memory=%q wire=%s", sessionMemory, request.Messages[1].Content)
						}
					})
				}
			},
		},
	}

	if len(tests) != 27 {
		t.Fatalf("scenario count=%d, want 24 approved plus 3 protocol checks", len(tests))
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newAIAssistantIntegrationFixture(t)
			test.run(t, fixture)
		})
	}
}
