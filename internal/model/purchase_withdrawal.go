package model

import (
	"fmt"
	"strconv"

	"gorm.io/gorm"
)

// ArchiveTerminatedPurchaseAssets retains original identifiers and history while
// excluding only safe, terminated inbound records from identifier reservation.
// historicalOnly never deletes a live asset when repairing legacy withdrawals.
func ArchiveTerminatedPurchaseAssets(db *gorm.DB, wf *WorkflowInstance, historicalOnly bool) error {
	if wf == nil || wf.BusinessType != BusinessTypePurchaseEntry {
		return nil
	}
	raw, ok := wf.FormData["created_asset_ids"]
	if !ok {
		return nil
	}
	var ids []int64
	switch values := raw.(type) {
	case []string:
		for _, value := range values {
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid created asset ID: %w", err)
			}
			ids = append(ids, id)
		}
	case []interface{}:
		for _, value := range values {
			id, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
			if err != nil {
				return fmt.Errorf("invalid created asset ID: %w", err)
			}
			ids = append(ids, id)
		}
	case []int64:
		ids = values
	default:
		return fmt.Errorf("invalid created asset IDs")
	}
	for _, id := range ids {
		var asset ITAsset
		query := db.Unscoped().Where("id = ?", id)
		if historicalOnly {
			query = query.Where("deleted_at IS NOT NULL")
		}
		if err := query.First(&asset).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				continue
			}
			return err
		}
		if asset.InboundWithdrawn {
			continue
		}
		// Never release an asset that has entered subsequent business operations.
		if asset.Status != ITAssetStatusIdle || asset.ResponsibleUserID != nil || asset.PendingUserID != nil || asset.ReturnRequestedByID != nil || asset.FinanceAssetNo != "" {
			if historicalOnly {
				continue
			}
			return fmt.Errorf("资产 %s 已有后续业务，不能撤回入库", asset.AssetNo)
		}
		unsafe := false
		for _, table := range []string{"it_outbound_order_items", "it_return_order_items", "it_scrap_order_items", "it_repair_orders"} {
			if !db.Migrator().HasTable(table) {
				continue
			}
			var count int64
			if err := db.Table(table).Where("asset_id = ?", id).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				unsafe = true
				break
			}
		}

		for _, table := range []string{"general_asset_allocations", "general_outbound_orders"} {
			if !db.Migrator().HasTable(table) {
				continue
			}
			var count int64
			if err := db.Table(table).Where("target_it_asset_id = ?", id).Count(&count).Error; err != nil {
				return err
			}
			unsafe = unsafe || count > 0
		}
		var count int64
		if db.Migrator().HasTable(&ITAssetFlow{}) {
			if err := db.Model(&ITAssetFlow{}).Where("asset_id = ? AND flow_type <> ?", id, ITFlowTypeInbound).Count(&count).Error; err != nil {
				return err
			}
			unsafe = unsafe || count > 0
		}
		if unsafe {
			if historicalOnly {
				continue
			}
			return fmt.Errorf("资产 %s 已有后续业务，不能撤回入库", asset.AssetNo)
		}
		if err := db.Unscoped().Model(&ITAsset{}).Where("id = ?", id).Update("inbound_withdrawn", true).Error; err != nil {
			return err
		}
		if !asset.DeletedAt.Valid {
			if err := db.Where("id = ?", id).Delete(&ITAsset{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func backfillWithdrawnPurchaseAssets(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var workflows []WorkflowInstance
		if err := tx.Where("business_type = ? AND status IN ?", BusinessTypePurchaseEntry, []string{WorkflowStatusCompleted, WorkflowStatusRejected}).Find(&workflows).Error; err != nil {
			return err
		}
		for i := range workflows {
			wf := &workflows[i]
			if wf.Status != WorkflowStatusRejected && wf.FormData["withdraw_mode"] != "terminate" {
				continue
			}
			// A saved mode alone is not sufficient evidence of a historical withdrawal.
			if wf.Status != WorkflowStatusRejected {
				var count int64
				if err := tx.Model(&WorkflowStep{}).Where("instance_id = ? AND action = ?", wf.ID, StepActionWithdraw).Count(&count).Error; err != nil {
					return err
				}
				if count == 0 {
					continue
				}
			}
			if err := ArchiveTerminatedPurchaseAssets(tx, wf, true); err != nil {
				return err
			}
		}
		return nil
	})
}
