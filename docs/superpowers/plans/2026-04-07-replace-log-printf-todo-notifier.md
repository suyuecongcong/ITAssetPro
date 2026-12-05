# Replace log.Printf with Structured Logger in todo_notifier.go Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace all log.Printf calls in ITAssetPro/internal/service/todo_notifier.go with structured logger.Error, logger.Info, logger.Warn, or logger.Debug calls following established patterns.

**Architecture:** Analyze each log.Printf call to determine the appropriate log level based on content (failed/error → Error, found/sent → Info, not found/warning → Warn, debug → Debug) and convert to structured key-value pairs while preserving all original variables.

**Tech Stack:** Go, Gin Gorm, structured logging with ITAssetPro/internal/pkg/logger

---

## File Structure

- **Primary File:** `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`
  - Contains ~72 log.Printf calls to be replaced
  - Need to add import "ITAssetPro/internal/pkg/logger" if not already present
  - Remove "log" import at the end if no longer used

- **Reference Files:** 
  - `D:\vs\ITAssetPro\ITAssetPro\internal\service\vector_sync.go` (for logger.Info pattern)
  - `D:\vs\ITAssetPro\ITAssetPro\internal\service\tool_runtime.go` (for log.Printf examples)

## Implementation Tasks

### Task 1: Add Required Import and Remove Old Import

**Files:**
- Modify: `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`

- [ ] **Step 1: Check logger import status**

Read lines 1-25 of todo_notifier.go to see current imports

- [ ] **Step 2: Add logger import**

If not already present, add:
```go
"ITAssetPro/internal/pkg/logger"
```

- [ ] **Step 3: Remove log import if no longer used**

If no log.Printf calls remain after replacement, remove `"log"` from imports

- [ ] **Step 4: Commit**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: add logger import to todo_notifier.go"
```

### Task 2: Replace Error/Failed log.Printf Calls (logger.Error)

**Files:**
- Modify: `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`

**Pattern to replace:**
```go
log.Printf("todo notifier: failed to xxx: %v", err)
→ logger.Error("todo notifier: failed to xxx", "error", err)
```

**Calls to replace:**
- Line 127: `log.Printf("todo notifier: failed to notify user %d about %d assets (batch): %v", userID, len(assetList), err)`
- Line 143: `log.Printf("todo notifier: transfer workflow %s not found: %v", workflowID, err)`
- Line 149: `log.Printf("todo notifier: load transfer completed settings failed: %v", err)`
- Line 212: `log.Printf("todo notifier: repair %d not found: %v", repairID, err)`
- Line 217: `log.Printf("todo notifier: asset %d not found for repair %d: %v", repair.AssetID, repairID, err)`
- Line 229: `log.Printf("todo notifier: load settings failed: %v", err)`
- Line 235: `log.Printf("todo notifier: load settings failed: %v", err)`
- Line 256: `log.Printf("todo notifier: repair workflow %s not found: %v", workflowID, err)`
- Line 311: `log.Printf("todo notifier: webhook repair/upgrade failed: %v", err)`
- Line 341: `log.Printf("todo notifier: wechat repair/upgrade failed: %v", err)`
- Line 377: `log.Printf("todo notifier: load inventory assignment settings failed: %v", err)`
- Line 460: `log.Printf("todo notifier: failed to load inventory assignees: %v", err)`
- Line 595: `log.Printf("todo notifier: failed to load workflow %s: %v", workflowID, err)`
- Line 603: `log.Printf("todo notifier: load settings failed: %v", err)`
- Line 672: `log.Printf("todo notifier: failed to get wechat client: %v", err)`
- Line 719: `log.Printf("todo notifier: overdue scan failed: %v", err)`
- Line 722: `log.Printf("todo notifier: inventory overdue scan failed: %v", err)`
- Line 725: `log.Printf("todo notifier: warranty expiring scan failed: %v", err)`
- Line 763: `log.Printf("todo notifier: failed to send overdue notification for setting %d: %v", setting.ID, err)`
- Line 828: `log.Printf("todo notifier: failed to send inventory overdue notification for setting %d: %v", setting.ID, err)`
- Line 844: `log.Printf("todo notifier: failed to send warranty expiring workflows: %v", err)`
- Line 857: `log.Printf("todo notifier: failed to send warranty expiring notification for setting %d: %v", setting.ID, err)`
- Line 967: `log.Printf("todo notifier: failed to generate workflow id for warranty asset %d: %v", item.Asset.ID, err)`
- Line 1011: `log.Printf("todo notifier: failed to create warranty workflow for asset %d: %v", item.Asset.ID, err)`
- Line 1109: `log.Printf("todo notifier: failed to load workflow %s: %v", workflowID, err)`
- Line 1138: `log.Printf("todo notifier: load settings failed: %v", err)`
- Line 1144: `log.Printf("todo notifier: load settings failed: %v", err)`
- Line 1172: `log.Printf("todo notifier: dispatch failed for workflow %s setting %d: %v", workflowID, clone.ID, err)`
- Line 1825: `log.Printf("todo notifier: getUsersByRole(%s) failed: %v", role, err)`
- Line 1877: `log.Printf("todo notifier: query users failed: %v", err)`
- Line 1904: `log.Printf("todo notifier: GetUsersByDepartmentRole(%s) error: %v", role, err)`
- Line 2108: `log.Printf("todo notifier: webhook overdue failed: %v", err)`
- Line 2146: `log.Printf("todo notifier: wechat overdue failed: %v", err)`
- Line 2169: `log.Printf("todo notifier: failed to save notification log: %v", err)`
- Line 2190: `log.Printf("todo notifier: failed to save notification log: %v", err)`
- Line 2202: `log.Printf("todo notifier: create receive event failed: %v", err)`
- Line 2334: `log.Printf("todo notifier: user %d not found: %v", userID, err)`
- Line 2436: `log.Printf("todo notifier: failed to notify user %d about %d assets: %v", userID, len(assetList), err)`

- [ ] **Step 1: Replace all error log.Printf calls**

Use multi-edit to replace all error calls with logger.Error:

```go
// Replace example:
// Before: log.Printf("todo notifier: failed to notify user %d about %d assets (batch): %v", userID, len(assetList), err)
// After:  logger.Error("todo notifier: failed to notify user (batch)", "user_id", userID, "asset_count", len(assetList), "error", err)
```

- [ ] **Step 2: Verify replacements**

Count remaining log.Printf calls to confirm error ones are replaced

- [ ] **Step 3: Commit**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: replace error log.Printf with logger.Error in todo_notifier.go"
```

### Task 3: Replace Info log.Printf Calls (logger.Info)

**Files:**
- Modify: `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`

**Pattern to replace:**
```go
log.Printf("todo notifier: notified user %d about %d assets", userID, len(assetList))
→ logger.Info("todo notifier: notified user", "user_id", userID, "asset_count", len(assetList))
```

**Calls to replace:**
- Line 130: `log.Printf("todo notifier: notified user %d about %d assets (batch)", userID, len(assetList))`
- Line 677: `log.Printf("todo notifier: wechat client initialized successfully")`
- Line 689: `log.Printf("todo notifier: initialized with baseURL=%s", defaultTodoNotifier.baseURL)`
- Line 1828: `log.Printf("todo notifier: found %d users with role %s", len(users), role)`
- Line 1897: `log.Printf("todo notifier: total %d wechat recipients resolved", len(wcIDs))`
- Line 1907: `log.Printf("todo notifier: GetUsersByDepartmentRole(%s) returned %d users", role, len(users))`
- Line 2439: `log.Printf("todo notifier: notified user %d about %d assets", userID, len(assetList))`

- [ ] **Step 1: Replace all info log.Printf calls**

Use multi-edit to replace all info calls with logger.Info:

```go
// Replace example:
// Before: log.Printf("todo notifier: notified user %d about %d assets", userID, len(assetList))
// After:  logger.Info("todo notifier: notified user", "user_id", userID, "asset_count", len(assetList))
```

- [ ] **Step 2: Verify replacements**

Count remaining log.Printf calls to confirm info ones are replaced

- [ ] **Step 3: Commit**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: replace info log.Printf with logger.Info in todo_notifier.go"
```

### Task 4: Replace Warning log.Printf Calls (logger.Warn)

**Files:**
- Modify: `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`

**Pattern to replace:**
```go
log.Printf("todo notifier: wechat client is nil, notifications will not be sent via wechat")
→ logger.Warn("todo notifier: wechat client is nil, notifications will not be sent")
```

**Calls to replace:**
- Line 675: `log.Printf("todo notifier: wechat client is nil, notifications will not be sent via wechat")`
- Line 1104: `log.Printf("todo notifier: notifier is nil, skipping notification for workflow %s", workflowID)`
- Line 1115: `log.Printf("todo notifier: skip workflow notification for asset_receive %s step 2 to avoid duplicate employee broadcast", workflowID)`
- Line 1120: `log.Printf("todo notifier: workflow %s has no pending roles", workflowID)`
- Line 1132: `log.Printf("todo notifier: workflow %s role %s has no department assignees, skip global fallback", workflowID, role)`
- Line 1150: `log.Printf("todo notifier: no notification settings found for trigger %s", triggerType)`
- Line 1202: `log.Printf("todo notifier: no recipients and no webhook for workflow %s role %s", instance.ID, logRole)`

- [ ] **Step 1: Replace all warning log.Printf calls**

Use multi-edit to replace all warning calls with logger.Warn:

```go
// Replace example:
// Before: log.Printf("todo notifier: workflow %s has no pending roles", workflowID)
// After:  logger.Warn("todo notifier: workflow has no pending roles", "workflow_id", workflowID)
```

- [ ] **Step 2: Verify replacements**

Count remaining log.Printf calls to confirm warning ones are replaced

- [ ] **Step 3: Commit**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: replace warning log.Printf with logger.Warn in todo_notifier.go"
```

### Task 5: Replace Debug log.Printf Calls (logger.Debug)

**Files:**
- Modify: `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`

**Pattern to replace:**
```go
log.Printf("todo notifier: sending webhook to %s", setting.WebhookURL)
→ logger.Debug("todo notifier: sending webhook", "webhook_url", setting.WebhookURL)
```

**Calls to replace:**
- Line 1209: `log.Printf("todo notifier: sending webhook to %s", setting.WebhookURL)`
- Line 1215: `log.Printf("todo notifier: webhook sent successfully")`
- Line 1220: `log.Printf("todo notifier: wechat client is nil, cannot send to %v", recipients.WeChatUserIDs)`
- Line 1240: `log.Printf("todo notifier: all wechat recipients already notified for workflow %s", instance.ID)`
- Line 1244: `log.Printf("todo notifier: sending wechat message to users: %s", toUser)`
- Line 1250: `log.Printf("todo notifier: wechat message sent successfully to %s", toUser)`
- Line 1170: `log.Printf("todo notifier: dispatching notification for workflow %s via setting %d (%s) to role %s", workflowID, clone.ID, clone.Name, role)`
- Line 1858: `log.Printf("todo notifier: found %d wechat bindings in wx_users table", len(boundUserIDs))`
- Line 1887: `log.Printf("todo notifier: using user %d's wx_userid/username/id: %s", u.ID, wxID)`
- Line 1123: `log.Printf("todo notifier: workflow %s step %d requires roles %s", workflowID, instance.CurrentStep, strings.Join(roles, ","))`
- Line 1179: `log.Printf("todo notifier: no notification sent for workflow %s roles %s", workflowID, strings.Join(roles, ","))`
- Line 1843: `log.Printf("todo notifier: resolving wechat IDs for %d users", len(ids))`
- Line 1848: `log.Printf("todo notifier: query wx_users failed: %v", err)`
- Line 1835: `log.Printf("todo notifier: no target users found for role %s", role)`
- Line 1156: `log.Printf("todo notifier: setting %d (%s) is disabled", setting.ID, setting.Name)`

- [ ] **Step 1: Replace all debug log.Printf calls**

Use multi-edit to replace all debug calls with logger.Debug:

```go
// Replace example:
// Before: log.Printf("todo notifier: sending webhook to %s", setting.WebhookURL)
// After:  logger.Debug("todo notifier: sending webhook", "webhook_url", setting.WebhookURL)
```

- [ ] **Step 2: Verify all replacements**

Ensure no log.Printf calls remain in the file

- [ ] **Step 3: Final commit**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: replace debug log.Printf with logger.Debug in todo_notifier.go"
```

### Task 6: Verify and Clean Up

**Files:**
- Test: `D:\vs\ITAssetPro\ITAssetPro\internal\service\todo_notifier.go`

- [ ] **Step 1: Run Go build**

```bash
go build -o /tmp/test-build ./internal/service/todo_notifier.go
```
Expected: Build should succeed without errors

- [ ] **Step 2: Run Go vet**

```bash
go vet ./internal/service/todo_notifier.go
```
Expected: No vet errors

- [ ] **Step 3: Remove empty log import if needed**

If no log.Printf calls remain, remove `"log"` from imports

- [ ] **Step 4: Final verification commit**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: clean up log import after replacing all log.Printf calls"
```

---

## Final Check

After completing all tasks:
1. All log.Printf calls should be replaced with appropriate logger methods
2. No syntax errors should remain
3. All original information should be preserved in structured logs
4. The file should build successfully
5. No "log" import should remain (if all log.Printf calls were replaced)

## Testing Recommendations

Since this is a refactoring task with no business logic changes:
- Build verification is sufficient
- No new tests needed for this change
- Ensure existing tests still pass