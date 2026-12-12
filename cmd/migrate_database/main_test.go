package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestRunMigrateDatabase(t *testing.T) {
	clearMigrationCommandEnvironment(t)

	t.Run("normal/apply empty sqlite database", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "application.db")
		configPath := writeMigrationConfig(t, databasePath, "sqlite", true)
		stdout, stderr, err := executeMigrationCommand(t, "-config", configPath)
		if err != nil {
			t.Fatalf("apply migration: %v\nstderr: %s", err, stderr)
		}
		if !strings.Contains(stdout, "database migration complete") {
			t.Fatalf("expected completion output, got %q", stdout)
		}
		assertSQLiteTableExists(t, databasePath, "acceptance_capitalization_prints")
		assertSQLiteTableExists(t, databasePath, "schema_migrations")
		assertSQLiteMigrationHistory(t, databasePath)
	})

	t.Run("normal/validate migrated sqlite database", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "application.db")
		configPath := writeMigrationConfig(t, databasePath, "sqlite", true)
		if _, stderr, err := executeMigrationCommand(t, "-config", configPath); err != nil {
			t.Fatalf("prepare database: %v\nstderr: %s", err, stderr)
		}
		stdout, stderr, err := executeMigrationCommand(t, "-config", configPath, "-validate-only")
		if err != nil {
			t.Fatalf("validate migration: %v\nstderr: %s", err, stderr)
		}
		if !strings.Contains(stdout, "database migration validation complete") {
			t.Fatalf("expected validation output, got %q", stdout)
		}
	})

	t.Run("boundary/repeated apply is idempotent", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "application.db")
		configPath := writeMigrationConfig(t, databasePath, "sqlite", true)
		for attempt := 1; attempt <= 2; attempt++ {
			if _, stderr, err := executeMigrationCommand(t, "-config", configPath); err != nil {
				t.Fatalf("apply attempt %d: %v\nstderr: %s", attempt, err, stderr)
			}
		}
		assertSQLiteMigrationHistory(t, databasePath)
	})

	t.Run("boundary/sqlite flag overrides config and environment", func(t *testing.T) {
		dir := t.TempDir()
		configuredPath := filepath.Join(dir, "configured.db")
		environmentPath := filepath.Join(dir, "environment.db")
		overridePath := filepath.Join(dir, "nested", "override.db")
		configPath := writeMigrationConfig(t, configuredPath, "sqlite", true)
		t.Setenv("DB_SQLITE_FILE", environmentPath)
		if _, stderr, err := executeMigrationCommand(t, "-config", configPath, "-sqlite", overridePath); err != nil {
			t.Fatalf("apply with sqlite override: %v\nstderr: %s", err, stderr)
		}
		assertSQLiteTableExists(t, overridePath, "schema_migrations")
		if _, err := os.Stat(configuredPath); !os.IsNotExist(err) {
			t.Fatalf("configured database should not be touched, stat error: %v", err)
		}
		if _, err := os.Stat(environmentPath); !os.IsNotExist(err) {
			t.Fatalf("environment database should not be touched, stat error: %v", err)
		}
	})

	t.Run("boundary/config path comes from environment", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "environment-config.db")
		configPath := writeMigrationConfig(t, databasePath, "sqlite", true)
		t.Setenv("CONFIG_PATH", configPath)
		if _, stderr, err := executeMigrationCommand(t); err != nil {
			t.Fatalf("apply with CONFIG_PATH: %v\nstderr: %s", err, stderr)
		}
		assertSQLiteTableExists(t, databasePath, "schema_migrations")
	})

	t.Run("boundary/database type defaults to sqlite", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "default-type.db")
		configPath := writeMigrationConfig(t, databasePath, "", true)
		if _, stderr, err := executeMigrationCommand(t, "-config", configPath); err != nil {
			t.Fatalf("apply with default database type: %v\nstderr: %s", err, stderr)
		}
		assertSQLiteTableExists(t, databasePath, "schema_migrations")
	})

	t.Run("boundary/manual command applies when auto migrate is disabled", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "manual.db")
		configPath := writeMigrationConfig(t, databasePath, "sqlite", false)
		if _, stderr, err := executeMigrationCommand(t, "-config", configPath); err != nil {
			t.Fatalf("manual migration: %v\nstderr: %s", err, stderr)
		}
		assertSQLiteTableExists(t, databasePath, "schema_migrations")
	})

	t.Run("error/missing config file", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), "missing.yaml")
		_, _, err := executeMigrationCommand(t, "-config", missingPath)
		if err == nil || !strings.Contains(err.Error(), "load config") {
			t.Fatalf("expected load config error, got %v", err)
		}
	})

	t.Run("error/invalid config file", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "invalid.yaml")
		if err := os.WriteFile(configPath, []byte("server: [invalid"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := executeMigrationCommand(t, "-config", configPath)
		if err == nil || !strings.Contains(err.Error(), "load config") {
			t.Fatalf("expected invalid config error, got %v", err)
		}
	})

	t.Run("error/validate rejects unmigrated database", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "unmigrated.db")
		configPath := writeMigrationConfig(t, databasePath, "sqlite", true)
		_, _, err := executeMigrationCommand(t, "-config", configPath, "-validate-only")
		if err == nil || !strings.Contains(err.Error(), "missing migration history table") {
			t.Fatalf("expected missing migration history error, got %v", err)
		}
	})

	t.Run("error/unknown flag", func(t *testing.T) {
		_, stderr, err := executeMigrationCommand(t, "-unknown")
		if err == nil || !strings.Contains(stderr, "flag provided but not defined") {
			t.Fatalf("expected unknown flag error, got %v with stderr %q", err, stderr)
		}
	})

	t.Run("error/positional arguments are rejected", func(t *testing.T) {
		_, _, err := executeMigrationCommand(t, "unexpected")
		if err == nil || !strings.Contains(err.Error(), "unexpected positional") {
			t.Fatalf("expected positional argument error, got %v", err)
		}
	})

	t.Run("error/unsupported database type", func(t *testing.T) {
		databasePath := filepath.Join(t.TempDir(), "unsupported.db")
		configPath := writeMigrationConfig(t, databasePath, "mysql", true)
		_, _, err := executeMigrationCommand(t, "-config", configPath)
		if err == nil || !strings.Contains(err.Error(), "unsupported database type") {
			t.Fatalf("expected unsupported database type error, got %v", err)
		}
	})

	t.Run("error/sqlite path points to a directory", func(t *testing.T) {
		databasePath := t.TempDir()
		configPath := writeMigrationConfig(t, databasePath, "sqlite", true)
		_, _, err := executeMigrationCommand(t, "-config", configPath)
		if err == nil || !strings.Contains(err.Error(), "open database") {
			t.Fatalf("expected open database error, got %v", err)
		}
	})
}

func executeMigrationCommand(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := runMigrateDatabase(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func writeMigrationConfig(t *testing.T, databasePath, databaseType string, autoMigrate bool) string {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := fmt.Sprintf(`server:
  port: 8888
database:
  type: %q
  sqlite_file: %q
  auto_migrate: %t
jwt:
  secret: test-secret
`, databaseType, databasePath, autoMigrate)
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return configPath
}

func clearMigrationCommandEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"CONFIG_PATH", "DB_SQLITE_FILE", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD",
		"DB_DATABASE", "JWT_SECRET", "SERVER_BASE_URL", "WECOM_AGENT_ID",
	} {
		t.Setenv(name, "")
	}
}

func assertSQLiteTableExists(t *testing.T, databasePath, table string) {
	t.Helper()
	db, err := sql.Open("sqlite3", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
		table,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected sqlite table %q to exist, got count %d", table, count)
	}
}

func assertSQLiteMigrationHistory(t *testing.T, databasePath string) {
	t.Helper()
	db, err := sql.Open("sqlite3", databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []int64
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			t.Fatal(err)
		}
		got = append(got, version)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []int64{202608150001, 202608270001, 202609090001, 202609140001, 202609140002, 202610100001, 202610190001, 202612060001}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected SQLite migration history: got %v, want %v", got, want)
	}
}
