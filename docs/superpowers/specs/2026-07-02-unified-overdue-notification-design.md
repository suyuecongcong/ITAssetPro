# 统一逾期提醒设计：盘点纳入 overdue + 补责任人

- 日期：2026-07-02
- 作者：Claude（与用户协作）
- 状态：已批准，待出实施计划

## 1. 背景

用户报告两个现象：

1. `/workflow/pending` 有大量逾期待办，在 `/admin/notifications` 配了「逾期待办提醒」，但「好像没提醒」。
2. 「盘点逾期」也没提醒。

## 2. 根因（已用运行时数据核实）

### 问题一：普通逾期待办——其实在工作，不是代码 bug

- 调度器正常（`main.go:147` 启动，每分钟扫，`last_run_at` 是最近时间）。
- `overdue` 配置 enabled，1432 条 pending 里 1431 条满足阈值。
- 历史成功发送 2528 条；最近部分批次失败是企业微信 `60020`（出口 IP 不在可信名单），属运维配置，非代码问题。用户确认「其他逾期待办都能正常提醒」，通道可用。

### 问题二：盘点逾期——三类缺陷

- 盘点流程待办（`workflow_instances` 中 `business_type=inventory`，约 1400 条）其实**已被 `overdue` 链路覆盖**：用 `updated_at` 判超时，发给配置角色（7 个资产管理员），占全部逾期提醒约 10%。这部分在工作。
- 存在一条独立的 `inventory_overdue` 链路（按 `inventory_tasks.due_date` 截止日提醒）：
  - 前端创建通知的下拉只有「即时/逾期」，**没有 `inventory_overdue` 选项** → 用户无法配置。
  - `todo_notification_settings` 表里**无 `inventory_overdue` 记录** → 调度器空跑。
  - 即便补配置也发不出：`sendInventoryOverdueNotifications` 先 `ExpireOverdueInventoryTasks` 把逾期 pending 改成 expired，紧接着用 `status='pending'` 查询，必然为空（`todo_notifier.go:807-818`）。
- 当前盘点计划截止日是未来（2026-07-05），尚无 `due_date < now` 的 pending 任务。

## 3. 用户决策（brainstorming 澄清结果）

- 判定时机：**维持现状**（盘点流程待办超时即提醒），不改为截止日判定。
- 收件人：配置角色（资产管理员等） **+ 每条盘点待办的责任人（`inventory_task.assignee`）**。
- 配置框：**不合并**，保留「检查间隔」「逾期阈值」两个，加更清楚说明防填反。
- 连带：既然判定走 overdue、不要单独配，停用冗余的 `inventory_overdue` 链路，盘点逾期统一归 overdue。

## 4. 设计

### 改动 A · 盘点逾期收件人补「责任人」（核心，后端）

- 位置：`internal/service/todo_notifier.go` 收件人解析（`resolveWorkflowPendingUserIDs` / `sendOverdueNotifications`）。
- 做法：当 `workflow_instance.business_type = inventory` 时，通过 `workflow_id` 关联查出对应 `inventory_task.assignee`，把责任人 user_id **并入**收件人列表，与配置角色合并去重。
- 取舍：集中在收件人解析处补（符合现有架构、一处生效），而非在发送处零散补发。
- 效果：盘点逾期时，资产管理员 + 具体干活的责任人都收到。

### 改动 B · 停用冗余 `inventory_overdue` 链路（后端）

- 位置：`runScheduler` 中移除 `scanInventoryOverdue` 的调用。
- 做法：不再调度盘点截止日单独扫描；函数定义保留（遵循「不删已有代码」）。「先过期再查 pending」bug 随之停用，无需单独修。
- 取舍：移除调度调用（干净、避免每分钟空跑 + 未来困惑），优于保留。

### 改动 C · 配置两框加说明（前端）

- 位置：`web/templates/admin/notifications.html`。
- 「检查间隔」加帮助文字：*「系统每隔多久扫描一次逾期。建议 30–60 分钟；填太大（如 1440）会变成一天才查一次」*。
- 「逾期阈值」加帮助文字：*「待办超过多少分钟没人处理，就算逾期」*。

## 5. 明确不改的（非目标）

- 不新增 `inventory_overdue` 配置类型。
- 不改判定为截止日（维持超时判定）。
- 不合并两个配置框。
- 不动普通逾期提醒逻辑。

## 6. 数据流

调度器(每分钟) → `scanOverdue` → 查 `workflow_instances` status=pending 且超时 → 解析收件人（配置角色；盘点额外加 assignee）→ 企业微信发送 → 写 `notification_logs`。

## 7. 验证

1. 留一条盘点 pending 待办超过阈值 → 确认 **assignee + asset_admin 都收到**。
2. 确认 `scanInventoryOverdue` 不再被调用（日志无 `inventory_overdue` 扫描痕迹）。
3. 普通逾期提醒照常（回归，不回归即失败）。

## 8. 涉及文件

- `internal/service/todo_notifier.go`（改动 A、B）
- `web/templates/admin/notifications.html`（改动 C）
