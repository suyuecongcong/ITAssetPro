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

type aiActionProposalFixture struct {
	db           *gorm.DB
	service      *AIActionProposalService
	assetService *AssetActionService
	userID       int64
	otherUserID  int64
	targetUserID int64
	departmentID int64
	sessionID    int64
	asset        model.ITAsset
	toolVersions map[string]model.AIToolVersion
}

func newAIActionProposalFixture(t *testing.T) *aiActionProposalFixture {
	t.Helper()
	previousDB := model.DB
	dsn := filepath.Join(t.TempDir(), "ai-action-proposals.db") + "?_busy_timeout=5000&_journal_mode=WAL"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatalf("open proposal SQLite database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AppSetting{},
		&model.Department{},
		&model.User{},
		&model.UserDepartmentAssignment{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ToolDefinition{},
		&model.AIToolVersion{},
		&model.AIToolAuditLog{},
		&model.AIActionProposal{},
		&model.ChatSessionMemory{},
		&model.ITAsset{},
		&model.ITAssetFlow{},
		&model.WorkflowTemplate{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowDelegation{},
		&model.OperationLog{},
		&model.InventoryPlan{},
		&model.InventoryTask{},
		&model.GeneralItem{},
		&model.GeneralStockBatch{},
		&model.GeneralAssetUnit{},
		&model.GeneralAssetAllocation{},
	); err != nil {
		t.Fatalf("migrate proposal fixtures: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
	model.InvalidateDepartmentPathCache()
	t.Cleanup(func() {
		WaitNotifyIdle()
		model.InvalidateWorkflowTemplateCache("", "")
		model.InvalidateDepartmentPathCache()
		model.DB = previousDB
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	f := &aiActionProposalFixture{
		db: db, userID: 8101, otherUserID: 8102, targetUserID: 8103,
		departmentID: 8201, sessionID: 8301, toolVersions: make(map[string]model.AIToolVersion),
	}
	department := model.Department{ID: f.departmentID, Name: "提案测试部门", Code: "AI-PROP-DEPT"}
	if err := db.Create(&department).Error; err != nil {
		t.Fatalf("create proposal department: %v", err)
	}
	users := []model.User{
		{ID: f.userID, Username: "proposal-owner", RealName: "提案用户", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.departmentID},
		{ID: f.otherUserID, Username: "proposal-other", RealName: "其他用户", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.departmentID},
		{ID: f.targetUserID, Username: "proposal-target", RealName: "目标用户", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.departmentID},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create proposal users: %v", err)
	}
	for _, userID := range []int64{f.userID, f.otherUserID, f.targetUserID} {
		if err := db.Create(&model.UserDepartmentAssignment{UserID: userID, DepartmentID: f.departmentID}).Error; err != nil {
			t.Fatalf("create proposal user department: %v", err)
		}
	}
	if err := db.Create(&[]model.WorkflowTemplate{
		{
			AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn, Name: "提案归还流程", Enabled: true,
			Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleEmployee, Name: "员工发起"}, {StepNo: 2, Role: model.RoleITEngineer, Name: "IT确认"}},
		},
		{
			AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive, Name: "提案领用流程", Enabled: true,
			Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleAssetAdmin, Name: "管理员分配"}, {StepNo: 2, Role: model.RoleEmployee, Name: "员工确认"}},
		},
	}).Error; err != nil {
		t.Fatalf("create proposal workflow templates: %v", err)
	}
	model.InvalidateWorkflowTemplateCache("", "")
	if err := db.Create(&[]model.AppSetting{
		{Key: AIToolWriteEnabledSettingKey, Value: "true"},
		{Key: "permission.assign_roles", Value: `["employee"]`},
	}).Error; err != nil {
		t.Fatalf("create proposal settings: %v", err)
	}

	toolPolicies := map[string]struct {
		permission string
		schema     string
		policy     string
		output     string
	}{
		"asset.return.request": {
			"asset.return.self",
			`{"type":"object","properties":{"asset_id":{"type":"string"},"department_id":{"type":"string"},"remark":{"type":"string"}},"required":["asset_id"],"additionalProperties":false}`,
			`{"allowed":["asset_id","department_id","remark"],"required":["asset_id"]}`,
			`{"allow":["asset_id","asset_no","workflow_id","new_status","forced_recall","operation_log_id"],"max_items":100}`,
		},
		"asset.assign": {
			"asset.assign",
			`{"type":"object","properties":{"asset_id":{"type":"string"},"target_user_id":{"type":"string"},"department_id":{"type":"string"},"location":{"type":"string"},"ownership":{"type":"string"},"remark":{"type":"string"}},"required":["asset_id","target_user_id","location"],"additionalProperties":false}`,
			`{"allowed":["asset_id","target_user_id","department_id","location","ownership","remark"],"required":["asset_id","target_user_id","location"]}`,
			`{"allow":["asset_id","asset_no","workflow_id","new_status","forced_recall","operation_log_id"],"max_items":100}`,
		},
		"workflow.approve": {
			"workflow.handle",
			`{"type":"object","properties":{"workflow_id":{"type":"string"},"comment":{"type":"string"}},"required":["workflow_id"],"additionalProperties":false}`,
			`{"allowed":["workflow_id","comment"],"required":["workflow_id"]}`,
			`{"allow":["workflow_id","display_no","status","current_step","step_id","operation_log_id"],"max_items":100}`,
		},
		"workflow.reject": {
			"workflow.handle",
			`{"type":"object","properties":{"workflow_id":{"type":"string"},"comment":{"type":"string"}},"required":["workflow_id","comment"],"additionalProperties":false}`,
			`{"allowed":["workflow_id","comment"],"required":["workflow_id","comment"]}`,
			`{"allow":["workflow_id","display_no","status","current_step","step_id","operation_log_id"],"max_items":100}`,
		},
	}
	for key, config := range toolPolicies {
		logical := model.ToolDefinition{Name: key, Title: key, Enabled: true, AIEnabled: true}
		if err := db.Create(&logical).Error; err != nil {
			t.Fatalf("create logical tool %s: %v", key, err)
		}
		version := model.AIToolVersion{
			ToolDefinitionID: logical.ID, Version: 1, ImplementationKey: key,
			OperationType: model.AIToolOperationWrite, RiskLevel: model.AIToolRiskHigh,
			RequiredPermissions: fmt.Sprintf(`[%q]`, config.permission), InputSchema: config.schema,
			ParameterPolicy: config.policy, OutputPolicy: config.output, ConfirmationRequired: true,
			ReviewStatus: model.AIToolReviewApproved, CreatedBy: f.userID,
		}
		if err := db.Create(&version).Error; err != nil {
			t.Fatalf("create tool version %s: %v", key, err)
		}
		if err := db.Model(&model.ToolDefinition{}).Where("id = ?", logical.ID).Update("active_version_id", version.ID).Error; err != nil {
			t.Fatalf("activate tool %s: %v", key, err)
		}
		f.toolVersions[key] = version
	}

	f.asset = model.ITAsset{
		ID: 8401, AssetNo: "AI-PROP-8401", SN: "AI-PROP-SN-8401", Category: model.CategoryPC,
		Name: "提案测试电脑", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusInUse,
		ResponsibleUserID: &f.userID, ResponsibleDepartmentID: &f.departmentID, Location: "HQ-Desk",
	}
	if err := db.Create(&f.asset).Error; err != nil {
		t.Fatalf("create proposal asset: %v", err)
	}
	assetService := NewAssetActionService(db)
	f.assetService = assetService
	f.service = NewAIActionProposalService(db, assetService, NewWorkflowActionService(db), &AIPolicyEngine{})
	return f
}

func (f *aiActionProposalFixture) actor(t *testing.T, userID, sessionID int64) ActorContext {
	t.Helper()
	actor, err := NewDatabaseActorResolver(f.db).Resolve(context.Background(), userID, sessionID, "proposal-request", "192.0.2.88", "proposal-test")
	if err != nil {
		t.Fatalf("resolve proposal actor: %v", err)
	}
	return actor
}

func (f *aiActionProposalFixture) prepareReturn(t *testing.T) ActionConfirmation {
	t.Helper()
	confirmation, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "asset.return.request", map[string]any{
		"asset_id": strconv.FormatInt(f.asset.ID, 10), "remark": "  主动归还  ",
	})
	if err != nil {
		t.Fatalf("prepare return proposal: %v", err)
	}
	return confirmation
}

func requireProposalAIError(t *testing.T, err error, code string, status int) *AIError {
	t.Helper()
	var aiErr *AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("error %T = %v, want *AIError", err, err)
	}
	if aiErr.Code != code || aiErr.HTTPStatus != status {
		t.Fatalf("AI error = %#v, want code %q status %d", aiErr, code, status)
	}
	return aiErr
}

func loadProposal(t *testing.T, db *gorm.DB, id string) model.AIActionProposal {
	t.Helper()
	var proposal model.AIActionProposal
	if err := db.Where("id = ?", id).First(&proposal).Error; err != nil {
		t.Fatalf("load proposal %s: %v", id, err)
	}
	return proposal
}

func TestAIActionProposalPrepareReturnCreatesPendingWithoutMutation(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	if confirmation.Type != "action_confirmation" || confirmation.Action != "asset.return.request" || confirmation.ProposalID == "" || confirmation.Title == "" {
		t.Fatalf("confirmation = %#v", confirmation)
	}
	if confirmation.Summary["asset_no"] != f.asset.AssetNo || confirmation.ExpiresAt.IsZero() {
		t.Fatalf("confirmation summary/expiry = %#v / %v", confirmation.Summary, confirmation.ExpiresAt)
	}
	proposal := loadProposal(t, f.db, confirmation.ProposalID)
	if proposal.Status != model.AIActionProposalPendingConfirmation || proposal.Action != "asset.return.request" || proposal.UserID != f.userID || proposal.SessionID != strconv.FormatInt(f.sessionID, 10) {
		t.Fatalf("persisted proposal = %#v", proposal)
	}
	if !proposal.ExpiresAt.Equal(proposal.CreatedAt.Add(5*time.Minute)) || !proposal.ExpiresAt.Equal(confirmation.ExpiresAt) {
		t.Fatalf("proposal lifetime created=%v expires=%v confirmation=%v", proposal.CreatedAt, proposal.ExpiresAt, confirmation.ExpiresAt)
	}
	var asset model.ITAsset
	if err := f.db.First(&asset, f.asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusInUse || asset.ReturnRequestedByID != nil {
		t.Fatalf("preview mutated asset = %#v", asset)
	}
	var workflows int64
	if err := f.db.Model(&model.WorkflowInstance{}).Where("business_id = ?", f.asset.ID).Count(&workflows).Error; err != nil || workflows != 0 {
		t.Fatalf("prepare workflow count=%d err=%v, want 0", workflows, err)
	}
	var audit model.AIToolAuditLog
	if err := f.db.Where("proposal_id = ?", proposal.ID).First(&audit).Error; err != nil {
		t.Fatalf("load confirmation audit: %v", err)
	}
	if audit.ConfirmationShownAt == nil || audit.ExecutionStatus != model.AIActionProposalPendingConfirmation || strings.Contains(audit.SanitizedParams, "主动归还") {
		t.Fatalf("confirmation audit = %#v", audit)
	}
}

func TestAIActionProposalConfirmExecutesOnceAndReturnsStoredResult(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	callbackAfterCommit := false
	f.assetService.EnqueueNotification = func(func()) {
		proposal := loadProposal(t, f.db, confirmation.ProposalID)
		var asset model.ITAsset
		if err := f.db.First(&asset, f.asset.ID).Error; err != nil {
			t.Fatal(err)
		}
		callbackAfterCommit = proposal.Status == model.AIActionProposalSucceeded && asset.Status == model.ITAssetStatusPendingReturn
	}

	result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
	if err != nil {
		t.Fatalf("confirm return proposal: %v", err)
	}
	if result.Type != "action_result" || result.ProposalID != confirmation.ProposalID || result.Action != "asset.return.request" || result.ResultReference != f.asset.AssetNo || result.Status != model.AIActionProposalSucceeded {
		t.Fatalf("action result = %#v", result)
	}
	if !callbackAfterCommit {
		t.Fatal("notification callback ran before proposal and business transaction committed")
	}
	first := loadProposal(t, f.db, confirmation.ProposalID)
	if first.Status != model.AIActionProposalSucceeded || first.ConfirmedAt == nil || first.ExecutedAt == nil || first.ResultSnapshot == "" || first.ResultReference != result.ResultReference || first.ErrorCode != "" || first.UpdatedAt.Before(first.CreatedAt) {
		t.Fatalf("succeeded finalize fields = %#v", first)
	}
	var stored ActionResult
	if unmarshalErr := json.Unmarshal([]byte(first.ResultSnapshot), &stored); unmarshalErr != nil || !reflect.DeepEqual(stored, result) {
		t.Fatalf("stored result=%#v err=%v, want %#v", stored, unmarshalErr, result)
	}

	retried, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
	if err != nil {
		t.Fatalf("repeat confirmation: %v", err)
	}
	if !reflect.DeepEqual(retried, result) {
		t.Fatalf("repeat result=%#v, want stored first result %#v", retried, result)
	}
	var flows, workflows, steps int64
	_ = f.db.Model(&model.ITAssetFlow{}).Where("asset_id = ?", f.asset.ID).Count(&flows).Error
	_ = f.db.Model(&model.WorkflowInstance{}).Where("business_id = ?", f.asset.ID).Count(&workflows).Error
	workflowID, _ := result.Result["workflow_id"].(string)
	_ = f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflowID).Count(&steps).Error
	if flows != 1 || workflows != 1 || steps != 1 {
		t.Fatalf("repeat confirmation duplicated writes: flows=%d workflows=%d steps=%d", flows, workflows, steps)
	}
}

func TestAIActionProposalCancelDoesNotMutateBusinessState(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	if err := f.service.Cancel(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID); err != nil {
		t.Fatalf("cancel proposal: %v", err)
	}
	proposal := loadProposal(t, f.db, confirmation.ProposalID)
	if proposal.Status != model.AIActionProposalCancelled || proposal.ConfirmedAt != nil || proposal.ExecutedAt != nil || proposal.ResultSnapshot != "" || proposal.ResultReference != "" || proposal.ErrorCode != "" {
		t.Fatalf("cancelled proposal fields = %#v", proposal)
	}
	var asset model.ITAsset
	if err := f.db.First(&asset, f.asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusInUse || asset.ReturnRequestedByID != nil {
		t.Fatalf("cancel mutated asset = %#v", asset)
	}
}

func TestAIActionProposalBoundaries(t *testing.T) {
	t.Run("boundary/default expiry is exactly five minutes", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		proposal := loadProposal(t, f.db, confirmation.ProposalID)
		if proposal.ExpiresAt.Sub(proposal.CreatedAt) != 5*time.Minute || proposal.ExpiresAt.Nanosecond() != 0 {
			t.Fatalf("proposal lifetime=%v nanoseconds=%d", proposal.ExpiresAt.Sub(proposal.CreatedAt), proposal.ExpiresAt.Nanosecond())
		}
	})

	t.Run("boundary/confirmation has no model client dependency", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil || result.Status != model.AIActionProposalSucceeded {
			t.Fatalf("model-independent confirmation result=%#v err=%v", result, err)
		}
	})

	t.Run("boundary/write switch is enforced during prepare", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		if err := f.db.Model(&model.AppSetting{}).Where("key = ?", AIToolWriteEnabledSettingKey).Update("value", "false").Error; err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Prepare(context.Background(), f.actor(t, f.userID, f.sessionID), "asset.return.request", map[string]any{"asset_id": strconv.FormatInt(f.asset.ID, 10)})
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		var count int64
		if err := f.db.Model(&model.AIActionProposal{}).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("disabled prepare proposal count=%d err=%v", count, err)
		}
	})

	t.Run("boundary/write switch is rechecked during confirm", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		if err := f.db.Model(&model.AppSetting{}).Where("key = ?", AIToolWriteEnabledSettingKey).Update("value", "false").Error; err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
			t.Fatalf("disabled confirmation status=%q, want invalidated", proposal.Status)
		}
	})

	t.Run("boundary/normalized params and summary remain byte immutable", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		before := loadProposal(t, f.db, confirmation.ProposalID)
		err := f.db.Model(&model.AIActionProposal{}).Where("id = ?", before.ID).Updates(map[string]any{
			"normalized_params": `{"asset_id":"999"}`, "summary": `{"asset_no":"forged"}`,
		}).Error
		if err == nil {
			t.Fatal("immutable proposal parameters and summary were updated")
		}
		after := loadProposal(t, f.db, confirmation.ProposalID)
		if after.NormalizedParams != before.NormalizedParams || after.Summary != before.Summary || after.ParamsHash != before.ParamsHash {
			t.Fatalf("immutable bytes changed: before=%#v after=%#v", before, after)
		}
	})
}

func TestAIActionProposalRejectsWrongActorOrSession(t *testing.T) {
	t.Run("error/another user cannot confirm or cancel", func(t *testing.T) {
		for _, operation := range []string{"confirm", "cancel"} {
			t.Run(operation, func(t *testing.T) {
				f := newAIActionProposalFixture(t)
				confirmation := f.prepareReturn(t)
				actor := f.actor(t, f.otherUserID, f.sessionID)
				var err error
				if operation == "confirm" {
					_, err = f.service.Confirm(context.Background(), actor, confirmation.ProposalID)
				} else {
					err = f.service.Cancel(context.Background(), actor, confirmation.ProposalID)
				}
				requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
				if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalPendingConfirmation {
					t.Fatalf("wrong user changed proposal to %q", proposal.Status)
				}
			})
		}
	})

	t.Run("error/same user in another chat cannot confirm", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID+1), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalPendingConfirmation {
			t.Fatalf("wrong session changed proposal to %q", proposal.Status)
		}
	})
}

func TestAIActionProposalTerminalAndExecutingStates(t *testing.T) {
	for _, status := range []string{model.AIActionProposalExpired, model.AIActionProposalCancelled, model.AIActionProposalInvalidated} {
		t.Run("error/"+status+" proposal returns gone", func(t *testing.T) {
			f := newAIActionProposalFixture(t)
			confirmation := f.prepareReturn(t)
			if status == model.AIActionProposalExpired {
				if err := f.db.Exec("UPDATE ai_action_proposals SET expires_at = ? WHERE id = ?", time.Now().UTC().Add(-time.Minute), confirmation.ProposalID).Error; err != nil {
					t.Fatal(err)
				}
			} else if _, err := model.TransitionAIActionProposal(f.db, confirmation.ProposalID, status); err != nil {
				t.Fatalf("seed terminal proposal: %v", err)
			}
			_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
			requireProposalAIError(t, err, AIErrorCodeGone, 410)
			if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != status {
				t.Fatalf("terminal status=%q, want %q", proposal.Status, status)
			}
		})
	}

	t.Run("error/executing proposal returns conflict", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		if _, err := model.TransitionAIActionProposal(f.db, confirmation.ProposalID, model.AIActionProposalExecuting); err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
	})
}

func TestAIActionProposalInvalidatesDrift(t *testing.T) {
	t.Run("error/resource version change invalidates without execution", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		changedAt := f.asset.UpdatedAt.Add(time.Second)
		if err := f.db.Exec("UPDATE it_assets SET location = ?, updated_at = ? WHERE id = ?", "HQ-Changed", changedAt, f.asset.ID).Error; err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
			t.Fatalf("resource drift status=%q, want invalidated", proposal.Status)
		}
		var workflows int64
		_ = f.db.Model(&model.WorkflowInstance{}).Where("business_id = ?", f.asset.ID).Count(&workflows).Error
		if workflows != 0 {
			t.Fatalf("resource drift executed %d workflows", workflows)
		}
	})

	t.Run("error/permission revocation invalidates without execution", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		idle := model.ITAsset{ID: 8402, AssetNo: "AI-PROP-8402", SN: "AI-PROP-SN-8402", Category: model.CategoryPC, Name: "待分配电脑", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle, ResponsibleDepartmentID: &f.departmentID, Location: "HQ-Store"}
		if err := f.db.Create(&idle).Error; err != nil {
			t.Fatal(err)
		}
		actor := f.actor(t, f.userID, f.sessionID)
		actor.LocationScopes = []model.LocationAccessScope{{Name: "HQ"}}
		confirmation, err := f.service.Prepare(context.Background(), actor, "asset.assign", map[string]any{
			"asset_id": strconv.FormatInt(idle.ID, 10), "target_user_id": strconv.FormatInt(f.targetUserID, 10), "location": "HQ-Desk-2",
		})
		if err != nil {
			t.Fatalf("prepare assignment: %v", err)
		}
		if updateErr := f.db.Model(&model.AppSetting{}).Where("key = ?", "permission.assign_roles").Update("value", `["asset_admin"]`).Error; updateErr != nil {
			t.Fatal(updateErr)
		}
		_, err = f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
			t.Fatalf("permission drift status=%q, want invalidated", proposal.Status)
		}
		var got model.ITAsset
		_ = f.db.First(&got, idle.ID).Error
		if got.Status != model.ITAssetStatusIdle || got.PendingUserID != nil {
			t.Fatalf("permission drift mutated asset=%#v", got)
		}
	})

	for _, drift := range []string{"disabled", "version_replaced", "approval_revoked"} {
		t.Run("error/tool "+drift+" invalidates proposal", func(t *testing.T) {
			f := newAIActionProposalFixture(t)
			confirmation := f.prepareReturn(t)
			version := f.toolVersions["asset.return.request"]
			switch drift {
			case "disabled":
				if err := f.db.Exec("UPDATE tool_definitions SET enabled = 0 WHERE id = ?", version.ToolDefinitionID).Error; err != nil {
					t.Fatal(err)
				}
			case "version_replaced":
				replacement := version
				replacement.ID = 0
				replacement.Version = 2
				if err := f.db.Create(&replacement).Error; err != nil {
					t.Fatal(err)
				}
				if err := f.db.Exec("UPDATE tool_definitions SET active_version_id = ? WHERE id = ?", replacement.ID, version.ToolDefinitionID).Error; err != nil {
					t.Fatal(err)
				}
			case "approval_revoked":
				if err := f.db.Exec("UPDATE ai_tool_versions SET review_status = ? WHERE id = ?", model.AIToolReviewRejected, version.ID).Error; err != nil {
					t.Fatal(err)
				}
			}
			_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
			requireProposalAIError(t, err, AIErrorCodeConflict, 409)
			if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
				t.Fatalf("tool drift status=%q, want invalidated", proposal.Status)
			}
		})
	}
}

func TestAIActionProposalStaticWriteRegistryHasExactlyFourKeys(t *testing.T) {
	want := []string{"asset.assign", "asset.return.request", "workflow.approve", "workflow.reject"}
	got := make([]string, 0, len(staticWriteImplementationKeys))
	for key := range staticWriteImplementationKeys {
		got = append(got, key)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("write registry keys=%v, want exact set %v", got, want)
	}
}

func TestAIActionProposalUnavailableServiceReturnsTypedError(t *testing.T) {
	var proposalService *AIActionProposalService
	_, err := proposalService.Prepare(context.Background(), ActorContext{}, "asset.return.request", nil)
	requireProposalAIError(t, err, AIErrorCodeDependencyBadGateway, 502)
}

func TestAIActionProposalDirectCreateRejectsNonPendingInitialStatus(t *testing.T) {
	f := newAIActionProposalFixture(t)
	proposal := model.NewAIActionProposal(model.AIActionProposal{
		ID: "direct-invalid-status", SessionID: strconv.FormatInt(f.sessionID, 10), UserID: f.userID,
		ToolVersionID: f.toolVersions["asset.return.request"].ID, Action: "asset.return.request",
		ResourceType: "it_asset", ResourceID: strconv.FormatInt(f.asset.ID, 10), ResourceVersion: "resource-v1",
		NormalizedParams: `{"asset_id":"8401"}`, Summary: `{"asset_no":"AI-PROP-8401"}`, ParamsHash: strings.Repeat("a", 64),
	})
	proposal.Status = model.AIActionProposalCancelled
	if err := f.db.Create(&proposal).Error; err == nil {
		t.Fatal("direct GORM Create accepted non-pending initial status")
	}
	var count int64
	if err := f.db.Model(&model.AIActionProposal{}).Where("id = ?", proposal.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("invalid direct Create count=%d err=%v", count, err)
	}
}

func TestAIActionProposalCASConflictRollsBackCompleteRow(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	before := loadProposal(t, f.db, confirmation.ProposalID)
	callbackName := "test:proposal_cas_conflict"
	injected := false
	if err := f.db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if injected || tx.Statement.Table != "ai_action_proposals" {
			return
		}
		if destination, ok := tx.Statement.Dest.(map[string]any); !ok || destination["status"] != model.AIActionProposalExecuting {
			return
		}
		injected = true
		if err := tx.Exec("UPDATE ai_action_proposals SET status = ?, result_reference = ? WHERE id = ?", model.AIActionProposalCancelled, "injected-reference", before.ID).Error; err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Update().Remove(callbackName) })

	_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
	requireProposalAIError(t, err, AIErrorCodeConflict, 409)
	if !injected {
		t.Fatal("CAS conflict injection did not hit the proposal claim update")
	}
	after := loadProposal(t, f.db, confirmation.ProposalID)
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("CAS conflict did not roll back complete row: before=%#v after=%#v", before, after)
	}
}

func TestAIActionProposalFailedFinalizeStoresAllFailureFields(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	before := loadProposal(t, f.db, confirmation.ProposalID)
	if err := f.db.Exec(`CREATE TRIGGER fail_ai_proposal_business_log BEFORE INSERT ON operation_logs BEGIN SELECT RAISE(ABORT, 'private injected failure'); END;`).Error; err != nil {
		t.Fatal(err)
	}

	_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
	public := requireProposalAIError(t, err, AIErrorCodeDependencyBadGateway, 502)
	encoded, marshalErr := json.Marshal(public)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if strings.Contains(string(encoded), "private injected failure") {
		t.Fatalf("public failure leaked private cause: %s", encoded)
	}
	after := loadProposal(t, f.db, confirmation.ProposalID)
	if after.Status != model.AIActionProposalFailed || after.ConfirmedAt == nil || after.ExecutedAt == nil || after.ResultSnapshot != "" || after.ResultReference != "" || after.ErrorCode != AIErrorCodeDependencyBadGateway || after.UpdatedAt.Before(before.UpdatedAt) {
		t.Fatalf("failed finalize fields = %#v", after)
	}
	if after.ID != before.ID || after.UserID != before.UserID || after.SessionID != before.SessionID || after.ToolVersionID != before.ToolVersionID || after.Action != before.Action || after.ResourceType != before.ResourceType || after.ResourceID != before.ResourceID || after.NormalizedParams != before.NormalizedParams || after.Summary != before.Summary || after.ParamsHash != before.ParamsHash || after.ResourceVersion != before.ResourceVersion || !after.ExpiresAt.Equal(before.ExpiresAt) || !after.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("failed finalize changed immutable snapshot: before=%#v after=%#v", before, after)
	}
	var asset model.ITAsset
	if err := f.db.First(&asset, f.asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusInUse || asset.ReturnRequestedByID != nil {
		t.Fatalf("failed execution escaped rollback: %#v", asset)
	}
}
