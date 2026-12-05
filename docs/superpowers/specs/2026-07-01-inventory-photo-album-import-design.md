# 盘点流程新增「从相册导入」设计文档

日期：2026-07-01
范围：盘点流程（`/workflow/pending`）拍摄三张照片功能

## 1. 需求

盘点任务完成时需要提交三张照片（资产标签 / 设备序列号 / 设备总体）。当前每个槽位只有一个带 `capture="environment"` 的 `<input type="file">`，强制调用系统相机拍照，无法从相册选择已有照片。

新增「从相册导入」能力：每个槽位点击后弹出选择，可「立即拍照」或「从相册选择」。

## 2. 现状（关键代码位置）

| 项 | 文件 | 行号 |
|---|---|---|
| 盘点弹窗模板 | `web/templates/workflow/pending_list.html` | 373-456（弹窗），413-428（三个 input） |
| 前端 JS | `web/static/js/app-workflow-pending.js` | 2772 行 |
| 状态对象 `inventoryState.photos` | `app-workflow-pending.js` | 67-77 |
| 处理选中文件 `handleInventoryPhotoFile` | `app-workflow-pending.js` | 137-171 |
| 绑定 change `bindInventoryPhotoInput` | `app-workflow-pending.js` | 173-178 |
| 三张校验 `ensureInventoryPhotosReady` | `app-workflow-pending.js` | 180-187 |
| 清除槽位 `clearInventoryPhotoSlot` | `app-workflow-pending.js` | 99-114 |
| 重置状态 `resetInventoryPhotoState` | `app-workflow-pending.js` | 116-135 |
| 提交 `submitInventoryTask` | `app-workflow-pending.js` | 497-554 |

当前三个 input：`#inventoryPhotoLabelInput` / `#inventoryPhotoSerialInput` / `#inventoryPhotoOverviewInput`，均 `accept="image/*" capture="environment"`。

后端：`POST /api/inventory/tasks/:id/complete`，multipart 字段 `photo_label`/`photo_serial`/`photo_overview`，逻辑在 `internal/handler/inventory.go:128` 与 `internal/service/inventory_task.go:609`，照片存本地磁盘 `./uploads/inventory/{YYYYMMDD}/`，已支持 jpg/png/webp/heic/heif。

## 3. 方案：弹窗选择

交互：
```
点击「选择照片来源」→ 弹窗 #inventoryPhotoSourceModal
  ├─ 📷 立即拍照   → 触发 {slot}CameraInput.click()（capture=environment）
  ├─ 🖼️ 从相册选择 → 触发 {slot}AlbumInput.click()（无 capture）
  └─ 取消
```

关键技术决策：
- **每个槽位两个隐藏 input**（camera + album），而非动态切换 `capture` 属性。原因：`capture` 必须在点击前静态存在才可靠生效，动态 `setAttribute` 在部分移动浏览器不稳定。
- 两个 input 的 change 事件**完全复用** `handleInventoryPhotoFile(slot, input, preview, status)`，预览、校验、状态、清除、提交逻辑不变。

## 4. 文件改动清单

### 4.1 `web/templates/workflow/pending_list.html`
- 三个槽位（label/serial/overview）原单 input（可见）改为：
  - 一个可见按钮「选择照片来源」
  - 两个隐藏 input：`{slot}CameraInput`（`capture="environment"`）、`{slot}AlbumInput`（无 capture），均 `accept="image/*"`
  - 预览 `<img>` 与状态 `<p>` 沿用现有 id
- 新增 `#inventoryPhotoSourceModal` 弹窗：两个选项按钮 + 取消按钮，复用现有 modal 样式（参考 `#inventoryTaskModal`）。

### 4.2 `web/static/js/app-workflow-pending.js`
- 新增：`openInventoryPhotoSourceModal(slot)` / `closeInventoryPhotoSourceModal()`，记录 `inventoryState.currentPhotoSlot`。
- 弹窗「拍照」按钮 → `cameraInput.click()`；「相册」按钮 → `albumInput.click()`。
- 对每个槽位的两个 input 调用现有 `bindInventoryPhotoInput(slot, input, preview, status)` 绑定 change。
- `handleInventoryPhotoFile` / `clearInventoryPhotoSlot` / `resetInventoryPhotoState` / `ensureInventoryPhotosReady` / `submitInventoryTask` **不动**。
- 移除对原单 input 的旧绑定（如 init 中存在），改为绑定新的 camera/album input。

## 5. 不改动 / 保持

- 后端（handler / service / 路由 / 存储 / 校验）—— 零改动。
- 三张照片数量限制（前后端硬编码 label/serial/overview）—— 不变。
- 提交字段 `photo_label`/`photo_serial`/`photo_overview` —— 不变。
- 预览 / `URL.createObjectURL` / `revokeObjectURL` 清理 —— 沿用。
- 已有照片时再次点击「选择照片来源」直接替换（沿用 `clearInventoryPhotoSlot` 现有行为）。

## 6. 兼容性

- iOS Safari：`capture="environment"` 直接开相机；无 `capture` 的 `input[type=file] accept=image/*` 走系统相册选择，HEIC 照片后端已支持。
- Android Chrome：`capture=environment` 开相机；无 `capture` 打开文件选择器可选相册。
- 不引入图片压缩（与现状一致）。

## 7. 验证

- 三个槽位均出现「选择照片来源」按钮，点击弹出弹窗。
- 弹窗「拍照」→ 调起相机；「相册」→ 调起相册；「取消」→ 关闭。
- 任一方式选图后预览正常，三张都选完可提交，后端正常落盘与展示。
- 已有照片时重新选择可替换。
- 后端接口、字段、存储不变，回归无影响。
