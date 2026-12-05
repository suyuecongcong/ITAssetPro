package model

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

const recoveredSQLiteEnv = "ITASSETPRO_RECOVERED_SQLITE"

func openRecoveredSQLite(t *testing.T) *sql.DB {
	t.Helper()
	path := strings.TrimSpace(os.Getenv(recoveredSQLiteEnv))
	if path == "" {
		t.Skip(recoveredSQLiteEnv + " is not set")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("resolve recovered sqlite path: %v", err)
	}
	db, err := sql.Open("sqlite3", "file:"+absPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open recovered sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestRecoveredSQLiteQuickCheck(t *testing.T) {
	db := openRecoveredSQLite(t)
	var result string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&result); err != nil {
		t.Fatalf("quick_check: %v", err)
	}
	if result != "ok" {
		t.Fatalf("quick_check = %q, want ok", result)
	}
}

func TestRecoveredSQLiteRequiredTablesReadable(t *testing.T) {
	db := openRecoveredSQLite(t)
	for _, table := range []string{"users", "it_assets", "workflow_instances", "workflow_steps", "workflow_delegations"} {
		var count int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
	}
}

func TestRecoveredSQLiteAssetIDsRemainUnique(t *testing.T) {
	db := openRecoveredSQLite(t)
	var rows, distinctIDs int
	if err := db.QueryRow("SELECT count(*), count(DISTINCT id) FROM it_assets").Scan(&rows, &distinctIDs); err != nil {
		t.Fatalf("count it_assets: %v", err)
	}
	if rows == 0 || rows != distinctIDs {
		t.Fatalf("it_assets rows=%d distinct_ids=%d", rows, distinctIDs)
	}
}

func TestRecoveredSQLiteWorkflowIDsRemainUnique(t *testing.T) {
	db := openRecoveredSQLite(t)
	var rows, distinctIDs int
	if err := db.QueryRow("SELECT count(*), count(DISTINCT id) FROM workflow_instances").Scan(&rows, &distinctIDs); err != nil {
		t.Fatalf("count workflow_instances: %v", err)
	}
	if rows == 0 || rows != distinctIDs {
		t.Fatalf("workflow_instances rows=%d distinct_ids=%d", rows, distinctIDs)
	}
}

func TestRecoveredSQLitePreservesLargeInt64IDs(t *testing.T) {
	db := openRecoveredSQLite(t)
	var maxID int64
	if err := db.QueryRow("SELECT max(id) FROM it_assets").Scan(&maxID); err != nil {
		t.Fatalf("max asset id: %v", err)
	}
	if maxID <= 1<<53 {
		t.Fatalf("max asset id=%d, expected a preserved ID above 2^53", maxID)
	}
}

func TestRecoveredSQLitePreservesTargetWorkflow(t *testing.T) {
	db := openRecoveredSQLite(t)
	var step int
	var role, status string
	if err := db.QueryRow("SELECT current_step, current_role, status FROM workflow_instances WHERE id = ?", "20260518144700000001").Scan(&step, &role, &status); err != nil {
		t.Fatalf("target workflow: %v", err)
	}
	if step != 5 || role != "finance" || status != "pending" {
		t.Fatalf("target workflow step=%d role=%q status=%q", step, role, status)
	}
}

func TestRecoveredSQLiteHasNoTemporaryMigrationTables(t *testing.T) {
	db := openRecoveredSQLite(t)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name LIKE '%__temp'").Scan(&count); err != nil {
		t.Fatalf("count temp tables: %v", err)
	}
	if count != 0 {
		t.Fatalf("temporary migration tables=%d", count)
	}
}

func TestRecoveredSQLiteRejectsDuplicateAssetID(t *testing.T) {
	path := strings.TrimSpace(os.Getenv(recoveredSQLiteEnv))
	if path == "" {
		t.Skip(recoveredSQLiteEnv + " is not set")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("resolve recovered sqlite path: %v", err)
	}
	db, err := sql.Open("sqlite3", "file:"+absPath+"?mode=rw")
	if err != nil {
		t.Fatalf("open recovered sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin duplicate constraint check: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("INSERT INTO it_assets(id, asset_no, category, ownership, name, status) SELECT id, 'RECOVERY-DUPLICATE', category, ownership, name, status FROM it_assets LIMIT 1")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "unique") {
		t.Fatalf("duplicate insert error=%v, want unique constraint", err)
	}
}

func TestRecoveredSQLiteRejectsMissingRequiredAssetNumber(t *testing.T) {
	path := strings.TrimSpace(os.Getenv(recoveredSQLiteEnv))
	if path == "" {
		t.Skip(recoveredSQLiteEnv + " is not set")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("resolve recovered sqlite path: %v", err)
	}
	db, err := sql.Open("sqlite3", "file:"+absPath+"?mode=rw")
	if err != nil {
		t.Fatalf("open recovered sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin required field constraint check: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec("INSERT INTO it_assets(category, ownership, name, status) VALUES ('NB', 'public', 'invalid', 'idle')")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "not null") {
		t.Fatalf("missing asset_no error=%v, want not null constraint", err)
	}
}

func TestRecoveredSQLiteUnknownWorkflowIsAbsent(t *testing.T) {
	db := openRecoveredSQLite(t)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM workflow_instances WHERE id = ?", "not-a-real-workflow").Scan(&count); err != nil {
		t.Fatalf("query unknown workflow: %v", err)
	}
	if count != 0 {
		t.Fatalf("unknown workflow count=%d", count)
	}
}
