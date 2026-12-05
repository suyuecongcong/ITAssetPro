package model

import (
	"strings"
)

const settingRoleLabels = "role.labels"

// SpecialRoles 返回可分配的特殊角色列表（包含 admin，排除 employee）
func SpecialRoles() []string {
	return []string{
		RoleAdmin,
		RolePurchase,
		RoleAssetAdmin,
		RoleITEngineer,
		RoleFinance,
	}
}

// DefaultRoleLabels 默认的特殊角色中文标签
func DefaultRoleLabels() map[string]string {
	return map[string]string{
		RoleAdmin:      "管理员",
		RolePurchase:   "采购",
		RoleAssetAdmin: "资产管理员",
		RoleITEngineer: "IT工程师",
		RoleFinance:    "财务",
	}
}

// SpecialRoleLabels 返回特殊角色中文标签，优先使用自定义配置
func SpecialRoleLabels() map[string]string {
	labels := DefaultRoleLabels()
	var overrides map[string]string
	if err := GetJSONSetting(settingRoleLabels, &overrides); err == nil && len(overrides) > 0 {
		for role, label := range overrides {
			trimmed := strings.TrimSpace(label)
			if trimmed != "" {
				labels[role] = trimmed
			}
		}
	}
	return labels
}

// UpdateRoleLabels 更新并持久化角色标签，返回合并后的标签
func UpdateRoleLabels(updates map[string]string) (map[string]string, error) {
	merged := SpecialRoleLabels()
	valid := map[string]struct{}{}
	for _, role := range SpecialRoles() {
		valid[role] = struct{}{}
		if _, ok := merged[role]; !ok {
			merged[role] = DefaultRoleLabels()[role]
		}
	}

	for role, label := range updates {
		if _, ok := valid[role]; !ok {
			continue
		}
		trimmed := strings.TrimSpace(label)
		if trimmed == "" {
			trimmed = DefaultRoleLabels()[role]
		}
		merged[role] = trimmed
	}

	if err := SetJSONSetting(settingRoleLabels, merged); err != nil {
		return nil, err
	}
	return merged, nil
}
