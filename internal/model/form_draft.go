package model

import "time"

// FormDraft 单据暂存草稿：保存采购/入库等表单填写进度，避免中途关闭丢失
type FormDraft struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	DraftNo      string    `gorm:"uniqueIndex;size:40;not null" json:"draft_no"`
	BusinessType string    `gorm:"size:40;not null;index:idx_form_drafts_user_type,priority:2" json:"business_type"`
	InitiatorID  int64     `gorm:"not null;index:idx_form_drafts_user_type,priority:1" json:"initiator_id"`
	Title        string    `gorm:"size:200" json:"title"`
	Payload      string    `gorm:"type:text" json:"payload"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (FormDraft) TableName() string { return "form_drafts" }
