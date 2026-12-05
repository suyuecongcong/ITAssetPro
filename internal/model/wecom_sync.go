package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// WeComSyncSettingsKey 存储在 app_settings 的 key
const WeComSyncSettingsKey = "wecom.sync.settings"

// WeComSyncSettings 自动同步配置
type WeComSyncSettings struct {
	Enabled         bool       `json:"enabled"`
	Mode            string     `json:"mode"` // interval or daily
	IntervalMinutes int        `json:"interval_minutes"`
	DailyTime       string     `json:"daily_time"` // HH:MM
	DepartmentID    int        `json:"department_id"`
	IncludeChildren bool       `json:"include_children"`
	DefaultRole     string     `json:"default_role"`
	DefaultStatus   string     `json:"default_status"`
	LastRunAt       *time.Time `json:"last_run_at,omitempty"`
	LastResult      string     `json:"last_result,omitempty"`
	NextRunAt       *time.Time `json:"next_run_at,omitempty"`
}

// Normalize 填充默认值
func (s *WeComSyncSettings) Normalize() {
	if s.Mode == "" {
		s.Mode = "interval"
	}
	if s.IntervalMinutes <= 0 {
		s.IntervalMinutes = 60
	}
	if s.DefaultRole == "" {
		s.DefaultRole = RoleEmployee
	}
	if s.DefaultStatus == "" {
		s.DefaultStatus = UserStatusActive
	}
}

// LoadWeComSyncSettings 从 app_settings 读取
func LoadWeComSyncSettings() (*WeComSyncSettings, error) {
	raw, err := GetSettingValue(WeComSyncSettingsKey)
	if err != nil || raw == "" {
		settings := &WeComSyncSettings{
			Enabled:         false,
			Mode:            "interval",
			IntervalMinutes: 60,
			DailyTime:       "02:00",
			DefaultRole:     RoleEmployee,
			DefaultStatus:   UserStatusActive,
		}
		return settings, err
	}
	var settings WeComSyncSettings
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return nil, err
	}
	settings.Normalize()
	return &settings, nil
}

// SaveWeComSyncSettings 写入 app_settings
func SaveWeComSyncSettings(settings *WeComSyncSettings) error {
	if settings == nil {
		return fmt.Errorf("settings is nil")
	}
	settings.Normalize()
	b, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return SetSettingValue(WeComSyncSettingsKey, string(b))
}

// WeComSyncLog 记录自动同步执行情况
type WeComSyncLog struct {
	ID              int64      `gorm:"primaryKey" json:"id"`
	Mode            string     `json:"mode"`
	DepartmentID    int        `json:"department_id"`
	IncludeChildren bool       `json:"include_children"`
	IntervalMinutes int        `json:"interval_minutes"`
	DailyTime       string     `json:"daily_time"`
	Status          string     `json:"status"` // success, failed
	Summary         string     `json:"summary"`
	Error           string     `json:"error"`
	Synced          int        `json:"synced"`
	Updated         int        `json:"updated"`
	Restored        int        `json:"restored"`
	Skipped         int        `json:"skipped"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (WeComSyncLog) TableName() string {
	return "wecom_sync_logs"
}

// AddWeComSyncLog 写入日志
func AddWeComSyncLog(log *WeComSyncLog) error {
	if log == nil {
		return fmt.Errorf("log is nil")
	}
	return DB.Create(log).Error
}

// ListWeComSyncLogs 最近 N 条
func ListWeComSyncLogs(limit int) ([]WeComSyncLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var logs []WeComSyncLog
	err := DB.Order("created_at DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

// ListWeComSyncLogsPaged 分页返回日志
func ListWeComSyncLogsPaged(page, pageSize int) ([]WeComSyncLog, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	var total int64
	if err := DB.Model(&WeComSyncLog{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []WeComSyncLog
	err := DB.Order("created_at DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&logs).Error
	return logs, total, err
}
