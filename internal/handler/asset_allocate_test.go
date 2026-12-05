package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// withAllocatePendingAcceptTestDB sets up a fresh file-backed SQLite database with the
// tables required by the Allocate / AllocateBatch paths. We mirror the
// existing pattern from workflow_test.go and migrate only the tables that
// Allocate actually touches.
func withAllocatePendingAcceptTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "allocate-pending-accept.db")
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
		&model.Department{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ITAsset{},
		&model.ITAssetFlow{},
		&model.InventoryPlan{},
		&model.InventoryTask{},
		&model.WorkflowTemplate{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowDelegation{},
		&model.OperationLog{},
		&model.AppSetting{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
	return db
}

// newAuthenticatedContext builds a gin.Context that has the same keys the
// production middleware sets so GetCurrentUserID / GetCurrentRoles work.
func newAuthenticatedContext(userID int64, role string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Set("user_id", userID)
	c.Set("role", role)
	c.Set("roles", []string{role})
	return c, rec
}

// TestAllocate_PendingAcceptRecordsCancelFlow verifies that when an asset
// whose Status is pending_accept is reallocated to a new receiver, the
// handler records a "取消领用" return-style flow pointing at the original
// PendingUserID before overwriting the pending assignment.
func TestAllocate_PendingAcceptRecordsCancelFlow(t *testing.T) {
	db := withAllocatePendingAcceptTestDB(t)

	dept := model.Department{Name: "研发部", Code: "RD"}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}

	originalUser := model.User{Username: "u-origin", RealName: "原领用人", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&originalUser).Error; err != nil {
		t.Fatalf("create original user: %v", err)
	}
	newUserDeptID := dept.ID
	newUser := model.User{Username: "u-new", RealName: "新领用人", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &newUserDeptID}
	if err := db.Create(&newUser).Error; err != nil {
		t.Fatalf("create new user: %v", err)
	}
	operator := model.User{Username: "u-op", RealName: "操作人", Role: model.RoleAssetAdmin, Status: model.UserStatusActive, DepartmentID: &newUserDeptID}
	if err := db.Create(&operator).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}
	if err := db.Create(&model.DepartmentRoleAssignment{
		DepartmentID: dept.ID,
		UserID:       operator.ID,
		Role:         model.RoleAssetAdmin,
	}).Error; err != nil {
		t.Fatalf("create operator department role: %v", err)
	}
	locations, err := json.Marshal([]model.PersonnelStorageLocation{{
		Name: "New Location", Source: "test",
		RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {operator.ID}},
	}})
	if err != nil {
		t.Fatalf("encode operator location scope: %v", err)
	}
	if err := db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(locations)}).Error; err != nil {
		t.Fatalf("create operator location scope: %v", err)
	}

	pendingDeptID := dept.ID
	asset := model.ITAsset{
		AssetNo:             "A-001",
		Category:            "laptop",
		Name:                "Test Laptop",
		Status:              model.ITAssetStatusPendingAccept,
		PendingUserID:       &originalUser.ID,
		PendingDepartmentID: &pendingDeptID,
		PendingLocation:     "Old Location",
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	c, rec := newAuthenticatedContext(operator.ID, model.RoleAssetAdmin)
	c.Params = gin.Params{{Key: "id", Value: itoa(asset.ID)}}
	body, _ := json.Marshal(AllocateRequest{
		UserID:    util.FlexInt64(newUser.ID),
		Location:  "New Location",
		Ownership: "public",
	})
	c.Request = httptest.NewRequest("POST", "/api/assets/"+itoa(asset.ID)+"/allocate", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h := &AssetHandler{}
	h.Allocate(c)

	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d, body=%s", rec.Code, rec.Body.String())
	}

	// 1. Asset final state: pending_accept, PendingUserID -> newUser
	var refreshed model.ITAsset
	if err := db.First(&refreshed, asset.ID).Error; err != nil {
		t.Fatalf("reload asset: %v", err)
	}
	if refreshed.Status != model.ITAssetStatusPendingAccept {
		t.Fatalf("expected status pending_accept, got %s", refreshed.Status)
	}
	if refreshed.PendingUserID == nil || *refreshed.PendingUserID != newUser.ID {
		t.Fatalf("expected pending_user_id=%d, got %v", newUser.ID, refreshed.PendingUserID)
	}

	// 2. A cancel/recall flow was recorded: FlowType=return, FromUserID=originalUser, Reason 含"取消领用"
	var flows []model.ITAssetFlow
	if err := db.Where("asset_id = ? AND flow_type = ?", asset.ID, model.ITFlowTypeReturn).Find(&flows).Error; err != nil {
		t.Fatalf("query flows: %v", err)
	}
	if len(flows) == 0 {
		t.Fatalf("expected at least one return flow for cancel, got none")
	}
	var cancel *model.ITAssetFlow
	for i := range flows {
		if strings.Contains(flows[i].Reason, "取消领用") {
			cancel = &flows[i]
			break
		}
	}
	if cancel == nil {
		t.Fatalf("expected a flow with reason containing '取消领用', got %+v", flows)
	}
	if cancel.FromUserID == nil || *cancel.FromUserID != originalUser.ID {
		t.Fatalf("expected cancel flow FromUserID=%d (originalUser), got %v", originalUser.ID, cancel.FromUserID)
	}
	if cancel.OperatorID != operator.ID {
		t.Fatalf("expected cancel flow OperatorID=%d, got %d", operator.ID, cancel.OperatorID)
	}
}

func TestCompleteTransferWorkflow_SyncsPendingInventoryTaskAssignee(t *testing.T) {
	db := withAllocatePendingAcceptTestDB(t)

	dept := model.Department{Name: "研发部", Code: "RD"}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}

	oldUser := model.User{Username: "u-old", RealName: "原责任人", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &dept.ID}
	newUser := model.User{Username: "u-new", RealName: "新责任人", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &dept.ID}
	operator := model.User{Username: "u-op", RealName: "操作人", Role: model.RoleAssetAdmin, Status: model.UserStatusActive, DepartmentID: &dept.ID}
	for _, user := range []*model.User{&oldUser, &newUser, &operator} {
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user %s: %v", user.Username, err)
		}
	}

	asset := model.ITAsset{
		AssetNo:                 "A-002",
		Category:                model.CategoryPC,
		Name:                    "Transfer Laptop",
		Status:                  model.ITAssetStatusPendingAccept,
		ResponsibleUserID:       &oldUser.ID,
		ResponsibleDepartmentID: &dept.ID,
		PendingUserID:           &newUser.ID,
		PendingDepartmentID:     &dept.ID,
		PendingLocation:         "New Location",
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	plan := model.InventoryPlan{
		Name:        "季度盘点",
		DueDate:     time.Now().Add(24 * time.Hour),
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: operator.ID,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create inventory plan: %v", err)
	}

	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: oldUser.ID,
		WorkflowID: "wf-inventory-transfer-1",
		Status:     model.InventoryTaskStatusPending,
		DueDate:    plan.DueDate,
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create inventory task: %v", err)
	}

	invWorkflow := model.WorkflowInstance{
		ID:           task.WorkflowID,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   task.ID,
		CurrentStep:  1,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   1,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  operator.ID,
		FormData: model.FormData{
			"asset_id": asset.ID,
			"task_id":  task.ID,
		},
	}
	if err := db.Create(&invWorkflow).Error; err != nil {
		t.Fatalf("create inventory workflow: %v", err)
	}

	transferWorkflow := &model.WorkflowInstance{
		ID:           "wf-transfer-1",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeTransfer,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		CurrentRole:  model.RoleEmployee,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  oldUser.ID,
		FormData: model.FormData{
			"asset_id":             asset.ID,
			"target_user_id":       newUser.ID,
			"target_department_id": dept.ID,
			"target_location":      "New Location",
		},
	}
	if err := db.Create(transferWorkflow).Error; err != nil {
		t.Fatalf("create transfer workflow: %v", err)
	}
	if err := executeWorkflowActionServiceForTest(t, db, transferWorkflow, newUser.ID, model.RoleEmployee, nil); err != nil {
		t.Fatalf("handle transfer workflow through shared service: %v", err)
	}

	var refreshedTask model.InventoryTask
	if err := db.First(&refreshedTask, task.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if refreshedTask.AssigneeID != newUser.ID {
		t.Fatalf("expected inventory task assignee %d, got %d", newUser.ID, refreshedTask.AssigneeID)
	}
}

func TestLoadPersonnelRegions_PreservesDepartmentIDAndSupportsLegacyEntries(t *testing.T) {
	db := withAllocatePendingAcceptTestDB(t)

	if err := model.SetJSONSetting(model.PersonnelRegionSettingKey, []map[string]interface{}{
		{"name": "武汉", "code_prefix": "0027", "department_id": 88},
		{"name": "北京", "code_prefix": "0010"},
	}); err != nil {
		t.Fatalf("seed regions: %v", err)
	}

	var raw model.AppSetting
	if err := db.First(&raw, "key = ?", model.PersonnelRegionSettingKey).Error; err != nil {
		t.Fatalf("load raw app setting: %v", err)
	}
	if !strings.Contains(raw.Value, "\"department_id\":88") {
		t.Fatalf("expected seeded JSON to contain department_id, got %s", raw.Value)
	}

	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		t.Fatalf("load regions: %v", err)
	}

	var wuhan *model.PersonnelRegion
	var beijing *model.PersonnelRegion
	for i := range regions {
		switch regions[i].Name {
		case "武汉":
			wuhan = &regions[i]
		case "北京":
			beijing = &regions[i]
		}
	}

	if wuhan == nil || wuhan.DepartmentID != 88 {
		t.Fatalf("expected 武汉 department_id=88, got %#v", wuhan)
	}
	if beijing == nil || beijing.DepartmentID != 0 {
		t.Fatalf("expected legacy 北京 entry to keep department_id=0, got %#v", beijing)
	}
}

func TestCreateRegion_RequiresDepartmentIDAndPersistsIt(t *testing.T) {
	db := withAllocatePendingAcceptTestDB(t)
	h := &UserHandler{}

	t.Run("rejects missing department id", func(t *testing.T) {
		body, _ := json.Marshal(map[string]interface{}{
			"name":        "杭州",
			"code_prefix": "0571",
		})
		c, rec := newAuthenticatedContext(1, model.RoleAdmin)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/regions", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")

		h.CreateRegion(c)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "对应部门不能为空") {
			t.Fatalf("expected department validation message, got %s", rec.Body.String())
		}
	})

	t.Run("persists department id", func(t *testing.T) {
		body, _ := json.Marshal(map[string]interface{}{
			"name":          "杭州",
			"code_prefix":   "0571",
			"department_id": 321,
		})
		c, rec := newAuthenticatedContext(1, model.RoleAdmin)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/regions", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")

		h.CreateRegion(c)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}

		regions, err := model.LoadPersonnelRegions()
		if err != nil {
			t.Fatalf("load regions: %v", err)
		}

		var hangzhou *model.PersonnelRegion
		for i := range regions {
			if regions[i].Name == "杭州" {
				hangzhou = &regions[i]
				break
			}
		}
		if hangzhou == nil {
			t.Fatalf("expected 杭州 region to be saved, got %#v", regions)
		}
		if hangzhou.DepartmentID != 321 {
			t.Fatalf("expected 杭州 department_id=321, got %#v", hangzhou)
		}
	})

	var raw model.AppSetting
	if err := db.First(&raw, "key = ?", model.PersonnelRegionSettingKey).Error; err != nil {
		t.Fatalf("load persisted app setting: %v", err)
	}
	if !strings.Contains(raw.Value, "\"department_id\":321") {
		t.Fatalf("expected saved JSON to include department_id=321, got %s", raw.Value)
	}
}

func TestCreateRegion_UpdatesExistingBuiltinRegionMapping(t *testing.T) {
	withAllocatePendingAcceptTestDB(t)
	h := &UserHandler{}

	body, _ := json.Marshal(map[string]interface{}{
		"name":          "武汉",
		"code_prefix":   "0027",
		"department_id": 88,
	})
	c, rec := newAuthenticatedContext(1, model.RoleAdmin)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/regions", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h.CreateRegion(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		t.Fatalf("load regions: %v", err)
	}
	var wuhan *model.PersonnelRegion
	for i := range regions {
		if regions[i].Name == "武汉" {
			wuhan = &regions[i]
			break
		}
	}
	if wuhan == nil || wuhan.DepartmentID != 88 {
		t.Fatalf("expected 武汉 department_id=88 after update, got %#v", wuhan)
	}
}

func itoa(n int64) string {
	// avoid pulling strconv into the test header; tiny helper
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
