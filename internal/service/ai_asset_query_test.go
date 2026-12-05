package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAIQueryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ai-query.db")), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open SQLite database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AppSetting{},
		&model.Department{},
		&model.User{},
		&model.UserDepartmentAssignment{},
		&model.ITAsset{},
		&model.ITAssetFlow{},
		&model.WorkflowInstance{},
		&model.WorkflowStep{},
		&model.WorkflowDelegation{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.InventoryTask{},
	); err != nil {
		t.Fatalf("migrate AI query fixtures: %v", err)
	}
	previous := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = previous
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func createAIQueryDepartment(t *testing.T, db *gorm.DB, id int64, name string) model.Department {
	t.Helper()
	department := model.Department{ID: id, Name: name, Code: "D-" + name}
	if err := db.Create(&department).Error; err != nil {
		t.Fatalf("create department %d: %v", id, err)
	}
	return department
}

func createAIQueryUser(t *testing.T, db *gorm.DB, id int64, name string, departmentID *int64) model.User {
	t.Helper()
	user := model.User{
		ID:           id,
		Username:     name,
		RealName:     strings.ToUpper(name),
		Role:         model.RoleEmployee,
		Status:       model.UserStatusActive,
		DepartmentID: departmentID,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user %d: %v", id, err)
	}
	return user
}

func createAIQueryAsset(t *testing.T, db *gorm.DB, asset model.ITAsset) model.ITAsset {
	t.Helper()
	if asset.Category == "" {
		asset.Category = model.CategoryLaptop
	}
	if asset.Name == "" {
		asset.Name = asset.AssetNo
	}
	if asset.SN == "" {
		asset.SN = "SN-" + asset.AssetNo
	}
	if asset.Status == "" {
		asset.Status = model.ITAssetStatusInUse
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset %q: %v", asset.AssetNo, err)
	}
	return asset
}

func aiQueryActor(userID int64, roles ...string) ActorContext {
	return ActorContext{
		UserID:          userID,
		EffectiveRoles:  roles,
		AuthenticatedAt: time.Date(2026, 9, 9, 8, 0, 0, 0, time.UTC),
	}
}

func requireAIQueryError(t *testing.T, err error, code string) *AIError {
	t.Helper()
	var aiErr *AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("error %T = %v, want *AIError", err, err)
	}
	if aiErr.Code != code {
		t.Fatalf("AI error code = %q, want %q", aiErr.Code, code)
	}
	return aiErr
}

func TestAIAssetQuery(t *testing.T) {
	ctx := context.Background()

	t.Run("normal/employee_lists_only_assets_currently_assigned_to_them", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 101, "mine", nil)
		other := createAIQueryUser(t, db, 102, "other", nil)
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-MINE", ResponsibleUserID: &mine.ID})
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-PENDING", ResponsibleUserID: &other.ID, PendingUserID: &mine.ID, Status: model.ITAssetStatusPendingAccept})
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-OTHER", ResponsibleUserID: &other.ID})

		result, err := (&AIAssetQueryService{DB: db}).ListMyAssets(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetQueryFilter{})
		if err != nil {
			t.Fatalf("list my assets: %v", err)
		}
		if len(result.Items) != 1 || result.Items[0].AssetNo != "IT-MINE" || result.Total != 1 {
			t.Fatalf("my assets = %#v", result)
		}
	})

	t.Run("normal/employee_loads_approved_current_device_configuration", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 111, "config-owner", nil)
		warranty := time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC)
		createAIQueryAsset(t, db, model.ITAsset{
			AssetNo: "IT-CONFIG", Name: "Workstation", Category: model.CategoryWorkstation,
			Brand: "Framework", Model: "Desktop", SN: "SAFE-SN",
			Specifications:  model.Specifications{CPU: "Ryzen 9", Memory: "64GB", Storage: "2TB", GPU: "RTX 5090", Other: "主机名: corp-17; 系统: Linux; IP: 10.0.0.8; 有线MAC: 00:11:22:33:44:55"},
			WarrantyEndDate: &warranty, ResponsibleUserID: &mine.ID,
			PurchasePrice: 99999, Supplier: "must-not-leak", InvoiceNo: "secret-invoice",
		})

		detail, err := (&AIAssetQueryService{DB: db}).GetMyAssetDetail(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetReference{AssetNo: "IT-CONFIG"})
		if err != nil {
			t.Fatalf("get my asset detail: %v", err)
		}
		if detail.CPU != "Ryzen 9" || detail.Memory != "64GB" || detail.Disk != "2TB" || detail.GPU != "RTX 5090" || detail.OS != "Linux" {
			t.Fatalf("device configuration = %#v", detail)
		}
		encoded, err := json.Marshal(detail)
		if err != nil {
			t.Fatalf("marshal safe detail: %v", err)
		}
		for _, forbidden := range []string{"purchase_price", "supplier", "invoice_no", "responsible_user_id", "10.0.0.8", "00:11:22:33:44:55", "corp-17"} {
			if strings.Contains(string(encoded), forbidden) {
				t.Fatalf("safe detail leaked %q: %s", forbidden, encoded)
			}
		}
	})

	t.Run("normal/employee_receives_matching_outbound_assignment_time", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 121, "history-owner", nil)
		later := createAIQueryUser(t, db, 122, "later-owner", nil)
		asset := createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-HISTORY", ResponsibleUserID: &mine.ID})
		receivedAt := time.Date(2026, 6, 10, 9, 30, 0, 0, time.UTC)
		laterAt := receivedAt.Add(48 * time.Hour)
		flows := []model.ITAssetFlow{
			{AssetID: asset.ID, FlowType: model.ITFlowTypeOutbound, ToUserID: &mine.ID, OperatorID: later.ID, CreatedAt: receivedAt},
			{AssetID: asset.ID, FlowType: model.ITFlowTypeOutbound, ToUserID: &later.ID, OperatorID: later.ID, CreatedAt: laterAt},
		}
		if err := db.Create(&flows).Error; err != nil {
			t.Fatalf("create assignment flows: %v", err)
		}

		history, err := (&AIAssetQueryService{DB: db}).GetMyAssignmentHistory(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetReference{AssetNo: "IT-HISTORY"})
		if err != nil {
			t.Fatalf("get my assignment history: %v", err)
		}
		if len(history) != 1 || history[0].EventType != model.ITFlowTypeOutbound || !history[0].At.Equal(receivedAt) {
			t.Fatalf("assignment history = %#v", history)
		}
	})

	t.Run("normal/employee_flow_history_includes_only_involvement_and_redacts_later_assignee", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 131, "flow-owner", nil)
		later := createAIQueryUser(t, db, 132, "later-secret", nil)
		third := createAIQueryUser(t, db, 133, "third-secret", nil)
		asset := createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-FLOW", ResponsibleUserID: &mine.ID})
		flows := []model.ITAssetFlow{
			{AssetID: asset.ID, FlowType: model.ITFlowTypeOutbound, ToUserID: &mine.ID, OperatorID: later.ID, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
			{AssetID: asset.ID, FlowType: model.ITFlowTypeTransfer, FromUserID: &mine.ID, ToUserID: &later.ID, OperatorID: later.ID, CreatedAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
			{AssetID: asset.ID, FlowType: model.ITFlowTypeTransfer, FromUserID: &later.ID, ToUserID: &third.ID, OperatorID: later.ID, CreatedAt: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		}
		if err := db.Create(&flows).Error; err != nil {
			t.Fatalf("create flow history: %v", err)
		}

		history, err := (&AIAssetQueryService{DB: db}).GetMyFlowHistory(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetReference{AssetNo: "IT-FLOW"})
		if err != nil {
			t.Fatalf("get my flow history: %v", err)
		}
		if len(history) != 2 || history[0].To != "me" || history[1].From != "me" || history[1].To != "" {
			t.Fatalf("safe flow history = %#v", history)
		}
		encoded, _ := json.Marshal(history)
		if strings.Contains(string(encoded), later.Username) || strings.Contains(string(encoded), third.Username) {
			t.Fatalf("later identities leaked: %s", encoded)
		}
	})

	t.Run("normal/scoped_manager_lists_only_authorized_department_with_filter_and", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 10, "inside")
		outside := createAIQueryDepartment(t, db, 20, "outside")
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-IN", ResponsibleDepartmentID: &inside.ID})
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-OUT", ResponsibleDepartmentID: &outside.ID})
		actor := aiQueryActor(201, model.RoleAssetAdmin)
		actor.DepartmentScopes = []int64{inside.ID}

		service := &AIAssetQueryService{DB: db}
		result, err := service.ListScopedAssets(ctx, actor, AssetQueryFilter{DepartmentID: "10"})
		if err != nil {
			t.Fatalf("list scoped assets: %v", err)
		}
		if len(result.Items) != 1 || result.Items[0].AssetNo != "IT-IN" {
			t.Fatalf("scoped assets = %#v", result)
		}
		narrowed, err := service.ListScopedAssets(ctx, actor, AssetQueryFilter{DepartmentID: "20"})
		if err != nil || len(narrowed.Items) != 0 {
			t.Fatalf("caller filter replaced actor scope: result=%#v err=%v", narrowed, err)
		}
	})

	t.Run("boundary/exact_asset_number_wins_over_fuzzy_matches", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 141, "exact-owner", nil)
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-100", Name: "Laptop", ResponsibleUserID: &mine.ID})
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-1000", Name: "Laptop Pro", ResponsibleUserID: &mine.ID})

		detail, err := (&AIAssetQueryService{DB: db}).GetMyAssetDetail(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetReference{AssetNo: "IT-100"})
		if err != nil || detail.AssetNo != "IT-100" {
			t.Fatalf("exact reference detail=%#v err=%v", detail, err)
		}
	})

	t.Run("boundary/multiple_fuzzy_matches_require_typed_clarification", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 151, "fuzzy-owner", nil)
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "LT-100", Name: "Laptop Alpha", ResponsibleUserID: &mine.ID, Supplier: "hidden-a"})
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "LT-101", Name: "Laptop Beta", ResponsibleUserID: &mine.ID, Supplier: "hidden-b"})

		_, err := (&AIAssetQueryService{DB: db}).GetMyAssetDetail(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetReference{Query: "Laptop"})
		var clarification *ErrClarificationRequired
		if !errors.As(err, &clarification) {
			t.Fatalf("error %T = %v, want *ErrClarificationRequired", err, err)
		}
		if len(clarification.Candidates) != 2 {
			t.Fatalf("clarification candidates = %#v", clarification.Candidates)
		}
		encoded, _ := json.Marshal(clarification.Candidates)
		if strings.Contains(string(encoded), "supplier") || strings.Contains(string(encoded), "responsible_user") {
			t.Fatalf("clarification candidates leaked unsafe fields: %s", encoded)
		}
		requireAIQueryError(t, err, AIErrorCodeClarification)
	})

	t.Run("boundary/assignable_resources_are_limited_to_actor_scopes", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 30, "team-a")
		outside := createAIQueryDepartment(t, db, 40, "team-b")
		insideUser := createAIQueryUser(t, db, 161, "inside-user", &inside.ID)
		_ = createAIQueryUser(t, db, 162, "outside-user", &outside.ID)
		actor := aiQueryActor(260, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}
		actor.LocationScopes = []model.LocationAccessScope{{Name: "HQ"}}
		service := &AIAssetQueryService{DB: db}

		users, err := service.ListAssignableUsers(ctx, actor, "user", 20)
		if err != nil || len(users) != 1 || users[0].ID != "161" || users[0].Username != insideUser.Username {
			t.Fatalf("assignable users=%#v err=%v", users, err)
		}
		departments, err := service.ListAssignableDepartments(ctx, actor)
		if err != nil || !reflect.DeepEqual(departments, []AssignableDepartment{{ID: "30", Name: "team-a"}}) {
			t.Fatalf("assignable departments=%#v err=%v", departments, err)
		}
		locations, err := service.ListAssignableLocations(ctx, actor)
		if err != nil || !reflect.DeepEqual(locations, []string{"HQ"}) {
			t.Fatalf("assignable locations=%#v err=%v", locations, err)
		}
	})

	t.Run("boundary/empty_scope_returns_empty_list_without_global_fallback", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		outside := createAIQueryDepartment(t, db, 50, "global-data")
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-GLOBAL", ResponsibleDepartmentID: &outside.ID})
		actor := aiQueryActor(270, model.RoleITEngineer)

		result, err := (&AIAssetQueryService{DB: db}).ListScopedAssets(ctx, actor, AssetQueryFilter{})
		if err != nil {
			t.Fatalf("list empty scope: %v", err)
		}
		if result.Items == nil || len(result.Items) != 0 || result.Total != 0 {
			t.Fatalf("empty scope fell back to global data: %#v", result)
		}
	})

	t.Run("error/employee_cannot_request_another_users_current_device", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 171, "self", nil)
		other := createAIQueryUser(t, db, 172, "other-owner", nil)
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-NOT-MINE", ResponsibleUserID: &other.ID})

		_, err := (&AIAssetQueryService{DB: db}).GetMyAssetDetail(ctx, aiQueryActor(mine.ID, model.RoleEmployee), AssetReference{AssetNo: "IT-NOT-MINE"})
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/manager_cannot_request_asset_outside_department_and_location", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 60, "authorized")
		outside := createAIQueryDepartment(t, db, 70, "forbidden")
		createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-OUTSIDE", ResponsibleDepartmentID: &outside.ID, Location: "Remote"})
		actor := aiQueryActor(280, model.RoleAssetAdmin)
		actor.DepartmentScopes = []int64{inside.ID}
		actor.LocationScopes = []model.LocationAccessScope{{Name: "HQ"}}

		_, err := (&AIAssetQueryService{DB: db}).GetScopedAssetDetail(ctx, actor, AssetReference{AssetNo: "IT-OUTSIDE"})
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/malformed_and_missing_asset_reference_returns_safe_typed_errors", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		mine := createAIQueryUser(t, db, 181, "missing-owner", nil)
		service := &AIAssetQueryService{DB: db}
		actor := aiQueryActor(mine.ID, model.RoleEmployee)

		_, err := service.GetMyAssetDetail(ctx, actor, AssetReference{})
		requireAIQueryError(t, err, AIErrorCodeInvalidArgument)
		_, err = service.GetMyAssetDetail(ctx, actor, AssetReference{AssetNo: "IT-MISSING"})
		aiErr := requireAIQueryError(t, err, AIErrorCodeNotFound)
		encoded, marshalErr := json.Marshal(aiErr)
		if marshalErr != nil {
			t.Fatalf("marshal not found error: %v", marshalErr)
		}
		if strings.Contains(strings.ToLower(string(encoded)), "database") || strings.Contains(strings.ToLower(string(encoded)), "sqlite") {
			t.Fatalf("public missing error exposed database details: %s", encoded)
		}
	})
}

func TestAIWorkflowQuery(t *testing.T) {
	ctx := context.Background()

	t.Run("boundary/query_uses_supplied_database_instead_of_global_model_database", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		handler := createAIQueryUser(t, db, 300, "supplied-db-handler", nil)
		workflow := model.WorkflowInstance{
			ID: "WF-SUPPLIED-DB", BusinessType: model.BusinessTypeITAssign, AssetType: model.AssetTypeIT,
			CurrentStep: 1, CurrentRole: model.RoleEmployee, TotalSteps: 1,
			Status: model.WorkflowStatusPending, InitiatorID: handler.ID,
		}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatalf("create supplied-db workflow: %v", err)
		}
		model.DB = nil

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(handler.ID, model.RoleEmployee), 10)
		if err != nil || len(pending) != 1 || pending[0].ID != workflow.ID {
			t.Fatalf("supplied database pending=%#v err=%v", pending, err)
		}
	})

	t.Run("normal/current_handler_lists_and_opens_pending_step", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		handler := createAIQueryUser(t, db, 301, "workflow-handler", nil)
		other := createAIQueryUser(t, db, 302, "workflow-other", nil)
		mine := model.WorkflowInstance{ID: "WF-MINE", BusinessType: model.BusinessTypeITAssign, AssetType: model.AssetTypeIT, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: other.ID, FormData: model.FormData{"secret": "must-not-leak"}}
		notMine := model.WorkflowInstance{ID: "WF-OTHER", BusinessType: model.BusinessTypeITAssign, AssetType: model.AssetTypeIT, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: other.ID}
		if err := db.Create([]model.WorkflowInstance{mine, notMine}).Error; err != nil {
			t.Fatalf("create workflows: %v", err)
		}
		if err := db.Create([]model.WorkflowStep{
			{InstanceID: mine.ID, StepNo: mine.CurrentStep, Role: model.RoleEmployee, HandlerID: &handler.ID},
			{InstanceID: notMine.ID, StepNo: notMine.CurrentStep, Role: model.RoleEmployee, HandlerID: &other.ID},
		}).Error; err != nil {
			t.Fatalf("create workflow steps: %v", err)
		}
		service := &AIWorkflowQueryService{DB: db}
		actor := aiQueryActor(handler.ID, model.RoleEmployee)

		pending, err := service.ListMyPending(ctx, actor, 20)
		if err != nil || len(pending) != 1 || pending[0].ID != "WF-MINE" {
			t.Fatalf("pending workflows=%#v err=%v", pending, err)
		}
		detail, err := service.GetMyWorkflowDetail(ctx, actor, "WF-MINE")
		if err != nil || detail.ID != "WF-MINE" || detail.CurrentStep != 2 || len(detail.Steps) != 1 {
			t.Fatalf("workflow detail=%#v err=%v", detail, err)
		}
		encoded, _ := json.Marshal(detail)
		if strings.Contains(string(encoded), "must-not-leak") || strings.Contains(string(encoded), "form_data") {
			t.Fatalf("workflow detail leaked raw form data: %s", encoded)
		}
	})

	t.Run("error/non_current_handler_cannot_open_workflow_detail", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		former := createAIQueryUser(t, db, 311, "former-handler", nil)
		current := createAIQueryUser(t, db, 312, "current-handler", nil)
		workflow := model.WorkflowInstance{ID: "WF-FORBIDDEN", BusinessType: model.BusinessTypeITAssign, AssetType: model.AssetTypeIT, CurrentStep: 2, CurrentRole: model.RoleEmployee, TotalSteps: 2, Status: model.WorkflowStatusPending, InitiatorID: current.ID}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatalf("create workflow: %v", err)
		}
		handledAt := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
		if err := db.Create([]model.WorkflowStep{
			{InstanceID: workflow.ID, StepNo: 1, Role: model.RoleEmployee, HandlerID: &former.ID, Action: model.StepActionApprove, HandledAt: &handledAt},
			{InstanceID: workflow.ID, StepNo: 2, Role: model.RoleEmployee, HandlerID: &current.ID},
		}).Error; err != nil {
			t.Fatalf("create workflow steps: %v", err)
		}

		_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(ctx, aiQueryActor(former.ID, model.RoleEmployee), workflow.ID)
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/malformed_and_missing_workflow_identifier_returns_safe_typed_errors", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		service := &AIWorkflowQueryService{DB: db}
		actor := aiQueryActor(321, model.RoleEmployee)

		_, err := service.GetMyWorkflowDetail(ctx, actor, "   ")
		requireAIQueryError(t, err, AIErrorCodeInvalidArgument)
		_, err = service.GetMyWorkflowDetail(ctx, actor, "WF-MISSING")
		aiErr := requireAIQueryError(t, err, AIErrorCodeNotFound)
		encoded, marshalErr := json.Marshal(aiErr)
		if marshalErr != nil {
			t.Fatalf("marshal workflow error: %v", marshalErr)
		}
		if strings.Contains(strings.ToLower(string(encoded)), "database") || strings.Contains(strings.ToLower(string(encoded)), "sqlite") {
			t.Fatalf("public workflow error exposed database details: %s", encoded)
		}
	})
}

func TestAIQueryFixRoundOne(t *testing.T) {
	ctx := context.Background()

	newWorkflow := func(id, businessType, role string, initiatorID int64, formData model.FormData) model.WorkflowInstance {
		return model.WorkflowInstance{ID: id, BusinessType: businessType, AssetType: model.AssetTypeIT,
			CurrentStep: 2, CurrentRole: role, TotalSteps: 2, Status: model.WorkflowStatusPending,
			InitiatorID: initiatorID, FormData: formData}
	}

	t.Run("normal/latest_delegation_grants_the_target", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		original := createAIQueryUser(t, db, 401, "original", nil)
		delegate := createAIQueryUser(t, db, 402, "delegate", nil)
		workflow := newWorkflow("WF-DELEGATE-TARGET", model.BusinessTypeITAssign, model.RoleEmployee, original.ID, nil)
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.WorkflowStep{InstanceID: workflow.ID, StepNo: 2, Role: model.RoleEmployee, HandlerID: &original.ID}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.WorkflowDelegation{WorkflowID: workflow.ID, StepNo: 2, Role: model.RoleEmployee, FromUserID: original.ID, ToUserID: delegate.ID}).Error; err != nil {
			t.Fatal(err)
		}

		service := &AIWorkflowQueryService{DB: db}
		pending, err := service.ListMyPending(ctx, aiQueryActor(delegate.ID, model.RoleEmployee), 10)
		if err != nil || len(pending) != 1 || pending[0].ID != workflow.ID {
			t.Fatalf("delegated pending=%#v err=%v", pending, err)
		}
		if _, err := service.GetMyWorkflowDetail(ctx, aiQueryActor(delegate.ID, model.RoleEmployee), workflow.ID); err != nil {
			t.Fatalf("delegate detail: %v", err)
		}
	})

	t.Run("normal/department_dynamic_candidate_is_allowed", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		department := createAIQueryDepartment(t, db, 81, "dynamic-dept")
		initiator := createAIQueryUser(t, db, 411, "dept-requester", &department.ID)
		candidate := createAIQueryUser(t, db, 412, "dept-candidate", &department.ID)
		if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: department.ID, UserID: candidate.ID, Role: model.RoleAssetAdmin}).Error; err != nil {
			t.Fatal(err)
		}
		workflow := newWorkflow("WF-DEPT-CANDIDATE", model.BusinessTypeRepair, model.RoleAssetAdmin, initiator.ID, model.FormData{"department_id": department.ID})
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(candidate.ID, model.RoleAssetAdmin), 10)
		if err != nil || len(pending) != 1 || pending[0].ID != workflow.ID {
			t.Fatalf("department candidate pending=%#v err=%v", pending, err)
		}
	})

	t.Run("normal/location_dynamic_candidate_is_allowed", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 421, "location-requester", nil)
		candidate := createAIQueryUser(t, db, 422, "location-candidate", nil)
		value, _ := json.Marshal([]model.PersonnelStorageLocation{{Name: "HQ", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {candidate.ID}}}})
		if err := db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(value)}).Error; err != nil {
			t.Fatal(err)
		}
		workflow := newWorkflow("WF-LOCATION-CANDIDATE", model.BusinessTypeRepair, model.RoleAssetAdmin, initiator.ID, model.FormData{"location": "HQ-Room-2"})
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(candidate.ID, model.RoleAssetAdmin), 10)
		if err != nil || len(pending) != 1 || pending[0].ID != workflow.ID {
			t.Fatalf("location candidate pending=%#v err=%v", pending, err)
		}
	})

	t.Run("boundary/admin_can_read_pending_workflows", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 431, "admin-requester", nil)
		admin := createAIQueryUser(t, db, 432, "admin", nil)
		workflow := newWorkflow("WF-ADMIN", model.BusinessTypeRepair, model.RoleFinance, initiator.ID, nil)
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(admin.ID, model.RoleAdmin), 10)
		if err != nil || len(pending) != 1 {
			t.Fatalf("admin pending=%#v err=%v", pending, err)
		}
	})

	t.Run("boundary/assignment_history_has_a_fixed_server_cap", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		owner := createAIQueryUser(t, db, 441, "history-cap", nil)
		asset := createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-HISTORY-CAP", ResponsibleUserID: &owner.ID})
		flows := make([]model.ITAssetFlow, 0, 125)
		for i := 0; i < 125; i++ {
			flows = append(flows, model.ITAssetFlow{AssetID: asset.ID, FlowType: model.ITFlowTypeOutbound, ToUserID: &owner.ID, OperatorID: owner.ID, CreatedAt: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC)})
		}
		if err := db.Create(&flows).Error; err != nil {
			t.Fatal(err)
		}
		history, err := (&AIAssetQueryService{DB: db}).GetMyAssignmentHistory(ctx, aiQueryActor(owner.ID, model.RoleEmployee), AssetReference{AssetNo: asset.AssetNo})
		if err != nil || len(history) != 100 {
			t.Fatalf("assignment history len=%d err=%v", len(history), err)
		}
	})

	t.Run("boundary/flow_history_has_a_fixed_server_cap", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		owner := createAIQueryUser(t, db, 451, "flow-cap", nil)
		asset := createAIQueryAsset(t, db, model.ITAsset{AssetNo: "IT-FLOW-CAP", ResponsibleUserID: &owner.ID})
		flows := make([]model.ITAssetFlow, 0, 125)
		for i := 0; i < 125; i++ {
			flows = append(flows, model.ITAssetFlow{AssetID: asset.ID, FlowType: model.ITFlowTypeTransfer, FromUserID: &owner.ID, OperatorID: owner.ID, CreatedAt: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC)})
		}
		if err := db.Create(&flows).Error; err != nil {
			t.Fatal(err)
		}
		history, err := (&AIAssetQueryService{DB: db}).GetMyFlowHistory(ctx, aiQueryActor(owner.ID, model.RoleEmployee), AssetReference{AssetNo: asset.AssetNo})
		if err != nil || len(history) != 100 {
			t.Fatalf("flow history len=%d err=%v", len(history), err)
		}
	})

	t.Run("boundary/workflow_candidate_scan_is_bounded_and_not_n_plus_one", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		department := createAIQueryDepartment(t, db, 91, "batch-dept")
		initiator := createAIQueryUser(t, db, 461, "batch-requester", &department.ID)
		candidate := createAIQueryUser(t, db, 462, "batch-candidate", &department.ID)
		if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: department.ID, UserID: candidate.ID, Role: model.RoleAssetAdmin}).Error; err != nil {
			t.Fatal(err)
		}
		workflows := make([]model.WorkflowInstance, 0, 240)
		for i := 0; i < 240; i++ {
			workflows = append(workflows, newWorkflow(fmt.Sprintf("WF-BATCH-%03d", i), model.BusinessTypeRepair, model.RoleAssetAdmin, initiator.ID, model.FormData{"department_id": department.ID}))
		}
		if err := db.Create(&workflows).Error; err != nil {
			t.Fatal(err)
		}
		queryCount, maxWorkflowRows := 0, int64(0)
		if err := db.Callback().Query().After("gorm:query").Register("test:ai-workflow-query-bounds", func(tx *gorm.DB) {
			queryCount++
			if tx.Statement.Table == "workflow_instances" && tx.Statement.RowsAffected > maxWorkflowRows {
				maxWorkflowRows = tx.Statement.RowsAffected
			}
		}); err != nil {
			t.Fatal(err)
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(candidate.ID, model.RoleAssetAdmin), 100)
		if err != nil || len(pending) != 100 {
			t.Fatalf("batched pending len=%d err=%v", len(pending), err)
		}
		if maxWorkflowRows > 200 {
			t.Fatalf("workflow scan loaded %d rows, want at most 200", maxWorkflowRows)
		}
		if queryCount > 12 {
			t.Fatalf("workflow list used %d queries, want at most 12", queryCount)
		}
	})

	t.Run("error/same_role_user_outside_department_is_forbidden", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 101, "inside-dept")
		outside := createAIQueryDepartment(t, db, 102, "outside-dept")
		initiator := createAIQueryUser(t, db, 471, "inside-requester", &inside.ID)
		outsider := createAIQueryUser(t, db, 472, "outside-manager", &outside.ID)
		workflow := newWorkflow("WF-CROSS-DEPT", model.BusinessTypeRepair, model.RoleAssetAdmin, initiator.ID, model.FormData{"department_id": inside.ID})
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(ctx, aiQueryActor(outsider.ID, model.RoleAssetAdmin), workflow.ID)
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/same_role_user_outside_location_is_forbidden", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 481, "location-owner", nil)
		inside := createAIQueryUser(t, db, 482, "hq-manager", nil)
		outside := createAIQueryUser(t, db, 483, "remote-manager", nil)
		value, _ := json.Marshal([]model.PersonnelStorageLocation{
			{Name: "HQ", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {inside.ID}}},
			{Name: "Remote", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {outside.ID}}},
		})
		if err := db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(value)}).Error; err != nil {
			t.Fatal(err)
		}
		workflow := newWorkflow("WF-CROSS-LOCATION", model.BusinessTypeRepair, model.RoleAssetAdmin, initiator.ID, model.FormData{"location": "HQ"})
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(ctx, aiQueryActor(outside.ID, model.RoleAssetAdmin), workflow.ID)
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/original_handler_is_denied_after_delegation", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		original := createAIQueryUser(t, db, 491, "delegated-from", nil)
		delegate := createAIQueryUser(t, db, 492, "delegated-to", nil)
		workflow := newWorkflow("WF-DELEGATED-FROM", model.BusinessTypeITAssign, model.RoleEmployee, original.ID, nil)
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.WorkflowStep{InstanceID: workflow.ID, StepNo: 2, Role: model.RoleEmployee, HandlerID: &original.ID}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.WorkflowDelegation{WorkflowID: workflow.ID, StepNo: 2, Role: model.RoleEmployee, FromUserID: original.ID, ToUserID: delegate.ID}).Error; err != nil {
			t.Fatal(err)
		}
		_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(ctx, aiQueryActor(original.ID, model.RoleEmployee), workflow.ID)
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/asset_database_deadline_maps_to_dependency_timeout", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		deadlineCtx, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
		defer cancel()
		_, err := (&AIAssetQueryService{DB: db}).ListMyAssets(deadlineCtx, aiQueryActor(501, model.RoleEmployee), AssetQueryFilter{})
		requireAIQueryError(t, err, AIErrorCodeDependencyTimeout)
	})

	t.Run("error/workflow_database_deadline_maps_to_dependency_timeout", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		deadlineCtx, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
		defer cancel()
		_, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(deadlineCtx, aiQueryActor(502, model.RoleEmployee), 10)
		requireAIQueryError(t, err, AIErrorCodeDependencyTimeout)
	})
}

func TestAIWorkflowQueryFixRoundTwo(t *testing.T) {
	ctx := context.Background()

	createWorkflow := func(t *testing.T, db *gorm.DB, workflow model.WorkflowInstance) {
		t.Helper()
		if workflow.AssetType == "" {
			workflow.AssetType = model.AssetTypeIT
		}
		if workflow.Status == "" {
			workflow.Status = model.WorkflowStatusPending
		}
		if workflow.TotalSteps == 0 {
			workflow.TotalSteps = workflow.CurrentStep
		}
		if err := db.Create(&workflow).Error; err != nil {
			t.Fatalf("create workflow %s: %v", workflow.ID, err)
		}
	}
	createDeniedBatch := func(t *testing.T, db *gorm.DB, prefix string, count int, initiatorID, departmentID int64, createdAt time.Time, role string) {
		t.Helper()
		workflows := make([]model.WorkflowInstance, 0, count)
		for i := 0; i < count; i++ {
			workflows = append(workflows, model.WorkflowInstance{
				ID: fmt.Sprintf("%s-%04d", prefix, i), BusinessType: model.BusinessTypeRepair, AssetType: model.AssetTypeIT,
				CurrentStep: 2, CurrentRole: role, TotalSteps: 2, Status: model.WorkflowStatusPending,
				InitiatorID: initiatorID, FormData: model.FormData{"department_id": departmentID}, CreatedAt: createdAt,
			})
		}
		if err := db.Create(&workflows).Error; err != nil {
			t.Fatalf("create denied workflow batch: %v", err)
		}
	}

	t.Run("normal/inventory_assignee_reaches_authorization_without_pending_role", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 601, "inventory-owner", nil)
		assignee := createAIQueryUser(t, db, 602, "inventory-assignee", nil)
		task := model.InventoryTask{ID: 701, PlanID: 1, AssetID: 1, AssigneeID: assignee.ID, Status: "pending"}
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		createWorkflow(t, db, model.WorkflowInstance{ID: "WF-R2-INVENTORY", BusinessType: model.BusinessTypeInventory, BusinessID: task.ID,
			CurrentStep: 1, CurrentRole: model.RoleAssetAdmin, InitiatorID: initiator.ID})

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(assignee.ID, model.RoleEmployee), 10)
		if err != nil || len(pending) != 1 || pending[0].ID != "WF-R2-INVENTORY" {
			t.Fatalf("inventory assignee pending=%#v err=%v", pending, err)
		}
	})

	t.Run("normal/allowlisted_direct_business_assignees_reach_authorization", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 611, "business-owner", nil)
		assignee := createAIQueryUser(t, db, 612, "business-assignee", nil)
		workflows := []model.WorkflowInstance{
			{ID: "WF-R2-TRANSFER", BusinessType: model.BusinessTypeTransfer, CurrentStep: 1, TotalSteps: 1, CurrentRole: model.RoleFinance, FormData: model.FormData{"target_user_id": assignee.ID}},
			{ID: "WF-R2-GENERAL-ASSIGN", BusinessType: model.BusinessTypeGeneralAssign, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, FormData: model.FormData{"target_user_id": assignee.ID}},
			{ID: "WF-R2-ASSET-RECEIVE", BusinessType: model.BusinessTypeAssetReceive, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, FormData: model.FormData{"pending_user_id": assignee.ID}},
			{ID: "WF-R2-ADMIN-CHECKOUT", BusinessType: model.BusinessTypeAdminCheckout, CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, FormData: model.FormData{"target_user_id": assignee.ID}},
			{ID: "WF-R2-INTANGIBLE", BusinessType: model.BusinessTypeIntangibleAssign, CurrentStep: 2, CurrentRole: model.RoleFinance, FormData: model.FormData{"target_user_id": assignee.ID}},
		}
		for i := range workflows {
			workflows[i].AssetType = model.AssetTypeIT
			workflows[i].Status = model.WorkflowStatusPending
			workflows[i].InitiatorID = initiator.ID
		}
		if err := db.Create(&workflows).Error; err != nil {
			t.Fatal(err)
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(assignee.ID, model.RoleEmployee), 10)
		if err != nil || len(pending) != 2 || pending[0].ID != "WF-R2-ASSET-RECEIVE" || pending[1].ID != "WF-R2-TRANSFER" {
			t.Fatalf("direct business assignees pending=%#v err=%v", pending, err)
		}
	})

	t.Run("boundary/authorized_delegation_after_denied_batch_is_returned", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 621, "delegation-owner", nil)
		actor := createAIQueryUser(t, db, 622, "late-delegate", nil)
		newer := time.Date(2026, 9, 10, 10, 0, 0, 0, time.UTC)
		createDeniedBatch(t, db, "R2D", 200, initiator.ID, 0, newer, model.RoleEmployee)
		createWorkflow(t, db, model.WorkflowInstance{ID: "WF-R2-OLDER-DELEGATION", BusinessType: model.BusinessTypeITAssign,
			CurrentStep: 2, CurrentRole: model.RoleEmployee, InitiatorID: initiator.ID, CreatedAt: newer.Add(-time.Hour)})
		if err := db.Create(&model.WorkflowDelegation{WorkflowID: "WF-R2-OLDER-DELEGATION", StepNo: 2, Role: model.RoleEmployee, FromUserID: initiator.ID, ToUserID: actor.ID}).Error; err != nil {
			t.Fatal(err)
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(actor.ID, model.RoleEmployee), 1)
		if err != nil || len(pending) != 1 || pending[0].ID != "WF-R2-OLDER-DELEGATION" {
			t.Fatalf("late delegated pending=%#v err=%v", pending, err)
		}
	})

	t.Run("boundary/exact_limit_is_filled_by_explicit_handlers_after_denied_batch", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 631, "explicit-owner", nil)
		actor := createAIQueryUser(t, db, 632, "late-explicit", nil)
		newer := time.Date(2026, 9, 10, 11, 0, 0, 0, time.UTC)
		createDeniedBatch(t, db, "R2E", 200, initiator.ID, 0, newer, model.RoleEmployee)
		for i := 0; i < 3; i++ {
			id := fmt.Sprintf("WF-R2-OLDER-EXPLICIT-%d", i)
			createWorkflow(t, db, model.WorkflowInstance{ID: id, BusinessType: model.BusinessTypeITAssign, CurrentStep: 2,
				CurrentRole: model.RoleEmployee, InitiatorID: initiator.ID, CreatedAt: newer.Add(-time.Duration(i+1) * time.Hour)})
			if err := db.Create(&model.WorkflowStep{InstanceID: id, StepNo: 2, Role: model.RoleEmployee, HandlerID: &actor.ID}).Error; err != nil {
				t.Fatal(err)
			}
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(actor.ID, model.RoleEmployee), 2)
		if err != nil || len(pending) != 2 {
			t.Fatalf("exact-limit explicit pending=%#v err=%v", pending, err)
		}
	})

	t.Run("boundary/dynamic_assignment_after_denied_batch_is_returned", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 111, "late-inside")
		outside := createAIQueryDepartment(t, db, 112, "late-outside")
		initiator := createAIQueryUser(t, db, 641, "dynamic-owner", &outside.ID)
		actor := createAIQueryUser(t, db, 642, "late-dynamic", &inside.ID)
		if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: inside.ID, UserID: actor.ID, Role: model.RoleAssetAdmin}).Error; err != nil {
			t.Fatal(err)
		}
		newer := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
		createDeniedBatch(t, db, "R2A", 200, initiator.ID, outside.ID, newer, model.RoleAssetAdmin)
		createWorkflow(t, db, model.WorkflowInstance{ID: "WF-R2-OLDER-DYNAMIC", BusinessType: model.BusinessTypeRepair,
			CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, InitiatorID: initiator.ID,
			FormData: model.FormData{"department_id": inside.ID}, CreatedAt: newer.Add(-time.Hour)})

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(actor.ID, model.RoleAssetAdmin), 1)
		if err != nil || len(pending) != 1 || pending[0].ID != "WF-R2-OLDER-DYNAMIC" {
			t.Fatalf("late dynamic pending=%#v err=%v", pending, err)
		}
	})

	t.Run("boundary/exhaustion_after_multiple_denied_batches_returns_empty", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		department := createAIQueryDepartment(t, db, 121, "exhausted")
		initiator := createAIQueryUser(t, db, 651, "exhausted-owner", &department.ID)
		actor := createAIQueryUser(t, db, 652, "exhausted-actor", nil)
		createDeniedBatch(t, db, "R2X", 201, initiator.ID, department.ID, time.Date(2026, 9, 10, 13, 0, 0, 0, time.UTC), model.RoleAssetAdmin)
		workflowQueries := 0
		if err := db.Callback().Query().After("gorm:query").Register("test:r2-exhaustion-pages", func(tx *gorm.DB) {
			if tx.Statement.Table == "workflow_instances" {
				workflowQueries++
			}
		}); err != nil {
			t.Fatal(err)
		}

		pending, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(actor.ID, model.RoleAssetAdmin), 1)
		if err != nil || len(pending) != 0 || workflowQueries != 2 {
			t.Fatalf("exhausted pending=%#v err=%v workflow_queries=%d, want empty/2", pending, err, workflowQueries)
		}
	})

	t.Run("error/mixed_role_location_assignment_suppresses_department_fallback", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		department := createAIQueryDepartment(t, db, 131, "mixed-location")
		initiator := createAIQueryUser(t, db, 661, "mixed-owner", &department.ID)
		actor := createAIQueryUser(t, db, 662, "mixed-department-admin", &department.ID)
		locationUser := createAIQueryUser(t, db, 663, "mixed-location-engineer", nil)
		if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: department.ID, UserID: actor.ID, Role: model.RoleAssetAdmin}).Error; err != nil {
			t.Fatal(err)
		}
		locations, _ := json.Marshal([]model.PersonnelStorageLocation{{Name: "HQ", Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{model.RoleITEngineer: {locationUser.ID}}}})
		if err := db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(locations)}).Error; err != nil {
			t.Fatal(err)
		}
		createWorkflow(t, db, model.WorkflowInstance{ID: "WF-R2-MIXED-LOCATION", BusinessType: model.BusinessTypeRepair,
			CurrentStep: 2, CurrentRole: model.RoleAssetAdmin, InitiatorID: initiator.ID,
			FormData: model.FormData{"department_id": department.ID, "location": "HQ"}})

		_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(ctx, aiQueryActor(actor.ID, model.RoleAssetAdmin), "WF-R2-MIXED-LOCATION")
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/duplicate_and_empty_location_assignments_still_suppress_department_fallback", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		department := createAIQueryDepartment(t, db, 141, "duplicate-location")
		initiator := createAIQueryUser(t, db, 671, "duplicate-owner", &department.ID)
		actor := createAIQueryUser(t, db, 672, "duplicate-it", &department.ID)
		other := createAIQueryUser(t, db, 673, "duplicate-other", nil)
		if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: department.ID, UserID: actor.ID}).Error; err != nil {
			t.Fatal(err)
		}
		locations, _ := json.Marshal([]model.PersonnelStorageLocation{{Name: "HQ", Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{model.RoleITEngineer: {}, model.RoleAssetAdmin: {other.ID, other.ID}}}})
		if err := db.Create(&model.AppSetting{Key: model.PersonnelStorageLocationSettingKey, Value: string(locations)}).Error; err != nil {
			t.Fatal(err)
		}
		createWorkflow(t, db, model.WorkflowInstance{ID: "WF-R2-DUPLICATE-LOCATION", BusinessType: model.BusinessTypeRepair,
			CurrentStep: 2, CurrentRole: model.RoleITEngineer, InitiatorID: initiator.ID,
			FormData: model.FormData{"department_id": department.ID, "location": "HQ"}})

		_, err := (&AIWorkflowQueryService{DB: db}).GetMyWorkflowDetail(ctx, aiQueryActor(actor.ID, model.RoleITEngineer), "WF-R2-DUPLICATE-LOCATION")
		requireAIQueryError(t, err, AIErrorCodeForbidden)
	})

	t.Run("error/hard_scan_bound_returns_safe_dependency_error", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		department := createAIQueryDepartment(t, db, 151, "hard-bound")
		initiator := createAIQueryUser(t, db, 681, "hard-bound-owner", &department.ID)
		actor := createAIQueryUser(t, db, 682, "hard-bound-actor", nil)
		createDeniedBatch(t, db, "R2B", 1001, initiator.ID, department.ID, time.Date(2026, 9, 10, 14, 0, 0, 0, time.UTC), model.RoleAssetAdmin)

		_, err := (&AIWorkflowQueryService{DB: db}).ListMyPending(ctx, aiQueryActor(actor.ID, model.RoleAssetAdmin), 1)
		aiErr := requireAIQueryError(t, err, AIErrorCodeDependencyBadGateway)
		encoded, marshalErr := json.Marshal(aiErr)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		if strings.Contains(strings.ToLower(string(encoded)), "scan") || strings.Contains(strings.ToLower(string(encoded)), "database") {
			t.Fatalf("hard-bound error leaked internals: %s", encoded)
		}
	})
}

func TestAIWorkflowQueryFixRoundThree(t *testing.T) {
	ctx := context.Background()
	baseCreatedAt := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)

	type probeResult struct {
		pending         []SafeWorkflowSummary
		err             error
		probeSQL        string
		workflowQueries int
	}
	runProbe := func(t *testing.T, count int, duplicateCreatedAt bool, probeError error) probeResult {
		t.Helper()
		db := openAIQueryTestDB(t)
		initiator := createAIQueryUser(t, db, 701, "r3-owner", nil)
		actor := createAIQueryUser(t, db, 702, "r3-actor", nil)
		workflows := make([]model.WorkflowInstance, 0, count)
		for i := 0; i < count; i++ {
			createdAt := baseCreatedAt.Add(-time.Duration(i) * time.Second)
			if duplicateCreatedAt {
				createdAt = baseCreatedAt
			}
			workflows = append(workflows, model.WorkflowInstance{
				ID:           fmt.Sprintf("R3-%04d", i),
				BusinessType: model.BusinessTypeRepair,
				AssetType:    model.AssetTypeIT,
				CurrentStep:  2,
				CurrentRole:  model.RoleAssetAdmin,
				TotalSteps:   2,
				Status:       model.WorkflowStatusPending,
				InitiatorID:  initiator.ID,
				FormData:     model.FormData{"department_id": int64(9999)},
				CreatedAt:    createdAt,
			})
		}
		if err := db.Create(&workflows).Error; err != nil {
			t.Fatalf("create probe workflows: %v", err)
		}

		result := probeResult{}
		if err := db.Callback().Query().After("gorm:query").Register("test:r3-probe", func(tx *gorm.DB) {
			if tx.Statement.Table != "workflow_instances" {
				return
			}
			result.workflowQueries++
			if result.workflowQueries != 6 {
				return
			}
			result.probeSQL = tx.Dialector.Explain(tx.Statement.SQL.String(), tx.Statement.Vars...)
			if probeError != nil {
				_ = tx.AddError(probeError)
			}
		}); err != nil {
			t.Fatalf("register probe callback: %v", err)
		}

		result.pending, result.err = (&AIWorkflowQueryService{DB: db}).ListMyPending(
			ctx,
			aiQueryActor(actor.ID, model.RoleAssetAdmin),
			1,
		)
		return result
	}
	assertBoundedProbeSQL := func(t *testing.T, sql string) {
		t.Helper()
		normalized := strings.ToUpper(strings.NewReplacer("`", "", "\"", "").Replace(sql))
		if sql == "" {
			t.Fatal("post-cap probe SQL was not observed")
		}
		if strings.Contains(normalized, "COUNT(") {
			t.Fatalf("post-cap probe used an aggregate COUNT instead of bounded existence lookup: %s", sql)
		}
		if !strings.Contains(normalized, "SELECT ID FROM WORKFLOW_INSTANCES") {
			t.Fatalf("post-cap probe did not select only the workflow ID: %s", sql)
		}
		if !strings.Contains(normalized, "LIMIT 1") {
			t.Fatalf("post-cap probe was not bounded by LIMIT 1: %s", sql)
		}
	}
	assertSafeDependencyError := func(t *testing.T, err error, code string) {
		t.Helper()
		aiErr := requireAIQueryError(t, err, code)
		encoded, marshalErr := json.Marshal(aiErr)
		if marshalErr != nil {
			t.Fatalf("marshal AI error: %v", marshalErr)
		}
		for _, forbidden := range []string{"database", "deadline", "forced probe", "scan limit"} {
			if strings.Contains(strings.ToLower(string(encoded)), forbidden) {
				t.Fatalf("dependency error leaked %q: %s", forbidden, encoded)
			}
		}
	}

	t.Run("normal/no_remainder_returns_empty_with_bounded_probe", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan, false, nil)
		if result.err != nil || len(result.pending) != 0 {
			t.Fatalf("pending=%#v err=%v, want empty result", result.pending, result.err)
		}
		assertBoundedProbeSQL(t, result.probeSQL)
	})

	t.Run("normal/one_remainder_returns_safe_scan_bound_error", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan+1, false, nil)
		assertSafeDependencyError(t, result.err, AIErrorCodeDependencyBadGateway)
		assertBoundedProbeSQL(t, result.probeSQL)
	})

	t.Run("boundary/many_remainders_are_detected_by_one_row_probe", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan+7, false, nil)
		assertSafeDependencyError(t, result.err, AIErrorCodeDependencyBadGateway)
		assertBoundedProbeSQL(t, result.probeSQL)
	})

	t.Run("boundary/exact_scan_cap_is_not_reported_as_overflow", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan, true, nil)
		if result.err != nil || len(result.pending) != 0 {
			t.Fatalf("pending=%#v err=%v, want empty result at exact cap", result.pending, result.err)
		}
		if result.workflowQueries != 6 {
			t.Fatalf("workflow queries=%d, want five pages plus one probe", result.workflowQueries)
		}
		assertBoundedProbeSQL(t, result.probeSQL)
	})

	t.Run("boundary/duplicate_timestamps_use_id_tiebreaker_for_probe", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan+1, true, nil)
		assertSafeDependencyError(t, result.err, AIErrorCodeDependencyBadGateway)
		assertBoundedProbeSQL(t, result.probeSQL)
		normalized := strings.ToUpper(strings.NewReplacer("`", "", "\"", "").Replace(result.probeSQL))
		if !strings.Contains(normalized, "CREATED_AT =") || !strings.Contains(normalized, "ID >") {
			t.Fatalf("probe SQL lost keyset ID tiebreaker: %s", result.probeSQL)
		}
	})

	t.Run("error/record_not_found_probe_means_no_remainder", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan+1, false, gorm.ErrRecordNotFound)
		if result.err != nil || len(result.pending) != 0 {
			t.Fatalf("pending=%#v err=%v, want record-not-found treated as exhaustion", result.pending, result.err)
		}
		assertBoundedProbeSQL(t, result.probeSQL)
	})

	t.Run("error/database_probe_failure_maps_to_safe_bad_gateway", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan+1, false, errors.New("forced probe database failure"))
		assertSafeDependencyError(t, result.err, AIErrorCodeDependencyBadGateway)
		assertBoundedProbeSQL(t, result.probeSQL)
	})

	t.Run("error/deadline_probe_failure_maps_to_safe_timeout", func(t *testing.T) {
		result := runProbe(t, maxAIWorkflowTotalScan+1, false, context.DeadlineExceeded)
		assertSafeDependencyError(t, result.err, AIErrorCodeDependencyTimeout)
		assertBoundedProbeSQL(t, result.probeSQL)
	})
}
