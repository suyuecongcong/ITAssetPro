package license_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ITAssetPro/internal/handler"
	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	h := handler.NewLicenseHandler()

	// 模拟认证中间件，设置 user_id 和 role
	authMiddleware := func(c *gin.Context) {
		c.Set("user_id", int64(1))
		c.Set("role", "admin")
		c.Next()
	}

	api := r.Group("/admin/license")
	api.Use(authMiddleware)
	{
		api.GET("/device", h.GetDeviceCode)
		api.POST("/activate", h.Activate)
		api.GET("/status", h.GetStatus)
	}

	return r
}

func TestHandler_GetDeviceCode(t *testing.T) {
	r := setupRouter()

	req, _ := http.NewRequest(http.MethodGet, "/admin/license/device", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["code"] != float64(0) {
		t.Errorf("expected code=0, got %v", resp["code"])
	}

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("expected data to be a map")
	}

	deviceCode, _ := data["device_code"].(string)
	if deviceCode == "" {
		t.Error("expected non-empty device_code")
	}
	if len(deviceCode) < 10 {
		t.Errorf("device_code too short: %s", deviceCode)
	}
}

func TestHandler_Activate_EmptyRequest(t *testing.T) {
	r := setupRouter()

	body := bytes.NewBufferString(`{}`)
	req, _ := http.NewRequest(http.MethodPost, "/admin/license/activate", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["code"] != float64(400) {
		t.Errorf("expected code=400, got %v", resp["code"])
	}
}

func TestHandler_Activate_InvalidKey(t *testing.T) {
	r := setupRouter()

	body := bytes.NewBufferString(`{"license_key": "INVALID_KEY"}`)
	req, _ := http.NewRequest(http.MethodPost, "/admin/license/activate", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["code"] != float64(400) {
		t.Errorf("expected code=400, got %v", resp["code"])
	}
}

func TestHandler_GetStatus(t *testing.T) {
	// 清空授权表确保社区版状态
	model.DB.Exec("DELETE FROM licenses")
	license.InvalidateCache()

	r := setupRouter()

	req, _ := http.NewRequest(http.MethodGet, "/admin/license/status", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp["code"] != float64(0) {
		t.Errorf("expected code=0, got %v", resp["code"])
	}

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("expected data to be a map")
	}

	if data["version"] != "社区版" {
		t.Errorf("expected version=社区版, got %v", data["version"])
	}
	if data["is_licensed"] != false {
		t.Error("expected is_licensed=false")
	}
}
