package service

import (
	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func FinalizeTerminatedWorkflowWithTx(db *gorm.DB, workflow *model.WorkflowInstance) error {
	if db == nil || workflow == nil {
		return nil
	}
	switch workflow.BusinessType {
	case model.BusinessTypePurchaseEntry:
		return model.ArchiveTerminatedPurchaseAssets(db, workflow, false)
	case model.BusinessTypeReturn:
		return rejectWorkflowReturn(db, workflow)
	case model.BusinessTypeTransfer:
		return rejectWorkflowTransfer(db, workflow)
	case model.BusinessTypeRepair:
		repairID := workflowFormInt64(workflow.FormData["repair_id"])
		if repairID <= 0 {
			return nil
		}
		return db.Model(&model.ITRepairOrder{}).
			Where("id = ? AND status IN ?", repairID, []string{model.ITOrderStatusPending, model.ITOrderStatusApproved}).
			Update("status", model.ITOrderStatusRejected).Error
	case model.BusinessTypeGeneralApply, model.BusinessTypeGeneralReturn, model.BusinessTypeGeneralAssign:
		orderID := workflow.BusinessID
		if orderID <= 0 {
			orderID = workflowFormInt64(workflow.FormData["order_id"])
		}
		if orderID <= 0 {
			return nil
		}
		return db.Model(&model.GeneralOrder{}).Where("id = ?", orderID).Update("status", model.GeneralOrderStatusRejected).Error
	default:
		return nil
	}
}
