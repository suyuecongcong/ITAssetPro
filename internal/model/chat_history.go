package model

import "time"

// ChatHistory stores chat records for users.
type ChatHistory struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	UserID       int64     `gorm:"index;not null" json:"user_id"`
	SessionID    int64     `gorm:"index;not null;default:0" json:"session_id"`
	TargetUserID *int64    `gorm:"index" json:"target_user_id,omitempty"`
	Question     string    `gorm:"type:text" json:"question"`
	Answer       string    `gorm:"type:text" json:"answer"`
	Model        string    `gorm:"size:50" json:"model"`
	Intent       string    `gorm:"size:40" json:"intent"`
	CreatedAt    time.Time `json:"created_at"`
}

func (ChatHistory) TableName() string {
	return "chat_histories"
}
