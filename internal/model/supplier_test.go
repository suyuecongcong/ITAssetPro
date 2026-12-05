package model

import (
	"path/filepath"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// withSupplierTestDB sets up a fresh SQLite DB with the Supplier table migrated.
func withSupplierTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := DB
	dbPath := filepath.Join(t.TempDir(), "supplier.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&Supplier{}); err != nil {
		t.Fatalf("migrate supplier: %v", err)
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

func TestUpsertSupplier_CreatesNewSupplier(t *testing.T) {
	withSupplierTestDB(t)
	got, err := UpsertSupplier("供应商A", "上海", "张三", "13800000000", 100)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil supplier")
	}
	if got.Name != "供应商A" {
		t.Fatalf("Name = %q, want 供应商A", got.Name)
	}
	if got.CreatedByID != 100 {
		t.Fatalf("CreatedByID = %d, want 100", got.CreatedByID)
	}
}

func TestUpsertSupplier_UpdatesExistingWithoutBlankingFields(t *testing.T) {
	withSupplierTestDB(t)
	first, err := UpsertSupplier("供应商A", "上海", "张三", "13800000000", 100)
	if err != nil || first == nil {
		t.Fatalf("first upsert failed: %v", first)
	}

	// Update only contact - address and phone should NOT be blanked.
	second, err := UpsertSupplier("供应商A", "", "李四", "", 100)
	if err != nil || second == nil {
		t.Fatalf("second upsert failed: %v %v", second, err)
	}
	if second.ID != first.ID {
		t.Fatalf("expected same id, got %d != %d", second.ID, first.ID)
	}
	if second.Address != "上海" {
		t.Fatalf("Address was blanked: %q", second.Address)
	}
	if second.Phone != "13800000000" {
		t.Fatalf("Phone was blanked: %q", second.Phone)
	}
	if second.Contact != "李四" {
		t.Fatalf("Contact not updated: %q", second.Contact)
	}
}

func TestUpsertSupplier_RejectsBlankName(t *testing.T) {
	withSupplierTestDB(t)
	got, err := UpsertSupplier("   ", "", "", "", 0)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil supplier for blank name, got %+v", got)
	}
}

func TestUpdateSupplier_TrimsAndPersists(t *testing.T) {
	withSupplierTestDB(t)
	created, err := UpsertSupplier("供应商A", "上海", "张三", "13800000000", 100)
	if err != nil || created == nil {
		t.Fatalf("setup failed: %v", created)
	}

	updated, err := UpdateSupplier(created.ID, "  供应商A改  ", "  北京  ", "  王五  ", " 13900000000 ")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "供应商A改" {
		t.Fatalf("Name not trimmed: %q", updated.Name)
	}
	if updated.Address != "北京" {
		t.Fatalf("Address not trimmed: %q", updated.Address)
	}
	if updated.Contact != "王五" {
		t.Fatalf("Contact not trimmed: %q", updated.Contact)
	}
	if updated.Phone != "13900000000" {
		t.Fatalf("Phone not trimmed: %q", updated.Phone)
	}
	if !time.Time(updated.UpdatedAt).IsZero() && updated.UpdatedAt.Before(created.UpdatedAt) {
		t.Fatal("UpdatedAt did not advance")
	}
}

func TestListSuppliers_FiltersByKeyword(t *testing.T) {
	withSupplierTestDB(t)
	seeds := []struct {
		name string
	}{
		{"上海科技有限公司"},
		{"深圳科技公司"},
		{"北京贸易公司"},
	}
	for _, s := range seeds {
		if _, err := UpsertSupplier(s.name, "", "", "", 0); err != nil {
			t.Fatalf("seed %q: %v", s.name, err)
		}
	}

	items, total, err := ListSuppliers("科技", 1, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 2 {
		t.Fatalf("total = %d, want 2 (上海科技 + 深圳科技)", total)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
}

func TestDeleteSupplier_RemovesRow(t *testing.T) {
	withSupplierTestDB(t)
	created, err := UpsertSupplier("to-delete", "", "", "", 0)
	if err != nil || created == nil {
		t.Fatalf("setup: %v %v", created, err)
	}
	if err := DeleteSupplier(created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var found Supplier
	if err := DB.First(&found, created.ID).Error; err == nil {
		t.Fatal("expected ErrRecordNotFound, got row")
	}
}
