package model

import (
	"time"

	"gorm.io/gorm"
)

// DepartmentManagerAssignment 部门负责人关联表
// 使用多对多关系来存储每个部门的多个负责人
type DepartmentManagerAssignment struct {
	DepartmentID int64     `gorm:"primaryKey" json:"department_id"`
	UserID       int64     `gorm:"primaryKey" json:"user_id"`
	CreatedAt    time.Time `json:"created_at"`
}

func (DepartmentManagerAssignment) TableName() string {
	return "department_manager_assignments"
}

// SetDepartmentManagers 为部门设置负责人列表（覆盖式）
func SetDepartmentManagers(departmentID int64, managerIDs []int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("department_id = ?", departmentID).Delete(&DepartmentManagerAssignment{}).Error; err != nil {
			return err
		}
		if len(managerIDs) == 0 {
			return nil
		}
		for _, userID := range managerIDs {
			if userID <= 0 {
				continue
			}
			assignment := DepartmentManagerAssignment{
				DepartmentID: departmentID,
				UserID:       userID,
			}
			if err := tx.Create(&assignment).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
