package model

import "time"

// --- 耗材入库 ---

type AdminConsumableInboundOrder struct {
	ID          int64                             `gorm:"primaryKey" json:"id"`
	OrderNo     string                            `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string                            `gorm:"size:20;not null;index" json:"status"`
	InitiatorID int64                             `gorm:"index" json:"initiator_id"`
	WorkflowID  string                            `gorm:"size:32;index" json:"workflow_id"`
	Items       []AdminConsumableInboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string                            `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time                         `json:"created_at"`
	UpdatedAt   time.Time                         `json:"updated_at"`
}

func (AdminConsumableInboundOrder) TableName() string { return "admin_consumable_inbound_orders" }

type AdminConsumableInboundOrderItem struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	OrderID   int64     `gorm:"index;not null" json:"order_id"`
	ItemID    int64     `gorm:"index;not null" json:"item_id"`
	ItemName  string    `gorm:"size:100" json:"item_name"`
	Quantity  int       `gorm:"not null" json:"quantity"`
	UnitPrice float64   `gorm:"type:decimal(12,2)" json:"unit_price"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (AdminConsumableInboundOrderItem) TableName() string {
	return "admin_consumable_inbound_order_items"
}

// --- 耗材出库 ---

type AdminConsumableOutboundOrder struct {
	ID                 int64                              `gorm:"primaryKey" json:"id"`
	OrderNo            string                             `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status             string                             `gorm:"size:20;not null;index" json:"status"`
	ApplicantID        int64                              `gorm:"index" json:"applicant_id"`
	TargetUserID       *int64                             `gorm:"index" json:"target_user_id"`
	TargetDepartmentID *int64                             `gorm:"index" json:"target_department_id"`
	WorkflowID         string                             `gorm:"size:32;index" json:"workflow_id"`
	Items              []AdminConsumableOutboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark             string                             `gorm:"size:500" json:"remark"`
	CreatedAt          time.Time                          `json:"created_at"`
	UpdatedAt          time.Time                          `json:"updated_at"`
}

func (AdminConsumableOutboundOrder) TableName() string { return "admin_consumable_outbound_orders" }

type AdminConsumableOutboundOrderItem struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	OrderID          int64     `gorm:"index;not null" json:"order_id"`
	ItemID           int64     `gorm:"index;not null" json:"item_id"`
	ItemName         string    `gorm:"size:100" json:"item_name"`
	Quantity         int       `gorm:"not null" json:"quantity"`
	ApprovedQuantity int       `gorm:"default:0" json:"approved_quantity"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (AdminConsumableOutboundOrderItem) TableName() string {
	return "admin_consumable_outbound_order_items"
}

// --- 耗材退回 ---

type AdminConsumableReturnOrder struct {
	ID         int64                            `gorm:"primaryKey" json:"id"`
	OrderNo    string                           `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status     string                           `gorm:"size:20;not null;index" json:"status"`
	ReturnerID int64                            `gorm:"index" json:"returner_id"`
	HandlerID  *int64                           `gorm:"index" json:"handler_id"`
	WorkflowID string                           `gorm:"size:32;index" json:"workflow_id"`
	Items      []AdminConsumableReturnOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark     string                           `gorm:"size:500" json:"remark"`
	CreatedAt  time.Time                        `json:"created_at"`
	UpdatedAt  time.Time                        `json:"updated_at"`
}

func (AdminConsumableReturnOrder) TableName() string { return "admin_consumable_return_orders" }

type AdminConsumableReturnOrderItem struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	OrderID          int64     `gorm:"index;not null" json:"order_id"`
	ItemID           int64     `gorm:"index;not null" json:"item_id"`
	ItemName         string    `gorm:"size:100" json:"item_name"`
	Quantity         int       `gorm:"not null" json:"quantity"`
	AcceptedQuantity int       `gorm:"not null;default:0" json:"accepted_quantity"`
	MissingQuantity  int       `gorm:"not null;default:0" json:"missing_quantity"`
	Disposition      string    `gorm:"size:20;not null;default:restock" json:"disposition"`
	ConditionReport  string    `gorm:"size:500" json:"condition_report"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (AdminConsumableReturnOrderItem) TableName() string {
	return "admin_consumable_return_order_items"
}

// --- 耗材流水 ---

type AdminConsumableFlow struct {
	ID         int64     `gorm:"primaryKey" json:"id"`
	ItemID     int64     `gorm:"index;not null" json:"item_id"`
	FlowType   string    `gorm:"size:20;not null;index" json:"flow_type"`
	OrderID    *int64    `gorm:"index" json:"order_id"`
	UserID     *int64    `gorm:"index" json:"user_id"`
	OperatorID int64     `gorm:"index;not null" json:"operator_id"`
	Quantity   int       `gorm:"default:0" json:"quantity"`
	Remark     string    `gorm:"size:255" json:"remark"`
	CreatedAt  time.Time `json:"created_at"`
}

func (AdminConsumableFlow) TableName() string { return "admin_consumable_flows" }
