package model

import (
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// 资产等级标识，用于按单价区分固定资产与低值资产
const (
	AssetLevelFixed    = "fixed"     // 固定资产（单价 ≥ 固定资产阈值，默认 4000）
	AssetLevelLowValue = "low_value" // 低值资产（低值下限 ≤ 单价 < 固定资产阈值，默认 1000–4000）
)

const (
	// SettingAssetFixedThreshold 固定资产单价阈值配置键（元）
	SettingAssetFixedThreshold = "asset.fixed_threshold"
	// SettingAssetLowValueThreshold 低值资产单价下限配置键（元）
	SettingAssetLowValueThreshold = "asset.low_value_threshold"
)

const (
	defaultAssetFixedThreshold    = 4000.0
	defaultAssetLowValueThreshold = 1000.0
)

func getAssetThresholdWithDB(db *gorm.DB, key string, fallback float64) float64 {
	raw, err := GetSettingValueWithDB(db, key)
	if err != nil || strings.TrimSpace(raw) == "" {
		return fallback
	}
	value, parseErr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if parseErr != nil || value < 0 {
		return fallback
	}
	return value
}

// GetAssetFixedThreshold 固定资产单价阈值（元），默认 4000
func GetAssetFixedThreshold() float64 { return GetAssetFixedThresholdWithDB(DB) }

// GetAssetFixedThresholdWithDB 固定资产单价阈值（元），默认 4000
func GetAssetFixedThresholdWithDB(db *gorm.DB) float64 {
	return getAssetThresholdWithDB(db, SettingAssetFixedThreshold, defaultAssetFixedThreshold)
}

// GetAssetLowValueThreshold 低值资产单价下限（元），默认 1000
func GetAssetLowValueThreshold() float64 { return GetAssetLowValueThresholdWithDB(DB) }

// GetAssetLowValueThresholdWithDB 低值资产单价下限（元），默认 1000
func GetAssetLowValueThresholdWithDB(db *gorm.DB) float64 {
	return getAssetThresholdWithDB(db, SettingAssetLowValueThreshold, defaultAssetLowValueThreshold)
}

// ResolveAssetLevel 按单价与配置阈值判定资产等级：
// 单价 ≥ 固定资产阈值 → fixed；低值下限 ≤ 单价 < 固定资产阈值 → low_value；其余返回空字符串。
func ResolveAssetLevel(price float64) string { return ResolveAssetLevelWithDB(DB, price) }

// ResolveAssetLevelWithDB 同 ResolveAssetLevel，显式指定数据库连接
func ResolveAssetLevelWithDB(db *gorm.DB, price float64) string {
	switch {
	case price >= GetAssetFixedThresholdWithDB(db):
		return AssetLevelFixed
	case price >= GetAssetLowValueThresholdWithDB(db):
		return AssetLevelLowValue
	default:
		return ""
	}
}

// IsFixedAssetPrice 单价是否达到固定资产标准
func IsFixedAssetPrice(price float64) bool { return ResolveAssetLevel(price) == AssetLevelFixed }

// IsLowValueAssetPrice 单价是否落入低值资产区间（1000 ≤ 单价 < 4000，阈值可配置）
func IsLowValueAssetPrice(price float64) bool { return ResolveAssetLevel(price) == AssetLevelLowValue }

// AssetLevelName 资产等级展示名
func AssetLevelName(level string) string {
	switch strings.TrimSpace(level) {
	case AssetLevelFixed:
		return "固定资产"
	case AssetLevelLowValue:
		return "低值资产"
	default:
		return "—"
	}
}
