package handler

import (
	"encoding/json"
	"testing"

	"ITAssetPro/internal/model"
)

func acceptanceDetail(assetNo string) map[string]interface{} {
	return map[string]interface{}{
		"asset_no": assetNo,
		"category": "PC",
		"model":    "测试设备",
		"sn":       "SN-" + assetNo,
	}
}

func acceptanceFormData(quantity interface{}, details ...map[string]interface{}) model.FormData {
	items := make([]interface{}, 0, len(details))
	for _, detail := range details {
		items = append(items, detail)
	}
	return model.FormData{
		"asset_list": []interface{}{
			map[string]interface{}{
				"category": "PC",
				"name":     "测试设备",
				"quantity": quantity,
			},
		},
		"asset_receive_details": items,
	}
}

func TestCollectAcceptanceAssets_ExpandsJSONNumberQuantity(t *testing.T) {
	fd := acceptanceFormData(json.Number("3"), acceptanceDetail("A"), acceptanceDetail("B"), acceptanceDetail("C"))

	got := collectAcceptanceAssets(fd)

	if len(got) != 3 {
		t.Fatalf("got %d details, want 3", len(got))
	}
	if got[2].AssetNo != "C" {
		t.Fatalf("third detail asset_no = %q, want C", got[2].AssetNo)
	}
}

func TestCollectAcceptanceAssets_ExpandsMixedQuantityTypes(t *testing.T) {
	fd := model.FormData{
		"asset_list": []interface{}{
			map[string]interface{}{"category": "PC", "quantity": json.Number("2")},
			map[string]interface{}{"category": "NB", "quantity": float64(2)},
		},
		"asset_receive_details": []interface{}{
			acceptanceDetail("A"), acceptanceDetail("B"), acceptanceDetail("C"), acceptanceDetail("D"),
		},
	}

	got := collectAcceptanceAssets(fd)

	if len(got) != 4 {
		t.Fatalf("got %d details, want 4", len(got))
	}
	for i, want := range []string{"A", "B", "C", "D"} {
		if got[i].AssetNo != want {
			t.Errorf("detail %d asset_no = %q, want %q", i, got[i].AssetNo, want)
		}
	}
}

func TestCollectAcceptanceAssets_MissingQuantityDefaultsToOne(t *testing.T) {
	fd := acceptanceFormData(nil, acceptanceDetail("A"), acceptanceDetail("B"))
	fd["asset_list"] = []interface{}{map[string]interface{}{"category": "PC"}}

	got := collectAcceptanceAssets(fd)

	if len(got) != 1 || got[0].AssetNo != "A" {
		t.Fatalf("got %#v, want one detail A", got)
	}
}

func TestCollectAcceptanceAssets_ZeroQuantityDefaultsToOne(t *testing.T) {
	fd := acceptanceFormData(json.Number("0"), acceptanceDetail("A"), acceptanceDetail("B"))

	got := collectAcceptanceAssets(fd)

	if len(got) != 1 || got[0].AssetNo != "A" {
		t.Fatalf("got %#v, want one detail A", got)
	}
}

func TestCollectAcceptanceAssets_NegativeQuantityDefaultsToOne(t *testing.T) {
	fd := acceptanceFormData(json.Number("-2"), acceptanceDetail("A"), acceptanceDetail("B"))

	got := collectAcceptanceAssets(fd)

	if len(got) != 1 || got[0].AssetNo != "A" {
		t.Fatalf("got %#v, want one detail A", got)
	}
}

func TestCollectAcceptanceAssets_EmptyAssetListReturnsEmpty(t *testing.T) {
	fd := model.FormData{"asset_list": []interface{}{}, "asset_receive_details": []interface{}{acceptanceDetail("A")}}

	got := collectAcceptanceAssets(fd)

	if len(got) != 0 {
		t.Fatalf("got %d details, want 0", len(got))
	}
}

func TestCollectAcceptanceAssets_NilFormDataReturnsEmpty(t *testing.T) {
	got := collectAcceptanceAssets(nil)

	if len(got) != 0 {
		t.Fatalf("got %d details, want 0", len(got))
	}
}

func TestCollectAcceptanceAssets_NonObjectAssetListItemIsIgnored(t *testing.T) {
	fd := model.FormData{
		"asset_list":            []interface{}{"invalid", acceptanceDetail("A")},
		"asset_receive_details": []interface{}{acceptanceDetail("A")},
	}

	got := collectAcceptanceAssets(fd)

	if len(got) != 1 || got[0].AssetNo != "A" {
		t.Fatalf("got %#v, want one detail A", got)
	}
}

func TestCollectAcceptanceAssets_InvalidJSONNumberFallsBackToOne(t *testing.T) {
	fd := acceptanceFormData(json.Number("not-a-number"), acceptanceDetail("A"), acceptanceDetail("B"))

	got := collectAcceptanceAssets(fd)

	if len(got) != 1 || got[0].AssetNo != "A" {
		t.Fatalf("got %#v, want one detail A", got)
	}
}

func TestCollectAcceptanceAssets_UnsupportedQuantityTypeFallsBackToOne(t *testing.T) {
	fd := acceptanceFormData(struct{}{}, acceptanceDetail("A"), acceptanceDetail("B"))

	got := collectAcceptanceAssets(fd)

	if len(got) != 1 || got[0].AssetNo != "A" {
		t.Fatalf("got %#v, want one detail A", got)
	}
}
