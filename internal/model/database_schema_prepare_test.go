package model

import (
	"strings"
	"testing"
)

func TestPrepareDatabaseSchema(t *testing.T) {
	t.Run("normal/enabled_migrates_and_validates_empty_database", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := PrepareDatabaseSchema(db, true); err != nil {
			t.Fatalf("prepare empty database with migration enabled: %v", err)
		}
		if !db.Migrator().HasTable(&AcceptanceCapitalizationPrint{}) {
			t.Fatal("migration-enabled preparation did not create acceptance table")
		}
		if !db.Migrator().HasTable(schemaMigrationsTable) {
			t.Fatal("migration-enabled preparation did not create migration history")
		}
		var count int64
		if err := db.Table(schemaMigrationsTable).Count(&count).Error; err != nil {
			t.Fatalf("count applied migrations: %v", err)
		}
		if count != int64(len(databaseMigrations())) {
			t.Fatalf("applied migration count = %d, want %d", count, len(databaseMigrations()))
		}
	})

	t.Run("normal/disabled_validates_complete_database", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := autoMigrateFor(db); err != nil {
			t.Fatalf("prepare complete database: %v", err)
		}
		if err := PrepareDatabaseSchema(db, false); err != nil {
			t.Fatalf("validate complete database with migration disabled: %v", err)
		}
	})

	t.Run("boundary/enabled_preserves_existing_rows", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrateAcceptanceSchemaForValidation(t, db)
		record := validAcceptancePrint("acp-prepare-existing")
		if err := db.Create(&record).Error; err != nil {
			t.Fatalf("insert existing acceptance record: %v", err)
		}

		if err := PrepareDatabaseSchema(db, true); err != nil {
			t.Fatalf("prepare existing database: %v", err)
		}
		var count int64
		if err := db.Model(&AcceptanceCapitalizationPrint{}).Where("id = ?", record.ID).Count(&count).Error; err != nil {
			t.Fatalf("count preserved acceptance record: %v", err)
		}
		if count != 1 {
			t.Fatalf("preserved acceptance record count = %d, want 1", count)
		}
	})

	t.Run("boundary/repeated_enabled_preparation_is_idempotent", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		for i := 0; i < 3; i++ {
			if err := PrepareDatabaseSchema(db, true); err != nil {
				t.Fatalf("prepare database pass %d: %v", i+1, err)
			}
		}
	})

	t.Run("boundary/disabled_preparation_does_not_create_missing_table", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		_ = PrepareDatabaseSchema(db, false)
		if db.Migrator().HasTable(&AcceptanceCapitalizationPrint{}) {
			t.Fatal("migration-disabled preparation created acceptance table")
		}
		if db.Migrator().HasTable(schemaMigrationsTable) {
			t.Fatal("migration-disabled preparation created migration history")
		}
	})

	t.Run("error/nil_database_with_migration_enabled_is_rejected", func(t *testing.T) {
		err := PrepareDatabaseSchema(nil, true)
		requireSchemaValidationError(t, err, "database", "nil")
	})

	t.Run("error/nil_database_with_migration_disabled_is_rejected", func(t *testing.T) {
		err := PrepareDatabaseSchema(nil, false)
		requireSchemaValidationError(t, err, "database", "nil")
	})

	t.Run("error/disabled_incomplete_schema_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		err := PrepareDatabaseSchema(db, false)
		requireSchemaValidationError(t, err, "migration", "schema_migrations")
	})

	t.Run("error/closed_database_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatalf("get SQL database: %v", err)
		}
		if operationErr := sqlDB.Close(); operationErr != nil {
			t.Fatalf("close SQL database: %v", operationErr)
		}
		err = PrepareDatabaseSchema(db, false)
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "closed") {
			t.Fatalf("closed database error = %v, want closed connection error", err)
		}
	})

	t.Run("error/disabled_complete_schema_without_history_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := db.AutoMigrate(registeredModels()...); err != nil {
			t.Fatalf("prepare schema without migration history: %v", err)
		}
		if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_intangible_asset_flows_posting_key ON intangible_asset_flows(posting_key)").Error; err != nil {
			t.Fatalf("prepare posting key index: %v", err)
		}
		err := PrepareDatabaseSchema(db, false)
		requireSchemaValidationError(t, err, "migration", "schema_migrations")
	})

	t.Run("error/disabled_checksum_mismatch_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := autoMigrateFor(db); err != nil {
			t.Fatalf("prepare complete database: %v", err)
		}
		if err := db.Table(schemaMigrationsTable).Where("version = ?", databaseMigrations()[0].Version).Update("checksum", "tampered").Error; err != nil {
			t.Fatalf("tamper migration checksum: %v", err)
		}
		err := PrepareDatabaseSchema(db, false)
		requireSchemaValidationError(t, err, "checksum", "mismatch")
	})

	t.Run("error/disabled_unknown_version_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := autoMigrateFor(db); err != nil {
			t.Fatalf("prepare complete database: %v", err)
		}
		if err := db.Exec(`INSERT INTO schema_migrations(version, name, checksum, applied_at)
			VALUES (?, ?, ?, CURRENT_TIMESTAMP)`, int64(999999999998), "future", "future-checksum").Error; err != nil {
			t.Fatalf("insert unknown migration: %v", err)
		}
		err := PrepareDatabaseSchema(db, false)
		requireSchemaValidationError(t, err, "unknown", "999999999998")
	})

	t.Run("error/disabled_missing_applied_version_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := autoMigrateFor(db); err != nil {
			t.Fatalf("prepare complete database: %v", err)
		}
		version := databaseMigrations()[0].Version
		if err := db.Table(schemaMigrationsTable).Where("version = ?", version).Delete(&appliedDatabaseMigration{}).Error; err != nil {
			t.Fatalf("delete applied migration: %v", err)
		}
		err := PrepareDatabaseSchema(db, false)
		requireSchemaValidationError(t, err, "missing", "version", "202608150001")
	})
}
