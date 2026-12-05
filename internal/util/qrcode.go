package util

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/skip2/go-qrcode"
)

// GenerateQRCode 生成二维码图片文件
func GenerateQRCode(content string, size int, savePath string) error {
	// 确保目录存在
	dir := filepath.Dir(savePath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	return qrcode.WriteFile(content, qrcode.Medium, size, savePath)
}

// GenerateQRCodeBase64 生成二维码的Base64编码
func GenerateQRCodeBase64(content string, size int) (string, error) {
	png, err := qrcode.Encode(content, qrcode.Medium, size)
	if err != nil {
		return "", err
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// GenerateAssetQRCode 生成资产二维码
func GenerateAssetQRCode(baseURL, assetNo string, size int) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	baseURL = strings.TrimRight(baseURL, "/")
	assetNo = url.PathEscape(strings.TrimSpace(assetNo))
	qrURL := fmt.Sprintf("%s/assets/%s", baseURL, assetNo)
	return GenerateQRCodeBase64(qrURL, size)
}
