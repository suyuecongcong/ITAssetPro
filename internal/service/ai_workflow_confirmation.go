package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

// aiWorkflowConfirmationSummary is the complete AI workflow confirmation
// contract. Keeping this typed prevents raw workflow form keys from leaking.
type aiWorkflowConfirmationSummary struct {
	WorkflowType     string `json:"workflow_type"`
	WorkflowTypeName string `json:"workflow_type_name"`
	WorkflowStatus   string `json:"workflow_status"`
	StepNo           int    `json:"step_no"`
	StepName         string `json:"step_name,omitempty"`
	HandlerRole      string `json:"handler_role,omitempty"`
	Decision         string `json:"decision"`
	Comment          string `json:"comment,omitempty"`
	ApplicantID      string `json:"applicant_id"`
	ApplicantName    string `json:"applicant_name"`

	AssetID     string `json:"asset_id,omitempty"`
	AssetNo     string `json:"asset_no,omitempty"`
	AssetName   string `json:"asset_name,omitempty"`
	AssetStatus string `json:"asset_status,omitempty"`

	TransferTargetUserID         string `json:"transfer_target_user_id,omitempty"`
	TransferTargetUserName       string `json:"transfer_target_user_name,omitempty"`
	TransferTargetDepartmentID   string `json:"transfer_target_department_id,omitempty"`
	TransferTargetDepartmentName string `json:"transfer_target_department_name,omitempty"`
	TransferTargetLocation       string `json:"transfer_target_location,omitempty"`
	TransferRemark               string `json:"transfer_remark,omitempty"`

	ReceiveTargetUserID         string `json:"receive_target_user_id,omitempty"`
	ReceiveTargetUserName       string `json:"receive_target_user_name,omitempty"`
	ReceiveTargetDepartmentID   string `json:"receive_target_department_id,omitempty"`
	ReceiveTargetDepartmentName string `json:"receive_target_department_name,omitempty"`
	ReceiveTargetLocation       string `json:"receive_target_location,omitempty"`

	ReturnLocation string `json:"return_location,omitempty"`
	ReturnRemark   string `json:"return_remark,omitempty"`

	DisposalType     string `json:"disposal_type,omitempty"`
	DisposalTypeName string `json:"disposal_type_name,omitempty"`
	ScrapReason      string `json:"scrap_reason,omitempty"`

	RepairCategory   string `json:"repair_category,omitempty"`
	FaultDescription string `json:"fault_description,omitempty"`

	WarrantyEndDate string `json:"warranty_end_date,omitempty"`

	PurchaseDepartmentID   string `json:"purchase_department_id,omitempty"`
	PurchaseDepartmentName string `json:"purchase_department_name,omitempty"`
	PurchaseItemCount      *int   `json:"purchase_item_count,omitempty"`

	InventoryTaskID string `json:"inventory_task_id,omitempty"`
}

func buildAIWorkflowConfirmationSummary(ctx context.Context, db *gorm.DB, workflow model.WorkflowInstance, input WorkflowActionInput, lockedAsset *model.ITAsset) (map[string]any, error) {
	if db == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("AI workflow summary database is unavailable"))
	}
	applicantName, err := loadAIWorkflowSummaryUserName(db.WithContext(nonNilContext(ctx)), workflow.InitiatorID, "applicant")
	if err != nil {
		return nil, err
	}
	summary := aiWorkflowConfirmationSummary{
		WorkflowType:     workflow.BusinessType,
		WorkflowTypeName: workflow.GetBusinessTypeName(),
		WorkflowStatus:   workflow.Status,
		StepNo:           workflow.CurrentStep,
		StepName:         workflow.GetCurrentStepName(),
		HandlerRole:      workflow.GetCurrentStepRoleWithDB(db),
		Decision:         input.Action,
		Comment:          strings.TrimSpace(input.Comment),
		ApplicantID:      strconv.FormatInt(workflow.InitiatorID, 10),
		ApplicantName:    applicantName,
	}

	assetID := aiWorkflowSummaryAssetID(workflow)
	var asset *model.ITAsset
	if assetID > 0 {
		if lockedAsset != nil {
			if lockedAsset.ID != assetID {
				return nil, NewConflictAIError(errors.New("locked workflow asset does not match confirmation facts"))
			}
			asset = lockedAsset
		} else {
			loaded, summaryAssetErr := loadAIWorkflowSummaryAsset(db.WithContext(nonNilContext(ctx)), assetID)
			if summaryAssetErr != nil {
				return nil, summaryAssetErr
			}
			asset = &loaded
		}
		summary.AssetID = strconv.FormatInt(asset.ID, 10)
		summary.AssetNo = strings.TrimSpace(asset.AssetNo)
		summary.AssetName = strings.TrimSpace(asset.Name)
		summary.AssetStatus = strings.TrimSpace(asset.Status)
	} else if workflow.BusinessType == model.BusinessTypeTransfer || workflow.BusinessType == model.BusinessTypeWarrantyExpiring {
		return nil, NewConflictAIError(errors.New("AI workflow confirmation is missing its linked asset"))
	}

	switch workflow.BusinessType {
	case model.BusinessTypeTransfer:
		if transferSummaryErr := populateAITransferSummary(db, workflow, asset, &summary); transferSummaryErr != nil {
			return nil, transferSummaryErr
		}
	case model.BusinessTypeAssetReceive:
		if receiveSummaryErr := populateAIReceiveSummary(db, workflow, asset, &summary); receiveSummaryErr != nil {
			return nil, receiveSummaryErr
		}
	case model.BusinessTypeReturn:
		summary.ReturnLocation = strings.TrimSpace(workflowFormString(workflow.FormData["return_location"]))
		summary.ReturnRemark = strings.TrimSpace(workflowFormString(workflow.FormData["remark"]))
		if summary.ReturnRemark == "" && asset != nil {
			summary.ReturnRemark = strings.TrimSpace(asset.ReturnRequestRemark)
		}
	case model.BusinessTypeScrap:
		summary.DisposalType = strings.TrimSpace(workflowFormString(workflow.FormData["disposal_type"]))
		if summary.DisposalType == "" {
			summary.DisposalType = "scrap"
		}
		summary.DisposalTypeName = aiWorkflowDisposalTypeName(summary.DisposalType)
		summary.ScrapReason = strings.TrimSpace(workflowFormString(workflow.FormData["scrap_reason"]))
	case model.BusinessTypeRepair:
		summary.RepairCategory = strings.TrimSpace(workflowFormString(workflow.FormData["request_category"]))
		summary.FaultDescription = strings.TrimSpace(workflowFormString(workflow.FormData["fault_description"]))
	case model.BusinessTypeWarrantyExpiring:
		if asset != nil && asset.WarrantyEndDate != nil {
			summary.WarrantyEndDate = asset.WarrantyEndDate.UTC().Format("2006-01-02")
		} else {
			summary.WarrantyEndDate = strings.TrimSpace(workflowFormString(workflow.FormData["warranty_end_date"]))
		}
	case model.BusinessTypePurchaseEntry:
		departmentID := workflowFormInt64(workflow.FormData["department_id"])
		if departmentID > 0 {
			departmentName, departmentNameErr := loadAIWorkflowSummaryDepartmentName(db, departmentID)
			if departmentNameErr != nil {
				return nil, departmentNameErr
			}
			summary.PurchaseDepartmentID = strconv.FormatInt(departmentID, 10)
			summary.PurchaseDepartmentName = departmentName
		}
		itemCount := aiWorkflowSummaryItemCount(workflow.FormData["asset_list"])
		summary.PurchaseItemCount = &itemCount
	case model.BusinessTypeInventory:
		taskID := workflow.BusinessID
		if taskID <= 0 {
			taskID = workflowFormInt64(workflow.FormData["task_id"])
		}
		if taskID > 0 {
			summary.InventoryTaskID = strconv.FormatInt(taskID, 10)
		}
	}

	encoded, err := json.Marshal(summary)
	if err != nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("AI workflow confirmation summary cannot be encoded"))
	}
	var result map[string]any
	if err := json.Unmarshal(encoded, &result); err != nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("AI workflow confirmation summary cannot be normalized"))
	}
	return result, nil
}

func aiWorkflowSummaryAssetID(workflow model.WorkflowInstance) int64 {
	if workflow.BusinessType == model.BusinessTypePurchaseEntry || workflow.BusinessType == model.BusinessTypeInventory {
		return 0
	}
	if workflow.BusinessType == model.BusinessTypeRepair {
		if assetID := workflowFormInt64(workflow.FormData["asset_id"]); assetID > 0 {
			return assetID
		}
	}
	if workflow.BusinessID > 0 {
		return workflow.BusinessID
	}
	return workflowFormInt64(workflow.FormData["asset_id"])
}

func populateAITransferSummary(db *gorm.DB, workflow model.WorkflowInstance, asset *model.ITAsset, summary *aiWorkflowConfirmationSummary) error {
	targetUserID := workflowFormInt64(workflow.FormData["target_user_id"])
	if targetUserID <= 0 {
		targetUserID = workflowFormInt64(workflow.FormData["to_user_id"])
	}
	if targetUserID <= 0 && asset != nil && asset.PendingUserID != nil {
		targetUserID = *asset.PendingUserID
	}
	targetDepartmentID := workflowFormInt64(workflow.FormData["target_department_id"])
	if targetDepartmentID <= 0 {
		targetDepartmentID = workflowFormInt64(workflow.FormData["to_department_id"])
	}
	if targetDepartmentID <= 0 && asset != nil && asset.PendingDepartmentID != nil {
		targetDepartmentID = *asset.PendingDepartmentID
	}
	location := strings.TrimSpace(workflowFormString(workflow.FormData["target_location"]))
	if location == "" && asset != nil {
		location = strings.TrimSpace(asset.PendingLocation)
	}
	if targetUserID <= 0 || targetDepartmentID <= 0 || location == "" {
		return NewConflictAIError(errors.New("AI transfer confirmation facts are incomplete"))
	}
	userName, err := loadAIWorkflowSummaryUserName(db, targetUserID, "transfer target")
	if err != nil {
		return err
	}
	departmentName, err := loadAIWorkflowSummaryDepartmentName(db, targetDepartmentID)
	if err != nil {
		return err
	}
	summary.TransferTargetUserID = strconv.FormatInt(targetUserID, 10)
	summary.TransferTargetUserName = userName
	summary.TransferTargetDepartmentID = strconv.FormatInt(targetDepartmentID, 10)
	summary.TransferTargetDepartmentName = departmentName
	summary.TransferTargetLocation = location
	summary.TransferRemark = strings.TrimSpace(workflowFormString(workflow.FormData["remark"]))
	return nil
}

func populateAIReceiveSummary(db *gorm.DB, workflow model.WorkflowInstance, asset *model.ITAsset, summary *aiWorkflowConfirmationSummary) error {
	targetUserID := workflowFormInt64(workflow.FormData["pending_user_id"])
	if targetUserID <= 0 && asset != nil && asset.PendingUserID != nil {
		targetUserID = *asset.PendingUserID
	}
	targetDepartmentID := workflowFormInt64(workflow.FormData["pending_department"])
	if targetDepartmentID <= 0 && asset != nil && asset.PendingDepartmentID != nil {
		targetDepartmentID = *asset.PendingDepartmentID
	}
	location := strings.TrimSpace(workflowFormString(workflow.FormData["pending_location"]))
	if location == "" && asset != nil {
		location = strings.TrimSpace(asset.PendingLocation)
	}
	if targetUserID > 0 {
		userName, err := loadAIWorkflowSummaryUserName(db, targetUserID, "receive target")
		if err != nil {
			return err
		}
		summary.ReceiveTargetUserID = strconv.FormatInt(targetUserID, 10)
		summary.ReceiveTargetUserName = userName
	}
	if targetDepartmentID > 0 {
		departmentName, err := loadAIWorkflowSummaryDepartmentName(db, targetDepartmentID)
		if err != nil {
			return err
		}
		summary.ReceiveTargetDepartmentID = strconv.FormatInt(targetDepartmentID, 10)
		summary.ReceiveTargetDepartmentName = departmentName
	}
	summary.ReceiveTargetLocation = location
	return nil
}

func loadAIWorkflowSummaryUserName(db *gorm.DB, userID int64, label string) (string, error) {
	if userID <= 0 {
		return "", NewConflictAIError(errors.New("AI workflow confirmation is missing the " + label))
	}
	var user model.User
	if err := db.Select("id", "username", "real_name").First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", NewConflictAIError(errors.New("AI workflow confirmation " + label + " no longer exists"))
		}
		return "", NewDependencyBadGatewayAIError(errors.New("AI workflow confirmation user is unavailable"))
	}
	name := strings.TrimSpace(user.RealName)
	if name == "" {
		name = strings.TrimSpace(user.Username)
	}
	if name == "" {
		return "", NewConflictAIError(errors.New("AI workflow confirmation " + label + " has no display name"))
	}
	return name, nil
}

func loadAIWorkflowSummaryDepartmentName(db *gorm.DB, departmentID int64) (string, error) {
	var department model.Department
	if err := db.Select("id", "name").First(&department, departmentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", NewConflictAIError(errors.New("AI workflow confirmation department no longer exists"))
		}
		return "", NewDependencyBadGatewayAIError(errors.New("AI workflow confirmation department is unavailable"))
	}
	name := strings.TrimSpace(department.Name)
	if name == "" {
		return "", NewConflictAIError(errors.New("AI workflow confirmation department has no display name"))
	}
	return name, nil
}

func loadAIWorkflowSummaryAsset(db *gorm.DB, assetID int64) (model.ITAsset, error) {
	var asset model.ITAsset
	if err := db.First(&asset, assetID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ITAsset{}, NewConflictAIError(errors.New("AI workflow confirmation asset no longer exists"))
		}
		return model.ITAsset{}, NewDependencyBadGatewayAIError(errors.New("AI workflow confirmation asset is unavailable"))
	}
	return asset, nil
}

func aiWorkflowDisposalTypeName(disposalType string) string {
	switch strings.TrimSpace(disposalType) {
	case "sell":
		return "出售"
	case "return_supplier":
		return "归还供应商"
	case "transfer_customer":
		return "移交客户"
	default:
		return "报废"
	}
}

func aiWorkflowSummaryItemCount(value any) int {
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	var items []any
	if err := json.Unmarshal(encoded, &items); err != nil {
		return 0
	}
	return len(items)
}
