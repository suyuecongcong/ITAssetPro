package model

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withLocationScopeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "location-scope.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&AppSetting{}, &ITAsset{}); err != nil {
		t.Fatalf("migrate location scope tables: %v", err)
	}
	DB = db
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		DB = previousDB
	})
	return db
}

func TestGetUserScopedLocationRules_PreservesParentVisibility(t *testing.T) {
	withLocationScopeTestDB(t)

	tests := []struct {
		name      string
		userID    int64
		roles     []string
		locations []PersonnelStorageLocation
		include   []string
		exclude   []string
		wantOK    bool
	}{
		{
			name:   "normal parent includes child with its own administrator",
			userID: 1, roles: []string{RoleAssetAdmin}, wantOK: true,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
				{Name: "武汉", ParentName: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {2}}},
			},
			include: []string{"总部", "武汉"},
		},
		{
			name:   "normal child includes only its own subtree",
			userID: 2, roles: []string{RoleAssetAdmin}, wantOK: true,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
				{Name: "武汉", ParentName: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {2}}},
				{Name: "武汉库房", ParentName: "武汉", Source: StorageLocationSourceManual},
				{Name: "成都", ParentName: "总部", Source: StorageLocationSourceManual},
			},
			include: []string{"武汉", "武汉库房"}, exclude: []string{"总部", "成都"},
		},
		{
			name:   "boundary parent includes deep descendant across delegated child",
			userID: 1, roles: []string{RoleAssetAdmin}, wantOK: true,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
				{Name: "武汉", ParentName: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {2}}},
				{Name: "武汉库房", ParentName: "武汉", Source: StorageLocationSourceManual},
			},
			include: []string{"总部", "武汉", "武汉库房"},
		},
		{
			name:   "boundary prefix child remains visible to parent",
			userID: 1, roles: []string{RoleAssetAdmin}, wantOK: true,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
				{Name: "总部-机房", ParentName: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {2}}},
			},
			include: []string{"总部", "总部-机房"},
		},
		{
			name:   "boundary duplicate direct and inherited grants produce one scope",
			userID: 1, roles: []string{RoleAssetAdmin}, wantOK: true,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
				{Name: "武汉", ParentName: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
			},
			include: []string{"总部", "武汉"},
		},
		{
			name:   "error invalid user has no scope",
			userID: 0, roles: []string{RoleAssetAdmin}, wantOK: false,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
			},
		},
		{
			name:   "error non scoped role has no scope",
			userID: 1, roles: []string{RoleEmployee}, wantOK: false,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
			},
		},
		{
			name:   "error dangling parent does not leak access",
			userID: 1, roles: []string{RoleAssetAdmin}, wantOK: true,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
				{Name: "孤岛库房", ParentName: "不存在的父级", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {2}}},
			},
			include: []string{"总部"}, exclude: []string{"孤岛库房"},
		},
		{
			name:   "error missing assignments return no scope",
			userID: 1, roles: []string{RoleAssetAdmin}, wantOK: false,
			locations: []PersonnelStorageLocation{
				{Name: "总部", Source: StorageLocationSourceManual},
				{Name: "武汉", ParentName: "总部", Source: StorageLocationSourceManual},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := SetJSONSetting(PersonnelStorageLocationSettingKey, tt.locations); err != nil {
				t.Fatalf("save locations: %v", err)
			}
			scopes, ok := GetUserScopedLocationRules(tt.userID, tt.roles)
			if ok != tt.wantOK {
				t.Fatalf("unexpected scope status: got %v want %v, scopes=%#v", ok, tt.wantOK, scopes)
			}
			counts := make(map[string]int, len(scopes))
			for _, scope := range scopes {
				counts[scope.Name]++
			}
			for _, name := range tt.include {
				if counts[name] != 1 {
					t.Errorf("expected exactly one %q scope, got %d in %#v", name, counts[name], scopes)
				}
			}
			for _, name := range tt.exclude {
				if counts[name] != 0 {
					t.Errorf("did not expect %q scope in %#v", name, scopes)
				}
			}
		})
	}
}
