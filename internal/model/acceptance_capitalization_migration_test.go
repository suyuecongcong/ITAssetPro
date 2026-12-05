package model

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openAcceptanceMigrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "acceptance-migration.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open acceptance migration database: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func migrateAcceptanceTestDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := autoMigrateFor(db); err != nil {
		t.Fatalf("run production auto migration: %v", err)
	}
}

func validAcceptancePrint(id string) AcceptanceCapitalizationPrint {
	return AcceptanceCapitalizationPrint{
		ID:               id,
		WorkflowID:       "wf-acceptance-migration",
		WorkflowNo:       "WF-ACCEPTANCE-MIGRATION",
		AssetID:          2087471106108690432,
		AssetNo:          "TY-NB-403405120043",
		AcceptWorkflowNo: "WF-ACCEPTANCE-MIGRATION",
	}
}

func requireSQLiteConstraintError(t *testing.T, err error, fragment string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected SQLite constraint error containing %q, got nil", fragment)
	}
	if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(fragment)) {
		t.Fatalf("constraint error = %q, want fragment %q", err, fragment)
	}
}

func TestAcceptanceCapitalizationPrintMigration(t *testing.T) {
	t.Run("normal/registered_models_include_acceptance_print", func(t *testing.T) {
		wanted := reflect.TypeOf(&AcceptanceCapitalizationPrint{})
		for _, registered := range registeredModels() {
			if reflect.TypeOf(registered) == wanted {
				return
			}
		}
		t.Fatalf("registeredModels does not include %v", wanted)
	})

	t.Run("normal/fresh_database_creates_writable_table", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		migrateAcceptanceTestDB(t, db)
		if !db.Migrator().HasTable(&AcceptanceCapitalizationPrint{}) {
			t.Fatal("production auto migration did not create acceptance_capitalization_prints")
		}
		record := validAcceptancePrint("acp-fresh")
		if err := db.Create(&record).Error; err != nil {
			t.Fatalf("insert acceptance print after migration: %v", err)
		}
	})

	t.Run("boundary/repeated_migration_is_idempotent", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		migrateAcceptanceTestDB(t, db)
		migrateAcceptanceTestDB(t, db)
		if !db.Migrator().HasTable(&AcceptanceCapitalizationPrint{}) {
			t.Fatal("acceptance table is absent after repeated migration")
		}
	})

	t.Run("boundary/existing_row_survives_migration", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		if err := db.AutoMigrate(&AcceptanceCapitalizationPrint{}); err != nil {
			t.Fatalf("prepare legacy acceptance table: %v", err)
		}
		record := validAcceptancePrint("acp-existing")
		if err := db.Create(&record).Error; err != nil {
			t.Fatalf("prepare legacy acceptance row: %v", err)
		}

		migrateAcceptanceTestDB(t, db)

		var persisted AcceptanceCapitalizationPrint
		if err := db.First(&persisted, "id = ?", record.ID).Error; err != nil {
			t.Fatalf("load acceptance row after migration: %v", err)
		}
		if persisted.WorkflowID != record.WorkflowID || persisted.AssetID != record.AssetID {
			t.Fatalf("acceptance row changed during migration: %#v", persisted)
		}
	})

	t.Run("boundary/optional_fields_may_be_empty", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		migrateAcceptanceTestDB(t, db)
		record := validAcceptancePrint("acp-minimal")
		if err := db.Create(&record).Error; err != nil {
			t.Fatalf("insert acceptance print with empty optional fields: %v", err)
		}
	})

	t.Run("error/duplicate_primary_key_is_rejected", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		migrateAcceptanceTestDB(t, db)
		record := validAcceptancePrint("acp-duplicate")
		if err := db.Create(&record).Error; err != nil {
			t.Fatalf("insert first acceptance print: %v", err)
		}
		err := db.Create(&record).Error
		requireSQLiteConstraintError(t, err, "unique constraint")
	})

	t.Run("error/null_workflow_id_is_rejected", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		migrateAcceptanceTestDB(t, db)
		err := db.Exec(`INSERT INTO acceptance_capitalization_prints
			(id, workflow_id, workflow_no, asset_id, asset_no, accept_workflow_no)
			VALUES (?, NULL, ?, ?, ?, ?)`,
			"acp-null-workflow", "WF-NULL", 1, "IT-NULL-WORKFLOW", "WF-NULL").Error
		requireSQLiteConstraintError(t, err, "not null constraint")
	})

	t.Run("error/null_asset_id_is_rejected", func(t *testing.T) {
		db := openAcceptanceMigrationTestDB(t)
		migrateAcceptanceTestDB(t, db)
		err := db.Exec(`INSERT INTO acceptance_capitalization_prints
			(id, workflow_id, workflow_no, asset_id, asset_no, accept_workflow_no)
			VALUES (?, ?, ?, NULL, ?, ?)`,
			"acp-null-asset", "wf-null-asset", "WF-NULL", "IT-NULL-ASSET", "WF-NULL").Error
		requireSQLiteConstraintError(t, err, "not null constraint")
	})
}
