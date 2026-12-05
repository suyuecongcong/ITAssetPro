package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errStorageLocationMissing  = errors.New("存放位置不存在")
	errStorageLocationChildren = errors.New("该存放位置包含子位置，请先移动或删除子位置")
	errStorageLocationInUse    = errors.New("该存放位置仍被资产或待处理流程使用，请先迁移资产并处理相关流程")
)

// DeleteStorageLocation removes an unused manual or automatically discovered location.
func (h *UserHandler) DeleteStorageLocation(c *gin.Context) {
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		util.BadRequest(c, "存放位置不能为空")
		return
	}
	deletedName := name
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		// Serialize edits to the location settings on databases supporting row locks.
		var setting model.AppSetting
		if readErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("key = ?", model.PersonnelStorageLocationSettingKey).First(&setting).Error; readErr != nil && !errors.Is(readErr, gorm.ErrRecordNotFound) {
			return readErr
		}
		locations, loadErr := model.LoadPersonnelStorageLocationsWithDB(tx)
		if loadErr != nil {
			return loadErr
		}
		found := false
		for _, location := range locations {
			if strings.EqualFold(location.Name, name) {
				found = true
				deletedName = location.Name
			}
		}
		if !found {
			return errStorageLocationMissing
		}
		for _, location := range locations {
			if strings.EqualFold(strings.TrimSpace(location.ParentName), deletedName) {
				return errStorageLocationChildren
			}
		}
		inUse, usageErr := storageLocationInUse(tx, deletedName)
		if usageErr != nil {
			return usageErr
		}
		if inUse {
			return errStorageLocationInUse
		}

		var saved []model.PersonnelStorageLocation
		if strings.TrimSpace(setting.Value) != "" {
			if decodeErr := json.Unmarshal([]byte(setting.Value), &saved); decodeErr != nil {
				var legacy []string
				if legacyErr := json.Unmarshal([]byte(setting.Value), &legacy); legacyErr != nil {
					return decodeErr
				}
				saved = nil
				for _, value := range legacy {
					saved = append(saved, model.PersonnelStorageLocation{Name: value, Source: model.StorageLocationSourceManual})
				}
			}
		}
		remaining := make([]model.PersonnelStorageLocation, 0, len(saved))
		for _, location := range saved {
			if !strings.EqualFold(strings.TrimSpace(location.Name), deletedName) {
				remaining = append(remaining, location)
			}
		}
		encoded, encodeErr := json.Marshal(remaining)
		if encodeErr != nil {
			return encodeErr
		}
		setting.Key = model.PersonnelStorageLocationSettingKey
		setting.Value = string(encoded)
		return tx.Save(&setting).Error
	})
	if err != nil {
		switch {
		case errors.Is(err, errStorageLocationMissing):
			util.NotFound(c, err.Error())
		case errors.Is(err, errStorageLocationChildren), errors.Is(err, errStorageLocationInUse):
			util.BadRequest(c, err.Error())
		default:
			util.InternalError(c, "删除存放位置失败: "+err.Error())
		}
		return
	}
	locations, loadErr := model.LoadPersonnelStorageLocations()
	if loadErr != nil {
		util.InternalError(c, "存放位置已删除，但刷新列表失败: "+loadErr.Error())
		return
	}
	LogOperationWithDetail(c, "storage_location_delete", "storage_location", 0, deletedName,
		"删除存放位置："+deletedName, gin.H{"location": deletedName})
	util.SuccessWithMessage(c, "存放位置已删除", storageLocationResponses(locations))
}

func storageLocationInUse(db *gorm.DB, name string) (bool, error) {
	if inUse, err := model.IsAssetDerivedStorageLocationWithDB(db, name); err != nil || inUse {
		return inUse, err
	}
	key := strings.ToLower(strings.TrimSpace(name))
	match := func(column string) string { return "LOWER(TRIM(" + column + ")) = ?" }
	pending := []string{model.WorkflowStatusPending, model.WorkflowStatusApproved}
	queries := []*gorm.DB{
		db.Model(&model.ITAsset{}).Where(match("location")+" OR "+match("pending_location"), key, key),
		db.Model(&model.Asset{}).Where(match("location")+" OR "+match("pending_location"), key, key),
		db.Model(&model.AdminAsset{}).Where(match("location"), key),
		db.Model(&model.GeneralStockBatch{}).Where(match("storage_location"), key).Where("available_quantity > 0"),
		db.Model(&model.GeneralAssetUnit{}).Where(match("storage_location"), key),
		db.Model(&model.GeneralAssetAllocation{}).Where(match("target_storage_location"), key).
			Where("ended_at IS NULL AND status IN ?", []string{model.GeneralAllocationStatusActive, model.GeneralAllocationStatusPendingReturn, model.GeneralAllocationStatusRepairing}),
		db.Model(&model.IntangibleAsset{}).Where(match("responsible_storage_location"), key),
		db.Model(&model.ITOutboundOrder{}).Where(match("target_location"), key).Where("status IN ?", pending),
		db.Model(&model.AdminOutboundOrder{}).Where(match("target_location"), key).Where("status IN ?", pending),
		db.Model(&model.GeneralOutboundOrder{}).Where(match("target_storage_location"), key).Where("status IN ?", pending),
		db.Model(&model.GeneralReturnOrderItem{}).
			Joins("JOIN general_return_orders ON general_return_orders.id = general_return_order_items.order_id").
			Where(match("general_return_order_items.target_storage_location"), key).
			Where("general_return_orders.status IN ?", pending),
		db.Model(&model.IntangibleOutboundOrder{}).Where(match("target_storage_location"), key).
			Where("status IN ? OR EXISTS (SELECT 1 FROM intangible_outbound_order_items i WHERE i.order_id = intangible_outbound_orders.id AND i.assigned_quantity > i.returned_quantity)", pending),
	}
	for _, query := range queries {
		var count int64
		if err := query.Count(&count).Error; err != nil {
			return false, fmt.Errorf("校验存放位置引用失败: %w", err)
		}
		if count > 0 {
			return true, nil
		}
	}
	var workflows []model.WorkflowInstance
	if err := db.Select("form_data").Where("status = ?", model.WorkflowStatusPending).Find(&workflows).Error; err != nil {
		return false, err
	}
	for _, workflow := range workflows {
		if storageLocationFormReferences(map[string]interface{}(workflow.FormData), key) {
			return true, nil
		}
	}
	return false, nil
}

func storageLocationFormReferences(value interface{}, name string) bool {
	switch data := value.(type) {
	case map[string]interface{}:
		for key, child := range data {
			if strings.HasSuffix(strings.ToLower(key), "location") {
				if location, ok := child.(string); ok && strings.EqualFold(strings.TrimSpace(location), name) {
					return true
				}
			}
			if storageLocationFormReferences(child, name) {
				return true
			}
		}
	case []interface{}:
		for _, child := range data {
			if storageLocationFormReferences(child, name) {
				return true
			}
		}
	}
	return false
}
