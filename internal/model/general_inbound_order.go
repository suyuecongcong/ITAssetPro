package model

import "time"

// GeneralInboundOrder 通用资产入库单
type GeneralInboundOrder struct {
	ID          int64                     `gorm:"primaryKey" json:"id"`
	OrderNo     string                    `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string                    `gorm:"size:20;not null;index" json:"status"`
	InitiatorID int64                     `gorm:"index" json:"initiator_id"`
	Initiator   *User                     `gorm:"foreignKey:InitiatorID" json:"initiator,omitempty"`
	WorkflowID  string                    `gorm:"size:32;index" json:"workflow_id"`
	Items       []GeneralInboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string                    `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time                 `json:"created_at"`
	UpdatedAt   time.Time                 `json:"updated_at"`
}

func (GeneralInboundOrder) TableName() string { return "general_inbound_orders" }

// GeneralInboundOrderItem 通用资产入库明细
type GeneralInboundOrderItem struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	OrderID      int64      `gorm:"index;not null" json:"order_id"`
	ItemID       int64      `gorm:"index;not null" json:"item_id"`
	ItemName     string     `gorm:"size:100" json:"item_name"`
	Quantity     int        `gorm:"not null" json:"quantity"`
	UnitPrice    float64    `gorm:"type:decimal(12,2)" json:"unit_price"`
	SupplierID   *int64     `gorm:"index" json:"supplier_id"`
	PurchaseDate *time.Time `json:"purchase_date"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (GeneralInboundOrderItem) TableName() string { return "general_inbound_order_items" }
