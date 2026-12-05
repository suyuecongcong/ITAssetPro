package model

import "time"

// WorkflowDelegation 记录流程步骤转办历史。
type WorkflowDelegation struct {
	ID         int64     `gorm:"primaryKey" json:"id,string"`
	WorkflowID string    `gorm:"size:32;not null;index:idx_workflow_step,priority:1" json:"workflow_id"`
	StepNo     int       `gorm:"not null;index:idx_workflow_step,priority:2" json:"step_no"`
	Role       string    `gorm:"size:32;not null" json:"role"`
	FromUserID int64     `gorm:"not null;index" json:"from_user_id,string"`
	ToUserID   int64     `gorm:"not null;index" json:"to_user_id,string"`
	Comment    string    `gorm:"type:text" json:"comment"`
	CreatedAt  time.Time `gorm:"autoCreateTime;index" json:"created_at"`
}

func (WorkflowDelegation) TableName() string {
	return "workflow_delegations"
}
