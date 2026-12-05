package service

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"ITAssetPro/internal/model"
)

type round2GatewayCall struct {
	toolKey string
	params  map[string]any
}

type round2OrchestratorGateway struct {
	readResults  map[string]GatewayResult
	readErrors   map[string]error
	readCalls    []round2GatewayCall
	confirmation ActionConfirmation
	prepareCalls []round2GatewayCall
}

func (g *round2OrchestratorGateway) ExecuteRead(_ context.Context, _ ActorContext, toolKey string, params map[string]any) (GatewayResult, error) {
	g.readCalls = append(g.readCalls, round2GatewayCall{toolKey: toolKey, params: cloneAnyMap(params)})
	if err := g.readErrors[toolKey]; err != nil {
		return GatewayResult{}, err
	}
	return g.readResults[toolKey], nil
}

func (g *round2OrchestratorGateway) PrepareWrite(_ context.Context, _ ActorContext, toolKey string, params map[string]any) (ActionConfirmation, error) {
	g.prepareCalls = append(g.prepareCalls, round2GatewayCall{toolKey: toolKey, params: cloneAnyMap(params)})
	return g.confirmation, nil
}

func newRound2OrchestratorFixture(t *testing.T) (*orchestratorFixture, *round2OrchestratorGateway) {
	t.Helper()
	fixture := newOrchestratorFixture(t)
	gateway := &round2OrchestratorGateway{
		readResults: make(map[string]GatewayResult),
		readErrors:  make(map[string]error),
		confirmation: ActionConfirmation{
			Type: ChatResponseTypeActionConfirmation, ProposalID: "round-2-proposal",
			Action: "test-action", Title: "确认操作", ExpiresAt: time.Now().Add(5 * time.Minute),
		},
	}
	fixture.service = NewAIOrchestrator(AIOrchestratorDependencies{
		Memory: fixture.memory, Discovery: fixture.discovery, Model: fixture.model, Gateway: gateway,
		RAG: fixture.rag, Limiter: fixture.limiter, ModelName: "orchestrator-model", MaxPromptTokens: 3000,
	})
	return fixture, gateway
}

func requireRound2Clarification(t *testing.T, response ChatResponse, err error) {
	t.Helper()
	if err != nil || response.Type != ChatResponseTypeClarification || response.Clarification == nil {
		t.Fatalf("response=%#v err=%v, want clarification", response, err)
	}
}

func TestAIOrchestratorNaturalTargetUserIdentifierGrounding(t *testing.T) {
	tests := []struct {
		name     string
		question string
		value    string
		want     bool
	}{
		{name: "normal/user_number_after_recipient_name", question: "请把这台设备分配给 Task 12 Employee（用户编号 5），位置在总部。", value: "5", want: true},
		{name: "normal/target_user_number", question: "请将设备交给目标用户编号 8103。", value: "8103", want: true},
		{name: "boundary/recipient_number_with_full_width_colon", question: "接收人编号：5。", value: "5", want: true},
		{name: "boundary/user_number_with_ascii_colon", question: "用户编号:5", value: "5", want: true},
		{name: "boundary/target_user_number_with_spacing_and_hash", question: "目标用户编号   #   0005", value: "0005", want: true},
		{name: "error/bare_unrelated_number", question: "请把 5 号会议室的设备移到前台。", value: "5", want: false},
		{name: "error/value_is_prefix_of_another_user_number", question: "请分配给用户编号 50。", value: "5", want: false},
		{name: "error/value_is_embedded_in_another_identifier", question: "请分配给用户编号 DEV-5。", value: "5", want: false},
		{name: "error/asset_number_digit_is_not_a_user", question: "请查询资产编号 IT-5 的状态。", value: "5", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := map[string]any{"target_user_id": tt.value}
			if got := groundExplicitAIIdentifier(tt.question, params, "target_user_id"); got != tt.want {
				t.Fatalf("groundExplicitAIIdentifier(%q, %q)=%t, want %t", tt.question, tt.value, got, tt.want)
			}
		})
	}
}

func TestAIOrchestratorFixRound2ExactIdentifierGrounding(t *testing.T) {
	t.Run("normal/labeled numeric asset ID with punctuation reaches detail read", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"id": "8401"}}
		fixture.model.answer = "受控设备详情"
		gateway.readResults["asset.my.detail"] = GatewayResult{ToolKey: "asset.my.detail", Payload: map[string]any{"asset_no": "IT-A-8401"}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "请查看资产ID：8401，的配置。")
		if err != nil || response.Type != ChatResponseTypeAnswer {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if len(gateway.readCalls) != 1 || gateway.readCalls[0].toolKey != "asset.my.detail" || gateway.readCalls[0].params["id"] != "8401" {
			t.Fatalf("detail calls=%#v", gateway.readCalls)
		}
	})

	t.Run("normal/assignment resolves exact target through authorized user read", func(t *testing.T) {
		proposal := newAIActionProposalFixture(t)
		idle := model.ITAsset{
			ID: 8412, AssetNo: "IT-A-8412", SN: "AI-R2-8412", Category: model.CategoryPC,
			Name: "待分配电脑", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle,
			ResponsibleDepartmentID: &proposal.departmentID, Location: "HQ-Store",
		}
		if err := proposal.db.Create(&idle).Error; err != nil {
			t.Fatalf("create idle assignment asset: %v", err)
		}
		createGatewayTool(t, proposal.db, gatewayToolFixture{
			Key: "asset.scoped.detail", Permission: "asset.assign", Enabled: true, AIEnabled: true, Active: true,
			OutputPolicy: `{"allow":["asset_no","name","status"],"max_items":1}`,
		})
		createGatewayTool(t, proposal.db, gatewayToolFixture{
			Key: "asset.assignable.users", Permission: "asset.assign", Enabled: true, AIEnabled: true, Active: true,
			OutputPolicy: `{"allow":["id","username","real_name","department_id"],"max_items":10}`,
		})
		gateway, _ := newGatewayUnderTest(proposal.db)
		memory := &orchestratorMemoryStub{loaded: SessionContext{
			MemoryVersion: 1,
			SelectedEntities: SelectedEntities{Asset: &SelectedAsset{
				ID: strconv.FormatInt(idle.ID, 10), AssetNo: idle.AssetNo, Confirmed: true,
			}},
		}}
		discovery := &orchestratorDiscoveryStub{tools: []AIOrchestratorTool{
			orchestratorTool("asset.scoped.detail", model.AIToolOperationRead),
			orchestratorTool("asset.assignable.users", model.AIToolOperationRead),
			orchestratorTool("asset.assign", model.AIToolOperationWrite),
		}}
		selectionModel := &orchestratorModelStub{selection: AIModelSelection{
			Type: "tool", ToolKey: "asset.assign", Parameters: map[string]any{
				"asset_id": strconv.FormatInt(idle.ID, 10), "target_user_id": strconv.FormatInt(proposal.targetUserID, 10), "location": "HQ-Desk-2",
			},
		}}
		orchestrator := NewAIOrchestrator(AIOrchestratorDependencies{
			Memory: memory, Discovery: discovery, Model: selectionModel, Gateway: gateway,
			Limiter: NewAIRequestRateLimiter(20, 5, time.Minute), ModelName: "test-model", MaxPromptTokens: 1200,
		})

		actor := proposal.actor(t, proposal.userID, proposal.sessionID)
		actor.EffectiveRoles = []string{model.RoleEmployee, model.RoleAssetAdmin}
		actor.LocationScopes = []model.LocationAccessScope{{Name: "HQ"}}
		response, err := orchestrator.Ask(context.Background(), actor,
			"请把这台设备分配给 Task 12 Employee（用户编号 8103），位置 HQ-Desk-2。")
		if err != nil || response.Type != ChatResponseTypeActionConfirmation || response.Confirmation == nil {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		var authorizedUserReads int64
		if err := proposal.db.Model(&model.AIToolAuditLog{}).Where("tool_key = ? AND execution_status = ?", "asset.assignable.users", "succeeded").Count(&authorizedUserReads).Error; err != nil {
			t.Fatalf("count assignable-user reads: %v", err)
		}
		if authorizedUserReads != 1 {
			t.Fatalf("authorized assignable-user reads=%d, want 1", authorizedUserReads)
		}
		stored := loadProposal(t, proposal.db, response.Confirmation.ProposalID)
		var normalized map[string]any
		if err := json.Unmarshal([]byte(stored.NormalizedParams), &normalized); err != nil {
			t.Fatalf("decode normalized assignment: %v", err)
		}
		if stored.ResourceID != "8412" || normalized["target_user_id"] != "8103" {
			t.Fatalf("assignment proposal=%#v", stored)
		}
	})

	t.Run("boundary/exact asset number wins over a colliding model asset ID", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.return.request", Parameters: map[string]any{
			"asset_id": "12", "asset_no": "IT-1234", "remark": "设备更新",
		}}
		gateway.readResults["asset.my.detail"] = GatewayResult{ToolKey: "asset.my.detail", TrustedEntities: SelectedEntities{
			Asset: &SelectedAsset{ID: "4401", AssetNo: "IT-1234", Confirmed: true},
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "我要归还（IT-1234），原因是设备更新。")
		if err != nil || response.Type != ChatResponseTypeActionConfirmation {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if len(gateway.readCalls) != 1 || gateway.readCalls[0].params["asset_no"] != "IT-1234" || gateway.readCalls[0].params["id"] != nil {
			t.Fatalf("asset resolution calls=%#v", gateway.readCalls)
		}
		if len(gateway.prepareCalls) != 1 || gateway.prepareCalls[0].params["asset_id"] != "4401" {
			t.Fatalf("return preparation calls=%#v", gateway.prepareCalls)
		}
	})

	t.Run("boundary/prefixed workflow token inside punctuation reaches detail read", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.discovery.tools = append(fixture.discovery.tools, orchestratorTool("workflow.my.detail", model.AIToolOperationRead))
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "workflow.my.detail", Parameters: map[string]any{"workflow_id": "WF-100"}}
		fixture.model.answer = "受控流程详情"
		gateway.readResults["workflow.my.detail"] = GatewayResult{ToolKey: "workflow.my.detail", Payload: map[string]any{"id": "WF-100"}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "请查看（WF-100），然后告诉我状态。")
		if err != nil || response.Type != ChatResponseTypeAnswer {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if len(gateway.readCalls) != 1 || gateway.readCalls[0].params["workflow_id"] != "WF-100" {
			t.Fatalf("workflow detail calls=%#v", gateway.readCalls)
		}
	})

	t.Run("boundary/labeled numeric workflow ID can prepare reject", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.discovery.tools = append(fixture.discovery.tools,
			orchestratorTool("workflow.my.detail", model.AIToolOperationRead),
			orchestratorTool("workflow.reject", model.AIToolOperationWrite),
		)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "workflow.reject", Parameters: map[string]any{"workflow_id": "1", "comment": "资料不完整"}}
		gateway.readResults["workflow.my.detail"] = GatewayResult{ToolKey: "workflow.my.detail", TrustedEntities: SelectedEntities{
			Workflow: &SelectedWorkflow{ID: "1", Status: model.WorkflowStatusPending, Confirmed: true},
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "请拒绝流程ID：1，原因是资料不完整。")
		if err != nil || response.Type != ChatResponseTypeActionConfirmation {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if len(gateway.readCalls) != 1 || len(gateway.prepareCalls) != 1 || gateway.prepareCalls[0].params["workflow_id"] != "1" {
			t.Fatalf("workflow reject calls reads=%#v writes=%#v", gateway.readCalls, gateway.prepareCalls)
		}
	})

	t.Run("boundary/longer explicit asset ID is not replaced by a shorter memory ID", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.memory.loaded.SelectedEntities.Asset = &SelectedAsset{ID: "12", AssetNo: "IT-A-12", Confirmed: true}
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.return.request", Parameters: map[string]any{"asset_id": "123", "remark": "更新"}}
		gateway.readResults["asset.my.detail"] = GatewayResult{ToolKey: "asset.my.detail", TrustedEntities: SelectedEntities{
			Asset: &SelectedAsset{ID: "123", AssetNo: "IT-A-123", Confirmed: true},
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "请归还资产ID：123，原因是更新。")
		if err != nil || response.Type != ChatResponseTypeActionConfirmation {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if len(gateway.readCalls) != 1 || len(gateway.prepareCalls) != 1 || gateway.prepareCalls[0].params["asset_id"] != "123" {
			t.Fatalf("asset memory collision reads=%#v writes=%#v", gateway.readCalls, gateway.prepareCalls)
		}
	})

	t.Run("boundary/longer explicit workflow ID is not replaced by a shorter memory ID", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.memory.loaded.SelectedEntities.Workflow = &SelectedWorkflow{ID: "1", Status: model.WorkflowStatusPending, Confirmed: true}
		fixture.discovery.tools = append(fixture.discovery.tools,
			orchestratorTool("workflow.my.detail", model.AIToolOperationRead),
			orchestratorTool("workflow.approve", model.AIToolOperationWrite),
		)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "workflow.approve", Parameters: map[string]any{"workflow_id": "WF-100"}}
		gateway.readResults["workflow.my.detail"] = GatewayResult{ToolKey: "workflow.my.detail", TrustedEntities: SelectedEntities{
			Workflow: &SelectedWorkflow{ID: "WF-100", Status: model.WorkflowStatusPending, Confirmed: true},
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "请审批（WF-100）。")
		if err != nil || response.Type != ChatResponseTypeActionConfirmation {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		if len(gateway.readCalls) != 1 || len(gateway.prepareCalls) != 1 || gateway.prepareCalls[0].params["workflow_id"] != "WF-100" {
			t.Fatalf("workflow memory collision reads=%#v writes=%#v", gateway.readCalls, gateway.prepareCalls)
		}
	})

	t.Run("error/numeric asset ID is not grounded by a date substring", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"id": "12"}}
		gateway.readResults["asset.my.detail"] = GatewayResult{ToolKey: "asset.my.detail", Payload: map[string]any{"asset_no": "WRONG-12"}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "查询 2026-12-31 的设备配置。")
		requireRound2Clarification(t, response, err)
		if len(gateway.readCalls) != 0 {
			t.Fatalf("colliding asset ID reached gateway: %#v", gateway.readCalls)
		}
	})

	t.Run("error/workflow ID is not grounded by a longer workflow token", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.discovery.tools = append(fixture.discovery.tools,
			orchestratorTool("workflow.my.detail", model.AIToolOperationRead),
			orchestratorTool("workflow.approve", model.AIToolOperationWrite),
		)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "workflow.approve", Parameters: map[string]any{"workflow_id": "1"}}
		gateway.readResults["workflow.my.detail"] = GatewayResult{ToolKey: "workflow.my.detail", TrustedEntities: SelectedEntities{
			Workflow: &SelectedWorkflow{ID: "1", Confirmed: true},
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "请审批 WF-100。")
		requireRound2Clarification(t, response, err)
		if len(gateway.readCalls) != 0 || len(gateway.prepareCalls) != 0 {
			t.Fatalf("colliding workflow ID advanced: reads=%#v writes=%#v", gateway.readCalls, gateway.prepareCalls)
		}
	})

	t.Run("error/target user ID is not grounded by an asset number", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.memory.loaded.SelectedEntities.Asset = &SelectedAsset{ID: "4402", AssetNo: "IT-A-4402", Confirmed: true}
		fixture.discovery.tools = append(fixture.discovery.tools,
			orchestratorTool("asset.assignable.users", model.AIToolOperationRead),
			orchestratorTool("asset.assign", model.AIToolOperationWrite),
		)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.assign", Parameters: map[string]any{
			"target_user_id": "12", "location": "HQ-1",
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "把这台设备分配到 IT-1234，位置 HQ-1。")
		requireRound2Clarification(t, response, err)
		if len(gateway.readCalls) != 0 || len(gateway.prepareCalls) != 0 {
			t.Fatalf("colliding target user advanced: reads=%#v writes=%#v", gateway.readCalls, gateway.prepareCalls)
		}
	})

	t.Run("error/target user ID is not grounded by a longer field name", func(t *testing.T) {
		fixture, gateway := newRound2OrchestratorFixture(t)
		fixture.memory.loaded.SelectedEntities.Asset = &SelectedAsset{ID: "4403", AssetNo: "IT-A-4403", Confirmed: true}
		fixture.discovery.tools = append(fixture.discovery.tools,
			orchestratorTool("asset.assignable.users", model.AIToolOperationRead),
			orchestratorTool("asset.assign", model.AIToolOperationWrite),
		)
		fixture.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.assign", Parameters: map[string]any{
			"target_user_id": "12", "location": "HQ-1",
		}}

		response, err := fixture.service.Ask(context.Background(), orchestratorActor(), "把这台设备分配给 alternate_user_id：12，位置 HQ-1。")
		requireRound2Clarification(t, response, err)
		if len(gateway.readCalls) != 0 || len(gateway.prepareCalls) != 0 {
			t.Fatalf("longer target-user field advanced: reads=%#v writes=%#v", gateway.readCalls, gateway.prepareCalls)
		}
	})
}
