# 数据库迁移运行手册

## 机制

数据库结构以 `internal/model/database.go` 中的 `registeredModels()` 为统一注册源。

应用启动时按配置执行：

- `database.auto_migrate: true`：先执行 `internal/model/database_migrations.go` 中的版本化迁移，再执行兼容性 GORM AutoMigrate 和历史数据回填，最后校验全部已注册模型的表、列和索引。
- `database.auto_migrate: false`：不修改数据库，只校验 `schema_migrations` 历史以及全部必需表、列和索引。任何缺失都会阻止服务启动。

`schema_migrations` 保存版本、名称、SQL 校验和和执行时间。执行器拒绝未知版本、缺失版本以及被修改的历史迁移，避免代码与数据库结构静默漂移。

## 发布流程

以下步骤在停写或维护窗口执行。SQLite 数据库路径以 `data/itassetpro.db` 为例。

1. 备份并检查数据库：

   ```bash
   sqlite3 data/itassetpro.db ".backup '/backup/itassetpro-before-upgrade.db'"
   sqlite3 /backup/itassetpro-before-upgrade.db 'PRAGMA quick_check;'
   ```

   `quick_check` 必须输出 `ok`。PostgreSQL 使用部署环境既有的 `pg_dump` 备份规范。

2. 先在 SQLite 备份副本验证新版本：

   ```bash
   go run ./cmd/migrate_database \
     -config /path/to/config.yaml \
     -sqlite /backup/itassetpro-before-upgrade.db

   go run ./cmd/migrate_database \
     -config /path/to/config.yaml \
     -sqlite /backup/itassetpro-before-upgrade.db \
     -validate-only
   ```

3. 对目标数据库执行迁移：

   ```bash
   go run ./cmd/migrate_database -config /path/to/config.yaml
   ```

   也可使用编译后的工具：

   ```bash
   go build -o migrate_database ./cmd/migrate_database
   ./migrate_database -config /path/to/config.yaml
   ```

4. 做启动前只读校验：

   ```bash
   ./migrate_database -config /path/to/config.yaml -validate-only
   ```

5. 启动应用并检查启动日志。生产配置建议保持 `database.auto_migrate: false`，确保结构变化只发生在明确的发布步骤中。

配置路径优先级为 `-config`、`CONFIG_PATH`、默认配置搜索路径。SQLite 路径优先级为 `-sqlite`、`DB_SQLITE_FILE`、配置文件中的 `database.sqlite_file`。

## 失败与回滚

- 迁移或校验失败时不要启动新版本，也不要手工删除 `schema_migrations` 记录。
- 先保存完整错误和当前数据库副本，再修正迁移代码或配置。
- 需要回滚数据时，停止所有写入并恢复升级前备份；数据库恢复与旧版应用二进制必须作为同一个回滚单元。
- 当前迁移应优先采用可重复执行的增量操作。破坏性变更必须拆成“兼容新增、数据回填、应用切换、后续清理”多个发布版本。

## 新增迁移

1. 新增持久化模型时，将其加入 `registeredModels()`；禁止在测试或业务处理器中维护另一份完整模型列表。
2. 在 `databaseMigrations()` 末尾追加全局唯一、递增的版本号和稳定名称，同时提供 SQLite 与 PostgreSQL SQL。
3. 已发布迁移不可改名、改版本或改 SQL。修正错误时追加新迁移。
4. 严格按项目 TDD 规范先写至少 8 个用例，先确认红灯，再做最小实现并确认绿灯。
5. 至少运行以下契约测试：

   ```bash
   go test ./internal/model ./cmd/migrate_database \
     -run '^(TestAcceptanceCapitalizationPrintMigration|TestDatabaseSchemaValidation|TestPrepareDatabaseSchema|TestVersionedDatabaseMigrations|TestRunMigrateDatabase)$' \
     -count=1
   ```

6. 提交前运行 `go vet ./...`、`go test ./... -count=1` 和 `go build ./...`。CI 会独立执行数据库迁移契约，防止遗漏模型注册、缺表、缺列、缺索引或篡改历史迁移。


## 撤回采购入库的编码释放（202610100001）

IT 资产增加 `inbound_withdrawn` 归档标记。资产编码和 SN 唯一索引仅排除
`inbound_withdrawn = true AND deleted_at IS NOT NULL` 的记录；有效资产和普通软删除资产仍占用编码。
旧资产原始编码、SN、流程表单、审批步骤、资产流水和打印记录均保留。

采购入库撤回终止或拒绝时，归档与软删除在流程事务内执行；存在领用、归还、
维修、报废等后续业务的资产禁止释放。回到待处理的撤回不释放编码。

执行迁移或自动迁移启动时，系统检查已终止撤回或已拒绝的旧采购入库流程，
仅修复 `created_asset_ids` 指向的已软删除、闲置且无后续业务的记录。
终止撤回还必须存在撤回步骤作为证据；普通删除和仍有效的资产不受影响。
重复执行不会修改原始编码或重复归档。升级前按本手册备份数据库；
数据库迁移和新版服务应在同一个维护窗口完成，旧服务仍会误判已归档 SN。
