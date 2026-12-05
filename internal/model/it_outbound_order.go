package model

import "time"

// ITOutboundOrder IT 设备出库/领用单
type ITOutboundOrder struct {
	ID                 int64                 `gorm:"primaryKey" json:"id"`
	OrderNo            string                `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status             string                `gorm:"size:20;not null;index" json:"status"`
	ApplicantID        int64                 `gorm:"index" json:"applicant_id"`
	Applicant          *User                 `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	AssigneeID         *int64                `gorm:"index" json:"assignee_id"`
	Assignee           *User                 `gorm:"foreignKey:AssigneeID" json:"assignee,omitempty"`
	TargetUserID       *int64                `gorm:"index" json:"target_user_id"`
	TargetDepartmentID *int64                `gorm:"index" json:"target_department_id"`
	TargetLocation     string                `gorm:"size:200" json:"target_location"`
	WorkflowID         string                `gorm:"size:32;index" json:"workflow_id"`
	Items              []ITOutboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark             string                `gorm:"size:500" json:"remark"`
	CreatedAt          time.Time             `json:"created_at"`
	UpdatedAt          time.Time             `json:"updated_at"`
}

func (ITOutboundOrder) TableName() string { return "it_outbound_orders" }

// ITOutboundOrderItem IT 设备出库明细
type ITOutboundOrderItem struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	OrderID      int64      `gorm:"index;not null" json:"order_id"`
	AssetID      int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo      string     `gorm:"size:50" json:"asset_no"`
	Name         string     `gorm:"size:100" json:"name"`
	OutboundDate *time.Time `json:"outbound_date"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (ITOutboundOrderItem) TableName() string { return "it_outbound_order_items" }
