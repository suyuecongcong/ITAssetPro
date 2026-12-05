package model

import (
	"sort"
	"strings"
)

// ResolveUserRoles returns the roles currently assigned to a user.
func ResolveUserRoles(user *User) ([]string, error) {
	if user == nil {
		return []string{RoleEmployee}, nil
	}

	roles := make([]string, 0, 5)
	if user.Role == RoleAdmin {
		roles = append(roles, RoleAdmin)
	}
	if user.DepartmentID != nil && *user.DepartmentID > 0 {
		deptRoles, err := GetUserEffectiveRolesInDepartment(user.ID, *user.DepartmentID)
		if err != nil {
			return nil, err
		}
		roles = append(roles, deptRoles...)
	}
	assignedDepartmentRoles, err := GetUserAssignedDepartmentRoles(user.ID)
	if err != nil {
		return nil, err
	}
	roles = append(roles, assignedDepartmentRoles...)
	assignedLocationRoles, err := GetUserAssignedLocationRoles(user.ID)
	if err != nil {
		return nil, err
	}
	roles = append(roles, assignedLocationRoles...)
	itDepartmentIDs, err := GetDepartmentITEngineerDepartmentIDs(user.ID)
	if err != nil {
		return nil, err
	}
	if len(itDepartmentIDs) > 0 {
		roles = append(roles, RoleITEngineer)
	}
	roles = append(roles, RoleEmployee)

	seen := make(map[string]struct{}, len(roles))
	result := make([]string, 0, len(roles))
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		if _, exists := seen[role]; exists {
			continue
		}
		seen[role] = struct{}{}
		result = append(result, role)
	}
	sort.Strings(result)
	return result, nil
}
