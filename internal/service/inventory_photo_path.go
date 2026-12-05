package service

import (
	"path/filepath"
)

// InventoryPhotoAbsolutePath 将盘点照片的相对存储路径（如 inventory/{date}/xxx.jpg）
// 解析为磁盘绝对路径，并复用现有穿越防护。空路径返回 ("", nil)，由调用方跳过。
func InventoryPhotoAbsolutePath(relPath string) (string, error) {
	if relPath == "" {
		return "", nil
	}
	cleaned, err := resolveInventoryPhotoAbsolutePath(relPath)
	if err != nil {
		return "", err
	}
	return filepath.Abs(cleaned)
}
