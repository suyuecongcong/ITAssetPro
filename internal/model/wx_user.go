package model

import (
	"time"
)

// WxUser 企业微信用户绑定
type WxUser struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	UserID    int64     `gorm:"uniqueIndex;not null" json:"user_id"`
	User      *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`
	WxUserID  string    `gorm:"uniqueIndex;size:64;not null" json:"wx_userid"`
	CreatedAt time.Time `json:"created_at"`
}

// TableName 指定表名
func (WxUser) TableName() string {
	return "wx_users"
}

// WxMessage 企业微信消息发送记录
type WxMessage struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	ToUser      string    `gorm:"size:255" json:"touser"`
	MsgType     string    `gorm:"size:20" json:"msgtype"`
	CardContent FormData  `gorm:"type:text" json:"card_content"`
	Response    FormData  `gorm:"type:text" json:"response"`
	CreatedAt   time.Time `json:"created_at"`
}

// TableName 指定表名
func (WxMessage) TableName() string {
	return "wx_messages"
}
