package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func toInt64Slice(value any) []int64 {
	var result []int64
	switch typed := value.(type) {
	case []int64:
		return append(result, typed...)
	case model.Int64List:
		return append(result, typed...)
	case []string:
		for _, item := range typed {
			if id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64); err == nil {
				result = append(result, id)
			}
		}
	case []any:
		for _, item := range typed {
			switch value := item.(type) {
			case float64:
				result = append(result, int64(value))
			case json.Number:
				if id, err := value.Int64(); err == nil {
					result = append(result, id)
				}
			case int64:
				result = append(result, value)
			case int:
				result = append(result, int64(value))
			case string:
				if id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
					result = append(result, id)
				}
			}
		}
	}
	return result
}

func parseTimeFlexible(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("empty date")
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04:05", time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析日期: %s", value)
}

func workflowActionAtomic(db *gorm.DB, fn func(*gorm.DB) error) error {
	if db == nil {
		return errors.New("workflow action transaction is required")
	}
	return fn(db)
}

func lifecycleString(fd model.FormData, key string) string {
	if fd == nil {
		return ""
	}
	value := strings.TrimSpace(fmt.Sprintf("%v", fd[key]))
	if value == "<nil>" {
		return ""
	}
	return value
}

func lifecycleFloat(fd model.FormData, key string) float64 {
	if fd == nil {
		return 0
	}
	switch value := fd[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		// FormData 反序列化使用 UseNumber，JSON 数字会以 json.Number 存储
		parsed, _ := value.Float64()
		return parsed
	case string:
		var parsed float64
		_, _ = fmt.Sscanf(strings.TrimSpace(value), "%f", &parsed)
		return parsed
	default:
		return 0
	}
}

func int64PtrIfPositive(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
}

type intangibleActiveAssignment struct {
	ItemID                int64
	AssetID               int64
	RemainingQuantity     int
	TargetUserID          *int64
	TargetDepartmentID    *int64
	TargetStorageLocation string
}

func loadIntangibleActiveAssignments(db *gorm.DB, assetIDs []int64) ([]intangibleActiveAssignment, error) {
	if len(assetIDs) == 0 {
		return nil, nil
	}
	var rows []intangibleActiveAssignment
	err := db.Table("intangible_outbound_order_items AS oi").
		Select("oi.id AS item_id, oi.asset_id, (oi.assigned_quantity - oi.returned_quantity) AS remaining_quantity, o.target_user_id, o.target_department_id, o.target_storage_location").
		Joins("JOIN intangible_outbound_orders AS o ON o.id = oi.order_id").
		Where("oi.asset_id IN ? AND oi.assigned_quantity > oi.returned_quantity AND o.status = ?", assetIDs, model.WorkflowStatusCompleted).
		Order("oi.created_at ASC").Scan(&rows).Error
	return rows, err
}

func completeAdminInboundWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	if workflow.BusinessType != model.BusinessTypeAdminInbound && workflow.BusinessType != model.BusinessTypeAdminInboundLowValue {
		return fmt.Errorf("workflow %s is not admin inbound", workflow.ID)
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		assetNo := lifecycleString(workflow.FormData, "asset_no")
		if assetNo == "" {
			assetNo = fmt.Sprintf("XZ-%d", util.GenerateID())
		}
		purchasePrice := lifecycleFloat(workflow.FormData, "purchase_price")
		assetLevel := model.ResolveAssetLevelWithDB(tx, purchasePrice)
		asset := model.AdminAsset{
			ID:             util.GenerateID(),
			AssetNo:        assetNo,
			Category:       lifecycleString(workflow.FormData, "category"),
			Name:           lifecycleString(workflow.FormData, "name"),
			Brand:          lifecycleString(workflow.FormData, "brand"),
			Model:          lifecycleString(workflow.FormData, "model"),
			Color:          lifecycleString(workflow.FormData, "color"),
			Size:           lifecycleString(workflow.FormData, "size"),
			Material:       lifecycleString(workflow.FormData, "material"),
			LocationDetail: lifecycleString(workflow.FormData, "location_detail"),
			SN:             lifecycleString(workflow.FormData, "sn"),
			Status:         "idle",
			Location:       lifecycleString(workflow.FormData, "location"),
			PurchasePrice:  purchasePrice,
			AssetLevel:     assetLevel,
			IsFixedAsset:   assetLevel == model.AssetLevelFixed,
			FinanceAssetNo: lifecycleString(workflow.FormData, "finance_asset_no"),
			OriginalValue:  lifecycleFloat(workflow.FormData, "original_value"),
			NetValue:       lifecycleFloat(workflow.FormData, "net_value"),
			Remark:         lifecycleString(workflow.FormData, "remark"),
		}
		if strings.TrimSpace(asset.Category) == "" {
			asset.Category = "other"
		}
		if strings.TrimSpace(asset.Name) == "" {
			return fmt.Errorf("行政资产名称不能为空")
		}
		if err := tx.Create(&asset).Error; err != nil {
			return err
		}
		order := model.AdminInboundOrder{
			ID:          util.GenerateID(),
			OrderNo:     workflow.ID,
			Status:      model.WorkflowStatusCompleted,
			Source:      "workflow",
			InitiatorID: workflow.InitiatorID,
			WorkflowID:  workflow.ID,
			Remark:      lifecycleString(workflow.FormData, "remark"),
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		item := model.AdminInboundOrderItem{
			ID:            util.GenerateID(),
			OrderID:       order.ID,
			AssetID:       asset.ID,
			AssetNo:       asset.AssetNo,
			Name:          asset.Name,
			PurchasePrice: asset.PurchasePrice,
			SupplierID:    asset.SupplierID,
		}
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		flow := model.AdminAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   "inbound",
			OrderID:    &order.ID,
			OperatorID: operatorID,
			Reason:     "行政资产入库",
			Remark:     fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		}
		return tx.Create(&flow).Error
	})
}

func completeAdminCheckoutWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	targetUserID := toInt64Value(workflow.FormData["target_user_id"])
	targetDeptID := toInt64Value(workflow.FormData["target_department_id"])
	location := lifecycleString(workflow.FormData, "target_location")
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var asset model.AdminAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		if targetUserID <= 0 {
			return fmt.Errorf("领用人不能为空")
		}
		updates := map[string]interface{}{
			"status":              "in_use",
			"responsible_user_id": targetUserID,
			"responsible_dept_id": int64PtrIfPositive(targetDeptID),
		}
		if location != "" {
			updates["location"] = location
		}
		if err := tx.Model(&asset).Updates(updates).Error; err != nil {
			return err
		}
		order := model.AdminOutboundOrder{
			ID:                 util.GenerateID(),
			OrderNo:            workflow.ID,
			Status:             model.WorkflowStatusCompleted,
			ApplicantID:        workflow.InitiatorID,
			TargetUserID:       &targetUserID,
			TargetDepartmentID: int64PtrIfPositive(targetDeptID),
			TargetLocation:     location,
			WorkflowID:         workflow.ID,
			Remark:             lifecycleString(workflow.FormData, "remark"),
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.AdminOutboundOrderItem{ID: util.GenerateID(), OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.AdminAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "checkout", OrderID: &order.ID, ToUserID: &targetUserID, ToDeptID: int64PtrIfPositive(targetDeptID), OperatorID: operatorID, Remark: fmt.Sprintf("流程#%s", workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeAdminReturnWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64, inspections ...map[string]interface{}) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	inspection := map[string]interface{}{}
	if len(inspections) > 0 && inspections[0] != nil {
		inspection = inspections[0]
	}
	location := strings.TrimSpace(fmt.Sprintf("%v", inspection["location"]))
	if location == "" || location == "<nil>" {
		location = lifecycleString(workflow.FormData, "location")
	}
	disposition := strings.TrimSpace(fmt.Sprintf("%v", inspection["disposition"]))
	if disposition == "" || disposition == "<nil>" {
		disposition = lifecycleString(workflow.FormData, "disposition")
	}
	if disposition == "" {
		disposition = "restock"
	}
	conditionReport := strings.TrimSpace(fmt.Sprintf("%v", inspection["condition_report"]))
	if conditionReport == "" || conditionReport == "<nil>" {
		conditionReport = lifecycleString(workflow.FormData, "condition_report")
	}
	if conditionReport == "" {
		return fmt.Errorf("行政资产退回必须填写验收说明")
	}
	if disposition != "restock" && disposition != "repair" && disposition != "scrap" && disposition != "missing" {
		return fmt.Errorf("退回去向必须是重新入库、维修、报废或缺失")
	}
	if disposition == "restock" && location == "" {
		return fmt.Errorf("重新入库必须选择归库位置")
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.AdminReturnOrder{}).Where("workflow_id = ?", workflow.ID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		var asset model.AdminAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		fromUserID := asset.ResponsibleUserID
		statusByDisposition := map[string]string{"restock": "idle", "repair": "maintenance", "scrap": "scrapped", "missing": "missing"}
		updates := map[string]interface{}{"status": statusByDisposition[disposition], "responsible_user_id": nil, "responsible_dept_id": nil}
		if disposition == "restock" && location != "" {
			updates["location"] = location
		}
		if err := tx.Model(&asset).Updates(updates).Error; err != nil {
			return err
		}
		order := model.AdminReturnOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, ReturnerID: workflow.InitiatorID, HandlerID: &operatorID, ConditionReport: conditionReport, WorkflowID: workflow.ID, Remark: lifecycleString(workflow.FormData, "remark")}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.AdminReturnOrderItem{ID: util.GenerateID(), OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name, Disposition: disposition, ConditionReport: conditionReport}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.AdminAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "return", OrderID: &order.ID, FromUserID: fromUserID, OperatorID: operatorID, Remark: fmt.Sprintf("验收分流[%s]：%s（流程#%s）", disposition, conditionReport, workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeAdminScrapWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	reason := lifecycleString(workflow.FormData, "reason")
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var asset model.AdminAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		if err := tx.Model(&asset).Update("status", "scrapped").Error; err != nil {
			return err
		}
		order := model.AdminScrapOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, InitiatorID: workflow.InitiatorID, WorkflowID: workflow.ID, Remark: reason}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.AdminScrapOrderItem{ID: util.GenerateID(), OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name, ScrapReason: reason, OriginalValue: asset.OriginalValue, NetValue: asset.NetValue}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.AdminAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "scrap", OrderID: &order.ID, OperatorID: operatorID, Reason: reason, Remark: fmt.Sprintf("流程#%s", workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeAdminConsumableApplyWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	itemID := workflow.BusinessID
	if itemID <= 0 {
		itemID = toInt64Value(workflow.FormData["item_id"])
	}
	quantity := int(toInt64Value(workflow.FormData["quantity"]))
	targetUserID := toInt64Value(workflow.FormData["target_user_id"])
	if targetUserID <= 0 {
		targetUserID = workflow.InitiatorID
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var item model.AdminConsumableItem
		if err := tx.First(&item, itemID).Error; err != nil {
			return err
		}
		var stock model.AdminConsumableStock
		if err := tx.Where("item_id = ?", itemID).First(&stock).Error; err != nil {
			return err
		}
		if quantity <= 0 {
			return fmt.Errorf("领用数量必须大于0")
		}
		if stock.StockQuantity < quantity {
			return fmt.Errorf("库存不足，当前库存 %d", stock.StockQuantity)
		}
		if err := tx.Model(&stock).Update("stock_quantity", stock.StockQuantity-quantity).Error; err != nil {
			return err
		}
		order := model.AdminConsumableOutboundOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, ApplicantID: workflow.InitiatorID, TargetUserID: &targetUserID, WorkflowID: workflow.ID, Remark: lifecycleString(workflow.FormData, "remark")}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.AdminConsumableOutboundOrderItem{ID: util.GenerateID(), OrderID: order.ID, ItemID: item.ID, ItemName: item.Name, Quantity: quantity, ApprovedQuantity: quantity}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.AdminConsumableFlow{ID: util.GenerateID(), ItemID: item.ID, FlowType: "checkout", OrderID: &order.ID, UserID: &targetUserID, OperatorID: operatorID, Quantity: -quantity, Remark: fmt.Sprintf("流程#%s", workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeAdminConsumableInboundWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil || workflow.BusinessType != model.BusinessTypeAdminConsumableInbound {
		return fmt.Errorf("invalid admin consumable inbound workflow")
	}
	itemID := workflow.BusinessID
	if itemID <= 0 {
		itemID = toInt64Value(workflow.FormData["item_id"])
	}
	quantity := int(toInt64Value(workflow.FormData["quantity"]))
	unitPrice := lifecycleFloat(workflow.FormData, "unit_price")
	if itemID <= 0 || quantity <= 0 || unitPrice < 0 {
		return fmt.Errorf("采购入库数据不完整")
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.AdminConsumableInboundOrder{}).Where("workflow_id = ?", workflow.ID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		var item model.AdminConsumableItem
		if err := tx.First(&item, itemID).Error; err != nil {
			return err
		}
		var stock model.AdminConsumableStock
		if err := tx.Where("item_id = ?", itemID).First(&stock).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			stock = model.AdminConsumableStock{ID: util.GenerateID(), ItemID: itemID}
			if err := tx.Create(&stock).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&stock).UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", quantity)).Error; err != nil {
			return err
		}
		order := model.AdminConsumableInboundOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, InitiatorID: workflow.InitiatorID, WorkflowID: workflow.ID, Remark: lifecycleString(workflow.FormData, "remark")}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.AdminConsumableInboundOrderItem{ID: util.GenerateID(), OrderID: order.ID, ItemID: item.ID, ItemName: item.Name, Quantity: quantity, UnitPrice: unitPrice}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.AdminConsumableFlow{ID: util.GenerateID(), ItemID: item.ID, FlowType: "inbound", OrderID: &order.ID, OperatorID: operatorID, Quantity: quantity, Remark: fmt.Sprintf("采购验收入库（流程#%s）", workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeAdminConsumableReturnWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64, inspection map[string]interface{}) error {
	if workflow == nil || workflow.BusinessType != model.BusinessTypeAdminConsumableReturn {
		return fmt.Errorf("invalid admin consumable return workflow")
	}
	itemID := workflow.BusinessID
	if itemID <= 0 {
		itemID = toInt64Value(workflow.FormData["item_id"])
	}
	quantity := int(toInt64Value(workflow.FormData["quantity"]))
	returnerID := toInt64Value(workflow.FormData["target_user_id"])
	if returnerID <= 0 {
		returnerID = workflow.InitiatorID
	}
	disposition := lifecycleString(workflow.FormData, "disposition")
	if value := strings.TrimSpace(fmt.Sprintf("%v", inspection["disposition"])); value != "" && value != "<nil>" {
		disposition = value
	}
	conditionReport := strings.TrimSpace(fmt.Sprintf("%v", inspection["condition_report"]))
	if conditionReport == "<nil>" {
		conditionReport = ""
	}
	if conditionReport == "" {
		return fmt.Errorf("退回验收必须填写验收说明")
	}
	if disposition != "restock" && disposition != "repair" && disposition != "scrap" && disposition != "missing" {
		return fmt.Errorf("退回去向必须是重新入库、维修、报废或缺失")
	}
	if itemID <= 0 || quantity <= 0 {
		return fmt.Errorf("退回数据不完整")
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.AdminConsumableReturnOrder{}).Where("workflow_id = ?", workflow.ID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		var item model.AdminConsumableItem
		if err := tx.First(&item, itemID).Error; err != nil {
			return err
		}
		if !item.Returnable {
			return fmt.Errorf("该耗材不支持退回")
		}
		if disposition == "repair" && !item.Repairable {
			return fmt.Errorf("该耗材不支持维修分流")
		}
		var holding int64
		if err := tx.Model(&model.AdminConsumableFlow{}).
			Select("COALESCE(SUM(CASE WHEN flow_type = 'checkout' THEN -quantity WHEN flow_type = 'return' THEN -quantity ELSE 0 END), 0)").
			Where("item_id = ? AND user_id = ?", itemID, returnerID).Scan(&holding).Error; err != nil {
			return err
		}
		if holding < int64(quantity) {
			return fmt.Errorf("退回数量超过当前持有数量，当前可退 %d", holding)
		}
		var stock model.AdminConsumableStock
		if err := tx.Where("item_id = ?", itemID).First(&stock).Error; err != nil {
			return err
		}
		if disposition == "restock" {
			if err := tx.Model(&stock).UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", quantity)).Error; err != nil {
				return err
			}
		}
		order := model.AdminConsumableReturnOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, ReturnerID: returnerID, HandlerID: &operatorID, WorkflowID: workflow.ID, Remark: lifecycleString(workflow.FormData, "remark")}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		acceptedQuantity, missingQuantity := quantity, 0
		if disposition == "missing" {
			acceptedQuantity, missingQuantity = 0, quantity
		}
		orderItem := model.AdminConsumableReturnOrderItem{ID: util.GenerateID(), OrderID: order.ID, ItemID: item.ID, ItemName: item.Name, Quantity: quantity, AcceptedQuantity: acceptedQuantity, MissingQuantity: missingQuantity, Disposition: disposition, ConditionReport: conditionReport}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.AdminConsumableFlow{ID: util.GenerateID(), ItemID: item.ID, FlowType: "return", OrderID: &order.ID, UserID: &returnerID, OperatorID: operatorID, Quantity: quantity, Remark: fmt.Sprintf("退回验收分流[%s]：%s（流程#%s）", disposition, conditionReport, workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeAdminConsumableScrapWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	itemID := workflow.BusinessID
	if itemID <= 0 {
		itemID = toInt64Value(workflow.FormData["item_id"])
	}
	quantity := int(toInt64Value(workflow.FormData["quantity"]))
	reason := lifecycleString(workflow.FormData, "reason")
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var item model.AdminConsumableItem
		if err := tx.First(&item, itemID).Error; err != nil {
			return err
		}
		var stock model.AdminConsumableStock
		if err := tx.Where("item_id = ?", itemID).First(&stock).Error; err != nil {
			return err
		}
		if quantity <= 0 {
			quantity = stock.StockQuantity
		}
		if quantity <= 0 {
			return fmt.Errorf("报废数量必须大于0")
		}
		if stock.StockQuantity < quantity {
			return fmt.Errorf("库存不足，当前库存 %d", stock.StockQuantity)
		}
		newQty := stock.StockQuantity - quantity
		if err := tx.Model(&stock).Update("stock_quantity", newQty).Error; err != nil {
			return err
		}
		if newQty == 0 {
			if err := tx.Model(&item).Update("enabled", false).Error; err != nil {
				return err
			}
		}
		flow := model.AdminConsumableFlow{ID: util.GenerateID(), ItemID: item.ID, FlowType: "scrap", OperatorID: operatorID, Quantity: -quantity, Remark: fmt.Sprintf("报废: %s（流程#%s）", reason, workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeIntangibleInboundWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.IntangibleInboundOrder{}).Where("workflow_id = ?", workflow.ID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		assetNo := lifecycleString(workflow.FormData, "asset_no")
		if assetNo == "" {
			assetNo = fmt.Sprintf("WX-%d", util.GenerateID())
		}
		asset := model.IntangibleAsset{
			ID:               util.GenerateID(),
			AssetNo:          assetNo,
			Category:         lifecycleString(workflow.FormData, "category"),
			Name:             lifecycleString(workflow.FormData, "name"),
			Version:          lifecycleString(workflow.FormData, "version"),
			Description:      lifecycleString(workflow.FormData, "description"),
			LicenseKey:       lifecycleString(workflow.FormData, "license_key"),
			RegistrationNo:   lifecycleString(workflow.FormData, "registration_no"),
			LicensedQuantity: int(toInt64Value(workflow.FormData["licensed_quantity"])),
			Scope:            lifecycleString(workflow.FormData, "scope"),
			PurchasePrice:    lifecycleFloat(workflow.FormData, "purchase_price"),
			SupplierID:       int64PtrIfPositive(toInt64Value(workflow.FormData["supplier_id"])),
			Status:           "idle",
			AccountUsername:  lifecycleString(workflow.FormData, "account_username"),
			AccountPassword:  lifecycleString(workflow.FormData, "account_password_encrypted"),
			AccountBalance:   lifecycleFloat(workflow.FormData, "account_balance"),
			BoundPhone:       lifecycleString(workflow.FormData, "bound_phone"),
			BoundEmail:       lifecycleString(workflow.FormData, "bound_email"),
			MembershipLevel:  lifecycleString(workflow.FormData, "membership_level"),
			RemainingCredits: int(toInt64Value(workflow.FormData["remaining_credits"])),
			Remark:           lifecycleString(workflow.FormData, "remark"),
		}
		if asset.Category == "" {
			asset.Category = "software_license"
		}
		if asset.Name == "" {
			return fmt.Errorf("无形资产名称不能为空")
		}
		if asset.LicensedQuantity <= 0 {
			asset.LicensedQuantity = 1
		}
		for key, target := range map[string]**time.Time{
			"registered_date":       &asset.RegisteredDate,
			"expiry_date":           &asset.ExpiryDate,
			"purchase_date":         &asset.PurchaseDate,
			"membership_start_date": &asset.MembershipStartDate,
		} {
			if value := lifecycleString(workflow.FormData, key); value != "" {
				if parsed, err := parseTimeFlexible(value); err == nil {
					parsedCopy := parsed
					*target = &parsedCopy
				}
			}
		}
		if err := tx.Create(&asset).Error; err != nil {
			return err
		}
		order := model.IntangibleInboundOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, InitiatorID: workflow.InitiatorID, WorkflowID: workflow.ID, Remark: asset.Remark}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.IntangibleInboundOrderItem{ID: util.GenerateID(), OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name, LicenseKey: asset.LicenseKey, RegistrationNo: asset.RegistrationNo, ExpiryDate: asset.ExpiryDate, PurchasePrice: asset.PurchasePrice, SupplierID: asset.SupplierID}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.IntangibleAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "inbound", OrderID: &order.ID, WorkflowID: workflow.ID, OperatorID: operatorID, Quantity: asset.LicensedQuantity, Reason: "无形资产入库", Remark: fmt.Sprintf("流程#%s", workflow.DisplayNo())}
		return tx.Create(&flow).Error
	})
}

func completeIntangibleAssignWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	targetUserID := toInt64Value(workflow.FormData["target_user_id"])
	targetDeptID := toInt64Value(workflow.FormData["target_department_id"])
	targetStorageLocation := lifecycleString(workflow.FormData, "target_storage_location")
	qty := int(toInt64Value(workflow.FormData["assigned_quantity"]))
	if qty <= 0 {
		qty = 1
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var asset model.IntangibleAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		targetCount := 0
		if targetUserID > 0 {
			targetCount++
		}
		if targetDeptID > 0 {
			targetCount++
		}
		if targetStorageLocation != "" {
			targetCount++
		}
		if targetCount != 1 {
			return fmt.Errorf("授权必须且只能选择一个去向")
		}
		order := model.IntangibleOutboundOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, ApplicantID: workflow.InitiatorID, TargetUserID: int64PtrIfPositive(targetUserID), TargetDepartmentID: int64PtrIfPositive(targetDeptID), TargetStorageLocation: targetStorageLocation, WorkflowID: workflow.ID, Remark: lifecycleString(workflow.FormData, "remark")}
		created := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "order_no"}}, DoNothing: true}).Create(&order)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected == 0 {
			return nil
		}
		updated := tx.Model(&model.IntangibleAsset{}).
			Where("id = ? AND (licensed_quantity <= 0 OR assigned_quantity + ? <= licensed_quantity)", asset.ID, qty).
			Updates(map[string]interface{}{
				"assigned_quantity": gorm.Expr("assigned_quantity + ?", qty),
				"status":            "in_use",
			})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return fmt.Errorf("授权数量不足")
		}
		if err := tx.First(&asset, asset.ID).Error; err != nil {
			return err
		}
		orderItem := model.IntangibleOutboundOrderItem{ID: util.GenerateID(), OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name, AssignedQuantity: qty}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.IntangibleAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "assign", OrderID: &order.ID, WorkflowID: workflow.ID, ToUserID: int64PtrIfPositive(targetUserID), ToDeptID: int64PtrIfPositive(targetDeptID), ToStorageLocation: targetStorageLocation, OperatorID: operatorID, Quantity: qty, Remark: fmt.Sprintf("授权数量 %d，流程#%s", qty, workflow.DisplayNo())}
		if err := tx.Create(&flow).Error; err != nil {
			return err
		}
		return syncIntangibleLegacyResponsibility(tx, asset.ID)
	})
}

func completeIntangibleReturnWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	qty := int(toInt64Value(workflow.FormData["returned_quantity"]))
	allocationItemID := toInt64Value(workflow.FormData["allocation_item_id"])
	if qty <= 0 {
		qty = 1
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var asset model.IntangibleAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		var allocation model.IntangibleOutboundOrderItem
		if allocationItemID > 0 {
			if err := tx.First(&allocation, allocationItemID).Error; err != nil {
				return err
			}
		} else {
			rows, err := loadIntangibleActiveAssignments(tx, []int64{asset.ID})
			if err != nil || len(rows) != 1 {
				return fmt.Errorf("必须选择要回收的具体授权明细")
			}
			if err := tx.First(&allocation, rows[0].ItemID).Error; err != nil {
				return err
			}
		}
		if allocation.AssetID != asset.ID {
			return fmt.Errorf("回收数量超过该去向剩余授权数量")
		}
		var outbound model.IntangibleOutboundOrder
		if err := tx.First(&outbound, allocation.OrderID).Error; err != nil {
			return err
		}
		postingKey := workflow.ID + ":return"
		flow := model.IntangibleAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "return", OrderID: &outbound.ID, WorkflowID: workflow.ID, PostingKey: &postingKey, FromUserID: outbound.TargetUserID, FromDeptID: outbound.TargetDepartmentID, FromStorageLocation: outbound.TargetStorageLocation, OperatorID: operatorID, Quantity: qty, Remark: fmt.Sprintf("回收数量 %d，流程#%s", qty, workflow.DisplayNo())}
		created := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "posting_key"}}, DoNothing: true}).Create(&flow)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected == 0 {
			return nil
		}
		allocationUpdate := tx.Model(&model.IntangibleOutboundOrderItem{}).
			Where("id = ? AND returned_quantity + ? <= assigned_quantity", allocation.ID, qty).
			UpdateColumn("returned_quantity", gorm.Expr("returned_quantity + ?", qty))
		if allocationUpdate.Error != nil {
			return allocationUpdate.Error
		}
		if allocationUpdate.RowsAffected != 1 {
			return fmt.Errorf("回收数量超过该去向剩余授权数量")
		}
		assetUpdate := tx.Model(&model.IntangibleAsset{}).
			Where("id = ? AND assigned_quantity >= ?", asset.ID, qty).
			Updates(map[string]interface{}{
				"assigned_quantity": gorm.Expr("assigned_quantity - ?", qty),
				"status":            gorm.Expr("CASE WHEN assigned_quantity - ? = 0 THEN ? ELSE status END", qty, "idle"),
			})
		if assetUpdate.Error != nil {
			return assetUpdate.Error
		}
		if assetUpdate.RowsAffected != 1 {
			return fmt.Errorf("资产剩余授权数量不足")
		}
		return syncIntangibleLegacyResponsibility(tx, asset.ID)
	})
}

func completeIntangibleScrapWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = toInt64Value(workflow.FormData["asset_id"])
	}
	reason := lifecycleString(workflow.FormData, "reason")
	quantity := int(toInt64Value(workflow.FormData["scrap_quantity"]))
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.IntangibleScrapOrder{}).Where("workflow_id = ?", workflow.ID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		var asset model.IntangibleAsset
		if err := tx.First(&asset, assetID).Error; err != nil {
			return err
		}
		available := asset.LicensedQuantity - asset.AssignedQuantity
		if quantity <= 0 {
			quantity = available
		}
		if quantity <= 0 || quantity > available {
			return fmt.Errorf("注销数量超过未占用数量，当前可注销 %d", available)
		}
		newLicensed := asset.LicensedQuantity - quantity
		newStatus := "idle"
		if newLicensed == 0 {
			newStatus = "disposed"
		} else if asset.AssignedQuantity > 0 {
			newStatus = "in_use"
		}
		if err := tx.Model(&asset).Updates(map[string]interface{}{"status": newStatus, "licensed_quantity": newLicensed}).Error; err != nil {
			return err
		}
		order := model.IntangibleScrapOrder{ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.WorkflowStatusCompleted, InitiatorID: workflow.InitiatorID, WorkflowID: workflow.ID, Remark: reason}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		orderItem := model.IntangibleScrapOrderItem{ID: util.GenerateID(), OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name, ScrapReason: reason, Quantity: quantity}
		if err := tx.Create(&orderItem).Error; err != nil {
			return err
		}
		flow := model.IntangibleAssetFlow{ID: util.GenerateID(), AssetID: asset.ID, FlowType: "scrap", OrderID: &order.ID, WorkflowID: workflow.ID, OperatorID: operatorID, Quantity: -quantity, Reason: reason, Remark: fmt.Sprintf("流程#%s", workflow.DisplayNo())}
		if err := tx.Create(&flow).Error; err != nil {
			return err
		}
		return syncIntangibleLegacyResponsibility(tx, asset.ID)
	})
}

func syncIntangibleLegacyResponsibility(tx *gorm.DB, assetID int64) error {
	rows, err := loadIntangibleActiveAssignments(tx, []int64{assetID})
	if err != nil {
		return err
	}
	updates := map[string]interface{}{"responsible_user_id": nil, "responsible_dept_id": nil, "responsible_storage_location": ""}
	if len(rows) == 1 {
		updates["responsible_user_id"] = rows[0].TargetUserID
		updates["responsible_dept_id"] = rows[0].TargetDepartmentID
		updates["responsible_storage_location"] = rows[0].TargetStorageLocation
	}
	return tx.Model(&model.IntangibleAsset{}).Where("id = ?", assetID).Updates(updates).Error
}

func completeGeneralScrapWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	if workflow.BusinessType != model.BusinessTypeGeneralScrap {
		return fmt.Errorf("workflow %s is not general scrap", workflow.ID)
	}
	itemID := workflow.BusinessID
	if itemID <= 0 {
		itemID = toInt64Value(workflow.FormData["item_id"])
	}
	if itemID <= 0 {
		return fmt.Errorf("通用资产不能为空")
	}
	quantity := int(toInt64Value(workflow.FormData["quantity"]))
	batchIDs := toInt64Slice(workflow.FormData["batch_ids"])
	unitIDs := toInt64Slice(workflow.FormData["unit_ids"])
	reason := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["reason"]))
	if reason == "" || reason == "<nil>" {
		reason = "报废"
	}

	if quantity <= 0 {
		return fmt.Errorf("报废数量必须大于0")
	}
	return NewGeneralInventoryService(db).PostScrap(GeneralScrapPosting{
		PostingKey: workflow.ID + ":scrap", ItemID: itemID, Quantity: quantity,
		BatchIDs: batchIDs, UnitIDs: unitIDs, OperatorID: operatorID, Reason: fmt.Sprintf("%s（流程#%s）", reason, workflow.DisplayNo()),
	})
}
