package service

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

const (
	AIToolReadEnabledSettingKey  = "ai.tools.read_enabled"
	AIToolWriteEnabledSettingKey = "ai.tools.write_enabled"
)

type AIToolSettings struct {
	ReadEnabled  bool
	WriteEnabled bool
}

func LoadAIToolSettings(db *gorm.DB) (AIToolSettings, error) {
	settings := AIToolSettings{ReadEnabled: true, WriteEnabled: false}
	if db == nil {
		return settings, NewDependencyBadGatewayAIError(errors.New("AI tool settings database is unavailable"))
	}
	var rows []model.AppSetting
	if err := db.Where("key IN ?", []string{AIToolReadEnabledSettingKey, AIToolWriteEnabledSettingKey}).Find(&rows).Error; err != nil {
		return settings, NewDependencyBadGatewayAIError(fmt.Errorf("load AI tool settings: %w", err))
	}
	for _, row := range rows {
		value, err := strconv.ParseBool(strings.TrimSpace(row.Value))
		if err != nil {
			return settings, NewDependencyBadGatewayAIError(fmt.Errorf("invalid AI tool setting %q", row.Key))
		}
		switch row.Key {
		case AIToolReadEnabledSettingKey:
			settings.ReadEnabled = value
		case AIToolWriteEnabledSettingKey:
			settings.WriteEnabled = value
		}
	}
	return settings, nil
}
