package model

import (
	"time"
)

type AssetReceiveEvent struct {
	EventID      string     `gorm:"primaryKey;size:32" json:"event_id"`
	AssetID      int64      `gorm:"index;not null" json:"asset_id"`
	TargetUserID int64      `gorm:"index;not null" json:"target_user_id"`
	Action       string     `gorm:"size:16" json:"action"`
	UsedAt       *time.Time `json:"used_at"`
	ExpiresAt    time.Time  `gorm:"index" json:"expires_at"`
	CreatedAt    time.Time  `gorm:"autoCreateTime" json:"created_at"`
	RemoteIP     string     `gorm:"size:64" json:"remote_ip"`
	UserAgent    string     `gorm:"size:255" json:"user_agent"`
}

func (AssetReceiveEvent) TableName() string {
	return "asset_receive_events"
}
