package model

import (
	"strings"
	"testing"
)

func testSQLiteMigration(version int64, name string, statements ...string) databaseMigration {
	return databaseMigration{
		Version:            version,
		Name:               name,
		SQLiteStatements:   statements,
		PostgresStatements: statements,
	}
}

func requireDatabaseMigrationError(t *testing.T, err error, fragments ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected database migration error containing %q, got nil", fragments)
	}
	message := strings.ToLower(err.Error())
	for _, fragment := range fragments {
		if !strings.Contains(message, strings.ToLower(fragment)) {
			t.Fatalf("database migration error = %q, want fragment %q", err, fragment)
		}
	}
}

func TestVersionedDatabaseMigrations(t *testing.T) {
	t.Run("normal/fresh_database_applies_registered_migrations", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := RunDatabaseMigrations(db); err != nil {
			t.Fatalf("run migrations on fresh database: %v", err)
		}
		if !db.Migrator().HasTable("schema_migrations") {
			t.Fatal("schema_migrations table was not created")
		}
		if !db.Migrator().HasTable(&AcceptanceCapitalizationPrint{}) {
			t.Fatal("registered acceptance migration did not create its table")
		}
	})

	t.Run("normal/existing_table_and_data_are_preserved", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrateAcceptanceSchemaForValidation(t, db)
		record := validAcceptancePrint("acp-versioned-existing")
		if err := db.Create(&record).Error; err != nil {
			t.Fatalf("insert existing acceptance record: %v", err)
		}

		if err := RunDatabaseMigrations(db); err != nil {
			t.Fatalf("run migrations on existing schema: %v", err)
		}
		var count int64
		if err := db.Model(&AcceptanceCapitalizationPrint{}).Where("id = ?", record.ID).Count(&count).Error; err != nil {
			t.Fatalf("count existing acceptance record: %v", err)
		}
		if count != 1 {
			t.Fatalf("existing acceptance record count = %d, want 1", count)
		}
	})

	t.Run("boundary/repeated_runs_are_idempotent", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		for i := 0; i < 3; i++ {
			if err := RunDatabaseMigrations(db); err != nil {
				t.Fatalf("migration run %d: %v", i+1, err)
			}
		}
		var count int64
		if err := db.Table("schema_migrations").Count(&count).Error; err != nil {
			t.Fatalf("count migration history: %v", err)
		}
		if count != int64(len(databaseMigrations())) {
			t.Fatalf("migration history count = %d, want %d", count, len(databaseMigrations()))
		}
	})

	t.Run("boundary/already_applied_migration_keeps_timestamp", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := RunDatabaseMigrations(db); err != nil {
			t.Fatalf("first migration run: %v", err)
		}
		var before string
		if err := db.Table("schema_migrations").Select("applied_at").Order("version ASC").Limit(1).Scan(&before).Error; err != nil {
			t.Fatalf("load first applied timestamp: %v", err)
		}
		if err := RunDatabaseMigrations(db); err != nil {
			t.Fatalf("second migration run: %v", err)
		}
		var after string
		if err := db.Table("schema_migrations").Select("applied_at").Order("version ASC").Limit(1).Scan(&after).Error; err != nil {
			t.Fatalf("load second applied timestamp: %v", err)
		}
		if before == "" || after != before {
			t.Fatalf("applied_at changed from %q to %q", before, after)
		}
	})

	t.Run("boundary/out_of_order_definitions_apply_in_version_order", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrations := []databaseMigration{
			testSQLiteMigration(2, "create_second", "CREATE TABLE migration_second (id INTEGER PRIMARY KEY)"),
			testSQLiteMigration(1, "create_first", "CREATE TABLE migration_first (id INTEGER PRIMARY KEY)"),
		}
		if err := runDatabaseMigrationsFor(db, migrations); err != nil {
			t.Fatalf("run out-of-order definitions: %v", err)
		}
		var versions []int64
		if err := db.Table("schema_migrations").Order("version ASC").Pluck("version", &versions).Error; err != nil {
			t.Fatalf("load applied versions: %v", err)
		}
		if len(versions) != 2 || versions[0] != 1 || versions[1] != 2 {
			t.Fatalf("applied versions = %v, want [1 2]", versions)
		}
	})

	t.Run("error/nil_database_is_rejected", func(t *testing.T) {
		err := RunDatabaseMigrations(nil)
		requireDatabaseMigrationError(t, err, "database", "nil")
	})

	t.Run("error/duplicate_versions_are_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrations := []databaseMigration{
			testSQLiteMigration(1, "first", "CREATE TABLE duplicate_first (id INTEGER PRIMARY KEY)"),
			testSQLiteMigration(1, "second", "CREATE TABLE duplicate_second (id INTEGER PRIMARY KEY)"),
		}
		err := runDatabaseMigrationsFor(db, migrations)
		requireDatabaseMigrationError(t, err, "duplicate", "version", "1")
	})

	t.Run("error/changed_applied_migration_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		original := testSQLiteMigration(1, "checksum_guard", "CREATE TABLE checksum_guard (id INTEGER PRIMARY KEY)")
		if err := runDatabaseMigrationsFor(db, []databaseMigration{original}); err != nil {
			t.Fatalf("apply original migration: %v", err)
		}
		changed := testSQLiteMigration(1, "checksum_guard", "CREATE TABLE checksum_guard (id INTEGER PRIMARY KEY, changed TEXT)")
		err := runDatabaseMigrationsFor(db, []databaseMigration{changed})
		requireDatabaseMigrationError(t, err, "checksum", "version 1")
	})

	t.Run("error/unknown_applied_version_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := RunDatabaseMigrations(db); err != nil {
			t.Fatalf("apply registered migrations: %v", err)
		}
		if err := db.Exec(`INSERT INTO schema_migrations(version, name, checksum, applied_at)
			VALUES (?, ?, ?, CURRENT_TIMESTAMP)`, int64(999999999999), "future", "future-checksum").Error; err != nil {
			t.Fatalf("insert future migration history: %v", err)
		}
		err := RunDatabaseMigrations(db)
		requireDatabaseMigrationError(t, err, "unknown", "999999999999")
	})

	t.Run("error/failed_migration_rolls_back_schema_and_history", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migration := testSQLiteMigration(1, "transaction_guard",
			"CREATE TABLE migration_partial (id INTEGER PRIMARY KEY)",
			"INSERT INTO table_that_does_not_exist(id) VALUES (1)",
		)
		err := runDatabaseMigrationsFor(db, []databaseMigration{migration})
		requireDatabaseMigrationError(t, err, "transaction_guard")
		if db.Migrator().HasTable("migration_partial") {
			t.Fatal("failed migration left a partially created table")
		}
		var count int64
		if err := db.Table("schema_migrations").Where("version = ?", migration.Version).Count(&count).Error; err != nil {
			t.Fatalf("count failed migration history: %v", err)
		}
		if count != 0 {
			t.Fatalf("failed migration history count = %d, want 0", count)
		}
	})

	t.Run("error/missing_dialect_statements_are_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migration := databaseMigration{
			Version:            1,
			Name:               "postgres_only",
			PostgresStatements: []string{"CREATE TABLE postgres_only (id BIGINT PRIMARY KEY)"},
		}
		err := runDatabaseMigrationsFor(db, []databaseMigration{migration})
		requireDatabaseMigrationError(t, err, "postgres_only", "sqlite", "statement")
	})
}
