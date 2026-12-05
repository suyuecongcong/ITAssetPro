package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"

	chromem "github.com/philippgille/chromem-go"
)

type orchestratorSequenceModel struct {
	selections []AIModelSelection
	requests   []AIModelSelectionRequest
	composed   []AIModelComposeRequest
}

func (m *orchestratorSequenceModel) Select(_ context.Context, request AIModelSelectionRequest) (AIModelSelection, error) {
	m.requests = append(m.requests, request)
	index := len(m.requests) - 1
	if index >= len(m.selections) {
		return AIModelSelection{Type: "answer", Answer: "done"}, nil
	}
	return m.selections[index], nil
}

func (m *orchestratorSequenceModel) Compose(_ context.Context, request AIModelComposeRequest) (string, error) {
	m.composed = append(m.composed, request)
	return "受控回答", nil
}

func useOrchestratorRAGVectorDB(t *testing.T, documents map[string][]chromem.Document) {
	t.Helper()
	embedding := func(context.Context, string) ([]float32, error) { return []float32{1}, nil }
	db := chromem.NewDB()
	for name, docs := range documents {
		collection, err := db.GetOrCreateCollection(name, nil, embedding)
		if err != nil {
			t.Fatalf("create vector collection %s: %v", name, err)
		}
		for _, document := range docs {
			document.Embedding = []float32{1}
			if err := collection.AddDocument(context.Background(), document); err != nil {
				t.Fatalf("add vector document %s/%s: %v", name, document.ID, err)
			}
		}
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
}

func composeTokenCount(t *testing.T, modelName string, request AIModelComposeRequest) int {
	t.Helper()
	systemPrompt, userPrompt, err := encodeAIComposeRequest(request)
	if err != nil {
		t.Fatalf("encode compose request: %v", err)
	}
	return (ModelAwareTokenEstimator{}).Estimate(modelName, systemPrompt+"\n"+userPrompt)
}

func TestAIOrchestratorFixRound1RAGIsolationAndTwoTurnGrounding(t *testing.T) {
	t.Run("normal/production RAG excludes another user's operational asset from compose", func(t *testing.T) {
		db := openAIGatewayFixDB(t)
		useAIGatewayFixModelDB(t, db)
		if err := db.Create(&model.User{ID: 901, Username: "rag-actor", Status: model.UserStatusActive, Role: model.RoleEmployee}).Error; err != nil {
			t.Fatalf("create RAG actor: %v", err)
		}
		useOrchestratorRAGVectorDB(t, map[string][]chromem.Document{
			collectionKnowledge: {{ID: "kb-warranty", Content: "公共知识：员工设备保修期可在资产详情中查看。", Metadata: map[string]string{"reviewed": "true"}}},
			collectionAssets:    {{ID: "asset-other", Content: "OTHER-USER-PRIVATE-ASSET secret-owner-902", Metadata: map[string]string{"owner_user_id": "902"}}},
		})
		fixture := newOrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "answer", Answer: "draft"}
		fixture.model.answer = "请在资产详情中查看保修期。"
		fixture.service = NewAIOrchestrator(AIOrchestratorDependencies{
			Memory: fixture.memory, Discovery: fixture.discovery, Model: fixture.model, Gateway: fixture.gateway,
			RAG:     &vectorOrchestratorRAG{cfg: &config.Config{AI: config.AIConfig{EnableVector: true, MaxContext: 10}}},
			Limiter: NewAIRequestRateLimiter(20, 5, time.Minute), ModelName: "test-model", MaxPromptTokens: 1000,
		})

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "设备保修政策是什么？")
		if err != nil || response.Type != ChatResponseTypeAnswer {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if !strings.Contains(fixture.model.composed.RAGContext, "公共知识") {
			t.Fatalf("reviewed knowledge missing from compose: %q", fixture.model.composed.RAGContext)
		}
		if strings.Contains(fixture.model.composed.RAGContext, "OTHER-USER-PRIVATE-ASSET") {
			t.Fatalf("cross-user operational asset reached compose: %q", fixture.model.composed.RAGContext)
		}
	})

	t.Run("normal/real detail read stores trusted ID for second-turn return preparation", func(t *testing.T) {
		fixture := newAIActionProposalFixture(t)
		if err := fixture.db.AutoMigrate(&model.ChatSession{}, &model.ChatHistory{}, &model.ChatSessionMemory{}); err != nil {
			t.Fatalf("migrate chat memory tables: %v", err)
		}
		if err := fixture.db.Create(&model.ChatSession{ID: fixture.sessionID, UserID: fixture.userID, Title: "两轮设备归还"}).Error; err != nil {
			t.Fatalf("create chat session: %v", err)
		}
		createGatewayTool(t, fixture.db, gatewayToolFixture{
			Key: "asset.my.detail", Permission: "asset.self.read", Enabled: true, AIEnabled: true, Active: true,
			OutputPolicy: `{"allow":["asset_no","name","category","brand","model","serial_number","cpu","memory","disk","gpu","os","warranty_expiry","status"],"max_items":1}`,
		})
		gateway, _ := newGatewayUnderTest(fixture.db)
		sequence := &orchestratorSequenceModel{selections: []AIModelSelection{
			{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"asset_no": fixture.asset.AssetNo}},
			{Type: "tool", ToolKey: "asset.return.request", Parameters: map[string]any{"asset_id": "999999999", "remark": "更新设备"}},
		}}
		discovery := &orchestratorDiscoveryStub{tools: []AIOrchestratorTool{
			orchestratorTool("asset.my.detail", model.AIToolOperationRead),
			orchestratorTool("asset.return.request", model.AIToolOperationWrite),
		}}
		memory := &aiSessionOrchestratorMemory{manager: NewAISessionMemoryManager(fixture.db, ModelAwareTokenEstimator{}, nil)}
		orchestrator := NewAIOrchestrator(AIOrchestratorDependencies{
			Memory: memory, Discovery: discovery, Model: sequence, Gateway: gateway,
			Limiter: NewAIRequestRateLimiter(20, 5, time.Minute), ModelName: "test-model", MaxPromptTokens: 1200,
		})
		actor := fixture.actor(t, fixture.userID, fixture.sessionID)

		first, err := orchestrator.Ask(context.Background(), actor, "查询 "+fixture.asset.AssetNo+" 的配置")
		if err != nil || first.Type != ChatResponseTypeAnswer {
			t.Fatalf("first response=%#v err=%v", first, err)
		}
		stored, err := memory.Load(context.Background(), actor, "test-model", "归还这台设备", 1200)
		if err != nil {
			t.Fatalf("load stored memory: %v", err)
		}
		if stored.SelectedEntities.Asset == nil || stored.SelectedEntities.Asset.ID != strconv.FormatInt(fixture.asset.ID, 10) || !stored.SelectedEntities.Asset.Confirmed {
			t.Fatalf("stored asset = %#v, want trusted server ID %d", stored.SelectedEntities.Asset, fixture.asset.ID)
		}

		second, err := orchestrator.Ask(context.Background(), actor, "归还这台设备，原因是更新设备")
		if err != nil || second.Type != ChatResponseTypeActionConfirmation || second.Confirmation == nil {
			t.Fatalf("second response=%#v err=%v", second, err)
		}
		proposal := loadProposal(t, fixture.db, second.Confirmation.ProposalID)
		if proposal.ResourceID != strconv.FormatInt(fixture.asset.ID, 10) || strings.Contains(proposal.NormalizedParams, "999999999") {
			t.Fatalf("proposal used untrusted model ID: %#v", proposal)
		}
	})
}

func TestAIOrchestratorFixRound1GroundsEveryModelIdentifier(t *testing.T) {
	t.Run("boundary/explicit ambiguous asset name returns authorized safe choices", func(t *testing.T) {
		fixture := newOrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.return.request", Parameters: map[string]any{"asset_id": "model-invented", "query": "MacBook"}}
		fixture.gateway.readErr = &ErrClarificationRequired{AIError: NewClarificationAIError(nil), Candidates: []AssetCandidate{{AssetNo: "IT-A", Name: "MacBook A"}, {AssetNo: "IT-B", Name: "MacBook B"}}}
		fixture.gateway.confirmation = ActionConfirmation{ProposalID: "must-not-exist"}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "我要归还 MacBook")
		if err != nil || response.Type != ChatResponseTypeClarification || response.Clarification == nil || len(response.Clarification.Choices) != 2 {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if fixture.gateway.readCalls != 1 || fixture.gateway.prepareCalls != 0 {
			t.Fatalf("gateway calls read=%d prepare=%d", fixture.gateway.readCalls, fixture.gateway.prepareCalls)
		}
	})

	t.Run("error/model asset number absent from current input is not sent to detail gateway", func(t *testing.T) {
		fixture := newOrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"asset_no": "IT-MODEL-FORGED"}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "我的设备配置是什么？")
		if err != nil || response.Type != ChatResponseTypeClarification || fixture.gateway.readCalls != 0 {
			t.Fatalf("response=%#v err=%v read_calls=%d", response, err, fixture.gateway.readCalls)
		}
	})

	t.Run("error/model asset ID absent from current input and memory cannot prepare return", func(t *testing.T) {
		fixture := newOrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.return.request", Parameters: map[string]any{"asset_id": "9007199254740999"}}
		fixture.gateway.confirmation = ActionConfirmation{ProposalID: "must-not-exist"}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "我要归还设备")
		if err != nil || response.Type != ChatResponseTypeClarification || fixture.gateway.prepareCalls != 0 {
			t.Fatalf("response=%#v err=%v prepare_calls=%d", response, err, fixture.gateway.prepareCalls)
		}
	})

	t.Run("error/model workflow ID absent from current input and memory cannot prepare approval", func(t *testing.T) {
		fixture := newOrchestratorFixture(t)
		fixture.discovery.tools = append(fixture.discovery.tools, orchestratorTool("workflow.approve", model.AIToolOperationWrite))
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "workflow.approve", Parameters: map[string]any{"workflow_id": "WF-MODEL-FORGED"}}
		fixture.gateway.confirmation = ActionConfirmation{ProposalID: "must-not-exist"}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "审批这个流程")
		if err != nil || response.Type != ChatResponseTypeClarification || fixture.gateway.prepareCalls != 0 {
			t.Fatalf("response=%#v err=%v prepare_calls=%d", response, err, fixture.gateway.prepareCalls)
		}
	})
}

func TestAIOrchestratorFixRound1BudgetsEntireComposePayload(t *testing.T) {
	t.Run("boundary/oversized RAG is trimmed after governed realtime data", func(t *testing.T) {
		const maxTokens = 400
		fixture := newOrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"asset_no": "IT-BUDGET-1"}}
		fixture.gateway.readResult = GatewayResult{ToolKey: "asset.my.detail", Payload: map[string]any{"asset_no": "IT-BUDGET-1", "cpu": "GOVERNED-KEEP"}}
		fixture.rag.snippets = []string{strings.Repeat("RAG-CONTEXT ", 400) + "RAG-DROP-TAIL"}
		fixture.service = NewAIOrchestrator(AIOrchestratorDependencies{
			Memory: fixture.memory, Discovery: fixture.discovery, Model: fixture.model, Gateway: fixture.gateway, RAG: fixture.rag,
			Limiter: NewAIRequestRateLimiter(20, 5, time.Minute), ModelName: "test-model", MaxPromptTokens: maxTokens,
		})

		if _, err := fixture.service.Ask(context.Background(), orchestratorActor(), "IT-BUDGET-1 配置"); err != nil {
			t.Fatalf("Ask: %v", err)
		}
		if got := composeTokenCount(t, "test-model", fixture.model.composed); got > maxTokens {
			t.Fatalf("compose tokens=%d, want <=%d", got, maxTokens)
		}
		governed, _ := json.Marshal(fixture.model.composed.GovernedData)
		if !strings.Contains(string(governed), "GOVERNED-KEEP") || strings.Contains(fixture.model.composed.RAGContext, "RAG-DROP-TAIL") {
			t.Fatalf("priority violated: governed=%s rag_tail=%t", governed, strings.Contains(fixture.model.composed.RAGContext, "RAG-DROP-TAIL"))
		}
	})

	t.Run("boundary/oversized governed data remains bounded and outranks RAG", func(t *testing.T) {
		const maxTokens = 400
		fixture := newOrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"asset_no": "IT-BUDGET-2"}}
		fixture.gateway.readResult = GatewayResult{ToolKey: "asset.my.detail", Payload: map[string]any{
			"asset_no": "IT-BUDGET-2", "details": "GOVERNED-PREFIX " + strings.Repeat("large-governed-value ", 500),
		}}
		fixture.rag.snippets = []string{"RAG-MUST-DROP " + strings.Repeat("rag ", 200)}
		fixture.service = NewAIOrchestrator(AIOrchestratorDependencies{
			Memory: fixture.memory, Discovery: fixture.discovery, Model: fixture.model, Gateway: fixture.gateway, RAG: fixture.rag,
			Limiter: NewAIRequestRateLimiter(20, 5, time.Minute), ModelName: "test-model", MaxPromptTokens: maxTokens,
		})

		if _, err := fixture.service.Ask(context.Background(), orchestratorActor(), "IT-BUDGET-2 配置"); err != nil {
			t.Fatalf("Ask: %v", err)
		}
		if got := composeTokenCount(t, "test-model", fixture.model.composed); got > maxTokens {
			t.Fatalf("compose tokens=%d, want <=%d", got, maxTokens)
		}
		governed, _ := json.Marshal(fixture.model.composed.GovernedData)
		if !strings.Contains(string(governed), "GOVERNED-PREFIX") || fixture.model.composed.RAGContext != "" {
			t.Fatalf("governed/RAG priority = %s / %q", governed, fixture.model.composed.RAGContext)
		}
	})
}
