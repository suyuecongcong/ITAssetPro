package middleware

import (
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestBuildUserRolesIncludesStorageLocationRoles(t *testing.T) {
	previousDB := model.DB

	dbPath := filepath.Join(t.TempDir(), "middleware-roles.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	model.DB = db
	if err := db.AutoMigrate(
		&model.AppSetting{},
		&model.Department{},
		&model.DepartmentITEngineerAssignment{},
		&model.DepartmentRoleAssignment{},
		&model.ITAsset{},
		&model.User{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	user := model.User{
		ID:       42,
		Username: "location-role-user",
		Role:     model.RoleEmployee,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "总部-库房A",
			Source: model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {user.ID},
			},
		},
	}); err != nil {
		t.Fatalf("save storage location roles: %v", err)
	}

	roles := buildUserRoles(&user)
	if !containsRoleValue(roles, model.RoleAssetAdmin) {
		t.Fatalf("expected location-assigned role %q in %v", model.RoleAssetAdmin, roles)
	}
	if !containsRoleValue(roles, model.RoleEmployee) {
		t.Fatalf("expected baseline employee role in %v", roles)
	}
}

func TestResolveRolesForAuthenticationFailsClosed(t *testing.T) {
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "roles-failure.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	model.DB = db
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	_, err = resolveRolesForAuthentication(&model.User{ID: 99, Role: model.RoleEmployee})
	if !errors.Is(err, errRoleResolutionFailed) {
		t.Fatalf("role resolution error = %v, want fail-closed sentinel", err)
	}
}

func TestCurrentIdentityRejectsMalformedContextValues(t *testing.T) {
	for _, tc := range []struct {
		name     string
		userID   interface{}
		role     interface{}
		wantID   int64
		wantRole string
	}{
		{name: "valid", userID: int64(42), role: model.RoleEmployee, wantID: 42, wantRole: model.RoleEmployee},
		{name: "wrong types", userID: "42", role: int64(42)},
		{name: "nil values"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Set("user_id", tc.userID)
			ctx.Set("role", tc.role)
			if id := GetCurrentUserID(ctx); id != tc.wantID {
				t.Fatalf("user ID = %d, want %d", id, tc.wantID)
			}
			if role := GetCurrentRole(ctx); role != tc.wantRole {
				t.Fatalf("role = %q, want %q", role, tc.wantRole)
			}
		})
	}
}
