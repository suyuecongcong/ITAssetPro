package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
)

func TestAIWorkflowApprovalStepPolicy(t *testing.T) {
	t.Run("normal/transfer step two can be approved without handler form data", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-APPROVE-TRANSFER-2", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)

		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "目标信息已核对")
		if err != nil {
			t.Fatalf("prepare transfer step two: %v", err)
		}
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil || result.Status != model.AIActionProposalSucceeded {
			t.Fatalf("confirm transfer step two result=%#v err=%v", result, err)
		}
		if result.ResultReference != "" {
			t.Fatalf("workflow approval exposed internal result reference %q", result.ResultReference)
		}
		var got model.WorkflowInstance
		if err := f.db.First(&got, "id = ?", workflow.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.Status != model.WorkflowStatusPending || got.CurrentStep != 3 {
			t.Fatalf("transfer workflow status=%q step=%d, want pending step 3", got.Status, got.CurrentStep)
		}
	})

	t.Run("normal/transfer step three can be approved without handler form data", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-APPROVE-TRANSFER-3", model.BusinessTypeTransfer, 3, 3, model.RoleEmployee, f.userID)

		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "确认接收")
		if err != nil {
			t.Fatalf("prepare transfer step three: %v", err)
		}
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil || result.Status != model.AIActionProposalSucceeded {
			t.Fatalf("confirm transfer step three result=%#v err=%v", result, err)
		}
		var got model.WorkflowInstance
		if err := f.db.First(&got, "id = ?", workflow.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.Status != model.WorkflowStatusCompleted {
			t.Fatalf("transfer workflow status=%q, want completed", got.Status)
		}
	})

	t.Run("boundary/warranty step one can be approved without handler form data", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-APPROVE-WARRANTY-1", model.BusinessTypeWarrantyExpiring, 1, 1, model.RoleITEngineer, 0)

		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已处理质保到期事项")
		if err != nil {
			t.Fatalf("prepare warranty step one: %v", err)
		}
		if _, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID); err != nil {
			t.Fatalf("confirm warranty step one: %v", err)
		}
	})

	for _, tc := range []struct {
		name         string
		businessType string
		step         int
		totalSteps   int
		role         string
	}{
		{name: "boundary/return final step is denied", businessType: model.BusinessTypeReturn, step: 2, totalSteps: 2, role: model.RoleITEngineer},
		{name: "boundary/purchase entry receive step is denied", businessType: model.BusinessTypePurchaseEntry, step: 2, totalSteps: 5, role: model.RoleAssetAdmin},
		{name: "boundary/purchase entry assignment step is denied", businessType: model.BusinessTypePurchaseEntry, step: 3, totalSteps: 5, role: model.RoleITEngineer},
		{name: "error/purchase entry reimbursement step is denied", businessType: model.BusinessTypePurchaseEntry, step: 4, totalSteps: 5, role: model.RolePurchase},
		{name: "error/purchase entry finance step is denied", businessType: model.BusinessTypePurchaseEntry, step: 5, totalSteps: 5, role: model.RoleFinance},
		{name: "error/asset receive confirmation is denied because correction is possible", businessType: model.BusinessTypeAssetReceive, step: 2, totalSteps: 2, role: model.RoleEmployee},
		{name: "error/scrap final step is denied because prior handler facts are not fixed", businessType: model.BusinessTypeScrap, step: 5, totalSteps: 5, role: model.RolePurchase},
		{name: "error/repair completion is denied because handler result is required", businessType: model.BusinessTypeRepair, step: 2, totalSteps: 2, role: model.RoleITEngineer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAIActionProposalFixture(t)
			setProposalUserRole(t, f, f.userID, tc.role)
			workflow := createAIWorkflowApprovalFixture(t, f, "AI-DENY-"+strconv.Itoa(tc.step)+"-"+tc.businessType, tc.businessType, tc.step, tc.totalSteps, tc.role, f.userID)
			_, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "尝试通过")
			requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
			var proposals int64
			if err := f.db.Model(&model.AIActionProposal{}).Count(&proposals).Error; err != nil || proposals != 0 {
				t.Fatalf("denied approval created %d proposals: %v", proposals, err)
			}
		})
	}

	t.Run("normal/reject remains available when approve is denied", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-REJECT-REPAIR", model.BusinessTypeRepair, 2, 2, model.RoleITEngineer, f.userID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.reject", workflow.ID, "处理信息不足")
		if err != nil {
			t.Fatalf("prepare repair rejection: %v", err)
		}
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil {
			t.Fatalf("confirm repair rejection: %v", err)
		}
		if result.ResultReference != "" {
			t.Fatalf("workflow rejection exposed internal result reference %q", result.ResultReference)
		}
	})

	t.Run("error/locked confirmation rechecks the approval step policy", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleAdmin)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-APPROVE-DRIFT", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		if err != nil {
			t.Fatalf("prepare transfer approval: %v", err)
		}
		if updateColumnsErr := f.db.Model(&model.WorkflowInstance{}).Where("id = ?", workflow.ID).UpdateColumns(map[string]any{
			"business_type": model.BusinessTypePurchaseEntry,
			"current_step":  3,
			"current_role":  model.RoleITEngineer,
			"total_steps":   5,
		}).Error; updateColumnsErr != nil {
			t.Fatalf("drift workflow approval step: %v", updateColumnsErr)
		}
		_, err = f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if got := loadProposal(t, f.db, confirmation.ProposalID); got.Status != model.AIActionProposalInvalidated {
			t.Fatalf("drifted approval status=%q, want invalidated", got.Status)
		}
	})
}

func TestAIWorkflowConfirmationSummaryContract(t *testing.T) {
	t.Run("normal/transfer approval shows applicant asset and mutation targets", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-TRANSFER", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "目标信息已核对")
		if err != nil {
			t.Fatalf("prepare transfer summary: %v", err)
		}
		requireSummaryValues(t, confirmation.Summary, map[string]any{
			"workflow_type": model.BusinessTypeTransfer, "workflow_type_name": "资产转移",
			"workflow_status": model.WorkflowStatusPending, "step_no": float64(2),
			"decision": model.StepActionApprove, "comment": "目标信息已核对",
			"applicant_id": strconv.FormatInt(f.otherUserID, 10), "applicant_name": "其他用户",
			"asset_id": strconv.FormatInt(workflow.BusinessID, 10), "asset_no": "AI-WF-ASSET-AI-SUMMARY-TRANSFER",
			"asset_name": "安全审批资产", "asset_status": model.ITAssetStatusInUse,
			"transfer_target_user_id": strconv.FormatInt(f.targetUserID, 10), "transfer_target_user_name": "目标用户",
			"transfer_target_department_id": strconv.FormatInt(f.departmentID, 10), "transfer_target_department_name": "提案测试部门",
			"transfer_target_location": "HQ-Target", "transfer_remark": "转交给目标用户",
		})
		requireNoSummaryKeys(t, confirmation.Summary,
			"workflow_id", "workflow_no", "form_data", "target_user_id", "target_department_id", "asset_receive_correction")
	})

	t.Run("normal/warranty summary uses stable expiry date", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-WARRANTY", model.BusinessTypeWarrantyExpiring, 1, 1, model.RoleITEngineer, 0)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已处理")
		if err != nil {
			t.Fatalf("prepare warranty summary: %v", err)
		}
		requireSummaryValues(t, confirmation.Summary, map[string]any{
			"applicant_id": strconv.FormatInt(f.otherUserID, 10), "applicant_name": "其他用户",
			"warranty_end_date": "2030-06-30",
		})
		requireNoSummaryKeys(t, confirmation.Summary, "remaining_days", "form_data")
	})

	t.Run("boundary/reject summary includes repair facts without raw form data", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-REPAIR", model.BusinessTypeRepair, 2, 2, model.RoleITEngineer, f.userID)
		workflow.FormData["request_category"] = "upgrade"
		workflow.FormData["fault_description"] = "内存不足"
		workflow.FormData["internal_secret"] = "must-not-leak"
		if err := f.db.Model(&workflow).Update("form_data", workflow.FormData).Error; err != nil {
			t.Fatal(err)
		}
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.reject", workflow.ID, "缺少扩容依据")
		if err != nil {
			t.Fatalf("prepare repair rejection summary: %v", err)
		}
		requireSummaryValues(t, confirmation.Summary, map[string]any{
			"decision": model.StepActionReject, "comment": "缺少扩容依据",
			"repair_category": "upgrade", "fault_description": "内存不足",
		})
		requireNoSummaryKeys(t, confirmation.Summary, "form_data", "internal_secret", "handle_result", "update_memory")
	})

	t.Run("boundary/applicant natural name falls back to username", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		if err := f.db.Model(&model.User{}).Where("id = ?", f.otherUserID).Update("real_name", "").Error; err != nil {
			t.Fatal(err)
		}
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-APPLICANT-FALLBACK", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		if err != nil {
			t.Fatalf("prepare applicant fallback: %v", err)
		}
		requireSummaryValues(t, confirmation.Summary, map[string]any{"applicant_name": "proposal-other"})
	})

	t.Run("boundary/target natural name falls back to username", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		if err := f.db.Model(&model.User{}).Where("id = ?", f.targetUserID).Update("real_name", "").Error; err != nil {
			t.Fatal(err)
		}
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-TARGET-FALLBACK", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		if err != nil {
			t.Fatalf("prepare target fallback: %v", err)
		}
		requireSummaryValues(t, confirmation.Summary, map[string]any{"transfer_target_user_name": "proposal-target"})
	})

	t.Run("boundary/asset receive rejection exposes fixed pending target facts only", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-RECEIVE", model.BusinessTypeAssetReceive, 2, 2, model.RoleEmployee, f.userID)
		workflow.FormData["pending_user_id"] = f.userID
		workflow.FormData["pending_department"] = f.departmentID
		workflow.FormData["pending_location"] = "HQ-Receive"
		workflow.FormData["asset_receive_correction"] = model.FormData{"sn": "SECRET-SN"}
		if err := f.db.Model(&workflow).Update("form_data", workflow.FormData).Error; err != nil {
			t.Fatal(err)
		}
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.reject", workflow.ID, "设备信息不符")
		if err != nil {
			t.Fatalf("prepare asset receive rejection: %v", err)
		}
		requireSummaryValues(t, confirmation.Summary, map[string]any{
			"receive_target_user_id": strconv.FormatInt(f.userID, 10), "receive_target_user_name": "提案用户",
			"receive_target_department_id": strconv.FormatInt(f.departmentID, 10), "receive_target_department_name": "提案测试部门",
			"receive_target_location": "HQ-Receive",
		})
		requireNoSummaryKeys(t, confirmation.Summary, "form_data", "asset_receive_correction", "sn")
	})

	t.Run("error/missing applicant identity fails closed", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-NO-APPLICANT", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		if err := f.db.Model(&workflow).UpdateColumn("initiator_id", int64(999999)).Error; err != nil {
			t.Fatal(err)
		}
		_, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
	})

	t.Run("error/missing linked transfer asset fails closed", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-NO-ASSET", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		if err := f.db.Delete(&model.ITAsset{}, workflow.BusinessID).Error; err != nil {
			t.Fatal(err)
		}
		_, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
	})

	t.Run("error/stored summary mutation invalidates confirmation hash", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-TAMPER", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		if err != nil {
			t.Fatalf("prepare summary tamper: %v", err)
		}
		if updateColumnErr := f.db.Model(&model.AIActionProposal{}).Where("id = ?", confirmation.ProposalID).UpdateColumn("summary", `{"applicant_name":"伪造申请人"}`).Error; updateColumnErr != nil {
			t.Fatal(updateColumnErr)
		}
		_, err = f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if got := loadProposal(t, f.db, confirmation.ProposalID); got.Status != model.AIActionProposalInvalidated {
			t.Fatalf("tampered summary proposal status=%q, want invalidated", got.Status)
		}
	})

	t.Run("error/authoritative target drift invalidates locked confirmation", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
		workflow := createAIWorkflowApprovalFixture(t, f, "AI-SUMMARY-TARGET-DRIFT", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
		confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
		if err != nil {
			t.Fatalf("prepare target drift: %v", err)
		}
		drifted := cloneWorkflowFormData(workflow.FormData)
		drifted["target_user_id"] = f.userID
		if updateColumnErr := f.db.Model(&model.WorkflowInstance{}).Where("id = ?", workflow.ID).UpdateColumn("form_data", drifted).Error; updateColumnErr != nil {
			t.Fatal(updateColumnErr)
		}
		_, err = f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if got := loadProposal(t, f.db, confirmation.ProposalID); got.Status != model.AIActionProposalInvalidated {
			t.Fatalf("target drift proposal status=%q, want invalidated", got.Status)
		}
		var steps int64
		if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error; err != nil || steps != 0 {
			t.Fatalf("target drift wrote %d steps: %v", steps, err)
		}
	})
}

func setProposalUserRole(t *testing.T, f *aiActionProposalFixture, userID int64, role string) {
	t.Helper()
	if err := f.db.Model(&model.User{}).Where("id = ?", userID).Update("role", role).Error; err != nil {
		t.Fatalf("set proposal user role: %v", err)
	}
	if role == model.RoleEmployee || role == model.RoleAdmin {
		return
	}
	assignment := model.DepartmentRoleAssignment{DepartmentID: f.departmentID, UserID: userID, Role: role}
	if err := f.db.Where("department_id = ? AND user_id = ? AND role = ?", f.departmentID, userID, role).
		FirstOrCreate(&assignment).Error; err != nil {
		t.Fatalf("set proposal department role: %v", err)
	}
}

func createAIWorkflowApprovalFixture(t *testing.T, f *aiActionProposalFixture, id, businessType string, step, totalSteps int, role string, targetUserID int64) model.WorkflowInstance {
	t.Helper()
	assetID := int64(900000 + len(id))
	warrantyEnd := time.Date(2030, time.June, 30, 0, 0, 0, 0, time.UTC)
	asset := model.ITAsset{
		ID: assetID, AssetNo: "AI-WF-ASSET-" + id, SN: "AI-WF-SN-" + id,
		Category: model.CategoryPC, Name: "安全审批资产", Ownership: model.ITAssetOwnershipPublic,
		Status: model.ITAssetStatusInUse, ResponsibleUserID: &f.otherUserID,
		ResponsibleDepartmentID: &f.departmentID, PendingDepartmentID: &f.departmentID,
		PendingLocation: "HQ-Target", Location: "HQ-Origin", WarrantyEndDate: &warrantyEnd,
	}
	if targetUserID > 0 {
		asset.PendingUserID = &targetUserID
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatalf("create workflow approval asset: %v", err)
	}
	formData := model.FormData{
		"asset_id":             asset.ID,
		"target_user_id":       targetUserID,
		"target_department_id": f.departmentID,
		"target_location":      "HQ-Target",
		"remark":               "转交给目标用户",
		"warranty_end_date":    "2030-06-30",
	}
	workflow := model.WorkflowInstance{
		ID: id, AssetType: model.AssetTypeIT, BusinessType: businessType, BusinessID: asset.ID,
		CurrentStep: step, CurrentRole: role, TotalSteps: totalSteps,
		Status: model.WorkflowStatusPending, InitiatorID: f.otherUserID, FormData: formData,
	}
	if businessType == model.BusinessTypeAssetReceive {
		workflow.InitiatorID = f.otherUserID
		asset.PendingUserID = &targetUserID
		if err := f.db.Model(&model.ITAsset{}).Where("id = ?", asset.ID).Updates(map[string]any{
			"pending_user_id": targetUserID, "pending_department_id": f.departmentID, "pending_location": "HQ-Receive",
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow approval fixture: %v", err)
	}
	return workflow
}

func prepareAIWorkflowDecision(t *testing.T, f *aiActionProposalFixture, actorID int64, toolKey, workflowID, comment string) (ActionConfirmation, error) {
	t.Helper()
	return f.service.Prepare(context.Background(), f.actor(t, actorID, f.sessionID), toolKey, map[string]any{
		"workflow_id": workflowID,
		"comment":     comment,
	})
}

func requireSummaryValues(t *testing.T, summary map[string]any, expected map[string]any) {
	t.Helper()
	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	var normalized map[string]any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		t.Fatal(err)
	}
	for key, want := range expected {
		if got := normalized[key]; got != want {
			t.Fatalf("summary[%q]=%#v, want %#v; summary=%s", key, got, want, encoded)
		}
	}
}

func requireNoSummaryKeys(t *testing.T, summary map[string]any, forbidden ...string) {
	t.Helper()
	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, key := range forbidden {
		if _, exists := summary[key]; exists || strings.Contains(text, `"`+key+`"`) {
			t.Fatalf("summary exposed forbidden key %q: %s", key, text)
		}
	}
}
