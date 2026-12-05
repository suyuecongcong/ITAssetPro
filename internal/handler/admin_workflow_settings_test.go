package handler

import (
	"path/filepath"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// withWorkflowRoleUsersTestDB 准备一个新的文件型 SQLite 数据库，
// 包含 WorkflowRoleUsers handler 依赖的表：Department / User / DepartmentRoleAssignment / WorkflowTemplate。
func withWorkflowRoleUsersTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "workflow-role-users.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.Department{},
		&model.User{},
		&model.DepartmentRoleAssignment{},
		&model.WorkflowTemplate{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateWorkflowTemplateCache("", "")
	return db
}

// seedUser 新建一个默认 active 状态的 employee 用户，便于在用例内更新 role/status。
func seedUser(t *testing.T, db *gorm.DB, username, realName string) model.User {
	t.Helper()
	u := model.User{Username: username, RealName: realName, Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

// seedRoleAssignment 为用户创建一条 DepartmentRoleAssignment 记录（自动创建默认部门）。
func seedRoleAssignment(t *testing.T, db *gorm.DB, userID int64, role string) {
	t.Helper()
	// 用 FirstOrCreate 避免 UNIQUE 冲突（同一内存库多次调用时直接复用同名部门）
	dept := model.Department{Name: "默认部门-" + role, Code: "DEFAULT_" + strings.ToUpper(role)}
	if err := db.Where("code = ?", dept.Code).FirstOrCreate(&dept).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	if err := db.Create(&model.DepartmentRoleAssignment{
		DepartmentID: dept.ID,
		UserID:       userID,
		Role:         role,
	}).Error; err != nil {
		t.Fatalf("create role assignment: %v", err)
	}
}
