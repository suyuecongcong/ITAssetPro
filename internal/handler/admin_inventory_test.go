package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withAdminInventoryTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "admin-inventory.db")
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
		&model.InventoryPlan{},
		&model.InventoryTask{},
		&model.InventoryRecord{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowTemplate{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}

	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
	return db
}

func newAdminInventoryTestEngine(adminID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		c.Next()
	})

	h := &AdminHandler{}
	engine.PUT("/admin/api/inventory/plans/:id", h.UpdateInventoryPlan)
	engine.POST("/admin/api/inventory/tasks/:id/rollback", h.RollbackInventoryTask)
	return engine
}

func captureInventoryAssignmentNotifications(t *testing.T) *[]model.InventoryTask {
	t.Helper()

	captured := make([]model.InventoryTask, 0)
	restoreHook := notifyInventoryTasksAssignedHook
	notifyInventoryTasksAssignedHook = func(tasks []model.InventoryTask) {
		cloned := make([]model.InventoryTask, len(tasks))
		copy(cloned, tasks)
		captured = append(captured, cloned...)
	}
	t.Cleanup(func() {
		notifyInventoryTasksAssignedHook = restoreHook
	})

	return &captured
}

func notifiedTaskIDs(tasks []model.InventoryTask) []int64 {
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func TestUpdateInventoryPlanReopensExpiredTasks(t *testing.T) {
	db := withAdminInventoryTestDB(t)
	notifiedTasks := captureInventoryAssignmentNotifications(t)

	admin := model.User{
		Username: "admin-plan-update",
		RealName: "计划管理员",
		Role:     model.RoleAdmin,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}

	assignee := model.User{
		Username: "inventory-user",
		RealName: "盘点人",
		Role:     model.RoleEmployee,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}

	assets := []model.ITAsset{
		{AssetNo: "IT-PLAN-001", Name: "Plan Asset 1", SN: "SN-PLAN-001"},
		{AssetNo: "IT-PLAN-002", Name: "Plan Asset 2", SN: "SN-PLAN-002"},
		{AssetNo: "IT-PLAN-003", Name: "Plan Asset 3", SN: "SN-PLAN-003"},
	}
	if err := db.Create(&assets).Error; err != nil {
		t.Fatalf("create assets: %v", err)
	}

	originalDueDate := time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Q3 Inventory",
		Description: "Original description",
		DueDate:     originalDueDate,
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	tasks := []model.InventoryTask{
		{PlanID: plan.ID, AssetID: assets[0].ID, AssigneeID: assignee.ID, Status: model.InventoryTaskStatusPending, DueDate: originalDueDate},
		{PlanID: plan.ID, AssetID: assets[1].ID, AssigneeID: assignee.ID, Status: model.InventoryTaskStatusExpired, DueDate: originalDueDate},
		{PlanID: plan.ID, AssetID: assets[2].ID, AssigneeID: assignee.ID, Status: model.InventoryTaskStatusCompleted, DueDate: originalDueDate},
	}
	if err := db.Create(&tasks).Error; err != nil {
		t.Fatalf("create tasks: %v", err)
	}

	body, err := json.Marshal(map[string]string{
		"name":        "Q3 Inventory Extended",
		"description": "Extended due date",
		"due_date":    "2026-07-20",
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	engine := newAdminInventoryTestEngine(admin.ID)

	req := httptest.NewRequest(http.MethodPut, "/admin/api/inventory/plans/"+itoa(plan.ID), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var updatedPlan model.InventoryPlan
	if err := db.First(&updatedPlan, plan.ID).Error; err != nil {
		t.Fatalf("reload plan: %v", err)
	}

	expectedDueDate := time.Date(2026, 7, 20, 0, 0, 0, 0, time.Local)
	if updatedPlan.Name != "Q3 Inventory Extended" {
		t.Fatalf("expected updated plan name, got %q", updatedPlan.Name)
	}
	if updatedPlan.Description != "Extended due date" {
		t.Fatalf("expected updated description, got %q", updatedPlan.Description)
	}
	if !updatedPlan.DueDate.Equal(expectedDueDate) {
		t.Fatalf("expected updated due date %s, got %s", expectedDueDate.Format(time.RFC3339), updatedPlan.DueDate.Format(time.RFC3339))
	}

	var pendingTask model.InventoryTask
	if err := db.First(&pendingTask, tasks[0].ID).Error; err != nil {
		t.Fatalf("reload pending task: %v", err)
	}
	if pendingTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected pending task to stay pending, got %s", pendingTask.Status)
	}
	if !pendingTask.DueDate.Equal(expectedDueDate) {
		t.Fatalf("expected pending task due date %s, got %s", expectedDueDate.Format(time.RFC3339), pendingTask.DueDate.Format(time.RFC3339))
	}

	var expiredTask model.InventoryTask
	if err := db.First(&expiredTask, tasks[1].ID).Error; err != nil {
		t.Fatalf("reload expired task: %v", err)
	}
	if expiredTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected expired task to reopen as pending, got %s", expiredTask.Status)
	}
	if !expiredTask.DueDate.Equal(expectedDueDate) {
		t.Fatalf("expected reopened task due date %s, got %s", expectedDueDate.Format(time.RFC3339), expiredTask.DueDate.Format(time.RFC3339))
	}

	var completedTask model.InventoryTask
	if err := db.First(&completedTask, tasks[2].ID).Error; err != nil {
		t.Fatalf("reload completed task: %v", err)
	}
	if completedTask.Status != model.InventoryTaskStatusCompleted {
		t.Fatalf("expected completed task to stay completed, got %s", completedTask.Status)
	}
	if !completedTask.DueDate.Equal(originalDueDate) {
		t.Fatalf("expected completed task due date to remain %s, got %s", originalDueDate.Format(time.RFC3339), completedTask.DueDate.Format(time.RFC3339))
	}

	if ids := notifiedTaskIDs(*notifiedTasks); len(ids) != 2 || ids[0] != tasks[0].ID || ids[1] != tasks[1].ID {
		t.Fatalf("expected notification task ids [%d %d], got %v", tasks[0].ID, tasks[1].ID, ids)
	}
	for _, task := range *notifiedTasks {
		if task.Status != model.InventoryTaskStatusPending {
			t.Fatalf("expected notified task %d status pending, got %s", task.ID, task.Status)
		}
		if !task.DueDate.Equal(expectedDueDate) {
			t.Fatalf("expected notified task %d due date %s, got %s", task.ID, expectedDueDate.Format(time.RFC3339), task.DueDate.Format(time.RFC3339))
		}
		if task.Plan == nil || task.Plan.ID != plan.ID || task.Plan.Name != "Q3 Inventory Extended" {
			t.Fatalf("expected notified task %d to include updated plan data, got %+v", task.ID, task.Plan)
		}
		if task.Asset == nil || task.Asset.ID == 0 || strings.TrimSpace(task.Asset.AssetNo) == "" {
			t.Fatalf("expected notified task %d to include asset data, got %+v", task.ID, task.Asset)
		}
	}
}

func TestUpdateInventoryPlanRejectsPlanClosedBeforeTransaction(t *testing.T) {
	db := withAdminInventoryTestDB(t)

	admin := model.User{
		Username: "admin-plan-closed",
		RealName: "关闭计划管理员",
		Role:     model.RoleAdmin,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}

	assignee := model.User{
		Username: "inventory-closed-user",
		RealName: "未完成盘点人",
		Role:     model.RoleEmployee,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}

	originalDueDate := time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Concurrent Close Inventory",
		Description: "Original description",
		DueDate:     originalDueDate,
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	tasks := []model.InventoryTask{
		{PlanID: plan.ID, AssetID: 201, AssigneeID: assignee.ID, Status: model.InventoryTaskStatusPending, DueDate: originalDueDate},
		{PlanID: plan.ID, AssetID: 202, AssigneeID: assignee.ID, Status: model.InventoryTaskStatusExpired, DueDate: originalDueDate},
	}
	if err := db.Create(&tasks).Error; err != nil {
		t.Fatalf("create tasks: %v", err)
	}

	body, err := json.Marshal(map[string]string{
		"name":        "Concurrent Close Inventory Extended",
		"description": "Should be rejected",
		"due_date":    "2026-07-20",
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	restoreHook := updateInventoryPlanBeforeTransactionHook
	updateInventoryPlanBeforeTransactionHook = func(planID int64) error {
		return model.DB.Model(&model.InventoryPlan{}).
			Where("id = ?", planID).
			Update("status", model.InventoryPlanStatusCancelled).Error
	}
	defer func() {
		updateInventoryPlanBeforeTransactionHook = restoreHook
	}()

	engine := newAdminInventoryTestEngine(admin.ID)

	req := httptest.NewRequest(http.MethodPut, "/admin/api/inventory/plans/"+itoa(plan.ID), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when plan closes before transaction, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var refreshedPlan model.InventoryPlan
	if err := db.First(&refreshedPlan, plan.ID).Error; err != nil {
		t.Fatalf("reload plan: %v", err)
	}
	if refreshedPlan.Status != model.InventoryPlanStatusCancelled {
		t.Fatalf("expected plan to remain canceled, got %s", refreshedPlan.Status)
	}
	if refreshedPlan.Name != plan.Name {
		t.Fatalf("expected plan name unchanged %q, got %q", plan.Name, refreshedPlan.Name)
	}
	if refreshedPlan.Description != plan.Description {
		t.Fatalf("expected plan description unchanged %q, got %q", plan.Description, refreshedPlan.Description)
	}
	if !refreshedPlan.DueDate.Equal(originalDueDate) {
		t.Fatalf("expected plan due date unchanged %s, got %s", originalDueDate.Format(time.RFC3339), refreshedPlan.DueDate.Format(time.RFC3339))
	}

	var pendingTask model.InventoryTask
	if err := db.First(&pendingTask, tasks[0].ID).Error; err != nil {
		t.Fatalf("reload pending task: %v", err)
	}
	if pendingTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected pending task unchanged, got %s", pendingTask.Status)
	}
	if !pendingTask.DueDate.Equal(originalDueDate) {
		t.Fatalf("expected pending task due date unchanged %s, got %s", originalDueDate.Format(time.RFC3339), pendingTask.DueDate.Format(time.RFC3339))
	}

	var expiredTask model.InventoryTask
	if err := db.First(&expiredTask, tasks[1].ID).Error; err != nil {
		t.Fatalf("reload expired task: %v", err)
	}
	if expiredTask.Status != model.InventoryTaskStatusExpired {
		t.Fatalf("expected expired task to remain expired, got %s", expiredTask.Status)
	}
	if !expiredTask.DueDate.Equal(originalDueDate) {
		t.Fatalf("expected expired task due date unchanged %s, got %s", originalDueDate.Format(time.RFC3339), expiredTask.DueDate.Format(time.RFC3339))
	}
}

func TestRollbackInventoryTaskReissuesExpiredTaskInRunningPlan(t *testing.T) {
	db := withAdminInventoryTestDB(t)
	notifiedTasks := captureInventoryAssignmentNotifications(t)

	admin := model.User{Username: "admin-expired-rollback", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	assignee := model.User{Username: "expired-task-user", RealName: "盘点人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	asset := model.ITAsset{AssetNo: "IT-EXPIRED-001", Name: "Expired Task Asset"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	planDueDate := time.Date(2026, 7, 20, 0, 0, 0, 0, time.Local)
	taskDueDate := time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Expired Task Plan",
		DueDate:     planDueDate,
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-expired-rollback",
		BusinessType: model.BusinessTypeInventory,
		AssetType:    "it",
		BusinessID:   5001,
		CurrentStep:  1,
		CurrentRole:  "",
		TotalSteps:   2,
		Status:       model.WorkflowStatusCompleted,
		InitiatorID:  admin.ID,
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assignee.ID,
		WorkflowID: workflow.ID,
		Status:     model.InventoryTaskStatusExpired,
		Remark:     "过期前的备注需要清空",
		DueDate:    taskDueDate,
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	steps := []model.WorkflowStep{
		{InstanceID: workflow.ID, StepNo: 1, Role: model.RoleEmployee, Action: model.StepActionApprove},
		{InstanceID: workflow.ID, StepNo: 1, Role: model.RoleAdmin, Action: model.StepActionReject, Comment: "盘点任务已过期，系统自动收口"},
	}
	if err := db.Create(&steps).Error; err != nil {
		t.Fatalf("create workflow steps: %v", err)
	}

	record := model.InventoryRecord{
		TaskID:   &task.ID,
		AssetID:  asset.ID,
		UserID:   assignee.ID,
		Result:   model.InventoryRecordResultMismatch,
		Message:  "历史盘点记录应保留",
		ClientIP: "127.0.0.1",
	}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("create record: %v", err)
	}

	engine := newAdminInventoryTestEngine(admin.ID)
	req := httptest.NewRequest(http.MethodPost, "/admin/api/inventory/tasks/"+itoa(task.ID)+"/rollback", nil)
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var refreshedTask model.InventoryTask
	if err := db.First(&refreshedTask, task.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected expired task to reopen as pending, got %s", refreshedTask.Status)
	}
	if refreshedTask.CheckedAt != nil {
		t.Fatalf("expected checked_at to stay nil, got %v", refreshedTask.CheckedAt)
	}
	if refreshedTask.Remark != "" {
		t.Fatalf("expected stale remark cleared, got %q", refreshedTask.Remark)
	}
	if !refreshedTask.DueDate.Equal(planDueDate) {
		t.Fatalf("expected task due date synced to %s, got %s", planDueDate.Format(time.RFC3339), refreshedTask.DueDate.Format(time.RFC3339))
	}

	var refreshedWorkflow model.WorkflowInstance
	if err := db.First(&refreshedWorkflow, "id = ?", workflow.ID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if refreshedWorkflow.Status != model.WorkflowStatusPending {
		t.Fatalf("expected workflow reopened as pending, got %s", refreshedWorkflow.Status)
	}
	if refreshedWorkflow.CurrentStep != 1 {
		t.Fatalf("expected workflow current_step reset to 1, got %d", refreshedWorkflow.CurrentStep)
	}
	expectedRole := model.RoleAssetAdmin
	if refreshedWorkflow.CurrentRole != expectedRole {
		t.Fatalf("expected workflow current_role restored to step-1 role %q, got %q", expectedRole, refreshedWorkflow.CurrentRole)
	}

	var remainingRecords int64
	if err := db.Model(&model.InventoryRecord{}).Where("task_id = ?", task.ID).Count(&remainingRecords).Error; err != nil {
		t.Fatalf("count records: %v", err)
	}
	if remainingRecords != 1 {
		t.Fatalf("expected expired-task history to remain intact, got %d records", remainingRecords)
	}

	var stepsAfter []model.WorkflowStep
	if err := db.Where("instance_id = ?", workflow.ID).Order("step_no asc, id asc").Find(&stepsAfter).Error; err != nil {
		t.Fatalf("reload workflow steps: %v", err)
	}
	if len(stepsAfter) != len(steps) {
		t.Fatalf("expected expired-task workflow history to remain intact, got %d steps", len(stepsAfter))
	}

	if ids := notifiedTaskIDs(*notifiedTasks); len(ids) != 1 || ids[0] != task.ID {
		t.Fatalf("expected notification task ids [%d], got %v", task.ID, ids)
	}
	if len(*notifiedTasks) != 1 {
		t.Fatalf("expected exactly one notified task, got %d", len(*notifiedTasks))
	}
	notifiedTask := (*notifiedTasks)[0]
	if notifiedTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected notified task status pending, got %s", notifiedTask.Status)
	}
	if !notifiedTask.DueDate.Equal(planDueDate) {
		t.Fatalf("expected notified task due date %s, got %s", planDueDate.Format(time.RFC3339), notifiedTask.DueDate.Format(time.RFC3339))
	}
	if notifiedTask.Plan == nil || notifiedTask.Plan.ID != plan.ID {
		t.Fatalf("expected notified task to include plan %d, got %+v", plan.ID, notifiedTask.Plan)
	}
	if notifiedTask.Asset == nil || notifiedTask.Asset.ID != asset.ID {
		t.Fatalf("expected notified task to include asset %d, got %+v", asset.ID, notifiedTask.Asset)
	}
}

func TestRollbackInventoryTaskReissuesCompletedTaskDeletingOnlyLatestRecord(t *testing.T) {
	db := withAdminInventoryTestDB(t)
	notifiedTasks := captureInventoryAssignmentNotifications(t)

	admin := model.User{Username: "admin-completed-rollback", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	assignee := model.User{Username: "completed-task-user", RealName: "盘点人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	asset := model.ITAsset{AssetNo: "IT-COMPLETED-001", Name: "Completed Task Asset"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	planDueDate := time.Date(2026, 7, 25, 0, 0, 0, 0, time.Local)
	completedAt := time.Date(2026, 7, 5, 15, 0, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Completed Task Plan",
		DueDate:     planDueDate,
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-completed-rollback",
		BusinessType: model.BusinessTypeInventory,
		AssetType:    "it",
		BusinessID:   6001,
		CurrentStep:  2,
		CurrentRole:  model.RoleEmployee,
		TotalSteps:   2,
		Status:       model.WorkflowStatusCompleted,
		InitiatorID:  admin.ID,
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assignee.ID,
		WorkflowID: workflow.ID,
		Status:     model.InventoryTaskStatusCompleted,
		CheckedAt:  &completedAt,
		Remark:     "完成后的备注需要清空",
		DueDate:    time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local),
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	step1Time := completedAt.Add(-3 * time.Hour)
	step2Time := completedAt.Add(-2 * time.Hour)
	completionStepTime := completedAt.Add(-1 * time.Hour)
	steps := []model.WorkflowStep{
		{InstanceID: workflow.ID, StepNo: 1, Role: model.RoleEmployee, Action: model.StepActionApprove, CreatedAt: step1Time},
		{InstanceID: workflow.ID, StepNo: 2, Role: model.RoleAdmin, Action: model.StepActionApprove, CreatedAt: step2Time},
		{InstanceID: workflow.ID, StepNo: 1, Role: model.RoleEmployee, Action: model.StepActionApprove, CreatedAt: completionStepTime},
	}
	if err := db.Create(&steps).Error; err != nil {
		t.Fatalf("create workflow steps: %v", err)
	}

	oldRecord := model.InventoryRecord{
		TaskID:    &task.ID,
		AssetID:   asset.ID,
		UserID:    assignee.ID,
		Result:    model.InventoryRecordResultMissing,
		Message:   "older record should remain",
		CreatedAt: completedAt.Add(-2 * time.Hour),
		ClientIP:  "10.0.0.1",
	}
	latestRecord := model.InventoryRecord{
		TaskID:    &task.ID,
		AssetID:   asset.ID,
		UserID:    assignee.ID,
		Result:    model.InventoryRecordResultMatched,
		Message:   "latest record should be removed",
		CreatedAt: completedAt,
		ClientIP:  "10.0.0.2",
	}
	if err := db.Create(&oldRecord).Error; err != nil {
		t.Fatalf("create old record: %v", err)
	}
	if err := db.Create(&latestRecord).Error; err != nil {
		t.Fatalf("create latest record: %v", err)
	}

	engine := newAdminInventoryTestEngine(admin.ID)
	req := httptest.NewRequest(http.MethodPost, "/admin/api/inventory/tasks/"+itoa(task.ID)+"/rollback", nil)
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var refreshedTask model.InventoryTask
	if err := db.First(&refreshedTask, task.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected completed task to reopen as pending, got %s", refreshedTask.Status)
	}
	if refreshedTask.CheckedAt != nil {
		t.Fatalf("expected checked_at cleared, got %v", refreshedTask.CheckedAt)
	}
	if refreshedTask.Remark != "" {
		t.Fatalf("expected stale remark cleared, got %q", refreshedTask.Remark)
	}
	if !refreshedTask.DueDate.Equal(planDueDate) {
		t.Fatalf("expected task due date synced to %s, got %s", planDueDate.Format(time.RFC3339), refreshedTask.DueDate.Format(time.RFC3339))
	}

	var refreshedWorkflow model.WorkflowInstance
	if err := db.First(&refreshedWorkflow, "id = ?", workflow.ID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if refreshedWorkflow.Status != model.WorkflowStatusPending {
		t.Fatalf("expected workflow reopened as pending, got %s", refreshedWorkflow.Status)
	}
	if refreshedWorkflow.CurrentStep != 1 {
		t.Fatalf("expected workflow current_step reset to 1, got %d", refreshedWorkflow.CurrentStep)
	}

	var records []model.InventoryRecord
	if err := db.Where("task_id = ?", task.ID).Order("created_at asc, id asc").Find(&records).Error; err != nil {
		t.Fatalf("reload records: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected only one historical record left, got %d", len(records))
	}
	if records[0].ID != oldRecord.ID {
		t.Fatalf("expected older record %d to remain, got %d", oldRecord.ID, records[0].ID)
	}

	var stepsAfter []model.WorkflowStep
	if err := db.Where("instance_id = ?", workflow.ID).Order("created_at asc, id asc").Find(&stepsAfter).Error; err != nil {
		t.Fatalf("reload workflow steps: %v", err)
	}
	if len(stepsAfter) != 2 {
		t.Fatalf("expected only latest appended completion step removed, got %d steps", len(stepsAfter))
	}
	if stepsAfter[0].ID != steps[0].ID {
		t.Fatalf("expected first workflow step to remain, got step id %d", stepsAfter[0].ID)
	}
	if stepsAfter[1].ID != steps[1].ID {
		t.Fatalf("expected higher-numbered historical step to remain, got step id %d", stepsAfter[1].ID)
	}

	if ids := notifiedTaskIDs(*notifiedTasks); len(ids) != 1 || ids[0] != task.ID {
		t.Fatalf("expected notification task ids [%d], got %v", task.ID, ids)
	}
	if len(*notifiedTasks) != 1 {
		t.Fatalf("expected exactly one notified task, got %d", len(*notifiedTasks))
	}
	notifiedTask := (*notifiedTasks)[0]
	if notifiedTask.Status != model.InventoryTaskStatusPending {
		t.Fatalf("expected notified task status pending, got %s", notifiedTask.Status)
	}
	if !notifiedTask.DueDate.Equal(planDueDate) {
		t.Fatalf("expected notified task due date %s, got %s", planDueDate.Format(time.RFC3339), notifiedTask.DueDate.Format(time.RFC3339))
	}
	if notifiedTask.Plan == nil || notifiedTask.Plan.ID != plan.ID {
		t.Fatalf("expected notified task to include plan %d, got %+v", plan.ID, notifiedTask.Plan)
	}
	if notifiedTask.Asset == nil || notifiedTask.Asset.ID != asset.ID {
		t.Fatalf("expected notified task to include asset %d, got %+v", asset.ID, notifiedTask.Asset)
	}
}

func TestRollbackInventoryTaskRejectsCompletedPlan(t *testing.T) {
	db := withAdminInventoryTestDB(t)

	admin := model.User{Username: "admin-closed-plan-rollback", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	assignee := model.User{Username: "closed-plan-user", RealName: "盘点人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	asset := model.ITAsset{AssetNo: "IT-CLOSED-001", Name: "Closed Plan Asset"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	checkedAt := time.Date(2026, 7, 5, 9, 30, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Closed Plan",
		DueDate:     time.Date(2026, 7, 20, 0, 0, 0, 0, time.Local),
		Status:      model.InventoryPlanStatusCompleted,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assignee.ID,
		Status:     model.InventoryTaskStatusCompleted,
		CheckedAt:  &checkedAt,
		DueDate:    time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local),
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	engine := newAdminInventoryTestEngine(admin.ID)
	req := httptest.NewRequest(http.MethodPost, "/admin/api/inventory/tasks/"+itoa(task.ID)+"/rollback", nil)
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var refreshedTask model.InventoryTask
	if err := db.First(&refreshedTask, task.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.Status != model.InventoryTaskStatusCompleted {
		t.Fatalf("expected task to remain completed, got %s", refreshedTask.Status)
	}
	if refreshedTask.CheckedAt == nil || !refreshedTask.CheckedAt.Equal(checkedAt) {
		t.Fatalf("expected checked_at unchanged, got %v", refreshedTask.CheckedAt)
	}
}

func TestRollbackInventoryTaskRejectsCancelledPlan(t *testing.T) {
	db := withAdminInventoryTestDB(t)

	admin := model.User{Username: "admin-canceled-plan-rollback", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	assignee := model.User{Username: "canceled-plan-user", RealName: "盘点人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	asset := model.ITAsset{AssetNo: "IT-CANCELED-001", Name: "Canceled Plan Asset"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	checkedAt := time.Date(2026, 7, 5, 10, 30, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Canceled Plan",
		DueDate:     time.Date(2026, 7, 20, 0, 0, 0, 0, time.Local),
		Status:      model.InventoryPlanStatusCancelled,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assignee.ID,
		Status:     model.InventoryTaskStatusCompleted,
		CheckedAt:  &checkedAt,
		DueDate:    time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local),
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	engine := newAdminInventoryTestEngine(admin.ID)
	req := httptest.NewRequest(http.MethodPost, "/admin/api/inventory/tasks/"+itoa(task.ID)+"/rollback", nil)
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var refreshedTask model.InventoryTask
	if err := db.First(&refreshedTask, task.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.Status != model.InventoryTaskStatusCompleted {
		t.Fatalf("expected task to remain completed, got %s", refreshedTask.Status)
	}
	if refreshedTask.CheckedAt == nil || !refreshedTask.CheckedAt.Equal(checkedAt) {
		t.Fatalf("expected checked_at unchanged, got %v", refreshedTask.CheckedAt)
	}
}

func TestRollbackInventoryTaskFailsWhenReferencedWorkflowMissing(t *testing.T) {
	db := withAdminInventoryTestDB(t)

	admin := model.User{Username: "admin-missing-workflow-rollback", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	assignee := model.User{Username: "missing-workflow-user", RealName: "盘点人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	asset := model.ITAsset{AssetNo: "IT-MISSING-WF-001", Name: "Missing Workflow Asset"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := db.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	checkedAt := time.Date(2026, 7, 6, 11, 0, 0, 0, time.Local)
	plan := model.InventoryPlan{
		Name:        "Missing Workflow Plan",
		DueDate:     time.Date(2026, 7, 20, 0, 0, 0, 0, time.Local),
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: admin.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assignee.ID,
		WorkflowID: "wf-missing-rollback",
		Status:     model.InventoryTaskStatusCompleted,
		CheckedAt:  &checkedAt,
		Remark:     "不应在工作流丢失时被重开",
		DueDate:    time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local),
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	engine := newAdminInventoryTestEngine(admin.ID)
	req := httptest.NewRequest(http.MethodPost, "/admin/api/inventory/tasks/"+itoa(task.ID)+"/rollback", nil)
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d, body=%s", rec.Code, rec.Body.String())
	}

	var refreshedTask model.InventoryTask
	if err := db.First(&refreshedTask, task.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.Status != model.InventoryTaskStatusCompleted {
		t.Fatalf("expected task to remain completed, got %s", refreshedTask.Status)
	}
	if refreshedTask.CheckedAt == nil || !refreshedTask.CheckedAt.Equal(checkedAt) {
		t.Fatalf("expected checked_at unchanged, got %v", refreshedTask.CheckedAt)
	}
	if refreshedTask.Remark != task.Remark {
		t.Fatalf("expected remark unchanged %q, got %q", task.Remark, refreshedTask.Remark)
	}
	if !refreshedTask.DueDate.Equal(task.DueDate) {
		t.Fatalf("expected due date unchanged %s, got %s", task.DueDate.Format(time.RFC3339), refreshedTask.DueDate.Format(time.RFC3339))
	}
}
