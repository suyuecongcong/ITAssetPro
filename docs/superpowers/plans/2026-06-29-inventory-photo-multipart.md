# 盘点照片 multipart 直传 + 文件 I/O 移出事务 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把盘点照片上传从 base64/JSON 改为 multipart 直传二进制源文件，并将照片写盘移出 SQLite 事务（根治「上传照片卡死全局」），同时保持 DB 存路径、预览不变、零数据迁移。

**Architecture:** handler 用 `c.FormFile` 解包三张照片为 `[]byte`（按声明大小早拒超大文件）；service 层新增字节式保存 helper（事务外调用）+ 回滚删除 helper；`CompleteInventoryTask` 重构为「事务外写盘 → 事务内只写 DB → 事务失败删文件」；前端改为存 `File` 对象 + `URL.createObjectURL` 预览 + `FormData` 提交，并让 `fetchJSON` 识别 `FormData` 不覆盖 Content-Type。

**Tech Stack:** Go 1.23 / Gin / GORM / SQLite；前端原生 JS（无构建步骤，模板嵌入 `web/static`）；测试用 Go 标准 `testing`。

**约束（来自 CLAUDE.md）：** 提交信息用中文；不动现有表结构；每个编码 Task 完成后必须经 code-reviewer 审查再进入下一个 Task。

---

## 文件结构

| 文件 | 责任 | 动作 |
| --- | --- | --- |
| `internal/service/inventory_task.go` | 照片字节式保存/清理 helper、`CompleteInventoryTask` 事务重构、校验函数 | 修改 |
| `internal/service/inventory_task_test.go` | 字节式保存 + 回滚删除的单测 | 新建 |
| `internal/handler/inventory.go` | `CompleteInventoryTask` 改 multipart 接收、新增 `readInventoryPhotoPart` | 修改 |
| `main.go` | 显式设置 `r.MaxMultipartMemory` | 修改 |
| `web/static/js/app-core.js` | `fetchJSON` 识别 `FormData` | 修改 |
| `web/static/js/app-workflow-pending.js` | 存 `File`、`createObjectURL` 预览、`FormData` 提交、URL 回收 | 修改 |

> 编译连续性策略：Task 1 仅**新增**函数/类型（不删旧），保证 go build 通过；Task 2 一次性切换 service 调用链 + handler + main.go（签名变更牵一发动全身，必须同 commit）；Task 3 删除退役旧代码；每个 Task 收尾均编译通过。

---

## Task 1: service 层新增字节式保存 / 清理 helper（不破坏现有）+ 单测

**Files:**
- Modify: `internal/service/inventory_task.go`（在 `inventoryUploadMaxSize` 函数之后追加）
- Test: `internal/service/inventory_task_test.go`（新建）

- [ ] **Step 1: 写失败测试（新建 `internal/service/inventory_task_test.go`）**

```go
package service

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// testPhotoBytes 生成一张最小 PNG 字节，用于单测。
func testPhotoBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestSaveInventoryPhotoFileTo_WritesFile(t *testing.T) {
	root := t.TempDir()
	data := testPhotoBytes(t)

	rel, err := saveInventoryPhotoFileTo(root, 1, 2, "label", data)
	if err != nil {
		t.Fatalf("saveInventoryPhotoFileTo: %v", err)
	}
	if rel == "" {
		t.Fatal("expected non-empty relative path")
	}

	abs := filepath.Join(root, filepath.FromSlash(rel))
	got, err := os.ReadFile(abs)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("saved content mismatch")
	}
}

func TestSaveInventoryPhotoFileTo_RejectsNonImage(t *testing.T) {
	root := t.TempDir()
	if _, err := saveInventoryPhotoFileTo(root, 1, 2, "label", []byte("not an image")); err == nil {
		t.Fatal("expected error for non-image payload")
	}
}

func TestDeleteInventoryPhotoByRelPathsUnder_RemovesFiles(t *testing.T) {
	root := t.TempDir()
	data := testPhotoBytes(t)

	rel, err := saveInventoryPhotoFileTo(root, 1, 2, "label", data)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("file should exist before delete: %v", err)
	}

	deleteInventoryPhotoByRelPathsUnder(root, []string{rel})
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, got err=%v", err)
	}
}

func TestDeleteInventoryPhotoByRelPathsUnder_EmptyIsNoop(t *testing.T) {
	// 不应 panic，且空/空白路径被跳过
	deleteInventoryPhotoByRelPathsUnder(t.TempDir(), []string{"", "  "})
}
```

> 说明：测试假设 `imageExtensionForMIME` 至少支持 `image/png`（盘点场景常见类型）。若实际仅支持 jpeg，编码子代理可把 `testPhotoBytes` 改为生成 jpeg；但 png 是 Go 标准库最易生成的格式，优先 png。

- [ ] **Step 2: 运行测试，确认失败（函数未定义）**

Run: `go test ./internal/service/ -run 'TestSaveInventoryPhotoFileTo|TestDeleteInventoryPhotoByRelPathsUnder' -v`
Expected: 编译失败 / FAIL，提示 `saveInventoryPhotoFileTo` / `deleteInventoryPhotoByRelPathsUnder` undefined。

- [ ] **Step 3: 在 `inventory_task.go` 追加字节式保存 / 清理 helper + 新类型 + 导出包装**

在 `inventoryUploadMaxSize` 函数（约 1133-1139 行）之后追加：

```go
// InventoryPhotoFile 表示一张已解包的照片字节（multipart 读取后、落盘前）。
type InventoryPhotoFile struct {
	Data []byte
}

// InventoryPhotoFiles 三张盘点证据照片（全部必填）。
type InventoryPhotoFiles struct {
	Label    InventoryPhotoFile
	Serial   InventoryPhotoFile
	Overview InventoryPhotoFile
}

// InventoryUploadMaxSize 导出单张照片大小上限，供 handler 早拒超大文件。
func InventoryUploadMaxSize() int64 {
	return inventoryUploadMaxSize()
}

// validateInventoryPhotoFiles 校验三张照片字节均非空（全部必填）。
func validateInventoryPhotoFiles(files InventoryPhotoFiles) error {
	if len(files.Label.Data) == 0 {
		return fmt.Errorf("%w: missing label photo", model.ErrInvalidArgument)
	}
	if len(files.Serial.Data) == 0 {
		return fmt.Errorf("%w: missing serial photo", model.ErrInvalidArgument)
	}
	if len(files.Overview.Data) == 0 {
		return fmt.Errorf("%w: missing overview photo", model.ErrInvalidArgument)
	}
	return nil
}

// saveInventoryPhotoFileTo 把照片字节写入 uploadRoot 下的 inventory/{YYYYMMDD}/ 目录，
// 返回相对路径（相对 uploadRoot）。可测试：uploadRoot 由参数注入。
func saveInventoryPhotoFileTo(uploadRoot string, taskID, userID int64, kind string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: empty %s photo", model.ErrInvalidArgument, kind)
	}

	mimeType := http.DetectContentType(data)
	ext, ok := imageExtensionForMIME(mimeType)
	if !ok {
		return "", fmt.Errorf("%w: unsupported image type", model.ErrInvalidArgument)
	}

	maxSize := inventoryUploadMaxSize()
	if maxSize > 0 && int64(len(data)) > maxSize {
		return "", fmt.Errorf("%w: photo too large", model.ErrInvalidArgument)
	}

	dateDir := time.Now().Format("20060102")
	relDir := filepath.Join("inventory", dateDir)
	absDir := filepath.Join(uploadRoot, relDir)
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return "", err
	}

	filename := fmt.Sprintf("task_%d_user_%d_%d_%s.%s", taskID, userID, time.Now().UnixNano(), kind, ext)
	absPath := filepath.Join(absDir, filename)
	if err := os.WriteFile(absPath, data, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(relDir, filename)), nil
}

// deleteInventoryPhotoByRelPathsUnder 删除 uploadRoot 下指定的相对路径文件，已不存在则忽略。
// 可测试：uploadRoot 由参数注入。
func deleteInventoryPhotoByRelPathsUnder(uploadRoot string, relPaths []string) {
	for _, rel := range relPaths {
		trimmed := strings.TrimSpace(rel)
		if trimmed == "" {
			continue
		}
		abs := filepath.Clean(filepath.Join(uploadRoot, filepath.FromSlash(trimmed)))
		_ = os.Remove(abs)
	}
}

// resolveInventoryUploadRoot 解析上传根目录，空配置兜底为 ./uploads。
func resolveInventoryUploadRoot() string {
	root := inventoryUploadRoot()
	if root == "" {
		return "./uploads"
	}
	return root
}

// deleteInventoryPhotoByRelPaths 删除当前配置上传根目录下的指定相对路径文件。
func deleteInventoryPhotoByRelPaths(relPaths []string) {
	deleteInventoryPhotoByRelPathsUnder(resolveInventoryUploadRoot(), relPaths)
}
```

> 依赖：`net/http`（`http.DetectContentType`）、`path/filepath`、`os`、`time`、`strings`、`fmt` 均为本文件已有 import（`decodeInventoryPhotoData` 已用 `net/http`）。`imageExtensionForMIME` 为本文件已有函数。

- [ ] **Step 4: 运行测试，确认通过**

Run: `go test ./internal/service/ -run 'TestSaveInventoryPhotoFileTo|TestDeleteInventoryPhotoByRelPathsUnder' -v`
Expected: PASS（4 个用例全过）。

- [ ] **Step 5: 全包编译确认（新增不影响现有）**

Run: `go build ./...`
Expected: 成功（旧 `saveInventoryPhotoFile`/`decodeInventoryPhotoData`/`saveInventoryRecordPhotos`/`CompleteInventoryTask` 仍原样存在）。

- [ ] **Step 6: Commit**

```bash
git add internal/service/inventory_task.go internal/service/inventory_task_test.go
git commit -m "refactor(inventory): 新增照片字节式保存/清理helper及单测（事务外写盘准备）"
```

- [ ] **Step 7: code-reviewer 审查本 Task 变更**（审查通过后再进入 Task 2）

---

## Task 2: 切换调用链 — service 事务外写盘 + handler multipart 接收 + main.go MaxMultipartMemory

**Files:**
- Modify: `internal/service/inventory_task.go`（`saveInventoryRecordPhotos`、`CompleteInventoryTask`）
- Modify: `internal/handler/inventory.go`（`CompleteInventoryTask`、删除旧 request struct、新增 `readInventoryPhotoPart`）
- Modify: `main.go`（`r := gin.Default()` 之后）

- [ ] **Step 1: 改 `saveInventoryRecordPhotos` 为字节式（事务外用，内部失败自清理）**

把原 `saveInventoryRecordPhotos`（约 1004-1022 行）整体替换为：

```go
func saveInventoryRecordPhotos(taskID, userID int64, files InventoryPhotoFiles) (*inventoryRecordPhotoPaths, error) {
	uploadRoot := resolveInventoryUploadRoot()

	labelPath, err := saveInventoryPhotoFileTo(uploadRoot, taskID, userID, "label", files.Label.Data)
	if err != nil {
		return nil, err
	}
	serialPath, err := saveInventoryPhotoFileTo(uploadRoot, taskID, userID, "serial", files.Serial.Data)
	if err != nil {
		deleteInventoryPhotoByRelPathsUnder(uploadRoot, []string{labelPath})
		return nil, err
	}
	overviewPath, err := saveInventoryPhotoFileTo(uploadRoot, taskID, userID, "overview", files.Overview.Data)
	if err != nil {
		deleteInventoryPhotoByRelPathsUnder(uploadRoot, []string{labelPath, serialPath})
		return nil, err
	}

	return &inventoryRecordPhotoPaths{
		Label:    labelPath,
		Serial:   serialPath,
		Overview: overviewPath,
	}, nil
}
```

- [ ] **Step 2: 改 `CompleteInventoryTask` 签名 + 事务结构（写盘移出事务，失败回滚删文件）**

把原 `CompleteInventoryTask`（约 617-710 行）整体替换为（保留 workflow 更新与 step 创建分支原样，仅调整事务边界与照片写入时机）：

```go
// CompleteInventoryTask marks a task as completed with a result and record entry.
func CompleteInventoryTask(ctx context.Context, userID, taskID int64, result, message, remark, clientIP string, files InventoryPhotoFiles) error {
	if _, ok := allowedResults[strings.TrimSpace(result)]; !ok {
		return fmt.Errorf("%w: invalid result", model.ErrInvalidArgument)
	}
	if err := validateInventoryPhotoFiles(files); err != nil {
		return err
	}

	// 事务外：先把照片写盘（文件 I/O 不再持有 DB 连接）。
	photoPaths, err := saveInventoryRecordPhotos(taskID, userID, files)
	if err != nil {
		return err
	}
	writtenPaths := []string{photoPaths.Label, photoPaths.Serial, photoPaths.Overview}

	// 事务内：只做 DB 操作。
	txErr := model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := lockInventoryTask(tx, taskID)
		if err != nil {
			return err
		}
		allowed, err := canUserHandleInventoryTask(ctx, userID, task)
		if err != nil {
			return err
		}
		if !allowed {
			return model.ErrForbidden
		}
		if task.Status == model.InventoryTaskStatusCompleted {
			return fmt.Errorf("task already completed")
		}

		now := time.Now()
		task.Status = model.InventoryTaskStatusCompleted
		task.CheckedAt = &now
		task.Remark = strings.TrimSpace(remark)
		if err := tx.Save(task).Error; err != nil {
			return err
		}

		record := model.InventoryRecord{
			TaskID:            &task.ID,
			AssetID:           task.AssetID,
			UserID:            userID,
			Result:            strings.TrimSpace(result),
			Message:           strings.TrimSpace(message),
			LabelPhotoPath:    photoPaths.Label,
			SerialPhotoPath:   photoPaths.Serial,
			OverviewPhotoPath: photoPaths.Overview,
			ClientIP:          strings.TrimSpace(clientIP),
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}

		// 更新关联的workflow状态为completed
		if task.WorkflowID != "" {
			if err := tx.Model(&model.WorkflowInstance{}).
				Where("id = ?", task.WorkflowID).
				Updates(map[string]interface{}{
					"status":       model.WorkflowStatusCompleted,
					"current_step": 1,
					"updated_at":   now,
				}).Error; err != nil {
				return err
			}

			// 创建workflow步骤记录
			step := model.WorkflowStep{
				InstanceID: task.WorkflowID,
				StepNo:     1,
				Role:       "", // 将在下面查询后设置
				HandlerID:  &userID,
				Action:     model.StepActionApprove,
				Comment:    fmt.Sprintf("盘点结果：%s", result),
				FormData: model.FormData{
					"result":  result,
					"message": message,
					"remark":  remark,
				},
				HandledAt: &now,
			}

			// 获取处理人角色
			if roles, err := model.GetUserAssignedDepartmentRoles(userID); err == nil && len(roles) > 0 {
				step.Role = roles[0]
			}

			if err := tx.Create(&step).Error; err != nil {
				return err
			}
		}

		var handlerID *int64
		handlerID = &userID
		return closeInventoryPlanIfNoPendingTx(tx, task.PlanID, handlerID, "")
	})

	if txErr != nil {
		// 事务失败：删除已写照片，避免孤儿文件。
		deleteInventoryPhotoByRelPaths(writtenPaths)
		return txErr
	}
	return nil
}
```

- [ ] **Step 3: 改 handler `CompleteInventoryTask` 为 multipart 接收**

把原 `InventoryTaskCompleteRequest` / `InventoryTaskPhotoRequest` 两个 struct（约 127-142 行）**删除**，并把 `CompleteInventoryTask` handler（约 144-169 行）整体替换为：

```go
func (h *InventoryHandler) CompleteInventoryTask(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的任务ID")
		return
	}

	result := strings.TrimSpace(c.PostForm("result"))
	message := strings.TrimSpace(c.PostForm("message"))
	remark := strings.TrimSpace(c.PostForm("remark"))
	if result == "" {
		util.BadRequest(c, "参数错误: result 为必填")
		return
	}

	maxSize := service.InventoryUploadMaxSize()
	label, err := readInventoryPhotoPart(c, "photo_label", maxSize)
	if err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}
	serial, err := readInventoryPhotoPart(c, "photo_serial", maxSize)
	if err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}
	overview, err := readInventoryPhotoPart(c, "photo_overview", maxSize)
	if err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}

	userID := middleware.GetCurrentUserID(c)
	clientIP := c.ClientIP()
	if err := service.CompleteInventoryTask(c.Request.Context(), userID, taskID, result, message, remark, clientIP, service.InventoryPhotoFiles{
		Label:    label,
		Serial:   serial,
		Overview: overview,
	}); err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}

	util.Success(c, gin.H{"task_id": taskID})
}

// readInventoryPhotoPart 从 multipart 表单读取一张照片为字节，按声明大小早拒超大文件。
func readInventoryPhotoPart(c *gin.Context, field string, maxSize int64) (service.InventoryPhotoFile, error) {
	fh, err := c.FormFile(field)
	if err != nil {
		return service.InventoryPhotoFile{}, fmt.Errorf("%w: missing %s photo", model.ErrInvalidArgument, field)
	}
	if maxSize > 0 && fh.Size > maxSize {
		return service.InventoryPhotoFile{}, fmt.Errorf("%w: photo too large", model.ErrInvalidArgument)
	}

	f, err := fh.Open()
	if err != nil {
		return service.InventoryPhotoFile{}, err
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return service.InventoryPhotoFile{}, err
	}
	return service.InventoryPhotoFile{Data: data}, nil
}
```

> import 调整：`internal/handler/inventory.go` 需新增 `"io"`；确认 `"fmt"`、`model`、`service`、`util`、`middleware`、`gin`、`strconv`、`strings` 已 import（均为该文件既有）。删除旧 struct 后若 `binding` 相关标签不再使用，无需处理（标签不是 import）。

- [ ] **Step 4: `main.go` 显式设置 `MaxMultipartMemory`**

在 `main.go` 的 `r := gin.Default()`（约 170 行）之后、`r.SetTrustedProxies(...)` 之前插入一行：

```go
	r := gin.Default()
	r.MaxMultipartMemory = 32 << 20 // 32MB，匹配三张照片各 ≤10MB 的 multipart 上传
```

- [ ] **Step 5: 编译 + 单测确认**

Run: `go build ./...`
Expected: 成功。
Run: `go test ./internal/service/ ./internal/handler/ -v`
Expected: service 单测 PASS；handler 无测试不阻塞。

- [ ] **Step 6: Commit**

```bash
git add internal/service/inventory_task.go internal/handler/inventory.go main.go
git commit -m "fix(inventory): 盘点照片改multipart直传，文件I/O移出SQLite事务，根治上传卡死"
```

- [ ] **Step 7: code-reviewer 审查本 Task 变更**（审查通过后再进入 Task 3）

---

## Task 3: 清理退役代码

**Files:**
- Modify: `internal/service/inventory_task.go`（删除 `decodeInventoryPhotoData`、旧 `saveInventoryPhotoFile`、`validateInventoryPhotoInput`、`InventoryPhotoInput`）

> Task 2 之后，下列符号已无调用方：`decodeInventoryPhotoData`、旧 `saveInventoryPhotoFile(taskID, userID int64, kind, raw string)`、`validateInventoryPhotoInput(photos InventoryPhotoInput)`、`InventoryPhotoInput`。本 Task 删除它们（属「因本次修改而不再使用」的清理，符合手术改变原则）。

- [ ] **Step 1: 删除退役符号**

在 `internal/service/inventory_task.go` 中删除：
- `InventoryPhotoInput` struct（约 45-50 行）
- `validateInventoryPhotoInput` 函数（约 991-1002 行）
- 旧 `saveInventoryPhotoFile` 函数（接收 `raw string` 的版本，约 1024-1058 行）——注意不要误删 Task 1 新增的 `saveInventoryPhotoFileTo`
- `decodeInventoryPhotoData` 函数（约 1060-1101 行）

> 删除后若 `"encoding/base64"` 不再被使用，一并删除该 import（grep 确认 `base64.` 无其它引用）。

- [ ] **Step 2: 编译 + vet 确认无悬挂引用**

Run: `go build ./...`
Expected: 成功。
Run: `go vet ./internal/service/ ./internal/handler/`
Expected: 无报错（若有 unused import，按提示删除）。

- [ ] **Step 3: Commit**

```bash
git add internal/service/inventory_task.go
git commit -m "chore(inventory): 清理退役的base64照片解码/校验代码"
```

- [ ] **Step 4: code-reviewer 审查本 Task 变更**

---

## Task 4: 前端改造 — multipart 直传 + File 预览

**Files:**
- Modify: `web/static/js/app-core.js`（`fetchJSON`）
- Modify: `web/static/js/app-workflow-pending.js`（`inventoryState`、`handleInventoryPhotoFile`、`submitInventoryTask`、新增 URL 回收 helper）

> 前端无自动化测试框架，本 Task 以「编译期无（JS 不编译）+ 启动后手动验证」为准。

- [ ] **Step 1: 改 `fetchJSON` 识别 `FormData`（不覆盖 Content-Type）**

`web/static/js/app-core.js` 的 `fetchJSON`（约 1430-1443 行），把 Content-Type 设置那一行改为增加 FormData 判断：

```js
async function fetchJSON(url, options = {}) {
	const opts = { ...options };
	opts.headers = opts.headers || {};
	if (opts.body && !(opts.body instanceof FormData) && !opts.headers["Content-Type"]) {
		opts.headers["Content-Type"] = "application/json";
	}
	if (!opts.credentials) {
		opts.credentials = "include";
	}

	const res = await fetch(url, opts);
	const data = await res.json().catch(() => ({}));
	return { ok: res.ok, data };
}
```

- [ ] **Step 2: `inventoryState` 增加 photoURLs 槽位（存 createObjectURL 句柄）**

`web/static/js/app-workflow-pending.js` 的 `inventoryState`（约 59-72 行），把 `photos` 初值改为 `null`，并新增 `photoURLs`：

```js
const inventoryState = {
	detailCache: {},
	currentTaskId: null,
	currentMode: "handle",
	lastScanTaskId: null,
	lastScanAsset: null,
	lastScanTimestamp: null,
	scanVerifiedTaskId: null,
	photos: {
		label: null,
		serial: null,
		overview: null,
	},
	photoURLs: {
		label: null,
		serial: null,
		overview: null,
	},
};
```

- [ ] **Step 3: 新增 URL 回收 helper，并改造 `handleInventoryPhotoFile` 存 File + createObjectURL 预览**

在 `handleInventoryPhotoFile`（约 127-159 行）之前新增 helper，并替换 `handleInventoryPhotoFile` 函数体（保留入参签名与校验分支，仅替换「读取 + 预览」部分）：

```js
function revokeInventoryPhotoURL(slot) {
	if (!slot) return;
	const url = inventoryState.photoURLs && inventoryState.photoURLs[slot];
	if (url) {
		URL.revokeObjectURL(url);
		inventoryState.photoURLs[slot] = null;
	}
}

function revokeAllInventoryPhotoURLs() {
	["label", "serial", "overview"].forEach(revokeInventoryPhotoURL);
}

async function handleInventoryPhotoFile(slot, inputEl, previewEl, statusEl) {
	if (!slot || !inputEl) return;
	const selectedFile = inputEl.files && inputEl.files[0] ? inputEl.files[0] : null;
	if (!selectedFile) {
		clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, false);
		return;
	}
	if (!selectedFile.type || !selectedFile.type.startsWith("image/")) {
		clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, true);
		showInventoryError("仅支持上传图片文件");
		return;
	}
	if (selectedFile.size > INVENTORY_PHOTO_MAX_SIZE) {
		clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, true);
		showInventoryError("单张照片不能超过10MB");
		return;
	}
	try {
		revokeInventoryPhotoURL(slot);
		inventoryState.photos[slot] = selectedFile;
		const objectURL = URL.createObjectURL(selectedFile);
		inventoryState.photoURLs[slot] = objectURL;
		if (previewEl) {
			previewEl.src = objectURL;
			previewEl.classList.remove("hidden");
		}
		if (statusEl) {
			statusEl.textContent = `已拍摄：${selectedFile.name || "图片"}`;
			statusEl.className = "text-xs text-emerald-600";
		}
	} catch (err) {
		clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, true);
		showInventoryError((err && err.message) || "读取照片失败");
	}
}
```

> 注意：`clearInventoryPhotoSlot` 内部若清空 `inventoryState.photos[slot]`，需同步调用 `revokeInventoryPhotoURL(slot)`。编码子代理需定位 `clearInventoryPhotoSlot` 定义，在其清空 photos 的位置追加 `revokeInventoryPhotoURL(slot)`（若该函数已存在清空逻辑，只追加 revoke 一行，不改其它）。

- [ ] **Step 4: 改 `submitInventoryTask` 用 `FormData` 提交**

`submitInventoryTask`（约 487-540 行）中，把构造 `payload` 对象 + `JSON.stringify` 的那段（约 505-518 行）替换为 `FormData`：

```js
		const payload = new FormData();
		payload.append("result", result);
		payload.append("message", message);
		payload.append("remark", remark);
		if (inventoryState.photos.label) {
			payload.append("photo_label", inventoryState.photos.label);
		}
		if (inventoryState.photos.serial) {
			payload.append("photo_serial", inventoryState.photos.serial);
		}
		if (inventoryState.photos.overview) {
			payload.append("photo_overview", inventoryState.photos.overview);
		}
		const { data } = await fetchJSON(`/api/inventory/tasks/${inventoryState.currentTaskId}/complete`, {
			method: "POST",
			body: payload,
		});
```

并在提交成功后（`if (!data || data.code !== 0)` 判断的 else 分支，即成功路径，`resetInventoryScanState()` 调用处附近）追加回收 URL：

```js
		if (!data || data.code !== 0) {
			throw new Error((data && data.message) || "提交失败");
		}
		revokeAllInventoryPhotoURLs();
		resetInventoryScanState();
```

> 若 `resetInventoryScanState` 已重置 `inventoryState.photos` 为空对象/空字符串，需确认它不会破坏 `photoURLs` 结构；编码子代理应在 `resetInventoryScanState` 内或其调用处保证 `photoURLs` 的三个槽位重置为 `null`（若该函数重置整个 photos 对象，则在此之后补一句 `inventoryState.photoURLs = { label: null, serial: null, overview: null };`）。

- [ ] **Step 5: 启动并手动验证**

Run: `go run .`（默认 8888 端口）
手动验证清单：
1. 浏览器打开盘点待办，扫码选中任务，进入完成弹窗。
2. 分别上传 标签 / 序列号 / 总体 三张图片，确认三处 `<img>` 预览正常显示（createObjectURL）。
3. 点提交，确认返回成功、弹窗关闭、列表刷新。
4. 进入该盘点记录详情，确认三张照片可正常预览（走 `/api/inventory/records/:id/photos/:kind`）。
5. （回归）翻看历史盘点记录照片，确认仍可预览。
6. Network 面板确认提交请求为 `multipart/form-data`（带 boundary），不再是 JSON。

- [ ] **Step 6: Commit**

```bash
git add web/static/js/app-core.js web/static/js/app-workflow-pending.js
git commit -m "feat(inventory): 前端盘点照片改multipart直传与File本地预览"
```

- [ ] **Step 7: code-reviewer 审查本 Task 变更**

---

## Task 5: 全量验证与收尾

**Files:** 无（仅验证）

- [ ] **Step 1: 全量构建与测试**

Run: `go build ./...`
Expected: 成功。
Run: `go test ./...`
Expected: 全部 PASS（含 Task 1 新增 4 个用例）。
Run: `go vet ./...`
Expected: 无报错。

- [ ] **Step 2: 事务回滚正确性的人工确认（可选但推荐）**

在 service 单测基础上，临时构造一个会让事务失败的场景（例如手动把 `task.WorkflowID` 指向不存在实例，或重复提交同一任务触发 `task already completed`），观察 `uploads/inventory/{date}/` 下不应残留第二次提交的照片文件。验证后撤销临时改动。

- [ ] **Step 3: 验收清单核对（对照 spec 验收标准）**

- [ ] 上传照片后系统不再卡死（写盘不持有 DB 连接）——通过代码审查 + 生产复测确认。
- [ ] multipart 一次提交，照片可预览（含历史记录）。
- [ ] 事务失败无孤儿照片残留（Task 1 单测 + Step 2 人工）。
- [ ] `go build`/`go test`/`go vet` 全绿。

- [ ] **Step 4: 最终 commit（如有未提交的验证产物清理）**

若 Step 2 产生过临时改动，确保工作区干净：
Run: `git status`
Expected: 无遗漏的源码改动。

---

## Self-Review（计划作者自检）

**1. Spec 覆盖：**
- 根治卡死（I/O 移出事务）→ Task 2 Step 2。✓
- multipart 直传提速 → Task 2（handler）+ Task 4（前端）。✓
- DB 存路径/预览不变 → 未改 `InventoryRecord` 字段、未改 `GetInventoryRecordPhoto`/`GetInventoryRecordPhotoPath`。✓
- MaxMultipartMemory → Task 2 Step 4。✓
- 错误处理（写盘失败不开事务 / 事务失败删文件 / 校验）→ Task 2 Step 1-2 + Task 1 validate。✓
- 测试（回滚正确性 + 校验）→ Task 1 Step 1-4 + Task 5 Step 2。✓
- 零迁移 → 无任何 model/SQL 改动。✓

**2. Placeholder 扫描：** 无 TBD/TODO；每步均含完整代码或确切命令；「编码子代理需定位 X」类指引均给出确切定位线索（行号 + 函数名）与最小改动范围，非空泛 TBD。

**3. 类型一致性：** `InventoryPhotoFile{Data []byte}` / `InventoryPhotoFiles{Label,Serial,Overview InventoryPhotoFile}` 在 Task 1（定义）、Task 2（service 签名 + handler 构造）一致；handler helper `readInventoryPhotoPart` 返回 `service.InventoryPhotoFile` 与 service 入参一致；前端字段名 `photo_label/photo_serial/photo_overview` 与 handler `c.FormFile`/`c.PostForm("result/message/remark")` 一致。
