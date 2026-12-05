package model

import (
	"net/url"
	"strings"
	"time"
)

// ExternalAPIDef 第三方 API 配置定义
type ExternalAPIDef struct {
	ID            int64     `gorm:"primaryKey;autoIncrement" json:"id,string"`
	Name          string    `gorm:"size:100;not null" json:"name"`
	Description   string    `gorm:"size:500" json:"description"`
	APITemplate   string    `gorm:"size:500;not null" json:"api_template"` // 如 http://127.0.0.1:8081/api/v1/device/{sn}
	Method        string    `gorm:"size:10;not null;default:GET" json:"method"`
	Headers       string    `gorm:"type:text" json:"headers"` // 自定义请求头，JSON 格式 如 {"X-API-Key":"xxx","Authorization":"Bearer xxx"}
	Enabled       bool      `gorm:"default:true" json:"enabled"`
	TimeoutSec    int       `gorm:"default:10" json:"timeout_sec"`
	Scope         string    `gorm:"size:50;not null;default:external:api" json:"scope"`
	ScriptType    string    `gorm:"size:20;default:python" json:"script_type"`
	ScriptContent string    `gorm:"type:text" json:"script_content"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (ExternalAPIDef) TableName() string { return "external_api_defs" }

// BuildURL 将模板中的占位符替换为实际值（参数值自动做 URL 编码）
func (e *ExternalAPIDef) BuildURL(params map[string]string) string {
	u := e.APITemplate
	for k, v := range params {
		encoded := url.PathEscape(v)
		u = strings.ReplaceAll(u, "{"+k+"}", encoded)
	}
	return u
}

// ListExternalAPIDefs 列出所有第三方 API 配置
func ListExternalAPIDefs() ([]ExternalAPIDef, error) {
	var defs []ExternalAPIDef
	if err := DB.Order("id ASC").Find(&defs).Error; err != nil {
		return nil, err
	}
	return defs, nil
}

// GetExternalAPIDef 根据 ID 获取配置
func GetExternalAPIDef(id int64) (*ExternalAPIDef, error) {
	var def ExternalAPIDef
	if err := DB.First(&def, id).Error; err != nil {
		return nil, err
	}
	return &def, nil
}

// CreateExternalAPIDef 创建第三方 API 配置
func CreateExternalAPIDef(def *ExternalAPIDef) error {
	def.Name = strings.TrimSpace(def.Name)
	def.APITemplate = strings.TrimSpace(def.APITemplate)
	if def.Method == "" {
		def.Method = "GET"
	}
	if def.TimeoutSec <= 0 {
		def.TimeoutSec = 10
	}
	if def.Scope == "" {
		def.Scope = "external:api"
	}
	if def.ScriptType == "" {
		def.ScriptType = "python"
	}
	return DB.Create(def).Error
}

// UpdateExternalAPIDef 更新第三方 API 配置
func UpdateExternalAPIDef(id int64, updates map[string]interface{}) error {
	return DB.Model(&ExternalAPIDef{}).Where("id = ?", id).Updates(updates).Error
}

// DeleteExternalAPIDef 删除第三方 API 配置
func DeleteExternalAPIDef(id int64) error {
	return DB.Delete(&ExternalAPIDef{}, id).Error
}
