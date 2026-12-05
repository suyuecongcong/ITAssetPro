package model

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Scope 常量 — API Key 权限范围
const (
	ScopeAssetsRead               = "assets:read"
	ScopeAssetsWrite              = "assets:write"
	ScopeAssetAssigneeHistoryRead = "assets:assignee-history:read"
	ScopeAssetSpecificationsWrite = "assets:specifications:write"
	ScopeFlowsRead                = "flows:read"
	ScopeRepairsRead              = "repairs:read"
	ScopeRepairsWrite             = "repairs:write"
	ScopeDepartmentsRead          = "departments:read"
	ScopeUsersRead                = "users:read"
	ScopeSuppliersRead            = "suppliers:read"
	ScopeSuppliersWrite           = "suppliers:write"
	ScopeInventoryRead            = "inventory:read"
	ScopeDashboardRead            = "dashboard:read"
	ScopeGeneralRead              = "general:read"
	ScopeGeneralWrite             = "general:write"
	ScopeIntangibleRead           = "intangible:read"
	ScopeIntangibleWrite          = "intangible:write"
	ScopeAdminAssetRead           = "admin_asset:read"
	ScopeAdminAssetWrite          = "admin_asset:write"
	ScopeWorkflowsRead            = "workflows:read"
	ScopeCategoriesRead           = "categories:read"
	ScopeLogsRead                 = "logs:read"
	ScopePushData                 = "push:data"
	ScopeDeviceLookup             = "device:lookup"
	ScopeExternalAPI              = "external:api"
	ScopeAll                      = "*"
)

// AllAPIScopes 返回所有可用 Scope 列表（用于前端选择器）
func AllAPIScopes() []map[string]string {
	return []map[string]string{
		// 资产管理
		{"value": ScopeAssetsRead, "label": "资产查询", "group": "资产管理", "icon": "box", "desc": "查询IT资产列表、详情、计数"},
		{"value": ScopeAssetsWrite, "label": "资产推送", "group": "资产管理", "icon": "box", "desc": "推送/创建/更新IT资产数据"},
		{"value": ScopeAssetAssigneeHistoryRead, "label": "领用人历史查询", "group": "资产管理", "icon": "users", "desc": "按序列号查询资产领用人变化"},
		{"value": ScopeAssetSpecificationsWrite, "label": "硬件规格回写", "group": "资产管理", "icon": "cpu", "desc": "按序列号回写CPU、内存、硬盘和显卡"},
		{"value": ScopeFlowsRead, "label": "流程查询", "group": "资产管理", "icon": "box", "desc": "查询资产流程列表和统计"},
		// 维修管理
		{"value": ScopeRepairsRead, "label": "维修查询", "group": "维修管理", "icon": "wrench", "desc": "查询维修工单列表和统计"},
		{"value": ScopeRepairsWrite, "label": "维修推送", "group": "维修管理", "icon": "wrench", "desc": "推送/创建维修工单"},
		// 通用资产
		{"value": ScopeGeneralRead, "label": "通用资产查询", "group": "通用资产", "icon": "cube", "desc": "查询低值易耗品台账和订单"},
		{"value": ScopeGeneralWrite, "label": "通用资产推送", "group": "通用资产", "icon": "cube", "desc": "推送/创建通用资产数据"},
		// 无形资产
		{"value": ScopeIntangibleRead, "label": "无形资产查询", "group": "无形资产", "icon": "cloud", "desc": "查询软件许可证、账号等无形资产"},
		{"value": ScopeIntangibleWrite, "label": "无形资产推送", "group": "无形资产", "icon": "cloud", "desc": "推送/创建无形资产数据"},
		// 行政资产
		{"value": ScopeAdminAssetRead, "label": "行政资产查询", "group": "行政资产", "icon": "building", "desc": "查询固定资产、耗材等行政资产"},
		{"value": ScopeAdminAssetWrite, "label": "行政资产推送", "group": "行政资产", "icon": "building", "desc": "推送/创建行政资产数据"},
		// 组织架构
		{"value": ScopeDepartmentsRead, "label": "部门查询", "group": "组织架构", "icon": "users", "desc": "查询部门列表"},
		{"value": ScopeUsersRead, "label": "用户查询", "group": "组织架构", "icon": "users", "desc": "查询用户列表"},
		// 供应商
		{"value": ScopeSuppliersRead, "label": "供应商查询", "group": "供应商", "icon": "truck", "desc": "查询供应商列表"},
		{"value": ScopeSuppliersWrite, "label": "供应商推送", "group": "供应商", "icon": "truck", "desc": "推送/创建供应商数据"},
		// 盘点
		{"value": ScopeInventoryRead, "label": "盘点查询", "group": "库存盘点", "icon": "clipboard", "desc": "查询盘点计划和统计"},
		// 工作流
		{"value": ScopeWorkflowsRead, "label": "工作流查询", "group": "工作流", "icon": "git-branch", "desc": "查询待办任务和工作流状态"},
		// 类别
		{"value": ScopeCategoriesRead, "label": "类别查询", "group": "系统配置", "icon": "tag", "desc": "查询资产类别和编码"},
		// 统计
		{"value": ScopeDashboardRead, "label": "统计面板", "group": "统计报表", "icon": "chart", "desc": "查询财务趋势、数据面板"},
		// 日志
		{"value": ScopeLogsRead, "label": "操作日志", "group": "系统配置", "icon": "file-text", "desc": "查询系统操作日志记录"},
		// 数据推送
		{"value": ScopePushData, "label": "通用数据推送", "group": "数据推送", "icon": "upload", "desc": "推送原始 JSON 数据"},
		// 全部权限
		{"value": ScopeAll, "label": "全部权限 (*)", "group": "特殊权限", "icon": "shield", "desc": "包含以上所有权限，请谨慎授予"},
		// 设备查询
		{"value": ScopeDeviceLookup, "label": "设备硬件查询", "group": "设备查询", "icon": "monitor", "desc": "通过SN序列号查询设备硬件信息并同步到资产"},
		{"value": ScopeExternalAPI, "label": "第三方 API", "group": "第三方API", "icon": "plug", "desc": "调用第三方外部API接口"},
	}
}

// APIKey API 密钥模型
type APIKey struct {
	ID              int64      `gorm:"primaryKey;autoIncrement" json:"id,string"`
	Name            string     `gorm:"size:100;not null" json:"name"`
	KeyHash         string     `gorm:"size:64;uniqueIndex;not null" json:"-"`
	KeyPrefix       string     `gorm:"size:8;index" json:"key_prefix"`
	Description     string     `gorm:"size:500" json:"description"`
	Scopes          StringList `gorm:"type:text" json:"scopes"`
	AssetCategories StringList `gorm:"type:text;not null;default:('[\"*\"]')" json:"asset_categories"`
	RateLimit       int        `gorm:"default:60" json:"rate_limit"`
	Enabled         bool       `gorm:"default:true" json:"enabled"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	LastUsedAt      *time.Time `json:"last_used_at,omitempty"`
	CreatedBy       int64      `gorm:"index" json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (APIKey) TableName() string { return "api_keys" }

// generateAPIKey 生成随机 API Key，返回明文和 hash+prefix
func generateAPIKey() (plain, keyHash, prefix string, err error) {
	bytes := make([]byte, 16)
	if _, err = rand.Read(bytes); err != nil {
		return "", "", "", fmt.Errorf("生成随机字节失败: %w", err)
	}
	plain = "itap_" + hex.EncodeToString(bytes)
	hash := sha256.Sum256([]byte(plain))
	keyHash = hex.EncodeToString(hash[:])
	prefix = plain[:8]
	return plain, keyHash, prefix, nil
}

// hashAPIKey 计算 API Key 的 SHA256 哈希
func hashAPIKey(plain string) string {
	hash := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(hash[:])
}

// CreateAPIKey 创建新的 API Key，返回模型和明文 Key（仅此一次可见）
func CreateAPIKey(name, description string, scopes, assetCategories StringList, rateLimit int, expiresAt *time.Time, createdBy int64) (*APIKey, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "", fmt.Errorf("名称不能为空")
	}
	if rateLimit <= 0 {
		rateLimit = 60
	}
	if len(scopes) == 0 {
		return nil, "", fmt.Errorf("至少选择一个权限")
	}
	assetCategories = normalizeAPIAssetCategories(assetCategories)
	if requiresAssetCategoryPermission(scopes) && len(assetCategories) == 0 {
		return nil, "", fmt.Errorf("资产相关权限至少选择一个可访问的资产类别")
	}

	plain, keyHash, prefix, err := generateAPIKey()
	if err != nil {
		return nil, "", err
	}

	key := &APIKey{
		Name:            name,
		KeyHash:         keyHash,
		KeyPrefix:       prefix,
		Description:     strings.TrimSpace(description),
		Scopes:          scopes,
		AssetCategories: assetCategories,
		RateLimit:       rateLimit,
		Enabled:         true,
		ExpiresAt:       expiresAt,
		CreatedBy:       createdBy,
	}

	if err := DB.Create(key).Error; err != nil {
		return nil, "", fmt.Errorf("创建 API Key 失败: %w", err)
	}
	return key, plain, nil
}

// GetAPIKeyByHash 根据 Key 明文查找有效的 API Key
func GetAPIKeyByHash(plainKey string) (*APIKey, error) {
	keyHash := hashAPIKey(plainKey)
	var key APIKey
	if err := DB.Where("key_hash = ? AND enabled = ?", keyHash, true).First(&key).Error; err != nil {
		return nil, err
	}
	// 检查过期
	if key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now()) {
		return nil, gorm.ErrRecordNotFound
	}
	return &key, nil
}

// ListAPIKeys 列出所有 API Key（不包含 hash）
func ListAPIKeys(keyword string) ([]APIKey, error) {
	var keys []APIKey
	q := DB.Model(&APIKey{})
	kw := strings.TrimSpace(keyword)
	if kw != "" {
		pattern := "%" + kw + "%"
		q = q.Where("name LIKE ? OR description LIKE ? OR key_prefix LIKE ?", pattern, pattern, pattern)
	}
	if err := q.Order("updated_at DESC").Find(&keys).Error; err != nil {
		return nil, err
	}
	return keys, nil
}

// GetAPIKeyByID 根据 ID 获取 API Key
func GetAPIKeyByID(id int64) (*APIKey, error) {
	var key APIKey
	if err := DB.First(&key, id).Error; err != nil {
		return nil, err
	}
	return &key, nil
}

// UpdateAPIKey 更新 API Key（名称、描述、权限、限流、状态、过期时间）
func UpdateAPIKey(id int64, name, description string, scopes, assetCategories StringList, rateLimit int, enabled bool, expiresAt *time.Time) (*APIKey, error) {
	var key APIKey
	if err := DB.First(&key, id).Error; err != nil {
		return nil, err
	}
	assetCategories = normalizeAPIAssetCategories(assetCategories)
	if requiresAssetCategoryPermission(scopes) && len(assetCategories) == 0 {
		return nil, fmt.Errorf("资产相关权限至少选择一个可访问的资产类别")
	}

	updates := map[string]interface{}{
		"name":             strings.TrimSpace(name),
		"description":      strings.TrimSpace(description),
		"scopes":           scopes,
		"asset_categories": assetCategories,
		"rate_limit":       rateLimit,
		"enabled":          enabled,
		"expires_at":       expiresAt,
		"updated_at":       time.Now(),
	}

	if err := DB.Model(&key).Updates(updates).Error; err != nil {
		return nil, err
	}
	key.Name = strings.TrimSpace(name)
	key.Description = strings.TrimSpace(description)
	key.Scopes = scopes
	key.AssetCategories = assetCategories
	key.RateLimit = rateLimit
	key.Enabled = enabled
	key.ExpiresAt = expiresAt
	return &key, nil
}

func normalizeAPIAssetCategories(categories StringList) StringList {
	seen := make(map[string]struct{}, len(categories))
	result := make(StringList, 0, len(categories))
	for _, raw := range categories {
		category := strings.TrimSpace(raw)
		if category == "" {
			continue
		}
		if category == "*" {
			return StringList{"*"}
		}
		key := strings.ToLower(category)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, category)
	}
	return result
}

func requiresAssetCategoryPermission(scopes StringList) bool {
	for _, scope := range scopes {
		switch scope {
		case ScopeAll, ScopeAssetsRead, ScopeAssetsWrite, ScopeAssetAssigneeHistoryRead, ScopeAssetSpecificationsWrite, ScopeDeviceLookup:
			return true
		}
	}
	return false
}

// IsAssetCategoryAllowed checks the per-key asset category allowlist.
func (k *APIKey) IsAssetCategoryAllowed(category string) bool {
	category = strings.TrimSpace(category)
	for _, allowed := range k.AssetCategories {
		if allowed == "*" || strings.EqualFold(strings.TrimSpace(allowed), category) {
			return true
		}
	}
	return false
}

// RevokeAPIKey 撤销（禁用）API Key
func RevokeAPIKey(id int64) error {
	return DB.Model(&APIKey{}).Where("id = ?", id).Updates(map[string]interface{}{
		"enabled":    false,
		"updated_at": time.Now(),
	}).Error
}

// RegenerateAPIKey 重新生成 API Key，旧 Key 立即失效
func RegenerateAPIKey(id int64) (*APIKey, string, error) {
	var key APIKey
	if err := DB.First(&key, id).Error; err != nil {
		return nil, "", err
	}

	plain, keyHash, prefix, err := generateAPIKey()
	if err != nil {
		return nil, "", err
	}

	if err := DB.Model(&key).Updates(map[string]interface{}{
		"key_hash":   keyHash,
		"key_prefix": prefix,
		"enabled":    true,
		"updated_at": time.Now(),
	}).Error; err != nil {
		return nil, "", err
	}

	key.KeyHash = keyHash
	key.KeyPrefix = prefix
	key.Enabled = true
	return &key, plain, nil
}

// UpdateLastUsedAt 更新最后使用时间
func (k *APIKey) UpdateLastUsedAt() {
	now := time.Now()
	DB.Model(k).Updates(map[string]interface{}{
		"last_used_at": now,
	})
	k.LastUsedAt = &now
}

// IsScopeAllowed 检查 API Key 是否拥有指定 scope
func (k *APIKey) IsScopeAllowed(required string) bool {
	for _, s := range k.Scopes {
		if s == ScopeAll || s == required {
			return true
		}
	}
	return false
}

// ScopesJSON 返回 Scopes 的 JSON 字符串表示
func (k *APIKey) ScopesJSON() string {
	b, _ := json.Marshal(k.Scopes)
	return string(b)
}
