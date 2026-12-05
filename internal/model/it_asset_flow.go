package model

import "time"

// ITAssetFlow IT 设备资产流水/变更记录
type ITAssetFlow struct {
	ID             int64       `gorm:"primaryKey" json:"id"`
	AssetID        int64       `gorm:"index;not null" json:"asset_id"`
	Asset          *ITAsset    `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	FlowType       string      `gorm:"size:20;not null;index" json:"flow_type"`
	OrderID        *int64      `gorm:"index" json:"order_id"`
	FromUserID     *int64      `gorm:"index" json:"from_user_id"`
	FromUser       *User       `gorm:"foreignKey:FromUserID" json:"from_user,omitempty"`
	ToUserID       *int64      `gorm:"index" json:"to_user_id"`
	ToUser         *User       `gorm:"foreignKey:ToUserID" json:"to_user,omitempty"`
	FromDeptID     *int64      `gorm:"index" json:"from_dept_id"`
	FromDept       *Department `gorm:"foreignKey:FromDeptID" json:"from_dept,omitempty"`
	ToDeptID       *int64      `gorm:"index" json:"to_dept_id"`
	ToDept         *Department `gorm:"foreignKey:ToDeptID" json:"to_dept,omitempty"`
	OperatorID     int64       `gorm:"index;not null" json:"operator_id"`
	Operator       *User       `gorm:"foreignKey:OperatorID" json:"operator,omitempty"`
	Reason         string      `gorm:"size:500" json:"reason"`
	Remark         string      `gorm:"type:text" json:"remark"`
	SnapshotBefore string      `gorm:"type:text" json:"snapshot_before"`
	SnapshotAfter  string      `gorm:"type:text" json:"snapshot_after"`
	CreatedAt      time.Time   `json:"created_at"`
}

func (ITAssetFlow) TableName() string { return "it_asset_flows" }

func (f *ITAssetFlow) GetFlowTypeName() string {
	names := map[string]string{
		ITFlowTypeInbound:  "入库",
		ITFlowTypeOutbound: "出库",
		ITFlowTypeReturn:   "归还",
		ITFlowTypeRepair:   "维修",
		ITFlowTypeScrap:    "报废",
		ITFlowTypeTransfer: "调拨",
		ITFlowTypeUpdate:   "信息更新",
	}
	if name, ok := names[f.FlowType]; ok {
		return name
	}
	return f.FlowType
}
