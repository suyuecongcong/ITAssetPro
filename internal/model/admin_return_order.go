package model

import "time"

type AdminReturnOrder struct {
	ID              int64                  `gorm:"primaryKey" json:"id"`
	OrderNo         string                 `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status          string                 `gorm:"size:20;not null;index" json:"status"`
	ReturnerID      int64                  `gorm:"index" json:"returner_id"`
	HandlerID       *int64                 `gorm:"index" json:"handler_id"`
	ConditionReport string                 `gorm:"type:text" json:"condition_report"`
	WorkflowID      string                 `gorm:"size:32;index" json:"workflow_id"`
	Items           []AdminReturnOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark          string                 `gorm:"size:500" json:"remark"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

func (AdminReturnOrder) TableName() string { return "admin_return_orders" }

type AdminReturnOrderItem struct {
	ID              int64     `gorm:"primaryKey" json:"id"`
	OrderID         int64     `gorm:"index;not null" json:"order_id"`
	AssetID         int64     `gorm:"index;not null" json:"asset_id"`
	AssetNo         string    `gorm:"size:50" json:"asset_no"`
	Name            string    `gorm:"size:100" json:"name"`
	Disposition     string    `gorm:"size:20;not null;default:restock" json:"disposition"`
	ConditionReport string    `gorm:"size:500" json:"condition_report"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (AdminReturnOrderItem) TableName() string { return "admin_return_order_items" }
