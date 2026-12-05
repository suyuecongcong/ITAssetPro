package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
)

func TestAssetImportLargeSelectionInSingleField(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	const selectedCount = 2200
	assets := make([]model.ITAsset, selectedCount)
	rows := make([]string, selectedCount)
	workbookRows := make([][]string, 0, selectedCount+1)
	for i := range assets {
		assets[i] = model.ITAsset{
			AssetNo: fmt.Sprintf("SELECTED-%d", i), SN: fmt.Sprintf("SELECTED-SN-%d", i),
			Name: "ThinkPad", Model: "ThinkPad", Category: model.CategoryNB, Brand: "联想",
			Ownership: model.ITAssetOwnershipPublic, Status: model.ITAssetStatusIdle, Location: "机房",
			Specifications: model.Specifications{CPU: "Intel i5", Memory: "16GB", Storage: "512GB SSD"},
		}
		rows[i] = strconv.Itoa(i + 2)
		workbookRows = append(workbookRows, assetImportChangeRow(assets[i].AssetNo, assets[i].SN, "ThinkPad", "苏州4楼机房"))
	}
	if err := db.CreateInBatches(&assets, 100).Error; err != nil {
		t.Fatal(err)
	}
	unselected := seedAssetImportExisting(t, db, "UNSELECTED", "UNSELECTED-SN", "ThinkPad", "机房")
	workbookRows = append(workbookRows, assetImportChangeRow(unselected.AssetNo, unselected.SN, "ThinkPad", "苏州4楼机房"))
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders, workbookRows...)
	previewRecorder, preview := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"preview"}})
	if previewRecorder.Code != http.StatusOK || preview.Data.UpdatedCount != selectedCount+1 || !preview.Data.NeedConfirm {
		t.Fatalf("large preview failed: status=%d body=%s", previewRecorder.Code, previewRecorder.Body.String())
	}
	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{
		"mode": {"commit"}, "confirm": {"1"}, "change_rows": {strings.Join(rows, ",")},
	})
	if recorder.Code != http.StatusOK || response.Code != 0 || response.Data.UpdatedCount != selectedCount || response.Data.SkippedChangeCount != 1 {
		t.Fatalf("large selection failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var updated int64
	if err := db.Model(&model.ITAsset{}).Where("location = ?", "苏州4楼机房").Count(&updated).Error; err != nil {
		t.Fatal(err)
	}
	if updated != selectedCount {
		t.Fatalf("updated %d assets; want %d", updated, selectedCount)
	}
	if err := db.First(&unselected, unselected.ID).Error; err != nil {
		t.Fatal(err)
	}
	if unselected.Location != "机房" {
		t.Fatalf("unselected asset location changed to %q", unselected.Location)
	}
}

func TestAssetImportMultipartLimitDoesNotReportMissingFile(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	rows := make([]string, 2200)
	for i := range rows {
		rows[i] = strconv.Itoa(i + 2)
	}
	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, []byte("uploaded workbook"), map[string][]string{
		"mode": {"commit"}, "change_rows": rows,
	})
	if recorder.Code != http.StatusBadRequest || !strings.Contains(response.Message, "表单字段过多") {
		t.Fatalf("multipart parsing error should not report missing file: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
