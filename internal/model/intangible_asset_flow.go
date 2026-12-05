package model

import "time"

type IntangibleAssetFlow struct {
	ID                  int64     `gorm:"primaryKey" json:"id"`
	AssetID             int64     `gorm:"index;not null" json:"asset_id"`
	FlowType            string    `gorm:"size:20;not null;index" json:"flow_type"`
	OrderID             *int64    `gorm:"index" json:"order_id"`
	WorkflowID          string    `gorm:"size:32;index" json:"workflow_id"`
	PostingKey          *string   `gorm:"size:80" json:"posting_key,omitempty"`
	FromUserID          *int64    `gorm:"index" json:"from_user_id"`
	ToUserID            *int64    `gorm:"index" json:"to_user_id"`
	FromDeptID          *int64    `gorm:"index" json:"from_dept_id"`
	ToDeptID            *int64    `gorm:"index" json:"to_dept_id"`
	FromStorageLocation string    `gorm:"size:200" json:"from_storage_location"`
	ToStorageLocation   string    `gorm:"size:200" json:"to_storage_location"`
	Quantity            int       `gorm:"not null;default:0" json:"quantity"`
	OperatorID          int64     `gorm:"index;not null" json:"operator_id"`
	Reason              string    `gorm:"size:500" json:"reason"`
	Remark              string    `gorm:"type:text" json:"remark"`
	CreatedAt           time.Time `json:"created_at"`
}

func (IntangibleAssetFlow) TableName() string { return "intangible_asset_flows" }
