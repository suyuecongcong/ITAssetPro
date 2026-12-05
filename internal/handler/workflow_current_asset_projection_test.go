package handler

import (
	"strconv"
	"testing"

	"ITAssetPro/internal/model"
)

func currentProjectionAsset(id int64, assetNo, name, category, brand, assetModel, sn string) model.ITAsset {
	return model.ITAsset{
		ID:       id,
		AssetNo:  assetNo,
		Name:     name,
		Category: category,
		Brand:    brand,
		Model:    assetModel,
		SN:       sn,
	}
}

func currentProjectionFormData(key string, rows ...interface{}) model.FormData {
	return model.FormData{key: rows}
}

func currentProjectionRow(t *testing.T, formData model.FormData, key string, index int) map[string]interface{} {
	t.Helper()
	rows, ok := formData[key].([]interface{})
	if !ok {
		t.Fatalf("%s type = %T, want []interface{}", key, formData[key])
	}
	if index < 0 || index >= len(rows) {
		t.Fatalf("%s row index %d out of range %d", key, index, len(rows))
	}
	row, ok := rows[index].(map[string]interface{})
	if !ok {
		t.Fatalf("%s row %d type = %T, want map", key, index, rows[index])
	}
	return row
}

func assertCurrentProjectionIdentity(t *testing.T, row map[string]interface{}, asset model.ITAsset) {
	t.Helper()
	wants := map[string]string{
		"asset_no": asset.AssetNo,
		"name":     asset.Name,
		"category": asset.Category,
		"brand":    asset.Brand,
		"model":    asset.Model,
		"sn":       asset.SN,
	}
	for key, want := range wants {
		if want == "" {
			continue
		}
		if got := row[key]; got != want {
			t.Errorf("%s = %v, want %q", key, got, want)
		}
	}
}

// Normal path 1: finance-card receive results use the current asset identity.
func TestProjectCurrentAssetsUpdatesReceiveDetails(t *testing.T) {
	asset := currentProjectionAsset(101, "TY-NB-CURRENT", "当前名称", "NB", "联想", "当前型号", "SN-CURRENT")
	formData := currentProjectionFormData("asset_receive_details", map[string]interface{}{
		"asset_no": "TY-NB-SNAPSHOT", "name": "历史名称", "category": "PC",
		"brand": "历史品牌", "model": "历史型号", "sn": "SN-SNAPSHOT", "comment": "保留备注",
	})

	projectCurrentAssetsIntoWorkflowFormData(formData, []model.ITAsset{asset})

	row := currentProjectionRow(t, formData, "asset_receive_details", 0)
	assertCurrentProjectionIdentity(t, row, asset)
	if row["comment"] != "保留备注" {
		t.Fatalf("comment = %v, want preserved note", row["comment"])
	}
}

// Normal path 2: acceptance printing also uses the current master identity.
func TestAcceptancePrintUsesCurrentAssetAfterAssetEdit(t *testing.T) {
	db := withAcceptancePrintConsistencyTestDB(t)
	asset := createAcceptancePrintAsset(t, db, 201, "TY-NB-CURRENT", "联想", "当前型号", "SN-CURRENT", "2029-04-29")
	formData := acceptancePrintForm(
		[]map[string]interface{}{{"category": "NB", "model": "历史型号", "quantity": 1}},
		[]map[string]interface{}{{
			"asset_no": "TY-NB-SNAPSHOT", "brand": "历史品牌", "model": "历史型号", "sn": "SN-SNAPSHOT",
		}},
		[]interface{}{strconv.FormatInt(asset.ID, 10)},
	)

	rows := expandAcceptanceRowsByDetails(AcceptancePrintRow{ID: "wf-current-print", FormData: formData})
	if len(rows) != 1 {
		t.Fatalf("row count = %d, want 1", len(rows))
	}
	assertAcceptancePrintRow(t, rows[0], asset.AssetNo, asset.Brand, asset.Model, asset.SN, "2029-04-29")
}

// Boundary 1: IT result identity is refreshed without losing submitted specifications.
func TestProjectCurrentAssetsUpdatesITDetailsAndPreservesSpecs(t *testing.T) {
	asset := currentProjectionAsset(301, "TY-NB-301", "ThinkBook", "NB", "联想", "G7+", "SN-301")
	formData := currentProjectionFormData("it_assign_details", map[string]interface{}{
		"asset_no": "OLD", "cpu": "Ultra 9", "memory": "32G", "storage": "1T", "gpu": "/", "it_comment": "已验收",
	})

	projectCurrentAssetsIntoWorkflowFormData(formData, []model.ITAsset{asset})

	row := currentProjectionRow(t, formData, "it_assign_details", 0)
	assertCurrentProjectionIdentity(t, row, asset)
	for key, want := range map[string]string{"cpu": "Ultra 9", "memory": "32G", "storage": "1T", "gpu": "/", "it_comment": "已验收"} {
		if row[key] != want {
			t.Errorf("%s = %v, want %q", key, row[key], want)
		}
	}
}

// Boundary 2: blank master fields do not erase useful workflow values.
func TestProjectCurrentAssetsKeepsSnapshotForBlankMasterFields(t *testing.T) {
	asset := currentProjectionAsset(401, "TY-NB-401", "", "", "", "", "")
	formData := currentProjectionFormData("asset_receive_details", map[string]interface{}{
		"asset_no": "OLD", "name": "历史名称", "category": "NB", "brand": "惠普", "model": "战66", "sn": "SN-OLD",
	})

	projectCurrentAssetsIntoWorkflowFormData(formData, []model.ITAsset{asset})

	row := currentProjectionRow(t, formData, "asset_receive_details", 0)
	if row["asset_no"] != asset.AssetNo {
		t.Errorf("asset_no = %v, want %q", row["asset_no"], asset.AssetNo)
	}
	for key, want := range map[string]string{"name": "历史名称", "category": "NB", "brand": "惠普", "model": "战66", "sn": "SN-OLD"} {
		if row[key] != want {
			t.Errorf("%s = %v, want %q", key, row[key], want)
		}
	}
}

// Boundary 3: a missing asset keeps its position and does not shift the next row.
func TestProjectCurrentAssetsKeepsMissingAssetIndexAligned(t *testing.T) {
	second := currentProjectionAsset(502, "TY-NB-502", "第二台", "NB", "戴尔", "Latitude", "SN-502")
	formData := currentProjectionFormData(
		"asset_receive_details",
		map[string]interface{}{"asset_no": "TY-NB-MISSING", "name": "缺失资产快照"},
		map[string]interface{}{"asset_no": "TY-NB-OLD-2", "name": "第二台旧值"},
	)

	projectCurrentAssetsIntoWorkflowFormData(formData, []model.ITAsset{{}, second})

	firstRow := currentProjectionRow(t, formData, "asset_receive_details", 0)
	if firstRow["asset_no"] != "TY-NB-MISSING" {
		t.Fatalf("first asset_no = %v, want unchanged missing snapshot", firstRow["asset_no"])
	}
	assertCurrentProjectionIdentity(t, currentProjectionRow(t, formData, "asset_receive_details", 1), second)
}

// Invalid input 1: nil form data is a no-op.
func TestProjectCurrentAssetsAcceptsNilFormData(t *testing.T) {
	projectCurrentAssetsIntoWorkflowFormData(nil, []model.ITAsset{
		currentProjectionAsset(601, "TY-NB-601", "资产", "NB", "联想", "T14", "SN-601"),
	})
}

// Invalid input 2: a non-object detail is ignored without shifting later rows.
func TestProjectCurrentAssetsIgnoresNonObjectDetailWithoutShift(t *testing.T) {
	first := currentProjectionAsset(701, "TY-NB-701", "第一台", "NB", "联想", "T14", "SN-701")
	second := currentProjectionAsset(702, "TY-NB-702", "第二台", "NB", "惠普", "战66", "SN-702")
	formData := currentProjectionFormData(
		"asset_receive_details",
		"invalid-row",
		map[string]interface{}{"asset_no": "OLD-2"},
	)

	projectCurrentAssetsIntoWorkflowFormData(formData, []model.ITAsset{first, second})

	rows := formData["asset_receive_details"].([]interface{})
	if rows[0] != "invalid-row" {
		t.Fatalf("invalid row changed to %v", rows[0])
	}
	assertCurrentProjectionIdentity(t, currentProjectionRow(t, formData, "asset_receive_details", 1), second)
}

// Invalid input 3: unsupported detail containers are left untouched.
func TestProjectCurrentAssetsIgnoresUnsupportedDetailContainer(t *testing.T) {
	unsupported := map[string]interface{}{"asset_no": "OLD"}
	formData := model.FormData{"asset_receive_details": unsupported, "it_assign_details": 42}

	projectCurrentAssetsIntoWorkflowFormData(formData, []model.ITAsset{
		currentProjectionAsset(801, "TY-NB-801", "资产", "NB", "联想", "T14", "SN-801"),
	})

	receive, ok := formData["asset_receive_details"].(map[string]interface{})
	if !ok || receive["asset_no"] != "OLD" {
		t.Fatalf("unsupported receive container changed to %#v", formData["asset_receive_details"])
	}
	if formData["it_assign_details"] != 42 {
		t.Fatalf("unsupported IT container was replaced")
	}
}
