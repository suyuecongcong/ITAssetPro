package model

import (
	"gorm.io/gorm"
)

// UserDepartmentAssignment 用户-部门多对多关联表
type UserDepartmentAssignment struct {
	UserID       int64 `gorm:"primaryKey" json:"user_id"`
	DepartmentID int64 `gorm:"primaryKey" json:"department_id"`
}

func (UserDepartmentAssignment) TableName() string {
	return "user_department_assignments"
}

// AddUserToDepartment 将用户添加到部门（如已存在则跳过）
// 同时同步 users.department_id（主部门缓存）
func AddUserToDepartment(userID, departmentID int64) error {
	if userID <= 0 || departmentID <= 0 {
		return nil
	}

	// 检查是否已存在
	var count int64
	DB.Model(&UserDepartmentAssignment{}).
		Where("user_id = ? AND department_id = ?", userID, departmentID).
		Count(&count)
	if count > 0 {
		return nil
	}

	// 插入关联行
	assignment := UserDepartmentAssignment{
		UserID:       userID,
		DepartmentID: departmentID,
	}
	if err := DB.Create(&assignment).Error; err != nil {
		return err
	}

	// 同步主部门：如果用户当前无主部门，设置为新加入的部门
	var user User
	if err := DB.Select("id, department_id").First(&user, userID).Error; err != nil {
		return nil // 用户可能已删除
	}
	if user.DepartmentID == nil {
		DB.Model(&User{}).Where("id = ?", userID).Update("department_id", departmentID)
	}

	return nil
}

// RemoveUserFromDepartment 从部门中移除用户
// 同步 users.department_id：切换到剩余的第一个部门，或置空
func RemoveUserFromDepartment(userID, departmentID int64) error {
	if err := DB.Where("user_id = ? AND department_id = ?", userID, departmentID).
		Delete(&UserDepartmentAssignment{}).Error; err != nil {
		return err
	}

	// 同步主部门
	syncPrimaryDepartment(userID)
	return nil
}

// GetUserAllDepartmentIDs 获取用户所有部门ID
func GetUserAllDepartmentIDs(userID int64) ([]int64, error) {
	var deptIDs []int64
	err := DB.Model(&UserDepartmentAssignment{}).
		Where("user_id = ?", userID).
		Pluck("department_id", &deptIDs).Error
	return deptIDs, err
}

// GetUserAllDepartments 获取用户所有部门（含完整信息）
func GetUserAllDepartments(userID int64) ([]Department, error) {
	var depts []Department
	err := DB.Joins("JOIN user_department_assignments uda ON uda.department_id = departments.id").
		Where("uda.user_id = ?", userID).
		Find(&depts).Error
	return depts, err
}

// GetUsersInDepartment 获取部门下所有用户
func GetUsersInDepartment(departmentID int64) ([]User, error) {
	var users []User
	err := DB.Joins("JOIN user_department_assignments uda ON uda.user_id = users.id").
		Where("uda.department_id = ?", departmentID).
		Find(&users).Error
	return users, err
}

// GetDepartmentUserIDs 获取部门下所有用户ID
func GetDepartmentUserIDs(departmentID int64) ([]int64, error) {
	var userIDs []int64
	err := DB.Model(&UserDepartmentAssignment{}).
		Where("department_id = ?", departmentID).
		Pluck("user_id", &userIDs).Error
	return userIDs, err
}

// SyncUserDepartments 事务替换用户所有部门关联
func SyncUserDepartments(userID int64, departmentIDs []int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		// 删除旧关联
		if err := tx.Where("user_id = ?", userID).Delete(&UserDepartmentAssignment{}).Error; err != nil {
			return err
		}

		// 插入新关联
		for _, deptID := range departmentIDs {
			if deptID <= 0 {
				continue
			}
			if err := tx.Create(&UserDepartmentAssignment{
				UserID:       userID,
				DepartmentID: deptID,
			}).Error; err != nil {
				return err
			}
		}

		// 同步主部门
		var primaryDeptID *int64
		if len(departmentIDs) > 0 {
			primaryDeptID = &departmentIDs[0]
		}
		if err := tx.Model(&User{}).Where("id = ?", userID).Update("department_id", primaryDeptID).Error; err != nil {
			return err
		}

		if err := tx.Model(&ITAsset{}).
			Where("responsible_user_id = ?", userID).
			Update("responsible_department_id", primaryDeptID).Error; err != nil {
			return err
		}

		if err := tx.Model(&ITAsset{}).
			Where("pending_user_id = ?", userID).
			Update("pending_department_id", primaryDeptID).Error; err != nil {
			return err
		}

		return nil
	})
}

// syncPrimaryDepartment 同步用户主部门字段
func syncPrimaryDepartment(userID int64) {
	var deptIDs []int64
	DB.Model(&UserDepartmentAssignment{}).
		Where("user_id = ?", userID).
		Order("rowid ASC").
		Pluck("department_id", &deptIDs)

	var primaryDeptID *int64
	if len(deptIDs) > 0 {
		primaryDeptID = &deptIDs[0]
	}
	DB.Model(&User{}).Where("id = ?", userID).Update("department_id", primaryDeptID)
}

// GetUserIDsInDepartmentScope 获取部门范围内所有用户ID（含主部门 + 多部门关联）
func GetUserIDsInDepartmentScope(deptIDs []int64) ([]int64, error) {
	if len(deptIDs) == 0 {
		return nil, nil
	}
	seen := make(map[int64]struct{})

	var primaryUsers []int64
	DB.Model(&User{}).Where("department_id IN ? AND status = ?", deptIDs, UserStatusActive).
		Pluck("id", &primaryUsers)
	for _, id := range primaryUsers {
		if id > 0 {
			seen[id] = struct{}{}
		}
	}

	var assignUsers []int64
	DB.Model(&UserDepartmentAssignment{}).Where("department_id IN ?", deptIDs).
		Pluck("user_id", &assignUsers)
	for _, id := range assignUsers {
		if id > 0 {
			seen[id] = struct{}{}
		}
	}

	result := make([]int64, 0, len(seen))
	for id := range seen {
		result = append(result, id)
	}
	return result, nil
}

// MigrateDepartmentIDToJunctionTable 迁移存量数据（幂等）
// 将 users.department_id 中有值但关联表缺失的记录补齐
func MigrateDepartmentIDToJunctionTable() error {
	var users []User
	if err := DB.Select("id, department_id").Where("department_id IS NOT NULL AND department_id > 0").Find(&users).Error; err != nil {
		return err
	}

	migrated := 0
	for _, user := range users {
		if user.DepartmentID == nil || *user.DepartmentID <= 0 {
			continue
		}

		var count int64
		DB.Model(&UserDepartmentAssignment{}).
			Where("user_id = ? AND department_id = ?", user.ID, *user.DepartmentID).
			Count(&count)
		if count == 0 {
			DB.Create(&UserDepartmentAssignment{
				UserID:       user.ID,
				DepartmentID: *user.DepartmentID,
			})
			migrated++
		}
	}

	if migrated > 0 {
		DB.Exec("SELECT 1") // 触发日志
	}
	return nil
}

// ReconcileSingleDepartmentAssignments 对齐本地“单部门”口径（幂等）
// 规则：user_department_assignments 仅保留 users.department_id 对应的一条关联。
func ReconcileSingleDepartmentAssignments() error {
	if DB == nil {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`
			DELETE FROM user_department_assignments
			WHERE user_id IN (
				SELECT id FROM users WHERE department_id IS NULL OR department_id = 0
			)
		`).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			DELETE FROM user_department_assignments
			WHERE user_id IN (
				SELECT id FROM users WHERE department_id IS NOT NULL AND department_id > 0
			)
			AND department_id <> (
				SELECT u.department_id FROM users u WHERE u.id = user_department_assignments.user_id
			)
		`).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			INSERT OR IGNORE INTO user_department_assignments (user_id, department_id)
			SELECT id, department_id
			FROM users
			WHERE department_id IS NOT NULL AND department_id > 0
		`).Error; err != nil {
			return err
		}

		return nil
	})
}
