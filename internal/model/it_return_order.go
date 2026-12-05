package model

import "time"

// ITReturnOrder IT 设备归还单
type ITReturnOrder struct {
	ID              int64               `gorm:"primaryKey" json:"id"`
	OrderNo         string              `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status          string              `gorm:"size:20;not null;index" json:"status"`
	ReturnerID      int64               `gorm:"index" json:"returner_id"`
	Returner        *User               `gorm:"foreignKey:ReturnerID" json:"returner,omitempty"`
	HandlerID       *int64              `gorm:"index" json:"handler_id"`
	Handler         *User               `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	ReturnReason    string              `gorm:"size:500" json:"return_reason"`
	ConditionReport string              `gorm:"type:text" json:"condition_report"`
	WorkflowID      string              `gorm:"size:32;index" json:"workflow_id"`
	Items           []ITReturnOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark          string              `gorm:"size:500" json:"remark"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

func (ITReturnOrder) TableName() string { return "it_return_orders" }

// ITReturnOrderItem IT 设备归还明细
type ITReturnOrderItem struct {
	ID         int64      `gorm:"primaryKey" json:"id"`
	OrderID    int64      `gorm:"index;not null" json:"order_id"`
	AssetID    int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo    string     `gorm:"size:50" json:"asset_no"`
	Name       string     `gorm:"size:100" json:"name"`
	ReturnDate *time.Time `json:"return_date"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (ITReturnOrderItem) TableName() string { return "it_return_order_items" }
