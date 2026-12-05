# 盘点照片 multipart 直传 + 文件 I/O 移出事务 设计

- 日期：2026-06-29
- 状态：已批准，待实施
- 相关：修复生产环境「盘点上传照片导致整个系统卡死」

## 背景与问题

盘点任务完成时上传三张照片（标签 / 序列号 / 总体）会导致整个系统卡死。

### 根因

1. 照片写盘（base64 解码 + `os.WriteFile` × 3）发生在 `CompleteInventoryTask` 的 SQLite 事务**内部**（`internal/service/inventory_task.go:648` `saveInventoryRecordPhotos`）。
2. SQLite 连接池配置为 `MaxOpenConns=1`（`internal/model/database.go:564`），全局唯一一个 DB 连接。
3. 事务持有唯一连接期间，所有其他 HTTP 请求与后台调度器（todo_notifier / 向量同步 / 企微同步）在 Go `sql.DB` 连接池上**无限排队** → 整体卡死。
4. DSN `_busy_timeout=5000` 不生效：锁竞争发生在 Go 连接池层（只有一个物理连接），不在 SQLite 层。
5. 本地 Mac 不卡：SSD 毫秒级写入、无并发；Linux 生产盘慢 / 上传目录权限或路径问题会让写盘变慢甚至挂起，从而长期不释放连接。

### 次要风险

上传根目录为相对路径 `./uploads`（`config/config.yaml:20`），依赖 systemd `WorkingDirectory`，配置不当会导致写失败或卡顿。本次不强制改造（保持现状），但会在错误处理上避免静默失败。

## 现状链路

- **前端** `web/static/js/app-workflow-pending.js`：`FileReader.readAsDataURL` → base64 dataURL → 嵌入 JSON body → `POST /api/inventory/tasks/:id/complete`。
- **后端**：base64 解码 → `os.WriteFile` 写 `uploads/inventory/{YYYYMMDD}/` → `InventoryRecord.{Label,Serial,Overview}PhotoPath` 存**相对路径**。
- **预览**：`GET /api/inventory/records/:id/photos/:kind` → `c.File(绝对路径)`，带鉴权与路径越权校验。

> 注意：DB 当前已存「相对路径」、预览已可工作。本次用户真正诉求是上传通道从 base64 改为 multipart 直传以提速，并顺带根治卡死。

## 目标

1. **根治卡死**：照片写盘移出 SQLite 事务（不再持有唯一 DB 连接）。
2. **直传提速**：base64 → multipart 二进制，省约 33% 体积与双端解码 CPU。
3. **不变项**：DB 仍存相对路径、预览端点不变、历史数据完全兼容。

## 非目标（YAGNI）

- 不拆「先上传后提交」两次请求。
- 不加图片压缩 / 缩略图 / 二维码。
- 不改表结构（零迁移）。
- 不改照片必填 / 可选校验语义（沿用现状）。

## 设计

### 数据流（改造后）

```
前端: 选照片 → state 直接存 File 对象 → URL.createObjectURL 本地预览
      提交 → FormData(result / message / remark + photo_label / photo_serial / photo_overview)
             → POST /api/inventory/tasks/:id/complete
后端 handler: c.FormFile × 3 读文件 → 校验大小(≤10MB)/类型(image/*)
后端 service:
   ① 事务外: saveInventoryPhotoFile([]byte) × 3 写盘 → 得 3 个相对路径
   ② 事务内: lockInventoryTask → save task → create record(填路径)
              → update workflow instance → create workflow step → closeInventoryPlanIfNoPendingTx
   ③ 事务失败: 删除 ① 已写文件(回滚，无孤儿)
预览: <img src="/api/inventory/records/:id/photos/:kind"> → c.File  (不变)
```

### 后端改动

1. **`internal/handler/inventory.go` — `CompleteInventoryTask`**：JSON → multipart。
   - 文本字段 `result` / `message` / `remark` 从 `c.PostForm` 读取。
   - 三张照片用 `c.FormFile("photo_label")` / `photo_serial` / `photo_overview` 读取（按现状语义，部分槽位可能为空，沿用原校验）。
   - 每张校验：大小 ≤ 10MB（`inventoryUploadMaxSize`）、Content-Type 为 `image/*`；按需从文件头嗅探真实类型。

2. **`internal/service/inventory_task.go`**：
   - 用 `InventoryPhotoFile{ Data []byte; Ext string }` + `InventoryPhotoFiles{ Label, Serial, Overview *InventoryPhotoFile }` 替换原基于 base64 string 的 `InventoryPhotoInput`。
   - `saveInventoryPhotoFile` 改为接收 `[]byte` + 扩展名（事务外调用，不再 base64 解码）；`decodeInventoryPhotoData` 退役（事务外已不需要）。
   - 重构 `CompleteInventoryTask` 事务结构：**写盘在事务前、DB 在事务内、事务失败删文件**。
   - 保留并复用 `inventoryUploadRoot` / `resolveInventoryPhotoAbsolutePath` / `GetInventoryRecordPhotoPath` 等路径与鉴权逻辑（不动预览）。

3. **`main.go`（或 router 初始化处）**：显式设置 `r.MaxMultipartMemory = 32 << 20`（32MB，匹配 3×10MB），避免默认值边界问题。

### 前端改动（`web/static/js/app-workflow-pending.js`）

- `inventoryState.photos[slot]` 直接存 `File` 对象（不再 base64 dataURL）。
- 预览改用 `URL.createObjectURL(file)`；提交成功或取消时 `URL.revokeObjectURL` 释放。
- 提交改用 `FormData`：`append("result"/"message"/"remark")` + 仅当对应槽位有文件时 `append("photo_label"/"photo_serial"/"photo_overview", file)`。
- 提交函数不手动设置 `Content-Type`，交由浏览器自动添加 multipart boundary。
- 移除/不再调用 `fileToDataURL`（保留函数定义属无关死代码清理范畴，编码时按需处理，不强制删除）。

### 兼容性

- DB 字段（`LabelPhotoPath` 等）不变，仍存相对路径。
- 历史记录预览链路不变。
- 零数据迁移、零数据风险。

### 错误处理

- 写盘失败：不开事务，直接返回 4xx。
- 事务失败：删除已写文件，返回错误（不留孤儿文件）。
- 照片缺失 / 类型不符 / 超限：沿用现状校验语义返回明确错误。
- 路径解析仍走 `resolveInventoryPhotoAbsolutePath`，保持路径越权防护。

### 测试

- `internal/service/inventory_task_test.go`（新建或追加）：
  - 验证「写盘成功 + 事务失败 → 已写文件被删除」的回滚正确性。
  - 验证大小 / 类型校验拒绝非法输入。
- handler 层可选：用 `multipart` 构造请求测试端到端提交。

## 关键文件

| 文件 | 关注点 |
| --- | --- |
| `internal/handler/inventory.go` | `CompleteInventoryTask`（~144）、`GetInventoryRecordPhoto`（~290） |
| `internal/service/inventory_task.go` | `CompleteInventoryTask`（~617）、`saveInventoryRecordPhotos`、`saveInventoryPhotoFile`（~1024）、`decodeInventoryPhotoData`（~1060）、`inventoryUploadRoot`（~1121）、`resolveInventoryPhotoAbsolutePath`（~1174）、`GetInventoryRecordPhotoPath`（~1193） |
| `internal/router/routes.go` | `/api/inventory/tasks/:id/complete`（~318）、`/api/inventory/records/:id/photos/:kind`（~320） |
| `internal/model/database.go` | `openDatabase`（~549）、`MaxOpenConns=1`（本次不改，仅记录） |
| `internal/model/inventory.go` | `InventoryRecord`（~61，字段不变） |
| `web/static/js/app-workflow-pending.js` | `fileToDataURL`（~118）、预览赋值（~146）、提交（~505） |
| `main.go` | `MaxMultipartMemory` 设置位置 / router 初始化 |
| `config/config.yaml` | `upload.path: ./uploads`（~20，不改） |

## 验收标准

1. 盘点上传照片后系统不再卡死（写盘不持有 DB 连接）。
2. 前端 multipart 一次提交，照片能正常预览（含历史记录）。
3. 事务失败时无孤儿照片文件残留。
4. 历史盘点记录预览不受影响。
5. `go build ./...` 通过，`go test ./...` 通过。
