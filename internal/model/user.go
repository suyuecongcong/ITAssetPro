package model

import (
	"time"

	"gorm.io/gorm"
)

// 用户角色常量
const (
	RoleAdmin      = "admin"       // 系统管理员
	RolePurchase   = "purchase"    // 采购
	RoleAssetAdmin = "asset_admin" // 资产管理员
	RoleITEngineer = "it_engineer" // IT工程师
	RoleFinance    = "finance"     // 财务
	RoleEmployee   = "employee"    // 普通员工
)

// 用户状态常量
const (
	UserStatusActive   = "active"
	UserStatusInactive = "inactive"
)

// User 用户模型
type User struct {
	ID              int64          `gorm:"primaryKey" json:"id"`
	IDStr           string         `gorm:"-" json:"id_str,omitempty"`
	Username        string         `gorm:"uniqueIndex;size:50;not null" json:"username"`
	PasswordHash    string         `gorm:"size:255;not null" json:"-"`
	RealName        string         `gorm:"size:50" json:"real_name"`
	Email           string         `gorm:"size:100" json:"email"`
	Phone           string         `gorm:"size:20" json:"phone"`
	WxUserID        string         `gorm:"size:64" json:"wx_userid"`             // 企业微信用户ID，用于消息推送
	WxDepartmentID  *int           `gorm:"default:null" json:"wx_department_id"` // 企微部门ID参考
	WxDeptName      string         `gorm:"size:200" json:"wx_dept_name"`
	WxDepartmentIDs string         `gorm:"size:500" json:"wx_department_ids"` // 企微部门路径（如"研发中心/后台组"）
	Role            string         `gorm:"size:20;not null;default:employee" json:"role"`
	DepartmentID    *int64         `gorm:"index" json:"department_id"`
	Department      *Department    `gorm:"foreignKey:DepartmentID" json:"department,omitempty"`
	Departments     []Department   `gorm:"many2many:user_department_assignments;joinForeignKey:UserID;joinReferences:DepartmentID" json:"departments,omitempty"`
	Status          string         `gorm:"size:20;not null;default:active" json:"status"`
	WeComDepartedAt *time.Time     `gorm:"column:wecom_departed_at" json:"wecom_departed_at"` // 通讯录核验离职时间，与账号启用状态独立
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

// GetWxUserID 获取用户的企业微信用户ID，优先使用 WxUserID 字段，否则使用 Username
func (u *User) GetWxUserID() string {
	if u.WxUserID != "" {
		return u.WxUserID
	}
	return u.Username
}

// TableName 指定表名
func (User) TableName() string {
	return "users"
}

// IsActive 检查用户是否激活
func (u *User) IsActive() bool {
	return u.Status == UserStatusActive
}

// HasRole 检查用户是否具有指定角色
func (u *User) HasRole(role string) bool {
	return u.Role == role
}

// CanAccessWorkflow 检查用户是否可以访问工作流
func (u *User) CanAccessWorkflow(businessType string, step int) bool {
	switch businessType {
	case "purchase_entry":
		switch step {
		case 1:
			return u.Role == RolePurchase
		case 2:
			return u.Role == RoleAssetAdmin
		case 3:
			return u.Role == RoleITEngineer
		case 4:
			return u.Role == RoleFinance
		}
	case "asset_receive":
		return u.Role == RoleEmployee
	case "asset_return":
		return u.Role == RoleITEngineer || u.Role == RoleAssetAdmin
	case "repair":
		return u.Role == RoleITEngineer
	}
	return false
}
