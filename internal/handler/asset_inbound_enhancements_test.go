package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func invokeJSONHandlerForTest(t *testing.T, method, path string, body interface{}, setup func(*gin.Context), handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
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
	return rec
}

func TestAdminInboundRejectsPriceBelowLowValueThreshold(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)

	rec := invokeJSONHandlerForTest(t, http.MethodPost, "/api/admin-assets/inbound-workflow", map[string]interface{}{
		"asset_no": "XZ-BELOW-001", "category": "furniture", "name": "低值耗材桌椅",
		"location": "行政仓库", "purchase_price": 999.99,
	}, setLifecycleUserContext(2602, model.RoleAssetAdmin), NewAdminAssetHandler().CreateInboundWorkflow)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "不得低于 1000 元") {
		t.Fatalf("status=%d body=%s, want low-value lower-bound rejection", rec.Code, rec.Body.String())
	}
	var count int64
	if err := db.Model(&model.WorkflowInstance{}).Where("business_type = ?", model.BusinessTypeAdminInboundLowValue).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d admin low-value workflows, want 0", count)
	}
}

func TestPurchaseEntryRejectsITAssetBelowLowValueThreshold(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	payload := map[string]interface{}{
		"contract_name": "价格边界合同", "contract_no": "HT-BELOW-001",
		"supplier": "测试供应商", "supplier_address": "上海", "supplier_contact": "张三", "supplier_phone": "13800000000",
		"asset_list": []map[string]interface{}{
			{
				"department_id": 2601, "category": "NB", "name": "低价笔记本", "quantity": 1,
				"price": 999.99, "purchase_request_no": "PR-BELOW-001", "warranty_years": 1,
				"is_fixed_asset": true,
			},
		},
	}
	rec := invokeJSONHandlerForTest(t, http.MethodPost, "/api/workflow/purchase-entry", payload, setLifecycleUserContext(2605, model.RolePurchase), NewWorkflowHandler().CreatePurchaseEntry)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "不得低于 1000 元") {
		t.Fatalf("status=%d body=%s, want low-value lower-bound rejection", rec.Code, rec.Body.String())
	}
	var count int64
	if err := db.Model(&model.WorkflowInstance{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d purchase workflows, want 0", count)
	}
}

func TestAssetStatusChangeScopeAndHeadquartersRouting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const deptID = int64(2701)
	const (
		wuhanAdminID   = int64(2702)
		beijingAdminID = int64(2703)
		hqAdminID      = int64(2704)
	)
	createLifecycleDeptAndUsers(t, db, deptID, "区域状态变更测试部",
		lifecycleUser(wuhanAdminID, "wuhan_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(beijingAdminID, "beijing_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(hqAdminID, "hq_asset_admin", model.RoleAssetAdmin, deptID),
	)
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{Name: "总部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {hqAdminID}}},
		{Name: "武汉", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {wuhanAdminID}}},
		{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {beijingAdminID}}},
	}); err != nil {
		t.Fatalf("save location assignments: %v", err)
	}
	asset := model.ITAsset{ID: 2705, AssetNo: "IT-REGION-001", Category: "NB", Name: "区域笔记本", Status: model.ITAssetStatusIdle, Location: "武汉"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create regional asset: %v", err)
	}
	requestBody := map[string]interface{}{
		"change_type": AssetChangeTypeRepairReturn, "tracking_no": "SF123456789",
		"courier": "顺丰速运", "reason": "主板故障，寄回总部维修",
	}

	forbidden := invokeJSONHandlerForTest(t, http.MethodPost, "/api/assets/2705/status-change", requestBody, func(c *gin.Context) {
		setLifecycleUserContext(beijingAdminID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAssetHandler().CreateAssetStatusChange)
	if forbidden.Code != http.StatusForbidden || !strings.Contains(forbidden.Body.String(), "负责区域") {
		t.Fatalf("cross-region status=%d body=%s, want forbidden", forbidden.Code, forbidden.Body.String())
	}

	created := invokeJSONHandlerForTest(t, http.MethodPost, "/api/assets/2705/status-change", requestBody, func(c *gin.Context) {
		setLifecycleUserContext(wuhanAdminID, model.RoleAssetAdmin)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	}, NewAssetHandler().CreateAssetStatusChange)
	if created.Code != http.StatusOK {
		t.Fatalf("create status change: status=%d body=%s", created.Code, created.Body.String())
	}
	workflow := latestWorkflowByType(t, db, model.BusinessTypeAssetStatusChange)
	if got := workflow.FormData["pending_location"]; got != "总部" {
		t.Fatalf("pending_location=%v, want 总部", got)
	}
	candidates := resolveWorkflowPendingUserIDsForRole(&workflow, model.RoleAssetAdmin)
	if len(candidates) != 1 || candidates[0] != hqAdminID {
		t.Fatalf("headquarters candidates=%v, want [%d]", candidates, hqAdminID)
	}
	if err := db.First(&asset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusInTransit {
		t.Fatalf("asset status=%s, want in_transit", asset.Status)
	}

	approveWorkflowStep(t, workflow.ID, hqAdminID, model.RoleAssetAdmin, map[string]interface{}{"receive_note": "总部已收货"})
	if err := db.First(&asset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusMaintenance || asset.Location != "总部" {
		t.Fatalf("asset after receipt: status=%s location=%s, want maintenance/总部", asset.Status, asset.Location)
	}
}

func TestGenericWorkflowPageRendersHeadquartersReceipt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const deptID = int64(2751)
	createLifecycleDeptAndUsers(t, db, deptID, "总部收货页面测试部",
		lifecycleUser(2752, "generic_wuhan_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2753, "generic_hq_admin", model.RoleAssetAdmin, deptID),
	)
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{Name: "总部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {2753}}},
		{Name: "武汉", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {2752}}},
	}); err != nil {
		t.Fatalf("save location assignments: %v", err)
	}
	workflow := model.WorkflowInstance{
		ID:           "wf-hq-receipt-page",
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeAssetStatusChange,
		CurrentStep:  2,
		CurrentRole:  model.RoleAssetAdmin,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  2752,
		FormData: model.FormData{
			"asset_id":         int64(2754),
			"tracking_no":      "SF-HQ-PAGE-001",
			"from_location":    "武汉",
			"pending_location": "总部",
		},
	}
	if err := db.Create(&workflow).Error; err != nil {
		t.Fatalf("create status change workflow: %v", err)
	}
	engine := gin.New()
	engine.SetHTMLTemplate(testHTMLTemplate(t))
	engine.GET("/workflow/:id/view", func(c *gin.Context) {
		setLifecycleUserContext(2753, model.RoleAssetAdmin)(c)
		NewWorkflowHandler().GenericWorkflowPage(c)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/workflow/"+workflow.ID+"/view", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("generic workflow page status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, expected := range []string{
		`id="workflowGenericFormData"`, "SF-HQ-PAGE-001", "总部确认收货", "进行中",
		`id="workflowGenericComment"`, `id="workflowGenericApprove"`,
	} {
		if !strings.Contains(rec.Body.String(), expected) {
			t.Fatalf("generic workflow page missing %q: %s", expected, rec.Body.String())
		}
	}
}

func TestDashboardMonthlyRecordRange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/dashboard/records/receive-return/export?month=2026-02&start=2020-01-01&end=2020-01-31", nil)

	rng := resolveDashboardRecordRange(c)
	if rng.StartText != "2026-02-01" || rng.EndText != "2026-02-28" {
		t.Fatalf("monthly range=%s to %s, want 2026-02-01 to 2026-02-28", rng.StartText, rng.EndText)
	}
	wantExclusive := time.Date(2026, time.March, 1, 0, 0, 0, 0, rng.Start.Location())
	if !rng.EndExclusive.Equal(wantExclusive) {
		t.Fatalf("end_exclusive=%s, want %s", rng.EndExclusive, wantExclusive)
	}
	if rng.FileStart != "202602" || rng.FileEnd != "202602" {
		t.Fatalf("file month=%s/%s, want 202602/202602", rng.FileStart, rng.FileEnd)
	}
}

func TestFormDraftSaveUpdateAndOwnership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const ownerID = int64(2801)
	handler := NewWorkflowHandler()

	created := invokeJSONHandlerForTest(t, http.MethodPost, "/api/workflow/drafts", map[string]interface{}{
		"business_type": model.BusinessTypePurchaseEntry,
		"payload":       map[string]interface{}{"contract_name": "暂存合同", "asset_list": []map[string]interface{}{{"name": "暂存笔记本", "price": 2000}}},
	}, setLifecycleUserContext(ownerID, model.RolePurchase), handler.SaveFormDraft)
	if created.Code != http.StatusOK {
		t.Fatalf("save draft: status=%d body=%s", created.Code, created.Body.String())
	}
	var draft model.FormDraft
	if err := db.Where("initiator_id = ?", ownerID).First(&draft).Error; err != nil {
		t.Fatalf("load saved draft: %v", err)
	}
	if !strings.Contains(draft.Payload, "暂存笔记本") || draft.Title != "暂存笔记本" {
		t.Fatalf("saved draft=%#v", draft)
	}

	forbidden := invokeJSONHandlerForTest(t, http.MethodPut, "/api/workflow/drafts/"+strconv.FormatInt(draft.ID, 10), map[string]interface{}{
		"payload": map[string]interface{}{"name": "越权修改"},
	}, func(c *gin.Context) {
		setLifecycleUserContext(ownerID+1, model.RolePurchase)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(draft.ID, 10)}}
	}, handler.UpdateFormDraft)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("other user update status=%d body=%s, want forbidden", forbidden.Code, forbidden.Body.String())
	}

	updated := invokeJSONHandlerForTest(t, http.MethodPut, "/api/workflow/drafts/"+strconv.FormatInt(draft.ID, 10), map[string]interface{}{
		"payload": map[string]interface{}{"name": "更新后的笔记本", "price": 3000},
	}, func(c *gin.Context) {
		setLifecycleUserContext(ownerID, model.RolePurchase)(c)
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(draft.ID, 10)}}
	}, handler.UpdateFormDraft)
	if updated.Code != http.StatusOK {
		t.Fatalf("update draft: status=%d body=%s", updated.Code, updated.Body.String())
	}
	if err := db.First(&draft, draft.ID).Error; err != nil {
		t.Fatal(err)
	}
	if draft.Title != "更新后的笔记本" || !strings.Contains(draft.Payload, "3000") {
		t.Fatalf("updated draft=%#v", draft)
	}
}

func TestPurchaseLowValueDryRunDoesNotRequireFinance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const deptID = int64(2851)
	createLifecycleDeptAndUsers(t, db, deptID, "低值预览测试部",
		lifecycleUser(2852, "preview_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2853, "preview_it_engineer", model.RoleITEngineer, deptID),
		lifecycleUser(2854, "preview_purchase", model.RolePurchase, deptID),
	)
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{Name: "武汉", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{
			model.RoleAssetAdmin: {2852}, model.RoleITEngineer: {2853},
		}},
	}); err != nil {
		t.Fatalf("save location assignments: %v", err)
	}
	payload := map[string]interface{}{
		"contract_name": "低值预览合同", "contract_no": "HT-PREVIEW-LOW-001",
		"supplier": "测试供应商", "supplier_address": "武汉", "supplier_contact": "张三", "supplier_phone": "13800000000",
		"dry_run": true,
		"asset_list": []map[string]interface{}{
			{"department_id": deptID, "location": "武汉", "category": "NB", "name": "低值预览笔记本", "quantity": 1, "price": 2000, "purchase_request_no": "PR-PREVIEW-LOW-001", "warranty_years": 1, "is_fixed_asset": true},
		},
	}
	rec := invokeJSONHandlerForTest(t, http.MethodPost, "/api/workflow/purchase-entry", payload, setLifecycleUserContext(2854, model.RolePurchase), NewWorkflowHandler().CreatePurchaseEntry)
	if rec.Code != http.StatusOK {
		t.Fatalf("low-value dry run without finance: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"role":"finance"`) {
		t.Fatalf("low-value dry run unexpectedly includes finance: %s", rec.Body.String())
	}
	var count int64
	if err := db.Model(&model.WorkflowInstance{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("dry run created %d workflows, want 0", count)
	}
}

func TestPurchaseWithdrawReturnsToInitiatorAndResubmitsSameWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := withAssetLifecycleTestDB(t)
	const deptID = int64(2901)
	createLifecycleDeptAndUsers(t, db, deptID, "撤回重提测试部",
		lifecycleUser(2902, "withdraw_asset_admin", model.RoleAssetAdmin, deptID),
		lifecycleUser(2903, "withdraw_it_engineer", model.RoleITEngineer, deptID),
		lifecycleUser(2904, "withdraw_finance", model.RoleFinance, deptID),
		lifecycleUser(2905, "withdraw_purchase", model.RolePurchase, deptID),
	)
	for _, assignment := range []model.DepartmentRoleAssignment{
		{ID: 29021, DepartmentID: deptID, UserID: 2902, Role: model.RoleAssetAdmin},
		{ID: 29031, DepartmentID: deptID, UserID: 2903, Role: model.RoleITEngineer},
		{ID: 29041, DepartmentID: deptID, UserID: 2904, Role: model.RoleFinance},
	} {
		if err := db.Create(&assignment).Error; err != nil {
			t.Fatalf("create department assignment: %v", err)
		}
	}
	payload := map[string]interface{}{
		"contract_name": "撤回重提合同", "contract_no": "HT-WITHDRAW-001",
		"supplier": "测试供应商", "supplier_address": "上海", "supplier_contact": "张三", "supplier_phone": "13800000000",
		"asset_list": []map[string]interface{}{
			{"department_id": deptID, "category": "NB", "name": "撤回重提笔记本", "quantity": 1, "price": 2000, "purchase_request_no": "PR-WITHDRAW-001", "warranty_years": 1, "is_fixed_asset": true},
		},
	}
	callJSONHandler(t, http.MethodPost, "/api/workflow/purchase-entry", payload, setLifecycleUserContext(2905, model.RolePurchase), NewWorkflowHandler().CreatePurchaseEntry)
	workflow := latestWorkflowByType(t, db, model.BusinessTypePurchaseEntryLowValue)
	originalID := workflow.ID

	withdrawn := invokeJSONHandlerForTest(t, http.MethodPost, "/api/workflow/"+originalID+"/withdraw", map[string]interface{}{"comment": "修改采购信息"}, func(c *gin.Context) {
		setLifecycleUserContext(2905, model.RolePurchase)(c)
		c.Params = gin.Params{{Key: "id", Value: originalID}}
	}, NewWorkflowHandler().WithdrawWorkflow)
	if withdrawn.Code != http.StatusOK {
		t.Fatalf("withdraw: status=%d body=%s", withdrawn.Code, withdrawn.Body.String())
	}
	if err := db.First(&workflow, "id = ?", originalID).Error; err != nil {
		t.Fatal(err)
	}
	if workflow.Status != model.WorkflowStatusPending || workflow.CurrentStep != 1 || workflow.FormData["withdraw_mode"] != "rollback" {
		t.Fatalf("withdrawn workflow=%#v, want pending step 1 rollback", workflow)
	}
	if got := resolveWorkflowPendingUserIDsForRole(&workflow, model.RolePurchase); len(got) != 1 || got[0] != 2905 {
		t.Fatalf("initiator pending candidates=%v, want [2905]", got)
	}

	outside := handleWorkflowStepForTest(originalID, 2902, model.RoleEmployee, map[string]interface{}{"contract_name": "越权修改"})
	if outside.Code != http.StatusForbidden {
		t.Fatalf("non-initiator resubmit status=%d body=%s, want forbidden", outside.Code, outside.Body.String())
	}
	// 真实登录会话可能只有 employee 角色；撤回第 1 步必须按原发起人授权，而非要求 purchase 会话角色。
	approveWorkflowStep(t, originalID, 2905, model.RoleEmployee, map[string]interface{}{"contract_name": "撤回后修改合同"})
	if err := db.First(&workflow, "id = ?", originalID).Error; err != nil {
		t.Fatal(err)
	}
	if workflow.Status != model.WorkflowStatusPending || workflow.CurrentStep != 2 {
		t.Fatalf("resubmitted workflow=%#v, want pending step 2", workflow)
	}
	var count int64
	if err := db.Model(&model.WorkflowInstance{}).Where("id = ?", originalID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("workflow count after resubmit=%d, want 1", count)
	}
}
