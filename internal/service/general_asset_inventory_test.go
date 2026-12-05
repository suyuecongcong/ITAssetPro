package service

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupGeneralInventoryService(t *testing.T, categoryValue string) (*GeneralInventoryService, *gorm.DB, model.GeneralItem) {
	t.Helper()
	dsn := fmt.Sprintf("%s?_journal_mode=WAL&_busy_timeout=5000", filepath.Join(t.TempDir(), "general-inventory.db"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	if err := db.AutoMigrate(
		&model.User{}, &model.Department{}, &model.ITAsset{}, &model.AssetCategory{},
		&model.GeneralItem{}, &model.GeneralStock{}, &model.GeneralStockBatch{},
		&model.GeneralAssetUnit{}, &model.GeneralAssetAllocation{}, &model.GeneralFlow{},
		&model.GeneralReturnOrder{}, &model.GeneralReturnOrderItem{}, &model.GeneralRepairOrder{},
	); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.User{ID: 101, Username: "holder", PasswordHash: "x", RealName: "领用人", Role: model.RoleEmployee, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Department{ID: 201, Name: "研发部", Code: "DEV"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ITAsset{ID: 301, AssetNo: "IT-301", Category: model.CategoryPC, Name: "测试主机", Status: model.ITAssetStatusIdle}).Error; err != nil {
		t.Fatal(err)
	}

	var category model.AssetCategory
	for _, candidate := range model.DefaultGeneralAssetCategories() {
		if candidate.Value == categoryValue {
			category = candidate
			break
		}
	}
	if category.Value == "" {
		t.Fatalf("unknown fixture category %s", categoryValue)
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	item := model.GeneralItem{Category: category.Value, Name: category.Label, Unit: "件", Enabled: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	return NewGeneralInventoryService(db), db, item
}

func TestGeneralInventorySerializedLifecycleIsIdempotent(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_memory")
	attributes := model.JSONAttributes{"ddr_generation": "DDR5", "capacity_gb": 32.0, "frequency_mhz": 5600.0}
	inbound := GeneralInboundPosting{
		PostingKey: "wf-in-1", ItemID: item.ID, Quantity: 2, BatchNo: "B-1", StorageLocation: "A仓", OperatorID: 1,
		Attributes: attributes,
		Units: []GeneralUnitInput{
			{SerialNumber: "RAM-1", Attributes: model.JSONAttributes{"serial_number": "RAM-1"}},
			{SerialNumber: "RAM-2", Attributes: model.JSONAttributes{"serial_number": "RAM-2"}},
		},
	}
	if err := svc.PostInbound(inbound); err != nil {
		t.Fatal(err)
	}
	if err := svc.PostInbound(inbound); err != nil {
		t.Fatalf("idempotent inbound failed: %v", err)
	}

	var unit model.GeneralAssetUnit
	if err := db.Where("serial_number = ?", "RAM-1").First(&unit).Error; err != nil {
		t.Fatal(err)
	}
	allocations, err := svc.PostOutbound(GeneralOutboundPosting{
		PostingKey: "wf-out-1", ItemID: item.ID, Quantity: 1, UnitIDs: []int64{unit.ID}, OperatorID: 1,
		Target: GeneralTarget{Type: model.GeneralTargetITAsset, ITAssetID: 301},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(allocations) != 1 {
		t.Fatalf("allocation count = %d, want 1", len(allocations))
	}
	secondAllocations, err := svc.PostOutbound(GeneralOutboundPosting{
		PostingKey: "wf-out-1", ItemID: item.ID, Quantity: 1, UnitIDs: []int64{unit.ID}, OperatorID: 1,
		Target: GeneralTarget{Type: model.GeneralTargetITAsset, ITAssetID: 301},
	})
	if err != nil {
		t.Fatalf("idempotent outbound failed: %v", err)
	}
	if len(secondAllocations) != 1 || secondAllocations[0].ID != allocations[0].ID {
		t.Fatalf("idempotent allocations = %#v", secondAllocations)
	}

	if err := svc.PostInspection(GeneralInspectionPosting{
		PostingKey: "wf-return-1", OperatorID: 1,
		Items: []GeneralInspectionItem{{AllocationID: allocations[0].ID, Quantity: 1, Disposition: model.GeneralDispositionRestock, TargetStorageLocation: "A仓"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PostInspection(GeneralInspectionPosting{
		PostingKey: "wf-return-1", OperatorID: 1,
		Items: []GeneralInspectionItem{{AllocationID: allocations[0].ID, Quantity: 1, Disposition: model.GeneralDispositionRestock, TargetStorageLocation: "A仓"}},
	}); err != nil {
		t.Fatalf("idempotent inspection failed: %v", err)
	}

	assertGeneralInventoryTotals(t, db, item.ID, 2, 2, 0)
	var flowCount int64
	if err := db.Model(&model.GeneralFlow{}).Where("posting_key IN ?", []string{"wf-in-1", "wf-out-1", "wf-return-1"}).Count(&flowCount).Error; err != nil {
		t.Fatal(err)
	}
	if flowCount != 3 {
		t.Fatalf("flow count = %d, want 3", flowCount)
	}
}

func TestGeneralInventoryRejectsInsufficientStockWithoutPartialWrites(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_battery")
	attributes := model.JSONAttributes{"specification": "AA", "chemistry": "碱性"}
	if err := svc.PostInbound(GeneralInboundPosting{PostingKey: "wf-in", ItemID: item.ID, Quantity: 3, BatchNo: "BAT-1", OperatorID: 1, Attributes: attributes}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.PostOutbound(GeneralOutboundPosting{
		PostingKey: "wf-overdraw", ItemID: item.ID, Quantity: 4, OperatorID: 1,
		Target: GeneralTarget{Type: model.GeneralTargetUser, UserID: 101},
	})
	if !errors.Is(err, ErrInsufficientGeneralStock) {
		t.Fatalf("PostOutbound() error = %v, want ErrInsufficientGeneralStock", err)
	}
	assertGeneralInventoryTotals(t, db, item.ID, 3, 3, 0)
	var allocationCount int64
	if err := db.Model(&model.GeneralAssetAllocation{}).Count(&allocationCount).Error; err != nil {
		t.Fatal(err)
	}
	if allocationCount != 0 {
		t.Fatalf("allocation count = %d, want 0", allocationCount)
	}
}

func TestGeneralInventoryRejectsMultipleOutboundTargets(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_battery")
	attributes := model.JSONAttributes{"specification": "AA", "chemistry": "碱性"}
	if err := svc.PostInbound(GeneralInboundPosting{PostingKey: "wf-in", ItemID: item.ID, Quantity: 1, BatchNo: "BAT-1", OperatorID: 1, Attributes: attributes}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.PostOutbound(GeneralOutboundPosting{
		PostingKey: "wf-invalid-target", ItemID: item.ID, Quantity: 1, OperatorID: 1,
		Target: GeneralTarget{Type: model.GeneralTargetUser, UserID: 101, ITAssetID: 301},
	})
	if err == nil {
		t.Fatal("multiple outbound targets were accepted")
	}
	assertGeneralInventoryTotals(t, db, item.ID, 1, 1, 0)
}

func TestGeneralInventoryInspectionDispositions(t *testing.T) {
	tests := []struct {
		name             string
		disposition      string
		wantAllocation   string
		wantUnit         string
		wantRepairOrders int64
	}{
		{name: "keep with host", disposition: model.GeneralDispositionKeepBound, wantAllocation: model.GeneralAllocationStatusActive, wantUnit: model.GeneralUnitStatusAllocated},
		{name: "repair", disposition: model.GeneralDispositionRepair, wantAllocation: model.GeneralAllocationStatusRepairing, wantUnit: model.GeneralUnitStatusRepairing, wantRepairOrders: 1},
		{name: "scrap", disposition: model.GeneralDispositionScrap, wantAllocation: model.GeneralAllocationStatusScrapped, wantUnit: model.GeneralUnitStatusScrapped},
		{name: "missing", disposition: model.GeneralDispositionMissing, wantAllocation: model.GeneralAllocationStatusMissing, wantUnit: model.GeneralUnitStatusMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, db, item := setupGeneralInventoryService(t, "general_memory")
			allocation := issueOneMemoryToITAsset(t, svc, db, item)
			err := svc.PostInspection(GeneralInspectionPosting{
				PostingKey: "wf-inspect", OperatorID: 101,
				Items: []GeneralInspectionItem{{AllocationID: allocation.ID, Quantity: 1, Disposition: tt.disposition, ConditionReport: "验收记录"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			var storedAllocation model.GeneralAssetAllocation
			if err := db.First(&storedAllocation, allocation.ID).Error; err != nil {
				t.Fatal(err)
			}
			if storedAllocation.Status != tt.wantAllocation {
				t.Fatalf("allocation status = %s, want %s", storedAllocation.Status, tt.wantAllocation)
			}
			var unit model.GeneralAssetUnit
			if err := db.First(&unit, *allocation.UnitID).Error; err != nil {
				t.Fatal(err)
			}
			if unit.Status != tt.wantUnit {
				t.Fatalf("unit status = %s, want %s", unit.Status, tt.wantUnit)
			}
			var repairOrders int64
			if err := db.Model(&model.GeneralRepairOrder{}).Count(&repairOrders).Error; err != nil {
				t.Fatal(err)
			}
			if repairOrders != tt.wantRepairOrders {
				t.Fatalf("repair order count = %d, want %d", repairOrders, tt.wantRepairOrders)
			}
			assertGeneralInventoryTotals(t, db, item.ID, 0, 0, boolInt(tt.disposition == model.GeneralDispositionKeepBound))
		})
	}
}

func TestGeneralInventoryInspectionCanSplitOneBulkAllocation(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_battery")
	attributes := model.JSONAttributes{"specification": "AA", "chemistry": "碱性"}
	if err := svc.PostInbound(GeneralInboundPosting{PostingKey: "split-in", ItemID: item.ID, Quantity: 4, BatchNo: "BAT-SPLIT", OperatorID: 101, Attributes: attributes}); err != nil {
		t.Fatal(err)
	}
	allocations, err := svc.PostOutbound(GeneralOutboundPosting{
		PostingKey: "split-out", ItemID: item.ID, Quantity: 4, OperatorID: 101,
		Target: GeneralTarget{Type: model.GeneralTargetUser, UserID: 101},
	})
	if err != nil || len(allocations) != 1 {
		t.Fatalf("outbound allocations = %#v err=%v", allocations, err)
	}
	order := model.GeneralReturnOrder{ID: 401, OrderNo: "RETURN-SPLIT", Status: model.GeneralOrderStatusPending, ReturnerID: 101}
	if createErr := db.Create(&order).Error; createErr != nil {
		t.Fatal(createErr)
	}
	allocationID := allocations[0].ID
	if createErr := db.Create(&model.GeneralReturnOrderItem{
		ID: 402, OrderID: order.ID, ItemID: item.ID, BatchID: allocations[0].BatchID,
		AllocationID: &allocationID, Quantity: 4,
	}).Error; createErr != nil {
		t.Fatal(createErr)
	}
	err = svc.PostInspection(GeneralInspectionPosting{
		PostingKey: "split-inspect", ReturnOrderID: order.ID, OperatorID: 101,
		Items: []GeneralInspectionItem{
			{AllocationID: allocationID, Quantity: 1, Disposition: model.GeneralDispositionRestock, TargetStorageLocation: "A仓"},
			{AllocationID: allocationID, Quantity: 1, Disposition: model.GeneralDispositionScrap},
			{AllocationID: allocationID, Quantity: 2, Disposition: model.GeneralDispositionRepair, ConditionReport: "容量测试异常"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var rows []model.GeneralReturnOrderItem
	if err := db.Where("order_id = ?", order.ID).Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	total := 0
	dispositions := map[string]int{}
	for _, row := range rows {
		total += row.Quantity
		dispositions[row.Disposition] += row.Quantity
	}
	if len(rows) != 3 || total != 4 || dispositions[model.GeneralDispositionRestock] != 1 || dispositions[model.GeneralDispositionScrap] != 1 || dispositions[model.GeneralDispositionRepair] != 2 {
		t.Fatalf("return rows = %#v", rows)
	}
	assertGeneralInventoryTotals(t, db, item.ID, 1, 1, 0)
}

func TestGeneralInventoryScrapIsIdempotentAndOnlyUsesStock(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_battery")
	attributes := model.JSONAttributes{"specification": "AA", "chemistry": "碱性"}
	if err := svc.PostInbound(GeneralInboundPosting{PostingKey: "wf-in", ItemID: item.ID, Quantity: 5, BatchNo: "BAT-1", OperatorID: 101, Attributes: attributes}); err != nil {
		t.Fatal(err)
	}
	scrap := GeneralScrapPosting{PostingKey: "wf-scrap", ItemID: item.ID, Quantity: 2, OperatorID: 101, Reason: "过期"}
	if err := svc.PostScrap(scrap); err != nil {
		t.Fatal(err)
	}
	if err := svc.PostScrap(scrap); err != nil {
		t.Fatalf("idempotent scrap failed: %v", err)
	}
	assertGeneralInventoryTotals(t, db, item.ID, 3, 3, 0)
	var flow model.GeneralFlow
	if err := db.Where("posting_key = ? AND flow_type = ?", "wf-scrap", model.GeneralFlowTypeScrap).First(&flow).Error; err != nil {
		t.Fatal(err)
	}
	if flow.Quantity != -2 {
		t.Fatalf("scrap flow quantity = %d, want -2", flow.Quantity)
	}
}

func TestGeneralInventoryCannotDirectlyScrapAllocatedUnit(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_memory")
	allocation := issueOneMemoryToITAsset(t, svc, db, item)
	err := svc.PostScrap(GeneralScrapPosting{
		PostingKey: "wf-scrap", ItemID: item.ID, Quantity: 1, UnitIDs: []int64{*allocation.UnitID}, OperatorID: 101, Reason: "直接报废",
	})
	if !errors.Is(err, ErrGeneralPostingConflict) {
		t.Fatalf("PostScrap() error = %v, want ErrGeneralPostingConflict", err)
	}
	assertGeneralInventoryTotals(t, db, item.ID, 0, 0, 1)
	var unit model.GeneralAssetUnit
	if err := db.First(&unit, *allocation.UnitID).Error; err != nil {
		t.Fatal(err)
	}
	if unit.Status != model.GeneralUnitStatusAllocated {
		t.Fatalf("unit status = %s, want allocated", unit.Status)
	}
}

func TestConcurrentGeneralOutboundNeverCreatesNegativeStock(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_battery")
	attributes := model.JSONAttributes{"specification": "AA", "chemistry": "碱性"}
	if err := svc.PostInbound(GeneralInboundPosting{PostingKey: "wf-in", ItemID: item.ID, Quantity: 1, BatchNo: "BAT-1", OperatorID: 101, Attributes: attributes}); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errorsByRequest := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errorsByRequest {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			_, errorsByRequest[index] = svc.PostOutbound(GeneralOutboundPosting{
				PostingKey: fmt.Sprintf("wf-out-%d", index), ItemID: item.ID, Quantity: 1, OperatorID: 101,
				Target: GeneralTarget{Type: model.GeneralTargetUser, UserID: 101},
			})
		}(i)
	}
	close(start)
	wg.Wait()

	successes := 0
	for _, err := range errorsByRequest {
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, ErrInsufficientGeneralStock) && !errors.Is(err, ErrGeneralPostingConflict) {
			t.Fatalf("unexpected concurrent error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful outbound count = %d, errors = %#v", successes, errorsByRequest)
	}
	assertGeneralInventoryTotals(t, db, item.ID, 0, 0, 1)
}

func TestConcurrentGeneralInspectionPostsAllocationOnce(t *testing.T) {
	svc, db, item := setupGeneralInventoryService(t, "general_memory")
	allocation := issueOneMemoryToITAsset(t, svc, db, item)

	start := make(chan struct{})
	errorsByRequest := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errorsByRequest {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			errorsByRequest[index] = svc.PostInspection(GeneralInspectionPosting{
				PostingKey: fmt.Sprintf("wf-return-%d", index), OperatorID: 101,
				Items: []GeneralInspectionItem{{AllocationID: allocation.ID, Quantity: 1, Disposition: model.GeneralDispositionRestock, TargetStorageLocation: "A仓"}},
			})
		}(i)
	}
	close(start)
	wg.Wait()

	successes := 0
	for _, err := range errorsByRequest {
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, ErrGeneralPostingConflict) {
			t.Fatalf("unexpected concurrent inspection error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful inspection count = %d, errors = %#v", successes, errorsByRequest)
	}
	assertGeneralInventoryTotals(t, db, item.ID, 1, 1, 0)
}

func issueOneMemoryToITAsset(t *testing.T, svc *GeneralInventoryService, db *gorm.DB, item model.GeneralItem) model.GeneralAssetAllocation {
	t.Helper()
	attributes := model.JSONAttributes{"ddr_generation": "DDR5", "capacity_gb": 32.0, "frequency_mhz": 5600.0}
	if err := svc.PostInbound(GeneralInboundPosting{
		PostingKey: "wf-in", ItemID: item.ID, Quantity: 1, BatchNo: "RAM-BATCH", OperatorID: 101, Attributes: attributes,
		Units: []GeneralUnitInput{{SerialNumber: "RAM-ONLY", Attributes: model.JSONAttributes{"serial_number": "RAM-ONLY"}}},
	}); err != nil {
		t.Fatal(err)
	}
	var unit model.GeneralAssetUnit
	if err := db.Where("serial_number = ?", "RAM-ONLY").First(&unit).Error; err != nil {
		t.Fatal(err)
	}
	allocations, err := svc.PostOutbound(GeneralOutboundPosting{
		PostingKey: "wf-out", ItemID: item.ID, Quantity: 1, UnitIDs: []int64{unit.ID}, OperatorID: 101,
		Target: GeneralTarget{Type: model.GeneralTargetITAsset, ITAssetID: 301},
	})
	if err != nil {
		t.Fatal(err)
	}
	return allocations[0]
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func assertGeneralInventoryTotals(t *testing.T, db *gorm.DB, itemID int64, stockWant, batchWant, allocatedWant int) {
	t.Helper()
	var stock int
	if err := db.Model(&model.GeneralStock{}).Where("item_id = ?", itemID).Select("COALESCE(SUM(stock_quantity), 0)").Scan(&stock).Error; err != nil {
		t.Fatal(err)
	}
	var batches int
	if err := db.Model(&model.GeneralStockBatch{}).Where("item_id = ?", itemID).Select("COALESCE(SUM(available_quantity), 0)").Scan(&batches).Error; err != nil {
		t.Fatal(err)
	}
	var allocated int
	if err := db.Model(&model.GeneralAssetAllocation{}).Where("item_id = ? AND status = ?", itemID, model.GeneralAllocationStatusActive).Select("COALESCE(SUM(quantity), 0)").Scan(&allocated).Error; err != nil {
		t.Fatal(err)
	}
	if stock != stockWant || batches != batchWant || allocated != allocatedWant {
		t.Fatalf("inventory totals stock=%d batch=%d allocated=%d, want %d/%d/%d", stock, batches, allocated, stockWant, batchWant, allocatedWant)
	}
}
