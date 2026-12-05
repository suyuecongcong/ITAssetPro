package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ITAssetPro/internal/handler"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type workflowActionFixture struct {
	db         *gorm.DB
	actorID    int64
	delegateID int64
	outsiderID int64
	department int64
	otherDept  int64
}

func newWorkflowActionFixture(t *testing.T) *workflowActionFixture {
	t.Helper()
	previousDB := model.DB
	dsn := filepath.Join(t.TempDir(), "workflow-actions.db") + "?_busy_timeout=5000&_journal_mode=WAL"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Department{},
		&model.AppSetting{},
		&model.WorkflowTemplate{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowDelegation{},
		&model.ITAsset{},
		&model.ITAssetFlow{},
		&model.GeneralAssetAllocation{},
		&model.InventoryTask{},
		&model.OperationLog{},
	); err != nil {
		t.Fatalf("migrate workflow action fixtures: %v", err)
	}
	model.DB = db
	t.Cleanup(func() {
		service.WaitNotifyIdle()
		model.DB = previousDB
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	f := &workflowActionFixture{
		db: db, actorID: 7101, delegateID: 7102, outsiderID: 7103,
		department: 7201, otherDept: 7299,
	}
	departments := []model.Department{
		{ID: f.department, Name: "研发部", Code: "WF-ACTION-DEV"},
		{ID: f.otherDept, Name: "外部部门", Code: "WF-ACTION-OTHER"},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatalf("create departments: %v", err)
	}
	users := []model.User{
		{ID: f.actorID, Username: "workflow-actor", RealName: "流程处理人", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.department},
		{ID: f.delegateID, Username: "workflow-delegate", RealName: "转办处理人", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.department},
		{ID: f.outsiderID, Username: "workflow-outsider", RealName: "非处理人", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.otherDept},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	return f
}

func (f *workflowActionFixture) actor(userID int64, roles ...string) service.ActorContext {
	return service.ActorContext{
		UserID: userID, SessionID: 7301, EffectiveRoles: roles,
		DepartmentScopes: []int64{f.department},
		LocationScopes:   []model.LocationAccessScope{{Name: "HQ"}},
		AuthenticatedAt:  time.Now().UTC(), RequestID: "workflow-action-request",
		ClientIP: "192.0.2.81", UserAgent: "workflow-action-test",
	}
}

func (f *workflowActionFixture) createWorkflow(t *testing.T, id, status string, currentStep, totalSteps int, role string, formData model.FormData) model.WorkflowInstance {
	t.Helper()
	workflow := model.WorkflowInstance{
		ID: id, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeWarrantyExpiring,
		BusinessID: 7401, CurrentStep: currentStep, CurrentRole: role, TotalSteps: totalSteps,
		Status: status, InitiatorID: f.outsiderID, FormData: formData,
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	return workflow
}

func workflowActionResourceVersion(workflow model.WorkflowInstance) string {
	return fmt.Sprintf("%s:%s", workflow.ID, workflow.UpdatedAt.UTC().Format(time.RFC3339Nano))
}

func requireWorkflowAIError(t *testing.T, err error, code string) {
	t.Helper()
	var aiErr *service.AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("error %T = %v, want *service.AIError", err, err)
	}
	if aiErr.Code != code {
		t.Fatalf("AI error code=%q, want %q (error=%v)", aiErr.Code, code, err)
	}
}

func TestWorkflowActionServiceCurrentHandlerApprovesPendingITStep(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-approve", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department, "location": "HQ-01"})

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "同意", ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("approve workflow: %v", err)
	}
	if result.WorkflowID != wf.ID || result.Status != model.WorkflowStatusPending || result.CurrentStep != 2 || result.StepID <= 0 || result.OperationLogID <= 0 {
		t.Fatalf("result=%#v", result)
	}
	var got model.WorkflowInstance
	if err := f.db.First(&got, "id = ?", wf.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.CurrentStep != 2 || got.Status != model.WorkflowStatusPending {
		t.Fatalf("workflow=%#v", got)
	}
}

func TestWorkflowActionServiceCurrentHandlerRejectsWithReason(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-reject", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department})

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionReject, Comment: "  资料不完整  ", ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("reject workflow: %v", err)
	}
	if result.Status != model.WorkflowStatusRejected || result.CurrentStep != 1 {
		t.Fatalf("result=%#v", result)
	}
	var step model.WorkflowStep
	if err := f.db.Where("instance_id = ?", wf.ID).First(&step).Error; err != nil {
		t.Fatal(err)
	}
	if step.Action != model.StepActionReject || step.Comment != "资料不完整" {
		t.Fatalf("step=%#v", step)
	}
}

func TestWorkflowActionServiceDelegatedTargetCanHandleStep(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-delegated", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department})
	delegation := model.WorkflowDelegation{ID: 7501, WorkflowID: wf.ID, StepNo: 1, Role: model.RoleITEngineer, FromUserID: f.actorID, ToUserID: f.delegateID}
	if err := f.db.Create(&delegation).Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.delegateID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("delegated target approve: %v", err)
	}
}

func TestWorkflowActionServiceAdminCannotBypassEndedWorkflow(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-admin-ended", model.WorkflowStatusCompleted, 2, 2, "", model.FormData{"department_id": f.department})

	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleAdmin), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(wf),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeConflict)
}

func TestWorkflowActionServiceConcurrentDoubleHandlingAllowsOneTransition(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-concurrent", model.WorkflowStatusPending, 1, 1, model.RoleITEngineer, model.FormData{"department_id": f.department})
	input := service.WorkflowActionInput{WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(wf)}
	serviceUnderTest := service.NewWorkflowActionService(f.db)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := serviceUnderTest.Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), input)
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	succeeded := 0
	failed := 0
	for err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		failed++
		requireWorkflowAIError(t, err, service.AIErrorCodeConflict)
	}
	if succeeded != 1 || failed != 1 {
		t.Fatalf("succeeded=%d failed=%d", succeeded, failed)
	}
	var steps int64
	if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", wf.ID).Count(&steps).Error; err != nil {
		t.Fatal(err)
	}
	if steps != 1 {
		t.Fatalf("step count=%d, want 1", steps)
	}
}

func TestWorkflowActionServicePreservesHandlerJSONContract(t *testing.T) {
	raw := []byte(`{"action":"reject","comment":"不通过","form_data":{"reason_code":"missing"}}`)
	var req handler.HandleStepRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("decode legacy request: %v", err)
	}
	if req.Action != model.StepActionReject || req.Comment != "不通过" || req.FormData["reason_code"] != "missing" {
		t.Fatalf("request=%#v", req)
	}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"action", "comment", "form_data"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("legacy JSON field %q missing from %s", key, encoded)
		}
	}
}

func TestWorkflowActionServiceNonCurrentHandlerCannotApprove(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-wrong-handler", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department})

	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.outsiderID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(wf),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeForbidden)
}

func TestWorkflowActionServiceRejectRequiresTrimmedReason(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-blank-reject", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department})

	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionReject, Comment: " \t\n ", ResourceVersion: workflowActionResourceVersion(wf),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
	var steps int64
	if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", wf.ID).Count(&steps).Error; err != nil || steps != 0 {
		t.Fatalf("steps=%d err=%v, want no mutation", steps, err)
	}
}

func TestWorkflowActionServiceEndedWorkflowCannotBeHandled(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-ended", model.WorkflowStatusRejected, 1, 2, "", model.FormData{"department_id": f.department})

	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(wf),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeConflict)
}

func TestWorkflowActionServiceDepartmentAndLocationScopesAreEnforced(t *testing.T) {
	t.Run("department", func(t *testing.T) {
		f := newWorkflowActionFixture(t)
		wf := f.createWorkflow(t, "wf-action-dept-scope", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.otherDept, "location": "HQ-01"})
		actor := f.actor(f.actorID, model.RoleITEngineer)
		actor.LocationScopes = nil
		_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), actor, service.WorkflowActionInput{WorkflowID: wf.ID, Action: model.StepActionApprove})
		requireWorkflowAIError(t, err, service.AIErrorCodeForbidden)
	})
	t.Run("location", func(t *testing.T) {
		f := newWorkflowActionFixture(t)
		wf := f.createWorkflow(t, "wf-action-location-scope", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department, "location": "Remote-01"})
		_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{WorkflowID: wf.ID, Action: model.StepActionApprove})
		requireWorkflowAIError(t, err, service.AIErrorCodeForbidden)
	})
}

func TestWorkflowActionServiceChangedResourceVersionConflicts(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-version", model.WorkflowStatusPending, 1, 2, model.RoleITEngineer, model.FormData{"department_id": f.department})
	// Freeze the database clock to exercise updates within one clock tick.
	f.db.NowFunc = func() time.Time { return wf.UpdatedAt }
	serviceUnderTest := service.NewWorkflowActionService(f.db)
	preview, err := serviceUnderTest.Preview(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{WorkflowID: wf.ID, Action: model.StepActionApprove})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if updateErr := f.db.Model(&model.WorkflowInstance{}).Where("id = ?", wf.ID).Updates(map[string]any{
		"current_role": model.RoleAssetAdmin,
		"updated_at":   wf.UpdatedAt.Add(time.Second),
	}).Error; updateErr != nil {
		t.Fatal(updateErr)
	}

	_, err = serviceUnderTest.Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: preview.ResourceVersion,
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeConflict)
}

func TestWorkflowActionServicePersistenceFailureRollsBackLinkedReturn(t *testing.T) {
	f := newWorkflowActionFixture(t)
	requestedAt := time.Now().UTC()
	ownerID := f.outsiderID
	asset := model.ITAsset{
		ID: 7601, AssetNo: "WF-ACTION-7601", SN: "WF-ACTION-SN-7601", Category: model.CategoryPC,
		Name: "待归还设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingReturn,
		ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.department,
		ReturnRequestedByID: &ownerID, ReturnRequestedAt: &requestedAt, Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{
		ID: "wf-action-return-rollback", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: ownerID,
		FormData: model.FormData{"asset_id": asset.ID, "department_id": f.department, "location": asset.Location},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`CREATE TRIGGER fail_workflow_action_log BEFORE INSERT ON operation_logs BEGIN SELECT RAISE(ABORT, 'injected operation log failure'); END;`).Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "确认归还",
		FormData: model.FormData{"return_location": "HQ-Returns"}, ResourceVersion: workflowActionResourceVersion(wf),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	var gotWorkflow model.WorkflowInstance
	if err := f.db.First(&gotWorkflow, "id = ?", wf.ID).Error; err != nil {
		t.Fatal(err)
	}
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotWorkflow.Status != model.WorkflowStatusPending || gotWorkflow.CurrentStep != 2 {
		t.Fatalf("workflow escaped rollback: %#v", gotWorkflow)
	}
	if gotAsset.Status != model.ITAssetStatusPendingReturn || gotAsset.ResponsibleUserID == nil || *gotAsset.ResponsibleUserID != ownerID {
		t.Fatalf("asset escaped rollback: %#v", gotAsset)
	}
	for name, table := range map[string]any{"steps": &model.WorkflowStep{}, "flows": &model.ITAssetFlow{}, "logs": &model.OperationLog{}} {
		var count int64
		query := f.db.Model(table)
		if name == "steps" {
			query = query.Where("instance_id = ?", wf.ID)
		}
		if err := query.Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%s count=%d err=%v, want 0", name, count, err)
		}
	}
}

func TestWorkflowActionServiceCompletesLinkedReturnWithReturnLocation(t *testing.T) {
	f := newWorkflowActionFixture(t)
	requestedAt := time.Now().UTC()
	ownerID := f.outsiderID
	asset := model.ITAsset{
		ID: 7602, AssetNo: "WF-ACTION-7602", SN: "WF-ACTION-SN-7602", Category: model.CategoryPC,
		Name: "待确认归还设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingReturn,
		ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.department,
		ReturnRequestedByID: &ownerID, ReturnRequestedAt: &requestedAt, ReturnRequestRemark: "用户申请归还", Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{
		ID: "wf-action-return-complete", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: ownerID,
		FormData: model.FormData{"asset_id": asset.ID, "department_id": f.department, "location": asset.Location, "remark": "外观正常"},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "确认归还",
		FormData: model.FormData{"return_location": " HQ-Returns "}, ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("complete linked return: %v", err)
	}
	if result.Status != model.WorkflowStatusCompleted {
		t.Fatalf("result=%#v", result)
	}
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotAsset.Status != model.ITAssetStatusIdle || gotAsset.Location != "HQ-Returns" || gotAsset.ResponsibleUserID != nil || gotAsset.ResponsibleDepartmentID != nil || gotAsset.ReturnRequestedByID != nil || gotAsset.ReturnRequestedAt != nil || gotAsset.ReturnRequestRemark != "" {
		t.Fatalf("returned asset=%#v", gotAsset)
	}
	var flow model.ITAssetFlow
	if err := f.db.Where("asset_id = ? AND flow_type = ?", asset.ID, model.ITFlowTypeReturn).First(&flow).Error; err != nil {
		t.Fatal(err)
	}
	if flow.FromUserID == nil || *flow.FromUserID != ownerID || flow.OperatorID != f.actorID || flow.Remark != "外观正常；归库位置：HQ-Returns" {
		t.Fatalf("return flow=%#v", flow)
	}
}

func TestWorkflowActionServiceReturnPreviewRequiresReturnLocation(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := model.WorkflowInstance{
		ID: "wf-action-return-location-required", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: 7605, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: f.outsiderID,
		FormData: model.FormData{"asset_id": int64(7605), "department_id": f.department, "location": "HQ-01"},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove,
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
}

func TestWorkflowActionServiceRejectsLinkedReturnAndRestoresAsset(t *testing.T) {
	f := newWorkflowActionFixture(t)
	requestedAt := time.Now().UTC()
	ownerID := f.outsiderID
	asset := model.ITAsset{
		ID: 7603, AssetNo: "WF-ACTION-7603", SN: "WF-ACTION-SN-7603", Category: model.CategoryPC,
		Name: "驳回归还设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingReturn,
		ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.otherDept,
		ReturnRequestedByID: &ownerID, ReturnRequestedAt: &requestedAt, ReturnRequestRemark: "申请归还", Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{
		ID: "wf-action-return-reject", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: ownerID,
		FormData: model.FormData{"asset_id": asset.ID, "department_id": f.department, "location": asset.Location},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionReject, Comment: "资产尚未交回", ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("reject linked return: %v", err)
	}
	if result.Status != model.WorkflowStatusRejected {
		t.Fatalf("result=%#v", result)
	}
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotAsset.Status != model.ITAssetStatusInUse || gotAsset.ResponsibleUserID == nil || *gotAsset.ResponsibleUserID != ownerID || gotAsset.ResponsibleDepartmentID == nil || *gotAsset.ResponsibleDepartmentID != f.otherDept || gotAsset.ReturnRequestedByID != nil || gotAsset.ReturnRequestedAt != nil || gotAsset.ReturnRequestRemark != "" {
		t.Fatalf("restored asset=%#v", gotAsset)
	}
}

func TestWorkflowActionServiceCompletesTransferUsingPendingAssetTargets(t *testing.T) {
	f := newWorkflowActionFixture(t)
	ownerID := f.outsiderID
	targetID := f.actorID
	asset := model.ITAsset{
		ID: 7604, AssetNo: "WF-ACTION-7604", SN: "WF-ACTION-SN-7604", Category: model.CategoryPC,
		Name: "待接收调拨设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept,
		ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.otherDept,
		PendingUserID: &targetID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02", Location: "Remote-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{
		ID: "wf-action-transfer-complete", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeTransfer,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: ownerID,
		FormData: model.FormData{"asset_id": asset.ID, "target_user_id": targetID, "department_id": f.department, "location": "HQ-02", "remark": "岗位调整"},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(targetID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "确认接收", ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("complete transfer: %v", err)
	}
	if result.Status != model.WorkflowStatusCompleted {
		t.Fatalf("result=%#v", result)
	}
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotAsset.Status != model.ITAssetStatusInUse || gotAsset.ResponsibleUserID == nil || *gotAsset.ResponsibleUserID != targetID || gotAsset.ResponsibleDepartmentID == nil || *gotAsset.ResponsibleDepartmentID != f.department || gotAsset.Location != "HQ-02" || gotAsset.PendingUserID != nil || gotAsset.PendingDepartmentID != nil || gotAsset.PendingLocation != "" {
		t.Fatalf("transferred asset=%#v", gotAsset)
	}
}

func TestWorkflowActionServiceWithTxUsesCallerOwnedTransaction(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := f.createWorkflow(t, "wf-action-caller-tx", model.WorkflowStatusPending, 1, 1, model.RoleITEngineer, model.FormData{"department_id": f.department})
	tx := f.db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	_, _, err := service.NewWorkflowActionService(f.db).HandleWithTx(context.Background(), tx, f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		_ = tx.Rollback().Error
		t.Fatalf("handle with caller transaction: %v", err)
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	var got model.WorkflowInstance
	if err := f.db.First(&got, "id = ?", wf.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.WorkflowStatusPending || got.CurrentStep != 1 {
		t.Fatalf("caller rollback did not own mutation: %#v", got)
	}
}

func TestWorkflowActionServiceAssetReceiveCorrectionMovesToReviewerWithoutCompleting(t *testing.T) {
	f := newWorkflowActionFixture(t)
	pendingUserID := f.actorID
	asset := model.ITAsset{
		ID: 7610, AssetNo: "WF-ACTION-7610", SN: "WF-ACTION-SN-7610", Category: model.CategoryPC,
		Name: "修正前名称", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept,
		PendingUserID: &pendingUserID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02", Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{
		ID: "wf-action-receive-correction", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: f.delegateID,
		FormData: model.FormData{
			"asset_id": asset.ID, "pending_user_id": pendingUserID, "pending_department": f.department,
			"pending_location": asset.PendingLocation, "department_id": f.department,
		},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(pendingUserID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "提交资产信息修正",
		FormData:        model.FormData{"asset_receive_correction": model.FormData{"name": "修正后名称", "memory_list": []string{"16GB", "16GB"}}},
		ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("submit asset receive correction: %v", err)
	}
	if result.Status != model.WorkflowStatusPending || result.CurrentStep != 3 {
		t.Fatalf("result=%#v, want pending reviewer step 3", result)
	}
	var gotWorkflow model.WorkflowInstance
	if err := f.db.First(&gotWorkflow, "id = ?", wf.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotWorkflow.TotalSteps != 3 || gotWorkflow.CurrentRole != model.RoleEmployee || workflowActionTestInt64(gotWorkflow.FormData["asset_receive_reviewer_user_id"]) != f.delegateID {
		t.Fatalf("correction review workflow=%#v", gotWorkflow)
	}
	correction, ok := gotWorkflow.FormData["asset_receive_correction"].(map[string]interface{})
	if !ok || correction["name"] != "修正后名称" || correction["memory"] != "16GB+16GB" {
		t.Fatalf("stored correction=%#v", gotWorkflow.FormData["asset_receive_correction"])
	}
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotAsset.Status != model.ITAssetStatusPendingAccept || gotAsset.Name != asset.Name || gotAsset.PendingUserID == nil {
		t.Fatalf("asset completed before reviewer approval: %#v", gotAsset)
	}
}

func TestWorkflowActionServiceAssetReceiveReviewerRejectsBackToConfirmation(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := model.WorkflowInstance{
		ID: "wf-action-receive-correction-reject", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
		BusinessID: 7611, CurrentStep: 3, CurrentRole: model.RoleEmployee, TotalSteps: 3,
		Status: model.WorkflowStatusPending, InitiatorID: f.actorID,
		FormData: model.FormData{
			"department_id": f.department, "asset_receive_reviewer_user_id": f.actorID,
			"asset_receive_correction":              model.FormData{"name": "错误名称"},
			"asset_receive_correction_submitted_by": f.delegateID,
			"asset_receive_correction_submitted_at": time.Now().UTC().Format(time.RFC3339),
		},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionReject, Comment: "修正信息不准确", ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("reject correction review: %v", err)
	}
	if result.Status != model.WorkflowStatusPending || result.CurrentStep != 2 {
		t.Fatalf("result=%#v, want pending confirmation step 2", result)
	}
	var got model.WorkflowInstance
	if err := f.db.First(&got, "id = ?", wf.ID).Error; err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"asset_receive_correction", "asset_receive_correction_submitted_by", "asset_receive_correction_submitted_at"} {
		if _, exists := got.FormData[key]; exists {
			t.Fatalf("rejected correction retained %s in %#v", key, got.FormData)
		}
	}
}

func TestWorkflowActionServiceAssetReceiveReviewerApprovesReviewedCorrection(t *testing.T) {
	f := newWorkflowActionFixture(t)
	pendingUserID := f.delegateID
	asset := model.ITAsset{
		ID: 7612, AssetNo: "WF-ACTION-7612", SN: "WF-ACTION-SN-7612", Category: model.CategoryPC,
		Name: "复核前名称", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept,
		PendingUserID: &pendingUserID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02", Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{
		ID: "wf-action-receive-correction-approve", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
		BusinessID: asset.ID, CurrentStep: 3, CurrentRole: model.RoleEmployee, TotalSteps: 3,
		Status: model.WorkflowStatusPending, InitiatorID: f.actorID,
		FormData: model.FormData{
			"asset_id": asset.ID, "pending_user_id": pendingUserID, "pending_department": f.department,
			"pending_location": asset.PendingLocation, "department_id": f.department,
			"asset_receive_reviewer_user_id": f.actorID,
			"asset_receive_correction":       model.FormData{"name": "待复核名称"},
		},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "确认修正",
		FormData:        model.FormData{"asset_receive_correction": model.FormData{"name": "复核后名称", "cpu": "Ultra 9"}},
		ResourceVersion: workflowActionResourceVersion(wf),
	})
	if err != nil {
		t.Fatalf("approve correction review: %v", err)
	}
	if result.Status != model.WorkflowStatusCompleted || result.CurrentStep != 3 {
		t.Fatalf("result=%#v, want completed reviewer step", result)
	}
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotAsset.Name != "复核后名称" || gotAsset.Specifications.CPU != "Ultra 9" || gotAsset.Status != model.ITAssetStatusInUse {
		t.Fatalf("reviewed asset=%#v", gotAsset)
	}
	var gotWorkflow model.WorkflowInstance
	if err := f.db.First(&gotWorkflow, "id = ?", wf.ID).Error; err != nil {
		t.Fatal(err)
	}
	if workflowActionTestInt64(gotWorkflow.FormData["asset_receive_correction_reviewed_by"]) != f.actorID || strings.TrimSpace(fmt.Sprint(gotWorkflow.FormData["asset_receive_correction_reviewed_at"])) == "" {
		t.Fatalf("review metadata missing from %#v", gotWorkflow.FormData)
	}
	var effectLog model.OperationLog
	if err := f.db.Where("target_id = ? AND op_type = ?", wf.ID, model.OpTypeAssetAccept).First(&effectLog).Error; err != nil {
		t.Fatalf("load asset-accept effect audit log: %v", err)
	}
}

func TestWorkflowActionServicePurchaseQuotaPreflightRunsBeforeMutation(t *testing.T) {
	f := newWorkflowActionFixture(t)
	wf := model.WorkflowInstance{
		ID: "wf-action-purchase-quota", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, TotalSteps: 5,
		Status: model.WorkflowStatusPending, InitiatorID: f.outsiderID,
		FormData: model.FormData{
			"department_id": f.department, "location": "HQ-01",
			"asset_list": []interface{}{
				map[string]interface{}{"quantity": 2},
				map[string]interface{}{"quantity": json.Number("3")},
			},
		},
	}
	if err := f.db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}
	checkedQuantity := 0
	serviceUnderTest := service.NewWorkflowActionService(f.db)
	serviceUnderTest.CheckAssetQuota = func(quantity int) error {
		checkedQuantity = quantity
		return errors.New("额度不足")
	}

	_, err := serviceUnderTest.Handle(context.Background(), f.actor(f.actorID, model.RoleAssetAdmin), service.WorkflowActionInput{
		WorkflowID: wf.ID, Action: model.StepActionApprove, Comment: "确认接收", ResourceVersion: workflowActionResourceVersion(wf),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
	if checkedQuantity != 5 {
		t.Fatalf("quota checked quantity=%d, want 5", checkedQuantity)
	}
	var steps int64
	if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", wf.ID).Count(&steps).Error; err != nil || steps != 0 {
		t.Fatalf("steps=%d err=%v, want no mutation", steps, err)
	}
}

func workflowActionTestInt64(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case json.Number:
		parsed, _ := typed.Int64()
		return parsed
	case string:
		var parsed int64
		_, _ = fmt.Sscan(typed, &parsed)
		return parsed
	default:
		return 0
	}
}

func TestNewPurchaseITConfirmationHasNoAssetSideEffects(t *testing.T) {
	for _, action := range []string{model.StepActionApprove, model.StepActionReject} {
		t.Run(action, func(t *testing.T) {
			f := newWorkflowActionFixture(t)
			wf := model.WorkflowInstance{ID: "wf-new-purchase-" + action, AssetType: model.AssetTypeIT, BusinessType: "new_purchase", BusinessID: 0, CurrentStep: 2, TotalSteps: 2, CurrentRole: model.RoleITEngineer, Status: model.WorkflowStatusPending, InitiatorID: f.outsiderID, FormData: model.FormData{"department_id": f.department, "description": "采购笔记本"}}
			if err := f.db.Create(&wf).Error; err != nil {
				t.Fatal(err)
			}
			_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleAssetAdmin), service.WorkflowActionInput{WorkflowID: wf.ID, Action: action, Comment: "处理", ResourceVersion: workflowActionResourceVersion(wf)})
			if err == nil {
				t.Fatal("asset admin must not confirm new purchase")
			}
			result, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{WorkflowID: wf.ID, Action: action, Comment: "IT已确认", ResourceVersion: workflowActionResourceVersion(wf)})
			if err != nil {
				t.Fatal(err)
			}
			want := model.WorkflowStatusCompleted
			if action == model.StepActionReject {
				want = model.WorkflowStatusRejected
			}
			if result.Status != want {
				t.Fatalf("status=%s want %s", result.Status, want)
			}
			var count int64
			if err := f.db.Model(&model.ITAsset{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("new purchase should not create assets: count=%d err=%v", count, err)
			}
			if err := f.db.Model(&model.ITAssetFlow{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("new purchase should not change existing asset specifications: count=%d err=%v", count, err)
			}
		})
	}
}
