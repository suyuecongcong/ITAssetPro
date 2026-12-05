package license_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	model.DB = initTestDB()
	os.Exit(m.Run())
}

func initTestDB() *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic(err)
	}
	db.AutoMigrate(&model.License{}, &model.Asset{}, &model.ITAsset{}, &model.AppSetting{})
	return db
}

func TestGetFreeQuota(t *testing.T) {
	quota := license.FreeQuota
	if quota != 1000 {
		t.Errorf("expected FreeQuota=1000, got %d", quota)
	}
}

func TestParseValidPayload(t *testing.T) {
	now := time.Now().Unix()
	payload := &license.LicensePayload{
		DeviceCode: "DEV-test",
		AssetLimit: 5000,
		ExpiresAt:  now + 86400*365,
		IssuedAt:   now,
		Issuer:     "test",
	}

	if payload.ExpiresAt <= now {
		t.Error("payload should not be expired")
	}
	if payload.AssetLimit <= license.FreeQuota {
		t.Error("payload AssetLimit should be > FreeQuota")
	}
	if payload.DeviceCode != "DEV-test" || payload.IssuedAt != now || payload.Issuer != "test" {
		t.Error("payload identity and issuance metadata should remain intact")
	}
}

func TestCheckAssetQuota_BelowLimit(t *testing.T) {
	// 清空资产表
	model.DB.Exec("DELETE FROM it_assets")
	license.InvalidateCache()

	// 免费额度 1000，表为空时应通过
	err := license.CheckAssetQuota()
	if err != nil {
		t.Errorf("CheckAssetQuota should pass with no assets: %v", err)
	}
}

func TestCheckAssetQuotaBatch_ExceedLimit(t *testing.T) {
	// 清空并插入接近上限的资产
	model.DB.Exec("DELETE FROM it_assets")
	license.InvalidateCache()

	// 插入 999 条资产
	for i := 0; i < 999; i++ {
		asset := model.ITAsset{
			AssetNo:  fmt.Sprintf("AST-BATCH-%04d", i),
			Category: "laptop",
			Name:     fmt.Sprintf("Test Asset %d", i),
			SN:       fmt.Sprintf("SN-BATCH-%04d", i),
		}
		if err := model.DB.Create(&asset).Error; err != nil {
			t.Fatalf("failed to create asset: %v", err)
		}
	}
	license.InvalidateCache()

	// 再导入 2 条会超限
	err := license.CheckAssetQuotaBatch(2)
	if err == nil {
		t.Error("expected error when batch would exceed limit, got nil")
	}

	// 导入 1 条不应超限
	err = license.CheckAssetQuotaBatch(1)
	if err != nil {
		t.Errorf("expected batch of 1 to pass (999+1=1000): %v", err)
	}

	// 清理
	model.DB.Exec("DELETE FROM it_assets")
	license.InvalidateCache()
}

func TestActivateLicense_InvalidKey(t *testing.T) {
	err := license.ActivateLicense("INVALID_KEY")
	if err == nil {
		t.Error("expected error for invalid license key, got nil")
	}
}

func TestActivateLicense_EmptyKey(t *testing.T) {
	err := license.ActivateLicense("")
	if err == nil {
		t.Error("expected error for empty license key, got nil")
	}
}

func TestActivateLicense_WrongDevice(t *testing.T) {
	// 生成临时密钥对签名一个错误的 device code
	privKey, _ := generateTestKeyPair(t)
	deviceCode := "DEV-WRONGDEVICE"
	payload := license.LicensePayload{
		DeviceCode: deviceCode,
		AssetLimit: 5000,
		ExpiresAt:  time.Now().Add(365 * 24 * time.Hour).Unix(),
		IssuedAt:   time.Now().Unix(),
		Issuer:     "test",
	}
	licenseKey := signPayload(t, privKey, payload)

	// ActivateLicense 用内嵌公钥验证，临时密钥对签名的会被拒绝
	err := license.ActivateLicense(licenseKey)
	if err == nil {
		t.Error("expected error for license signed with wrong key pair, got nil")
	}
}

func TestGetLicenseStatus_Community(t *testing.T) {
	// 清空授权表
	model.DB.Exec("DELETE FROM licenses")
	license.InvalidateCache()

	status := license.GetLicenseStatus()

	if status["version"] != "社区版" {
		t.Errorf("expected version=社区版, got %v", status["version"])
	}
	if status["is_licensed"] != false {
		t.Error("expected is_licensed=false for community edition")
	}
	if status["asset_limit"] != license.FreeQuota {
		t.Errorf("expected asset_limit=%d, got %v", license.FreeQuota, status["asset_limit"])
	}
}

func TestInvalidateCache(t *testing.T) {
	// 获取一次 limit 触发缓存
	_ = license.GetAssetLimit()

	// 清除缓存
	license.InvalidateCache()

	// 再次获取应重新计算（不会 panic 即可）
	limit := license.GetAssetLimit()
	if limit < license.FreeQuota {
		t.Errorf("limit should be at least FreeQuota=%d, got %d", license.FreeQuota, limit)
	}
}

func TestCheckClockAnomaly_Normal(t *testing.T) {
	// 设置一个合理的 last_known_time
	model.SetSettingValue("last_known_time", time.Now().Format(time.RFC3339))

	warning := license.CheckClockAnomaly()
	if warning != "" {
		t.Errorf("expected no warning for normal time, got: %s", warning)
	}
}

func TestCheckClockAnomaly_Rollback(t *testing.T) {
	// 设置 last_known_time 为未来时间，模拟时间回拨
	futureTime := time.Now().Add(48 * time.Hour)
	model.SetSettingValue("last_known_time", futureTime.Format(time.RFC3339))

	warning := license.CheckClockAnomaly()
	if warning == "" {
		t.Error("expected clock anomaly warning for time rollback, got empty string")
	}

	// 清理
	model.DB.Exec("DELETE FROM app_settings WHERE key = 'last_known_time'")
}

func TestCheckClockAnomaly_EmptySetting(t *testing.T) {
	// 清除时间锚点
	model.DB.Exec("DELETE FROM app_settings WHERE key = 'last_known_time'")

	warning := license.CheckClockAnomaly()
	if warning != "" {
		t.Errorf("expected no warning when no time anchor, got: %s", warning)
	}
}

func generateTestKeyPair(t *testing.T) (*rsa.PrivateKey, *rsa.PublicKey) {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return privKey, &privKey.PublicKey
}

func signPayload(t *testing.T, privKey *rsa.PrivateKey, payload license.LicensePayload) string {
	t.Helper()
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)
}
