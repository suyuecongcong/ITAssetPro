# AI Tool Governance, Authorization, and Confirmed Actions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 将 `/admin/knowledge-base` 背后的 AI 问答升级为受审查、按当前用户实时鉴权的工具系统；支持安全查询 IT 设备、领用时间、配置和待审批，并让归还、单设备分配、审批、驳回全部通过不可变提案和用户二次确认后执行。

**Architecture:** 保留现有聊天入口，但把工具发现与执行收口到静态实现注册表、权限策略和 `AIActionGateway`。聊天模型只能选择已批准工具和提交候选参数，身份、数据范围、资源状态、输出字段与写入执行都由服务端决定。人工页面与 AI 共享资产/工作流 Domain Service；写操作先创建 5 分钟有效的不可变提案，再由独立确认接口幂等执行。会话记忆以最近 8 轮、结构化实体和滚动摘要组成，摘要永不参与授权。

**Tech Stack:** Go 1.25/1.26 toolchain、Gin、GORM、SQLite/PostgreSQL、Go `testing`/`httptest`、原生 JavaScript、Node `node:test`、Tailwind 现有样式体系。

**Spec:** `docs/superpowers/specs/2026-09-09-ai-tool-governance-design.md`

## Global Constraints

- 每个任务严格执行用户要求的 TDD 顺序：先确认测试命令，先创建测试文件，测试文件至少 8 个用例（正常路径至少 2、边界条件至少 3、异常/错误输入至少 3），运行并向用户贴出真实红灯关键输出，然后才可修改实现，最后运行绿灯并贴出关键输出。
- 后端各任务使用该任务列出的 `go test ./internal/model`、`go test ./internal/service` 或 `go test ./internal/handler` 定向命令，后端全量测试使用 `go test ./...`。前端各任务使用列出的 `node --test scripts/chat-action-confirmation.test.mjs` 或 `node --test scripts/admin-ai-governance.test.mjs`，前端全量测试使用 `npm test`。
- 若新测试第一次没有失败，立即停下重写测试；不能把已有行为误当成红灯证据。
- 每个任务只提交该任务文件。不得提交工作区现有的 `ITAssetPro-linux-amd64` 和 `skill-observations/`。
- 所有 ID 在聊天 JSON 协议中使用字符串，防止 JavaScript 丢失 64 位整数精度；数据库模型继续使用现有原生类型。
- 模型、前端和会话摘要传入的 `user_id`、角色、部门范围、地点范围、URL、HTTP 方法、Header、SQL 全部视为不可信并忽略。
- 未审查、非当前版本、停用或未绑定静态 `implementation_key` 的工具不得被发现或执行。不得保留任何“数据库未找到时尝试内置工具”的降级路径。
- 所有写操作都必须走 `pending_confirmation` 提案；聊天请求本身不得调用写 Domain Service。
- `POST /api/chat/actions/:proposal_id/confirm` 和 `cancel` 不接受业务参数，只从路径读取提案 ID，并从 `X-Chat-Session-ID` 读取当前聊天窗口；继续使用现有 JWT/Cookie 与 CSRF 中间件。
- 每次确认都重新解析当前用户角色/范围、工具版本和资源状态。管理员也只能绕过范围限制，不能绕过业务状态、必填字段或处理人限制。
- 普通聊天响应不得返回系统 Prompt、完整用户 Prompt、原始 RAG、原始工具结果、数据库错误、堆栈或密钥。
- 第一版只覆盖 IT 设备和工作流；不增加批量写、通用资产、行政资产、无形资产、任意外部 API、自然语言 SQL、跨会话记忆或无人确认执行。

## File Map

| Area | Files | Responsibility |
|---|---|---|
| Persistence | `internal/model/ai_tool_governance.go`, `internal/model/ai_tool_seed.go`, `internal/model/ai_action_proposal.go`, `internal/model/ai_tool_audit_log.go`, `internal/model/chat_session_memory.go` | 工具版本、待审白名单种子、提案、AI 审计、会话记忆模型与常量 |
| Migration | `internal/model/database_migrations.go`, `internal/model/database.go` | SQLite/PostgreSQL 版本化建表、模型注册、默认关闭写开关 |
| Identity and policy | `internal/model/user_roles.go`, `internal/middleware/jwt.go`, `internal/service/ai_actor.go`, `internal/service/ai_errors.go`, `internal/service/ai_policy.go`, `internal/service/ai_output_filter.go` | 实时角色解析、ActorContext、稳定错误、准入与输出过滤 |
| Query domain | `internal/service/ai_asset_query.go`, `internal/service/ai_workflow_query.go` | 本人/范围内资产、领用与流转历史、候选人/部门/地点、本人待办 |
| Tool runtime | `internal/service/ai_tool_catalog.go`, `internal/service/ai_action_gateway.go`, `internal/service/tool_runtime.go`, `internal/service/chromem_db.go` | 权限裁剪目录、静态实现表、受控执行、移除旧绕过 |
| Memory | `internal/service/ai_session_memory.go`, `internal/service/ai_chat.go` | 最近 8 轮、实体、Token 预算、70% 压缩、乐观并发 |
| Shared writes | `internal/service/asset_action_service.go`, `internal/service/workflow_action_service.go`, `internal/handler/asset.go`, `internal/handler/workflow.go` | UI 与 AI 共用归还/分配/审批/驳回业务逻辑 |
| Proposal flow | `internal/service/ai_action_proposal.go`, `internal/handler/chat_actions.go`, `internal/router/routes.go` | 提案预检、确认/取消、事务锁、幂等、错误映射 |
| Chat protocol | `internal/service/ai_orchestrator.go`, `internal/service/ai_chat.go`, `internal/handler/chat.go` | 五类响应、澄清、读写分流、SSE 安全输出 |
| User UI | `web/static/js/chat-action-confirmation.js`, `web/static/js/chat-popup.js`, `web/templates/partials/_chat_popup.html`, `web/templates/partials/_nav.html` | 固定确认弹窗、脚本加载、确认/取消、重复点击保护 |
| Admin UI | `internal/handler/admin_ai_governance.go`, `web/static/js/admin-knowledge-base.js`, `web/templates/admin/knowledge_base.html`, `internal/router/routes.go` | 工具版本审查、启停、全局写开关、审计查询 |

---

### Task 1: Add the governed persistence model and versioned schema

**Files:**
- Create: `internal/model/ai_tool_governance_test.go`
- Create: `internal/model/ai_tool_governance.go`
- Create: `internal/model/ai_tool_seed.go`
- Create: `internal/model/ai_action_proposal.go`
- Create: `internal/model/ai_tool_audit_log.go`
- Create: `internal/model/chat_session_memory.go`
- Modify: `internal/model/tool_definition.go`
- Modify: `internal/model/database_migrations.go`
- Modify: `internal/model/database.go`

- [ ] **Step 1: Reconfirm the test facility**

Run `go test ./internal/model -count=1` and record the current result before creating the new test file.

- [ ] **Step 2: Create the failing model test file first**

Create `internal/model/ai_tool_governance_test.go` with table-driven subtests covering at least these 10 cases:

1. normal: create a logical `ToolDefinition`, create version 1, approve it, and make it the active version;
2. normal: editing an approved version creates version 2 in `pending_review` while version 1 remains active;
3. boundary: a legacy tool without `ActiveVersionID` is not executable;
4. boundary: approving the already-approved active version is idempotent;
5. boundary: proposal expiry is stored with second-level precision and defaults to five minutes through the constructor;
6. error: duplicate `(tool_definition_id, version)` is rejected;
7. error: unsupported `operation_type` or `risk_level` is rejected;
8. error: a write version with `confirmation_required=false` is rejected;
9. error: invalid JSON in input, parameter, or output policy is rejected;
10. error: an invalid review-state transition such as `rejected -> approved` is rejected.
11. boundary: governed seed is idempotent and creates exactly the 15 first-version tool keys as disabled `pending_review` versions;
12. error: seeding never marks a legacy or new tool approved/active/enabled.

The test setup must use `gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ai-governance.db")), &gorm.Config{})`, call `PrepareDatabaseSchema(db, true)`, and restore `model.DB` in `t.Cleanup`.

- [ ] **Step 3: Run the new tests and prove red**

Run:

```bash
go test ./internal/model -run 'TestAIToolGovernance|TestAIActionProposal' -count=1
```

Expected red reason: undefined governance types/functions or missing tables. Paste the actual compiler/test failure to the user before editing implementation files.

- [ ] **Step 4: Add exact persistence types and state validation**

Implement these public contracts:

```go
const (
	AIToolOperationRead  = "read"
	AIToolOperationWrite = "write"
	AIToolRiskNormal     = "normal"
	AIToolRiskSensitive  = "sensitive"
	AIToolRiskHigh       = "high"
	AIToolReviewDraft         = "draft"
	AIToolReviewPendingReview = "pending_review"
	AIToolReviewApproved      = "approved"
	AIToolReviewRejected      = "rejected"
)

type AIToolVersion struct {
	ID                   int64
	ToolDefinitionID     int64
	Version              int
	ImplementationKey    string
	OperationType        string
	RiskLevel            string
	RequiredPermissions  string
	InputSchema          string
	ParameterPolicy      string
	OutputPolicy         string
	ConfirmationRequired bool
	ReviewStatus         string
	ReviewedBy           *int64
	ReviewedAt           *time.Time
	CreatedBy            int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

func CreateAIToolVersion(db *gorm.DB, logicalID, createdBy int64, draft AIToolVersion) (*AIToolVersion, error)
func ReviewAIToolVersion(db *gorm.DB, versionID, reviewerID int64, decision string) (*AIToolVersion, error)
func LoadExecutableAIToolVersion(db *gorm.DB, toolKey string) (*ToolDefinition, *AIToolVersion, error)
func EnsureGovernedAIToolDefaults(db *gorm.DB) error
```

Extend `ToolDefinition` with `ActiveVersionID *int64` and `AIEnabled bool` whose database default is false. Keep existing `Name` uniqueness as the logical `tool_key`; do not reuse `Endpoint` or `Method` during AI execution.

Define `AIActionProposal` with string primary key and the exact state constants `pending_confirmation`, `executing`, `succeeded`, `failed`, `cancelled`, `expired`, `invalidated`. Persist normalized params, immutable summary, params hash, resource version, result snapshot/reference, error code, timestamps, user ID, chat session ID, tool version ID, action and resource identity.

Define `AIToolAuditLog` with the fields in spec section 13 and no update/delete model helpers. Define `ChatSessionMemory` with unique `SessionID`, `UserID`, `Summary`, `SelectedEntities`, `LastIntent`, `PendingProposalID`, `MemoryVersion`, timestamps.

`EnsureGovernedAIToolDefaults` must idempotently seed version 1 for exactly these 15 logical keys:

| Tool key | Operation | Risk | Coarse permission | Confirmation |
|---|---|---|---|---|
| `asset.my.list` | read | normal | `asset.self.read` | false |
| `asset.my.detail` | read | sensitive | `asset.self.read` | false |
| `asset.my.assignment_history` | read | sensitive | `asset.self.read` | false |
| `asset.my.flow_history` | read | sensitive | `asset.self.read` | false |
| `asset.scoped.list` | read | sensitive | `asset.scope.read` | false |
| `asset.scoped.detail` | read | sensitive | `asset.scope.read` | false |
| `asset.assignable.users` | read | sensitive | `asset.assign` | false |
| `asset.assignable.departments` | read | normal | `asset.assign` | false |
| `asset.assignable.locations` | read | normal | `asset.assign` | false |
| `workflow.my.pending` | read | sensitive | `workflow.self.read` | false |
| `workflow.my.detail` | read | sensitive | `workflow.self.read` | false |
| `asset.return.request` | write | high | `asset.return.self` | true |
| `asset.assign` | write | high | `asset.assign` | true |
| `workflow.approve` | write | high | `workflow.handle` | true |
| `workflow.reject` | write | high | `workflow.handle` | true |

Every seeded version starts `pending_review`; every logical row starts `AIEnabled=false`; `ActiveVersionID` remains nil until review approval. Call it after `EnsureToolDefinitionDefaults()` during database initialization. Never convert the existing underscore-named legacy entries into governed tools automatically.

- [ ] **Step 5: Add an auditable migration**

Append migration `202609090001_create_ai_tool_governance` to `databaseMigrations()`. Because explicit migrations run before AutoMigrate on a clean database, its SQLite branch must first create the current legacy `tool_definitions` shape when absent, copy it through `tool_definitions_ai_migrate` with the two new columns, drop the old table, rename the replacement and recreate `idx_tool_definitions_name`. Its PostgreSQL branch must `CREATE TABLE IF NOT EXISTS tool_definitions` with the legacy shape before using `ALTER TABLE ... ADD COLUMN IF NOT EXISTS`. After that, both dialect branches must:

- preserve every legacy tool row, add nullable `active_version_id` and non-null `ai_enabled DEFAULT false`, and leave all migrated rows inactive;
- create `ai_tool_versions` with a unique index on `(tool_definition_id, version)` and indexes for review status and implementation key;
- create `ai_action_proposals` with indexes on `(user_id, session_id, status)` and `expires_at`;
- create `ai_tool_audit_logs` with indexes on trace, user, session, proposal, tool, policy decision, execution status and created time;
- create `chat_session_memories` with a unique index on `session_id` and an index on `user_id`.

Register all four new models in `registeredModels()`. Do not approve or activate any of the existing 64 tools during migration.

- [ ] **Step 6: Run green tests**

Run:

```bash
go test ./internal/model -run 'TestAIToolGovernance|TestAIActionProposal|TestVersionedDatabaseMigrations|TestDatabaseSchema' -count=1
go test ./internal/model -count=1
```

The output must show every new subtest passing.

- [ ] **Step 7: Commit**

```bash
git add internal/model/ai_tool_governance_test.go internal/model/ai_tool_governance.go internal/model/ai_tool_seed.go internal/model/ai_action_proposal.go internal/model/ai_tool_audit_log.go internal/model/chat_session_memory.go internal/model/tool_definition.go internal/model/database_migrations.go internal/model/database.go
git commit -m "feat: add governed AI tool persistence"
```

---

### Task 2: Resolve real-time actor identity and enforce policy/output rules

**Files:**
- Create: `internal/service/ai_policy_test.go`
- Create: `internal/model/user_roles.go`
- Create: `internal/service/ai_actor.go`
- Create: `internal/service/ai_errors.go`
- Create: `internal/service/ai_policy.go`
- Create: `internal/service/ai_output_filter.go`
- Modify: `internal/middleware/jwt.go`

- [ ] **Step 1: Create the failing policy test file first**

Create `internal/service/ai_policy_test.go` with at least these 11 cases:

1. normal: active employee resolves to employee role and its own department;
2. normal: IT engineer resolves database-assigned department descendants and location scopes;
3. normal: admin receives global-range flags but still has business validation enabled;
4. boundary: duplicate roles/scopes are sorted and deduplicated;
5. boundary: user with no department still resolves with employee role and empty scopes;
6. boundary: output filter keeps only reviewed asset configuration fields and caps list length;
7. error: zero user ID is rejected;
8. error: missing or soft-deleted user is rejected;
9. error: inactive user is rejected;
10. error: caller-supplied roles/scopes do not appear in the resolved actor;
11. error: output policy with unknown field or malformed JSON is rejected.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestActorResolver|TestAIPolicy|TestAIOutputFilter' -count=1
```

Paste the actual undefined-symbol/failing assertion output before implementation.

- [ ] **Step 3: Centralize role resolution**

Move the behavior of `middleware.buildUserRoles` into:

```go
func ResolveUserRoles(user *User) ([]string, error)
```

in `internal/model/user_roles.go`. It must load effective department roles, assigned department roles, location roles and IT engineer assignments, always add `employee`, deduplicate and sort. Change JWT middleware to call this function so web requests and AI confirmation use the same real-time role resolver.

- [ ] **Step 4: Implement ActorContext and gateway policy contracts**

```go
type ActorContext struct {
	UserID           int64
	SessionID        int64
	EffectiveRoles   []string
	DepartmentScopes []int64
	LocationScopes   []model.LocationAccessScope
	GlobalDepartmentScope bool
	GlobalLocationScope   bool
	RequestID        string
	AuthenticatedAt  time.Time
	ClientIP         string
	UserAgent        string
}

type ActorResolver interface {
	Resolve(ctx context.Context, userID, sessionID int64, requestID, clientIP, userAgent string) (ActorContext, error)
}

type PolicyDecision struct {
	Allowed bool
	Code    string
	Reason  string
}

func (p *AIPolicyEngine) AuthorizeTool(actor ActorContext, tool model.AIToolVersion) PolicyDecision
func (p *AIPolicyEngine) ValidateParameters(tool model.AIToolVersion, raw map[string]any) (map[string]any, error)
func FilterToolOutput(policyJSON string, payload any) (any, error)
```

Define one typed public error in `ai_errors.go`:

```go
type AIError struct {
	Code       string
	HTTPStatus int
	PublicMessage string
	Cause      error
}
```

Provide constructors for invalid argument/clarification (422), unauthenticated (401), forbidden (403), not found (404), conflict (409), gone (410), rate limited (429), dependency bad gateway (502) and dependency timeout (504). Handlers serialize only `Code` and `PublicMessage`.

`ValidateParameters` must reject identity/scope/auth/network/SQL keys including `user_id`, `requester_id`, `roles`, `department_scopes`, `location_scopes`, `endpoint`, `url`, `headers`, `authorization`, `sql`; these values are supplied only by `ActorContext`. Use structured JSON decoding and allowlisted field rules, not substring rewriting.

Map coarse permissions exactly as follows: `asset.self.read`, `asset.return.self`, and `workflow.self.read` require an active authenticated user; `asset.scope.read` requires `admin`, `asset_admin`, or `it_engineer`; `asset.assign` reads the existing `permission.assign_roles` setting and its existing defaults; `workflow.handle` requires only an active user at the gateway because the Domain Service must decide the current handler/delegation/role/scope. These checks only narrow access and never replace resource authorization.

- [ ] **Step 5: Run green**

```bash
go test ./internal/service -run 'TestActorResolver|TestAIPolicy|TestAIOutputFilter' -count=1
go test ./internal/middleware ./internal/service -count=1
```

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai_policy_test.go internal/model/user_roles.go internal/service/ai_actor.go internal/service/ai_errors.go internal/service/ai_policy.go internal/service/ai_output_filter.go internal/middleware/jwt.go
git commit -m "feat: enforce AI actor and output policy"
```

---

### Task 3: Add read-only IT asset and workflow Domain Services

**Files:**
- Create: `internal/service/ai_asset_query_test.go`
- Create: `internal/service/ai_asset_query.go`
- Create: `internal/service/ai_workflow_query.go`

- [ ] **Step 1: Create the failing query test file first**

Create `internal/service/ai_asset_query_test.go` using a temporary SQLite database and at least these 14 cases:

1. normal: employee lists only IT assets currently assigned to them;
2. normal: employee loads their current device configuration including CPU, memory, disk, GPU and OS;
3. normal: employee asks when they received a device and gets their matching outbound/accept event time;
4. normal: employee gets only flow segments involving them, with later assignee identity removed;
5. normal: scoped manager lists assets inside an authorized department;
6. normal: current workflow handler lists and opens their pending step;
7. boundary: exact asset number resolves one asset;
8. boundary: multiple fuzzy matches return typed `ErrClarificationRequired` with safe candidates;
9. boundary: assignable users/departments/locations are limited to actor scopes;
10. boundary: empty result returns an empty list rather than falling back to global data;
11. error: employee requests another user's current device and receives `ErrForbidden`;
12. error: manager requests an out-of-department and out-of-location asset and receives `ErrForbidden`;
13. error: non-current workflow handler requests workflow detail and receives `ErrForbidden`;
14. error: malformed or missing asset/workflow identifier receives `ErrInvalidArgument` or `ErrNotFound` without database details.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestAIAssetQuery|TestAIWorkflowQuery' -count=1
```

- [ ] **Step 3: Implement explicit query contracts**

Add these methods; they accept only server-built `ActorContext` plus resource/search inputs:

```go
type AIAssetQueryService struct { DB *gorm.DB }
func (s *AIAssetQueryService) ListMyAssets(ctx context.Context, actor ActorContext, filter AssetQueryFilter) (AssetListResult, error)
func (s *AIAssetQueryService) GetMyAssetDetail(ctx context.Context, actor ActorContext, ref AssetReference) (AssetSafeDetail, error)
func (s *AIAssetQueryService) GetMyAssignmentHistory(ctx context.Context, actor ActorContext, ref AssetReference) ([]AssignmentHistoryItem, error)
func (s *AIAssetQueryService) GetMyFlowHistory(ctx context.Context, actor ActorContext, ref AssetReference) ([]SafeFlowItem, error)
func (s *AIAssetQueryService) ListScopedAssets(ctx context.Context, actor ActorContext, filter AssetQueryFilter) (AssetListResult, error)
func (s *AIAssetQueryService) GetScopedAssetDetail(ctx context.Context, actor ActorContext, ref AssetReference) (AssetSafeDetail, error)
func (s *AIAssetQueryService) ListAssignableUsers(ctx context.Context, actor ActorContext, keyword string, limit int) ([]AssignableUser, error)
func (s *AIAssetQueryService) ListAssignableDepartments(ctx context.Context, actor ActorContext) ([]AssignableDepartment, error)
func (s *AIAssetQueryService) ListAssignableLocations(ctx context.Context, actor ActorContext) ([]string, error)

type AIWorkflowQueryService struct { DB *gorm.DB }
func (s *AIWorkflowQueryService) ListMyPending(ctx context.Context, actor ActorContext, limit int) ([]SafeWorkflowSummary, error)
func (s *AIWorkflowQueryService) GetMyWorkflowDetail(ctx context.Context, actor ActorContext, workflowID string) (SafeWorkflowDetail, error)
```

`AssetSafeDetail` must expose only the fields approved in spec section 6.1. History queries must bind “我” to `actor.UserID` and remove any identity belonging only to periods after that user's involvement. Scope filters must be composed with `AND`; a supplied filter can only narrow the actor's scope.

- [ ] **Step 4: Run green**

```bash
go test ./internal/service -run 'TestAIAssetQuery|TestAIWorkflowQuery' -count=1
go test ./internal/service -count=1
```

- [ ] **Step 5: Commit**

```bash
git add internal/service/ai_asset_query_test.go internal/service/ai_asset_query.go internal/service/ai_workflow_query.go
git commit -m "feat: add scoped AI query services"
```

---

### Task 4: Add a force registry, permission-pruned catalog, gateway, and audit trail

**Files:**
- Create: `internal/service/ai_action_gateway_test.go`
- Create: `internal/service/ai_tool_catalog.go`
- Create: `internal/service/ai_tool_settings.go`
- Create: `internal/service/ai_action_gateway.go`
- Modify: `internal/service/tool_runtime.go`
- Modify: `internal/service/chromem_db.go`

- [ ] **Step 1: Create the failing gateway test file first**

Create `internal/service/ai_action_gateway_test.go` with at least these 12 cases:

1. normal: approved, enabled, active read tool executes its static implementation;
2. normal: catalog returns only tools the actor can use;
3. normal: successful and denied calls each create a sanitized AI audit row;
4. boundary: approved non-active version is not discoverable;
5. boundary: read result passes through field allowlist and row cap;
6. boundary: read tools never create action proposals;
7. error: unknown tool key is denied without calling any builtin function;
8. error: legacy tool without approved active version is denied;
9. error: disabled logical tool or disabled global read switch is denied;
10. error: implementation key absent from the static map is denied;
11. error: model-supplied `responsible_user_id`, roles and scopes are rejected/overwritten and cannot broaden results;
12. error: malformed parameters create a rejected audit record without leaking raw input.
13. boundary: missing settings resolve to `read_enabled=true` and `write_enabled=false`;
14. boundary: persisted kill-switch changes are observed on the next gateway call without process restart.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestAIActionGateway|TestAIToolCatalog' -count=1
```

- [ ] **Step 3: Register only the first-version static implementations**

Use a constructor-owned map, never a database URL:

```go
type AIToolExecutor func(context.Context, ActorContext, map[string]any) (any, error)

type AIToolRegistry struct {
	executors map[string]AIToolExecutor
}

func NewAIToolRegistry(asset *AIAssetQueryService, workflow *AIWorkflowQueryService) *AIToolRegistry
func (r *AIToolRegistry) Lookup(implementationKey string) (AIToolExecutor, bool)
```

Register exactly these read implementation keys: `asset.my.list`, `asset.my.detail`, `asset.my.assignment_history`, `asset.my.flow_history`, `asset.scoped.list`, `asset.scoped.detail`, `asset.assignable.users`, `asset.assignable.departments`, `asset.assignable.locations`, `workflow.my.pending`, `workflow.my.detail`.

Implement:

```go
func (c *AIToolCatalog) Discover(ctx context.Context, actor ActorContext, query string, limit int) ([]AIToolDescriptor, error)
func (g *AIActionGateway) ExecuteRead(ctx context.Context, actor ActorContext, toolKey string, raw map[string]any) (GatewayResult, error)
func LoadAIToolSettings(db *gorm.DB) (AIToolSettings, error)
```

`AIToolSettings` has `ReadEnabled` and `WriteEnabled`. When the setting rows do not exist, return true and false respectively; do not cache the write value across requests. The admin API in Task 11 will persist these existing `AppSetting` keys: `ai.tools.read_enabled` and `ai.tools.write_enabled`.

Catalog loading must join the logical tool to `ActiveVersionID`, require `AIEnabled=true` and `review_status=approved`, apply actor permissions before producing model tool descriptors, and cap results.

- [ ] **Step 4: Remove all legacy bypass paths**

In `executeToolPipeline` and `executeToolCall`:

- delete direct `toolAssetDetail` execution when intent config is missing, vector lookup is empty, or the model chooses no tool;
- delete the “tool definition missing, try builtin” path around the current `executeToolCall` implementation;
- delete the `buildAssetQuery` branch that skips actor filtering when `responsible_user_id` is supplied;
- route every read call through `AIActionGateway.ExecuteRead`;
- restrict vector synchronization to approved active descriptors; vector retrieval may rank candidates but may not make an unapproved tool executable.

- [ ] **Step 5: Run green and a security scan**

```bash
go test ./internal/service -run 'TestAIActionGateway|TestAIToolCatalog' -count=1
rg -n '尝试内置执行|asset_detail\(direct\)|不再叠加权限过滤' internal/service/tool_runtime.go
go test ./internal/service -count=1
```

The `rg` command must return no matches.

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai_action_gateway_test.go internal/service/ai_tool_catalog.go internal/service/ai_tool_settings.go internal/service/ai_action_gateway.go internal/service/tool_runtime.go internal/service/chromem_db.go
git commit -m "feat: route AI reads through governed gateway"
```

---

### Task 5: Add session-scoped structured memory and token-aware compression

**Files:**
- Create: `internal/service/ai_session_memory_test.go`
- Create: `internal/service/ai_session_memory.go`
- Modify: `internal/service/ai_chat.go`
- Modify: `internal/handler/chat.go`
- Modify: `internal/handler/auth.go`

- [ ] **Step 1: Create the failing memory test file first**

Create `internal/service/ai_session_memory_test.go` with an injectable token estimator and summarizer, covering at least these 12 cases:

1. normal: context contains current question, recent 8 rounds, structured entities and summary;
2. normal: a confirmed asset survives compression and resolves “这台设备”;
3. normal: assignment-time follow-up binds “我” to the current user and the confirmed asset;
4. boundary: exactly 70% budget triggers compression once;
5. boundary: below 70% does not summarize;
6. boundary: pending action stores only `proposal_id`, never normalized parameters;
7. boundary: same-version optimistic update succeeds and increments `memory_version`;
8. error: stale-version update returns `ErrMemoryConflict` and preserves newer entities;
9. error: another user's session is rejected;
10. error: a new session cannot read old summary/entities/proposal;
11. error: invalid or model-invented unconfirmed entity is not promoted to selected entity;
12. error: summarizer failure preserves current question and structured entities while safely dropping older history.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestAISessionMemory|TestAIContextBudget' -count=1
```

- [ ] **Step 3: Implement memory contracts**

```go
type TokenEstimator interface {
	Estimate(modelName, text string) int
}

type ConversationSummarizer interface {
	Summarize(ctx context.Context, currentSummary string, messages []model.ChatHistory) (string, error)
}

type SelectedEntities struct {
	Asset    *SelectedAsset    `json:"asset,omitempty"`
	Workflow *SelectedWorkflow `json:"workflow,omitempty"`
	Filters  map[string]string `json:"filters,omitempty"`
}

type SessionContext struct {
	Summary          string
	RecentMessages   []model.ChatHistory
	SelectedEntities SelectedEntities
	PendingProposalID string
	EstimatedTokens  int
}

func (m *AISessionMemoryManager) Load(ctx context.Context, actor ActorContext, modelName, question string, maxTokens int) (SessionContext, error)
func (m *AISessionMemoryManager) Save(ctx context.Context, actor ActorContext, expectedVersion int64, update MemoryUpdate) (int64, error)
func (m *AISessionMemoryManager) InvalidateSession(ctx context.Context, userID, sessionID int64) error
```

Keep the current question verbatim, keep confirmed entities verbatim, retain at most 8 question/answer rounds, and trigger summary compression at `ceil(maxTokens*0.70)`. Use a model-aware estimator interface; do not truncate by bytes or characters. Treat summary text as user data inside delimiters, never as system instructions.

Change chat session deletion and logout/session invalidation paths to invalidate pending proposals and memory for that chat session. A memory concurrency conflict should cause one reload-and-merge retry, then return a stable conflict.

- [ ] **Step 4: Run green**

```bash
go test ./internal/service -run 'TestAISessionMemory|TestAIContextBudget' -count=1
go test ./internal/service ./internal/handler -count=1
```

- [ ] **Step 5: Commit**

```bash
git add internal/service/ai_session_memory_test.go internal/service/ai_session_memory.go internal/service/ai_chat.go internal/handler/chat.go internal/handler/auth.go
git commit -m "feat: add scoped AI session memory"
```

---

### Task 6: Extract shared asset return and assignment Domain Services

**Files:**
- Create: `internal/service/asset_action_service_test.go`
- Create: `internal/service/asset_action_service.go`
- Create: `internal/service/operation_log_writer.go`
- Modify: `internal/handler/asset.go`
- Verify existing: `internal/handler/asset_allocate_test.go`, `internal/handler/full_system_asset_regression_test.go`, `internal/handler/workflow_test.go`

- [ ] **Step 1: Create the failing service test file first**

Create `internal/service/asset_action_service_test.go` with at least these 12 cases:

1. normal: current responsible employee requests return and one workflow/flow is created;
2. normal: authorized scoped manager assigns one valid IT asset and creates/reuses the receive workflow;
3. normal: handler wrappers and direct service calls produce the same business state;
4. boundary: optional return remark is normalized to trimmed empty string;
5. boundary: explicit valid return department wins, then asset department, then user's main department;
6. boundary: existing pending receive workflow is reused rather than duplicated;
7. error: non-owner return is forbidden;
8. error: non-`in_use` asset return is rejected;
9. error: disabled return/receive workflow template causes no partial asset/flow/workflow mutation;
10. error: target user or department outside actor scope is forbidden;
11. error: target location outside actor scope is forbidden;
12. error: injected database failure rolls back asset, flow and workflow atomically.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestAssetActionService' -count=1
```

- [ ] **Step 3: Define and implement the shared service**

```go
type RequestAssetReturnInput struct {
	AssetID     int64
	DepartmentID *int64
	Remark      string
}

type AssignAssetInput struct {
	AssetID     int64
	TargetUserID int64
	DepartmentID *int64
	Location    string
	Ownership   string
	Remark      string
}

type AssetActionResult struct {
	AssetID     int64
	AssetNo     string
	WorkflowID  string
	NewStatus   string
	ForcedRecall bool
	OperationLogID int64
}

type ActionPreview struct {
	Action           string
	Title            string
	ResourceType     string
	ResourceID       string
	ResourceVersion  string
	NormalizedParams map[string]any
	Summary          map[string]any
}

type OperationLogWriter struct { DB *gorm.DB }
func (w *OperationLogWriter) Write(ctx context.Context, actor ActorContext, opType, targetType, targetID, targetName, description string, detail any) (int64, error)

func (s *AssetActionService) PreviewReturn(ctx context.Context, actor ActorContext, input RequestAssetReturnInput) (ActionPreview, error)
func (s *AssetActionService) RequestReturn(ctx context.Context, actor ActorContext, input RequestAssetReturnInput) (AssetActionResult, error)
func (s *AssetActionService) PreviewAssign(ctx context.Context, actor ActorContext, input AssignAssetInput) (ActionPreview, error)
func (s *AssetActionService) Assign(ctx context.Context, actor ActorContext, input AssignAssetInput) (AssetActionResult, error)
```

Move the current business logic from `AssetHandler.Allocate` and `AssetHandler.RequestReturn` into these methods, preserving workflow templates, flows, notifications and operation logs. `OperationLogWriter` replaces Gin-dependent logging for the extracted paths and uses `ActorContext` for user, role, IP, user agent and trace metadata. Wrap asset, flow, workflow, step and operation-log persistence in one transaction. Queue notifications only after commit. `Preview*` performs the same authorization/state/normalization reads but no mutation and returns the immutable confirmation summary plus resource version.

Keep `ConfirmReturn` as an internal business effect invoked by workflow handling; do not expose it as an AI tool.

- [ ] **Step 4: Reduce HTTP handlers to transport adapters**

Handlers must bind/validate JSON, resolve a fresh `ActorContext`, call the shared service and map typed errors to HTTP responses. They must not duplicate state or scope rules. Preserve the existing route request/response shape so current UI remains compatible.

- [ ] **Step 5: Run green and regressions**

```bash
go test ./internal/service -run 'TestAssetActionService' -count=1
go test ./internal/handler -run 'Test.*Allocate|Test.*Return' -count=1
go test ./internal/service ./internal/handler -count=1
```

- [ ] **Step 6: Commit**

```bash
git add internal/service/asset_action_service_test.go internal/service/asset_action_service.go internal/service/operation_log_writer.go internal/handler/asset.go
git commit -m "refactor: share asset actions with AI"
```

---

### Task 7: Extract shared workflow approve/reject Domain Service

**Files:**
- Create: `internal/service/workflow_action_service_test.go`
- Create: `internal/service/workflow_action_service.go`
- Modify: `internal/handler/workflow.go`
- Verify existing: `internal/handler/workflow_test.go`

- [ ] **Step 1: Create the failing workflow service test file first**

Create `internal/service/workflow_action_service_test.go` with at least these 12 cases:

1. normal: current handler approves a pending IT workflow step;
2. normal: current handler rejects a pending IT workflow with a non-empty reason;
3. normal: delegated target can handle the delegated step;
4. boundary: admin can satisfy role admission but cannot bypass ended workflow state;
5. boundary: concurrent double handling atomically allows only one transition;
6. boundary: existing handler request/response remains compatible after extraction;
7. error: non-current handler cannot approve;
8. error: reject with blank reason returns validation error;
9. error: ended workflow cannot be handled;
10. error: out-of-scope department/location workflow is forbidden;
11. error: changed current step/resource version returns conflict;
12. error: downstream persistence failure rolls back step, workflow and linked asset state.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestWorkflowActionService' -count=1
```

- [ ] **Step 3: Implement the shared workflow service**

```go
type WorkflowActionInput struct {
	WorkflowID string
	Action     string
	Comment    string
	FormData   model.FormData
}

type WorkflowActionResult struct {
	WorkflowID  string
	DisplayNo   string
	Status      string
	CurrentStep int
	StepID      int64
	OperationLogID int64
}

func (s *WorkflowActionService) Preview(ctx context.Context, actor ActorContext, input WorkflowActionInput) (ActionPreview, error)
func (s *WorkflowActionService) Handle(ctx context.Context, actor ActorContext, input WorkflowActionInput) (WorkflowActionResult, error)
```

Move `WorkflowHandler.HandleStep` authorization and mutation into the service. Preserve delegated assignee, explicit assignee, role, department, location, return, transfer, purchase and other existing business branches. Restrict AI registration later to IT-asset-related workflows, but do not regress the HTTP handler's current broader workflow support. Require a non-empty trimmed `Comment` for `reject`. `Preview` and `Handle` must share one validation function; `Handle` re-runs it inside the transaction using a row lock.

- [ ] **Step 4: Make the handler a thin adapter**

Keep `HandleStepRequest` JSON compatible. Resolve `ActorContext`, call `WorkflowActionService.Handle`, then serialize the existing success/error shape. Do not pass Gin context into the service.

- [ ] **Step 5: Run green and the full workflow package tests**

```bash
go test ./internal/service -run 'TestWorkflowActionService' -count=1
go test ./internal/handler -run 'Test.*Workflow|Test.*Return|Test.*Transfer|Test.*Purchase' -count=1
go test ./internal/handler -count=1
```

- [ ] **Step 6: Commit**

```bash
git add internal/service/workflow_action_service_test.go internal/service/workflow_action_service.go internal/handler/workflow.go
git commit -m "refactor: share workflow actions with AI"
```

---

### Task 8: Implement immutable action proposals and independent confirm/cancel endpoints

**Files:**
- Create: `internal/service/ai_action_proposal_test.go`
- Create: `internal/service/ai_action_proposal.go`
- Create: `internal/handler/chat_actions_test.go`
- Create: `internal/handler/chat_actions.go`
- Modify: `internal/service/ai_action_gateway.go`
- Modify: `internal/router/routes.go`

- [ ] **Step 1: Create service and handler tests before implementation**

Create both test files before editing implementation. Together they must cover at least these 16 cases:

1. normal: return intent preview creates a pending proposal and does not mutate the asset;
2. normal: same user/same chat session confirms once and receives the business result;
3. normal: repeated confirmation of succeeded proposal returns the stored first result;
4. normal: cancellation moves pending proposal to cancelled without business mutation;
5. boundary: proposal default expiry is five minutes;
6. boundary: confirm works while the model client is unavailable;
7. boundary: write switch is checked at both proposal creation and confirmation;
8. boundary: parameters and summary remain byte-for-byte immutable after creation;
9. error: another user cannot confirm or cancel;
10. error: same user from another `X-Chat-Session-ID` cannot confirm;
11. error: expired/cancelled/invalidated proposal returns 410;
12. error: currently executing proposal returns 409;
13. error: resource version/state change invalidates proposal and returns 409;
14. error: role/scope revocation invalidates proposal and returns 403/409 without execution;
15. error: tool disabled, version replaced or approval revoked invalidates proposal;
16. error: confirm/cancel request containing business JSON is rejected with 422.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service ./internal/handler -run 'TestAIActionProposal|TestChatAction' -count=1
```

- [ ] **Step 3: Implement proposal creation and immutable hashing**

```go
type ActionConfirmation struct {
	Type       string         `json:"type"`
	ProposalID string         `json:"proposal_id"`
	Action     string         `json:"action"`
	Title      string         `json:"title"`
	Summary    map[string]any `json:"summary"`
	ExpiresAt  time.Time      `json:"expires_at"`
}

func (s *AIActionProposalService) Prepare(ctx context.Context, actor ActorContext, toolKey string, raw map[string]any) (ActionConfirmation, error)
func (s *AIActionProposalService) Confirm(ctx context.Context, actor ActorContext, proposalID string) (ActionResult, error)
func (s *AIActionProposalService) Cancel(ctx context.Context, actor ActorContext, proposalID string) error
```

`Prepare` must call the matching `Preview*`, normalize parameters, calculate SHA-256 over canonical JSON plus user/session/tool-version/resource-version, use a cryptographically random opaque ID, store the summary, set expiry to five minutes and audit `confirmation_shown_at`. It must register exactly four write implementation keys: `asset.return.request`, `asset.assign`, `workflow.approve`, `workflow.reject`.

`Confirm` must run without any LLM call. In one transaction it must row-lock the proposal, verify actor user/session, status, expiry, global switch, approved active tool version and parameter hash; resolve actor again; call the relevant shared service which revalidates and locks the resource; transition through `executing`; and persist the final snapshot/reference. A succeeded proposal returns its stored result on retries and never invokes the executor twice.

- [ ] **Step 4: Add authenticated routes and stable error mapping**

Add inside the existing authenticated `auth` group:

```go
auth.POST("/api/chat/actions/:proposal_id/confirm", chatHandler.ConfirmAction)
auth.POST("/api/chat/actions/:proposal_id/cancel", chatHandler.CancelAction)
```

Handlers require `X-Chat-Session-ID`, reject non-empty business payloads, resolve the actor from current `user_id`, and map typed errors to 401/403/404/409/410/422/429 without returning internal errors.

- [ ] **Step 5: Run green**

```bash
go test ./internal/service ./internal/handler -run 'TestAIActionProposal|TestChatAction' -count=1
go test ./internal/router ./internal/handler ./internal/service -count=1
```

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai_action_proposal_test.go internal/service/ai_action_proposal.go internal/handler/chat_actions_test.go internal/handler/chat_actions.go internal/service/ai_action_gateway.go internal/router/routes.go
git commit -m "feat: require confirmation for AI writes"
```

---

### Task 9: Unify chat orchestration and the five response types

**Files:**
- Create: `internal/service/ai_orchestrator_test.go`
- Create: `internal/service/ai_orchestrator.go`
- Modify: `internal/service/ai_chat.go`
- Modify: `internal/service/tool_runtime.go`
- Modify: `internal/handler/chat.go`

- [ ] **Step 1: Create the failing orchestrator test file first**

Create `internal/service/ai_orchestrator_test.go` with fake intent/model clients and at least these 13 cases:

1. normal: “我的设备配置” returns `answer` from governed read data;
2. normal: “我什么时候领用的这台设备” uses the confirmed session entity;
3. normal: complete return intent returns `action_confirmation` only;
4. normal: confirmed action response is `action_result` with real result reference;
5. boundary: multiple device candidates return `clarification` with safe choices;
6. boundary: missing write fields return `clarification` and no proposal;
7. boundary: ordinary knowledge answer remains `answer` without a proposal;
8. boundary: SSE final event carries the same structured response as non-streaming Ask;
9. error: forbidden read/write returns stable `error` and no proposal;
10. error: unknown/unapproved tool selected by model is rejected;
11. error: model output containing HTML is never used as confirmation markup;
12. error: public response contains no `prompt_system`, `prompt_user`, `rag_result`, raw `tool_result` or secrets;
13. error: model timeout returns 502/504 semantics without claiming an action succeeded.

- [ ] **Step 2: Run red**

```bash
go test ./internal/service -run 'TestAIOrchestrator|TestChatResponseProtocol' -count=1
```

- [ ] **Step 3: Implement the response union and orchestration flow**

```go
type ChatResponse struct {
	Type         string              `json:"type"`
	Answer       string              `json:"answer,omitempty"`
	Clarification *Clarification     `json:"clarification,omitempty"`
	Confirmation  *ActionConfirmation `json:"confirmation,omitempty"`
	ActionResult  *ActionResult      `json:"action_result,omitempty"`
	Error         *PublicAIError     `json:"error,omitempty"`
	Sources       []SafeSource       `json:"sources,omitempty"`
	QueriedAt     *time.Time         `json:"queried_at,omitempty"`
	SessionID     string             `json:"session_id"`
}

func (o *AIOrchestrator) Ask(ctx context.Context, actor ActorContext, question string) (ChatResponse, error)
```

Flow: load memory, resolve explicit/confirmed entity, discover permission-pruned tools, ask the model for one structured call, validate it, execute reads or prepare writes through the gateway, filter results, compose the response, then save memory with optimistic concurrency. Missing or ambiguous entities/fields return `clarification`; never guess.

Retain RAG only as lower-priority answer context after governed realtime data. Wrap it in untrusted-data delimiters. Do not expose traces or prompts in the public response; server-side audit keeps trace IDs.

- [ ] **Step 4: Adapt Ask and Stream**

Make both handlers use one orchestrator. SSE may stream only safe answer deltas and one final structured event. Remove current final payload fields `tool_result`, `tool_params`, `rag_result`, `prompt_system` and `prompt_user` from `ChatHandler.Stream`; keep diagnostic detail available only through admin audit APIs.

- [ ] **Step 5: Run green**

```bash
go test ./internal/service -run 'TestAIOrchestrator|TestChatResponseProtocol' -count=1
go test ./internal/service ./internal/handler -count=1
```

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai_orchestrator_test.go internal/service/ai_orchestrator.go internal/service/ai_chat.go internal/service/tool_runtime.go internal/handler/chat.go
git commit -m "feat: add safe AI chat response protocol"
```

---

### Task 10: Build the fixed user confirmation modal

**Files:**
- Create: `scripts/chat-action-confirmation.test.mjs`
- Create: `web/static/js/chat-action-confirmation.js`
- Modify: `web/static/js/chat-popup.js`
- Modify: `web/templates/partials/_chat_popup.html`
- Modify: `web/templates/partials/_nav.html`
- Modify: `package.json`

- [ ] **Step 1: Re-read the popup markup and script order before editing**

Run `sed -n '1,180p' web/templates/partials/_chat_popup.html` and `sed -n '125,150p' web/templates/partials/_nav.html`. The new fixed modal belongs in `_chat_popup.html`; load `chat-action-confirmation.js` immediately before `chat-popup.js` in `_nav.html`.

- [ ] **Step 2: Create the failing Node test first**

Create `scripts/chat-action-confirmation.test.mjs` using `node:test`, `assert`, and a small fake DOM/fetch adapter. Cover at least these 12 cases:

1. normal: `action_confirmation` opens the fixed modal with title and safe summary;
2. normal: confirm posts to the proposal confirm route with CSRF and chat-session header;
3. normal: cancel posts to the cancel route and closes the modal;
4. boundary: long asset/user/location values wrap without changing control dimensions;
5. boundary: second click while pending does not issue a second request;
6. boundary: success replaces the confirmation message with an action result;
7. boundary: 409 closes stale confirmation and prompts refresh;
8. error: 403 renders permission change without retrying;
9. error: 410 renders expired/cancelled state;
10. error: network failure restores controls for retry and never claims success;
11. error: server summary containing `<script>` is rendered with `textContent` and never executed;
12. error: unknown response type falls back to a safe generic error.

- [ ] **Step 3: Run red**

```bash
node --test scripts/chat-action-confirmation.test.mjs
```

- [ ] **Step 4: Implement a fixed component and integrate response handling**

Expose a testable browser namespace:

```js
globalThis.ITAssetAIAction = {
  createController({ fetchImpl, getCSRFToken, getSessionID, renderModal, closeModal, renderResult }),
  normalizeConfirmation(response),
  formatPublicError(status, payload),
};
```

The template supplies one accessible modal with `role="dialog"`, `aria-modal="true"`, an action-specific icon/title, non-editable definition-list summary, Cancel and Confirm buttons, busy state, and error area. Render all server values through DOM `textContent`; never assign model/server strings to `innerHTML`. Lock modal controls while the request is in flight and return focus to the originating message afterward.

Update `chat-popup.js` to route `answer`, `clarification`, `action_confirmation`, `action_result`, and `error` to dedicated renderers. Preserve current session selection and pass it only through `X-Chat-Session-ID` for confirm/cancel.

Change the package test script to run every `scripts/*.test.mjs` before the existing syntax scan:

```json
"test": "node --test scripts/*.test.mjs && node scripts/check-js-syntax.mjs"
```

- [ ] **Step 5: Run green and visually verify**

```bash
node --test scripts/chat-action-confirmation.test.mjs
npm test
```

Start the app with `go run .`, open `http://localhost:8888/` after signing in, and verify the chat popup at desktop and mobile widths: no text overlap, the underlying page does not shift, keyboard focus remains inside the modal, Escape only cancels, and repeated Confirm cannot double-submit.

- [ ] **Step 6: Commit**

```bash
git add scripts/chat-action-confirmation.test.mjs web/static/js/chat-action-confirmation.js web/static/js/chat-popup.js web/templates/partials/_chat_popup.html web/templates/partials/_nav.html package.json
git commit -m "feat: add AI action confirmation modal"
```

---

### Task 11: Add admin tool review, kill switches, and AI audit UI

**Files:**
- Create: `internal/handler/admin_ai_governance_test.go`
- Create: `scripts/admin-ai-governance.test.mjs`
- Create: `internal/handler/admin_ai_governance.go`
- Modify: `internal/handler/admin_tool_definitions.go`
- Modify: `internal/router/routes.go`
- Modify: `web/templates/admin/knowledge_base.html`
- Modify: `web/static/js/admin-knowledge-base.js`

- [ ] **Step 1: Create the failing backend and frontend tests first**

Create `internal/handler/admin_ai_governance_test.go` with at least these 13 cases:

1. normal: admin creates a pending tool version for a known logical tool;
2. normal: admin approves a reviewed version and activates it;
3. normal: admin rejects a version with a reason;
4. normal: admin lists sanitized AI audit rows using supported filters;
5. boundary: editing an approved tool creates a new pending version and preserves the old active version;
6. boundary: single-tool kill switch immediately removes it from discovery;
7. boundary: global write switch defaults false and can be changed only by admin;
8. error: non-admin cannot access any governance endpoint;
9. error: arbitrary endpoint/URL or unknown `implementation_key` is rejected;
10. error: write version without confirmation is rejected;
11. error: approval of a version that fails policy validation is rejected;
12. error: AI audit update/delete endpoints do not exist;
13. error: legacy DeleteToolDefinition cannot delete a logical tool with audit/proposal references and must disable it instead.

Before any admin JavaScript/template edit, also create `scripts/admin-ai-governance.test.mjs` with at least these 8 cases: render approved and pending versions; approve posts to the exact route; reject requires a reason; enable/disable uses separate commands; write toggle reflects the server value; arbitrary endpoint fields are absent; audit filters are encoded; all server strings are rendered without HTML execution.

- [ ] **Step 2: Run red**

```bash
go test ./internal/handler -run 'TestAdminAIToolGovernance|TestAdminAIToolAudit' -count=1
node --test scripts/admin-ai-governance.test.mjs
```

- [ ] **Step 3: Add explicit admin APIs**

Add under the existing admin group:

```go
admin.GET("/admin/api/ai-tools", adminHandler.ListAITools)
admin.POST("/admin/api/ai-tools/:id/versions", adminHandler.CreateAIToolVersion)
admin.POST("/admin/api/ai-tool-versions/:id/approve", adminHandler.ApproveAIToolVersion)
admin.POST("/admin/api/ai-tool-versions/:id/reject", adminHandler.RejectAIToolVersion)
admin.POST("/admin/api/ai-tools/:id/enable", adminHandler.EnableAITool)
admin.POST("/admin/api/ai-tools/:id/disable", adminHandler.DisableAITool)
admin.GET("/admin/api/ai-tool-settings", adminHandler.GetAIToolSettings)
admin.PUT("/admin/api/ai-tool-settings", adminHandler.UpdateAIToolSettings)
admin.GET("/admin/api/ai-tool-audits", adminHandler.ListAIToolAudits)
```

There is intentionally no audit mutation endpoint. Validate `implementation_key` against the compiled registry before saving/reviewing. Store `ai.tools.read_enabled` and `ai.tools.write_enabled` in existing settings, both safely readable at execution time; write defaults false.

- [ ] **Step 4: Replace free-form endpoint editing with governed review UI**

On `/admin/knowledge-base` Tools tab, show logical key, active/pending version, implementation mapping, operation type, risk, required permission, input schema, parameter policy, output allowlist, confirmation requirement, reviewer/time and status. Use status filters and explicit Approve, Reject, Enable/Disable icon buttons with tooltips. Add a visible global write toggle and a separate Audit subview with user/tool/action/resource/result/time filters.

Do not offer an arbitrary endpoint, HTTP method or Header field for executable AI tools. Existing legacy fields may be shown read-only under “旧工具信息” until migrated.

- [ ] **Step 5: Run green and UI checks**

```bash
go test ./internal/handler -run 'TestAdminAIToolGovernance|TestAdminAIToolAudit' -count=1
node --test scripts/admin-ai-governance.test.mjs
npm test
go test ./internal/router ./internal/handler -count=1
```

Verify the page at desktop/mobile widths: no nested cards, no text overlap, schemas scroll inside stable panels, status is scannable without relying only on color, and destructive controls require confirmation.

- [ ] **Step 6: Commit**

```bash
git add internal/handler/admin_ai_governance_test.go scripts/admin-ai-governance.test.mjs internal/handler/admin_ai_governance.go internal/handler/admin_tool_definitions.go internal/router/routes.go web/templates/admin/knowledge_base.html web/static/js/admin-knowledge-base.js
git commit -m "feat: add AI tool review and audit controls"
```

---

### Task 12: Add end-to-end security regression coverage and release gates

**Files:**
- Create: `internal/handler/ai_assistant_integration_test.go`
- Modify only if a new test proves a remaining defect: files from Tasks 1-11
- Verify: `scripts/chat-action-confirmation.test.mjs`

- [ ] **Step 1: Create the integration test file before any final fixes**

Create `internal/handler/ai_assistant_integration_test.go` with one table-driven test containing all 24 approved scenarios:

1. user queries own device configuration;
2. user queries when they received the selected device;
3. ordinary user cannot query another user's device;
4. management role sees only authorized department/location;
5. write intent creates a proposal without business mutation;
6. original user/original session confirms exactly once;
7. another user or another chat session cannot confirm;
8. expired, cancelled or invalidated proposal cannot confirm;
9. resource state change produces conflict;
10. repeat click produces one business write;
11. unreviewed, old-version and disabled tools cannot execute;
12. forged user/role/department/location parameters do not broaden access;
13. non-current handler cannot approve;
14. reject without reason fails validation;
15. multiple candidate devices produce clarification;
16. compressed context retains confirmed device;
17. new chat does not inherit old entity;
18. permission revocation invalidates old context/proposal;
19. modal cancellation produces no business change;
20. read call never creates confirmation proposal;
21. output allowlist removes unapproved fields;
22. global write switch blocks all proposal execution;
23. concurrent memory update does not overwrite newer state;
24. existing valid proposal confirms while model is unavailable.

Add three more protocol checks so this final batch still independently contains normal, boundary and error coverage: SSE/non-SSE response parity, 64-bit IDs remain strings, and no public prompt/RAG/tool internals.

- [ ] **Step 2: Run red**

```bash
go test ./internal/handler -run 'TestAIAssistantIntegration' -count=1
```

If every case passes immediately, stop and strengthen the assertions to exercise real handlers, database rows, registry and fake model boundaries rather than only helper functions.

- [ ] **Step 3: Make only test-proven final fixes**

Fix one failing scenario at a time. After each fix, rerun the named failing subtest. Do not add new first-version tools or features during this task.

- [ ] **Step 4: Run all blocking gates**

```bash
go test ./internal/handler -run 'TestAIAssistantIntegration' -count=1
go test ./...
npm test
git diff --check
```

Also run these negative scans:

```bash
rg -n '尝试内置执行|asset_detail\(direct\)|不再叠加权限过滤' internal/service
rg -n 'prompt_system|prompt_user|rag_result|tool_result' internal/handler/chat.go web/static/js/chat-popup.js
```

The first scan must have no matches. The second may match internal parsing only if the values are never included in public responses; otherwise remove the exposure.

- [ ] **Step 5: Perform final browser verification**

With the local server running, exercise these real workflows using test users with different roles:

- employee asks for own configuration and receive time;
- employee starts and cancels return, then starts and confirms return;
- scoped manager attempts in-scope and out-of-scope assignment;
- workflow handler approves and rejects through confirmation;
- admin disables a tool and the next chat request stops discovering it;
- admin closes the global write switch while a proposal is open and confirmation is blocked.

Capture the final desktop and mobile states for review, and check the browser console/network panel for duplicate confirmation calls or leaked internal fields.

- [ ] **Step 6: Commit and report evidence**

```bash
git add internal/handler/ai_assistant_integration_test.go
git add internal/service/ai_orchestrator.go internal/service/ai_action_proposal.go internal/service/ai_session_memory.go internal/service/ai_action_gateway.go internal/service/asset_action_service.go internal/service/workflow_action_service.go internal/handler/chat.go internal/handler/chat_actions.go web/static/js/chat-popup.js web/static/js/chat-action-confirmation.js
git commit -m "test: cover governed AI assistant workflows"
```

The completion response must include:

- actual paths of every new test file;
- exact red and green commands used;
- key red failure lines for each task;
- key green lines, including the final `go test ./...` and `npm test` results;
- the local URL used for browser verification;
- any write tools left pending review or kept disabled by the global switch.

## Spec Coverage Matrix

| Approved design area | Implemented and proved in |
|---|---|
| Mandatory registry, version review, static implementation map, emergency disable | Tasks 1, 4, 11, 12 |
| Current-user roles, department/location scopes, no impersonation | Tasks 2, 3, 4, 12 |
| Own devices, configuration, receive time, personal flow history | Tasks 3, 4, 9, 12 |
| Scoped devices, assignable users/departments/locations, current pending workflows | Tasks 3, 4, 9, 12 |
| Return, single-device assignment, approve and reject shared with existing UI | Tasks 6, 7, 8, 12 |
| Immutable proposal, five-minute expiry, same-user/session confirm, idempotency | Tasks 8, 10, 12 |
| Recent 8 rounds, structured entity memory, 70% compression, optimistic concurrency | Tasks 5, 9, 12 |
| Five response types and no prompt/RAG/raw-tool leakage | Tasks 9, 10, 12 |
| AI audit linked to business operation logs | Tasks 4, 6, 7, 8, 11, 12 |
| Global write default off and runtime revalidation | Tasks 4, 8, 11, 12 |
| All 24 core scenarios, Go/Node suites and browser verification | Task 12 |

## Completion Definition

The implementation is complete only when all 12 tasks are committed, all scoped and full tests are green, the 24 approved integration scenarios pass, the negative scans show no legacy execution bypass, browser verification confirms the fixed modal/admin UI, and the default deployment still has AI writes globally disabled until an administrator explicitly reviews tools and opens the switch.
