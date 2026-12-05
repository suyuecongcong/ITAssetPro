# ITAssetPro 全系统混合验收实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 建立可重复的临时 SQLite + API + Playwright UI 全流程验收，修复发现的真实缺陷，并以全量回归和远程推送作为交付证据。

**Architecture:** `qa/` 保存测试专用配置、fixture、服务启动脚本、路由矩阵和浏览器测试。Go 集成测试复用 Gin router 与 GORM，断言响应和数据库状态；Playwright 通过独立测试服务执行真实登录、页面交互和流程审批。所有测试数据带 `qa_` 前缀，外部 WeCom/AI/设备服务默认关闭或使用 stub。

**Tech Stack:** Go 1.23, Gin, GORM, SQLite, Node.js, Playwright Test, Bash, YAML/JSON reports.

## Global Constraints

- 测试数据库必须是临时 SQLite 文件，不得使用 `./data/itassetpro.db`。
- 测试服务必须关闭企业微信、向量同步和真实外部 API，除非某个测试明确使用本地 stub。
- 每个失败先补可重复的回归测试，再修改生产代码。
- UI 测试必须记录 console error、失败请求、截图和 trace；禁止用固定 sleep 代替可观察等待。
- 子代理写入范围必须互不重叠；所有代理使用 `gpt-5.6-luna` 和低推理档，跨域整合由主代理完成。
- 最终退出必须有新鲜的 `go test ./...`、`npm run build`、Playwright 全量结果和成功的远程推送。

---

### Task 1: 建立测试服务、fixture 和覆盖矩阵

**Files:**
- Create: `qa/README.md`
- Create: `qa/matrix.yaml`
- Create: `qa/config.test.yaml`
- Create: `qa/scripts/run-server.sh`
- Create: `qa/scripts/seed-db.sh`
- Create: `qa/cmd/seed/main.go`
- Create: `qa/ui/package.json`
- Create: `qa/ui/playwright.config.mjs`
- Create: `qa/ui/support/auth.mjs`

**Interfaces:**
- `run-server.sh` consumes `QA_DB`, `QA_PORT`, `QA_UPLOAD_DIR`; produces a running HTTP server and writes `QA_SERVER_LOG`.
- `seed-db.sh` consumes `QA_DB` and `QA_CONFIG`; produces six role accounts with passwords documented only in `qa/README.md`.
- `qa/matrix.yaml` records `id`, `route`, `role`, `setup`, `action`, `expect`, `db_assertions` for every discovered route group.
- `auth.mjs` exports `login(page, role)` and `assertNoBrowserErrors(page)`.

- [ ] **Step 1: Inventory route and template groups**

Run `rg -n '^[[:space:]]*(public|auth|admin)\.(GET|POST|PUT|PATCH|DELETE)' internal/router/routes.go` and map each route group to the matrix. Record route-level roles from middleware wrappers and page templates from `web/templates`.

- [ ] **Step 2: Add a test-only configuration**

Create `qa/config.test.yaml` with `server.port: 18888`, `database.type: sqlite`, `database.auto_migrate: true`, `jwt.secret: qa-only-secret`, `wechat` credentials empty, `ai.enable_vector: false`, `external_apis.enabled: false`, and an upload path under the temporary QA directory.

- [ ] **Step 3: Add deterministic test database seeding**

Implement `qa/cmd/seed/main.go` to load `qa/config.test.yaml`, override the SQLite path from `QA_DB`, call `model.InitDB`, then upsert users for `admin`, `purchase`, `asset_admin`, `it_engineer`, `finance`, and `employee` using bcrypt-hashed password `QaPass123!`; create one department, supplier, IT asset, general item, intangible asset, and workflow fixture with names prefixed `qa_`.

- [ ] **Step 4: Add service lifecycle scripts**

`run-server.sh` must create its parent directories, start `go run . -config qa/config.test.yaml -sqlite "$QA_DB"`, poll `GET /login` until HTTP 200, and trap termination. `seed-db.sh` must call `go run ./qa/cmd/seed -db "$QA_DB"` and fail on any non-zero exit.

- [ ] **Step 5: Add Playwright project scaffolding**

Create `qa/ui/package.json` with `@playwright/test`, scripts `test`, `test:ui`, and `test:report`; configure `baseURL` from `QA_BASE_URL`, a single worker, retries 0 locally, trace on first retry, screenshot on failure, and a 60-second action timeout.

- [ ] **Step 6: Verify harness failure modes**

Run `QA_DB=$(mktemp -u /tmp/itassetpro-qa.XXXXXX.db) QA_PORT=18888 qa/scripts/seed-db.sh` and then `QA_DB=... QA_PORT=18888 qa/scripts/run-server.sh`; verify `/login` is 200, seeded login works, and the process is stopped by the trap.

- [ ] **Step 7: Commit the harness**

```bash
git add qa docs/superpowers/plans/2026-07-19-full-system-qa.md
git commit -m "test: add isolated full-system QA harness"
```

### Task 2: Cover authentication, authorization, assets and lifecycle workflows

**Files:**
- Create: `internal/handler/full_system_asset_workflow_test.go`
- Modify: only production files that a failing test proves are defective
- Test: `internal/handler/full_system_asset_workflow_test.go`
- Modify: `qa/matrix.yaml`

**Interfaces:**
- Tests use the existing handler test setup and must assert status code, response body, and relevant model rows.
- The tested lifecycle is purchase entry → asset receive → IT assign → employee receive → return request → return confirmation → repair/complete → scrap/transfer where the fixture and role allow it.

- [ ] **Step 1: Write failing authorization tests**

For each protected asset endpoint, issue the request with no cookie, employee cookie, and authorized-role cookie. Assert unauthenticated `401/302` behavior, unauthorized `403`, and authorized success. Run `go test ./internal/handler -run 'FullSystemAsset' -count=1` and confirm new tests fail only where behavior is missing.

- [ ] **Step 2: Write lifecycle state and audit assertions**

Create one test per state transition. After each handler call, reload the asset/workflow/flow/log rows and assert status, assignee, owner, flow type, operation log, and pending todo count. Assert duplicate handling and invalid transitions return a client error without mutating rows.

- [ ] **Step 3: Run red tests and trace the first root cause**

Read the complete error and database diff, compare the failing handler with a working transition, and state one hypothesis before editing production code.

- [ ] **Step 4: Implement the smallest fix and rerun focused tests**

Only modify the source that owns the incorrect state transition or permission decision. Run the focused test, then `go test ./internal/handler ./internal/model`.

- [ ] **Step 5: Add UI matrix entries**

Record browser scenarios for login, dashboard, asset list/detail, purchase entry, each approval step, employee receive/return, repair, scrap, transfer and print/export.

### Task 3: Cover general assets, intangible assets, admin assets and inventory

**Files:**
- Create: `internal/handler/full_system_general_intangible_admin_test.go`
- Modify: only production files proven defective by a failing test
- Test: `internal/handler/full_system_general_intangible_admin_test.go`
- Modify: `qa/matrix.yaml`

**Interfaces:**
- General asset tests cover item CRUD, stock adjustment, apply/assign/return/scrap, holdings and repair.
- Intangible/admin asset tests cover inbound, registration/finance, checkout/return/scrap and flow listing.
- Inventory tests cover task list/detail, QR endpoint, complete/confirm, asset check and photo retrieval.

- [ ] **Step 1: Write stock and ownership invariants first**

Assert stock never becomes negative, approved issue decreases exactly once, returned quantity restores exactly once, holdings reflect the user, and repeated callbacks are idempotent or rejected without a second mutation.

- [ ] **Step 2: Write intangible/admin lifecycle tests**

Assert each workflow step only accepts the configured role, row states and flow rows advance together, and invalid IDs or already-completed steps do not create orphan records.

- [ ] **Step 3: Write inventory and upload boundary tests**

Assert missing task/asset returns a client error, completion creates the expected inventory record, confirmation closes the task, oversized/invalid photos are rejected, and valid photo retrieval is authenticated.

- [ ] **Step 4: Run red tests, debug by data flow, fix one root cause at a time**

Run focused tests after each minimal fix, then `go test ./internal/handler ./internal/service ./internal/model`.

- [ ] **Step 5: Update matrix with database assertions**

Add rows for every tested endpoint and mark unsupported external behavior separately from internal failures.

### Task 4: Cover backend admin, notifications, integrations, chat and open API

**Files:**
- Create: `internal/handler/full_system_admin_integration_test.go`
- Modify: only production files proven defective by failing tests
- Test: `internal/handler/full_system_admin_integration_test.go`
- Modify: `qa/matrix.yaml`

**Interfaces:**
- Cover categories, users, departments, storage locations, role labels, workflow settings, notification settings/logs, server/database settings validation, print templates, knowledge base, tool definitions, vector diagnostics, chat sessions/history, and API key/open API authentication.

- [ ] **Step 1: Write permission and validation tests**

Assert admin-only endpoints reject all non-admin roles, invalid payloads return 4xx with stable error content, and accepted writes round-trip through their GET endpoint.

- [ ] **Step 2: Stub network boundaries**

Use `httptest.Server` for device/AI/WeCom calls. Assert timeout and malformed responses produce controlled errors and never mutate unrelated local data.

- [ ] **Step 3: Run red tests and fix verified defects**

Follow the systematic-debugging four phases and add a regression test for every fix.

- [ ] **Step 4: Update matrix and report external environment status**

Distinguish “internal behavior passed with stub” from “real external credential unavailable”; the latter cannot hide an internal failure.

### Task 5: Implement and execute Playwright UI workflows

**Files:**
- Create: `qa/ui/specs/auth.spec.mjs`
- Create: `qa/ui/specs/assets-lifecycle.spec.mjs`
- Create: `qa/ui/specs/general-intangible-admin.spec.mjs`
- Create: `qa/ui/specs/inventory-admin.spec.mjs`
- Create: `qa/ui/support/db.mjs`
- Modify: `qa/matrix.yaml`

**Interfaces:**
- Every spec starts from a clean or explicitly prepared QA database and uses `login(page, role)`.
- Every spec registers page listeners for `pageerror`, console `error`, and failed responses; failures attach the collected evidence to the Playwright report.

- [ ] **Step 1: Write the auth and navigation spec**

Verify redirect to login, all six role logins, logout, invalid credentials, role-specific menu visibility, and direct navigation to forbidden pages.

- [ ] **Step 2: Write the asset lifecycle spec**

Drive purchase entry through approvals with real clicks and form fills; assert each page URL/title/status text, then use database queries to verify the final state.

- [ ] **Step 3: Write general/intangible/admin and inventory specs**

Exercise creation, stock changes, issue/return, asset registration, workflow steps, inventory QR/check/complete/confirm, print/export buttons, and validation/error dialogs.

- [ ] **Step 4: Run browser tests against the isolated server**

Run `cd qa/ui && npm install && QA_BASE_URL=http://127.0.0.1:18888 npm test -- --reporter=list`. Save `playwright-report/` and `test-results/` as evidence; do not suppress failed tests.

- [ ] **Step 5: For each UI failure, reproduce directly in the controlled browser**

Inspect the rendered page, console, network, and server log; fix the owning JS/template/handler after adding the smallest regression test.

### Task 6: Full coverage audit and cross-domain regression

**Files:**
- Modify: `qa/matrix.yaml`
- Create: `qa/reports/coverage-summary.md`
- Modify: `qa/README.md`

- [ ] **Step 1: Re-scan routes, templates, scripts and README**

Run route/template/script inventories and compare every item with a matrix row. Any missing route gets a smoke test or an explicit documented external dependency.

- [ ] **Step 2: Run all test layers from clean QA data**

Execute Go tests, front-end build, service startup, seed, all Playwright specs, and database invariant checks in that order. Record exact commands and counts.

- [ ] **Step 3: Run race and static checks**

Run `go test -race ./...`, `go vet ./...`, and `git diff --check`; investigate every failure instead of downgrading it to a warning.

- [ ] **Step 4: Perform final code review**

Review all production changes for security, authorization, transaction consistency, and test isolation. Re-run focused tests for every modified production file.

### Task 7: Commit and push only after evidence passes

**Files:**
- Modify: any final report or test artifact needed for reproducibility

- [ ] **Step 1: Inspect status and diff**

Run `git status --short`, `git diff --check`, `git diff --stat`, and inspect each changed production file.

- [ ] **Step 2: Run fresh completion verification**

Run `go test ./...`, `go test -race ./...`, `go vet ./...`, `npm run build`, and the full QA server + Playwright command. Read exit codes and count failures.

- [ ] **Step 3: Commit verified changes**

```bash
git add docs qa internal web package.json package-lock.json
git commit -m "test: complete full-system hybrid QA"
```

- [ ] **Step 4: Push the branch**

Run `git push -u origin codex/full-system-qa`; verify the remote branch contains the final commit with `git ls-remote --heads origin codex/full-system-qa`.
