package model

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// Reproduce the checksum format used by released versions before pre-apply hooks.
func legacyChecksumFixture(m databaseMigration) string {
	payload := strings.Join([]string{strconv.FormatInt(m.Version, 10), strings.TrimSpace(m.Name), "sqlite", strings.Join(migrationStatements(m, "sqlite"), "\n-- next statement --\n")}, "\n")
	return fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
}

func TestDatabaseChecksumCompatibility(t *testing.T) {
	cases := []struct {
		name, format, change string
		wantError            bool
	}{
		{"normal/legacy_backup", "legacy", "", false},
		{"normal/current_backup", "current", "", false},
		{"boundary/repeated_legacy_start", "legacy", "repeat", false},
		{"boundary/whitespace_only_hook_name", "legacy", "whitespace", false},
		{"boundary/production_acceptance_checksum", "production", "", false},
		{"error/changed_sql", "legacy", "sql", true},
		{"error/changed_hook", "legacy", "hook", true},
		{"error/corrupt_checksum", "corrupt", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openSchemaValidationTestDB(t)
			m := testSQLiteMigration(1, "compatibility_fixture", "CREATE TABLE compatibility_fixture (id INTEGER PRIMARY KEY)")
			if tc.format == "production" {
				m = databaseMigrations()[0]
			}
			if err := runDatabaseMigrationsFor(db, []databaseMigration{m}); err != nil {
				t.Fatal(err)
			}
			checksum := legacyChecksumFixture(m)
			switch tc.format {
			case "current":
				checksum = databaseMigrationChecksum(m, "sqlite", migrationStatements(m, "sqlite"))
			case "production":
				checksum = "47c1d9ff9627d188110b7839de4b59755c07d98785a06cb36df1f68f079dc234"
			case "corrupt":
				checksum = strings.Repeat("0", 64)
			}
			if err := db.Exec("UPDATE schema_migrations SET checksum = ? WHERE version = ?", checksum, m.Version).Error; err != nil {
				t.Fatal(err)
			}
			switch tc.change {
			case "sql":
				m.SQLiteStatements = []string{"CREATE TABLE compatibility_fixture (id INTEGER PRIMARY KEY, changed TEXT)"}
			case "hook":
				m.SQLitePreApplyName = "new_hook"
			case "whitespace":
				m.SQLitePreApplyName = " \t "
			}
			err := runDatabaseMigrationsFor(db, []databaseMigration{m})
			if tc.wantError {
				requireDatabaseMigrationError(t, err, "checksum")
				return
			}
			if err != nil {
				t.Fatalf("restore/start backup: %v", err)
			}
			if err := validateAppliedDatabaseMigrationsFor(db, []databaseMigration{m}); err != nil {
				t.Fatalf("validate restored backup: %v", err)
			}
			if tc.change == "repeat" {
				if err := runDatabaseMigrationsFor(db, []databaseMigration{m}); err != nil {
					t.Fatal(err)
				}
			}
			var stored appliedDatabaseMigration
			if err := db.Table(schemaMigrationsTable).Where("version = ?", m.Version).First(&stored).Error; err != nil {
				t.Fatal(err)
			}
			if stored.Checksum != checksum {
				t.Fatal("startup rewrote migration history")
			}
		})
	}
}
