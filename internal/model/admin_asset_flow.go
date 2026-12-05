package model

import "time"

type AdminAssetFlow struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	AssetID    int64     `gorm:"index;not null" json:"asset_id"`
	FlowType   string    `gorm:"size:20;not null;index" json:"flow_type"`
	OrderID    *int64    `gorm:"index" json:"order_id"`
	FromUserID *int64    `gorm:"index" json:"from_user_id"`
	ToUserID   *int64    `gorm:"index" json:"to_user_id"`
	FromDeptID *int64    `gorm:"index" json:"from_dept_id"`
	ToDeptID   *int64    `gorm:"index" json:"to_dept_id"`
	OperatorID int64     `gorm:"index;not null" json:"operator_id"`
	Reason     string    `gorm:"size:500" json:"reason"`
	Remark     string    `gorm:"type:text" json:"remark"`
	CreatedAt  time.Time `json:"created_at"`
}

func (AdminAssetFlow) TableName() string { return "admin_asset_flows" }
