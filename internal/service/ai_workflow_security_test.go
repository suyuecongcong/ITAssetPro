package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func TestAIWorkflowFormDataSecurityBoundary(t *testing.T) {
	t.Run("normal/approve contract accepts only workflow id and optional comment", func(t *testing.T) {
		version := reviewedWorkflowSecurityVersion("workflow.approve", false)
		if err := ValidateCompiledAIToolContract(version); err != nil {
			t.Fatalf("safe approve contract rejected: %v", err)
		}
	})

	t.Run("normal/reject without form data remains confirmable", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-WF-SAFE-REJECT", model.AssetTypeIT, model.BusinessTypeRepair, f.userID)
		confirmation, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.reject", map[string]any{
			"workflow_id": workflow.ID,
			"comment":     "申请信息不完整",
		})
		if err != nil {
			t.Fatalf("prepare safe reject: %v", err)
		}
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil || result.Status != model.AIActionProposalSucceeded {
			t.Fatalf("confirm safe reject result=%#v err=%v", result, err)
		}
		var step model.WorkflowStep
		if err := f.db.Where("instance_id = ?", workflow.ID).Order("id DESC").First(&step).Error; err != nil {
			t.Fatal(err)
		}
		if step.Action != model.StepActionReject || step.Comment != "申请信息不完整" || len(step.FormData) != 0 {
			t.Fatalf("safe reject step=%#v", step)
		}
	})

	t.Run("boundary/default seeded approve contract omits form data", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		if err := f.db.Exec("DELETE FROM ai_tool_versions").Error; err != nil {
			t.Fatal(err)
		}
		if err := f.db.Exec("DELETE FROM tool_definitions").Error; err != nil {
			t.Fatal(err)
		}
		if err := model.EnsureGovernedAIToolDefaults(f.db); err != nil {
			t.Fatalf("seed governed tools: %v", err)
		}
		var logical model.ToolDefinition
		if err := f.db.Where("name = ?", "workflow.approve").First(&logical).Error; err != nil {
			t.Fatal(err)
		}
		var version model.AIToolVersion
		if err := f.db.Where("tool_definition_id = ?", logical.ID).First(&version).Error; err != nil {
			t.Fatal(err)
		}
		if strings.Contains(version.InputSchema, "form_data") || strings.Contains(version.ParameterPolicy, "form_data") {
			t.Fatalf("seeded approve contract exposes form_data: schema=%s policy=%s", version.InputSchema, version.ParameterPolicy)
		}
	})

	t.Run("boundary/safe policy rejects empty form data object", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-WF-EMPTY-FORM", model.AssetTypeIT, model.BusinessTypeRepair, f.userID)
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{
			"workflow_id": workflow.ID,
			"form_data":   map[string]any{},
		})
		requireProposalAIError(t, err, AIErrorCodeInvalidArgument, 422)
	})

	t.Run("boundary/safe policy rejects nested target user injection", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-WF-NESTED-USER", model.AssetTypeIT, model.BusinessTypeRepair, f.userID)
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{
			"workflow_id": workflow.ID,
			"form_data": map[string]any{
				"assignment": map[string]any{"target_user_id": strconv.FormatInt(f.otherUserID, 10)},
			},
		})
		requireProposalAIError(t, err, AIErrorCodeInvalidArgument, 422)
	})

	t.Run("boundary/safe proposal stores no form data field", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-WF-NO-FORM-STORED", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{"workflow_id": workflow.ID})
		if err != nil {
			t.Fatalf("prepare safe approval: %v", err)
		}
		proposal := loadProposal(t, f.db, confirmation.ProposalID)
		var stored map[string]any
		if err := json.Unmarshal([]byte(proposal.NormalizedParams), &stored); err != nil {
			t.Fatal(err)
		}
		if _, exposed := stored["form_data"]; exposed {
			t.Fatalf("safe normalized params retained form_data: %s", proposal.NormalizedParams)
		}
	})

	t.Run("boundary/stale approved form data contract is not discovered", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		activateUnsafeWorkflowVersion(t, f, "workflow.approve")
		tools, err := newDatabaseOrchestratorDiscovery(f.db, &AIPolicyEngine{}).Discover(
			context.Background(), f.actor(t, f.userID, f.sessionID), "workflow", 50,
		)
		if err != nil {
			t.Fatalf("discover tools: %v", err)
		}
		for _, tool := range tools {
			if tool.ToolKey == "workflow.approve" {
				t.Fatalf("stale form_data contract remained discoverable: %#v", tool)
			}
		}
	})

	t.Run("error/compiled approve contract rejects form data schema", func(t *testing.T) {
		version := reviewedWorkflowSecurityVersion("workflow.approve", true)
		if err := ValidateCompiledAIToolContract(version); err == nil {
			t.Fatal("compiled approve contract accepted form_data")
		}
	})

	t.Run("error/stale approved form data contract cannot prepare", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-WF-STALE-CONTRACT", model.AssetTypeIT, model.BusinessTypeRepair, f.userID)
		activateUnsafeWorkflowVersion(t, f, "workflow.approve")
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{
			"workflow_id": workflow.ID,
			"form_data":   map[string]any{"target_user_id": strconv.FormatInt(f.otherUserID, 10)},
		})
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		var count int64
		if err := f.db.Model(&model.AIActionProposal{}).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("stale contract created %d proposals: %v", count, err)
		}
	})

	t.Run("error/top level mutation field is rejected", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-WF-TOP-LEVEL", model.AssetTypeIT, model.BusinessTypeRepair, f.userID)
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{
			"workflow_id":    workflow.ID,
			"target_user_id": strconv.FormatInt(f.otherUserID, 10),
		})
		requireProposalAIError(t, err, AIErrorCodeInvalidArgument, 422)
	})

	t.Run("error/legacy stored form data proposal is invalidated at confirmation", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-WF-LEGACY-FORM", model.AssetTypeIT, model.BusinessTypeRepair, f.userID)
		encoded := fmt.Sprintf(`{"workflow_id":%q,"comment":"","form_data":{"target_user_id":%q,"department_id":"999","location":"Outside"}}`, workflow.ID, strconv.FormatInt(f.otherUserID, 10))
		proposal := model.AIActionProposal{
			ID: "legacy-form-data-proposal", SessionID: strconv.FormatInt(f.sessionID, 10), UserID: f.userID,
			ToolVersionID: f.toolVersions["workflow.approve"].ID, Action: "workflow.approve",
			ResourceType: "workflow", ResourceID: workflow.ID, NormalizedParams: encoded,
			Summary: `{"workflow_id":"AI-WF-LEGACY-FORM"}`, ResourceVersion: workflowResourceVersion(workflow),
		}
		proposal.ParamsHash = proposalHash(proposal)
		created, err := model.CreateAIActionProposal(f.db, proposal)
		if err != nil {
			t.Fatalf("create legacy proposal: %v", err)
		}
		_, err = f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), created.ID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if got := loadProposal(t, f.db, created.ID); got.Status != model.AIActionProposalInvalidated {
			t.Fatalf("legacy proposal status=%q, want invalidated", got.Status)
		}
		var steps int64
		if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error; err != nil || steps != 0 {
			t.Fatalf("legacy injection wrote %d steps: %v", steps, err)
		}
	})
}

func TestAIWorkflowITScopeSecurityBoundary(t *testing.T) {
	t.Run("normal/list returns only explicitly allowed IT workflows even for admin", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		admin := createAIQueryUser(t, db, 9201, "ai-scope-admin", nil)
		workflows := []model.WorkflowInstance{
			securityWorkflow("AI-SCOPE-LIST-IT", model.AssetTypeIT, model.BusinessTypeRepair, admin.ID),
			securityWorkflow("AI-SCOPE-LIST-ADMIN", model.AssetTypeAdmin, model.BusinessTypeAdminRepair, admin.ID),
			securityWorkflow("AI-SCOPE-LIST-GENERAL", model.AssetTypeIT, model.BusinessTypeGeneralApply, admin.ID),
		}
		if err := db.Create(&workflows).Error; err != nil {
			t.Fatal(err)
		}
		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(context.Background(), aiQueryActor(admin.ID, model.RoleAdmin), 10)
		if err != nil || len(pending) != 1 || pending[0].ID != "AI-SCOPE-LIST-IT" {
			t.Fatalf("admin scoped list=%#v err=%v", pending, err)
		}
	})

	allowedTypes := []string{
		model.BusinessTypePurchaseEntry,
		model.BusinessTypeAssetReceive,
		model.BusinessTypeITAssign,
		model.BusinessTypeFinanceCard,
		model.BusinessTypeReturn,
		model.BusinessTypeRepair,
		model.BusinessTypeScrap,
		model.BusinessTypeInventory,
		model.BusinessTypeTransfer,
		model.BusinessTypeWarrantyExpiring,
	}
	for index, businessType := range allowedTypes {
		businessType := businessType
		t.Run("normal/detail allows explicit IT type "+businessType, func(t *testing.T) {
			db := openAIQueryTestDB(t)
			admin := createAIQueryUser(t, db, int64(9300+index), "ai-type-admin-"+strconv.Itoa(index), nil)
			workflow := securityWorkflow("AI-TYPE-"+strconv.Itoa(index), model.AssetTypeIT, businessType, admin.ID)
			if err := db.Create(&workflow).Error; err != nil {
				t.Fatal(err)
			}
			detail, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(context.Background(), aiQueryActor(admin.ID, model.RoleAdmin), workflow.ID)
			if err != nil || detail.ID != workflow.ID || detail.BusinessType != businessType {
				t.Fatalf("allowed detail=%#v err=%v", detail, err)
			}
		})
	}

	t.Run("boundary/detail rejects non IT asset with allowed business type for admin", func(t *testing.T) {
		requireRejectedAIScopeDetail(t, model.AssetTypeAdmin, model.BusinessTypeRepair)
	})

	t.Run("boundary/detail rejects general workflow mislabeled as IT for admin", func(t *testing.T) {
		requireRejectedAIScopeDetail(t, model.AssetTypeIT, model.BusinessTypeGeneralApply)
	})

	t.Run("boundary/pending status change stays excluded", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		admin := createAIQueryUser(t, db, 9401, "ai-state-admin", nil)
		workflow := securityWorkflow("AI-SCOPE-COMPLETED", model.AssetTypeIT, model.BusinessTypeRepair, admin.ID)
		workflow.Status = model.WorkflowStatusCompleted
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(context.Background(), aiQueryActor(admin.ID, model.RoleAdmin), 10)
		if err != nil || len(pending) != 0 {
			t.Fatalf("completed workflow leaked into pending list=%#v err=%v", pending, err)
		}
	})

	t.Run("error/detail rejects unknown workflow type for admin", func(t *testing.T) {
		requireRejectedAIScopeDetail(t, model.AssetTypeIT, "third_party_payment")
	})

	t.Run("error/prepare rejects non IT workflow even for admin", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		if err := f.db.Model(&model.User{}).Where("id = ?", f.userID).Update("role", model.RoleAdmin).Error; err != nil {
			t.Fatal(err)
		}
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-SCOPE-PREPARE-ADMIN", model.AssetTypeAdmin, model.BusinessTypeAdminRepair, f.userID)
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{"workflow_id": workflow.ID})
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		var proposals int64
		if err := f.db.Model(&model.AIActionProposal{}).Count(&proposals).Error; err != nil || proposals != 0 {
			t.Fatalf("non-IT prepare created %d proposals: %v", proposals, err)
		}
	})

	t.Run("error/prepare rejects unlisted business type even for admin", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		if err := f.db.Model(&model.User{}).Where("id = ?", f.userID).Update("role", model.RoleAdmin).Error; err != nil {
			t.Fatal(err)
		}
		workflow := createProposalSecurityWorkflow(t, f.db, "AI-SCOPE-PREPARE-UNKNOWN", model.AssetTypeIT, "third_party_payment", f.userID)
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.reject", map[string]any{"workflow_id": workflow.ID, "comment": "超出支持范围"})
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
	})

	t.Run("error/asset type drift invalidates at locked confirmation", func(t *testing.T) {
		requireAIWorkflowScopeDriftInvalidation(t, "asset_type", model.AssetTypeAdmin)
	})

	t.Run("error/business type drift invalidates at locked confirmation", func(t *testing.T) {
		requireAIWorkflowScopeDriftInvalidation(t, "business_type", model.BusinessTypeGeneralApply)
	})
}

func reviewedWorkflowSecurityVersion(key string, withFormData bool) model.AIToolVersion {
	required := []string{"workflow_id"}
	properties := map[string]any{
		"workflow_id": map[string]string{"type": "string"},
		"comment":     map[string]string{"type": "string"},
	}
	allowed := []string{"workflow_id", "comment"}
	if key == "workflow.reject" {
		required = append(required, "comment")
	}
	if withFormData {
		properties["form_data"] = map[string]string{"type": "object"}
		allowed = append(allowed, "form_data")
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false})
	policy, _ := json.Marshal(map[string]any{"allowed": allowed, "required": required})
	return model.AIToolVersion{
		ImplementationKey: key, OperationType: model.AIToolOperationWrite,
		RequiredPermissions: `["workflow.handle"]`, InputSchema: string(schema), ParameterPolicy: string(policy),
		OutputPolicy:         `{"allow":["workflow_id","display_no","status","current_step","step_id","operation_log_id"],"max_items":100}`,
		ConfirmationRequired: true, ReviewStatus: model.AIToolReviewApproved,
	}
}

func createProposalSecurityWorkflow(t *testing.T, db *gorm.DB, id, assetType, businessType string, initiatorID int64) model.WorkflowInstance {
	t.Helper()
	workflow := securityWorkflow(id, assetType, businessType, initiatorID)
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create proposal security workflow: %v", err)
	}
	return workflow
}

func securityWorkflow(id, assetType, businessType string, initiatorID int64) model.WorkflowInstance {
	return model.WorkflowInstance{
		ID: id, AssetType: assetType, BusinessType: businessType,
		CurrentStep: 1, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: initiatorID, FormData: model.FormData{},
	}
}

func activateUnsafeWorkflowVersion(t *testing.T, f *aiActionProposalFixture, key string) {
	t.Helper()
	unsafe := reviewedWorkflowSecurityVersion(key, true)
	unsafe.ToolDefinitionID = f.toolVersions[key].ToolDefinitionID
	unsafe.Version = 2
	unsafe.RiskLevel = model.AIToolRiskHigh
	unsafe.CreatedBy = f.userID
	if err := f.db.Create(&unsafe).Error; err != nil {
		t.Fatalf("create unsafe legacy version: %v", err)
	}
	if err := f.db.Model(&model.ToolDefinition{}).Where("id = ?", unsafe.ToolDefinitionID).Update("active_version_id", unsafe.ID).Error; err != nil {
		t.Fatalf("activate unsafe legacy version: %v", err)
	}
}

func requireRejectedAIScopeDetail(t *testing.T, assetType, businessType string) {
	t.Helper()
	db := openAIQueryTestDB(t)
	admin := createAIQueryUser(t, db, 9501, "ai-rejected-admin", nil)
	workflow := securityWorkflow("AI-SCOPE-REJECTED", assetType, businessType, admin.ID)
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(context.Background(), aiQueryActor(admin.ID, model.RoleAdmin), workflow.ID)
	requireAIQueryError(t, err, AIErrorCodeForbidden)
}

func requireAIWorkflowScopeDriftInvalidation(t *testing.T, column string, value any) {
	t.Helper()
	f := newAIActionProposalFixture(t)
	setProposalUserRole(t, f, f.userID, model.RoleAdmin)
	workflow := createAIWorkflowApprovalFixture(t, f, "AI-SCOPE-DRIFT", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
	confirmation, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "workflow.approve", map[string]any{"workflow_id": workflow.ID})
	if err != nil {
		t.Fatalf("prepare scoped workflow: %v", err)
	}
	if updateColumnErr := f.db.Model(&model.WorkflowInstance{}).Where("id = ?", workflow.ID).UpdateColumn(column, value).Error; updateColumnErr != nil {
		t.Fatalf("drift workflow %s: %v", column, updateColumnErr)
	}
	_, err = f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
	requireProposalAIError(t, err, AIErrorCodeConflict, 409)
	if got := loadProposal(t, f.db, confirmation.ProposalID); got.Status != model.AIActionProposalInvalidated {
		t.Fatalf("scope drift proposal status=%q, want invalidated", got.Status)
	}
	var steps int64
	if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error; err != nil || steps != 0 {
		t.Fatalf("scope drift wrote %d steps: %v", steps, err)
	}
}
