package model

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

const schemaMigrationsTable = "schema_migrations"

type databaseMigration struct {
	Version            int64
	Name               string
	SQLiteStatements   []string
	PostgresStatements []string
	SQLitePreApplyName string
	SQLitePreApply     func(*gorm.DB) error
}

type appliedDatabaseMigration struct {
	Version   int64
	Name      string
	Checksum  string
	AppliedAt time.Time
}

func databaseMigrations() []databaseMigration {
	return []databaseMigration{
		{
			Version: 202608150001,
			Name:    "create_acceptance_capitalization_prints",
			SQLiteStatements: []string{
				"CREATE TABLE IF NOT EXISTS `acceptance_capitalization_prints` (`id` text,`workflow_id` text NOT NULL,`workflow_no` text NOT NULL,`asset_id` integer NOT NULL,`asset_no` text NOT NULL,`purchase_request_no` text,`accept_workflow_no` text NOT NULL,`supplier` text,`supplier_address` text,`supplier_contact` text,`supplier_phone` text,`check_appearance` text,`check_attachment` text,`check_config` text,`check_safety` text,`check_aftersale` text,`check_function` text,`check_performance` text,`check_compatibility` text,`check_other` text,`accept_handler` text,`accept_handled_at` text,`purchase_handler` text,`purchase_handled_at` text,`asset_admin_handler` text,`asset_admin_handled_at` text,`it_handler` text,`it_handled_at` text,`category_label` text,`model` text,`sn` text,`brand` text,`warranty_end_date` text,`asset_info_line` text,`remark` text,`printed_at` datetime,`created_at` datetime,`updated_at` datetime,PRIMARY KEY (`id`))",
				"CREATE INDEX IF NOT EXISTS `idx_acceptance_capitalization_prints_workflow_id` ON `acceptance_capitalization_prints`(`workflow_id`)",
				"CREATE INDEX IF NOT EXISTS `idx_acceptance_capitalization_prints_asset_id` ON `acceptance_capitalization_prints`(`asset_id`)",
			},
			PostgresStatements: []string{
				`CREATE TABLE IF NOT EXISTS acceptance_capitalization_prints (
					id VARCHAR(50) PRIMARY KEY,
					workflow_id VARCHAR(50) NOT NULL,
					workflow_no VARCHAR(100) NOT NULL,
					asset_id BIGINT NOT NULL,
					asset_no VARCHAR(100) NOT NULL,
					purchase_request_no VARCHAR(100),
					accept_workflow_no VARCHAR(100) NOT NULL,
					supplier VARCHAR(255),
					supplier_address VARCHAR(500),
					supplier_contact VARCHAR(100),
					supplier_phone VARCHAR(50),
					check_appearance VARCHAR(500),
					check_attachment VARCHAR(500),
					check_config VARCHAR(500),
					check_safety VARCHAR(500),
					check_aftersale VARCHAR(500),
					check_function VARCHAR(500),
					check_performance VARCHAR(500),
					check_compatibility VARCHAR(500),
					check_other VARCHAR(500),
					accept_handler VARCHAR(100),
					accept_handled_at VARCHAR(50),
					purchase_handler VARCHAR(100),
					purchase_handled_at VARCHAR(50),
					asset_admin_handler VARCHAR(100),
					asset_admin_handled_at VARCHAR(50),
					it_handler VARCHAR(100),
					it_handled_at VARCHAR(50),
					category_label VARCHAR(100),
					model VARCHAR(100),
					sn VARCHAR(100),
					brand VARCHAR(100),
					warranty_end_date VARCHAR(50),
					asset_info_line TEXT,
					remark TEXT,
					printed_at TIMESTAMPTZ,
					created_at TIMESTAMPTZ,
					updated_at TIMESTAMPTZ
				)`,
				`CREATE INDEX IF NOT EXISTS idx_acceptance_capitalization_prints_workflow_id ON acceptance_capitalization_prints(workflow_id)`,
				`CREATE INDEX IF NOT EXISTS idx_acceptance_capitalization_prints_asset_id ON acceptance_capitalization_prints(asset_id)`,
			},
		},
		{
			Version: 202608270001,
			Name:    "add_api_key_asset_categories",
			SQLiteStatements: []string{
				"CREATE TABLE IF NOT EXISTS `api_keys` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text NOT NULL,`key_hash` text NOT NULL,`key_prefix` text,`description` text,`scopes` text,`rate_limit` integer DEFAULT 60,`enabled` numeric DEFAULT true,`expires_at` datetime,`last_used_at` datetime,`created_by` integer,`created_at` datetime,`updated_at` datetime)",
				"ALTER TABLE api_keys ADD COLUMN `asset_categories` text NOT NULL DEFAULT '[\"*\"]'",
				"CREATE UNIQUE INDEX IF NOT EXISTS `idx_api_keys_key_hash` ON `api_keys`(`key_hash`)",
				"CREATE INDEX IF NOT EXISTS `idx_api_keys_key_prefix` ON `api_keys`(`key_prefix`)",
				"CREATE INDEX IF NOT EXISTS `idx_api_keys_created_by` ON `api_keys`(`created_by`)",
			},
			PostgresStatements: []string{
				`CREATE TABLE IF NOT EXISTS api_keys (id BIGSERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL, key_hash VARCHAR(64) NOT NULL, key_prefix VARCHAR(8), description VARCHAR(500), scopes TEXT, rate_limit INTEGER DEFAULT 60, enabled BOOLEAN DEFAULT TRUE, expires_at TIMESTAMPTZ, last_used_at TIMESTAMPTZ, created_by BIGINT, created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ)`,
				`ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS asset_categories TEXT NOT NULL DEFAULT '["*"]'`,
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys(key_hash)`,
				`CREATE INDEX IF NOT EXISTS idx_api_keys_key_prefix ON api_keys(key_prefix)`,
				`CREATE INDEX IF NOT EXISTS idx_api_keys_created_by ON api_keys(created_by)`,
			},
		},
		{
			Version:            202609090001,
			Name:               "create_ai_tool_governance",
			SQLitePreApplyName: "rebuild_tool_definitions_ai_governance_v1",
			SQLitePreApply:     migrateSQLiteToolDefinitionsForAIGovernance,
			SQLiteStatements: []string{
				"CREATE TABLE IF NOT EXISTS `ai_tool_versions` (`id` integer PRIMARY KEY AUTOINCREMENT,`tool_definition_id` integer NOT NULL,`version` integer NOT NULL,`implementation_key` text NOT NULL,`operation_type` text NOT NULL,`risk_level` text NOT NULL,`required_permissions` text NOT NULL,`input_schema` text NOT NULL,`parameter_policy` text NOT NULL,`output_policy` text NOT NULL,`confirmation_required` numeric NOT NULL DEFAULT false,`review_status` text NOT NULL,`reviewed_by` integer,`reviewed_at` datetime,`created_by` integer NOT NULL,`created_at` datetime,`updated_at` datetime)",
				"CREATE UNIQUE INDEX IF NOT EXISTS `idx_ai_tool_versions_definition_version` ON `ai_tool_versions`(`tool_definition_id`,`version`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_versions_review_status` ON `ai_tool_versions`(`review_status`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_versions_implementation_key` ON `ai_tool_versions`(`implementation_key`)",
				"CREATE TABLE IF NOT EXISTS `ai_action_proposals` (`id` text PRIMARY KEY,`session_id` text NOT NULL,`user_id` integer NOT NULL,`tool_version_id` integer NOT NULL,`action` text NOT NULL,`resource_type` text NOT NULL,`resource_id` text NOT NULL,`normalized_params` text NOT NULL,`summary` text NOT NULL,`params_hash` text NOT NULL,`resource_version` text,`status` text NOT NULL,`expires_at` datetime NOT NULL,`confirmed_at` datetime,`executed_at` datetime,`result_snapshot` text,`result_reference` text,`error_code` text,`created_at` datetime,`updated_at` datetime)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_action_proposals_user_session_status` ON `ai_action_proposals`(`user_id`,`session_id`,`status`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_action_proposals_expires_at` ON `ai_action_proposals`(`expires_at`)",
				"CREATE TABLE IF NOT EXISTS `ai_tool_audit_logs` (`id` integer PRIMARY KEY AUTOINCREMENT,`trace_id` text,`request_id` text,`session_id` text,`proposal_id` text,`user_id` integer,`effective_roles` text,`department_scopes` text,`location_scopes` text,`tool_key` text,`tool_version` integer,`operation_type` text,`resource_type` text,`resource_id` text,`sanitized_params` text,`policy_decision` text,`denial_reason` text,`confirmation_shown_at` datetime,`confirmed_at` datetime,`execution_status` text,`result_reference` text,`error_code` text,`latency_ms` integer,`client_ip` text,`user_agent` text,`created_at` datetime)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_trace_id` ON `ai_tool_audit_logs`(`trace_id`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_user_id` ON `ai_tool_audit_logs`(`user_id`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_session_id` ON `ai_tool_audit_logs`(`session_id`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_proposal_id` ON `ai_tool_audit_logs`(`proposal_id`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_tool_key` ON `ai_tool_audit_logs`(`tool_key`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_policy_decision` ON `ai_tool_audit_logs`(`policy_decision`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_execution_status` ON `ai_tool_audit_logs`(`execution_status`)",
				"CREATE INDEX IF NOT EXISTS `idx_ai_tool_audit_logs_created_at` ON `ai_tool_audit_logs`(`created_at`)",
				"CREATE TABLE IF NOT EXISTS `chat_session_memories` (`id` integer PRIMARY KEY AUTOINCREMENT,`session_id` text NOT NULL,`user_id` integer NOT NULL,`summary` text,`selected_entities` text,`last_intent` text,`pending_proposal_id` text,`memory_version` integer NOT NULL DEFAULT 1,`created_at` datetime,`updated_at` datetime)",
				"CREATE UNIQUE INDEX IF NOT EXISTS `idx_chat_session_memories_session_id` ON `chat_session_memories`(`session_id`)",
				"CREATE INDEX IF NOT EXISTS `idx_chat_session_memories_user_id` ON `chat_session_memories`(`user_id`)",
			},
			PostgresStatements: []string{
				`CREATE TABLE IF NOT EXISTS tool_definitions (id BIGSERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL, title VARCHAR(200) NOT NULL, description TEXT, endpoint VARCHAR(200) NOT NULL, method VARCHAR(20) NOT NULL, params_schema TEXT, response_schema TEXT, tags VARCHAR(500), enabled BOOLEAN DEFAULT TRUE, created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ)`,
				`ALTER TABLE tool_definitions ADD COLUMN IF NOT EXISTS active_version_id BIGINT`,
				`ALTER TABLE tool_definitions ADD COLUMN IF NOT EXISTS ai_enabled BOOLEAN NOT NULL DEFAULT FALSE`,
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_tool_definitions_name ON tool_definitions(name)`,
				`CREATE TABLE IF NOT EXISTS ai_tool_versions (id BIGSERIAL PRIMARY KEY, tool_definition_id BIGINT NOT NULL, version INTEGER NOT NULL, implementation_key VARCHAR(100) NOT NULL, operation_type VARCHAR(20) NOT NULL, risk_level VARCHAR(20) NOT NULL, required_permissions TEXT NOT NULL, input_schema TEXT NOT NULL, parameter_policy TEXT NOT NULL, output_policy TEXT NOT NULL, confirmation_required BOOLEAN NOT NULL DEFAULT FALSE, review_status VARCHAR(30) NOT NULL, reviewed_by BIGINT, reviewed_at TIMESTAMPTZ, created_by BIGINT NOT NULL, created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ)`,
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_ai_tool_versions_definition_version ON ai_tool_versions(tool_definition_id, version)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_versions_review_status ON ai_tool_versions(review_status)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_versions_implementation_key ON ai_tool_versions(implementation_key)`,
				`CREATE TABLE IF NOT EXISTS ai_action_proposals (id VARCHAR(100) PRIMARY KEY, session_id VARCHAR(100) NOT NULL, user_id BIGINT NOT NULL, tool_version_id BIGINT NOT NULL, action VARCHAR(100) NOT NULL, resource_type VARCHAR(100) NOT NULL, resource_id VARCHAR(100) NOT NULL, normalized_params TEXT NOT NULL, summary TEXT NOT NULL, params_hash VARCHAR(64) NOT NULL, resource_version VARCHAR(100), status VARCHAR(30) NOT NULL, expires_at TIMESTAMPTZ NOT NULL, confirmed_at TIMESTAMPTZ, executed_at TIMESTAMPTZ, result_snapshot TEXT, result_reference VARCHAR(100), error_code VARCHAR(100), created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_action_proposals_user_session_status ON ai_action_proposals(user_id, session_id, status)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_action_proposals_expires_at ON ai_action_proposals(expires_at)`,
				`CREATE TABLE IF NOT EXISTS ai_tool_audit_logs (id BIGSERIAL PRIMARY KEY, trace_id VARCHAR(100), request_id VARCHAR(100), session_id VARCHAR(100), proposal_id VARCHAR(100), user_id BIGINT, effective_roles TEXT, department_scopes TEXT, location_scopes TEXT, tool_key VARCHAR(100), tool_version INTEGER, operation_type VARCHAR(20), resource_type VARCHAR(100), resource_id VARCHAR(100), sanitized_params TEXT, policy_decision VARCHAR(50), denial_reason TEXT, confirmation_shown_at TIMESTAMPTZ, confirmed_at TIMESTAMPTZ, execution_status VARCHAR(50), result_reference VARCHAR(100), error_code VARCHAR(100), latency_ms BIGINT, client_ip VARCHAR(64), user_agent TEXT, created_at TIMESTAMPTZ)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_trace_id ON ai_tool_audit_logs(trace_id)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_user_id ON ai_tool_audit_logs(user_id)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_session_id ON ai_tool_audit_logs(session_id)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_proposal_id ON ai_tool_audit_logs(proposal_id)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_tool_key ON ai_tool_audit_logs(tool_key)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_policy_decision ON ai_tool_audit_logs(policy_decision)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_execution_status ON ai_tool_audit_logs(execution_status)`,
				`CREATE INDEX IF NOT EXISTS idx_ai_tool_audit_logs_created_at ON ai_tool_audit_logs(created_at)`,
				`CREATE TABLE IF NOT EXISTS chat_session_memories (id BIGSERIAL PRIMARY KEY, session_id VARCHAR(100) NOT NULL, user_id BIGINT NOT NULL, summary TEXT, selected_entities TEXT, last_intent VARCHAR(100), pending_proposal_id VARCHAR(100), memory_version BIGINT NOT NULL DEFAULT 1, created_at TIMESTAMPTZ, updated_at TIMESTAMPTZ)`,
				`CREATE UNIQUE INDEX IF NOT EXISTS idx_chat_session_memories_session_id ON chat_session_memories(session_id)`,
				`CREATE INDEX IF NOT EXISTS idx_chat_session_memories_user_id ON chat_session_memories(user_id)`,
			},
		},
		{
			Version:            202609140001,
			Name:               "add_ai_tool_review_reason",
			SQLitePreApplyName: "add_ai_tool_review_reason_if_missing",
			SQLitePreApply:     migrateSQLiteAIToolReviewReason,
			SQLiteStatements:   []string{"SELECT 1"},
			PostgresStatements: []string{"ALTER TABLE ai_tool_versions ADD COLUMN IF NOT EXISTS review_reason TEXT NOT NULL DEFAULT ''"},
		},
		{
			Version: 202609140002,
			Name:    "enforce_ai_tool_audit_immutability",
			SQLiteStatements: []string{
				`CREATE TRIGGER IF NOT EXISTS ai_tool_audit_logs_reject_update
					BEFORE UPDATE ON ai_tool_audit_logs
					BEGIN
						SELECT RAISE(ABORT, 'AI tool audit rows are immutable');
					END`,
				`CREATE TRIGGER IF NOT EXISTS ai_tool_audit_logs_reject_delete
					BEFORE DELETE ON ai_tool_audit_logs
					BEGIN
						SELECT RAISE(ABORT, 'AI tool audit rows are immutable');
					END`,
			},
			PostgresStatements: []string{
				`CREATE OR REPLACE FUNCTION reject_ai_tool_audit_log_mutation()
					RETURNS trigger AS $$
					BEGIN
						RAISE EXCEPTION 'AI tool audit rows are immutable' USING ERRCODE = '55000';
						RETURN NULL;
					END;
					$$ LANGUAGE plpgsql`,
				`DROP TRIGGER IF EXISTS ai_tool_audit_logs_reject_update ON ai_tool_audit_logs`,
				`CREATE TRIGGER ai_tool_audit_logs_reject_update
					BEFORE UPDATE ON ai_tool_audit_logs
					FOR EACH ROW EXECUTE FUNCTION reject_ai_tool_audit_log_mutation()`,
				`DROP TRIGGER IF EXISTS ai_tool_audit_logs_reject_delete ON ai_tool_audit_logs`,
				`CREATE TRIGGER ai_tool_audit_logs_reject_delete
					BEFORE DELETE ON ai_tool_audit_logs
					FOR EACH ROW EXECUTE FUNCTION reject_ai_tool_audit_log_mutation()`,
			},
		},
		{
			Version:            202610100001,
			Name:               "release_withdrawn_purchase_identifiers",
			SQLitePreApplyName: "add_inbound_withdrawn_if_table_exists",
			SQLitePreApply: func(db *gorm.DB) error {
				if db.Migrator().HasTable(&ITAsset{}) && !db.Migrator().HasColumn(&ITAsset{}, "InboundWithdrawn") {
					return db.Migrator().AddColumn(&ITAsset{}, "InboundWithdrawn")
				}
				return nil
			},
			SQLiteStatements: []string{
				"CREATE TABLE IF NOT EXISTS it_assets (id INTEGER PRIMARY KEY, asset_no TEXT NOT NULL, sn TEXT, deleted_at DATETIME, inbound_withdrawn NUMERIC NOT NULL DEFAULT false)",
				"DROP INDEX IF EXISTS idx_it_assets_asset_no",
				"DROP INDEX IF EXISTS idx_it_assets_sn",
				"CREATE UNIQUE INDEX idx_it_assets_asset_no ON it_assets(asset_no) WHERE inbound_withdrawn = false OR deleted_at IS NULL",
				"CREATE UNIQUE INDEX idx_it_assets_sn ON it_assets(sn) WHERE inbound_withdrawn = false OR deleted_at IS NULL",
			},
			PostgresStatements: []string{
				"CREATE TABLE IF NOT EXISTS it_assets (id BIGINT PRIMARY KEY, asset_no VARCHAR(50) NOT NULL, sn VARCHAR(100), deleted_at TIMESTAMPTZ, inbound_withdrawn BOOLEAN NOT NULL DEFAULT false)",
				"ALTER TABLE it_assets ADD COLUMN IF NOT EXISTS inbound_withdrawn BOOLEAN NOT NULL DEFAULT false",
				"DROP INDEX IF EXISTS idx_it_assets_asset_no",
				"DROP INDEX IF EXISTS idx_it_assets_sn",
				"CREATE UNIQUE INDEX idx_it_assets_asset_no ON it_assets(asset_no) WHERE inbound_withdrawn = false OR deleted_at IS NULL",
				"CREATE UNIQUE INDEX idx_it_assets_sn ON it_assets(sn) WHERE inbound_withdrawn = false OR deleted_at IS NULL",
			},
		},
		{
			Version:            202610190001,
			Name:               "add_wecom_departure_marker",
			SQLitePreApplyName: "add_wecom_departure_marker_if_users_exists",
			SQLitePreApply: func(db *gorm.DB) error {
				if db.Migrator().HasTable(&User{}) && !db.Migrator().HasColumn(&User{}, "WeComDepartedAt") {
					return db.Migrator().AddColumn(&User{}, "WeComDepartedAt")
				}
				return nil
			},
			SQLiteStatements:   []string{"SELECT 1"},
			PostgresStatements: []string{"ALTER TABLE IF EXISTS users ADD COLUMN IF NOT EXISTS wecom_departed_at TIMESTAMPTZ"},
		},
		{
			Version:            202612060001,
			Name:               "add_asset_level_flags",
			SQLitePreApplyName: "add_asset_level_columns_and_backfill",
			SQLitePreApply:     migrateSQLiteAssetLevelColumns,
			SQLiteStatements:   []string{"SELECT 1"},
			PostgresStatements: []string{
				"ALTER TABLE IF EXISTS it_assets ADD COLUMN IF NOT EXISTS is_fixed_asset BOOLEAN NOT NULL DEFAULT false",
				"ALTER TABLE IF EXISTS it_assets ADD COLUMN IF NOT EXISTS asset_level VARCHAR(20)",
				"ALTER TABLE IF EXISTS admin_assets ADD COLUMN IF NOT EXISTS is_fixed_asset BOOLEAN NOT NULL DEFAULT false",
				"ALTER TABLE IF EXISTS admin_assets ADD COLUMN IF NOT EXISTS asset_level VARCHAR(20)",
				// 回填需兼容仅有早期精简列的历史表：按列是否存在分别回填
				`DO $$ BEGIN
					IF to_regclass('it_assets') IS NOT NULL THEN
						IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'it_assets' AND column_name = 'finance_asset_no') THEN
							UPDATE it_assets SET is_fixed_asset = true, asset_level = 'fixed' WHERE finance_asset_no IS NOT NULL AND finance_asset_no <> '';
						END IF;
						IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'it_assets' AND column_name = 'purchase_price') THEN
							UPDATE it_assets SET is_fixed_asset = true, asset_level = 'fixed' WHERE is_fixed_asset = false AND purchase_price >= 4000;
							UPDATE it_assets SET asset_level = 'low_value' WHERE is_fixed_asset = false AND purchase_price >= 1000 AND purchase_price < 4000;
						END IF;
					END IF;
				END $$`,
				`DO $$ BEGIN
					IF to_regclass('admin_assets') IS NOT NULL THEN
						IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'admin_assets' AND column_name = 'finance_asset_no') THEN
							UPDATE admin_assets SET is_fixed_asset = true, asset_level = 'fixed' WHERE finance_asset_no IS NOT NULL AND finance_asset_no <> '';
						END IF;
						IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'admin_assets' AND column_name = 'purchase_price') THEN
							UPDATE admin_assets SET is_fixed_asset = true, asset_level = 'fixed' WHERE is_fixed_asset = false AND purchase_price >= 4000;
							UPDATE admin_assets SET asset_level = 'low_value' WHERE is_fixed_asset = false AND purchase_price >= 1000 AND purchase_price < 4000;
						END IF;
					END IF;
				END $$`,
			},
		},
	}
}

// migrateSQLiteAssetLevelColumns 为 it_assets / admin_assets 补充资产等级列并回填存量数据。
// 需兼容仅有早期精简列（id/asset_no/sn 等）的历史表：表或参照列不存在时跳过对应回填。
func migrateSQLiteAssetLevelColumns(db *gorm.DB) error {
	ensureColumns := func(modelPtr interface{}) error {
		if !db.Migrator().HasColumn(modelPtr, "IsFixedAsset") {
			if err := db.Migrator().AddColumn(modelPtr, "IsFixedAsset"); err != nil {
				return err
			}
		}
		if !db.Migrator().HasColumn(modelPtr, "AssetLevel") {
			if err := db.Migrator().AddColumn(modelPtr, "AssetLevel"); err != nil {
				return err
			}
		}
		return nil
	}
	backfill := func(modelPtr interface{}, table string) error {
		if !db.Migrator().HasTable(modelPtr) {
			return nil
		}
		if err := ensureColumns(modelPtr); err != nil {
			return err
		}
		if db.Migrator().HasColumn(modelPtr, "FinanceAssetNo") {
			if err := db.Exec(fmt.Sprintf("UPDATE %s SET is_fixed_asset = 1, asset_level = 'fixed' WHERE finance_asset_no IS NOT NULL AND finance_asset_no <> ''", table)).Error; err != nil {
				return err
			}
		}
		if db.Migrator().HasColumn(modelPtr, "PurchasePrice") {
			if err := db.Exec(fmt.Sprintf("UPDATE %s SET is_fixed_asset = 1, asset_level = 'fixed' WHERE is_fixed_asset = 0 AND purchase_price >= 4000", table)).Error; err != nil {
				return err
			}
			if err := db.Exec(fmt.Sprintf("UPDATE %s SET asset_level = 'low_value' WHERE is_fixed_asset = 0 AND purchase_price >= 1000 AND purchase_price < 4000", table)).Error; err != nil {
				return err
			}
		}
		return nil
	}
	if err := backfill(&ITAsset{}, "it_assets"); err != nil {
		return err
	}
	return backfill(&AdminAsset{}, "admin_assets")
}

func migrateSQLiteAIToolReviewReason(db *gorm.DB) error {
	if db.Migrator().HasColumn(&AIToolVersion{}, "review_reason") {
		return nil
	}
	if err := db.Migrator().AddColumn(&AIToolVersion{}, "ReviewReason"); err != nil {
		return fmt.Errorf("add AI tool review reason: %w", err)
	}
	return nil
}

func migrateSQLiteToolDefinitionsForAIGovernance(db *gorm.DB) error {
	const legacyToolDefinitions = "CREATE TABLE IF NOT EXISTS `tool_definitions` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text NOT NULL,`title` text NOT NULL,`description` text,`endpoint` text NOT NULL,`method` text NOT NULL,`params_schema` text,`response_schema` text,`tags` text,`enabled` numeric DEFAULT true,`created_at` datetime,`updated_at` datetime)"
	const governedToolDefinitions = "CREATE TABLE `tool_definitions_ai_migrate` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text NOT NULL,`title` text NOT NULL,`description` text,`endpoint` text NOT NULL,`method` text NOT NULL,`params_schema` text,`response_schema` text,`tags` text,`enabled` numeric DEFAULT true,`active_version_id` integer,`ai_enabled` numeric NOT NULL DEFAULT false,`created_at` datetime,`updated_at` datetime)"
	if err := db.Exec(legacyToolDefinitions).Error; err != nil {
		return fmt.Errorf("create legacy tool definitions: %w", err)
	}
	hasActiveVersion := db.Migrator().HasColumn(&ToolDefinition{}, "active_version_id")
	hasAIEnabled := db.Migrator().HasColumn(&ToolDefinition{}, "ai_enabled")
	if hasActiveVersion && hasAIEnabled {
		return db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS `idx_tool_definitions_name` ON `tool_definitions`(`name`)").Error
	}
	if err := db.Exec("DROP TABLE IF EXISTS `tool_definitions_ai_migrate`").Error; err != nil {
		return fmt.Errorf("drop temporary tool definitions: %w", err)
	}
	if err := db.Exec(governedToolDefinitions).Error; err != nil {
		return fmt.Errorf("create governed tool definitions: %w", err)
	}
	activeVersionColumn := "NULL"
	if hasActiveVersion {
		activeVersionColumn = "`active_version_id`"
	}
	aiEnabledColumn := "false"
	if hasAIEnabled {
		aiEnabledColumn = "`ai_enabled`"
	}
	copyStatement := fmt.Sprintf("INSERT INTO `tool_definitions_ai_migrate` (`id`,`name`,`title`,`description`,`endpoint`,`method`,`params_schema`,`response_schema`,`tags`,`enabled`,`active_version_id`,`ai_enabled`,`created_at`,`updated_at`) SELECT `id`,`name`,`title`,`description`,`endpoint`,`method`,`params_schema`,`response_schema`,`tags`,`enabled`,%s,%s,`created_at`,`updated_at` FROM `tool_definitions`", activeVersionColumn, aiEnabledColumn)
	if err := db.Exec(copyStatement).Error; err != nil {
		return fmt.Errorf("copy tool definitions: %w", err)
	}
	if err := db.Exec("DROP TABLE `tool_definitions`").Error; err != nil {
		return fmt.Errorf("replace legacy tool definitions: %w", err)
	}
	if err := db.Exec("ALTER TABLE `tool_definitions_ai_migrate` RENAME TO `tool_definitions`").Error; err != nil {
		return fmt.Errorf("rename governed tool definitions: %w", err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS `idx_tool_definitions_name` ON `tool_definitions`(`name`)").Error; err != nil {
		return fmt.Errorf("recreate tool definition name index: %w", err)
	}
	return nil
}

// RunDatabaseMigrations applies the repository's ordered, auditable schema migrations.
func RunDatabaseMigrations(db *gorm.DB) error {
	return runDatabaseMigrationsFor(db, databaseMigrations())
}

// ValidateDatabaseMigrations verifies migration history without changing schema.
func ValidateDatabaseMigrations(db *gorm.DB) error {
	return validateAppliedDatabaseMigrationsFor(db, databaseMigrations())
}

func runDatabaseMigrationsFor(db *gorm.DB, migrations []databaseMigration) error {
	if db == nil {
		return fmt.Errorf("database migration failed: database is nil")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("database migration failed: open database connection: %w", err)
	}
	if operationErr := sqlDB.Ping(); operationErr != nil {
		return fmt.Errorf("database migration failed: ping database: %w", operationErr)
	}

	dialect := strings.ToLower(strings.TrimSpace(db.Dialector.Name()))
	ordered, err := validateDatabaseMigrations(migrations, dialect)
	if err != nil {
		return err
	}
	if err := createSchemaMigrationsTable(db, dialect); err != nil {
		return err
	}

	var appliedRows []appliedDatabaseMigration
	if err := db.Table(schemaMigrationsTable).Order("version ASC").Find(&appliedRows).Error; err != nil {
		return fmt.Errorf("database migration failed: load migration history: %w", err)
	}
	applied := make(map[int64]appliedDatabaseMigration, len(appliedRows))
	defined := make(map[int64]databaseMigration, len(ordered))
	for _, migration := range ordered {
		defined[migration.Version] = migration
	}
	for _, row := range appliedRows {
		if _, ok := defined[row.Version]; !ok {
			return fmt.Errorf("database migration failed: unknown applied version %d (%s)", row.Version, row.Name)
		}
		applied[row.Version] = row
	}

	for _, migration := range ordered {
		statements := migrationStatements(migration, dialect)
		checksum := databaseMigrationChecksum(migration, dialect, statements)
		if row, ok := applied[migration.Version]; ok {
			if row.Name != migration.Name {
				return fmt.Errorf("database migration failed: version %d name changed from %q to %q", migration.Version, row.Name, migration.Name)
			}
			if !databaseMigrationChecksumMatches(migration, dialect, statements, row.Checksum, checksum) {
				return fmt.Errorf("database migration failed: checksum mismatch for version %d (%s)", migration.Version, migration.Name)
			}
			continue
		}

		if err := applyDatabaseMigration(db, migration, dialect, statements, checksum); err != nil {
			return err
		}
	}
	return nil
}

func validateAppliedDatabaseMigrationsFor(db *gorm.DB, migrations []databaseMigration) error {
	if db == nil {
		return fmt.Errorf("database migration validation failed: database is nil")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("database migration validation failed: open database connection: %w", err)
	}
	if operationErr := sqlDB.Ping(); operationErr != nil {
		return fmt.Errorf("database migration validation failed: ping database: %w", operationErr)
	}

	dialect := strings.ToLower(strings.TrimSpace(db.Dialector.Name()))
	ordered, err := validateDatabaseMigrations(migrations, dialect)
	if err != nil {
		return err
	}
	if !db.Migrator().HasTable(schemaMigrationsTable) {
		return fmt.Errorf("database migration validation failed: missing migration history table %s", schemaMigrationsTable)
	}

	var appliedRows []appliedDatabaseMigration
	if err := db.Table(schemaMigrationsTable).Order("version ASC").Find(&appliedRows).Error; err != nil {
		return fmt.Errorf("database migration validation failed: load migration history: %w", err)
	}
	applied := make(map[int64]appliedDatabaseMigration, len(appliedRows))
	defined := make(map[int64]databaseMigration, len(ordered))
	for _, migration := range ordered {
		defined[migration.Version] = migration
	}
	for _, row := range appliedRows {
		if _, ok := defined[row.Version]; !ok {
			return fmt.Errorf("database migration validation failed: unknown applied version %d (%s)", row.Version, row.Name)
		}
		applied[row.Version] = row
	}

	for _, migration := range ordered {
		row, ok := applied[migration.Version]
		if !ok {
			return fmt.Errorf("database migration validation failed: missing applied version %d (%s)", migration.Version, migration.Name)
		}
		if row.Name != migration.Name {
			return fmt.Errorf("database migration validation failed: version %d name changed from %q to %q", migration.Version, row.Name, migration.Name)
		}
		statements := migrationStatements(migration, dialect)
		checksum := databaseMigrationChecksum(migration, dialect, statements)
		if !databaseMigrationChecksumMatches(migration, dialect, statements, row.Checksum, checksum) {
			return fmt.Errorf("database migration validation failed: checksum mismatch for version %d (%s)", migration.Version, migration.Name)
		}
	}
	return nil
}

func validateDatabaseMigrations(migrations []databaseMigration, dialect string) ([]databaseMigration, error) {
	if dialect != "sqlite" && dialect != "postgres" {
		return nil, fmt.Errorf("database migration failed: unsupported dialect %q", dialect)
	}
	ordered := append([]databaseMigration(nil), migrations...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Version < ordered[j].Version })
	seen := make(map[int64]struct{}, len(ordered))
	for _, migration := range ordered {
		if migration.Version <= 0 {
			return nil, fmt.Errorf("database migration failed: invalid version %d", migration.Version)
		}
		if _, ok := seen[migration.Version]; ok {
			return nil, fmt.Errorf("database migration failed: duplicate version %d", migration.Version)
		}
		seen[migration.Version] = struct{}{}
		if strings.TrimSpace(migration.Name) == "" {
			return nil, fmt.Errorf("database migration failed: version %d has an empty name", migration.Version)
		}
		if len(migrationStatements(migration, dialect)) == 0 {
			return nil, fmt.Errorf("database migration failed: %s has no %s statements", migration.Name, dialect)
		}
	}
	return ordered, nil
}

func migrationStatements(migration databaseMigration, dialect string) []string {
	var candidates []string
	if dialect == "postgres" {
		candidates = migration.PostgresStatements
	} else {
		candidates = migration.SQLiteStatements
	}
	statements := make([]string, 0, len(candidates))
	for _, statement := range candidates {
		if trimmed := strings.TrimSpace(statement); trimmed != "" {
			statements = append(statements, trimmed)
		}
	}
	return statements
}

func databaseMigrationChecksum(migration databaseMigration, dialect string, statements []string) string {
	payload := strings.Join([]string{
		strconv.FormatInt(migration.Version, 10),
		strings.TrimSpace(migration.Name),
		dialect,
		strings.TrimSpace(migration.SQLitePreApplyName),
		strings.Join(statements, "\n-- next statement --\n"),
	}, "\n")
	checksum := sha256.Sum256([]byte(payload))
	return fmt.Sprintf("%x", checksum[:])
}

// Accept the pre-hook checksum format only for migrations without a hook.
// Keep current checksums stable and never rewrite applied migration history.
func databaseMigrationChecksumMatches(migration databaseMigration, dialect string, statements []string, stored, current string) bool {
	if stored == current {
		return true
	}
	if strings.TrimSpace(migration.SQLitePreApplyName) != "" || migration.SQLitePreApply != nil {
		return false
	}
	payload := strings.Join([]string{
		strconv.FormatInt(migration.Version, 10),
		strings.TrimSpace(migration.Name),
		dialect,
		strings.Join(statements, "\n-- next statement --\n"),
	}, "\n")
	checksum := sha256.Sum256([]byte(payload))
	return stored == fmt.Sprintf("%x", checksum[:])
}

func createSchemaMigrationsTable(db *gorm.DB, dialect string) error {
	statement := `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		checksum TEXT NOT NULL,
		applied_at DATETIME NOT NULL
	)`
	if dialect == "postgres" {
		statement = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			checksum VARCHAR(64) NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL
		)`
	}
	if err := db.Exec(statement).Error; err != nil {
		return fmt.Errorf("database migration failed: create migration history: %w", err)
	}
	return nil
}

func applyDatabaseMigration(db *gorm.DB, migration databaseMigration, dialect string, statements []string, checksum string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if dialect == "sqlite" && migration.SQLitePreApply != nil {
			if err := migration.SQLitePreApply(tx); err != nil {
				return fmt.Errorf("database migration failed: apply version %d (%s) pre-apply: %w", migration.Version, migration.Name, err)
			}
		}
		for index, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("database migration failed: apply version %d (%s) statement %d: %w", migration.Version, migration.Name, index+1, err)
			}
		}

		result := tx.Exec(`INSERT INTO schema_migrations(version, name, checksum, applied_at)
			VALUES (?, ?, ?, ?) ON CONFLICT (version) DO NOTHING`,
			migration.Version, migration.Name, checksum, time.Now().UTC())
		if result.Error != nil {
			return fmt.Errorf("database migration failed: record version %d (%s): %w", migration.Version, migration.Name, result.Error)
		}
		if result.RowsAffected == 1 {
			return nil
		}

		var existing appliedDatabaseMigration
		if err := tx.Table(schemaMigrationsTable).Where("version = ?", migration.Version).First(&existing).Error; err != nil {
			return fmt.Errorf("database migration failed: verify concurrent version %d (%s): %w", migration.Version, migration.Name, err)
		}
		if existing.Name != migration.Name || existing.Checksum != checksum {
			return fmt.Errorf("database migration failed: concurrent version %d (%s) has different metadata", migration.Version, migration.Name)
		}
		return nil
	})
}
