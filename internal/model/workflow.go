package model

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 业务类型常量
const (
	BusinessTypePurchaseEntry          = "purchase_entry"           // 采购入库
	BusinessTypeAssetReceive           = "asset_receive"            // 资产领用
	BusinessTypeITAssign               = "it_assign"                // IT分配
	BusinessTypeFinanceCard            = "finance_card"             // 财务建卡
	BusinessTypeReturn                 = "return"                   // 归还
	BusinessTypeNewPurchase            = "new_purchase"             // 新购
	BusinessTypeRepair                 = "repair"                   // 维修
	BusinessTypeScrap                  = "scrap"                    // 报废
	BusinessTypeInventory              = "inventory"                // 盘点
	BusinessTypeTransfer               = "transfer"                 // 转移
	BusinessTypeWarrantyExpiring       = "warranty_expiring"        // 质保到期
	BusinessTypeGeneralApply           = "general_apply"            // 通用资产领用
	BusinessTypeGeneralReturn          = "general_return"           // 通用资产退回
	BusinessTypeGeneralAssign          = "general_assign"           // 通用资产分配
	BusinessTypeGeneralScrap           = "general_scrap"            // 通用资产报废
	BusinessTypePurchaseEntryGeneral   = "purchase_entry_general"   // 通用资产采购入库
	BusinessTypeAdminInbound           = "admin_inbound"            // 行政资产入库
	BusinessTypeAdminInboundLowValue   = "admin_inbound_low_value"  // 行政低值资产入库（1000 ≤ 单价 < 4000，不流转财务）
	BusinessTypePurchaseEntryLowValue  = "purchase_entry_low_value" // IT/研发低值资产入库（1000 ≤ 单价 < 4000，不流转财务）
	BusinessTypeAssetStatusChange      = "asset_status_change"      // 区域资产状态变更（维修/报废寄回总部）
	BusinessTypeAdminCheckout          = "admin_checkout"           // 行政资产下发
	BusinessTypeAdminScrap             = "admin_scrap"              // 行政资产报废
	BusinessTypeAdminReturn            = "admin_return"             // 行政资产归还
	BusinessTypeAdminRepair            = "admin_repair"             // 行政资产维修
	BusinessTypeAdminConsumableApply   = "admin_consumable_apply"   // 行政耗材领用
	BusinessTypeAdminConsumableScrap   = "admin_consumable_scrap"   // 行政耗材报废
	BusinessTypeAdminConsumableInbound = "admin_consumable_inbound" // 行政耗材采购入库
	BusinessTypeAdminConsumableReturn  = "admin_consumable_return"  // 行政耗材退回验收
	BusinessTypeIntangibleInbound      = "intangible_inbound"       // 无形资产入库
	BusinessTypeIntangibleAssign       = "intangible_assign"        // 无形资产授权
	BusinessTypeIntangibleReturn       = "intangible_return"        // 无形资产回收
	BusinessTypeIntangibleScrap        = "intangible_scrap"         // 无形资产注销
)

// 工作流状态常量
const (
	WorkflowStatusPending   = "pending"   // 进行中
	WorkflowStatusApproved  = "approved"  // 已通过
	WorkflowStatusRejected  = "rejected"  // 已拒绝
	WorkflowStatusCompleted = "completed" // 已完成
)

// 步骤操作常量
const (
	StepActionApprove  = "approve"  // 通过
	StepActionReject   = "reject"   // 拒绝
	StepActionWithdraw = "withdraw" // 撤回
	StepActionDelegate = "delegate" // 转办
)

// FormData 表单数据（JSON字段）
type FormData map[string]interface{}

// InitiatorName 返回发起人姓名（若存在）
func (w *WorkflowInstance) InitiatorName() string {
	if w == nil {
		return ""
	}
	if w.Initiator != nil {
		if w.Initiator.RealName != "" {
			return w.Initiator.RealName
		}
		if w.Initiator.Username != "" {
			return w.Initiator.Username
		}
	}
	return "-"
}

// Value 实现 driver.Valuer 接口
func (f FormData) Value() (driver.Value, error) {
	return json.Marshal(f)
}

// Scan 实现 sql.Scanner 接口
func (f *FormData) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	data, ok := value.([]byte)
	if !ok {
		str, ok := value.(string)
		if !ok {
			return nil
		}
		data = []byte(str)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(f)
}

// WorkflowInstance 工作流实例
type WorkflowInstance struct {
	ID           string         `gorm:"primaryKey;size:32" json:"id"`
	BusinessType string         `gorm:"size:32;not null;index" json:"business_type"`
	AssetType    string         `gorm:"size:20;index;default:it" json:"asset_type"`
	BusinessID   int64          `gorm:"index" json:"business_id,string,omitempty"`
	BatchID      string         `gorm:"size:32;index" json:"batch_id,omitempty"` // 同一次采购提交的批次ID
	CurrentStep  int            `gorm:"default:1" json:"current_step"`
	CurrentRole  string         `gorm:"size:20;index" json:"current_role"`
	TotalSteps   int            `gorm:"default:4" json:"total_steps"`
	Status       string         `gorm:"size:20;default:pending" json:"status"`
	InitiatorID  int64          `gorm:"index" json:"initiator_id,string"`
	Initiator    *User          `gorm:"foreignKey:InitiatorID" json:"initiator,omitempty"`
	FormData     FormData       `gorm:"type:text" json:"form_data"`
	Steps        []WorkflowStep `gorm:"foreignKey:InstanceID" json:"steps,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName 指定表名
func (WorkflowInstance) TableName() string {
	return "workflow_instances"
}

// DisplayNo 返回用于展示的流程编号
func (w *WorkflowInstance) DisplayNo() string {
	if w == nil {
		return ""
	}
	return strings.TrimSpace(w.ID)
}

// GetStatusName 获取状态中文名
func (w *WorkflowInstance) GetStatusName() string {
	names := map[string]string{
		WorkflowStatusPending:   "进行中",
		WorkflowStatusApproved:  "已通过",
		WorkflowStatusRejected:  "已拒绝",
		WorkflowStatusCompleted: "已完成",
	}
	if name, ok := names[w.Status]; ok {
		return name
	}
	return w.Status
}

// IsPurchaseEntryBusinessType 是否为 IT 采购入库类业务（含 IT/研发低值入库）
func IsPurchaseEntryBusinessType(businessType string) bool {
	return businessType == BusinessTypePurchaseEntry || businessType == BusinessTypePurchaseEntryLowValue
}

// IsAdminInboundBusinessType 是否为行政资产入库类业务（含行政低值入库）
func IsAdminInboundBusinessType(businessType string) bool {
	return businessType == BusinessTypeAdminInbound || businessType == BusinessTypeAdminInboundLowValue
}

// GetBusinessTypeName 获取业务类型中文名
func (w *WorkflowInstance) GetBusinessTypeName() string {
	names := map[string]string{
		BusinessTypePurchaseEntry:          "采购入库",
		BusinessTypePurchaseEntryLowValue:  "低值资产采购入库",
		BusinessTypeAssetStatusChange:      "资产状态变更",
		BusinessTypeAssetReceive:           "资产领用",
		BusinessTypeITAssign:               "IT分配",
		BusinessTypeFinanceCard:            "财务建卡",
		BusinessTypeReturn:                 "归还",
		BusinessTypeRepair:                 "维修",
		BusinessTypeNewPurchase:            "新购",
		BusinessTypeScrap:                  "报废",
		BusinessTypeInventory:              "资产盘点",
		BusinessTypeTransfer:               "资产转移",
		BusinessTypeWarrantyExpiring:       "质保到期",
		BusinessTypeGeneralApply:           "通用资产领用",
		BusinessTypeGeneralReturn:          "通用资产退回",
		BusinessTypeGeneralAssign:          "通用资产分配",
		BusinessTypeGeneralScrap:           "通用资产报废",
		BusinessTypePurchaseEntryGeneral:   "通用资产采购入库",
		BusinessTypeAdminInbound:           "行政资产入库",
		BusinessTypeAdminInboundLowValue:   "行政低值资产入库",
		BusinessTypeAdminCheckout:          "行政资产下发",
		BusinessTypeAdminScrap:             "行政资产报废",
		BusinessTypeAdminReturn:            "行政资产归还",
		BusinessTypeAdminRepair:            "行政资产维修",
		BusinessTypeAdminConsumableApply:   "行政耗材领用",
		BusinessTypeAdminConsumableScrap:   "行政耗材报废",
		BusinessTypeAdminConsumableInbound: "行政耗材采购入库",
		BusinessTypeAdminConsumableReturn:  "行政耗材退回验收",
		BusinessTypeIntangibleInbound:      "无形资产入库",
		BusinessTypeIntangibleAssign:       "无形资产授权",
		BusinessTypeIntangibleReturn:       "无形资产回收",
		BusinessTypeIntangibleScrap:        "无形资产注销",
	}
	if name, ok := names[w.BusinessType]; ok {
		return name
	}
	return w.BusinessType
}

// GetCurrentStepRole 获取当前步骤需要的角色
func (w *WorkflowInstance) GetCurrentStepRole() string {
	if w == nil {
		return ""
	}
	if w.BusinessType == BusinessTypeIntangibleAssign && w.CurrentStep == 2 {
		if location, ok := w.FormData["target_storage_location"].(string); ok && strings.TrimSpace(location) != "" {
			return RoleAssetAdmin
		}
	}
	role := strings.TrimSpace(GetWorkflowCurrentRoleForAssetType(w.AssetType, w.BusinessType, w.CurrentStep))
	if role == "" {
		role = strings.TrimSpace(w.CurrentRole)
	}
	if role == "" {
		role = strings.TrimSpace(legacyWorkflowRole(w.BusinessType, w.CurrentStep))
	}
	return role
}

func (w *WorkflowInstance) GetCurrentStepRoleWithDB(db *gorm.DB) string {
	if w == nil {
		return ""
	}
	if w.BusinessType == BusinessTypeIntangibleAssign && w.CurrentStep == 2 {
		if location, ok := w.FormData["target_storage_location"].(string); ok && strings.TrimSpace(location) != "" {
			return RoleAssetAdmin
		}
	}
	role := strings.TrimSpace(GetWorkflowCurrentRoleForAssetTypeWithDB(db, w.AssetType, w.BusinessType, w.CurrentStep))
	if role == "" {
		role = strings.TrimSpace(w.CurrentRole)
	}
	if role == "" {
		role = strings.TrimSpace(legacyWorkflowRole(w.BusinessType, w.CurrentStep))
	}
	return role
}

// GetStepRole 获取指定步骤应处理的角色（不依赖当前状态）
func (w *WorkflowInstance) GetStepRole(stepNo int) string {
	if w == nil || stepNo <= 0 {
		return ""
	}
	if w.BusinessType == BusinessTypeIntangibleAssign && stepNo == 2 {
		if location, ok := w.FormData["target_storage_location"].(string); ok && strings.TrimSpace(location) != "" {
			return RoleAssetAdmin
		}
	}
	role := strings.TrimSpace(GetWorkflowCurrentRoleForAssetType(w.AssetType, w.BusinessType, stepNo))
	if role == "" {
		role = strings.TrimSpace(legacyWorkflowRole(w.BusinessType, stepNo))
	}
	return role
}

func (w *WorkflowInstance) GetStepRoleWithDB(db *gorm.DB, stepNo int) string {
	if w == nil || stepNo <= 0 {
		return ""
	}
	if w.BusinessType == BusinessTypeIntangibleAssign && stepNo == 2 {
		if location, ok := w.FormData["target_storage_location"].(string); ok && strings.TrimSpace(location) != "" {
			return RoleAssetAdmin
		}
	}
	role := strings.TrimSpace(GetWorkflowCurrentRoleForAssetTypeWithDB(db, w.AssetType, w.BusinessType, stepNo))
	if role == "" {
		role = strings.TrimSpace(legacyWorkflowRole(w.BusinessType, stepNo))
	}
	return role
}

func (w *WorkflowInstance) GetBusinessName() string {
	if w == nil {
		return ""
	}
	return GetWorkflowBusinessNameForAssetType(w.AssetType, w.BusinessType)
}

func (w *WorkflowInstance) GetStepName(stepNo int) string {
	if w == nil || stepNo <= 0 {
		return ""
	}
	return GetWorkflowStepNameForAssetType(w.AssetType, w.BusinessType, stepNo)
}

func (w *WorkflowInstance) GetCurrentStepName() string {
	if w == nil {
		return ""
	}
	return w.GetStepName(w.CurrentStep)
}

func legacyWorkflowRole(businessType string, step int) string {
	switch businessType {
	case BusinessTypePurchaseEntry:
		switch step {
		case 1:
			return RolePurchase
		case 2:
			return RoleAssetAdmin
		case 3:
			return RoleITEngineer
		case 4:
			return RoleFinance
		}
	case BusinessTypeAssetReceive:
		switch step {
		case 1:
			return RoleITEngineer
		case 2:
			return RoleEmployee
		}
	case BusinessTypeReturn:
		switch step {
		case 1:
			return RoleEmployee
		case 2:
			return RoleITEngineer
		}
	case BusinessTypeRepair, BusinessTypeNewPurchase:
		switch step {
		case 1:
			return RoleEmployee
		case 2:
			return RoleITEngineer
		}
	case BusinessTypeScrap:
		switch step {
		case 1:
			return RoleEmployee
		case 2:
			return RoleITEngineer
		case 3:
			return RoleAssetAdmin
		case 4:
			return RoleFinance
		case 5:
			return RolePurchase
		}
	case BusinessTypeFinanceCard:
		return RoleFinance
	case BusinessTypeITAssign:
		return RoleITEngineer
	case BusinessTypeTransfer:
		switch step {
		case 1:
			return RoleEmployee
		case 2:
			return RoleEmployee
		}
	case BusinessTypeInventory:
		return RoleAssetAdmin
	case BusinessTypeGeneralApply:
		switch step {
		case 1:
			return RoleEmployee
		case 2:
			return RoleITEngineer
		}
	case BusinessTypeGeneralReturn:
		switch step {
		case 1:
			return RoleEmployee
		case 2:
			return RoleITEngineer
		}
	case BusinessTypeGeneralAssign:
		switch step {
		case 1:
			return RoleITEngineer
		case 2:
			return RoleEmployee
		}
	}
	return ""
}

// WorkflowStep 工作流步骤记录
type WorkflowStep struct {
	ID         int64      `gorm:"primaryKey" json:"id,string"`
	InstanceID string     `gorm:"size:32;index;not null" json:"instance_id"`
	StepNo     int        `gorm:"not null" json:"step_no"`
	Role       string     `gorm:"size:20" json:"role"`
	HandlerID  *int64     `gorm:"index" json:"handler_id"`
	Handler    *User      `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	Action     string     `gorm:"size:20" json:"action"`
	Comment    string     `gorm:"type:text" json:"comment"`
	FormData   FormData   `gorm:"type:text" json:"form_data"`
	HandledAt  *time.Time `json:"handled_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// TableName 指定表名
func (WorkflowStep) TableName() string {
	return "workflow_steps"
}

// GetActionName 获取操作中文名
func (s *WorkflowStep) GetActionName() string {
	names := map[string]string{
		StepActionApprove:  "通过",
		StepActionReject:   "拒绝",
		StepActionWithdraw: "撤回",
		StepActionDelegate: "转办",
	}
	if name, ok := names[s.Action]; ok {
		return name
	}
	return s.Action
}

// GetStepName 获取步骤名称
func (s *WorkflowStep) GetStepName() string {
	names := map[int]string{
		1: "采购申请",
		2: "资产接收",
		3: "IT分配",
		4: "采购报销单",
		5: "财务建卡",
	}
	if name, ok := names[s.StepNo]; ok {
		return name
	}
	return ""
}

// GenerateWorkflowID 按时间+序号生成流程ID，格式：YYYYMMDDHHMM8位序号（例如 20251220093100000001）
func GenerateWorkflowID(db *gorm.DB) (string, error) {
	if db == nil {
		db = DB
	}
	prefix := time.Now().Format("200601021504")
	var lastID string
	err := db.
		Table((WorkflowInstance{}).TableName()).
		Select("id").
		Where("id LIKE ?", prefix+"%").
		Order("id DESC").
		Limit(1).
		Scan(&lastID).Error
	seq := 1
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	if lastID != "" && len(lastID) > len(prefix) {
		if n, convErr := strconv.Atoi(lastID[len(prefix):]); convErr == nil && n >= 0 {
			seq = n + 1
		}
	}
	return fmt.Sprintf("%s%08d", prefix, seq), nil
}
