package service

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryPhotoAbsolutePath(t *testing.T) {
	// 空路径应返回空串、不报错（调用方据此跳过）
	if got, err := InventoryPhotoAbsolutePath(""); got != "" || err != nil {
		t.Fatalf("empty path: got %q err=%v, want \"\" nil", got, err)
	}

	// 正常相对路径：应得到以 uploads root 开头的绝对路径，且文件确实在 root 之下
	got, err := InventoryPhotoAbsolutePath("inventory/20260629/task_1_user_1_1_label.jpg")
	if err != nil {
		t.Fatalf("normal path: unexpected err %v", err)
	}
	if got == "" {
		t.Fatal("normal path: got empty abs path")
	}
	// 解析结果必须落在 uploads root 之内（防穿越的本质校验）
	root, _ := filepath.Abs(inventoryUploadRoot())
	if !strings.HasPrefix(got, root+string(filepath.Separator)) {
		t.Fatalf("abs path %q not under root %q", got, root)
	}

	// 越界路径：应报错（../etc/passwd 之类）
	if _, err := InventoryPhotoAbsolutePath("../../etc/passwd"); err == nil {
		t.Fatal("traversal path: expected error, got nil")
	}
}
