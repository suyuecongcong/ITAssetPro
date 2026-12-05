package model

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAIToolGovernanceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ai-governance.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open SQLite database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := PrepareDatabaseSchema(db, true); err != nil {
		t.Fatalf("prepare database schema: %v", err)
	}
	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })
	return db
}

func TestAIToolAuditDatabaseImmutability(t *testing.T) {
	createAudit := func(t *testing.T, db *gorm.DB, traceID string) AIToolAuditLog {
		t.Helper()
		row := AIToolAuditLog{
			TraceID: traceID, UserID: 8201, ToolKey: "asset.my.list", ToolVersion: 1,
			OperationType: AIToolOperationRead, ExecutionStatus: "succeeded", CreatedAt: time.Now().UTC(),
		}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("insert audit row: %v", err)
		}
		return row
	}
	assertUnchanged := func(t *testing.T, db *gorm.DB, before AIToolAuditLog) {
		t.Helper()
		var after AIToolAuditLog
		if err := db.First(&after, before.ID).Error; err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("audit row changed\nbefore=%#v\nafter=%#v\nerr=%v", before, after, err)
		}
	}

	t.Run("normal/database trigger permits audit inserts", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		row := createAudit(t, db, "round-two-insert")
		assertUnchanged(t, db, row)
	})

	t.Run("normal/postgres migration installs update and delete guards", func(t *testing.T) {
		var migration *databaseMigration
		for _, candidate := range databaseMigrations() {
			if candidate.Name == "enforce_ai_tool_audit_immutability" {
				copy := candidate
				migration = &copy
				break
			}
		}
		if migration == nil {
			t.Fatal("audit immutability migration is not registered")
		}
		statements := strings.ToUpper(strings.Join(migration.PostgresStatements, "\n"))
		for _, fragment := range []string{"CREATE TRIGGER", "BEFORE UPDATE", "BEFORE DELETE", "RAISE EXCEPTION"} {
			if !strings.Contains(statements, fragment) {
				t.Fatalf("postgres audit guard statements missing %q: %s", fragment, statements)
			}
		}
	})

	t.Run("boundary/raw SQL update is rejected and preserves the full row", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		before := createAudit(t, db, "round-two-raw-update")
		if err := db.Exec("UPDATE ai_tool_audit_logs SET execution_status = ? WHERE id = ?", "failed", before.ID).Error; err == nil {
			t.Fatal("raw audit update unexpectedly succeeded")
		}
		assertUnchanged(t, db, before)
	})

	t.Run("boundary/SkipHooks UpdateColumn is rejected and preserves the full row", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		before := createAudit(t, db, "round-two-skip-hooks-update")
		err := db.Session(&gorm.Session{SkipHooks: true}).Model(&AIToolAuditLog{}).
			Where("id = ?", before.ID).UpdateColumn("execution_status", "failed").Error
		if err == nil {
			t.Fatal("SkipHooks UpdateColumn unexpectedly succeeded")
		}
		assertUnchanged(t, db, before)
	})

	t.Run("boundary/raw SQL delete is rejected and preserves the row", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		before := createAudit(t, db, "round-two-raw-delete")
		if err := db.Exec("DELETE FROM ai_tool_audit_logs WHERE id = ?", before.ID).Error; err == nil {
			t.Fatal("raw audit delete unexpectedly succeeded")
		}
		assertUnchanged(t, db, before)
	})

	t.Run("error/SkipHooks Unscoped delete is rejected and preserves the row", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		before := createAudit(t, db, "round-two-skip-hooks-delete")
		err := db.Session(&gorm.Session{SkipHooks: true}).Unscoped().Where("id = ?", before.ID).Delete(&AIToolAuditLog{}).Error
		if err == nil {
			t.Fatal("SkipHooks Unscoped delete unexpectedly succeeded")
		}
		assertUnchanged(t, db, before)
	})
}

func createGovernedLogicalTool(t *testing.T, db *gorm.DB, name string) ToolDefinition {
	t.Helper()
	tool := ToolDefinition{
		Name:        name,
		Title:       "Governed test tool",
		Description: "Test-only governed tool",
		Endpoint:    "/legacy/display-only",
		Method:      "GET",
	}
	if err := db.Create(&tool).Error; err != nil {
		t.Fatalf("create logical tool: %v", err)
	}
	return tool
}

func validAIToolVersion() AIToolVersion {
	return AIToolVersion{
		ImplementationKey:    "asset.my.list",
		OperationType:        AIToolOperationRead,
		RiskLevel:            AIToolRiskNormal,
		RequiredPermissions:  `["asset.self.read"]`,
		InputSchema:          `{"type":"object"}`,
		ParameterPolicy:      `{"allowed":[]}`,
		OutputPolicy:         `{"allow":[]}`,
		ConfirmationRequired: false,
		ReviewStatus:         AIToolReviewPendingReview,
	}
}

func TestAIToolGovernance(t *testing.T) {
	t.Run("normal/approved_version_becomes_active_and_executable", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.approved")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		if _, operationErr := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); operationErr != nil {
			t.Fatalf("approve version: %v", operationErr)
		}
		if operationErr := db.Model(&ToolDefinition{}).Where("id = ?", tool.ID).Update("ai_enabled", true).Error; operationErr != nil {
			t.Fatalf("enable logical tool: %v", operationErr)
		}
		logical, executable, err := LoadExecutableAIToolVersion(db, tool.Name)
		if err != nil {
			t.Fatalf("load executable version: %v", err)
		}
		if logical.ActiveVersionID == nil || *logical.ActiveVersionID != version.ID || executable.ID != version.ID {
			t.Fatalf("active version = %#v, executable = %#v, want version %d", logical.ActiveVersionID, executable.ID, version.ID)
		}
	})

	t.Run("normal/editing_approved_version_creates_pending_version_two", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.edit")
		first, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create first version: %v", err)
		}
		if _, operationErr := ReviewAIToolVersion(db, first.ID, 42, AIToolReviewApproved); operationErr != nil {
			t.Fatalf("approve first version: %v", operationErr)
		}
		draft := validAIToolVersion()
		draft.ImplementationKey = "asset.my.detail"
		second, err := CreateAIToolVersion(db, tool.ID, 17, draft)
		if err != nil {
			t.Fatalf("create edited version: %v", err)
		}
		var logical ToolDefinition
		if err := db.First(&logical, tool.ID).Error; err != nil {
			t.Fatalf("reload logical tool: %v", err)
		}
		if second.Version != 2 || second.ReviewStatus != AIToolReviewPendingReview || logical.ActiveVersionID == nil || *logical.ActiveVersionID != first.ID {
			t.Fatalf("version two = %#v, active version = %#v, want pending version 2 and active %d", second, logical.ActiveVersionID, first.ID)
		}
	})

	t.Run("boundary/legacy_tool_without_active_version_is_not_executable", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "legacy.unreviewed")
		if err := db.Model(&ToolDefinition{}).Where("id = ?", tool.ID).Update("ai_enabled", true).Error; err != nil {
			t.Fatalf("enable legacy tool: %v", err)
		}
		if _, _, err := LoadExecutableAIToolVersion(db, tool.Name); err == nil {
			t.Fatal("legacy tool without active version was executable")
		}
	})

	t.Run("boundary/approved_active_version_is_not_executable_when_disabled", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.disabled")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err != nil {
			t.Fatalf("approve version: %v", err)
		}
		if _, _, err := LoadExecutableAIToolVersion(db, tool.Name); err == nil {
			t.Fatal("disabled approved tool was executable")
		}
	})

	t.Run("boundary/approving_active_version_is_idempotent", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.idempotent")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		first, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved)
		if err != nil {
			t.Fatalf("initial approval: %v", err)
		}
		second, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved)
		if err != nil {
			t.Fatalf("repeat approval: %v", err)
		}
		if second.ID != first.ID || second.ReviewedBy == nil || *second.ReviewedBy != 42 {
			t.Fatalf("repeat approval changed version unexpectedly: %#v", second)
		}
	})

	t.Run("boundary/governed_seed_is_idempotent_with_exact_independent_catalog", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		expected := []struct {
			key, operation, risk, permission string
			confirmation                     bool
		}{
			{"asset.my.list", "read", "normal", "asset.self.read", false},
			{"asset.my.detail", "read", "sensitive", "asset.self.read", false},
			{"asset.my.assignment_history", "read", "sensitive", "asset.self.read", false},
			{"asset.my.flow_history", "read", "sensitive", "asset.self.read", false},
			{"asset.scoped.list", "read", "sensitive", "asset.scope.read", false},
			{"asset.scoped.detail", "read", "sensitive", "asset.scope.read", false},
			{"asset.assignable.users", "read", "sensitive", "asset.assign", false},
			{"asset.assignable.departments", "read", "normal", "asset.assign", false},
			{"asset.assignable.locations", "read", "normal", "asset.assign", false},
			{"workflow.my.pending", "read", "sensitive", "workflow.self.read", false},
			{"workflow.my.detail", "read", "sensitive", "workflow.self.read", false},
			{"asset.return.request", "write", "high", "asset.return.self", true},
			{"asset.assign", "write", "high", "asset.assign", true},
			{"workflow.approve", "write", "high", "workflow.handle", true},
			{"workflow.reject", "write", "high", "workflow.handle", true},
		}
		keys := make([]string, 0, len(expected))
		for _, item := range expected {
			keys = append(keys, item.key)
		}
		if err := EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("first governed seed: %v", err)
		}
		if err := EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("second governed seed: %v", err)
		}
		var tools []ToolDefinition
		if err := db.Where("name IN ?", keys).Find(&tools).Error; err != nil {
			t.Fatalf("load governed tools: %v", err)
		}
		if len(tools) != len(expected) {
			t.Fatalf("governed logical tool count = %d, want %d", len(tools), len(expected))
		}
		toolByID := make(map[int64]ToolDefinition, len(tools))
		toolIDs := make([]int64, 0, len(tools))
		for _, tool := range tools {
			toolByID[tool.ID] = tool
			toolIDs = append(toolIDs, tool.ID)
		}
		var versions []AIToolVersion
		if err := db.Where("tool_definition_id IN ? AND version = ?", toolIDs, 1).Find(&versions).Error; err != nil {
			t.Fatalf("load governed versions: %v", err)
		}
		if len(versions) != len(expected) {
			t.Fatalf("governed first-version count = %d, want %d", len(versions), len(expected))
		}
		for _, tool := range tools {
			if tool.AIEnabled || tool.ActiveVersionID != nil {
				t.Fatalf("seeded logical tool %q is enabled or active: %#v", tool.Name, tool)
			}
		}
		versionByKey := make(map[string]AIToolVersion, len(versions))
		for _, version := range versions {
			versionByKey[toolByID[version.ToolDefinitionID].Name] = version
		}
		for _, item := range expected {
			version, ok := versionByKey[item.key]
			if !ok {
				t.Fatalf("seed omitted %q", item.key)
			}
			if version.ImplementationKey != item.key || version.OperationType != item.operation || version.RiskLevel != item.risk || version.RequiredPermissions != `["`+item.permission+`"]` || version.ConfirmationRequired != item.confirmation || version.ReviewStatus != AIToolReviewPendingReview {
				t.Fatalf("seeded version for %q = %#v, does not match independent catalog", item.key, version)
			}
		}
	})

	t.Run("boundary/repeated_seed_preserves_approved_enabled_governed_version", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		if err := EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("first governed seed: %v", err)
		}
		var tool ToolDefinition
		if err := db.Where("name = ?", "asset.my.list").First(&tool).Error; err != nil {
			t.Fatalf("load seeded tool: %v", err)
		}
		var version AIToolVersion
		if err := db.Where("tool_definition_id = ? AND version = ?", tool.ID, 1).First(&version).Error; err != nil {
			t.Fatalf("load seeded version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err != nil {
			t.Fatalf("approve seeded version: %v", err)
		}
		if err := db.Model(&ToolDefinition{}).Where("id = ?", tool.ID).Update("ai_enabled", true).Error; err != nil {
			t.Fatalf("enable seeded tool: %v", err)
		}
		if err := EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("repeat governed seed: %v", err)
		}
		if err := db.First(&tool, tool.ID).Error; err != nil {
			t.Fatalf("reload seeded tool: %v", err)
		}
		if err := db.First(&version, version.ID).Error; err != nil {
			t.Fatalf("reload seeded version: %v", err)
		}
		if !tool.AIEnabled || tool.ActiveVersionID == nil || *tool.ActiveVersionID != version.ID || version.ReviewStatus != AIToolReviewApproved {
			t.Fatalf("repeat seed overwrote approval or activation: tool=%#v version=%#v", tool, version)
		}
	})

	t.Run("boundary/seeding_leaves_legacy_and_new_tools_inactive", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		legacy := createGovernedLogicalTool(t, db, "assets_count")
		newTool := createGovernedLogicalTool(t, db, "unrelated.new.tool")
		if err := EnsureGovernedAIToolDefaults(db); err != nil {
			t.Fatalf("seed governed tools: %v", err)
		}
		for _, id := range []int64{legacy.ID, newTool.ID} {
			var tool ToolDefinition
			if err := db.First(&tool, id).Error; err != nil {
				t.Fatalf("reload tool %d: %v", id, err)
			}
			if tool.AIEnabled || tool.ActiveVersionID != nil {
				t.Fatalf("non-governed tool %q was approved, active, or enabled: %#v", tool.Name, tool)
			}
		}
	})

	t.Run("error/duplicate_tool_version_is_rejected_by_database", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.duplicate")
		first, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create first version: %v", err)
		}
		duplicate := *first
		duplicate.ID = 0
		if err := db.Create(&duplicate).Error; err == nil {
			t.Fatal("duplicate tool version was accepted")
		}
	})

	t.Run("error/unsupported_operation_or_risk_is_rejected", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.enum")
		invalidOperation := validAIToolVersion()
		invalidOperation.OperationType = "delete"
		if _, err := CreateAIToolVersion(db, tool.ID, 17, invalidOperation); err == nil {
			t.Fatal("unsupported operation type was accepted")
		}
		invalidRisk := validAIToolVersion()
		invalidRisk.RiskLevel = "critical"
		if _, err := CreateAIToolVersion(db, tool.ID, 17, invalidRisk); err == nil {
			t.Fatal("unsupported risk level was accepted")
		}
	})

	t.Run("error/write_version_without_confirmation_is_rejected", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.write")
		draft := validAIToolVersion()
		draft.OperationType = AIToolOperationWrite
		draft.RiskLevel = AIToolRiskHigh
		draft.ConfirmationRequired = false
		if _, err := CreateAIToolVersion(db, tool.ID, 17, draft); err == nil {
			t.Fatal("unconfirmed write version was accepted")
		}
	})

	t.Run("error/invalid_policy_json_is_rejected", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		for _, field := range []string{"input", "parameter", "output"} {
			t.Run(field, func(t *testing.T) {
				tool := createGovernedLogicalTool(t, db, "governance.json."+field)
				draft := validAIToolVersion()
				switch field {
				case "input":
					draft.InputSchema = "{"
				case "parameter":
					draft.ParameterPolicy = "{"
				case "output":
					draft.OutputPolicy = "{"
				}
				if _, err := CreateAIToolVersion(db, tool.ID, 17, draft); err == nil {
					t.Fatalf("invalid %s policy JSON was accepted", field)
				}
			})
		}
	})

	t.Run("error/rejected_version_cannot_transition_to_approved", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.rejected")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewRejected); err != nil {
			t.Fatalf("reject version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err == nil {
			t.Fatal("rejected version transitioned to approved")
		}
	})

	t.Run("boundary/replaying_governance_migration_preserves_governed_tool_state", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "governance.replay")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err != nil {
			t.Fatalf("approve version: %v", err)
		}
		if err := db.Model(&ToolDefinition{}).Where("id = ?", tool.ID).Update("ai_enabled", true).Error; err != nil {
			t.Fatalf("enable governed tool: %v", err)
		}
		if err := db.Table(schemaMigrationsTable).Where("version = ?", int64(202609090001)).Delete(&appliedDatabaseMigration{}).Error; err != nil {
			t.Fatalf("remove applied governance migration: %v", err)
		}
		if err := RunDatabaseMigrations(db); err != nil {
			t.Fatalf("replay governance migration: %v", err)
		}
		var reloaded ToolDefinition
		if err := db.First(&reloaded, tool.ID).Error; err != nil {
			t.Fatalf("reload governed tool after replay: %v", err)
		}
		if !reloaded.AIEnabled || reloaded.ActiveVersionID == nil || *reloaded.ActiveVersionID != version.ID {
			t.Fatalf("migration replay lost governed state: %#v", reloaded)
		}
	})
}

func TestAIActionProposal(t *testing.T) {
	t.Run("normal/create_persists_default_expiry_and_immutable_payload", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		before := time.Now().UTC().Truncate(time.Second)
		proposal, err := CreateAIActionProposal(db, AIActionProposal{
			ID:               "proposal-test-id",
			SessionID:        "session-test-id",
			UserID:           17,
			ToolVersionID:    23,
			Action:           "asset.return.request",
			ResourceType:     "it_asset",
			ResourceID:       "88",
			NormalizedParams: `{"reason":"refresh"}`,
			Summary:          `{"asset":"A-88"}`,
			ParamsHash:       "hash-one",
			ResourceVersion:  "resource-v1",
		})
		if err != nil {
			t.Fatalf("create proposal: %v", err)
		}
		after := time.Now().UTC().Truncate(time.Second)
		if proposal.Status != AIActionProposalPendingConfirmation {
			t.Fatalf("proposal status = %q, want pending confirmation", proposal.Status)
		}
		if proposal.ExpiresAt.Nanosecond() != 0 {
			t.Fatalf("proposal expiry has sub-second precision: %v", proposal.ExpiresAt)
		}
		if proposal.ExpiresAt.Before(before.Add(5*time.Minute)) || proposal.ExpiresAt.After(after.Add(5*time.Minute)) {
			t.Fatalf("proposal expiry = %v, want five minutes after [%v, %v]", proposal.ExpiresAt, before, after)
		}
		var reloaded AIActionProposal
		if err := db.Where("id = ?", proposal.ID).First(&reloaded).Error; err != nil {
			t.Fatalf("reload persisted proposal: %v", err)
		}
		if reloaded.NormalizedParams != proposal.NormalizedParams || reloaded.Summary != proposal.Summary || reloaded.ParamsHash != proposal.ParamsHash || reloaded.ResourceVersion != proposal.ResourceVersion || reloaded.ExpiresAt.Nanosecond() != 0 {
			t.Fatalf("reloaded proposal = %#v, immutable payload or precision was not persisted", reloaded)
		}
	})

	t.Run("normal/pending_proposal_transitions_to_executing_then_succeeds", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-transition"))
		if err != nil {
			t.Fatalf("create proposal: %v", err)
		}
		executing, err := TransitionAIActionProposal(db, proposal.ID, AIActionProposalExecuting)
		if err != nil {
			t.Fatalf("transition to executing: %v", err)
		}
		if executing.ConfirmedAt == nil || executing.ExecutedAt != nil {
			t.Fatalf("executing proposal timestamps = %#v, want confirmed only", executing)
		}
		completed, err := FinalizeAIActionProposal(db, proposal.ID, AIActionProposalSucceeded, `{"asset":"A-88"}`, "A-88", "")
		if err != nil {
			t.Fatalf("finalize as succeeded: %v", err)
		}
		if completed.Status != AIActionProposalSucceeded || completed.ExecutedAt == nil {
			t.Fatalf("completed proposal = %#v, want succeeded with execution time", completed)
		}
		var reloaded AIActionProposal
		if err := db.Where("id = ?", proposal.ID).First(&reloaded).Error; err != nil {
			t.Fatalf("reload completed proposal: %v", err)
		}
		if reloaded.ConfirmedAt == nil || reloaded.ExecutedAt == nil || !reloaded.ConfirmedAt.Equal(*executing.ConfirmedAt) || !reloaded.ExecutedAt.Equal(*completed.ExecutedAt) {
			t.Fatalf("persisted lifecycle timestamps = %#v, want confirmed=%v executed=%v", reloaded, executing.ConfirmedAt, completed.ExecutedAt)
		}
	})

	t.Run("boundary/duplicate_proposal_primary_key_is_rejected", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		if _, err := CreateAIActionProposal(db, validAIActionProposal("proposal-duplicate")); err != nil {
			t.Fatalf("create first proposal: %v", err)
		}
		if _, err := CreateAIActionProposal(db, validAIActionProposal("proposal-duplicate")); err == nil {
			t.Fatal("duplicate proposal ID was accepted")
		}
	})

	t.Run("error/illegal_proposal_state_transition_is_rejected", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-invalid-transition"))
		if err != nil {
			t.Fatalf("create proposal: %v", err)
		}
		if _, err := TransitionAIActionProposal(db, proposal.ID, AIActionProposalSucceeded); err == nil {
			t.Fatal("pending proposal transitioned directly to succeeded")
		}
	})
}

func TestAIToolVersionImmutability(t *testing.T) {
	t.Run("normal/review_api_persists_the_only_legal_review_transition", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "version.review.legal")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		reviewed, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved)
		if err != nil {
			t.Fatalf("review version: %v", err)
		}
		var persisted AIToolVersion
		if err := db.First(&persisted, version.ID).Error; err != nil {
			t.Fatalf("reload reviewed version: %v", err)
		}
		if persisted.ReviewStatus != AIToolReviewApproved || persisted.ReviewedBy == nil || *persisted.ReviewedBy != 42 || persisted.ReviewedAt == nil || reviewed.ReviewedAt == nil || !persisted.ReviewedAt.Equal(*reviewed.ReviewedAt) {
			t.Fatalf("persisted legal review = %#v, want approved reviewed snapshot", persisted)
		}
	})

	immutableFields := []struct {
		name       string
		column     string
		value      func(AIToolVersion) interface{}
		mutateSave func(*AIToolVersion)
	}{
		{"id", "id", func(v AIToolVersion) interface{} { return v.ID + 1000 }, func(v *AIToolVersion) { v.ID += 1000 }},
		{"tool_definition_id", "tool_definition_id", func(v AIToolVersion) interface{} { return v.ToolDefinitionID + 1000 }, func(v *AIToolVersion) { v.ToolDefinitionID += 1000 }},
		{"version", "version", func(v AIToolVersion) interface{} { return v.Version + 1 }, func(v *AIToolVersion) { v.Version++ }},
		{"implementation_key", "implementation_key", func(AIToolVersion) interface{} { return "asset.assign" }, func(v *AIToolVersion) { v.ImplementationKey = "asset.assign" }},
		{"operation_type", "operation_type", func(AIToolVersion) interface{} { return AIToolOperationWrite }, func(v *AIToolVersion) { v.OperationType = AIToolOperationWrite }},
		{"risk_level", "risk_level", func(AIToolVersion) interface{} { return AIToolRiskHigh }, func(v *AIToolVersion) { v.RiskLevel = AIToolRiskHigh }},
		{"required_permissions", "required_permissions", func(AIToolVersion) interface{} { return `["asset.assign"]` }, func(v *AIToolVersion) { v.RequiredPermissions = `["asset.assign"]` }},
		{"input_schema", "input_schema", func(AIToolVersion) interface{} { return `{"type":"string"}` }, func(v *AIToolVersion) { v.InputSchema = `{"type":"string"}` }},
		{"parameter_policy", "parameter_policy", func(AIToolVersion) interface{} { return `{"allowed":["unexpected"]}` }, func(v *AIToolVersion) { v.ParameterPolicy = `{"allowed":["unexpected"]}` }},
		{"output_policy", "output_policy", func(AIToolVersion) interface{} { return `{"allow":["secret"]}` }, func(v *AIToolVersion) { v.OutputPolicy = `{"allow":["secret"]}` }},
		{"confirmation_required", "confirmation_required", func(AIToolVersion) interface{} { return true }, func(v *AIToolVersion) { v.ConfirmationRequired = true }},
		{"review_status", "review_status", func(AIToolVersion) interface{} { return AIToolReviewRejected }, func(v *AIToolVersion) { v.ReviewStatus = AIToolReviewRejected }},
		{"reviewed_by", "reviewed_by", func(AIToolVersion) interface{} { return int64(99) }, func(v *AIToolVersion) { reviewer := int64(99); v.ReviewedBy = &reviewer }},
		{"reviewed_at", "reviewed_at", func(AIToolVersion) interface{} { return time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }, func(v *AIToolVersion) {
			reviewedAt := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
			v.ReviewedAt = &reviewedAt
		}},
		{"created_by", "created_by", func(AIToolVersion) interface{} { return int64(99) }, func(v *AIToolVersion) { v.CreatedBy = 99 }},
		{"created_at", "created_at", func(AIToolVersion) interface{} { return time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }, func(v *AIToolVersion) { v.CreatedAt = time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }},
		{"updated_at", "updated_at", func(AIToolVersion) interface{} { return time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }, func(v *AIToolVersion) { v.UpdatedAt = time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }},
	}
	for _, tc := range immutableFields {
		t.Run("error/save_cannot_rewrite_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			created := approvedAIToolVersion(t, db, "version-save-field-"+tc.name)
			var before AIToolVersion
			if err := db.First(&before, created.ID).Error; err != nil {
				t.Fatalf("load version before rejected update: %v", err)
			}
			changed := before
			tc.mutateSave(&changed)
			err := db.Save(&changed).Error
			if err == nil {
				t.Errorf("Save rewrote immutable %s", tc.name)
			}
			var after AIToolVersion
			if err := db.First(&after, before.ID).Error; err != nil {
				t.Fatalf("reload version after rejected Save: %v", err)
			}
			if !reflect.DeepEqual(after, before) {
				t.Fatalf("rejected %s Save partially changed row: before=%#v after=%#v", tc.name, before, after)
			}
		})

		t.Run("error/update_cannot_rewrite_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			created := approvedAIToolVersion(t, db, "version-update-field-"+tc.name)
			var before AIToolVersion
			if err := db.First(&before, created.ID).Error; err != nil {
				t.Fatalf("load version before rejected update: %v", err)
			}
			err := db.Model(&AIToolVersion{}).Where("id = ?", before.ID).Update(tc.column, tc.value(before)).Error
			if err == nil {
				t.Errorf("direct update rewrote immutable %s", tc.name)
			}
			var after AIToolVersion
			if err := db.First(&after, before.ID).Error; err != nil {
				t.Fatalf("reload version after rejected update: %v", err)
			}
			if !reflect.DeepEqual(after, before) {
				t.Fatalf("rejected %s update partially changed row: before=%#v after=%#v", tc.name, before, after)
			}
		})
	}
}

func TestAIActionProposalImmutableSnapshot(t *testing.T) {
	immutableFields := []struct {
		name       string
		column     string
		value      func(AIActionProposal) interface{}
		mutateSave func(*AIActionProposal)
	}{
		{"id", "id", func(AIActionProposal) interface{} { return "other-proposal" }, func(p *AIActionProposal) { p.ID = "other-proposal" }},
		{"session_id", "session_id", func(AIActionProposal) interface{} { return "other-session" }, func(p *AIActionProposal) { p.SessionID = "other-session" }},
		{"user_id", "user_id", func(AIActionProposal) interface{} { return int64(99) }, func(p *AIActionProposal) { p.UserID = 99 }},
		{"tool_version_id", "tool_version_id", func(AIActionProposal) interface{} { return int64(77) }, func(p *AIActionProposal) { p.ToolVersionID = 77 }},
		{"action", "action", func(AIActionProposal) interface{} { return "asset.assign" }, func(p *AIActionProposal) { p.Action = "asset.assign" }},
		{"resource_type", "resource_type", func(AIActionProposal) interface{} { return "workflow" }, func(p *AIActionProposal) { p.ResourceType = "workflow" }},
		{"resource_id", "resource_id", func(AIActionProposal) interface{} { return "other-resource" }, func(p *AIActionProposal) { p.ResourceID = "other-resource" }},
		{"normalized_params", "normalized_params", func(AIActionProposal) interface{} { return `{"reason":"changed"}` }, func(p *AIActionProposal) { p.NormalizedParams = `{"reason":"changed"}` }},
		{"summary", "summary", func(AIActionProposal) interface{} { return `{"asset":"changed"}` }, func(p *AIActionProposal) { p.Summary = `{"asset":"changed"}` }},
		{"params_hash", "params_hash", func(AIActionProposal) interface{} { return "other-hash" }, func(p *AIActionProposal) { p.ParamsHash = "other-hash" }},
		{"resource_version", "resource_version", func(AIActionProposal) interface{} { return "resource-v2" }, func(p *AIActionProposal) { p.ResourceVersion = "resource-v2" }},
		{"status", "status", func(AIActionProposal) interface{} { return AIActionProposalSucceeded }, func(p *AIActionProposal) { p.Status = AIActionProposalSucceeded }},
		{"expires_at", "expires_at", func(p AIActionProposal) interface{} { return p.ExpiresAt.Add(time.Hour) }, func(p *AIActionProposal) { p.ExpiresAt = p.ExpiresAt.Add(time.Hour) }},
		{"confirmed_at", "confirmed_at", func(AIActionProposal) interface{} { return time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }, func(p *AIActionProposal) {
			confirmedAt := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
			p.ConfirmedAt = &confirmedAt
		}},
		{"executed_at", "executed_at", func(AIActionProposal) interface{} { return time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) }, func(p *AIActionProposal) {
			executedAt := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
			p.ExecutedAt = &executedAt
		}},
		{"result_snapshot", "result_snapshot", func(AIActionProposal) interface{} { return `{"forged":true}` }, func(p *AIActionProposal) { p.ResultSnapshot = `{"forged":true}` }},
		{"result_reference", "result_reference", func(AIActionProposal) interface{} { return "forged-reference" }, func(p *AIActionProposal) { p.ResultReference = "forged-reference" }},
		{"error_code", "error_code", func(AIActionProposal) interface{} { return "FORGED" }, func(p *AIActionProposal) { p.ErrorCode = "FORGED" }},
		{"created_at", "created_at", func(p AIActionProposal) interface{} { return p.CreatedAt.Add(time.Hour) }, func(p *AIActionProposal) { p.CreatedAt = p.CreatedAt.Add(time.Hour) }},
		{"updated_at", "updated_at", func(p AIActionProposal) interface{} { return p.UpdatedAt.Add(time.Hour) }, func(p *AIActionProposal) { p.UpdatedAt = p.UpdatedAt.Add(time.Hour) }},
	}
	for _, tc := range immutableFields {
		t.Run("error/save_cannot_rewrite_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			created, err := CreateAIActionProposal(db, validAIActionProposal("proposal-save-field-"+tc.name))
			if err != nil {
				t.Fatalf("create proposal: %v", err)
			}
			var before AIActionProposal
			if operationErr := db.Where("id = ?", created.ID).First(&before).Error; operationErr != nil {
				t.Fatalf("load proposal before rejected update: %v", operationErr)
			}
			changed := before
			tc.mutateSave(&changed)
			err = db.Save(&changed).Error
			if err == nil {
				t.Errorf("Save rewrote immutable %s", tc.name)
			}
			var after AIActionProposal
			if err := db.Where("id = ?", before.ID).First(&after).Error; err != nil {
				t.Fatalf("reload proposal after rejected Save: %v", err)
			}
			if !reflect.DeepEqual(after, before) {
				t.Fatalf("rejected %s Save partially changed row: before=%#v after=%#v", tc.name, before, after)
			}
		})

		t.Run("error/update_cannot_rewrite_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			created, err := CreateAIActionProposal(db, validAIActionProposal("proposal-update-field-"+tc.name))
			if err != nil {
				t.Fatalf("create proposal: %v", err)
			}
			var before AIActionProposal
			if operationErr := db.Where("id = ?", created.ID).First(&before).Error; operationErr != nil {
				t.Fatalf("load proposal before rejected update: %v", operationErr)
			}
			err = db.Model(&AIActionProposal{}).Where("id = ?", before.ID).Update(tc.column, tc.value(before)).Error
			if err == nil {
				t.Errorf("direct update rewrote immutable %s", tc.name)
			}
			var after AIActionProposal
			if err := db.Where("id = ?", before.ID).First(&after).Error; err != nil {
				t.Fatalf("reload proposal after rejected update: %v", err)
			}
			if !reflect.DeepEqual(after, before) {
				t.Fatalf("rejected %s update partially changed row: before=%#v after=%#v", tc.name, before, after)
			}
		})
	}

	t.Run("boundary/confirmation_time_is_persisted_only_when_execution_begins", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-confirmed-at"))
		if err != nil {
			t.Fatalf("create proposal: %v", err)
		}
		executing, err := TransitionAIActionProposal(db, proposal.ID, AIActionProposalExecuting)
		if err != nil {
			t.Fatalf("transition to executing: %v", err)
		}
		var persisted AIActionProposal
		if err := db.Where("id = ?", proposal.ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload executing proposal: %v", err)
		}
		if executing.ConfirmedAt == nil || persisted.ConfirmedAt == nil || persisted.ExecutedAt != nil || !persisted.ConfirmedAt.Equal(*executing.ConfirmedAt) {
			t.Fatalf("executing timestamps = %#v, want persisted confirmation only", persisted)
		}
	})
}

func TestAIActionProposalRoundThreeGuards(t *testing.T) {
	creationFields := []struct {
		name   string
		mutate func(*AIActionProposal)
	}{
		{"status", func(p *AIActionProposal) { p.Status = AIActionProposalSucceeded }},
		{"confirmed_at", func(p *AIActionProposal) { now := time.Now().UTC(); p.ConfirmedAt = &now }},
		{"executed_at", func(p *AIActionProposal) { now := time.Now().UTC(); p.ExecutedAt = &now }},
		{"result_snapshot", func(p *AIActionProposal) { p.ResultSnapshot = `{"forged":true}` }},
		{"result_reference", func(p *AIActionProposal) { p.ResultReference = "forged" }},
		{"error_code", func(p *AIActionProposal) { p.ErrorCode = "FORGED" }},
	}
	for _, tc := range creationFields {
		t.Run("error/create_wrapper_rejects_prefilled_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			proposal := validAIActionProposal("proposal-prefilled-" + tc.name)
			tc.mutate(&proposal)
			if _, err := CreateAIActionProposal(db, proposal); err == nil {
				t.Errorf("prefilled %s was accepted", tc.name)
			}
			var count int64
			if err := db.Model(&AIActionProposal{}).Where("id = ?", proposal.ID).Count(&count).Error; err != nil {
				t.Fatalf("count rejected proposal: %v", err)
			}
			if count != 0 {
				t.Fatalf("rejected %s proposal was persisted", tc.name)
			}
		})
	}
	t.Run("normal/finalize_persists_legal_terminal_result", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-finalize"))
		if err != nil {
			t.Fatal(err)
		}
		if _, operationErr := TransitionAIActionProposal(db, proposal.ID, AIActionProposalExecuting); operationErr != nil {
			t.Fatal(operationErr)
		}
		final, err := FinalizeAIActionProposal(db, proposal.ID, AIActionProposalSucceeded, `{"workflow":"W-1"}`, "W-1", "")
		if err != nil {
			t.Fatal(err)
		}
		if final.Status != AIActionProposalSucceeded || final.ExecutedAt == nil || final.ResultReference != "W-1" {
			t.Fatalf("finalized proposal = %#v", final)
		}
	})
	t.Run("error/stale_proposal_cas_conflict_is_rejected", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-stale"))
		if err != nil {
			t.Fatal(err)
		}
		aiActionProposalBeforeCAS = func(tx *gorm.DB, p *AIActionProposal) error {
			return tx.Exec("UPDATE ai_action_proposals SET status = ? WHERE id = ?", AIActionProposalCancelled, p.ID).Error
		}
		t.Cleanup(func() { aiActionProposalBeforeCAS = nil })
		if _, err := TransitionAIActionProposal(db, proposal.ID, AIActionProposalExecuting); err == nil {
			t.Fatal("stale proposal CAS succeeded")
		}
	})
}

func TestAIActionProposalRoundFourGuards(t *testing.T) {
	for _, terminalStatus := range []string{AIActionProposalSucceeded, AIActionProposalFailed} {
		t.Run("boundary/generic_transition_cannot_finalize_as_"+terminalStatus, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-generic-"+terminalStatus))
			if err != nil {
				t.Fatalf("create proposal: %v", err)
			}
			if _, err := TransitionAIActionProposal(db, proposal.ID, AIActionProposalExecuting); err != nil {
				t.Fatalf("transition proposal to executing: %v", err)
			}
			var before AIActionProposal
			if err := db.Where("id = ?", proposal.ID).First(&before).Error; err != nil {
				t.Fatalf("load executing proposal: %v", err)
			}
			if _, err := TransitionAIActionProposal(db, proposal.ID, terminalStatus); err == nil {
				t.Errorf("generic transition finalized executing proposal as %s", terminalStatus)
			}
			var after AIActionProposal
			if err := db.Where("id = ?", proposal.ID).First(&after).Error; err != nil {
				t.Fatalf("reload proposal after rejected terminal transition: %v", err)
			}
			if !reflect.DeepEqual(after, before) {
				t.Fatalf("rejected generic terminal transition changed proposal: before=%#v after=%#v", before, after)
			}
		})
	}

	serverFields := []struct {
		name   string
		mutate func(*AIActionProposal)
	}{
		{"confirmed_at", func(p *AIActionProposal) { now := time.Now().UTC(); p.ConfirmedAt = &now }},
		{"executed_at", func(p *AIActionProposal) { now := time.Now().UTC(); p.ExecutedAt = &now }},
		{"result_snapshot", func(p *AIActionProposal) { p.ResultSnapshot = `{"forged":true}` }},
		{"result_reference", func(p *AIActionProposal) { p.ResultReference = "forged" }},
		{"error_code", func(p *AIActionProposal) { p.ErrorCode = "FORGED" }},
	}
	for _, tc := range serverFields {
		t.Run("normal/new_then_direct_create_clears_prefilled_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			input := validAIActionProposal("proposal-new-direct-" + tc.name)
			tc.mutate(&input)
			proposal := NewAIActionProposal(input)
			if err := db.Create(&proposal).Error; err != nil {
				t.Fatalf("direct create initialized proposal: %v", err)
			}
			var persisted AIActionProposal
			if err := db.Where("id = ?", proposal.ID).First(&persisted).Error; err != nil {
				t.Fatalf("reload directly created proposal: %v", err)
			}
			if persisted.Status != AIActionProposalPendingConfirmation || persisted.ConfirmedAt != nil || persisted.ExecutedAt != nil || persisted.ResultSnapshot != "" || persisted.ResultReference != "" || persisted.ErrorCode != "" {
				t.Fatalf("constructor allowed prefilled %s to persist: %#v", tc.name, persisted)
			}
		})

		t.Run("error/before_create_rejects_post_constructor_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			proposal := NewAIActionProposal(validAIActionProposal("proposal-hook-" + tc.name))
			tc.mutate(&proposal)
			if err := db.Create(&proposal).Error; err == nil {
				t.Errorf("direct create persisted forged %s", tc.name)
			}
			var count int64
			if err := db.Model(&AIActionProposal{}).Where("id = ?", proposal.ID).Count(&count).Error; err != nil {
				t.Fatalf("count proposal after rejected create: %v", err)
			}
			if count != 0 {
				t.Fatalf("rejected forged %s proposal was persisted", tc.name)
			}
		})
	}
}

func TestAIToolVersionRoundFourGuards(t *testing.T) {
	for _, tc := range []struct {
		name      string
		setForged func(*AIToolVersion, time.Time)
		persisted func(AIToolVersion) time.Time
	}{
		{"created_at", func(v *AIToolVersion, forged time.Time) { v.CreatedAt = forged }, func(v AIToolVersion) time.Time { return v.CreatedAt }},
		{"updated_at", func(v *AIToolVersion, forged time.Time) { v.UpdatedAt = forged }, func(v AIToolVersion) time.Time { return v.UpdatedAt }},
	} {
		t.Run("normal/create_generates_"+tc.name+"_instead_of_trusting_caller", func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			tool := createGovernedLogicalTool(t, db, "version-audit-time-"+tc.name)
			forged := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
			draft := validAIToolVersion()
			tc.setForged(&draft, forged)
			beforeCreate := time.Now().Add(-time.Second)
			created, err := CreateAIToolVersion(db, tool.ID, 17, draft)
			if err != nil {
				t.Fatalf("create version: %v", err)
			}
			var persisted AIToolVersion
			if err := db.First(&persisted, created.ID).Error; err != nil {
				t.Fatalf("reload version: %v", err)
			}
			auditTime := tc.persisted(persisted)
			if auditTime.Equal(forged) || auditTime.Before(beforeCreate) || auditTime.After(time.Now().Add(time.Second)) {
				t.Fatalf("persisted %s = %v, want database/GORM generated current time", tc.name, auditTime)
			}
		})
	}

	t.Run("boundary/orphan_version_approval_rolls_back_review_snapshot", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "version-orphan-review")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		if err := db.Exec("DELETE FROM tool_definitions WHERE id = ?", tool.ID).Error; err != nil {
			t.Fatalf("remove logical tool to create orphan version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err == nil {
			t.Error("orphan version review succeeded without an active-version target")
		}
		var persisted AIToolVersion
		if err := db.First(&persisted, version.ID).Error; err != nil {
			t.Fatalf("reload orphan version after rejected review: %v", err)
		}
		if persisted.ReviewStatus != AIToolReviewPendingReview || persisted.ReviewedBy != nil || persisted.ReviewedAt != nil {
			t.Fatalf("orphan review was not rolled back: %#v", persisted)
		}
	})
}

func TestAIToolVersionRoundThreeGuards(t *testing.T) {
	t.Run("error/stale_review_cas_conflict_cannot_activate_rejected_version", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "version-stale-review")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatal(err)
		}
		reviewAIToolVersionBeforeCAS = func(tx *gorm.DB, v *AIToolVersion) error {
			return tx.Exec("UPDATE ai_tool_versions SET review_status = ? WHERE id = ?", AIToolReviewRejected, v.ID).Error
		}
		t.Cleanup(func() { reviewAIToolVersionBeforeCAS = nil })
		if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err == nil {
			t.Fatal("stale review CAS succeeded")
		}
		var reloaded ToolDefinition
		if err := db.First(&reloaded, tool.ID).Error; err != nil {
			t.Fatal(err)
		}
		if reloaded.ActiveVersionID != nil {
			t.Fatal("rejected version became active")
		}
	})
}

func TestAIToolVersionRoundFiveGuards(t *testing.T) {
	t.Run("boundary/reapproving_orphan_approved_version_is_rejected_without_changes", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		version := approvedAIToolVersion(t, db, "version-approved-orphan")
		var before AIToolVersion
		if err := db.First(&before, version.ID).Error; err != nil {
			t.Fatalf("load approved version before orphaning: %v", err)
		}
		if err := db.Exec("DELETE FROM tool_definitions WHERE id = ?", before.ToolDefinitionID).Error; err != nil {
			t.Fatalf("remove logical tool: %v", err)
		}

		if _, err := ReviewAIToolVersion(db, before.ID, 42, AIToolReviewApproved); err == nil {
			t.Fatal("reapproving orphan approved version succeeded")
		}

		var after AIToolVersion
		if err := db.First(&after, before.ID).Error; err != nil {
			t.Fatalf("reload approved orphan after rejected review: %v", err)
		}
		if !reflect.DeepEqual(after, before) {
			t.Fatalf("rejected orphan reapproval changed version: before=%#v after=%#v", before, after)
		}
	})

	t.Run("boundary/reapproving_superseded_approved_version_is_rejected_without_changes", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "version-approved-superseded")
		first, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create first version: %v", err)
		}
		if _, operationErr := ReviewAIToolVersion(db, first.ID, 42, AIToolReviewApproved); operationErr != nil {
			t.Fatalf("approve first version: %v", operationErr)
		}
		second, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create second version: %v", err)
		}
		if _, err := ReviewAIToolVersion(db, second.ID, 42, AIToolReviewApproved); err != nil {
			t.Fatalf("approve second version: %v", err)
		}

		var versionBefore AIToolVersion
		if err := db.First(&versionBefore, first.ID).Error; err != nil {
			t.Fatalf("load superseded version: %v", err)
		}
		var toolBefore ToolDefinition
		if err := db.First(&toolBefore, tool.ID).Error; err != nil {
			t.Fatalf("load logical tool before rejected reapproval: %v", err)
		}
		if toolBefore.ActiveVersionID == nil || *toolBefore.ActiveVersionID != second.ID {
			t.Fatalf("active version before reapproval = %#v, want %d", toolBefore.ActiveVersionID, second.ID)
		}

		if _, err := ReviewAIToolVersion(db, first.ID, 42, AIToolReviewApproved); err == nil {
			t.Fatal("reapproving superseded approved version succeeded")
		}

		var versionAfter AIToolVersion
		if err := db.First(&versionAfter, first.ID).Error; err != nil {
			t.Fatalf("reload superseded version after rejected review: %v", err)
		}
		var toolAfter ToolDefinition
		if err := db.First(&toolAfter, tool.ID).Error; err != nil {
			t.Fatalf("reload logical tool after rejected review: %v", err)
		}
		if !reflect.DeepEqual(versionAfter, versionBefore) || !reflect.DeepEqual(toolAfter, toolBefore) {
			t.Fatalf("rejected superseded reapproval changed database: version before=%#v after=%#v tool before=%#v after=%#v", versionBefore, versionAfter, toolBefore, toolAfter)
		}
	})

	t.Run("normal/review_api_updates_and_returns_gorm_updated_at", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		tool := createGovernedLogicalTool(t, db, "version-review-updated-at")
		version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
		if err != nil {
			t.Fatalf("create version: %v", err)
		}
		old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
		if operationErr := db.Exec("UPDATE ai_tool_versions SET updated_at = ? WHERE id = ?", old, version.ID).Error; operationErr != nil {
			t.Fatalf("set old update time for test: %v", operationErr)
		}

		reviewed, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved)
		if err != nil {
			t.Fatalf("review version: %v", err)
		}
		var persisted AIToolVersion
		if err := db.First(&persisted, version.ID).Error; err != nil {
			t.Fatalf("reload reviewed version: %v", err)
		}
		if !persisted.UpdatedAt.After(old) || !reviewed.UpdatedAt.Equal(persisted.UpdatedAt) {
			t.Fatalf("review update time returned=%v persisted=%v, want equal values after %v", reviewed.UpdatedAt, persisted.UpdatedAt, old)
		}
	})
}

func TestAIActionProposalRoundFiveGuards(t *testing.T) {
	t.Run("error/create_wrapper_rejects_blank_resource_version_without_insert", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal := validAIActionProposal("proposal-blank-resource-version-wrapper")
		proposal.ResourceVersion = " \t "
		if _, err := CreateAIActionProposal(db, proposal); err == nil {
			t.Error("create wrapper accepted a blank resource version")
		}
		var count int64
		if err := db.Model(&AIActionProposal{}).Where("id = ?", proposal.ID).Count(&count).Error; err != nil {
			t.Fatalf("count rejected wrapper proposal: %v", err)
		}
		if count != 0 {
			t.Fatalf("blank-resource-version wrapper proposal inserted %d rows, want 0", count)
		}
	})

	t.Run("error/new_then_direct_create_rejects_blank_resource_version_without_insert", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal := validAIActionProposal("proposal-blank-resource-version-direct")
		proposal.ResourceVersion = "\n"
		proposal = NewAIActionProposal(proposal)
		if err := db.Create(&proposal).Error; err == nil {
			t.Error("New followed by direct Create accepted a blank resource version")
		}
		var count int64
		if err := db.Model(&AIActionProposal{}).Where("id = ?", proposal.ID).Count(&count).Error; err != nil {
			t.Fatalf("count rejected direct proposal: %v", err)
		}
		if count != 0 {
			t.Fatalf("blank-resource-version direct proposal inserted %d rows, want 0", count)
		}
	})

	t.Run("normal/new_then_direct_create_validates_and_persists_server_times", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal := NewAIActionProposal(validAIActionProposal("proposal-round-five-direct"))
		if err := db.Create(&proposal).Error; err != nil {
			t.Fatalf("direct create initialized proposal: %v", err)
		}
		var persisted AIActionProposal
		if err := db.Where("id = ?", proposal.ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload directly created proposal: %v", err)
		}
		if persisted.CreatedAt.IsZero() || !persisted.CreatedAt.Equal(persisted.UpdatedAt) || !persisted.ExpiresAt.Equal(persisted.CreatedAt.Add(5*time.Minute)) || persisted.ExpiresAt.Nanosecond() != 0 {
			t.Fatalf("persisted server times = created %v updated %v expires %v", persisted.CreatedAt, persisted.UpdatedAt, persisted.ExpiresAt)
		}
	})

	t.Run("normal/create_wrapper_still_generates_valid_server_times", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		created, err := CreateAIActionProposal(db, validAIActionProposal("proposal-round-five-wrapper"))
		if err != nil {
			t.Fatalf("create proposal through wrapper: %v", err)
		}
		var persisted AIActionProposal
		if err := db.Where("id = ?", created.ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload wrapper-created proposal: %v", err)
		}
		if !created.ExpiresAt.Equal(persisted.ExpiresAt) || !created.CreatedAt.Equal(persisted.CreatedAt) || !created.UpdatedAt.Equal(persisted.UpdatedAt) {
			t.Fatalf("wrapper returned stale server times: returned=%#v persisted=%#v", created, persisted)
		}
	})

	baseFields := []struct {
		name   string
		mutate func(*AIActionProposal)
	}{
		{"id", func(p *AIActionProposal) { p.ID = "   " }},
		{"session_id", func(p *AIActionProposal) { p.SessionID = "" }},
		{"user_id", func(p *AIActionProposal) { p.UserID = 0 }},
		{"tool_version_id", func(p *AIActionProposal) { p.ToolVersionID = 0 }},
		{"action", func(p *AIActionProposal) { p.Action = "\t" }},
		{"resource_type", func(p *AIActionProposal) { p.ResourceType = "" }},
		{"resource_id", func(p *AIActionProposal) { p.ResourceID = "   " }},
		{"normalized_params", func(p *AIActionProposal) { p.NormalizedParams = "" }},
		{"summary", func(p *AIActionProposal) { p.Summary = "" }},
		{"params_hash", func(p *AIActionProposal) { p.ParamsHash = "" }},
	}
	for _, tc := range baseFields {
		t.Run("error/direct_create_rejects_invalid_"+tc.name, func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			proposal := NewAIActionProposal(validAIActionProposal("proposal-invalid-" + tc.name))
			tc.mutate(&proposal)
			if err := db.Create(&proposal).Error; err == nil {
				t.Errorf("direct create accepted invalid %s", tc.name)
			}
			var count int64
			if err := db.Model(&AIActionProposal{}).Count(&count).Error; err != nil {
				t.Fatalf("count proposals after rejected direct create: %v", err)
			}
			if count != 0 {
				t.Fatalf("invalid %s proposal was partially persisted", tc.name)
			}
		})
	}

	serverTimes := []struct {
		name   string
		mutate func(*AIActionProposal)
	}{
		{"expires_at", func(p *AIActionProposal) { p.ExpiresAt = p.ExpiresAt.Add(time.Minute) }},
		{"created_at", func(p *AIActionProposal) { p.CreatedAt = p.CreatedAt.Add(time.Minute) }},
		{"updated_at", func(p *AIActionProposal) { p.UpdatedAt = p.UpdatedAt.Add(time.Minute) }},
	}
	for _, tc := range serverTimes {
		t.Run("error/direct_create_rejects_post_constructor_"+tc.name+"_forgery", func(t *testing.T) {
			db := openAIToolGovernanceTestDB(t)
			proposal := NewAIActionProposal(validAIActionProposal("proposal-forged-" + tc.name))
			tc.mutate(&proposal)
			if err := db.Create(&proposal).Error; err == nil {
				t.Errorf("direct create accepted forged %s", tc.name)
			}
			var count int64
			if err := db.Model(&AIActionProposal{}).Count(&count).Error; err != nil {
				t.Fatalf("count proposals after rejected time forgery: %v", err)
			}
			if count != 0 {
				t.Fatalf("forged %s proposal was partially persisted", tc.name)
			}
		})
	}

	t.Run("normal/transition_api_updates_and_returns_updated_at", func(t *testing.T) {
		db := openAIToolGovernanceTestDB(t)
		proposal, err := CreateAIActionProposal(db, validAIActionProposal("proposal-transition-updated-at"))
		if err != nil {
			t.Fatalf("create proposal: %v", err)
		}
		old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
		if operationErr := db.Exec("UPDATE ai_action_proposals SET updated_at = ? WHERE id = ?", old, proposal.ID).Error; operationErr != nil {
			t.Fatalf("set old update time for test: %v", operationErr)
		}

		transitioned, err := TransitionAIActionProposal(db, proposal.ID, AIActionProposalExecuting)
		if err != nil {
			t.Fatalf("transition proposal: %v", err)
		}
		var persisted AIActionProposal
		if err := db.Where("id = ?", proposal.ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload transitioned proposal: %v", err)
		}
		if !persisted.UpdatedAt.After(old) || !transitioned.UpdatedAt.Equal(persisted.UpdatedAt) {
			t.Fatalf("transition update time returned=%v persisted=%v, want equal values after %v", transitioned.UpdatedAt, persisted.UpdatedAt, old)
		}
	})
}

func approvedAIToolVersion(t *testing.T, db *gorm.DB, toolName string) *AIToolVersion {
	t.Helper()
	tool := createGovernedLogicalTool(t, db, toolName)
	version, err := CreateAIToolVersion(db, tool.ID, 17, validAIToolVersion())
	if err != nil {
		t.Fatalf("create version: %v", err)
	}
	if _, err := ReviewAIToolVersion(db, version.ID, 42, AIToolReviewApproved); err != nil {
		t.Fatalf("approve version: %v", err)
	}
	return version
}

func validAIActionProposal(id string) AIActionProposal {
	return AIActionProposal{
		ID:               id,
		SessionID:        "session-" + id,
		UserID:           17,
		ToolVersionID:    23,
		Action:           "asset.return.request",
		ResourceType:     "it_asset",
		ResourceID:       "88",
		NormalizedParams: `{"reason":"refresh"}`,
		Summary:          `{"asset":"A-88"}`,
		ParamsHash:       "params-hash",
		ResourceVersion:  "resource-v1",
	}
}
