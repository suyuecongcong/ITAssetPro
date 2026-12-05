package model

import "time"

// GeneralOutboundOrder 通用资产出库/领用单
type GeneralOutboundOrder struct {
	ID                    int64                      `gorm:"primaryKey" json:"id"`
	OrderNo               string                     `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status                string                     `gorm:"size:20;not null;index" json:"status"`
	ApplicantID           int64                      `gorm:"index" json:"applicant_id"`
	Applicant             *User                      `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	TargetUserID          *int64                     `gorm:"index" json:"target_user_id"`
	TargetDepartmentID    *int64                     `gorm:"index" json:"target_department_id"`
	TargetType            string                     `gorm:"size:24;index" json:"target_type"`
	TargetStorageLocation string                     `gorm:"size:100;index" json:"target_storage_location"`
	TargetITAssetID       *int64                     `gorm:"index" json:"target_it_asset_id"`
	WorkflowID            string                     `gorm:"size:32;index" json:"workflow_id"`
	Items                 []GeneralOutboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark                string                     `gorm:"size:500" json:"remark"`
	CreatedAt             time.Time                  `json:"created_at"`
	UpdatedAt             time.Time                  `json:"updated_at"`
}

func (GeneralOutboundOrder) TableName() string { return "general_outbound_orders" }

// GeneralOutboundOrderItem 通用资产出库明细
type GeneralOutboundOrderItem struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	OrderID          int64     `gorm:"index;not null" json:"order_id"`
	ItemID           int64     `gorm:"index;not null" json:"item_id"`
	ItemName         string    `gorm:"size:100" json:"item_name"`
	Quantity         int       `gorm:"not null" json:"quantity"`
	ApprovedQuantity int       `gorm:"default:0" json:"approved_quantity"`
	BatchIDs         Int64List `gorm:"type:text" json:"batch_ids"`
	UnitIDs          Int64List `gorm:"type:text" json:"unit_ids"`
	Remark           string    `gorm:"size:255" json:"remark"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (GeneralOutboundOrderItem) TableName() string { return "general_outbound_order_items" }
