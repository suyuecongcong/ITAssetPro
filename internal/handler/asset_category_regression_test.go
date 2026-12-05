package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withAssetCategoryRegressionDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "asset-category-regression.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&model.Department{},
		&model.User{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.AppSetting{},
		&model.AssetCategory{},
		&model.ITAsset{},
		&model.OperationLog{},
	); err != nil {
		t.Fatalf("migrate asset category regression tables: %v", err)
	}
	model.DB = db
	model.InvalidateDepartmentPathCache()
	t.Cleanup(func() {
		model.InvalidateDepartmentPathCache()
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	return db
}

func createAssetCategoryRegressionUser(t *testing.T, db *gorm.DB) model.User {
	t.Helper()
	user := model.User{
		Username: "asset-category-admin",
		RealName: "资产类别管理员",
		Role:     model.RoleAdmin,
		Status:   model.UserStatusActive,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create regression user: %v", err)
	}
	return user
}

func renderAssetCategoryEditOptions(t *testing.T, user model.User) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.SetHTMLTemplate(testHTMLTemplate(t))
	engine.GET("/assets", func(c *gin.Context) {
		c.Set("user_id", user.ID)
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		NewAssetHandler().ListPage(c)
	})

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/assets", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("render asset list page: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	start := strings.Index(body, `<select id="editAssetCategory"`)
	if start < 0 {
		t.Fatal("rendered page is missing editAssetCategory select")
	}
	endOffset := strings.Index(body[start:], "</select>")
	if endOffset < 0 {
		t.Fatal("rendered editAssetCategory select is not closed")
	}
	return body[start : start+endOffset+len("</select>")]
}

func TestAssetEditCategoryOptionsUseConfiguredITCategories(t *testing.T) {
	db := withAssetCategoryRegressionDB(t)
	user := createAssetCategoryRegressionUser(t, db)
	categories := []model.AssetCategory{
		{Value: "CAM", Label: "摄像机", AssetType: model.AssetTypeIT, SortOrder: 5},
		{Value: model.CategoryPC, Label: "台式机", AssetType: model.AssetTypeIT, BuiltIn: true, SortOrder: 10},
		{Value: "SPECIAL", Label: "安全<设备>", AssetType: model.AssetTypeIT, SortOrder: 20},
		{Value: "GENERAL_ONLY", Label: "通用物料类别", AssetType: model.AssetTypeGeneral, SortOrder: 1},
		{Value: "", Label: "无效空编码", AssetType: model.AssetTypeIT, SortOrder: 2},
	}
	for i := range categories {
		if err := db.Create(&categories[i]).Error; err != nil {
			t.Fatalf("create category %q: %v", categories[i].Value, err)
		}
	}
	if err := db.Exec(
		"INSERT INTO asset_categories (value, label, asset_type, sort_order, built_in, returnable, repairable, finance_required, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"LEGACY", "历史自建类别", "", 30, false, true, false, false,
	).Error; err != nil {
		t.Fatalf("create legacy category: %v", err)
	}

	options := renderAssetCategoryEditOptions(t, user)

	t.Run("normal/built-in IT category remains selectable", func(t *testing.T) {
		if !strings.Contains(options, `value="PC"`) || !strings.Contains(options, "台式机") {
			t.Fatalf("built-in IT category missing from edit options: %s", options)
		}
	})
	t.Run("normal/custom IT category is selectable", func(t *testing.T) {
		if !strings.Contains(options, `value="CAM"`) || !strings.Contains(options, "摄像机") {
			t.Fatalf("custom IT category missing from edit options: %s", options)
		}
	})
	t.Run("boundary/legacy category with blank asset type is selectable", func(t *testing.T) {
		if !strings.Contains(options, `value="LEGACY"`) || !strings.Contains(options, "历史自建类别") {
			t.Fatalf("legacy IT category missing from edit options: %s", options)
		}
	})
	t.Run("boundary/configured sort order controls option order", func(t *testing.T) {
		customIndex := strings.Index(options, `value="CAM"`)
		builtInIndex := strings.Index(options, `value="PC"`)
		if customIndex < 0 || builtInIndex < 0 || customIndex >= builtInIndex {
			t.Fatalf("category order does not follow sort_order: custom=%d built_in=%d options=%s", customIndex, builtInIndex, options)
		}
	})
	t.Run("boundary/category labels are HTML escaped", func(t *testing.T) {
		if !strings.Contains(options, "安全&lt;设备&gt;") || strings.Contains(options, "安全<设备>") {
			t.Fatalf("category label is not safely escaped: %s", options)
		}
	})
	t.Run("error/general asset category is excluded from IT asset editing", func(t *testing.T) {
		if strings.Contains(options, "GENERAL_ONLY") || strings.Contains(options, "通用物料类别") {
			t.Fatalf("general asset category leaked into IT edit options: %s", options)
		}
	})
	t.Run("error/category with blank value is excluded", func(t *testing.T) {
		if strings.Contains(options, "无效空编码") {
			t.Fatalf("blank-value category leaked into edit options: %s", options)
		}
	})
}

func exportAssetCategoryRows(t *testing.T, user model.User) map[string]string {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/assets/export?fields=asset_no,category", nil)
	c.Set("user_id", user.ID)
	c.Set("role", model.RoleAdmin)
	c.Set("roles", []string{model.RoleAdmin})
	NewAssetHandler().ExportData(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("export assets: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	workbook, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatalf("open exported workbook: %v", err)
	}
	t.Cleanup(func() { _ = workbook.Close() })
	rows, err := workbook.GetRows("资产清单")
	if err != nil {
		t.Fatalf("read exported asset sheet: %v", err)
	}
	result := make(map[string]string, len(rows))
	for _, row := range rows[1:] {
		if len(row) == 0 {
			continue
		}
		category := ""
		if len(row) > 1 {
			category = row[1]
		}
		result[row[0]] = category
	}
	return result
}

func TestAssetExportUsesConfiguredCategoryLabels(t *testing.T) {
	db := withAssetCategoryRegressionDB(t)
	user := createAssetCategoryRegressionUser(t, db)
	categories := []model.AssetCategory{
		{Value: model.CategoryPC, Label: "台式机", AssetType: model.AssetTypeIT, BuiltIn: true, SortOrder: 10},
		{Value: "CAM", Label: "摄像机", AssetType: model.AssetTypeIT, SortOrder: 20},
		{Value: "NO_LABEL", Label: "", AssetType: model.AssetTypeIT, SortOrder: 30},
	}
	for i := range categories {
		if err := db.Create(&categories[i]).Error; err != nil {
			t.Fatalf("create export category %q: %v", categories[i].Value, err)
		}
	}
	assets := []model.ITAsset{
		{AssetNo: "ASSET-PC", Name: "内置类别资产", Category: model.CategoryPC, SN: "SN-PC", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-CUSTOM", Name: "自建类别资产", Category: "CAM", SN: "SN-CUSTOM", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-SPACED", Name: "带空格类别资产", Category: "  CAM  ", SN: "SN-SPACED", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-CASE", Name: "大小写类别资产", Category: "cam", SN: "SN-CASE", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-UNKNOWN", Name: "未知类别资产", Category: "LEGACY_REMOVED", SN: "SN-UNKNOWN", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-DELETED-BUILTIN", Name: "已删除内置类别资产", Category: model.CategoryNB, SN: "SN-DELETED-BUILTIN", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-LEGACY-ALIAS", Name: "历史别名类别资产", Category: "desktop", SN: "SN-LEGACY-ALIAS", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-BLANK", Name: "空类别资产", Category: "", SN: "SN-BLANK", Status: model.ITAssetStatusIdle},
		{AssetNo: "ASSET-NO-LABEL", Name: "空标签类别资产", Category: "NO_LABEL", SN: "SN-NO-LABEL", Status: model.ITAssetStatusIdle},
	}
	for i := range assets {
		if err := db.Create(&assets[i]).Error; err != nil {
			t.Fatalf("create export asset %q: %v", assets[i].AssetNo, err)
		}
	}

	rows := exportAssetCategoryRows(t, user)
	tests := []struct {
		name    string
		assetNo string
		want    string
	}{
		{name: "normal/built-in category exports its Chinese label", assetNo: "ASSET-PC", want: "台式机"},
		{name: "normal/custom category exports its configured label", assetNo: "ASSET-CUSTOM", want: "摄像机"},
		{name: "boundary/surrounding whitespace still resolves the configured label", assetNo: "ASSET-SPACED", want: "摄像机"},
		{name: "boundary/category code matching is case insensitive", assetNo: "ASSET-CASE", want: "摄像机"},
		{name: "error/unknown category preserves the original value", assetNo: "ASSET-UNKNOWN", want: "LEGACY_REMOVED"},
		{name: "error/deleted built-in category preserves the original value", assetNo: "ASSET-DELETED-BUILTIN", want: model.CategoryNB},
		{name: "error/unconfigured legacy alias preserves the original value", assetNo: "ASSET-LEGACY-ALIAS", want: "desktop"},
		{name: "error/blank category remains blank", assetNo: "ASSET-BLANK", want: ""},
		{name: "error/category with blank label falls back to its value", assetNo: "ASSET-NO-LABEL", want: "NO_LABEL"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := rows[test.assetNo]
			if !ok {
				t.Fatalf("exported workbook is missing asset %q: %#v", test.assetNo, rows)
			}
			if got != test.want {
				t.Fatalf("exported category for %s = %q, want %q", test.assetNo, got, test.want)
			}
		})
	}
}
