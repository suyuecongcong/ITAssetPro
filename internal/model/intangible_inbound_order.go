package model

import "time"

type IntangibleInboundOrder struct {
	ID          int64                        `gorm:"primaryKey" json:"id"`
	OrderNo     string                       `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string                       `gorm:"size:20;not null;index" json:"status"`
	InitiatorID int64                        `gorm:"index" json:"initiator_id"`
	WorkflowID  string                       `gorm:"size:32;index" json:"workflow_id"`
	Items       []IntangibleInboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string                       `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time                    `json:"created_at"`
	UpdatedAt   time.Time                    `json:"updated_at"`
}

func (IntangibleInboundOrder) TableName() string { return "intangible_inbound_orders" }

type IntangibleInboundOrderItem struct {
	ID             int64      `gorm:"primaryKey" json:"id"`
	OrderID        int64      `gorm:"index;not null" json:"order_id"`
	AssetID        int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo        string     `gorm:"size:50" json:"asset_no"`
	Name           string     `gorm:"size:100" json:"name"`
	LicenseKey     string     `gorm:"size:255" json:"license_key"`
	RegistrationNo string     `gorm:"size:100" json:"registration_no"`
	ExpiryDate     *time.Time `json:"expiry_date"`
	PurchasePrice  float64    `gorm:"type:decimal(12,2)" json:"purchase_price"`
	SupplierID     *int64     `gorm:"index" json:"supplier_id"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (IntangibleInboundOrderItem) TableName() string { return "intangible_inbound_order_items" }
