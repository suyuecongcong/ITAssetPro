package model

import (
	"time"

	"gorm.io/gorm"
)

// 维修申请类型
const (
	RepairTypeManual = "manual" // 手动申请
	RepairTypeAuto   = "auto"   // 自动申请（保修到期提醒）
)

// 请求类别（维修或扩容）
const (
	RequestCategoryRepair  = "repair"  // 维修
	RequestCategoryUpgrade = "upgrade" // 扩容
)

// 维修申请状态
const (
	RepairStatusPending   = "pending"   // 待处理
	RepairStatusAccepted  = "accepted"  // 已接受
	RepairStatusRejected  = "rejected"  // 已拒绝
	RepairStatusCompleted = "completed" // 已完成
)

// RepairRequest 维修/扩容申请
type RepairRequest struct {
	ID               int64  `gorm:"primaryKey" json:"id"`
	AssetID          int64  `gorm:"index;not null" json:"asset_id"`
	Asset            *Asset `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	ApplicantID      int64  `gorm:"index;not null" json:"applicant_id"`
	Applicant        *User  `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	FaultDescription string `gorm:"type:text;not null" json:"fault_description"`
	RequestType      string `gorm:"size:20;not null;default:manual" json:"request_type"`
	RequestCategory  string `gorm:"size:20;not null;default:repair" json:"request_category"` // repair/upgrade
	Status           string `gorm:"size:20;not null;default:pending" json:"status"`
	HandlerID        *int64 `gorm:"index" json:"handler_id"`
	Handler          *User  `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	HandleResult     string `gorm:"type:text" json:"handle_result"`
	RejectReason     string `gorm:"size:20" json:"reject_reason"` // no_need(无需维修) / no_value(无维修价值)
	// 扩容/维修更新字段
	UpdateCPU     string         `gorm:"size:100" json:"update_cpu"`     // 更新后的CPU
	UpdateMemory  string         `gorm:"size:100" json:"update_memory"`  // 更新后的内存
	UpdateStorage string         `gorm:"size:100" json:"update_storage"` // 更新后的存储
	UpdateGPU     string         `gorm:"size:100" json:"update_gpu"`     // 更新后的GPU
	UpdateOther   string         `gorm:"type:text" json:"update_other"`  // 其他更新说明
	HandledAt     *time.Time     `json:"handled_at"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName 指定表名
func (RepairRequest) TableName() string {
	return "repair_requests"
}

// GetStatusName 获取状态中文名
func (r *RepairRequest) GetStatusName() string {
	names := map[string]string{
		RepairStatusPending:   "待处理",
		RepairStatusAccepted:  "处理中",
		RepairStatusRejected:  "已拒绝",
		RepairStatusCompleted: "已完成",
	}
	if name, ok := names[r.Status]; ok {
		return name
	}
	return r.Status
}

// GetRequestTypeName 获取申请类型中文名
func (r *RepairRequest) GetRequestTypeName() string {
	names := map[string]string{
		RepairTypeManual: "手动申请",
		RepairTypeAuto:   "系统自动",
	}
	if name, ok := names[r.RequestType]; ok {
		return name
	}
	return r.RequestType
}

// GetRequestCategoryName 获取请求类别中文名
func (r *RepairRequest) GetRequestCategoryName() string {
	names := map[string]string{
		RequestCategoryRepair:  "维修",
		RequestCategoryUpgrade: "扩容",
	}
	if name, ok := names[r.RequestCategory]; ok {
		return name
	}
	return "维修"
}
