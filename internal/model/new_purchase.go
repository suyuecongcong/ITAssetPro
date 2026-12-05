package model

import "time"

// NewPurchaseAttachment stores private application files and shared application templates.
// Bytes are kept in the database so they are included in database backups and migrations.
type NewPurchaseAttachment struct {
	ID         int64     `gorm:"primaryKey;autoIncrement:false" json:"id,string"`
	OwnerID    int64     `gorm:"index;not null" json:"-"`
	WorkflowID string    `gorm:"size:64;index" json:"-"`
	IsTemplate bool      `gorm:"index" json:"-"`
	Name       string    `gorm:"size:255;not null" json:"name"`
	Size       int64     `json:"size"`
	Data       []byte    `gorm:"not null" json:"-"`
	CreatedAt  time.Time `json:"created_at"`
}
