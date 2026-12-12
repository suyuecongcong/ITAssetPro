# 资产入库与账务协同功能规划

日期：2026-12-06
范围：行政资产入库（双流向）、IT/研发低值入库、固定资产标识、区域资产状态变更、月度领用归还导出、单据暂存、撤回优化

---

## 0. 现状基线（代码事实）

| 能力 | 现状 | 位置 |
| --- | --- | --- |
| 流程引擎 | 模板驱动：`WorkflowTemplate(AssetType × BusinessType) → Steps[{StepNo, Role, Name}]`，步骤为固定列表，**不支持条件分支** | `internal/model/workflow_template.go` |
| IT 采购入库 | `purchase_entry`：采购申请→资产接收→IT分配→采购报销单→财务建卡（必经财务） | `workflow_template.go:269` |
| 行政资产入库 | `admin_inbound`：采购申请→资产接收→财务建卡（必经财务） | `workflow_template.go:393` |
| 通用资产采购入库 | `purchase_entry_general`：无财务节点（可复用为低值流程骨架） | `workflow_template.go:382` |
| 行政资产模型 | `AdminAsset` 已有 SN 字段（可置空）、品牌/型号/颜色/尺寸/材质等无 SN 资产信息维度 | `internal/model/admin_asset.go` |
| 撤回 | 发起人撤回 = `terminate`（流程直接完结、从待办消失，`FinalizeTerminatedWorkflowWithTx` 归档资产）；仅"最近一个审批人"可 `rollback` 一步 | `internal/handler/workflow.go:5807` |
| 领用归还导出 | 已有 `/api/dashboard/records/receive-return/export`（按日期区间），列：时间/类型/资产编码/名称/移交人/接收人/操作人/说明；**无按月快捷导出、无固定资产标识列** | `internal/handler/dashboard.go:1712` |
| 区域 | 已有区域设置 `personnel.regions`（名称/编码前缀/角色指派），`transfer` 流程已存在 | `internal/model/region_setting.go` |
| 暂存 | 入库/采购表单**无草稿机制** | — |
| 固定资产标识 | 无统一字段；仅 `FinanceAssetNo` 可间接推断 | — |

**核心推论**：流程引擎不支持条件步骤，"按单价分流"不宜改造引擎，应采用**多业务类型 + 提交时拆单路由**方案（见 §1.2）。

---

## 1. 需求方案

### 1.1 行政资产入库流程改造（无 SN + 价格双流向）

**表单维度适配（无 SN）**：行政资产入库明细以 `AdminAsset` 现有维度为准——资产名称、分类、品牌、型号、颜色、尺寸、材质、数量/单价、供应商、购置日期、位置，SN 字段置为非必填且默认隐藏。前端 `app-admin-assets.js` 入库表单移除 SN 必填校验。

**价格双流向**：

| 单价区间 | 流向 | 流程 |
| --- | --- | --- |
| 单价 ≥ 4000 元 | 固定资产，入库后流转财务 | `admin_inbound`（保留财务建卡节点） |
| 1000 ≤ 单价 < 4000 元 | 低值资产，不流转财务 | 新增 `admin_inbound_low_value`：采购申请 → 资产接收（入库即完成） |
| 单价 < 1000 元 | 建议走现有行政耗材/通用入库，不在本次范围 | — |

**混合价格单据处理（决策点 D1）**：一张入库单含不同价位明细时，推荐**提交时按价位自动拆分为两张子单**（固定资产子单走 `admin_inbound`，低值子单走 `admin_inbound_low_value`），单号加后缀关联（如 `RK20261206-001-A/B`），审批记录互相可追溯。备选：按单内最高单价决定整张单流向（实现简单但低值资产会被迫过财务，不推荐）。

### 1.2 新增 IT/研发低值资产入库流程

- 新增业务类型 `purchase_entry_low_value`（IT 与研发资产共用，资产类型字段区分 `it` / `rd`），适用 1000 ≤ 单价 < 4000 元。
- 默认模板：`采购申请 → 资产接收 → IT确认`（3 步，无财务建卡、无采购报销）。
- 入库后资产写入 `IsFixedAsset = false`、`AssetLevel = low_value`（见 §1.3），不计入财务建卡待办。
- 与 1.1 共用拆单路由逻辑：IT 采购入库提交时同样按单价分流到 `purchase_entry` / `purchase_entry_low_value`。
- 研发资产若当前无独立资产类型，复用 IT 资产表 + 分类标记，避免新建整套表。

### 1.3 新增"固定资产"标识

**数据模型**（三张资产表统一加列，迁移见 §2）：

```go
IsFixedAsset bool   `gorm:"not null;default:false;index"` // 固定资产标识
AssetLevel   string `gorm:"size:20;index"`              // fixed / low_value / consumable
```

- **写入时机**：入库流程终审通过时按单价阈值自动写入（≥4000 → fixed；1000–4000 → low_value）；存量数据一次性回填：`finance_asset_no != ''` 或 `purchase_price >= 4000` → `fixed`。
- **阈值可配置（决策点 D2）**：建议放入 `app_settings`（键 `asset.fixed_threshold=4000`、`asset.low_value_threshold=1000`），避免硬编码，管理员可调。
- **筛选**：IT 资产列表、行政资产列表、通用资产列表新增"资产等级/是否固定资产"筛选器与列显示；导出 Excel 增加该列。
- **对账**：财务建卡待办列表仅显示 `IsFixedAsset = true` 的记录，月度导出携带标识（§1.5）。

### 1.4 区域资产状态变更（维修/报废寄回总部）

**业务场景**：区域资产需邮寄总部维修或报废时，区域管理员在资产详情页操作【变更】或【转移】，登记邮寄信息并更新状态。

**方案**：

- 新增业务类型 `asset_status_change`（资产状态变更），模板：`区域管理员发起 → 总部资产管理员确认收货`（2 步）。
- 表单关键信息：**变更类型**（维修寄回 / 报废寄回 / 其他）、**邮寄单号**（必填）、快递公司、**变更原因**（必填）、操作人员（自动取当前用户）、期望状态。
- 发起后资产状态 → `in_transit`（寄回中）；总部确认收货后 → `repairing`（维修中）或 `pending_scrap`（待报废），后者自动关联/发起对应维修或报废流程。
- 权限：区域管理员仅能操作本区域（`personnel.regions` 角色指派）内资产；复用现有区域路由回归逻辑（`workflow_region_routing_regression_test.go` 覆盖的模式）。
- 全程留痕：状态变更写入 `asset_flows`，邮寄单号入 `FormData` 并可在资产详情时间线查看。

### 1.5 按月导出领用/归还记录（供财务调账）

在现有 `ExportReceiveReturnRecords` 基础上增强，不新建链路：

- 新增 `month=YYYY-MM` 参数（与现有 start/end 日期参数互斥优先），一键导出整月。
- **拆分导出**：支持 `type=receive`（领用）/ `type=return`（归还）分别导出，也支持合并。
- **新增列**：资产等级（固定资产/低值）、单价、原值、财务资产编号、所属部门、区域——满足财务按固定资产变动调账。
- 前端在"记录报表"页加"按月导出"快捷区：月份选择器 + 【导出领用】【导出归还】按钮。
- 文件名规范：`领用记录_2026-12.xlsx` / `归还记录_2026-12.xlsx`。

### 1.6 单据暂存（草稿）

**数据模型**：新增通用草稿表，避免每个业务类型各建一张：

```go
type FormDraft struct {
    ID           int64     `gorm:"primaryKey"`
    DraftNo      string    `gorm:"uniqueIndex;size:40"`       // 草稿编号
    BusinessType string    `gorm:"size:40;index"`             // admin_inbound / purchase_entry ...
    InitiatorID  int64     `gorm:"index"`                     // 仅本人可见可编辑
    Title        string    `gorm:"size:200"`                  // 列表展示用（自动取首个明细名等）
    Payload      string    `gorm:"type:text"`                 // 表单 JSON 快照
    CreatedAt, UpdatedAt time.Time
}
```

- 入口：采购申请/入库填单页新增【暂存】按钮（另有每 60s 自动暂存，决策点 D3），关闭页面前有未保存提示。
- 恢复：填单页加载时检测本人该业务类型草稿 → 提示"继续上次编辑"；待办/发起页显示"我的草稿"列表（可删除）。
- 提交成功 / 单据被作废后删除对应草稿；草稿保留 30 天自动清理（定时任务复用现有 scheduler 模式）。

### 1.7 撤回逻辑优化

**现状痛点**：发起人撤回 = `terminate`，流程直接完结、单据消失，只能重新建单。

**改法**（按流程进度区分）：

| 场景 | 撤回行为 |
| --- | --- |
| 流程仍停留在**发起人自己可处理的第 1 步**（资产接收前、无下游操作） | `rollback` 到第 1 步，状态保持 `pending`，**回到发起人待办**，表单数据保留可编辑，重新提交即继续原流程 |
| 已有下游审批/资产已接收（进入后续业务） | 维持现状 `terminate`（资产归档保护逻辑 `ArchiveTerminatedPurchaseAssets` 不变），并明确提示"撤回后单据将作废" |
| 管理员撤回 | 维持 `terminate` |

- 关键实现：`resolveWorkflowWithdrawMode` 中发起人分支按 `CurrentStep` 与是否已生成有效资产分流；`WithdrawWorkflow` 的 rollback 路径已支持回退步骤与写 FormData，复用。
- 重新编辑：发起人从待办打开被撤回单据 → 表单回填 `FormData` → 保存走"更新 + 重新提交"接口，不产生新单号。
- 待办列表增加"已撤回（待修改）"标识，与正常待办区分。

---

## 2. 数据模型与迁移

| 变更 | 表 | 说明 |
| --- | --- | --- |
| 加列 | `it_assets` / `admin_assets` / `general_assets` | `is_fixed_asset` bool 索引、`asset_level` string(20) 索引 |
| 加列 | `it_assets` | `asset_kind` 标记 it / rd（研发），若已有分类可表达则复用 |
| 新表 | `form_drafts` | 单据草稿（§1.6） |
| 新表或复用 | 状态变更无新表 | 邮寄单号等存 `workflow_instances.form_data`，流转写 `asset_flows` |
| 配置 | `app_settings` | `asset.fixed_threshold`、`asset.low_value_threshold` |
| 回填迁移 | 三资产表 | `finance_asset_no != '' OR purchase_price >= 4000 → is_fixed_asset=true, asset_level='fixed'`；`1000<=price<4000 → low_value` |

迁移走现有版本化迁移机制（`database_migrations.go`），附带校验测试（参照 `acceptance_capitalization_migration_test.go` 模式）。

## 3. 接口变更（新增/调整）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/workflow/drafts` | 保存/更新草稿 |
| GET | `/api/workflow/drafts?business_type=` | 我的草稿列表 |
| DELETE | `/api/workflow/drafts/:id` | 删除草稿 |
| PUT | `/api/workflow/:id/resubmit` | 撤回单据编辑后重新提交（原流程继续） |
| POST | `/api/assets/status-change` | 发起区域资产状态变更（邮寄单号等） |
| GET | `/api/dashboard/records/receive-return/export` | 增加 `month`、`type` 参数与新列 |
| GET | 资产列表接口 | 增加 `asset_level`、`is_fixed` 筛选参数 |

路由统一注册在 `internal/router/routes.go`，权限复用现有角色中间件（区域变更校验区域管理员角色 + 区域数据范围）。

## 4. 前端变更

| 页面/模块 | 改动 |
| --- | --- |
| 行政入库表单（`app-admin-assets.js`） | 去 SN 必填、价格双流向提示、拆单结果提示、【暂存】按钮、草稿恢复 |
| IT/研发入库表单（`app-new-purchase.js` 等） | 低值流程入口、自动分流提示、暂存 |
| 资产列表页 | 固定资产标识列 + 筛选器 |
| 资产详情页 | 【变更】操作入口（区域管理员可见）、邮寄信息时间线 |
| 记录报表页 | 按月导出领用/归还 |
| 待办事项 | "已撤回（待修改）"标识 + 可编辑入口、"我的草稿"入口 |

## 5. 实施分期建议

| 阶段 | 内容 | 理由 |
| --- | --- | --- |
| P1 | §1.3 固定资产标识（模型+回填+筛选）+ §1.5 按月导出 | 财务对账诉求最直接，且是 1.1/1.2 的依赖（标识由入库流程写入） |
| P2 | §1.1 行政入库双流向 + §1.2 IT/研发低值流程 | 核心流程建设，依赖 P1 的标识字段 |
| P3 | §1.7 撤回优化 + §1.6 暂存 | 填单体验，依赖 P2 的新流程稳定 |
| P4 | §1.4 区域状态变更 | 相对独立，可并行但涉及区域权限验证，放最后收敛 |

## 6. 测试要点

- 流程模板：新业务类型模板种子与启用校验（`EnsureWorkflowTemplateDefaults` 幂等）。
- 拆单路由：混合价位单据拆分、边界值（999.99 / 1000 / 3999.99 / 4000）。
- 撤回：发起人逐步骤撤回矩阵（第 1 步 rollback / 资产已接收 terminate）；撤回后重新提交不产生新单号、资产不重复建档。
- 权限：区域管理员跨区域操作拒绝；低值资产不出现在财务建卡待办。
- 导出：月度边界（月初/月末/跨时区）、固定资产列、空月导出。
- 迁移回填：存量数据三档价位抽样核对。

## 7. 决策点汇总（需业务确认）

| # | 问题 | 建议 |
| --- | --- | --- |
| D1 | 混合价格单据按价位拆单，还是按最高单价定整单流向？ | 拆单（双流程并行，互不阻塞） |
| D2 | 4000 / 1000 阈值写死还是可配置？ | 可配置（app_settings），默认 4000 / 1000 |
| D3 | 暂存是否需要自动保存？ | 手动暂存 + 关闭页面前提示即可，自动暂存作为增强项后置 |
| D4 | 研发资产是独立资产类型还是 IT 资产加分类标记？ | IT 资产加分类标记，避免整套表重复 |
| D5 | 区域状态变更是否覆盖行政资产，还是仅 IT 资产？ | 先覆盖 IT 资产，行政资产视使用情况二期扩展 |

## 8. 实施记录（2026-12-08）

已全部实施完成，相对原规划的调整点：

- **撤回重新编辑**：采购入库撤回回退第 1 步后，`/workflow/:id/purchase-entry` 直接以原单数据渲染可编辑表单（`purchase_entry.html` 编辑模式），重新提交走 `HandleStep`（approve + form_data 合并）继续原流程，不产生新单号；该模式下隐藏"暂存"入口避免混淆。
- **IT 资产导出列**：`资产等级`/`单价` 未加入默认导出列（默认导出文件需保持可回导，导入表头校验为精确匹配），改为导出字段弹窗中的可选附加字段，默认不勾选。
- **json.Number 兼容**：`FormData` 反序列化使用 `UseNumber()`，`lifecycleFloat` 此前未处理 `json.Number` 导致完成入库时单价/等级丢失，已补（handler 与 service 两处）。
- **迁移兼容**：`add_asset_level_flags` 回填语句按列是否存在分步执行（早期精简表无 `finance_asset_no`/`purchase_price`），SQLite 与 Postgres 均已加守卫。
- **测试**：新增 `TestCreatePurchaseEntryRoutesLowValueByPrice`（2000 元 → purchase_entry_low_value，4 步）、`TestAdminInboundRoutesLowValueByPrice`（2000 元 → admin_inbound_low_value，2 步，完成后资产等级 low_value）；既有价格敏感测试用例价格调整为 ≥4000 以维持原断言语义。
- **价格下界复核**：行政及 IT/研发资产入库均校验单价不得低于 1000 元；999.99 元等耗材不再误入低值资产流程，前端提示与后端校验一致。
- **区域权限与总部路由**：状态变更按当前管理员的存放位置权限校验，禁止跨区域操作；发起后待办明确路由至总部资产管理员，总部收货后同步更新资产状态与存放位置。
- **撤回待办闭环**：采购入库（含低值流程）撤回到第 1 步后，候选处理人固定为原发起人，待办列表与通知均能回到原单，重新提交继续沿用原流程编号。
- **低值提交前检查**：按每条资产的实际流程校验处理人；IT／研发低值与通用资产只校验资产管理员、IT 工程师，不再错误要求配置财务处理人，单价 ≥4000 元的固定资产仍校验财务。
- **总部收货页面**：通用流程模板传入工作流指针，修复状态字段渲染中断导致邮寄信息和处理按钮不显示的问题，并补充完整页面回归测试。
- **撤回重提授权**：采购（含低值、通用）撤回到第 1 步后，将原发起人设为唯一明确处理人；真实登录会话仅含员工角色时也能重提，其他用户不能代改，避免“能打开但提交被拒绝”。
