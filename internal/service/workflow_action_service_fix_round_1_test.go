package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const returnApproveRolesSettingKeyForTest = "permission.return_approve_roles"

func createFixRoundReturn(t *testing.T, f *workflowActionFixture, suffix string, pendingAssignment bool) (model.WorkflowInstance, model.ITAsset) {
	t.Helper()
	ownerID := f.outsiderID
	requestedAt := time.Now().UTC()
	asset := model.ITAsset{
		ID: 7800 + int64(len(suffix)), AssetNo: "WF-FIX-RETURN-" + strings.ToUpper(suffix), SN: "WF-FIX-SN-" + strings.ToUpper(suffix),
		Category: model.CategoryPC, Name: "修复轮归还设备", Ownership: model.ITAssetOwnershipPublic,
		Status: model.ITAssetStatusPendingReturn, ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.department,
		ReturnRequestedByID: &ownerID, ReturnRequestedAt: &requestedAt, Location: "HQ-01",
	}
	if pendingAssignment {
		pendingUserID := f.actorID
		asset.PendingUserID = &pendingUserID
		asset.PendingDepartmentID = &f.department
		asset.PendingLocation = "HQ-02"
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatalf("create return asset: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-fix-return-" + suffix, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: ownerID,
		FormData: model.FormData{"asset_id": asset.ID, "department_id": f.department, "location": asset.Location},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatalf("create return workflow: %v", err)
	}
	return workflow, asset
}

func openFixRoundOtherDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "workflow-action-other.db") + "?_busy_timeout=5000"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatalf("open other database: %v", err)
	}
	if err := db.AutoMigrate(&model.AppSetting{}, &model.WorkflowTemplate{}); err != nil {
		t.Fatalf("migrate other database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestWorkflowActionServiceFixRound1ConfiguredReturnRoleUsesSuppliedDB(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow, _ := createFixRoundReturn(t, f, "custom-role", false)
	if err := f.db.Create(&model.AppSetting{Key: returnApproveRolesSettingKeyForTest, Value: `["purchase"]`}).Error; err != nil {
		t.Fatal(err)
	}
	otherDB := openFixRoundOtherDB(t)
	if err := otherDB.Create(&model.AppSetting{Key: returnApproveRolesSettingKeyForTest, Value: `["it_engineer"]`}).Error; err != nil {
		t.Fatal(err)
	}
	model.DB = otherDB
	model.InvalidateWorkflowTemplateCache("", "")
	t.Cleanup(func() {
		model.DB = f.db
		model.InvalidateWorkflowTemplateCache("", "")
	})

	_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), f.actor(f.actorID, model.RolePurchase), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"},
	})
	if err != nil {
		t.Fatalf("configured return approver from supplied DB was rejected: %v", err)
	}
	tx := f.db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	if updateErr := tx.Model(&model.AppSetting{}).Where("key = ?", returnApproveRolesSettingKeyForTest).Update("value", `["finance"]`).Error; updateErr != nil {
		t.Fatal(updateErr)
	}
	_, _, err = service.NewWorkflowActionService(f.db).HandleWithTx(context.Background(), tx, f.actor(f.actorID, model.RoleFinance), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"}, ResourceVersion: workflowActionResourceVersion(workflow),
	})
	if err != nil {
		t.Fatalf("configured return approver from supplied transaction was rejected: %v", err)
	}
}

func TestWorkflowActionServiceFixRound1ConfiguredReturnRolesDenyHardcodedRole(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow, _ := createFixRoundReturn(t, f, "deny-default", false)
	if err := f.db.Create(&model.AppSetting{Key: returnApproveRolesSettingKeyForTest, Value: `["purchase"]`}).Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"},
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeForbidden)
}

func TestWorkflowActionServiceFixRound1HandleWithTxRejectsPendingAssignment(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow, _ := createFixRoundReturn(t, f, "direct-tx", true)
	tx := f.db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()

	_, _, err := service.NewWorkflowActionService(f.db).HandleWithTx(context.Background(), tx, f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"},
		ResourceVersion: workflowActionResourceVersion(workflow),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
	var asset model.ITAsset
	if loadErr := tx.First(&asset, workflow.BusinessID).Error; loadErr != nil {
		t.Fatal(loadErr)
	}
	if asset.PendingUserID == nil || asset.Status != model.ITAssetStatusPendingReturn {
		t.Fatalf("pending assignment was cleared inside caller transaction: %#v", asset)
	}
}

func TestWorkflowActionServiceFixRound1HandleWithTxRevalidatesInterleavedPendingAssignment(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow, asset := createFixRoundReturn(t, f, "interleave", false)
	var injectionHits atomic.Int32
	callbackName := "workflow_fix_round_1_interleaved_pending"
	if err := f.db.Callback().Query().Before("gorm:query").Register(callbackName, func(db *gorm.DB) {
		if db.Statement == nil || db.Statement.Schema == nil || db.Statement.Schema.Table != "it_assets" || !injectionHits.CompareAndSwap(0, 1) {
			return
		}
		pendingUserID := f.actorID
		_ = db.Session(&gorm.Session{SkipHooks: true}).Model(&model.ITAsset{}).Where("id = ?", asset.ID).Updates(map[string]any{
			"pending_user_id": &pendingUserID, "pending_department_id": f.department, "pending_location": "HQ-Raced",
		}).Error
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

	tx := f.db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	_, _, err := service.NewWorkflowActionService(f.db).HandleWithTx(context.Background(), tx, f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"},
		ResourceVersion: workflowActionResourceVersion(workflow),
	})
	if injectionHits.Load() != 1 {
		t.Fatalf("interleaving injection hit count=%d, want 1", injectionHits.Load())
	}
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
}

func TestWorkflowActionServiceFixRound1PreviewChecksLinkedReturnState(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow, asset := createFixRoundReturn(t, f, "preview-state", false)
	if err := f.db.Model(&model.ITAsset{}).Where("id = ?", asset.ID).Updates(map[string]any{
		"status": model.ITAssetStatusInUse, "return_requested_by_id": nil,
	}).Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"},
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
	var got model.WorkflowInstance
	if err := f.db.First(&got, "id = ?", workflow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.WorkflowStatusPending {
		t.Fatalf("preview mutated stale workflow: %#v", got)
	}
}

func TestWorkflowActionServiceFixRound1PreviewRunsPurchaseQuota(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow := model.WorkflowInstance{
		ID: "wf-fix-preview-quota", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, TotalSteps: 5, Status: model.WorkflowStatusPending,
		InitiatorID: f.outsiderID, FormData: model.FormData{
			"department_id": f.department, "location": "HQ-01",
			"asset_list": []interface{}{map[string]interface{}{"quantity": 3}},
		},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	var checked atomic.Int32
	serviceUnderTest := service.NewWorkflowActionService(f.db)
	serviceUnderTest.CheckAssetQuota = func(quantity int) error {
		checked.Store(int32(quantity))
		return errors.New("injected quota rejection")
	}

	_, err := serviceUnderTest.Preview(context.Background(), f.actor(f.actorID, model.RoleAssetAdmin), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove,
	})
	if checked.Load() != 3 {
		t.Fatalf("preview quota quantity=%d, want 3", checked.Load())
	}
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
}

func TestWorkflowActionServiceFixRound1UsesSuppliedDBForWorkflowTemplate(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow := f.createWorkflow(t, "wf-fix-template-db", model.WorkflowStatusPending, 1, 2, "", model.FormData{"department_id": f.department})
	primaryTemplate := model.WorkflowTemplate{
		ID: 7811, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeWarrantyExpiring, Name: "主库模板", Enabled: true,
		Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleFinance, Name: "财务处理"}, {StepNo: 2, Role: model.RoleFinance, Name: "财务复核"}},
	}
	if err := f.db.Create(&primaryTemplate).Error; err != nil {
		t.Fatal(err)
	}
	otherDB := openFixRoundOtherDB(t)
	otherTemplate := primaryTemplate
	otherTemplate.ID = 7812
	otherTemplate.Name = "其他库模板"
	otherTemplate.Steps[0].Role = model.RolePurchase
	if err := otherDB.Create(&otherTemplate).Error; err != nil {
		t.Fatal(err)
	}
	model.DB = otherDB
	model.InvalidateWorkflowTemplateCache("", "")
	t.Cleanup(func() {
		model.DB = f.db
		model.InvalidateWorkflowTemplateCache("", "")
	})

	_, err := service.NewWorkflowActionService(f.db).Preview(context.Background(), f.actor(f.actorID, model.RoleFinance), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove,
	})
	if err != nil {
		t.Fatalf("supplied-DB workflow template role was not used: %v", err)
	}
}

func TestWorkflowActionServiceFixRound1AssetReceiveFlowFailureRollsBack(t *testing.T) {
	f := newWorkflowActionFixture(t)
	pendingUserID := f.actorID
	asset := model.ITAsset{
		ID: 7821, AssetNo: "WF-FIX-RECEIVE-FLOW", SN: "WF-FIX-RECEIVE-FLOW-SN", Category: model.CategoryPC,
		Name: "待领用设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept,
		PendingUserID: &pendingUserID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02", Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-fix-receive-flow", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: f.delegateID,
		FormData: model.FormData{"asset_id": asset.ID, "pending_user_id": pendingUserID, "pending_department": f.department, "pending_location": asset.PendingLocation, "department_id": f.department},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	var injectionHits atomic.Int32
	callbackName := "workflow_fix_round_1_receive_flow_failure"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callbackName, func(db *gorm.DB) {
		if db.Statement != nil && db.Statement.Schema != nil && db.Statement.Schema.Table == "it_asset_flows" {
			injectionHits.Add(1)
			db.AddError(errors.New("injected asset-receive flow failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Create().Remove(callbackName) })

	serviceUnderTest := service.NewWorkflowActionService(f.db)
	var enqueued atomic.Int32
	serviceUnderTest.EnqueueNotification = func(func()) { enqueued.Add(1) }
	_, err := serviceUnderTest.Handle(context.Background(), f.actor(pendingUserID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(workflow),
	})
	if injectionHits.Load() != 1 {
		t.Fatalf("asset-receive flow injection hit count=%d, want 1", injectionHits.Load())
	}
	requireWorkflowAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	if enqueued.Load() != 0 {
		t.Fatalf("notifications enqueued after rollback=%d, want 0", enqueued.Load())
	}
	requireFixRoundRollback(t, f.db, workflow.ID, asset.ID, model.ITAssetStatusPendingAccept)
}

func TestWorkflowActionServiceFixRound1SequenceFailureRollsBack(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow := model.WorkflowInstance{
		ID: "wf-fix-sequence", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, TotalSteps: 5, Status: model.WorkflowStatusPending,
		InitiatorID: f.outsiderID, FormData: model.FormData{
			"department_id": f.department, "location": "HQ-01",
			"asset_list": []interface{}{map[string]interface{}{"department_id": f.department, "category": model.CategoryPC, "name": "序列回滚设备", "quantity": 1, "price": 5000.0}},
		},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	var injectionHits atomic.Int32
	callbackName := "workflow_fix_round_1_sequence_failure"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callbackName, func(db *gorm.DB) {
		if db.Statement != nil && db.Statement.Schema != nil && db.Statement.Schema.Table == "app_settings" {
			injectionHits.Add(1)
			db.AddError(errors.New("injected purchase sequence failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Create().Remove(callbackName) })

	serviceUnderTest := service.NewWorkflowActionService(f.db)
	serviceUnderTest.CheckAssetQuota = func(int) error { return nil }
	_, err := serviceUnderTest.Handle(context.Background(), f.actor(f.actorID, model.RoleAssetAdmin), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(workflow),
		FormData: model.FormData{"asset_receive_details": []interface{}{map[string]interface{}{"sn": "WF-FIX-SEQUENCE-SN", "category": model.CategoryPC}}},
	})
	if injectionHits.Load() != 1 {
		t.Fatalf("sequence injection hit count=%d, want 1", injectionHits.Load())
	}
	requireWorkflowAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	var assetCount, stepCount, flowCount, sequenceCount, logCount int64
	if err := f.db.Model(&model.ITAsset{}).Where("name = ?", "序列回滚设备").Count(&assetCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&stepCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.ITAssetFlow{}).Count(&flowCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.AppSetting{}).Where("key LIKE ?", "asset_no_seq_%").Count(&sequenceCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.OperationLog{}).Where("target_id = ?", workflow.ID).Count(&logCount).Error; err != nil {
		t.Fatal(err)
	}
	if assetCount != 0 || stepCount != 0 || flowCount != 0 || sequenceCount != 0 || logCount != 0 {
		t.Fatalf("rollback counts asset=%d step=%d flow=%d sequence=%d log=%d, want all zero", assetCount, stepCount, flowCount, sequenceCount, logCount)
	}
	var got model.WorkflowInstance
	if err := f.db.First(&got, "id = ?", workflow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.WorkflowStatusPending || got.CurrentStep != 2 {
		t.Fatalf("workflow escaped rollback: %#v", got)
	}
}

func TestWorkflowActionServiceFixRound1PurchaseStepThreeSchedulesAssignmentAndWorkflowNotifications(t *testing.T) {
	f := newWorkflowActionFixture(t)
	if err := f.db.AutoMigrate(&model.AcceptanceCapitalizationPrint{}); err != nil {
		t.Fatal(err)
	}
	assignedUserID := f.outsiderID
	asset := model.ITAsset{
		ID: 7831, AssetNo: "WF-FIX-PURCHASE-NOTIFY", SN: "WF-FIX-PURCHASE-NOTIFY-SN", Category: model.CategoryPC,
		Name: "采购通知设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle,
		ResponsibleUserID: &assignedUserID, ResponsibleDepartmentID: &f.department, Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-fix-purchase-notify", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep: 3, CurrentRole: model.RoleITEngineer, TotalSteps: 5, Status: model.WorkflowStatusPending,
		InitiatorID: f.outsiderID, FormData: model.FormData{
			"department_id": f.department, "location": "HQ-01", "created_asset_ids": []string{fmt.Sprint(asset.ID)},
			"it_assign_details": []interface{}{map[string]interface{}{"sn": asset.SN}},
		},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	for stepNo, handlerID := range map[int]int64{1: f.outsiderID, 2: f.actorID} {
		handledAt := time.Now().UTC()
		step := model.WorkflowStep{ID: 78310 + int64(stepNo), InstanceID: workflow.ID, StepNo: stepNo, Role: model.RolePurchase, HandlerID: &handlerID, Action: model.StepActionApprove, HandledAt: &handledAt}
		if err := f.db.Create(&step).Error; err != nil {
			t.Fatal(err)
		}
	}
	serviceUnderTest := service.NewWorkflowActionService(f.db)
	var enqueued atomic.Int32
	notificationKinds := make([]string, 0, 2)
	serviceUnderTest.DeliverNotification = func(_ context.Context, notification service.WorkflowActionNotification) {
		notificationKinds = append(notificationKinds, notification.Kind)
	}
	serviceUnderTest.EnqueueNotification = func(fn func()) { enqueued.Add(1); fn() }
	_, err := serviceUnderTest.Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(workflow),
	})
	if err != nil {
		t.Fatalf("purchase step 3: %v", err)
	}
	if enqueued.Load() != 2 {
		t.Fatalf("post-commit notifications enqueued=%d, want asset assignment plus next workflow notification", enqueued.Load())
	}
	if fmt.Sprint(notificationKinds) != fmt.Sprint([]string{service.WorkflowActionNotificationAssetAssigned, service.WorkflowActionNotificationWorkflowAssigned}) {
		t.Fatalf("notification kinds=%v", notificationKinds)
	}
}

func TestWorkflowActionServiceFixRound1CompletionNotificationsRunAfterCommit(t *testing.T) {
	t.Run("purchase", func(t *testing.T) {
		f := newWorkflowActionFixture(t)
		asset := model.ITAsset{ID: 7835, AssetNo: "WF-FIX-PURCHASE-COMPLETE", SN: "WF-FIX-PURCHASE-COMPLETE-SN", Category: model.CategoryPC, Name: "采购完成设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle}
		if err := f.db.Create(&asset).Error; err != nil {
			t.Fatal(err)
		}
		workflow := model.WorkflowInstance{ID: "wf-fix-purchase-complete", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry, CurrentStep: 5, CurrentRole: model.RoleFinance, TotalSteps: 5, Status: model.WorkflowStatusPending, InitiatorID: f.outsiderID, FormData: model.FormData{"department_id": f.department, "created_asset_ids": []string{fmt.Sprint(asset.ID)}}}
		if err := f.db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		requireFixRoundCompletionNotification(t, f, workflow, f.actor(f.actorID, model.RoleFinance), service.WorkflowActionInput{WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"reimbursement_no": "BX-7835", "reimbursement_date": "2026-09-11", "reimbursement_amount": 5000, "contract_no": "HT-7835"}, ResourceVersion: workflowActionResourceVersion(workflow)}, service.WorkflowActionNotificationPurchaseCompleted)
	})
	t.Run("transfer", func(t *testing.T) {
		f := newWorkflowActionFixture(t)
		ownerID, targetID := f.outsiderID, f.actorID
		asset := model.ITAsset{ID: 7836, AssetNo: "WF-FIX-TRANSFER-COMPLETE", SN: "WF-FIX-TRANSFER-COMPLETE-SN", Category: model.CategoryPC, Name: "转移完成设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept, ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.otherDept, PendingUserID: &targetID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02"}
		if err := f.db.Create(&asset).Error; err != nil {
			t.Fatal(err)
		}
		workflow := model.WorkflowInstance{ID: "wf-fix-transfer-complete-notification", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeTransfer, BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: ownerID, FormData: model.FormData{"asset_id": asset.ID, "target_user_id": targetID, "target_department_id": f.department, "department_id": f.department, "location": "HQ-02"}}
		if err := f.db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		requireFixRoundCompletionNotification(t, f, workflow, f.actor(targetID, model.RoleEmployee), service.WorkflowActionInput{WorkflowID: workflow.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(workflow)}, service.WorkflowActionNotificationTransferCompleted)
	})
}

func TestWorkflowActionServiceFixRound1CompletionAuditUsesActorAndTerminalStatus(t *testing.T) {
	f := newWorkflowActionFixture(t)
	pendingUserID := f.actorID
	asset := model.ITAsset{
		ID: 7841, AssetNo: "WF-FIX-AUDIT", SN: "WF-FIX-AUDIT-SN", Category: model.CategoryPC, Name: "审计设备",
		Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept,
		PendingUserID: &pendingUserID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02", Location: "HQ-01",
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-fix-audit", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: f.delegateID,
		FormData: model.FormData{"asset_id": asset.ID, "pending_user_id": pendingUserID, "pending_department": f.department, "pending_location": asset.PendingLocation, "department_id": f.department},
	}
	if err := f.db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(pendingUserID, model.RoleEmployee), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(workflow),
	})
	if err != nil {
		t.Fatalf("complete asset receive: %v", err)
	}
	var log model.OperationLog
	if err := f.db.Where("target_id = ? AND op_type = ?", workflow.ID, model.OpTypeAssetAccept).First(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.UserID != pendingUserID || log.IP != "192.0.2.81" || log.UserAgent != "workflow-action-test" {
		t.Fatalf("effect log actor context is inaccurate: %#v", log)
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(log.Detail), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if detail["workflow_status"] != model.WorkflowStatusCompleted {
		t.Fatalf("effect workflow_status=%v detail=%s, want completed", detail["workflow_status"], log.Detail)
	}
}

func TestWorkflowActionServiceFixRound1ReturnAndTransferWriteDetailAudits(t *testing.T) {
	t.Run("return", func(t *testing.T) {
		f := newWorkflowActionFixture(t)
		workflow, _ := createFixRoundReturn(t, f, "detail-log", false)
		_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
			WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"}, ResourceVersion: workflowActionResourceVersion(workflow),
		})
		if err != nil {
			t.Fatal(err)
		}
		requireFixRoundDetailAudit(t, f.db, workflow.ID, model.OpTypeWorkflowHandle, "资产归还确认", f.actorID)
	})
	t.Run("transfer", func(t *testing.T) {
		f := newWorkflowActionFixture(t)
		ownerID := f.outsiderID
		targetID := f.actorID
		asset := model.ITAsset{ID: 7851, AssetNo: "WF-FIX-TRANSFER", SN: "WF-FIX-TRANSFER-SN", Category: model.CategoryPC, Name: "转移设备", Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusPendingAccept, ResponsibleUserID: &ownerID, ResponsibleDepartmentID: &f.otherDept, PendingUserID: &targetID, PendingDepartmentID: &f.department, PendingLocation: "HQ-02", Location: "Remote-01"}
		if err := f.db.Create(&asset).Error; err != nil {
			t.Fatal(err)
		}
		workflow := model.WorkflowInstance{ID: "wf-fix-transfer-detail", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeTransfer, BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: ownerID, FormData: model.FormData{"asset_id": asset.ID, "target_user_id": targetID, "target_department_id": f.department, "department_id": f.department, "location": "HQ-02"}}
		if err := f.db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(targetID, model.RoleEmployee), service.WorkflowActionInput{WorkflowID: workflow.ID, Action: model.StepActionApprove, ResourceVersion: workflowActionResourceVersion(workflow)})
		if err != nil {
			t.Fatal(err)
		}
		requireFixRoundDetailAudit(t, f.db, workflow.ID, model.OpTypeAssetTransfer, "资产转移完成", targetID)
	})
}

func TestWorkflowActionServiceFixRound1StaleReturnInvalidationWritesAudit(t *testing.T) {
	f := newWorkflowActionFixture(t)
	workflow, _ := createFixRoundReturn(t, f, "stale-audit", true)
	_, err := service.NewWorkflowActionService(f.db).Handle(context.Background(), f.actor(f.actorID, model.RoleITEngineer), service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove, FormData: model.FormData{"return_location": "HQ-Returns"}, ResourceVersion: workflowActionResourceVersion(workflow),
	})
	requireWorkflowAIError(t, err, service.AIErrorCodeInvalidArgument)
	var log model.OperationLog
	if err := f.db.Where("target_id = ? AND op_type = ?", workflow.ID, model.OpTypeWorkflowHandle).First(&log).Error; err != nil {
		t.Fatalf("load stale-return invalidation audit: %v", err)
	}
	if log.UserID != f.actorID || !strings.Contains(log.Description, "失效") || !strings.Contains(log.Detail, model.WorkflowStatusRejected) {
		t.Fatalf("stale-return audit=%#v", log)
	}
}

func requireFixRoundRollback(t *testing.T, db *gorm.DB, workflowID string, assetID int64, assetStatus string) {
	t.Helper()
	var workflow model.WorkflowInstance
	if err := db.First(&workflow, "id = ?", workflowID).Error; err != nil {
		t.Fatal(err)
	}
	var asset model.ITAsset
	if err := db.First(&asset, assetID).Error; err != nil {
		t.Fatal(err)
	}
	if workflow.Status != model.WorkflowStatusPending || workflow.CurrentStep != 2 || asset.Status != assetStatus {
		t.Fatalf("rollback state workflow=%#v asset=%#v", workflow, asset)
	}
	for name, query := range map[string]*gorm.DB{
		"steps": db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflowID),
		"flows": db.Model(&model.ITAssetFlow{}).Where("asset_id = ?", assetID),
		"logs":  db.Model(&model.OperationLog{}).Where("target_id = ?", workflowID),
	} {
		var count int64
		if err := query.Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%s count=%d err=%v, want 0", name, count, err)
		}
	}
}

func requireFixRoundDetailAudit(t *testing.T, db *gorm.DB, workflowID, opType, descriptionToken string, actorID int64) {
	t.Helper()
	var log model.OperationLog
	if err := db.Where("target_id = ? AND op_type = ? AND description LIKE ?", workflowID, opType, "%"+descriptionToken+"%").First(&log).Error; err != nil {
		t.Fatalf("load %s detail audit: %v", opType, err)
	}
	if log.UserID != actorID {
		t.Fatalf("detail audit actor=%d, want %d", log.UserID, actorID)
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(log.Detail), &detail); err != nil {
		t.Fatalf("decode detail audit: %v", err)
	}
	if detail["workflow_status"] != model.WorkflowStatusCompleted {
		t.Fatalf("detail audit workflow_status=%v detail=%s", detail["workflow_status"], log.Detail)
	}
}

func requireFixRoundCompletionNotification(t *testing.T, f *workflowActionFixture, workflow model.WorkflowInstance, actor service.ActorContext, input service.WorkflowActionInput, expectedKind string) {
	t.Helper()
	serviceUnderTest := service.NewWorkflowActionService(f.db)
	enqueued := 0
	delivered := make([]string, 0, 1)
	serviceUnderTest.EnqueueNotification = func(fn func()) { enqueued++; fn() }
	serviceUnderTest.DeliverNotification = func(_ context.Context, notification service.WorkflowActionNotification) {
		delivered = append(delivered, notification.Kind)
	}
	result, err := serviceUnderTest.Handle(context.Background(), actor, input)
	if err != nil {
		t.Fatalf("complete %s: %v", workflow.BusinessType, err)
	}
	if result.Status != model.WorkflowStatusCompleted {
		t.Fatalf("result=%#v", result)
	}
	if enqueued != 1 || fmt.Sprint(delivered) != fmt.Sprint([]string{expectedKind}) {
		t.Fatalf("completion notifications enqueued=%d delivered=%v want=%s", enqueued, delivered, expectedKind)
	}
}
