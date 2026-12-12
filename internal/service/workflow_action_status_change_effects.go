package service

import (
	"fmt"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
)

// 区域资产状态变更完成：总部确认收货后按变更类型更新资产状态
// repair_return → 维修中；scrap_return → 闲置（入总部待报废，后续走报废流程）；other → 闲置
func completeAssetStatusChangeWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	if workflow.BusinessType != model.BusinessTypeAssetStatusChange {
		return fmt.Errorf("workflow %s is not asset status change", workflow.ID)
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	if assetID <= 0 {
		return fmt.Errorf("状态变更缺少资产ID")
	}
	changeType := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["change_type"]))
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var asset model.ITAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		targetStatus := model.ITAssetStatusIdle
		switch changeType {
		case "repair_return":
			targetStatus = model.ITAssetStatusMaintenance
		case "scrap_return":
			targetStatus = model.ITAssetStatusIdle
		}
		updates := map[string]interface{}{"status": targetStatus}
		targetLocation := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["target_location"]))
		if targetLocation != "" && targetLocation != "<nil>" {
			updates["location"] = targetLocation
		}
		if err := tx.Model(&model.ITAsset{}).Where("id = ?", asset.ID).Updates(updates).Error; err != nil {
			return err
		}
		trackingNo := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["tracking_no"]))
		reason := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["reason"]))
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   model.ITFlowTypeUpdate,
			OperatorID: operatorID,
			Reason:     "总部确认收货，资产状态变更为" + itAssetStatusName(targetStatus),
			Remark:     fmt.Sprintf("邮寄单号：%s；变更原因：%s；流程#%s", trackingNo, reason, workflow.DisplayNo()),
		}
		return tx.Create(&flow).Error
	})
}

func itAssetStatusName(status string) string {
	return (&model.ITAsset{Status: status}).GetStatusName()
}
