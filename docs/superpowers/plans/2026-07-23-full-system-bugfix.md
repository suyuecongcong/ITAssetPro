# Full-System Bugfix Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove every defect reproduced by the July 23 audit, close the confirmed security gaps, and leave repeatable build, test, static-analysis, dependency, JavaScript, and runtime-smoke gates.

**Architecture:** Keep fixes narrow and compatible with the existing Gin/GORM/server-rendered application. Configuration secrets are injected at runtime, CSRF policy is enforced centrally, legacy logging calls are normalized at the logger boundary, and deterministic verification scripts protect vendored browser assets and repeated database tests.

**Tech Stack:** Go 1.25 module semantics with Go 1.26.5 toolchain, Gin, GORM, SQLite/PostgreSQL, Go tests, slog, Node.js, Tailwind CSS.

## Global Constraints

- Work only on branch `codex/full-system-bugfix` in `.worktrees/full-system-bugfix`.
- Use test-driven development for behavior changes: observe the focused test fail for the expected reason before changing production code.
- Do not access or mutate the existing `data/itassetpro.db`; runtime tests use a new temporary SQLite database.
- Do not persist runtime secrets in tracked YAML, generated files, logs, test output, or commits.
- Keep password login, enterprise WeChat login, SQLite, and PostgreSQL support available.
- A passing narrow test is not completion; Task 8 must run every global gate from a clean state.

---

### Task 1: Secret-Free Runtime Configuration

**Files:**
- Create: `config/app_test.go`
- Modify: `config/app.go`
- Modify: `config/config.yaml`
- Modify: `README.md`

**Interfaces:**
- Consumes: existing `LoadConfig(path string) error`, `SaveConfig() error`, and `GetConfig() *Config`.
- Produces: environment overrides named `SERVER_BASE_URL`, `DB_HOST`, `DB_PORT`, `DB_USERNAME`, `DB_PASSWORD`, `DB_DATABASE`, `JWT_SECRET`, `WECOM_CORP_ID`, `WECOM_AGENT_ID`, `WECOM_SECRET`, `WECOM_TOKEN`, `WECOM_ENCODING_AES_KEY`, `AI_LLM_API_KEY`, `AI_INTENT_API_KEY`, and `AI_VECTOR_API_KEY`.

- [ ] **Step 1: Write failing configuration tests**

```go
func writeConfigFixture(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"SERVER_BASE_URL", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_DATABASE",
		"JWT_SECRET", "WECOM_CORP_ID", "WECOM_AGENT_ID", "WECOM_SECRET", "WECOM_TOKEN",
		"WECOM_ENCODING_AES_KEY", "AI_LLM_API_KEY", "AI_INTENT_API_KEY", "AI_VECTOR_API_KEY",
	} {
		t.Setenv(name, "")
	}
}

func TestLoadConfigAppliesSensitiveEnvironmentOverrides(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("JWT_SECRET", "runtime-jwt")
	t.Setenv("WECOM_CORP_ID", "runtime-corp")
	t.Setenv("WECOM_AGENT_ID", "42")
	t.Setenv("WECOM_SECRET", "runtime-secret")
	t.Setenv("WECOM_TOKEN", "runtime-token")
	t.Setenv("WECOM_ENCODING_AES_KEY", "runtime-aes")
	t.Setenv("DB_PASSWORD", "runtime-db-password")
	t.Setenv("AI_LLM_API_KEY", "runtime-llm")
	t.Setenv("AI_INTENT_API_KEY", "runtime-intent")
	t.Setenv("AI_VECTOR_API_KEY", "runtime-vector")
	path := writeConfigFixture(t, "jwt:\n  secret: file-secret\nserver:\n  port: 8888\n")
	if err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	cfg := GetConfig()
	if cfg.JWT.Secret != "runtime-jwt" || cfg.WeChat.AgentID != 42 ||
		cfg.WeChat.Secret != "runtime-secret" || cfg.Database.Password != "runtime-db-password" ||
		cfg.AI.LLM.APIKey != "runtime-llm" || cfg.AI.Intent.APIKey != "runtime-intent" ||
		cfg.AI.Vector.APIKey != "runtime-vector" {
		t.Fatalf("environment overrides not applied: %#v", cfg)
	}
}

func TestLoadConfigRejectsInvalidIntegerEnvironmentOverride(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("JWT_SECRET", "runtime-jwt")
	t.Setenv("WECOM_AGENT_ID", "not-a-number")
	path := writeConfigFixture(t, "server:\n  port: 8888\n")
	if err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "WECOM_AGENT_ID") {
		t.Fatalf("expected WECOM_AGENT_ID error, got %v", err)
	}
}

func TestSaveConfigDoesNotPersistEnvironmentSecrets(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("JWT_SECRET", "runtime-jwt")
	t.Setenv("WECOM_SECRET", "runtime-wecom")
	path := writeConfigFixture(t, "server:\n  port: 8888\n")
	if err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("runtime-jwt")) || bytes.Contains(data, []byte("runtime-wecom")) {
		t.Fatalf("runtime secret persisted: %s", data)
	}
}
```

- [ ] **Step 2: Run the focused tests and verify RED**

Run: `go test ./config -run 'TestLoadConfig|TestSaveConfig' -count=1`

Expected: FAIL because enterprise WeChat/database/AI environment overrides and secret-safe persistence do not exist.

- [ ] **Step 3: Implement environment parsing and persistence redaction**

Add `applyEnvironmentOverrides(*Config) error`, `environmentInt(name string, current int) (int, error)`, and `configForPersistence(*Config) *Config`. `LoadConfig` calls `applyEnvironmentOverrides` before validation. `SaveConfig` marshals a shallow copy from `configForPersistence`; whenever a sensitive environment variable is non-empty, the matching persisted field is blank. Integer parse errors include the environment-variable name and rejected value.

- [ ] **Step 4: Remove tracked credentials and document deployment variables**

Set the tracked YAML JWT and enterprise WeChat credential values to empty values, set `wechat.agent_id` to `0`, and use `http://127.0.0.1:8888` for the example base URL. Add a README configuration table listing every interface from this task and state that previously committed enterprise WeChat credentials must be rotated outside Git.

- [ ] **Step 5: Verify GREEN**

Run: `go test ./config -count=1 && go test ./...`

Expected: PASS with no secret value printed.

- [ ] **Step 6: Commit**

```bash
git add config/app.go config/app_test.go config/config.yaml README.md
git commit -m "fix(config): keep runtime credentials out of git"
```

---

### Task 2: Close the WeChat CSRF Exemption

**Files:**
- Create: `internal/middleware/csrf_test.go`
- Modify: `internal/middleware/csrf.go`

**Interfaces:**
- Consumes: `CSRF() gin.HandlerFunc`.
- Produces: safe-method cookie issuance and double-submit validation for every `/api/wecom/*` state-changing request; `/wx/callback`, `/open/v1/*`, `/api/login`, and `/asset-receive/*` retain their explicit exemptions.

- [ ] **Step 1: Write failing middleware tests**

```go
func TestCSRFProtectsAuthenticatedWeComAPI(t *testing.T) {
	r := gin.New()
	r.Use(CSRF())
	r.POST("/api/wecom/departments/1/sync", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/wecom/departments/1/sync", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestCSRFAcceptsMatchingDoubleSubmitToken(t *testing.T) {
	r := gin.New()
	r.Use(CSRF())
	r.POST("/api/wecom/departments/1/sync", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/wecom/departments/1/sync", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: "same-token"})
	req.Header.Set(csrfHeader, "same-token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
}
```

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/middleware -run CSRF -count=1`

Expected: `TestCSRFProtectsAuthenticatedWeComAPI` fails with status 204.

- [ ] **Step 3: Restrict exemptions**

Remove `strings.HasPrefix(path, "/api/wecom/")` from the exempt-path condition. Treat only `GET`, `HEAD`, and `OPTIONS` as safe methods; `TRACE` must pass token validation.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/middleware -run CSRF -count=1 && go test ./...`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/middleware/csrf.go internal/middleware/csrf_test.go
git commit -m "fix(security): enforce csrf on wecom admin APIs"
```

---

### Task 3: Upgrade the Go Security Baseline

**Files:**
- Modify: `go.mod`
- Modify: `go.sum`
- Modify: `README.md`

**Interfaces:**
- Consumes: the existing Go module.
- Produces: `go 1.25.0`, `toolchain go1.26.5`, `golang.org/x/text >= v0.39.0`, `golang.org/x/net >= v0.53.0`, `github.com/golang-jwt/jwt/v5 >= v5.2.2`, and `github.com/jackc/pgx/v5 >= v5.9.2`.

- [ ] **Step 1: Preserve the vulnerability report as RED evidence**

Run: `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`

Expected: exit 3 and reachable findings in the four named modules plus the Go 1.26.0 standard library.

- [ ] **Step 2: Upgrade exact fixed versions**

Run:

```bash
go mod edit -go=1.25.0 -toolchain=go1.26.5
go get golang.org/x/text@v0.39.0
go get golang.org/x/net@v0.53.0
go get github.com/golang-jwt/jwt/v5@v5.2.2
go get github.com/jackc/pgx/v5@v5.9.2
go mod tidy
```

Update README's Go requirement to “Go 1.25 or newer; the module selects Go 1.26.5 for patched standard-library builds.”

- [ ] **Step 3: Verify module and application compatibility**

Run: `go mod verify && go test ./... && go vet ./... && go build ./...`

Expected: all commands exit 0.

- [ ] **Step 4: Verify vulnerability scan GREEN**

Run: `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`

Expected: exit 0 and “No vulnerabilities found.”

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum README.md
git commit -m "fix(deps): upgrade vulnerable Go runtime dependencies"
```

---

### Task 4: Restore Browser JavaScript Integrity

**Files:**
- Create: `scripts/check-js-syntax.mjs`
- Modify: `web/static/js/vendor/jweixin-1.6.0.js`
- Modify: `package.json`
- Modify: `package-lock.json`

**Interfaces:**
- Consumes: every `.js` file under `web/`.
- Produces: `npm test`, which parses every browser script with Node's `vm.Script`, and an audited dependency tree with zero vulnerabilities.

- [ ] **Step 1: Record the syntax and audit failures**

Run:

```bash
node --check web/static/js/vendor/jweixin-1.6.0.js
npm audit
```

Expected: the SDK fails at `link=n.link`; npm reports vulnerable picomatch and PostCSS versions.

- [ ] **Step 2: Add a deterministic JavaScript syntax gate**

Create `scripts/check-js-syntax.mjs` that recursively enumerates sorted `.js` paths below `web`, reads UTF-8 source, constructs `new vm.Script(source, { filename })`, prints `Checked N JavaScript files`, and exits nonzero on the first syntax exception. Add:

```json
"scripts": {
  "test": "node scripts/check-js-syntax.mjs",
  "build-css": "tailwindcss -i ./web/src/input.css -o ./web/static/css/tailwind.css --watch",
  "build-css-prod": "tailwindcss -i ./web/src/input.css -o ./web/static/css/tailwind.css --minify",
  "dev": "npm run build-css",
  "build": "npm run build-css-prod"
}
```

- [ ] **Step 3: Apply the one-byte SDK repair and dependency fixes**

Change only the corrupt object entry from `link=n.link||location.href` to `link:n.link||location.href`. Run `npm audit fix`, then explicitly install `postcss@^8.5.10` if the direct dependency remains below the fixed version. Do not replace the vendored SDK with a different release.

- [ ] **Step 4: Verify GREEN**

Run: `npm test && npm audit && npm run build`

Expected: syntax check passes for every JavaScript file, audit reports zero vulnerabilities, and the Tailwind build exits 0.

- [ ] **Step 5: Confirm generated CSS is semantically unchanged**

Run: `git diff --exit-code -- web/static/css/tailwind.css`

Expected: exit 0. If only deterministic generator ordering changed, restore the generated file from the task's base commit rather than committing unrelated churn.

- [ ] **Step 6: Commit**

```bash
git add scripts/check-js-syntax.mjs web/static/js/vendor/jweixin-1.6.0.js package.json package-lock.json
git commit -m "fix(web): restore javascript integrity and secure build deps"
```

---

### Task 5: Isolate Repeated Service Database Tests

**Files:**
- Modify: `internal/service/inventory_task_test.go`
- Modify: `internal/service/todo_notifier_inventory_assignee_test.go`

**Interfaces:**
- Consumes: `setupInventoryTaskServiceTestDB(t *testing.T)`.
- Produces: a unique on-disk SQLite database per test invocation, automatic SQL-pool close, and restoration of the previous `model.DB`.

- [ ] **Step 1: Preserve repeated-run failure as RED**

Run: `go test -shuffle=on -count=3 ./internal/service`

Expected: FAIL with duplicate `departments.id` or `users.id`, proving that fixed named in-memory databases outlive a test iteration.

- [ ] **Step 2: Implement isolated setup**

Change the helper to:

```go
previousDB := model.DB
dbPath := filepath.Join(t.TempDir(), "inventory-task.db")
db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
if err != nil {
	t.Fatalf("open sqlite: %v", err)
}
t.Cleanup(func() {
	sqlDB, sqlErr := db.DB()
	if sqlErr == nil {
		_ = sqlDB.Close()
	}
	model.DB = previousDB
})
```

Keep the existing migrations and `model.DB = db`. Remove the redundant outer restore cleanup from `todo_notifier_inventory_assignee_test.go`.

- [ ] **Step 3: Verify GREEN and race safety**

Run:

```bash
go test -shuffle=on -count=3 ./internal/service
go test -race -count=1 ./internal/service
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/service/inventory_task_test.go internal/service/todo_notifier_inventory_assignee_test.go
git commit -m "test(service): isolate repeated sqlite fixtures"
```

---

### Task 6: Normalize Legacy Structured Logging

**Files:**
- Create: `internal/pkg/logger/logger_test.go`
- Modify: `internal/pkg/logger/logger.go`

**Interfaces:**
- Consumes: existing `Info`, `Warn`, `Error`, and `Debug` signatures.
- Produces: `prepareLog(msg string, args []any) (string, []any)`, preserving valid slog key/value calls and adapting legacy `"data", value...` calls without `!BADKEY` or unexpanded `%s`/`%d`.

- [ ] **Step 1: Write failing logger tests**

```go
func TestPrepareLogPreservesStructuredArguments(t *testing.T) {
	msg, attrs := prepareLog("created", []any{"user_id", int64(7), "name", "alice"})
	if msg != "created" || !reflect.DeepEqual(attrs, []any{"user_id", int64(7), "name", "alice"}) {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}

func TestPrepareLogFormatsLegacyDataAndPreservesError(t *testing.T) {
	wantErr := errors.New("boom")
	msg, attrs := prepareLog("workflow=%s assets=%d", []any{"data", "wf-1", 2, "error", wantErr})
	if msg != "workflow=wf-1 assets=2" {
		t.Fatalf("message = %q", msg)
	}
	if !reflect.DeepEqual(attrs, []any{"error", wantErr}) {
		t.Fatalf("attrs = %#v", attrs)
	}
}

func TestPrepareLogGroupsLegacyExtraData(t *testing.T) {
	msg, attrs := prepareLog("completed", []any{"data", "wf-1", 2})
	if msg != "completed" || !reflect.DeepEqual(attrs, []any{"data", []any{"wf-1", 2}}) {
		t.Fatalf("got %q %#v", msg, attrs)
	}
}
```

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/pkg/logger -count=1`

Expected: build fails because `prepareLog` is undefined.

- [ ] **Step 3: Implement normalization at the wrapper boundary**

Implement `prepareLog`, a small `formatVerbCount` scanner that ignores `%%`, and a `legacyDataArgs` splitter that recognizes a trailing `"error", err` pair. Every wrapper calls `prepareLog` before forwarding to `slog.Logger`. Valid even-length key/value calls remain byte-for-byte equivalent.

- [ ] **Step 4: Verify GREEN**

Run: `go test ./internal/pkg/logger -count=1 && go test ./...`

Expected: PASS and focused test logs contain neither `!BADKEY` nor unexpanded format verbs.

- [ ] **Step 5: Commit**

```bash
git add internal/pkg/logger/logger.go internal/pkg/logger/logger_test.go
git commit -m "fix(logging): normalize legacy slog arguments"
```

---

### Task 7: Repair Confirmed Static-Analysis Defects

**Files:**
- Modify: `internal/handler/asset.go`
- Modify: `internal/handler/general_asset.go`
- Modify: `internal/service/tool_runtime.go`
- Modify: `internal/service/wecom_templates.go`
- Modify: `main.go`
- Modify: `internal/handler/workflow_test.go`

**Interfaces:**
- Consumes: acceptance print-list grouping and existing handler behavior.
- Produces: correct first-asset display for detail-only purchase workflows and removal of ineffective assignments identified by Staticcheck.

- [ ] **Step 1: Add a failing acceptance-list regression**

In `TestAcceptancePrintListKeywordMatchesNonPrimaryCreatedAsset`, set `workflow.BusinessID` to an ID that has no joined asset row:

```go
BusinessID: 9999,
```

After the existing workflow-ID assertion, decode and assert the grouped display:

```go
var response struct {
	Code int `json:"code"`
	Data struct {
		Items []struct {
			AssetCode string `json:"asset_code"`
		} `json:"items"`
	} `json:"data"`
}
if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
	t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
}
if len(response.Data.Items) != 1 {
	t.Fatalf("expected one grouped row, got %#v", response.Data.Items)
}
wantCode := firstAsset.AssetNo + " 等2项"
if response.Data.Items[0].AssetCode != wantCode {
	t.Fatalf("asset_code = %q, want %q", response.Data.Items[0].AssetCode, wantCode)
}
```

- [ ] **Step 2: Verify RED**

Run: `go test ./internal/handler -run AcceptancePrintList -count=1`

Expected: FAIL because the inner `firstAssetNo :=` shadows the group value and returns `多资产 等2项`.

- [ ] **Step 3: Apply the behavior fix and dead-assignment cleanup**

Replace the shadowing declaration with assignment. Remove only these proven ineffective operations:

- reassignment of `workflowCurrentRole` after `SetWorkflowCurrentStep`;
- initial `filtered := rows` assignment before a switch that always assigns;
- reassignment of `pendingRole` after `SetWorkflowCurrentStep`;
- unused `itemIDs` allocation/append in `CreateReturnOrder`;
- unused escaped `assetNo` in `BuildWeComAssetAssignedCard`;
- redundant `_ = total` in `compactToolResult`;
- unused `configPath` assignment in the candidate-config loop.

Do not remove the unrelated functions reported only by `U1000`.

- [ ] **Step 4: Verify focused behavior and actionable Staticcheck checks**

Run:

```bash
go test ./internal/handler -run AcceptancePrintList -count=1
go run honnef.co/go/tools/cmd/staticcheck@latest -checks='SA*,S1005,S1011,S1021,S1040' ./...
```

Expected: the regression passes and no SA diagnostics remain in modified production code.

- [ ] **Step 5: Verify the full suite**

Run: `go test ./...`

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/handler/asset.go internal/handler/general_asset.go internal/service/tool_runtime.go internal/service/wecom_templates.go main.go internal/handler/workflow_test.go
git commit -m "fix: resolve static analysis behavior defects"
```

---

### Task 8: Full Verification and Runtime/UI Smoke

**Files:**
- Modify only if a verification command exposes a new reproducible defect; any such fix requires a new RED/GREEN cycle and a focused commit.

**Interfaces:**
- Consumes: all prior tasks.
- Produces: fresh evidence for tests, race detection, vet, builds, vulnerability scans, JavaScript syntax, dependency audit, repeated tests, runtime API smoke, and browser console smoke.

- [ ] **Step 1: Run all source gates**

```bash
go test -count=1 ./...
go test -race -count=1 ./...
go test -shuffle=on -count=3 ./...
go vet ./...
go build ./...
go run honnef.co/go/tools/cmd/staticcheck@latest -checks='SA*,S1005,S1011,S1021,S1040' ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
npm test
npm audit
npm run build
git diff --exit-code -- web/static/css/tailwind.css
```

Expected: every command exits 0, all vulnerability totals are zero, and the generated stylesheet is unchanged.

- [ ] **Step 2: Run isolated runtime API smoke**

Build to a `mktemp -d` directory, run with a new SQLite file and non-secret smoke JWT, and verify 200 for `/login`, `/dashboard`, `/api/me`, `/api/assets`, `/api/general-items`, `/api/intangible-assets`, `/api/admin-assets`, `/workflow/pending`, and `/admin`; verify 403 for a state-changing request without CSRF; verify no panic/fatal/runtime-error log.

- [ ] **Step 3: Run browser smoke**

Use the in-app browser against the temporary server. Log in with the newly seeded local admin, visit the dashboard and primary asset/workflow/admin pages, verify the page renders and the browser console has no uncaught JavaScript errors. Do not use or alter the repository database.

- [ ] **Step 4: Review repository diff and secret scan**

Run:

```bash
git diff --check
git status --short
git grep -nE '(ww[a-zA-Z0-9_-]{10,}|encoding_aes_key:[[:space:]]*[^\"[:space:]]|jwt-secret-key)' -- ':!docs/superpowers/plans/*'
```

Expected: no whitespace errors, only intended tracked changes, and no committed credential-like values.

- [ ] **Step 5: Commit any verification-only test harness changes**

If Task 8 required no source change, do not create an empty commit. If it exposed and fixed a defect, commit only that defect and its regression test with a `fix:` message.
