package handler

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestHandleStep_LocationAssigneeOverridesDepartmentScope(t *testing.T) {
	testCases := []struct {
		name                 string
		actorRoles           []string
		assetLocation        string
		formLocation         string
		locationRole         string
		locationAssignee     string
		inheritLocationRole  bool
		actorInWorkflowDept  bool
		malformedLocationSet bool
		delegateToOther      bool
		checkPendingAccess   bool
		wantPendingAccess    bool
		wantStatus           int
		wantResponseText     string
	}{
		{
			name:             "normal/it_engineer_handles_assigned_location_outside_department",
			actorRoles:       []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:    "北京",
			locationRole:     model.RoleITEngineer,
			locationAssignee: "actor",
			wantStatus:       http.StatusOK,
		},
		{
			name:             "normal/asset_admin_handles_assigned_return_location_outside_department",
			actorRoles:       []string{model.RoleAssetAdmin, model.RoleEmployee},
			assetLocation:    "北京",
			locationRole:     model.RoleAssetAdmin,
			locationAssignee: "actor",
			wantStatus:       http.StatusOK,
		},
		{
			name:             "boundary/form_location_takes_priority_over_linked_asset_location",
			actorRoles:       []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:    "苏州",
			formLocation:     "北京",
			locationRole:     model.RoleITEngineer,
			locationAssignee: "actor",
			wantStatus:       http.StatusOK,
		},
		{
			name:                "boundary/child_location_inherits_parent_assignee",
			actorRoles:          []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:       "北京库房",
			locationRole:        model.RoleITEngineer,
			locationAssignee:    "actor",
			inheritLocationRole: true,
			wantStatus:          http.StatusOK,
		},
		{
			name:                "boundary/department_match_still_allows_without_location_assignment",
			actorRoles:          []string{model.RoleITEngineer, model.RoleEmployee},
			actorInWorkflowDept: true,
			wantStatus:          http.StatusOK,
		},
		{
			name:                "error/same_department_user_not_assigned_to_configured_location",
			actorRoles:          []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:       "北京",
			locationRole:        model.RoleITEngineer,
			locationAssignee:    "other",
			actorInWorkflowDept: true,
			wantStatus:          http.StatusForbidden,
			wantResponseText:    "无权限处理此存放位置的流程",
		},
		{
			name:                "boundary/database_location_assignment_grants_current_role",
			actorRoles:          []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:       "北京",
			locationRole:        model.RoleAssetAdmin,
			locationAssignee:    "actor",
			actorInWorkflowDept: true,
			wantStatus:          http.StatusOK,
		},
		{
			name:             "error/different_location_assignee_remains_forbidden",
			actorRoles:       []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:    "北京",
			locationRole:     model.RoleITEngineer,
			locationAssignee: "other",
			wantStatus:       http.StatusForbidden,
			wantResponseText: "无权限处理此步骤",
		},
		{
			name:             "error/empty_location_falls_back_to_department_scope",
			actorRoles:       []string{model.RoleITEngineer, model.RoleEmployee},
			wantStatus:       http.StatusForbidden,
			wantResponseText: "无权限处理此步骤",
		},
		{
			name:             "error/unknown_location_falls_back_to_department_scope",
			actorRoles:       []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:    "未知地点",
			locationRole:     model.RoleITEngineer,
			locationAssignee: "actor",
			wantStatus:       http.StatusForbidden,
			wantResponseText: "无权限处理此步骤",
		},
		{
			name:                 "error/malformed_location_setting_fails_closed",
			actorRoles:           []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:        "北京",
			malformedLocationSet: true,
			wantStatus:           http.StatusInternalServerError,
			wantResponseText:     "加载流程处理人信息失败",
		},
		{
			name:             "error/delegation_to_other_user_still_takes_precedence",
			actorRoles:       []string{model.RoleITEngineer, model.RoleEmployee},
			assetLocation:    "北京",
			locationRole:     model.RoleITEngineer,
			locationAssignee: "actor",
			delegateToOther:  true,
			wantStatus:       http.StatusForbidden,
			wantResponseText: "该步骤已转办，仅转办目标人可处理",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			db := withAssetLifecycleTestDB(t)
			const (
				workflowDeptID int64 = 7301
				actorDeptID    int64 = 7302
				requesterID    int64 = 7303
				actorID        int64 = 7304
				otherUserID    int64 = 7305
				assetID        int64 = 7306
			)

			departments := []model.Department{
				{ID: workflowDeptID, Name: "流程归属部门", Code: "D7301"},
			}
			actualActorDeptID := actorDeptID
			if testCase.actorInWorkflowDept {
				actualActorDeptID = workflowDeptID
			} else {
				departments = append(departments, model.Department{ID: actorDeptID, Name: "处理人部门", Code: "D7302"})
			}
			if err := db.Create(&departments).Error; err != nil {
				t.Fatalf("create departments: %v", err)
			}

			users := []model.User{
				lifecycleUser(requesterID, "return_requester", model.RoleEmployee, workflowDeptID),
				lifecycleUser(actorID, "location_actor", model.RoleEmployee, actualActorDeptID),
				lifecycleUser(otherUserID, "other_location_actor", model.RoleEmployee, actorDeptID),
			}
			if testCase.actorInWorkflowDept {
				users[2] = lifecycleUser(otherUserID, "other_location_actor", model.RoleEmployee, workflowDeptID)
			}
			if err := db.Create(&users).Error; err != nil {
				t.Fatalf("create users: %v", err)
			}

			for index, role := range testCase.actorRoles {
				if !model.IsLocationScopedRole(role) {
					continue
				}
				assignment := model.DepartmentRoleAssignment{
					ID:           int64(7310 + index),
					DepartmentID: actualActorDeptID,
					UserID:       actorID,
					Role:         role,
				}
				if err := db.Create(&assignment).Error; err != nil {
					t.Fatalf("create actor department role %s: %v", role, err)
				}
			}

			if testCase.malformedLocationSet {
				if err := model.SetSettingValue(model.PersonnelStorageLocationSettingKey, "{not-json"); err != nil {
					t.Fatalf("save malformed location setting: %v", err)
				}
			} else if testCase.locationRole != "" {
				assigneeID := actorID
				if testCase.locationAssignee == "other" {
					assigneeID = otherUserID
				}
				locations := []model.PersonnelStorageLocation{
					{
						Name:   "北京",
						Source: model.StorageLocationSourceManual,
						RoleAssignments: map[string][]int64{
							testCase.locationRole: {assigneeID},
						},
					},
				}
				if testCase.inheritLocationRole {
					locations = append(locations, model.PersonnelStorageLocation{
						Name:       "北京库房",
						ParentName: "北京",
						Source:     model.StorageLocationSourceManual,
					})
				}
				if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, locations); err != nil {
					t.Fatalf("save storage locations: %v", err)
				}
			}

			asset := model.ITAsset{
				ID:                      assetID,
				AssetNo:                 "TY-DZ-LOCATION-PERMISSION",
				Category:                model.CategoryPC,
				Name:                    "库位权限回归测试资产",
				SN:                      "SN-LOCATION-PERMISSION",
				Status:                  model.ITAssetStatusPendingReturn,
				Location:                testCase.assetLocation,
				ResponsibleUserID:       int64Pointer(requesterID),
				ResponsibleDepartmentID: int64Pointer(workflowDeptID),
				ReturnRequestedByID:     int64Pointer(requesterID),
			}
			if err := db.Create(&asset).Error; err != nil {
				t.Fatalf("create return asset: %v", err)
			}

			workflowID := "wf-return-location-permission"
			formData := model.FormData{
				"asset_id":      assetID,
				"department_id": strconv.FormatInt(workflowDeptID, 10),
				"remark":        "库位权限回归测试",
			}
			if testCase.formLocation != "" {
				formData["pending_location"] = testCase.formLocation
			}
			workflow := model.WorkflowInstance{
				ID:           workflowID,
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeReturn,
				BusinessID:   assetID,
				CurrentStep:  2,
				CurrentRole:  model.RoleITEngineer,
				TotalSteps:   2,
				Status:       model.WorkflowStatusPending,
				InitiatorID:  requesterID,
				FormData:     formData,
			}
			if err := db.Create(&workflow).Error; err != nil {
				t.Fatalf("create return workflow: %v", err)
			}
			if testCase.delegateToOther {
				delegation := model.WorkflowDelegation{
					ID:         7320,
					WorkflowID: workflowID,
					StepNo:     2,
					Role:       model.RoleITEngineer,
					FromUserID: actorID,
					ToUserID:   otherUserID,
					Comment:    "转办给其他处理人",
				}
				if err := db.Create(&delegation).Error; err != nil {
					t.Fatalf("create delegation: %v", err)
				}
			}
			if testCase.checkPendingAccess {
				pending := filterPendingWorkflowsForUser(
					[]model.WorkflowInstance{workflow}, actorID, testCase.actorRoles, "location_actor", "",
				)
				if (len(pending) == 1) != testCase.wantPendingAccess {
					t.Fatalf("pending access=%t, want %t", len(pending) == 1, testCase.wantPendingAccess)
				}
			}

			recorder := callReturnLinkageHandler(t, http.MethodPost, "/api/workflow/"+workflowID+"/handle", map[string]interface{}{
				"action":  model.StepActionApprove,
				"comment": "确认归还",
				"form_data": map[string]interface{}{
					"return_location": "北京库房",
				},
			}, func(c *gin.Context) {
				c.Set("user_id", actorID)
				c.Set("role", testCase.actorRoles[0])
				c.Set("roles", testCase.actorRoles)
				c.Params = gin.Params{{Key: "id", Value: workflowID}}
			}, NewWorkflowHandler().HandleStep)

			if recorder.Code != testCase.wantStatus {
				t.Fatalf("status=%d, want %d, body=%s", recorder.Code, testCase.wantStatus, recorder.Body.String())
			}
			if testCase.wantResponseText != "" && !strings.Contains(recorder.Body.String(), testCase.wantResponseText) {
				t.Fatalf("response body=%s, want text %q", recorder.Body.String(), testCase.wantResponseText)
			}

			var persisted model.WorkflowInstance
			if err := db.First(&persisted, "id = ?", workflowID).Error; err != nil {
				t.Fatalf("reload workflow: %v", err)
			}
			wantWorkflowStatus := model.WorkflowStatusPending
			if testCase.wantStatus == http.StatusOK {
				wantWorkflowStatus = model.WorkflowStatusCompleted
			}
			if persisted.Status != wantWorkflowStatus {
				t.Fatalf("workflow status=%q, want %q", persisted.Status, wantWorkflowStatus)
			}
		})
	}
}

func int64Pointer(value int64) *int64 {
	return &value
}
