package model

import (
	"strings"
	"time"
)

// KnowledgeBaseEntry stores a knowledge base record in the database.
type KnowledgeBaseEntry struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Title     string    `gorm:"size:500;not null" json:"title"`
	Content   string    `gorm:"type:text;not null" json:"content"`
	Tags      string    `gorm:"size:1000" json:"tags"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (KnowledgeBaseEntry) TableName() string {
	return "knowledge_base_entries"
}

// GetTagList returns tags as a string slice.
func (e *KnowledgeBaseEntry) GetTagList() []string {
	if strings.TrimSpace(e.Tags) == "" {
		return nil
	}
	parts := strings.Split(e.Tags, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			result = append(result, t)
		}
	}
	return result
}

// SetTagList sets tags from a string slice.
func (e *KnowledgeBaseEntry) SetTagList(tags []string) {
	e.Tags = strings.Join(normalizeKnowledgeBaseTags(tags), ",")
}

// LoadKnowledgeBase loads all knowledge base entries from the database.
func LoadKnowledgeBase() ([]KnowledgeBaseEntry, error) {
	var entries []KnowledgeBaseEntry
	if err := DB.Order("id DESC").Find(&entries).Error; err != nil {
		return nil, err
	}
	return entries, nil
}

// UpsertKnowledgeBaseEntry creates or updates an entry in the database.
func UpsertKnowledgeBaseEntry(entry KnowledgeBaseEntry) (KnowledgeBaseEntry, error) {
	now := time.Now()
	entry.Title = strings.TrimSpace(entry.Title)
	entry.Content = strings.TrimSpace(entry.Content)

	if entry.ID == 0 {
		entry.CreatedAt = now
		entry.UpdatedAt = now
		if err := DB.Create(&entry).Error; err != nil {
			return KnowledgeBaseEntry{}, err
		}
		return entry, nil
	}

	// Update existing
	var existing KnowledgeBaseEntry
	if err := DB.First(&existing, entry.ID).Error; err != nil {
		// Not found, create new
		entry.CreatedAt = now
		entry.UpdatedAt = now
		if err := DB.Create(&entry).Error; err != nil {
			return KnowledgeBaseEntry{}, err
		}
		return entry, nil
	}

	existing.Title = entry.Title
	existing.Content = entry.Content
	existing.Tags = entry.Tags
	existing.UpdatedAt = now
	if err := DB.Save(&existing).Error; err != nil {
		return KnowledgeBaseEntry{}, err
	}
	return existing, nil
}

// DeleteKnowledgeBaseEntry deletes entry by ID from the database.
func DeleteKnowledgeBaseEntry(id int64) error {
	if id == 0 {
		return nil
	}
	return DB.Delete(&KnowledgeBaseEntry{}, id).Error
}

// SearchKnowledgeBase searches entries by keyword.
func SearchKnowledgeBase(keyword string) ([]KnowledgeBaseEntry, error) {
	var entries []KnowledgeBaseEntry
	query := DB.Model(&KnowledgeBaseEntry{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		query = query.Where("title LIKE ? OR content LIKE ? OR tags LIKE ?", kw, kw, kw)
	}
	if err := query.Order("id DESC").Find(&entries).Error; err != nil {
		return nil, err
	}
	return entries, nil
}

func normalizeKnowledgeBaseTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	clean := make([]string, 0, len(tags))
	seen := map[string]struct{}{}
	for _, tag := range tags {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		clean = append(clean, trimmed)
	}
	return clean
}

// MigrateKnowledgeBaseFromJSONL migrates data from the old JSONL file to the database.
// This is called once during initialization for backward compatibility.
func MigrateKnowledgeBaseFromJSONL() {
	// This is now a no-op. Old JSONL data can be manually imported if needed.
	// The knowledge_base.jsonl file is no longer used.
}
