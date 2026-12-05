 # ITAssetPro（IT资产管理与流程协同平台）
 ces1
 ITAssetPro 是一套面向企业 IT/行政/财务协同的资产管理系统，覆盖“台账可视化、采购入库流程、领用/归还闭环、维修/扩容工单、审计留痕、待办提醒”，并提供企业微信组织与成员同步能力，帮助团队把设备从“表格管理”升级为“流程化、可追踪、可审计”的资产运营。
 
 ---
 
 ## 适用场景
 
 - **资产台账统一**：集中管理笔记本/台式机/显示器/服务器等资产，支持资产状态与责任归属。
 - **采购入库跨角色协同**：采购发起 → 资产管理员接收 → IT 分配 → 财务建卡，流程可追踪。
 - **领用/归还闭环**：分配、待确认领用、申请归还、确认归还，状态与流转记录自动沉淀。
 - **维修/扩容工单**：员工发起申请，资产管理员/IT 工程师处理，支持更新设备规格并同步到资产档案。
 - **运营与审计**：操作日志、流程记录、流转记录、通知记录，满足内部审计与追责需求。
 
 ---
 
 ## 核心亮点（产品视角）
 
 - **角色驱动的协同流程**
   - 采购入库 4 步闭环（采购 / 资产管理员 / IT 工程师 / 财务）。
   - 角色待办列表、已处理/已完成追踪。
 
- **资产“全生命周期”记录**
  - 资产状态：闲置、待接受、在用、维修中、待归还确认、已报废。
 
 ---
 
## 功能清单
 
### 1) 资产管理
 
- 资产列表与筛选（类别/状态/关键词）
- Step4：财务建卡（财务）
- 支持：待办列表、流程详情、步骤处理记录、完成通知

### 2) 通用资产管理（低值易耗）

- 物料台账：分类/品牌/型号/单位/启用状态
- 库存管理：手动调整库存、显示低库存提示
- 领用/退回：提交申请 → 流程审批 → 自动扣减/回补库存
- 可查询个人名下的通用资产占用

主要接口（需登录）：
- `GET /api/general-items` 通用资产列表
- `POST /api/general-items` 新增物料（管理员）
- `PUT /api/general-items/:id` 更新物料（管理员）
- `POST /api/general-items/stock-adjust` 调整库存（管理员）
- `POST /api/general-orders/apply` 提交领用申请
- `POST /api/general-orders/return` 提交退回申请
- `GET /api/general-orders` 申请单列表
- `GET /api/general-orders/:id` 申请单详情
- `GET /api/general-holdings/me` 当前用户占用

Smoke Check（示例）：
```bash
# 1) 获取通用资产列表
curl -s -b "jwt=YOUR_TOKEN" "http://localhost:8080/api/general-items?page=1&page_size=50"

# 2) 管理员新增物料
curl -s -b "jwt=YOUR_TOKEN" -H "Content-Type: application/json" \
  -X POST "http://localhost:8080/api/general-items" \
  -d '{"category":"耗材","name":"USB线","unit":"条","enabled":true}'

# 3) 调整库存
curl -s -b "jwt=YOUR_TOKEN" -H "Content-Type: application/json" \
  -X POST "http://localhost:8080/api/general-items/stock-adjust" \
  -d '{"item_id":123,"delta":50,"remark":"首次入库"}'

# 4) 提交领用申请
curl -s -b "jwt=YOUR_TOKEN" -H "Content-Type: application/json" \
  -X POST "http://localhost:8080/api/general-orders/apply" \
  -d '{"remark":"新人入职","items":[{"item_id":123,"quantity":2}]}'
```
 
### 3) 维修/扩容
 
 - 员工可对“自己名下资产”发起维修/扩容申请
 - 资产管理员/IT 工程师可处理：接受、拒绝、完成
 - 完成时可更新资产规格（CPU/内存/存储/GPU/其他），并同步到资产档案
 - 维修过程会自动更新资产状态（维修中 → 在用）并生成流转记录
 
 ### 4) 用户与权限
 
 - 登录与 JWT 会话（Cookie）
 - 系统管理员后台：
   - 用户管理（增删改查、重置密码）
   - 资产类别管理（内置类别不可删除，支持自定义）
   - 角色用户分配（一个用户可拥有多个“特殊角色”）
   - 待办通知配置与通知日志
   - 操作日志审计
 
 ### 5) 运营仪表盘
 
 - 资产统计：总量、闲置、在用、维修中
 - 待办统计：按角色口径计算流程待办/归还待办/员工待接受
 - 数据面板：按类别/部门分布，质保 90 天内到期提醒
 
 ---
 
 ## 角色说明（推荐使用方式）
 
 - **系统管理员（admin）**：系统配置、用户与权限、审计、类别、通知、删除资产。
 - **采购（purchase）**：发起采购入库申请。
 - **资产管理员（asset_admin）**：资产接收、台账维护、归还确认等。
 - **IT 工程师（it_engineer）**：IT 分配、维修/扩容处理、归还确认等。
 - **财务（finance）**：财务建卡。
 - **普通员工（employee）**：查看资产、确认领用、申请归还、发起维修/扩容。
 
 说明：系统支持 `user_roles` 进行“多角色分配”，同一用户可被分配多个特殊角色；登录时若存在多个可选角色，会提示选择本次登录身份。
 
 ---
 
 ## 快速开始（本地运行）
 
 ### 运行环境
 
- Go 1.25 or newer; the module selects Go 1.26.5 for patched standard-library builds.

- **系统管理员**：`admin` / `admin123`（数据库首次初始化时自动创建）

### 运行时配置

`config/config.yaml` 不包含部署凭据。生产环境请通过以下环境变量覆盖配置；未设置的变量会继续使用 YAML 中的值。运行时提供的密码、密钥和企业微信配置在调用保存配置时不会写回 YAML。

| 环境变量 | 覆盖的配置项 |
| --- | --- |
| `SERVER_BASE_URL` | `server.base_url` |
| `DB_HOST` | `database.host` |
| `DB_PORT` | `database.port` |
| `DB_USERNAME` | `database.username` |
| `DB_PASSWORD` | `database.password` |
| `DB_DATABASE` | `database.database` |
| `JWT_SECRET` | `jwt.secret` |
| `WECOM_CORP_ID` | `wechat.corp_id` |
| `WECOM_AGENT_ID` | `wechat.agent_id` |
| `WECOM_SECRET` | `wechat.secret` |
| `WECOM_CONTACT_SECRET` | `wechat.contact_secret`（可选成员 ID 接口凭据，常规成员差异同步不需要） |
| `WECOM_TOKEN` | `wechat.token` |
| `WECOM_ENCODING_AES_KEY` | `wechat.encoding_aes_key` |
| `AI_LLM_API_KEY` | `ai.llm.api_key` |
| `AI_INTENT_API_KEY` | `ai.intent.api_key` |
| `AI_VECTOR_API_KEY` | `ai.vector.api_key` |

此前曾提交到 Git 的企业微信凭据必须在企业微信后台轮换；从 Git 中移除并不会使已泄露的凭据失效。

## 企业微信（WeCom）集成说明（可选）
 
 ### 1) 同步部门/成员到系统
 
 管理员接口（路由在系统中已提供）：
 
 - 获取企业微信部门：`GET /api/wecom/departments?id=1`
 - 获取部门成员：`GET /api/wecom/departments/:id/members?include_children=1`
 - 同步成员到本地：`POST /api/wecom/departments/:id/sync`
 
 同步逻辑特点：
 - 会先把企业微信部门同步到本地 `departments` 表（部门编码使用 `WX{dept_id}`）。
 - 成员同步到本地 `users` 表，用户名使用企业微信 `userid`（小写）。
 - 可指定同步时的默认角色/默认状态。
 
 ### 2) 企业微信回调（可选）
 
 - 校验：`GET /wx/callback`
 - 回调：`POST /wx/callback`
 
 当前系统已预留卡片事件处理入口，便于后续扩展“卡片上直接确认领用/归还”等能力。
 
 - Webhook 地址
 - 定时触发频率
 
 ---
 
 ## 技术栈（给交付与二次开发）
 
 - Web 框架：Gin
 - ORM：GORM
 - 数据库：SQLite / PostgreSQL
 - 鉴权：JWT（Cookie）
 - 视图：服务端模板渲染（`web/templates`）
 - 导入导出：Excel（`excelize`）
 - ID：Snowflake
 
 ---
 
 ## 项目结构速览
 
 - `main.go`：入口（加载配置、初始化 JWT/DB/通知服务、启动路由）
 - `internal/router/routes.go`：路由定义（页面 + API + 权限控制）
 - `internal/handler/*`：业务处理器（资产/流程/维修/用户/后台）
 - `internal/model/*`：数据模型（资产/流转/流程/通知/日志等）
 - `internal/service/*`：领域服务（待办通知调度与推送）
 - `web/templates/*`：页面模板
 - `web/static/*`：静态资源

---

## 数据库初始化与迁移

- 本地开发：`database.auto_migrate: true`（默认）。启动时依次执行版本化迁移、兼容性 AutoMigrate 和完整 Schema 校验；校验不通过时拒绝启动。
- 生产升级：先备份数据库，再执行 `go run ./cmd/migrate_database -config /path/to/config.yaml`。
- 生产启动前校验：`go run ./cmd/migrate_database -config /path/to/config.yaml -validate-only`。
- SQLite 临时指定数据库副本：`go run ./cmd/migrate_database -config /path/to/config.yaml -sqlite /path/to/copy.db`。
- 生产建议在完成显式迁移后设置 `database.auto_migrate: false`。此模式仍会严格校验迁移历史、表、列和索引，缺失时直接拒绝启动。
- 迁移版本、名称、校验和及执行时间记录在 `schema_migrations`；已提交的迁移不可修改，只能追加新版本。

完整的发布、备份、回滚和开发规范见 [`docs/database-migrations.md`](docs/database-migrations.md)。

---

## 测试与质量

### 工具链前置

| 任务 | 必需工具 | 说明 |
| --- | --- | --- |
| `go build ./...`（含主二进制） | CGO + C 编译器 | SQLite 驱动 `mattn/go-sqlite3` 必须经 CGO 链接。Linux/macOS 自带 gcc/clang，Windows 推荐安装 MinGW-w64 或 LLVM-MinGW，并把 `gcc.exe` 加入 `PATH`。无 C 编译器时 `go build` 仍会输出 50MB 的 stub 二进制，但启动时会报 `Binary was compiled with 'CGO_ENABLED=0'`。 |
| `go test ./...` | 同上（依赖 sqlite） | 全部使用 sqlite 的测试需要 CGO。仅 `internal/middleware/jwt_cache_test.go` 等纯 Go 测试可在 `CGO_ENABLED=0` 下运行。 |
| `npm run lint` | Node.js 20+ | 检查 `web/static/js/` 下 JavaScript 语法。 |
| `npx playwright test`（headed） | Node.js 22+, Playwright Chromium | 端到端测试。CI 中 `CI=1` 自动切到 headless；本地调试务必保留 `--headed` 以便观察真实交互。 |

### 本地一键跑全部

```bash
# Go
CGO_ENABLED=1 go vet ./...
CGO_ENABLED=1 go build ./...
CGO_ENABLED=1 go test ./internal/... -timeout 60s -count=1

# JS
npm ci
npm run lint

# E2E（需要本地起服务：CGO_ENABLED=1 go build -o .bin/itassetpro . && rm -f data/itassetpro.db && .bin/itassetpro &）
npx playwright install --with-deps chromium
npx playwright test --headed
```

### 质量覆盖矩阵

`docs/quality-coverage.md` 记录每个文件 kind（Go、JS、HTML、CSS、CI YAML、迁移等）对应的 formatter、linter、static analysis、unit、integration、E2E 覆盖以及负责的 CI job，含本地命令行清单。
 
 ## 路线图
 
 - 资产盘点：盘点任务、差异对账、盘点报表
 - 报废/调拨流程：与现有流转记录/通知体系打通
 - 企微卡片交互：在卡片上完成确认领用/确认归还
 - 权限细粒度：按菜单/动作点授权
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-gnu" go build -o ITAssetPro .

### 离职员工设备待交接提示

企业微信成员同步使用现有应用凭据读取部门和成员。在企业根部门（ID 1）选择“包含子部门”，全部部门读取成功后，系统按 userid 与本地企微用户逐一比较：多出的成员创建账号，缺失的成员标记离职，现有成员更新姓名和主部门。人数相同但成员变化时，也会分别识别新增和离职。常规同步不调用额外的成员 ID 核验接口。

应用的通讯录可见范围应覆盖全公司，并保持一致。单部门同步、未包含子部门、成员请求失败或响应不完整时，只处理已读取成员的明确状态，不根据缺失人员判断离职。企微明确返回“退出企业”（status=5）时也会设置离职标记。名下仍有设备的离职员工保留账号和记录，设备列表显示红色“责任人已离职 · 设备待交接”标签，可通过“仅看异常资产”筛选；详情支持发起回收或重新分配。归还入库或转交后，提示按当前责任人自动解除。员工再次以在职身份同步到系统后清除离职标记。

成员同步优先使用企微 `main_department` 作为主部门；接口未返回该字段时，使用返回的第一个部门。同步保留全部部门关联，并通过已有本地部门映射更新用户主部门及名下资产的责任部门、待领用部门。人员和资产列表显示主部门。运行实例配置有效的企微应用凭据后，可执行一次全公司同步，补齐历史部门和离职状态；日志中的“企微客户端未初始化”需要检查 `wechat.corp_id` / `wechat.secret`。

## 许可证

本项目采用 [Apache License 2.0](LICENSE) 开源，可自由用于个人和商业用途，分发时请保留版权声明。

如果这个项目帮到了你，欢迎 Star 或在 Issue 里告诉我你的使用场景——这是开源作者了解用户的最好方式。
