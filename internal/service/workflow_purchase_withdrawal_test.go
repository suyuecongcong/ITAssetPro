package service

import (
	"path/filepath"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPurchaseWithdrawalReleasesIdentifiersAndPreservesHistory(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// Cleanup runs before TempDir removal, which requires closed handles on Windows.
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	if err := db.AutoMigrate(&model.ITAsset{}, &model.WorkflowInstance{}, &model.ITAssetFlow{}); err != nil {
		t.Fatal(err)
	}
	asset := model.ITAsset{ID: 88001, AssetNo: "WITHDRAW-NB", SN: "BH02605X", Category: "NB", Name: "Laptop"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{ID: "withdraw-original", BusinessType: model.BusinessTypePurchaseEntry, Status: model.WorkflowStatusCompleted, FormData: model.FormData{"created_asset_ids": []string{"88001"}, "withdraw_mode": "terminate"}}
	if err := db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return FinalizeTerminatedWorkflowWithTx(tx, &wf) }); err != nil {
		t.Fatal(err)
	}
	details := model.FormData{"asset_receive_details": []interface{}{map[string]interface{}{"asset_no": asset.AssetNo, "sn": asset.SN, "category": "NB"}}}
	if err := validatePurchaseReceiveAssetNos(db, details, "new-workflow"); err != nil {
		t.Fatalf("withdrawn identifiers must be reusable: %v", err)
	}
	replacement := asset
	replacement.ID = 88002
	if err := db.Create(&replacement).Error; err != nil {
		t.Fatalf("database must allow reuse: %v", err)
	}
	var old model.ITAsset
	if err := db.Unscoped().First(&old, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !old.DeletedAt.Valid || old.SN != asset.SN || old.AssetNo != asset.AssetNo {
		t.Fatalf("history changed: %+v", old)
	}
	if err := validatePurchaseReceiveAssetNos(db, details, "new-workflow"); err == nil {
		t.Fatal("live replacement must block duplicates")
	}
}

func TestOrdinaryDeletedAssetStillReservesIdentifiers(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// Cleanup runs before TempDir removal, which requires closed handles on Windows.
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	if err := db.AutoMigrate(&model.ITAsset{}, &model.WorkflowInstance{}, &model.ITAssetFlow{}); err != nil {
		t.Fatal(err)
	}
	a := model.ITAsset{ID: 88101, AssetNo: "ORDINARY-DELETED", SN: "ORDINARY-SN", Category: "NB", Name: "Laptop"}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&a).Error; err != nil {
		t.Fatal(err)
	}
	a.ID = 88102
	a.DeletedAt = gorm.DeletedAt{}
	if err := db.Create(&a).Error; err == nil {
		t.Fatal("ordinary deleted identifiers must remain reserved")
	}
}
