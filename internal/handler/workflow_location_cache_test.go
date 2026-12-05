package handler

import (
	"path/filepath"
	"strconv"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupWorkflowLocationCacheTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "workflow-location-cache.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if err := db.AutoMigrate(&model.ITAsset{}); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	model.DB = db
	t.Cleanup(func() {
		model.DB = previousDB
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func createWorkflowLocationCacheAsset(t *testing.T, db *gorm.DB, id int64, location, pendingLocation string) {
	t.Helper()
	asset := model.ITAsset{
		ID:              id,
		AssetNo:         "CACHE-" + strconv.FormatInt(id, 10),
		SN:              "CACHE-SN-" + strconv.FormatInt(id, 10),
		Category:        "NB",
		Name:            "Cache location test asset",
		Status:          model.ITAssetStatusIdle,
		Location:        location,
		PendingLocation: pendingLocation,
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create test asset %d: %v", id, err)
	}
}

func TestResolveWorkflowLocationForRoleWithCache(t *testing.T) {
	db := setupWorkflowLocationCacheTestDB(t)
	createWorkflowLocationCacheAsset(t, db, 1001, "Suzhou", "Second Floor West")
	createWorkflowLocationCacheAsset(t, db, 1002, "Beijing", "")
	createWorkflowLocationCacheAsset(t, db, 1003, "Xian", "   ")
	createWorkflowLocationCacheAsset(t, db, 1004, "Asset Location", "Asset Pending Location")
	createWorkflowLocationCacheAsset(t, db, 1005, "Wuhan", "")

	tests := []struct {
		name       string
		workflow   *model.WorkflowInstance
		preloadIDs []int64
		want       string
	}{
		{
			name:       "normal preloaded pending location",
			workflow:   &model.WorkflowInstance{BusinessID: 1001},
			preloadIDs: []int64{1001},
			want:       "Second Floor West",
		},
		{
			name:     "normal lazy loaded asset location",
			workflow: &model.WorkflowInstance{BusinessID: 1002},
			want:     "Beijing",
		},
		{
			name:       "boundary blank pending location falls back to asset location",
			workflow:   &model.WorkflowInstance{BusinessID: 1003},
			preloadIDs: []int64{1003},
			want:       "Xian",
		},
		{
			name: "boundary form location takes precedence over cached asset",
			workflow: &model.WorkflowInstance{
				BusinessID: 1004,
				FormData:   model.FormData{"pending_location": "Headquarters"},
			},
			preloadIDs: []int64{1004},
			want:       "Headquarters",
		},
		{
			name: "boundary asset id can come from form data",
			workflow: &model.WorkflowInstance{
				FormData: model.FormData{"asset_id": "1005"},
			},
			preloadIDs: []int64{1005},
			want:       "Wuhan",
		},
		{
			name:     "error nil workflow returns empty location",
			workflow: nil,
			want:     "",
		},
		{
			name:     "error zero asset id returns empty location",
			workflow: &model.WorkflowInstance{},
			want:     "",
		},
		{
			name: "error invalid form asset id returns empty location",
			workflow: &model.WorkflowInstance{
				FormData: model.FormData{"asset_id": "not-an-id"},
			},
			want: "",
		},
		{
			name:     "error missing asset returns empty location",
			workflow: &model.WorkflowInstance{BusinessID: 9999},
			want:     "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cache := newWorkflowPendingResolveCache()
			cache.preloadAssets(test.preloadIDs)
			if got := resolveWorkflowLocationForRole(test.workflow, cache); got != test.want {
				t.Fatalf("resolveWorkflowLocationForRole() = %q, want %q", got, test.want)
			}
		})
	}
}
