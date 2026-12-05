package model

import (
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// DepartmentRoleAssignment 部门角色分配表
// 用于在部门层级上分配角色（采购、资产管理员、IT工程师、财务）
type DepartmentRoleAssignment struct {
	ID           int64       `gorm:"primaryKey" json:"id"`
	DepartmentID int64       `gorm:"index:idx_dept_role_user,unique;not null" json:"department_id"`
	UserID       int64       `gorm:"index:idx_dept_role_user,unique;not null" json:"user_id"`
	Role         string      `gorm:"index:idx_dept_role_user,unique;size:20;not null" json:"role"`
	Department   *Department `gorm:"foreignKey:DepartmentID" json:"department,omitempty"`
	User         *User       `gorm:"foreignKey:UserID" json:"user,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
}

func (DepartmentRoleAssignment) TableName() string {
	return "department_role_assignments"
}

// GetUsersByDepartmentRole 获取在任意部门拥有指定角色的用户（去重，含部门预加载）
func GetUsersByDepartmentRole(role string) ([]User, error) {
	role = strings.TrimSpace(role)
	if role == "" {
		return []User{}, nil
	}
	var users []User
	if err := DB.Model(&User{}).
		Select("users.*").
		Joins("JOIN department_role_assignments dra ON dra.user_id = users.id").
		Where("dra.role = ? AND users.status = ?", role, UserStatusActive).
		Distinct().
		Preload("Department").
		Find(&users).Error; err != nil {
		return nil, err
	}
	if locationUsers, err := GetUsersByLocationRole(role); err == nil && len(locationUsers) > 0 {
		seen := make(map[int64]struct{}, len(users)+len(locationUsers))
		for _, user := range users {
			seen[user.ID] = struct{}{}
		}
		for _, user := range locationUsers {
			if _, ok := seen[user.ID]; ok {
				continue
			}
			users = append(users, user)
			seen[user.ID] = struct{}{}
		}
	}
	return users, nil
}

// ResolveDepartmentRoleUserIDs 根据部门ID逐级兜底解析指定角色配置
// 规则：优先当前部门；若当前层无可用用户，再向父级部门回退；命中首个部门即停止
func ResolveDepartmentRoleUserIDs(departmentID int64, role string) ([]int64, int64, error) {
	if departmentID <= 0 {
		return nil, 0, nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return nil, 0, nil
	}

	ancestorIDs, err := GetDepartmentAncestorIDs(departmentID)
	if err != nil {
		return nil, 0, err
	}
	deptChain := make([]int64, 0, len(ancestorIDs)+1)
	deptChain = append(deptChain, departmentID)
	for _, id := range ancestorIDs {
		if id > 0 {
			deptChain = append(deptChain, id)
		}
	}

	var assignments []DepartmentRoleAssignment
	if err := DB.Select("department_id", "user_id").
		Where("role = ? AND department_id IN ?", role, deptChain).
		Find(&assignments).Error; err != nil {
		return nil, 0, err
	}
	if len(assignments) == 0 {
		return nil, 0, nil
	}

	usersByDept := make(map[int64][]int64)
	for _, assignment := range assignments {
		if assignment.DepartmentID <= 0 || assignment.UserID <= 0 {
			continue
		}
		usersByDept[assignment.DepartmentID] = append(usersByDept[assignment.DepartmentID], assignment.UserID)
	}

	allCandidateIDs := make([]int64, 0, len(assignments))
	seenAllCandidate := make(map[int64]struct{}, len(assignments))
	for _, deptUserIDs := range usersByDept {
		for _, uid := range deptUserIDs {
			if uid <= 0 {
				continue
			}
			if _, exists := seenAllCandidate[uid]; exists {
				continue
			}
			seenAllCandidate[uid] = struct{}{}
			allCandidateIDs = append(allCandidateIDs, uid)
		}
	}
	if len(allCandidateIDs) == 0 {
		return nil, 0, nil
	}

	var activeIDs []int64
	if err := DB.Model(&User{}).
		Where("id IN ? AND status = ?", allCandidateIDs, UserStatusActive).
		Pluck("id", &activeIDs).Error; err != nil {
		return nil, 0, err
	}
	if len(activeIDs) == 0 {
		return nil, 0, nil
	}
	activeSet := make(map[int64]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		activeSet[id] = struct{}{}
	}

	for _, deptID := range deptChain {
		deptUserIDs := usersByDept[deptID]
		if len(deptUserIDs) == 0 {
			continue
		}
		current := make([]int64, 0, len(deptUserIDs))
		seenCurrent := make(map[int64]struct{}, len(deptUserIDs))
		for _, uid := range deptUserIDs {
			if uid <= 0 {
				continue
			}
			if _, ok := activeSet[uid]; !ok {
				continue
			}
			if _, exists := seenCurrent[uid]; exists {
				continue
			}
			seenCurrent[uid] = struct{}{}
			current = append(current, uid)
		}
		if len(current) > 0 {
			return current, deptID, nil
		}
	}
	return nil, 0, nil
}

// HasUserDepartmentRole 检查用户是否在任意部门拥有指定角色
func HasUserDepartmentRole(userID int64, role string) bool {
	if userID <= 0 {
		return false
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return false
	}
	var count int64
	DB.Model(&DepartmentRoleAssignment{}).
		Where("user_id = ? AND role = ?", userID, role).
		Count(&count)
	return count > 0
}

// GetDepartmentRoleUsers 获取指定部门的指定角色的用户列表
func GetDepartmentRoleUsers(deptID int64, role string) ([]User, error) {
	var assignments []DepartmentRoleAssignment
	if err := DB.Preload("User").Preload("User.Department").
		Where("department_id = ? AND role = ?", deptID, role).
		Find(&assignments).Error; err != nil {
		return nil, err
	}
	users := make([]User, 0, len(assignments))
	for _, a := range assignments {
		if a.User != nil {
			users = append(users, *a.User)
		}
	}
	return users, nil
}

// GetDepartmentActiveRoleUserIDs 获取指定部门指定角色的在职用户ID（仅本部门，不做父级兜底）
func GetDepartmentActiveRoleUserIDs(deptID int64, role string) ([]int64, error) {
	if deptID <= 0 {
		return []int64{}, nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return []int64{}, nil
	}

	var userIDs []int64
	if err := DB.Table("department_role_assignments dra").
		Select("DISTINCT dra.user_id").
		Joins("JOIN users u ON u.id = dra.user_id AND u.deleted_at IS NULL").
		Where("dra.department_id = ? AND dra.role = ? AND u.status = ?", deptID, role, UserStatusActive).
		Pluck("dra.user_id", &userIDs).Error; err != nil {
		return nil, err
	}
	return userIDs, nil
}

// GetUserDepartmentRoles 获取用户在指定部门的角色列表
func GetUserDepartmentRoles(userID int64, deptID int64) ([]string, error) {
	var assignments []DepartmentRoleAssignment
	if err := DB.Where("user_id = ? AND department_id = ?", userID, deptID).
		Find(&assignments).Error; err != nil {
		return nil, err
	}
	roles := make([]string, len(assignments))
	for i, a := range assignments {
		roles[i] = a.Role
	}
	return roles, nil
}

// SetDepartmentRoleUsers 设置指定部门指定角色的用户列表（替换现有的）
func SetDepartmentRoleUsers(deptID int64, role string, userIDs []int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("department_id = ? AND role = ?", deptID, role).
			Delete(&DepartmentRoleAssignment{}).Error; err != nil {
			return err
		}
		for _, userID := range userIDs {
			assignment := DepartmentRoleAssignment{
				DepartmentID: deptID,
				UserID:       userID,
				Role:         role,
			}
			if err := tx.Create(&assignment).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// GetAllDepartmentRoleAssignments 获取所有部门的角色分配
func GetAllDepartmentRoleAssignments() ([]DepartmentRoleAssignment, error) {
	var assignments []DepartmentRoleAssignment
	if err := DB.Preload("Department").Preload("User").Preload("User.Department").
		Order("department_id ASC, role ASC").
		Find(&assignments).Error; err != nil {
		return nil, err
	}
	return assignments, nil
}

// HasDepartmentRole 检查用户是否在指定部门拥有指定角色
func HasDepartmentRole(userID int64, deptID int64, role string) bool {
	var count int64
	DB.Model(&DepartmentRoleAssignment{}).
		Where("user_id = ? AND department_id = ? AND role = ?", userID, deptID, role).
		Count(&count)
	return count > 0
}

// GetUserAllDepartmentRoles 获取用户在所有部门的角色分配
func GetUserAllDepartmentRoles(userID int64) ([]DepartmentRoleAssignment, error) {
	var assignments []DepartmentRoleAssignment
	if err := DB.Preload("Department").
		Where("user_id = ?", userID).
		Order("department_id ASC").
		Find(&assignments).Error; err != nil {
		return nil, err
	}
	return assignments, nil
}

// GetUserAssignedDepartmentRoles 获取用户在部门维度被授予的角色（去重）
func GetUserAssignedDepartmentRoles(userID int64) ([]string, error) {
	if userID <= 0 {
		return []string{}, nil
	}

	var roles []string
	if err := DB.Model(&DepartmentRoleAssignment{}).
		Distinct("role").
		Where("user_id = ?", userID).
		Pluck("role", &roles).Error; err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(roles))
	result := make([]string, 0, len(roles))
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		if _, ok := seen[role]; ok {
			continue
		}
		seen[role] = struct{}{}
		result = append(result, role)
	}
	sort.Strings(result)
	return result, nil
}
