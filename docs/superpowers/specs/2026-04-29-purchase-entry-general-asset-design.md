# 采购入库支持通用资产分流设计

## 背景

现有采购入库工作流（`purchase_entry`）为5步流程，仅支持固定资产（需资产编号、财务建卡）。实际采购中常包含低值易耗品（鼠标、键盘、耗材等），这些物品不需要单品管理，应入库到通用资产（GeneralItem + GeneralStock），走更简化的流程。

## 需求总结

- 步骤1采购页面每个设备行可独立选择「固定资产/通用资产」
- 提交时按类型拆分为独立工作流：固定资产走5步，通用资产走4步（无财务建卡）
- 通用资产步骤3完成后自动入库到 GeneralItem + GeneralStock
- 按「分类+名称+品牌+型号」匹配现有物料，匹配到则增加库存，否则新建

## 方案：步骤1共享 + 步骤2-4独立页面

- 步骤1共用现有采购申请页面，设备行新增资产类型开关
- 提交后拆分为独立 WorkflowInstance
- 通用资产的步骤2-4使用独立专用模板，无技术规格和财务相关字段

## 第1节：整体流程与工作流拆分

### 提交时拆分逻辑

```
采购单提交
  ├─ 固定资产行 → WorkflowInstance (business_type=purchase_entry, total_steps=5)
  └─ 通用资产行 → WorkflowInstance (business_type=purchase_entry_general, total_steps=4)
```

- 如果全是固定资产或全是通用资产，只创建一个工作流
- 混合时创建两个工作流，共享同一张采购单信息（合同、供应商等）
- 拆分后各自独立流转，互不阻塞

### 通用资产工作流4步

| 步骤 | 角色 | 说明 | 页面模板 |
|------|------|------|---------|
| 1 | 采购 | 采购申请（共享现有页面） | `purchase_entry.html` |
| 2 | 资产管理员 | 确认入库（无资产编号录入） | 新建 `workflow_general_receive.html` |
| 3 | IT工程师 | 确认验收（无技术规格）→ 触发自动入库 | 新建 `workflow_general_it_confirm.html` |
| 4 | 采购/发起人 | 报销单（与固定资产相同） | 新建 `workflow_general_reimbursement.html` |
| 完成 | — | 流程结束（无财务建卡） | — |

### 自动入库触发

步骤3通过后调用 `createGeneralItemsFromWorkflow`，按「分类+名称+品牌+型号」匹配现有 GeneralItem，匹配到则增加库存，否则新建物料+库存记录。

## 第2节：数据模型变更

### ITInboundOrderItem 新增字段

```go
IsFixedAsset *bool  `json:"is_fixed_asset" gorm:"default:true"`  // 是否固定资产
```

- `*bool` 三态：`true`=固定资产（默认），`false`=通用资产，`nil`=兼容旧数据视为固定资产
- 存入 FormData 后续步骤可读取

### WorkflowTemplate 新增记录

```go
WorkflowTemplate{
    AssetType:    "it",
    BusinessType: "purchase_entry_general",
    Name:         "通用资产采购入库流程",
    Steps: WorkflowTemplateSteps{
        {StepNo: 1, Role: "purchase",    Name: "采购申请"},
        {StepNo: 2, Role: "asset_admin", Name: "资产接收"},
        {StepNo: 3, Role: "it_engineer", Name: "IT确认"},
        {StepNo: 4, Role: "purchase",    Name: "采购报销"},  // 允许发起人处理
    },
}
```

### 不新增独立表

通用资产行的数据通过 WorkflowInstance 的 FormData（JSON）传递。入库完成后数据落地在 `general_items` + `general_stocks` + `general_stock_flows` 三张现有表中。

### GeneralFlow 来源标记

自动入库时创建的 GeneralFlow 记录，`FlowType` 使用 `"purchase_in"`，`Remark` 中记录工作流ID便于溯源。

## 第3节：Handler 与路由变更

### 新增路由

```go
GET  /workflow/:id/general-receive          // 步骤2：资产接收
GET  /workflow/:id/general-it-confirm       // 步骤3：IT确认
GET  /workflow/:id/general-reimbursement    // 步骤4：报销单
```

### 步骤1提交逻辑修改（`createPurchaseEntryWorkflow`）

按设备行的 `is_fixed_asset` 字段分组：
- `is_fixed_asset=true` → 调用现有逻辑创建5步工作流
- `is_fixed_asset=false` → 创建4步工作流（`business_type=purchase_entry_general`）
- 两组共享同一份合同/供应商/验收信息
- 某组为空则不创建对应工作流

### 步骤2 handler（`GeneralReceive`）— 新建

- 展示采购信息（只读）+ 通用资产行列表
- 无资产编号录入
- 资产管理员确认数量无误后通过

### 步骤3 handler（`GeneralITConfirm`）— 新建

- 展示前两步信息（只读）
- IT工程师确认验收 → 通过后调用 `createGeneralItemsFromWorkflow`
- 不录入技术规格，仅有确认/拒绝操作 + 备注

### 步骤4 handler（`GeneralReimbursement`）— 新建

- 与固定资产步骤4逻辑相同：报销单号、金额、日期、合同编号
- 通过后工作流直接完成（无步骤5）

### 核心函数 `createGeneralItemsFromWorkflow`

```
输入：WorkflowInstance（含 FormData 中的通用资产行）
逻辑：
  for each 通用资产行:
    1. 按 分类+名称+品牌+型号 查询 GeneralItem
    2. 找到 → 更新描述等字段，GeneralStock.StockQuantity += 数量
    3. 未找到 → 新建 GeneralItem + GeneralStock
    4. 创建 GeneralFlow（type=purchase_in, quantity=数量）
输出：创建/更新的 GeneralItem 列表
```

事务内执行，任何一条失败则全部回滚。

## 第4节：前端模板变更

### 步骤1（`purchase_entry.html`）修改

- 设备行表格新增「资产类型」列：select 下拉，`固定资产`（默认）/ `通用资产`
- 选「通用资产」时隐藏无关字段
- Excel 模板新增「资产类型」列，导入时自动识别
- 设备行数据结构新增 `is_fixed_asset` 字段

### 新建 `workflow_general_receive.html`（步骤2）

- 顶部：流程编号、当前步骤、状态
- 采购信息区（只读）：合同、供应商、验收内容
- 通用资产清单表格（只读）：类别、名称、品牌、型号、数量、单价、备注
- 底部：通过/拒绝按钮 + 处理意见输入框
- 无资产编号录入区域

### 新建 `workflow_general_it_confirm.html`（步骤3）

- 顶部：流程编号、步骤进度
- 前序信息区（只读）：采购信息 + 资产接收确认
- 通用资产清单表格（只读）
- IT确认区：备注输入框
- 底部：确认验收/拒绝按钮
- 无技术规格（CPU/内存/存储/显卡）录入区域

### 新建 `workflow_general_reimbursement.html`（步骤4）

- 顶部：流程编号、步骤进度
- 前序信息区（只读）
- 报销单表单：报销单号、报销金额、报销日期、合同编号、附件说明、备注
- 底部：提交/拒绝按钮
- 通过后页面显示「流程已完成」

### 待办通知适配

`todo_notifier.go` 新增 `purchase_entry_general` 类型，指向对应步骤页面路由。

## 影响范围

| 文件 | 变更类型 | 说明 |
|------|---------|------|
| `internal/model/it_inbound_order.go` | 修改 | ITInboundOrderItem 新增 IsFixedAsset 字段 |
| `internal/model/workflow_template.go` | 修改 | 新增 purchase_entry_general 模板种子数据 |
| `internal/handler/workflow.go` | 修改 | 提交拆分逻辑 + 通用资产业务类型处理 |
| `internal/handler/general_asset_workflow.go` | 新建 | 3个步骤 handler + createGeneralItemsFromWorkflow |
| `internal/router/routes.go` | 修改 | 新增3条页面路由 |
| `web/templates/purchase_entry.html` | 修改 | 设备行新增资产类型选择 |
| `web/templates/workflow_general_receive.html` | 新建 | 步骤2页面 |
| `web/templates/workflow_general_it_confirm.html` | 新建 | 步骤3页面 |
| `web/templates/workflow_general_reimbursement.html` | 新建 | 步骤4页面 |
| `internal/service/todo_notifier.go` | 修改 | 新增 business_type 分发 |
