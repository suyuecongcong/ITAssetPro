package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TestResolveWorkflowPendingUserIDsForRole_TargetedSteps(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	const (
		initiatorID      int64 = 8101
		targetUserID     int64 = 8102
		departmentUserID int64 = 8103
		locationUserID   int64 = 8104
		initiatorDeptID  int64 = 8111
		targetDeptID     int64 = 8112
	)

	departments := []model.Department{
		{ID: initiatorDeptID, Name: "发起部门", Code: "assignment-initiator"},
		{ID: targetDeptID, Name: "目标部门", Code: "assignment-target"},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatalf("create departments: %v", err)
	}
	users := []model.User{
		lifecycleUser(initiatorID, "assignment_initiator", model.RoleEmployee, initiatorDeptID),
		lifecycleUser(targetUserID, "assignment_target", model.RoleEmployee, initiatorDeptID),
		lifecycleUser(departmentUserID, "assignment_department", model.RoleEmployee, targetDeptID),
		lifecycleUser(locationUserID, "assignment_location", model.RoleAssetAdmin, targetDeptID),
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	pendingUserID := targetUserID
	if err := db.Create(&model.ITAsset{
		ID: 8121, AssetNo: "POLICY-RECEIVE-FALLBACK", Category: model.CategoryPC,
		Name: "领用回退资产", Status: model.ITAssetStatusPendingAccept, PendingUserID: &pendingUserID,
	}).Error; err != nil {
		t.Fatalf("create receive fallback asset: %v", err)
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "北京库房",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {locationUserID},
			},
		},
	}); err != nil {
		t.Fatalf("save storage location: %v", err)
	}

	tests := []struct {
		name     string
		workflow model.WorkflowInstance
		role     string
		want     []int64
	}{
		{
			name: "normal/transfer_target_confirmation",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeTransfer, CurrentStep: 3, CurrentRole: model.RoleEmployee,
				TotalSteps: 3, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "normal/general_assignment_target",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeGeneralAssign, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "boundary/asset_receive_target",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"pending_user_id": targetUserID},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "boundary/asset_receive_target_falls_back_to_form_asset_id",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"asset_id": int64(8121)},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "boundary/asset_receive_correction_reviewer",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 3, CurrentRole: model.RoleEmployee,
				TotalSteps: 3, InitiatorID: initiatorID, FormData: model.FormData{"asset_receive_reviewer_user_id": targetUserID},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "boundary/admin_checkout_target",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAdminCheckout, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "boundary/intangible_assignment_user_target",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": targetUserID},
			},
			role: model.RoleEmployee,
			want: []int64{targetUserID},
		},
		{
			name: "boundary/intangible_assignment_department_target",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_department_id": targetDeptID},
			},
			role: model.RoleEmployee,
			want: []int64{departmentUserID, locationUserID},
		},
		{
			name: "boundary/intangible_assignment_storage_location",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{"target_storage_location": "北京库房"},
			},
			role: model.RoleAssetAdmin,
			want: []int64{locationUserID},
		},
		{
			name: "error/admin_checkout_missing_target_does_not_fall_back_to_initiator",
			workflow: model.WorkflowInstance{
				BusinessType: model.BusinessTypeAdminCheckout, CurrentStep: 2, CurrentRole: model.RoleEmployee,
				TotalSteps: 2, InitiatorID: initiatorID, FormData: model.FormData{},
			},
			role: model.RoleEmployee,
			want: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveWorkflowPendingUserIDsForRole(&test.workflow, test.role)
			if !slices.Equal(got, test.want) {
				t.Fatalf("pending user IDs = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHandleStep_TargetedActorsOverrideScopeAndRejectOtherEmployees(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const (
		workflowDeptID int64 = 8201
		actorDeptID    int64 = 8202
		targetDeptID   int64 = 8203
		initiatorID    int64 = 8211
		actorID        int64 = 8212
		plainUserID    int64 = 8213
		otherTargetID  int64 = 8214
	)

	departments := []model.Department{
		{ID: workflowDeptID, Name: "流程部门", Code: "policy-workflow"},
		{ID: actorDeptID, Name: "处理人部门", Code: "policy-actor"},
		{ID: targetDeptID, Name: "目标部门", Code: "policy-target"},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatalf("create departments: %v", err)
	}
	users := []model.User{
		lifecycleUser(initiatorID, "policy_initiator", model.RoleEmployee, workflowDeptID),
		lifecycleUser(actorID, "policy_actor", model.RoleEmployee, actorDeptID),
		lifecycleUser(plainUserID, "policy_plain", model.RoleEmployee, workflowDeptID),
		lifecycleUser(otherTargetID, "policy_other_target", model.RoleEmployee, targetDeptID),
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	for index, role := range []string{model.RoleITEngineer, model.RoleAssetAdmin} {
		if err := db.Create(&model.DepartmentRoleAssignment{
			ID: int64(8220 + index), DepartmentID: actorDeptID, UserID: actorID, Role: role,
		}).Error; err != nil {
			t.Fatalf("create actor role %s: %v", role, err)
		}
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "上海库房",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {actorID},
				model.RoleITEngineer: {actorID},
			},
		},
		{Name: "北京库房", Source: model.StorageLocationSourceManual},
	}); err != nil {
		t.Fatalf("save storage locations: %v", err)
	}

	type testCase struct {
		name        string
		workflow    model.WorkflowInstance
		userID      int64
		roles       []string
		wantStatus  int
		prepareData func(t *testing.T, workflow *model.WorkflowInstance)
	}
	tests := []testCase{
		{
			name: "normal/transfer_target_outside_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-transfer-target", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeTransfer,
				CurrentStep: 3, CurrentRole: model.RoleEmployee, TotalSteps: 3, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": actorID},
			},
			userID: actorID, roles: []string{model.RoleITEngineer}, wantStatus: http.StatusBadRequest,
		},
		{
			name: "normal/general_assignment_target_outside_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-general-target", AssetType: model.AssetTypeGeneral, BusinessType: model.BusinessTypeGeneralAssign,
				CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": actorID, "department_id": workflowDeptID},
			},
			userID: actorID, roles: []string{model.RoleITEngineer}, wantStatus: http.StatusBadRequest,
		},
		{
			name: "boundary/inventory_assignee_outside_asset_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-inventory-assignee", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeInventory,
				CurrentStep: 1, CurrentRole: model.RoleITEngineer, TotalSteps: 1, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{},
			},
			userID: actorID, roles: []string{model.RoleITEngineer}, wantStatus: http.StatusBadRequest,
			prepareData: func(t *testing.T, workflow *model.WorkflowInstance) {
				asset := model.ITAsset{
					ID: 8231, AssetNo: "POLICY-INVENTORY-ASSET", Category: model.CategoryPC, Name: "盘点资产",
					Status: model.ITAssetStatusInUse, Location: "北京库房", ResponsibleDepartmentID: int64Pointer(workflowDeptID),
				}
				if err := db.Create(&asset).Error; err != nil {
					t.Fatalf("create inventory asset: %v", err)
				}
				task := model.InventoryTask{
					ID: 8232, PlanID: 8233, AssetID: asset.ID, AssigneeID: actorID,
					AssetType: model.AssetTypeIT, Status: model.InventoryTaskStatusPending,
				}
				if err := db.Create(&task).Error; err != nil {
					t.Fatalf("create inventory task: %v", err)
				}
				workflow.BusinessID = task.ID
				workflow.FormData["task_id"] = task.ID
				workflow.FormData["asset_id"] = asset.ID
			},
		},
		{
			name: "boundary/asset_receive_reviewer_outside_pending_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-receive-reviewer", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
				CurrentStep: 3, CurrentRole: model.RoleEmployee, TotalSteps: 3, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{
					"asset_receive_reviewer_user_id": actorID, "pending_department_id": workflowDeptID,
				},
			},
			userID: actorID, roles: []string{model.RoleAssetAdmin}, wantStatus: http.StatusBadRequest,
		},
		{
			name: "boundary/admin_checkout_target_outside_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-admin-target", AssetType: model.AssetTypeAdmin, BusinessType: model.BusinessTypeAdminCheckout,
				CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": actorID},
			},
			userID: actorID, roles: []string{model.RoleITEngineer}, wantStatus: http.StatusBadRequest,
		},
		{
			name: "boundary/intangible_user_target_outside_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-intangible-user", AssetType: model.AssetTypeIntangible, BusinessType: model.BusinessTypeIntangibleAssign,
				CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": actorID},
			},
			userID: actorID, roles: []string{model.RoleITEngineer}, wantStatus: http.StatusBadRequest,
		},
		{
			name: "boundary/intangible_storage_assignee_outside_department",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-intangible-location", AssetType: model.AssetTypeIntangible, BusinessType: model.BusinessTypeIntangibleAssign,
				CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_storage_location": "上海库房"},
			},
			userID: actorID, roles: []string{model.RoleAssetAdmin}, wantStatus: http.StatusBadRequest,
		},
		{
			name: "error/general_assignment_other_employee",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-general-other", AssetType: model.AssetTypeGeneral, BusinessType: model.BusinessTypeGeneralAssign,
				CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": otherTargetID, "department_id": workflowDeptID},
			},
			userID: plainUserID, roles: []string{model.RoleEmployee}, wantStatus: http.StatusForbidden,
		},
		{
			name: "error/asset_receive_other_employee",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-receive-other", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
				CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"pending_user_id": otherTargetID, "pending_department_id": workflowDeptID},
			},
			userID: plainUserID, roles: []string{model.RoleEmployee}, wantStatus: http.StatusForbidden,
		},
		{
			name: "error/asset_receive_correction_other_employee",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-receive-review-other", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
				CurrentStep: 3, CurrentRole: model.RoleEmployee, TotalSteps: 3, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{
					"asset_receive_reviewer_user_id": otherTargetID, "pending_department_id": workflowDeptID,
				},
			},
			userID: plainUserID, roles: []string{model.RoleEmployee}, wantStatus: http.StatusForbidden,
		},
		{
			name: "error/admin_checkout_other_employee",
			workflow: model.WorkflowInstance{
				ID: "wf-policy-admin-other", AssetType: model.AssetTypeAdmin, BusinessType: model.BusinessTypeAdminCheckout,
				CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"target_user_id": otherTargetID},
			},
			userID: plainUserID, roles: []string{model.RoleEmployee}, wantStatus: http.StatusForbidden,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workflow := test.workflow
			if test.prepareData != nil {
				test.prepareData(t, &workflow)
			}
			if err := db.Create(&workflow).Error; err != nil {
				t.Fatalf("create workflow: %v", err)
			}

			recorder := handleMalformedWorkflowStepRequest(t, workflow.ID, test.userID, test.roles)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
		})
	}
}

func TestPendingWorkflowRouting_MultiDepartmentPurchaseAndCollaborativeRoles(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	const (
		primaryDeptID   int64 = 8301
		secondaryDeptID int64 = 8302
		initiatorID     int64 = 8311
		financeUserID   int64 = 8312
	)
	if err := db.Create(&[]model.Department{
		{ID: primaryDeptID, Name: "采购主部门", Code: "purchase-primary"},
		{ID: secondaryDeptID, Name: "采购次部门", Code: "purchase-secondary"},
	}).Error; err != nil {
		t.Fatalf("create departments: %v", err)
	}
	if err := db.Create(&[]model.User{
		lifecycleUser(initiatorID, "purchase_initiator", model.RoleEmployee, primaryDeptID),
		lifecycleUser(financeUserID, "purchase_secondary_finance", model.RoleFinance, secondaryDeptID),
	}).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	if err := db.Create(&model.DepartmentRoleAssignment{
		ID: 8321, DepartmentID: secondaryDeptID, UserID: financeUserID, Role: model.RoleFinance,
	}).Error; err != nil {
		t.Fatalf("create finance assignment: %v", err)
	}

	purchase := model.WorkflowInstance{
		ID: "wf-policy-purchase-multi-dept", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypePurchaseEntry,
		CurrentStep: 5, CurrentRole: model.RoleFinance, TotalSteps: 5, Status: model.WorkflowStatusPending,
		InitiatorID: initiatorID,
		FormData: model.FormData{
			"department_id":  primaryDeptID,
			"department_ids": []interface{}{primaryDeptID, secondaryDeptID},
			"asset_list": []interface{}{
				map[string]interface{}{"department_id": primaryDeptID},
				map[string]interface{}{"department_id": secondaryDeptID},
			},
		},
	}
	gotIDs := resolveWorkflowPendingUserIDsForRole(&purchase, model.RoleFinance)
	if !slices.Equal(gotIDs, []int64{financeUserID}) {
		t.Fatalf("multi-department purchase users = %v, want [%d]", gotIDs, financeUserID)
	}
	filtered := filterPendingWorkflowsForUser(
		[]model.WorkflowInstance{purchase}, financeUserID, []string{model.RoleFinance},
		"purchase_secondary_finance", "purchase_secondary_finance",
	)
	if len(filtered) != 1 || filtered[0].ID != purchase.ID {
		t.Fatalf("secondary department pending workflows = %#v, want workflow %s", filtered, purchase.ID)
	}

	roleTests := []struct {
		name     string
		workflow model.WorkflowInstance
		want     []string
	}{
		{
			name: "asset_receive_correction_excludes_unprivileged_collaborators",
			workflow: model.WorkflowInstance{
				AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeAssetReceive,
				CurrentStep: 3, CurrentRole: model.RoleEmployee,
			},
			want: []string{model.RoleEmployee},
		},
		{
			name: "repair_uses_template_it_role_and_includes_asset_admin",
			workflow: model.WorkflowInstance{
				AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeRepair,
				CurrentStep: 2, CurrentRole: model.RoleAssetAdmin,
			},
			want: []string{model.RoleITEngineer, model.RoleAssetAdmin},
		},
	}
	for _, test := range roleTests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveWorkflowPendingRolesForInstance(&test.workflow)
			if !slices.Equal(got, test.want) {
				t.Fatalf("pending roles = %v, want %v", got, test.want)
			}
		})
	}
}

func TestFilterPendingWorkflows_DelegationOverridesExplicitAssignee(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	const (
		departmentID      int64 = 8401
		initiatorID       int64 = 8411
		originalAssignee  int64 = 8412
		delegatedAssignee int64 = 8413
		unrelatedUser     int64 = 8414
	)
	if err := db.Create(&model.Department{ID: departmentID, Name: "转办测试部门", Code: "delegation-policy"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	if err := db.Create(&[]model.User{
		lifecycleUser(initiatorID, "delegation_initiator", model.RoleEmployee, departmentID),
		lifecycleUser(originalAssignee, "delegation_original", model.RoleEmployee, departmentID),
		lifecycleUser(delegatedAssignee, "delegation_target", model.RoleEmployee, departmentID),
		lifecycleUser(unrelatedUser, "delegation_unrelated", model.RoleEmployee, departmentID),
	}).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID: "wf-policy-explicit-assignee-delegated", AssetType: model.AssetTypeGeneral,
		BusinessType: model.BusinessTypeGeneralAssign, BusinessID: 8421,
		CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: initiatorID,
		FormData: model.FormData{"target_user_id": originalAssignee, "department_id": departmentID},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := db.Create(&model.WorkflowDelegation{
		ID: 8422, WorkflowID: workflow.ID, StepNo: workflow.CurrentStep,
		Role: model.RoleEmployee, FromUserID: originalAssignee, ToUserID: delegatedAssignee,
	}).Error; err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	tests := []struct {
		name   string
		userID int64
		want   bool
	}{
		{name: "normal/delegated_user_receives_pending_workflow", userID: delegatedAssignee, want: true},
		{name: "boundary/original_assignee_loses_pending_workflow", userID: originalAssignee, want: false},
		{name: "error/unrelated_user_cannot_see_pending_workflow", userID: unrelatedUser, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := filterPendingWorkflowsForUser(
				[]model.WorkflowInstance{workflow}, test.userID, []string{model.RoleEmployee}, "", "",
			)
			if (len(got) == 1) != test.want {
				t.Fatalf("pending workflow count = %d, want visible = %t", len(got), test.want)
			}
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Set("user_id", test.userID)
			context.Set("role", model.RoleEmployee)
			context.Set("roles", []string{model.RoleEmployee})
			if canAccessWorkflowForCurrentUser(context, &workflow) != test.want {
				t.Fatalf("workflow page access = %t, want %t", !test.want, test.want)
			}
		})
	}
}

func TestHandleStep_DelegatedIntangibleTargetOverridesOriginalTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const (
		departmentID      int64 = 8501
		initiatorID       int64 = 8511
		originalAssignee  int64 = 8512
		delegatedAssignee int64 = 8513
	)
	if err := db.Create(&model.Department{ID: departmentID, Name: "无形资产转办部门", Code: "intangible-delegation"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	if err := db.Create(&[]model.User{
		lifecycleUser(initiatorID, "intangible_delegation_initiator", model.RoleEmployee, departmentID),
		lifecycleUser(originalAssignee, "intangible_delegation_original", model.RoleEmployee, departmentID),
		lifecycleUser(delegatedAssignee, "intangible_delegation_target", model.RoleEmployee, departmentID),
	}).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-policy-intangible-delegated", AssetType: model.AssetTypeIntangible,
		BusinessType: model.BusinessTypeIntangibleAssign, BusinessID: 8521,
		CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: initiatorID,
		FormData: model.FormData{"target_user_id": originalAssignee},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := db.Create(&model.WorkflowDelegation{
		ID: 8522, WorkflowID: workflow.ID, StepNo: workflow.CurrentStep,
		Role: model.RoleEmployee, FromUserID: originalAssignee, ToUserID: delegatedAssignee,
	}).Error; err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	recorder := handleMalformedWorkflowStepRequest(
		t, workflow.ID, delegatedAssignee, []string{model.RoleEmployee},
	)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body=%s", recorder.Code, http.StatusBadRequest, recorder.Body.String())
	}
}

func TestFilterPendingWorkflows_BatchesAssignmentPolicyQueries(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	const (
		departmentID  int64 = 8601
		userID        int64 = 8611
		workflowCount       = 501
	)
	if err := db.Create(&model.Department{ID: departmentID, Name: "批量权限部门", Code: "assignment-batch"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	user := lifecycleUser(userID, "assignment_batch_user", model.RoleEmployee, departmentID)
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	workflows := make([]model.WorkflowInstance, 0, workflowCount)
	for index := 0; index < workflowCount; index++ {
		workflows = append(workflows, model.WorkflowInstance{
			ID: "wf-policy-assignment-batch-" + strconv.Itoa(index), AssetType: model.AssetTypeIntangible,
			BusinessType: model.BusinessTypeIntangibleAssign, BusinessID: int64(8620 + index),
			CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
			Status: model.WorkflowStatusPending, InitiatorID: userID,
			FormData: model.FormData{"target_department_id": departmentID},
		})
	}

	queryCount := 0
	maxQueryVariables := 0
	const callbackName = "test:count_assignment_policy_queries"
	if err := db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		queryCount++
		if len(tx.Statement.Vars) > maxQueryVariables {
			maxQueryVariables = len(tx.Statement.Vars)
		}
	}); err != nil {
		t.Fatalf("register query callback: %v", err)
	}

	got := filterPendingWorkflowsForUser(workflows, userID, []string{model.RoleEmployee}, "", "")
	if len(got) != workflowCount {
		t.Fatalf("pending workflow count = %d, want %d", len(got), workflowCount)
	}
	if queryCount > 10 {
		t.Fatalf("query count = %d, want at most 10 for %d workflows", queryCount, workflowCount)
	}
	if maxQueryVariables > workflowPendingPreloadBatchSize {
		t.Fatalf("max query variables = %d, want at most %d", maxQueryVariables, workflowPendingPreloadBatchSize)
	}
}

func TestFilterPendingWorkflows_RestrictedAssigneeIgnoresRoleNameAlias(t *testing.T) {
	withAssetLifecycleTestDB(t)
	workflow := model.WorkflowInstance{
		ID: "wf-policy-restricted-name-alias", AssetType: model.AssetTypeGeneral,
		BusinessType: model.BusinessTypeGeneralAssign, BusinessID: 8721,
		CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: 8711,
		FormData: model.FormData{"target_user_id": int64(8712)},
	}
	got := filterPendingWorkflowsForUser(
		[]model.WorkflowInstance{workflow}, 8713, []string{model.RoleEmployee}, model.RoleEmployee, "",
	)
	if len(got) != 0 {
		t.Fatalf("pending workflows = %#v, want none for non-assignee name alias", got)
	}
}

func TestHandleStep_AdminCannotOverrideDelegatedStep(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const departmentID int64 = 8810
	if err := db.Create(&model.Department{ID: departmentID, Name: "转办管理员测试部", Code: "delegated-admin"}).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	if err := db.Create(&[]model.User{
		lifecycleUser(8811, "delegated_initiator", model.RoleEmployee, departmentID),
		lifecycleUser(8812, "delegated_original", model.RoleEmployee, departmentID),
		lifecycleUser(8813, "delegated_target", model.RoleEmployee, departmentID),
		lifecycleUser(8814, "delegated_admin", model.RoleAdmin, departmentID),
	}).Error; err != nil {
		t.Fatalf("create delegated workflow users: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID: "wf-policy-delegated-admin-override", AssetType: model.AssetTypeGeneral,
		BusinessType: model.BusinessTypeGeneralAssign, BusinessID: 8821,
		CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2,
		Status: model.WorkflowStatusPending, InitiatorID: 8811,
		FormData: model.FormData{"target_user_id": int64(8812)},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := db.Create(&model.WorkflowDelegation{
		ID: 8822, WorkflowID: workflow.ID, StepNo: workflow.CurrentStep,
		Role: model.RoleEmployee, FromUserID: 8812, ToUserID: 8813,
	}).Error; err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	recorder := handleMalformedWorkflowStepRequest(t, workflow.ID, 8814, []string{model.RoleAdmin})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d, body=%s", recorder.Code, http.StatusForbidden, recorder.Body.String())
	}
}

func handleMalformedWorkflowStepRequest(t *testing.T, workflowID string, userID int64, roles []string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/workflow/"+workflowID+"/handle", bytes.NewBufferString("{"))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = request
	context.Params = gin.Params{{Key: "id", Value: workflowID}}
	context.Set("user_id", userID)
	if len(roles) > 0 {
		context.Set("role", roles[0])
	}
	context.Set("roles", roles)
	NewWorkflowHandler().HandleStep(context)
	return recorder
}
