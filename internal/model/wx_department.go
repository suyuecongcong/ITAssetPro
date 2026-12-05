package model

import "time"

// WxDepartment 企微部门参考表（只读，由同步写入）
type WxDepartment struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	WxID       int       `gorm:"uniqueIndex;not null" json:"wx_id"`
	Name       string    `gorm:"size:100;not null" json:"name"`
	ParentWxID int       `gorm:"index;default:0" json:"parent_wx_id"`
	Order      int       `gorm:"default:0" json:"order"`
	SyncedAt   time.Time `json:"synced_at"`
}

func (WxDepartment) TableName() string {
	return "wx_departments"
}
