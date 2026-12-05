package model

import (
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openSchemaValidationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "schema-validation.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open schema validation database: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func migrateAcceptanceSchemaForValidation(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.AutoMigrate(&AcceptanceCapitalizationPrint{}); err != nil {
		t.Fatalf("migrate acceptance schema fixture: %v", err)
	}
}

func requireSchemaValidationError(t *testing.T, err error, fragments ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected schema validation error containing %q, got nil", fragments)
	}
	message := strings.ToLower(err.Error())
	for _, fragment := range fragments {
		if !strings.Contains(message, strings.ToLower(fragment)) {
			t.Fatalf("schema validation error = %q, want fragment %q", err, fragment)
		}
	}
}

func TestDatabaseSchemaValidation(t *testing.T) {
	t.Run("normal/complete_model_schema_passes", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrateAcceptanceSchemaForValidation(t, db)

		if err := validateSchemaModelsFor(db, []interface{}{&AcceptanceCapitalizationPrint{}}); err != nil {
			t.Fatalf("validate complete acceptance schema: %v", err)
		}
	})

	t.Run("normal/production_migration_passes_full_validation", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := autoMigrateFor(db); err != nil {
			t.Fatalf("run production migration: %v", err)
		}
		if err := validateSchemaFor(db); err != nil {
			t.Fatalf("validate production schema: %v", err)
		}
	})

	t.Run("boundary/empty_model_list_is_valid", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := validateSchemaModelsFor(db, nil); err != nil {
			t.Fatalf("validate empty model list: %v", err)
		}
	})

	t.Run("boundary/duplicate_models_are_validated_once", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrateAcceptanceSchemaForValidation(t, db)
		models := []interface{}{
			&AcceptanceCapitalizationPrint{},
			&AcceptanceCapitalizationPrint{},
		}
		if err := validateSchemaModelsFor(db, models); err != nil {
			t.Fatalf("validate duplicate models: %v", err)
		}
	})

	t.Run("boundary/repeated_validation_is_idempotent", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrateAcceptanceSchemaForValidation(t, db)
		for i := 0; i < 3; i++ {
			if err := validateSchemaModelsFor(db, []interface{}{&AcceptanceCapitalizationPrint{}}); err != nil {
				t.Fatalf("validation pass %d: %v", i+1, err)
			}
		}
	})

	t.Run("error/nil_database_is_rejected", func(t *testing.T) {
		err := validateSchemaModelsFor(nil, []interface{}{&AcceptanceCapitalizationPrint{}})
		requireSchemaValidationError(t, err, "database", "nil")
	})

	t.Run("error/nil_model_is_rejected", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		err := validateSchemaModelsFor(db, []interface{}{nil})
		requireSchemaValidationError(t, err, "model", "nil")
	})

	t.Run("error/missing_table_is_reported", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		err := validateSchemaModelsFor(db, []interface{}{&AcceptanceCapitalizationPrint{}})
		requireSchemaValidationError(t, err, "missing table", "acceptance_capitalization_prints")
	})

	t.Run("error/missing_column_is_reported", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		if err := db.Exec("CREATE TABLE acceptance_capitalization_prints (id TEXT PRIMARY KEY)").Error; err != nil {
			t.Fatalf("create incomplete acceptance table: %v", err)
		}
		err := validateSchemaModelsFor(db, []interface{}{&AcceptanceCapitalizationPrint{}})
		requireSchemaValidationError(t, err, "missing column", "acceptance_capitalization_prints.workflow_id")
	})

	t.Run("error/missing_index_is_reported", func(t *testing.T) {
		db := openSchemaValidationTestDB(t)
		migrateAcceptanceSchemaForValidation(t, db)
		indexName := "idx_acceptance_capitalization_prints_workflow_id"
		if err := db.Migrator().DropIndex(&AcceptanceCapitalizationPrint{}, indexName); err != nil {
			t.Fatalf("drop acceptance workflow index: %v", err)
		}
		err := validateSchemaModelsFor(db, []interface{}{&AcceptanceCapitalizationPrint{}})
		requireSchemaValidationError(t, err, "missing index", indexName)
	})
}
