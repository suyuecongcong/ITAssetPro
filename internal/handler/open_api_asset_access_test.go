package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withOpenAPIAssetAccessTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "open-api-asset-access.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.ITAsset{}, &model.ITAssetFlow{}, &model.APIKey{}, &model.License{}, &model.AppSetting{}); err != nil {
		t.Fatalf("migrate open API fixtures: %v", err)
	}
	model.DB = db
	license.InvalidateCache()
	t.Cleanup(func() {
		license.InvalidateCache()
		model.DB = previousDB
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

type openAPIAssetFixture struct {
	pc       model.ITAsset
	notebook model.ITAsset
	first    model.User
	second   model.User
	operator model.User
}

func seedOpenAPIAssetFixture(t *testing.T, db *gorm.DB) openAPIAssetFixture {
	t.Helper()
	fixture := openAPIAssetFixture{
		first:    model.User{Username: "api-first", RealName: "第一领用人", Role: model.RoleEmployee, Status: model.UserStatusActive},
		second:   model.User{Username: "api-second", RealName: "第二领用人", Role: model.RoleEmployee, Status: model.UserStatusActive},
		operator: model.User{Username: "api-operator", RealName: "内部操作人", Role: model.RoleAdmin, Status: model.UserStatusActive},
	}
	for _, user := range []*model.User{&fixture.first, &fixture.second, &fixture.operator} {
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user %s: %v", user.Username, err)
		}
	}
	fixture.pc = model.ITAsset{
		AssetNo: "API-PC-001", Category: model.CategoryPC, Name: "API Desktop", SN: "SN-PC-001",
		Status:         model.ITAssetStatusInUse,
		Specifications: model.Specifications{CPU: "Intel i5", Memory: "16GB", Storage: "512GB SSD", GPU: "Integrated"},
	}
	fixture.notebook = model.ITAsset{
		AssetNo: "API-NB-001", Category: model.CategoryNB, Name: "API Notebook", SN: "SN-NB-001",
		Status:         model.ITAssetStatusIdle,
		Specifications: model.Specifications{CPU: "AMD R7", Memory: "32GB", Storage: "1TB SSD", GPU: "RTX 4060"},
	}
	for _, asset := range []*model.ITAsset{&fixture.pc, &fixture.notebook} {
		if err := db.Create(asset).Error; err != nil {
			t.Fatalf("create asset %s: %v", asset.AssetNo, err)
		}
	}
	return fixture
}

func newOpenAPIAssetContext(method, target string, body interface{}, categories model.StringList) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	var requestBody *bytes.Reader
	if body == nil {
		requestBody = bytes.NewReader(nil)
	} else {
		encoded, _ := json.Marshal(body)
		requestBody = bytes.NewReader(encoded)
	}
	c.Request = httptest.NewRequest(method, target, requestBody)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("api_key_asset_categories", categories)
	return c, rec
}

func decodeOpenAPIResponse(t *testing.T, rec *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return payload
}

func responseCode(t *testing.T, payload map[string]interface{}) int {
	t.Helper()
	value, ok := payload["code"].(float64)
	if !ok {
		t.Fatalf("response code missing: %#v", payload)
	}
	return int(value)
}

func TestOpenAPIAssetCategoryAccess(t *testing.T) {
	t.Run("normal/list only returns categories assigned to the key", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets?page=1&page_size=100", nil, model.StringList{model.CategoryPC})

		NewOpenAPIHandler().ListAssets(c)

		payload := decodeOpenAPIResponse(t, rec)
		if responseCode(t, payload) != 0 || int(payload["total"].(float64)) != 1 {
			t.Fatalf("unexpected filtered list response: %s", rec.Body.String())
		}
		items := payload["data"].([]interface{})
		if items[0].(map[string]interface{})["category"] != model.CategoryPC {
			t.Fatalf("returned disallowed category: %#v", items[0])
		}
	})

	t.Run("normal/lookup by serial number returns hardware specifications", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets/by-sn/"+fixture.notebook.SN, nil, model.StringList{model.CategoryNB})
		c.Params = gin.Params{{Key: "sn", Value: fixture.notebook.SN}}

		NewOpenAPIHandler().GetAssetBySN(c)

		payload := decodeOpenAPIResponse(t, rec)
		data := payload["data"].(map[string]interface{})
		specs := data["specifications"].(map[string]interface{})
		if responseCode(t, payload) != 0 || specs["cpu"] != "AMD R7" || specs["memory"] != "32GB" {
			t.Fatalf("unexpected SN lookup response: %s", rec.Body.String())
		}
	})

	t.Run("boundary/wildcard category permits every asset category", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets?page_size=100", nil, model.StringList{"*"})

		NewOpenAPIHandler().ListAssets(c)

		payload := decodeOpenAPIResponse(t, rec)
		if responseCode(t, payload) != 0 || int(payload["total"].(float64)) != 2 {
			t.Fatalf("wildcard should return both categories: %s", rec.Body.String())
		}
	})

	t.Run("error/empty category whitelist denies asset access", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets", nil, nil)

		NewOpenAPIHandler().ListAssets(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != http.StatusForbidden {
			t.Fatalf("code=%d, want 403; body=%s", code, rec.Body.String())
		}
	})

	t.Run("error/lookup rejects an asset category not assigned to the key", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets/by-sn/"+fixture.notebook.SN, nil, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.notebook.SN}}

		NewOpenAPIHandler().GetAssetBySN(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != http.StatusForbidden {
			t.Fatalf("code=%d, want 403; body=%s", code, rec.Body.String())
		}
	})
}

func TestOpenAPIAssetAssigneeHistory(t *testing.T) {
	t.Run("normal/history contains only assignee changes", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		flows := []model.ITAssetFlow{
			{AssetID: fixture.pc.ID, FlowType: model.ITFlowTypeOutbound, ToUserID: &fixture.first.ID, OperatorID: fixture.operator.ID, Reason: "sensitive outbound reason", CreatedAt: time.Now().Add(-3 * time.Hour)},
			{AssetID: fixture.pc.ID, FlowType: model.ITFlowTypeUpdate, OperatorID: fixture.operator.ID, Reason: "hardware only", CreatedAt: time.Now().Add(-2 * time.Hour)},
			{AssetID: fixture.pc.ID, FlowType: model.ITFlowTypeTransfer, FromUserID: &fixture.first.ID, ToUserID: &fixture.second.ID, OperatorID: fixture.operator.ID, CreatedAt: time.Now().Add(-time.Hour)},
			{AssetID: fixture.pc.ID, FlowType: model.ITFlowTypeReturn, FromUserID: &fixture.second.ID, OperatorID: fixture.operator.ID, CreatedAt: time.Now()},
		}
		if err := db.Create(&flows).Error; err != nil {
			t.Fatal(err)
		}
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets/by-sn/"+fixture.pc.SN+"/assignee-history", nil, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.pc.SN}}

		NewOpenAPIHandler().ListAssetAssigneeHistory(c)

		payload := decodeOpenAPIResponse(t, rec)
		data := payload["data"].(map[string]interface{})
		items := data["items"].([]interface{})
		if len(items) != 3 {
			t.Fatalf("history length=%d, want 3; body=%s", len(items), rec.Body.String())
		}
		for _, raw := range items {
			item := raw.(map[string]interface{})
			if _, leaksOperator := item["operator"]; leaksOperator {
				t.Fatalf("history leaked operator: %#v", item)
			}
			if _, leaksReason := item["reason"]; leaksReason {
				t.Fatalf("history leaked reason: %#v", item)
			}
			if item["from_user"] == nil && item["to_user"] == nil {
				t.Fatalf("non-assignee history returned: %#v", item)
			}
		}
	})

	t.Run("boundary/asset without assignee changes returns an empty list", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		if err := db.Create(&model.ITAssetFlow{AssetID: fixture.pc.ID, FlowType: model.ITFlowTypeUpdate, OperatorID: fixture.operator.ID}).Error; err != nil {
			t.Fatal(err)
		}
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets/by-sn/"+fixture.pc.SN+"/assignee-history", nil, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.pc.SN}}

		NewOpenAPIHandler().ListAssetAssigneeHistory(c)

		payload := decodeOpenAPIResponse(t, rec)
		items := payload["data"].(map[string]interface{})["items"].([]interface{})
		if len(items) != 0 {
			t.Fatalf("history should be empty: %s", rec.Body.String())
		}
	})

	t.Run("error/unknown serial number returns not found", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodGet, "/open/v1/assets/by-sn/UNKNOWN/assignee-history", nil, model.StringList{"*"})
		c.Params = gin.Params{{Key: "sn", Value: "UNKNOWN"}}

		NewOpenAPIHandler().ListAssetAssigneeHistory(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != http.StatusNotFound {
			t.Fatalf("code=%d, want 404; body=%s", code, rec.Body.String())
		}
	})
}

func TestOpenAPIAssetSpecificationWriteback(t *testing.T) {
	t.Run("normal/partial update preserves unspecified hardware fields", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodPut, "/open/v1/assets/by-sn/"+fixture.pc.SN+"/specifications", map[string]interface{}{
			"cpu": " Intel i9 ", "memory": "64GB",
		}, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.pc.SN}}

		NewOpenAPIHandler().UpdateAssetSpecificationsBySN(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != 0 {
			t.Fatalf("writeback failed: %s", rec.Body.String())
		}
		var updated model.ITAsset
		if err := db.First(&updated, fixture.pc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if updated.Specifications.CPU != "Intel i9" || updated.Specifications.Memory != "64GB" || updated.Specifications.Storage != "512GB SSD" || updated.Specifications.GPU != "Integrated" {
			t.Fatalf("unexpected specifications after partial update: %#v", updated.Specifications)
		}
	})

	t.Run("boundary/explicit empty value clears one hardware field", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodPut, "/open/v1/assets/by-sn/"+fixture.pc.SN+"/specifications", map[string]interface{}{"gpu": ""}, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.pc.SN}}

		NewOpenAPIHandler().UpdateAssetSpecificationsBySN(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != 0 {
			t.Fatalf("clear writeback failed: %s", rec.Body.String())
		}
		var updated model.ITAsset
		db.First(&updated, fixture.pc.ID)
		if updated.Specifications.GPU != "" || updated.Specifications.CPU != "Intel i5" {
			t.Fatalf("unexpected specifications after clear: %#v", updated.Specifications)
		}
	})

	t.Run("error/request without hardware fields is rejected", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodPut, "/open/v1/assets/by-sn/"+fixture.pc.SN+"/specifications", map[string]interface{}{}, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.pc.SN}}

		NewOpenAPIHandler().UpdateAssetSpecificationsBySN(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != http.StatusBadRequest {
			t.Fatalf("code=%d, want 400; body=%s", code, rec.Body.String())
		}
	})

	t.Run("error/oversized hardware field is rejected without mutation", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodPut, "/open/v1/assets/by-sn/"+fixture.pc.SN+"/specifications", map[string]interface{}{"storage": strings.Repeat("x", 501)}, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.pc.SN}}

		NewOpenAPIHandler().UpdateAssetSpecificationsBySN(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != http.StatusBadRequest {
			t.Fatalf("code=%d, want 400; body=%s", code, rec.Body.String())
		}
		var unchanged model.ITAsset
		db.First(&unchanged, fixture.pc.ID)
		if unchanged.Specifications.Storage != "512GB SSD" {
			t.Fatalf("rejected request mutated storage: %q", unchanged.Specifications.Storage)
		}
	})

	t.Run("error/category whitelist also protects writeback", func(t *testing.T) {
		db := withOpenAPIAssetAccessTestDB(t)
		fixture := seedOpenAPIAssetFixture(t, db)
		c, rec := newOpenAPIAssetContext(http.MethodPut, "/open/v1/assets/by-sn/"+fixture.notebook.SN+"/specifications", map[string]interface{}{"memory": "128GB"}, model.StringList{model.CategoryPC})
		c.Params = gin.Params{{Key: "sn", Value: fixture.notebook.SN}}

		NewOpenAPIHandler().UpdateAssetSpecificationsBySN(c)

		if code := responseCode(t, decodeOpenAPIResponse(t, rec)); code != http.StatusForbidden {
			t.Fatalf("code=%d, want 403; body=%s", code, rec.Body.String())
		}
	})
}

func TestCreateAPIKeyPersistsAssetCategoryPermissions(t *testing.T) {
	db := withOpenAPIAssetAccessTestDB(t)
	c, rec := newOpenAPIAssetContext(http.MethodPost, "/admin/api/api-keys", map[string]interface{}{
		"name":             "hardware integration",
		"scopes":           []string{model.ScopeAssetsRead, model.ScopeAssetAssigneeHistoryRead, model.ScopeAssetSpecificationsWrite},
		"asset_categories": []string{model.CategoryPC, model.CategoryNB},
		"rate_limit":       120,
	}, nil)
	c.Set("user_id", int64(99))

	(&AdminHandler{}).CreateAPIKey(c)

	payload := decodeOpenAPIResponse(t, rec)
	if responseCode(t, payload) != 0 {
		t.Fatalf("create API key failed: %s", rec.Body.String())
	}
	plain := payload["data"].(map[string]interface{})["plain_key"].(string)
	if !strings.HasPrefix(plain, "itap_") {
		t.Fatalf("plain key=%q, want itap_ prefix", plain)
	}
	var stored model.APIKey
	if err := db.First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Join(stored.AssetCategories, ",") != model.CategoryPC+","+model.CategoryNB {
		t.Fatalf("stored categories=%v", stored.AssetCategories)
	}
}
