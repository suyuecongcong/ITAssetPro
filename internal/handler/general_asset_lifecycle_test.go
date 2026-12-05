package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type generalLifecycleFixture struct {
	db           *gorm.DB
	item         model.GeneralItem
	batch        model.GeneralStockBatch
	managerID    int64
	employeeID   int64
	departmentID int64
	itAssetID    int64
}

func setupGeneralLifecycleFixture(t *testing.T) generalLifecycleFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	if err := db.AutoMigrate(
		&model.AssetCategory{}, &model.GeneralInboundOrder{}, &model.GeneralInboundOrderItem{},
		&model.GeneralOutboundOrder{}, &model.GeneralOutboundOrderItem{},
		&model.GeneralReturnOrder{}, &model.GeneralReturnOrderItem{},
		&model.GeneralStockBatch{}, &model.GeneralAssetUnit{}, &model.GeneralAssetAllocation{}, &model.GeneralFlow{}, &model.GeneralRepairOrder{},
	); err != nil {
		t.Fatal(err)
	}
	departmentID := int64(3201)
	managerID := int64(3202)
	employeeID := int64(3203)
	createLifecycleDeptAndUsers(t, db, departmentID, "通用资产测试部",
		lifecycleUser(managerID, "general_manager", model.RoleITEngineer, departmentID),
		lifecycleUser(employeeID, "general_employee", model.RoleEmployee, departmentID),
	)
	if err := model.SavePersonnelStorageLocations([]model.PersonnelStorageLocation{{Name: "上海仓库", Source: model.StorageLocationSourceManual}}); err != nil {
		t.Fatal(err)
	}
	itAsset := model.ITAsset{ID: 3204, AssetNo: "IT-GENERAL-001", Category: model.CategoryPC, Name: "绑定测试主机", Status: model.ITAssetStatusIdle}
	if err := db.Create(&itAsset).Error; err != nil {
		t.Fatal(err)
	}
	var category model.AssetCategory
	for _, candidate := range model.DefaultGeneralAssetCategories() {
		if candidate.Value == "general_mouse" {
			category = candidate
			break
		}
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	item := model.GeneralItem{DepartmentID: &departmentID, Category: category.Value, Name: "测试鼠标", Unit: "个", Enabled: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	attributes := model.JSONAttributes{"connection": "有线", "interface": "USB", "dpi": 1600.0}
	if err := service.NewGeneralInventoryService(db).PostInbound(service.GeneralInboundPosting{
		PostingKey: "fixture-inbound", ItemID: item.ID, Quantity: 8, BatchNo: "MOUSE-BATCH", StorageLocation: "上海仓库", OperatorID: managerID, Attributes: attributes,
	}); err != nil {
		t.Fatal(err)
	}
	var batch model.GeneralStockBatch
	if err := db.Where("item_id = ?", item.ID).First(&batch).Error; err != nil {
		t.Fatal(err)
	}
	return generalLifecycleFixture{db: db, item: item, batch: batch, managerID: managerID, employeeID: employeeID, departmentID: departmentID, itAssetID: itAsset.ID}
}

func TestCreateGeneralOutboundWorkflowSupportsThreeTargetFamilies(t *testing.T) {
	tests := []struct {
		name       string
		targetBody map[string]interface{}
		wantType   string
	}{
		{name: "user", targetBody: map[string]interface{}{"target_type": model.GeneralTargetUser, "target_user_id": "3203"}, wantType: model.GeneralTargetUser},
		{name: "department", targetBody: map[string]interface{}{"target_type": model.GeneralTargetDepartment, "target_department_id": "3201"}, wantType: model.GeneralTargetDepartment},
		{name: "storage location", targetBody: map[string]interface{}{"target_type": model.GeneralTargetStorageLocation, "target_storage_location": "上海仓库"}, wantType: model.GeneralTargetStorageLocation},
		{name: "IT asset", targetBody: map[string]interface{}{"target_type": model.GeneralTargetITAsset, "target_it_asset_id": "3204"}, wantType: model.GeneralTargetITAsset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := setupGeneralLifecycleFixture(t)
			body := map[string]interface{}{
				"remark": "测试出库",
				"items":  []map[string]interface{}{{"item_id": fmt.Sprint(fixture.item.ID), "quantity": 1, "batch_ids": []string{fmt.Sprint(fixture.batch.ID)}}},
			}
			for key, value := range tt.targetBody {
				body[key] = value
			}
			callJSONHandler(t, http.MethodPost, "/api/general-assets/outbound-workflows", body,
				setLifecycleUserContext(fixture.managerID, model.RoleITEngineer), NewGeneralAssetHandler().CreateOutboundWorkflow)

			var order model.GeneralOutboundOrder
			if err := fixture.db.Preload("Items").Order("created_at DESC").First(&order).Error; err != nil {
				t.Fatal(err)
			}
			if order.TargetType != tt.wantType || len(order.Items) != 1 {
				t.Fatalf("stored order = %#v", order)
			}
			if len(order.Items[0].BatchIDs) != 1 || order.Items[0].BatchIDs[0] != fixture.batch.ID {
				t.Fatalf("stored batch IDs = %#v", order.Items[0].BatchIDs)
			}
			var workflow model.WorkflowInstance
			if err := fixture.db.Where("id = ?", order.WorkflowID).First(&workflow).Error; err != nil {
				t.Fatal(err)
			}
			if workflow.FormData["order_model"] != "general_outbound" {
				t.Fatalf("workflow form data = %#v", workflow.FormData)
			}
			wantSteps := 1
			if tt.wantType == model.GeneralTargetUser {
				wantSteps = 2
			}
			if workflow.TotalSteps != wantSteps {
				t.Fatalf("workflow total steps = %d, want %d", workflow.TotalSteps, wantSteps)
			}
		})
	}
}

func TestCreateGeneralOutboundWorkflowRejectsMultipleTargets(t *testing.T) {
	fixture := setupGeneralLifecycleFixture(t)
	body := map[string]interface{}{
		"target_type": "user", "target_user_id": "3203", "target_it_asset_id": "3204",
		"items": []map[string]interface{}{{"item_id": fmt.Sprint(fixture.item.ID), "quantity": 1}},
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/general-assets/outbound-workflows", body,
		setLifecycleUserContext(fixture.managerID, model.RoleITEngineer), NewGeneralAssetHandler().CreateOutboundWorkflow)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var count int64
	if err := fixture.db.Model(&model.GeneralOutboundOrder{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("outbound order count = %d, want 0", count)
	}
}

func TestCreateGeneralOutboundWorkflowAllowsEmployeeSelfService(t *testing.T) {
	fixture := setupGeneralLifecycleFixture(t)
	body := map[string]interface{}{
		"target_type": model.GeneralTargetUser, "target_user_id": fmt.Sprint(fixture.employeeID),
		"items": []map[string]interface{}{{"item_id": fmt.Sprint(fixture.item.ID), "quantity": 1}},
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/general-assets/outbound-workflows", body,
		setLifecycleUserContext(fixture.employeeID, model.RoleEmployee), NewGeneralAssetHandler().CreateOutboundWorkflow)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var order model.GeneralOutboundOrder
	if err := fixture.db.Order("created_at DESC").First(&order).Error; err != nil {
		t.Fatal(err)
	}
	if order.TargetUserID == nil || *order.TargetUserID != fixture.employeeID {
		t.Fatalf("self-service target = %#v", order.TargetUserID)
	}
}

func TestCreateGeneralOutboundWorkflowRejectsOutOfScopeTarget(t *testing.T) {
	fixture := setupGeneralLifecycleFixture(t)
	otherDept := model.Department{ID: 3291, Name: "范围外部门", Code: "D3291"}
	otherUser := lifecycleUser(3292, "out_of_scope", model.RoleEmployee, otherDept.ID)
	if err := fixture.db.Create(&otherDept).Error; err != nil {
		t.Fatal(err)
	}
	if err := fixture.db.Create(&otherUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := fixture.db.Create(&model.DepartmentRoleAssignment{DepartmentID: fixture.departmentID, UserID: fixture.managerID, Role: model.RoleITEngineer}).Error; err != nil {
		t.Fatal(err)
	}
	body := map[string]interface{}{
		"target_type": model.GeneralTargetUser, "target_user_id": fmt.Sprint(otherUser.ID),
		"items": []map[string]interface{}{{"item_id": fmt.Sprint(fixture.item.ID), "quantity": 1}},
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/general-assets/outbound-workflows", body,
		setLifecycleUserContext(fixture.managerID, model.RoleITEngineer), NewGeneralAssetHandler().CreateOutboundWorkflow)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestGeneralAssetAdminWithoutDepartmentCanViewAllItems(t *testing.T) {
	fixture := setupGeneralLifecycleFixture(t)
	admin := model.User{ID: 3293, Username: "general_admin", RealName: "通用资产管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	if err := fixture.db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodGet, "/api/general-items?page=1&page_size=50", nil,
		setLifecycleUserContext(admin.ID, model.RoleAdmin), NewGeneralAssetHandler().ListItems)
	if recorder.Code != http.StatusOK || !bytes.Contains(recorder.Body.Bytes(), []byte(fixture.item.Name)) {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestGeneralOutboundWorkflowCompletionPostsInventoryAndBinding(t *testing.T) {
	tests := []struct {
		name       string
		targetBody map[string]interface{}
		approvals  []struct {
			userID int64
			role   string
		}
		wantType string
	}{
		{
			name: "user confirmation", targetBody: map[string]interface{}{"target_type": model.GeneralTargetUser, "target_user_id": "3203"}, wantType: model.GeneralTargetUser,
			approvals: []struct {
				userID int64
				role   string
			}{{3202, model.RoleITEngineer}, {3203, model.RoleEmployee}},
		},
		{
			name: "IT binding", targetBody: map[string]interface{}{"target_type": model.GeneralTargetITAsset, "target_it_asset_id": "3204"}, wantType: model.GeneralTargetITAsset,
			approvals: []struct {
				userID int64
				role   string
			}{{3202, model.RoleITEngineer}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := setupGeneralLifecycleFixture(t)
			body := map[string]interface{}{
				"items": []map[string]interface{}{{"item_id": fmt.Sprint(fixture.item.ID), "quantity": 2, "batch_ids": []string{fmt.Sprint(fixture.batch.ID)}}},
			}
			for key, value := range tt.targetBody {
				body[key] = value
			}
			callJSONHandler(t, http.MethodPost, "/api/general-assets/outbound-workflows", body,
				setLifecycleUserContext(fixture.managerID, model.RoleITEngineer), NewGeneralAssetHandler().CreateOutboundWorkflow)
			var workflow model.WorkflowInstance
			if err := fixture.db.Where("business_type = ?", model.BusinessTypeGeneralAssign).Order("created_at DESC").First(&workflow).Error; err != nil {
				t.Fatal(err)
			}
			for _, approval := range tt.approvals {
				approveWorkflowStep(t, workflow.ID, approval.userID, approval.role, map[string]interface{}{})
			}

			var order model.GeneralOutboundOrder
			if err := fixture.db.Preload("Items").Where("workflow_id = ?", workflow.ID).First(&order).Error; err != nil {
				t.Fatal(err)
			}
			if order.Status != model.GeneralOrderStatusCompleted {
				t.Fatalf("order status = %s", order.Status)
			}
			var allocations []model.GeneralAssetAllocation
			if err := fixture.db.Where("outbound_order_id = ?", order.ID).Find(&allocations).Error; err != nil {
				t.Fatal(err)
			}
			if len(allocations) != 1 || allocations[0].TargetType != tt.wantType || allocations[0].Quantity != 2 {
				t.Fatalf("allocations = %#v", allocations)
			}
			var stock model.GeneralStock
			if err := fixture.db.Where("item_id = ?", fixture.item.ID).First(&stock).Error; err != nil {
				t.Fatal(err)
			}
			if stock.StockQuantity != 6 {
				t.Fatalf("stock = %d, want 6", stock.StockQuantity)
			}
		})
	}
}

func TestGeneralReturnWorkflowRequiresInspectionAndSplitsDisposition(t *testing.T) {
	fixture := setupGeneralLifecycleFixture(t)
	allocations, err := service.NewGeneralInventoryService(fixture.db).PostOutbound(service.GeneralOutboundPosting{
		PostingKey: "return-fixture-out", ItemID: fixture.item.ID, Quantity: 3, BatchIDs: []int64{fixture.batch.ID}, OperatorID: fixture.managerID,
		Target: service.GeneralTarget{Type: model.GeneralTargetUser, UserID: fixture.employeeID},
	})
	if err != nil || len(allocations) != 1 {
		t.Fatalf("create allocation = %#v err=%v", allocations, err)
	}
	callJSONHandler(t, http.MethodPost, "/api/general-assets/return-workflows", map[string]interface{}{
		"remark": "员工退回验收", "items": []map[string]interface{}{{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 3}},
	}, setLifecycleUserContext(fixture.employeeID, model.RoleEmployee), NewGeneralAssetHandler().CreateReturnWorkflow)

	var order model.GeneralReturnOrder
	if err := fixture.db.Preload("Items").Order("created_at DESC").First(&order).Error; err != nil {
		t.Fatal(err)
	}
	if order.Status != model.GeneralOrderStatusPending || len(order.Items) != 1 || order.Items[0].AllocationID == nil {
		t.Fatalf("return order = %#v", order)
	}
	var workflow model.WorkflowInstance
	if err := fixture.db.Where("id = ?", order.WorkflowID).First(&workflow).Error; err != nil {
		t.Fatal(err)
	}
	if workflow.CurrentStep != 2 || workflow.FormData["order_model"] != "general_return_inspection" {
		t.Fatalf("return workflow = %#v", workflow)
	}
	if err := NewWorkflowHandler().completeGeneralInspectionReturnWorkflow(&workflow, fixture.managerID, map[string]interface{}{
		"inspection_items": []interface{}{
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 2, "disposition": model.GeneralDispositionRestock, "target_storage_location": "上海仓库"},
		},
	}); err == nil {
		t.Fatal("incomplete inspection was accepted")
	}
	var pendingOrder model.GeneralReturnOrder
	if err := fixture.db.First(&pendingOrder, order.ID).Error; err != nil || pendingOrder.Status != model.GeneralOrderStatusPending {
		t.Fatalf("order changed after rejected inspection = %#v err=%v", pendingOrder, err)
	}

	approveWorkflowStep(t, workflow.ID, fixture.managerID, model.RoleITEngineer, map[string]interface{}{
		"inspection_items": []interface{}{
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 1, "disposition": model.GeneralDispositionRestock, "target_storage_location": "上海仓库"},
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 1, "disposition": model.GeneralDispositionRepair, "condition_report": "按键异常"},
			map[string]interface{}{"allocation_id": fmt.Sprint(allocations[0].ID), "quantity": 1, "disposition": model.GeneralDispositionScrap, "condition_report": "无法修复"},
		},
	})
	if err := fixture.db.Preload("Items").First(&order, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if order.Status != model.GeneralOrderStatusCompleted || order.HandlerID == nil || *order.HandlerID != fixture.managerID || len(order.Items) != 3 {
		t.Fatalf("completed return order = %#v", order)
	}
	var stock model.GeneralStock
	if err := fixture.db.Where("item_id = ?", fixture.item.ID).First(&stock).Error; err != nil {
		t.Fatal(err)
	}
	if stock.StockQuantity != 6 {
		t.Fatalf("stock after split inspection = %d, want 6", stock.StockQuantity)
	}
}

func TestCreateGeneralItemValidatesAndStoresCategoryAttributes(t *testing.T) {
	fixture := setupGeneralLifecycleFixture(t)
	var memoryCategory model.AssetCategory
	for _, category := range model.DefaultGeneralAssetCategories() {
		if category.Value == "general_memory" {
			memoryCategory = category
			break
		}
	}
	if err := fixture.db.Create(&memoryCategory).Error; err != nil {
		t.Fatal(err)
	}
	validBody := map[string]interface{}{
		"category": "general_memory", "name": "32G DDR5 内存", "unit": "条",
		"attributes": map[string]interface{}{"ddr_generation": "DDR5", "capacity_gb": 32, "frequency_mhz": 5600, "form_factor": "DIMM", "ecc": false},
	}
	callJSONHandler(t, http.MethodPost, "/api/general-items", validBody,
		setLifecycleUserContext(fixture.managerID, model.RoleITEngineer), NewGeneralAssetHandler().CreateItem)
	var item model.GeneralItem
	if err := fixture.db.Where("name = ?", "32G DDR5 内存").First(&item).Error; err != nil {
		t.Fatal(err)
	}
	if item.Attributes["ddr_generation"] != "DDR5" || item.Attributes["capacity_gb"] != 32.0 {
		t.Fatalf("stored attributes = %#v", item.Attributes)
	}

	invalidBody := map[string]interface{}{
		"category": "general_memory", "name": "无效内存", "unit": "条",
		"attributes": map[string]interface{}{"ddr_generation": "DDR5", "capacity_gb": 0},
	}
	recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/general-items", invalidBody,
		setLifecycleUserContext(fixture.managerID, model.RoleITEngineer), NewGeneralAssetHandler().CreateItem)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid attributes status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func callGeneralLifecycleHandler(t *testing.T, method, path string, body interface{}, setup func(*gin.Context), handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = req
	if setup != nil {
		setup(context)
	}
	handler(context)
	return recorder
}
