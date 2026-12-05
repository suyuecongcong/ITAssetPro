package handler

import (
	"path/filepath"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func timeNow() time.Time { return time.Now() }

// Regression test for dashboard.go:498 — the SQL scan of MIN(COALESCE(purchase_date, created_at))
// into sql.NullTime used to fail on SQLite with "unsupported Scan, storing driver.Value type
// string into type *time.Time". This caused every dashboard page request to log an error and
// fall back to a default date range. resolveDepartmentCostRange must:
//  1. not panic for empty or populated it_assets table
//  2. respect older asset timestamps when they exist
func withDashboardRangeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "dashboard-range.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.ITAsset{}); err != nil {
		t.Fatalf("migrate it_assets: %v", err)
	}
	model.DB = db
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	return db
}

func TestResolveDepartmentCostRange_NoAssets_NoError(t *testing.T) {
	withDashboardRangeTestDB(t)
	start, end := resolveDepartmentCostRange("", "")
	if end.Before(start) {
		t.Fatalf("end %v is before start %v", end, start)
	}
}

func TestResolveDepartmentCostRange_WithAssets_HonorsMinDate(t *testing.T) {
	db := withDashboardRangeTestDB(t)
	now := timeNow()
	oldDate := now.AddDate(-1, 0, 0) // one year ago
	recentDate := now.AddDate(0, 0, -7)
	if err := db.Create(&model.ITAsset{ID: 1, AssetNo: "TEST-1", SN: "TEST-1-SN", Category: model.CategoryPC, Name: "PC1", Status: model.ITAssetStatusIdle, CreatedAt: oldDate}).Error; err != nil {
		t.Fatalf("create asset 1: %v", err)
	}
	if err := db.Create(&model.ITAsset{ID: 2, AssetNo: "TEST-2", SN: "TEST-2-SN", Category: model.CategoryPC, Name: "PC2", Status: model.ITAssetStatusIdle, CreatedAt: recentDate}).Error; err != nil {
		t.Fatalf("create asset 2: %v", err)
	}
	start, _ := resolveDepartmentCostRange("", "")
	// Start should be close to oldDate (the min), not the default -1 month
	expectedMin := oldDate.Add(-24 * time.Hour)
	expectedMax := oldDate.Add(24 * time.Hour)
	if start.Before(expectedMin) || start.After(expectedMax) {
		t.Fatalf("start = %v, want within ±1 day of %v (the MIN of asset dates)", start, oldDate)
	}
}
