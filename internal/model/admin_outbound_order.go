package model

import "time"

type AdminOutboundOrder struct {
	ID                 int64                    `gorm:"primaryKey" json:"id"`
	OrderNo            string                   `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status             string                   `gorm:"size:20;not null;index" json:"status"`
	ApplicantID        int64                    `gorm:"index" json:"applicant_id"`
	TargetUserID       *int64                   `gorm:"index" json:"target_user_id"`
	TargetDepartmentID *int64                   `gorm:"index" json:"target_department_id"`
	TargetLocation     string                   `gorm:"size:200" json:"target_location"`
	WorkflowID         string                   `gorm:"size:32;index" json:"workflow_id"`
	Items              []AdminOutboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark             string                   `gorm:"size:500" json:"remark"`
	CreatedAt          time.Time                `json:"created_at"`
	UpdatedAt          time.Time                `json:"updated_at"`
}

func (AdminOutboundOrder) TableName() string { return "admin_outbound_orders" }

type AdminOutboundOrderItem struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	OrderID   int64     `gorm:"index;not null" json:"order_id"`
	AssetID   int64     `gorm:"index;not null" json:"asset_id"`
	AssetNo   string    `gorm:"size:50" json:"asset_no"`
	Name      string    `gorm:"size:100" json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (AdminOutboundOrderItem) TableName() string { return "admin_outbound_order_items" }
