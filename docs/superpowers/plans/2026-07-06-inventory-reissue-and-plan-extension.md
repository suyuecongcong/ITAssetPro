# Inventory Reissue And Plan Extension Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add batch plan extension and single-task inventory reissue so admins can resume overdue inventory work without recreating plans.

**Architecture:** Extend the existing admin inventory handler and page instead of introducing a new subsystem. Reuse current task/workflow records, add one plan update endpoint, and broaden the existing task rollback endpoint into a generic reissue flow backed by focused regression tests.

**Tech Stack:** Go, Gin, GORM, vanilla JavaScript, HTML templates

---

### Task 1: Add failing tests for plan extension behavior

**Files:**
- Modify: `internal/handler/admin_inventory_test.go`
- Modify: `internal/handler/admin_inventory.go`
- Test: `internal/handler/admin_inventory_test.go`

- [ ] **Step 1: Write the failing test**

```go
func TestUpdateInventoryPlanReopensExpiredTasks(t *testing.T) {
	// Arrange: running plan with pending, expired, completed tasks
	// Act: PUT /admin/api/inventory/plans/:id with a later due_date
	// Assert:
	// - plan due_date updated
	// - pending/expired task due_date updated
	// - expired becomes pending
	// - completed unchanged
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/handler -run TestUpdateInventoryPlanReopensExpiredTasks -v`
Expected: FAIL because the update route/handler behavior does not exist yet.

- [ ] **Step 3: Write minimal implementation**

```go
type UpdateInventoryPlanRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	DueDate     string `json:"due_date" binding:"required"`
}

func (h *AdminHandler) UpdateInventoryPlan(c *gin.Context) {
	// load running plan
	// update plan fields
	// bulk update pending + expired tasks
	// reopen expired tasks
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/handler -run TestUpdateInventoryPlanReopensExpiredTasks -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/handler/admin_inventory.go internal/handler/admin_inventory_test.go internal/router/routes.go
git commit -m "feat: support inventory plan extension"
```

### Task 2: Add failing tests for single-task reissue behavior

**Files:**
- Modify: `internal/handler/admin_inventory_test.go`
- Modify: `internal/handler/admin_inventory.go`
- Test: `internal/handler/admin_inventory_test.go`

- [ ] **Step 1: Write the failing tests**

```go
func TestReissueExpiredInventoryTask(t *testing.T) {
	// Arrange: expired task in running plan
	// Act: POST /admin/api/inventory/tasks/:id/rollback
	// Assert: task becomes pending and due_date matches plan
}

func TestReissueCompletedInventoryTaskDeletesLatestRecordOnly(t *testing.T) {
	// Arrange: completed task with multiple records and completed workflow
	// Act: POST /admin/api/inventory/tasks/:id/rollback
	// Assert: task becomes pending, latest record removed, workflow reopened
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/handler -run 'TestReissue(Expired|Completed)InventoryTask' -v`
Expected: FAIL because expired tasks are rejected and completed-task behavior is incomplete.

- [ ] **Step 3: Write minimal implementation**

```go
switch task.Status {
case model.InventoryTaskStatusExpired:
	// reopen task and workflow, sync due_date from plan
case model.InventoryTaskStatusCompleted:
	// reopen task, sync due_date, delete latest record only, reopen workflow
default:
	return business error
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/handler -run 'TestReissue(Expired|Completed)InventoryTask' -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/handler/admin_inventory.go internal/handler/admin_inventory_test.go
git commit -m "feat: support inventory task reissue"
```

### Task 3: Add route wiring and notify regression coverage

**Files:**
- Modify: `internal/router/routes.go`
- Modify: `internal/handler/admin_inventory.go`
- Modify: `internal/service/todo_notifier_inventory_assignee_test.go`
- Test: `internal/service/todo_notifier_inventory_assignee_test.go`

- [ ] **Step 1: Write the failing test**

```go
func TestInventoryTaskReissueNotificationUsesAssignee(t *testing.T) {
	// Arrange: reopened task with asset and assignee
	// Act: trigger reissue notification path
	// Assert: notifier receives the assignee-facing inventory assignment payload
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/service -run TestInventoryTaskReissueNotificationUsesAssignee -v`
Expected: FAIL because the new reissue notification path is not covered or not wired.

- [ ] **Step 3: Write minimal implementation**

```go
func enqueueInventoryAssignmentNotifications(tasks []model.InventoryTask) {
	// preload asset if needed
	// notifier.NotifyInventoryTasksAssigned(...)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/service -run TestInventoryTaskReissueNotificationUsesAssignee -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/router/routes.go internal/handler/admin_inventory.go internal/service/todo_notifier_inventory_assignee_test.go
git commit -m "test: cover inventory reissue notifications"
```

### Task 4: Add failing front-end behavior tests by inspection target and implement UI changes

**Files:**
- Modify: `web/static/js/app-admin.js`
- Modify: `web/templates/admin/inventory.html`
- Test: manual browser verification on `/admin/inventory`

- [ ] **Step 1: Define the failing behavior checklist**

```text
1. Edit button opens modal with current plan values
2. Edit mode submits PUT /admin/api/inventory/plans/:id
3. Type/category controls are disabled in edit mode
4. Expired tasks show "重新下发"
5. Completed tasks show "重新下发"
```

- [ ] **Step 2: Run manual check to verify it fails**

Run: open `/admin/inventory`
Expected: no edit submit flow exists, and expired rows do not show the reissue button.

- [ ] **Step 3: Write minimal implementation**

```js
state.editingPlanId = null;

function openEditPlanModal(plan) {
  state.editingPlanId = plan.id;
  // fill form
  // disable immutable controls
}

async function submitPlanForm() {
  const method = state.editingPlanId ? "PUT" : "POST";
  const url = state.editingPlanId
    ? `/admin/api/inventory/plans/${state.editingPlanId}`
    : "/admin/api/inventory/plans";
}
```

- [ ] **Step 4: Run manual check to verify it passes**

Run: open `/admin/inventory`
Expected: edit flow works and task rows show the correct reissue action.

- [ ] **Step 5: Commit**

```bash
git add web/static/js/app-admin.js web/templates/admin/inventory.html
git commit -m "feat: add inventory plan edit and reissue actions"
```

### Task 5: Run focused verification and full targeted regression

**Files:**
- Modify: none
- Test: `internal/handler/admin_inventory_test.go`
- Test: `internal/service/todo_notifier_inventory_assignee_test.go`

- [ ] **Step 1: Run focused handler tests**

Run: `go test ./internal/handler -run 'Test(UpdateInventoryPlanReopensExpiredTasks|Reissue(Expired|Completed)InventoryTask)' -v`
Expected: PASS

- [ ] **Step 2: Run focused service tests**

Run: `go test ./internal/service -run TestInventoryTaskReissueNotificationUsesAssignee -v`
Expected: PASS

- [ ] **Step 3: Run broader inventory regression**

Run: `go test ./internal/handler ./internal/service -run 'Inventory|TodoNotifier' -v`
Expected: PASS with no new inventory-related failures

- [ ] **Step 4: Manual verification**

Run:
```bash
go test ./internal/handler ./internal/service
```

Expected: targeted packages pass; if unrelated legacy failures exist, capture them explicitly before claiming completion.

- [ ] **Step 5: Commit**

```bash
git status --short
```

Expected: no unexpected unstaged edits beyond the intended feature files.
