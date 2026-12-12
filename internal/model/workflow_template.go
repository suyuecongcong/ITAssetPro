package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

type WorkflowTemplateStep struct {
	StepNo int    `json:"step_no"`
	Role   string `json:"role"`
	Name   string `json:"name"`
}

type WorkflowTemplateSteps []WorkflowTemplateStep

func (s WorkflowTemplateSteps) Value() (driver.Value, error) {
	return json.Marshal(s)
}

func (s *WorkflowTemplateSteps) Scan(value interface{}) error {
	if value == nil {
		*s = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		str, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(str)
	}
	var parsed WorkflowTemplateSteps
	if err := json.Unmarshal(bytes, &parsed); err != nil {
		*s = nil
		return nil
	}
	*s = parsed
	return nil
}

type WorkflowTemplate struct {
	ID           int64                 `gorm:"primaryKey" json:"id"`
	AssetType    string                `gorm:"size:20;not null;index:idx_asset_business,unique;default:it" json:"asset_type"`
	BusinessType string                `gorm:"size:32;not null;index:idx_asset_business,unique" json:"business_type"`
	Name         string                `gorm:"size:100;not null" json:"name"`
	Enabled      bool                  `gorm:"default:true" json:"enabled"`
	Steps        WorkflowTemplateSteps `gorm:"type:text" json:"steps"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at"`
	DeletedAt    gorm.DeletedAt        `gorm:"index" json:"-"`
}

func (WorkflowTemplate) TableName() string {
	return "workflow_templates"
}

func NormalizeWorkflowAssetType(assetType string) string {
	assetType = strings.TrimSpace(assetType)
	if assetType == "" {
		return AssetTypeIT
	}
	return assetType
}

func IsWorkflowRole(role string) bool {
	switch strings.TrimSpace(role) {
	case RoleAdmin, RolePurchase, RoleAssetAdmin, RoleITEngineer, RoleFinance, RoleEmployee:
		return true
	default:
		return false
	}
}

func ValidateWorkflowTemplateSteps(steps WorkflowTemplateSteps) error {
	if len(steps) == 0 {
		return errors.New("流程至少需要一个步骤")
	}
	for i, step := range steps {
		expectedStepNo := i + 1
		if step.StepNo != expectedStepNo {
			return fmt.Errorf("步骤编号必须从1开始连续递增，位置%d应为步骤%d", expectedStepNo, expectedStepNo)
		}
		if strings.TrimSpace(step.Name) == "" {
			return fmt.Errorf("步骤%d名称不能为空", expectedStepNo)
		}
		role := strings.TrimSpace(step.Role)
		if role == "" {
			return fmt.Errorf("步骤%d处理角色不能为空", expectedStepNo)
		}
		if !IsWorkflowRole(role) {
			return fmt.Errorf("步骤%d处理角色无效: %s", expectedStepNo, role)
		}
	}
	return nil
}

func ApplyWorkflowTemplateToNewInstance(workflow *WorkflowInstance) error {
	if workflow == nil {
		return errors.New("工作流不能为空")
	}
	assetType := NormalizeWorkflowAssetType(workflow.AssetType)
	tpl, err := GetWorkflowTemplate(assetType, workflow.BusinessType)
	if err != nil {
		return err
	}
	if tpl == nil {
		workflow.AssetType = assetType
		if workflow.CurrentStep <= 0 {
			workflow.CurrentStep = 1
		}
		return nil
	}
	if err := validateWorkflowTemplateUsable(tpl); err != nil {
		return err
	}
	workflow.AssetType = assetType
	workflow.TotalSteps = len(tpl.Steps)
	if workflow.CurrentStep <= 0 {
		workflow.CurrentStep = 1
	}
	if workflow.CurrentStep > workflow.TotalSteps {
		workflow.CurrentStep = workflow.TotalSteps
	}
	for _, step := range tpl.Steps {
		if step.StepNo == workflow.CurrentStep {
			workflow.CurrentRole = strings.TrimSpace(step.Role)
			break
		}
	}
	return nil
}

func EnsureWorkflowTemplateEnabled(assetType, businessType string) error {
	tpl, err := GetWorkflowTemplate(assetType, businessType)
	if err != nil || tpl == nil {
		return err
	}
	return validateWorkflowTemplateUsable(tpl)
}

func SetWorkflowCurrentStep(workflow *WorkflowInstance, step int) {
	SetWorkflowCurrentStepWithDB(DB, workflow, step)
}

func SetWorkflowCurrentStepWithDB(db *gorm.DB, workflow *WorkflowInstance, step int) {
	if workflow == nil {
		return
	}
	if step <= 0 {
		step = 1
	}
	if workflow.TotalSteps > 0 && step > workflow.TotalSteps {
		step = workflow.TotalSteps
	}
	workflow.CurrentStep = step
	role := strings.TrimSpace(workflow.GetStepRoleWithDB(db, step))
	if role == "" {
		role = strings.TrimSpace(workflow.CurrentRole)
	}
	workflow.CurrentRole = role
}

func validateWorkflowTemplateUsable(tpl *WorkflowTemplate) error {
	if tpl == nil {
		return nil
	}
	if !tpl.Enabled {
		name := strings.TrimSpace(tpl.Name)
		if name == "" {
			name = tpl.BusinessType
		}
		return fmt.Errorf("%s已停用，不能发起新流程", name)
	}
	return ValidateWorkflowTemplateSteps(tpl.Steps)
}

type workflowTemplateCacheEntry struct {
	Template *WorkflowTemplate
	Found    bool
}

var (
	workflowTemplateCacheMu sync.RWMutex
	workflowTemplateCache   = map[string]workflowTemplateCacheEntry{}
)

func cloneWorkflowTemplate(tpl *WorkflowTemplate) *WorkflowTemplate {
	if tpl == nil {
		return nil
	}
	cloned := *tpl
	if tpl.Steps != nil {
		cloned.Steps = append(WorkflowTemplateSteps(nil), tpl.Steps...)
	}
	return &cloned
}

func getWorkflowTemplateFromCache(assetType, businessType string) (*WorkflowTemplate, bool) {
	assetType = NormalizeWorkflowAssetType(assetType)
	key := assetType + ":" + businessType
	workflowTemplateCacheMu.RLock()
	entry, ok := workflowTemplateCache[key]
	workflowTemplateCacheMu.RUnlock()
	if !ok {
		return nil, false
	}
	if !entry.Found || entry.Template == nil {
		return nil, true
	}
	return cloneWorkflowTemplate(entry.Template), true
}

func setWorkflowTemplateCache(assetType, businessType string, tpl *WorkflowTemplate) {
	assetType = NormalizeWorkflowAssetType(assetType)
	key := assetType + ":" + businessType
	entry := workflowTemplateCacheEntry{Found: tpl != nil}
	if tpl != nil {
		entry.Template = cloneWorkflowTemplate(tpl)
	}
	workflowTemplateCacheMu.Lock()
	workflowTemplateCache[key] = entry
	workflowTemplateCacheMu.Unlock()
}

// InvalidateWorkflowTemplateCache clears workflow template lookup cache.
// Pass empty businessType to clear all cached entries.
func InvalidateWorkflowTemplateCache(assetType, businessType string) {
	businessType = strings.TrimSpace(businessType)
	assetType = NormalizeWorkflowAssetType(assetType)
	workflowTemplateCacheMu.Lock()
	defer workflowTemplateCacheMu.Unlock()
	if businessType == "" {
		workflowTemplateCache = map[string]workflowTemplateCacheEntry{}
		return
	}
	key := assetType + ":" + businessType
	delete(workflowTemplateCache, key)
}

func DefaultWorkflowTemplates() []WorkflowTemplate {
	return []WorkflowTemplate{
		{AssetType: AssetTypeIT, BusinessType: BusinessTypeNewPurchase, Name: "新购申请流程", Enabled: true, Steps: WorkflowTemplateSteps{
			{StepNo: 1, Role: RoleEmployee, Name: "用户发起新购"},
			{StepNo: 2, Role: RoleITEngineer, Name: "IT工程师确认"},
		}},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeScrap,
			Name:         "资产报废流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "责任人发起"},
				{StepNo: 2, Role: RoleITEngineer, Name: "IT评估利用价值"},
				{StepNo: 3, Role: RoleAssetAdmin, Name: "资产管理员核对信息"},
				{StepNo: 4, Role: RoleFinance, Name: "财务确认原值"},
				{StepNo: 5, Role: RolePurchase, Name: "采购联系供应商回收"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypePurchaseEntry,
			Name:         "资产入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产接收"},
				{StepNo: 3, Role: RoleITEngineer, Name: "IT分配"},
				{StepNo: 4, Role: RolePurchase, Name: "采购报销单"},
				{StepNo: 5, Role: RoleFinance, Name: "财务建卡"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeReturn,
			Name:         "资产回收流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "责任人发起回收"},
				{StepNo: 2, Role: RoleITEngineer, Name: "IT确认回收"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeAssetReceive,
			Name:         "资产下发流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleITEngineer, Name: "IT/资产管理员下发"},
				{StepNo: 2, Role: RoleEmployee, Name: "责任人确认"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeRepair,
			Name:         "资产维修流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "员工提交"},
				{StepNo: 2, Role: RoleITEngineer, Name: "IT处理/扩容评估"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeTransfer,
			Name:         "资产转移流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "责任人发起"},
				{StepNo: 2, Role: RoleITEngineer, Name: "IT审批转移"},
				{StepNo: 3, Role: RoleEmployee, Name: "目标责任人确认接收"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeWarrantyExpiring,
			Name:         "质保到期流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleITEngineer, Name: "IT处理"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeInventory,
			Name:         "资产盘点流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleAssetAdmin, Name: "盘点处理"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeGeneralApply,
			Name:         "通用资产领用流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "员工发起"},
				{StepNo: 2, Role: RoleITEngineer, Name: "IT审批"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeGeneralReturn,
			Name:         "通用资产退回流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "员工发起"},
				{StepNo: 2, Role: RoleITEngineer, Name: "IT确认"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeGeneralAssign,
			Name:         "通用资产分配流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleITEngineer, Name: "IT分配"},
				{StepNo: 2, Role: RoleEmployee, Name: "用户确认"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeGeneralScrap,
			Name:         "通用资产报废流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleITEngineer, Name: "报废申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产管理员确认"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypePurchaseEntryLowValue,
			Name:         "IT/研发低值资产入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产接收"},
				{StepNo: 3, Role: RoleITEngineer, Name: "IT确认"},
				{StepNo: 4, Role: RolePurchase, Name: "采购报销"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypeAssetStatusChange,
			Name:         "区域资产状态变更流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleAssetAdmin, Name: "区域管理员发起"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "总部确认收货"},
			},
		},
		{
			AssetType:    AssetTypeIT,
			BusinessType: BusinessTypePurchaseEntryGeneral,
			Name:         "通用资产采购入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产接收"},
				{StepNo: 3, Role: RoleITEngineer, Name: "IT确认"},
				{StepNo: 4, Role: RolePurchase, Name: "采购报销"},
			},
		},
		// 行政固定资产工作流
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminInbound,
			Name:         "行政资产入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产接收"},
				{StepNo: 3, Role: RoleFinance, Name: "财务建卡"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminInboundLowValue,
			Name:         "行政低值资产入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产接收"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminCheckout,
			Name:         "行政资产下发流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleAssetAdmin, Name: "下发申请"},
				{StepNo: 2, Role: RoleEmployee, Name: "领用确认"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminScrap,
			Name:         "行政资产报废流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "责任人发起"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产管理员确认"},
				{StepNo: 3, Role: RoleFinance, Name: "财务确认"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminReturn,
			Name:         "行政资产归还流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "责任人发起"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员确认"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminRepair,
			Name:         "行政资产维修流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "员工提交"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员处理"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminConsumableInbound,
			Name:         "行政耗材采购入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleAssetAdmin, Name: "采购入库申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "到货验收入库"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminConsumableApply,
			Name:         "行政耗材领用流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "领用申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员确认"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminConsumableReturn,
			Name:         "行政耗材退回验收流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "退回申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "退回验收分流"},
			},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: BusinessTypeAdminConsumableScrap,
			Name:         "行政耗材报废流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleAssetAdmin, Name: "报废申请"},
				{StepNo: 2, Role: RoleFinance, Name: "财务确认"},
			},
		},
		// 无形资产工作流
		{
			AssetType:    AssetTypeIntangible,
			BusinessType: BusinessTypeIntangibleInbound,
			Name:         "无形资产入库流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "资产登记"},
				{StepNo: 3, Role: RoleFinance, Name: "财务建卡"},
			},
		},
		{
			AssetType:    AssetTypeIntangible,
			BusinessType: BusinessTypeIntangibleAssign,
			Name:         "无形资产授权流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleAssetAdmin, Name: "授权申请"},
				{StepNo: 2, Role: RoleEmployee, Name: "使用确认"},
			},
		},
		{
			AssetType:    AssetTypeIntangible,
			BusinessType: BusinessTypeIntangibleReturn,
			Name:         "无形资产回收流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "回收申请"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员确认"},
			},
		},
		{
			AssetType:    AssetTypeIntangible,
			BusinessType: BusinessTypeIntangibleScrap,
			Name:         "无形资产注销流程",
			Enabled:      true,
			Steps: WorkflowTemplateSteps{
				{StepNo: 1, Role: RoleEmployee, Name: "责任人发起"},
				{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员确认"},
				{StepNo: 3, Role: RoleFinance, Name: "财务确认"},
			},
		},
	}
}

func EnsureWorkflowTemplateDefaults() error {
	defaults := DefaultWorkflowTemplates()
	for _, tpl := range defaults {
		bt := strings.TrimSpace(tpl.BusinessType)
		at := strings.TrimSpace(tpl.AssetType)
		if bt == "" || at == "" {
			continue
		}
		var existing WorkflowTemplate
		err := DB.Where("asset_type = ? AND business_type = ?", at, bt).First(&existing).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// 不存在则创建
				tpl.ID = 0
				if operationErr := DB.Create(&tpl).Error; operationErr != nil {
					return operationErr
				}
			} else {
				return err
			}
		} else {
			// 已存在：如果默认模板步骤数更多，或通用资产分配模板需要更新，则同步步骤
			shouldSync := len(tpl.Steps) > len(existing.Steps)
			if !shouldSync && bt == BusinessTypeGeneralAssign && len(tpl.Steps) != len(existing.Steps) {
				shouldSync = true
			}
			if shouldSync {
				existing.Steps = tpl.Steps
				if err := DB.Save(&existing).Error; err != nil {
					return err
				}
			}
		}
	}
	InvalidateWorkflowTemplateCache("", "")
	return nil
}

func GetWorkflowTemplate(assetType, businessType string) (*WorkflowTemplate, error) {
	businessType = strings.TrimSpace(businessType)
	assetType = NormalizeWorkflowAssetType(assetType)
	if businessType == "" {
		return nil, nil
	}
	if cached, ok := getWorkflowTemplateFromCache(assetType, businessType); ok {
		return cached, nil
	}
	var tpl WorkflowTemplate
	if err := DB.Where("asset_type = ? AND business_type = ?", assetType, businessType).Limit(1).Find(&tpl).Error; err != nil {
		return nil, err
	}
	if tpl.ID == 0 {
		setWorkflowTemplateCache(assetType, businessType, nil)
		return nil, nil
	}
	setWorkflowTemplateCache(assetType, businessType, &tpl)
	return cloneWorkflowTemplate(&tpl), nil
}

func GetWorkflowTemplateWithDB(db *gorm.DB, assetType, businessType string) (*WorkflowTemplate, error) {
	businessType = strings.TrimSpace(businessType)
	assetType = NormalizeWorkflowAssetType(assetType)
	if db == nil || businessType == "" {
		return nil, nil
	}
	var tpl WorkflowTemplate
	if err := db.Where("asset_type = ? AND business_type = ?", assetType, businessType).Limit(1).Find(&tpl).Error; err != nil {
		return nil, err
	}
	if tpl.ID == 0 {
		return nil, nil
	}
	return cloneWorkflowTemplate(&tpl), nil
}

// GetWorkflowTemplateByBusinessType compat wrapper for legacy callers
func GetWorkflowTemplateByBusinessType(businessType string) (*WorkflowTemplate, error) {
	tpl, err := GetWorkflowTemplate(AssetTypeIT, businessType)
	if err != nil || tpl != nil {
		return tpl, err
	}
	var fallback WorkflowTemplate
	if err := DB.Where("business_type = ?", strings.TrimSpace(businessType)).
		Order("asset_type ASC").
		Limit(1).
		Find(&fallback).Error; err != nil {
		return nil, err
	}
	if fallback.ID == 0 {
		return nil, nil
	}
	return cloneWorkflowTemplate(&fallback), nil
}

func GetWorkflowCurrentRole(businessType string, currentStep int) string {
	if currentStep <= 0 {
		return ""
	}
	tpl, err := GetWorkflowTemplateByBusinessType(businessType)
	if err != nil || tpl == nil {
		return ""
	}
	for _, step := range tpl.Steps {
		if step.StepNo == currentStep {
			return strings.TrimSpace(step.Role)
		}
	}
	return ""
}

func GetWorkflowStepName(businessType string, stepNo int) string {
	if stepNo <= 0 {
		return ""
	}
	tpl, err := GetWorkflowTemplateByBusinessType(businessType)
	if err != nil || tpl == nil {
		return ""
	}
	for _, step := range tpl.Steps {
		if step.StepNo == stepNo {
			return strings.TrimSpace(step.Name)
		}
	}
	return ""
}

func GetWorkflowBusinessName(businessType string) string {
	tpl, err := GetWorkflowTemplateByBusinessType(businessType)
	if err == nil && tpl != nil {
		name := strings.TrimSpace(tpl.Name)
		if name != "" {
			return name
		}
	}
	w := WorkflowInstance{BusinessType: businessType}
	return w.GetBusinessTypeName()
}

func GetWorkflowCurrentRoleForAssetType(assetType, businessType string, currentStep int) string {
	if currentStep <= 0 {
		return ""
	}
	tpl, err := GetWorkflowTemplate(assetType, businessType)
	if err != nil || tpl == nil {
		return ""
	}
	for _, step := range tpl.Steps {
		if step.StepNo == currentStep {
			return strings.TrimSpace(step.Role)
		}
	}
	return ""
}

func GetWorkflowCurrentRoleForAssetTypeWithDB(db *gorm.DB, assetType, businessType string, currentStep int) string {
	if currentStep <= 0 {
		return ""
	}
	tpl, err := GetWorkflowTemplateWithDB(db, assetType, businessType)
	if err != nil || tpl == nil {
		return ""
	}
	for _, step := range tpl.Steps {
		if step.StepNo == currentStep {
			return strings.TrimSpace(step.Role)
		}
	}
	return ""
}

func GetWorkflowStepNameForAssetType(assetType, businessType string, stepNo int) string {
	if stepNo <= 0 {
		return ""
	}
	tpl, err := GetWorkflowTemplate(assetType, businessType)
	if err != nil || tpl == nil {
		return ""
	}
	for _, step := range tpl.Steps {
		if step.StepNo == stepNo {
			return strings.TrimSpace(step.Name)
		}
	}
	return ""
}

func GetWorkflowBusinessNameForAssetType(assetType, businessType string) string {
	tpl, err := GetWorkflowTemplate(assetType, businessType)
	if err == nil && tpl != nil {
		name := strings.TrimSpace(tpl.Name)
		if name != "" {
			return name
		}
	}
	w := WorkflowInstance{BusinessType: businessType}
	return w.GetBusinessTypeName()
}
