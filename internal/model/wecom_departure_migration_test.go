package model

import (
	"testing"
	"time"
)

func TestWeComDepartureMigrationPreservesExistingUsers(t *testing.T) {
	db := openSchemaValidationTestDB(t)
	if err := db.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, status TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO users (id,username,status) VALUES (1,'existing','active')").Error; err != nil {
		t.Fatal(err)
	}
	if err := RunDatabaseMigrations(db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := db.Table("users").Where("id = ?", 1).Update("wecom_departed_at", now).Error; err != nil {
		t.Fatalf("migrated user cannot record departure: %v", err)
	}
	var got struct {
		Username, Status string
		WeComDepartedAt  *time.Time `gorm:"column:wecom_departed_at"`
	}
	if err := db.Table("users").Where("id = ?", 1).Scan(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Username != "existing" || got.Status != "active" || got.WeComDepartedAt == nil || !got.WeComDepartedAt.Equal(now) {
		t.Fatalf("migrated user=%#v", got)
	}
	if err := RunDatabaseMigrations(db); err != nil {
		t.Fatal(err)
	}
}
