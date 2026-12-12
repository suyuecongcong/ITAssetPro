package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"
	"ITAssetPro/web"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withWorkflowHandlerTemplateTestDB(t *testing.T) {
	t.Helper()
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "workflow-handler-template.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(&model.WorkflowTemplate{}); err != nil {
		t.Fatalf("migrate workflow templates: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
}

func withAssetLifecycleTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := t.TempDir() + "/asset_lifecycle.db"
	db, err := gorm.Open(sqlite.Open(dbPath+"?_busy_timeout=5000"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		service.WaitNotifyIdle()
		model.InvalidateWorkflowTemplateCache("", "")
		model.InvalidateDepartmentPathCache()
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := model.PrepareDatabaseSchema(db, true); err != nil {
		t.Fatalf("prepare lifecycle test schema: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
	if err := model.EnsureWorkflowTemplateDefaults(); err != nil {
		t.Fatalf("seed templates: %v", err)
	}
	return db
}

func lifecycleUser(id int64, username, role string, deptID int64) model.User {
	return model.User{ID: id, Username: username, RealName: username, Role: role, Status: model.UserStatusActive, DepartmentID: &deptID}
}

func approveWorkflowStep(t *testing.T, workflowID string, userID int64, role string, formData map[string]interface{}) {
	t.Helper()
	ensureWorkflowTestRoleAssignment(t, model.DB, userID, role)
	payload := map[string]interface{}{
		"action":    model.StepActionApprove,
		"comment":   "测试审批通过",
		"form_data": formData,
	}
	body, _ := json.Marshal(payload)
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
	if rec.Code != http.StatusOK {
		t.Fatalf("approve workflow %s as %s failed: status=%d body=%s", workflowID, role, rec.Code, rec.Body.String())
	}
}

func ensureWorkflowTestRoleAssignment(t *testing.T, db *gorm.DB, userID int64, role string) {
	t.Helper()
	if db == nil || userID <= 0 || role == "" || role == model.RoleEmployee || role == model.RoleAdmin {
		return
	}
	var user model.User
	if err := db.Select("id", "department_id").First(&user, userID).Error; err != nil {
		t.Fatalf("load workflow actor %d for role assignment: %v", userID, err)
	}
	if user.DepartmentID == nil || *user.DepartmentID <= 0 {
		t.Fatalf("workflow actor %d has no department for role %s", userID, role)
	}
	assignment := model.DepartmentRoleAssignment{DepartmentID: *user.DepartmentID, UserID: userID, Role: role}
	if err := db.Where("department_id = ? AND user_id = ? AND role = ?", assignment.DepartmentID, assignment.UserID, assignment.Role).FirstOrCreate(&assignment).Error; err != nil {
		t.Fatalf("create workflow actor role assignment: %v", err)
	}
}

func handleWorkflowStepForTest(workflowID string, userID int64, role string, formData map[string]interface{}) *httptest.ResponseRecorder {
	payload := map[string]interface{}{
		"action":    model.StepActionApprove,
		"comment":   "测试审批通过",
		"form_data": formData,
	}
	body, _ := json.Marshal(payload)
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

func executeWorkflowActionServiceForTest(t *testing.T, db *gorm.DB, workflow *model.WorkflowInstance, userID int64, role string, formData map[string]interface{}) error {
	t.Helper()
	if workflow == nil {
		_, err := service.NewWorkflowActionService(db).HandleTrustedHTTP(context.Background(), service.ActorContext{
			UserID: userID, EffectiveRoles: []string{role}, AuthenticatedAt: time.Now().UTC(),
		}, service.WorkflowActionInput{Action: model.StepActionApprove, FormData: model.FormData(formData)})
		return err
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.AppSetting{},
		&model.WorkflowTemplate{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowDelegation{},
		&model.OperationLog{},
	); err != nil {
		t.Fatalf("migrate workflow action test tables: %v", err)
	}
	var actorUser model.User
	if err := db.First(&actorUser, userID).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		actorUser = model.User{
			ID: userID, Username: fmt.Sprintf("workflow_action_actor_%d", userID),
			RealName: "流程处理测试用户", Role: role, Status: model.UserStatusActive,
		}
		if operationErr := db.Create(&actorUser).Error; operationErr != nil {
			t.Fatalf("create workflow action test actor: %v", operationErr)
		}
	} else if err != nil {
		t.Fatalf("load workflow action test actor: %v", err)
	}
	if workflow.Status == "" || workflow.Status == model.WorkflowStatusCompleted {
		workflow.Status = model.WorkflowStatusPending
	}
	if workflow.CurrentStep <= 0 {
		workflow.CurrentStep = 1
	}
	if workflow.TotalSteps < workflow.CurrentStep {
		workflow.TotalSteps = workflow.CurrentStep
	}
	if strings.TrimSpace(workflow.CurrentRole) == "" {
		workflow.CurrentRole = role
	}
	if err := db.Save(workflow).Error; err != nil {
		t.Fatalf("save workflow action fixture: %v", err)
	}
	actionService := service.NewWorkflowActionService(db)
	actionService.CheckAssetQuota = func(int) error { return nil }
	_, err := actionService.HandleTrustedHTTP(context.Background(), service.ActorContext{
		UserID: userID, SessionID: 1, EffectiveRoles: []string{role},
		GlobalDepartmentScope: true, GlobalLocationScope: true,
		AuthenticatedAt: time.Now().UTC(), RequestID: "workflow-action-test",
	}, service.WorkflowActionInput{
		WorkflowID: workflow.ID, Action: model.StepActionApprove,
		Comment: "测试审批通过", FormData: model.FormData(formData),
	})
	return err
}

func TestHandleStepRejectBlankReasonUsesWorkflowActionValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const (
		departmentID = int64(2180)
		actorID      = int64(2181)
	)
	actor := lifecycleUser(actorID, "workflow_blank_reject", model.RoleITEngineer, departmentID)
	createLifecycleDeptAndUsers(t, db, departmentID, "空白驳回测试部", actor)
	ensureWorkflowTestRoleAssignment(t, db, actorID, model.RoleITEngineer)
	workflow := model.WorkflowInstance{
		ID: "wf-handler-blank-reject", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypeWarrantyExpiring, BusinessID: 2182,
		CurrentStep: 1, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: actorID,
		FormData: model.FormData{"department_id": departmentID},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"action":"reject","comment":"  \t  ","form_data":{}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/workflow/"+workflow.ID+"/handle", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: workflow.ID}}
	c.Set("user_id", actorID)
	c.Set("role", model.RoleITEngineer)
	c.Set("roles", []string{model.RoleITEngineer})

	NewWorkflowHandler().HandleStep(c)

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "拒绝理由") {
		t.Fatalf("status=%d body=%s, want blank-reason validation", rec.Code, rec.Body.String())
	}
	var got model.WorkflowInstance
	if err := db.First(&got, "id = ?", workflow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.WorkflowStatusPending || got.CurrentStep != 1 {
		t.Fatalf("workflow mutated after blank reject: %#v", got)
	}
	var steps int64
	if err := db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error; err != nil || steps != 0 {
		t.Fatalf("steps=%d err=%v, want 0", steps, err)
	}
}

func TestHandleStepUsesWorkflowActionServiceTransaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const (
		departmentID = int64(2183)
		actorID      = int64(2184)
	)
	actor := lifecycleUser(actorID, "workflow_service_transaction", model.RoleITEngineer, departmentID)
	createLifecycleDeptAndUsers(t, db, departmentID, "服务事务测试部", actor)
	ensureWorkflowTestRoleAssignment(t, db, actorID, model.RoleITEngineer)
	workflow := model.WorkflowInstance{
		ID: "wf-handler-service-transaction", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypeWarrantyExpiring, BusinessID: 2185,
		CurrentStep: 1, CurrentRole: model.RoleITEngineer, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: actorID,
		FormData: model.FormData{"department_id": departmentID},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TRIGGER fail_handler_workflow_log BEFORE INSERT ON operation_logs BEGIN SELECT RAISE(ABORT, 'injected handler operation log failure'); END;`).Error; err != nil {
		t.Fatal(err)
	}

	rec := handleWorkflowStepForTest(workflow.ID, actorID, model.RoleITEngineer, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s, want service persistence failure", rec.Code, rec.Body.String())
	}
	var got model.WorkflowInstance
	if err := db.First(&got, "id = ?", workflow.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.WorkflowStatusPending || got.CurrentStep != 1 {
		t.Fatalf("workflow escaped service rollback: %#v", got)
	}
	var steps int64
	if err := db.Model(&model.WorkflowStep{}).Where("instance_id = ?", workflow.ID).Count(&steps).Error; err != nil || steps != 0 {
		t.Fatalf("steps=%d err=%v, want rollback", steps, err)
	}
}

func TestHandleStepPurchaseReceivePreservesCreatedAssetIDsResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const (
		departmentID = int64(2186)
		actorID      = int64(2187)
	)
	actor := lifecycleUser(actorID, "workflow_purchase_receive", model.RoleAssetAdmin, departmentID)
	createLifecycleDeptAndUsers(t, db, departmentID, "采购接收响应测试部", actor)
	ensureWorkflowTestRoleAssignment(t, db, actorID, model.RoleAssetAdmin)
	workflow := model.WorkflowInstance{
		ID: "wf-handler-purchase-receive-response", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, TotalSteps: 5,
		Status: model.WorkflowStatusPending, InitiatorID: actorID,
		FormData: model.FormData{
			"department_id": departmentID,
			"asset_list": []interface{}{
				map[string]interface{}{"department_id": departmentID, "category": model.CategoryPC, "name": "响应契约设备", "quantity": 1, "price": 5000.0},
			},
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	rec := handleWorkflowStepForTest(workflow.ID, actorID, model.RoleAssetAdmin, map[string]interface{}{
		"asset_receive_details": []interface{}{
			map[string]interface{}{"asset_no": "IT-RESPONSE-2188", "sn": "SN-RESPONSE-2188", "department_id": departmentID, "location": "HQ-01"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("purchase receive status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode purchase receive response: %v", err)
	}
	if response.Message != "资产已创建（闲置状态），等待IT分配" {
		t.Fatalf("message=%q body=%s", response.Message, rec.Body.String())
	}
	ids, ok := response.Data["created_asset_ids"].([]interface{})
	if !ok || len(ids) != 1 || strings.TrimSpace(fmt.Sprint(ids[0])) == "" {
		t.Fatalf("created_asset_ids=%#v body=%s", response.Data["created_asset_ids"], rec.Body.String())
	}
	if _, ok := response.Data["workflow"].(map[string]interface{}); !ok {
		t.Fatalf("workflow missing from response data: %s", rec.Body.String())
	}
}

func createAcceptancePrintWorkflowFixture(t *testing.T, db *gorm.DB, workflowID string, assetIDs ...int64) model.WorkflowInstance {
	t.Helper()
	deptID := int64(2190)
	user := lifecycleUser(2191, "acceptance_it", model.RoleITEngineer, deptID)
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create acceptance IT user: %v", err)
	}
	ensureWorkflowTestRoleAssignment(t, db, user.ID, model.RoleITEngineer)
	createdAssetIDs := make([]string, 0, len(assetIDs))
	for i, assetID := range assetIDs {
		asset := model.ITAsset{
			ID:       assetID,
			AssetNo:  fmt.Sprintf("IT-ACCEPT-%d", i+1),
			Category: model.CategoryPC,
			Name:     fmt.Sprintf("验收资产%d", i+1),
			SN:       fmt.Sprintf("SN-IT-ACCEPT-%d", i+1),
			Status:   model.ITAssetStatusIdle,
		}
		if err := db.Create(&asset).Error; err != nil {
			t.Fatalf("create acceptance asset %d: %v", assetID, err)
		}
		createdAssetIDs = append(createdAssetIDs, strconv.FormatInt(assetID, 10))
	}
	workflow := model.WorkflowInstance{
		ID:           workflowID,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep:  3,
		CurrentRole:  model.RoleITEngineer,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  user.ID,
		FormData: model.FormData{
			"created_asset_ids": createdAssetIDs,
			"supplier":          "旧供应商",
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create acceptance workflow: %v", err)
	}
	return workflow
}

func TestPurchaseITApprovalWaitsUntilAcceptancePrintRowsAreDurable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	workflow := createAcceptancePrintWorkflowFixture(t, db, "wf-acceptance-sync", 2192)

	enteredCreate := make(chan struct{})
	finishedCreate := make(chan struct{})
	releaseCreate := make(chan struct{})
	var enteredOnce sync.Once
	var finishedOnce sync.Once
	callbackName := "test:block_acceptance_print_create"
	if err := db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "acceptance_capitalization_prints" {
			return
		}
		enteredOnce.Do(func() { close(enteredCreate) })
		<-releaseCreate
	}); err != nil {
		t.Fatalf("register acceptance create callback: %v", err)
	}
	finishedCallbackName := "test:finish_acceptance_print_create"
	if err := db.Callback().Create().After("gorm:create").Register(finishedCallbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "acceptance_capitalization_prints" {
			return
		}
		finishedOnce.Do(func() { close(finishedCreate) })
	}); err != nil {
		t.Fatalf("register acceptance finish callback: %v", err)
	}
	t.Cleanup(func() {
		db.Callback().Create().Remove(finishedCallbackName)
		db.Callback().Create().Remove(callbackName)
	})

	var rec *httptest.ResponseRecorder
	handlerDone := make(chan struct{})
	go func() {
		rec = handleWorkflowStepForTest(workflow.ID, workflow.InitiatorID, model.RoleITEngineer, map[string]interface{}{
			"supplier": "本次审批供应商",
		})
		close(handlerDone)
	}()

	select {
	case <-enteredCreate:
	case <-time.After(2 * time.Second):
		close(releaseCreate)
		t.Fatal("acceptance print persistence did not begin")
	}

	returnedBeforePersistence := false
	select {
	case <-handlerDone:
		returnedBeforePersistence = true
	case <-time.After(50 * time.Millisecond):
	}
	close(releaseCreate)
	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not return after acceptance persistence completed")
	}
	select {
	case <-finishedCreate:
	case <-time.After(2 * time.Second):
		t.Fatal("acceptance persistence did not finish")
	}
	if returnedBeforePersistence {
		t.Fatal("handler returned before the required acceptance print row was durable")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("approval status=%d body=%s", rec.Code, rec.Body.String())
	}

	var printRecord model.AcceptanceCapitalizationPrint
	if err := db.Where("workflow_id = ?", workflow.ID).First(&printRecord).Error; err != nil {
		t.Fatalf("load durable acceptance print row: %v", err)
	}
	if printRecord.Supplier != "本次审批供应商" {
		t.Fatalf("print row used stale workflow form state: supplier=%q", printRecord.Supplier)
	}
}

func TestPurchaseITApprovalRollsBackAndFailsWhenAcceptancePrintPersistenceFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	workflow := createAcceptancePrintWorkflowFixture(t, db, "wf-acceptance-error", 2193, 2194)

	persistenceFailed := make(chan struct{})
	var failedOnce sync.Once
	var failPersistence atomic.Bool
	failPersistence.Store(true)
	callbackName := "test:fail_second_acceptance_print_create"
	if err := db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "acceptance_capitalization_prints" {
			return
		}
		record, ok := tx.Statement.Dest.(*model.AcceptanceCapitalizationPrint)
		if !ok || record.AssetID != 2194 || !failPersistence.Load() {
			return
		}
		failedOnce.Do(func() { close(persistenceFailed) })
		tx.AddError(errors.New("forced acceptance persistence failure"))
	}); err != nil {
		t.Fatalf("register acceptance failure callback: %v", err)
	}
	t.Cleanup(func() {
		db.Callback().Create().Remove(callbackName)
	})

	rec := handleWorkflowStepForTest(workflow.ID, workflow.InitiatorID, model.RoleITEngineer, map[string]interface{}{
		"supplier": "不应提交的供应商",
	})
	select {
	case <-persistenceFailed:
	case <-time.After(2 * time.Second):
		t.Fatal("forced acceptance persistence failure was not reached")
	}
	if rec.Code == http.StatusOK {
		t.Fatalf("handler claimed success after acceptance persistence failed: body=%s", rec.Body.String())
	}

	var printCount int64
	if err := db.Model(&model.AcceptanceCapitalizationPrint{}).Where("workflow_id = ?", workflow.ID).Count(&printCount).Error; err != nil {
		t.Fatalf("count acceptance print rows: %v", err)
	}
	if printCount != 0 {
		t.Fatalf("acceptance print batch was partially committed: rows=%d", printCount)
	}
	var persisted model.WorkflowInstance
	if err := db.First(&persisted, "id = ?", workflow.ID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if persisted.CurrentStep != 3 {
		t.Fatalf("workflow advanced despite acceptance persistence failure: step=%d", persisted.CurrentStep)
	}
	var stepCount int64
	if err := db.Model(&model.WorkflowStep{}).Where("instance_id = ? AND step_no = ?", workflow.ID, 3).Count(&stepCount).Error; err != nil {
		t.Fatalf("count workflow steps: %v", err)
	}
	if stepCount != 0 {
		t.Fatalf("workflow approval step survived failed atomic persistence: steps=%d", stepCount)
	}

	failPersistence.Store(false)
	retryRec := handleWorkflowStepForTest(workflow.ID, workflow.InitiatorID, model.RoleITEngineer, map[string]interface{}{
		"supplier": "重试供应商",
	})
	if retryRec.Code != http.StatusOK {
		t.Fatalf("retry after persistence failure status=%d body=%s", retryRec.Code, retryRec.Body.String())
	}
	if err := db.Model(&model.AcceptanceCapitalizationPrint{}).Where("workflow_id = ?", workflow.ID).Count(&printCount).Error; err != nil {
		t.Fatalf("count acceptance print rows after retry: %v", err)
	}
	if printCount != 2 {
		t.Fatalf("retry produced %d acceptance print rows, want exactly 2", printCount)
	}
	if err := db.Model(&model.WorkflowStep{}).Where("instance_id = ? AND step_no = ?", workflow.ID, 3).Count(&stepCount).Error; err != nil {
		t.Fatalf("count workflow steps after retry: %v", err)
	}
	if stepCount != 1 {
		t.Fatalf("retry produced %d IT approval steps, want exactly 1", stepCount)
	}
	var flowCount int64
	if err := db.Model(&model.ITAssetFlow{}).
		Where("asset_id IN ? AND flow_type = ? AND reason = ?", []int64{2193, 2194}, model.ITFlowTypeInbound, "采购入库").
		Count(&flowCount).Error; err != nil {
		t.Fatalf("count inbound flows after retry: %v", err)
	}
	if flowCount != 2 {
		t.Fatalf("retry produced %d inbound flows, want exactly 2", flowCount)
	}
}

func TestPurchaseITApprovalRollsBackWhenAcceptanceMetadataReadFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	workflow := createAcceptancePrintWorkflowFixture(t, db, "wf-acceptance-read-error", 2195)

	callbackName := "test:fail_acceptance_metadata_read"
	if err := db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "workflow_steps" {
			tx.AddError(errors.New("forced acceptance metadata read failure"))
		}
	}); err != nil {
		t.Fatalf("register acceptance metadata failure callback: %v", err)
	}
	t.Cleanup(func() {
		db.Callback().Query().Remove(callbackName)
	})

	rec := handleWorkflowStepForTest(workflow.ID, workflow.InitiatorID, model.RoleITEngineer, map[string]interface{}{
		"supplier": "不应提交的供应商",
	})
	if rec.Code == http.StatusOK {
		t.Fatalf("handler claimed success after acceptance metadata read failed: body=%s", rec.Body.String())
	}

	var printCount int64
	if err := db.Model(&model.AcceptanceCapitalizationPrint{}).Where("workflow_id = ?", workflow.ID).Count(&printCount).Error; err != nil {
		t.Fatalf("count acceptance print rows: %v", err)
	}
	if printCount != 0 {
		t.Fatalf("acceptance print row survived metadata read failure: rows=%d", printCount)
	}
	var persisted model.WorkflowInstance
	if err := db.First(&persisted, "id = ?", workflow.ID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if persisted.CurrentStep != 3 {
		t.Fatalf("workflow advanced despite acceptance metadata read failure: step=%d", persisted.CurrentStep)
	}
}

func TestPurchaseITApprovalAtomicallyClaimsConcurrentStep(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	workflow := createAcceptancePrintWorkflowFixture(t, db, "wf-acceptance-concurrent", 2196)

	arrived := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	release := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	var initialLoads atomic.Int32
	callbackName := "test:block_concurrent_workflow_initial_loads"
	if err := db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "workflow_instances" {
			return
		}
		load := int(initialLoads.Add(1))
		if load < 1 || load > 2 {
			return
		}
		close(arrived[load-1])
		<-release[load-1]
	}); err != nil {
		t.Fatalf("register concurrent workflow callback: %v", err)
	}
	t.Cleanup(func() {
		db.Callback().Query().Remove(callbackName)
	})

	recorders := [2]*httptest.ResponseRecorder{}
	done := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	for i := range recorders {
		i := i
		go func() {
			recorders[i] = handleWorkflowStepForTest(workflow.ID, workflow.InitiatorID, model.RoleITEngineer, map[string]interface{}{
				"supplier": "并发审批供应商",
			})
			close(done[i])
		}()
	}

	for i := range arrived {
		select {
		case <-arrived[i]:
		case <-time.After(2 * time.Second):
			close(release[0])
			close(release[1])
			t.Fatalf("concurrent request %d did not load Step 3", i+1)
		}
	}

	close(release[0])
	var firstDone int
	select {
	case <-done[0]:
		firstDone = 0
	case <-done[1]:
		firstDone = 1
	case <-time.After(2 * time.Second):
		close(release[1])
		t.Fatal("first concurrent approval did not finish")
	}
	close(release[1])
	select {
	case <-done[1-firstDone]:
	case <-time.After(2 * time.Second):
		t.Fatal("second concurrent approval did not finish")
	}

	successes := 0
	for i, rec := range recorders {
		if rec == nil {
			t.Fatalf("request %d has no response", i+1)
		}
		if rec.Code == http.StatusOK {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent approval successes=%d, want exactly 1; responses=%d/%s and %d/%s",
			successes,
			recorders[0].Code, recorders[0].Body.String(),
			recorders[1].Code, recorders[1].Body.String(),
		)
	}

	var stepCount int64
	if err := db.Model(&model.WorkflowStep{}).
		Where("instance_id = ? AND step_no = ? AND action = ?", workflow.ID, 3, model.StepActionApprove).
		Count(&stepCount).Error; err != nil {
		t.Fatalf("count approval steps: %v", err)
	}
	if stepCount != 1 {
		t.Fatalf("approval step side effects=%d, want 1", stepCount)
	}
	var flowCount int64
	if err := db.Model(&model.ITAssetFlow{}).
		Where("asset_id = ? AND flow_type = ? AND reason = ?", 2196, model.ITFlowTypeInbound, "采购入库").
		Count(&flowCount).Error; err != nil {
		t.Fatalf("count inbound flows: %v", err)
	}
	if flowCount != 1 {
		t.Fatalf("inbound flow side effects=%d, want 1", flowCount)
	}
	var printCount int64
	if err := db.Model(&model.AcceptanceCapitalizationPrint{}).
		Where("workflow_id = ? AND asset_id = ?", workflow.ID, 2196).
		Count(&printCount).Error; err != nil {
		t.Fatalf("count acceptance print rows: %v", err)
	}
	if printCount != 1 {
		t.Fatalf("acceptance print side effects=%d, want 1", printCount)
	}
	var operationCount int64
	if err := db.Model(&model.OperationLog{}).
		Where("target_type = ? AND target_id = ? AND op_type = ?", "workflow", workflow.ID, model.OpTypeWorkflowHandle).
		Count(&operationCount).Error; err != nil {
		t.Fatalf("count operation logs: %v", err)
	}
	if operationCount != 1 {
		t.Fatalf("operation-log side effects=%d, want 1", operationCount)
	}
}

func callJSONHandler(t *testing.T, method, path string, body interface{}, setup func(*gin.Context), handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	if setup != nil {
		setup(c)
	}
	handler(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s failed: status=%d body=%s", method, path, rec.Code, rec.Body.String())
	}
	return rec
}

func setLifecycleUserContext(userID int64, role string) func(*gin.Context) {
	return func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("role", role)
		c.Set("roles", []string{role})
	}
}

func createLifecycleDeptAndUsers(t *testing.T, db *gorm.DB, deptID int64, deptName string, users ...model.User) {
	t.Helper()
	dept := model.Department{ID: deptID, Name: deptName, Code: fmt.Sprintf("D%d", deptID)}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatalf("create dept: %v", err)
	}
	for _, user := range users {
		if err := db.Create(&user).Error; err != nil {
			t.Fatalf("create user %s: %v", user.Username, err)
		}
	}
}

func TestCreatePurchaseEntryUsesStorageLocationRoleAssignments(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	deptID := int64(2201)
	createLifecycleDeptAndUsers(t, db, deptID, "采购地点测试部",
		lifecycleUser(2202, "dept_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2203, "dept_it_engineer", model.RoleITEngineer, deptID),
		lifecycleUser(2204, "dept_finance", model.RoleFinance, deptID),
		lifecycleUser(2212, "location_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2213, "location_it_engineer", model.RoleITEngineer, deptID),
		lifecycleUser(2214, "location_finance", model.RoleFinance, deptID),
		lifecycleUser(2215, "purchase_user", model.RolePurchase, deptID),
	)
	for _, assignment := range []model.DepartmentRoleAssignment{
		{ID: 22021, DepartmentID: deptID, UserID: 2202, Role: model.RoleAssetAdmin},
		{ID: 22031, DepartmentID: deptID, UserID: 2203, Role: model.RoleITEngineer},
		{ID: 22041, DepartmentID: deptID, UserID: 2204, Role: model.RoleFinance},
	} {
		if err := db.Create(&assignment).Error; err != nil {
			t.Fatalf("create department assignment: %v", err)
		}
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:       "上海仓库",
			ParentName: "总部",
			Source:     model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {2212},
				model.RoleITEngineer: {2213},
			},
		},
		{
			Name:   "总部",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleFinance: {2214},
			},
		},
	}); err != nil {
		t.Fatalf("save storage locations: %v", err)
	}

	payload := map[string]interface{}{
		"contract_name":       "地点角色测试合同",
		"contract_no":         "HT-LOCATION-001",
		"supplier":            "测试供应商",
		"supplier_address":    "上海",
		"supplier_contact":    "张三",
		"supplier_phone":      "13800000000",
		"check_appearance":    "通过",
		"check_attachment":    "通过",
		"check_config":        "通过",
		"check_safety":        "通过",
		"check_aftersale":     "通过",
		"check_function":      "通过",
		"check_performance":   "通过",
		"check_compatibility": "通过",
		"check_other":         "通过",
		"dry_run":             true,
		"asset_list": []map[string]interface{}{
			{
				"department_id":       deptID,
				"location":            "上海仓库",
				"category":            "NB",
				"name":                "地点路由笔记本",
				"quantity":            1,
				"price":               5000,
				"purchase_request_no": "PR-LOCATION-001",
				"warranty_years":      3,
				"is_fixed_asset":      true,
				"brand":               "Lenovo",
				"model":               "X1",
			},
		},
	}

	rec := callJSONHandler(t, http.MethodPost, "/api/workflow/purchase-entry", payload, setLifecycleUserContext(2215, model.RolePurchase), NewWorkflowHandler().CreatePurchaseEntry)
	var resp struct {
		Code int `json:"code"`
		Data struct {
			CheckRows []struct {
				Location string `json:"location"`
				Roles    []struct {
					Role                   string `json:"role"`
					ResolvedDepartmentID   int64  `json:"resolved_department_id"`
					ResolvedDepartmentName string `json:"resolved_department_name"`
					ResolvedLocationName   string `json:"resolved_location_name"`
					Users                  []struct {
						ID int64 `json:"id"`
					} `json:"users"`
				} `json:"roles"`
			} `json:"check_rows"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode dry-run response: %v body=%s", err, rec.Body.String())
	}
	if resp.Code != 0 || len(resp.Data.CheckRows) != 1 {
		t.Fatalf("unexpected dry-run response: %+v body=%s", resp, rec.Body.String())
	}
	if resp.Data.CheckRows[0].Location != "上海仓库" {
		t.Fatalf("preview location = %q, want 上海仓库", resp.Data.CheckRows[0].Location)
	}
	gotByRole := map[string]int64{}
	for _, role := range resp.Data.CheckRows[0].Roles {
		if role.ResolvedDepartmentID != 0 || role.ResolvedDepartmentName != "" {
			t.Errorf("location-matched %s must not advertise a department: id=%d name=%q", role.Role, role.ResolvedDepartmentID, role.ResolvedDepartmentName)
		}
		wantLocation := "上海仓库"
		if role.Role == model.RoleFinance {
			wantLocation = "总部"
		}
		if role.ResolvedLocationName != wantLocation {
			t.Errorf("%s resolved location = %q, want %q", role.Role, role.ResolvedLocationName, wantLocation)
		}
		if len(role.Users) > 0 {
			gotByRole[role.Role] = role.Users[0].ID
		}
	}
	if gotByRole[model.RoleAssetAdmin] != 2212 || gotByRole[model.RoleITEngineer] != 2213 || gotByRole[model.RoleFinance] != 2214 {
		t.Fatalf("expected location role users, got %+v", gotByRole)
	}

	payload["dry_run"] = false
	callJSONHandler(t, http.MethodPost, "/api/workflow/purchase-entry", payload, setLifecycleUserContext(2215, model.RolePurchase), NewWorkflowHandler().CreatePurchaseEntry)
	workflow := latestWorkflowByType(t, db, model.BusinessTypePurchaseEntry)
	if got := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["location"])); got != "上海仓库" {
		t.Fatalf("workflow location = %q, want 上海仓库", got)
	}
	if got := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["pending_location"])); got != "上海仓库" {
		t.Fatalf("workflow pending_location = %q, want 上海仓库", got)
	}
	if ids := resolveWorkflowPendingUserIDsForRole(&workflow, model.RoleAssetAdmin); len(ids) != 1 || ids[0] != 2212 {
		t.Fatalf("pending asset admin ids = %#v, want [2212]", ids)
	}
}

func latestWorkflowByType(t *testing.T, db *gorm.DB, businessType string) model.WorkflowInstance {
	t.Helper()
	var workflow model.WorkflowInstance
	if err := db.Where("business_type = ?", businessType).Order("created_at DESC").First(&workflow).Error; err != nil {
		t.Fatalf("load workflow %s: %v", businessType, err)
	}
	return workflow
}

func workflowByTypeAndBusiness(t *testing.T, db *gorm.DB, businessType string, businessID int64) model.WorkflowInstance {
	t.Helper()
	var workflow model.WorkflowInstance
	if err := db.Where("business_type = ? AND business_id = ?", businessType, businessID).Order("created_at DESC").First(&workflow).Error; err != nil {
		t.Fatalf("load workflow %s/%d: %v", businessType, businessID, err)
	}
	return workflow
}

func TestBuildPendingRoleCondition_ITEngineerIncludesReturnStep(t *testing.T) {
	cond, args := buildPendingRoleCondition(model.RoleITEngineer)

	if cond == "" {
		t.Fatalf("condition should not be empty")
	}
	if !strings.Contains(cond, "business_type = ? AND current_step = ?") {
		t.Fatalf("condition should include return step clause, got: %s", cond)
	}
	// args should contain: role, purchase_entry/3, repair/2, return/2 (length >= 7)
	if len(args) < 7 {
		t.Fatalf("unexpected args length, got %d args: %#v", len(args), args)
	}
	if args[0] != model.RoleITEngineer {
		t.Fatalf("first arg should be role, got %#v", args[0])
	}
	// args should include return step
	foundReturn := false
	for i := 0; i+1 < len(args); i++ {
		bt, okBt := args[i].(string)
		step, okStep := args[i+1].(int)
		if okBt && okStep && bt == model.BusinessTypeReturn && step == 2 {
			foundReturn = true
			break
		}
	}
	if !foundReturn {
		t.Fatalf("missing return step in args, got %#v", args)
	}
}

func TestBuildPendingRoleCondition_AssetAdminIncludesRepairStep(t *testing.T) {
	cond, args := buildPendingRoleCondition(model.RoleAssetAdmin)

	if cond == "" {
		t.Fatalf("condition should not be empty")
	}

	foundRepair := false
	for i := 0; i+1 < len(args); i++ {
		bt, okBt := args[i].(string)
		step, okStep := args[i+1].(int)
		if okBt && okStep && bt == model.BusinessTypeRepair && step == 2 {
			foundRepair = true
			break
		}
	}
	if !foundRepair {
		t.Fatalf("missing repair step in args, got %#v", args)
	}
}

func TestCanHandleWorkflowStep_ReturnSharedRole(t *testing.T) {
	workflow := &model.WorkflowInstance{
		BusinessType: model.BusinessTypeReturn,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
	}

	if !canHandleWorkflowStep(workflow, model.RoleAssetAdmin) {
		t.Fatal("asset admin should be allowed to handle return step")
	}
	if !canHandleWorkflowStep(workflow, model.RoleITEngineer) {
		t.Fatal("it engineer should be allowed to handle return step")
	}
	if canHandleWorkflowStep(workflow, model.RoleFinance) {
		t.Fatal("finance should not be allowed to handle return step")
	}
}

func TestCanHandleWorkflowStep_RepairSharedRole(t *testing.T) {
	workflow := &model.WorkflowInstance{
		BusinessType: model.BusinessTypeRepair,
		CurrentStep:  2,
		CurrentRole:  model.RoleITEngineer,
	}

	if !canHandleWorkflowStep(workflow, model.RoleAssetAdmin) {
		t.Fatal("asset admin should be allowed to handle repair step")
	}
	if !canHandleWorkflowStep(workflow, model.RoleITEngineer) {
		t.Fatal("it engineer should be allowed to handle repair step")
	}
	if !canHandleWorkflowStep(workflow, model.RoleAdmin) {
		t.Fatal("admin should be allowed to handle repair step")
	}
	if canHandleWorkflowStep(workflow, model.RoleFinance) {
		t.Fatal("finance should not be allowed to handle repair step")
	}
}

func TestPickAssetReceiveDepartmentID_PrioritizePending(t *testing.T) {
	pending := int64(200)
	responsible := int64(100)

	got := pickAssetReceiveDepartmentID(&pending, &responsible)
	if got != pending {
		t.Fatalf("expected pending department %d, got %d", pending, got)
	}
}

func TestPickAssetReceiveDepartmentID_FallbackResponsible(t *testing.T) {
	responsible := int64(100)

	got := pickAssetReceiveDepartmentID(nil, &responsible)
	if got != responsible {
		t.Fatalf("expected responsible department %d, got %d", responsible, got)
	}
}

func TestFilterRoleUserIDsByDepartmentWithCache_IncludeCurrentAndAncestor(t *testing.T) {
	cache := newWorkflowPendingResolveCache()
	cache.deptHierarchyLoaded = true
	cache.deptParentByID[1] = 0
	cache.deptParentByID[2] = 1
	cache.deptParentByID[3] = 2
	cache.deptChildrenByID[1] = []int64{2}
	cache.deptChildrenByID[2] = []int64{3}

	cache.userDeptLoaded[101] = true
	cache.userDeptByID[101] = 1
	cache.userDeptLoaded[102] = true
	cache.userDeptByID[102] = 2
	cache.userDeptLoaded[103] = true
	cache.userDeptByID[103] = 3

	got := filterRoleUserIDsByDepartmentWithCache([]int64{101, 102, 103}, 2, cache)
	if len(got) != 2 {
		t.Fatalf("expected 2 matched users, got %d (%v)", len(got), got)
	}

	gotSet := map[int64]struct{}{}
	for _, id := range got {
		gotSet[id] = struct{}{}
	}
	for _, expectedID := range []int64{101, 102} {
		if _, ok := gotSet[expectedID]; !ok {
			t.Fatalf("expected user %d in result, got %v", expectedID, got)
		}
	}
	if _, ok := gotSet[103]; ok {
		t.Fatalf("did not expect descendant user 103, got %v", got)
	}
}

func TestResolveITEngineerUserIDsForDepartmentWithCache_NoFallbackToRoleScopedUsers(t *testing.T) {
	cache := newWorkflowPendingResolveCache()
	cache.deptHierarchyLoaded = true
	cache.deptParentByID[1] = 0
	cache.deptParentByID[2] = 1
	cache.deptParentByID[3] = 2
	cache.deptChildrenByID[1] = []int64{2}
	cache.deptChildrenByID[2] = []int64{3}

	cache.roleUserLoaded[model.RoleITEngineer] = true
	cache.roleUserIDs[model.RoleITEngineer] = []int64{101, 102, 103, 104}

	cache.userDeptLoaded[101] = true
	cache.userDeptByID[101] = 1
	cache.userDeptLoaded[102] = true
	cache.userDeptByID[102] = 2
	cache.userDeptLoaded[103] = true
	cache.userDeptByID[103] = 3
	cache.userDeptLoaded[104] = true
	cache.userDeptByID[104] = 9

	got := resolveITEngineerUserIDsForDepartmentWithCache(2, cache)
	if len(got) != 0 {
		t.Fatalf("expected no fallback users, got %d (%v)", len(got), got)
	}
}

func TestResolveAllITEngineerUserIDsWithCache_MergesRoleAndScopedAssignments(t *testing.T) {
	cache := newWorkflowPendingResolveCache()
	cache.deptHierarchyLoaded = true
	cache.roleUserLoaded[model.RoleITEngineer] = true
	cache.roleUserIDs[model.RoleITEngineer] = []int64{101, 102}
	cache.deptAssignmentsByID[10] = []int64{102, 103}
	cache.deptAssignmentsByID[20] = []int64{104}

	got := resolveAllITEngineerUserIDsWithCache(cache)
	if len(got) != 4 {
		t.Fatalf("expected 4 users, got %d (%v)", len(got), got)
	}

	gotSet := map[int64]struct{}{}
	for _, id := range got {
		gotSet[id] = struct{}{}
	}
	for _, expectedID := range []int64{101, 102, 103, 104} {
		if _, ok := gotSet[expectedID]; !ok {
			t.Fatalf("expected user %d in result, got %v", expectedID, got)
		}
	}
}

func TestResolveWorkflowITEngineerDepartmentIDForWorkflow_RepairPreferManagedDepartmentFromForm(t *testing.T) {
	workflow := &model.WorkflowInstance{
		BusinessType: model.BusinessTypeRepair,
		FormData: model.FormData{
			"pending_department_id":     "300",
			"responsible_department_id": "200",
			"department_id":             "100",
		},
	}

	got := resolveWorkflowITEngineerDepartmentIDForWorkflow(workflow)
	if got != 300 {
		t.Fatalf("expected pending managed department 300, got %d", got)
	}
}

func TestResolveWorkflowITEngineerDepartmentIDForWorkflowWithCache_RepairPreferManagedDepartmentFromForm(t *testing.T) {
	cache := newWorkflowPendingResolveCache()
	cache.assetLoaded[1001] = true
	pendingDeptID := int64(300)
	responsibleDeptID := int64(200)
	cache.assetByID[1001] = model.ITAsset{
		ID:                      1001,
		Status:                  model.ITAssetStatusPendingAccept,
		PendingDepartmentID:     &pendingDeptID,
		ResponsibleDepartmentID: &responsibleDeptID,
	}
	cache.userDeptLoaded[88] = true
	cache.userDeptByID[88] = 999

	workflow := &model.WorkflowInstance{
		BusinessType: model.BusinessTypeRepair,
		BusinessID:   1001,
		InitiatorID:  88,
		FormData: model.FormData{
			"department_id": "100",
		},
	}

	got := resolveWorkflowITEngineerDepartmentIDForWorkflowWithCache(workflow, cache)
	if got != 100 {
		t.Fatalf("expected form selected department 100, got %d", got)
	}
}

func TestWorkflowHandleURL_KnownSpecializedWorkflow(t *testing.T) {
	workflow := &model.WorkflowInstance{
		ID:           "wf-001",
		BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep:  3,
	}

	got := workflowHandleURL(workflow)
	if got != "/workflow/wf-001/it-assign" {
		t.Fatalf("expected it-assign url, got %q", got)
	}
}

func TestWorkflowHandleURL_FallbackGenericWorkflow(t *testing.T) {
	workflow := &model.WorkflowInstance{
		ID:           "wf-002",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: "unknown_asset_lifecycle",
		CurrentStep:  2,
	}

	got := workflowHandleURL(workflow)
	if got != "/workflow/wf-002/view" {
		t.Fatalf("expected generic fallback url, got %q", got)
	}
}

func TestAssetLifecycleWorkflowTypeFoundation(t *testing.T) {
	withWorkflowHandlerTemplateTestDB(t)
	if err := model.EnsureWorkflowTemplateDefaults(); err != nil {
		t.Fatalf("seed workflow templates: %v", err)
	}

	cases := []struct {
		name         string
		workflowID   string
		assetType    string
		businessType string
		currentStep  int
		wantName     string
		wantURL      string
	}{
		{
			name:         "general scrap",
			workflowID:   "wf-general-scrap",
			assetType:    model.AssetTypeIT,
			businessType: model.BusinessTypeGeneralScrap,
			currentStep:  2,
			wantName:     "通用资产报废",
			wantURL:      "/workflow/wf-general-scrap/general-scrap",
		},
		{
			name:         "admin inbound receive",
			workflowID:   "wf-admin-inbound",
			assetType:    model.AssetTypeAdmin,
			businessType: model.BusinessTypeAdminInbound,
			currentStep:  2,
			wantName:     "行政资产入库",
			wantURL:      "/workflow/wf-admin-inbound/admin-receive",
		},
		{
			name:         "admin checkout",
			workflowID:   "wf-admin-checkout",
			assetType:    model.AssetTypeAdmin,
			businessType: model.BusinessTypeAdminCheckout,
			currentStep:  2,
			wantName:     "行政资产下发",
			wantURL:      "/workflow/wf-admin-checkout/admin-checkout",
		},
		{
			name:         "admin consumable apply",
			workflowID:   "wf-admin-consumable-apply",
			assetType:    model.AssetTypeAdmin,
			businessType: model.BusinessTypeAdminConsumableApply,
			currentStep:  2,
			wantName:     "行政耗材领用",
			wantURL:      "/workflow/wf-admin-consumable-apply/admin-consumable-apply",
		},
		{
			name:         "admin consumable scrap",
			workflowID:   "wf-admin-consumable-scrap",
			assetType:    model.AssetTypeAdmin,
			businessType: model.BusinessTypeAdminConsumableScrap,
			currentStep:  2,
			wantName:     "行政耗材报废",
			wantURL:      "/workflow/wf-admin-consumable-scrap/admin-consumable-scrap",
		},
		{
			name:         "intangible assign",
			workflowID:   "wf-intangible-assign",
			assetType:    model.AssetTypeIntangible,
			businessType: model.BusinessTypeIntangibleAssign,
			currentStep:  2,
			wantName:     "无形资产授权",
			wantURL:      "/workflow/wf-intangible-assign/intangible-assign",
		},
		{
			name:         "intangible return",
			workflowID:   "wf-intangible-return",
			assetType:    model.AssetTypeIntangible,
			businessType: model.BusinessTypeIntangibleReturn,
			currentStep:  2,
			wantName:     "无形资产回收",
			wantURL:      "/workflow/wf-intangible-return/intangible-return",
		},
		{
			name:         "intangible scrap",
			workflowID:   "wf-intangible-scrap",
			assetType:    model.AssetTypeIntangible,
			businessType: model.BusinessTypeIntangibleScrap,
			currentStep:  2,
			wantName:     "无形资产注销",
			wantURL:      "/workflow/wf-intangible-scrap/intangible-scrap",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workflow := &model.WorkflowInstance{
				ID:           tc.workflowID,
				AssetType:    tc.assetType,
				BusinessType: tc.businessType,
				CurrentStep:  tc.currentStep,
			}
			if got := workflow.GetBusinessTypeName(); got != tc.wantName {
				t.Fatalf("business name = %q, want %q", got, tc.wantName)
			}
			tpl, err := model.GetWorkflowTemplate(tc.assetType, tc.businessType)
			if err != nil {
				t.Fatalf("load template: %v", err)
			}
			if tpl == nil || len(tpl.Steps) == 0 {
				t.Fatalf("expected default template for %s/%s", tc.assetType, tc.businessType)
			}
			if got := workflowHandleURL(workflow); got != tc.wantURL {
				t.Fatalf("handle URL = %q, want %q", got, tc.wantURL)
			}
		})
	}
}

func TestGeneralAssetApplyUsesApplyWorkflow(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(5001)
	dept := model.Department{ID: deptID, Name: "测试部门", Code: "T5001"}
	user := model.User{ID: 501, Username: "employee", RealName: "员工", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &deptID}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatalf("create dept: %v", err)
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	item := model.GeneralItem{ID: 601, DepartmentID: &deptID, Category: "耗材", Name: "USB线", Unit: "条", Enabled: true}
	stock := model.GeneralStock{ID: 602, ItemID: item.ID, StockQuantity: 10}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create item: %v", err)
	}
	if err := db.Create(&stock).Error; err != nil {
		t.Fatalf("create stock: %v", err)
	}

	body := strings.NewReader(`{"remark":"新人领用","items":[{"item_id":601,"quantity":2}]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/general-orders/apply", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	c.Set("user_id", user.ID)
	c.Set("role", model.RoleEmployee)
	c.Set("roles", []string{model.RoleEmployee})

	NewGeneralAssetHandler().CreateApplyOrder(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var workflow model.WorkflowInstance
	if err := db.First(&workflow).Error; err != nil {
		t.Fatalf("load workflow: %v", err)
	}
	if workflow.BusinessType != model.BusinessTypeGeneralApply {
		t.Fatalf("business_type = %s, want %s", workflow.BusinessType, model.BusinessTypeGeneralApply)
	}
	if workflow.CurrentStep != 2 {
		t.Fatalf("current_step = %d, want 2", workflow.CurrentStep)
	}
	if workflow.TotalSteps != 2 {
		t.Fatalf("total_steps = %d, want 2", workflow.TotalSteps)
	}
}

func TestGeneralAssetScrapWorkflowCompletesLedger(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	item := model.GeneralItem{ID: 701, Category: "耗材", Name: "旧键盘", Unit: "个", Enabled: true}
	stock := model.GeneralStock{ID: 702, ItemID: item.ID, StockQuantity: 5}
	batch := model.GeneralStockBatch{ID: 703, ItemID: item.ID, BatchNo: "LEGACY-701", Quantity: 5, AvailableQuantity: 5}
	workflow := model.WorkflowInstance{
		ID:           "wf-general-scrap-ledger",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeGeneralScrap,
		BusinessID:   item.ID,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"item_id":  item.ID,
			"quantity": 3,
			"reason":   "损坏",
		},
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create item: %v", err)
	}
	if err := db.Create(&stock).Error; err != nil {
		t.Fatalf("create stock: %v", err)
	}
	if err := db.Create(&batch).Error; err != nil {
		t.Fatalf("create stock batch: %v", err)
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	if err := completeGeneralScrapWorkflow(&workflow, 901); err != nil {
		t.Fatalf("complete general scrap: %v", err)
	}

	var updatedStock model.GeneralStock
	if err := db.Where("item_id = ?", item.ID).First(&updatedStock).Error; err != nil {
		t.Fatalf("load stock: %v", err)
	}
	if updatedStock.StockQuantity != 2 {
		t.Fatalf("stock quantity = %d, want 2", updatedStock.StockQuantity)
	}
	if err := db.First(&batch, batch.ID).Error; err != nil || batch.AvailableQuantity != 2 {
		t.Fatalf("batch after scrap = %#v err=%v", batch, err)
	}
	var flow model.GeneralFlow
	if err := db.Where("item_id = ? AND flow_type = ?", item.ID, "scrap").First(&flow).Error; err != nil {
		t.Fatalf("load scrap flow: %v", err)
	}
	if flow.Quantity != -3 {
		t.Fatalf("flow quantity = %d, want -3", flow.Quantity)
	}
	if !strings.Contains(flow.Remark, workflow.ID) {
		t.Fatalf("flow remark %q should contain workflow id", flow.Remark)
	}
}

func TestAdminAssetInboundWorkflowCompletesLedger(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	workflow := model.WorkflowInstance{
		ID:           "wf-admin-inbound-ledger",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: model.BusinessTypeAdminInbound,
		CurrentStep:  3,
		TotalSteps:   3,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"asset_no":           "XZ-001",
			"category":           "furniture",
			"name":               "办公椅",
			"brand":              "人体工学",
			"model":              "A1",
			"location":           "总部",
			"purchase_price":     399.5,
			"finance_asset_no":   "FIN-XZ-001",
			"original_value":     399.5,
			"net_value":          399.5,
			"reimbursement_no":   "BX-001",
			"reimbursement_date": "2026-07-14",
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	if err := completeAdminInboundWorkflow(&workflow, 1001); err != nil {
		t.Fatalf("complete admin inbound: %v", err)
	}

	var asset model.AdminAsset
	if err := db.Where("asset_no = ?", "XZ-001").First(&asset).Error; err != nil {
		t.Fatalf("load admin asset: %v", err)
	}
	if asset.Status != "idle" || asset.FinanceAssetNo != "FIN-XZ-001" {
		t.Fatalf("unexpected asset status/finance: %#v", asset)
	}
	var flow model.AdminAssetFlow
	if err := db.Where("asset_id = ? AND flow_type = ?", asset.ID, "inbound").First(&flow).Error; err != nil {
		t.Fatalf("load inbound flow: %v", err)
	}
}

func TestAdminAssetCheckoutReturnScrapWorkflowCompletesLedger(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	userID := int64(1201)
	asset := model.AdminAsset{ID: 1101, AssetNo: "XZ-1101", Category: "furniture", Name: "会议桌", Status: "idle"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}
	checkout := model.WorkflowInstance{
		ID:           "wf-admin-checkout-ledger",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: model.BusinessTypeAdminCheckout,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"asset_id":        asset.ID,
			"target_user_id":  userID,
			"target_location": "3F会议室",
		},
	}
	if err := db.Create(&checkout).Error; err != nil {
		t.Fatalf("create checkout workflow: %v", err)
	}
	if err := completeAdminCheckoutWorkflow(&checkout, 1001); err != nil {
		t.Fatalf("complete checkout: %v", err)
	}
	var checkedOut model.AdminAsset
	db.First(&checkedOut, asset.ID)
	if checkedOut.Status != "in_use" || checkedOut.ResponsibleUserID == nil || *checkedOut.ResponsibleUserID != userID {
		t.Fatalf("unexpected checkout asset: %#v", checkedOut)
	}

	returnWF := model.WorkflowInstance{
		ID:           "wf-admin-return-ledger",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: model.BusinessTypeAdminReturn,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  userID,
		FormData: model.FormData{
			"asset_id":         asset.ID,
			"location":         "行政仓库",
			"condition_report": "完好",
		},
	}
	if err := db.Create(&returnWF).Error; err != nil {
		t.Fatalf("create return workflow: %v", err)
	}
	if err := completeAdminReturnWorkflow(&returnWF, 1001); err != nil {
		t.Fatalf("complete return: %v", err)
	}
	var returned model.AdminAsset
	db.First(&returned, asset.ID)
	if returned.Status != "idle" || returned.ResponsibleUserID != nil || returned.Location != "行政仓库" {
		t.Fatalf("unexpected returned asset: %#v", returned)
	}

	scrapWF := model.WorkflowInstance{
		ID:           "wf-admin-scrap-ledger",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: model.BusinessTypeAdminScrap,
		BusinessID:   asset.ID,
		CurrentStep:  3,
		TotalSteps:   3,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"asset_id": asset.ID,
			"reason":   "损坏",
		},
	}
	if err := db.Create(&scrapWF).Error; err != nil {
		t.Fatalf("create scrap workflow: %v", err)
	}
	if err := completeAdminScrapWorkflow(&scrapWF, 1001); err != nil {
		t.Fatalf("complete scrap: %v", err)
	}
	var scrapped model.AdminAsset
	db.First(&scrapped, asset.ID)
	if scrapped.Status != "scrapped" {
		t.Fatalf("status = %s, want scrapped", scrapped.Status)
	}
}

func TestAdminAssetConsumableWorkflowsCompleteLedger(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	userID := int64(1301)
	item := model.AdminConsumableItem{ID: 1302, Category: "office", Name: "纸巾", Unit: "包", Enabled: true}
	stock := model.AdminConsumableStock{ID: 1303, ItemID: item.ID, StockQuantity: 10}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create consumable: %v", err)
	}
	if err := db.Create(&stock).Error; err != nil {
		t.Fatalf("create consumable stock: %v", err)
	}
	apply := model.WorkflowInstance{
		ID:           "wf-admin-consumable-apply-ledger",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: model.BusinessTypeAdminConsumableApply,
		BusinessID:   item.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  userID,
		FormData: model.FormData{
			"item_id":        item.ID,
			"quantity":       4,
			"target_user_id": userID,
		},
	}
	if err := db.Create(&apply).Error; err != nil {
		t.Fatalf("create apply workflow: %v", err)
	}
	if err := completeAdminConsumableApplyWorkflow(&apply, 1001); err != nil {
		t.Fatalf("complete consumable apply: %v", err)
	}
	var afterApply model.AdminConsumableStock
	db.Where("item_id = ?", item.ID).First(&afterApply)
	if afterApply.StockQuantity != 6 {
		t.Fatalf("stock after apply = %d, want 6", afterApply.StockQuantity)
	}

	scrap := model.WorkflowInstance{
		ID:           "wf-admin-consumable-scrap-ledger",
		AssetType:    model.AssetTypeAdmin,
		BusinessType: model.BusinessTypeAdminConsumableScrap,
		BusinessID:   item.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"item_id":  item.ID,
			"quantity": 2,
			"reason":   "过期",
		},
	}
	if err := db.Create(&scrap).Error; err != nil {
		t.Fatalf("create scrap workflow: %v", err)
	}
	if err := completeAdminConsumableScrapWorkflow(&scrap, 1001); err != nil {
		t.Fatalf("complete consumable scrap: %v", err)
	}
	var afterScrap model.AdminConsumableStock
	db.Where("item_id = ?", item.ID).First(&afterScrap)
	if afterScrap.StockQuantity != 4 {
		t.Fatalf("stock after scrap = %d, want 4", afterScrap.StockQuantity)
	}
}

func TestIntangibleAssetInboundWorkflowCompletesLedger(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	workflow := model.WorkflowInstance{
		ID:           "wf-intangible-inbound-ledger",
		AssetType:    model.AssetTypeIntangible,
		BusinessType: model.BusinessTypeIntangibleInbound,
		CurrentStep:  3,
		TotalSteps:   3,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"asset_no":          "WX-001",
			"category":          "software_license",
			"name":              "设计软件",
			"version":           "2026",
			"license_key":       "LIC-001",
			"licensed_quantity": 10,
			"purchase_price":    1999.0,
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := completeIntangibleInboundWorkflow(&workflow, 1001); err != nil {
		t.Fatalf("complete intangible inbound: %v", err)
	}
	var asset model.IntangibleAsset
	if err := db.Where("asset_no = ?", "WX-001").First(&asset).Error; err != nil {
		t.Fatalf("load intangible asset: %v", err)
	}
	if asset.Status != "idle" || asset.LicensedQuantity != 10 {
		t.Fatalf("unexpected intangible asset: %#v", asset)
	}
	var flow model.IntangibleAssetFlow
	if err := db.Where("asset_id = ? AND flow_type = ?", asset.ID, "inbound").First(&flow).Error; err != nil {
		t.Fatalf("load intangible flow: %v", err)
	}
}

func TestIntangibleAssetAssignReturnScrapWorkflowCompletesLedger(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	userID := int64(1501)
	asset := model.IntangibleAsset{ID: 1502, AssetNo: "WX-1502", Category: "software_license", Name: "代码工具", LicensedQuantity: 5, AssignedQuantity: 0, Status: "idle"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create intangible asset: %v", err)
	}
	assign := model.WorkflowInstance{
		ID:           "wf-intangible-assign-ledger",
		AssetType:    model.AssetTypeIntangible,
		BusinessType: model.BusinessTypeIntangibleAssign,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"asset_id":          asset.ID,
			"target_user_id":    userID,
			"assigned_quantity": 2,
		},
	}
	if err := db.Create(&assign).Error; err != nil {
		t.Fatalf("create assign workflow: %v", err)
	}
	if err := completeIntangibleAssignWorkflow(&assign, 1001); err != nil {
		t.Fatalf("complete assign: %v", err)
	}
	if err := completeIntangibleAssignWorkflow(&assign, 1001); err != nil {
		t.Fatalf("repeat complete assign: %v", err)
	}
	var assigned model.IntangibleAsset
	db.First(&assigned, asset.ID)
	if assigned.Status != "in_use" || assigned.AssignedQuantity != 2 {
		t.Fatalf("unexpected assigned asset: %#v", assigned)
	}

	returnWF := model.WorkflowInstance{
		ID:           "wf-intangible-return-ledger",
		AssetType:    model.AssetTypeIntangible,
		BusinessType: model.BusinessTypeIntangibleReturn,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  userID,
		FormData: model.FormData{
			"asset_id":          asset.ID,
			"returned_quantity": 1,
		},
	}
	if err := db.Create(&returnWF).Error; err != nil {
		t.Fatalf("create return workflow: %v", err)
	}
	if err := completeIntangibleReturnWorkflow(&returnWF, 1001); err != nil {
		t.Fatalf("complete return: %v", err)
	}
	if err := completeIntangibleReturnWorkflow(&returnWF, 1001); err != nil {
		t.Fatalf("repeat complete return: %v", err)
	}
	var returned model.IntangibleAsset
	db.First(&returned, asset.ID)
	if returned.AssignedQuantity != 1 || returned.Status != "in_use" {
		t.Fatalf("unexpected returned asset: %#v", returned)
	}

	scrap := model.WorkflowInstance{
		ID:           "wf-intangible-scrap-ledger",
		AssetType:    model.AssetTypeIntangible,
		BusinessType: model.BusinessTypeIntangibleScrap,
		BusinessID:   asset.ID,
		CurrentStep:  3,
		TotalSteps:   3,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1,
		FormData: model.FormData{
			"asset_id":       asset.ID,
			"scrap_quantity": 4,
			"reason":         "停止订阅",
		},
	}
	if err := db.Create(&scrap).Error; err != nil {
		t.Fatalf("create scrap workflow: %v", err)
	}
	if err := completeIntangibleScrapWorkflow(&scrap, 1001); err != nil {
		t.Fatalf("complete scrap: %v", err)
	}
	var disposed model.IntangibleAsset
	db.First(&disposed, asset.ID)
	if disposed.Status != "in_use" || disposed.LicensedQuantity != 1 || disposed.AssignedQuantity != 1 {
		t.Fatalf("partial scrap must preserve the occupied license: %#v", disposed)
	}
}

func TestGeneralAssetFullLifecycleWorkflowApproval(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(1601)
	createLifecycleDeptAndUsers(t, db, deptID, "通用资产测试部",
		lifecycleUser(1602, "general_purchase", model.RolePurchase, deptID),
		lifecycleUser(1603, "general_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(1604, "general_it", model.RoleITEngineer, deptID),
		lifecycleUser(1605, "general_employee", model.RoleEmployee, deptID),
	)

	inbound := model.WorkflowInstance{
		ID:           "wf-general-full-inbound",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntryGeneral,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   4,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  1602,
		FormData: model.FormData{
			"contract_no": "HT-GEN-001",
			"asset_list": []map[string]interface{}{
				{"department_id": deptID, "category": "办公耗材", "name": "测试硒鼓", "quantity": 6, "remark": "全流程入库"},
			},
		},
	}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("create general inbound workflow: %v", err)
	}
	approveWorkflowStep(t, inbound.ID, 1603, model.RoleAssetAdmin, map[string]interface{}{"receive_note": "已收货"})
	approveWorkflowStep(t, inbound.ID, 1604, model.RoleITEngineer, map[string]interface{}{"verify_comment": "数量确认"})
	approveWorkflowStep(t, inbound.ID, 1602, model.RolePurchase, map[string]interface{}{
		"reimbursement_no":     "BX-GEN-001",
		"reimbursement_amount": 1800.0,
		"reimbursement_date":   "2026-07-14",
		"contract_no":          "HT-GEN-001",
	})

	var inboundDone model.WorkflowInstance
	db.Where("id = ?", inbound.ID).First(&inboundDone)
	if inboundDone.Status != model.WorkflowStatusCompleted {
		t.Fatalf("general inbound workflow status = %s, want completed", inboundDone.Status)
	}
	var item model.GeneralItem
	if err := db.Where("category = ? AND name = ?", "办公耗材", "测试硒鼓").First(&item).Error; err != nil {
		t.Fatalf("load general item: %v", err)
	}
	var stock model.GeneralStock
	if err := db.Where("item_id = ?", item.ID).First(&stock).Error; err != nil {
		t.Fatalf("load general stock: %v", err)
	}
	initialStock := stock.StockQuantity
	if initialStock <= 0 {
		t.Fatalf("stock after inbound should be positive, got %d", initialStock)
	}
	var inboundBatch model.GeneralStockBatch
	if err := db.Where("item_id = ?", item.ID).First(&inboundBatch).Error; err != nil {
		t.Fatalf("load inbound batch: %v", err)
	}
	if inboundBatch.Quantity != initialStock || inboundBatch.AvailableQuantity != initialStock {
		t.Fatalf("batch quantities = %d/%d, want %d", inboundBatch.Quantity, inboundBatch.AvailableQuantity, initialStock)
	}

	callJSONHandler(t, http.MethodPost, "/api/general-orders/apply", map[string]interface{}{
		"remark": "员工领用",
		"items": []map[string]interface{}{
			{"item_id": item.ID, "quantity": 2},
		},
	}, setLifecycleUserContext(1605, model.RoleEmployee), NewGeneralAssetHandler().CreateApplyOrder)
	applyWF := latestWorkflowByType(t, db, model.BusinessTypeGeneralApply)
	approveWorkflowStep(t, applyWF.ID, 1604, model.RoleITEngineer, map[string]interface{}{
		"approved_items": []interface{}{map[string]interface{}{"item_id": item.ID, "approved_quantity": 2}},
	})
	db.Where("item_id = ?", item.ID).First(&stock)
	if stock.StockQuantity != initialStock-2 {
		t.Fatalf("stock after apply = %d, want %d", stock.StockQuantity, initialStock-2)
	}

	callJSONHandler(t, http.MethodPost, "/api/general-orders/return", map[string]interface{}{
		"remark": "员工退回",
		"items": []map[string]interface{}{
			{"item_id": item.ID, "quantity": 1},
		},
	}, setLifecycleUserContext(1605, model.RoleEmployee), NewGeneralAssetHandler().CreateReturnOrder)
	returnWF := latestWorkflowByType(t, db, model.BusinessTypeGeneralReturn)
	approveWorkflowStep(t, returnWF.ID, 1604, model.RoleITEngineer, map[string]interface{}{
		"approved_items": []interface{}{map[string]interface{}{"item_id": item.ID, "approved_quantity": 1}},
	})
	db.Where("item_id = ?", item.ID).First(&stock)
	if stock.StockQuantity != initialStock-1 {
		t.Fatalf("stock after return = %d, want %d", stock.StockQuantity, initialStock-1)
	}

	callJSONHandler(t, http.MethodPost, "/api/general-items/scrap-workflow", map[string]interface{}{
		"item_id":  item.ID,
		"quantity": 1,
		"reason":   "测试报废",
	}, setLifecycleUserContext(1604, model.RoleITEngineer), NewGeneralAssetHandler().CreateScrapWorkflow)
	scrapWF := latestWorkflowByType(t, db, model.BusinessTypeGeneralScrap)
	approveWorkflowStep(t, scrapWF.ID, 1603, model.RoleAssetAdmin, map[string]interface{}{"confirm": "同意报废"})
	db.Where("item_id = ?", item.ID).First(&stock)
	if stock.StockQuantity != initialStock-2 {
		t.Fatalf("stock after scrap = %d, want %d", stock.StockQuantity, initialStock-2)
	}
}

func TestCreateGeneralItemsFromWorkflowCreatesSerialUnits(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	var category model.AssetCategory
	for _, candidate := range model.DefaultGeneralAssetCategories() {
		if candidate.Value == "general_memory" {
			category = candidate
			break
		}
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create memory category: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-general-memory-inbound", InitiatorID: 1602,
		FormData: model.FormData{"asset_list": []map[string]interface{}{
			{
				"category": "general_memory", "name": "32G DDR5 内存", "quantity": 2,
				"batch_no": "MEM-20260715", "storage_location": "上海仓库",
				"attributes": map[string]interface{}{"ddr_generation": "DDR5", "capacity_gb": 32.0, "frequency_mhz": 5600.0},
				"units": []interface{}{
					map[string]interface{}{"serial_number": "MEM-SN-001"},
					map[string]interface{}{"serial_number": "MEM-SN-002"},
				},
			},
		}},
	}
	if err := createGeneralItemsFromWorkflow(&workflow, 1604); err != nil {
		t.Fatalf("create serial inbound: %v", err)
	}
	if err := createGeneralItemsFromWorkflow(&workflow, 1604); err != nil {
		t.Fatalf("repeat serial inbound: %v", err)
	}
	var item model.GeneralItem
	if err := db.Where("category = ? AND name = ?", "general_memory", "32G DDR5 内存").First(&item).Error; err != nil {
		t.Fatalf("load memory item: %v", err)
	}
	var units []model.GeneralAssetUnit
	if err := db.Where("item_id = ?", item.ID).Order("serial_number ASC").Find(&units).Error; err != nil {
		t.Fatalf("load serial units: %v", err)
	}
	if len(units) != 2 || units[0].SerialNumber != "MEM-SN-001" || units[1].SerialNumber != "MEM-SN-002" {
		t.Fatalf("serial units = %#v", units)
	}
	var stock model.GeneralStock
	if err := db.Where("item_id = ?", item.ID).First(&stock).Error; err != nil || stock.StockQuantity != 2 {
		t.Fatalf("idempotent stock = %#v err=%v", stock, err)
	}
	var order model.GeneralInboundOrder
	if err := db.Preload("Items").Where("workflow_id = ?", workflow.ID).First(&order).Error; err != nil {
		t.Fatalf("load inbound order: %v", err)
	}
	if order.Status != model.GeneralOrderStatusCompleted || len(order.Items) != 1 || order.Items[0].Quantity != 2 {
		t.Fatalf("inbound order = %#v", order)
	}
}

func TestAdminAssetFullLifecycleWorkflowApproval(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(1701)
	createLifecycleDeptAndUsers(t, db, deptID, "行政资产测试部",
		lifecycleUser(1702, "admin_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(1703, "admin_finance", model.RoleFinance, deptID),
		lifecycleUser(1704, "admin_employee", model.RoleEmployee, deptID),
	)

	callJSONHandler(t, http.MethodPost, "/api/admin-assets/inbound-workflow", map[string]interface{}{
		"asset_no":         "XZ-FULL-001",
		"category":         "furniture",
		"name":             "测试办公桌",
		"brand":            "测试品牌",
		"model":            "A1",
		"location":         "行政仓库",
		"purchase_price":   5000.0,
		"finance_asset_no": "FIN-XZ-FULL-001",
		"original_value":   5000.0,
		"net_value":        5000.0,
	}, setLifecycleUserContext(1702, model.RoleAssetAdmin), NewAdminAssetHandler().CreateInboundWorkflow)
	inbound := latestWorkflowByType(t, db, model.BusinessTypeAdminInbound)
	approveWorkflowStep(t, inbound.ID, 1702, model.RoleAssetAdmin, map[string]interface{}{"receive_note": "已接收"})
	approveWorkflowStep(t, inbound.ID, 1703, model.RoleFinance, map[string]interface{}{"finance_note": "已建卡"})

	var asset model.AdminAsset
	if err := db.Where("asset_no = ?", "XZ-FULL-001").First(&asset).Error; err != nil {
		t.Fatalf("load admin asset: %v", err)
	}
	if asset.Status != "idle" {
		t.Fatalf("admin asset status after inbound = %s, want idle", asset.Status)
	}

	callJSONHandler(t, http.MethodPost, "/api/admin-assets/checkout-workflow", map[string]interface{}{
		"user_id": "1704",
		"remark":  "测试下发",
	}, func(c *gin.Context) {
		setLifecycleUserContext(1702, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAdminAssetHandler().CheckoutFixedWorkflow)
	checkout := workflowByTypeAndBusiness(t, db, model.BusinessTypeAdminCheckout, asset.ID)
	approveWorkflowStep(t, checkout.ID, 1704, model.RoleEmployee, nil)
	db.First(&asset, asset.ID)
	if asset.Status != "in_use" || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != 1704 {
		t.Fatalf("admin asset after checkout = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/admin-assets/return-workflow", map[string]interface{}{"remark": "测试归还"}, func(c *gin.Context) {
		setLifecycleUserContext(1704, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAdminAssetHandler().ReturnFixedWorkflow)
	returnWF := workflowByTypeAndBusiness(t, db, model.BusinessTypeAdminReturn, asset.ID)
	approveWorkflowStep(t, returnWF.ID, 1702, model.RoleAssetAdmin, map[string]interface{}{"location": "行政仓库", "disposition": "restock", "condition_report": "完好"})
	db.First(&asset, asset.ID)
	if asset.Status != "idle" || asset.ResponsibleUserID != nil {
		t.Fatalf("admin asset after return = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/admin-assets/scrap-workflow", map[string]interface{}{"reason": "破损"}, func(c *gin.Context) {
		setLifecycleUserContext(1704, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAdminAssetHandler().ScrapFixedWorkflow)
	scrapWF := workflowByTypeAndBusiness(t, db, model.BusinessTypeAdminScrap, asset.ID)
	approveWorkflowStep(t, scrapWF.ID, 1702, model.RoleAssetAdmin, map[string]interface{}{"confirm": "同意"})
	approveWorkflowStep(t, scrapWF.ID, 1703, model.RoleFinance, map[string]interface{}{"finance_confirm": "同意"})
	db.First(&asset, asset.ID)
	if asset.Status != "scrapped" {
		t.Fatalf("admin asset status after scrap = %s, want scrapped", asset.Status)
	}
}

// 单价低于固定资产阈值（默认 4000）的 IT/研发资产应流转到低值入库流程（4 步，无财务建卡）
func TestCreatePurchaseEntryRoutesLowValueByPrice(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	deptID := int64(2301)
	createLifecycleDeptAndUsers(t, db, deptID, "低值路由测试部",
		lifecycleUser(2302, "lv_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2303, "lv_it_engineer", model.RoleITEngineer, deptID),
		lifecycleUser(2304, "lv_finance", model.RoleFinance, deptID),
		lifecycleUser(2305, "lv_purchase", model.RolePurchase, deptID),
	)
	for _, assignment := range []model.DepartmentRoleAssignment{
		{ID: 23021, DepartmentID: deptID, UserID: 2302, Role: model.RoleAssetAdmin},
		{ID: 23031, DepartmentID: deptID, UserID: 2303, Role: model.RoleITEngineer},
		{ID: 23041, DepartmentID: deptID, UserID: 2304, Role: model.RoleFinance},
	} {
		if err := db.Create(&assignment).Error; err != nil {
			t.Fatalf("create department assignment: %v", err)
		}
	}

	payload := map[string]interface{}{
		"contract_name": "低值路由合同", "contract_no": "HT-LV-001",
		"supplier": "测试供应商", "supplier_address": "上海", "supplier_contact": "张三", "supplier_phone": "13800000000",
		"check_appearance": "通过", "check_attachment": "通过", "check_config": "通过", "check_safety": "通过",
		"check_aftersale": "通过", "check_function": "通过", "check_performance": "通过", "check_compatibility": "通过", "check_other": "通过",
		"asset_list": []map[string]interface{}{
			{
				"department_id": deptID, "category": "NB", "name": "低值路由笔记本",
				"quantity": 1, "price": 2000, "purchase_request_no": "PR-LV-001",
				"warranty_years": 1, "is_fixed_asset": true, "brand": "Lenovo", "model": "X1",
			},
		},
	}
	callJSONHandler(t, http.MethodPost, "/api/workflow/purchase-entry", payload, setLifecycleUserContext(2305, model.RolePurchase), NewWorkflowHandler().CreatePurchaseEntry)
	workflow := latestWorkflowByType(t, db, model.BusinessTypePurchaseEntryLowValue)
	if workflow.TotalSteps != 4 {
		t.Fatalf("low value purchase workflow total_steps = %d, want 4（无财务建卡）", workflow.TotalSteps)
	}
}

// 行政资产按单价分流：1000 ≤ 单价 < 4000 走行政低值入库（2 步，无财务建卡），完成后资产等级为低值
func TestAdminInboundRoutesLowValueByPrice(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	deptID := int64(2401)
	createLifecycleDeptAndUsers(t, db, deptID, "行政低值测试部",
		lifecycleUser(2402, "admin_lv_asset_admin", model.RoleAssetAdmin, deptID),
	)

	callJSONHandler(t, http.MethodPost, "/api/admin-assets/inbound-workflow", map[string]interface{}{
		"asset_no": "XZ-LV-001", "category": "furniture", "name": "低值办公桌",
		"location": "行政仓库", "purchase_price": 2000.0,
	}, setLifecycleUserContext(2402, model.RoleAssetAdmin), NewAdminAssetHandler().CreateInboundWorkflow)
	workflow := latestWorkflowByType(t, db, model.BusinessTypeAdminInboundLowValue)
	if workflow.TotalSteps != 2 {
		t.Fatalf("admin low value workflow total_steps = %d, want 2（无财务建卡）", workflow.TotalSteps)
	}

	// 建单时已自动完成第 1 步（采购申请），此处审批第 2 步（资产接收）后流程完成
	approveWorkflowStep(t, workflow.ID, 2402, model.RoleAssetAdmin, map[string]interface{}{"receive_note": "已接收"})

	var asset model.AdminAsset
	if err := db.Where("asset_no = ?", "XZ-LV-001").First(&asset).Error; err != nil {
		t.Fatalf("load admin low value asset: %v", err)
	}
	if asset.Status != "idle" {
		t.Fatalf("admin low value asset status = %s, want idle", asset.Status)
	}
	if asset.AssetLevel != model.AssetLevelLowValue || asset.IsFixedAsset {
		t.Fatalf("admin low value asset level = %q is_fixed = %v, want low_value/false", asset.AssetLevel, asset.IsFixedAsset)
	}
}

func TestAdminAssetListReturnsResponsibleNames(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(1751)
	user := lifecycleUser(1752, "admin_named_user", model.RoleEmployee, deptID)
	user.RealName = "张三"
	createLifecycleDeptAndUsers(t, db, deptID, "行政姓名测试部", user)
	asset := model.AdminAsset{ID: 1753, AssetNo: "XZ-NAME-001", Category: "furniture", Name: "责任人姓名测试", Status: "in_use", ResponsibleUserID: &user.ID, ResponsibleDeptID: &deptID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodGet, "/api/admin-assets", nil,
		setLifecycleUserContext(1752, model.RoleEmployee), NewAdminAssetHandler().List)
	var payload struct {
		Data []struct {
			ResponsibleUserName       string `json:"responsible_user_name"`
			ResponsibleDepartmentName string `json:"responsible_department_name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data) != 1 || payload.Data[0].ResponsibleUserName != "张三" || payload.Data[0].ResponsibleDepartmentName != "行政姓名测试部" {
		t.Fatalf("admin asset response = %#v body=%s", payload.Data, recorder.Body.String())
	}
}

func TestAdminConsumableInboundAndReturnReuseExistingOrders(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(1761)
	createLifecycleDeptAndUsers(t, db, deptID, "行政耗材测试部",
		lifecycleUser(1762, "consumable_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(1763, "consumable_employee", model.RoleEmployee, deptID),
	)
	item := model.AdminConsumableItem{ID: 1764, Category: "办公用品", Name: "可退测试耗材", Unit: "个", Enabled: true, Returnable: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.AdminConsumableStock{ID: 1765, ItemID: item.ID}).Error; err != nil {
		t.Fatal(err)
	}
	callJSONHandler(t, http.MethodPost, "/api/admin-consumables/1764/inbound-workflow", map[string]interface{}{
		"quantity": 5, "unit_price": 20.0, "remark": "采购入库",
	}, func(c *gin.Context) {
		setLifecycleUserContext(1762, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1764"}}
	}, NewAdminAssetHandler().InboundConsumableWorkflow)
	inbound := latestWorkflowByType(t, db, model.BusinessTypeAdminConsumableInbound)
	approveWorkflowStep(t, inbound.ID, 1762, model.RoleAssetAdmin, map[string]interface{}{"confirm": "验收入库"})
	var stock model.AdminConsumableStock
	if err := db.Where("item_id = ?", item.ID).First(&stock).Error; err != nil || stock.StockQuantity != 5 {
		t.Fatalf("stock after inbound = %#v err=%v", stock, err)
	}
	var inboundOrder model.AdminConsumableInboundOrder
	if err := db.Preload("Items").Where("workflow_id = ?", inbound.ID).First(&inboundOrder).Error; err != nil || len(inboundOrder.Items) != 1 {
		t.Fatalf("inbound order = %#v err=%v", inboundOrder, err)
	}
	if err := completeAdminConsumableInboundWorkflow(&inbound, 1762); err != nil {
		t.Fatalf("idempotent inbound completion: %v", err)
	}
	if err := db.Where("item_id = ?", item.ID).First(&stock).Error; err != nil || stock.StockQuantity != 5 {
		t.Fatalf("stock after repeated inbound completion = %#v err=%v", stock, err)
	}

	checkoutWF := model.WorkflowInstance{
		ID: "wf-admin-consumable-holding", AssetType: model.AssetTypeAdmin, BusinessType: model.BusinessTypeAdminConsumableApply,
		BusinessID: item.ID, InitiatorID: 1762, FormData: model.FormData{"item_id": item.ID, "target_user_id": int64(1763), "quantity": 2},
	}
	if err := completeAdminConsumableApplyWorkflow(&checkoutWF, 1762); err != nil {
		t.Fatal(err)
	}
	callJSONHandler(t, http.MethodPost, "/api/admin-consumables/1764/return-workflow", map[string]interface{}{
		"quantity": 1, "disposition": "restock", "remark": "退回一个",
	}, func(c *gin.Context) {
		setLifecycleUserContext(1763, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: "1764"}}
	}, NewAdminAssetHandler().ReturnConsumableWorkflow)
	returnWorkflow := latestWorkflowByType(t, db, model.BusinessTypeAdminConsumableReturn)
	approveWorkflowStep(t, returnWorkflow.ID, 1762, model.RoleAssetAdmin, map[string]interface{}{"condition_report": "完好"})
	if err := db.Where("item_id = ?", item.ID).First(&stock).Error; err != nil || stock.StockQuantity != 4 {
		t.Fatalf("stock after return = %#v err=%v", stock, err)
	}
	var returnOrder model.AdminConsumableReturnOrder
	if err := db.Preload("Items").Where("workflow_id = ?", returnWorkflow.ID).First(&returnOrder).Error; err != nil || len(returnOrder.Items) != 1 || returnOrder.Items[0].Quantity != 1 {
		t.Fatalf("return order = %#v err=%v", returnOrder, err)
	}
	if err := completeAdminConsumableReturnWorkflow(&returnWorkflow, 1762, map[string]interface{}{"condition_report": "重复回调"}); err != nil {
		t.Fatalf("idempotent return completion: %v", err)
	}
	if err := db.Where("item_id = ?", item.ID).First(&stock).Error; err != nil || stock.StockQuantity != 4 {
		t.Fatalf("stock after repeated return completion = %#v err=%v", stock, err)
	}
}

func TestAdminConsumableMasterCreationCannotBypassInboundWorkflow(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/admin-consumables", map[string]interface{}{
		"category": "办公用品", "name": "禁止初始库存", "stock_quantity": 3,
	}, setLifecycleUserContext(1772, model.RoleAssetAdmin), NewAdminAssetHandler().CreateConsumable)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var count int64
	if err := db.Model(&model.AdminConsumableItem{}).Where("name = ?", "禁止初始库存").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("created item count=%d err=%v", count, err)
	}
}

func TestIntangibleAssetFullLifecycleWorkflowApproval(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(1801)
	createLifecycleDeptAndUsers(t, db, deptID, "无形资产测试部",
		lifecycleUser(1802, "intangible_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(1803, "intangible_finance", model.RoleFinance, deptID),
		lifecycleUser(1804, "intangible_employee", model.RoleEmployee, deptID),
	)

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/inbound-workflow", map[string]interface{}{
		"asset_no":          "WX-FULL-001",
		"category":          "software_license",
		"name":              "测试软件授权",
		"version":           "2026",
		"license_key":       "LIC-WX-FULL-001",
		"licensed_quantity": 3,
		"purchase_price":    3000.0,
	}, setLifecycleUserContext(1802, model.RoleAssetAdmin), NewIntangibleAssetHandler().CreateInboundWorkflow)
	inbound := latestWorkflowByType(t, db, model.BusinessTypeIntangibleInbound)
	approveWorkflowStep(t, inbound.ID, 1802, model.RoleAssetAdmin, map[string]interface{}{"register_note": "已登记"})
	approveWorkflowStep(t, inbound.ID, 1803, model.RoleFinance, map[string]interface{}{"finance_note": "已确认"})

	var asset model.IntangibleAsset
	if err := db.Where("asset_no = ?", "WX-FULL-001").First(&asset).Error; err != nil {
		t.Fatalf("load intangible asset: %v", err)
	}
	if asset.Status != "idle" || asset.LicensedQuantity != 3 {
		t.Fatalf("intangible after inbound = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/assign-workflow", map[string]interface{}{
		"target_user_id":    "1804",
		"assigned_quantity": 2,
		"remark":            "测试授权",
	}, func(c *gin.Context) {
		setLifecycleUserContext(1802, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewIntangibleAssetHandler().AssignWorkflow)
	assign := workflowByTypeAndBusiness(t, db, model.BusinessTypeIntangibleAssign, asset.ID)
	approveWorkflowStep(t, assign.ID, 1804, model.RoleEmployee, nil)
	db.First(&asset, asset.ID)
	if asset.Status != "in_use" || asset.AssignedQuantity != 2 {
		t.Fatalf("intangible after assign = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/return-workflow", map[string]interface{}{
		"returned_quantity": 2,
		"remark":            "测试回收",
	}, func(c *gin.Context) {
		setLifecycleUserContext(1804, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewIntangibleAssetHandler().ReturnWorkflow)
	returnWF := workflowByTypeAndBusiness(t, db, model.BusinessTypeIntangibleReturn, asset.ID)
	approveWorkflowStep(t, returnWF.ID, 1802, model.RoleAssetAdmin, nil)
	db.First(&asset, asset.ID)
	if asset.Status != "idle" || asset.AssignedQuantity != 0 {
		t.Fatalf("intangible after return = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/scrap-workflow", map[string]interface{}{"reason": "停止使用"}, func(c *gin.Context) {
		setLifecycleUserContext(1802, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewIntangibleAssetHandler().ScrapWorkflow)
	scrap := workflowByTypeAndBusiness(t, db, model.BusinessTypeIntangibleScrap, asset.ID)
	approveWorkflowStep(t, scrap.ID, 1802, model.RoleAssetAdmin, map[string]interface{}{"confirm": "同意"})
	approveWorkflowStep(t, scrap.ID, 1803, model.RoleFinance, map[string]interface{}{"finance_confirm": "同意"})
	db.First(&asset, asset.ID)
	if asset.Status != "disposed" {
		t.Fatalf("intangible status after scrap = %s, want disposed", asset.Status)
	}
}

func TestIntangibleAssignWorkflowRejectsOutOfScopeTarget(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	managedDeptID := int64(1831)
	otherDeptID := int64(1832)
	admin := lifecycleUser(1833, "scoped_intangible_admin", model.RoleAssetAdmin, managedDeptID)
	otherUser := lifecycleUser(1834, "out_of_scope_intangible_user", model.RoleEmployee, otherDeptID)
	createLifecycleDeptAndUsers(t, db, managedDeptID, "受管部门", admin)
	createLifecycleDeptAndUsers(t, db, otherDeptID, "范围外部门", otherUser)
	if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: managedDeptID, UserID: admin.ID, Role: model.RoleAssetAdmin}).Error; err != nil {
		t.Fatal(err)
	}
	asset := model.IntangibleAsset{ID: 1835, AssetNo: "WX-SCOPE-001", Category: "software_license", Name: "范围测试许可", LicensedQuantity: 2, Status: IntangibleStatusIdle}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/intangible-assets/1835/assign-workflow", map[string]interface{}{
		"target_user_id": otherUser.ID, "assigned_quantity": 1,
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1835"}}
	}, NewIntangibleAssetHandler().AssignWorkflow)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestIntangibleAssignmentsTrackExactTargetsAndPartialScrap(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(1851)
	admin := lifecycleUser(1852, "intangible_target_admin", model.RoleAssetAdmin, deptID)
	employee := lifecycleUser(1853, "intangible_target_employee", model.RoleEmployee, deptID)
	employee.RealName = "李四"
	finance := lifecycleUser(1854, "intangible_target_finance", model.RoleFinance, deptID)
	otherEmployee := lifecycleUser(1856, "intangible_other_employee", model.RoleEmployee, deptID)
	createLifecycleDeptAndUsers(t, db, deptID, "研发中心", admin, employee, finance, otherEmployee)
	asset := model.IntangibleAsset{ID: 1855, AssetNo: "WX-TARGET-001", Category: "software_license", Name: "目标授权测试", LicensedQuantity: 5, Status: IntangibleStatusIdle}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}

	missingTarget := callGeneralLifecycleHandler(t, http.MethodPost, "/api/intangible-assets/1855/assign-workflow", map[string]interface{}{
		"assigned_quantity": 1,
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1855"}}
	}, NewIntangibleAssetHandler().AssignWorkflow)
	if missingTarget.Code != http.StatusBadRequest {
		t.Fatalf("missing target status=%d body=%s", missingTarget.Code, missingTarget.Body.String())
	}

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/1855/assign-workflow", map[string]interface{}{
		"target_user_id": employee.ID, "assigned_quantity": 2,
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1855"}}
	}, NewIntangibleAssetHandler().AssignWorkflow)
	userAssign := latestWorkflowByType(t, db, model.BusinessTypeIntangibleAssign)
	denied := callGeneralLifecycleHandler(t, http.MethodPost, "/api/workflow/"+userAssign.ID+"/handle", map[string]interface{}{
		"action": model.StepActionApprove, "form_data": map[string]interface{}{},
	}, func(c *gin.Context) {
		setLifecycleUserContext(otherEmployee.ID, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: userAssign.ID}}
	}, NewWorkflowHandler().HandleStep)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("non-target user approval status=%d body=%s", denied.Code, denied.Body.String())
	}
	approveWorkflowStep(t, userAssign.ID, employee.ID, model.RoleEmployee, nil)

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/1855/assign-workflow", map[string]interface{}{
		"target_department_id": deptID, "assigned_quantity": 1,
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1855"}}
	}, NewIntangibleAssetHandler().AssignWorkflow)
	departmentAssign := latestWorkflowByType(t, db, model.BusinessTypeIntangibleAssign)
	approveWorkflowStep(t, departmentAssign.ID, employee.ID, model.RoleEmployee, nil)

	var departmentItem model.IntangibleOutboundOrderItem
	if err := db.Joins("JOIN intangible_outbound_orders o ON o.id = intangible_outbound_order_items.order_id").
		Where("o.workflow_id = ?", departmentAssign.ID).First(&departmentItem).Error; err != nil {
		t.Fatal(err)
	}
	list := callGeneralLifecycleHandler(t, http.MethodGet, "/api/intangible-assets", nil, setLifecycleUserContext(admin.ID, model.RoleAssetAdmin), NewIntangibleAssetHandler().List)
	if body := list.Body.String(); !strings.Contains(body, "李四") || !strings.Contains(body, "研发中心") {
		t.Fatalf("assignment names missing from response: %s", body)
	}

	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/1855/return-workflow", map[string]interface{}{
		"allocation_item_id": departmentItem.ID, "returned_quantity": 1, "remark": "部门授权回收",
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1855"}}
	}, NewIntangibleAssetHandler().ReturnWorkflow)
	returnWorkflow := latestWorkflowByType(t, db, model.BusinessTypeIntangibleReturn)
	approveWorkflowStep(t, returnWorkflow.ID, admin.ID, model.RoleAssetAdmin, nil)
	if err := db.First(&departmentItem, departmentItem.ID).Error; err != nil || departmentItem.ReturnedQuantity != 1 {
		t.Fatalf("returned allocation item=%#v err=%v", departmentItem, err)
	}

	overScrap := callGeneralLifecycleHandler(t, http.MethodPost, "/api/intangible-assets/1855/scrap-workflow", map[string]interface{}{
		"scrap_quantity": 4, "reason": "超过可注销量",
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1855"}}
	}, NewIntangibleAssetHandler().ScrapWorkflow)
	if overScrap.Code != http.StatusBadRequest {
		t.Fatalf("over scrap status=%d body=%s", overScrap.Code, overScrap.Body.String())
	}
	callJSONHandler(t, http.MethodPost, "/api/intangible-assets/1855/scrap-workflow", map[string]interface{}{
		"scrap_quantity": 3, "reason": "注销闲置授权",
	}, func(c *gin.Context) {
		setLifecycleUserContext(admin.ID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: "1855"}}
	}, NewIntangibleAssetHandler().ScrapWorkflow)
	scrapWorkflow := latestWorkflowByType(t, db, model.BusinessTypeIntangibleScrap)
	approveWorkflowStep(t, scrapWorkflow.ID, admin.ID, model.RoleAssetAdmin, nil)
	approveWorkflowStep(t, scrapWorkflow.ID, finance.ID, model.RoleFinance, nil)
	if err := db.First(&asset, asset.ID).Error; err != nil || asset.LicensedQuantity != 2 || asset.AssignedQuantity != 2 || asset.Status != IntangibleStatusInUse {
		t.Fatalf("asset after partial scrap=%#v err=%v", asset, err)
	}
	var scrapItem model.IntangibleScrapOrderItem
	if err := db.Joins("JOIN intangible_scrap_orders o ON o.id = intangible_scrap_order_items.order_id").Where("o.workflow_id = ?", scrapWorkflow.ID).First(&scrapItem).Error; err != nil || scrapItem.Quantity != 3 {
		t.Fatalf("scrap item=%#v err=%v", scrapItem, err)
	}
}

func TestITAssetFullLifecycleWorkflowApproval(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(2101)
	dept := model.Department{ID: deptID, Name: "IT测试部", Code: "IT2101"}
	users := []model.User{
		lifecycleUser(2102, "purchase", model.RolePurchase, deptID),
		lifecycleUser(2103, "asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2104, "it_engineer", model.RoleITEngineer, deptID),
		lifecycleUser(2105, "finance", model.RoleFinance, deptID),
		lifecycleUser(2106, "employee", model.RoleEmployee, deptID),
	}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatalf("create dept: %v", err)
	}
	for _, user := range users {
		if err := db.Create(&user).Error; err != nil {
			t.Fatalf("create user %s: %v", user.Username, err)
		}
	}
	if err := db.Create(&model.DepartmentRoleAssignment{
		DepartmentID: deptID,
		UserID:       2104,
		Role:         model.RoleITEngineer,
	}).Error; err != nil {
		t.Fatalf("create IT engineer department role: %v", err)
	}
	locations, err := json.Marshal([]model.PersonnelStorageLocation{
		{
			Name:   "工位A",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleITEngineer: {2104},
			},
		},
		{
			Name:   "仓库A",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleITEngineer: {2104},
				model.RoleAssetAdmin: {2103},
				model.RoleFinance:    {2105},
				model.RolePurchase:   {2102},
			},
		},
	})
	if err != nil {
		t.Fatalf("encode IT lifecycle location scope: %v", err)
	}
	if err := db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(locations)}).Error; err != nil {
		t.Fatalf("create IT lifecycle location scope: %v", err)
	}

	inbound := model.WorkflowInstance{
		ID:           "wf-it-full-inbound",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  2102,
		FormData: model.FormData{
			"contract_no": "HT-IT-001",
			"asset_list": []interface{}{
				map[string]interface{}{"department_id": deptID, "category": "笔记本", "name": "ThinkPad", "quantity": 1, "price": 12000.0},
			},
		},
	}
	if err := db.Create(&inbound).Error; err != nil {
		t.Fatalf("create inbound workflow: %v", err)
	}
	approveWorkflowStep(t, inbound.ID, 2103, model.RoleAssetAdmin, map[string]interface{}{
		"asset_receive_details": []interface{}{
			map[string]interface{}{"asset_no": "IT-FULL-001", "brand": "Lenovo", "model": "X1", "sn": "SN-IT-FULL-001", "location": "仓库A"},
		},
	})
	var asset model.ITAsset
	if err := db.Where("asset_no = ?", "IT-FULL-001").First(&asset).Error; err != nil {
		t.Fatalf("load inbound asset: %v", err)
	}
	if asset.Status != model.ITAssetStatusIdle {
		t.Fatalf("asset status after receive = %s, want idle", asset.Status)
	}
	approveWorkflowStep(t, inbound.ID, 2104, model.RoleITEngineer, map[string]interface{}{
		"it_assign_details": []interface{}{
			map[string]interface{}{"cpu": "i7", "memory": "32G", "storage": "1T"},
		},
	})
	approveWorkflowStep(t, inbound.ID, 2102, model.RolePurchase, map[string]interface{}{
		"reimbursement_no":     "BX-IT-001",
		"reimbursement_amount": 12000.0,
		"reimbursement_date":   "2026-07-14",
		"contract_no":          "HT-IT-001",
	})
	approveWorkflowStep(t, inbound.ID, 2105, model.RoleFinance, map[string]interface{}{
		"finance_card_details": []interface{}{
			map[string]interface{}{"asset_id": asset.ID, "finance_asset_no": "FIN-IT-001", "original_value": 12000.0, "net_value": 12000.0},
		},
	})
	var inboundDone model.WorkflowInstance
	db.Where("id = ?", inbound.ID).First(&inboundDone)
	if inboundDone.Status != model.WorkflowStatusCompleted {
		t.Fatalf("inbound workflow status = %s, want completed", inboundDone.Status)
	}

	callJSONHandler(t, http.MethodPost, "/api/assets/allocate", map[string]interface{}{
		"user_id":       "2106",
		"department_id": "2101",
		"location":      "工位A",
		"ownership":     "personal",
	}, func(c *gin.Context) {
		setLifecycleUserContext(2104, model.RoleITEngineer)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAssetHandler().Allocate)
	var receive model.WorkflowInstance
	if err := db.Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeAssetReceive, asset.ID, model.WorkflowStatusPending).First(&receive).Error; err != nil {
		t.Fatalf("load asset receive workflow: %v", err)
	}
	approveWorkflowStep(t, receive.ID, 2106, model.RoleEmployee, nil)
	db.First(&asset, asset.ID)
	if asset.Status != model.ITAssetStatusInUse || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != 2106 {
		t.Fatalf("asset after receive = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/assets/request-return", map[string]interface{}{"remark": "测试归还"}, func(c *gin.Context) {
		setLifecycleUserContext(2106, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAssetHandler().RequestReturn)
	var returnWF model.WorkflowInstance
	if err := db.Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeReturn, asset.ID, model.WorkflowStatusPending).First(&returnWF).Error; err != nil {
		t.Fatalf("load return workflow: %v", err)
	}
	approveWorkflowStep(t, returnWF.ID, 2104, model.RoleITEngineer, map[string]interface{}{"return_location": "仓库A", "condition": "good"})
	db.First(&asset, asset.ID)
	if asset.Status != model.ITAssetStatusIdle || asset.ResponsibleUserID != nil {
		t.Fatalf("asset after return = %#v", asset)
	}

	callJSONHandler(t, http.MethodPost, "/api/assets/scrap", map[string]interface{}{"scrap_reason": "老化", "disposal_type": "scrap"}, func(c *gin.Context) {
		setLifecycleUserContext(2106, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAssetHandler().CreateScrapWorkflow)
	var scrapWF model.WorkflowInstance
	if err := db.Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeScrap, asset.ID, model.WorkflowStatusPending).First(&scrapWF).Error; err != nil {
		t.Fatalf("load scrap workflow: %v", err)
	}
	approveWorkflowStep(t, scrapWF.ID, 2104, model.RoleITEngineer, map[string]interface{}{"it_value": "none"})
	approveWorkflowStep(t, scrapWF.ID, 2103, model.RoleAssetAdmin, map[string]interface{}{"asset_admin_check": "ok"})
	approveWorkflowStep(t, scrapWF.ID, 2105, model.RoleFinance, map[string]interface{}{"original_value_confirmed": 12000.0})
	approveWorkflowStep(t, scrapWF.ID, 2102, model.RolePurchase, map[string]interface{}{"scrap_mode": "scrap"})
	db.First(&asset, asset.ID)
	if asset.Status != model.ITAssetStatusDisposed {
		t.Fatalf("asset status after scrap = %s, want disposed", asset.Status)
	}
}

func TestITReturnRequiresDispositionForEveryBoundComponent(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(2201)
	createLifecycleDeptAndUsers(t, db, deptID, "IT组件回收测试部",
		lifecycleUser(2202, "component_it", model.RoleITEngineer, deptID),
		lifecycleUser(2203, "component_employee", model.RoleEmployee, deptID),
	)
	if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: deptID, UserID: 2202}).Error; err != nil {
		t.Fatalf("create live IT engineer assignment: %v", err)
	}
	if err := model.SavePersonnelStorageLocations([]model.PersonnelStorageLocation{{Name: "上海仓库", Source: model.StorageLocationSourceManual}}); err != nil {
		t.Fatal(err)
	}
	host := model.ITAsset{
		ID: 2204, AssetNo: "IT-COMPONENT-RETURN", Category: model.CategoryPC, Name: "组件回收主机", Status: model.ITAssetStatusInUse,
		ResponsibleUserID: &[]int64{2203}[0], ResponsibleDepartmentID: &deptID, Location: "员工工位",
	}
	if err := db.Create(&host).Error; err != nil {
		t.Fatal(err)
	}
	var category model.AssetCategory
	for _, candidate := range model.DefaultGeneralAssetCategories() {
		if candidate.Value == "general_memory" {
			category = candidate
			break
		}
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	item := model.GeneralItem{DepartmentID: &deptID, Category: category.Value, Name: "主机绑定内存", Unit: "条", Enabled: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	inventory := service.NewGeneralInventoryService(db)
	attributes := model.JSONAttributes{"ddr_generation": "DDR5", "capacity_gb": 32.0}
	if err := inventory.PostInbound(service.GeneralInboundPosting{
		PostingKey: "component-return-in", ItemID: item.ID, Quantity: 2, BatchNo: "MEM-RETURN", StorageLocation: "上海仓库", OperatorID: 2202,
		Attributes: attributes, Units: []service.GeneralUnitInput{{SerialNumber: "MEM-RETURN-1"}, {SerialNumber: "MEM-RETURN-2"}},
	}); err != nil {
		t.Fatal(err)
	}
	var units []model.GeneralAssetUnit
	if err := db.Where("item_id = ?", item.ID).Order("serial_number ASC").Find(&units).Error; err != nil || len(units) != 2 {
		t.Fatalf("units = %#v err=%v", units, err)
	}
	allocations, err := inventory.PostOutbound(service.GeneralOutboundPosting{
		PostingKey: "component-return-out", ItemID: item.ID, Quantity: 2, UnitIDs: []int64{units[0].ID, units[1].ID}, OperatorID: 2202,
		Target: service.GeneralTarget{Type: model.GeneralTargetITAsset, ITAssetID: host.ID},
	})
	if err != nil || len(allocations) != 2 {
		t.Fatalf("allocations = %#v err=%v", allocations, err)
	}
	if bound, err := inventory.ListITBoundComponents(host.ID); err != nil || len(bound) != 2 {
		t.Fatalf("bound components before return = %#v err=%v", bound, err)
	}

	callJSONHandler(t, http.MethodPost, "/api/assets/request-return", map[string]interface{}{"remark": "主机和组件一起回收"}, func(c *gin.Context) {
		setLifecycleUserContext(2203, model.RoleEmployee)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(host.ID, 10)}}
	}, NewAssetHandler().RequestReturn)
	var workflow model.WorkflowInstance
	if err := db.Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeReturn, host.ID, model.WorkflowStatusPending).First(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	componentIDs := toInt64Slice(workflow.FormData["bound_component_allocation_ids"])
	if len(componentIDs) != 2 {
		t.Fatalf("workflow component ids = %#v", componentIDs)
	}

	if err := executeWorkflowActionServiceForTest(t, db, &workflow, 2202, model.RoleITEngineer, map[string]interface{}{
		"return_location": "上海仓库",
		"component_inspections": []interface{}{
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 1, "disposition": model.GeneralDispositionRestock, "target_storage_location": "上海仓库"},
		},
	}); err == nil {
		t.Fatal("host return accepted without every component disposition")
	}
	if err := db.First(&host, host.ID).Error; err != nil || host.Status != model.ITAssetStatusPendingReturn {
		t.Fatalf("host changed after rejected inspection = %#v err=%v", host, err)
	}

	approveWorkflowStep(t, workflow.ID, 2202, model.RoleITEngineer, map[string]interface{}{
		"return_location": "上海仓库",
		"component_inspections": []interface{}{
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 1, "disposition": model.GeneralDispositionRestock, "target_storage_location": "上海仓库"},
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[1].ID), "quantity": 1, "disposition": model.GeneralDispositionKeepBound},
		},
	})
	if err := db.First(&host, host.ID).Error; err != nil || host.Status != model.ITAssetStatusIdle {
		t.Fatalf("host after return = %#v err=%v", host, err)
	}
	var storedAllocations []model.GeneralAssetAllocation
	if err := db.Where("id IN ?", []int64{allocations[0].ID, allocations[1].ID}).Order("id ASC").Find(&storedAllocations).Error; err != nil {
		t.Fatal(err)
	}
	statuses := map[string]int{}
	for _, allocation := range storedAllocations {
		statuses[allocation.Status]++
	}
	if statuses[model.GeneralAllocationStatusReturned] != 1 || statuses[model.GeneralAllocationStatusActive] != 1 {
		t.Fatalf("component allocation statuses = %#v", storedAllocations)
	}
	var componentReturn model.GeneralReturnOrder
	if err := db.Preload("Items").Where("workflow_id = ?", workflow.ID).First(&componentReturn).Error; err != nil {
		t.Fatal(err)
	}
	if componentReturn.Status != model.GeneralOrderStatusCompleted || len(componentReturn.Items) != 2 {
		t.Fatalf("component return order = %#v", componentReturn)
	}
}

func TestResolveWorkflowPendingRolesUsesTemplateRole(t *testing.T) {
	withWorkflowHandlerTemplateTestDB(t)
	if err := model.DB.Create(&model.WorkflowTemplate{
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeRepair,
		Name:         "维修流程",
		Enabled:      true,
		Steps: model.WorkflowTemplateSteps{
			{StepNo: 1, Role: model.RoleEmployee, Name: "员工提交"},
			{StepNo: 2, Role: model.RoleAssetAdmin, Name: "管理员处理"},
		},
	}).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}

	workflow := &model.WorkflowInstance{
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeRepair,
		CurrentStep:  2,
		CurrentRole:  model.RoleITEngineer,
	}

	roles := resolveWorkflowPendingRolesForInstance(workflow)
	if !containsString(roles, model.RoleAssetAdmin) {
		t.Fatalf("expected pending roles to include asset_admin from template, got %v", roles)
	}
	if !containsString(roles, model.RoleITEngineer) {
		t.Fatalf("expected collaborative it_engineer role, got %v", roles)
	}
}

func TestResolveWorkflowPendingUserIDsForEmployeeSteps(t *testing.T) {
	transfer := &model.WorkflowInstance{
		BusinessType: model.BusinessTypeTransfer,
		CurrentStep:  3,
		CurrentRole:  model.RoleEmployee,
		TotalSteps:   3,
		InitiatorID:  10,
		FormData:     model.FormData{"target_user_id": "42"},
	}
	if got := resolveWorkflowPendingUserIDsForRole(transfer, model.RoleEmployee); len(got) != 1 || got[0] != 42 {
		t.Fatalf("expected transfer target user 42, got %v", got)
	}

	generic := &model.WorkflowInstance{
		BusinessType: "custom_employee_flow",
		CurrentStep:  1,
		InitiatorID:  77,
	}
	if got := resolveWorkflowPendingUserIDsForRole(generic, model.RoleEmployee); len(got) != 1 || got[0] != 77 {
		t.Fatalf("expected generic employee step to return initiator 77, got %v", got)
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestBuildPurchaseEntryStep2ResponseData_TunnelsCreatedAssetIDs(t *testing.T) {
	wf := &model.WorkflowInstance{
		FormData: map[string]interface{}{
			"created_asset_ids": []string{"123456789012345678", "987654321098765432"},
		},
	}
	resp := buildPurchaseEntryStep2ResponseData(wf)

	ids, ok := resp["created_asset_ids"].([]string)
	if !ok {
		t.Fatalf("created_asset_ids 应为 []string 以避免 Snowflake ID 精度丢失，实际类型 %T", resp["created_asset_ids"])
	}
	if len(ids) != 2 || ids[0] != "123456789012345678" || ids[1] != "987654321098765432" {
		t.Fatalf("created_asset_ids 透传不正确: %#v", ids)
	}
	if resp["workflow"] != wf {
		t.Fatalf("workflow 应原样回传")
	}
}

func TestBuildPurchaseEntryStep2ResponseData_NoAssets(t *testing.T) {
	wf := &model.WorkflowInstance{FormData: map[string]interface{}{}}
	resp := buildPurchaseEntryStep2ResponseData(wf)
	ids, ok := resp["created_asset_ids"].([]string)
	if !ok || len(ids) != 0 {
		t.Fatalf("无资产时应为空 []string，实际 %#v", resp["created_asset_ids"])
	}
}

func TestValidatePurchaseReceiveAssetDepartments_RequiresSelectedDepartment(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	formData := model.FormData{
		"asset_list": []interface{}{
			map[string]interface{}{
				"department_id": 0,
				"name":          "显示器",
			},
		},
	}
	workflow := model.WorkflowInstance{
		ID: "wf-purchase-department-required", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry, CurrentStep: 2,
		CurrentRole: model.RoleAssetAdmin, TotalSteps: 5, FormData: formData,
	}
	err := executeWorkflowActionServiceForTest(t, db, &workflow, 25501, model.RoleAssetAdmin, nil)
	if err == nil {
		t.Fatal("expected missing department to fail validation")
	}
	if got := err.Error(); !strings.Contains(got, "资产清单第1行需要选择部门") {
		t.Fatalf("unexpected error: %s", got)
	}
}

func TestCreateAssetFromWorkflowIdle_PrefersPurchaseDepartmentOverLocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "purchase-department-priority.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateDepartmentPathCache()
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(&model.Department{}, &model.ITAsset{}, &model.Asset{}, &model.WorkflowInstance{}, &model.AppSetting{}, &model.License{}); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateDepartmentPathCache()

	rootID := int64(82)
	departments := []model.Department{
		{ID: 11, Name: "创新探索部", Code: "DEP11"},
		{ID: rootID, Name: "苏州同元软控", Code: "ROOT82"},
		{ID: 88, Name: "西部区域公司", Code: "WEST88", ParentID: &rootID},
	}
	for _, dept := range departments {
		if err := db.Create(&dept).Error; err != nil {
			t.Fatalf("create department %d: %v", dept.ID, err)
		}
	}

	workflow := &model.WorkflowInstance{
		ID:           "wf-purchase-idle-priority",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		CreatedAt:    time.Date(2026, 7, 3, 9, 0, 0, 0, time.Local),
		FormData: model.FormData{
			"asset_list": []interface{}{
				map[string]interface{}{
					"department_id":       int64(11),
					"category":            "MON",
					"name":                "M2721PL显示器",
					"quantity":            1,
					"price":               1350,
					"purchase_request_no": "S26000816",
					"warranty_years":      2,
				},
			},
			"asset_receive_details": []interface{}{
				map[string]interface{}{
					"asset_no": "TY-MON-403400270009",
					"category": "MON",
					"location": "武汉",
					"brand":    "来酷",
					"model":    "M2721PL",
					"sn":       "SN-270009",
				},
			},
		},
	}

	if err := executeWorkflowActionServiceForTest(t, db, workflow, 25601, model.RoleAssetAdmin, nil); err != nil {
		t.Fatalf("create purchase assets through shared service: %v", err)
	}

	var asset model.ITAsset
	if err := db.Where("asset_no = ?", "TY-MON-403400270009").First(&asset).Error; err != nil {
		t.Fatalf("expected asset to be created: %v", err)
	}
	if asset.ResponsibleDepartmentID == nil {
		t.Fatal("expected responsible department to be assigned")
	}
	if got := *asset.ResponsibleDepartmentID; got != 11 {
		t.Fatalf("expected purchase department 11 to win over location mapping, got %d", got)
	}
}

func setupPurchaseIdleAtomicTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "purchase-idle-atomic.db")
	db, err := gorm.Open(sqlite.Open(dbPath+"?_busy_timeout=5000"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.Department{},
		&model.ITAsset{},
		&model.Asset{},
		&model.WorkflowInstance{},
		&model.AppSetting{},
		&model.License{},
	); err != nil {
		t.Fatalf("migrate purchase idle tables: %v", err)
	}
	model.DB = db
	model.InvalidateDepartmentPathCache()
	t.Cleanup(func() {
		model.InvalidateDepartmentPathCache()
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})

	rootID := int64(82)
	departments := []model.Department{
		{ID: rootID, Name: "苏州同元软控", Code: "ROOT-82"},
		{ID: 97, Name: "创新探索部", Code: "DEP-97", ParentID: &rootID},
	}
	for i := range departments {
		if err := db.Create(&departments[i]).Error; err != nil {
			t.Fatalf("create department %d: %v", departments[i].ID, err)
		}
	}
	return db
}

func purchaseIdleTestDetail(assetNo, sn, location string) map[string]interface{} {
	return map[string]interface{}{
		"asset_no": assetNo,
		"brand":    "测试品牌",
		"category": "PC",
		"location": location,
		"model":    "测试型号",
		"name":     "采购设备",
		"sn":       sn,
	}
}

func purchaseIdleTestWorkflow(id string, quantity int, details []interface{}) *model.WorkflowInstance {
	return &model.WorkflowInstance{
		ID:           id,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		CreatedAt:    time.Date(2026, 8, 27, 9, 0, 0, 0, time.Local),
		FormData: model.FormData{
			"asset_list": []interface{}{
				map[string]interface{}{
					"category": "PC", "department_id": int64(97), "name": "采购设备",
					"price": 1000, "purchase_request_no": "PR-IDLE", "quantity": quantity, "warranty_years": 3,
				},
			},
			"asset_receive_details": details,
		},
	}
}

func TestCreateAssetFromWorkflowIdle_RollsBackBatchOnCreateError(t *testing.T) {
	db := setupPurchaseIdleAtomicTestDB(t)
	conflict := model.ITAsset{
		ID: 7401, AssetNo: "TY-PC-IDLE-CONFLICT", SN: "SN-EXISTING",
		Category: "PC", Name: "已有资产", Status: model.ITAssetStatusIdle,
	}
	if err := db.Create(&conflict).Error; err != nil {
		t.Fatalf("create conflict asset: %v", err)
	}
	workflow := purchaseIdleTestWorkflow("wf-idle-atomic-rollback", 2, []interface{}{
		purchaseIdleTestDetail("TY-PC-IDLE-FIRST", "SN-IDLE-FIRST", "成都"),
		purchaseIdleTestDetail("TY-PC-IDLE-CONFLICT", "SN-IDLE-SECOND", "武汉"),
	})

	if err := executeWorkflowActionServiceForTest(t, db, workflow, 27201, model.RoleAssetAdmin, nil); err == nil {
		t.Fatal("expected batch creation error")
	}
	var firstCount int64
	db.Model(&model.ITAsset{}).Where("asset_no = ?", "TY-PC-IDLE-FIRST").Count(&firstCount)
	if firstCount != 0 {
		t.Fatalf("first asset survived failed batch: %d", firstCount)
	}
	if len(toInt64Slice(workflow.FormData["created_asset_ids"])) != 0 {
		t.Fatalf("failed batch stored created ids: %#v", workflow.FormData["created_asset_ids"])
	}
}

func TestCreateAssetFromWorkflowIdle_CustomNumberDoesNotConsumeSequence(t *testing.T) {
	db := setupPurchaseIdleAtomicTestDB(t)
	workflow := purchaseIdleTestWorkflow("wf-idle-custom-asset-number", 1, []interface{}{
		purchaseIdleTestDetail("TY-PC-IDLE-CUSTOM", "SN-IDLE-CUSTOM", "成都"),
	})

	if err := executeWorkflowActionServiceForTest(t, db, workflow, 27451, model.RoleAssetAdmin, nil); err != nil {
		t.Fatalf("create custom-numbered asset: %v", err)
	}
	var settingCount int64
	if err := db.Model(&model.AppSetting{}).Where("`key` LIKE ?", "asset_no_seq_%").Count(&settingCount).Error; err != nil {
		t.Fatalf("count asset number settings: %v", err)
	}
	if settingCount != 0 {
		t.Fatalf("custom asset number consumed automatic sequence: %d settings", settingCount)
	}
}

func TestToInt64Value_PreservesLargeSnowflakeID(t *testing.T) {
	big := int64(1551179932078374912) // > 2^53, mod 256 != 0, 会被 float64 改写
	// 模拟 UseNumber 后从 JSON 解析得到的 json.Number
	num := json.Number(strconv.FormatInt(big, 10))
	got := toInt64Value(num)
	if got != big {
		t.Fatalf("json.Number 精度丢失: got %d want %d", got, big)
	}
	// 兼容旧 float64 / int64 / string 路径不回归
	if toInt64Value(float64(60)) != 60 {
		t.Fatalf("float64 回归")
	}
	if toInt64Value(int64(60)) != 60 {
		t.Fatalf("int64 回归")
	}
	if toInt64Value("60") != 60 {
		t.Fatalf("string 回归")
	}
}

func TestFormDataInt64_And_Float64(t *testing.T) {
	fd := map[string]interface{}{
		"pending_user_id": json.Number("1551179932078374912"),
		"quantity":        json.Number("3"),
		"price":           json.Number("199.5"),
	}
	if got := formDataInt64(fd, "pending_user_id"); got != 1551179932078374912 {
		t.Fatalf("formDataInt64 大 ID 精度丢失: %d", got)
	}
	if got := formDataInt64(nil, "x"); got != 0 {
		t.Fatalf("nil map 应返回 0")
	}
	if got := formDataInt64(fd, "missing"); got != 0 {
		t.Fatalf("缺键应返回 0")
	}
	if got := formDataFloat64(fd, "price"); got != 199.5 {
		t.Fatalf("formDataFloat64 price 错: %v", got)
	}
	if got := formDataFloat64(fd, "quantity"); got != 3 {
		t.Fatalf("formDataFloat64 quantity 错: %v", got)
	}
}

func TestToInt64Value_FromFormDataAssetID(t *testing.T) {
	big := int64(1551179932078374912)
	fd := map[string]interface{}{"asset_id": json.Number(strconv.FormatInt(big, 10))}
	if got := formDataInt64(fd, "asset_id"); got != big {
		t.Fatalf("asset_id 精度丢失: %d", got)
	}
}

// 模拟 HTTP body: {"action":"approve","form_data":{"pending_user_id":1551179932078374912}}
func TestHandleStep_BigIDNotCorrupted(t *testing.T) {
	big := int64(1551179932078374912)
	body := fmt.Sprintf(`{"action":"approve","form_data":{"pending_user_id":%d}}`, big)
	var req HandleStepRequest
	// 用 binding 解析（模拟 Gin ShouldBindJSON + EnableDecoderUseNumber）
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got := toInt64Value(req.FormData["pending_user_id"])
	if got != big {
		t.Fatalf("入口大 ID 被污染: got %d want %d", got, big)
	}
}

func TestTransferPage_RendersReadonlyTransferTargetInfo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "transfer-page.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(&model.User{}, &model.ITAsset{}, &model.WorkflowInstance{}, &model.WorkflowTemplate{}, &model.AppSetting{}); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")

	initiator := model.User{ID: 101, Username: "starter", RealName: "发起人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	targetUser := model.User{ID: 102, Username: "receiver", RealName: "接收人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&initiator).Error; err != nil {
		t.Fatalf("create initiator: %v", err)
	}
	if err := db.Create(&targetUser).Error; err != nil {
		t.Fatalf("create target user: %v", err)
	}

	asset := model.ITAsset{
		ID:                1001,
		AssetNo:           "IT-TR-001",
		Category:          "laptop",
		Ownership:         model.ITAssetOwnershipPublic,
		Name:              "测试电脑",
		Status:            model.ITAssetStatusInUse,
		ResponsibleUserID: &initiator.ID,
		Location:          "A-01",
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-transfer-page",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeTransfer,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		CurrentRole:  model.RoleEmployee,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  initiator.ID,
		FormData: model.FormData{
			"remark":               "交接测试",
			"target_user_id":       strconv.FormatInt(targetUser.ID, 10),
			"target_department_id": "99",
			"target_location":      "B-02",
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := db.Create(&model.WorkflowTemplate{
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeTransfer,
		Name:         "资产转移流程",
		Enabled:      true,
		Steps: model.WorkflowTemplateSteps{
			{StepNo: 1, Role: model.RoleEmployee, Name: "责任人发起"},
			{StepNo: 2, Role: model.RoleITEngineer, Name: "IT审批转移"},
			{StepNo: 3, Role: model.RoleEmployee, Name: "目标责任人确认接收"},
		},
	}).Error; err != nil {
		t.Fatalf("create transfer template: %v", err)
	}

	engine := gin.New()
	engine.SetHTMLTemplate(testHTMLTemplate(t))
	engine.GET("/workflow/:id/transfer", func(c *gin.Context) {
		c.Set("user_id", targetUser.ID)
		c.Set("role", model.RoleEmployee)
		c.Set("roles", []string{model.RoleEmployee})
		NewWorkflowHandler().TransferPage(c)
	})

	req := httptest.NewRequest("GET", "/workflow/"+workflow.ID+"/transfer", nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, expected := range []string{
		`id="transferTargetUserDisplay"`,
		`id="transferTargetDeptDisplay"`,
		`id="transferTargetLocationDisplay"`,
		`id="transferReject"`,
		`id="transferSubmit"`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected rendered transfer page to contain %s, body=%s", expected, body)
		}
	}
	for _, unexpected := range []string{
		`id="transferUserSearchInput"`,
		`id="transferTargetUser"`,
		`id="transferScopeHint"`,
	} {
		if strings.Contains(body, unexpected) {
			t.Fatalf("expected rendered transfer page not to contain %s, body=%s", unexpected, body)
		}
	}
}

func TestReturnPage_RendersBoundComponentInspections(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "return-page.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.User{}, &model.ITAsset{}, &model.WorkflowInstance{}, &model.WorkflowTemplate{}, &model.AppSetting{},
		&model.GeneralItem{}, &model.GeneralStockBatch{}, &model.GeneralAssetUnit{}, &model.GeneralAssetAllocation{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")

	admin := model.User{ID: 201, Username: "return-admin", RealName: "验收管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	asset := model.ITAsset{ID: 2001, AssetNo: "IT-RET-001", Category: "desktop", Ownership: model.ITAssetOwnershipPublic, Name: "回收主机", Status: model.ITAssetStatusInUse}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}
	item := model.GeneralItem{ID: 3001, Category: "memory", Name: "32GB 内存", Unit: "条", Enabled: true}
	batch := model.GeneralStockBatch{ID: 3002, ItemID: item.ID, BatchNo: "B-RET-001", Quantity: 1, AvailableQuantity: 0}
	unit := model.GeneralAssetUnit{ID: 3003, ItemID: item.ID, BatchID: batch.ID, UnitNo: "U-RET-001", SerialNumber: "RAM-RET-001", Status: model.GeneralUnitStatusAllocated}
	allocation := model.GeneralAssetAllocation{
		ID: 3004, PostingKey: "return-page-bound", ItemID: item.ID, BatchID: &batch.ID, UnitID: &unit.ID,
		TargetType: model.GeneralTargetITAsset, TargetITAssetID: &asset.ID, Quantity: 1, Status: model.GeneralAllocationStatusActive,
	}
	for _, row := range []interface{}{&item, &batch, &unit, &allocation} {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("create bound component data: %v", err)
		}
	}
	workflow := model.WorkflowInstance{
		ID: "wf-return-page-bound", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleAdmin, Status: model.WorkflowStatusPending,
		InitiatorID: admin.ID, FormData: model.FormData{"asset_id": strconv.FormatInt(asset.ID, 10)},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create return workflow: %v", err)
	}

	engine := gin.New()
	engine.SetHTMLTemplate(testHTMLTemplate(t))
	engine.GET("/workflow/:id/return", func(c *gin.Context) {
		c.Set("user_id", admin.ID)
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		NewWorkflowHandler().ReturnPage(c)
	})
	req := httptest.NewRequest("GET", "/workflow/"+workflow.ID+"/return", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, expected := range []string{`id="boundComponentInspections"`, `data-allocation-id="3004"`, "32GB 内存", "RAM-RET-001"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("return page should render bound component inspection %q, body=%s", expected, body)
		}
	}
}

func TestAcceptancePrintListKeywordMatchesNonPrimaryCreatedAsset(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "acceptance-print-list.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.User{},
		&model.ITAsset{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.PrintRecord{},
		&model.AppSetting{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db

	operator := model.User{ID: 101, Username: "printer", RealName: "打印员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	if err := db.Create(&operator).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	firstAsset := model.ITAsset{ID: 1001, AssetNo: "20260610103200000000", Category: "laptop", Name: "第一台", SN: "SN-ACCEPT-1", Status: model.ITAssetStatusIdle}
	secondAsset := model.ITAsset{ID: 1002, AssetNo: "20260610103200000001", Category: "laptop", Name: "第二台", SN: "SN-ACCEPT-2", Status: model.ITAssetStatusIdle}
	if err := db.Create(&firstAsset).Error; err != nil {
		t.Fatalf("create first asset: %v", err)
	}
	if err := db.Create(&secondAsset).Error; err != nil {
		t.Fatalf("create second asset: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-acceptance-keyword",
		BusinessType: model.BusinessTypePurchaseEntry,
		BusinessID:   9999,
		CurrentStep:  4,
		CurrentRole:  model.RolePurchase,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  operator.ID,
		FormData: model.FormData{
			"purchase_request_no": "PR-20260610",
			"created_asset_ids":   []string{strconv.FormatInt(firstAsset.ID, 10), strconv.FormatInt(secondAsset.ID, 10)},
			"asset_receive_details": []interface{}{
				map[string]interface{}{"asset_no": firstAsset.AssetNo, "category": "laptop", "model": "M1"},
				map[string]interface{}{"asset_no": secondAsset.AssetNo, "category": "laptop", "model": "M2"},
			},
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	engine := gin.New()
	engine.GET("/api/print/acceptance-capitalization", func(c *gin.Context) {
		c.Set("user_id", operator.ID)
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		NewAssetHandler().ListAcceptanceCapitalizationPrint(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/print/acceptance-capitalization?status=pending&keyword="+secondAsset.AssetNo, nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), workflow.ID) {
		t.Fatalf("expected workflow to be returned when searching by non-primary asset, body=%s", rec.Body.String())
	}
	var response struct {
		Code int `json:"code"`
		Data struct {
			Items []struct {
				AssetCode string `json:"asset_code"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
	}
	if len(response.Data.Items) != 1 {
		t.Fatalf("expected one grouped row, got %#v", response.Data.Items)
	}
	wantCode := firstAsset.AssetNo + " 等2项"
	if response.Data.Items[0].AssetCode != wantCode {
		t.Fatalf("asset_code = %q, want %q", response.Data.Items[0].AssetCode, wantCode)
	}
}

func TestWorkflowDetailResolvesPurchaseWorkflowByCreatedAssetNo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "purchase-workflow-detail.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.User{},
		&model.ITAsset{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowTemplate{},
		&model.AppSetting{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")

	operator := model.User{ID: 201, Username: "admin", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	if err := db.Create(&operator).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	firstAsset := model.ITAsset{ID: 2001, AssetNo: "20260610103200000000", Category: "laptop", Name: "第一台", SN: "SN-DETAIL-1", Status: model.ITAssetStatusIdle}
	secondAsset := model.ITAsset{ID: 2002, AssetNo: "20260610103200000001", Category: "laptop", Name: "第二台", SN: "SN-DETAIL-2", Status: model.ITAssetStatusIdle}
	if err := db.Create(&firstAsset).Error; err != nil {
		t.Fatalf("create first asset: %v", err)
	}
	if err := db.Create(&secondAsset).Error; err != nil {
		t.Fatalf("create second asset: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-purchase-detail",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry,
		BusinessID:   firstAsset.ID,
		CurrentStep:  4,
		CurrentRole:  model.RolePurchase,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  operator.ID,
		FormData: model.FormData{
			"created_asset_ids": []string{strconv.FormatInt(firstAsset.ID, 10), strconv.FormatInt(secondAsset.ID, 10)},
			"asset_receive_details": []interface{}{
				map[string]interface{}{"asset_no": firstAsset.AssetNo, "category": "laptop"},
				map[string]interface{}{"asset_no": secondAsset.AssetNo, "category": "laptop"},
			},
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	engine := gin.New()
	engine.GET("/api/workflow/:id/detail", func(c *gin.Context) {
		c.Set("user_id", operator.ID)
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		NewWorkflowHandler().GetWorkflowDetail(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/workflow/"+secondAsset.AssetNo+"/detail", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), workflow.ID) {
		t.Fatalf("expected detail response to resolve real workflow %s, body=%s", workflow.ID, rec.Body.String())
	}
}

func TestWorkflowDetailFallsBackFromForbiddenAssetNoWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "forbidden-workflow-detail.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.User{},
		&model.ITAsset{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowTemplate{},
		&model.AppSetting{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")

	viewer := model.User{ID: 301, Username: "viewer", RealName: "查看人", Role: model.RolePurchase, Status: model.UserStatusActive}
	other := model.User{ID: 302, Username: "other", RealName: "其他人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&viewer).Error; err != nil {
		t.Fatalf("create viewer: %v", err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("create other: %v", err)
	}

	asset := model.ITAsset{ID: 3001, AssetNo: "20260610103200000001", Category: "laptop", Name: "待查资产", SN: "SN-DETAIL-403", Status: model.ITAssetStatusIdle}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	forbidden := model.WorkflowInstance{
		ID:           asset.AssetNo,
		BusinessType: model.BusinessTypeRepair,
		BusinessID:   9999,
		CurrentStep:  1,
		CurrentRole:  model.RoleEmployee,
		Status:       model.WorkflowStatusCompleted,
		InitiatorID:  other.ID,
	}
	if err := db.Create(&forbidden).Error; err != nil {
		t.Fatalf("create forbidden workflow: %v", err)
	}

	purchase := model.WorkflowInstance{
		ID:           "wf-purchase-detail-403",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypePurchaseEntry,
		BusinessID:   asset.ID,
		CurrentStep:  4,
		CurrentRole:  model.RolePurchase,
		TotalSteps:   5,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  viewer.ID,
		FormData: model.FormData{
			"created_asset_ids": []string{strconv.FormatInt(asset.ID, 10)},
		},
	}
	if err := db.Create(&purchase).Error; err != nil {
		t.Fatalf("create purchase workflow: %v", err)
	}

	engine := gin.New()
	engine.GET("/api/workflow/:id/detail", func(c *gin.Context) {
		c.Set("user_id", viewer.ID)
		c.Set("role", model.RolePurchase)
		c.Set("roles", []string{model.RolePurchase})
		NewWorkflowHandler().GetWorkflowDetail(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/workflow/"+asset.AssetNo+"/detail", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), purchase.ID) {
		t.Fatalf("expected forbidden direct workflow to fall back to purchase workflow %s, body=%s", purchase.ID, rec.Body.String())
	}
}

func TestWorkflowDetailAllowsPendingWorkflowInitiator(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "pending-workflow-detail.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.User{},
		&model.ITAsset{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowTemplate{},
		&model.AppSetting{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")

	initiator := model.User{ID: 401, Username: "starter", RealName: "发起人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	target := model.User{ID: 402, Username: "receiver", RealName: "确认人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&initiator).Error; err != nil {
		t.Fatalf("create initiator: %v", err)
	}
	if err := db.Create(&target).Error; err != nil {
		t.Fatalf("create target: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-pending-initiator-detail",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeAssetReceive,
		BusinessID:   4001,
		CurrentStep:  2,
		CurrentRole:  model.RoleEmployee,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  initiator.ID,
		FormData: model.FormData{
			"pending_user_id": target.ID,
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := db.Create(&model.WorkflowStep{
		InstanceID: workflow.ID,
		StepNo:     1,
		Role:       model.RoleITEngineer + "/" + model.RoleEmployee,
		HandlerID:  &initiator.ID,
		Action:     model.StepActionApprove,
	}).Error; err != nil {
		t.Fatalf("create workflow step: %v", err)
	}

	engine := gin.New()
	engine.GET("/api/workflow/:id/detail", func(c *gin.Context) {
		c.Set("user_id", initiator.ID)
		c.Set("role", model.RoleITEngineer)
		c.Set("roles", []string{model.RoleITEngineer})
		NewWorkflowHandler().GetWorkflowDetail(c)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/workflow/"+workflow.ID+"/detail", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), workflow.ID) {
		t.Fatalf("expected workflow detail for initiator, body=%s", rec.Body.String())
	}
}

func testHTMLTemplate(t *testing.T) *template.Template {
	t.Helper()
	funcMap := template.FuncMap{
		"safe":    func(s string) template.HTML { return template.HTML(s) },
		"safeURL": func(s string) template.URL { return template.URL(s) },
		"json": func(v interface{}) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
		"toJson": func(v interface{}) template.JS {
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
		"hasRole": func(roles []string, role string) bool {
			for _, r := range roles {
				if r == role {
					return true
				}
			}
			return false
		},
		"hasAnyRole": func(roles []string, candidates ...string) bool {
			if len(roles) == 0 || len(candidates) == 0 {
				return false
			}
			for _, candidate := range candidates {
				for _, role := range roles {
					if role == candidate {
						return true
					}
				}
			}
			return false
		},
		"systemName": util.GetSystemName,
	}
	tmpl := template.New("test").Funcs(funcMap)
	var templateFiles []string
	if err := fs.WalkDir(web.FS, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".html") {
			templateFiles = append(templateFiles, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk templates: %v", err)
	}
	sort.Strings(templateFiles)
	parsed, err := tmpl.ParseFS(web.FS, templateFiles...)
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	return parsed
}
