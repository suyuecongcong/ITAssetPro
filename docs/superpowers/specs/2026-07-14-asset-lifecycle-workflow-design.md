# 多资产类型生命周期流程化设计

## 背景

系统当前的 IT 设备生命周期已经以工作流为主线，覆盖采购入库、资产接收、IT 分配、员工确认领用、归还和报废。通用资产已有库存、领用、退回、分配和采购入库链路，但存在业务类型错配。行政资产和无形资产已经有新式台账页面、模型、API 和默认工作流模板，但页面动作主要直接修改台账，没有真正进入流程引擎。

本设计将通用资产、行政资产、无形资产都改为以工作流引擎为主线。各类资产字段差异较大，因此每类资产保留独立发起页、步骤处理页和完成落账逻辑，不做一个通用大表单。

## 目标

- 采购入库、下发/领用、回收/退回、报废/注销都通过 `WorkflowInstance`、`WorkflowStep`、待办和通知流转。
- 各资产类型使用专属页面和专属字段，页面只提交当前步骤所需数据。
- 流程完成或关键步骤通过后，统一写入台账、库存、责任人、状态和流水。
- 修正通用资产领用申请误用 `general_assign` 的问题，让业务类型、待办页面和模板语义一致。
- 行政资产、无形资产的新式页面从“直接改台账”变为“发起流程 + 查询台账 + 必要管理员修正”。

## 非目标

- 不重写现有 IT 设备采购入库流程。
- 不合并所有资产为同一张资产表。
- 不把所有入库字段塞进一个万能页面。
- 不一次性替换历史数据，只保证新流程可用，并兼容已有台账记录展示。

## 现状调研

### IT 设备

IT 设备已有真实工作流：

- 采购入库：`purchase_entry`
- 资产接收：步骤 2 创建资产草稿或入库资产
- IT 确认/分配：步骤 3 写规格和入库流水
- 财务建卡：步骤 5 更新财务信息
- 下发/领用：`asset_receive`
- 回收/退回：`return`
- 报废/处置：`scrap`

这些流程作为其他资产类型的参照。

### 通用资产

通用资产已有：

- 台账：`general_items`
- 库存：`general_stocks`
- 库存流水：`general_stock_flows`
- 申请单：`general_orders`
- 工作流页面：领用、分配、退回、采购入库步骤页

主要问题：

- `CreateApplyOrder` 目前创建的是 `BusinessTypeGeneralAssign`，应改为 `BusinessTypeGeneralApply`。
- 报废是直接调用 `/api/general-items/scrap`，没有工作流审批。
- 采购入库链路已接近可用，但需要纳入统一生命周期验收。

### 行政资产

行政资产已有：

- 行政固定资产台账：`admin_assets`
- 行政耗材台账：`admin_consumable_items`
- 行政耗材库存：`admin_consumable_stocks`
- 行政固定资产流水：`admin_asset_flows`
- 行政耗材流水：`admin_consumable_flows`
- 入库、出库、报废相关订单模型
- 默认工作流模板：`admin_inbound`、`admin_return`、`admin_scrap`、`admin_repair`

主要问题：

- 新增行政固定资产直接创建 `admin_assets`。
- 领用和退回直接改 `status/responsible_user_id`。
- 耗材领用直接扣库存。
- 报废流程模板存在，但页面没有发起/处理真实流程。

### 无形资产

无形资产已有：

- 台账：`intangible_assets`
- 入库订单模型：`intangible_inbound_orders`
- 出库/授权订单模型：`intangible_outbound_orders`
- 注销订单模型：`intangible_scrap_orders`
- 默认工作流模板：`intangible_inbound`、`intangible_scrap`
- 页面 CRUD 和 90 天到期提醒

主要问题：

- 新增、编辑、删除直接操作台账。
- 没有授权/下发、回收/解绑、注销的真实工作流。
- `disposed`、`scrapped` 状态口径不一致，需要统一。

## 方案总览

采用“统一生命周期骨架 + 专属资产页面”的方案：

| 生命周期动作 | IT 设备 | 通用资产 | 行政资产 | 无形资产 |
| --- | --- | --- | --- | --- |
| 采购入库 | 保留 `purchase_entry` | 保留并验收 `purchase_entry_general` | 新增/接通 `admin_inbound` | 新增/接通 `intangible_inbound` |
| 下发/领用 | 保留 `asset_receive` | 修正 `general_apply`，保留 `general_assign` | 新增 `admin_checkout` | 新增 `intangible_assign` |
| 回收/退回 | 保留 `return` | 保留 `general_return` | 接通 `admin_return` | 新增 `intangible_return` |
| 报废/注销 | 保留 `scrap` | 新增 `general_scrap` | 接通 `admin_scrap` | 接通 `intangible_scrap` |

工作流负责：

- 生成待办
- 控制步骤角色
- 保存步骤表单数据
- 记录处理意见
- 触发通知
- 在关键节点或完成时调用专属落账函数

资产页面负责：

- 展示台账
- 发起对应流程
- 展示流程状态入口
- 管理员必要时做非流程字段修正

## 业务类型

保留现有类型：

- `purchase_entry`
- `purchase_entry_general`
- `general_apply`
- `general_assign`
- `general_return`
- `admin_inbound`
- `admin_return`
- `admin_scrap`
- `admin_repair`
- `intangible_inbound`
- `intangible_scrap`

新增类型：

- `general_scrap`：通用资产报废
- `admin_checkout`：行政固定资产下发/领用
- `admin_consumable_apply`：行政耗材领用
- `admin_consumable_return`：行政耗材退回，如后续需要个人持有量闭环
- `admin_consumable_scrap`：行政耗材报废
- `intangible_assign`：无形资产授权/下发
- `intangible_return`：无形资产回收/解绑

说明：行政固定资产“回收”使用已有 `admin_return`。行政耗材是否做个人持有量，第一期按领用出库和报废管理；如果要支持退回个人持有耗材，则新增持有汇总逻辑。

## 页面设计

### 通用资产页面

保留 `general_assets.html`，调整按钮语义：

- 领用申请：发起 `general_apply`
- 管理员分配：发起 `general_assign`
- 退回申请：发起 `general_return`
- 报废：发起 `general_scrap`
- 调库存：保留管理员直接调整，但写库存流水

新增页面：

- `workflow_general_scrap.html`

修正页面路由：

- `general_apply` 跳 `workflow_general_apply.html`
- `general_assign` 跳 `workflow_general_assign.html`
- `general_return` 跳 `workflow_general_return.html`
- `general_scrap` 跳 `workflow_general_scrap.html`

### 行政资产页面

保留 `admin_assets.html` 的两个 tab，但动作改为流程化：

- 行政固定资产新增：发起 `admin_inbound`
- 行政固定资产领用：发起 `admin_checkout`
- 行政固定资产退回：发起 `admin_return`
- 行政固定资产报废：发起 `admin_scrap`
- 行政耗材新增/入库：发起 `admin_inbound`，用耗材专属表单
- 行政耗材领用：发起 `admin_consumable_apply`
- 行政耗材报废：发起 `admin_consumable_scrap`
- 行政耗材调库存：保留管理员直接调整，作为盘点/修正动作

新增行政固定资产流程页：

- `workflow_admin_inbound_apply.html`：采购或资产管理员发起，录入类别、名称、规格、采购价、位置等
- `workflow_admin_receive.html`：资产管理员接收，确认资产编号、位置、实物信息
- `workflow_admin_finance.html`：财务建卡，录入财务编号、原值、净值
- `workflow_admin_checkout.html`：下发确认，选择领用人、部门、位置
- `workflow_admin_return.html`：回收确认，确认归库位置和状态
- `workflow_admin_scrap.html`：报废确认，资产管理员和财务分别处理

新增行政耗材流程页：

- `workflow_admin_consumable_inbound.html`
- `workflow_admin_consumable_apply.html`
- `workflow_admin_consumable_scrap.html`

### 无形资产页面

保留 `intangible_assets.html` 作为台账列表和流程入口：

- 新增无形资产：发起 `intangible_inbound`
- 授权/下发：发起 `intangible_assign`
- 回收/解绑：发起 `intangible_return`
- 注销：发起 `intangible_scrap`
- 编辑：管理员修正台账字段，保留审计日志，不绕过生命周期状态

新增页面：

- `workflow_intangible_inbound_apply.html`：采购/申请人录入软件许可、账号、会员、域名等字段
- `workflow_intangible_register.html`：资产管理员登记密钥、账号、注册信息、授权数量、到期日
- `workflow_intangible_finance.html`：财务确认采购价、合同、财务编号
- `workflow_intangible_assign.html`：授权/下发，选择用户/部门、授权数量、使用范围、账号绑定信息
- `workflow_intangible_return.html`：回收/解绑，确认释放授权数量、解绑账号、清理责任人
- `workflow_intangible_scrap.html`：注销，资产管理员确认失效信息，财务确认后置为注销

## 数据落账

### 通用资产

采购入库完成：

- 匹配或创建 `general_items`
- 更新 `general_stocks.stock_quantity`
- 写 `general_stock_flows`，`flow_type=purchase_in`

领用/分配完成：

- 扣减库存
- 写 `general_stock_flows`，`flow_type=issue`
- 记录 `user_id`
- 更新 `general_orders.status=completed`

退回完成：

- 增加库存
- 写 `general_stock_flows`，`flow_type=return`
- 更新 `general_orders.status=completed`

报废完成：

- 扣减或清零库存，禁用物料视报废范围决定
- 写 `general_stock_flows`，`flow_type=scrap`
- 记录原因和流程 ID

### 行政固定资产

入库完成：

- 创建或确认 `admin_assets`
- 状态为 `idle`
- 写 `admin_inbound_orders` 和 `admin_inbound_order_items`
- 写 `admin_asset_flows`，`flow_type=inbound`

下发完成：

- `admin_assets.status=in_use`
- 写 `responsible_user_id/responsible_dept_id/location`
- 写 `admin_outbound_orders`
- 写 `admin_asset_flows`，`flow_type=checkout`

回收完成：

- `admin_assets.status=idle`
- 清空责任人，更新归库位置
- 写 `admin_asset_flows`，`flow_type=return`

报废完成：

- `admin_assets.status=scrapped`
- 写 `admin_scrap_orders`
- 写 `admin_asset_flows`，`flow_type=scrap`

### 行政耗材

入库完成：

- 创建或匹配 `admin_consumable_items`
- 更新 `admin_consumable_stocks`
- 写 `admin_consumable_flows`，`flow_type=inbound`

领用完成：

- 扣减 `admin_consumable_stocks`
- 写 `admin_consumable_flows`，`flow_type=checkout`
- 记录领用用户

报废完成：

- 扣减库存
- 写 `admin_consumable_flows`，`flow_type=scrap`

### 无形资产

入库完成：

- 创建 `intangible_assets`
- 写 `intangible_inbound_orders`
- 状态为 `idle`
- 对账号和会员类资产加密保存敏感字段

授权/下发完成：

- 增加 `assigned_quantity`
- 写 `target_user_id/target_department_id` 或责任字段
- 状态为 `in_use`
- 写 `intangible_outbound_orders`

回收/解绑完成：

- 减少 `assigned_quantity`
- 必要时清空责任人或绑定账号
- 授权数量归零时状态回到 `idle`

注销完成：

- 状态统一为 `disposed`
- 写 `intangible_scrap_orders`
- 保留历史账号、许可、注册信息，不物理删除

## Handler 设计

新增或扩展专属 handler：

- `general_asset_workflow.go`
- `admin_asset_workflow.go`
- `intangible_asset_workflow.go`

每个 handler 包含：

- 发起流程 API
- 步骤页面渲染
- 当前步骤表单验证
- 完成副作用函数

`workflow.go` 只保留通用处理：

- 权限判断
- 步骤推进
- 拒绝/撤回
- 通知
- 根据 business type 分派专属副作用函数

新增统一分派函数：

```go
func applyWorkflowSideEffects(c *gin.Context, workflow *model.WorkflowInstance, req HandleStepRequest, userID int64) (handled bool, err error)
```

它根据 `BusinessType` 和 `CurrentStep` 调用专属函数，避免 `HandleStep` 继续膨胀。

## 路由设计

页面路由：

- `/workflow/:id/general-scrap`
- `/workflow/:id/admin-inbound`
- `/workflow/:id/admin-receive`
- `/workflow/:id/admin-finance`
- `/workflow/:id/admin-checkout`
- `/workflow/:id/admin-return`
- `/workflow/:id/admin-scrap`
- `/workflow/:id/admin-consumable-inbound`
- `/workflow/:id/admin-consumable-apply`
- `/workflow/:id/admin-consumable-scrap`
- `/workflow/:id/intangible-inbound`
- `/workflow/:id/intangible-register`
- `/workflow/:id/intangible-finance`
- `/workflow/:id/intangible-assign`
- `/workflow/:id/intangible-return`
- `/workflow/:id/intangible-scrap`

发起 API：

- `POST /api/general-items/scrap-workflow`
- `POST /api/admin-assets/inbound-workflow`
- `POST /api/admin-assets/:id/checkout-workflow`
- `POST /api/admin-assets/:id/return-workflow`
- `POST /api/admin-assets/:id/scrap-workflow`
- `POST /api/admin-consumables/inbound-workflow`
- `POST /api/admin-consumables/apply-workflow`
- `POST /api/admin-consumables/scrap-workflow`
- `POST /api/intangible-assets/inbound-workflow`
- `POST /api/intangible-assets/:id/assign-workflow`
- `POST /api/intangible-assets/:id/return-workflow`
- `POST /api/intangible-assets/:id/scrap-workflow`

现有直接修改接口暂时保留，但页面不再调用下发生命周期状态的接口。

## 权限设计

沿用现有角色：

- `purchase`：采购入库发起或报销相关步骤
- `asset_admin`：资产接收、登记、回收、报废确认
- `it_engineer`：IT 设备和通用资产相关处理
- `finance`：财务建卡、原值、净值和注销确认
- `employee`：个人领用、退回、注销申请
- `admin`：兜底管理和异常处理

每个步骤优先读取 `WorkflowTemplate` 的角色配置。发起人可处理“采购报销/申请人确认”类步骤。

## 状态口径

统一状态含义：

- `idle`：可用/库存中/未分配
- `pending`：流程处理中，仅用于订单
- `in_use`：已下发/已授权/被占用
- `maintenance`：维修中
- `pending_return`：等待回收确认
- `scrapped`：实物资产报废
- `disposed`：无形资产注销
- `expired`：无形资产到期但未注销

无形资产页面和 handler 统一使用 `disposed` 表示注销，避免 `scrapped/disposed` 混用。

## 测试策略

优先添加 handler 层测试：

- 通用资产领用创建 `general_apply`，待办 URL 指向 `/general-apply`
- 通用资产报废流程完成后库存和流水正确
- 行政固定资产入库流程完成后创建台账和入库流水
- 行政固定资产下发流程完成后状态变为 `in_use`
- 行政固定资产回收流程完成后状态回到 `idle`
- 行政固定资产报废流程完成后状态变为 `scrapped`
- 行政耗材领用流程完成后库存扣减
- 无形资产入库流程完成后创建台账
- 无形资产授权流程完成后 `assigned_quantity` 增加
- 无形资产回收流程完成后授权数量减少
- 无形资产注销流程完成后状态变为 `disposed`

页面层验证：

- 路由渲染专属模板
- 表单提交 payload 字段匹配 handler
- 待办列表跳转到正确页面

最终运行：

- `go test ./...`
- 必要时针对页面运行浏览器 smoke 测试；如果环境没有 Chrome，记录跳过原因。

## 实施顺序

1. 修正通用资产业务类型错配，补 `general_scrap`。
2. 抽出 `HandleStep` 副作用分派函数，降低后续接入风险。
3. 接通行政固定资产入库、下发、回收、报废。
4. 接通行政耗材入库、领用、报废。
5. 接通无形资产入库、授权、回收、注销。
6. 更新新式页面按钮为发起流程，并保留管理员修正入口。
7. 补齐待办 URL、模板默认数据、测试和 smoke 验证。

## 风险与处理

- `workflow.go` 已经较大：新增逻辑必须通过分派函数和专属文件隔离。
- 历史台账已有直接创建数据：页面继续能展示历史数据，新流程只影响新操作。
- 行政耗材个人持有量目前不完整：第一期先实现出库和库存流水；如果需要个人退回，再补持有量汇总。
- 无形资产敏感信息需要继续加密和脱敏：新流程落账必须复用现有加密/脱敏逻辑。
- 工作区已有其他修改：实施时必须避免覆盖用户已有改动。
