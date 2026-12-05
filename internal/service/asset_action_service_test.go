package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/handler"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type assetActionFixture struct {
	db              *gorm.DB
	departmentID    int64
	childDepartment int64
	otherDepartment int64
	ownerID         int64
	targetID        int64
	managerID       int64
	outsiderID      int64
}

func newAssetActionFixture(t *testing.T) *assetActionFixture {
	t.Helper()
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "asset-actions.db")+"?_busy_timeout=5000"), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AppSetting{},
		&model.Department{},
		&model.User{},
		&model.UserDepartmentAssignment{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ITAsset{},
		&model.ITAssetFlow{},
		&model.WorkflowTemplate{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.OperationLog{},
		&model.InventoryPlan{},
		&model.InventoryTask{},
		&model.WorkflowDelegation{},
		&model.GeneralItem{},
		&model.GeneralStockBatch{},
		&model.GeneralAssetUnit{},
		&model.GeneralAssetAllocation{},
	); err != nil {
		t.Fatalf("migrate asset action fixtures: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
	model.InvalidateDepartmentPathCache()
	t.Cleanup(func() {
		service.WaitNotifyIdle()
		model.InvalidateWorkflowTemplateCache("", "")
		model.InvalidateDepartmentPathCache()
		model.DB = previousDB
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})

	f := &assetActionFixture{
		db:              db,
		departmentID:    6101,
		childDepartment: 6102,
		otherDepartment: 6199,
		ownerID:         6201,
		targetID:        6202,
		managerID:       6203,
		outsiderID:      6299,
	}
	root := model.Department{ID: f.departmentID, Name: "研发中心", Code: "AI-ACT-ROOT"}
	child := model.Department{ID: f.childDepartment, Name: "终端组", Code: "AI-ACT-CHILD", ParentID: &root.ID}
	other := model.Department{ID: f.otherDepartment, Name: "外部部门", Code: "AI-ACT-OTHER"}
	if err := db.Create(&[]model.Department{root, child, other}).Error; err != nil {
		t.Fatalf("create departments: %v", err)
	}
	users := []model.User{
		{ID: f.ownerID, Username: "asset-action-owner", RealName: "归还员工", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.departmentID},
		{ID: f.targetID, Username: "asset-action-target", RealName: "领用员工", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.childDepartment},
		{ID: f.managerID, Username: "asset-action-manager", RealName: "资产管理员", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.departmentID},
		{ID: f.outsiderID, Username: "asset-action-outsider", RealName: "范围外员工", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &f.otherDepartment},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	assignments := []model.UserDepartmentAssignment{
		{UserID: f.ownerID, DepartmentID: f.departmentID},
		{UserID: f.ownerID, DepartmentID: f.childDepartment},
		{UserID: f.targetID, DepartmentID: f.childDepartment},
		{UserID: f.managerID, DepartmentID: f.departmentID},
		{UserID: f.outsiderID, DepartmentID: f.otherDepartment},
	}
	if err := db.Create(&assignments).Error; err != nil {
		t.Fatalf("create user department assignments: %v", err)
	}
	if err := db.Create(&model.DepartmentRoleAssignment{
		DepartmentID: f.departmentID,
		UserID:       f.managerID,
		Role:         model.RoleAssetAdmin,
	}).Error; err != nil {
		t.Fatalf("create manager role: %v", err)
	}
	templates := []model.WorkflowTemplate{
		{
			AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn, Name: "IT资产归还流程", Enabled: true,
			Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleEmployee, Name: "员工发起"}, {StepNo: 2, Role: model.RoleITEngineer, Name: "IT确认"}},
		},
		{
			AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive, Name: "IT资产领用流程", Enabled: true,
			Steps: model.WorkflowTemplateSteps{{StepNo: 1, Role: model.RoleAssetAdmin, Name: "管理员分配"}, {StepNo: 2, Role: model.RoleEmployee, Name: "员工确认"}},
		},
	}
	if err := db.Create(&templates).Error; err != nil {
		t.Fatalf("create workflow templates: %v", err)
	}
	model.InvalidateWorkflowTemplateCache("", "")
	return f
}

func (f *assetActionFixture) ownerActor() service.ActorContext {
	return service.ActorContext{
		UserID: f.ownerID, SessionID: 701, EffectiveRoles: []string{model.RoleEmployee},
		DepartmentScopes: []int64{f.departmentID, f.childDepartment}, RequestID: "return-request-701",
		AuthenticatedAt: time.Now().UTC(), ClientIP: "192.0.2.71", UserAgent: "asset-action-test",
	}
}

func (f *assetActionFixture) managerActor() service.ActorContext {
	return service.ActorContext{
		UserID: f.managerID, SessionID: 702, EffectiveRoles: []string{model.RoleAssetAdmin},
		DepartmentScopes: []int64{f.departmentID, f.childDepartment},
		LocationScopes:   []model.LocationAccessScope{{Name: "HQ"}}, RequestID: "assign-request-702",
		AuthenticatedAt: time.Now().UTC(), ClientIP: "192.0.2.72", UserAgent: "asset-action-test",
	}
}

func (f *assetActionFixture) createAsset(t *testing.T, id int64, status string, ownerID, departmentID *int64, location string) model.ITAsset {
	t.Helper()
	asset := model.ITAsset{
		ID: id, AssetNo: fmt.Sprintf("AI-ACT-%d", id), SN: fmt.Sprintf("AI-ACT-SN-%d", id),
		Category: model.CategoryPC, Name: fmt.Sprintf("测试设备%d", id), Ownership: model.ITAssetOwnershipPublic,
		Status: status, ResponsibleUserID: ownerID, ResponsibleDepartmentID: departmentID, Location: location,
	}
	if err := f.db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}
	return asset
}

func assetActionResourceVersion(asset model.ITAsset) string {
	return fmt.Sprintf("%d:%s", asset.ID, asset.UpdatedAt.UTC().Format(time.RFC3339Nano))
}

func requireActionAIError(t *testing.T, err error, code string) {
	t.Helper()
	var aiErr *service.AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("error %T = %v, want *service.AIError", err, err)
	}
	if aiErr.Code != code {
		t.Fatalf("AI error code=%q, want %q (error=%v)", aiErr.Code, code, err)
	}
}

func assertPreviewStringID(t *testing.T, values map[string]any, key string, want int64) {
	t.Helper()
	got, ok := values[key].(string)
	if !ok || got != strconv.FormatInt(want, 10) {
		t.Fatalf("%s=%#v, want string %q", key, values[key], strconv.FormatInt(want, 10))
	}
}

func requireCounts(t *testing.T, db *gorm.DB, assetID int64, flows, workflows, steps, logs int64) {
	t.Helper()
	checks := []struct {
		name  string
		model any
		where string
		args  []any
		want  int64
	}{
		{"flows", &model.ITAssetFlow{}, "asset_id = ?", []any{assetID}, flows},
		{"workflows", &model.WorkflowInstance{}, "business_id = ?", []any{assetID}, workflows},
		{"steps", &model.WorkflowStep{}, "instance_id IN (SELECT id FROM workflow_instances WHERE business_id = ?)", []any{assetID}, steps},
		{"logs", &model.OperationLog{}, "detail LIKE ?", []any{"%\"asset_id\":" + strconv.FormatInt(assetID, 10) + "%"}, logs},
	}
	for _, check := range checks {
		var got int64
		if err := db.Model(check.model).Where(check.where, check.args...).Count(&got).Error; err != nil {
			t.Fatalf("count %s: %v", check.name, err)
		}
		if got != check.want {
			t.Fatalf("%s count=%d, want %d", check.name, got, check.want)
		}
	}
}

func TestAssetActionServiceRequestReturnCreatesAtomicWorkflow(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6301, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ-Room-1")

	result, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{
		AssetID: asset.ID, Remark: "  主动归还  ", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("request return: %v", err)
	}
	if result.AssetID != asset.ID || result.AssetNo != asset.AssetNo || result.WorkflowID == "" || result.NewStatus != model.ITAssetStatusPendingReturn || result.OperationLogID <= 0 {
		t.Fatalf("result=%#v", result)
	}
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.ReturnRequestedByID == nil || *got.ReturnRequestedByID != f.ownerID || got.ReturnRequestRemark != "主动归还" {
		t.Fatalf("return state=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 1, 1, 1, 1)
}

func TestAssetActionServiceAssignCreatesReceiveWorkflow(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6302, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ-Store")

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "  HQ-Desk-9  ", Ownership: model.ITAssetOwnershipPersonal, Remark: "  新员工设备  ", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	if result.WorkflowID == "" || result.NewStatus != model.ITAssetStatusPendingAccept || result.ForcedRecall || result.OperationLogID <= 0 {
		t.Fatalf("result=%#v", result)
	}
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.PendingUserID == nil || *got.PendingUserID != f.targetID || got.PendingDepartmentID == nil || *got.PendingDepartmentID != f.childDepartment || got.PendingLocation != "HQ-Desk-9" || got.Ownership != model.ITAssetOwnershipPersonal {
		t.Fatalf("assigned state=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 1, 1, 1, 1)
}

func TestAssetActionServiceHandlerAndDirectReturnHaveParity(t *testing.T) {
	f := newAssetActionFixture(t)
	directAsset := f.createAsset(t, 6303, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ-A")
	handlerAsset := f.createAsset(t, 6304, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ-B")

	if _, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: directAsset.ID, Remark: " parity ", ResourceVersion: assetActionResourceVersion(directAsset)}); err != nil {
		t.Fatalf("direct return: %v", err)
	}
	body, _ := json.Marshal(map[string]any{"remark": " parity "})
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(handlerAsset.ID, 10)}}
	c.Set("user_id", f.ownerID)
	c.Set("role", model.RoleEmployee)
	c.Set("roles", []string{model.RoleEmployee})
	c.Request = httptest.NewRequest(http.MethodPost, "/api/assets/"+strconv.FormatInt(handlerAsset.ID, 10)+"/request-return", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("X-Request-ID", "handler-parity")
	handler.NewAssetHandler().RequestReturn(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("handler status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	var directGot, handlerGot model.ITAsset
	if err := f.db.First(&directGot, directAsset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.First(&handlerGot, handlerAsset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if directGot.Status != handlerGot.Status || directGot.ReturnRequestRemark != handlerGot.ReturnRequestRemark || directGot.ReturnRequestedByID == nil || handlerGot.ReturnRequestedByID == nil {
		t.Fatalf("direct=%#v handler=%#v", directGot, handlerGot)
	}
	requireCounts(t, f.db, directAsset.ID, 1, 1, 1, 1)
	requireCounts(t, f.db, handlerAsset.ID, 1, 1, 1, 1)
}

func TestAssetActionServiceNormalizesEmptyReturnRemark(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6305, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	preview, err := service.NewAssetActionService(f.db).PreviewReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, Remark: " \t\n "})
	if err != nil {
		t.Fatalf("preview return: %v", err)
	}
	if got, ok := preview.NormalizedParams["remark"].(string); !ok || got != "" {
		t.Fatalf("normalized remark=%#v", preview.NormalizedParams["remark"])
	}
}

func TestAssetActionServiceReturnDepartmentPrecedence(t *testing.T) {
	f := newAssetActionFixture(t)
	serviceUnderTest := service.NewAssetActionService(f.db)
	explicitAsset := f.createAsset(t, 6306, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	assetFallback := f.createAsset(t, 6307, model.ITAssetStatusInUse, &f.ownerID, &f.childDepartment, "HQ")
	userFallback := f.createAsset(t, 6308, model.ITAssetStatusInUse, &f.ownerID, nil, "HQ")

	cases := []struct {
		name  string
		asset model.ITAsset
		input *int64
		want  int64
	}{
		{"explicit valid department wins", explicitAsset, &f.childDepartment, f.childDepartment},
		{"asset department fallback", assetFallback, nil, f.childDepartment},
		{"user main department fallback", userFallback, nil, f.departmentID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			preview, err := serviceUnderTest.PreviewReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: tc.asset.ID, DepartmentID: tc.input})
			if err != nil {
				t.Fatalf("preview return: %v", err)
			}
			if got, ok := preview.NormalizedParams["department_id"].(string); !ok || got != strconv.FormatInt(tc.want, 10) {
				t.Fatalf("department_id=%#v, want string %q", preview.NormalizedParams["department_id"], strconv.FormatInt(tc.want, 10))
			}
		})
	}
}

func TestAssetActionServiceReusesPendingReceiveWorkflow(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6309, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ-Store")
	existing := model.WorkflowInstance{
		ID: "wf-ai-action-existing", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: f.managerID, FormData: model.FormData{"old": "value"},
	}
	if err := f.db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk-10", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	if result.WorkflowID != existing.ID {
		t.Fatalf("workflow=%q, want reused %q", result.WorkflowID, existing.ID)
	}
	var count int64
	if err := f.db.Model(&model.WorkflowInstance{}).Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeAssetReceive, asset.ID, model.WorkflowStatusPending).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("pending receive workflows=%d, want 1", count)
	}
}

func TestAssetActionServiceRejectsNonOwnerReturn(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6310, model.ITAssetStatusInUse, &f.targetID, &f.childDepartment, "HQ")

	_, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset)})
	requireActionAIError(t, err, service.AIErrorCodeForbidden)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceRejectsReturnWhenNotInUse(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6311, model.ITAssetStatusIdle, &f.ownerID, &f.departmentID, "HQ")

	_, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset)})
	requireActionAIError(t, err, service.AIErrorCodeConflict)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceDisabledReturnTemplateIsAtomic(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6312, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	if err := f.db.Model(&model.WorkflowTemplate{}).Where("business_type = ?", model.BusinessTypeReturn).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	model.InvalidateWorkflowTemplateCache(model.AssetTypeIT, model.BusinessTypeReturn)

	_, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset)})
	requireActionAIError(t, err, service.AIErrorCodeConflict)
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusInUse || got.ReturnRequestedByID != nil {
		t.Fatalf("asset partially mutated=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceDisabledReceiveTemplateIsAtomic(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6313, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	if err := f.db.Model(&model.WorkflowTemplate{}).Where("business_type = ?", model.BusinessTypeAssetReceive).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	model.InvalidateWorkflowTemplateCache(model.AssetTypeIT, model.BusinessTypeAssetReceive)

	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	requireActionAIError(t, err, service.AIErrorCodeConflict)
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusIdle || got.PendingUserID != nil {
		t.Fatalf("asset partially mutated=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceRejectsTargetOutsideDepartmentScope(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6314, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.outsiderID, DepartmentID: &f.otherDepartment, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	requireActionAIError(t, err, service.AIErrorCodeForbidden)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceRejectsTargetOutsideLocationScope(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6315, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
	actor := f.managerActor()
	actor.GlobalDepartmentScope = true

	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), actor, service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "Remote-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	requireActionAIError(t, err, service.AIErrorCodeForbidden)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceDatabaseFailureRollsBackAllReturnWrites(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6316, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	callbackName := "test:fail_asset_action_operation_log"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "operation_logs" {
			tx.AddError(errors.New("forced operation log failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Create().Remove(callbackName) })

	_, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset)})
	requireActionAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusInUse || got.ReturnRequestedByID != nil {
		t.Fatalf("asset survived rollback in mutated state=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServicePreviewDoesNotMutateAndCarriesVersion(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6317, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	preview, err := service.NewAssetActionService(f.db).PreviewReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, Remark: " preview "})
	if err != nil {
		t.Fatalf("preview return: %v", err)
	}
	if preview.Action != "asset.return.request" || preview.ResourceType != "it_asset" || preview.ResourceID != strconv.FormatInt(asset.ID, 10) || strings.TrimSpace(preview.ResourceVersion) == "" {
		t.Fatalf("preview=%#v", preview)
	}
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusInUse || got.ReturnRequestedByID != nil {
		t.Fatalf("preview mutated asset=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServicePreviewUsesStringChatIDs(t *testing.T) {
	f := newAssetActionFixture(t)
	returnAsset := f.createAsset(t, 6320, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	assignAsset := f.createAsset(t, 6321, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ-Store")
	serviceUnderTest := service.NewAssetActionService(f.db)

	returnPreview, err := serviceUnderTest.PreviewReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: returnAsset.ID})
	if err != nil {
		t.Fatalf("preview return: %v", err)
	}
	assertPreviewStringID(t, returnPreview.NormalizedParams, "asset_id", returnAsset.ID)
	assertPreviewStringID(t, returnPreview.NormalizedParams, "department_id", f.departmentID)
	assertPreviewStringID(t, returnPreview.Summary, "department_id", f.departmentID)

	assignPreview, err := serviceUnderTest.PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: assignAsset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
	})
	if err != nil {
		t.Fatalf("preview assign: %v", err)
	}
	assertPreviewStringID(t, assignPreview.NormalizedParams, "asset_id", assignAsset.ID)
	assertPreviewStringID(t, assignPreview.NormalizedParams, "target_user_id", f.targetID)
	assertPreviewStringID(t, assignPreview.NormalizedParams, "department_id", f.childDepartment)
	assertPreviewStringID(t, assignPreview.Summary, "target_user_id", f.targetID)
	assertPreviewStringID(t, assignPreview.Summary, "department_id", f.childDepartment)
}

func TestAssetActionServiceRejectsStaleResourceVersion(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6318, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	serviceUnderTest := service.NewAssetActionService(f.db)
	preview, err := serviceUnderTest.PreviewReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID})
	if err != nil {
		t.Fatalf("preview return: %v", err)
	}
	if updateErr := f.db.Model(&model.ITAsset{}).Where("id = ?", asset.ID).Update("location", "HQ-Changed").Error; updateErr != nil {
		t.Fatal(updateErr)
	}

	_, err = serviceUnderTest.RequestReturn(context.Background(), f.ownerActor(), service.RequestAssetReturnInput{AssetID: asset.ID, ResourceVersion: preview.ResourceVersion})
	requireActionAIError(t, err, service.AIErrorCodeConflict)
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}

func TestAssetActionServiceOperationLogUsesActorMetadata(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6319, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")
	actor := f.ownerActor()

	result, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), actor, service.RequestAssetReturnInput{AssetID: asset.ID, ResourceVersion: assetActionResourceVersion(asset)})
	if err != nil {
		t.Fatalf("request return: %v", err)
	}
	var log model.OperationLog
	if err := f.db.First(&log, result.OperationLogID).Error; err != nil {
		t.Fatal(err)
	}
	if log.UserID != actor.UserID || log.UserRole != model.RoleEmployee || log.IP != actor.ClientIP || log.UserAgent != actor.UserAgent || !strings.Contains(log.Detail, actor.RequestID) {
		t.Fatalf("operation log=%#v", log)
	}
}

func TestAssetActionServiceRejectsDepartedAssignmentTarget(t *testing.T) {
	f := newAssetActionFixture(t)
	now := time.Now()
	if err := f.db.Model(&model.User{}).Where("id = ?", f.targetID).Update("wecom_departed_at", now).Error; err != nil {
		t.Fatal(err)
	}
	asset := f.createAsset(t, 6399, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ-Store")
	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk-9", ResourceVersion: assetActionResourceVersion(asset)})
	if err == nil || !strings.Contains(err.Error(), "离职") {
		t.Fatalf("assignment to departed user error=%v", err)
	}
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.PendingUserID != nil || got.Status != model.ITAssetStatusIdle {
		t.Fatalf("asset changed: %#v", got)
	}
}

func TestAssetActionServiceManagerStartsDepartedOwnerRecovery(t *testing.T) {
	for _, tc := range []struct {
		name              string
		departed, inScope bool
		wantAllowed       bool
	}{
		{"departed employee within scope", true, true, true},
		{"employed employee cannot be impersonated", false, true, false},
		{"departed employee outside scope", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAssetActionFixture(t)
			if tc.departed {
				if err := f.db.Model(&model.User{}).Where("id = ?", f.ownerID).Update("wecom_departed_at", time.Now()).Error; err != nil {
					t.Fatal(err)
				}
			}
			asset := f.createAsset(t, 6388, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ-Desk-9")
			actor := f.managerActor()
			if !tc.inScope {
				actor.DepartmentScopes = []int64{f.otherDepartment}
				actor.LocationScopes = []model.LocationAccessScope{{Name: "OTHER"}}
			}
			result, err := service.NewAssetActionService(f.db).RequestReturn(context.Background(), actor, service.RequestAssetReturnInput{AssetID: asset.ID, Remark: "离职设备回收", ResourceVersion: assetActionResourceVersion(asset)})
			if (err == nil) != tc.wantAllowed {
				t.Fatalf("recovery allowed=%v error=%v", tc.wantAllowed, err)
			}
			if !tc.wantAllowed {
				return
			}
			var got model.ITAsset
			if err := f.db.First(&got, asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.Status != model.ITAssetStatusPendingReturn || got.ReturnRequestedByID == nil || *got.ReturnRequestedByID != f.ownerID {
				t.Fatalf("recovery state=%#v", got)
			}
			var workflow model.WorkflowInstance
			if err := f.db.First(&workflow, "id = ?", result.WorkflowID).Error; err != nil {
				t.Fatal(err)
			}
			if workflow.InitiatorID != f.ownerID {
				t.Fatal("return workflow must remain associated with the equipment owner")
			}
			var step model.WorkflowStep
			if err := f.db.First(&step, "instance_id = ?", workflow.ID).Error; err != nil {
				t.Fatal(err)
			}
			if step.HandlerID == nil || *step.HandlerID != actor.UserID {
				t.Fatal("actual manager not recorded as operator")
			}
		})
	}
}
