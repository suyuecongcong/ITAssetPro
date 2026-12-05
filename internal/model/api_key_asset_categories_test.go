package model

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAPIKeyAssetCategoriesSchemaDefault(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "api-key-category-default.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&APIKey{}); err != nil {
		t.Fatalf("migrate api keys: %v", err)
	}

	if err := db.Exec(`INSERT INTO api_keys (name, key_hash, key_prefix, scopes, enabled) VALUES (?, ?, ?, ?, ?)`,
		"legacy caller", "hash-without-category-field", "itap_old", `["assets:read"]`, true).Error; err != nil {
		t.Fatalf("insert API key without asset_categories: %v", err)
	}

	var stored string
	if err := db.Table("api_keys").Select("asset_categories").Where("key_hash = ?", "hash-without-category-field").Scan(&stored).Error; err != nil {
		t.Fatalf("load asset_categories default: %v", err)
	}
	if stored != `["*"]` {
		t.Fatalf("asset_categories default = %q, want %q", stored, `["*"]`)
	}
}
