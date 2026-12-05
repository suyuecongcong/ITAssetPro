package model

import (
	"time"
)

// NotificationLog 通知发送日志
type NotificationLog struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	SettingID   int64     `gorm:"index" json:"setting_id"`
	TriggerType string    `gorm:"size:32" json:"trigger_type"`
	WorkflowID  string    `gorm:"size:32;index" json:"workflow_id"`
	Role        string    `gorm:"size:32" json:"role"`
	Recipients  string    `gorm:"type:text" json:"recipients"` // 接收人列表，逗号分隔
	Channel     string    `gorm:"size:32" json:"channel"`      // wechat/webhook/system
	Status      string    `gorm:"size:16" json:"status"`       // success/failed
	ErrorMsg    string    `gorm:"type:text" json:"error_msg"`
	CardPayload string    `gorm:"type:text" json:"card_payload"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
}

const (
	NotificationChannelWeChat  = "wechat"
	NotificationChannelWebhook = "webhook"
	NotificationStatusSuccess  = "success"
	NotificationStatusFailed   = "failed"
)
