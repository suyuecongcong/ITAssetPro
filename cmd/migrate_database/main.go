package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
)

func main() {
	if err := runMigrateDatabase(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runMigrateDatabase(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("migrate_database", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPathFlag := flags.String("config", "", "config file path (default: config search or env CONFIG_PATH)")
	sqliteFileFlag := flags.String("sqlite", "", "sqlite db file path override (env: DB_SQLITE_FILE)")
	validateOnly := flags.Bool("validate-only", false, "validate migration history and schema without applying changes")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
	}

	configPath, err := loadMigrationConfig(*configPathFlag)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	cfg := config.GetConfig()
	if cfg == nil {
		return fmt.Errorf("load config %s: configuration is empty", configPath)
	}

	databaseType := strings.ToLower(strings.TrimSpace(cfg.Database.Type))
	if databaseType == "" {
		databaseType = "sqlite"
	}
	if databaseType != "sqlite" && databaseType != "postgresql" {
		return fmt.Errorf("unsupported database type %q", cfg.Database.Type)
	}
	cfg.Database.Type = databaseType
	if databaseType == "sqlite" {
		if *sqliteFileFlag != "" {
			cfg.Database.SQLiteFile = *sqliteFileFlag
		} else if sqliteFile := os.Getenv("DB_SQLITE_FILE"); sqliteFile != "" {
			cfg.Database.SQLiteFile = sqliteFile
		}
		if strings.TrimSpace(cfg.Database.SQLiteFile) == "" {
			cfg.Database.SQLiteFile = "./data/itassetpro.db"
		}
		directory := filepath.Dir(cfg.Database.SQLiteFile)
		if directory != "." && directory != "" {
			if mkdirErr := os.MkdirAll(directory, 0o750); mkdirErr != nil {
				return fmt.Errorf("create sqlite directory: %w", mkdirErr)
			}
		}
	}

	db, err := model.OpenDatabase(&cfg.Database)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	// Preserve the migration result; closing an already-used connection is cleanup.
	defer func() { _ = model.CloseDatabase(db) }()

	if err := model.PrepareDatabaseSchema(db, !*validateOnly); err != nil {
		if *validateOnly {
			return fmt.Errorf("validate database migration: %w", err)
		}
		return fmt.Errorf("apply database migration: %w", err)
	}
	if *validateOnly {
		fmt.Fprintln(stdout, "database migration validation complete")
		return nil
	}
	fmt.Fprintln(stdout, "database migration complete")
	return nil
}

func loadMigrationConfig(explicitPath string) (string, error) {
	if explicitPath != "" {
		return explicitPath, config.LoadConfig(explicitPath)
	}
	if environmentPath := os.Getenv("CONFIG_PATH"); environmentPath != "" {
		return environmentPath, config.LoadConfig(environmentPath)
	}

	executablePath, _ := os.Executable()
	executableDirectory := filepath.Dir(executablePath)
	candidates := []string{
		filepath.Join(executableDirectory, "config.yaml"),
		"config.yaml",
		filepath.Join(executableDirectory, "config", "config.yaml"),
		filepath.Join("config", "config.yaml"),
	}
	var lastErr error
	for _, candidate := range candidates {
		if err := config.LoadConfig(candidate); err == nil {
			return candidate, nil
		} else {
			lastErr = err
		}
	}
	return "", lastErr
}
