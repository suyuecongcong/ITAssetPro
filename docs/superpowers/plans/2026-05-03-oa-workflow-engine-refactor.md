# OA 风格通用工作流引擎重构计划

## Context

当前工作流系统有 14+ 个硬编码业务类型，每种类型有专属 HTML 模板和在 8513 行 `HandleStep` 函数中的硬编码 switch/case 逻辑。目标：**全部迁移到通用引擎**，admin 在后台配置流程模板（步骤、角色、表单字段、权限标志、hook），用户从 `/workflow/pending` 发起和处理所有工作流，不再有任何硬编码业务类型。

**数据字段不变**：资产、库存等业务数据继续写入原有数据库字段，通过 hook 机制触发。

---

## 核心设计决策

### 1. 扩展 `WorkflowTemplateStep`

文件：`internal/model/workflow_template.go`

```go
type WorkflowTemplateStep struct {
    StepNo            int    `json:"step_no"`
    Role              string `json:"role"`
    Name              string `json:"name"`
    // 权限标志
    AllowInitiator    bool   `json:"allow_initiator,omitempty"`    // 允许发起人处理（如 purchase_entry 步骤4）
    AllowTargetUser   bool   `json:"allow_target_user,omitempty"`  // 允许 FormData 中指定的目标用户处理
    AllowAssignedUser bool   `json:"allow_assigned_user,omitempty"` // 允许 FormData 中指定的分配用户处理
    // Hook 名称
    OnApproveHook     string `json:"on_approve_hook,omitempty"`    // 审批通过时的中间侧效（非最终步骤）
    OnCompleteHook    string `json:"on_complete_hook,omitempty"`   // 最终步骤完成时的侧效
    OnRejectHook      string `json:"on_reject_hook,omitempty"`     // 拒绝时的侧效
    // 步骤回滚（asset_receive 步骤3拒绝时回滚到步骤2）
    OnRejectRollbackToStep int `json:"on_reject_rollback_to_step,omitempty"`
    // 可选：指定专属 HTML 模板（空 = 使用通用模板）
    PageTemplate      string `json:"page_template,omitempty"`
}
```

JSON 存储，`omitempty` 保证向后兼容，现有行反序列化时新字段为零值。

### 2. 新增 `WorkflowFieldDef` 类型

文件：`internal/model/workflow_template.go`（同文件追加）

```go
const (
    FieldTypeText           = "text"
    FieldTypeTextarea       = "textarea"
    FieldTypeSelect         = "select"
    FieldTypeNumber         = "number"
    FieldTypeDate           = "date"
    FieldTypeCheckbox       = "checkbox"
    FieldTypeRepeatingGroup = "repeating_group"
    FieldTypeFileImport     = "file_import"
    FieldTypeAssetSelector  = "asset_selector"
    FieldTypeItemQtyTable   = "item_qty_table"
)

type WorkflowFieldOption struct {
    Label string `json:"label"`
    Value string `json:"value"`
}

type WorkflowFieldDef struct {
    Key         string                `json:"key"`
    Label       string                `json:"label"`
    Type        string                `json:"type"`
    Required    bool                  `json:"required,omitempty"`
    Placeholder string                `json:"placeholder,omitempty"`
    Options     []WorkflowFieldOption `json:"options,omitempty"`
    SubFields   []WorkflowFieldDef    `json:"sub_fields,omitempty"` // repeating_group 子字段
    AllowImport bool                  `json:"allow_import,omitempty"` // repeating_group 支持 Excel 导入
    Multiple    bool                  `json:"multiple,omitempty"`
    StepNo      int                   `json:"step_no,omitempty"`  // 0=发起表单，N=第N步
    ReadOnly    bool                  `json:"read_only,omitempty"`
}

type WorkflowFieldDefs []WorkflowFieldDef
// 实现 driver.Valuer + sql.Scanner（同 WorkflowTemplateSteps 模式）
```

`WorkflowTemplate` 新增字段：
```go
FieldDefs WorkflowFieldDefs `gorm:"type:text" json:"field_defs"`
```

GORM AutoMigrate 自动补列，现有行 NULL → 空切片。

### 3. Hook 注册机制

新文件：`internal/handler/workflow_hooks.go`

```go
type WorkflowHookFunc func(tx *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error

var workflowHookRegistry = map[string]WorkflowHookFunc{}

func registerWorkflowHook(name string, fn WorkflowHookFunc) { ... }
func callWorkflowHook(name string, tx *gorm.DB, wf *model.WorkflowInstance, operatorID int64) error { ... }

func init() {
    registerWorkflowHook("completeScrapWorkflow",          hookCompleteScrap)
    registerWorkflowHook("completeReturnWorkflow",         hookCompleteReturn)
    registerWorkflowHook("completeRepairWorkflow",         hookCompleteRepair)
    registerWorkflowHook("completeTransferWorkflow",       hookCompleteTransfer)
    registerWorkflowHook("completeAssetReceiveWorkflow",   hookCompleteAssetReceive)
    registerWorkflowHook("completeGeneralApplyWorkflow",   hookCompleteGeneralApply)
    registerWorkflowHook("completeGeneralReturnWorkflow",  hookCompleteGeneralReturn)
    registerWorkflowHook("completeGeneralAssignWorkflow",  hookCompleteGeneralAssign)
    registerWorkflowHook("createAssetFromWorkflowIdle",    hookCreateAssetIdle)
    registerWorkflowHook("createGeneralItemsFromWorkflow", hookCreateGeneralItems)
    registerWorkflowHook("updateAssetFinanceInfo",         hookUpdateAssetFinanceInfo)
    registerWorkflowHook("finalizeTerminatedWorkflow",     hookFinalizeTerminated)
    registerWorkflowHook("applyGeneralAssignApproval",     hookApplyGeneralAssignApproval)
    registerWorkflowHook("insertAssetReceiveCorrection",   hookInsertAssetReceiveCorrection)
}
```

每个 `hook*` 函数是现有 `complete*Workflow` 方法的适配器，去掉 `*gin.Context` 和 `(h *WorkflowHandler)` 接收者，接受 `(tx *gorm.DB, wf *model.WorkflowInstance, operatorID int64) error`。

### 4. 通用 `HandleStep` 引擎

替换现有 785 行的 `HandleStep` switch/case：

```
1. 加载 workflow 实例
2. 从模板获取 currentStepDef
3. 权限检查（通用）：
   a. 委托用户优先
   b. AllowInitiator → 允许 workflow.InitiatorID
   c. AllowTargetUser → 允许 FormData["target_user_id"] 或 FormData["pending_user_id"]
   d. AllowAssignedUser → 允许 FormData["asset_receive_reviewer_user_id"]
   e. 角色匹配 currentStepDef.Role 或 admin
4. 绑定 HandleStepRequest
5. 拒绝路径：
   a. 若 OnRejectRollbackToStep > 0 → 回滚到指定步骤（不终止流程）
   b. 否则：调用 OnRejectHook（若有），设置 status=rejected
6. 合并 FormData
7. 调用 OnApproveHook（若有）：
   a. 若 hook 返回 errStepHandled → hook 已自行推进步骤，直接返回
8. 推进步骤：
   a. CurrentStep < TotalSteps → CurrentStep++，更新 CurrentRole，通知
   b. 最终步骤 → 调用 OnCompleteHook（若有），status=completed
```

### 5. 权限解析重构

`resolveWorkflowPendingUserIDsForRole` 从模板步骤定义读取 `AllowInitiator`/`AllowTargetUser`/`AllowAssignedUser`，替换现有 8 个 business_type 特判分支。

---

## 全部 18 个模板的 Hook 映射

| 模板 | 步骤 | AllowInitiator | AllowTargetUser | AllowAssignedUser | OnApproveHook | OnCompleteHook | OnRejectHook | RollbackTo |
|------|------|:-:|:-:|:-:|---|---|---|:-:|
| scrap | 5 | | | | | completeScrapWorkflow | | |
| purchase_entry | 3 | | | | createAssetFromWorkflowIdle | | | |
| purchase_entry | 4 | ✓ | | | | | | |
| purchase_entry | 5 | | | | | updateAssetFinanceInfo | | |
| return | 2 | | | | | completeReturnWorkflow | finalizeTerminatedWorkflow | |
| asset_receive | 2 | | ✓ | | insertAssetReceiveCorrection | completeAssetReceiveWorkflow | | |
| asset_receive | 3* | | | ✓ | | completeAssetReceiveWorkflow | | 2 |
| repair | 2 | | | | | completeRepairWorkflow | finalizeTerminatedWorkflow | |
| transfer | 2 | | ✓ | | | completeTransferWorkflow | finalizeTerminatedWorkflow | |
| general_apply | 2 | | | | | completeGeneralApplyWorkflow | finalizeTerminatedWorkflow | |
| general_return | 2 | | | | | completeGeneralReturnWorkflow | finalizeTerminatedWorkflow | |
| general_assign | 1 | | | | applyGeneralAssignApproval | | finalizeTerminatedWorkflow | |
| general_assign | 2 | | ✓ | | | completeGeneralAssignWorkflow | finalizeTerminatedWorkflow | |
| purchase_entry_general | 3 | | | | createGeneralItemsFromWorkflow | | | |
| purchase_entry_general | 4 | ✓ | | | | | | |
| warranty_expiring | 1 | | | | | | | |
| inventory | 1 | | | | | | | |
| admin_inbound/scrap/return/repair | all | | | | | | | |
| intangible_inbound/scrap | all | | | | | | | |

*asset_receive 步骤3 是动态插入的，不在默认模板 Steps 中。

---

## 路由变更

### 删除（17 条专属页面路由）
```
GET /workflow/purchase-entry
GET /workflow/:id/purchase-entry
GET /workflow/:id/asset-receive
GET /workflow/:id/it-assign
GET /workflow/:id/purchase-reimbursement
GET /workflow/:id/finance-card
GET /workflow/:id/scrap
GET /workflow/:id/repair
GET /workflow/:id/return
GET /workflow/:id/general-apply
GET /workflow/:id/general-assign
GET /workflow/:id/general-return
GET /workflow/:id/general-receive
GET /workflow/:id/general-it-confirm
GET /workflow/:id/general-reimbursement
GET /workflow/:id/transfer
GET /workflow/:id/warranty-expiring
```

### 新增（3 条通用路由）
```
GET  /workflow/new/:business_type              → WorkflowInitiatePage
GET  /workflow/:id/step                        → WorkflowStepPage
GET  /api/workflow/templates/initiatable       → GetInitiatableWorkflowTemplates
```

### 保留不变
所有 `POST /api/workflow/...` 和 `GET /api/workflow/...` API 路由不变。

---

## 文件变更清单

### 修改文件

| 文件 | 变更内容 |
|------|---------|
| `internal/model/workflow_template.go` | 扩展 `WorkflowTemplateStep`（7个新字段）；新增 `WorkflowFieldDef`/`WorkflowFieldDefs` 类型；`WorkflowTemplate` 加 `FieldDefs` 列；更新 `DefaultWorkflowTemplates()` 为全部18个模板填充 hook 字段和字段定义；更新 `EnsureWorkflowTemplateDefaults()` 同步字段定义；更新 `cloneWorkflowTemplate()` |
| `internal/handler/workflow.go` | 替换 `HandleStep` 为通用引擎；删除所有 20+ 专属 `*Page` handler；新增 `WorkflowStepPage`、`WorkflowInitiatePage`、`GetInitiatableWorkflowTemplates`；重构 `resolveWorkflowPendingUserIDsForRole` 使用 allow_* 标志；更新 `PendingListPage` 传入 `initiatable_types` |
| `internal/handler/general_asset_workflow.go` | 删除 3 个专属页面 handler；保留 `createGeneralItemsFromWorkflow`（成为 hook） |
| `internal/router/routes.go` | 删除 17 条专属路由；新增 3 条通用路由；admin 组新增 2 条 |
| `internal/handler/admin_workflow_settings.go` | 新增 `CreateWorkflowType`、`DeleteWorkflowType`；扩展 `UpdateWorkflowTemplate` 接受 `FieldDefs` |
| `web/templates/workflow/pending_list.html` | 新增"发起新流程"区域；删除 repair/return/transfer 内联弹窗；简化 action 按钮逻辑 |
| `web/static/js/app-workflow-pending.js` | `getHandleUrl` 简化为 `/workflow/${id}/step`；删除 repair/return/transfer 弹窗分发逻辑 |
| `web/static/js/app-core.js` | 删除 `STEP_HANDLE_URL` 常量 |
| `web/static/js/app-workflow-modals.js` | 删除 `openWorkflowRepairModal`、`openWorkflowReturnModal`、`openWorkflowTransferModal` 及相关函数 |
| `web/templates/admin/workflow_settings.html` | 新增创建/删除自定义流程类型 UI；新增字段定义编辑器 |

### 新增文件

| 文件 | 内容 |
|------|------|
| `internal/handler/workflow_hooks.go` | Hook 注册表 + 所有 hook 适配函数 |
| `web/templates/workflow/workflow_step.html` | 通用步骤处理页（替换全部 17 个专属模板） |
| `web/templates/workflow/workflow_initiate.html` | 通用发起表单 |

### 删除文件（17 个专属模板）

```
web/templates/workflow/purchase_entry.html
web/templates/workflow/asset_receive.html
web/templates/workflow/asset_receive_confirm.html
web/templates/workflow/it_assign.html
web/templates/workflow/purchase_reimbursement.html
web/templates/workflow/finance_card.html
web/templates/workflow/workflow_scrap.html
web/templates/workflow/workflow_repair.html
web/templates/workflow/workflow_return.html
web/templates/workflow/workflow_transfer.html
web/templates/workflow/workflow_general_apply.html
web/templates/workflow/workflow_general_assign.html
web/templates/workflow/workflow_general_return.html
web/templates/workflow/workflow_general_receive.html
web/templates/workflow/workflow_general_it_confirm.html
web/templates/workflow/workflow_general_reimbursement.html
web/templates/workflow/workflow_warranty_expiring.html
```

---

## 通用模板架构

### `workflow_step.html`

接收数据：
```go
gin.H{
    "workflow":         workflow,        // WorkflowInstance（含 FormData）
    "template":         tpl,             // WorkflowTemplate（含 Steps + FieldDefs）
    "current_step_def": stepDef,         // 当前步骤定义
    "field_defs":       stepFieldDefs,   // 当前步骤的字段定义
    "all_steps":        tpl.Steps,       // 用于进度条
    "biz":              bizData,         // WorkflowBizData（资产/订单等）
    "user":             user,
    "role":             role,
    "roles_str":        rolesStr,
}
```

渲染逻辑：
- 顶部：流程号、类型名、步骤进度条
- 历史数据区：只读展示前序步骤的 FormData（按 FieldDefs 中 ReadOnly=true 的字段）
- 当前步骤表单：按 `field_defs` 渲染 10 种字段类型
- 操作按钮：审批/拒绝/撤回/委托

### `workflow_initiate.html`

接收数据：
```go
gin.H{
    "template":      tpl,
    "business_type": businessType,
    "field_defs":    step1FieldDefs,
    "departments":   departments,
    "user":          user,
}
```

---

## 存量实例兼容性

**无需数据迁移**。现有 `WorkflowInstance` 行的 `business_type` 和 `current_step` 不变。通用引擎从模板读取步骤定义，模板在启动时由 `EnsureWorkflowTemplateDefaults()` 更新。

关键保证：
- 空 hook 字段 = 无操作，不会 panic
- `AllowTargetUser`/`AllowAssignedUser` 依赖 FormData 中已有的 key（`pending_user_id`、`target_user_id` 等），这些 key 在实例创建时已写入
- `asset_receive` 步骤3 的 `AllowAssignedUser` 依赖 `asset_receive_reviewer_user_id`，该 key 在步骤2 approve 时写入，存量实例已有

---

## 验证方案

1. **编译验证**：`go build ./...` 通过
2. **Schema 验证**：启动后检查 `workflow_templates` 表有 `field_defs` 列，18 个模板的 hook 字段已填充
3. **核心流程验证**（每种类型走一遍完整流程）：
   - purchase_entry：步骤3完成后资产入库（idle），步骤4只有发起人可处理，步骤5完成后财务信息更新
   - asset_receive：无修正路径 + 有修正路径（步骤3动态插入）
   - scrap/repair/return/transfer：完成后业务数据正确更新；拒绝后 finalizeTerminatedWorkflow 正确执行
   - general_assign：步骤1 applyGeneralAssignApproval 执行，步骤2 只有目标用户可处理
   - purchase_entry_general：步骤3 createGeneralItemsFromWorkflow 执行
4. **存量实例验证**：对现有 pending 实例调用 HandleStep，权限检查结果与迁移前一致
5. **通用步骤页验证**：所有 18 种类型的 `/workflow/:id/step` 页面正确渲染字段和历史数据
6. **发起流程验证**：`/workflow/pending` 显示可发起类型，点击发起 → 填写表单 → 提交 → 出现在待办列表
7. **`go test ./...`**：现有测试通过
