package handler

import (
	"fmt"
	"slices"
	"strings"

	"ITAssetPro/internal/model"
)

type assetExportColumn struct {
	assetExportField
	DepartmentLevel int
}

func assetDepartmentLevelHeader(level int) string {
	labels := []string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
	if level >= 1 && level <= len(labels) {
		return labels[level-1] + "级部门"
	}
	return fmt.Sprintf("%d级部门", level)
}

func assetDepartmentHierarchy(id int64, departments map[int64]*model.Department) ([]string, error) {
	var path []string
	seen := make(map[int64]bool)
	for id > 0 {
		department := departments[id]
		if department == nil {
			break
		}
		if seen[id] {
			return nil, fmt.Errorf("部门层级存在循环，请先修复部门关系")
		}
		seen[id] = true
		path = append(path, strings.TrimSpace(department.Name))
		if department.ParentID == nil {
			break
		}
		id = *department.ParentID
	}
	for left, right := 0, len(path)-1; left < right; left, right = left+1, right-1 {
		path[left], path[right] = path[right], path[left]
	}
	return path, nil
}

func assetExportUser(asset model.ITAsset) *model.User {
	if asset.PendingUser != nil {
		return asset.PendingUser
	}
	return asset.ResponsibleUser
}

func assetExportDepartmentID(asset model.ITAsset, departments map[int64]*model.Department) *int64 {
	for _, assignment := range []struct {
		user         *model.User
		departmentID *int64
	}{
		{asset.PendingUser, asset.PendingDepartmentID},
		{asset.ResponsibleUser, asset.ResponsibleDepartmentID},
	} {
		if assignment.user != nil && assignment.user.DepartmentID != nil && departments[*assignment.user.DepartmentID] != nil {
			return assignment.user.DepartmentID
		}
		if assignment.departmentID != nil && departments[*assignment.departmentID] != nil {
			return assignment.departmentID
		}
	}
	return nil
}

func buildAssetExportColumns(fields []assetExportField, assets []model.ITAsset) ([]assetExportColumn, [][]string, error) {
	var paths [][]string
	maxDepth := 1
	for _, field := range fields {
		if field.Key != "department" {
			continue
		}
		var departments []model.Department
		if err := model.DB.Select("id, name, parent_id").Find(&departments).Error; err != nil {
			return nil, nil, err
		}
		departmentMap := buildDepartmentMap(departments)
		paths = make([][]string, len(assets))
		for index, asset := range assets {
			departmentID := assetExportDepartmentID(asset, departmentMap)
			if departmentID == nil {
				continue
			}
			path, err := assetDepartmentHierarchy(*departmentID, departmentMap)
			if err != nil {
				return nil, nil, err
			}
			paths[index] = path
			if len(path) > maxDepth {
				maxDepth = len(path)
			}
		}
		break
	}
	columns := make([]assetExportColumn, 0, len(fields)+maxDepth-1)
	for _, field := range fields {
		if field.Key != "department" {
			columns = append(columns, assetExportColumn{assetExportField: field})
			continue
		}
		for level := 1; level <= maxDepth; level++ {
			columns = append(columns, assetExportColumn{
				assetExportField: assetExportField{Key: field.Key, Label: assetDepartmentLevelHeader(level)},
				DepartmentLevel:  level,
			})
		}
	}
	return columns, paths, nil
}

// normalizeAssetDepartmentImport retains hierarchy components separately from the legacy name column.
func normalizeAssetDepartmentImport(rows [][]string) ([][]string, [][]string) {
	if len(rows) == 0 {
		return rows, nil
	}
	start := -1
	for index, header := range rows[0] {
		if strings.TrimSpace(header) == assetDepartmentLevelHeader(1) {
			start = index
			break
		}
	}
	if start < 0 {
		return rows, nil
	}
	depth := 1
	for start+depth < len(rows[0]) && strings.TrimSpace(rows[0][start+depth]) == assetDepartmentLevelHeader(depth+1) {
		depth++
	}
	width := len(rows[0]) - depth + 1
	cell := func(row []string, column int) string {
		if column >= len(row) {
			return ""
		}
		return row[column]
	}
	normalized := make([][]string, len(rows))
	paths := make([][]string, len(rows))
	for index, row := range rows {
		values := make([]string, width)
		for column := 0; column < start; column++ {
			values[column] = cell(row, column)
		}
		if index == 0 {
			values[start] = "领用部门"
		} else {
			parts := make([]string, depth)
			for level := range parts {
				parts[level] = strings.TrimSpace(cell(row, start+level))
			}
			for len(parts) > 0 && parts[len(parts)-1] == "" {
				parts = parts[:len(parts)-1]
			}
			paths[index] = parts
			values[start] = strings.Join(parts, "/")
		}
		for column := start + 1; column < width; column++ {
			values[column] = cell(row, column+depth-1)
		}
		normalized[index] = values
	}
	return normalized, paths
}

func findAssetDepartmentByPath(path []string, departments map[int64]*model.Department) (*model.Department, error) {
	if len(path) == 0 {
		return nil, nil
	}
	var matched *model.Department
	for id, department := range departments {
		candidate, err := assetDepartmentHierarchy(id, departments)
		if err != nil || !slices.Equal(candidate, path) {
			continue
		}
		if matched != nil {
			return nil, fmt.Errorf("存在相同部门路径，请检查部门层级: %s", strings.Join(path, " / "))
		}
		matched = department
	}
	if matched == nil {
		return nil, fmt.Errorf("系统中不存在该部门路径: %s", strings.Join(path, " / "))
	}
	return matched, nil
}
