package service

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupWeComSyncTestDB(t *testing.T) {
	t.Helper()

	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.WxUser{}, &model.ITAsset{}, &model.Asset{}); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	model.DB = db
	t.Cleanup(func() {
		model.DB = previousDB
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestAutoMapWxDepartmentsToLocalReconcilesMemberships(t *testing.T) {
	for _, tc := range []struct {
		name        string
		wxIDs       []int
		wantIDs     []int64
		wantPrimary int64
		mapping     string
		failWrite   bool
	}{
		{"transfer removes old department", []int{8}, []int64{102}, 102, "", false},
		{"primary follows WeCom order", []int{9, 8, 9}, []int64{102, 103}, 103, "", false},
		{"unmapped department preserves local assignment", []int{99}, []int64{101}, 101, "", false},
		{"empty departments preserve local assignment", nil, []int64{101}, 101, "", false},
		{"stable code survives rename", []int{8}, []int64{102}, 102, "renamed", false},
		{"stable code wins over same name", []int{8}, []int64{102}, 102, "duplicate", false},
		{"unique name fallback", []int{8}, []int64{102}, 102, "name only", false},
		{"ambiguous name preserves local assignment", []int{8}, []int64{101}, 101, "ambiguous", false},
		{"write failure rolls back departments and assets", []int{8}, []int64{101}, 101, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupWeComSyncTestDB(t)
			if err := model.DB.AutoMigrate(&model.Department{}, &model.WxDepartment{}, &model.UserDepartmentAssignment{}); err != nil {
				t.Fatal(err)
			}
			depts := []model.Department{
				{ID: 101, Name: "原部门", Code: "QYWX-7"},
				{ID: 102, Name: "新部门", Code: "QYWX-8"},
				{ID: 103, Name: "第二部门", Code: "QYWX-9"},
			}
			switch tc.mapping {
			case "renamed":
				depts[1].Name = "旧名称"
			case "duplicate", "ambiguous":
				depts = append(depts, model.Department{ID: 104, Name: "新部门", Code: "LOCAL-104"})
			}
			if tc.mapping == "name only" || tc.mapping == "ambiguous" {
				depts[1].Code = "LOCAL-102"
			}
			if err := model.DB.Create(&depts).Error; err != nil {
				t.Fatal(err)
			}
			wxDepts := []model.WxDepartment{
				{ID: 201, WxID: 7, Name: "原部门"},
				{ID: 202, WxID: 8, Name: "新部门"},
				{ID: 203, WxID: 9, Name: "第二部门"},
			}
			if err := model.DB.Create(&wxDepts).Error; err != nil {
				t.Fatal(err)
			}
			oldDeptID := int64(101)
			user := model.User{ID: 301, Username: "transfer", PasswordHash: "x", RealName: "调部门员工", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &oldDeptID}
			if err := model.DB.Create(&user).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.AddUserToDepartment(user.ID, oldDeptID); err != nil {
				t.Fatal(err)
			}
			asset := model.ITAsset{AssetNo: "TRANSFER-1", Name: "电脑", Category: model.CategoryNB, Status: model.ITAssetStatusInUse, ResponsibleUserID: &user.ID, ResponsibleDepartmentID: &oldDeptID, PendingUserID: &user.ID, PendingDepartmentID: &oldDeptID}
			if err := model.DB.Create(&asset).Error; err != nil {
				t.Fatal(err)
			}

			if tc.failWrite {
				if err := model.DB.Exec(`CREATE TRIGGER fail_department_update BEFORE UPDATE OF responsible_department_id ON it_assets BEGIN SELECT RAISE(ABORT, 'department write blocked'); END`).Error; err != nil {
					t.Fatal(err)
				}
			}
			err := autoMapWxDepartmentsToLocal(user.ID, tc.wxIDs)
			if tc.failWrite {
				if err == nil || !strings.Contains(err.Error(), "department write blocked") {
					t.Fatalf("sync error = %v, want injected asset write failure", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			// 重复同步必须保持相同结果。
			if !tc.failWrite {
				if err := autoMapWxDepartmentsToLocal(user.ID, tc.wxIDs); err != nil {
					t.Fatal(err)
				}
			}
			var ids []int64
			if err := model.DB.Model(&model.UserDepartmentAssignment{}).Where("user_id = ?", user.ID).Order("department_id").Pluck("department_id", &ids).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(ids, tc.wantIDs) {
				t.Fatalf("departments = %v, want %v", ids, tc.wantIDs)
			}
			if err := model.DB.First(&user, user.ID).Error; err != nil {
				t.Fatal(err)
			}
			if user.DepartmentID == nil || *user.DepartmentID != tc.wantPrimary {
				t.Fatalf("primary = %v, want %d", user.DepartmentID, tc.wantPrimary)
			}
			if err := model.DB.First(&asset, asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if asset.ResponsibleDepartmentID == nil || *asset.ResponsibleDepartmentID != tc.wantPrimary || asset.PendingDepartmentID == nil || *asset.PendingDepartmentID != tc.wantPrimary {
				t.Fatalf("asset departments not reconciled: %#v", asset)
			}
		})
	}
}

func TestSyncWeComMemberUserRestoresSoftDeletedUser(t *testing.T) {
	setupWeComSyncTestDB(t)

	deleted := model.User{
		ID:           1001,
		Username:     "zhuqian",
		PasswordHash: "old-hash",
		RealName:     "旧姓名",
		Role:         model.RoleEmployee,
		Status:       model.UserStatusInactive,
	}
	if err := model.DB.Create(&deleted).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := model.DB.Delete(&deleted).Error; err != nil {
		t.Fatalf("soft delete user: %v", err)
	}

	wxDeptID := 8
	member := util.WeChatDetailUser{
		UserID:     "ZhuQian",
		Name:       "朱倩",
		Department: []int{8},
		Mobile:     "18700797390",
	}

	user, action, err := syncWeComMemberUser(member, "zhuqian", &wxDeptID, "苏州同元软控/销售部", "[8]", model.RoleEmployee, model.UserStatusActive)
	if err != nil {
		t.Fatalf("sync user: %v", err)
	}
	if action != "restored" {
		t.Fatalf("action = %q, want restored", action)
	}
	if user.ID != deleted.ID {
		t.Fatalf("restored id = %d, want %d", user.ID, deleted.ID)
	}

	var restored model.User
	if err := model.DB.First(&restored, deleted.ID).Error; err != nil {
		t.Fatalf("restored user should be visible: %v", err)
	}
	if restored.DeletedAt.Valid {
		t.Fatalf("restored user is still soft deleted")
	}
	if restored.RealName != "朱倩" || restored.WxUserID != "zhuqian" || restored.Phone != "18700797390" {
		t.Fatalf("restored fields mismatch: %#v", restored)
	}
	if restored.Status != model.UserStatusActive {
		t.Fatalf("status = %q, want active", restored.Status)
	}

	var count int64
	if err := model.DB.Unscoped().Model(&model.User{}).Where("LOWER(username) = ?", "zhuqian").Count(&count).Error; err != nil {
		t.Fatalf("count users: %v", err)
	}
	if count != 1 {
		t.Fatalf("user count = %d, want 1", count)
	}
}

func TestHandleDepartedUsersAndRestore(t *testing.T) {
	t.Run("DepartedUser_WithActiveITAssets_KeepsUserActive", func(t *testing.T) {
		setupWeComSyncTestDB(t)

		user := model.User{
			ID:           2001,
			Username:     "active_user_1",
			PasswordHash: "x",
			RealName:     "测试",
			Role:         model.RoleEmployee,
			Status:       model.UserStatusActive,
		}
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		if err := model.DB.Create(&model.WxUser{ID: util.GenerateID(), UserID: user.ID, WxUserID: "active_user_1"}).Error; err != nil {
			t.Fatalf("create wxuser: %v", err)
		}
		if err := model.DB.Create(&model.ITAsset{
			AssetNo:           "IT-001",
			Category:          model.CategoryNB,
			Name:              "笔记本",
			Status:            model.ITAssetStatusInUse,
			ResponsibleUserID: &user.ID,
		}).Error; err != nil {
			t.Fatalf("create itasset: %v", err)
		}

		deleted, inactivated := handleDepartedUsers(map[string]bool{})
		if deleted != 0 {
			t.Fatalf("deleted = %d, want 0", deleted)
		}
		if inactivated != 0 {
			t.Fatalf("inactivated = %d, want 0", inactivated)
		}

		var got model.User
		if err := model.DB.Where("id = ?", user.ID).First(&got).Error; err != nil {
			t.Fatalf("query user: %v", err)
		}
		if got.Status != model.UserStatusActive {
			t.Fatalf("status = %q, want active", got.Status)
		}
	})

	t.Run("DepartedUser_NoAssets_SoftDeleted", func(t *testing.T) {
		setupWeComSyncTestDB(t)

		user := model.User{
			ID:           2002,
			Username:     "departs_user_2",
			PasswordHash: "x",
			RealName:     "测试",
			Role:         model.RoleEmployee,
			Status:       model.UserStatusActive,
		}
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		if err := model.DB.Create(&model.WxUser{ID: util.GenerateID(), UserID: user.ID, WxUserID: "departs_user_2"}).Error; err != nil {
			t.Fatalf("create wxuser: %v", err)
		}

		deleted, inactivated := handleDepartedUsers(map[string]bool{})
		if deleted != 1 {
			t.Fatalf("deleted = %d, want 1", deleted)
		}
		_ = inactivated

		var got model.User
		err := model.DB.Where("id = ?", user.ID).First(&got).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("expected ErrRecordNotFound, got %v", err)
		}
		if err := model.DB.Unscoped().Where("id = ?", user.ID).First(&got).Error; err != nil {
			t.Fatalf("unscoped query user: %v", err)
		}
		if !got.DeletedAt.Valid {
			t.Fatalf("DeletedAt.Valid = false, want true")
		}
	})

	t.Run("RestoreUsersWithActiveAssets_RecoversSoftDeleted", func(t *testing.T) {
		setupWeComSyncTestDB(t)

		user := model.User{
			ID:           2003,
			Username:     "restore_user_3",
			PasswordHash: "x",
			RealName:     "测试",
			Role:         model.RoleEmployee,
			Status:       model.UserStatusActive,
		}
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		if err := model.DB.Create(&model.WxUser{ID: util.GenerateID(), UserID: user.ID, WxUserID: "restore_user_3"}).Error; err != nil {
			t.Fatalf("create wxuser: %v", err)
		}
		if err := model.DB.Delete(&user).Error; err != nil {
			t.Fatalf("soft delete user: %v", err)
		}
		if err := model.DB.Create(&model.ITAsset{
			AssetNo:           "IT-003",
			Category:          model.CategoryNB,
			Name:              "笔记本",
			Status:            model.ITAssetStatusInUse,
			ResponsibleUserID: &user.ID,
		}).Error; err != nil {
			t.Fatalf("create itasset: %v", err)
		}

		n := restoreUsersWithActiveAssets()
		if n != 1 {
			t.Fatalf("restored = %d, want 1", n)
		}

		var got model.User
		if err := model.DB.Where("id = ?", user.ID).First(&got).Error; err != nil {
			t.Fatalf("query user: %v", err)
		}
		if got.Status != model.UserStatusActive {
			t.Fatalf("status = %q, want active", got.Status)
		}
		if got.DeletedAt.Valid {
			t.Fatalf("DeletedAt.Valid = true, want false")
		}
	})

	t.Run("DepartedUser_LegacyAssetTable_KeepsUserActive", func(t *testing.T) {
		setupWeComSyncTestDB(t)

		user := model.User{
			ID:           2004,
			Username:     "legacy_user_4",
			PasswordHash: "x",
			RealName:     "测试",
			Role:         model.RoleEmployee,
			Status:       model.UserStatusActive,
		}
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		if err := model.DB.Create(&model.WxUser{ID: util.GenerateID(), UserID: user.ID, WxUserID: "legacy_user_4"}).Error; err != nil {
			t.Fatalf("create wxuser: %v", err)
		}
		if err := model.DB.Create(&model.Asset{
			AssetNo:           "AST-004",
			Category:          model.CategoryNB,
			Name:              "笔记本",
			Status:            model.AssetStatusInUse,
			ResponsibleUserID: &user.ID,
		}).Error; err != nil {
			t.Fatalf("create asset: %v", err)
		}

		deleted, inactivated := handleDepartedUsers(map[string]bool{})
		if deleted != 0 {
			t.Fatalf("deleted = %d, want 0", deleted)
		}
		if inactivated != 0 {
			t.Fatalf("inactivated = %d, want 0", inactivated)
		}

		var got model.User
		if err := model.DB.Where("id = ?", user.ID).First(&got).Error; err != nil {
			t.Fatalf("query user: %v", err)
		}
		if got.Status != model.UserStatusActive {
			t.Fatalf("status = %q, want active", got.Status)
		}
	})

	t.Run("RestoreUsersWithActiveAssets_OnlyDisposed_NotRestored", func(t *testing.T) {
		setupWeComSyncTestDB(t)

		user := model.User{
			ID:           2005,
			Username:     "disposed_user_5",
			PasswordHash: "x",
			RealName:     "测试",
			Role:         model.RoleEmployee,
			Status:       model.UserStatusActive,
		}
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		if err := model.DB.Create(&model.WxUser{ID: util.GenerateID(), UserID: user.ID, WxUserID: "disposed_user_5"}).Error; err != nil {
			t.Fatalf("create wxuser: %v", err)
		}
		if err := model.DB.Delete(&user).Error; err != nil {
			t.Fatalf("soft delete user: %v", err)
		}
		if err := model.DB.Create(&model.ITAsset{
			AssetNo:           "IT-005",
			Category:          model.CategoryNB,
			Name:              "笔记本",
			Status:            model.ITAssetStatusDisposed,
			ResponsibleUserID: &user.ID,
		}).Error; err != nil {
			t.Fatalf("create itasset: %v", err)
		}

		n := restoreUsersWithActiveAssets()
		if n != 0 {
			t.Fatalf("restored = %d, want 0", n)
		}

		var got model.User
		err := model.DB.Where("id = ?", user.ID).First(&got).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("expected ErrRecordNotFound, got %v", err)
		}
		if err := model.DB.Unscoped().Where("id = ?", user.ID).First(&got).Error; err != nil {
			t.Fatalf("unscoped query user: %v", err)
		}
		if !got.DeletedAt.Valid {
			t.Fatalf("DeletedAt.Valid = false, want true")
		}
	})
}
