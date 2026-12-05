package service

import (
	"ITAssetPro/config"
	"bytes"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// testPhotoBytes 生成一张最小 PNG 字节，用于单测。
func testPhotoBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestSaveInventoryPhotoFileTo_WritesFile(t *testing.T) {
	root := t.TempDir()
	data := testPhotoBytes(t)

	rel, err := saveInventoryPhotoFileTo(root, 1, 2, "label", data)
	if err != nil {
		t.Fatalf("saveInventoryPhotoFileTo: %v", err)
	}
	if rel == "" {
		t.Fatal("expected non-empty relative path")
	}

	abs := filepath.Join(root, filepath.FromSlash(rel))
	got, err := os.ReadFile(abs)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("saved content mismatch")
	}
}

func TestSaveInventoryPhotoFileTo_RejectsNonImage(t *testing.T) {
	root := t.TempDir()
	if _, err := saveInventoryPhotoFileTo(root, 1, 2, "label", []byte("not an image")); err == nil {
		t.Fatal("expected error for non-image payload")
	}
}

func TestSaveInventoryPhotoFileTo_RejectsEmpty(t *testing.T) {
	if _, err := saveInventoryPhotoFileTo(t.TempDir(), 1, 2, "label", nil); err == nil {
		t.Fatal("expected error for empty data")
	}
}

func TestSaveInventoryPhotoFileTo_RejectsInvalidKind(t *testing.T) {
	if _, err := saveInventoryPhotoFileTo(t.TempDir(), 1, 2, "../etc", testPhotoBytes(t)); err == nil {
		t.Fatal("expected error for invalid kind")
	}
}

func TestDeleteInventoryPhotoByRelPathsUnder_RemovesFiles(t *testing.T) {
	root := t.TempDir()
	data := testPhotoBytes(t)

	rel, err := saveInventoryPhotoFileTo(root, 1, 2, "label", data)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("file should exist before delete: %v", err)
	}

	deleteInventoryPhotoByRelPathsUnder(root, []string{rel})
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, got err=%v", err)
	}
}

func TestDeleteInventoryPhotoByRelPathsUnder_IgnoresBlanksAndTraversal(t *testing.T) {
	root := t.TempDir()
	rel, err := saveInventoryPhotoFileTo(root, 1, 2, "label", testPhotoBytes(t))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	deleteInventoryPhotoByRelPathsUnder(root, []string{"", "  ", ".", "../../etc/passwd", rel})
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		t.Fatalf("expected legit file removed, got err=%v", err)
	}
}

func TestDeleteInventoryPhotoByRelPaths_UsesConfiguredUploadRoot(t *testing.T) {
	orig := config.AppConfig
	uploadRoot := t.TempDir()
	config.AppConfig = &config.Config{Upload: config.UploadConfig{Path: uploadRoot}}
	t.Cleanup(func() { config.AppConfig = orig })

	invDir := filepath.Join(uploadRoot, "inventory")
	if err := os.MkdirAll(invDir, 0o755); err != nil {
		t.Fatalf("mkdir inventory: %v", err)
	}

	absPath := filepath.Join(invDir, "test.png")
	if err := os.WriteFile(absPath, testPhotoBytes(t), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	rel := filepath.ToSlash("inventory/test.png")
	deleteInventoryPhotoByRelPaths([]string{rel})

	if _, err := os.Stat(absPath); err == nil {
		t.Fatal("expected file removed, but it still exists")
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected fs.ErrNotExist, got %v", err)
	}
}

func TestDeleteInventoryPhotoByRelPaths_EmptyAndTraversalIgnored(t *testing.T) {
	orig := config.AppConfig
	uploadRoot := t.TempDir()
	config.AppConfig = &config.Config{Upload: config.UploadConfig{Path: uploadRoot}}
	t.Cleanup(func() { config.AppConfig = orig })

	invDir := filepath.Join(uploadRoot, "inventory")
	if err := os.MkdirAll(invDir, 0o755); err != nil {
		t.Fatalf("mkdir inventory: %v", err)
	}

	absPath := filepath.Join(invDir, "legit.png")
	if err := os.WriteFile(absPath, testPhotoBytes(t), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	rel := "inventory/legit.png"
	deleteInventoryPhotoByRelPaths([]string{"", "  ", ".", "../../../etc/passwd", "../../etc/passwd", rel})

	if _, err := os.Stat(absPath); err == nil {
		t.Fatal("expected legit file removed, but it still exists")
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected fs.ErrNotExist, got %v", err)
	}
}

func setupInventoryTaskServiceTestDB(t *testing.T) {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "inventory-task.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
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
		&model.Department{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ITAsset{},
		&model.InventoryPlan{},
		&model.InventoryTask{},
		&model.InventoryRecord{},
		&model.WorkflowInstance{},
		&model.WorkflowDelegation{},
	); err != nil {
		t.Fatalf("migrate inventory task tables: %v", err)
	}
	model.DB = db
}

func seedCollaborativeInventoryTaskFixture(t *testing.T) (assetAdminID, assigneeID, taskID, assetID int64) {
	t.Helper()
	setupInventoryTaskServiceTestDB(t)

	deptID := int64(10)
	dept := model.Department{ID: deptID, Name: "研发部", Code: "rd"}
	if err := model.DB.Create(&dept).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}

	assetAdmin := model.User{
		ID:           101,
		Username:     "asset.admin",
		PasswordHash: "x",
		RealName:     "资产管理员",
		Role:         model.RoleAssetAdmin,
		DepartmentID: &deptID,
		Status:       model.UserStatusActive,
	}
	assignee := model.User{
		ID:           102,
		Username:     "owner.user",
		PasswordHash: "x",
		RealName:     "责任人",
		Role:         model.RoleEmployee,
		DepartmentID: &deptID,
		Status:       model.UserStatusActive,
	}
	if err := model.DB.Create(&assetAdmin).Error; err != nil {
		t.Fatalf("create asset admin: %v", err)
	}
	if err := model.DB.Create(&assignee).Error; err != nil {
		t.Fatalf("create assignee: %v", err)
	}
	if err := model.DB.Create(&model.DepartmentRoleAssignment{
		ID:           1001,
		DepartmentID: deptID,
		UserID:       assetAdmin.ID,
		Role:         model.RoleAssetAdmin,
	}).Error; err != nil {
		t.Fatalf("create department role assignment: %v", err)
	}

	plan := model.InventoryPlan{
		ID:          201,
		Name:        "季度盘点",
		Description: "协同盘点测试",
		DueDate:     time.Now().Add(24 * time.Hour),
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: assetAdmin.ID,
	}
	if err := model.DB.Create(&plan).Error; err != nil {
		t.Fatalf("create inventory plan: %v", err)
	}

	asset := model.ITAsset{
		ID:                      301,
		AssetNo:                 "IT-301",
		Category:                model.CategoryPC,
		Ownership:               model.OwnershipPublic,
		Name:                    "测试电脑",
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &assignee.ID,
		ResponsibleDepartmentID: &deptID,
	}
	if err := model.DB.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	task := model.InventoryTask{
		ID:         401,
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assignee.ID,
		Status:     model.InventoryTaskStatusPending,
		DueDate:    plan.DueDate,
	}
	if err := model.DB.Create(&task).Error; err != nil {
		t.Fatalf("create inventory task: %v", err)
	}

	return assetAdmin.ID, assignee.ID, task.ID, asset.ID
}

func TestGetInventoryTaskDetail_AllowsCollaborativeAssetAdmin(t *testing.T) {
	assetAdminID, _, taskID, _ := seedCollaborativeInventoryTaskFixture(t)

	detail, err := GetInventoryTaskDetail(t.Context(), assetAdminID, taskID)
	if err != nil {
		t.Fatalf("GetInventoryTaskDetail returned error: %v", err)
	}
	if detail == nil || detail.Task.ID != taskID {
		t.Fatalf("expected task detail %d, got %#v", taskID, detail)
	}
}

func TestGetInventoryTaskDetail_DelegationOverridesCollaborativeCandidates(t *testing.T) {
	assetAdminID, _, taskID, assetID := seedCollaborativeInventoryTaskFixture(t)

	delegateID := int64(103)
	deptID := int64(10)
	delegate := model.User{
		ID:           delegateID,
		Username:     "delegate.user",
		PasswordHash: "x",
		RealName:     "被转办管理员",
		Role:         model.RoleAssetAdmin,
		DepartmentID: &deptID,
		Status:       model.UserStatusActive,
	}
	if err := model.DB.Create(&delegate).Error; err != nil {
		t.Fatalf("create delegate user: %v", err)
	}
	if err := model.DB.Create(&model.DepartmentRoleAssignment{
		ID:           1002,
		DepartmentID: deptID,
		UserID:       delegate.ID,
		Role:         model.RoleAssetAdmin,
	}).Error; err != nil {
		t.Fatalf("create delegate role assignment: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-inventory-delegate-1",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   taskID,
		CurrentStep:  1,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   1,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  assetAdminID,
		FormData: model.FormData{
			"task_id":    taskID,
			"asset_id":   assetID,
			"asset_no":   "IT-301",
			"asset_name": "测试电脑",
		},
	}
	if err := model.DB.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := model.DB.Model(&model.InventoryTask{}).Where("id = ?", taskID).Update("workflow_id", workflow.ID).Error; err != nil {
		t.Fatalf("attach workflow to task: %v", err)
	}
	if err := model.DB.Create(&model.WorkflowDelegation{
		ID:         9001,
		WorkflowID: workflow.ID,
		StepNo:     1,
		Role:       model.RoleAssetAdmin,
		FromUserID: assetAdminID,
		ToUserID:   delegateID,
	}).Error; err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	if _, err := GetInventoryTaskDetail(t.Context(), assetAdminID, taskID); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("expected original asset admin forbidden after delegation, got %v", err)
	}

	detail, err := GetInventoryTaskDetail(t.Context(), delegateID, taskID)
	if err != nil {
		t.Fatalf("GetInventoryTaskDetail for delegated user returned error: %v", err)
	}
	if detail == nil || detail.Task.ID != taskID {
		t.Fatalf("expected task detail %d, got %#v", taskID, detail)
	}
}

func TestFindPendingInventoryTaskForUserAsset_AllowsCollaborativeAssetAdmin(t *testing.T) {
	assetAdminID, _, taskID, assetID := seedCollaborativeInventoryTaskFixture(t)

	task, err := FindPendingInventoryTaskForUserAsset(t.Context(), assetAdminID, assetID)
	if err != nil {
		t.Fatalf("FindPendingInventoryTaskForUserAsset returned error: %v", err)
	}
	if task == nil || task.ID != taskID {
		t.Fatalf("expected task %d, got %#v", taskID, task)
	}
}

func TestResolveInventoryTaskResponsibleUserID_PrefersOriginalResponsibleDuringMaintenanceAndReturn(t *testing.T) {
	responsibleID := int64(11)
	pendingID := int64(22)

	maintenance := &model.ITAsset{
		Status:            model.ITAssetStatusMaintenance,
		ResponsibleUserID: &responsibleID,
		PendingUserID:     &pendingID,
	}
	if got := ResolveInventoryTaskResponsibleUserID(maintenance); got != responsibleID {
		t.Fatalf("maintenance should keep responsible user %d, got %d", responsibleID, got)
	}

	pendingReturn := &model.ITAsset{
		Status:            model.ITAssetStatusPendingReturn,
		ResponsibleUserID: &responsibleID,
		PendingUserID:     &pendingID,
	}
	if got := ResolveInventoryTaskResponsibleUserID(pendingReturn); got != responsibleID {
		t.Fatalf("pending_return should keep responsible user %d, got %d", responsibleID, got)
	}

	pendingAccept := &model.ITAsset{
		Status:            model.ITAssetStatusPendingAccept,
		ResponsibleUserID: &responsibleID,
		PendingUserID:     &pendingID,
	}
	if got := ResolveInventoryTaskResponsibleUserID(pendingAccept); got != pendingID {
		t.Fatalf("pending_accept should switch to pending user %d, got %d", pendingID, got)
	}
}

func TestSyncPendingInventoryTaskAssigneesForAsset_ReassignsPendingInventoryTask(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)

	deptID := int64(10)
	oldUserID := int64(101)
	newUserID := int64(102)
	planID := int64(201)
	taskID := int64(401)

	if err := model.DB.Create(&model.Department{ID: deptID, Name: "研发部", Code: "rd"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	oldUser := model.User{ID: oldUserID, Username: "old.user", PasswordHash: "x", RealName: "原责任人", Role: model.RoleEmployee, DepartmentID: &deptID, Status: model.UserStatusActive}
	newUser := model.User{ID: newUserID, Username: "new.user", PasswordHash: "x", RealName: "新责任人", Role: model.RoleEmployee, DepartmentID: &deptID, Status: model.UserStatusActive}
	if err := model.DB.Create(&oldUser).Error; err != nil {
		t.Fatalf("create old user: %v", err)
	}
	if err := model.DB.Create(&newUser).Error; err != nil {
		t.Fatalf("create new user: %v", err)
	}
	if err := model.DB.Create(&model.InventoryPlan{
		ID:          planID,
		Name:        "季度盘点",
		DueDate:     time.Now().Add(24 * time.Hour),
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: oldUserID,
	}).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	asset := model.ITAsset{
		ID:                      301,
		AssetNo:                 "IT-301",
		Category:                model.CategoryPC,
		Ownership:               model.OwnershipPublic,
		Name:                    "测试电脑",
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &oldUserID,
		ResponsibleDepartmentID: &deptID,
	}
	if err := model.DB.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID:           "wf-inv-sync-1",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   taskID,
		CurrentStep:  1,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   1,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  oldUserID,
		FormData: model.FormData{
			"asset_id":      asset.ID,
			"asset_no":      asset.AssetNo,
			"assignee_id":   oldUserID,
			"assignee_name": oldUser.RealName,
		},
	}
	if err := model.DB.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := model.DB.Create(&model.InventoryTask{
		ID:         taskID,
		PlanID:     planID,
		AssetID:    asset.ID,
		AssigneeID: oldUserID,
		WorkflowID: workflow.ID,
		Status:     model.InventoryTaskStatusPending,
		DueDate:    time.Now().Add(24 * time.Hour),
	}).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	if err := model.DB.Model(&model.ITAsset{}).Where("id = ?", asset.ID).Updates(map[string]interface{}{
		"status":                    model.ITAssetStatusPendingAccept,
		"pending_user_id":           newUserID,
		"pending_department_id":     deptID,
		"responsible_user_id":       oldUserID,
		"responsible_department_id": deptID,
	}).Error; err != nil {
		t.Fatalf("update asset to pending_accept: %v", err)
	}

	if err := SyncPendingInventoryTaskAssigneesForAsset(t.Context(), asset.ID); err != nil {
		t.Fatalf("SyncPendingInventoryTaskAssigneesForAsset returned error: %v", err)
	}

	var refreshedTask model.InventoryTask
	if err := model.DB.First(&refreshedTask, taskID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.AssigneeID != newUserID {
		t.Fatalf("expected task assignee %d, got %d", newUserID, refreshedTask.AssigneeID)
	}

	var refreshedWorkflow model.WorkflowInstance
	if err := model.DB.First(&refreshedWorkflow, "id = ?", workflow.ID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if got := toInt64Value(refreshedWorkflow.FormData["assignee_id"]); got != newUserID {
		t.Fatalf("expected workflow form_data assignee_id %d, got %d", newUserID, got)
	}
	if got := refreshedWorkflow.FormData["assignee_name"]; got != newUser.RealName {
		t.Fatalf("expected workflow form_data assignee_name %q, got %#v", newUser.RealName, got)
	}
}

func TestRepairPendingInventoryTaskAssignees_ReassignsTransferredTaskAndClearsStaleDelegation(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)

	deptID := int64(10)
	oldUserID := int64(101)
	newUserID := int64(102)
	delegateUserID := int64(103)
	planID := int64(201)
	taskID := int64(401)

	if err := model.DB.Create(&model.Department{ID: deptID, Name: "研发部", Code: "rd"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	users := []model.User{
		{ID: oldUserID, Username: "old.user", PasswordHash: "x", RealName: "原责任人", Role: model.RoleEmployee, DepartmentID: &deptID, Status: model.UserStatusActive},
		{ID: newUserID, Username: "new.user", PasswordHash: "x", RealName: "新责任人", Role: model.RoleEmployee, DepartmentID: &deptID, Status: model.UserStatusActive},
		{ID: delegateUserID, Username: "delegate.user", PasswordHash: "x", RealName: "被转办人", Role: model.RoleAssetAdmin, DepartmentID: &deptID, Status: model.UserStatusActive},
	}
	for _, user := range users {
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatalf("create user %d: %v", user.ID, err)
		}
	}
	if err := model.DB.Create(&model.InventoryPlan{
		ID:          planID,
		Name:        "季度盘点",
		DueDate:     time.Now().Add(24 * time.Hour),
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: oldUserID,
	}).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}

	asset := model.ITAsset{
		ID:                      301,
		AssetNo:                 "IT-301",
		Category:                model.CategoryPC,
		Ownership:               model.OwnershipPublic,
		Name:                    "测试电脑",
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &newUserID,
		ResponsibleDepartmentID: &deptID,
	}
	if err := model.DB.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-inventory-repair-1",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   taskID,
		CurrentStep:  1,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   1,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  oldUserID,
		FormData: model.FormData{
			"task_id":       taskID,
			"asset_id":      asset.ID,
			"assignee_id":   oldUserID,
			"assignee_name": "原责任人",
			"asset_no":      asset.AssetNo,
			"asset_name":    asset.Name,
		},
	}
	if err := model.DB.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := model.DB.Create(&model.InventoryTask{
		ID:         taskID,
		PlanID:     planID,
		AssetID:    asset.ID,
		AssigneeID: oldUserID,
		WorkflowID: workflow.ID,
		Status:     model.InventoryTaskStatusPending,
		DueDate:    time.Now().Add(24 * time.Hour),
	}).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := model.DB.Create(&model.WorkflowDelegation{
		ID:         9101,
		WorkflowID: workflow.ID,
		StepNo:     1,
		Role:       model.RoleAssetAdmin,
		FromUserID: delegateUserID,
		ToUserID:   delegateUserID,
	}).Error; err != nil {
		t.Fatalf("create stale delegation: %v", err)
	}

	fixed, err := RepairPendingInventoryTaskAssignees(t.Context())
	if err != nil {
		t.Fatalf("RepairPendingInventoryTaskAssignees returned error: %v", err)
	}
	if fixed != 1 {
		t.Fatalf("expected 1 repaired task, got %d", fixed)
	}

	var refreshedTask model.InventoryTask
	if err := model.DB.First(&refreshedTask, taskID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.AssigneeID != newUserID {
		t.Fatalf("expected repaired assignee %d, got %d", newUserID, refreshedTask.AssigneeID)
	}

	var refreshedWorkflow model.WorkflowInstance
	if err := model.DB.First(&refreshedWorkflow, "id = ?", workflow.ID).Error; err != nil {
		t.Fatalf("reload workflow: %v", err)
	}
	if got := toInt64Value(refreshedWorkflow.FormData["assignee_id"]); got != newUserID {
		t.Fatalf("expected repaired workflow assignee_id %d, got %d", newUserID, got)
	}

	var delegationCount int64
	if err := model.DB.Model(&model.WorkflowDelegation{}).
		Where("workflow_id = ?", workflow.ID).
		Count(&delegationCount).Error; err != nil {
		t.Fatalf("count delegations: %v", err)
	}
	if delegationCount != 0 {
		t.Fatalf("expected stale delegations cleared, got %d", delegationCount)
	}
}
