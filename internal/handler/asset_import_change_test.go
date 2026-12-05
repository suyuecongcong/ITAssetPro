package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type assetImportChangeTestField struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type assetImportChangeTestPreview struct {
	Row       int                          `json:"row"`
	AssetID   string                       `json:"asset_id"`
	AssetNo   string                       `json:"asset_no"`
	AssetName string                       `json:"asset_name"`
	Fields    []assetImportChangeTestField `json:"fields"`
}

type assetImportChangeTestResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		TotalRows          int                            `json:"total_rows"`
		SuccessCount       int                            `json:"success_count"`
		FailCount          int                            `json:"fail_count"`
		NeedConfirm        bool                           `json:"need_confirm"`
		NewCount           int                            `json:"new_count"`
		UpdatedCount       int                            `json:"updated_count"`
		UnchangedCount     int                            `json:"unchanged_count"`
		SkippedChangeCount int                            `json:"skipped_change_count"`
		ChangePreviews     []assetImportChangeTestPreview `json:"change_previews"`
		Errors             []AssetImportError             `json:"errors"`
	} `json:"data"`
}

func withAssetImportChangeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "asset-import-change.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.Department{},
		&model.User{},
		&model.AssetCategory{},
		&model.Asset{},
		&model.ITAsset{},
		&model.ITAssetFlow{},
		&model.OperationLog{},
		&model.AppSetting{},
		&model.License{},
	); err != nil {
		t.Fatalf("migrate import test tables: %v", err)
	}
	model.DB = db
	model.InvalidateDepartmentPathCache()
	license.InvalidateCache()
	t.Cleanup(func() {
		license.InvalidateCache()
		model.InvalidateDepartmentPathCache()
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	return db
}

func seedAssetImportOperator(t *testing.T, db *gorm.DB) model.User {
	t.Helper()
	operator := model.User{
		Username: "import-admin",
		RealName: "导入管理员",
		Role:     model.RoleAdmin,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&operator).Error; err != nil {
		t.Fatalf("create import operator: %v", err)
	}
	return operator
}

func seedAssetImportExisting(t *testing.T, db *gorm.DB, assetNo, sn, modelName, location string) model.ITAsset {
	t.Helper()
	asset := model.ITAsset{
		AssetNo:   assetNo,
		Name:      modelName,
		Model:     modelName,
		Category:  model.CategoryNB,
		Ownership: model.ITAssetOwnershipPublic,
		SN:        sn,
		Brand:     "联想",
		Status:    model.ITAssetStatusIdle,
		Location:  location,
		Specifications: model.Specifications{
			CPU:     "Intel i5",
			Memory:  "16GB",
			Storage: "512GB SSD",
		},
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create existing asset %s: %v", assetNo, err)
	}
	return asset
}

func assetImportChangeRow(assetNo, sn, modelName, location string) []string {
	return []string{
		assetNo,
		modelName,
		"笔记本",
		sn,
		"联想",
		"闲置",
		"公共资产",
		"",
		"",
		location,
		"Intel i5",
		"16GB",
		"512GB SSD",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
	}
}

func buildAssetImportChangeWorkbook(t *testing.T, headers []string, rows ...[]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	t.Cleanup(func() { _ = f.Close() })
	sheet := f.GetSheetName(0)
	if sheet == "" {
		t.Fatal("workbook has no sheet")
	}
	allRows := append([][]string{headers}, rows...)
	for rowIndex, row := range allRows {
		for colIndex, value := range row {
			cell, err := excelize.CoordinatesToCellName(colIndex+1, rowIndex+1)
			if err != nil {
				t.Fatalf("cell name: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, value); err != nil {
				t.Fatalf("set cell %s: %v", cell, err)
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("write workbook: %v", err)
	}
	return buf.Bytes()
}

func performAssetImportChangeRequest(t *testing.T, operator model.User, role string, workbook []byte, fields map[string][]string) (*httptest.ResponseRecorder, assetImportChangeTestResponse) {
	t.Helper()
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "assets.xlsx")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(workbook); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	for key, values := range fields {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatalf("write multipart field %s: %v", key, err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/assets/import", body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	c.Set("user_id", operator.ID)
	c.Set("role", role)
	c.Set("roles", []string{role})
	NewAssetHandler().Import(c)

	var response assetImportChangeTestResponse
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response status=%d body=%s: %v", recorder.Code, recorder.Body.String(), err)
		}
	}
	return recorder, response
}

func findAssetImportChangeField(preview assetImportChangeTestPreview, label string) *assetImportChangeTestField {
	for i := range preview.Fields {
		if preview.Fields[i].Label == label {
			return &preview.Fields[i]
		}
	}
	return nil
}

// Normal path 1: preview exposes the concrete old/new values and remains read-only.
func TestAssetImportChangePreviewShowsFieldDiffWithoutWriting(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	asset := seedAssetImportExisting(t, db, "TY-DZ-16180001", "SN-1618-1", "ThinkPad X13", "上海仓库")
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders,
		assetImportChangeRow(asset.AssetNo, asset.SN, asset.Model, "深圳办公室"),
	)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"preview"}})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("preview failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !response.Data.NeedConfirm || response.Data.UpdatedCount != 1 || len(response.Data.ChangePreviews) != 1 {
		t.Fatalf("unexpected preview summary: %+v", response.Data)
	}
	preview := response.Data.ChangePreviews[0]
	if preview.Row != 2 || preview.AssetNo != asset.AssetNo {
		t.Fatalf("unexpected preview identity: %+v", preview)
	}
	location := findAssetImportChangeField(preview, "存放位置")
	if location == nil || location.Before != "上海仓库" || location.After != "深圳办公室" {
		t.Fatalf("location diff missing or wrong: %+v", preview.Fields)
	}
	var persisted model.ITAsset
	if err := db.First(&persisted, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.Location != "上海仓库" {
		t.Fatalf("preview mutated asset location to %q", persisted.Location)
	}
	var flowCount int64
	db.Model(&model.ITAssetFlow{}).Where("asset_id = ?", asset.ID).Count(&flowCount)
	if flowCount != 0 {
		t.Fatalf("preview created %d flow rows", flowCount)
	}
}

// Normal path 2: a confirmed row is updated and its exact diff is auditable on the asset detail timeline.
func TestAssetImportChangeCommitAppliesSelectedAndRecordsFlow(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	asset := seedAssetImportExisting(t, db, "TY-DZ-16180002", "SN-1618-2", "ThinkPad X13", "上海仓库")
	row := assetImportChangeRow(asset.AssetNo, asset.SN, asset.Model, "深圳办公室")
	row[10] = "Intel i7"
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders, row)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{
		"mode":        {"commit"},
		"change_rows": {"2"},
	})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("commit failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Data.SuccessCount != 1 || response.Data.UpdatedCount != 1 {
		t.Fatalf("unexpected commit summary: %+v", response.Data)
	}
	var persisted model.ITAsset
	if err := db.First(&persisted, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.Location != "深圳办公室" || persisted.Specifications.CPU != "Intel i7" {
		t.Fatalf("selected change not applied: %+v", persisted)
	}
	var flow model.ITAssetFlow
	if err := db.Where("asset_id = ? AND flow_type = ?", asset.ID, model.ITFlowTypeUpdate).First(&flow).Error; err != nil {
		t.Fatalf("load import update flow: %v", err)
	}
	if flow.OperatorID != operator.ID || !strings.Contains(flow.Reason, "Excel导入变更") {
		t.Fatalf("unexpected flow metadata: %+v", flow)
	}
	for _, want := range []string{"存放位置：上海仓库 → 深圳办公室", "CPU：Intel i5 → Intel i7"} {
		if !strings.Contains(flow.Remark, want) {
			t.Fatalf("flow remark %q does not contain %q", flow.Remark, want)
		}
	}
	if !strings.Contains(flow.SnapshotBefore, "上海仓库") || !strings.Contains(flow.SnapshotAfter, "深圳办公室") {
		t.Fatalf("flow snapshots do not preserve before/after: before=%q after=%q", flow.SnapshotBefore, flow.SnapshotAfter)
	}
}

// Boundary 1: matching rows are not reported as changes and do not create noise in the timeline.
func TestAssetImportChangeIdenticalRowIsUnchanged(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	asset := seedAssetImportExisting(t, db, "TY-DZ-16180003", "SN-1618-3", "ThinkPad X13", "上海仓库")
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders,
		assetImportChangeRow(asset.AssetNo, asset.SN, asset.Model, asset.Location),
	)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"preview"}})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("preview failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Data.NeedConfirm || response.Data.UpdatedCount != 0 || response.Data.UnchangedCount != 1 || len(response.Data.ChangePreviews) != 0 {
		t.Fatalf("identical row classified incorrectly: %+v", response.Data)
	}
	var flowCount int64
	db.Model(&model.ITAssetFlow{}).Where("asset_id = ?", asset.ID).Count(&flowCount)
	if flowCount != 0 {
		t.Fatalf("identical preview created %d flow rows", flowCount)
	}
}

// Boundary 2: confirming no changed rows means "new records only".
func TestAssetImportChangeCommitWithoutSelectionImportsNewOnly(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	existing := seedAssetImportExisting(t, db, "TY-DZ-16180004", "SN-1618-4", "ThinkPad X13", "上海仓库")
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders,
		assetImportChangeRow(existing.AssetNo, existing.SN, existing.Model, "深圳办公室"),
		assetImportChangeRow("TY-DZ-16189999", "SN-1618-NEW", "ThinkPad T14", "北京仓库"),
	)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"commit"}})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("commit failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Data.NewCount != 1 || response.Data.UpdatedCount != 0 || response.Data.SkippedChangeCount != 1 {
		t.Fatalf("unexpected new-only summary: %+v", response.Data)
	}
	var persisted model.ITAsset
	if err := db.First(&persisted, existing.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.Location != "上海仓库" {
		t.Fatalf("unselected existing asset was changed to %q", persisted.Location)
	}
	var newAsset model.ITAsset
	if err := db.Where("asset_no = ?", "TY-DZ-16189999").First(&newAsset).Error; err != nil {
		t.Fatalf("new asset was not imported: %v", err)
	}
}

// Boundary 3: selection is evaluated per Excel row, not as an all-or-nothing replacement.
func TestAssetImportChangeCommitUpdatesOnlySelectedRows(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	first := seedAssetImportExisting(t, db, "TY-DZ-16180005", "SN-1618-5", "ThinkPad X13", "上海仓库")
	second := seedAssetImportExisting(t, db, "TY-DZ-16180006", "SN-1618-6", "ThinkPad T14", "北京仓库")
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders,
		assetImportChangeRow(first.AssetNo, first.SN, first.Model, "深圳办公室"),
		assetImportChangeRow(second.AssetNo, second.SN, second.Model, "广州仓库"),
	)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{
		"mode":        {"commit"},
		"change_rows": {"3"},
	})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("commit failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Data.UpdatedCount != 1 || response.Data.SkippedChangeCount != 1 {
		t.Fatalf("unexpected selective summary: %+v", response.Data)
	}
	var firstPersisted, secondPersisted model.ITAsset
	if err := db.First(&firstPersisted, first.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&secondPersisted, second.ID).Error; err != nil {
		t.Fatal(err)
	}
	if firstPersisted.Location != "上海仓库" || secondPersisted.Location != "广州仓库" {
		t.Fatalf("selection was not respected: first=%q second=%q", firstPersisted.Location, secondPersisted.Location)
	}
}

// Error input 1: an asset number and SN resolving to different assets remains an error and writes nothing.
func TestAssetImportChangePreviewRejectsSplitAssetNoAndSNMatch(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	first := seedAssetImportExisting(t, db, "TY-DZ-16180007", "SN-1618-7", "ThinkPad X13", "上海仓库")
	second := seedAssetImportExisting(t, db, "TY-DZ-16180008", "SN-1618-8", "ThinkPad T14", "北京仓库")
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders,
		assetImportChangeRow(first.AssetNo, second.SN, first.Model, "深圳办公室"),
	)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"preview"}})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("preview failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Data.FailCount != 1 || len(response.Data.Errors) == 0 || !strings.Contains(response.Data.Errors[0].Message, "分别命中不同资产") {
		t.Fatalf("split match was not reported: %+v", response.Data)
	}
	var firstPersisted, secondPersisted model.ITAsset
	_ = db.First(&firstPersisted, first.ID).Error
	_ = db.First(&secondPersisted, second.ID).Error
	if firstPersisted.Location != first.Location || secondPersisted.Location != second.Location {
		t.Fatalf("split match mutated assets: first=%q second=%q", firstPersisted.Location, secondPersisted.Location)
	}
}

// Error input 2: a bad row does not make other valid rows persist during preview.
func TestAssetImportChangePreviewWithRowErrorsDoesNotPartiallyWrite(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	valid := assetImportChangeRow("TY-DZ-16180009", "SN-1618-9", "ThinkPad X13", "上海仓库")
	invalid := assetImportChangeRow("TY-DZ-16180010", "", "ThinkPad T14", "北京仓库")
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders, valid, invalid)

	recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"preview"}})
	if recorder.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("preview failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Data.NewCount != 1 || response.Data.FailCount != 1 {
		t.Fatalf("unexpected mixed preview summary: %+v", response.Data)
	}
	var count int64
	db.Model(&model.ITAsset{}).Where("asset_no IN ?", []string{"TY-DZ-16180009", "TY-DZ-16180010"}).Count(&count)
	if count != 0 {
		t.Fatalf("preview persisted %d rows despite being read-only", count)
	}
}

// Error input 3: invalid headers stop before classification or persistence.
func TestAssetImportChangePreviewRejectsInvalidHeaders(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	headers := append([]string(nil), assetTemplateHeaders...)
	headers[0] = "错误资产编号"
	workbook := buildAssetImportChangeWorkbook(t, headers,
		assetImportChangeRow("TY-DZ-16180011", "SN-1618-11", "ThinkPad X13", "上海仓库"),
	)

	recorder, _ := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"preview"}})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid header status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var count int64
	db.Model(&model.ITAsset{}).Where("asset_no = ?", "TY-DZ-16180011").Count(&count)
	if count != 0 {
		t.Fatalf("invalid header persisted %d assets", count)
	}
}

// Error input 4: a caller without import permission cannot use commit mode to bypass the UI.
func TestAssetImportChangeCommitRejectsUnauthorizedUser(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders,
		assetImportChangeRow("TY-DZ-16180012", "SN-1618-12", "ThinkPad X13", "上海仓库"),
	)

	recorder, _ := performAssetImportChangeRequest(t, operator, model.RoleEmployee, workbook, map[string][]string{"mode": {"commit"}})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("unauthorized commit status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var count int64
	db.Model(&model.ITAsset{}).Where("asset_no = ?", "TY-DZ-16180012").Count(&count)
	if count != 0 {
		t.Fatalf("unauthorized commit persisted %d assets", count)
	}
}
