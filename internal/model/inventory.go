package model

import "time"

// InventoryPlanStatus plan status enum
const (
	InventoryPlanStatusDraft     = "draft"
	InventoryPlanStatusRunning   = "running"
	InventoryPlanStatusCompleted = "completed"
	InventoryPlanStatusCancelled = "cancelled"
)

// InventoryTaskStatus task status enum
const (
	InventoryTaskStatusPending   = "pending"
	InventoryTaskStatusCompleted = "completed"
	InventoryTaskStatusExpired   = "expired"
)

// InventoryPlan 盘点计划
type InventoryPlan struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
	DueDate     time.Time `json:"due_date"`
	Status      string    `gorm:"size:20;default:draft" json:"status"`
	CreatedByID int64     `gorm:"not null" json:"created_by_id"`
	CreatedBy   *User     `gorm:"foreignKey:CreatedByID" json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// InventoryTask 盘点任务
type InventoryTask struct {
	ID         int64  `gorm:"primaryKey" json:"id"`
	PlanID     int64  `gorm:"index;not null" json:"plan_id"`
	AssetType  string `gorm:"size:20;default:it" json:"asset_type"`
	Plan       *InventoryPlan
	AssetID    int64             `gorm:"index;not null" json:"asset_id"`
	Asset      *ITAsset          `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	AssigneeID int64             `gorm:"index;not null" json:"assignee_id"`
	Assignee   *User             `gorm:"foreignKey:AssigneeID" json:"assignee,omitempty"`
	WorkflowID string            `gorm:"size:32;index" json:"workflow_id"`
	Workflow   *WorkflowInstance `gorm:"foreignKey:WorkflowID;references:ID" json:"workflow,omitempty"`
	Status     string            `gorm:"size:20;default:pending" json:"status"`
	CheckedAt  *time.Time
	Remark     string    `gorm:"size:255" json:"remark"`
	DueDate    time.Time `json:"due_date"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// InventoryRecordResult 枚举
const (
	InventoryRecordResultMatched  = "matched"  // 盘点正常
	InventoryRecordResultMissing  = "missing"  // 资产缺失
	InventoryRecordResultMismatch = "mismatch" // 信息不符/异常
)

// InventoryRecord 盘点记录
type InventoryRecord struct {
	ID                int64          `gorm:"primaryKey" json:"id"`
	TaskID            *int64         `gorm:"index" json:"task_id"`
	AssetType         string         `gorm:"size:20;default:it" json:"asset_type"`
	Task              *InventoryTask `gorm:"foreignKey:TaskID" json:"task,omitempty"`
	AssetID           int64          `gorm:"index;not null" json:"asset_id"`
	Asset             *ITAsset       `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	UserID            int64          `gorm:"index;not null" json:"user_id"`
	User              *User          `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Result            string         `gorm:"size:20;not null" json:"result"`
	Message           string         `gorm:"size:255" json:"message"`
	LabelPhotoPath    string         `gorm:"size:255" json:"label_photo_path"`
	SerialPhotoPath   string         `gorm:"size:255" json:"serial_photo_path"`
	OverviewPhotoPath string         `gorm:"size:255" json:"overview_photo_path"`
	ClientIP          string         `gorm:"size:45" json:"client_ip"`
	CreatedAt         time.Time      `json:"created_at"`
}
