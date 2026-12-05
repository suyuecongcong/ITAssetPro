package model

import "time"

// AssetReceiveBatchEvent 记录批量领用事件，用于多资产确认/拒绝
// AssetIDs 为资产ID数组的JSON字符串，避免额外依赖；失败详情由业务层返回
type AssetReceiveBatchEvent struct {
	EventID      string     `gorm:"primaryKey;size:32" json:"event_id"`
	TargetUserID int64      `gorm:"index;not null" json:"target_user_id"`
	AssetIDs     string     `gorm:"type:text" json:"asset_ids"`
	Action       string     `gorm:"size:16" json:"action"`
	UsedAt       *time.Time `json:"used_at"`
	ExpiresAt    time.Time  `gorm:"index" json:"expires_at"`
	CreatedAt    time.Time  `gorm:"autoCreateTime" json:"created_at"`
	RemoteIP     string     `gorm:"size:64" json:"remote_ip"`
	UserAgent    string     `gorm:"size:255" json:"user_agent"`
}

func (AssetReceiveBatchEvent) TableName() string {
	return "asset_receive_batch_events"
}
