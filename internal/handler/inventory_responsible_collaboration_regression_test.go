package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/web"

	"gorm.io/gorm"
)

func collaborationInt64Ptr(value int64) *int64 {
	return &value
}

func TestInventoryAdminPlanLabelDescribesResponsibleCollaboration(t *testing.T) {
	content, err := web.FS.ReadFile("templates/admin/inventory.html")
	if err != nil {
		t.Fatalf("read inventory template: %v", err)
	}
	want := "管理员协同盘点：有责任人由责任人盘点，并同步区域/部门管理员；无责任人由管理员盘点"
	if !strings.Contains(string(content), want) {
		t.Fatalf("inventory admin plan label does not contain %q", want)
	}
}

func TestCreateInventoryPlanKeepsResponsibleAssigneeAndSharesManagerPending(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	_ = captureInventoryAssignmentNotifications(t)

	const (
		deptID                 int64 = 3300
		creatorID              int64 = 3301
		responsibleID          int64 = 3302
		pendingResponsibleID   int64 = 3303
		regionITID             int64 = 3304
		regionAssetAdminID     int64 = 3305
		departmentITID         int64 = 3306
		departmentAssetAdminID int64 = 3307
		inactiveResponsibleID  int64 = 3308
		deletedResponsibleID   int64 = 3309
	)
	createLifecycleDeptAndUsers(t, db, deptID, "责任人盘点协同测试部",
		lifecycleUser(creatorID, "inventory_creator", model.RoleAdmin, deptID),
		lifecycleUser(responsibleID, "asset_responsible", model.RoleEmployee, deptID),
		lifecycleUser(pendingResponsibleID, "pending_responsible", model.RoleEmployee, deptID),
		lifecycleUser(regionITID, "region_it", model.RoleITEngineer, deptID),
		lifecycleUser(regionAssetAdminID, "region_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(departmentITID, "department_it_collaborator", model.RoleITEngineer, deptID),
		lifecycleUser(departmentAssetAdminID, "department_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(inactiveResponsibleID, "inactive_responsible", model.RoleEmployee, deptID),
		lifecycleUser(deletedResponsibleID, "deleted_responsible", model.RoleEmployee, deptID),
	)
	if err := db.Model(&model.User{}).Where("id = ?", inactiveResponsibleID).Update("status", model.UserStatusInactive).Error; err != nil {
		t.Fatalf("deactivate responsible user: %v", err)
	}
	if err := db.Delete(&model.User{}, deletedResponsibleID).Error; err != nil {
		t.Fatalf("delete responsible user: %v", err)
	}
	for _, assignment := range []model.DepartmentRoleAssignment{
		{ID: 33061, DepartmentID: deptID, UserID: departmentITID, Role: model.RoleITEngineer},
		{ID: 33071, DepartmentID: deptID, UserID: departmentAssetAdminID, Role: model.RoleAssetAdmin},
	} {
		if err := db.Create(&assignment).Error; err != nil {
			t.Fatalf("create department role assignment: %v", err)
		}
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "上海",
			Source: model.StorageLocationSourceBuiltin,
			RoleAssignments: map[string][]int64{
				model.RoleITEngineer: {regionITID},
				model.RoleAssetAdmin: {regionAssetAdminID},
			},
		},
	}); err != nil {
		t.Fatalf("save storage location assignments: %v", err)
	}

	type collaborator struct {
		id       int64
		role     string
		username string
	}
	regionCollaborators := []collaborator{
		{id: regionITID, role: model.RoleITEngineer, username: "region_it"},
		{id: regionAssetAdminID, role: model.RoleAssetAdmin, username: "region_asset_admin"},
	}
	departmentCollaborators := []collaborator{
		{id: departmentITID, role: model.RoleITEngineer, username: "department_it_collaborator"},
		{id: departmentAssetAdminID, role: model.RoleAssetAdmin, username: "department_asset_admin"},
	}

	tests := []struct {
		name                    string
		planType                string
		location                string
		status                  string
		responsibleUserID       *int64
		pendingUserID           *int64
		responsibleDepartmentID *int64
		pendingDepartmentID     *int64
		wantAssigneeID          int64
		wantTask                bool
		collaborators           []collaborator
	}{
		{
			name:                    "normal mixed plan assigns responsible and shares regional pending",
			planType:                "mixed",
			location:                "上海",
			status:                  model.ITAssetStatusInUse,
			responsibleUserID:       collaborationInt64Ptr(responsibleID),
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          responsibleID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:                    "normal admin plan still assigns responsible and shares regional pending",
			planType:                "admin",
			location:                "上海",
			status:                  model.ITAssetStatusInUse,
			responsibleUserID:       collaborationInt64Ptr(responsibleID),
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          responsibleID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:                    "normal responsible plan shares department pending without regional assignment",
			planType:                "responsible",
			location:                "部门仓库",
			status:                  model.ITAssetStatusInUse,
			responsibleUserID:       collaborationInt64Ptr(responsibleID),
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          responsibleID,
			wantTask:                true,
			collaborators:           departmentCollaborators,
		},
		{
			name:                    "boundary pending accept asset assigns pending responsible",
			planType:                "responsible",
			location:                "上海",
			status:                  model.ITAssetStatusPendingAccept,
			responsibleUserID:       collaborationInt64Ptr(responsibleID),
			pendingUserID:           collaborationInt64Ptr(pendingResponsibleID),
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			pendingDepartmentID:     collaborationInt64Ptr(deptID),
			wantAssigneeID:          pendingResponsibleID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:                    "boundary mixed plan without responsible assigns regional manager",
			planType:                "mixed",
			location:                "上海",
			status:                  model.ITAssetStatusIdle,
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          regionITID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:                    "boundary admin plan without responsible assigns regional manager",
			planType:                "admin",
			location:                "上海",
			status:                  model.ITAssetStatusIdle,
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          regionITID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:                    "error inactive responsible falls back to regional manager",
			planType:                "mixed",
			location:                "上海",
			status:                  model.ITAssetStatusInUse,
			responsibleUserID:       collaborationInt64Ptr(inactiveResponsibleID),
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          regionITID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:                    "error deleted responsible falls back to regional manager",
			planType:                "admin",
			location:                "上海",
			status:                  model.ITAssetStatusInUse,
			responsibleUserID:       collaborationInt64Ptr(deletedResponsibleID),
			responsibleDepartmentID: collaborationInt64Ptr(deptID),
			wantAssigneeID:          regionITID,
			wantTask:                true,
			collaborators:           regionCollaborators,
		},
		{
			name:          "error unowned asset without managers is skipped",
			planType:      "mixed",
			location:      "无人区域",
			status:        model.ITAssetStatusIdle,
			wantTask:      false,
			collaborators: nil,
		},
	}

	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			asset := model.ITAsset{
				AssetNo:                 fmt.Sprintf("INV-COLLAB-%02d", index+1),
				SN:                      fmt.Sprintf("INV-COLLAB-SN-%02d", index+1),
				Category:                model.CategoryPC,
				Name:                    test.name,
				Status:                  test.status,
				Location:                test.location,
				ResponsibleUserID:       test.responsibleUserID,
				PendingUserID:           test.pendingUserID,
				ResponsibleDepartmentID: test.responsibleDepartmentID,
				PendingDepartmentID:     test.pendingDepartmentID,
			}
			if err := db.Create(&asset).Error; err != nil {
				t.Fatalf("create test asset: %v", err)
			}

			callJSONHandler(t, http.MethodPost, "/admin/api/inventory/plans", map[string]interface{}{
				"name":      fmt.Sprintf("责任人协同盘点-%02d", index+1),
				"due_date":  "2026-08-31",
				"type":      test.planType,
				"asset_ids": []int64{asset.ID},
			}, setLifecycleUserContext(creatorID, model.RoleAdmin), (&AdminHandler{}).CreateInventoryPlan)

			var task model.InventoryTask
			err := db.Where("asset_id = ?", asset.ID).First(&task).Error
			if !test.wantTask {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					t.Fatalf("inventory task error = %v, want record not found", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("load inventory task: %v", err)
			}
			if task.AssigneeID != test.wantAssigneeID {
				t.Fatalf("inventory assignee = %d, want %d", task.AssigneeID, test.wantAssigneeID)
			}

			var workflow model.WorkflowInstance
			if err := db.Where("id = ?", task.WorkflowID).First(&workflow).Error; err != nil {
				t.Fatalf("load inventory workflow: %v", err)
			}
			assigneePending := filterPendingWorkflowsForUser(
				[]model.WorkflowInstance{workflow},
				test.wantAssigneeID,
				[]string{model.RoleEmployee},
				"",
				"",
			)
			if len(assigneePending) != 1 {
				t.Fatalf("assignee pending workflows = %d, want 1", len(assigneePending))
			}
			for _, manager := range test.collaborators {
				managerPending := filterPendingWorkflowsForUser(
					[]model.WorkflowInstance{workflow},
					manager.id,
					[]string{manager.role},
					manager.username,
					manager.username,
				)
				if len(managerPending) != 1 {
					t.Errorf("manager %d (%s) pending workflows = %d, want 1", manager.id, manager.role, len(managerPending))
				}
			}
		})
	}
}
