# 入库流程资产管理员接收后打印资产标签设计

## 背景

采购入库工作流（`purchase_entry`）共 5 步，资产管理员（`asset_admin`）在第 2 步「资产接收」操作。该步通过后，`createAssetFromWorkflowIdle` 会立即创建资产记录（状态 `idle`），并把新资产 ID 写入 `formData["created_asset_ids"]`（`internal/handler/workflow.go:6410` 附近）。

物理入库通常需要给资产贴标签，因此资产管理员完成接收后应能就地打印这批新资产的标签。

`/print` 页面已具备完整的标签打印能力：
- 前端路由 `GET /print` → `PrintIndexPage`（`internal/router/routes.go:305`），渲染 `web/templates/print_index.html`，JS 入口 `web/static/js/app-print.js`。
- 「资产标签」tab 调用 `GET /api/assets/labels?ids=...`（`internal/handler/asset.go:4165` `LabelData`），用 `gofpdf` 生成 60×40mm PDF，支持二维码（`go-qrcode` 已集成）。
- 标签字段/排版由 `LabelTemplateSetting` / `DefaultLabelTemplate` 控制，管理员可在 `/admin/print-settings` 配置。

但目前：第 2 步接收完成后没有任何引导去打印标签，资产管理员需自行记住新建的资产并去 `/print` 手动勾选。本需求消除这一断点。

## 需求总结

- 资产管理员在第 2 步「资产接收」通过（资产已创建）后，前端弹窗提示「已接收 N 个资产」，并提供「打印标签」按钮。
- 点击按钮跳转 `/print?tab=asset_label&ids=<逗号分隔>`，资产标签 tab 自动加载并预览这批资产的标签。
- 标签内容/排版复用现有标签模板，不新增模板、不新建打印队列表。

## 方案：响应透传 + 前端弹窗跳转

后端在第 2 步 approve 的成功响应 `data` 中透传 `created_asset_ids`（该值已在 `createAssetFromWorkflowIdle` 写入 `formData`，仅透传，不新增接口、不新增表）。前端识别后弹窗，按钮按 ids 拼 `/print` URL；`app-print.js` 解析 URL 参数自动预览。

不采用「前端再调接口查刚入库资产」方案——多一次查询、多一个接口，无收益。
不采用「沉淀待打印记录」方案——用户已选定弹窗+跳转预览，无需维护打印队列状态。

## 第 1 节：数据流

```
资产管理员在第2步点「通过/接收」
  → POST /api/workflow/:id/step  (action=approve)
后端 HandleStep:
  → 权限校验（asset_admin / admin）
  → createAssetFromWorkflowIdle 创建资产 → formData["created_asset_ids"]=[...]
  → 推进 CurrentStep 2→3
  → 成功响应 data 透传 created_asset_ids   ← 新增
前端 app-workflow-*.js:
  → 识别 business_type=purchase_entry + 第2步 approve + created_asset_ids 非空
  → 弹窗（「打印标签」按钮 + 「返回待办」按钮）
用户点「打印标签」:
  → location = /print?tab=asset_label&ids=1,2,3
app-print.js 启动:
  → 解析 location.search 的 tab、ids
  → tab=asset_label 且 ids 非空 → 切到资产标签 tab，加载这批 ids 并触发标签预览
```

## 第 2 节：后端改动

文件：`internal/handler/workflow.go`，第 2 步 approve 分支（`HandleStep` 内，`createAssetFromWorkflowIdle` 之后、返回响应处）。

- 将 `formData["created_asset_ids"]` 透传到该次 `approve` 的成功响应 `data` 中（字段名沿用 `created_asset_ids`，JSON 数组）。
- 若现有响应已携带 `data`，合并该字段；不改变其余响应结构、不改变资产生成逻辑、不影响其他步骤与其他 `business_type`。
- 数组元素为创建出的资产 ID（int64）。若本次未创建任何资产，传空数组 `[]`（前端据此隐藏按钮）。

约束：
- 仅在 `purchase_entry` 第 2 步 approve 生效；reject/其他动作不变。
- 不修改现有表结构（符合「优先复用现有表」硬约束）。

## 第 3 节：前端改动

### 3.1 接收操作弹窗

文件：资产管理员第 2 步接收操作所在的前端 JS（`web/static/js/app-workflow-*.js`，由编码子代理定位具体文件）。

- 收到第 2 步 approve 成功响应后：
  - 若 `data.created_asset_ids` 为非空数组：弹窗文案「已接收 N 个资产」，提供两个按钮——「打印标签」（主按钮，`href=/print?tab=asset_label&ids=<逗号分隔>`）与「返回待办」（跳 `/workflow/pending`，沿用现有模式）。
  - 若为空数组或缺省：维持现有提示与跳转，不显示「打印标签」按钮。
- 跳转目标 URL 形如：`/print?tab=asset_label&ids=1,2,3`。

### 3.2 /print 自动预览

文件：`web/static/js/app-print.js`。

- 启动时解析 `location.search`：
  - `tab=asset_label` → 自动切换到「资产标签」tab。
  - `ids=<逗号分隔>` → 将这批资产作为已选，复用现有 `LabelData` / `/api/assets/labels` 渲染逻辑触发标签预览（不新建 UI 组件、不改标签排版）。
- 兼容无参数访问：未带 `tab`/`ids` 时保持现有默认行为。
- ids 来源可信（由后端在本流程内生成），前端只做解析与回填，不做额外鉴权（鉴权沿用 `/print` 与 `/api/assets/labels` 现有访问控制）。

## 第 4 节：标签内容与模板

- 复用 `DefaultLabelTemplate` / `LabelTemplateSetting`（含二维码，`go-qrcode` 已集成）。
- 管理员可在 `/admin/print-settings` 调整字段与排版，本次不强制改变默认模板。
- 不启用 `Asset.QRCodeURL` 字段（保持现状，沿用模板内二维码渲染）。

## 第 5 节：边界与错误处理

| 场景 | 处理 |
|------|------|
| `created_asset_ids` 为空 | 不显示「打印标签」按钮，保留原提示 |
| 一次创建多个资产 | 现有 `LabelData` 支持多 ids，沿用，无特殊处理 |
| 流程未走完（仍在第 3~5 步） | 不影响：第 2 步即可打印标签，后续步骤正常流转 |
| 权限 | 第 2 步仅 `asset_admin`/`admin` 可操作（现有校验）；`/print` 预览沿用现有访问控制 |
| ids 非法/不存在 | 由 `/api/assets/labels` 现有逻辑过滤，前端不额外校验 |

## 第 6 节：测试

后端（Go 测试）：
- 第 2 步 approve 成功响应包含正确的 `created_asset_ids`：
  - 单资产创建 → 数组长度 1、值正确。
  - 多资产创建 → 数组长度 N、值正确。
  - 未创建资产 → 空数组。
- 其他动作（reject）/ 其他步骤 / 其他 `business_type` 的响应不含该字段或不受影响。

前端（手动验证）：
- 第 2 步接收成功后弹窗出现「打印标签」按钮（有资产时）。
- 按钮跳转 URL 形如 `/print?tab=asset_label&ids=...`。
- 进入 `/print` 后自动切到资产标签 tab 并预览这批标签。
- 空数组时不显示按钮。
- 直接访问 `/print`（无参数）行为不变。

## 不做（YAGNI）

- 不新建打印队列表 / 待打印状态（非「沉淀记录」模式）。
- 不新增标签模板、不改默认模板。
- 不启用/填充 `Asset.QRCodeURL`。
- 不改动其他工作流、其他步骤、其他 `business_type`。
