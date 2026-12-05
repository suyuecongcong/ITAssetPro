package model

import "time"

const (
	GeneralOrderTypeApply  = "apply"
	GeneralOrderTypeReturn = "return"
	GeneralOrderTypeAssign = "assign"
	GeneralOrderTypeAdjust = "adjust"
)

const (
	GeneralOrderStatusPending   = "pending"
	GeneralOrderStatusApproved  = "approved"
	GeneralOrderStatusRejected  = "rejected"
	GeneralOrderStatusCompleted = "completed"
	GeneralOrderStatusCanceled  = "canceled"
)

const (
	GeneralFlowTypePurchaseIn = "purchase_in"
	GeneralFlowTypeIssue      = "issue"
	GeneralFlowTypeReturn     = "return"
	GeneralFlowTypeAdjust     = "adjust"
	GeneralFlowTypeRepair     = "repair"
	GeneralFlowTypeScrap      = "scrap"
	GeneralFlowTypeMissing    = "missing"
	GeneralFlowTypeKeepBound  = "keep_bound"
)

// GeneralItem 通用资产基础信息
// Table: general_items
// ID 使用自增
// 不包含仓库/位置
// 通过分类(AssetCategory)区分固定/通用
// 具体库存见 GeneralStock
//
// lint ignore for field naming consistency
//
//nolint:revive
type GeneralItem struct {
	ID           int64          `gorm:"primaryKey" json:"id,string"`
	DepartmentID *int64         `gorm:"index" json:"department_id,string,omitempty"`
	Category     string         `gorm:"size:50;not null;index" json:"category"`
	Name         string         `gorm:"size:100;not null" json:"name"`
	Brand        string         `gorm:"size:100" json:"brand"`
	Model        string         `gorm:"size:100" json:"model"`
	Unit         string         `gorm:"size:20" json:"unit"`
	Attributes   JSONAttributes `gorm:"type:text" json:"attributes"`
	Description  string         `gorm:"size:255" json:"description"`
	Enabled      bool           `gorm:"default:true" json:"enabled"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

func (GeneralItem) TableName() string {
	return "general_items"
}

// GeneralStock 通用资产库存
// Table: general_stocks
// stock_quantity: 当前库存
// safety_stock: 警戒库存(仅提示)
type GeneralStock struct {
	ID            int64        `gorm:"primaryKey" json:"id,string"`
	ItemID        int64        `gorm:"index;not null" json:"item_id,string"`
	Item          *GeneralItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	StockQuantity int          `gorm:"default:0" json:"stock_quantity"`
	SafetyStock   int          `gorm:"default:0" json:"safety_stock"`
	UpdatedAt     time.Time    `json:"updated_at"`
	CreatedAt     time.Time    `json:"created_at"`
}

func (GeneralStock) TableName() string {
	return "general_stocks"
}

// GeneralOrder 通用资产领用/退回申请单
// Table: general_orders
// WorkflowInstance 通过 WorkflowID 关联审批流程
type GeneralOrder struct {
	ID          int64              `gorm:"primaryKey" json:"id,string"`
	OrderNo     string             `gorm:"size:32;uniqueIndex" json:"order_no"`
	OrderType   string             `gorm:"size:20;index" json:"order_type"`
	Status      string             `gorm:"size:20;index" json:"status"`
	ApplicantID int64              `gorm:"index" json:"applicant_id,string"`
	Applicant   *User              `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	Items       []GeneralOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	WorkflowID  string             `gorm:"size:32;index" json:"workflow_id"`
	Remark      string             `gorm:"size:255" json:"remark"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

func (GeneralOrder) TableName() string {
	return "general_orders"
}

// GeneralOrderItem 申请单明细
// Table: general_order_items
// quantity: 申请数量
// approved_quantity: 审批通过数量(可小于申请数量)
type GeneralOrderItem struct {
	ID               int64        `gorm:"primaryKey" json:"id,string"`
	OrderID          int64        `gorm:"index;not null" json:"order_id,string"`
	ItemID           int64        `gorm:"index;not null" json:"item_id,string"`
	Item             *GeneralItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	Quantity         int          `gorm:"default:0" json:"quantity"`
	ApprovedQuantity int          `gorm:"default:0" json:"approved_quantity"`
	Remark           string       `gorm:"size:255" json:"remark"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}

func (GeneralOrderItem) TableName() string {
	return "general_order_items"
}

// GeneralFlow 通用资产库存流水
// Table: general_stock_flows
type GeneralFlow struct {
	ID         int64        `gorm:"primaryKey" json:"id,string"`
	PostingKey *string      `gorm:"size:64;index:idx_general_flow_posting,unique,priority:1" json:"posting_key,omitempty"`
	ItemID     int64        `gorm:"index;not null;index:idx_general_flow_posting,unique,priority:2" json:"item_id,string"`
	Item       *GeneralItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	OrderID    *int64       `gorm:"index" json:"order_id,string,omitempty"`
	UserID     *int64       `gorm:"index" json:"user_id,string,omitempty"`
	User       *User        `gorm:"foreignKey:UserID" json:"user,omitempty"`
	FlowType   string       `gorm:"size:20;index;index:idx_general_flow_posting,unique,priority:3" json:"flow_type"`
	Quantity   int          `gorm:"default:0" json:"quantity"`
	OperatorID int64        `gorm:"index" json:"operator_id,string"`
	Remark     string       `gorm:"size:255" json:"remark"`
	CreatedAt  time.Time    `json:"created_at"`
}

func (GeneralFlow) TableName() string {
	return "general_stock_flows"
}
