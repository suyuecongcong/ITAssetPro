package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

type AppSetting struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (AppSetting) TableName() string {
	return "app_settings"
}

func GetSettingValue(key string) (string, error) {
	return GetSettingValueWithDB(DB, key)
}

func GetSettingValueWithDB(db *gorm.DB, key string) (string, error) {
	key = strings.TrimSpace(key)
	if db == nil || key == "" {
		return "", nil
	}
	var setting AppSetting
	err := db.Where("key = ?", key).First(&setting).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	return setting.Value, nil
}

func SetSettingValue(key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	var setting AppSetting
	err := DB.Where("key = ?", key).First(&setting).Error
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		setting = AppSetting{Key: key, Value: value}
		return DB.Create(&setting).Error
	}
	setting.Value = value
	return DB.Save(&setting).Error
}

// DatabaseSettings 提供数据库配置的结构化视图
type DatabaseSettings struct {
	Mode             string  `json:"mode"`
	SQLiteFile       string  `json:"sqlite_file"`
	PostgresHost     string  `json:"postgres_host"`
	PostgresPort     int     `json:"postgres_port"`
	PostgresUsername string  `json:"postgres_username"`
	PostgresPassword string  `json:"postgres_password"`
	PostgresDatabase string  `json:"postgres_database"`
	LastLatencyMS    float64 `json:"last_latency_ms"`
	LastLatencyAt    *time.Time
}

const (
	settingDBMode         = "db.mode"
	settingDBSQLiteFile   = "db.sqlite_file"
	settingDBPGHost       = "db.pg.host"
	settingDBPGPort       = "db.pg.port"
	settingDBPGUser       = "db.pg.username"
	settingDBPGPassword   = "db.pg.password"
	settingDBPGDatabase   = "db.pg.database"
	settingDBLastLatency  = "db.pg.last_latency_ms"
	settingDBLastLatencyT = "db.pg.last_latency_at"
)

// LoadDatabaseSettings 读取数据库配置
func LoadDatabaseSettings() (*DatabaseSettings, error) {
	mode, err := GetSettingValue(settingDBMode)
	if err != nil {
		return nil, err
	}
	sqliteFile, err := GetSettingValue(settingDBSQLiteFile)
	if err != nil {
		return nil, err
	}
	host, err := GetSettingValue(settingDBPGHost)
	if err != nil {
		return nil, err
	}
	portStr, err := GetSettingValue(settingDBPGPort)
	if err != nil {
		return nil, err
	}
	username, err := GetSettingValue(settingDBPGUser)
	if err != nil {
		return nil, err
	}
	password, err := GetSettingValue(settingDBPGPassword)
	if err != nil {
		return nil, err
	}
	database, err := GetSettingValue(settingDBPGDatabase)
	if err != nil {
		return nil, err
	}
	latencyStr, err := GetSettingValue(settingDBLastLatency)
	if err != nil {
		return nil, err
	}
	latencyAtStr, err := GetSettingValue(settingDBLastLatencyT)
	if err != nil {
		return nil, err
	}

	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	latency, _ := strconv.ParseFloat(strings.TrimSpace(latencyStr), 64)
	var latencyAt *time.Time
	if ts := strings.TrimSpace(latencyAtStr); ts != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			latencyAt = &parsed
		}
	}

	if strings.TrimSpace(mode) == "" && strings.TrimSpace(host) == "" {
		return nil, nil
	}

	return &DatabaseSettings{
		Mode:             strings.TrimSpace(mode),
		SQLiteFile:       strings.TrimSpace(sqliteFile),
		PostgresHost:     strings.TrimSpace(host),
		PostgresPort:     port,
		PostgresUsername: strings.TrimSpace(username),
		PostgresPassword: password,
		PostgresDatabase: strings.TrimSpace(database),
		LastLatencyMS:    latency,
		LastLatencyAt:    latencyAt,
	}, nil
}

// SaveDatabaseSettings persists database settings into app_settings
func SaveDatabaseSettings(settings *DatabaseSettings) error {
	if settings == nil {
		return fmt.Errorf("settings is nil")
	}
	setters := map[string]string{
		settingDBMode:       strings.TrimSpace(settings.Mode),
		settingDBSQLiteFile: strings.TrimSpace(settings.SQLiteFile),
		settingDBPGHost:     strings.TrimSpace(settings.PostgresHost),
		settingDBPGPort:     strconv.Itoa(settings.PostgresPort),
		settingDBPGUser:     strings.TrimSpace(settings.PostgresUsername),
		settingDBPGPassword: settings.PostgresPassword,
		settingDBPGDatabase: strings.TrimSpace(settings.PostgresDatabase),
		settingDBLastLatency: func() string {
			return fmt.Sprintf("%.2f", settings.LastLatencyMS)
		}(),
		settingDBLastLatencyT: func() string {
			if settings.LastLatencyAt == nil {
				return ""
			}
			return settings.LastLatencyAt.UTC().Format(time.RFC3339Nano)
		}(),
	}
	for key, val := range setters {
		if strings.TrimSpace(val) == "" {
			if err := DeleteSetting(key); err != nil {
				return err
			}
			continue
		}
		if err := SetSettingValue(key, val); err != nil {
			return err
		}
	}
	return nil
}

// DeleteSetting 删除指定 key
func DeleteSetting(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	return DB.Where("key = ?", key).Delete(&AppSetting{}).Error
}

// GetJSONSetting 读取 JSON 配置并反序列化
func GetJSONSetting[T any](key string, dst *T) error {
	return GetJSONSettingWithDB(DB, key, dst)
}

func GetJSONSettingWithDB[T any](db *gorm.DB, key string, dst *T) error {
	if dst == nil {
		return fmt.Errorf("dst is nil")
	}
	val, err := GetSettingValueWithDB(db, key)
	if err != nil {
		return err
	}
	if strings.TrimSpace(val) == "" {
		return nil
	}
	return json.Unmarshal([]byte(val), dst)
}

// SetJSONSetting 序列化并保存 JSON 配置
func SetJSONSetting(key string, value any) error {
	if value == nil {
		return DeleteSetting(key)
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return SetSettingValue(key, string(bytes))
}
