package model

import "time"

// GeneralReturnOrder 通用资产退回单
type GeneralReturnOrder struct {
	ID         int64                    `gorm:"primaryKey" json:"id"`
	OrderNo    string                   `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status     string                   `gorm:"size:20;not null;index" json:"status"`
	ReturnerID int64                    `gorm:"index" json:"returner_id"`
	Returner   *User                    `gorm:"foreignKey:ReturnerID" json:"returner,omitempty"`
	HandlerID  *int64                   `gorm:"index" json:"handler_id"`
	Handler    *User                    `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	WorkflowID string                   `gorm:"size:32;index" json:"workflow_id"`
	Items      []GeneralReturnOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark     string                   `gorm:"size:500" json:"remark"`
	CreatedAt  time.Time                `json:"created_at"`
	UpdatedAt  time.Time                `json:"updated_at"`
}

func (GeneralReturnOrder) TableName() string { return "general_return_orders" }

// GeneralReturnOrderItem 通用资产退回明细
type GeneralReturnOrderItem struct {
	ID                    int64      `gorm:"primaryKey" json:"id"`
	OrderID               int64      `gorm:"index;not null" json:"order_id"`
	ItemID                int64      `gorm:"index;not null" json:"item_id"`
	ItemName              string     `gorm:"size:100" json:"item_name"`
	BatchID               *int64     `gorm:"index" json:"batch_id,string,omitempty"`
	UnitID                *int64     `gorm:"index" json:"unit_id,string,omitempty"`
	AllocationID          *int64     `gorm:"index" json:"allocation_id,string,omitempty"`
	Quantity              int        `gorm:"not null" json:"quantity"`
	AcceptedQuantity      int        `gorm:"default:0" json:"accepted_quantity"`
	MissingQuantity       int        `gorm:"default:0" json:"missing_quantity"`
	Disposition           string     `gorm:"size:24;index" json:"disposition"`
	ConditionReport       string     `gorm:"size:500" json:"condition_report"`
	InspectionPhotos      StringList `gorm:"type:text" json:"inspection_photos"`
	TargetStorageLocation string     `gorm:"size:100" json:"target_storage_location"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

func (GeneralReturnOrderItem) TableName() string { return "general_return_order_items" }
