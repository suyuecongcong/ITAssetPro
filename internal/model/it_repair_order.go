package model

import (
	"time"

	"gorm.io/gorm"
)

// ITRepairOrder IT 设备维修/扩容单（替换原 RepairRequest）
type ITRepairOrder struct {
	ID               int64          `gorm:"primaryKey" json:"id"`
	OrderNo          string         `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status           string         `gorm:"size:20;not null;index" json:"status"`
	AssetID          int64          `gorm:"index;not null" json:"asset_id"`
	Asset            *ITAsset       `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	FaultDescription string         `gorm:"type:text;not null" json:"fault_description"`
	RepairType       string         `gorm:"size:20;not null;default:manual" json:"repair_type"`
	RequestCategory  string         `gorm:"size:20;not null;default:repair" json:"request_category"`
	ApplicantID      int64          `gorm:"index" json:"applicant_id"`
	Applicant        *User          `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	HandlerID        *int64         `gorm:"index" json:"handler_id"`
	Handler          *User          `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	HandleResult     string         `gorm:"type:text" json:"handle_result"`
	RejectReason     string         `gorm:"size:20" json:"reject_reason"`
	UpdateCPU        string         `gorm:"size:100" json:"update_cpu"`
	UpdateMemory     string         `gorm:"size:100" json:"update_memory"`
	UpdateStorage    string         `gorm:"size:100" json:"update_storage"`
	UpdateGPU        string         `gorm:"size:100" json:"update_gpu"`
	UpdateOther      string         `gorm:"type:text" json:"update_other"`
	RepairCost       float64        `gorm:"type:decimal(12,2)" json:"repair_cost"`
	WorkflowID       string         `gorm:"size:32;index" json:"workflow_id"`
	HandledAt        *time.Time     `json:"handled_at"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ITRepairOrder) TableName() string { return "it_repair_orders" }

func (r *ITRepairOrder) GetStatusName() string {
	names := map[string]string{
		ITOrderStatusPending:   "待处理",
		ITOrderStatusApproved:  "处理中",
		ITOrderStatusRejected:  "已拒绝",
		ITOrderStatusCompleted: "已完成",
	}
	if name, ok := names[r.Status]; ok {
		return name
	}
	return r.Status
}

func (r *ITRepairOrder) GetRequestTypeName() string {
	names := map[string]string{
		ITRepairTypeManual: "手动申请",
		ITRepairTypeAuto:   "系统自动",
	}
	if name, ok := names[r.RepairType]; ok {
		return name
	}
	return r.RepairType
}

func (r *ITRepairOrder) GetRequestCategoryName() string {
	names := map[string]string{
		ITRepairCategoryRepair:  "维修",
		ITRepairCategoryUpgrade: "扩容",
	}
	if name, ok := names[r.RequestCategory]; ok {
		return name
	}
	return "维修"
}
