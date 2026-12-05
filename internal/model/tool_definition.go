package model

import (
	"strings"
	"time"
)

// ToolDefinition stores tool API metadata for intent routing.
type ToolDefinition struct {
	ID              int64     `gorm:"primaryKey" json:"id"`
	Name            string    `gorm:"size:100;uniqueIndex;not null" json:"name"`
	Title           string    `gorm:"size:200;not null" json:"title"`
	Description     string    `gorm:"type:text" json:"description"`
	Endpoint        string    `gorm:"size:200;not null" json:"endpoint"`
	Method          string    `gorm:"size:20;not null" json:"method"`
	ParamsSchema    string    `gorm:"type:text" json:"params_schema"`
	ResponseSchema  string    `gorm:"type:text" json:"response_schema"`
	Tags            string    `gorm:"size:500" json:"tags"`
	Enabled         bool      `gorm:"default:true" json:"enabled"`
	ActiveVersionID *int64    `json:"active_version_id"`
	AIEnabled       bool      `gorm:"not null;default:false" json:"ai_enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (ToolDefinition) TableName() string {
	return "tool_definitions"
}

// LoadToolDefinitions loads tool definitions.
func LoadToolDefinitions(keyword string) ([]ToolDefinition, error) {
	var entries []ToolDefinition
	query := DB.Model(&ToolDefinition{})
	if strings.TrimSpace(keyword) != "" {
		kw := "%" + strings.TrimSpace(keyword) + "%"
		query = query.Where("name LIKE ? OR title LIKE ? OR description LIKE ? OR tags LIKE ?", kw, kw, kw, kw)
	}
	if err := query.Order("updated_at DESC, id DESC").Find(&entries).Error; err != nil {
		return nil, err
	}
	return entries, nil
}

// UpsertToolDefinition creates or updates a tool definition.
func UpsertToolDefinition(entry ToolDefinition) (ToolDefinition, error) {
	now := time.Now()
	entry.Name = strings.TrimSpace(entry.Name)
	entry.Title = strings.TrimSpace(entry.Title)
	entry.Description = strings.TrimSpace(entry.Description)
	entry.Endpoint = strings.TrimSpace(entry.Endpoint)
	entry.Method = strings.TrimSpace(strings.ToUpper(entry.Method))
	entry.ParamsSchema = strings.TrimSpace(entry.ParamsSchema)
	entry.ResponseSchema = strings.TrimSpace(entry.ResponseSchema)
	entry.Tags = strings.TrimSpace(entry.Tags)

	if entry.ID == 0 {
		entry.CreatedAt = now
		entry.UpdatedAt = now
		if err := DB.Create(&entry).Error; err != nil {
			return ToolDefinition{}, err
		}
		return entry, nil
	}

	var existing ToolDefinition
	if err := DB.First(&existing, entry.ID).Error; err != nil {
		entry.CreatedAt = now
		entry.UpdatedAt = now
		if err := DB.Create(&entry).Error; err != nil {
			return ToolDefinition{}, err
		}
		return entry, nil
	}

	existing.Name = entry.Name
	existing.Title = entry.Title
	existing.Description = entry.Description
	existing.Endpoint = entry.Endpoint
	existing.Method = entry.Method
	existing.ParamsSchema = entry.ParamsSchema
	existing.ResponseSchema = entry.ResponseSchema
	existing.Tags = entry.Tags
	existing.Enabled = entry.Enabled
	existing.UpdatedAt = now
	if err := DB.Save(&existing).Error; err != nil {
		return ToolDefinition{}, err
	}
	return existing, nil
}

// DeleteToolDefinition deletes a tool definition by ID.
func DeleteToolDefinition(id int64) error {
	if id == 0 {
		return nil
	}
	return DB.Delete(&ToolDefinition{}, id).Error
}

// GetToolDefinitionByName loads a tool definition by name.
func GetToolDefinitionByName(name string) (*ToolDefinition, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	var tool ToolDefinition
	if err := DB.Where("name = ?", name).First(&tool).Error; err != nil {
		return nil, err
	}
	return &tool, nil
}
