package handler

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withAcceptancePrintConsistencyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "acceptance-print-consistency.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.ITAsset{}, &model.AssetCategory{}); err != nil {
		t.Fatalf("migrate IT assets: %v", err)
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

func createAcceptancePrintAsset(t *testing.T, db *gorm.DB, id int64, assetNo, brand, assetModel, sn, warrantyEnd string) model.ITAsset {
	t.Helper()
	var warrantyEndDate *time.Time
	if warrantyEnd != "" {
		parsed, err := time.Parse("2006-01-02", warrantyEnd)
		if err != nil {
			t.Fatalf("parse warranty date: %v", err)
		}
		warrantyEndDate = &parsed
	}
	asset := model.ITAsset{
		ID:              id,
		AssetNo:         assetNo,
		Category:        "NB",
		Name:            assetModel,
		Brand:           brand,
		Model:           assetModel,
		SN:              sn,
		WarrantyEndDate: warrantyEndDate,
		Status:          model.ITAssetStatusIdle,
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create IT asset: %v", err)
	}
	return asset
}

func acceptancePrintForm(assetRows, receiveRows []map[string]interface{}, createdIDs interface{}) model.FormData {
	assetList := make([]interface{}, 0, len(assetRows))
	for _, row := range assetRows {
		assetList = append(assetList, row)
	}
	receiveDetails := make([]interface{}, 0, len(receiveRows))
	for _, row := range receiveRows {
		receiveDetails = append(receiveDetails, row)
	}
	formData := model.FormData{
		"asset_list":            assetList,
		"asset_receive_details": receiveDetails,
	}
	if createdIDs != nil {
		formData["created_asset_ids"] = createdIDs
	}
	return formData
}

func assertAcceptancePrintRow(t *testing.T, row AcceptancePrintRow, assetNo, brand, assetModel, sn, warrantyEnd string) {
	t.Helper()
	if row.AssetCode != assetNo {
		t.Errorf("asset code = %q, want %q", row.AssetCode, assetNo)
	}
	if row.Brand != brand {
		t.Errorf("brand = %q, want %q", row.Brand, brand)
	}
	if row.Model != assetModel {
		t.Errorf("model = %q, want %q", row.Model, assetModel)
	}
	if row.SN != sn {
		t.Errorf("SN = %q, want %q", row.SN, sn)
	}
	if row.WarrantyEndDate != warrantyEnd {
		t.Errorf("warranty end = %q, want %q", row.WarrantyEndDate, warrantyEnd)
	}
}

// Normal path 1: a later master-data edit is the current printable identity.
func TestAcceptancePrintUsesCurrentMasterAfterAssetEdit(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	asset := createAcceptancePrintAsset(t, db, 101, "TY-NB-CURRENT", "当前品牌", "当前型号", "SN-CURRENT", "2030-01-02")
	formData := acceptancePrintForm(
		[]map[string]interface{}{{"category": "NB", "model": "验收型号", "quantity": 1}},
		[]map[string]interface{}{{
			"asset_no": "TY-NB-SNAPSHOT", "category": "NB", "brand": "验收品牌",
			"model": "验收型号", "sn": "SN-SNAPSHOT", "warranty_end_date": "2028-04-29",
		}},
		[]interface{}{strconv.FormatInt(asset.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{
		ID: "wf-normal-snapshot", Brand: asset.Brand, WarrantyEndDate: "2030-01-02", FormData: formData,
	})
	if len(rows) != 1 {
		t.Fatalf("row count = %d, want 1", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], asset.AssetNo, asset.Brand, asset.Model, asset.SN, "2030-01-02")
}

// Normal path 2: each printed row must use that asset's brand and warranty.
func TestAcceptancePrintUsesPerAssetBrandAndWarranty(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	first := createAcceptancePrintAsset(t, db, 201, "TY-NB-001", "戴尔", "Dell 14", "SN-001", "2028-04-29")
	second := createAcceptancePrintAsset(t, db, 202, "TY-NB-002", "惠普", "HP 14", "SN-002", "2027-04-29")
	formData := acceptancePrintForm(
		[]map[string]interface{}{
			{"category": "NB", "model": "Dell 14", "quantity": 1},
			{"category": "NB", "model": "HP 14", "quantity": 1},
		},
		[]map[string]interface{}{
			{"asset_no": first.AssetNo, "category": "NB", "brand": "戴尔", "model": "Dell 14", "sn": first.SN},
			{"asset_no": second.AssetNo, "category": "NB", "brand": "惠普", "model": "HP 14", "sn": second.SN},
		},
		[]interface{}{strconv.FormatInt(first.ID, 10), strconv.FormatInt(second.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{
		ID: "wf-normal-multiple", Brand: first.Brand, WarrantyEndDate: "2028-04-29", FormData: formData,
	})
	if len(rows) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], first.AssetNo, "戴尔", "Dell 14", first.SN, "2028-04-29")
	assertAcceptancePrintRow(t, rows[1], second.AssetNo, "惠普", "HP 14", second.SN, "2027-04-29")
}

// Boundary 1: genuinely blank workflow fields are completed from the created asset.
func TestAcceptancePrintFillsBlankSnapshotFieldsFromAsset(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	asset := createAcceptancePrintAsset(t, db, 301, "TY-NB-FILL", "联想", "ThinkBook", "SN-FILL", "2029-06-30")
	formData := acceptancePrintForm(
		[]map[string]interface{}{{"category": "", "model": "", "quantity": 1}},
		[]map[string]interface{}{{"asset_no": "", "brand": "", "model": "", "sn": ""}},
		[]interface{}{strconv.FormatInt(asset.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{ID: "wf-boundary-blank", FormData: formData})
	if len(rows) != 1 {
		t.Fatalf("row count = %d, want 1", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], asset.AssetNo, asset.Brand, asset.Model, asset.SN, "2029-06-30")
}

// Boundary 2: legacy workflows may only have created_asset_ids.
func TestAcceptancePrintSupportsCreatedAssetsWithoutWorkflowDetails(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	first := createAcceptancePrintAsset(t, db, 401, "TY-NB-LEGACY-1", "联想", "T14", "SN-L1", "2028-01-01")
	second := createAcceptancePrintAsset(t, db, 402, "TY-STO-LEGACY-2", "希捷", "ST12000", "SN-L2", "2029-01-01")
	formData := model.FormData{
		"created_asset_ids": []interface{}{strconv.FormatInt(first.ID, 10), strconv.FormatInt(second.ID, 10)},
	}

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{
		ID: "wf-boundary-created-only", Brand: first.Brand, WarrantyEndDate: "2028-01-01", FormData: formData,
	})
	if len(rows) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], first.AssetNo, first.Brand, first.Model, first.SN, "2028-01-01")
	assertAcceptancePrintRow(t, rows[1], second.AssetNo, second.Brand, second.Model, second.SN, "2029-01-01")
}

// Boundary 3: the current asset warranty date has master-data priority.
func TestAcceptancePrintUsesCurrentAssetWarrantyDate(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	asset := createAcceptancePrintAsset(t, db, 501, "TY-NB-WARRANTY", "戴尔", "Latitude", "SN-W", "2031-12-31")
	formData := acceptancePrintForm(
		[]map[string]interface{}{{"category": "NB", "model": asset.Model, "quantity": 1}},
		[]map[string]interface{}{{
			"asset_no": asset.AssetNo, "brand": asset.Brand, "model": asset.Model,
			"sn": asset.SN, "warranty_end_date": "2028-12-31",
		}},
		[]interface{}{strconv.FormatInt(asset.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{
		ID: "wf-boundary-warranty", Brand: asset.Brand, WarrantyEndDate: "2031-12-31", FormData: formData,
	})
	if len(rows) != 1 {
		t.Fatalf("row count = %d, want 1", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], asset.AssetNo, asset.Brand, asset.Model, asset.SN, "2031-12-31")
}

// Invalid input 1: a malformed ID must keep its position instead of shifting the next asset.
func TestAcceptancePrintMalformedCreatedIDDoesNotShiftRows(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	second := createAcceptancePrintAsset(t, db, 602, "TY-NB-VALID-2", "惠普", "HP 14", "SN-V2", "2027-07-01")
	formData := acceptancePrintForm(
		[]map[string]interface{}{
			{"category": "NB", "model": "Snapshot 1", "quantity": 1},
			{"category": "NB", "model": "", "quantity": 1},
		},
		[]map[string]interface{}{
			{"asset_no": "TY-NB-SNAPSHOT-1", "brand": "联想", "model": "Snapshot 1", "sn": "SN-S1", "warranty_end_date": "2028-01-01"},
			{"asset_no": "", "brand": "", "model": "", "sn": ""},
		},
		[]interface{}{"not-an-id", strconv.FormatInt(second.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{ID: "wf-invalid-id", FormData: formData})
	if len(rows) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], "TY-NB-SNAPSHOT-1", "联想", "Snapshot 1", "SN-S1", "2028-01-01")
	assertAcceptancePrintRow(t, rows[1], second.AssetNo, second.Brand, second.Model, second.SN, "2027-07-01")
}

// Invalid input 2: a missing database row must not shift a later created asset.
func TestAcceptancePrintMissingCreatedAssetDoesNotShiftRows(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	second := createAcceptancePrintAsset(t, db, 702, "TY-NB-EXISTS-2", "联想", "ThinkPad", "SN-E2", "2028-08-01")
	formData := acceptancePrintForm(
		[]map[string]interface{}{
			{"category": "NB", "model": "Missing Snapshot", "quantity": 1},
			{"category": "NB", "model": "", "quantity": 1},
		},
		[]map[string]interface{}{
			{"asset_no": "TY-NB-MISSING-1", "brand": "戴尔", "model": "Missing Snapshot", "sn": "SN-M1", "warranty_end_date": "2028-02-01"},
			{"asset_no": "", "brand": "", "model": "", "sn": ""},
		},
		[]interface{}{"701", strconv.FormatInt(second.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{ID: "wf-missing-asset", FormData: formData})
	if len(rows) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], "TY-NB-MISSING-1", "戴尔", "Missing Snapshot", "SN-M1", "2028-02-01")
	assertAcceptancePrintRow(t, rows[1], second.AssetNo, second.Brand, second.Model, second.SN, "2028-08-01")
}

// Invalid input 3: an unsupported created_asset_ids type must leave valid snapshots intact.
func TestAcceptancePrintUnsupportedCreatedIDTypeKeepsSnapshot(t *testing.T) {
	withAcceptancePrintConsistencyTestDB(t)
	formData := acceptancePrintForm(
		[]map[string]interface{}{{"category": "NB", "model": "Snapshot", "quantity": 1}},
		[]map[string]interface{}{{
			"asset_no": "TY-NB-SNAPSHOT", "brand": "惠普", "model": "Snapshot",
			"sn": "SN-SNAPSHOT", "warranty_end_date": "2027-03-01",
		}},
		"invalid-container",
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{
		ID: "wf-invalid-container", Brand: "错误的首条品牌", WarrantyEndDate: "2099-01-01", FormData: formData,
	})
	if len(rows) != 1 {
		t.Fatalf("row count = %d, want 1", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], "TY-NB-SNAPSHOT", "惠普", "Snapshot", "SN-SNAPSHOT", "2027-03-01")
}
