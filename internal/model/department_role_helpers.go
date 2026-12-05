package model

import (
	"errors"
	"sort"
	"strings"

	"gorm.io/gorm"
)

// GetUserEffectiveRolesInDepartment 获取用户在指定部门的有效角色（考虑层级继承）
// 一级部门角色可处理本部门及所有子部门
// 二级及以下部门角色可处理本部门及子部门
func GetUserEffectiveRolesInDepartment(userID int64, deptID int64) ([]string, error) {
	if userID == 0 || deptID == 0 {
		return []string{}, nil
	}

	// 获取目标部门信息
	var targetDept Department
	if err := DB.First(&targetDept, deptID).Error; err != nil {
		return nil, err
	}

	// 获取部门的祖先链和子孙链
	ancestorIDs, err := GetDepartmentAncestorIDs(deptID)
	if err != nil {
		return nil, err
	}

	descendantIDs, err := GetDepartmentDescendantIDs(deptID)
	if err != nil {
		return nil, err
	}

	// 合并当前部门、祖先、后代
	relevantDeptIDs := append([]int64{deptID}, ancestorIDs...)
	relevantDeptIDs = append(relevantDeptIDs, descendantIDs...)

	// 查询用户在这些部门中的角色分配
	var assignments []DepartmentRoleAssignment
	if err := DB.Where("user_id = ? AND department_id IN ?", userID, relevantDeptIDs).
		Find(&assignments).Error; err != nil {
		return nil, err
	}

	// 收集有效角色
	roleSet := make(map[string]bool)
	for _, assignment := range assignments {
		assignedDeptID := assignment.DepartmentID

		// 检查该角色分配是否对目标部门有效
		if isRoleEffectiveForDepartment(assignedDeptID, deptID) {
			roleSet[assignment.Role] = true
		}
	}

	roles := make([]string, 0, len(roleSet))
	for role := range roleSet {
		roles = append(roles, role)
	}
	return roles, nil
}

// isRoleEffectiveForDepartment 检查在assignedDeptID分配的角色是否对targetDeptID有效
func isRoleEffectiveForDepartment(assignedDeptID int64, targetDeptID int64) bool {
	if assignedDeptID == targetDeptID {
		return true
	}

	// 检查assignedDept是否为targetDept的祖先
	// 如果是，需要判断层级规则
	var assignedDept Department
	if err := DB.First(&assignedDept, assignedDeptID).Error; err != nil {
		return false
	}

	// 检查assignedDept是否为一级部门
	isFirstLevel := assignedDept.ParentID == nil || *assignedDept.ParentID == 0

	if isFirstLevel {
		// 一级部门角色对所有子孙部门有效
		descendantIDs, err := GetDepartmentDescendantIDs(assignedDeptID)
		if err != nil {
			return false
		}
		for _, id := range descendantIDs {
			if id == targetDeptID {
				return true
			}
		}
	} else {
		// 二级及以下部门角色仅对直接子孙有效
		descendantIDs, err := GetDepartmentDescendantIDs(assignedDeptID)
		if err != nil {
			return false
		}
		for _, id := range descendantIDs {
			if id == targetDeptID {
				return true
			}
		}
	}

	return false
}

// GetUsersWithRoleInDepartment 获取在指定部门拥有指定角色的所有用户（考虑层级继承）
func GetUsersWithRoleInDepartment(role string, deptID int64) ([]int64, error) {
	if role == "" || deptID == 0 {
		return []int64{}, nil
	}

	// 获取目标部门
	var targetDept Department
	if err := DB.First(&targetDept, deptID).Error; err != nil {
		return nil, err
	}

	// 获取祖先部门ID列表
	ancestorIDs, err := GetDepartmentAncestorIDs(deptID)
	if err != nil {
		return nil, err
	}

	// 相关部门 = 当前部门 + 祖先部门
	relevantDeptIDs := append([]int64{deptID}, ancestorIDs...)

	// 查询在这些部门中拥有该角色的用户
	var assignments []DepartmentRoleAssignment
	if err := DB.Where("role = ? AND department_id IN ?", role, relevantDeptIDs).
		Find(&assignments).Error; err != nil {
		return nil, err
	}

	// 过滤出有效的用户
	userIDSet := make(map[int64]bool)
	for _, assignment := range assignments {
		if isRoleEffectiveForDepartment(assignment.DepartmentID, deptID) {
			userIDSet[assignment.UserID] = true
		}
	}

	userIDs := make([]int64, 0, len(userIDSet))
	for userID := range userIDSet {
		userIDs = append(userIDs, userID)
	}
	return userIDs, nil
}

// GetDepartmentAncestorIDs 获取部门的所有祖先ID（从父到根）
func GetDepartmentAncestorIDs(deptID int64) ([]int64, error) {
	return GetDepartmentAncestorIDsWithDB(DB, deptID)
}

func GetDepartmentAncestorIDsWithDB(db *gorm.DB, deptID int64) ([]int64, error) {
	var ancestors []int64
	currentID := deptID

	for {
		var dept Department
		if err := db.Select("id", "parent_id").First(&dept, currentID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				break
			}
			return nil, err
		}

		if dept.ParentID == nil || *dept.ParentID == 0 {
			break
		}

		ancestors = append(ancestors, *dept.ParentID)
		currentID = *dept.ParentID

		// 防止无限循环
		if len(ancestors) > 100 {
			break
		}
	}

	return ancestors, nil
}

// GetDepartmentDescendantIDs 获取部门的所有子孙ID（递归）
func GetDepartmentDescendantIDs(deptID int64) ([]int64, error) {
	var descendants []int64
	var queue []int64
	queue = append(queue, deptID)
	visited := make(map[int64]bool)

	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]

		if visited[currentID] {
			continue
		}
		visited[currentID] = true

		// 查找直接子部门
		var children []Department
		if err := DB.Select("id").Where("parent_id = ?", currentID).Find(&children).Error; err != nil {
			return nil, err
		}

		for _, child := range children {
			descendants = append(descendants, child.ID)
			queue = append(queue, child.ID)
		}

		// 防止无限循环
		if len(descendants) > 1000 {
			break
		}
	}

	return descendants, nil
}

// GetDepartmentRootID 获取部门的根部门ID（一级部门）
func GetDepartmentRootID(deptID int64) (int64, error) {
	return GetDepartmentRootIDWithDB(DB, deptID)
}

func GetDepartmentRootIDWithDB(db *gorm.DB, deptID int64) (int64, error) {
	if deptID == 0 {
		return 0, nil
	}
	if db == nil {
		return 0, errors.New("database is nil")
	}

	currentID := deptID
	for i := 0; i < 100; i++ { // 防止无限循环
		var dept Department
		if err := db.Select("id", "parent_id").First(&dept, currentID).Error; err != nil {
			return 0, err
		}

		if dept.ParentID == nil || *dept.ParentID == 0 {
			return dept.ID, nil
		}

		currentID = *dept.ParentID
	}

	return deptID, nil
}

func normalizeRoleFilters(roles []string) []string {
	if len(roles) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(roles))
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		if _, ok := seen[role]; ok {
			continue
		}
		seen[role] = struct{}{}
		out = append(out, role)
	}
	return out
}

// GetUserRoleScopedDepartmentIDs 获取用户在指定角色集合下可管理的部门范围。
// 规则：角色所在部门 + 该部门所有子孙部门。
func GetUserRoleScopedDepartmentIDs(userID int64, roles []string) ([]int64, error) {
	if userID <= 0 {
		return []int64{}, nil
	}
	normalizedRoles := normalizeRoleFilters(roles)
	if len(normalizedRoles) == 0 {
		return []int64{}, nil
	}

	var assignments []DepartmentRoleAssignment
	if err := DB.Select("department_id", "role").
		Where("user_id = ? AND role IN ?", userID, normalizedRoles).
		Find(&assignments).Error; err != nil {
		return nil, err
	}
	if len(assignments) == 0 {
		return []int64{}, nil
	}

	deptSet := make(map[int64]struct{}, len(assignments)*2)
	for _, assignment := range assignments {
		if assignment.DepartmentID <= 0 {
			continue
		}
		deptSet[assignment.DepartmentID] = struct{}{}
		descendantIDs, err := GetDepartmentDescendantIDs(assignment.DepartmentID)
		if err != nil {
			return nil, err
		}
		for _, id := range descendantIDs {
			if id <= 0 {
				continue
			}
			deptSet[id] = struct{}{}
		}
	}

	result := make([]int64, 0, len(deptSet))
	for id := range deptSet {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result, nil
}

// HasUserRoleInDepartment 检查用户是否在指定部门拥有指定角色（考虑层级）
func HasUserRoleInDepartment(userID int64, role string, deptID int64) bool {
	roles, err := GetUserEffectiveRolesInDepartment(userID, deptID)
	if err != nil {
		return false
	}
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}
