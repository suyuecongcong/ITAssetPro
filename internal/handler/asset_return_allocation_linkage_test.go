package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type returnAllocationFixture struct {
	db           *gorm.DB
	departmentID int64
	requesterID  int64
	targetUserID int64
	operatorID   int64
	ITEngineerID int64
}

func newReturnAllocationFixture(t *testing.T) returnAllocationFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	fixture := returnAllocationFixture{
		db:           db,
		departmentID: 5101,
		requesterID:  5102,
		targetUserID: 5103,
		operatorID:   5104,
		ITEngineerID: 5105,
	}
	createLifecycleDeptAndUsers(t, db, fixture.departmentID, "资产回收联动测试部",
		lifecycleUser(fixture.requesterID, "return_requester", model.RoleEmployee, fixture.departmentID),
		lifecycleUser(fixture.targetUserID, "return_target", model.RoleEmployee, fixture.departmentID),
		lifecycleUser(fixture.operatorID, "return_admin", model.RoleAdmin, fixture.departmentID),
		lifecycleUser(fixture.ITEngineerID, "return_it", model.RoleITEngineer, fixture.departmentID),
	)
	ensureWorkflowTestRoleAssignment(t, db, fixture.ITEngineerID, model.RoleITEngineer)
	return fixture
}

func (f returnAllocationFixture) createAsset(t *testing.T, id int64, status string, responsibleUserID, returnRequestedByID *int64) model.ITAsset {
	t.Helper()
	asset := model.ITAsset{
		ID:                      id,
		AssetNo:                 "RETURN-LINK-" + strconv.FormatInt(id, 10),
		Category:                model.CategoryPC,
		Name:                    "回收联动测试资产",
		SN:                      "RETURN-LINK-SN-" + strconv.FormatInt(id, 10),
		Status:                  status,
		ResponsibleUserID:       responsibleUserID,
		ResponsibleDepartmentID: &f.departmentID,
		ReturnRequestedByID:     returnRequestedByID,
		Location:                "原工位",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}
	return asset
}

func (f returnAllocationFixture) createReturnWorkflow(t *testing.T, id string, assetID, initiatorID int64) model.WorkflowInstance {
	t.Helper()
	workflow := model.WorkflowInstance{
		ID:           id,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeReturn,
		BusinessID:   assetID,
		CurrentStep:  2,
		TotalSteps:   2,
		CurrentRole:  model.RoleITEngineer,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  initiatorID,
		FormData: model.FormData{
			"asset_id":      assetID,
			"department_id": strconv.FormatInt(f.departmentID, 10),
			"remark":        "测试回收",
		},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatalf("create return workflow: %v", err)
	}
	return workflow
}

func (f returnAllocationFixture) allocate(t *testing.T, assetID int64) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]interface{}{
		"user_id":       strconv.FormatInt(f.targetUserID, 10),
		"department_id": strconv.FormatInt(f.departmentID, 10),
		"location":      "新工位",
		"ownership":     "personal",
	}
	return callReturnLinkageHandler(t, http.MethodPost, "/api/assets/"+strconv.FormatInt(assetID, 10)+"/allocate", payload, func(c *gin.Context) {
		setLifecycleUserContext(f.operatorID, model.RoleAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(assetID, 10)}}
	}, NewAssetHandler().Allocate)
}

func (f returnAllocationFixture) allocateBatch(t *testing.T, assetIDs ...int64) *httptest.ResponseRecorder {
	t.Helper()
	ids := make([]string, 0, len(assetIDs))
	for _, id := range assetIDs {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	payload := map[string]interface{}{
		"asset_ids":     ids,
		"user_id":       strconv.FormatInt(f.targetUserID, 10),
		"department_id": strconv.FormatInt(f.departmentID, 10),
		"location":      "新工位",
		"ownership":     "personal",
	}
	return callReturnLinkageHandler(t, http.MethodPost, "/api/assets/allocate/batch", payload, func(c *gin.Context) {
		setLifecycleUserContext(f.operatorID, model.RoleAdmin)(c)
	}, NewAssetHandler().AllocateBatch)
}

func (f returnAllocationFixture) handleReturn(t *testing.T, workflowID string) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]interface{}{
		"action":  model.StepActionApprove,
		"comment": "确认归还",
		"form_data": map[string]interface{}{
			"return_location": "测试仓库",
		},
	}
	return callReturnLinkageHandler(t, http.MethodPost, "/api/workflow/"+workflowID+"/handle", payload, func(c *gin.Context) {
		setLifecycleUserContext(f.ITEngineerID, model.RoleITEngineer)(c)
		c.Params = gin.Params{{Key: "id", Value: workflowID}}
	}, NewWorkflowHandler().HandleStep)
}

func callReturnLinkageHandler(t *testing.T, method, path string, payload interface{}, setup func(*gin.Context), handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(method, path, bytes.NewReader(body))
	context.Request.Header.Set("Content-Type", "application/json")
	setup(context)
	handler(context)
	return recorder
}

func assertAssetAssignmentState(t *testing.T, db *gorm.DB, assetID int64, expectedStatus string, expectedResponsibleUserID, expectedPendingUserID *int64) {
	t.Helper()
	var asset model.ITAsset
	if err := db.First(&asset, assetID).Error; err != nil {
		t.Fatalf("reload asset: %v", err)
	}
	if asset.Status != expectedStatus {
		t.Fatalf("asset status=%s, want %s", asset.Status, expectedStatus)
	}
	assertOptionalInt64(t, "responsible_user_id", asset.ResponsibleUserID, expectedResponsibleUserID)
	assertOptionalInt64(t, "pending_user_id", asset.PendingUserID, expectedPendingUserID)
}

func assertOptionalInt64(t *testing.T, field string, got, want *int64) {
	t.Helper()
	if got == nil || want == nil {
		if got != nil || want != nil {
			t.Fatalf("%s=%v, want %v", field, got, want)
		}
		return
	}
	if *got != *want {
		t.Fatalf("%s=%d, want %d", field, *got, *want)
	}
}

func TestAllocateIdleAssetWithoutReturnWorkflowSucceeds(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5110, model.ITAssetStatusIdle, nil, nil)

	recorder := fixture.allocate(t, asset.ID)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusPendingAccept, nil, &fixture.targetUserID)
}

func TestCurrentReturnWorkflowCompletes(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5120, model.ITAssetStatusPendingReturn, &fixture.requesterID, &fixture.requesterID)
	workflow := fixture.createReturnWorkflow(t, "wf-return-current", asset.ID, fixture.requesterID)

	recorder := fixture.handleReturn(t, workflow.ID)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusIdle, nil, nil)
	var stored model.WorkflowInstance
	if err := fixture.db.First(&stored, "id = ?", workflow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Status != model.WorkflowStatusCompleted {
		t.Fatalf("workflow status=%s, want completed", stored.Status)
	}
}

func TestAllocatePendingReturnAssetIsBlocked(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5130, model.ITAssetStatusPendingReturn, &fixture.requesterID, &fixture.requesterID)

	recorder := fixture.allocate(t, asset.ID)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "回收") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusPendingReturn, &fixture.requesterID, nil)
}

func TestAllocateAssetWithPendingReturnWorkflowIsBlocked(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5140, model.ITAssetStatusIdle, nil, nil)
	workflow := fixture.createReturnWorkflow(t, "wf-return-stale-allocation", asset.ID, fixture.requesterID)

	recorder := fixture.allocate(t, asset.ID)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), workflow.ID) {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusIdle, nil, nil)
}

func TestAllocateBatchWithPendingReturnAssetIsAtomic(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	idleAsset := fixture.createAsset(t, 5150, model.ITAssetStatusIdle, nil, nil)
	returningAsset := fixture.createAsset(t, 5151, model.ITAssetStatusPendingReturn, &fixture.requesterID, &fixture.requesterID)
	fixture.createReturnWorkflow(t, "wf-return-batch-block", returningAsset.ID, fixture.requesterID)

	recorder := fixture.allocateBatch(t, idleAsset.ID, returningAsset.ID)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, idleAsset.ID, model.ITAssetStatusIdle, nil, nil)
	assertAssetAssignmentState(t, fixture.db, returningAsset.ID, model.ITAssetStatusPendingReturn, &fixture.requesterID, nil)
	var receiveCount int64
	if err := fixture.db.Model(&model.WorkflowInstance{}).Where("business_type = ?", model.BusinessTypeAssetReceive).Count(&receiveCount).Error; err != nil {
		t.Fatal(err)
	}
	if receiveCount != 0 {
		t.Fatalf("asset receive workflows=%d, want 0", receiveCount)
	}
}

func TestHandleReturnWorkflowAfterReassignmentInvalidatesWorkflow(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5160, model.ITAssetStatusInUse, &fixture.targetUserID, nil)
	workflow := fixture.createReturnWorkflow(t, "wf-return-after-reassignment", asset.ID, fixture.requesterID)

	recorder := fixture.handleReturn(t, workflow.ID)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "失效") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusInUse, &fixture.targetUserID, nil)
	assertReturnWorkflowInvalidated(t, fixture.db, workflow.ID)
}

func TestHandleReturnWorkflowWithRequesterMismatchInvalidatesWorkflow(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5170, model.ITAssetStatusPendingReturn, &fixture.requesterID, &fixture.targetUserID)
	workflow := fixture.createReturnWorkflow(t, "wf-return-requester-mismatch", asset.ID, fixture.requesterID)

	recorder := fixture.handleReturn(t, workflow.ID)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "失效") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusPendingReturn, &fixture.requesterID, nil)
	assertReturnWorkflowInvalidated(t, fixture.db, workflow.ID)
}

func TestHandleReturnWorkflowWithoutRequesterInvalidatesWorkflow(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5180, model.ITAssetStatusPendingReturn, &fixture.requesterID, nil)
	workflow := fixture.createReturnWorkflow(t, "wf-return-missing-requester", asset.ID, fixture.requesterID)

	recorder := fixture.handleReturn(t, workflow.ID)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "失效") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusPendingReturn, &fixture.requesterID, nil)
	assertReturnWorkflowInvalidated(t, fixture.db, workflow.ID)
}

func TestCompleteReturnWorkflowRechecksAssetStateInsideTransaction(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5190, model.ITAssetStatusInUse, &fixture.targetUserID, nil)
	workflow := fixture.createReturnWorkflow(t, "wf-return-transaction-check", asset.ID, fixture.requesterID)
	err := executeWorkflowActionServiceForTest(t, fixture.db, &workflow, fixture.ITEngineerID, model.RoleITEngineer, map[string]interface{}{
		"return_location": "测试仓库",
	})

	if err == nil || !strings.Contains(err.Error(), "失效") {
		t.Fatalf("error=%v, want stale workflow error", err)
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusInUse, &fixture.targetUserID, nil)
}

func TestAssetAssignmentUIBlocksPendingReturnInsteadOfOfferingForcedRecall(t *testing.T) {
	source, err := os.ReadFile("../../web/static/js/app-assets.js")
	if err != nil {
		t.Fatalf("read asset page script: %v", err)
	}
	text := string(source)
	if strings.Contains(text, `pending_return: "待归还确认（分配将强制回收）"`) {
		t.Fatal("pending-return assets still offer forced allocation")
	}
	if !strings.Contains(text, "正在回收流程中，请先处理回收流程后再分配") {
		t.Fatal("pending-return allocation blocking message is missing")
	}
}

func TestConfirmReturnWithRequesterMismatchPreservesCurrentOwner(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5195, model.ITAssetStatusPendingReturn, &fixture.targetUserID, &fixture.requesterID)
	recorder := callReturnLinkageHandler(t, http.MethodPost, "/api/assets/5195/confirm-return", map[string]interface{}{
		"location": "测试仓库",
	}, func(c *gin.Context) {
		setLifecycleUserContext(fixture.operatorID, model.RoleAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAssetHandler().ConfirmReturn)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "失效") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusPendingReturn, &fixture.targetUserID, nil)
}

func TestWithdrawStaleReturnWorkflowPreservesCurrentOwner(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	asset := fixture.createAsset(t, 5200, model.ITAssetStatusInUse, &fixture.targetUserID, nil)
	workflow := fixture.createReturnWorkflow(t, "wf-return-stale-withdraw", asset.ID, fixture.requesterID)
	recorder := callReturnLinkageHandler(t, http.MethodPost, "/api/workflow/"+workflow.ID+"/withdraw", map[string]interface{}{
		"comment": "清理历史失效流程",
	}, func(c *gin.Context) {
		setLifecycleUserContext(fixture.operatorID, model.RoleAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: workflow.ID}}
	}, NewWorkflowHandler().WithdrawWorkflow)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusInUse, &fixture.targetUserID, nil)
}

func assertReturnWorkflowInvalidated(t *testing.T, db *gorm.DB, workflowID string) {
	t.Helper()
	var workflow model.WorkflowInstance
	if err := db.First(&workflow, "id = ?", workflowID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if workflow.Status != model.WorkflowStatusRejected || workflow.CurrentRole != "" {
		t.Fatalf("workflow status=%s current_role=%s, want rejected with no current role", workflow.Status, workflow.CurrentRole)
	}
	reason, _ := workflow.FormData["invalidated_reason"].(string)
	if strings.TrimSpace(reason) == "" {
		t.Fatalf("workflow invalidated_reason=%v, want non-empty", workflow.FormData["invalidated_reason"])
	}
}

func TestAllocateBatchRejectsDepartedTarget(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	if err := fixture.db.Model(&model.User{}).Where("id = ?", fixture.targetUserID).Update("wecom_departed_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	asset := fixture.createAsset(t, 5199, model.ITAssetStatusIdle, nil, nil)
	rec := fixture.allocateBatch(t, asset.ID)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "离职") {
		t.Fatalf("batch assignment status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertAssetAssignmentState(t, fixture.db, asset.ID, model.ITAssetStatusIdle, nil, nil)
}

func TestDepartedOwnerRecoveryCompletesAndClearsAnomaly(t *testing.T) {
	fixture := newReturnAllocationFixture(t)
	if err := fixture.db.Model(&model.User{}).Where("id = ?", fixture.requesterID).Update("wecom_departed_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	asset := fixture.createAsset(t, 5198, model.ITAssetStatusInUse, &fixture.requesterID, nil)
	actor := service.ActorContext{UserID: fixture.operatorID, EffectiveRoles: []string{model.RoleAdmin}, GlobalDepartmentScope: true, GlobalLocationScope: true, AuthenticatedAt: time.Now()}
	result, err := service.NewAssetActionService(fixture.db).RequestReturnTrustedHTTP(context.Background(), actor, service.RequestAssetReturnInput{AssetID: asset.ID, Remark: "离职设备已找到，办理回收"})
	if err != nil {
		t.Fatal(err)
	}
	if result.WorkflowID == "" {
		t.Fatal("missing recovery workflow")
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Set("user_id", fixture.operatorID)
	c.Set("role", model.RoleAdmin)
	c.Set("roles", []string{model.RoleAdmin})
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	c.Request = httptest.NewRequest("POST", "/api/assets/"+strconv.FormatInt(asset.ID, 10)+"/confirm-return", strings.NewReader(`{"location":"总部仓库","remark":"已收到设备"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	NewAssetHandler().ConfirmReturn(c)
	if rec.Code != 200 {
		t.Fatalf("confirm return status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got model.ITAsset
	if err := fixture.db.Preload("ResponsibleUser").First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusIdle || got.ResponsibleUserID != nil {
		t.Fatalf("returned equipment=%#v", got)
	}
	if hasAnomalyFlag(buildITAssetAnomalies(got, assetAnomalyContext{}), "responsible_user_departed") {
		t.Fatal("returned equipment still flagged departed")
	}
}

func TestAssetOwnershipEntrypointsRejectDepartedRecipient(t *testing.T) {
	for _, entry := range []string{"edit", "accept", "import"} {
		t.Run(entry, func(t *testing.T) {
			f := newReturnAllocationFixture(t)
			now := time.Now()
			if err := f.db.Model(&model.User{}).Where("id = ?", f.targetUserID).Update("wecom_departed_at", now).Error; err != nil {
				t.Fatal(err)
			}
			asset := f.createAsset(t, 5991, model.ITAssetStatusIdle, nil, nil)
			if entry == "import" {
				var user model.User
				if err := f.db.First(&user, f.targetUserID).Error; err != nil {
					t.Fatal(err)
				}
				_, errs := parseAssetRow(2, map[string]string{"责任人": user.RealName}, nil, nil)
				for _, item := range errs {
					if item.Field == "责任人" && strings.Contains(item.Message, "已离职") {
						return
					}
				}
				t.Fatalf("expected departed recipient error, got %+v", errs)
			}
			handler := NewAssetHandler().Update
			actorID := f.operatorID
			method := http.MethodPut
			payload := map[string]interface{}{"responsible_user_id": strconv.FormatInt(f.targetUserID, 10)}
			if entry == "accept" {
				if err := f.db.Model(&asset).Updates(map[string]interface{}{"status": model.ITAssetStatusPendingAccept, "pending_user_id": f.targetUserID}).Error; err != nil {
					t.Fatal(err)
				}
				handler = NewAssetHandler().Accept
				actorID = f.targetUserID
				method = http.MethodPost
			}
			response := callReturnLinkageHandler(t, method, "/api/assets/5991", payload, func(c *gin.Context) {
				setLifecycleUserContext(actorID, model.RoleAdmin)(c)
				c.Params = gin.Params{{Key: "id", Value: "5991"}}
			}, handler)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "已离职") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var got model.ITAsset
			if err := f.db.First(&got, asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.ResponsibleUserID != nil {
				t.Fatal("departed recipient became responsible user")
			}
		})
	}
}
