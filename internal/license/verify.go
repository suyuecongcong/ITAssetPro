package license

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// cleanLicenseKey 清理授权码中的空白字符
func cleanLicenseKey(key string) string {
	key = strings.ReplaceAll(key, "\r", "")
	key = strings.ReplaceAll(key, "\n", "")
	key = strings.ReplaceAll(key, " ", "")
	key = strings.ReplaceAll(key, "\t", "")
	return strings.TrimSpace(key)
}

// LicensePayload 授权码内部数据（签名明文）
type LicensePayload struct {
	DeviceCode string `json:"dev"`
	AssetLimit int    `json:"lim"`
	ExpiresAt  int64  `json:"exp"`
	IssuedAt   int64  `json:"iat"`
	Issuer     string `json:"iss"`
}

// VerifyWithPublicKey 使用指定公钥验证授权码并返回 payload
func VerifyWithPublicKey(licenseKey string, pubKey *rsa.PublicKey) (*LicensePayload, error) {
	licenseKey = cleanLicenseKey(licenseKey)

	if !strings.HasPrefix(licenseKey, "ITAP.") {
		return nil, fmt.Errorf("invalid license key format: missing ITAP prefix")
	}

	parts := strings.SplitN(licenseKey, ".", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid license key format: expected 3 parts separated by .")
	}

	payloadB64 := parts[1]
	sigB64 := parts[2]

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode payload: %w", err)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode signature: %w", err)
	}

	hashed := sha256.Sum256(payloadBytes)
	err = rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], sigBytes)
	if err != nil {
		return nil, fmt.Errorf("signature verification failed: %w", err)
	}

	var payload LicensePayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse payload: %w", err)
	}

	return &payload, nil
}
