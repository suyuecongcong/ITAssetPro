# 统一逾期提醒实施计划（盘点纳入 overdue + 补责任人）

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让盘点逾期待办提醒把「盘点责任人本人」也纳入收件人，停用冗余的「盘点截止日单独提醒」调度，并改进通知配置两个输入框的说明防填反。

**Architecture:** 盘点逾期统一由现有 `overdue` 链路覆盖（已工作）。改动集中在三处：① `resolveWorkflowPendingUserIDs` 的盘点 asset_admin 分支补回 assignee 本人；② `runScheduler` 移除 `scanInventoryOverdue` 调用；③ 通知配置页两个输入框的帮助文案。不改判定时机、不合并输入框、不新增配置类型。

**Tech Stack:** Go（GORM + SQLite）、标准库 `testing`（SQLite 内存库）、HTML 模板。

---

## File Structure

- **Modify:** `internal/service/todo_notifier.go`
  - 改动 A：`resolveWorkflowPendingUserIDs` 盘点 asset_admin 分支（约 1576-1601 行）—— 补回 assignee 本人
  - 改动 B：`runScheduler`（约 737-759 行）—— 移除 `scanInventoryOverdue` 调用
- **Create:** `internal/service/todo_notifier_inventory_assignee_test.go` —— 改动 A 的单测
- **Modify:** `web/templates/admin/notifications.html`（约 151-160 行）—— 两框帮助文案

---

## Task 1: 盘点逾期收件人补「责任人」（TDD）

**Files:**
- Create: `internal/service/todo_notifier_inventory_assignee_test.go`
- Modify: `internal/service/todo_notifier.go`（`resolveWorkflowPendingUserIDs` 盘点 asset_admin 分支，约 1576-1601 行）

**背景：** 现状 `resolveWorkflowPendingUserIDs` 在 `BusinessTypeInventory + RoleAssetAdmin` 分支里，查出 `task.AssigneeID` 后只用它定位部门、解析该部门的 asset_admin 人员，**assignee 本人从未加入返回列表**。改动后：部门有 asset_admin 时返回「asset_admin 人员 + assignee」（去重）；部门无 asset_admin 时兜底返回 assignee 本人。

**注意（影响面）：** 该函数被 3 处调用（`todo_notifier.go:266` repair、`:1257` immediate、`:2242` overdue）。改后 immediate 提醒也会在盘点任务下发时通知 assignee —— 这是期望行为，无需额外处理。

- [ ] **Step 1：先写失败测试**

创建 `internal/service/todo_notifier_inventory_assignee_test.go`：

```go
package service

import (
	"testing"

	"ITAssetPro/internal/model"
)

// 盘点逾期待办：部门未配置资产管理员时，盘点责任人本人也应被解析为收件人。
// 验证 resolveWorkflowPendingUserIDs 在 inventory + asset_admin 分支兜底返回 assignee。
func TestResolveWorkflowPendingUserIDs_InventoryIncludesAssignee(t *testing.T) {
	previousDB := model.DB
	setupInventoryTaskServiceTestDB(t)
	t.Cleanup(func() { model.DB = previousDB })

	const assigneeID int64 = 101
	if err := model.DB.Create(&model.User{
		ID:       assigneeID,
		Username: "assignee",
		Status:   model.UserStatusActive,
	}).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := model.DB.Create(&model.InventoryTask{
		ID: 1, PlanID: 1, AssetID: 1, AssigneeID: assigneeID,
		AssetType: "it",
		Status:    model.InventoryTaskStatusPending,
	}).Error; err != nil {
		t.Fatalf("create inventory task: %v", err)
	}

	instance := &model.WorkflowInstance{
		ID:           "wf-inventory-1",
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   1,
		CurrentRole:  model.RoleAssetAdmin,
		Status:       model.WorkflowStatusPending,
	}
	// 该函数主要读取 instance 内存字段 + 按 BusinessID 查 task；
	// 若 resolveWorkflowITEngineerDepartmentID 内部需要 instance 落库，则取消下行注释。
	// model.DB.Create(instance)

	ids := resolveWorkflowPendingUserIDs(instance, model.RoleAssetAdmin)

	found := false
	for _, id := range ids {
		if id == assigneeID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected assignee id %d in resolved pending user ids, got %v", assigneeID, ids)
	}
}
```

> 常量核对：`model.UserStatusActive`、`model.WorkflowStatusPending`、`model.InventoryTaskStatusPending`、`model.BusinessTypeInventory`、`model.RoleAssetAdmin` 均已在现有代码中使用，直接引用即可。

- [ ] **Step 2：运行测试，确认它失败**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go test ./internal/service/ -run TestResolveWorkflowPendingUserIDs_InventoryIncludesAssignee -v`

Expected: **FAIL**，`expected assignee id 101 in resolved pending user ids, got []`（或 `got <nil>`）。因为现状 deptID=0 时直接 `return nil`，assignee 未入列。

> 若报错来自 `resolveWorkflowITEngineerDepartmentID`（instance 未落库导致），则把 Step 1 里注释掉的 `model.DB.Create(instance)` 打开，再跑。

- [ ] **Step 3：改 `resolveWorkflowPendingUserIDs` 盘点 asset_admin 分支**

在 `internal/service/todo_notifier.go` 找到 `if role == model.RoleAssetAdmin {` 内的 `if instance.BusinessType == model.BusinessTypeInventory {` 块（约 1576-1601 行）。

**改动前（原文）：**

```go
	if role == model.RoleAssetAdmin {
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			if taskID > 0 {
				var task model.InventoryTask
				_ = model.DB.Select("assignee_id").First(&task, taskID).Error
				deptID := resolveWorkflowITEngineerDepartmentID(instance)
				if deptID == 0 && task.AssigneeID > 0 {
					if assigneeDeptID, deptErr := model.GetUserDepartmentID(task.AssigneeID); deptErr == nil && assigneeDeptID > 0 {
						deptID = assigneeDeptID
					}
				}
				if deptID > 0 {
					if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil && len(ids) > 0 {
						return ids
					}
				}
			}
			return nil
		}
	}
```

**改动后：**

```go
	if role == model.RoleAssetAdmin {
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			var assigneeID int64
			if taskID > 0 {
				var task model.InventoryTask
				_ = model.DB.Select("assignee_id").First(&task, taskID).Error
				assigneeID = task.AssigneeID
				deptID := resolveWorkflowITEngineerDepartmentID(instance)
				if deptID == 0 && task.AssigneeID > 0 {
					if assigneeDeptID, deptErr := model.GetUserDepartmentID(task.AssigneeID); deptErr == nil && assigneeDeptID > 0 {
						deptID = assigneeDeptID
					}
				}
				if deptID > 0 {
					if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil && len(ids) > 0 {
						return uniquePositiveIDs(append(ids, assigneeID))
					}
				}
			}
			if assigneeID > 0 {
				return []int64{assigneeID}
			}
			return nil
		}
	}
```

**变化点（共 3 处）：**
1. 顶部新增 `var assigneeID int64`；
2. 部门命中 asset_admin 时：`return ids` → `return uniquePositiveIDs(append(ids, assigneeID))`（把责任人并入并去重；`assigneeID` 为 0 时会被 `uniquePositiveIDs` 过滤，安全）；
3. 原来的 `return nil` 前加 `if assigneeID > 0 { return []int64{assigneeID} }`（部门解析落空时，兜底只通知责任人）。

- [ ] **Step 4：运行测试，确认通过**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go test ./internal/service/ -run TestResolveWorkflowPendingUserIDs_InventoryIncludesAssignee -v`

Expected: **PASS**。

- [ ] **Step 5：跑整个 service 包测试，确认无回归**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go test ./internal/service/ -v`

Expected: 全部 PASS（新增 1 个，其余不回归）。

- [ ] **Step 6：提交（待主对话与用户确认提交时机）**

```bash
git add internal/service/todo_notifier_inventory_assignee_test.go internal/service/todo_notifier.go
git commit -m "feat(workflow): 盘点逾期待办提醒补发责任人"
```

---

## Task 2: 停用冗余的 `scanInventoryOverdue` 调度

**Files:**
- Modify: `internal/service/todo_notifier.go`（`runScheduler`，约 737-759 行）

**背景：** 盘点逾期已统一归 `overdue` 链路（Task 1 后覆盖 assignee + asset_admin）。独立的 `inventory_overdue`（盘点截止日单独提醒）链路用户不会配置、且其 `sendInventoryOverdueNotifications` 存在「先过期再查 pending」的致命 bug。停用其调度即可，函数定义保留（遵循「不删已有代码」）。

- [ ] **Step 1：从 `runScheduler` 移除 `scanInventoryOverdue` 调用**

在 `internal/service/todo_notifier.go` 的 `runScheduler`（约 737-759 行）。

**改动前（原文）：**

```go
func (n *TodoNotifier) runScheduler(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.stopChan:
			return
		case <-n.ticker.C:
			if err := n.scanOverdue(ctx); err != nil {
				logger.Error("todo notifier: overdue scan failed:", "error", err)

			}
			if err := n.scanInventoryOverdue(ctx); err != nil {
				logger.Error("todo notifier: inventory overdue scan failed:", "error", err)

			}
			if err := n.scanWarrantyExpiring(ctx); err != nil {
				logger.Error("todo notifier: warranty expiring scan failed:", "error", err)

			}
		}
	}
}
```

**改动后（删掉 `scanInventoryOverdue` 那一块）：**

```go
func (n *TodoNotifier) runScheduler(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.stopChan:
			return
		case <-n.ticker.C:
			if err := n.scanOverdue(ctx); err != nil {
				logger.Error("todo notifier: overdue scan failed:", "error", err)

			}
			if err := n.scanWarrantyExpiring(ctx); err != nil {
				logger.Error("todo notifier: warranty expiring scan failed:", "error", err)

			}
		}
	}
}
```

- [ ] **Step 2：编译确认**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`

Expected: 编译通过（`scanInventoryOverdue`、`sendInventoryOverdueNotifications` 成为未被调用的方法，Go 不报错；`ExpireOverdueInventoryTasks` 在 `inventory_task.go` 仍被其他地方使用）。

- [ ] **Step 3：提交（待主对话与用户确认提交时机）**

```bash
git add internal/service/todo_notifier.go
git commit -m "refactor(workflow): 停用冗余的盘点截止日单独提醒调度"
```

---

## Task 3: 通知配置两框加说明防填反

**Files:**
- Modify: `web/templates/admin/notifications.html`（约 151-160 行）

**背景：** 「检查间隔」「逾期阈值」两个输入框容易填反（用户曾把 1440 填进检查间隔，导致一天才查一次）。保留两个框，仅强化帮助文案与 placeholder。

- [ ] **Step 1：更新两个输入框的帮助文案与 placeholder**

在 `web/templates/admin/notifications.html` 找到「检查间隔」「逾期阈值」两个 `<div>`（约 151-160 行）。

**改动前（原文）：**

```html
                        <div>
                            <label class="form-label">检查间隔（分钟）</label>
                            <input id="notificationInterval" name="interval_minutes" type="number" min="0" class="form-input form-input-sm" placeholder="逾期提醒时使用，0表示不限制">
                            <p class="mt-1 text-xs text-gray-400">逾期提醒的检查周期。</p>
                        </div>
                        <div>
                            <label class="form-label">逾期阈值（分钟）</label>
                            <input id="notificationOverdue" name="overdue_minutes" type="number" min="1" class="form-input form-input-sm" placeholder="如：60 表示超1小时判定逾期">
                            <p class="mt-1 text-xs text-gray-400">仅逾期提醒需要填写，其他类型会忽略该数值。</p>
                        </div>
```

**改动后：**

```html
                        <div>
                            <label class="form-label">检查间隔（分钟）</label>
                            <input id="notificationInterval" name="interval_minutes" type="number" min="0" class="form-input form-input-sm" placeholder="如 30~60；0 表示不限制">
                            <p class="mt-1 text-xs text-gray-400">系统每隔多久扫描一次逾期。建议 30–60 分钟；填太大（如 1440）会变成一天才查一次。仅逾期提醒使用。</p>
                        </div>
                        <div>
                            <label class="form-label">逾期阈值（分钟）</label>
                            <input id="notificationOverdue" name="overdue_minutes" type="number" min="1" class="form-input form-input-sm" placeholder="如 60 表示超 1 小时判定逾期">
                            <p class="mt-1 text-xs text-gray-400">待办超过多少分钟没人处理就算逾期。仅逾期提醒需要填写，其他类型会忽略。</p>
                        </div>
```

- [ ] **Step 2：人工验证**

启动应用，打开 `/admin/notifications`，新建/编辑一条逾期提醒，确认：
- 「检查间隔」下方显示新说明（含「填太大（如 1440）会变成一天才查一次」）；
- 「逾期阈值」下方显示新说明；
- 两个 placeholder 已更新。

- [ ] **Step 3：提交（待主对话与用户确认提交时机）**

```bash
git add web/templates/admin/notifications.html
git commit -m "docs(ui): 通知配置检查间隔/逾期阈值加说明防填反"
```

---

## 整体验证（Task 1-3 完成后）

1. `go build ./...` 通过；
2. `go test ./internal/service/ -v` 全绿；
3. 运行应用，留一条盘点 pending 待办超过「逾期阈值」 → 确认 `notification_logs` 里该盘点对应的 overdue 记录，`recipient_user_id` 同时包含 **asset_admin 与 assignee**（可用 `SELECT DISTINCT recipient_user_id FROM notification_logs WHERE trigger_type='overdue' ORDER BY id DESC LIMIT 20;` 核对）；
4. 确认调度器日志不再出现 `inventory overdue scan` 相关行；
5. 普通逾期提醒行为不变（回归）。

## 非目标（明确不做）

- 不新增 `inventory_overdue` 配置类型；
- 不改判定为截止日（维持超时判定）；
- 不合并两个输入框；
- 不动普通逾期提醒主逻辑；
- 不删除 `scanInventoryOverdue` / `sendInventoryOverdueNotifications` 函数定义。
