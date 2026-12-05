package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
)

func main() {
	configPathFlag := flag.String("config", "", "config file path (default: ./config.yaml or env CONFIG_PATH)")
	sqliteFileFlag := flag.String("sqlite", "", "sqlite db file path override (env: DB_SQLITE_FILE)")
	flag.Parse()

	if err := loadConfig(*configPathFlag); err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	cfg := config.GetConfig()
	if cfg.Database.Type == "" {
		cfg.Database.Type = "sqlite"
	}
	if *sqliteFileFlag != "" {
		cfg.Database.SQLiteFile = *sqliteFileFlag
	} else if envSQLite := os.Getenv("DB_SQLITE_FILE"); envSQLite != "" {
		cfg.Database.SQLiteFile = envSQLite
	}
	if cfg.Database.Type != "postgresql" && cfg.Database.SQLiteFile == "" {
		cfg.Database.SQLiteFile = "./data/itassetpro.db"
	}
	if cfg.Database.Type != "postgresql" {
		dir := filepath.Dir(cfg.Database.SQLiteFile)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				log.Fatalf("create sqlite dir failed: %v", err)
			}
		}
	}

	if err := model.InitDB(&cfg.Database); err != nil {
		log.Fatalf("init db failed: %v", err)
	}

	fixed, err := service.RepairPendingInventoryTaskAssignees(context.Background())
	if err != nil {
		log.Fatalf("repair pending inventory tasks failed: %v", err)
	}
	log.Printf("repair complete, fixed %d pending inventory task(s)", fixed)
}

func loadConfig(configPath string) error {
	if configPath != "" {
		return config.LoadConfig(configPath)
	}
	if envPath := os.Getenv("CONFIG_PATH"); envPath != "" {
		return config.LoadConfig(envPath)
	}

	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	candidates := []string{
		filepath.Join(exeDir, "config.yaml"),
		"config.yaml",
		filepath.Join(exeDir, "config", "config.yaml"),
		filepath.Join("config", "config.yaml"),
	}
	var lastErr error
	for _, p := range candidates {
		if err := config.LoadConfig(p); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}
