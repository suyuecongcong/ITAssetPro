package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withAdminAssetRegressionDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "admin-asset-regression.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(&model.AdminAsset{}, &model.AdminAssetFlow{}); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	return db
}

func adminAssetRegressionContext(method, path string, body interface{}, role string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	encoded, _ := json.Marshal(body)
	c.Request = httptest.NewRequest(method, path, strings.NewReader(string(encoded)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", int64(9001))
	c.Set("role", role)
	c.Set("roles", []string{role})
	return c, recorder
}

func TestCreateAdminAssetRejectsUnknownStatusWithoutPersisting(t *testing.T) {
	db := withAdminAssetRegressionDB(t)
	c, recorder := adminAssetRegressionContext(http.MethodPost, "/api/admin-assets", map[string]interface{}{
		"category": "办公家具",
		"name":     "测试资产",
		"status":   "unknown",
	}, model.RoleAdmin)

	NewAdminAssetHandler().Create(c)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", recorder.Code, recorder.Body.String())
	}
	var count int64
	db.Model(&model.AdminAsset{}).Count(&count)
	if count != 0 {
		t.Fatalf("persisted %d assets after rejected create", count)
	}
}

func TestUpdateAdminAssetRejectsStatusWithoutMutatingAsset(t *testing.T) {
	db := withAdminAssetRegressionDB(t)
	asset := model.AdminAsset{ID: 9002, AssetNo: "XZ-9002", Category: "办公家具", Name: "测试资产", Status: model.ITAssetStatusIdle}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	c, recorder := adminAssetRegressionContext(http.MethodPut, "/api/admin-assets/9002", map[string]interface{}{
		"status": model.ITAssetStatusInUse,
	}, model.RoleAdmin)
	c.Params = gin.Params{{Key: "id", Value: "9002"}}

	NewAdminAssetHandler().Update(c)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", recorder.Code, recorder.Body.String())
	}
	var got model.AdminAsset
	if err := db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusIdle {
		t.Fatalf("status=%q after rejected update, want %q", got.Status, model.ITAssetStatusIdle)
	}
}

func TestCheckoutConsumableRequiresAdminAssetPermission(t *testing.T) {
	withAdminAssetRegressionDB(t)
	c, recorder := adminAssetRegressionContext(http.MethodPost, "/api/admin-consumables/checkout", map[string]interface{}{}, model.RoleEmployee)

	NewAdminAssetHandler().CheckoutConsumable(c)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}
}
