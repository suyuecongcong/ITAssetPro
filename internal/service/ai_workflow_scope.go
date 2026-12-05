package service

import (
	"errors"
	"strings"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var aiITWorkflowBusinessTypes = []string{
	model.BusinessTypePurchaseEntry,
	model.BusinessTypeAssetReceive,
	model.BusinessTypeITAssign,
	model.BusinessTypeFinanceCard,
	model.BusinessTypeReturn,
	model.BusinessTypeRepair,
	model.BusinessTypeScrap,
	model.BusinessTypeInventory,
	model.BusinessTypeTransfer,
	model.BusinessTypeWarrantyExpiring,
}

var aiITWorkflowBusinessTypeSet = func() map[string]struct{} {
	result := make(map[string]struct{}, len(aiITWorkflowBusinessTypes))
	for _, businessType := range aiITWorkflowBusinessTypes {
		result[businessType] = struct{}{}
	}
	return result
}()

type aiWorkflowApprovalStep struct {
	businessType string
	step         int
}

var aiWorkflowApprovalStepSet = map[aiWorkflowApprovalStep]struct{}{
	{businessType: model.BusinessTypeTransfer, step: 2}:         {},
	{businessType: model.BusinessTypeTransfer, step: 3}:         {},
	{businessType: model.BusinessTypeWarrantyExpiring, step: 1}: {},
}

func validateAIWorkflowScope(workflow model.WorkflowInstance) error {
	if strings.TrimSpace(workflow.AssetType) != model.AssetTypeIT {
		return NewForbiddenAIError(errors.New("AI workflow is outside the IT asset scope"))
	}
	if _, allowed := aiITWorkflowBusinessTypeSet[strings.TrimSpace(workflow.BusinessType)]; !allowed {
		return NewForbiddenAIError(errors.New("AI workflow business type is not allowed"))
	}
	return nil
}

func validateAIWorkflowApprovalStep(workflow model.WorkflowInstance, action string) error {
	if strings.TrimSpace(action) != model.StepActionApprove {
		return nil
	}
	key := aiWorkflowApprovalStep{
		businessType: strings.TrimSpace(workflow.BusinessType),
		step:         workflow.CurrentStep,
	}
	if _, allowed := aiWorkflowApprovalStepSet[key]; !allowed {
		return NewForbiddenAIError(errors.New("AI approval is not allowed for this workflow step"))
	}
	return nil
}

func loadAIWorkflowInScope(db *gorm.DB, workflowID string, lock bool) (model.WorkflowInstance, error) {
	if db == nil {
		return model.WorkflowInstance{}, NewDependencyBadGatewayAIError(errors.New("AI workflow database is unavailable"))
	}
	query := db
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var workflow model.WorkflowInstance
	if err := query.Where("id = ?", strings.TrimSpace(workflowID)).First(&workflow).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.WorkflowInstance{}, NewNotFoundAIError(errors.New("workflow not found"))
		}
		return model.WorkflowInstance{}, NewDependencyBadGatewayAIError(errors.New("AI workflow is unavailable"))
	}
	if err := validateAIWorkflowScope(workflow); err != nil {
		return model.WorkflowInstance{}, err
	}
	return workflow, nil
}

func isAIWorkflowWriteImplementation(implementationKey string) bool {
	implementation := staticWriteImplementationKeys[strings.TrimSpace(implementationKey)]
	return implementation == writeWorkflowApprove || implementation == writeWorkflowReject
}
