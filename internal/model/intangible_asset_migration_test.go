package model

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestBackfillLegacyIntangibleAssignmentsIsAppendOnlyAndIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "legacy-intangible.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(&IntangibleAsset{}, &IntangibleOutboundOrder{}, &IntangibleOutboundOrderItem{}); err != nil {
		t.Fatal(err)
	}
	userID := int64(1902)
	asset := IntangibleAsset{ID: 1901, AssetNo: "WX-LEGACY-001", Category: "software_license", Name: "历史授权", LicensedQuantity: 5, AssignedQuantity: 2, Status: "in_use", ResponsibleUserID: &userID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := backfillLegacyIntangibleAssignments(db); err != nil {
			t.Fatal(err)
		}
	}
	var orders []IntangibleOutboundOrder
	if err := db.Preload("Items").Find(&orders).Error; err != nil {
		t.Fatal(err)
	}
	if len(orders) != 1 || len(orders[0].Items) != 1 || orders[0].Items[0].AssignedQuantity != 2 || orders[0].TargetUserID == nil || *orders[0].TargetUserID != userID {
		t.Fatalf("legacy ledger = %#v", orders)
	}
	var unchanged IntangibleAsset
	if err := db.First(&unchanged, asset.ID).Error; err != nil || unchanged.AssignedQuantity != 2 || unchanged.Status != "in_use" {
		t.Fatalf("legacy asset changed = %#v err=%v", unchanged, err)
	}
}
