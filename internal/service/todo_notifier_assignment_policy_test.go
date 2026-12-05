package service

import (
	"slices"
	"testing"

	"ITAssetPro/internal/model"
)

func TestResolveWorkflowPendingUserIDs_TargetedStepParity(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)
	if err := model.DB.AutoMigrate(&model.AppSetting{}); err != nil {
		t.Fatalf("migrate app settings: %v", err)
	}
	const (
		initiatorID      int64 = 9101
		targetUserID     int64 = 9102
		departmentUserID int64 = 9103
		locationUserID   int64 = 9104
		initiatorDeptID  int64 = 9111
		targetDeptID     int64 = 9112
	)
	if err := model.DB.Create(&[]model.Department{
		{ID: initiatorDeptID, Name: "通知发起部门", Code: "notify-initiator"},
		{ID: targetDeptID, Name: "通知目标部门", Code: "notify-target"},
	}).Error; err != nil {
		t.Fatalf("create departments: %v", err)
	}
	if err := model.DB.Create(&[]model.User{
		{ID: initiatorID, Username: "notify_initiator", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: int64PointerForServiceTest(initiatorDeptID)},
		{ID: targetUserID, Username: "notify_target", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: int64PointerForServiceTest(initiatorDeptID)},
		{ID: departmentUserID, Username: "notify_department", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: int64PointerForServiceTest(targetDeptID)},
		{ID: locationUserID, Username: "notify_location", Role: model.RoleAssetAdmin, Status: model.UserStatusActive, DepartmentID: int64PointerForServiceTest(targetDeptID)},
	}).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	pendingUserID := targetUserID
	if err := model.DB.Create(&model.ITAsset{
		ID: 9121, AssetNo: "NOTIFY-RECEIVE-FALLBACK", Category: model.CategoryPC,
		Name: "通知领用回退资产", Status: model.ITAssetStatusPendingAccept, PendingUserID: &pendingUserID,
	}).Error; err != nil {
		t.Fatalf("create receive fallback asset: %v", err)
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "广州库房",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {locationUserID},
			},
		},
	}); err != nil {
		t.Fatalf("save storage locations: %v", err)
	}

	tests := []struct {
		name     string
		workflow model.WorkflowInstance
		role     string
		want     []int64
	}{
		{
			name: "normal/three_step_transfer_targets_receiver",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeTransfer, CurrentStep: 3, CurrentRole: model.RoleEmployee,
				TotalSteps: 3, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "normal/general_assignment_targets_receiver",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeGeneralAssign, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "boundary/asset_receive_targets_pending_user",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"pending_user_id": targetUserID},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "boundary/asset_receive_target_falls_back_to_form_asset_id",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"asset_id": int64(9121)},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "boundary/asset_receive_correction_targets_reviewer",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 3, CurrentRole: model.RoleEmployee,
				TotalSteps: 3, InitiatorID: initiatorID, FormData: model.FormData{"asset_receive_reviewer_user_id": targetUserID},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "boundary/admin_checkout_targets_receiver",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAdminCheckout, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "boundary/intangible_assignment_targets_user",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee, want: []int64{targetUserID},
		},
		{
			name: "boundary/intangible_assignment_targets_department_members",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_department_id": targetDeptID},
			},
			role: model.RoleEmployee, want: []int64{departmentUserID, locationUserID},
		},
		{
			name: "boundary/intangible_assignment_targets_storage_location_assignee",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_storage_location": "广州库房"},
			},
			role: model.RoleAssetAdmin, want: []int64{locationUserID},
		},
		{
			name: "error/admin_checkout_without_target_has_no_recipient",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAdminCheckout, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{},
			},
			role: model.RoleEmployee, want: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveWorkflowPendingUserIDs(&test.workflow, test.role)
			if !slices.Equal(got, test.want) {
				t.Fatalf("notification user IDs = %v, want %v", got, test.want)
			}
		})
	}
}

func TestResolveWorkflowPendingRoles_MatchesHandlerAuthorization(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)

	tests := []struct {
		name     string
		workflow model.WorkflowInstance
		want     []string
	}{
		{
			name: "normal/repair_asset_admin_step_also_notifies_it_engineer",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeRepair, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin,
			},
			want: []string{model.RoleAssetAdmin, model.RoleITEngineer},
		},
		{
			name: "error/asset_receive_correction_does_not_notify_unprivileged_roles",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 3, CurrentRole: model.RoleEmployee,
			},
			want: []string{model.RoleEmployee},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveWorkflowPendingRoles(&test.workflow)
			if !slices.Equal(got, test.want) {
				t.Fatalf("notification roles = %v, want %v", got, test.want)
			}
		})
	}
}

func TestResolveWorkflowPendingRoles_DelegationSuppressesCollaborativeRoleBroadcast(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)
	if err := model.DB.AutoMigrate(&model.WorkflowTemplate{}); err != nil {
		t.Fatalf("migrate workflow templates: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-notify-delegated-collaborative-step", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypeReturn, CurrentStep: 2, CurrentRole: model.RoleITEngineer,
		TotalSteps: 2, Status: model.WorkflowStatusPending,
	}
	if err := model.DB.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := model.DB.Create(&model.WorkflowDelegation{
		ID: 9151, WorkflowID: workflow.ID, StepNo: workflow.CurrentStep,
		Role: model.RoleITEngineer, FromUserID: 9152, ToUserID: 9153,
	}).Error; err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	got := resolveWorkflowPendingRoles(&workflow)
	want := []string{model.RoleITEngineer}
	if !slices.Equal(got, want) {
		t.Fatalf("notification roles = %v, want %v", got, want)
	}
}

func TestResolveWorkflowPendingUserIDs_InventoryMergesAssigneeWithLocationRoleUsers(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)
	if err := model.DB.AutoMigrate(&model.AppSetting{}); err != nil {
		t.Fatalf("migrate app settings: %v", err)
	}
	const (
		assigneeID      int64 = 9201
		locationAdminID int64 = 9202
		taskID          int64 = 9211
	)
	if err := model.DB.Create(&[]model.User{
		{ID: assigneeID, Username: "inventory_notify_assignee", Role: model.RoleEmployee, Status: model.UserStatusActive},
		{ID: locationAdminID, Username: "inventory_notify_location_admin", Role: model.RoleAssetAdmin, Status: model.UserStatusActive},
	}).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	if err := model.DB.Create(&model.InventoryTask{
		ID: taskID, PlanID: 9212, AssetID: 9213, AssigneeID: assigneeID,
		AssetType: model.AssetTypeIT, Status: model.InventoryTaskStatusPending,
	}).Error; err != nil {
		t.Fatalf("create inventory task: %v", err)
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name: "深圳库房", Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {locationAdminID}},
		},
	}); err != nil {
		t.Fatalf("save storage location: %v", err)
	}

	workflow := &model.WorkflowInstance{
		ID: "wf-inventory-location-notification", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypeInventory, BusinessID: taskID,
		CurrentStep: 1, CurrentRole: model.RoleAssetAdmin, TotalSteps: 1,
		Status: model.WorkflowStatusPending, FormData: model.FormData{"asset_location": "深圳库房"},
	}
	got := resolveWorkflowPendingUserIDs(workflow, model.RoleAssetAdmin)
	slices.Sort(got)
	want := []int64{assigneeID, locationAdminID}
	if !slices.Equal(got, want) {
		t.Fatalf("notification user IDs = %v, want %v", got, want)
	}
}

func TestResolveWorkflowPendingUserIDs_LocationRoutingDisablesOtherRoleDepartmentFallback(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)
	if err := model.DB.AutoMigrate(&model.AppSetting{}); err != nil {
		t.Fatalf("migrate app settings: %v", err)
	}
	const (
		departmentID    int64 = 9301
		itEngineerID    int64 = 9311
		locationAdminID int64 = 9312
	)
	if err := model.DB.Create(&model.Department{ID: departmentID, Name: "库位跨角色部门", Code: "location-cross-role"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	if err := model.DB.Create(&[]model.User{
		{ID: itEngineerID, Username: "location_cross_role_it", Role: model.RoleITEngineer, Status: model.UserStatusActive, DepartmentID: int64PointerForServiceTest(departmentID)},
		{ID: locationAdminID, Username: "location_cross_role_admin", Role: model.RoleAssetAdmin, Status: model.UserStatusActive, DepartmentID: int64PointerForServiceTest(departmentID)},
	}).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	if err := model.DB.Create(&model.DepartmentRoleAssignment{
		ID: 9321, DepartmentID: departmentID, UserID: itEngineerID, Role: model.RoleITEngineer,
	}).Error; err != nil {
		t.Fatalf("create IT role assignment: %v", err)
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name: "杭州库房", Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {locationAdminID}},
		},
	}); err != nil {
		t.Fatalf("save storage location: %v", err)
	}
	workflow := &model.WorkflowInstance{
		ID: "wf-location-cross-role-notification", AssetType: model.AssetTypeIT,
		BusinessType: model.BusinessTypeRepair, CurrentStep: 2, CurrentRole: model.RoleITEngineer,
		TotalSteps: 2, Status: model.WorkflowStatusPending,
		FormData: model.FormData{"department_id": departmentID, "asset_location": "杭州库房"},
	}
	if got := resolveWorkflowPendingUserIDs(workflow, model.RoleITEngineer); len(got) != 0 {
		t.Fatalf("IT notification users = %v, want none when location routing is configured for a collaborative role", got)
	}
}

func int64PointerForServiceTest(value int64) *int64 {
	return &value
}
