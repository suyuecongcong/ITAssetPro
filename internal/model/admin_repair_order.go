package model

import "time"

type AdminRepairOrder struct {
	ID               int64      `gorm:"primaryKey" json:"id"`
	OrderNo          string     `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status           string     `gorm:"size:20;not null;index" json:"status"`
	AssetID          int64      `gorm:"index;not null" json:"asset_id"`
	FaultDescription string     `gorm:"type:text;not null" json:"fault_description"`
	ApplicantID      int64      `gorm:"index" json:"applicant_id"`
	HandlerID        *int64     `gorm:"index" json:"handler_id"`
	HandleResult     string     `gorm:"type:text" json:"handle_result"`
	RepairCost       float64    `gorm:"type:decimal(12,2)" json:"repair_cost"`
	HandledAt        *time.Time `json:"handled_at"`
	WorkflowID       string     `gorm:"size:32;index" json:"workflow_id"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (AdminRepairOrder) TableName() string { return "admin_repair_orders" }
