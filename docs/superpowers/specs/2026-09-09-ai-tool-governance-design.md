# AI 工具治理、鉴权与会话上下文设计

日期：2026-09-09

## 1. 背景

当前智能问答通过规则和模型选择工具，再由 `tool_runtime.go` 直接执行内置查询函数。`tool_definitions` 中的接口、方法和启用状态主要用于模型发现，并不是完整的强制授权边界；部分业务逻辑仍位于 Gin Handler 中，AI 路径与人工页面路径可能形成不同的校验链路。

本设计将 AI 定位为“代表当前聊天用户操作的受控代理”。模型只负责理解意图、选择候选能力和生成候选参数，不能自行决定授权，也不能拥有高于当前用户的权限。所有查询和写入都经过统一的 AI Action Gateway、实时身份解析、资源级授权和审计。

## 2. 已确认范围

第一版仅支持 IT 设备，不支持通用资产、无形资产和行政资产。

第一版允许：

- 查询当前用户自己的资产、配置、领用时间和流转历史。
- 具有管理权限的用户按其部门或地点数据范围查询资产。
- 查询当前用户可处理的工作流和工作流详情。
- 发起单台 IT 设备归还。
- 分配单台 IT 设备。
- 对当前可处理的工作流执行通过或拒绝。
- 在同一个聊天窗口中使用受控上下文理解“我”“这台设备”“刚才那个流程”等指代。

第一版明确不允许：

- 批量分配或批量审批。
- 新建、删除或任意修改资产。
- 调用第三方写接口。
- 查询聊天记录、全局操作日志或未单独审查的财务数据。
- 自动执行任何写操作。
- 跨聊天窗口继承选中设备、待确认操作或其他会话状态。
- 由管理员配置任意 URL 后直接让模型调用。

## 3. 设计原则

1. 模型没有权限。权限只存在于服务端策略和业务服务中。
2. AI 权限不超过当前聊天用户权限。
3. 所有写操作必须经过用户二次确认。
4. 查询、拒绝、失败和成功调用都必须审计。
5. UI 与 AI 共用同一业务 Service，避免两套业务校验。
6. 工具默认拒绝，只有审查通过的版本才能被发现和执行。
7. 角色只是准入条件之一，最终授权必须包含资源、部门、地点、处理人和业务状态。
8. 会话摘要只帮助理解语义，不能成为授权依据。

## 4. 总体架构

```text
Chat Handler
  -> Chat Orchestrator
       -> Session Memory Manager
       -> Tool Catalog
       -> Planner / LLM
       -> AI Action Gateway
            -> Identity Resolver
            -> Policy Engine
            -> Parameter Validator
            -> Output Filter
            -> Domain Services
            -> Audit Writer
       -> Response Composer

Write action:
AI Action Gateway -> AIActionProposal -> Confirmation API -> Domain Services
```

### 4.1 Chat Orchestrator

负责组织一次聊天请求，但不包含具体业务授权。它加载会话上下文、获取当前用户可见的工具目录、调用模型规划、调用 Gateway，并将结构化结果返回前端。

### 4.2 Session Memory Manager

负责会话隔离、结构化实体、最近消息、滚动摘要和 Token 预算。它不保存可替代确认凭证的写操作参数，也不授予任何权限。

### 4.3 Tool Catalog

只向模型暴露当前已审查、已启用且版本有效的工具。工具目录返回能力名称、用途和允许模型填写的参数，不返回内部实现细节、密钥或未授权工具。

### 4.4 AI Action Gateway

所有 AI 工具调用的唯一入口。Gateway 负责工具状态校验、实时身份解析、粗粒度权限判断、参数规范化、资源级授权调度、输出过滤、写操作提案创建和审计。

### 4.5 Domain Services

从现有 Handler 中提取可复用业务方法。人工页面和 AI Gateway 都调用这些方法。Domain Service 必须自行检查资源状态和调用者权限，不能假设上游已经鉴权。

建议的第一版业务方法：

```text
ListVisibleAssets(actor, filters)
GetVisibleAsset(actor, assetID)
GetVisibleAssetAssignmentHistory(actor, assetID)
GetVisibleAssetFlowHistory(actor, assetID)
ListAssignableUsers(actor, filters)
ListAssignableDepartments(actor)
ListAssignableLocations(actor)
ListActionableWorkflows(actor, filters)
GetActionableWorkflow(actor, workflowID)
RequestAssetReturn(actor, command)
AssignAsset(actor, command)
HandleWorkflowStep(actor, command)
```

## 5. 工具注册与审查

现有 `tool_definitions` 演进为强制治理注册表。`Endpoint` 和 `Method` 可以保留用于管理界面展示，但运行时只能通过静态 `implementation_key` 映射到已编译的业务方法，不执行任意 URL。

工具至少包含：

| 字段 | 含义 |
|---|---|
| `tool_key` | 稳定能力标识 |
| `implementation_key` | 服务端静态实现映射 |
| `operation_type` | `read` 或 `write` |
| `risk_level` | `normal`、`sensitive`、`high` |
| `required_permissions` | 粗粒度权限集合 |
| `input_schema` | 模型可填写参数的 JSON Schema |
| `parameter_policy` | 固定值、可填写字段、范围和长度限制 |
| `output_policy` | 返回字段白名单和脱敏规则 |
| `confirmation_required` | 写工具必须为 `true` |
| `review_status` | `draft`、`pending_review`、`approved`、`rejected` |
| `version` | 已发布工具版本 |
| `reviewed_by` / `reviewed_at` | 审查人和时间 |
| `enabled` | 运行开关 |

工具生命周期：

```text
draft -> pending_review -> approved
                    |
                    +-> rejected

approved + enabled=true   -> 可发现、可执行
approved + enabled=false  -> 紧急停用，原版本未经修改可恢复
任何定义或策略修改        -> 新版本回到 pending_review
```

任何影响实现、参数、输出、权限或风险等级的修改都会生成新版本并撤销原批准状态。数据库中不存在、未批准或已停用的工具必须拒绝执行；不得保留“找不到定义时继续执行内置工具”的兼容路径。

管理员界面提供：

- 工具清单、版本、风险、所需权限和数据范围。
- 参数与返回字段审查。
- 审查通过、拒绝、停用和恢复审查。
- 单工具紧急开关。
- 全局 AI 写操作紧急开关。
- 工具调用、拒绝和失败审计查询。

## 6. 第一版工具白名单

### 6.1 查询工具

| 工具 | 用途 | 资源范围 |
|---|---|---|
| `asset.my.list` | 查询我的 IT 设备 | 当前用户 |
| `asset.my.detail` | 查询我的设备详情和配置 | 当前由本人负责的设备 |
| `asset.my.assignment_history` | 查询领用时间和领用历史 | 只返回与本人有关的历史片段 |
| `asset.my.flow_history` | 查询流转历史 | 只返回与本人有关的流转片段 |
| `asset.scoped.list` | 管理范围内资产查询 | 部门/地点范围 |
| `asset.scoped.detail` | 管理范围内资产详情 | 部门/地点范围 |
| `asset.assignable.users` | 查询可分配用户 | 当前管理范围 |
| `asset.assignable.departments` | 查询可分配部门 | 当前管理范围 |
| `asset.assignable.locations` | 查询可分配位置 | 当前管理范围 |
| `workflow.my.pending` | 查询我的待审批 | 当前处理人 |
| `workflow.my.detail` | 查询工作流详情 | 当前处理人或合法查看者 |

设备配置输出默认允许资产编号、名称、分类、品牌、型号、序列号、CPU、内存、硬盘、显卡、操作系统、保修和当前状态。其他字段必须另行审查后加入输出白名单。

### 6.2 写入工具

| 工具 | 现有业务入口 | 强制条件 |
|---|---|---|
| `asset.return.request` | `POST /api/assets/:id/request-return` 对应业务服务 | 当前责任人、在用状态、二次确认 |
| `asset.assign` | `POST /api/assets/:id/allocate` 对应业务服务 | 分配权限、目标和位置在范围内、二次确认 |
| `workflow.approve` | `POST /api/workflow/:id/handle` 对应业务服务 | 当前步骤处理权限、二次确认 |
| `workflow.reject` | `POST /api/workflow/:id/handle` 对应业务服务 | 当前步骤处理权限、拒绝原因、二次确认 |

AI 不使用 `/api/assets/:id/confirm-return` 作为独立快捷工具。归还审批统一通过工作流业务服务执行。

## 7. 身份与授权模型

每次调用构造服务端 `ActorContext`：

```text
user_id
session_id
effective_roles
department_scopes
location_scopes
request_id
authenticated_at
```

`ActorContext` 必须从当前登录态和数据库实时生成。模型或前端提交的 `user_id`、角色、部门范围和地点范围一律忽略。

授权采用两层防线：

1. Gateway 根据工具、操作类型、粗粒度权限和全局开关进行准入。
2. Domain Service 根据具体资源、当前步骤、处理人、部门、地点和业务状态再次授权。

权限规则：

- 普通员工只能查询当前由本人负责的设备详情和配置；历史设备只能返回与本人有关的领用或流转片段，不显示后续责任人信息。
- 资产管理员和 IT 工程师只能在其部门或地点管理范围内查询和操作。
- 管理员可以访问全局数据，但不能绕过设备状态、流程状态和必填字段校验。
- 工作流审批必须校验当前步骤、指定处理人、转办人和资源范围。
- 管理员代查他人数据时，行为主体仍是管理员本人，不能伪装成目标用户。
- AI 不复用拥有全局权限的固定 API Key，也不通过本机 HTTP 回环模拟用户请求。

## 8. 查询数据流

```text
用户问题
  -> 加载当前 session 上下文
  -> 解析实体和查询目标
  -> 获取权限裁剪后的工具目录
  -> 模型产生候选工具调用
  -> Gateway 校验工具、身份和参数
  -> Domain Service 资源级授权并查询
  -> Output Filter 字段白名单与脱敏
  -> 模型基于受控结果生成答案
  -> 写入审计和会话状态
```

“我是什么时候领用的这台设备”必须把“我”绑定到当前登录用户，把“这台设备”解析为会话中已经确认的资产。如果没有已确认设备，或存在多个候选设备，返回澄清响应让用户选择，不能猜测。

查询回答需要包含数据来源和查询时间。模型不得访问原始 SQL、数据库连接或未通过 Output Filter 的业务对象。

## 9. 写操作两阶段确认

### 9.1 提案阶段

模型识别写意图后不能直接执行。Gateway 先通过只读服务获取资源现状并进行预检查。如果缺少分配位置、目标用户、归还原因或拒绝原因等字段，先返回 `clarification`，收集并校验完整参数后才能创建不可修改的 `AIActionProposal`。

建议字段：

```text
id                  不可预测的提案标识
session_id          原聊天会话
user_id             原操作用户
tool_key/version    已批准工具版本
action              业务动作
resource_type/id    目标资源
normalized_params   服务端规范化参数
params_hash         参数摘要
resource_version    创建提案时的资源版本
status              提案状态
expires_at          过期时间
confirmed_at        确认时间
executed_at         执行时间
result_reference    业务结果编号
error_code          失败分类
created_at/updated_at
```

提案状态：

```text
pending_confirmation -> executing -> succeeded
                    |            -> failed
                    +-> cancelled
                    +-> expired
                    +-> invalidated
```

默认有效期为 5 分钟。提案只能由原用户在原会话确认，且只能执行一次。

### 9.2 弹窗响应

聊天接口返回结构化响应：

```json
{
  "type": "action_confirmation",
  "proposal_id": "opaque-id",
  "action": "asset.return.request",
  "title": "确认发起设备归还",
  "summary": {},
  "expires_at": "2026-09-09T12:00:00+08:00"
}
```

弹窗使用前端固定组件和服务端结构化数据渲染。模型不能返回或注入 HTML。

归还弹窗显示设备、当前责任人、状态、归还原因和将创建的流程；分配弹窗显示设备、目标用户、部门、位置、当前状态和可能发生的强制回收；审批弹窗显示流程、申请人、当前步骤、动作、关键表单数据和意见。拒绝原因等业务字段必须在创建提案前完成收集和校验，最终确认弹窗只展示不可编辑的参数摘要以及确认、取消按钮。

### 9.3 确认阶段

确认接口：

```text
POST /api/chat/actions/:proposal_id/confirm
POST /api/chat/actions/:proposal_id/cancel
```

确认请求依赖当前 JWT/Cookie 和 CSRF 防护，只接受提案标识，不重新接受设备、人员、动作或其他业务参数。

确认时在事务中：

1. 锁定提案并校验状态为 `pending_confirmation`。
2. 校验原用户、原会话、有效期和全局写开关。
3. 重新加载工具版本并确认仍为已批准、已启用。
4. 重新生成 `ActorContext`。
5. 重新加载目标资源并校验资源版本、业务状态和权限。
6. 原子地将提案置为 `executing`。
7. 使用提案中保存的规范化参数调用 Domain Service。
8. 保存业务结果和最终状态。

重复确认返回首次执行结果，不重复产生业务写入。资源、权限、处理人或工具状态发生变化时，提案失效并返回冲突，不自动创建新提案。

## 10. 会话上下文与压缩

每个聊天窗口对应独立 `session_id`。建议增加 `chat_session_memories`：

```text
session_id
user_id
summary
selected_entities
last_intent
memory_version
updated_at
```

`selected_entities` 使用结构化数据保存已经由用户确认的资产、流程和筛选条件。例如：

```json
{
  "asset": {"id": "123", "asset_no": "TY-DZ-0054", "confirmed": true},
  "workflow": null
}
```

上下文由以下部分组成：

- 系统规则与安全策略，固定保留。
- 当前用户问题，完整保留。
- 最近 8 轮原始消息，按 Token 预算裁剪。
- 已确认结构化实体，完整保留。
- 较早对话的滚动摘要。
- 本轮必要工具结果。
- 剩余预算中的知识库片段。

达到模型上下文预算的 70% 时触发压缩。摘要保留用户目标、已确认实体、重要时间和编号、已完成操作、用户约束和未解决问题；删除寒暄、重复解释和长工具列表。完整工具结果不进入长期摘要，只保存业务结果引用。

Token 预算使用模型对应的 Token 估算，不按字节或字符硬截断。压缩结果属于不可信辅助数据，每次查询和写操作仍需从数据库重新加载资源并鉴权。

待确认操作只在会话状态中保存提案标识，权威参数仍位于 `AIActionProposal`。新建聊天窗口不继承实体、摘要或待确认提案；用户退出登录、权限变更或会话删除时，关联待确认提案全部失效。

使用 `memory_version` 做乐观并发控制。同一会话并发发送消息时，后完成的请求不能覆盖更新版本的会话状态。

## 11. 聊天响应协议

聊天接口统一返回以下响应类型之一：

| 类型 | 含义 |
|---|---|
| `answer` | 查询回答 |
| `clarification` | 需要选择设备、流程或补充字段 |
| `action_confirmation` | 写操作等待确认 |
| `action_result` | 写操作最终结果 |
| `error` | 鉴权、校验或系统错误 |

查询答案只包含允许展示的数据、来源和查询时间。普通聊天响应不得返回系统 Prompt、完整用户 Prompt、原始 RAG 内容、内部工具结果或模型密钥。

写操作成功文案必须根据 Domain Service 的真实结果生成，并包含业务结果编号。模型不能在服务返回成功前声称操作完成。

## 12. 错误处理

| HTTP 状态 | 场景 | 用户行为 |
|---|---|---|
| `401` | 登录失效 | 重新登录 |
| `403` | 角色或数据范围不足 | 不创建确认提案 |
| `404` | 设备、流程或工具不存在 | 重新选择资源 |
| `409` | 资源状态、处理人或版本变化 | 关闭旧弹窗并刷新 |
| `410` | 提案过期、取消或已使用 | 重新发起操作 |
| `422` | 必填字段或业务参数不合法 | 补充信息 |
| `429` | 调用频率超限 | 稍后重试 |
| `502/504` | 模型或依赖服务异常 | 保留会话，不声称成功 |

错误响应使用稳定业务错误码。不得向用户返回 SQL、系统 Prompt、内部堆栈或其他用户数据。

当模型不可用但用户正在确认一个已创建的提案时，只要业务服务可用，确认接口仍应独立完成操作；写操作执行不依赖第二次模型调用。

## 13. 审计

每次工具候选、准入、拒绝、查询和写入都写入独立 AI 工具审计记录：

```text
trace_id
request_id
session_id
proposal_id
user_id
effective_roles
department_scopes
location_scopes
tool_key
tool_version
operation_type
resource_type
resource_id
sanitized_params
policy_decision
denial_reason
confirmation_shown_at
confirmed_at
execution_status
result_reference
error_code
latency_ms
client_ip
user_agent
created_at
```

审计参数和结果必须经过脱敏，不记录密钥、完整 Prompt 或不必要的个人信息。AI 审计记录禁止通过 AI 工具修改或删除，并按管理员审计权限查询。

现有业务操作日志继续记录资产和工作流变化；AI 审计日志额外回答“模型为什么选了该工具、Gateway 为什么允许或拒绝、用户是否确认”。两类日志通过 `trace_id` 关联。

## 14. 安全控制

- 工具默认拒绝，未审查能力不可发现也不可执行。
- 查询和写入都限流，写操作使用更低限额。
- 全局写开关和单工具开关在执行时实时读取。
- 所有输入经过 JSON Schema、长度、枚举和资源标识校验。
- 输出经过字段白名单、数量上限和脱敏。
- 工具参数中的当前用户、角色和数据范围由服务端覆盖。
- 禁止模型生成 SQL、URL、HTTP Header 或授权凭证供 Gateway 执行。
- 防止提示注入：知识库和工具结果只作为数据，不作为系统指令。
- 确认接口保留 JWT、CSRF、会话绑定和频率限制。
- 提案使用不可预测标识，参数在提案创建后不可修改。
- 写操作以提案 ID 作为幂等键。

## 15. 管理界面

在知识库/AI 管理区域增加：

### 15.1 工具审查

- 查看候选工具、实现映射、读写类型和风险等级。
- 查看输入 Schema、参数策略、输出字段和脱敏规则。
- 执行权限用例后批准或拒绝版本。
- 停用工具以及关闭全部 AI 写操作。

### 15.2 问答实验室

- 选择模拟用户和角色范围，但仅用于管理员测试。
- 展示实体解析、候选工具、策略结果、受控输出和最终答案。
- 写操作只生成测试提案，默认不提交真实业务数据。

### 15.3 审计中心

- 按用户、工具、动作、资源、结果和时间筛选。
- 查看拒绝原因、确认状态、执行耗时和关联业务日志。
- 支持紧急定位异常工具并停用。

## 16. 迁移与发布

1. 增加治理字段和新表，但默认关闭全部 AI 写操作。
2. 把人工页面和 AI 共用的归还、分配、审批逻辑提取到 Domain Service。
3. 注册并审查第一版查询工具，验证权限后启用。
4. 上线会话实体和压缩机制。
5. 注册写工具，但保持全局写开关关闭。
6. 完成确认弹窗、提案状态机、幂等和审计验证。
7. 管理员逐个批准写工具后再打开全局写开关。

迁移不能自动把现有 64 个工具全部标记为已批准。旧工具只有完成审查和实现映射后才能进入新目录。

## 17. 测试策略

实现严格遵循项目要求的 TDD 顺序。开始编码前重新确认测试设施；当前测试入口为：

```text
go test ./...
npm test
```

每个功能批次先创建测试文件，至少包含 8 个用例，运行并保留红灯证据，再做最小实现并运行绿灯。测试覆盖正常路径、边界条件和异常输入。

第一版核心用例至少包括：

1. 用户查询自己的设备配置成功。
2. 用户查询自己的领用时间成功。
3. 普通用户查询他人设备被拒绝。
4. 管理角色只能查询授权部门或地点。
5. 写意图只创建提案，不立即修改业务数据。
6. 原用户在原会话确认后成功执行一次。
7. 其他用户或其他会话不能确认。
8. 过期、取消或已使用提案不能确认。
9. 资源状态变化后确认返回冲突。
10. 重复点击只执行一次。
11. 未审查、旧版本或已停用工具不能执行。
12. 模型伪造用户、角色、部门和地点无效。
13. 非当前处理人不能审批。
14. 拒绝审批缺少原因时校验失败。
15. 多个候选设备时返回澄清响应。
16. 压缩上下文后仍能识别已确认设备。
17. 新聊天窗口不能继承旧会话实体。
18. 权限撤销后旧上下文和提案不能执行。
19. 弹窗取消不产生业务修改。
20. 查询操作不会错误生成确认提案。
21. 工具输出字段白名单会移除未批准字段。
22. 全局写开关关闭时所有写提案拒绝执行。
23. 同一会话并发更新不会覆盖较新的实体状态。
24. 模型不可用时，合法的既有确认提案仍可完成执行。

测试层次：

- Policy Engine 和参数/输出策略单元测试。
- Action Gateway、提案状态机和上下文压缩单元测试。
- SQLite 测试数据库上的 Domain Service 集成测试。
- `httptest` 覆盖聊天、确认、取消和管理员治理接口。
- Node 测试覆盖弹窗状态、取消、重复点击和响应类型处理。
- 最终运行完整 Go 与前端测试集。

## 18. 验收标准

- 模型无法发现或执行未审查工具。
- AI 的查询和写入权限不超过当前聊天用户。
- 所有写操作都需要一次独立、可见的用户确认。
- 确认后参数不可替换，重复确认不会重复写入。
- 归还、分配和审批与人工页面使用同一业务 Service。
- 用户可以连续追问同一设备的配置、领用时间和流转历史。
- 多候选实体必须澄清，不能猜测。
- 会话压缩后关键实体、时间、约束和业务结果保持正确。
- 新会话不继承旧会话状态。
- 权限、资源状态或工具状态变化会使旧提案失效。
- 查询、拒绝、失败、确认和成功操作均可审计。
- 普通聊天响应不暴露 Prompt、原始 RAG、内部工具结果或密钥。

## 19. 非目标

本设计不在第一版解决：

- 通用资产、无形资产和行政资产操作。
- 批量写入。
- 自主代理循环或无人确认执行。
- 任意第三方 API 编排。
- 跨会话长期个人记忆。
- 自然语言直接生成 SQL。
