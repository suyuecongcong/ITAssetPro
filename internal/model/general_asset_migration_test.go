package model

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openGeneralMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "general-migration.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&GeneralItem{}, &GeneralStock{}, &GeneralStockBatch{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestBackfillLegacyGeneralStockBatchesPreservesTotalsAndIsIdempotent(t *testing.T) {
	db := openGeneralMigrationTestDB(t)
	item := GeneralItem{Category: "general_battery", Name: "AA电池", Unit: "节", Enabled: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	stocks := []GeneralStock{
		{ItemID: item.ID, StockQuantity: 10, SafetyStock: 2},
		{ItemID: item.ID, StockQuantity: 8, SafetyStock: 1},
	}
	if err := db.Create(&stocks).Error; err != nil {
		t.Fatal(err)
	}

	if err := backfillLegacyGeneralStockBatches(db); err != nil {
		t.Fatal(err)
	}
	if err := backfillLegacyGeneralStockBatches(db); err != nil {
		t.Fatal(err)
	}

	var batches []GeneralStockBatch
	if err := db.Where("item_id = ?", item.ID).Find(&batches).Error; err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 {
		t.Fatalf("batch count = %d, want 1", len(batches))
	}
	if batches[0].BatchNo != legacyGeneralBatchNo(item.ID) || batches[0].Quantity != 18 || batches[0].AvailableQuantity != 18 {
		t.Fatalf("legacy batch = %#v", batches[0])
	}

	var stockTotal int
	if err := db.Model(&GeneralStock{}).Where("item_id = ?", item.ID).Select("COALESCE(SUM(stock_quantity), 0)").Scan(&stockTotal).Error; err != nil {
		t.Fatal(err)
	}
	if stockTotal != 18 {
		t.Fatalf("stock total changed to %d", stockTotal)
	}
}

func TestBackfillLegacyGeneralStockBatchesDoesNotOverwriteExistingBatch(t *testing.T) {
	db := openGeneralMigrationTestDB(t)
	item := GeneralItem{Category: "general_disc", Name: "DVD-R", Unit: "片", Enabled: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&GeneralStock{ItemID: item.ID, StockQuantity: 20}).Error; err != nil {
		t.Fatal(err)
	}
	existing := GeneralStockBatch{ItemID: item.ID, BatchNo: "PURCHASE-1", Source: "purchase", Quantity: 20, AvailableQuantity: 20}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}

	if err := backfillLegacyGeneralStockBatches(db); err != nil {
		t.Fatal(err)
	}
	var batches []GeneralStockBatch
	if err := db.Where("item_id = ?", item.ID).Find(&batches).Error; err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || batches[0].BatchNo != "PURCHASE-1" {
		t.Fatalf("existing batches were changed: %#v", batches)
	}
}

func TestDefaultGeneralAssetCategoriesContainRequiredProfiles(t *testing.T) {
	categories := DefaultGeneralAssetCategories()
	byValue := make(map[string]AssetCategory, len(categories))
	for _, category := range categories {
		byValue[category.Value] = category
	}
	for _, value := range []string{"general_disc", "general_battery", "general_mouse", "general_keyboard", "general_memory", "general_disk"} {
		if _, ok := byValue[value]; !ok {
			t.Fatalf("missing default category %s", value)
		}
	}
	for _, value := range []string{"general_memory", "general_disk"} {
		category := byValue[value]
		if category.TrackingMode != GeneralTrackingSerial {
			t.Fatalf("%s tracking mode = %s", value, category.TrackingMode)
		}
		if !stringListContains(category.IssueTargetTypes, GeneralTargetITAsset) {
			t.Fatalf("%s cannot bind to IT asset", value)
		}
		if len(category.FieldSchema) == 0 {
			t.Fatalf("%s has no field schema", value)
		}
	}
}

func TestEnsureAssetCategoryDefinitionsPersistsFalseProfileFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "category-profiles.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&Asset{}, &AssetCategory{}); err != nil {
		t.Fatal(err)
	}
	previousDB := DB
	DB = db
	t.Cleanup(func() { DB = previousDB })

	if err := ensureAssetCategoryDefinitions(); err != nil {
		t.Fatal(err)
	}
	var disc AssetCategory
	if err := db.Where("value = ?", "general_disc").First(&disc).Error; err != nil {
		t.Fatal(err)
	}
	if disc.Returnable {
		t.Fatal("general_disc returnable = true, want false")
	}
	if disc.TrackingMode != GeneralTrackingBulk || len(disc.FieldSchema) == 0 {
		t.Fatalf("persisted disc profile = %#v", disc)
	}
}

func stringListContains(values StringList, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
