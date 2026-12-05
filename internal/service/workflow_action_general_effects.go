package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
)

func toTrimmedStringValue(value any) string {
	text := strings.TrimSpace(fmt.Sprintf("%v", value))
	if text == "<nil>" {
		return ""
	}
	return text
}

func formDataFloat64(data map[string]any, key string) float64 {
	if data == nil {
		return 0
	}
	switch value := data[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		parsed, _ := value.Float64()
		return parsed
	case string:
		parsed, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return parsed
	default:
		return 0
	}
}

type generalHoldingRow struct {
	ItemID   int64
	Quantity int
}

func validateGeneralReturnQuantities(db *gorm.DB, userID int64, requestQty map[int64]int) error {
	if len(requestQty) == 0 {
		return errors.New("退回明细为空")
	}
	var rows []generalHoldingRow
	if err := db.Model(&model.GeneralFlow{}).
		Select("item_id, SUM(CASE WHEN flow_type = ? THEN quantity WHEN flow_type = ? THEN -quantity ELSE 0 END) AS quantity", model.GeneralFlowTypeIssue, model.GeneralFlowTypeReturn).
		Where("user_id = ?", userID).Group("item_id").Scan(&rows).Error; err != nil {
		return err
	}
	available := make(map[int64]int, len(rows))
	for _, row := range rows {
		available[row.ItemID] = row.Quantity
	}
	for itemID, quantity := range requestQty {
		if available[itemID] < quantity {
			return fmt.Errorf("资产 %d 可退数量不足", itemID)
		}
	}
	return nil
}

func applyGeneralAssignApproval(db *gorm.DB, workflow *model.WorkflowInstance, formData map[string]interface{}) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	if lifecycleString(workflow.FormData, "order_model") == "general_outbound" {
		return applyGeneralOutboundApproval(db, workflow)
	}
	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}
	if orderID == 0 {
		return fmt.Errorf("missing order id")
	}
	approvedMap := parseGeneralApprovedQuantities(formData)
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralOrder
		if err := tx.Preload("Items").First(&order, orderID).Error; err != nil {
			return err
		}
		if order.Status != model.GeneralOrderStatusPending && order.Status != model.GeneralOrderStatusApproved {
			return fmt.Errorf("order not pending")
		}
		if len(order.Items) == 0 {
			return fmt.Errorf("order items empty")
		}
		itemIDs := make([]int64, 0, len(order.Items))
		for _, item := range order.Items {
			itemIDs = append(itemIDs, item.ItemID)
		}
		var stocks []model.GeneralStock
		if err := tx.Where("item_id IN ?", itemIDs).Find(&stocks).Error; err != nil {
			return err
		}
		stockMap := map[int64]*model.GeneralStock{}
		for i := range stocks {
			stockMap[stocks[i].ItemID] = &stocks[i]
		}

		for i := range order.Items {
			approvedQty := order.Items[i].ApprovedQuantity
			if v, ok := approvedMap[order.Items[i].ItemID]; ok {
				approvedQty = v
			}
			if approvedQty > order.Items[i].Quantity {
				approvedQty = order.Items[i].Quantity
			}
			if approvedQty < 0 {
				approvedQty = 0
			}
			order.Items[i].ApprovedQuantity = approvedQty
			stock := stockMap[order.Items[i].ItemID]
			if stock == nil {
				return fmt.Errorf("库存不存在")
			}
			if stock.StockQuantity < approvedQty {
				return fmt.Errorf("库存不足")
			}
		}

		for i := range order.Items {
			if err := tx.Model(&model.GeneralOrderItem{}).Where("id = ?", order.Items[i].ID).
				Update("approved_quantity", order.Items[i].ApprovedQuantity).Error; err != nil {
				return err
			}
		}
		return tx.Model(&model.GeneralOrder{}).Where("id = ?", order.ID).
			Updates(map[string]interface{}{"status": model.GeneralOrderStatusApproved}).Error
	})
}

func completeGeneralAssignWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	if lifecycleString(workflow.FormData, "order_model") == "general_outbound" {
		return completeGeneralOutboundWorkflow(db, workflow, operatorID)
	}
	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}
	if orderID == 0 {
		return fmt.Errorf("missing order id")
	}
	approvedMap := parseGeneralApprovedQuantities(workflow.FormData)
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralOrder
		if err := tx.Preload("Items").First(&order, orderID).Error; err != nil {
			return err
		}
		if order.Status != model.GeneralOrderStatusPending && order.Status != model.GeneralOrderStatusApproved {
			return fmt.Errorf("order not pending")
		}
		if len(order.Items) == 0 {
			return fmt.Errorf("order items empty")
		}
		itemIDs := make([]int64, 0, len(order.Items))
		for _, item := range order.Items {
			itemIDs = append(itemIDs, item.ItemID)
		}
		var stocks []model.GeneralStock
		if err := tx.Where("item_id IN ?", itemIDs).Find(&stocks).Error; err != nil {
			return err
		}
		stockMap := map[int64]*model.GeneralStock{}
		for i := range stocks {
			stockMap[stocks[i].ItemID] = &stocks[i]
		}

		for i := range order.Items {
			approvedQty := order.Items[i].ApprovedQuantity
			if v, ok := approvedMap[order.Items[i].ItemID]; ok {
				approvedQty = v
			}
			if approvedQty > order.Items[i].Quantity {
				approvedQty = order.Items[i].Quantity
			}
			if approvedQty < 0 {
				approvedQty = 0
			}
			order.Items[i].ApprovedQuantity = approvedQty
			stock := stockMap[order.Items[i].ItemID]
			if stock == nil {
				return fmt.Errorf("库存不存在")
			}
			if stock.StockQuantity < approvedQty {
				return fmt.Errorf("库存不足")
			}
		}

		for i := range order.Items {
			if err := tx.Model(&model.GeneralOrderItem{}).Where("id = ?", order.Items[i].ID).
				Update("approved_quantity", order.Items[i].ApprovedQuantity).Error; err != nil {
				return err
			}
			stock := stockMap[order.Items[i].ItemID]
			if stock != nil {
				newQty := stock.StockQuantity - order.Items[i].ApprovedQuantity
				if newQty < 0 {
					return fmt.Errorf("库存不足")
				}
				if err := tx.Model(&model.GeneralStock{}).Where("id = ?", stock.ID).
					Update("stock_quantity", newQty).Error; err != nil {
					return err
				}
			}
			if order.Items[i].ApprovedQuantity > 0 {
				flow := model.GeneralFlow{
					ID:         util.GenerateID(),
					ItemID:     order.Items[i].ItemID,
					OrderID:    &order.ID,
					UserID:     &order.ApplicantID,
					FlowType:   model.GeneralFlowTypeIssue,
					Quantity:   order.Items[i].ApprovedQuantity,
					OperatorID: operatorID,
					Remark:     "通用资产发放确认",
				}
				if err := tx.Create(&flow).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&model.GeneralOrder{}).Where("id = ?", order.ID).
			Updates(map[string]interface{}{"status": model.GeneralOrderStatusCompleted}).Error
	})
}

func parseGeneralApprovedQuantities(formData map[string]interface{}) map[int64]int {
	result := map[int64]int{}
	if formData == nil {
		return result
	}
	itemsRaw, ok := formData["approved_items"]
	if !ok {
		itemsRaw = formData["items"]
	}
	list, ok := itemsRaw.([]interface{})
	if !ok {
		return result
	}
	for _, raw := range list {
		itemMap, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		itemID := toInt64Value(itemMap["item_id"])
		if itemID == 0 {
			itemID = toInt64Value(itemMap["id"])
		}
		if itemID == 0 {
			continue
		}
		qty := toInt64Value(itemMap["approved_quantity"])
		if qty == 0 {
			qty = toInt64Value(itemMap["quantity"])
		}
		if qty < 0 {
			qty = 0
		}
		result[itemID] = int(qty)
	}
	return result
}

func completeGeneralApplyWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64, formData map[string]interface{}) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}
	if orderID == 0 {
		return fmt.Errorf("missing order id")
	}

	approvedMap := parseGeneralApprovedQuantities(formData)
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralOrder
		if err := tx.Preload("Items").First(&order, orderID).Error; err != nil {
			return err
		}
		if order.Status != model.GeneralOrderStatusPending {
			return fmt.Errorf("order not pending")
		}
		if len(order.Items) == 0 {
			return fmt.Errorf("order items empty")
		}
		itemIDs := make([]int64, 0, len(order.Items))
		for _, item := range order.Items {
			itemIDs = append(itemIDs, item.ItemID)
		}
		var stocks []model.GeneralStock
		if err := tx.Where("item_id IN ?", itemIDs).Find(&stocks).Error; err != nil {
			return err
		}
		stockMap := map[int64]*model.GeneralStock{}
		for i := range stocks {
			stockMap[stocks[i].ItemID] = &stocks[i]
		}

		for i := range order.Items {
			approvedQty := order.Items[i].ApprovedQuantity
			if v, ok := approvedMap[order.Items[i].ItemID]; ok {
				approvedQty = v
			}
			if approvedQty > order.Items[i].Quantity {
				approvedQty = order.Items[i].Quantity
			}
			if approvedQty < 0 {
				approvedQty = 0
			}
			order.Items[i].ApprovedQuantity = approvedQty
			stock := stockMap[order.Items[i].ItemID]
			if stock == nil {
				return fmt.Errorf("库存不存在")
			}
			if stock.StockQuantity < approvedQty {
				return fmt.Errorf("库存不足")
			}
		}

		for i := range order.Items {
			if err := tx.Model(&model.GeneralOrderItem{}).Where("id = ?", order.Items[i].ID).
				Update("approved_quantity", order.Items[i].ApprovedQuantity).Error; err != nil {
				return err
			}
			stock := stockMap[order.Items[i].ItemID]
			if stock != nil {
				newQty := stock.StockQuantity - order.Items[i].ApprovedQuantity
				if newQty < 0 {
					return fmt.Errorf("库存不足")
				}
				if err := tx.Model(&model.GeneralStock{}).Where("id = ?", stock.ID).
					Update("stock_quantity", newQty).Error; err != nil {
					return err
				}
			}
			if order.Items[i].ApprovedQuantity > 0 {
				flow := model.GeneralFlow{
					ID:         util.GenerateID(),
					ItemID:     order.Items[i].ItemID,
					OrderID:    &order.ID,
					UserID:     &order.ApplicantID,
					FlowType:   model.GeneralFlowTypeIssue,
					Quantity:   order.Items[i].ApprovedQuantity,
					OperatorID: operatorID,
					Remark:     "领用发放",
				}
				if err := tx.Create(&flow).Error; err != nil {
					return err
				}
			}
		}

		return tx.Model(&model.GeneralOrder{}).Where("id = ?", order.ID).
			Updates(map[string]interface{}{"status": model.GeneralOrderStatusCompleted}).Error
	})
}

func completeGeneralReturnWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64, formData map[string]interface{}) error {
	if workflow == nil {
		return fmt.Errorf("workflow is nil")
	}
	if workflow.FormData != nil && toTrimmedStringValue(workflow.FormData["order_model"]) == "general_return_inspection" {
		return completeGeneralInspectionReturnWorkflow(db, workflow, operatorID, formData)
	}
	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}
	if orderID == 0 {
		return fmt.Errorf("missing order id")
	}

	approvedMap := parseGeneralApprovedQuantities(formData)
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralOrder
		if err := tx.Preload("Items").First(&order, orderID).Error; err != nil {
			return err
		}
		if order.Status != model.GeneralOrderStatusPending {
			return fmt.Errorf("order not pending")
		}
		if len(order.Items) == 0 {
			return fmt.Errorf("order items empty")
		}
		itemIDs := make([]int64, 0, len(order.Items))
		requestQty := map[int64]int{}
		for _, item := range order.Items {
			itemIDs = append(itemIDs, item.ItemID)
			approvedQty := item.ApprovedQuantity
			if v, ok := approvedMap[item.ItemID]; ok {
				approvedQty = v
			}
			if approvedQty > item.Quantity {
				approvedQty = item.Quantity
			}
			if approvedQty < 0 {
				approvedQty = 0
			}
			requestQty[item.ItemID] = approvedQty
		}
		if err := validateGeneralReturnQuantities(tx, order.ApplicantID, requestQty); err != nil {
			return err
		}

		var stocks []model.GeneralStock
		if err := tx.Where("item_id IN ?", itemIDs).Find(&stocks).Error; err != nil {
			return err
		}
		stockMap := map[int64]*model.GeneralStock{}
		for i := range stocks {
			stockMap[stocks[i].ItemID] = &stocks[i]
		}

		for i := range order.Items {
			approvedQty := requestQty[order.Items[i].ItemID]
			order.Items[i].ApprovedQuantity = approvedQty
			if err := tx.Model(&model.GeneralOrderItem{}).Where("id = ?", order.Items[i].ID).
				Update("approved_quantity", approvedQty).Error; err != nil {
				return err
			}
			stock := stockMap[order.Items[i].ItemID]
			if stock == nil {
				stock = &model.GeneralStock{ID: util.GenerateID(), ItemID: order.Items[i].ItemID}
				if err := tx.Create(stock).Error; err != nil {
					return err
				}
				stockMap[order.Items[i].ItemID] = stock
			}
			newQty := stock.StockQuantity + approvedQty
			if err := tx.Model(&model.GeneralStock{}).Where("id = ?", stock.ID).
				Update("stock_quantity", newQty).Error; err != nil {
				return err
			}
			if approvedQty > 0 {
				flow := model.GeneralFlow{
					ID:         util.GenerateID(),
					ItemID:     order.Items[i].ItemID,
					OrderID:    &order.ID,
					UserID:     &order.ApplicantID,
					FlowType:   model.GeneralFlowTypeReturn,
					Quantity:   approvedQty,
					OperatorID: operatorID,
					Remark:     "通用资产退回",
				}
				if err := tx.Create(&flow).Error; err != nil {
					return err
				}
			}
		}

		return tx.Model(&model.GeneralOrder{}).Where("id = ?", order.ID).
			Updates(map[string]interface{}{"status": model.GeneralOrderStatusCompleted}).Error
	})
}

func applyGeneralOutboundApproval(db *gorm.DB, workflow *model.WorkflowInstance) error {
	if workflow == nil {
		return errors.New("workflow is nil")
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralOutboundOrder
		if err := tx.Preload("Items").First(&order, workflow.BusinessID).Error; err != nil {
			return err
		}
		if order.Status == model.GeneralOrderStatusApproved || order.Status == model.GeneralOrderStatusCompleted {
			return nil
		}
		if order.Status != model.GeneralOrderStatusPending {
			return errors.New("order not pending")
		}
		if len(order.Items) == 0 {
			return errors.New("order items empty")
		}
		return tx.Model(&order).Update("status", model.GeneralOrderStatusApproved).Error
	})
}

func completeGeneralInspectionReturnWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64, formData map[string]interface{}) error {
	if workflow == nil || operatorID <= 0 {
		return errors.New("退回验收参数无效")
	}
	decisions, err := parseGeneralInspectionDecisions(formData)
	if err != nil {
		return err
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralReturnOrder
		if err := tx.Preload("Items").First(&order, workflow.BusinessID).Error; err != nil {
			return err
		}
		if order.Status == model.GeneralOrderStatusCompleted {
			return nil
		}
		if order.Status != model.GeneralOrderStatusPending || len(order.Items) == 0 {
			return errors.New("退回单状态无效")
		}
		expected := make(map[int64]int, len(order.Items))
		for _, item := range order.Items {
			if item.AllocationID == nil || *item.AllocationID <= 0 || item.Disposition != "" {
				return errors.New("退回单验收明细无效")
			}
			expected[*item.AllocationID] += item.Quantity
		}
		actual := make(map[int64]int, len(decisions))
		for _, decision := range decisions {
			if _, exists := expected[decision.AllocationID]; !exists {
				return errors.New("验收包含不属于本退回单的资产")
			}
			actual[decision.AllocationID] += decision.Quantity
			if err := validateGeneralInspectionDecision(tx, decision); err != nil {
				return err
			}
		}
		for allocationID, quantity := range expected {
			if actual[allocationID] != quantity {
				return fmt.Errorf("分配记录%d必须完成全部%d件验收分流", allocationID, quantity)
			}
		}
		if err := NewGeneralInventoryService(tx).PostInspection(GeneralInspectionPosting{
			PostingKey: workflow.ID + ":inspection", ReturnOrderID: order.ID, OperatorID: operatorID, Items: decisions,
		}); err != nil {
			return err
		}
		return tx.Model(&order).Updates(map[string]interface{}{
			"status": model.GeneralOrderStatusCompleted, "handler_id": operatorID,
		}).Error
	})
}

func parseGeneralInspectionDecisions(formData map[string]interface{}) ([]GeneralInspectionItem, error) {
	return parseGeneralInspectionDecisionsForKey(formData, "inspection_items")
}

func parseGeneralInspectionDecisionsForKey(formData map[string]interface{}, key string) ([]GeneralInspectionItem, error) {
	if formData == nil {
		return nil, errors.New("必须填写逐项验收结果")
	}
	rows := normalizeGeneralWorkflowAssetList(formData[key])
	if len(rows) == 0 {
		return nil, errors.New("必须填写逐项验收结果")
	}
	decisions := make([]GeneralInspectionItem, 0, len(rows))
	for _, row := range rows {
		decision := GeneralInspectionItem{
			AllocationID: toInt64Value(row["allocation_id"]), Quantity: int(formDataFloat64(row, "quantity")),
			Disposition: toTrimmedStringValue(row["disposition"]), ConditionReport: toTrimmedStringValue(row["condition_report"]),
			TargetStorageLocation: toTrimmedStringValue(row["target_storage_location"]), Photos: generalInspectionPhotos(row["inspection_photos"]),
		}
		if decision.AllocationID <= 0 || decision.Quantity <= 0 || decision.Disposition == "" {
			return nil, errors.New("验收明细不完整")
		}
		decisions = append(decisions, decision)
	}
	return decisions, nil
}

func generalInspectionPhotos(raw interface{}) []string {
	photos := make([]string, 0)
	switch values := raw.(type) {
	case []interface{}:
		for _, value := range values {
			if photo := toTrimmedStringValue(value); photo != "" {
				photos = append(photos, photo)
			}
		}
	case []string:
		for _, value := range values {
			if photo := strings.TrimSpace(value); photo != "" {
				photos = append(photos, photo)
			}
		}
	}
	return photos
}

func validateGeneralInspectionDecision(tx *gorm.DB, decision GeneralInspectionItem) error {
	switch decision.Disposition {
	case model.GeneralDispositionRestock:
		if strings.TrimSpace(decision.TargetStorageLocation) == "" {
			return errors.New("重新入库必须选择存放位置")
		}
		locations, err := model.LoadPersonnelStorageLocationsWithDB(tx)
		if err != nil {
			return err
		}
		found := false
		for _, location := range locations {
			if location.Name == decision.TargetStorageLocation {
				found = true
				break
			}
		}
		if !found {
			return errors.New("重新入库的存放位置不存在")
		}
	case model.GeneralDispositionRepair:
		var allocation model.GeneralAssetAllocation
		if err := tx.Preload("Item").First(&allocation, decision.AllocationID).Error; err != nil {
			return err
		}
		var category model.AssetCategory
		if err := tx.Where("value = ?", allocation.Item.Category).First(&category).Error; err == nil && !category.Repairable {
			return fmt.Errorf("%s不可转维修", allocation.Item.Name)
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	case model.GeneralDispositionScrap, model.GeneralDispositionMissing, model.GeneralDispositionKeepBound:
	default:
		return errors.New("不支持的验收去向")
	}
	return nil
}

func completeGeneralOutboundWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil {
		return errors.New("workflow is nil")
	}
	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralOutboundOrder
		if err := tx.Preload("Items").First(&order, workflow.BusinessID).Error; err != nil {
			return err
		}
		if order.Status == model.GeneralOrderStatusCompleted {
			return nil
		}
		if order.Status != model.GeneralOrderStatusPending && order.Status != model.GeneralOrderStatusApproved {
			return errors.New("order not pending")
		}
		target := GeneralTarget{Type: order.TargetType, StorageLocation: order.TargetStorageLocation}
		if order.TargetUserID != nil {
			target.UserID = *order.TargetUserID
		}
		if order.TargetDepartmentID != nil {
			target.DepartmentID = *order.TargetDepartmentID
		}
		if order.TargetITAssetID != nil {
			target.ITAssetID = *order.TargetITAssetID
		}
		inventory := NewGeneralInventoryService(tx)
		for _, item := range order.Items {
			quantity := item.ApprovedQuantity
			if quantity <= 0 {
				quantity = item.Quantity
			}
			if _, err := inventory.PostOutbound(GeneralOutboundPosting{
				PostingKey: workflow.ID + ":" + strconv.FormatInt(item.ID, 10), OrderID: order.ID, ItemID: item.ItemID,
				Quantity: quantity, BatchIDs: []int64(item.BatchIDs), UnitIDs: []int64(item.UnitIDs), Target: target, OperatorID: operatorID,
			}); err != nil {
				return err
			}
			if err := tx.Model(&model.GeneralOutboundOrderItem{}).Where("id = ?", item.ID).Update("approved_quantity", quantity).Error; err != nil {
				return err
			}
		}
		return tx.Model(&order).Update("status", model.GeneralOrderStatusCompleted).Error
	})
}

func createGeneralItemsFromWorkflow(db *gorm.DB, workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil || workflow.FormData == nil {
		return fmt.Errorf("workflow or form data is empty")
	}

	assetList := normalizeGeneralWorkflowAssetList(workflow.FormData["asset_list"])
	if len(assetList) == 0 {
		return fmt.Errorf("资产列表为空")
	}

	return workflowActionAtomic(db, func(tx *gorm.DB) error {
		var order model.GeneralInboundOrder
		err := tx.Where("workflow_id = ?", workflow.ID).First(&order).Error
		if err == nil && order.Status == model.GeneralOrderStatusCompleted {
			return nil
		}
		if err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("查询通用资产入库单失败: %w", err)
		}
		if err == gorm.ErrRecordNotFound {
			order = model.GeneralInboundOrder{
				ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.GeneralOrderStatusPending,
				InitiatorID: workflow.InitiatorID, WorkflowID: workflow.ID,
			}
			if err := tx.Create(&order).Error; err != nil {
				return fmt.Errorf("创建通用资产入库单失败: %w", err)
			}
		}

		inventory := NewGeneralInventoryService(tx)
		for index, item := range assetList {
			category := toTrimmedStringValue(item["category"])
			name := toTrimmedStringValue(item["name"])
			if category == "" || name == "" {
				return fmt.Errorf("资产清单第%d行分类和名称不能为空", index+1)
			}
			quantity := 1
			if q, ok := item["quantity"].(int); ok {
				quantity = q
			} else {
				if q := formDataFloat64(item, "quantity"); q > 0 {
					quantity = int(q)
				}
			}
			if quantity <= 0 {
				return fmt.Errorf("资产清单第%d行数量必须大于0", index+1)
			}
			remark := toTrimmedStringValue(item["remark"])
			departmentID := generalWorkflowItemDepartmentID(item)
			attributes := generalWorkflowAttributes(item["attributes"])

			var existingItem model.GeneralItem
			err := tx.Where("category = ? AND name = ?", category, name).First(&existingItem).Error
			itemID := int64(0)

			if err == nil {
				itemID = existingItem.ID
				if existingItem.DepartmentID == nil && departmentID != nil {
					if updateErr := tx.Model(&model.GeneralItem{}).Where("id = ?", itemID).Update("department_id", *departmentID).Error; updateErr != nil {
						return fmt.Errorf("更新通用物料部门失败(%s %s): %w", category, name, updateErr)
					}
				}
			} else if err == gorm.ErrRecordNotFound {
				newItem := model.GeneralItem{
					Category:     category,
					Name:         name,
					Brand:        toTrimmedStringValue(item["brand"]),
					Model:        toTrimmedStringValue(item["model"]),
					Unit:         toTrimmedStringValue(item["unit"]),
					Attributes:   attributes,
					Description:  remark,
					DepartmentID: departmentID,
					Enabled:      true,
				}
				if createErr := tx.Create(&newItem).Error; createErr != nil {
					return fmt.Errorf("创建通用物料失败(%s %s): %w", category, name, createErr)
				}
				itemID = newItem.ID
			} else {
				return fmt.Errorf("查询通用物料失败: %w", err)
			}

			unitPrice := formDataFloat64(item, "unit_price")
			if unitPrice == 0 {
				unitPrice = formDataFloat64(item, "price")
			}
			orderItem := model.GeneralInboundOrderItem{
				ID: util.GenerateID(), OrderID: order.ID, ItemID: itemID, ItemName: name,
				Quantity: quantity, UnitPrice: unitPrice,
			}
			if supplierID := toInt64Value(item["supplier_id"]); supplierID > 0 {
				orderItem.SupplierID = &supplierID
			}
			if err := tx.Create(&orderItem).Error; err != nil {
				return fmt.Errorf("创建通用资产入库明细失败: %w", err)
			}

			batchNo := toTrimmedStringValue(item["batch_no"])
			if batchNo == "" {
				batchNo = fmt.Sprintf("%s-%d", workflow.ID, index+1)
			}
			units := generalWorkflowUnits(item["units"])
			if len(units) == 0 {
				units = generalWorkflowSerialNumbers(item["serial_numbers"])
			}
			if err := inventory.PostInbound(GeneralInboundPosting{
				PostingKey: fmt.Sprintf("%s:inbound:%d", workflow.ID, index+1),
				OrderID:    order.ID, ItemID: itemID, Quantity: quantity, BatchNo: batchNo,
				StorageLocation: toTrimmedStringValue(item["storage_location"]), Source: "purchase",
				SupplierID: toInt64Value(item["supplier_id"]), UnitPrice: orderItem.UnitPrice,
				Attributes: attributes, Units: units, OperatorID: operatorID,
			}); err != nil {
				return fmt.Errorf("通用资产入库失败(%s): %w", name, err)
			}
		}
		if err := tx.Model(&order).Update("status", model.GeneralOrderStatusCompleted).Error; err != nil {
			return fmt.Errorf("完成通用资产入库单失败: %w", err)
		}
		return nil
	})
}

func generalWorkflowAttributes(raw interface{}) model.JSONAttributes {
	attributes := model.JSONAttributes{}
	switch values := raw.(type) {
	case map[string]interface{}:
		for key, value := range values {
			attributes[key] = value
		}
	case model.FormData:
		for key, value := range values {
			attributes[key] = value
		}
	case model.JSONAttributes:
		for key, value := range values {
			attributes[key] = value
		}
	}
	return attributes
}

func generalWorkflowUnits(raw interface{}) []GeneralUnitInput {
	items := normalizeGeneralWorkflowAssetList(raw)
	units := make([]GeneralUnitInput, 0, len(items))
	for _, item := range items {
		units = append(units, GeneralUnitInput{
			UnitNo: toTrimmedStringValue(item["unit_no"]), SerialNumber: toTrimmedStringValue(item["serial_number"]),
			Condition: toTrimmedStringValue(item["condition"]), Attributes: generalWorkflowAttributes(item["attributes"]),
		})
	}
	return units
}

func generalWorkflowSerialNumbers(raw interface{}) []GeneralUnitInput {
	var values []interface{}
	switch serials := raw.(type) {
	case []interface{}:
		values = serials
	case []string:
		values = make([]interface{}, len(serials))
		for index, serial := range serials {
			values[index] = serial
		}
	}
	units := make([]GeneralUnitInput, 0, len(values))
	for _, value := range values {
		if serial := toTrimmedStringValue(value); serial != "" {
			units = append(units, GeneralUnitInput{SerialNumber: serial})
		}
	}
	return units
}

func generalWorkflowItemDepartmentID(item map[string]interface{}) *int64 {
	deptID := int64(0)
	if v, ok := item["department_id"]; ok {
		deptID = toInt64Value(v)
	}
	if deptID == 0 {
		if v, ok := item["departmentId"]; ok {
			deptID = toInt64Value(v)
		}
	}
	if deptID <= 0 {
		return nil
	}
	return &deptID
}

func normalizeGeneralWorkflowAssetList(raw interface{}) []map[string]interface{} {
	switch list := raw.(type) {
	case []map[string]interface{}:
		return list
	case []model.FormData:
		items := make([]map[string]interface{}, 0, len(list))
		for _, item := range list {
			items = append(items, map[string]interface{}(item))
		}
		return items
	case []interface{}:
		items := make([]map[string]interface{}, 0, len(list))
		for _, rawItem := range list {
			switch item := rawItem.(type) {
			case map[string]interface{}:
				items = append(items, item)
			case model.FormData:
				items = append(items, map[string]interface{}(item))
			}
		}
		return items
	default:
		return nil
	}
}
