package handler

import (
	"path/filepath"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Regression for tool_api.go scan of MAX(updated_at) into time.Time — same
// "unsupported Scan, storing driver.Value type string into type *time.Time"
// SQLite error class as the dashboard MIN() bug.
func withChatStatsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "chat-stats.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.ChatSession{}, &model.ChatHistory{}); err != nil {
		t.Fatalf("migrate chat tables: %v", err)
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

func TestScanSQLiteAggregateTime_MaxUpdatedAt(t *testing.T) {
	db := withChatStatsTestDB(t)
	now := time.Now()
	if err := db.Create(&model.ChatSession{ID: 1, UserID: 100, CreatedAt: now.AddDate(0, 0, -2), UpdatedAt: now.AddDate(0, 0, -1)}).Error; err != nil {
		t.Fatalf("create session 1: %v", err)
	}
	if err := db.Create(&model.ChatSession{ID: 2, UserID: 100, CreatedAt: now.AddDate(0, 0, -3), UpdatedAt: now.AddDate(0, 0, -2)}).Error; err != nil {
		t.Fatalf("create session 2: %v", err)
	}
	got := scanSQLiteMaxTime(db.Model(&model.ChatSession{}), "MAX(updated_at)", time.Local)
	if got.IsZero() {
		t.Fatalf("MAX(updated_at) returned zero time")
	}
	expectedMin := now.AddDate(0, 0, -1).Add(-2 * time.Second)
	expectedMax := now.AddDate(0, 0, -1).Add(2 * time.Second)
	if got.Before(expectedMin) || got.After(expectedMax) {
		t.Fatalf("MAX(updated_at) = %v, want within ±2s of %v", got, now.AddDate(0, 0, -1))
	}
}

func TestScanSQLiteAggregateTime_EmptyTable(t *testing.T) {
	withChatStatsTestDB(t)
	got := scanSQLiteMaxTime(model.DB.Model(&model.ChatSession{}), "MAX(updated_at)", time.Local)
	if !got.IsZero() {
		t.Fatalf("expected zero time for empty table, got %v", got)
	}
}

func TestParseSQLiteDateTime_Layouts(t *testing.T) {
	loc := time.Local
	cases := []struct {
		raw   string
		valid bool
	}{
		{"2025-09-12 11:04:37.3570763+08:00", true},
		{"2025-09-12 11:04:37+08:00", true},
		{"2025-09-12 11:04:37", true},
		{"2025-09-12T11:04:37.123", true},
		{"", false},
		{"garbage", false},
	}
	for _, tc := range cases {
		_, err := parseSQLiteDateTime(tc.raw, loc)
		if tc.valid && err != nil {
			t.Errorf("parseSQLiteDateTime(%q) returned error: %v", tc.raw, err)
		}
		if !tc.valid && err == nil {
			t.Errorf("parseSQLiteDateTime(%q) should have failed", tc.raw)
		}
	}
}
