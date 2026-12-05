package license_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"ITAssetPro/internal/license"
)

func TestVerifyPayload_ValidSignature(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	payload := license.LicensePayload{
		DeviceCode: "DEV-test123",
		AssetLimit: 5000,
		ExpiresAt:  1735689600,
		IssuedAt:   1712534400,
		Issuer:     "test",
	}

	payloadJSON, _ := json.Marshal(payload)
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	result, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err != nil {
		t.Fatalf("VerifyWithPublicKey failed: %v", err)
	}
	if result.DeviceCode != "DEV-test123" {
		t.Errorf("expected device code DEV-test123, got %s", result.DeviceCode)
	}
	if result.AssetLimit != 5000 {
		t.Errorf("expected asset limit 5000, got %d", result.AssetLimit)
	}
}

func TestVerifyPayload_InvalidSignature(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	licenseKey := "ITAP.aW52YWxpZA.invalidsignature"
	_, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for invalid signature, got nil")
	}
}

func TestVerifyPayload_InvalidFormat(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, err := license.VerifyWithPublicKey("INVALID_KEY", &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for invalid format, got nil")
	}
}

func TestVerifyPayload_WrongPrefix(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, err := license.VerifyWithPublicKey("WRONG.payload.sig", &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for wrong prefix, got nil")
	}
}

func TestVerifyPayload_EmptyPayload(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	// 签名空的 JSON payload
	payloadJSON := []byte("{}")
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	result, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err != nil {
		t.Fatalf("empty payload should verify: %v", err)
	}
	// 空 JSON 解析后字段为零值
	if result.DeviceCode != "" {
		t.Errorf("expected empty DeviceCode, got %s", result.DeviceCode)
	}
	if result.AssetLimit != 0 {
		t.Errorf("expected zero AssetLimit, got %d", result.AssetLimit)
	}
}

func TestVerifyPayload_ExpiredPayload(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	payload := license.LicensePayload{
		DeviceCode: "DEV-expired",
		AssetLimit: 5000,
		ExpiresAt:  1000000000, // 2001-09-09 已过期
		IssuedAt:   999999999,
		Issuer:     "test",
	}

	payloadJSON, _ := json.Marshal(payload)
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	// VerifyWithPublicKey 只验证签名，不检查过期
	result, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err != nil {
		t.Fatalf("signature should be valid: %v", err)
	}
	if result.ExpiresAt != 1000000000 {
		t.Errorf("expected ExpiresAt=1000000000, got %d", result.ExpiresAt)
	}
}

func TestVerifyPayload_FutureIssuedAt(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	payload := license.LicensePayload{
		DeviceCode: "DEV-future",
		AssetLimit: 3000,
		ExpiresAt:  4102444800, // 2099-12-31
		IssuedAt:   4102444800, // 签发时间在未来
		Issuer:     "test",
	}

	payloadJSON, _ := json.Marshal(payload)
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	// VerifyWithPublicKey 只验证签名，不检查签发时间逻辑
	result, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err != nil {
		t.Fatalf("signature should be valid: %v", err)
	}
	if result.IssuedAt != 4102444800 {
		t.Errorf("expected IssuedAt=4102444800, got %d", result.IssuedAt)
	}
}

func TestVerifyPayload_TamperedPayload(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	payload := license.LicensePayload{
		DeviceCode: "DEV-original",
		AssetLimit: 1000,
		ExpiresAt:  1735689600,
		IssuedAt:   1712534400,
		Issuer:     "test",
	}

	payloadJSON, _ := json.Marshal(payload)
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	// 篡改 payload 内容
	tampered := license.LicensePayload{
		DeviceCode: "DEV-tampered",
		AssetLimit: 99999,
		ExpiresAt:  1735689600,
		IssuedAt:   1712534400,
		Issuer:     "test",
	}
	tamperedJSON, _ := json.Marshal(tampered)

	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(tamperedJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	_, err = license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for tampered payload, got nil")
	}
}

func TestVerifyPayload_DifferentKeyPair(t *testing.T) {
	signingKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	verifyingKey, _ := rsa.GenerateKey(rand.Reader, 2048) // 不同的密钥对

	payload := license.LicensePayload{
		DeviceCode: "DEV-test",
		AssetLimit: 5000,
		ExpiresAt:  1735689600,
		IssuedAt:   1712534400,
		Issuer:     "test",
	}

	payloadJSON, _ := json.Marshal(payload)
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, signingKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	// 用不同的公钥验证应失败
	_, err = license.VerifyWithPublicKey(licenseKey, &verifyingKey.PublicKey)
	if err == nil {
		t.Error("expected error when verifying with different key pair, got nil")
	}
}
