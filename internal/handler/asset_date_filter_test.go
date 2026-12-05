package handler

import (
	"path/filepath"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withDateFilterTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dbName := filepath.Join(t.TempDir(), "date-filter.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&model.ITAsset{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// rawInsertITAsset inserts a row with verbatim TEXT values for the date columns
// so we can guarantee the bug's mixed timezone storage regardless of how GORM
// serializes time.Time on the test machine.
func rawInsertITAsset(t *testing.T, db *gorm.DB, assetNo, status, inboundDate, warrantyEndDate string) {
	t.Helper()
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	stmt := `INSERT INTO it_assets (asset_no, category, name, status, inbound_date, warranty_end_date, created_at, updated_at)
	         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	if err := db.Exec(stmt,
		assetNo, "laptop", assetNo, status, inboundDate, warrantyEndDate, now, now,
	).Error; err != nil {
		t.Fatalf("insert raw asset %s: %v", assetNo, err)
	}
}

func TestApplyITAssetDateFilter_EmptyValue_NoFilter(t *testing.T) {
	db := withDateFilterTestDB(t)
	rawInsertITAsset(t, db, "E-001", "idle", "2026-04-07 00:00:00+00:00", "")

	var rows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.inbound_date", "").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("empty value should not filter, got %d rows", len(rows))
	}
}

func TestApplyITAssetDateFilter_Whitespace_NoFilter(t *testing.T) {
	db := withDateFilterTestDB(t)
	rawInsertITAsset(t, db, "W-001", "idle", "2026-04-07 00:00:00+00:00", "")

	var rows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.inbound_date", "   ").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("whitespace value should not filter, got %d rows", len(rows))
	}
}

func TestApplyITAssetDateFilter_PreciseDay_MatchesTargetOnly(t *testing.T) {
	db := withDateFilterTestDB(t)
	rawInsertITAsset(t, db, "D-001", "idle", "2026-04-07 00:00:00+00:00", "")
	rawInsertITAsset(t, db, "D-002", "idle", "2026-04-07 11:45:05.731860034+08:00", "")
	rawInsertITAsset(t, db, "D-003", "idle", "2026-04-06 10:00:00+08:00", "")
	rawInsertITAsset(t, db, "D-004", "idle", "2026-04-08 10:00:00+08:00", "")

	var rows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.inbound_date", "2026-04-07").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 2 {
		assetNos := make([]string, 0, len(rows))
		for _, r := range rows {
			assetNos = append(assetNos, r.AssetNo)
		}
		t.Fatalf("expected exactly 2 rows for 2026-04-07, got %d: %v", len(rows), assetNos)
	}
}

func TestApplyITAssetDateFilter_NeighboringDay_NotMatched(t *testing.T) {
	db := withDateFilterTestDB(t)
	rawInsertITAsset(t, db, "N-001", "idle", "2026-04-06 10:00:00+08:00", "")
	rawInsertITAsset(t, db, "N-002", "idle", "2026-04-08 10:00:00+08:00", "")

	var rows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.inbound_date", "2026-04-07").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 0 {
		assetNos := make([]string, 0, len(rows))
		for _, r := range rows {
			assetNos = append(assetNos, r.AssetNo)
		}
		t.Fatalf("expected 0 rows for 2026-04-07 (only 04-06 and 04-08 exist), got %d: %v", len(rows), assetNos)
	}
}

func TestApplyITAssetDateFilter_MonthPrefix_MatchesAllRowsInMonth(t *testing.T) {
	db := withDateFilterTestDB(t)
	rawInsertITAsset(t, db, "M-001", "idle", "2026-04-05 10:00:00+08:00", "")
	rawInsertITAsset(t, db, "M-002", "idle", "2026-04-15 10:00:00+08:00", "")
	rawInsertITAsset(t, db, "M-003", "idle", "2026-04-30 10:00:00+08:00", "")
	rawInsertITAsset(t, db, "M-004", "idle", "2026-05-01 10:00:00+08:00", "")

	var rows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.inbound_date", "2026-04").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 3 {
		assetNos := make([]string, 0, len(rows))
		for _, r := range rows {
			assetNos = append(assetNos, r.AssetNo)
		}
		t.Fatalf("expected exactly 3 rows in April, got %d: %v", len(rows), assetNos)
	}
}

func TestApplyITAssetDateFilter_RobustToBothTimezoneFormats(t *testing.T) {
	db := withDateFilterTestDB(t)
	// 04-07 row stored as UTC (the buggy case)
	rawInsertITAsset(t, db, "Z-001", "idle", "2026-04-07 00:00:00+00:00", "")
	// 04-07 row stored as CST
	rawInsertITAsset(t, db, "Z-002", "idle", "2026-04-07 11:45:05.731860034+08:00", "")
	// 04-07 row stored as UTC for warranty
	rawInsertITAsset(t, db, "Z-003", "idle", "", "2026-04-07 00:00:00+00:00")
	// 04-07 row stored as CST for warranty
	rawInsertITAsset(t, db, "Z-004", "idle", "", "2026-04-07 11:45:05.731860034+08:00")

	var inboundRows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.inbound_date", "2026-04-07").Find(&inboundRows).Error; err != nil {
		t.Fatalf("query inbound: %v", err)
	}
	if len(inboundRows) != 2 {
		t.Fatalf("expected 2 inbound rows for 2026-04-07 (one per timezone), got %d", len(inboundRows))
	}

	var warrantyRows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.warranty_end_date", "2026-04-07").Find(&warrantyRows).Error; err != nil {
		t.Fatalf("query warranty: %v", err)
	}
	if len(warrantyRows) != 2 {
		t.Fatalf("expected 2 warranty rows for 2026-04-07 (one per timezone), got %d", len(warrantyRows))
	}
}

func TestApplyITAssetDateFilter_DifferentColumn(t *testing.T) {
	db := withDateFilterTestDB(t)
	rawInsertITAsset(t, db, "C-001", "idle", "2026-01-01 00:00:00+00:00", "2028-04-07 00:00:00+00:00")
	rawInsertITAsset(t, db, "C-002", "idle", "2026-01-01 00:00:00+00:00", "2028-04-15 00:00:00+00:00")

	var rows []model.ITAsset
	if err := applyITAssetDateFilter(db.Model(&model.ITAsset{}), "it_assets.warranty_end_date", "2028-04-07").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 1 || rows[0].AssetNo != "C-001" {
		t.Fatalf("expected only C-001, got %+v", rows)
	}
}
