package model

import "time"

type IntangibleOutboundOrder struct {
	ID                    int64                         `gorm:"primaryKey" json:"id"`
	OrderNo               string                        `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status                string                        `gorm:"size:20;not null;index" json:"status"`
	ApplicantID           int64                         `gorm:"index" json:"applicant_id"`
	TargetUserID          *int64                        `gorm:"index" json:"target_user_id"`
	TargetDepartmentID    *int64                        `gorm:"index" json:"target_department_id"`
	TargetStorageLocation string                        `gorm:"size:200" json:"target_storage_location"`
	WorkflowID            string                        `gorm:"size:32;index" json:"workflow_id"`
	Items                 []IntangibleOutboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark                string                        `gorm:"size:500" json:"remark"`
	CreatedAt             time.Time                     `json:"created_at"`
	UpdatedAt             time.Time                     `json:"updated_at"`
}

func (IntangibleOutboundOrder) TableName() string { return "intangible_outbound_orders" }

type IntangibleOutboundOrderItem struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	OrderID          int64     `gorm:"index;not null" json:"order_id"`
	AssetID          int64     `gorm:"index;not null" json:"asset_id"`
	AssetNo          string    `gorm:"size:50" json:"asset_no"`
	Name             string    `gorm:"size:100" json:"name"`
	AssignedQuantity int       `gorm:"default:0" json:"assigned_quantity"`
	ReturnedQuantity int       `gorm:"not null;default:0" json:"returned_quantity"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (IntangibleOutboundOrderItem) TableName() string { return "intangible_outbound_order_items" }
