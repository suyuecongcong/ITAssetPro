package model

import (
	"fmt"
	"testing"

	"gorm.io/gorm"
)

func TestBackfillWithdrawnPurchaseAssetsPreservesHistoryAndSkipsUnsafeAssets(t *testing.T) {
	db := openSchemaValidationTestDB(t)
	if err := db.AutoMigrate(&ITAsset{}, &WorkflowInstance{}, &WorkflowStep{}, &ITAssetFlow{}, &ITRepairOrder{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{99001, 99002, 99003, 99004} {
		asset := ITAsset{ID: id, AssetNo: fmt.Sprint(id), SN: fmt.Sprint("SN-", id), Category: "NB", Name: "Laptop"}
		if err := db.Create(&asset).Error; err != nil {
			t.Fatal(err)
		}
		if id != 99004 {
			if err := db.Delete(&asset).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	wf := WorkflowInstance{ID: "old-withdrawal", BusinessType: BusinessTypePurchaseEntry, Status: WorkflowStatusCompleted, FormData: FormData{"withdraw_mode": "terminate", "created_asset_ids": []string{"99001", "99002", "99004"}}}
	if err := db.Create(&wf).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&WorkflowStep{ID: 99005, InstanceID: wf.ID, StepNo: 3, Action: StepActionWithdraw}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ITAssetFlow{ID: 99006, AssetID: 99002, FlowType: ITFlowTypeOutbound}).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := backfillWithdrawnPurchaseAssets(db); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{99001, 99002, 99003, 99004} {
		var asset ITAsset
		if err := db.Unscoped().First(&asset, id).Error; err != nil {
			t.Fatal(err)
		}
		if asset.InboundWithdrawn != (id == 99001) || asset.SN != fmt.Sprint("SN-", id) || asset.AssetNo != fmt.Sprint(id) {
			t.Fatalf("unexpected archival for %d: %+v", id, asset)
		}
		if id == 99004 && asset.DeletedAt.Valid {
			t.Fatal("backfill deleted live asset")
		}
	}
	var count int64
	db.Model(&ITAssetFlow{}).Where("id = ?", 99006).Count(&count)
	if count != 1 {
		t.Fatal("history removed")
	}
}

func TestWithdrawnPurchaseMigrationUpgradesLegacyUniqueIndexes(t *testing.T) {
	db := openSchemaValidationTestDB(t)
	if err := db.Exec("CREATE TABLE it_assets (id INTEGER PRIMARY KEY, asset_no TEXT NOT NULL, sn TEXT, deleted_at DATETIME)").Error; err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"CREATE UNIQUE INDEX idx_it_assets_asset_no ON it_assets(asset_no)", "CREATE UNIQUE INDEX idx_it_assets_sn ON it_assets(sn)", "INSERT INTO it_assets VALUES (1,'OLD','SN','2026-10-10')"} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	migrations := databaseMigrations()
	var migration databaseMigration
	for _, candidate := range migrations {
		if candidate.Version == 202610100001 {
			migration = candidate
			break
		}
	}
	if migration.Version == 0 {
		t.Fatal("withdrawal migration is missing")
	}
	if err := runDatabaseMigrationsFor(db, []databaseMigration{migration}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE it_assets SET inbound_withdrawn=true WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO it_assets (id,asset_no,sn) VALUES (2,'OLD','SN')").Error; err != nil {
		t.Fatalf("legacy index still blocks: %v", err)
	}
	if err := db.Exec("INSERT INTO it_assets (id,asset_no,sn) VALUES (3,'DIFFERENT','SN')").Error; err == nil {
		t.Fatal("live SN uniqueness lost")
	}
	if err := runDatabaseMigrationsFor(db, []databaseMigration{migration}); err != nil {
		t.Fatal(err)
	}
}

func TestPurchaseWithdrawalRefusesSubsequentBusiness(t *testing.T) {
	db := openSchemaValidationTestDB(t)
	if err := db.AutoMigrate(&ITAsset{}, &ITAssetFlow{}); err != nil {
		t.Fatal(err)
	}
	asset := ITAsset{ID: 99101, AssetNo: "IN-USE", SN: "IN-USE", Category: "NB", Name: "Laptop", Status: ITAssetStatusInUse}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	wf := WorkflowInstance{BusinessType: BusinessTypePurchaseEntry, FormData: FormData{"created_asset_ids": []string{"99101"}}}
	if err := db.Transaction(func(tx *gorm.DB) error { return ArchiveTerminatedPurchaseAssets(tx, &wf, false) }); err == nil {
		t.Fatal("unsafe withdrawal allowed")
	}
	if err := db.First(&asset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.InboundWithdrawn {
		t.Fatal("unsafe asset released")
	}
}

func TestWithdrawalArchivalRollsBackWholeBatch(t *testing.T) {
	db := openSchemaValidationTestDB(t)
	if err := db.AutoMigrate(&ITAsset{}, &ITAssetFlow{}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []ITAsset{{ID: 99201, AssetNo: "SAFE", SN: "SAFE", Category: "NB", Name: "Laptop", Status: ITAssetStatusIdle}, {ID: 99202, AssetNo: "UNSAFE", SN: "UNSAFE", Category: "NB", Name: "Laptop", Status: ITAssetStatusInUse}} {
		if err := db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
	}
	wf := WorkflowInstance{BusinessType: BusinessTypePurchaseEntry, FormData: FormData{"created_asset_ids": []string{"99201", "99202"}}}
	if err := db.Transaction(func(tx *gorm.DB) error { return ArchiveTerminatedPurchaseAssets(tx, &wf, false) }); err == nil {
		t.Fatal("unsafe batch accepted")
	}
	var asset ITAsset
	if err := db.First(&asset, 99201).Error; err != nil {
		t.Fatalf("first asset deletion wasn't rolled back: %v", err)
	}
	if asset.InboundWithdrawn {
		t.Fatal("first asset identifier release wasn't rolled back")
	}
}

func TestPurchaseWithdrawalKeepsIdentifiersWithAccessoryBusiness(t *testing.T) {
	for _, table := range []string{"general_asset_allocations", "general_outbound_orders"} {
		t.Run(table, func(t *testing.T) {
			db := openSchemaValidationTestDB(t)
			if err := db.AutoMigrate(&ITAsset{}, &ITAssetFlow{}); err != nil {
				t.Fatal(err)
			}
			if err := db.Exec("CREATE TABLE " + table + " (id INTEGER PRIMARY KEY, target_it_asset_id INTEGER)").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Exec("INSERT INTO " + table + " VALUES (1,99301)").Error; err != nil {
				t.Fatal(err)
			}
			asset := ITAsset{ID: 99301, AssetNo: "ACCESSORY", SN: "ACCESSORY", Category: "NB", Name: "Laptop", Status: ITAssetStatusIdle}
			if err := db.Create(&asset).Error; err != nil {
				t.Fatal(err)
			}
			wf := WorkflowInstance{BusinessType: BusinessTypePurchaseEntry, FormData: FormData{"created_asset_ids": []string{"99301"}}}
			if err := db.Transaction(func(tx *gorm.DB) error { return ArchiveTerminatedPurchaseAssets(tx, &wf, false) }); err == nil {
				t.Fatal("asset with accessory business was released")
			}
			if err := db.Delete(&asset).Error; err != nil {
				t.Fatal(err)
			}
			if err := ArchiveTerminatedPurchaseAssets(db, &wf, true); err != nil {
				t.Fatal(err)
			}
			if err := db.Unscoped().First(&asset, 99301).Error; err != nil {
				t.Fatal(err)
			}
			if asset.InboundWithdrawn {
				t.Fatal("historical accessory business was released")
			}
		})
	}
}
