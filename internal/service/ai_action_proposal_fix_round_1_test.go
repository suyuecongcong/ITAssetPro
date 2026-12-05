package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func loadProposalAudit(t *testing.T, db *gorm.DB, proposalID, executionStatus string) model.AIToolAuditLog {
	t.Helper()
	var audit model.AIToolAuditLog
	query := db.Where("proposal_id = ?", proposalID)
	if executionStatus != "" {
		query = query.Where("execution_status = ?", executionStatus)
	}
	if err := query.Order("id DESC").First(&audit).Error; err != nil {
		t.Fatalf("load %s audit for proposal %s: %v", executionStatus, proposalID, err)
	}
	return audit
}

func requireProposalAuditVersion(t *testing.T, audit model.AIToolAuditLog, version int) {
	t.Helper()
	if audit.ToolVersion != version || audit.ToolKey != "asset.return.request" || audit.OperationType != model.AIToolOperationWrite {
		t.Fatalf("audit tool identity=%#v, want asset.return.request version %d write", audit, version)
	}
}

func TestAIActionProposalFixRound1AuditsUseHistoricalToolVersion(t *testing.T) {
	t.Run("normal/succeeded audit records historical version and result", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil {
			t.Fatal(err)
		}
		audit := loadProposalAudit(t, f.db, confirmation.ProposalID, model.AIActionProposalSucceeded)
		requireProposalAuditVersion(t, audit, f.toolVersions["asset.return.request"].Version)
		if audit.PolicyDecision != "allowed" || audit.ConfirmedAt == nil || audit.ResultReference != result.ResultReference || audit.ErrorCode != "" {
			t.Fatalf("succeeded audit fields=%#v result=%#v", audit, result)
		}
	})

	t.Run("normal/cancelled audit records historical version", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		if err := f.service.Cancel(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID); err != nil {
			t.Fatal(err)
		}
		audit := loadProposalAudit(t, f.db, confirmation.ProposalID, model.AIActionProposalCancelled)
		requireProposalAuditVersion(t, audit, f.toolVersions["asset.return.request"].Version)
		if audit.PolicyDecision != "allowed" || audit.ConfirmedAt != nil || audit.ResultReference != "" || audit.ErrorCode != "" {
			t.Fatalf("cancelled audit fields=%#v", audit)
		}
	})

	t.Run("error/rejected audit records historical version and denial", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.otherUserID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		audit := loadProposalAudit(t, f.db, confirmation.ProposalID, "rejected")
		requireProposalAuditVersion(t, audit, f.toolVersions["asset.return.request"].Version)
		if audit.PolicyDecision != "denied" || audit.ErrorCode != AIErrorCodeForbidden || audit.DenialReason == "" || audit.UserID != f.otherUserID {
			t.Fatalf("rejected audit fields=%#v", audit)
		}
	})
}

func TestAIActionProposalFixRound1PreflightDriftIsStableConflict(t *testing.T) {
	t.Run("boundary/deleted proposal resource invalidates with 409", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		if err := f.db.Unscoped().Delete(&model.ITAsset{}, f.asset.ID).Error; err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
			t.Fatalf("deleted-resource proposal status=%q, want invalidated", proposal.Status)
		}
		audit := loadProposalAudit(t, f.db, confirmation.ProposalID, model.AIActionProposalInvalidated)
		requireProposalAuditVersion(t, audit, f.toolVersions["asset.return.request"].Version)
		if audit.PolicyDecision != "denied" || audit.ErrorCode != AIErrorCodeConflict || audit.DenialReason == "" {
			t.Fatalf("deleted-resource audit fields=%#v", audit)
		}
	})

	t.Run("error/invalid linked workflow resource invalidates with 409", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-FIX-LINKED-DRIFT", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		handler := f.actor(t, f.userID, f.sessionID)
		confirmation, err := f.service.Prepare(context.Background(), handler, "workflow.approve", map[string]any{
			"workflow_id": workflow.ID,
		})
		if err != nil {
			t.Fatalf("prepare workflow approval proposal: %v", err)
		}
		if deleteErr := f.db.Unscoped().Delete(&model.ITAsset{}, workflow.BusinessID).Error; deleteErr != nil {
			t.Fatal(deleteErr)
		}
		_, err = f.service.Confirm(context.Background(), handler, confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
			t.Fatalf("linked-resource proposal status=%q, want invalidated", proposal.Status)
		}
		var gotWorkflow model.WorkflowInstance
		if err := f.db.First(&gotWorkflow, "id = ?", workflow.ID).Error; err != nil {
			t.Fatal(err)
		}
		if gotWorkflow.Status != model.WorkflowStatusPending || gotWorkflow.CurrentStep != 2 {
			t.Fatalf("linked-resource drift mutated workflow=%#v", gotWorkflow)
		}
		audit := loadProposalAudit(t, f.db, confirmation.ProposalID, model.AIActionProposalInvalidated)
		if audit.ToolVersion != f.toolVersions["workflow.approve"].Version || audit.ErrorCode != AIErrorCodeConflict {
			t.Fatalf("linked-resource invalidation audit=%#v", audit)
		}
	})
}

func TestAIActionProposalFixRound1LockInterleavingInvalidatesAfterRollback(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	var injectionHits atomic.Int32
	callbackName := "test:proposal_preflight_to_asset_lock_drift"
	if err := f.db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement == nil || tx.Statement.Schema == nil || tx.Statement.Schema.Table != "it_assets" {
			return
		}
		if _, locked := tx.Statement.Clauses["FOR"]; !locked || !injectionHits.CompareAndSwap(0, 1) {
			return
		}
		if err := tx.Session(&gorm.Session{SkipHooks: true}).Model(&model.ITAsset{}).Where("id = ?", f.asset.ID).UpdateColumn("status", model.ITAssetStatusMaintenance).Error; err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

	_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
	if injectionHits.Load() != 1 {
		t.Fatalf("preflight-to-lock injection hit count=%d, want 1", injectionHits.Load())
	}
	requireProposalAIError(t, err, AIErrorCodeConflict, 409)
	if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
		t.Fatalf("interleaved proposal status=%q, want invalidated", proposal.Status)
	}
	var asset model.ITAsset
	if err := f.db.First(&asset, f.asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusInUse || asset.ReturnRequestedByID != nil {
		t.Fatalf("interleaved business state escaped rollback=%#v", asset)
	}
	var workflows int64
	if err := f.db.Model(&model.WorkflowInstance{}).Where("business_type = ? AND business_id = ?", model.BusinessTypeReturn, f.asset.ID).Count(&workflows).Error; err != nil || workflows != 0 {
		t.Fatalf("interleaved workflow count=%d err=%v", workflows, err)
	}
}

func TestAIActionProposalFixRound1RealGrantRevocationOverridesStaleActor(t *testing.T) {
	f := newAIActionProposalFixture(t)
	if err := f.db.Model(&model.AppSetting{}).Where("key = ?", "permission.assign_roles").Update("value", `["asset_admin"]`).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.DepartmentRoleAssignment{DepartmentID: f.departmentID, UserID: f.userID, Role: model.RoleAssetAdmin}).Error; err != nil {
		t.Fatal(err)
	}
	locations, err := json.Marshal([]model.PersonnelStorageLocation{{
		Name: "HQ", Source: model.StorageLocationSourceManual,
		RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {f.userID}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if createErr := f.db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(locations)}).Error; createErr != nil {
		t.Fatal(createErr)
	}
	idle := model.ITAsset{ID: 8450, AssetNo: "AI-PROP-GRANT-8450", SN: "AI-PROP-GRANT-SN-8450", Category: model.CategoryPC, Name: "授权撤销设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle, ResponsibleDepartmentID: &f.departmentID, Location: "HQ-Store"}
	if createErr := f.db.Create(&idle).Error; createErr != nil {
		t.Fatal(createErr)
	}
	staleActor := f.actor(t, f.userID, f.sessionID)
	if !actorHasRole(staleActor.EffectiveRoles, model.RoleAssetAdmin) || !containsActionID(staleActor.DepartmentScopes, f.departmentID) || len(staleActor.LocationScopes) == 0 {
		t.Fatalf("stale actor did not receive real grants: %#v", staleActor)
	}
	confirmation, err := f.service.Prepare(context.Background(), staleActor, "asset.assign", map[string]any{
		"asset_id": strconv.FormatInt(idle.ID, 10), "target_user_id": strconv.FormatInt(f.targetUserID, 10), "location": "HQ-Desk",
	})
	if err != nil {
		t.Fatalf("prepare granted assignment: %v", err)
	}
	if deleteErr := f.db.Where("user_id = ?", f.userID).Delete(&model.DepartmentRoleAssignment{}).Error; deleteErr != nil {
		t.Fatal(deleteErr)
	}
	if deleteErr := f.db.Where("user_id = ?", f.userID).Delete(&model.UserDepartmentAssignment{}).Error; deleteErr != nil {
		t.Fatal(deleteErr)
	}
	if updateErr := f.db.Model(&model.User{}).Where("id = ?", f.userID).Update("department_id", nil).Error; updateErr != nil {
		t.Fatal(updateErr)
	}
	if updateErr := f.db.Model(&model.AppSetting{}).Where("key = ?", model.PersonnelStorageLocationSettingKey).Update("value", `[]`).Error; updateErr != nil {
		t.Fatal(updateErr)
	}
	if authorizeWriteToolErr := authorizeWriteTool(f.db, staleActor, f.toolVersions["asset.assign"]); authorizeWriteToolErr != nil {
		t.Fatalf("stale actor unexpectedly lost its in-memory grant: %v", authorizeWriteToolErr)
	}

	_, err = f.service.Confirm(context.Background(), staleActor, confirmation.ProposalID)
	var aiErr *AIError
	if !errors.As(err, &aiErr) || (aiErr.HTTPStatus != 403 && aiErr.HTTPStatus != 409) {
		t.Fatalf("revoked grant error=%#v, want stable 403/409", err)
	}
	if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
		t.Fatalf("revoked-grant proposal status=%q, want invalidated", proposal.Status)
	}
	var got model.ITAsset
	if err := f.db.First(&got, idle.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusIdle || got.PendingUserID != nil || got.PendingLocation != "" {
		t.Fatalf("revoked grant mutated asset=%#v", got)
	}
}

func TestAIActionProposalFixRound1FailureAuditUsesFreshActorAndHistoricalVersion(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	callbackName := "test:proposal_failure_audit_actor"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Schema != nil && tx.Statement.Schema.Table == "operation_logs" {
			tx.AddError(errors.New("private forced dependency failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Create().Remove(callbackName) })

	staleActor := f.actor(t, f.userID, f.sessionID)
	staleActor.EffectiveRoles = []string{model.RoleAdmin}
	staleActor.DepartmentScopes = []int64{999999}
	staleActor.LocationScopes = []model.LocationAccessScope{{Name: "forged-location", Role: model.RoleAdmin}}
	_, err := f.service.Confirm(context.Background(), staleActor, confirmation.ProposalID)
	requireProposalAIError(t, err, AIErrorCodeDependencyBadGateway, 502)
	audit := loadProposalAudit(t, f.db, confirmation.ProposalID, model.AIActionProposalFailed)
	requireProposalAuditVersion(t, audit, f.toolVersions["asset.return.request"].Version)
	var roles []string
	var departments []int64
	var locations []model.LocationAccessScope
	if err := json.Unmarshal([]byte(audit.EffectiveRoles), &roles); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(audit.DepartmentScopes), &departments); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(audit.LocationScopes), &locations); err != nil && audit.LocationScopes != "null" {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roles, []string{model.RoleEmployee}) || !reflect.DeepEqual(departments, []int64{f.departmentID}) || len(locations) != 0 {
		t.Fatalf("failure audit used stale actor roles=%v departments=%v locations=%v audit=%#v", roles, departments, locations, audit)
	}
	if audit.PolicyDecision != "allowed" || audit.ConfirmedAt == nil || audit.ErrorCode != AIErrorCodeDependencyBadGateway || audit.DenialReason != "所需服务暂时不可用，请稍后再试。" {
		t.Fatalf("failure audit fields=%#v", audit)
	}
}
