package model

import "time"

// GeneralAssetFlow 通用资产库存流水
type GeneralAssetFlow struct {
	ID         int64        `gorm:"primaryKey" json:"id"`
	ItemID     int64        `gorm:"index;not null" json:"item_id"`
	Item       *GeneralItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	FlowType   string       `gorm:"size:20;not null;index" json:"flow_type"`
	OrderID    *int64       `gorm:"index" json:"order_id"`
	UserID     *int64       `gorm:"index" json:"user_id"`
	User       *User        `gorm:"foreignKey:UserID" json:"user,omitempty"`
	OperatorID int64        `gorm:"index;not null" json:"operator_id"`
	Quantity   int          `gorm:"default:0" json:"quantity"`
	Remark     string       `gorm:"size:255" json:"remark"`
	CreatedAt  time.Time    `json:"created_at"`
}

func (GeneralAssetFlow) TableName() string { return "general_asset_flows" }
