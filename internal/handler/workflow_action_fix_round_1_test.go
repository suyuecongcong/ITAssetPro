package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func handleWorkflowStepFixRound1(t *testing.T, workflowID string, userID int64, role, action string, formData map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]interface{}{"action": action, "comment": "修复轮测试", "form_data": formData}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/workflow/"+workflowID+"/handle", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: workflowID}}
	c.Set("user_id", userID)
	c.Set("role", role)
	c.Set("roles", []string{role})
	NewWorkflowHandler().HandleStep(c)
	return rec
}

func workflowFixRound1Message(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var response struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
	}
	return response.Message
}

func TestHandleStepFixRound1PreservesBranchSpecificMessages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Run("correction review rejection", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		const departmentID, actorID, submitterID = int64(7911), int64(7912), int64(7913)
		actor := lifecycleUser(actorID, "fix_message_reviewer", model.RoleEmployee, departmentID)
		submitter := lifecycleUser(submitterID, "fix_message_submitter", model.RoleEmployee, departmentID)
		createLifecycleDeptAndUsers(t, db, departmentID, "消息复核部", actor, submitter)
		workflow := model.WorkflowInstance{ID: "wf-fix-message-review-reject", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 3, CurrentRole: model.RoleEmployee, TotalSteps: 3, Status: model.WorkflowStatusPending, InitiatorID: actorID, FormData: model.FormData{"department_id": departmentID, "asset_receive_reviewer_user_id": actorID, "asset_receive_correction": model.FormData{"name": "待复核"}, "asset_receive_correction_submitted_by": submitterID}}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		rec := handleWorkflowStepFixRound1(t, workflow.ID, actorID, model.RoleEmployee, model.StepActionReject, nil)
		if rec.Code != http.StatusOK || workflowFixRound1Message(t, rec) != "已退回责任人重新确认领用" {
			t.Fatalf("status=%d message=%q body=%s", rec.Code, workflowFixRound1Message(t, rec), rec.Body.String())
		}
	})

	t.Run("asset receive correction submission", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		const departmentID, actorID, reviewerID = int64(7921), int64(7922), int64(7923)
		actor := lifecycleUser(actorID, "fix_message_receiver", model.RoleEmployee, departmentID)
		reviewer := lifecycleUser(reviewerID, "fix_message_assigner", model.RoleEmployee, departmentID)
		createLifecycleDeptAndUsers(t, db, departmentID, "消息修正部", actor, reviewer)
		workflow := model.WorkflowInstance{ID: "wf-fix-message-correction", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive, BusinessID: 7924, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: reviewerID, FormData: model.FormData{"department_id": departmentID, "pending_user_id": actorID, "pending_department": departmentID, "pending_location": "HQ-01"}}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		rec := handleWorkflowStepFixRound1(t, workflow.ID, actorID, model.RoleEmployee, model.StepActionApprove, map[string]interface{}{"asset_receive_correction": map[string]interface{}{"name": "修正名称"}})
		if rec.Code != http.StatusOK || workflowFixRound1Message(t, rec) != "修正信息已提交，等待分配人复核" {
			t.Fatalf("status=%d message=%q body=%s", rec.Code, workflowFixRound1Message(t, rec), rec.Body.String())
		}
	})

	t.Run("general purchase receive", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		const departmentID, actorID = int64(7931), int64(7932)
		actor := lifecycleUser(actorID, "fix_message_general_receive", model.RoleAssetAdmin, departmentID)
		createLifecycleDeptAndUsers(t, db, departmentID, "通用接收部", actor)
		ensureWorkflowTestRoleAssignment(t, db, actorID, model.RoleAssetAdmin)
		workflow := model.WorkflowInstance{ID: "wf-fix-message-general-receive", AssetType: model.AssetTypeGeneral, BusinessType: model.BusinessTypePurchaseEntryGeneral, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, TotalSteps: 5, Status: model.WorkflowStatusPending, InitiatorID: actorID, FormData: model.FormData{"department_id": departmentID}}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		rec := handleWorkflowStepFixRound1(t, workflow.ID, actorID, model.RoleAssetAdmin, model.StepActionApprove, nil)
		if rec.Code != http.StatusOK || workflowFixRound1Message(t, rec) != "资产接收已确认，等待IT确认" {
			t.Fatalf("status=%d message=%q body=%s", rec.Code, workflowFixRound1Message(t, rec), rec.Body.String())
		}
	})

	t.Run("IT purchase inbound", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		const departmentID, actorID, purchaserID, assetID = int64(7941), int64(7942), int64(7943), int64(7944)
		departmentRef := departmentID
		actor := lifecycleUser(actorID, "fix_message_it_inbound", model.RoleITEngineer, departmentID)
		purchaser := lifecycleUser(purchaserID, "fix_message_purchase", model.RolePurchase, departmentID)
		createLifecycleDeptAndUsers(t, db, departmentID, "IT入库部", actor, purchaser)
		ensureWorkflowTestRoleAssignment(t, db, actorID, model.RoleITEngineer)
		asset := model.ITAsset{ID: assetID, AssetNo: "WF-FIX-MESSAGE-IT", SN: "WF-FIX-MESSAGE-IT-SN", Category: model.CategoryPC, Name: "消息设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle, ResponsibleDepartmentID: &departmentRef, Location: "HQ-01"}
		if err := db.Create(&asset).Error; err != nil {
			t.Fatal(err)
		}
		workflow := model.WorkflowInstance{ID: "wf-fix-message-it-inbound", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry, CurrentStep: 3, CurrentRole: model.RoleITEngineer, TotalSteps: 5, Status: model.WorkflowStatusPending, InitiatorID: purchaserID, FormData: model.FormData{"department_id": departmentID, "created_asset_ids": []string{fmt.Sprint(assetID)}, "it_assign_details": []interface{}{map[string]interface{}{"sn": asset.SN}}}}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		for stepNo, handlerID := range map[int]int64{1: purchaserID, 2: actorID} {
			handledAt := time.Now().UTC()
			step := model.WorkflowStep{ID: 79440 + int64(stepNo), InstanceID: workflow.ID, StepNo: stepNo, Role: model.RolePurchase, HandlerID: &handlerID, Action: model.StepActionApprove, HandledAt: &handledAt}
			if err := db.Create(&step).Error; err != nil {
				t.Fatal(err)
			}
		}
		rec := handleWorkflowStepFixRound1(t, workflow.ID, actorID, model.RoleITEngineer, model.StepActionApprove, nil)
		if rec.Code != http.StatusOK || workflowFixRound1Message(t, rec) != "资产已入库（闲置状态），等待采购填写报销单" {
			t.Fatalf("status=%d message=%q body=%s", rec.Code, workflowFixRound1Message(t, rec), rec.Body.String())
		}
	})

	t.Run("general purchase inbound", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		const departmentID, actorID = int64(7951), int64(7952)
		actor := lifecycleUser(actorID, "fix_message_general_inbound", model.RoleITEngineer, departmentID)
		createLifecycleDeptAndUsers(t, db, departmentID, "通用入库部", actor)
		ensureWorkflowTestRoleAssignment(t, db, actorID, model.RoleITEngineer)
		workflow := model.WorkflowInstance{ID: "wf-fix-message-general-inbound", AssetType: model.AssetTypeGeneral, BusinessType: model.BusinessTypePurchaseEntryGeneral, CurrentStep: 3, CurrentRole: model.RoleITEngineer, TotalSteps: 5, Status: model.WorkflowStatusPending, InitiatorID: actorID, FormData: model.FormData{"department_id": departmentID, "asset_list": []interface{}{map[string]interface{}{"department_id": departmentID, "category": "办公用品", "name": "白板笔", "quantity": 2, "unit_price": 5.0}}}}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		rec := handleWorkflowStepFixRound1(t, workflow.ID, actorID, model.RoleITEngineer, model.StepActionApprove, nil)
		if rec.Code != http.StatusOK || workflowFixRound1Message(t, rec) != "通用资产已入库，等待采购填写报销单" {
			t.Fatalf("status=%d message=%q body=%s", rec.Code, workflowFixRound1Message(t, rec), rec.Body.String())
		}
	})
}

func TestWithdrawWorkflowFixRound1TerminationSideEffectsAreTransactional(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const departmentID, actorID, assetID = int64(7961), int64(7962), int64(7963)
	departmentRef := departmentID
	actorRef := actorID
	actor := lifecycleUser(actorID, "fix_withdraw_actor", model.RoleEmployee, departmentID)
	createLifecycleDeptAndUsers(t, db, departmentID, "撤回事务部", actor)
	requestedAt := time.Now().UTC()
	asset := model.ITAsset{ID: assetID, AssetNo: "WF-FIX-WITHDRAW", SN: "WF-FIX-WITHDRAW-SN", Category: model.CategoryPC, Name: "撤回设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingReturn, ResponsibleUserID: &actorRef, ResponsibleDepartmentID: &departmentRef, ReturnRequestedByID: &actorRef, ReturnRequestedAt: &requestedAt, Location: "HQ-01"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	workflow := model.WorkflowInstance{ID: "wf-fix-withdraw", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn, BusinessID: assetID, CurrentStep: 1, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: actorID, FormData: model.FormData{"asset_id": assetID, "department_id": departmentID}}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}

	var injectionHits atomic.Int32
	callbackName := "workflow_fix_round_1_withdraw_asset_failure"
	if err := db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Schema != nil && tx.Statement.Schema.Table == "it_assets" {
			injectionHits.Add(1)
			tx.AddError(errors.New("injected withdraw asset rollback failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Callback().Update().Remove(callbackName) })

	body := bytes.NewBufferString(`{"comment":"测试终止事务"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/workflow/"+workflow.ID+"/withdraw", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: workflow.ID}}
	c.Set("user_id", actorID)
	c.Set("role", model.RoleEmployee)
	c.Set("roles", []string{model.RoleEmployee})
	NewWorkflowHandler().WithdrawWorkflow(c)

	if injectionHits.Load() != 1 {
		t.Fatalf("withdraw side-effect injection hit count=%d, want 1", injectionHits.Load())
	}
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "撤回操作失败") {
		t.Fatalf("status=%d body=%s, want transactional failure", rec.Code, rec.Body.String())
	}
	var got model.WorkflowInstance
	if err := db.First(&got, "id = ?", workflow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.WorkflowStatusPending || got.CurrentStep != 1 {
		t.Fatalf("workflow escaped failed termination transaction: %#v", got)
	}
	var steps int64
	if err := db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error; err != nil || steps != 0 {
		t.Fatalf("withdraw steps=%d err=%v, want rollback", steps, err)
	}
}
