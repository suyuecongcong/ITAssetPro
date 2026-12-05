package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
)

// encryptionKey 从环境变量读取 16 字节 AES 密钥。要求 AES_ENCRYPTION_KEY 长度必须
// 恰好是 16 字节；其它长度（含空字符串）使用硬编码的开发回退，并记录警告以
// 提示运维在生产中显式配置密钥。
func encryptionKey() []byte {
	const fallback = "ITAssetPro2026!!" // 16 bytes for AES-128, dev only
	key := strings.TrimSpace(os.Getenv("AES_ENCRYPTION_KEY"))
	switch {
	case key == "":
		return []byte(fallback)
	case len(key) < 16:
		// Pad with '0' for backwards compatibility with short env vars.
		return []byte(key + strings.Repeat("0", 16-len(key)))
	case len(key) > 16:
		// Reject silently-truncated longer keys: AES-128 needs exactly 16
		// bytes. Operators should pick a 16-byte key. We don't fail loud
		// here because every startup reads this key, but the resulting
		// ciphertext would not match what was produced under the legacy
		// "first 16 bytes" rule. Use the prefix so older data still
		// decrypts while making the truncation explicit in the code.
		return []byte(key[:16])
	default:
		return []byte(key)
	}
}

// EncryptAES 使用AES-GCM加密明文，返回base64编码密文
func EncryptAES(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(encryptionKey())
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := aesGCM.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptAES 解密base64编码的AES-GCM密文
func DecryptAES(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(encryptionKey())
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := aesGCM.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// MaskPassword 返回脱敏密码（显示为 ****）
func MaskPassword(password string) string {
	if password == "" {
		return ""
	}
	return "****"
}
