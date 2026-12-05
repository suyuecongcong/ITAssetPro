package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"gorm.io/gorm"
)

func TestAssetActionServiceFixRound1ReturnPreviewContainsConfirmationContext(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6330, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	preview, err := service.NewAssetActionService(f.db).PreviewReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID})
	if err != nil {
		t.Fatalf("preview return: %v", err)
	}
	if preview.Summary["current_status"] != model.ITAssetStatusInUse {
		t.Fatalf("current_status=%#v", preview.Summary["current_status"])
	}
	user, ok := preview.Summary["responsible_user"].(map[string]any)
	if !ok || user["id"] != strconv.FormatInt(f.ownerID, 10) || user["username"] != "asset-action-owner" || user["name"] != "归还员工" {
		t.Fatalf("responsible_user=%#v", preview.Summary["responsible_user"])
	}
	workflow, ok := preview.Summary["workflow"].(map[string]any)
	if !ok || workflow["business_type"] != model.BusinessTypeReturn || workflow["pending_role"] != model.RoleITEngineer || workflow["total_steps"] != 2 {
		t.Fatalf("workflow=%#v", preview.Summary["workflow"])
	}
}

func TestAssetActionServiceFixRound1AssignPreviewDisclosesForcedRecall(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6331, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	preview, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
	})
	if err != nil {
		t.Fatalf("preview assign: %v", err)
	}
	if preview.Summary["current_status"] != model.ITAssetStatusInUse || preview.Summary["department_name"] != "终端组" || preview.Summary["forced_recall"] != true {
		t.Fatalf("summary=%#v", preview.Summary)
	}
}

func TestAssetActionServiceFixRound1AssignmentAuditKeepsLegacyDetail(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6332, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	var log model.OperationLog
	if err := f.db.First(&log, result.OperationLogID).Error; err != nil {
		t.Fatal(err)
	}
	var detail struct {
		ToDepartmentName        string `json:"to_department_name"`
		PreviousResponsibleUser *struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
			RealName string `json:"real_name"`
		} `json:"previous_responsible_user"`
	}
	if err := json.Unmarshal([]byte(log.Detail), &detail); err != nil {
		t.Fatalf("decode operation detail: %v", err)
	}
	if detail.ToDepartmentName != "终端组" || detail.PreviousResponsibleUser == nil || detail.PreviousResponsibleUser.ID != f.ownerID || detail.PreviousResponsibleUser.Username != "asset-action-owner" || detail.PreviousResponsibleUser.RealName != "归还员工" {
		t.Fatalf("legacy detail=%s", log.Detail)
	}
}

func TestAssetActionServiceFixRound1RejectsMissingReturnVersion(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6333, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	_, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID})
	requireActionAIError(t, err, service.AIErrorCodeInvalidArgument)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceFixRound1RejectsMissingAssignVersion(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6334, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
	})
	requireActionAIError(t, err, service.AIErrorCodeInvalidArgument)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceFixRound1LocksBeforeVersionComparison(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6335, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	callbackName := "test:stale_after_locked_asset_load"
	sawLock := false
	if err := f.db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "it_assets" {
			return
		}
		if _, ok := tx.Statement.Clauses["FOR"]; !ok {
			return
		}
		sawLock = true
		if loaded, ok := tx.Statement.Dest.(*model.ITAsset); ok {
			loaded.UpdatedAt = loaded.UpdatedAt.Add(time.Second)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

	tx := f.db.Begin()
	_, _, err := service.NewAssetActionService(f.db).RequestReturnWithTx(context.Background(), tx, f.ownerActor(), service.RequestAssetReturnInput{
		AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset),
	})
	_ = tx.Rollback().Error
	if !sawLock {
		t.Fatal("asset validation query did not carry a FOR UPDATE clause")
	}
	requireActionAIError(t, err, service.AIErrorCodeConflict)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceFixRound1MalformedPermissionConfigFailsClosed(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6336, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	if err := f.db.Create(&model.AppSetting{Key: "permission.assign_roles", Value: "{secret-malformed"}).Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
	})
	requireActionAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	encoded, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if strings.Contains(string(encoded), "secret-malformed") {
		t.Fatalf("public error leaked malformed config: %s", encoded)
	}
}

func TestAssetActionServiceFixRound1PermissionQueryErrorFailsClosed(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6337, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	callbackName := "test:fail_assign_permission_query"
	if err := f.db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == "app_settings" {
			tx.AddError(errors.New("secret permission database failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

	_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
	})
	requireActionAIError(t, err, service.AIErrorCodeDependencyBadGateway)
}

func TestAssetActionServiceFixRound1ScopeQueryErrorIsDependencyFailure(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6338, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	if err := f.db.Create(&model.UserDepartmentAssignment{UserID: f.targetID, DepartmentID: f.departmentID}).Error; err != nil {
		t.Fatal(err)
	}
	callbackName := "test:fail_target_scope_count"
	if err := f.db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == "user_department_assignments" {
			if _, ok := tx.Statement.Dest.(*int64); ok {
				tx.AddError(errors.New("secret scope database failure"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

	actor := f.managerActor()
	actor.DepartmentScopes = []int64{f.departmentID}
	_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), actor, service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, DepartmentID: &f.departmentID, Location: "HQ-Desk",
	})
	requireActionAIError(t, err, service.AIErrorCodeDependencyBadGateway)
}

func TestAssetActionServiceFixRound1DepartmentFallbackIsSorted(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6339, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	low, high := int64(6110), int64(6111)
	if err := f.db.Create(&[]model.Department{{ID: low, Name: "甲部门", Code: "AI-ACT-SORT-A"}, {ID: high, Name: "乙部门", Code: "AI-ACT-SORT-B"}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.User{}).Where("id = ?", f.targetID).Update("department_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Where("user_id = ?", f.targetID).Delete(&model.UserDepartmentAssignment{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&[]model.UserDepartmentAssignment{{UserID: f.targetID, DepartmentID: high}, {UserID: f.targetID, DepartmentID: low}}).Error; err != nil {
		t.Fatal(err)
	}
	actor := f.managerActor()
	actor.GlobalDepartmentScope = true

	for i := 0; i < 64; i++ {
		preview, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
		})
		if err != nil {
			t.Fatalf("preview assign: %v", err)
		}
		assertPreviewStringID(t, preview.NormalizedParams, "department_id", low)
	}
}

func TestAssetActionServiceFixRound1WithTxCallbacksRespectCallerCommit(t *testing.T) {
	t.Run("return callback dispatched after commit", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6340, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
		queued := 0
		serviceUnderTest := service.NewAssetActionService(f.db)
		serviceUnderTest.EnqueueNotification = func(func()) { queued++ }
		tx := f.db.Begin()
		_, callback, err := serviceUnderTest.RequestReturnWithTx(context.Background(), tx, f.ownerActor(), service.RequestAssetReturnInput{
			AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset),
		})
		if err != nil || callback == nil {
			t.Fatalf("with tx result: callback=%v err=%v", callback != nil, err)
		}
		if queued != 0 {
			t.Fatalf("notifications queued before caller commit=%d", queued)
		}
		if err := tx.Commit().Error; err != nil {
			t.Fatal(err)
		}
		if queued != 0 {
			t.Fatalf("notifications queued before after-commit callback=%d", queued)
		}
		callback()
		if queued != 1 {
			t.Fatalf("notifications queued after commit=%d, want 1", queued)
		}
	})

	t.Run("assign callback suppressed on rollback", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6341, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		queued := 0
		serviceUnderTest := service.NewAssetActionService(f.db)
		serviceUnderTest.EnqueueNotification = func(func()) { queued++ }
		tx := f.db.Begin()
		_, callback, err := serviceUnderTest.AssignWithTx(context.Background(), tx, f.managerActor(), service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
		})
		if err != nil || callback == nil {
			t.Fatalf("with tx result: callback=%v err=%v", callback != nil, err)
		}
		if err := tx.Rollback().Error; err != nil {
			t.Fatal(err)
		}
		_ = callback
		if queued != 0 {
			t.Fatalf("notifications queued for rolled-back transaction=%d", queued)
		}
		var got model.ITAsset
		if err := f.db.First(&got, asset.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.Status != model.ITAssetStatusIdle || got.PendingUserID != nil {
			t.Fatalf("rolled-back asset=%#v", got)
		}
	})
}

func TestAssetActionServiceFixRound1AssignmentFailureRollsBackInventoryAndWorkflow(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6342, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	plan := model.InventoryPlan{ID: 6343, Name: "分配回滚盘点", DueDate: time.Now().Add(24 * time.Hour), Status: model.InventoryPlanStatusRunning, CreatedByID: f.managerID}
	if err := f.db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	task := model.InventoryTask{ID: 6344, PlanID: plan.ID, AssetType: model.AssetTypeIT, AssetID: asset.ID, AssigneeID: f.ownerID, Status: model.InventoryTaskStatusPending, DueDate: plan.DueDate}
	if err := f.db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	callbackName := "test:fail_assignment_operation_log"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == "operation_logs" {
			tx.AddError(errors.New("forced assignment operation log failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Create().Remove(callbackName) })

	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	requireActionAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	var gotAsset model.ITAsset
	if err := f.db.First(&gotAsset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotAsset.Status != model.ITAssetStatusIdle || gotAsset.PendingUserID != nil {
		t.Fatalf("asset survived rollback=%#v", gotAsset)
	}
	var gotTask model.InventoryTask
	if err := f.db.First(&gotTask, task.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotTask.AssigneeID != f.ownerID {
		t.Fatalf("inventory assignee=%d, want rolled back %d", gotTask.AssigneeID, f.ownerID)
	}
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}
