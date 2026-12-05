package model

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gorm.io/gorm"
)

// AIActorState is the database-snapshot input for AI request authorization.
type AIActorState struct {
	Roles            []string
	DepartmentScopes []int64
	LocationScopes   []LocationAccessScope
	ScopedITEngineer bool
}

// ResolveAIActorState resolves roles and scopes from one context-bound database handle.
func ResolveAIActorState(ctx context.Context, db *gorm.DB, user *User) (AIActorState, error) {
	_ = ctx // The resolver binds the context before it starts the snapshot transaction.
	if db == nil || user == nil || user.ID <= 0 {
		return AIActorState{}, fmt.Errorf("actor database and user are required")
	}
	tx := db
	var assignments []DepartmentRoleAssignment
	if err := tx.Where("user_id = ?", user.ID).Find(&assignments).Error; err != nil {
		return AIActorState{}, err
	}
	var itAssignments []DepartmentITEngineerAssignment
	if err := tx.Where("user_id = ?", user.ID).Find(&itAssignments).Error; err != nil {
		return AIActorState{}, err
	}
	locations, err := loadAIActorLocations(ctx, tx)
	if err != nil {
		return AIActorState{}, err
	}
	roles := []string{RoleEmployee}
	if user.Role == RoleAdmin {
		roles = append(roles, RoleAdmin)
	}
	for _, assignment := range assignments {
		roles = append(roles, assignment.Role)
	}
	for _, location := range locations {
		for role, ids := range location.RoleAssignments {
			if IsLocationScopedRole(role) && int64InSlice(ids, user.ID) {
				roles = append(roles, role)
			}
		}
	}
	if len(itAssignments) > 0 {
		roles = append(roles, RoleITEngineer)
	}
	roles = normalizeAIActorRoles(roles)

	var departments []Department
	if err := tx.Select("id", "parent_id").Find(&departments).Error; err != nil {
		return AIActorState{}, err
	}
	children := make(map[int64][]int64, len(departments))
	for _, department := range departments {
		if department.ParentID != nil && *department.ParentID > 0 {
			children[*department.ParentID] = append(children[*department.ParentID], department.ID)
		}
	}
	scopes := make(map[int64]struct{})
	if user.DepartmentID != nil && *user.DepartmentID > 0 {
		scopes[*user.DepartmentID] = struct{}{}
	}
	for _, assignment := range assignments {
		addAIActorDepartmentScope(scopes, children, assignment.DepartmentID)
	}
	state := AIActorState{Roles: roles}
	for _, assignment := range itAssignments {
		addAIActorDepartmentScope(scopes, children, assignment.DepartmentID)
		state.ScopedITEngineer = true
	}
	state.DepartmentScopes = sortedAIActorIDs(scopes)
	state.LocationScopes = aiActorLocationScopes(locations, roles, user.ID)
	return state, nil
}

func loadAIActorLocations(ctx context.Context, db *gorm.DB) ([]PersonnelStorageLocation, error) {
	var setting AppSetting
	err := db.Where("key = ?", PersonnelStorageLocationSettingKey).First(&setting).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var locations []PersonnelStorageLocation
	if err := json.Unmarshal([]byte(setting.Value), &locations); err != nil {
		return nil, err
	}
	result := make([]PersonnelStorageLocation, 0, len(locations))
	for _, location := range locations {
		location = normalizePersonnelStorageLocation(location)
		if location.Name != "" {
			result = append(result, location)
		}
	}
	sort.Slice(result, func(i, j int) bool { return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name) })
	return result, nil
}

func normalizeAIActorRoles(roles []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(roles))
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		if _, exists := seen[role]; !exists {
			seen[role] = struct{}{}
			result = append(result, role)
		}
	}
	sort.Strings(result)
	return result
}

func addAIActorDepartmentScope(scopes map[int64]struct{}, children map[int64][]int64, id int64) {
	if id <= 0 {
		return
	}
	queue := []int64{id}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if _, seen := scopes[current]; seen {
			continue
		}
		scopes[current] = struct{}{}
		queue = append(queue, children[current]...)
	}
}

func sortedAIActorIDs(scopes map[int64]struct{}) []int64 {
	result := make([]int64, 0, len(scopes))
	for id := range scopes {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func aiActorLocationScopes(locations []PersonnelStorageLocation, roles []string, userID int64) []LocationAccessScope {
	roleSet := map[string]struct{}{}
	for _, role := range roles {
		if IsLocationScopedRole(role) {
			roleSet[role] = struct{}{}
		}
	}
	seen := map[string]LocationAccessScope{}
	for _, location := range locations {
		for role := range roleSet {
			assigned, ok := assignedStorageLocationForUserRole(locations, location.Name, role, userID)
			if !ok {
				continue
			}
			key := strings.ToLower(location.Name)
			seen[key] = LocationAccessScope{Name: location.Name, Role: role, Source: location.Source, Inherited: !strings.EqualFold(assigned.Name, location.Name)}
		}
	}
	result := make([]LocationAccessScope, 0, len(seen))
	for _, scope := range seen {
		result = append(result, scope)
	}
	sort.Slice(result, func(i, j int) bool { return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name) })
	return result
}
