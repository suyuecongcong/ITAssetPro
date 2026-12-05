package service

import (
	"context"
	"fmt"
	"strings"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

// ResolveInventoryTaskResponsibleUserID resolves the primary user who should handle inventory for the asset.
// Only pending-accept assets follow the pending assignee; maintenance/return states stay with the original owner.
func ResolveInventoryTaskResponsibleUserID(asset *model.ITAsset) int64 {
	if asset == nil {
		return 0
	}
	if asset.PendingUserID != nil && *asset.PendingUserID > 0 {
		if asset.Status == model.ITAssetStatusPendingAccept {
			return *asset.PendingUserID
		}
		if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID == 0 {
			return *asset.PendingUserID
		}
	}
	if asset.ResponsibleUserID != nil && *asset.ResponsibleUserID > 0 {
		return *asset.ResponsibleUserID
	}
	return 0
}

// ResolveInventoryTaskDepartmentID resolves the department scope for inventory collaboration.
func ResolveInventoryTaskDepartmentID(asset *model.ITAsset) int64 {
	if asset == nil {
		return 0
	}
	if asset.PendingDepartmentID != nil && *asset.PendingDepartmentID > 0 {
		if asset.Status == model.ITAssetStatusPendingAccept {
			return *asset.PendingDepartmentID
		}
		if asset.ResponsibleDepartmentID == nil || *asset.ResponsibleDepartmentID == 0 {
			return *asset.PendingDepartmentID
		}
	}
	if asset.ResponsibleDepartmentID != nil && *asset.ResponsibleDepartmentID > 0 {
		return *asset.ResponsibleDepartmentID
	}
	if uid := ResolveInventoryTaskResponsibleUserID(asset); uid > 0 {
		if deptID, err := model.GetUserDepartmentID(uid); err == nil && deptID > 0 {
			return deptID
		}
	}
	return 0
}

// SyncPendingInventoryTaskAssigneesForAsset recalculates and updates all pending inventory tasks for one asset.
func SyncPendingInventoryTaskAssigneesForAsset(ctx context.Context, assetID int64) error {
	if assetID <= 0 {
		return model.ErrInvalidArgument
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return SyncPendingInventoryTaskAssigneesTx(tx, assetID)
	})
}

// SyncPendingInventoryTaskAssigneesTx recalculates and updates all pending inventory tasks for one asset inside an existing transaction.
func SyncPendingInventoryTaskAssigneesTx(tx *gorm.DB, assetID int64) error {
	if tx == nil || assetID <= 0 {
		return model.ErrInvalidArgument
	}

	var asset model.ITAsset
	if err := tx.First(&asset, assetID).Error; err != nil {
		return err
	}

	assigneeID := ResolveInventoryTaskResponsibleUserID(&asset)
	if assigneeID <= 0 {
		return nil
	}

	var assignee model.User
	if err := tx.Where("id = ? AND status = ?", assigneeID, model.UserStatusActive).First(&assignee).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		return err
	}

	assigneeName := strings.TrimSpace(assignee.RealName)
	if assigneeName == "" {
		assigneeName = strings.TrimSpace(assignee.Username)
	}
	if assigneeName == "" {
		assigneeName = fmt.Sprintf("%d", assignee.ID)
	}

	var tasks []model.InventoryTask
	if err := tx.Where("asset_id = ? AND status = ?", assetID, model.InventoryTaskStatusPending).Find(&tasks).Error; err != nil {
		return err
	}

	for i := range tasks {
		task := &tasks[i]
		assigneeChanged := task.AssigneeID != assignee.ID
		if task.AssigneeID != assignee.ID {
			if err := tx.Model(task).Update("assignee_id", assignee.ID).Error; err != nil {
				return err
			}
		}
		if strings.TrimSpace(task.WorkflowID) == "" {
			continue
		}

		var workflow model.WorkflowInstance
		if err := tx.First(&workflow, "id = ?", task.WorkflowID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				continue
			}
			return err
		}
		if workflow.FormData == nil {
			workflow.FormData = model.FormData{}
		}
		workflow.FormData["assignee_id"] = assignee.ID
		workflow.FormData["assignee_name"] = assigneeName
		if err := tx.Model(&workflow).Update("form_data", workflow.FormData).Error; err != nil {
			return err
		}
		if assigneeChanged && workflow.Status == model.WorkflowStatusPending && workflow.BusinessType == model.BusinessTypeInventory {
			if err := tx.Where("workflow_id = ?", workflow.ID).Delete(&model.WorkflowDelegation{}).Error; err != nil {
				return err
			}
		}
	}

	return nil
}

// RepairPendingInventoryTaskAssignees repairs historical pending inventory tasks whose assignee
// drifted from the current asset owner because transfer/return/acceptance happened before
// inventory-task synchronization was introduced.
func RepairPendingInventoryTaskAssignees(ctx context.Context) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var tasks []model.InventoryTask
	if err := model.DB.WithContext(ctx).
		Preload("Asset").
		Where("status = ?", model.InventoryTaskStatusPending).
		Find(&tasks).Error; err != nil {
		return 0, err
	}

	fixed := 0
	for i := range tasks {
		task := &tasks[i]
		desiredAssigneeID := ResolveInventoryTaskResponsibleUserID(task.Asset)
		if desiredAssigneeID <= 0 || desiredAssigneeID == task.AssigneeID {
			continue
		}
		if err := SyncPendingInventoryTaskAssigneesForAsset(ctx, task.AssetID); err != nil {
			return fixed, err
		}
		fixed++
	}
	return fixed, nil
}
