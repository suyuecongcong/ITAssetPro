package model

import "time"

type AdminInboundOrder struct {
	ID          int64                   `gorm:"primaryKey" json:"id"`
	OrderNo     string                  `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string                  `gorm:"size:20;not null;index" json:"status"`
	Source      string                  `gorm:"size:20;not null" json:"source"`
	InitiatorID int64                   `gorm:"index" json:"initiator_id"`
	WorkflowID  string                  `gorm:"size:32;index" json:"workflow_id"`
	Items       []AdminInboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string                  `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

func (AdminInboundOrder) TableName() string { return "admin_inbound_orders" }

type AdminInboundOrderItem struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	OrderID       int64      `gorm:"index;not null" json:"order_id"`
	AssetID       int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo       string     `gorm:"size:50" json:"asset_no"`
	Name          string     `gorm:"size:100" json:"name"`
	PurchasePrice float64    `gorm:"type:decimal(12,2)" json:"purchase_price"`
	SupplierID    *int64     `gorm:"index" json:"supplier_id"`
	InboundDate   *time.Time `json:"inbound_date"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (AdminInboundOrderItem) TableName() string { return "admin_inbound_order_items" }
