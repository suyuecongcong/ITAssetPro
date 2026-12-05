package model

import (
	"sort"
	"strings"

	"gorm.io/gorm"
)

const PersonnelRegionSettingKey = "personnel.regions"
const PersonnelStorageLocationSettingKey = "personnel.storage_locations"

const (
	StorageLocationSourceBuiltin = "builtin"
	StorageLocationSourceManual  = "manual"
)

type PersonnelRegion struct {
	Name            string             `json:"name"`
	CodePrefix      string             `json:"code_prefix"`
	DepartmentID    int64              `json:"department_id"`
	RoleAssignments map[string][]int64 `json:"role_assignments,omitempty"`
}

type PersonnelStorageLocation struct {
	Name            string             `json:"name"`
	ParentName      string             `json:"parent_name,omitempty"`
	Source          string             `json:"source"`
	RoleAssignments map[string][]int64 `json:"role_assignments,omitempty"`
}

type LocationAccessScope struct {
	Name      string   `json:"name"`
	Exclude   []string `json:"exclude,omitempty"`
	Role      string   `json:"role,omitempty"`
	Source    string   `json:"source,omitempty"`
	Inherited bool     `json:"inherited,omitempty"`
}

var BuiltinPersonnelRegions = []PersonnelRegion{
	{Name: "总部", CodePrefix: "0512"},
	{Name: "武汉", CodePrefix: "0027"},
	{Name: "北京", CodePrefix: "0010"},
	{Name: "成都", CodePrefix: "0028"},
	{Name: "西安", CodePrefix: "0029"},
	{Name: "深圳", CodePrefix: "0755"},
	{Name: "上海", CodePrefix: "0021"},
	{Name: "沈阳", CodePrefix: "0024"},
}

func normalizePersonnelRegion(region PersonnelRegion) PersonnelRegion {
	region.Name = strings.TrimSpace(region.Name)
	region.CodePrefix = strings.ToUpper(strings.TrimSpace(region.CodePrefix))
	if region.DepartmentID < 0 {
		region.DepartmentID = 0
	}
	if len(region.RoleAssignments) > 0 {
		normalized := make(map[string][]int64, len(region.RoleAssignments))
		for role, userIDs := range region.RoleAssignments {
			role = strings.TrimSpace(role)
			if role == "" {
				continue
			}
			seen := map[int64]struct{}{}
			ids := make([]int64, 0, len(userIDs))
			for _, id := range userIDs {
				if id <= 0 {
					continue
				}
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
			if len(ids) > 0 {
				sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
				normalized[role] = ids
			}
		}
		region.RoleAssignments = normalized
	} else {
		region.RoleAssignments = nil
	}
	return region
}

func normalizeRoleAssignments(assignments map[string][]int64) map[string][]int64 {
	if len(assignments) == 0 {
		return nil
	}
	normalized := make(map[string][]int64, len(assignments))
	for role, userIDs := range assignments {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		seen := map[int64]struct{}{}
		ids := make([]int64, 0, len(userIDs))
		for _, id := range userIDs {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
		if len(ids) > 0 {
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			normalized[role] = ids
		}
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func normalizePersonnelStorageLocation(location PersonnelStorageLocation) PersonnelStorageLocation {
	location.Name = strings.TrimSpace(location.Name)
	location.ParentName = strings.TrimSpace(location.ParentName)
	if strings.EqualFold(location.ParentName, location.Name) {
		location.ParentName = ""
	}
	location.Source = strings.TrimSpace(location.Source)
	if location.Source != StorageLocationSourceBuiltin {
		location.Source = StorageLocationSourceManual
	}
	location.RoleAssignments = normalizeRoleAssignments(location.RoleAssignments)
	return location
}

func mergePersonnelRegions(groups ...[]PersonnelRegion) []PersonnelRegion {
	result := make([]PersonnelRegion, 0)
	indexByName := make(map[string]int)
	for _, group := range groups {
		for _, raw := range group {
			region := normalizePersonnelRegion(raw)
			if region.Name == "" || region.CodePrefix == "" {
				continue
			}
			key := strings.ToLower(region.Name)
			if idx, ok := indexByName[key]; ok {
				result[idx] = region
				continue
			}
			indexByName[key] = len(result)
			result = append(result, region)
		}
	}
	return result
}

func LoadPersonnelRegions() ([]PersonnelRegion, error) {
	return LoadPersonnelRegionsWithDB(DB)
}

func LoadPersonnelRegionsWithDB(db *gorm.DB) ([]PersonnelRegion, error) {
	var saved []PersonnelRegion
	if err := GetJSONSettingWithDB(db, PersonnelRegionSettingKey, &saved); err != nil {
		var legacy []string
		if legacyErr := GetJSONSettingWithDB(db, PersonnelRegionSettingKey, &legacy); legacyErr != nil {
			return nil, err
		}
		for _, name := range legacy {
			normalized := strings.TrimSpace(name)
			if normalized == "" {
				continue
			}
			saved = append(saved, PersonnelRegion{Name: normalized})
		}
	}
	return mergePersonnelRegions(BuiltinPersonnelRegions, saved), nil
}

func SavePersonnelRegions(regions []PersonnelRegion) error {
	merged := mergePersonnelRegions(BuiltinPersonnelRegions, regions)
	return SetJSONSetting(PersonnelRegionSettingKey, merged)
}

func loadBuiltinStorageLocationNamesWithDB(db *gorm.DB) ([]string, error) {
	if db == nil {
		return []string{}, nil
	}
	seen := map[string]struct{}{}
	names := make([]string, 0)
	add := func(values []string) {
		for _, value := range values {
			name := strings.TrimSpace(value)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			names = append(names, name)
		}
	}
	var current []string
	if err := db.Model(&ITAsset{}).Where("TRIM(location) <> ''").Distinct().Pluck("location", &current).Error; err != nil {
		return nil, err
	}
	add(current)
	var pending []string
	if err := db.Model(&ITAsset{}).Where("TRIM(pending_location) <> ''").Distinct().Pluck("pending_location", &pending).Error; err != nil {
		return nil, err
	}
	add(pending)
	sort.Strings(names)
	return names, nil
}

func splitStorageLocationPath(name string) []string {
	parts := strings.FieldsFunc(strings.TrimSpace(name), func(r rune) bool {
		return r == '-' || r == '/' || r == '\\' || r == '>' || r == '｜' || r == '|'
	})
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

// IsAssetDerivedStorageLocationWithDB checks the same normalized paths used to
// discover built-in locations, including their generated ancestor locations.
func IsAssetDerivedStorageLocationWithDB(db *gorm.DB, name string) (bool, error) {
	names, err := loadBuiltinStorageLocationNamesWithDB(db)
	if err != nil {
		return false, err
	}
	for _, value := range names {
		parts := splitStorageLocationPath(value)
		for i := 1; i <= len(parts); i++ {
			if strings.EqualFold(strings.Join(parts[:i], "-"), strings.TrimSpace(name)) {
				return true, nil
			}
		}
	}
	return false, nil
}

func inferStorageLocationParent(name string) string {
	parts := splitStorageLocationPath(name)
	if len(parts) <= 1 {
		return ""
	}
	return strings.Join(parts[:len(parts)-1], "-")
}

func addStorageLocationCandidate(locations map[string]PersonnelStorageLocation, location PersonnelStorageLocation) {
	location = normalizePersonnelStorageLocation(location)
	if location.Name == "" {
		return
	}
	key := strings.ToLower(location.Name)
	if existing, ok := locations[key]; ok {
		if existing.ParentName == "" {
			existing.ParentName = location.ParentName
		}
		if existing.Source != StorageLocationSourceManual {
			existing.Source = location.Source
		}
		if len(existing.RoleAssignments) == 0 {
			existing.RoleAssignments = location.RoleAssignments
		}
		locations[key] = normalizePersonnelStorageLocation(existing)
		return
	}
	locations[key] = location
}

func addBuiltinStorageLocationWithAncestors(locations map[string]PersonnelStorageLocation, name string) {
	parts := splitStorageLocationPath(name)
	if len(parts) == 0 {
		return
	}
	for i := 1; i <= len(parts); i++ {
		nodeName := strings.Join(parts[:i], "-")
		parentName := ""
		if i > 1 {
			parentName = strings.Join(parts[:i-1], "-")
		}
		addStorageLocationCandidate(locations, PersonnelStorageLocation{
			Name:       nodeName,
			ParentName: parentName,
			Source:     StorageLocationSourceBuiltin,
		})
	}
}

func breakStorageLocationParentCycles(locations []PersonnelStorageLocation) []PersonnelStorageLocation {
	indexByName := make(map[string]int, len(locations))
	for i := range locations {
		name := strings.TrimSpace(locations[i].Name)
		if name != "" {
			indexByName[strings.ToLower(name)] = i
		}
	}
	for i := range locations {
		visited := map[string]struct{}{}
		current := strings.TrimSpace(locations[i].Name)
		for {
			key := strings.ToLower(current)
			if key == "" {
				break
			}
			if _, seen := visited[key]; seen {
				locations[i].ParentName = ""
				break
			}
			visited[key] = struct{}{}
			idx, ok := indexByName[key]
			if !ok {
				break
			}
			parent := strings.TrimSpace(locations[idx].ParentName)
			if parent == "" {
				break
			}
			current = parent
		}
	}
	return locations
}

func LoadPersonnelStorageLocations() ([]PersonnelStorageLocation, error) {
	return LoadPersonnelStorageLocationsWithDB(DB)
}

func LoadPersonnelStorageLocationsWithDB(db *gorm.DB) ([]PersonnelStorageLocation, error) {
	var saved []PersonnelStorageLocation
	if err := GetJSONSettingWithDB(db, PersonnelStorageLocationSettingKey, &saved); err != nil {
		var legacy []string
		if legacyErr := GetJSONSettingWithDB(db, PersonnelStorageLocationSettingKey, &legacy); legacyErr == nil {
			for _, name := range legacy {
				saved = append(saved, PersonnelStorageLocation{Name: name, Source: StorageLocationSourceManual})
			}
		}
	}
	savedByName := make(map[string]PersonnelStorageLocation, len(saved))
	for _, raw := range saved {
		location := normalizePersonnelStorageLocation(raw)
		if location.Name == "" {
			continue
		}
		if location.ParentName == "" {
			location.ParentName = inferStorageLocationParent(location.Name)
		}
		savedByName[strings.ToLower(location.Name)] = location
	}

	builtinNames, err := loadBuiltinStorageLocationNamesWithDB(db)
	if err != nil {
		return nil, err
	}
	locationsByName := make(map[string]PersonnelStorageLocation, len(builtinNames)+len(savedByName))
	for _, name := range builtinNames {
		addBuiltinStorageLocationWithAncestors(locationsByName, name)
	}
	for key, saved := range savedByName {
		if existing, ok := locationsByName[key]; ok {
			if saved.ParentName != "" {
				existing.ParentName = saved.ParentName
			}
			if saved.Source == StorageLocationSourceManual {
				existing.Source = saved.Source
			}
			existing.RoleAssignments = saved.RoleAssignments
			locationsByName[key] = normalizePersonnelStorageLocation(existing)
		} else {
			addStorageLocationCandidate(locationsByName, saved)
		}
	}
	result := make([]PersonnelStorageLocation, 0, len(locationsByName))
	for _, location := range locationsByName {
		result = append(result, normalizePersonnelStorageLocation(location))
	}
	result = breakStorageLocationParentCycles(result)
	sort.Slice(result, func(i, j int) bool {
		if result[i].ParentName != result[j].ParentName {
			return strings.ToLower(result[i].ParentName) < strings.ToLower(result[j].ParentName)
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

func SavePersonnelStorageLocations(locations []PersonnelStorageLocation) error {
	merged := make([]PersonnelStorageLocation, 0, len(locations))
	seen := map[string]struct{}{}
	for _, raw := range locations {
		location := normalizePersonnelStorageLocation(raw)
		if location.Name == "" {
			continue
		}
		if location.ParentName == "" {
			location.ParentName = inferStorageLocationParent(location.Name)
		}
		key := strings.ToLower(location.Name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if location.Source != StorageLocationSourceManual && len(location.RoleAssignments) == 0 {
			continue
		}
		merged = append(merged, location)
	}
	return SetJSONSetting(PersonnelStorageLocationSettingKey, merged)
}

func storageLocationMatches(location, nodeName string) bool {
	location = strings.TrimSpace(location)
	nodeName = strings.TrimSpace(nodeName)
	if location == "" || nodeName == "" {
		return false
	}
	locationLower := strings.ToLower(location)
	nodeLower := strings.ToLower(nodeName)
	return locationLower == nodeLower || strings.HasPrefix(locationLower, nodeLower+"-")
}

func sortedMatchingStorageLocations(locations []PersonnelStorageLocation, location string) []PersonnelStorageLocation {
	matches := make([]PersonnelStorageLocation, 0)
	for _, candidate := range locations {
		if storageLocationMatches(location, candidate.Name) {
			matches = append(matches, candidate)
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		return len([]rune(matches[i].Name)) > len([]rune(matches[j].Name))
	})
	return matches
}

func bestMatchingStorageLocation(locations []PersonnelStorageLocation, location string) (PersonnelStorageLocation, bool) {
	matches := sortedMatchingStorageLocations(locations, location)
	if len(matches) == 0 {
		return PersonnelStorageLocation{}, false
	}
	return matches[0], true
}

func effectiveStorageLocationForRole(locations []PersonnelStorageLocation, location, role string) (PersonnelStorageLocation, bool) {
	byName := make(map[string]PersonnelStorageLocation, len(locations))
	for _, candidate := range locations {
		name := strings.TrimSpace(candidate.Name)
		if name != "" {
			byName[strings.ToLower(name)] = candidate
		}
	}
	current, ok := bestMatchingStorageLocation(locations, location)
	if !ok {
		return PersonnelStorageLocation{}, false
	}
	visited := map[string]struct{}{}
	for {
		name := strings.TrimSpace(current.Name)
		if name == "" {
			return PersonnelStorageLocation{}, false
		}
		key := strings.ToLower(name)
		if _, seen := visited[key]; seen {
			return PersonnelStorageLocation{}, false
		}
		visited[key] = struct{}{}
		if len(current.RoleAssignments[role]) > 0 {
			return current, true
		}
		parentName := strings.TrimSpace(current.ParentName)
		if parentName == "" {
			parentName = inferStorageLocationParent(current.Name)
		}
		if parentName == "" {
			return PersonnelStorageLocation{}, false
		}
		parent, ok := byName[strings.ToLower(parentName)]
		if !ok {
			return PersonnelStorageLocation{}, false
		}
		current = parent
	}
}

func assignedStorageLocationForUserRole(locations []PersonnelStorageLocation, location, role string, userID int64) (PersonnelStorageLocation, bool) {
	if userID <= 0 {
		return PersonnelStorageLocation{}, false
	}
	byName := make(map[string]PersonnelStorageLocation, len(locations))
	for _, candidate := range locations {
		name := strings.TrimSpace(candidate.Name)
		if name != "" {
			byName[strings.ToLower(name)] = candidate
		}
	}
	current, ok := bestMatchingStorageLocation(locations, location)
	if !ok {
		return PersonnelStorageLocation{}, false
	}
	visited := map[string]struct{}{}
	for {
		name := strings.TrimSpace(current.Name)
		if name == "" {
			return PersonnelStorageLocation{}, false
		}
		key := strings.ToLower(name)
		if _, seen := visited[key]; seen {
			return PersonnelStorageLocation{}, false
		}
		visited[key] = struct{}{}
		if int64InSlice(current.RoleAssignments[role], userID) {
			return current, true
		}
		parentName := strings.TrimSpace(current.ParentName)
		if parentName == "" {
			parentName = inferStorageLocationParent(current.Name)
		}
		if parentName == "" {
			return PersonnelStorageLocation{}, false
		}
		parent, ok := byName[strings.ToLower(parentName)]
		if !ok {
			return PersonnelStorageLocation{}, false
		}
		current = parent
	}
}

func int64InSlice(values []int64, target int64) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func IsLocationScopedRole(role string) bool {
	switch strings.TrimSpace(role) {
	case RolePurchase, RoleAssetAdmin, RoleITEngineer, RoleFinance:
		return true
	default:
		return false
	}
}

func ResolveLocationRoleUserIDs(location, role string) ([]int64, string, error) {
	return ResolveLocationRoleUserIDsWithDB(DB, location, role)
}

func ResolveLocationRoleUserIDsWithDB(db *gorm.DB, location, role string) ([]int64, string, error) {
	location = strings.TrimSpace(location)
	role = strings.TrimSpace(role)
	if location == "" || !IsLocationScopedRole(role) {
		return nil, "", nil
	}
	regions, err := LoadPersonnelStorageLocationsWithDB(db)
	if err != nil {
		return nil, "", err
	}
	matched, ok := effectiveStorageLocationForRole(regions, location, role)
	if !ok {
		return nil, "", nil
	}
	candidates := matched.RoleAssignments[role]
	if len(candidates) == 0 {
		return nil, matched.Name, nil
	}
	var activeIDs []int64
	if err := db.Model(&User{}).
		Where("id IN ? AND status = ?", candidates, UserStatusActive).
		Pluck("id", &activeIDs).Error; err != nil {
		return nil, matched.Name, err
	}
	if len(activeIDs) == 0 {
		return nil, matched.Name, nil
	}
	activeSet := make(map[int64]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		activeSet[id] = struct{}{}
	}
	result := make([]int64, 0, len(candidates))
	for _, id := range candidates {
		if _, ok := activeSet[id]; ok {
			result = append(result, id)
		}
	}
	return result, matched.Name, nil
}

func GetUsersByLocationRole(role string) ([]User, error) {
	role = strings.TrimSpace(role)
	if !IsLocationScopedRole(role) {
		return []User{}, nil
	}
	regions, err := LoadPersonnelStorageLocations()
	if err != nil {
		return nil, err
	}
	seen := map[int64]struct{}{}
	ids := make([]int64, 0)
	for _, region := range regions {
		for _, id := range region.RoleAssignments[role] {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return []User{}, nil
	}
	var users []User
	if err := DB.Where("id IN ? AND status = ?", ids, UserStatusActive).
		Preload("Department").
		Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func GetUserAssignedLocationRoles(userID int64) ([]string, error) {
	if userID <= 0 {
		return []string{}, nil
	}
	regions, err := LoadPersonnelStorageLocations()
	if err != nil {
		return nil, err
	}
	seen := map[string]struct{}{}
	roles := make([]string, 0)
	for _, region := range regions {
		for role, ids := range region.RoleAssignments {
			role = strings.TrimSpace(role)
			if !IsLocationScopedRole(role) {
				continue
			}
			for _, id := range ids {
				if id != userID {
					continue
				}
				if _, ok := seen[role]; ok {
					continue
				}
				seen[role] = struct{}{}
				roles = append(roles, role)
			}
		}
	}
	sort.Strings(roles)
	return roles, nil
}

func GetUserScopedLocations(userID int64, roles []string) ([]string, bool) {
	scopes, ok := GetUserScopedLocationRules(userID, roles)
	if !ok {
		return nil, false
	}
	seen := map[string]struct{}{}
	locations := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if scope.Name == "" {
			continue
		}
		if _, exists := seen[scope.Name]; exists {
			continue
		}
		seen[scope.Name] = struct{}{}
		locations = append(locations, scope.Name)
	}
	sort.Strings(locations)
	return locations, len(locations) > 0
}

func GetUserScopedLocationRules(userID int64, roles []string) ([]LocationAccessScope, bool) {
	if userID <= 0 {
		return nil, false
	}
	roleSet := map[string]struct{}{}
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if IsLocationScopedRole(role) {
			roleSet[role] = struct{}{}
		}
	}
	if len(roleSet) == 0 {
		return nil, false
	}
	regions, err := LoadPersonnelStorageLocations()
	if err != nil {
		return nil, false
	}
	seen := map[string]LocationAccessScope{}
	for _, region := range regions {
		for role := range roleSet {
			assigned, ok := assignedStorageLocationForUserRole(regions, region.Name, role, userID)
			if !ok {
				continue
			}
			name := strings.TrimSpace(region.Name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			scope := seen[key]
			scope.Name = name
			scope.Role = role
			scope.Source = region.Source
			scope.Inherited = !strings.EqualFold(assigned.Name, name)
			seen[key] = scope
		}
	}
	scopes := make([]LocationAccessScope, 0, len(seen))
	for _, scope := range seen {
		excludedSeen := map[string]struct{}{}
		for _, region := range regions {
			child := strings.TrimSpace(region.Name)
			if child == "" || !storageLocationMatches(child, scope.Name) || strings.EqualFold(child, scope.Name) {
				continue
			}
			allowed := false
			for role := range roleSet {
				if _, ok := assignedStorageLocationForUserRole(regions, child, role, userID); ok {
					allowed = true
					break
				}
			}
			if !allowed {
				excludedSeen[child] = struct{}{}
			}
		}
		for excluded := range excludedSeen {
			scope.Exclude = append(scope.Exclude, excluded)
		}
		sort.Strings(scope.Exclude)
		scopes = append(scopes, scope)
	}
	sort.Slice(scopes, func(i, j int) bool {
		return strings.ToLower(scopes[i].Name) < strings.ToLower(scopes[j].Name)
	})
	return scopes, len(scopes) > 0
}
