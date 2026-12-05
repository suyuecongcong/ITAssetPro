package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestPurchaseReimbursementInitiatorBypassesLocationScope(t *testing.T) {
	testCases := []struct {
		name               string
		action             string
		location           string
		useAssetLocation   bool
		actorIsInitiator   bool
		delegateToOther    bool
		requestFormData    map[string]interface{}
		wantHTTPStatus     int
		wantResponseText   string
		wantWorkflowStep   int
		wantWorkflowStatus string
	}{
		{
			name:               "normal/initiator_approves_outside_assigned_location",
			action:             model.StepActionApprove,
			location:           "总部",
			actorIsInitiator:   true,
			requestFormData:    validReimbursementFormDataForPermissionTest(),
			wantHTTPStatus:     http.StatusOK,
			wantWorkflowStep:   5,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
		{
			name:               "normal/initiator_rejects_outside_assigned_location",
			action:             model.StepActionReject,
			location:           "总部",
			actorIsInitiator:   true,
			wantHTTPStatus:     http.StatusOK,
			wantWorkflowStep:   4,
			wantWorkflowStatus: model.WorkflowStatusRejected,
		},
		{
			name:               "boundary/legacy_location_no_longer_configured",
			action:             model.StepActionApprove,
			location:           "已撤销总部",
			actorIsInitiator:   true,
			requestFormData:    validReimbursementFormDataForPermissionTest(),
			wantHTTPStatus:     http.StatusOK,
			wantWorkflowStep:   5,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
		{
			name:               "boundary/location_resolved_from_linked_asset",
			action:             model.StepActionApprove,
			location:           "总部-机房",
			useAssetLocation:   true,
			actorIsInitiator:   true,
			requestFormData:    validReimbursementFormDataForPermissionTest(),
			wantHTTPStatus:     http.StatusOK,
			wantWorkflowStep:   5,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
		{
			name:               "boundary/workflow_without_location",
			action:             model.StepActionApprove,
			actorIsInitiator:   true,
			requestFormData:    validReimbursementFormDataForPermissionTest(),
			wantHTTPStatus:     http.StatusOK,
			wantWorkflowStep:   5,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
		{
			name:               "error/non_initiator_remains_forbidden",
			action:             model.StepActionApprove,
			location:           "苏州",
			actorIsInitiator:   false,
			requestFormData:    validReimbursementFormDataForPermissionTest(),
			wantHTTPStatus:     http.StatusForbidden,
			wantResponseText:   "无权限处理此步骤",
			wantWorkflowStep:   4,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
		{
			name:               "error/delegated_step_remains_forbidden_to_initiator",
			action:             model.StepActionApprove,
			location:           "总部",
			actorIsInitiator:   true,
			delegateToOther:    true,
			requestFormData:    validReimbursementFormDataForPermissionTest(),
			wantHTTPStatus:     http.StatusForbidden,
			wantResponseText:   "该步骤已转办，仅转办目标人可处理",
			wantWorkflowStep:   4,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
		{
			name:             "error/invalid_reimbursement_data_is_still_rejected",
			action:           model.StepActionApprove,
			location:         "总部",
			actorIsInitiator: true,
			requestFormData: map[string]interface{}{
				"reimbursement_amount": 97500,
				"reimbursement_date":   "2026-08-12",
				"contract_no":          "HT-2026-001",
			},
			wantHTTPStatus:     http.StatusBadRequest,
			wantResponseText:   "请填写报销单号",
			wantWorkflowStep:   4,
			wantWorkflowStatus: model.WorkflowStatusPending,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			db := withAssetLifecycleTestDB(t)
			const (
				departmentID = int64(9100)
				initiatorID  = int64(9101)
				otherUserID  = int64(9102)
				assetID      = int64(9103)
			)

			createLifecycleDeptAndUsers(t, db, departmentID, "采购报销权限测试部",
				lifecycleUser(initiatorID, "purchase_initiator", model.RoleEmployee, departmentID),
				lifecycleUser(otherUserID, "other_purchase", model.RoleEmployee, departmentID),
			)
			if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
				{
					Name:   "苏州",
					Source: model.StorageLocationSourceManual,
					RoleAssignments: map[string][]int64{
						model.RolePurchase: {initiatorID, otherUserID},
					},
				},
			}); err != nil {
				t.Fatalf("save storage location scope: %v", err)
			}

			workflowID := "wf-purchase-reimbursement-location-scope"
			workflow := model.WorkflowInstance{
				ID:           workflowID,
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypePurchaseEntry,
				CurrentStep:  4,
				CurrentRole:  model.RolePurchase,
				TotalSteps:   5,
				Status:       model.WorkflowStatusPending,
				InitiatorID:  initiatorID,
				FormData:     model.FormData{},
			}
			if tc.useAssetLocation {
				asset := model.ITAsset{
					ID:              assetID,
					AssetNo:         "TY-SVR-PERMISSION-001",
					Category:        model.CategoryServer,
					Name:            "采购报销权限测试资产",
					SN:              "SN-PERMISSION-001",
					Status:          model.ITAssetStatusIdle,
					PendingLocation: tc.location,
				}
				if err := db.Create(&asset).Error; err != nil {
					t.Fatalf("create linked asset: %v", err)
				}
				workflow.BusinessID = assetID
			} else if tc.location != "" {
				workflow.FormData["pending_location"] = tc.location
			}
			if err := db.Create(&workflow).Error; err != nil {
				t.Fatalf("create workflow: %v", err)
			}
			if tc.delegateToOther {
				delegation := model.WorkflowDelegation{
					WorkflowID: workflowID,
					StepNo:     4,
					Role:       model.RolePurchase,
					FromUserID: initiatorID,
					ToUserID:   otherUserID,
					Comment:    "权限测试转办",
				}
				if err := db.Create(&delegation).Error; err != nil {
					t.Fatalf("create workflow delegation: %v", err)
				}
			}

			actorID := otherUserID
			if tc.actorIsInitiator {
				actorID = initiatorID
			}
			rec := callPurchaseReimbursementHandleForPermissionTest(
				workflowID,
				actorID,
				[]string{model.RolePurchase, model.RoleEmployee},
				tc.action,
				tc.requestFormData,
			)
			if rec.Code != tc.wantHTTPStatus {
				t.Fatalf("status=%d, want %d, body=%s", rec.Code, tc.wantHTTPStatus, rec.Body.String())
			}
			if tc.wantResponseText != "" && !strings.Contains(rec.Body.String(), tc.wantResponseText) {
				t.Fatalf("response body=%s, want text %q", rec.Body.String(), tc.wantResponseText)
			}

			var persisted model.WorkflowInstance
			if err := db.Where("id = ?", workflowID).First(&persisted).Error; err != nil {
				t.Fatalf("reload workflow: %v", err)
			}
			if persisted.CurrentStep != tc.wantWorkflowStep {
				t.Fatalf("current step=%d, want %d", persisted.CurrentStep, tc.wantWorkflowStep)
			}
			if persisted.Status != tc.wantWorkflowStatus {
				t.Fatalf("workflow status=%q, want %q", persisted.Status, tc.wantWorkflowStatus)
			}
		})
	}
}

func validReimbursementFormDataForPermissionTest() map[string]interface{} {
	return map[string]interface{}{
		"reimbursement_no":     "BX-2026-001",
		"reimbursement_amount": 97500,
		"reimbursement_date":   "2026-08-12",
		"contract_no":          "HT-2026-001",
	}
}

func callPurchaseReimbursementHandleForPermissionTest(
	workflowID string,
	userID int64,
	roles []string,
	action string,
	formData map[string]interface{},
) *httptest.ResponseRecorder {
	payload := map[string]interface{}{
		"action":    action,
		"comment":   "采购报销权限测试",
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
	c.Set("role", roles[0])
	c.Set("roles", roles)
	NewWorkflowHandler().HandleStep(c)
	return rec
}
