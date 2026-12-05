package model

import (
	"strings"
	"time"
)

// 流转类型常量
const (
	FlowTypePurchase      = "purchase"       // 采购入库
	FlowTypeAllocate      = "allocate"       // 分配领用
	FlowTypeAccept        = "accept"         // 确认领用
	FlowTypeReject        = "reject"         // 拒绝领用
	FlowTypeReturn        = "return"         // 归还
	FlowTypeReturnConfirm = "return_confirm" // 确认归还
	FlowTypeUpdate        = "update"
	FlowTypeRepair        = "repair"        // 维修
	FlowTypeScrap         = "scrap"         // 报废
	FlowTypeTransfer      = "transfer"      // 调拨
	FlowTypeAcceptReject  = "accept_reject" // 确认领用驳回
)

// AssetFlow 资产流转记录
type AssetFlow struct {
	ID         int64       `gorm:"primaryKey" json:"id"`
	AssetID    int64       `gorm:"index;not null" json:"asset_id"`
	Asset      *Asset      `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	FlowType   string      `gorm:"size:20;not null" json:"flow_type"`
	FromUserID *int64      `gorm:"index" json:"from_user_id"`
	FromUser   *User       `gorm:"foreignKey:FromUserID" json:"from_user,omitempty"`
	ToUserID   *int64      `gorm:"index" json:"to_user_id"`
	ToUser     *User       `gorm:"foreignKey:ToUserID" json:"to_user,omitempty"`
	FromDeptID *int64      `gorm:"index" json:"from_dept_id"`
	FromDept   *Department `gorm:"foreignKey:FromDeptID" json:"from_dept,omitempty"`
	ToDeptID   *int64      `gorm:"index" json:"to_dept_id"`
	ToDept     *Department `gorm:"foreignKey:ToDeptID" json:"to_dept,omitempty"`
	OperatorID int64       `gorm:"index;not null" json:"operator_id"`
	Operator   *User       `gorm:"foreignKey:OperatorID" json:"operator,omitempty"`
	Reason     string      `gorm:"size:500" json:"reason"`
	Remark     string      `gorm:"type:text" json:"remark"`
	CreatedAt  time.Time   `json:"created_at"`
}

// TableName 指定表名
func (AssetFlow) TableName() string {
	return "asset_flows"
}

// GetFlowTypeName 获取流转类型中文名
func (f *AssetFlow) GetFlowTypeName() string {
	names := map[string]string{
		FlowTypePurchase:      "采购入库",
		FlowTypeAllocate:      "分配领用",
		FlowTypeAccept:        "确认领用",
		FlowTypeReject:        "拒绝领用",
		FlowTypeReturn:        "归还",
		FlowTypeReturnConfirm: "确认归还",
		FlowTypeUpdate:        "信息更新",
		FlowTypeRepair:        "维修",
		FlowTypeScrap:         "报废",
		FlowTypeTransfer:      "调拨",
	}

	// 兼容历史数据：早期“确认领用/确认归还”记录仍沿用 allocate/return，通过 reason 判断
	if f.FlowType == FlowTypeAllocate && strings.Contains(f.Reason, "确认") {
		return "确认领用"
	}
	if f.FlowType == FlowTypeReturn && strings.Contains(f.Reason, "确认") {
		return "确认归还"
	}

	if name, ok := names[f.FlowType]; ok {
		return name
	}
	return f.FlowType
}
