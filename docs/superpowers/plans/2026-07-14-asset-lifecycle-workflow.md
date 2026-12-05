# Asset Lifecycle Workflow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make general, administrative, and intangible asset lifecycle actions run through workflow instances with asset-type-specific pages and ledger side effects.

**Architecture:** Keep the existing IT workflow unchanged. Add missing business types, template defaults, workflow URL routing, and focused handler files for general/admin/intangible workflow creation and completion side effects. Existing new-style asset pages become workflow launchers, while ledger tables remain the source of truth after workflows complete.

**Tech Stack:** Go 1.23, Gin, GORM, SQLite/PostgreSQL, html/template, Tailwind CSS, vanilla JavaScript.

## Global Constraints

- Do not use subagents.
- Work directly on the current main branch.
- Preserve existing dirty worktree changes unless they are required by this implementation.
- Keep IT device lifecycle behavior unchanged except shared workflow routing helpers.
- Use asset-type-specific pages; do not create one universal lifecycle form.
- Use TDD: write failing tests before production behavior changes.

---

## File Structure

| File | Action | Responsibility |
| --- | --- | --- |
| `internal/model/workflow.go` | Modify | Add lifecycle business type constants and display names. |
| `internal/model/workflow_template.go` | Modify | Seed default templates for general scrap, admin checkout/consumable, and intangible assign/return. |
| `internal/service/todo_notifier.go` | Modify | Map new workflow types to their asset-specific pages. |
| `internal/handler/general_asset.go` | Modify | Fix general apply workflow type and add general scrap workflow launch endpoint. |
| `internal/handler/admin_asset.go` | Modify | Change page-launched lifecycle actions to workflow launch endpoints. |
| `internal/handler/intangible_asset.go` | Modify | Add workflow launch endpoints for inbound, assign, return, and scrap. |
| `internal/handler/asset_lifecycle_workflow.go` | Create | Shared lifecycle helpers and workflow completion side effects. |
| `internal/handler/workflow.go` | Modify | Dispatch new workflow side effects and page URLs. |
| `internal/router/routes.go` | Modify | Register launch APIs and asset-specific workflow pages. |
| `web/templates/workflow/*.html` | Create | Separate processing pages for general scrap, admin, admin consumable, and intangible workflows. |
| `web/static/js/app-admin-assets.js` | Modify | Launch workflows instead of direct status-changing API calls. |
| `web/static/js/app-intangible-assets.js` | Modify | Launch workflows for lifecycle actions. |
| `internal/handler/workflow_test.go` | Modify | Add red/green handler coverage for business types, URL routing, and ledger side effects. |

## Task 1: Workflow Type and URL Foundation

**Files:**
- Modify: `internal/model/workflow.go`
- Modify: `internal/model/workflow_template.go`
- Modify: `internal/service/todo_notifier.go`
- Modify: `internal/handler/workflow.go`
- Test: `internal/handler/workflow_test.go`

**Interfaces:**
- Produces business type constants: `BusinessTypeGeneralScrap`, `BusinessTypeAdminCheckout`, `BusinessTypeAdminConsumableApply`, `BusinessTypeAdminConsumableScrap`, `BusinessTypeIntangibleAssign`, `BusinessTypeIntangibleReturn`.
- Produces URL mapping via `workflowHandleURL`.

- [ ] **Step 1: Write failing tests**
  Add tests proving each new business type has a display name, default template, and handle URL.

- [ ] **Step 2: Run tests to verify failure**
  Run: `go test ./internal/handler -run 'TestAssetLifecycleWorkflowTypeFoundation' -count=1`
  Expected: FAIL because constants/templates/routes are missing.

- [ ] **Step 3: Implement constants, templates, and URL mapping**
  Add model constants, default templates, `workflowHandleURL` cases, and todo notifier URL cases.

- [ ] **Step 4: Run tests to verify pass**
  Run: `go test ./internal/handler -run 'TestAssetLifecycleWorkflowTypeFoundation' -count=1`
  Expected: PASS.

## Task 2: General Asset Workflow Corrections

**Files:**
- Modify: `internal/handler/general_asset.go`
- Modify: `internal/handler/asset_lifecycle_workflow.go`
- Modify: `internal/router/routes.go`
- Create: `web/templates/workflow/workflow_general_scrap.html`
- Test: `internal/handler/workflow_test.go`

**Interfaces:**
- Consumes: `BusinessTypeGeneralApply`, `BusinessTypeGeneralScrap`.
- Produces: `CreateGeneralScrapWorkflow`, `completeGeneralScrapWorkflow`.

- [ ] **Step 1: Write failing tests**
  Add tests proving `CreateApplyOrder` creates `general_apply`, and approving `general_scrap` deducts/disables stock and writes `general_stock_flows`.

- [ ] **Step 2: Run tests to verify failure**
  Run: `go test ./internal/handler -run 'TestGeneralAssetApplyUsesApplyWorkflow|TestGeneralAssetScrapWorkflowCompletesLedger' -count=1`
  Expected: FAIL.

- [ ] **Step 3: Implement general asset fixes**
  Change apply order template/business type to `general_apply`; add scrap workflow launch and completion logic.

- [ ] **Step 4: Run tests to verify pass**
  Run: `go test ./internal/handler -run 'TestGeneralAssetApplyUsesApplyWorkflow|TestGeneralAssetScrapWorkflowCompletesLedger' -count=1`
  Expected: PASS.

## Task 3: Administrative Asset Workflows

**Files:**
- Modify: `internal/handler/admin_asset.go`
- Modify: `internal/handler/asset_lifecycle_workflow.go`
- Modify: `internal/router/routes.go`
- Create: admin workflow templates under `web/templates/workflow/`
- Modify: `web/static/js/app-admin-assets.js`
- Test: `internal/handler/workflow_test.go`

**Interfaces:**
- Consumes: `BusinessTypeAdminInbound`, `BusinessTypeAdminCheckout`, `BusinessTypeAdminReturn`, `BusinessTypeAdminScrap`, `BusinessTypeAdminConsumableApply`, `BusinessTypeAdminConsumableScrap`.
- Produces launch endpoints and completion side effects for fixed admin assets and consumables.

- [ ] **Step 1: Write failing tests**
  Add tests for admin fixed inbound, checkout, return, scrap, consumable apply, and consumable scrap completion side effects.

- [ ] **Step 2: Run tests to verify failure**
  Run: `go test ./internal/handler -run 'TestAdminAsset.*Workflow' -count=1`
  Expected: FAIL.

- [ ] **Step 3: Implement admin workflow creation and completion**
  Add launch endpoints, route registration, status transitions, order rows, and flow rows.

- [ ] **Step 4: Update admin page actions**
  Change lifecycle buttons to call workflow launch endpoints and redirect to pending/workflow pages.

- [ ] **Step 5: Run tests to verify pass**
  Run: `go test ./internal/handler -run 'TestAdminAsset.*Workflow' -count=1`
  Expected: PASS.

## Task 4: Intangible Asset Workflows

**Files:**
- Modify: `internal/handler/intangible_asset.go`
- Modify: `internal/handler/asset_lifecycle_workflow.go`
- Modify: `internal/router/routes.go`
- Create: intangible workflow templates under `web/templates/workflow/`
- Modify: `web/static/js/app-intangible-assets.js`
- Test: `internal/handler/workflow_test.go`

**Interfaces:**
- Consumes: `BusinessTypeIntangibleInbound`, `BusinessTypeIntangibleAssign`, `BusinessTypeIntangibleReturn`, `BusinessTypeIntangibleScrap`.
- Produces launch endpoints and completion side effects for intangible ledger rows.

- [ ] **Step 1: Write failing tests**
  Add tests for intangible inbound, assign, return, and scrap completion side effects.

- [ ] **Step 2: Run tests to verify failure**
  Run: `go test ./internal/handler -run 'TestIntangibleAsset.*Workflow' -count=1`
  Expected: FAIL.

- [ ] **Step 3: Implement intangible workflow creation and completion**
  Add launch endpoints, route registration, status transitions, order rows, and flow rows.

- [ ] **Step 4: Update intangible page actions**
  Add lifecycle action buttons and launch workflow APIs.

- [ ] **Step 5: Run tests to verify pass**
  Run: `go test ./internal/handler -run 'TestIntangibleAsset.*Workflow' -count=1`
  Expected: PASS.

## Task 5: Full Verification

**Files:**
- All changed files.

- [ ] **Step 1: Run focused handler tests**
  Run: `go test ./internal/handler -count=1`
  Expected: PASS.

- [ ] **Step 2: Run full test suite**
  Run: `go test ./...`
  Expected: PASS.

- [ ] **Step 3: Build application**
  Run: `go build ./...`
  Expected: PASS.

- [ ] **Step 4: Inspect git diff**
  Run: `git status --short && git diff --stat`
  Expected: Only intended lifecycle workflow files plus pre-existing user modifications.
