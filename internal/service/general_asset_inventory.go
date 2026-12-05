package service

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInsufficientGeneralStock = errors.New("通用资产库存不足")
	ErrGeneralPostingConflict   = errors.New("通用资产状态已变化，请刷新后重试")
)

type GeneralInventoryService struct {
	db *gorm.DB
}

type generalInventoryLockKey struct {
	db     *sql.DB
	itemID int64
}

var generalInventoryItemLocks sync.Map

func NewGeneralInventoryService(db *gorm.DB) *GeneralInventoryService {
	return &GeneralInventoryService{db: db}
}

type GeneralUnitInput struct {
	UnitNo       string
	SerialNumber string
	Condition    string
	Attributes   model.JSONAttributes
}

type GeneralInboundPosting struct {
	PostingKey      string
	OrderID         int64
	ItemID          int64
	Quantity        int
	BatchNo         string
	StorageLocation string
	Source          string
	SupplierID      int64
	UnitPrice       float64
	ProductionDate  *time.Time
	ExpiryDate      *time.Time
	Attributes      model.JSONAttributes
	Units           []GeneralUnitInput
	OperatorID      int64
}

type GeneralTarget struct {
	Type            string
	UserID          int64
	DepartmentID    int64
	StorageLocation string
	ITAssetID       int64
}

type GeneralOutboundPosting struct {
	PostingKey string
	OrderID    int64
	ItemID     int64
	Quantity   int
	BatchIDs   []int64
	UnitIDs    []int64
	Target     GeneralTarget
	OperatorID int64
}

type GeneralInspectionItem struct {
	AllocationID          int64
	Quantity              int
	Disposition           string
	ConditionReport       string
	TargetStorageLocation string
	Photos                []string
}

type GeneralInspectionPosting struct {
	PostingKey    string
	ReturnOrderID int64
	OperatorID    int64
	Items         []GeneralInspectionItem
}

type GeneralScrapPosting struct {
	PostingKey string
	OrderID    int64
	ItemID     int64
	Quantity   int
	BatchIDs   []int64
	UnitIDs    []int64
	OperatorID int64
	Reason     string
}

func (s *GeneralInventoryService) PostInbound(req GeneralInboundPosting) error {
	if s == nil || s.db == nil {
		return errors.New("数据库未初始化")
	}
	if strings.TrimSpace(req.PostingKey) == "" || req.ItemID <= 0 || req.Quantity <= 0 || strings.TrimSpace(req.BatchNo) == "" {
		return errors.New("入库参数不完整")
	}
	unlock := lockGeneralInventoryItem(s.db, req.ItemID)
	defer unlock()
	return s.db.Transaction(func(tx *gorm.DB) error {
		posted, err := generalPostingExists(tx, req.PostingKey, req.ItemID, model.GeneralFlowTypePurchaseIn)
		if err != nil || posted {
			return err
		}
		item, category, err := loadGeneralItemCategory(tx, req.ItemID)
		if err != nil {
			return err
		}
		if !item.Enabled {
			return errors.New("通用资产已停用")
		}
		if category.TrackingMode == model.GeneralTrackingSerial {
			if len(req.Units) != req.Quantity {
				return errors.New("序列化资产的入库数量必须等于单件明细数量")
			}
			seen := make(map[string]struct{}, len(req.Units))
			for _, unit := range req.Units {
				serial := strings.TrimSpace(unit.SerialNumber)
				if serial == "" {
					return errors.New("序列化资产必须填写序列号")
				}
				if _, exists := seen[serial]; exists {
					return fmt.Errorf("序列号重复: %s", serial)
				}
				seen[serial] = struct{}{}
				attributes := mergeGeneralAttributes(req.Attributes, unit.Attributes)
				attributes["serial_number"] = serial
				if validateAttributesErr := category.ValidateAttributes(attributes); validateAttributesErr != nil {
					return validateAttributesErr
				}
			}
		} else if validateAttributesErr := category.ValidateAttributes(req.Attributes); validateAttributesErr != nil {
			return validateAttributesErr
		}

		batch, err := upsertGeneralBatch(tx, req)
		if err != nil {
			return err
		}
		if category.TrackingMode == model.GeneralTrackingSerial {
			for _, input := range req.Units {
				serial := strings.TrimSpace(input.SerialNumber)
				attributes := mergeGeneralAttributes(req.Attributes, input.Attributes)
				attributes["serial_number"] = serial
				unit := model.GeneralAssetUnit{
					ID: util.GenerateID(), ItemID: req.ItemID, BatchID: batch.ID,
					UnitNo: strings.TrimSpace(input.UnitNo), SerialNumber: serial,
					Status: model.GeneralUnitStatusInStock, Condition: strings.TrimSpace(input.Condition),
					StorageLocation: strings.TrimSpace(req.StorageLocation), Attributes: attributes,
				}
				if err := tx.Create(&unit).Error; err != nil {
					return err
				}
			}
		}
		if err := incrementGeneralAggregateStock(tx, req.ItemID, req.Quantity); err != nil {
			return err
		}
		if len(req.Attributes) > 0 {
			if err := tx.Model(&model.GeneralItem{}).Where("id = ?", req.ItemID).Update("attributes", req.Attributes).Error; err != nil {
				return err
			}
		}
		return createGeneralPostingFlow(tx, req.PostingKey, req.ItemID, req.OrderID, nil, model.GeneralFlowTypePurchaseIn, req.Quantity, req.OperatorID, "通用资产入库")
	})
}

func (s *GeneralInventoryService) PostOutbound(req GeneralOutboundPosting) ([]model.GeneralAssetAllocation, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("数据库未初始化")
	}
	if strings.TrimSpace(req.PostingKey) == "" || req.ItemID <= 0 || req.Quantity <= 0 {
		return nil, errors.New("出库参数不完整")
	}
	unlock := lockGeneralInventoryItem(s.db, req.ItemID)
	defer unlock()
	var result []model.GeneralAssetAllocation
	err := s.db.Transaction(func(tx *gorm.DB) error {
		posted, err := generalPostingExists(tx, req.PostingKey, req.ItemID, model.GeneralFlowTypeIssue)
		if err != nil {
			return err
		}
		if posted {
			return tx.Where("posting_key = ?", req.PostingKey).Order("id ASC").Find(&result).Error
		}
		item, category, err := loadGeneralItemCategory(tx, req.ItemID)
		if err != nil {
			return err
		}
		if !item.Enabled {
			return errors.New("通用资产已停用")
		}
		if err := validateGeneralTarget(tx, category, req.Target); err != nil {
			return err
		}
		if err := decrementGeneralAggregateStock(tx, req.ItemID, req.Quantity); err != nil {
			return err
		}

		if category.TrackingMode == model.GeneralTrackingSerial {
			allocations, err := allocateGeneralUnits(tx, req)
			if err != nil {
				return err
			}
			result = allocations
		} else {
			allocations, err := allocateGeneralBatches(tx, req)
			if err != nil {
				return err
			}
			result = allocations
		}
		var userID *int64
		if req.Target.Type == model.GeneralTargetUser {
			userID = positiveInt64Pointer(req.Target.UserID)
		}
		return createGeneralPostingFlow(tx, req.PostingKey, req.ItemID, req.OrderID, userID, model.GeneralFlowTypeIssue, req.Quantity, req.OperatorID, "通用资产出库")
	})
	return result, err
}

func (s *GeneralInventoryService) PostInspection(req GeneralInspectionPosting) error {
	if s == nil || s.db == nil {
		return errors.New("数据库未初始化")
	}
	if strings.TrimSpace(req.PostingKey) == "" || len(req.Items) == 0 {
		return errors.New("验收参数不完整")
	}
	unlock, err := lockGeneralInspectionItems(s.db, req.Items)
	if err != nil {
		return err
	}
	defer unlock()
	return s.db.Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.GeneralFlow{}).Where("posting_key = ?", req.PostingKey).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
		flowQuantities := make(map[string]int)
		flowItems := make(map[string]int64)
		for _, decision := range req.Items {
			if decision.AllocationID <= 0 || decision.Quantity <= 0 {
				return errors.New("验收明细无效")
			}
			var allocation model.GeneralAssetAllocation
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&allocation, decision.AllocationID).Error; err != nil {
				return err
			}
			if allocation.Status != model.GeneralAllocationStatusActive || decision.Quantity > allocation.Quantity {
				return ErrGeneralPostingConflict
			}
			flowType, err := inspectGeneralAllocation(tx, &allocation, decision, req.ReturnOrderID, req.OperatorID)
			if err != nil {
				return err
			}
			key := fmt.Sprintf("%d:%s", allocation.ItemID, flowType)
			flowItems[key] = allocation.ItemID
			flowQuantities[key] += decision.Quantity
		}
		for key, quantity := range flowQuantities {
			parts := strings.SplitN(key, ":", 2)
			flowType := parts[1]
			flowQuantity := quantity
			if flowType == model.GeneralFlowTypeScrap || flowType == model.GeneralFlowTypeMissing {
				flowQuantity = -quantity
			}
			if err := createGeneralPostingFlow(tx, req.PostingKey, flowItems[key], req.ReturnOrderID, nil, flowType, flowQuantity, req.OperatorID, "通用资产回收验收"); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GeneralInventoryService) PostScrap(req GeneralScrapPosting) error {
	if s == nil || s.db == nil {
		return errors.New("数据库未初始化")
	}
	if strings.TrimSpace(req.PostingKey) == "" || req.ItemID <= 0 || req.Quantity <= 0 {
		return errors.New("报废参数不完整")
	}
	unlock := lockGeneralInventoryItem(s.db, req.ItemID)
	defer unlock()
	return s.db.Transaction(func(tx *gorm.DB) error {
		posted, err := generalPostingExists(tx, req.PostingKey, req.ItemID, model.GeneralFlowTypeScrap)
		if err != nil || posted {
			return err
		}
		_, category, err := loadGeneralItemCategory(tx, req.ItemID)
		if err != nil {
			return err
		}
		if category.TrackingMode == model.GeneralTrackingSerial {
			if len(req.UnitIDs) != req.Quantity {
				return errors.New("序列化资产必须选择与报废数量一致的库存单件")
			}
			if err := validateGeneralScrapUnits(tx, req.ItemID, req.UnitIDs); err != nil {
				return err
			}
		}
		if err := decrementGeneralAggregateStock(tx, req.ItemID, req.Quantity); err != nil {
			return err
		}
		if category.TrackingMode == model.GeneralTrackingSerial {
			for _, unitID := range req.UnitIDs {
				var unit model.GeneralAssetUnit
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&unit, unitID).Error; err != nil {
					return err
				}
				if err := decrementGeneralBatch(tx, unit.BatchID, 1); err != nil {
					return err
				}
				updated := tx.Model(&model.GeneralAssetUnit{}).Where("id = ? AND status = ?", unit.ID, model.GeneralUnitStatusInStock).
					Update("status", model.GeneralUnitStatusScrapped)
				if updated.Error != nil {
					return updated.Error
				}
				if updated.RowsAffected != 1 {
					return ErrGeneralPostingConflict
				}
			}
		} else if err := decrementGeneralAvailableBatches(tx, req.ItemID, req.Quantity, req.BatchIDs); err != nil {
			return err
		}
		remark := "通用资产报废"
		if reason := strings.TrimSpace(req.Reason); reason != "" {
			remark += ": " + reason
		}
		return createGeneralPostingFlow(tx, req.PostingKey, req.ItemID, req.OrderID, nil, model.GeneralFlowTypeScrap, -req.Quantity, req.OperatorID, remark)
	})
}

func (s *GeneralInventoryService) ListITBoundComponents(itAssetID int64) ([]model.GeneralAssetAllocation, error) {
	if s == nil || s.db == nil || itAssetID <= 0 {
		return nil, errors.New("IT设备无效")
	}
	var allocations []model.GeneralAssetAllocation
	err := s.db.Preload("Item").Preload("Batch").Preload("Unit").
		Where("target_type = ? AND target_it_asset_id = ? AND status IN ?", model.GeneralTargetITAsset, itAssetID, []string{model.GeneralAllocationStatusActive, model.GeneralAllocationStatusPendingReturn}).
		Order("id ASC").Find(&allocations).Error
	return allocations, err
}

func loadGeneralItemCategory(tx *gorm.DB, itemID int64) (model.GeneralItem, model.AssetCategory, error) {
	var item model.GeneralItem
	if err := tx.First(&item, itemID).Error; err != nil {
		return item, model.AssetCategory{}, err
	}
	var category model.AssetCategory
	if err := tx.Where("value = ?", item.Category).First(&category).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return item, category, err
		}
		category = model.AssetCategory{
			Value: item.Category, TrackingMode: model.GeneralTrackingBulk, Returnable: true,
			IssueTargetTypes: model.StringList{model.GeneralTargetUser, model.GeneralTargetDepartment, model.GeneralTargetStorageLocation},
		}
	}
	if strings.TrimSpace(category.TrackingMode) == "" {
		category.TrackingMode = model.GeneralTrackingBulk
	}
	return item, category, nil
}

func mergeGeneralAttributes(base, specific model.JSONAttributes) model.JSONAttributes {
	merged := make(model.JSONAttributes, len(base)+len(specific))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range specific {
		merged[key] = value
	}
	return merged
}

func upsertGeneralBatch(tx *gorm.DB, req GeneralInboundPosting) (model.GeneralStockBatch, error) {
	var batch model.GeneralStockBatch
	err := tx.Where("item_id = ? AND batch_no = ?", req.ItemID, strings.TrimSpace(req.BatchNo)).First(&batch).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return batch, err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		batch = model.GeneralStockBatch{
			ID: util.GenerateID(), ItemID: req.ItemID, BatchNo: strings.TrimSpace(req.BatchNo),
			StorageLocation: strings.TrimSpace(req.StorageLocation), Source: strings.TrimSpace(req.Source),
			Quantity: req.Quantity, AvailableQuantity: req.Quantity, UnitPrice: req.UnitPrice,
			ProductionDate: req.ProductionDate, ExpiryDate: req.ExpiryDate, Attributes: req.Attributes,
		}
		if req.OrderID > 0 {
			batch.InboundOrderID = positiveInt64Pointer(req.OrderID)
		}
		if req.SupplierID > 0 {
			batch.SupplierID = positiveInt64Pointer(req.SupplierID)
		}
		return batch, tx.Create(&batch).Error
	}
	updates := map[string]interface{}{
		"quantity":           gorm.Expr("quantity + ?", req.Quantity),
		"available_quantity": gorm.Expr("available_quantity + ?", req.Quantity),
	}
	if err := tx.Model(&batch).Updates(updates).Error; err != nil {
		return batch, err
	}
	batch.Quantity += req.Quantity
	batch.AvailableQuantity += req.Quantity
	return batch, nil
}

func incrementGeneralAggregateStock(tx *gorm.DB, itemID int64, quantity int) error {
	var stock model.GeneralStock
	err := tx.Where("item_id = ?", itemID).Order("id ASC").First(&stock).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&model.GeneralStock{ID: util.GenerateID(), ItemID: itemID, StockQuantity: quantity}).Error
	}
	if err != nil {
		return err
	}
	return tx.Model(&stock).UpdateColumn("stock_quantity", gorm.Expr("stock_quantity + ?", quantity)).Error
}

func decrementGeneralAggregateStock(tx *gorm.DB, itemID int64, quantity int) error {
	var stocks []model.GeneralStock
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("item_id = ? AND stock_quantity > 0", itemID).Order("id ASC").Find(&stocks).Error; err != nil {
		return err
	}
	total := 0
	for _, stock := range stocks {
		total += stock.StockQuantity
	}
	if total < quantity {
		return ErrInsufficientGeneralStock
	}
	remaining := quantity
	for _, stock := range stocks {
		if remaining == 0 {
			break
		}
		used := stock.StockQuantity
		if used > remaining {
			used = remaining
		}
		result := tx.Model(&model.GeneralStock{}).Where("id = ? AND stock_quantity >= ?", stock.ID, used).
			UpdateColumn("stock_quantity", gorm.Expr("stock_quantity - ?", used))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrGeneralPostingConflict
		}
		remaining -= used
	}
	return nil
}

func allocateGeneralUnits(tx *gorm.DB, req GeneralOutboundPosting) ([]model.GeneralAssetAllocation, error) {
	if len(req.UnitIDs) != req.Quantity {
		return nil, errors.New("序列化资产必须选择与出库数量一致的单件")
	}
	seen := make(map[int64]struct{}, len(req.UnitIDs))
	allocations := make([]model.GeneralAssetAllocation, 0, len(req.UnitIDs))
	for _, unitID := range req.UnitIDs {
		if _, duplicated := seen[unitID]; duplicated {
			return nil, errors.New("不能重复选择同一单件")
		}
		seen[unitID] = struct{}{}
		var unit model.GeneralAssetUnit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&unit, unitID).Error; err != nil {
			return nil, err
		}
		if unit.ItemID != req.ItemID || unit.Status != model.GeneralUnitStatusInStock {
			return nil, ErrGeneralPostingConflict
		}
		if err := decrementGeneralBatch(tx, unit.BatchID, 1); err != nil {
			return nil, err
		}
		updated := tx.Model(&model.GeneralAssetUnit{}).Where("id = ? AND status = ?", unit.ID, model.GeneralUnitStatusInStock).
			Updates(map[string]interface{}{"status": model.GeneralUnitStatusAllocated, "storage_location": ""})
		if updated.Error != nil {
			return nil, updated.Error
		}
		if updated.RowsAffected != 1 {
			return nil, ErrGeneralPostingConflict
		}
		batchID := unit.BatchID
		unitIDCopy := unit.ID
		allocation := buildGeneralAllocation(req, 1, &batchID, &unitIDCopy)
		if err := tx.Create(&allocation).Error; err != nil {
			return nil, err
		}
		allocations = append(allocations, allocation)
	}
	return allocations, nil
}

func allocateGeneralBatches(tx *gorm.DB, req GeneralOutboundPosting) ([]model.GeneralAssetAllocation, error) {
	query := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("item_id = ? AND available_quantity > 0", req.ItemID)
	if len(req.BatchIDs) > 0 {
		query = query.Where("id IN ?", req.BatchIDs)
	}
	var batches []model.GeneralStockBatch
	if err := query.Order("created_at ASC, id ASC").Find(&batches).Error; err != nil {
		return nil, err
	}
	total := 0
	for _, batch := range batches {
		total += batch.AvailableQuantity
	}
	if total < req.Quantity {
		return nil, ErrInsufficientGeneralStock
	}
	remaining := req.Quantity
	allocations := make([]model.GeneralAssetAllocation, 0, len(batches))
	for _, batch := range batches {
		if remaining == 0 {
			break
		}
		used := batch.AvailableQuantity
		if used > remaining {
			used = remaining
		}
		if err := decrementGeneralBatch(tx, batch.ID, used); err != nil {
			return nil, err
		}
		batchID := batch.ID
		allocation := buildGeneralAllocation(req, used, &batchID, nil)
		if err := tx.Create(&allocation).Error; err != nil {
			return nil, err
		}
		allocations = append(allocations, allocation)
		remaining -= used
	}
	return allocations, nil
}

func decrementGeneralAvailableBatches(tx *gorm.DB, itemID int64, quantity int, batchIDs []int64) error {
	query := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("item_id = ? AND available_quantity > 0", itemID)
	if len(batchIDs) > 0 {
		query = query.Where("id IN ?", batchIDs)
	}
	var batches []model.GeneralStockBatch
	if err := query.Order("created_at ASC, id ASC").Find(&batches).Error; err != nil {
		return err
	}
	total := 0
	for _, batch := range batches {
		total += batch.AvailableQuantity
	}
	if total < quantity {
		return ErrInsufficientGeneralStock
	}
	remaining := quantity
	for _, batch := range batches {
		if remaining == 0 {
			break
		}
		used := batch.AvailableQuantity
		if used > remaining {
			used = remaining
		}
		if err := decrementGeneralBatch(tx, batch.ID, used); err != nil {
			return err
		}
		remaining -= used
	}
	return nil
}

func validateGeneralScrapUnits(tx *gorm.DB, itemID int64, unitIDs []int64) error {
	seen := make(map[int64]struct{}, len(unitIDs))
	for _, unitID := range unitIDs {
		if _, duplicated := seen[unitID]; duplicated {
			return errors.New("不能重复选择同一单件")
		}
		seen[unitID] = struct{}{}
		var unit model.GeneralAssetUnit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&unit, unitID).Error; err != nil {
			return err
		}
		if unit.ItemID != itemID || unit.Status != model.GeneralUnitStatusInStock {
			return ErrGeneralPostingConflict
		}
	}
	return nil
}

func decrementGeneralBatch(tx *gorm.DB, batchID int64, quantity int) error {
	result := tx.Model(&model.GeneralStockBatch{}).Where("id = ? AND available_quantity >= ?", batchID, quantity).
		UpdateColumn("available_quantity", gorm.Expr("available_quantity - ?", quantity))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrGeneralPostingConflict
	}
	return nil
}

func buildGeneralAllocation(req GeneralOutboundPosting, quantity int, batchID, unitID *int64) model.GeneralAssetAllocation {
	allocation := model.GeneralAssetAllocation{
		ID: util.GenerateID(), PostingKey: req.PostingKey, ItemID: req.ItemID, BatchID: batchID, UnitID: unitID,
		TargetType: req.Target.Type, Quantity: quantity, Status: model.GeneralAllocationStatusActive,
		TargetStorageLocation: strings.TrimSpace(req.Target.StorageLocation), StartedAt: time.Now(),
	}
	allocation.TargetUserID = positiveInt64Pointer(req.Target.UserID)
	allocation.TargetDepartmentID = positiveInt64Pointer(req.Target.DepartmentID)
	allocation.TargetITAssetID = positiveInt64Pointer(req.Target.ITAssetID)
	allocation.OutboundOrderID = positiveInt64Pointer(req.OrderID)
	return allocation
}

func validateGeneralTarget(tx *gorm.DB, category model.AssetCategory, target GeneralTarget) error {
	targetCount := 0
	if target.UserID > 0 {
		targetCount++
	}
	if target.DepartmentID > 0 {
		targetCount++
	}
	if strings.TrimSpace(target.StorageLocation) != "" {
		targetCount++
	}
	if target.ITAssetID > 0 {
		targetCount++
	}
	if targetCount != 1 {
		return errors.New("只能指定一个出库去向")
	}
	allowed := len(category.IssueTargetTypes) == 0
	for _, targetType := range category.IssueTargetTypes {
		if targetType == target.Type {
			allowed = true
			break
		}
	}
	if !allowed {
		return errors.New("该分类不允许选择此出库去向")
	}
	var count int64
	switch target.Type {
	case model.GeneralTargetUser:
		if target.UserID <= 0 {
			return errors.New("请选择领用人")
		}
		if err := tx.Model(&model.User{}).Where("id = ? AND status = ?", target.UserID, model.UserStatusActive).Count(&count).Error; err != nil {
			return err
		}
	case model.GeneralTargetDepartment:
		if target.DepartmentID <= 0 {
			return errors.New("请选择部门")
		}
		if err := tx.Model(&model.Department{}).Where("id = ?", target.DepartmentID).Count(&count).Error; err != nil {
			return err
		}
	case model.GeneralTargetStorageLocation:
		if strings.TrimSpace(target.StorageLocation) == "" {
			return errors.New("请选择存放位置")
		}
		count = 1
	case model.GeneralTargetITAsset:
		if target.ITAssetID <= 0 {
			return errors.New("请选择IT设备")
		}
		if err := tx.Model(&model.ITAsset{}).Where("id = ?", target.ITAssetID).Count(&count).Error; err != nil {
			return err
		}
	default:
		return errors.New("不支持的出库去向")
	}
	if count != 1 {
		return errors.New("出库去向不存在或不可用")
	}
	return nil
}

func inspectGeneralAllocation(tx *gorm.DB, allocation *model.GeneralAssetAllocation, decision GeneralInspectionItem, returnOrderID, operatorID int64) (string, error) {
	if decision.Disposition == model.GeneralDispositionKeepBound {
		if allocation.TargetType != model.GeneralTargetITAsset || decision.Quantity != allocation.Quantity {
			return "", errors.New("仅完整绑定到IT设备的组件可以随主机保留")
		}
		if err := createGeneralReturnItem(tx, allocation, decision, returnOrderID); err != nil {
			return "", err
		}
		return model.GeneralFlowTypeKeepBound, nil
	}

	status := ""
	unitStatus := ""
	flowType := ""
	switch decision.Disposition {
	case model.GeneralDispositionRestock:
		status, unitStatus, flowType = model.GeneralAllocationStatusReturned, model.GeneralUnitStatusInStock, model.GeneralFlowTypeReturn
		if allocation.BatchID == nil {
			return "", errors.New("退回资产缺少批次")
		}
		if err := tx.Model(&model.GeneralStockBatch{}).Where("id = ?", *allocation.BatchID).
			UpdateColumn("available_quantity", gorm.Expr("available_quantity + ?", decision.Quantity)).Error; err != nil {
			return "", err
		}
		if err := incrementGeneralAggregateStock(tx, allocation.ItemID, decision.Quantity); err != nil {
			return "", err
		}
	case model.GeneralDispositionRepair:
		status, unitStatus, flowType = model.GeneralAllocationStatusRepairing, model.GeneralUnitStatusRepairing, model.GeneralFlowTypeRepair
		repair := model.GeneralRepairOrder{
			ID: util.GenerateID(), ItemID: allocation.ItemID, ApplicantID: operatorID,
			RequestCategory: "return_inspection", FaultDescription: strings.TrimSpace(decision.ConditionReport),
			Status: model.GeneralRepairStatusPending, Remark: "回收验收转维修",
		}
		if err := tx.Create(&repair).Error; err != nil {
			return "", err
		}
	case model.GeneralDispositionScrap:
		status, unitStatus, flowType = model.GeneralAllocationStatusScrapped, model.GeneralUnitStatusScrapped, model.GeneralFlowTypeScrap
	case model.GeneralDispositionMissing:
		status, unitStatus, flowType = model.GeneralAllocationStatusMissing, model.GeneralUnitStatusMissing, model.GeneralFlowTypeMissing
	default:
		return "", errors.New("不支持的验收去向")
	}

	now := time.Now()
	if decision.Quantity == allocation.Quantity {
		updates := map[string]interface{}{"status": status, "return_order_id": positiveInt64Pointer(returnOrderID), "ended_at": &now}
		result := tx.Model(&model.GeneralAssetAllocation{}).Where("id = ? AND status = ?", allocation.ID, model.GeneralAllocationStatusActive).Updates(updates)
		if result.Error != nil {
			return "", result.Error
		}
		if result.RowsAffected != 1 {
			return "", ErrGeneralPostingConflict
		}
	} else {
		result := tx.Model(&model.GeneralAssetAllocation{}).Where("id = ? AND status = ? AND quantity >= ?", allocation.ID, model.GeneralAllocationStatusActive, decision.Quantity).
			UpdateColumn("quantity", gorm.Expr("quantity - ?", decision.Quantity))
		if result.Error != nil {
			return "", result.Error
		}
		if result.RowsAffected != 1 {
			return "", ErrGeneralPostingConflict
		}
	}
	if allocation.UnitID != nil {
		if decision.Quantity != 1 {
			return "", errors.New("序列化资产验收数量必须为1")
		}
		updates := map[string]interface{}{"status": unitStatus}
		if decision.Disposition == model.GeneralDispositionRestock {
			updates["storage_location"] = strings.TrimSpace(decision.TargetStorageLocation)
		}
		result := tx.Model(&model.GeneralAssetUnit{}).Where("id = ? AND status = ?", *allocation.UnitID, model.GeneralUnitStatusAllocated).Updates(updates)
		if result.Error != nil {
			return "", result.Error
		}
		if result.RowsAffected != 1 {
			return "", ErrGeneralPostingConflict
		}
	}
	if err := createGeneralReturnItem(tx, allocation, decision, returnOrderID); err != nil {
		return "", err
	}
	return flowType, nil
}

func createGeneralReturnItem(tx *gorm.DB, allocation *model.GeneralAssetAllocation, decision GeneralInspectionItem, returnOrderID int64) error {
	if returnOrderID <= 0 {
		return nil
	}
	acceptedQuantity := decision.Quantity
	missingQuantity := 0
	if decision.Disposition == model.GeneralDispositionMissing {
		acceptedQuantity = 0
		missingQuantity = decision.Quantity
	}
	updates := map[string]interface{}{
		"item_id": allocation.ItemID, "batch_id": allocation.BatchID, "unit_id": allocation.UnitID,
		"quantity": decision.Quantity, "accepted_quantity": acceptedQuantity, "missing_quantity": missingQuantity,
		"disposition": decision.Disposition, "condition_report": strings.TrimSpace(decision.ConditionReport),
		"inspection_photos": model.StringList(decision.Photos), "target_storage_location": strings.TrimSpace(decision.TargetStorageLocation),
	}
	result := tx.Model(&model.GeneralReturnOrderItem{}).
		Where("order_id = ? AND allocation_id = ? AND disposition = ''", returnOrderID, allocation.ID).
		Limit(1).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}
	item := model.GeneralReturnOrderItem{
		ID: util.GenerateID(), OrderID: returnOrderID, ItemID: allocation.ItemID,
		BatchID: allocation.BatchID, UnitID: allocation.UnitID, AllocationID: &allocation.ID,
		Quantity: decision.Quantity, AcceptedQuantity: acceptedQuantity, MissingQuantity: missingQuantity,
		Disposition: decision.Disposition, ConditionReport: strings.TrimSpace(decision.ConditionReport),
		InspectionPhotos: model.StringList(decision.Photos), TargetStorageLocation: strings.TrimSpace(decision.TargetStorageLocation),
	}
	return tx.Create(&item).Error
}

func generalPostingExists(tx *gorm.DB, postingKey string, itemID int64, flowType string) (bool, error) {
	var count int64
	err := tx.Model(&model.GeneralFlow{}).Where("posting_key = ? AND item_id = ? AND flow_type = ?", postingKey, itemID, flowType).Count(&count).Error
	return count > 0, err
}

func createGeneralPostingFlow(tx *gorm.DB, postingKey string, itemID, orderID int64, userID *int64, flowType string, quantity int, operatorID int64, remark string) error {
	key := strings.TrimSpace(postingKey)
	flow := model.GeneralFlow{
		ID: util.GenerateID(), PostingKey: &key, ItemID: itemID, UserID: userID,
		FlowType: flowType, Quantity: quantity, OperatorID: operatorID, Remark: remark,
	}
	flow.OrderID = positiveInt64Pointer(orderID)
	return tx.Create(&flow).Error
}

func positiveInt64Pointer(value int64) *int64 {
	if value <= 0 {
		return nil
	}
	return &value
}

func lockGeneralInventoryItem(db *gorm.DB, itemID int64) func() {
	if db == nil || itemID <= 0 {
		return func() {}
	}
	sqlDB, err := db.DB()
	if err != nil {
		return func() {}
	}
	key := generalInventoryLockKey{db: sqlDB, itemID: itemID}
	value, _ := generalInventoryItemLocks.LoadOrStore(key, &sync.Mutex{})
	mutex, ok := value.(*sync.Mutex)
	if !ok {
		panic("general inventory item lock has unexpected type")
	}
	mutex.Lock()
	return mutex.Unlock
}

func lockGeneralInspectionItems(db *gorm.DB, decisions []GeneralInspectionItem) (func(), error) {
	allocationSet := make(map[int64]struct{}, len(decisions))
	for _, decision := range decisions {
		if decision.AllocationID <= 0 {
			return nil, errors.New("验收明细无效")
		}
		allocationSet[decision.AllocationID] = struct{}{}
	}
	allocationIDs := make([]int64, 0, len(allocationSet))
	for allocationID := range allocationSet {
		allocationIDs = append(allocationIDs, allocationID)
	}
	var allocations []model.GeneralAssetAllocation
	if err := db.Select("id", "item_id").Where("id IN ?", allocationIDs).Find(&allocations).Error; err != nil {
		return nil, err
	}
	if len(allocations) != len(allocationIDs) {
		return nil, ErrGeneralPostingConflict
	}
	itemSet := make(map[int64]struct{}, len(allocations))
	for _, allocation := range allocations {
		itemSet[allocation.ItemID] = struct{}{}
	}
	itemIDs := make([]int64, 0, len(itemSet))
	for itemID := range itemSet {
		itemIDs = append(itemIDs, itemID)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
	unlocks := make([]func(), 0, len(itemIDs))
	for _, itemID := range itemIDs {
		unlocks = append(unlocks, lockGeneralInventoryItem(db, itemID))
	}
	return func() {
		for index := len(unlocks) - 1; index >= 0; index-- {
			unlocks[index]()
		}
	}, nil
}
