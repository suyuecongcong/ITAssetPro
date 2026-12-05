package model

import "time"

type AdminScrapOrder struct {
	ID          int64                 `gorm:"primaryKey" json:"id"`
	OrderNo     string                `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string                `gorm:"size:20;not null;index" json:"status"`
	InitiatorID int64                 `gorm:"index" json:"initiator_id"`
	WorkflowID  string                `gorm:"size:32;index" json:"workflow_id"`
	Items       []AdminScrapOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string                `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

func (AdminScrapOrder) TableName() string { return "admin_scrap_orders" }

type AdminScrapOrderItem struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	OrderID       int64      `gorm:"index;not null" json:"order_id"`
	AssetID       int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo       string     `gorm:"size:50" json:"asset_no"`
	Name          string     `gorm:"size:100" json:"name"`
	ScrapReason   string     `gorm:"size:500" json:"scrap_reason"`
	OriginalValue float64    `gorm:"type:decimal(12,2)" json:"original_value"`
	NetValue      float64    `gorm:"type:decimal(12,2)" json:"net_value"`
	ScrapDate     *time.Time `json:"scrap_date"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (AdminScrapOrderItem) TableName() string { return "admin_scrap_order_items" }
