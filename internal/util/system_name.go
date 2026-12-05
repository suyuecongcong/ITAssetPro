package util

import (
	"strings"
	"sync/atomic"

	"ITAssetPro/internal/model"
)

const defaultSystemName = "ITAssetPro"

var cachedSystemName atomic.Value

// GetSystemName returns the configured system name with a sensible default.
// It reads from app_settings (key: app.system_name) and falls back to the default name.
func GetSystemName() string {
	if v := cachedSystemName.Load(); v != nil {
		if name, ok := v.(string); ok && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	name, err := model.GetSettingValue("app.system_name")
	if err == nil && strings.TrimSpace(name) != "" {
		name = strings.TrimSpace(name)
		cachedSystemName.Store(name)
		return name
	}
	cachedSystemName.Store(defaultSystemName)
	return defaultSystemName
}

// SetSystemName persists and caches the system name.
func SetSystemName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultSystemName
	}
	if err := model.SetSettingValue("app.system_name", name); err != nil {
		return err
	}
	cachedSystemName.Store(name)
	return nil
}

// TitleWithSystemName builds a page title with the system name suffix.
func TitleWithSystemName(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return GetSystemName()
	}
	return prefix + " - " + GetSystemName()
}
