package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Float64List stores float64 slices as JSON in a text column.
type Float64List []float64

// Value implements driver.Valuer
func (l Float64List) Value() (driver.Value, error) {
	if len(l) == 0 {
		return "[]", nil
	}
	return json.Marshal(l)
}

// Scan implements sql.Scanner
func (l *Float64List) Scan(value interface{}) error {
	if value == nil {
		*l = Float64List{}
		return nil
	}
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, l)
	case string:
		return json.Unmarshal([]byte(v), l)
	default:
		return fmt.Errorf("unsupported Float64List value: %T", value)
	}
}

// VectorDocument stores embeddings for retrieval.
type VectorDocument struct {
	ID              int64       `gorm:"primaryKey" json:"id"`
	UserID          int64       `gorm:"index;not null" json:"user_id"`
	AssetID         *int64      `gorm:"index" json:"asset_id,omitempty"`
	SourceType      string      `gorm:"size:32;index" json:"source_type"`
	SourceID        int64       `gorm:"index" json:"source_id"`
	Scope           string      `gorm:"size:32;index" json:"scope"`
	Content         string      `gorm:"type:text" json:"content"`
	Embedding       Float64List `gorm:"type:text" json:"embedding"`
	SourceUpdatedAt time.Time   `json:"source_updated_at"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

func (VectorDocument) TableName() string {
	return "vector_documents"
}
