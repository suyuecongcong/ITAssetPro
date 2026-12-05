package model

import "time"

// GeneralRepairOrder 通用资产维修单
type GeneralRepairOrder struct {
	ID               int64        `gorm:"primaryKey" json:"id"`
	ItemID           int64        `gorm:"index;not null" json:"item_id"`
	Item             *GeneralItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	ApplicantID      int64        `gorm:"index" json:"applicant_id"`
	Applicant        *User        `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	HandlerID        *int64       `gorm:"index" json:"handler_id"`
	Handler          *User        `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	RequestCategory  string       `gorm:"size:50" json:"request_category"`
	FaultDescription string       `gorm:"type:text" json:"fault_description"`
	HandleResult     string       `gorm:"type:text" json:"handle_result"`
	RejectReason     string       `gorm:"size:500" json:"reject_reason"`
	Status           string       `gorm:"size:20;not null;default:pending;index" json:"status"`
	Remark           string       `gorm:"size:500" json:"remark"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
	HandledAt        *time.Time   `json:"handled_at"`
}

func (GeneralRepairOrder) TableName() string { return "general_repair_orders" }

// GeneralRepairOrder status constants
const (
	GeneralRepairStatusPending   = "pending"
	GeneralRepairStatusApproved  = "approved"
	GeneralRepairStatusRejected  = "rejected"
	GeneralRepairStatusCompleted = "completed"
)
