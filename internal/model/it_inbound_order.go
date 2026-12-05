package model

import "time"

// ITInboundOrder IT 设备入库单
type ITInboundOrder struct {
	ID          int64                `gorm:"primaryKey" json:"id"`
	OrderNo     string               `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string               `gorm:"size:20;not null;index" json:"status"`
	Source      string               `gorm:"size:20;not null" json:"source"`
	InitiatorID int64                `gorm:"index" json:"initiator_id"`
	Initiator   *User                `gorm:"foreignKey:InitiatorID" json:"initiator,omitempty"`
	ApproverID  *int64               `gorm:"index" json:"approver_id"`
	Approver    *User                `gorm:"foreignKey:ApproverID" json:"approver,omitempty"`
	WorkflowID  string               `gorm:"size:32;index" json:"workflow_id"`
	Items       []ITInboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string               `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

func (ITInboundOrder) TableName() string { return "it_inbound_orders" }

// ITInboundOrderItem IT 设备入库明细
type ITInboundOrderItem struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	OrderID       int64      `gorm:"index;not null" json:"order_id"`
	AssetID       int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo       string     `gorm:"size:50" json:"asset_no"`
	Name          string     `gorm:"size:100" json:"name"`
	Category      string     `gorm:"size:20" json:"category"`
	SN            string     `gorm:"size:100" json:"sn"`
	PurchasePrice float64    `gorm:"type:decimal(12,2)" json:"purchase_price"`
	SupplierID    *int64     `gorm:"index" json:"supplier_id"`
	ContractNo    string     `gorm:"size:100" json:"contract_no"`
	InboundDate   *time.Time `json:"inbound_date"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (ITInboundOrderItem) TableName() string { return "it_inbound_order_items" }
