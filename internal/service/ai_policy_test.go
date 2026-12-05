package service

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAIPolicyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ai-policy.db")), &gorm.Config{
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
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ITAsset{},
	); err != nil {
		t.Fatalf("migrate actor fixtures: %v", err)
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

func createAIPolicyDepartment(t *testing.T, db *gorm.DB, id int64, parentID *int64) model.Department {
	t.Helper()
	department := model.Department{ID: id, Name: "department-" + string(rune('A'+id)), Code: "D" + string(rune('0'+id)), ParentID: parentID}
	if err := db.Create(&department).Error; err != nil {
		t.Fatalf("create department %d: %v", id, err)
	}
	return department
}

func createAIPolicyUser(t *testing.T, db *gorm.DB, id int64, role, status string, departmentID *int64) model.User {
	t.Helper()
	user := model.User{ID: id, Username: "actor-user-" + string(rune('A'+id)), Role: role, Status: status, DepartmentID: departmentID}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user %d: %v", id, err)
	}
	return user
}

func assertAIError(t *testing.T, err error, code string, status int) {
	t.Helper()
	var aiErr *AIError
	if !errors.As(err, &aiErr) {
		t.Fatalf("error %T = %v, want *AIError", err, err)
	}
	if aiErr.Code != code || aiErr.HTTPStatus != status {
		t.Fatalf("AI error = %#v, want code %q status %d", aiErr, code, status)
	}
}

func aiToolWithPermission(permission string) model.AIToolVersion {
	return model.AIToolVersion{
		ImplementationKey:   "test.tool",
		RequiredPermissions: `["` + permission + `"]`,
		ParameterPolicy:     `{"allowed":[]}`,
		OutputPolicy:        `{"allow":[]}`,
	}
}

func TestActorResolver(t *testing.T) {
	t.Run("normal/active_employee_resolves_employee_role_and_own_department", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		department := createAIPolicyDepartment(t, db, 1, nil)
		user := createAIPolicyUser(t, db, 11, model.RoleEmployee, model.UserStatusActive, &department.ID)

		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 91, "request-1", "192.0.2.1", "test-agent")
		if err != nil {
			t.Fatalf("resolve actor: %v", err)
		}
		if !reflect.DeepEqual(actor.EffectiveRoles, []string{model.RoleEmployee}) || !reflect.DeepEqual(actor.DepartmentScopes, []int64{department.ID}) {
			t.Fatalf("resolved roles/scopes = %v/%v", actor.EffectiveRoles, actor.DepartmentScopes)
		}
		if actor.UserID != user.ID || actor.SessionID != 91 || actor.RequestID != "request-1" || actor.ClientIP != "192.0.2.1" || actor.UserAgent != "test-agent" || actor.AuthenticatedAt.IsZero() {
			t.Fatalf("resolved actor metadata = %#v", actor)
		}
	})

	t.Run("normal/it_engineer_resolves_assigned_department_descendants_and_locations", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		root := createAIPolicyDepartment(t, db, 1, nil)
		child := createAIPolicyDepartment(t, db, 2, &root.ID)
		leaf := createAIPolicyDepartment(t, db, 3, &child.ID)
		_ = createAIPolicyDepartment(t, db, 4, nil)
		user := createAIPolicyUser(t, db, 12, model.RoleEmployee, model.UserStatusActive, nil)
		if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: root.ID, UserID: user.ID}).Error; err != nil {
			t.Fatalf("assign IT engineer: %v", err)
		}
		if err := model.SavePersonnelStorageLocations([]model.PersonnelStorageLocation{
			{Name: "HQ", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {user.ID}}},
			{Name: "HQ-Lab", ParentName: "HQ", Source: model.StorageLocationSourceManual},
		}); err != nil {
			t.Fatalf("save location assignment: %v", err)
		}

		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 92, "request-2", "", "")
		if err != nil {
			t.Fatalf("resolve IT actor: %v", err)
		}
		if !reflect.DeepEqual(actor.EffectiveRoles, []string{model.RoleEmployee, model.RoleITEngineer}) {
			t.Fatalf("roles = %v", actor.EffectiveRoles)
		}
		if !reflect.DeepEqual(actor.DepartmentScopes, []int64{root.ID, child.ID, leaf.ID}) {
			t.Fatalf("department scopes = %v", actor.DepartmentScopes)
		}
		if len(actor.LocationScopes) != 2 || actor.LocationScopes[0].Name != "HQ" || actor.LocationScopes[1].Name != "HQ-Lab" || !actor.LocationScopes[1].Inherited {
			t.Fatalf("location scopes = %#v", actor.LocationScopes)
		}
	})

	t.Run("normal/admin_has_global_scopes_but_gateway_still_requires_domain_validation", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		user := createAIPolicyUser(t, db, 13, model.RoleAdmin, model.UserStatusActive, nil)
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 93, "request-3", "", "")
		if err != nil {
			t.Fatalf("resolve admin: %v", err)
		}
		if !actor.GlobalDepartmentScope || !actor.GlobalLocationScope {
			t.Fatalf("admin global scope flags = %v/%v", actor.GlobalDepartmentScope, actor.GlobalLocationScope)
		}
		decision := (&AIPolicyEngine{}).AuthorizeTool(actor, aiToolWithPermission("workflow.handle"))
		if !decision.Allowed || !strings.Contains(strings.ToLower(decision.Reason), "domain") {
			t.Fatalf("workflow decision = %#v, want gateway admission with domain validation", decision)
		}
		unknown := (&AIPolicyEngine{}).AuthorizeTool(actor, aiToolWithPermission("asset.business.override"))
		if unknown.Allowed {
			t.Fatalf("admin global scope bypassed unknown permission: %#v", unknown)
		}
	})

	t.Run("boundary/duplicate_roles_and_scopes_are_sorted_and_deduplicated", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		root := createAIPolicyDepartment(t, db, 1, nil)
		child := createAIPolicyDepartment(t, db, 2, &root.ID)
		user := createAIPolicyUser(t, db, 14, model.RoleEmployee, model.UserStatusActive, &child.ID)
		for _, assignment := range []model.DepartmentRoleAssignment{
			{DepartmentID: root.ID, UserID: user.ID, Role: model.RoleAssetAdmin},
			{DepartmentID: child.ID, UserID: user.ID, Role: model.RoleAssetAdmin},
		} {
			if err := db.Create(&assignment).Error; err != nil {
				t.Fatalf("create department role: %v", err)
			}
		}
		for _, departmentID := range []int64{root.ID, child.ID} {
			if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: departmentID, UserID: user.ID}).Error; err != nil {
				t.Fatalf("create IT assignment: %v", err)
			}
		}
		if err := model.SavePersonnelStorageLocations([]model.PersonnelStorageLocation{
			{Name: "B-Site", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {user.ID}, model.RoleITEngineer: {user.ID}}},
			{Name: "A-Site", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {user.ID}}},
		}); err != nil {
			t.Fatalf("save duplicate location roles: %v", err)
		}

		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 94, "request-4", "", "")
		if err != nil {
			t.Fatalf("resolve duplicate assignments: %v", err)
		}
		if !reflect.DeepEqual(actor.EffectiveRoles, []string{model.RoleAssetAdmin, model.RoleEmployee, model.RoleITEngineer}) {
			t.Fatalf("deduplicated roles = %v", actor.EffectiveRoles)
		}
		if !reflect.DeepEqual(actor.DepartmentScopes, []int64{root.ID, child.ID}) {
			t.Fatalf("deduplicated department scopes = %v", actor.DepartmentScopes)
		}
		if len(actor.LocationScopes) != 2 || actor.LocationScopes[0].Name != "A-Site" || actor.LocationScopes[1].Name != "B-Site" {
			t.Fatalf("deduplicated location scopes = %#v", actor.LocationScopes)
		}
	})

	t.Run("boundary/user_without_department_has_employee_role_and_empty_scopes", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		user := createAIPolicyUser(t, db, 15, model.RoleEmployee, model.UserStatusActive, nil)
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 95, "request-5", "", "")
		if err != nil {
			t.Fatalf("resolve departmentless actor: %v", err)
		}
		if !reflect.DeepEqual(actor.EffectiveRoles, []string{model.RoleEmployee}) || len(actor.DepartmentScopes) != 0 || len(actor.LocationScopes) != 0 {
			t.Fatalf("departmentless actor = %#v", actor)
		}
	})

	t.Run("error/zero_user_id_is_rejected", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		_, err := NewDatabaseActorResolver(db).Resolve(context.Background(), 0, 96, "request-6", "", "")
		assertAIError(t, err, AIErrorCodeUnauthenticated, 401)
	})

	t.Run("error/missing_or_soft_deleted_user_is_rejected", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		resolver := NewDatabaseActorResolver(db)
		if _, err := resolver.Resolve(context.Background(), 999, 97, "request-7", "", ""); err == nil {
			t.Fatal("missing user resolved")
		} else {
			assertAIError(t, err, AIErrorCodeUnauthenticated, 401)
		}
		deleted := createAIPolicyUser(t, db, 16, model.RoleEmployee, model.UserStatusActive, nil)
		if err := db.Delete(&deleted).Error; err != nil {
			t.Fatalf("soft delete user: %v", err)
		}
		if _, err := resolver.Resolve(context.Background(), deleted.ID, 97, "request-7", "", ""); err == nil {
			t.Fatal("soft-deleted user resolved")
		} else {
			assertAIError(t, err, AIErrorCodeUnauthenticated, 401)
		}
	})

	t.Run("error/inactive_user_is_rejected", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		user := createAIPolicyUser(t, db, 17, model.RoleEmployee, model.UserStatusInactive, nil)
		_, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 98, "request-8", "", "")
		assertAIError(t, err, AIErrorCodeUnauthenticated, 401)
	})

	t.Run("error/caller_metadata_cannot_supply_roles_or_scopes", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		department := createAIPolicyDepartment(t, db, 1, nil)
		user := createAIPolicyUser(t, db, 18, model.RoleEmployee, model.UserStatusActive, &department.ID)
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 99, `{"roles":["admin"]}`, `{"department_scopes":[999]}`, `{"location_scopes":["all"]}`)
		if err != nil {
			t.Fatalf("resolve actor with untrusted metadata: %v", err)
		}
		if !reflect.DeepEqual(actor.EffectiveRoles, []string{model.RoleEmployee}) || !reflect.DeepEqual(actor.DepartmentScopes, []int64{department.ID}) || len(actor.LocationScopes) != 0 || actor.GlobalDepartmentScope || actor.GlobalLocationScope {
			t.Fatalf("caller metadata granted authority: %#v", actor)
		}
	})
}

func TestAIPolicy(t *testing.T) {
	t.Run("normal/coarse_permissions_follow_actor_roles_and_assignment_setting", func(t *testing.T) {
		_ = openAIPolicyTestDB(t)
		actor := ActorContext{UserID: 21, SessionID: 31, EffectiveRoles: []string{model.RoleEmployee}, AuthenticatedAt: time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)}
		policy := &AIPolicyEngine{}
		for _, permission := range []string{"asset.self.read", "asset.return.self", "workflow.self.read", "workflow.handle"} {
			if decision := policy.AuthorizeTool(actor, aiToolWithPermission(permission)); !decision.Allowed {
				t.Fatalf("permission %q denied: %#v", permission, decision)
			}
		}
		if decision := policy.AuthorizeTool(actor, aiToolWithPermission("asset.scope.read")); decision.Allowed {
			t.Fatalf("employee received scoped asset permission: %#v", decision)
		}
		if decision := policy.AuthorizeTool(actor, aiToolWithPermission("asset.assign")); decision.Allowed {
			t.Fatalf("employee received default assignment permission: %#v", decision)
		}
		if err := model.SetSettingValue("permission.assign_roles", `["employee"]`); err != nil {
			t.Fatalf("set assignment roles: %v", err)
		}
		if decision := policy.AuthorizeTool(actor, aiToolWithPermission("asset.assign")); !decision.Allowed {
			t.Fatalf("configured employee assignment permission denied: %#v", decision)
		}
	})

	t.Run("boundary/parameter_allowlist_returns_only_independent_copy", func(t *testing.T) {
		tool := aiToolWithPermission("asset.self.read")
		tool.ParameterPolicy = `{"allowed":["asset_ref","limit"],"required":["asset_ref"]}`
		raw := map[string]any{"asset_ref": "A-1", "limit": float64(10)}
		normalized, err := (&AIPolicyEngine{}).ValidateParameters(tool, raw)
		if err != nil {
			t.Fatalf("validate allowed parameters: %v", err)
		}
		if !reflect.DeepEqual(normalized, raw) {
			t.Fatalf("normalized parameters = %#v, want %#v", normalized, raw)
		}
		normalized["asset_ref"] = "changed"
		if raw["asset_ref"] != "A-1" {
			t.Fatalf("validation returned caller-owned map: %#v", raw)
		}
	})

	t.Run("error/identity_scope_network_and_sql_parameters_are_structurally_rejected", func(t *testing.T) {
		forbidden := []string{"user_id", "requester_id", "roles", "department_scopes", "location_scopes", "endpoint", "url", "headers", "authorization", "sql"}
		for _, key := range forbidden {
			t.Run(key, func(t *testing.T) {
				tool := aiToolWithPermission("asset.self.read")
				tool.ParameterPolicy = `{"allowed":["` + key + `"]}`
				_, err := (&AIPolicyEngine{}).ValidateParameters(tool, map[string]any{key: "attacker-controlled"})
				assertAIError(t, err, AIErrorCodeInvalidArgument, 422)
			})
		}
	})

	t.Run("error/unknown_or_missing_parameter_fields_are_rejected", func(t *testing.T) {
		tool := aiToolWithPermission("asset.self.read")
		tool.ParameterPolicy = `{"allowed":["asset_ref"],"required":["asset_ref"]}`
		if _, err := (&AIPolicyEngine{}).ValidateParameters(tool, map[string]any{"unexpected": "A-1"}); err == nil {
			t.Fatal("unknown parameter was accepted")
		} else {
			assertAIError(t, err, AIErrorCodeInvalidArgument, 422)
		}
		if _, err := (&AIPolicyEngine{}).ValidateParameters(tool, map[string]any{}); err == nil {
			t.Fatal("missing required parameter was accepted")
		} else {
			assertAIError(t, err, AIErrorCodeClarification, 422)
		}
	})
}

func TestAIOutputFilter(t *testing.T) {
	t.Run("boundary/keeps_reviewed_asset_fields_and_caps_list_length", func(t *testing.T) {
		payload := []map[string]any{
			{"asset_no": "A-1", "name": "Laptop", "cpu": "M4", "purchase_price": 9999},
			{"asset_no": "A-2", "name": "Display", "cpu": "", "purchase_price": 1999},
			{"asset_no": "A-3", "name": "Server", "cpu": "Xeon", "purchase_price": 29999},
		}
		filtered, err := FilterToolOutput("asset.my.detail", `{"allow":["asset_no","name","cpu"],"max_items":2}`, payload)
		if err != nil {
			t.Fatalf("filter output: %v", err)
		}
		want := []map[string]any{
			{"asset_no": "A-1", "name": "Laptop", "cpu": "M4"},
			{"asset_no": "A-2", "name": "Display", "cpu": ""},
		}
		if !reflect.DeepEqual(filtered, want) {
			t.Fatalf("filtered output = %#v, want %#v", filtered, want)
		}
	})

	t.Run("error/unknown_output_field_or_malformed_json_is_rejected", func(t *testing.T) {
		for name, policy := range map[string]string{
			"unknown_field":  `{"allow":["purchase_price"]}`,
			"unknown_option": `{"allow":["asset_no"],"passthrough":true}`,
			"malformed_json": `{"allow":[`,
		} {
			t.Run(name, func(t *testing.T) {
				_, err := FilterToolOutput("asset.my.detail", policy, map[string]any{"asset_no": "A-1"})
				assertAIError(t, err, AIErrorCodeInvalidArgument, 422)
			})
		}
	})
}

func TestAIOutputFilterFixRoundOne(t *testing.T) {
	t.Run("boundary/list_output_requires_positive_max_items", func(t *testing.T) {
		for _, policy := range []string{`{"allow":["asset_no"]}`, `{"allow":["asset_no"],"max_items":0}`} {
			if _, err := FilterToolOutput("asset.my.detail", policy, []map[string]any{{"asset_no": "A-1"}}); err == nil {
				t.Fatalf("list policy %s accepted without a positive cap", policy)
			}
		}
	})

	t.Run("normal/gpu_is_a_reviewed_configuration_field", func(t *testing.T) {
		filtered, err := FilterToolOutput("asset.my.detail", `{"allow":["asset_no","gpu"],"max_items":1}`, []map[string]any{{"asset_no": "A-1", "gpu": "M4 Max", "secret": "no"}})
		if err != nil {
			t.Fatalf("filter gpu output: %v", err)
		}
		if !reflect.DeepEqual(filtered, []map[string]any{{"asset_no": "A-1", "gpu": "M4 Max"}}) {
			t.Fatalf("filtered gpu output = %#v", filtered)
		}
	})

	t.Run("error/nested_objects_cannot_leak_unreviewed_fields", func(t *testing.T) {
		payload := map[string]any{"asset_no": "A-1", "gpu": map[string]any{"model": "M4", "serial": "secret"}}
		if _, err := FilterToolOutput("asset.my.detail", `{"allow":["asset_no","gpu"],"max_items":1}`, payload); err == nil {
			t.Fatal("nested object output was accepted")
		}
	})
}

func TestAIErrorSerialization(t *testing.T) {
	err := NewDependencyBadGatewayAIError(errors.New("postgres password=secret"))
	encoded, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatalf("marshal AI error: %v", marshalErr)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatalf("unmarshal AI error: %v", err)
	}
	if !reflect.DeepEqual(payload, map[string]any{"Code": AIErrorCodeDependencyBadGateway, "PublicMessage": "所需服务暂时不可用，请稍后再试。"}) {
		t.Fatalf("public error JSON = %#v", payload)
	}
}

func TestAIPolicyFixRoundOne(t *testing.T) {
	t.Run("error/reserved_keys_are_rejected_at_any_depth", func(t *testing.T) {
		tool := aiToolWithPermission("asset.self.read")
		tool.ParameterPolicy = `{"allowed":["filters","method","responsible_user_id"]}`
		for _, raw := range []map[string]any{
			{"method": "POST"},
			{"filters": map[string]any{"credentials": "secret"}},
			{"filters": []any{map[string]any{"responsible_user_id": 7}}},
		} {
			if _, err := (&AIPolicyEngine{}).ValidateParameters(tool, raw); err == nil {
				t.Fatalf("reserved parameter accepted: %#v", raw)
			}
		}
	})

	t.Run("normal/configured_scoped_it_engineer_requires_current_department_assignment", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		department := createAIPolicyDepartment(t, db, 1, nil)
		assigned := createAIPolicyUser(t, db, 31, model.RoleEmployee, model.UserStatusActive, &department.ID)
		unassigned := createAIPolicyUser(t, db, 32, model.RoleITEngineer, model.UserStatusActive, &department.ID)
		if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: department.ID, UserID: assigned.ID}).Error; err != nil {
			t.Fatalf("assign scoped IT engineer: %v", err)
		}
		if err := model.SetSettingValue("permission.assign_roles", `["scoped_it_engineer"]`); err != nil {
			t.Fatalf("configure scoped IT role: %v", err)
		}
		policy := &AIPolicyEngine{}
		assignedActor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), assigned.ID, 1, "", "", "")
		if err != nil {
			t.Fatalf("resolve assigned actor: %v", err)
		}
		unassignedActor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), unassigned.ID, 2, "", "", "")
		if err != nil {
			t.Fatalf("resolve unassigned actor: %v", err)
		}
		if !policy.AuthorizeTool(assignedActor, aiToolWithPermission("asset.assign")).Allowed || policy.AuthorizeTool(unassignedActor, aiToolWithPermission("asset.assign")).Allowed {
			t.Fatal("scoped IT assignment policy did not distinguish current database assignment")
		}
	})
}

func TestActorResolverUsesSuppliedDatabase(t *testing.T) {
	db := openAIPolicyTestDB(t)
	department := createAIPolicyDepartment(t, db, 1, nil)
	user := createAIPolicyUser(t, db, 41, model.RoleEmployee, model.UserStatusActive, &department.ID)
	other, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "other.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open other database: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := other.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if autoMigrateErr := other.AutoMigrate(&model.AppSetting{}, &model.User{}); autoMigrateErr != nil {
		t.Fatalf("migrate other database: %v", autoMigrateErr)
	}
	model.DB = other
	actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
	if err != nil {
		t.Fatalf("resolver used global model database: %v", err)
	}
	if !reflect.DeepEqual(actor.DepartmentScopes, []int64{department.ID}) {
		t.Fatalf("resolver scopes = %v", actor.DepartmentScopes)
	}
}

func TestActorResolverRejectsLocationScopeLoadFailure(t *testing.T) {
	db := openAIPolicyTestDB(t)
	user := createAIPolicyUser(t, db, 51, model.RoleEmployee, model.UserStatusActive, nil)
	if err := model.SetSettingValue(model.PersonnelStorageLocationSettingKey, `{malformed`); err != nil {
		t.Fatalf("save malformed location setting: %v", err)
	}
	_, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
	assertAIError(t, err, AIErrorCodeDependencyBadGateway, 502)
}

func TestActorResolverFixRoundTwoScopedITAssignments(t *testing.T) {
	t.Run("normal/home_department_assignment_sets_scoped_flag", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		home := createAIPolicyDepartment(t, db, 61, nil)
		user := createAIPolicyUser(t, db, 61, model.RoleEmployee, model.UserStatusActive, &home.ID)
		if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: home.ID, UserID: user.ID}).Error; err != nil {
			t.Fatal(err)
		}
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
		if err != nil || !actor.ScopedITEngineer {
			t.Fatalf("home assignment actor=%#v err=%v", actor, err)
		}
	})
	t.Run("normal/cross_department_assignment_sets_scoped_flag", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		home := createAIPolicyDepartment(t, db, 62, nil)
		other := createAIPolicyDepartment(t, db, 63, nil)
		user := createAIPolicyUser(t, db, 62, model.RoleEmployee, model.UserStatusActive, &home.ID)
		if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: other.ID, UserID: user.ID}).Error; err != nil {
			t.Fatal(err)
		}
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
		if err != nil || !actor.ScopedITEngineer {
			t.Fatalf("cross assignment actor=%#v err=%v", actor, err)
		}
	})
	t.Run("boundary/admin_assignment_retains_scoped_flag", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		department := createAIPolicyDepartment(t, db, 64, nil)
		user := createAIPolicyUser(t, db, 64, model.RoleAdmin, model.UserStatusActive, nil)
		if err := db.Create(&model.DepartmentITEngineerAssignment{DepartmentID: department.ID, UserID: user.ID}).Error; err != nil {
			t.Fatal(err)
		}
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
		if err != nil || !actor.ScopedITEngineer || !actor.GlobalDepartmentScope {
			t.Fatalf("admin actor=%#v err=%v", actor, err)
		}
	})
	t.Run("boundary/admin_without_assignment_is_not_scoped", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		user := createAIPolicyUser(t, db, 65, model.RoleAdmin, model.UserStatusActive, nil)
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
		if err != nil || actor.ScopedITEngineer {
			t.Fatalf("unassigned admin actor=%#v err=%v", actor, err)
		}
	})
	t.Run("boundary/ordinary_it_role_is_not_scoped", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		user := createAIPolicyUser(t, db, 66, model.RoleITEngineer, model.UserStatusActive, nil)
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
		if err != nil || actor.ScopedITEngineer {
			t.Fatalf("ordinary IT actor=%#v err=%v", actor, err)
		}
	})
	t.Run("boundary/multiple_assignments_remain_scoped", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		one := createAIPolicyDepartment(t, db, 67, nil)
		two := createAIPolicyDepartment(t, db, 68, nil)
		user := createAIPolicyUser(t, db, 67, model.RoleEmployee, model.UserStatusActive, nil)
		if err := db.Create([]model.DepartmentITEngineerAssignment{{DepartmentID: one.ID, UserID: user.ID}, {DepartmentID: two.ID, UserID: user.ID}}).Error; err != nil {
			t.Fatal(err)
		}
		actor, err := NewDatabaseActorResolver(db).Resolve(context.Background(), user.ID, 1, "", "", "")
		if err != nil || !actor.ScopedITEngineer {
			t.Fatalf("multi assignment actor=%#v err=%v", actor, err)
		}
	})
	t.Run("error/missing_user_is_rejected_in_transaction", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		_, err := NewDatabaseActorResolver(db).Resolve(context.Background(), 9999, 1, "", "", "")
		assertAIError(t, err, AIErrorCodeUnauthenticated, 401)
	})
	t.Run("error/context_cancelled_query_is_dependency_error", func(t *testing.T) {
		db := openAIPolicyTestDB(t)
		user := createAIPolicyUser(t, db, 68, model.RoleEmployee, model.UserStatusActive, nil)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := NewDatabaseActorResolver(db).Resolve(ctx, user.ID, 1, "", "", "")
		assertAIError(t, err, AIErrorCodeDependencyBadGateway, 502)
	})
}
