package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func applyPurchaseWorkflowEffects(_ context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, _ model.FormData, completing bool) error {
	if workflow == nil {
		return errors.New("workflow is nil")
	}
	switch workflow.CurrentStep {
	case 2:
		if err := validatePurchaseReceiveAssetDepartments(workflow.FormData); err != nil {
			return NewInvalidArgumentAIError(err)
		}
		if err := validatePurchaseReceiveAssetNos(db, workflow.FormData, workflow.ID); err != nil {
			return NewInvalidArgumentAIError(err)
		}
		return createAssetFromWorkflowIdle(db, workflow)
	case 3:
		if _, err := createInboundFlowsAndUpdateITSpecs(db, workflow); err != nil {
			return err
		}
		return generateAcceptanceCapitalizationForPrint(db, workflow)
	case 4:
		if err := validateWorkflowReimbursementForm(workflow.FormData); err != nil {
			return NewInvalidArgumentAIError(err)
		}
	}
	if completing && workflow.TotalSteps >= 5 {
		return updateAssetFinanceInfo(db, workflow, actor.UserID)
	}
	return nil
}

func validateWorkflowReimbursementForm(formData model.FormData) error {
	if strings.TrimSpace(workflowFormString(formData["reimbursement_no"])) == "" {
		return errors.New("请填写报销单号")
	}
	if strings.TrimSpace(workflowFormString(formData["reimbursement_date"])) == "" {
		return errors.New("请填写报销日期")
	}
	amount, _ := strconv.ParseFloat(strings.TrimSpace(workflowFormString(formData["reimbursement_amount"])), 64)
	if amount <= 0 {
		return errors.New("请填写有效的报销金额")
	}
	if strings.TrimSpace(workflowFormString(formData["contract_no"])) == "" {
		return errors.New("请填写合同编号")
	}
	return nil
}
