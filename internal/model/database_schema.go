package model

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"gorm.io/gorm"
)

func validateSchemaFor(db *gorm.DB) error {
	return validateSchemaModelsFor(db, registeredModels())
}

func validateSchemaModelsFor(db *gorm.DB, models []interface{}) error {
	if db == nil {
		return fmt.Errorf("database schema validation failed: database is nil")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("database schema validation failed: open database connection: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("database schema validation failed: ping database: %w", err)
	}

	issues := make([]string, 0)
	validatedTables := make(map[string]struct{}, len(models))
	for index, model := range models {
		if isNilSchemaModel(model) {
			issues = append(issues, fmt.Sprintf("model at index %d is nil", index))
			continue
		}

		statement := &gorm.Statement{DB: db}
		if err := statement.Parse(model); err != nil {
			issues = append(issues, fmt.Sprintf("parse model at index %d: %v", index, err))
			continue
		}
		if statement.Schema == nil || strings.TrimSpace(statement.Schema.Table) == "" {
			issues = append(issues, fmt.Sprintf("model at index %d has no table", index))
			continue
		}

		table := statement.Schema.Table
		if _, seen := validatedTables[table]; seen {
			continue
		}
		validatedTables[table] = struct{}{}

		if !db.Migrator().HasTable(model) {
			issues = append(issues, "missing table "+table)
			continue
		}

		for _, field := range statement.Schema.Fields {
			if field == nil || field.DBName == "" || field.IgnoreMigration {
				continue
			}
			if !db.Migrator().HasColumn(model, field.DBName) {
				issues = append(issues, fmt.Sprintf("missing column %s.%s", table, field.DBName))
			}
		}

		indexes := statement.Schema.ParseIndexes()
		indexNames := make([]string, 0, len(indexes))
		for name := range indexes {
			indexNames = append(indexNames, name)
		}
		sort.Strings(indexNames)
		for _, name := range indexNames {
			if !db.Migrator().HasIndex(model, name) {
				issues = append(issues, fmt.Sprintf("missing index %s.%s", table, name))
			}
		}
	}

	if len(issues) == 0 {
		return nil
	}
	sort.Strings(issues)
	return fmt.Errorf("database schema validation failed: %s", strings.Join(issues, "; "))
}

func isNilSchemaModel(model interface{}) bool {
	if model == nil {
		return true
	}
	value := reflect.ValueOf(model)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
