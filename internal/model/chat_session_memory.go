package model

import "time"

// ChatSessionMemory stores bounded, session-scoped AI conversation context.
type ChatSessionMemory struct {
	ID                int64     `gorm:"primaryKey" json:"id"`
	SessionID         string    `gorm:"size:100;not null;uniqueIndex:idx_chat_session_memories_session_id" json:"session_id"`
	UserID            int64     `gorm:"not null;index:idx_chat_session_memories_user_id" json:"user_id"`
	Summary           string    `gorm:"type:text" json:"summary"`
	SelectedEntities  string    `gorm:"type:text" json:"selected_entities"`
	LastIntent        string    `gorm:"size:100" json:"last_intent"`
	PendingProposalID string    `gorm:"size:100" json:"pending_proposal_id"`
	MemoryVersion     int64     `gorm:"not null;default:1" json:"memory_version"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (ChatSessionMemory) TableName() string { return "chat_session_memories" }
