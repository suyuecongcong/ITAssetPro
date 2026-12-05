# Asset Lifecycle Closure Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a data-safe, workflow-only lifecycle for general, administrative, and intangible assets, including category-specific fields, three allocation targets, mandatory return inspection, and IT-host component linkage.

**Architecture:** Preserve existing aggregate ledgers and order tables, extending them where they can represent the new behavior. Add only three general-asset structures that existing tables cannot express: stock batches, serialized units, and active/historical allocations. Put transactional inventory mutations in a focused service and keep HTTP handlers responsible for validation, authorization, workflow initiation, and response shaping.

**Tech Stack:** Go 1.24, Gin, GORM, SQLite, embedded Go HTML templates, vanilla JavaScript, existing workflow engine.

## Global Constraints

- Four asset families must use workflow completion for lifecycle state changes; ordinary edit endpoints must not mutate stock, responsibility, bindings, available licence quantity, or lifecycle status.
- Reuse existing order, stock, flow, workflow, category, administrative, and intangible tables wherever they can model the requirement.
- All stock, state, relationship, order, and workflow completion writes are transactional and idempotent.
- Existing rows and stock totals must survive migration unchanged; migration must be verified on a copied SQLite database.
- General asset outbound targets are exactly user, department/storage location, or IT asset.
- IT return cannot complete until every active bound component has one disposition: keep bound, restock, repair, scrap, or missing.
- Static JavaScript and CSS must be versioned and each page script initialized once.
- Every production change starts with a failing focused test and ends with focused tests before the next commit.

---

## File Structure

- Create `internal/model/general_asset_lifecycle.go`: JSON field schema, batch, unit, allocation, status, target, and disposition types.
- Create `internal/model/general_asset_lifecycle_test.go`: schema validation and model invariant tests.
- Modify `internal/model/asset.go`: add category profile fields without changing existing category keys.
- Modify `internal/model/general_asset.go`: add item attributes only.
- Modify `internal/model/general_outbound_order.go`: add target and workflow-posting fields.
- Modify `internal/model/general_return_order.go`: add inspection and disposition fields.
- Modify `internal/model/database.go`: register new models and run idempotent legacy batch backfill.
- Create `internal/model/general_asset_migration_test.go`: copied-database and idempotent backfill tests.
- Create `internal/service/general_asset_inventory.go`: atomic inbound, allocation, return inspection, scrap, and IT component query logic.
- Create `internal/service/general_asset_inventory_test.go`: transaction, conservation, idempotency, and concurrency tests.
- Create `internal/handler/general_asset_lifecycle.go`: new lifecycle APIs and response DTOs.
- Create `internal/handler/general_asset_lifecycle_test.go`: request validation and API integration tests.
- Create `internal/handler/it_component_return.go`: IT-bound component snapshot and mandatory disposition integration.
- Create `internal/handler/it_component_return_test.go`: host-return blocking and atomic posting tests.
- Modify `internal/model/workflow.go` and `internal/model/workflow_template.go`: add administrative consumable return workflow.
- Modify `internal/handler/admin_asset.go`, `internal/handler/asset_lifecycle_workflow.go`, and `internal/handler/workflow.go`: administrative fixed/consumable inspection and posting.
- Modify `internal/model/intangible_outbound_order.go` and `internal/handler/intangible_asset.go`: reusable allocation rows and target-aware release.
- Modify `internal/router/routes.go`: register lifecycle and component routes and provide static build version.
- Modify `web/templates/general_assets.html`, `web/templates/admin_assets.html`, `web/templates/intangible_assets.html`, workflow templates, and `web/templates/partials/_scripts.html`: expose complete lifecycle UI and remove duplicate script loading.
- Modify `web/static/js/app-general-assets.js`, `web/static/js/app-admin-assets.js`, and `web/static/js/app-intangible-assets.js`: category forms, target selection, inspection, and reliable modals.

---

### Task 1: Category Profiles and General Asset Lifecycle Models

**Files:**
- Create: `internal/model/general_asset_lifecycle.go`
- Create: `internal/model/general_asset_lifecycle_test.go`
- Modify: `internal/model/asset.go`
- Modify: `internal/model/general_asset.go`
- Modify: `internal/model/general_outbound_order.go`
- Modify: `internal/model/general_return_order.go`
- Modify: `internal/model/database.go`

**Interfaces:**
- Produces: `FieldSchema`, `JSONAttributes`, `AssetCategory.ValidateAttributes`, `GeneralStockBatch`, `GeneralAssetUnit`, `GeneralAssetAllocation`, target/status/disposition constants.
- Produces: extended order rows used by Tasks 3-5.

- [ ] **Step 1: Write failing schema and model tests**

```go
func TestAssetCategoryValidateAttributes(t *testing.T) {
    category := AssetCategory{FieldSchema: FieldSchema{
        {Key: "capacity_gb", Label: "容量", Type: FieldTypeNumber, Required: true, Min: float64Ptr(1)},
        {Key: "interface", Label: "接口", Type: FieldTypeSelect, Required: true, Options: []string{"SATA", "NVMe"}},
    }}
    if err := category.ValidateAttributes(JSONAttributes{"capacity_gb": 1024.0, "interface": "NVMe"}); err != nil { t.Fatal(err) }
    if err := category.ValidateAttributes(JSONAttributes{"interface": "USB"}); err == nil { t.Fatal("expected validation error") }
}

func TestSerializedUnitAndAllocationInvariants(t *testing.T) {
    unit := GeneralAssetUnit{ItemID: 1, SerialNumber: "SN-1", Status: GeneralUnitStatusInStock}
    allocation := GeneralAssetAllocation{ItemID: 1, UnitID: &unit.ID, TargetType: GeneralTargetITAsset, TargetITAssetID: int64Ptr(9), Quantity: 1}
    if err := allocation.Validate(); err != nil { t.Fatal(err) }
    allocation.Quantity = 2
    if err := allocation.Validate(); err == nil { t.Fatal("serialized allocation must have quantity one") }
}
```

- [ ] **Step 2: Run tests and verify RED**

Run: `go test ./internal/model -run 'TestAssetCategoryValidateAttributes|TestSerializedUnitAndAllocationInvariants' -count=1`

Expected: compile failure because lifecycle types do not exist.

- [ ] **Step 3: Add exact profile and lifecycle types**

```go
type JSONAttributes map[string]interface{}
type FieldDefinition struct {
    Key string `json:"key"`
    Label string `json:"label"`
    Type string `json:"type"`
    Required bool `json:"required"`
    Unit string `json:"unit,omitempty"`
    Options []string `json:"options,omitempty"`
    Min *float64 `json:"min,omitempty"`
    Max *float64 `json:"max,omitempty"`
    SortOrder int `json:"sort_order"`
}
type FieldSchema []FieldDefinition

type GeneralStockBatch struct {
    ID int64 `gorm:"primaryKey" json:"id,string"`
    ItemID int64 `gorm:"not null;index;uniqueIndex:idx_general_batch_key" json:"item_id,string"`
    BatchNo string `gorm:"size:64;not null;uniqueIndex:idx_general_batch_key" json:"batch_no"`
    InboundOrderID *int64 `gorm:"index" json:"inbound_order_id,string,omitempty"`
    SupplierID *int64 `gorm:"index" json:"supplier_id,string,omitempty"`
    StorageLocation string `gorm:"size:100;index" json:"storage_location"`
    Source string `gorm:"size:32" json:"source"`
    Quantity int `gorm:"not null" json:"quantity"`
    AvailableQuantity int `gorm:"not null;index" json:"available_quantity"`
    UnitPrice float64 `json:"unit_price"`
    ProductionDate *time.Time `json:"production_date,omitempty"`
    ExpiryDate *time.Time `json:"expiry_date,omitempty"`
    Attributes JSONAttributes `gorm:"type:text" json:"attributes"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
}

type GeneralAssetUnit struct {
    ID int64 `gorm:"primaryKey" json:"id,string"`
    ItemID int64 `gorm:"not null;index" json:"item_id,string"`
    BatchID int64 `gorm:"not null;index" json:"batch_id,string"`
    UnitNo string `gorm:"size:64;uniqueIndex" json:"unit_no"`
    SerialNumber string `gorm:"size:128;uniqueIndex" json:"serial_number"`
    Status string `gorm:"size:24;not null;index" json:"status"`
    Condition string `gorm:"size:32" json:"condition"`
    StorageLocation string `gorm:"size:100;index" json:"storage_location"`
    Attributes JSONAttributes `gorm:"type:text" json:"attributes"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
    DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

type GeneralAssetAllocation struct {
    ID int64 `gorm:"primaryKey" json:"id,string"`
    ItemID int64 `gorm:"not null;index" json:"item_id,string"`
    BatchID *int64 `gorm:"index" json:"batch_id,string,omitempty"`
    UnitID *int64 `gorm:"index" json:"unit_id,string,omitempty"`
    TargetType string `gorm:"size:24;not null;index" json:"target_type"`
    TargetUserID *int64 `gorm:"index" json:"target_user_id,string,omitempty"`
    TargetDepartmentID *int64 `gorm:"index" json:"target_department_id,string,omitempty"`
    TargetStorageLocation string `gorm:"size:100;index" json:"target_storage_location,omitempty"`
    TargetITAssetID *int64 `gorm:"index" json:"target_it_asset_id,string,omitempty"`
    Quantity int `gorm:"not null" json:"quantity"`
    Status string `gorm:"size:24;not null;index" json:"status"`
    OutboundOrderID *int64 `gorm:"index" json:"outbound_order_id,string,omitempty"`
    ReturnOrderID *int64 `gorm:"index" json:"return_order_id,string,omitempty"`
    StartedAt time.Time `json:"started_at"`
    EndedAt *time.Time `json:"ended_at,omitempty"`
}
```

Implement `driver.Valuer`/`sql.Scanner` on JSON types using the existing `FormData` pattern, strict field-type validation, exactly-one-target validation, and constants from the design. Add profile columns to `AssetCategory`, `Attributes` to `GeneralItem`, target columns to `GeneralOutboundOrder`, and inspection columns to `GeneralReturnOrderItem`. Register all three new models.

- [ ] **Step 4: Run focused and package tests**

Run: `go test ./internal/model -count=1`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/model
git commit -m "feat: add general asset lifecycle models"
```

### Task 2: Idempotent Legacy Batch Migration

**Files:**
- Create: `internal/model/general_asset_migration_test.go`
- Modify: `internal/model/database.go`
- Modify: `internal/model/general_asset_lifecycle.go`

**Interfaces:**
- Consumes: `GeneralStockBatch` from Task 1.
- Produces: `backfillLegacyGeneralStockBatches(db *gorm.DB) error` and stable `LEGACY-<item-id>` batch keys.

- [ ] **Step 1: Write failing preservation and idempotency test**

```go
func TestBackfillLegacyGeneralStockBatchesPreservesTotalsAndIsIdempotent(t *testing.T) {
    db := openTempSQLite(t)
    require.NoError(t, db.AutoMigrate(&GeneralItem{}, &GeneralStock{}, &GeneralStockBatch{}))
    require.NoError(t, db.Create(&GeneralItem{ID: 7, Category: "battery", Name: "AA电池", Unit: "节", Enabled: true}).Error)
    require.NoError(t, db.Create(&GeneralStock{ItemID: 7, StockQuantity: 18}).Error)
    require.NoError(t, backfillLegacyGeneralStockBatches(db))
    require.NoError(t, backfillLegacyGeneralStockBatches(db))
    var batches []GeneralStockBatch
    require.NoError(t, db.Where("item_id = ?", 7).Find(&batches).Error)
    require.Len(t, batches, 1)
    require.Equal(t, 18, batches[0].AvailableQuantity)
    var stock GeneralStock
    require.NoError(t, db.Where("item_id = ?", 7).First(&stock).Error)
    require.Equal(t, 18, stock.StockQuantity)
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/model -run TestBackfillLegacyGeneralStockBatchesPreservesTotalsAndIsIdempotent -count=1`

Expected: compile failure for missing backfill function.

- [ ] **Step 3: Implement transaction-safe backfill**

```go
func backfillLegacyGeneralStockBatches(db *gorm.DB) error {
    return db.Transaction(func(tx *gorm.DB) error {
        var stocks []GeneralStock
        if err := tx.Where("stock_quantity > 0").Find(&stocks).Error; err != nil { return err }
        for _, stock := range stocks {
            var count int64
            if err := tx.Model(&GeneralStockBatch{}).Where("item_id = ?", stock.ItemID).Count(&count).Error; err != nil { return err }
            if count != 0 { continue }
            batch := GeneralStockBatch{ItemID: stock.ItemID, BatchNo: fmt.Sprintf("LEGACY-%d", stock.ItemID), Source: "legacy", Quantity: stock.StockQuantity, AvailableQuantity: stock.StockQuantity}
            if err := tx.Create(&batch).Error; err != nil { return err }
        }
        return nil
    })
}
```

Call it after `AutoMigrate` succeeds. Do not synthesize allocations from ambiguous historical flows.

- [ ] **Step 4: Run migration tests twice**

Run: `go test ./internal/model -run 'TestBackfillLegacy|TestAutoMigrate' -count=2`

Expected: PASS both runs.

- [ ] **Step 5: Commit**

```bash
git add internal/model/database.go internal/model/general_asset_lifecycle.go internal/model/general_asset_migration_test.go
git commit -m "feat: preserve general stock during lifecycle migration"
```

### Task 3: Transactional General Inventory Service

**Files:**
- Create: `internal/service/general_asset_inventory.go`
- Create: `internal/service/general_asset_inventory_test.go`

**Interfaces:**
- Consumes: lifecycle models from Task 1.
- Produces: `PostInbound`, `PostOutbound`, `PostInspection`, `PostScrap`, and `ListITBoundComponents`.

- [ ] **Step 1: Write failing service tests for all target and disposition types**

```go
func TestGeneralInventoryLifecycleIsConservativeAndIdempotent(t *testing.T) {
    db := setupGeneralInventoryDB(t)
    svc := NewGeneralInventoryService(db)
    inbound := GeneralInboundPosting{PostingKey: "wf-in-1", ItemID: 1, Quantity: 2, BatchNo: "B1", Units: []GeneralUnitInput{{SerialNumber: "RAM-1"}, {SerialNumber: "RAM-2"}}}
    require.NoError(t, svc.PostInbound(inbound))
    require.NoError(t, svc.PostInbound(inbound))
    allocation, err := svc.PostOutbound(GeneralOutboundPosting{PostingKey: "wf-out-1", ItemID: 1, UnitIDs: []int64{unitID(t, db, "RAM-1")}, Target: GeneralTarget{Type: model.GeneralTargetITAsset, ITAssetID: 9}})
    require.NoError(t, err)
    require.Len(t, allocation, 1)
    require.NoError(t, svc.PostInspection(GeneralInspectionPosting{PostingKey: "wf-ret-1", Items: []GeneralInspectionItem{{AllocationID: allocation[0].ID, Quantity: 1, Disposition: model.GeneralDispositionRestock}}}))
    assertGeneralInventoryTotals(t, db, 1, 2, 2)
}

func TestGeneralInventoryRejectsIncompleteOrOverdrawnPosting(t *testing.T) {
    db := setupGeneralInventoryDB(t)
    svc := NewGeneralInventoryService(db)
    _, err := svc.PostOutbound(GeneralOutboundPosting{PostingKey: "wf-out", ItemID: 1, Quantity: 99, Target: GeneralTarget{Type: model.GeneralTargetUser, UserID: 1}})
    require.ErrorIs(t, err, ErrInsufficientGeneralStock)
    assertGeneralInventoryTotals(t, db, 1, 0, 0)
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/service -run TestGeneralInventory -count=1`

Expected: compile failure because service types do not exist.

- [ ] **Step 3: Implement service boundary and posting ledger**

```go
type GeneralInventoryService struct { db *gorm.DB }
type GeneralTarget struct { Type string; UserID, DepartmentID, ITAssetID int64; StorageLocation string }
type GeneralInboundPosting struct { PostingKey string; OrderID, ItemID int64; Quantity int; BatchNo, StorageLocation string; UnitPrice float64; Attributes model.JSONAttributes; Units []GeneralUnitInput }
type GeneralOutboundPosting struct { PostingKey string; OrderID, ItemID int64; Quantity int; BatchIDs, UnitIDs []int64; Target GeneralTarget; OperatorID int64 }
type GeneralInspectionItem struct { AllocationID int64; Quantity int; Disposition, ConditionReport, TargetStorageLocation string; Photos []string }
type GeneralInspectionPosting struct { PostingKey string; ReturnOrderID, OperatorID int64; Items []GeneralInspectionItem }

func (s *GeneralInventoryService) PostInbound(req GeneralInboundPosting) error
func (s *GeneralInventoryService) PostOutbound(req GeneralOutboundPosting) ([]model.GeneralAssetAllocation, error)
func (s *GeneralInventoryService) PostInspection(req GeneralInspectionPosting) error
func (s *GeneralInventoryService) PostScrap(req GeneralScrapPosting) error
func (s *GeneralInventoryService) ListITBoundComponents(itAssetID int64) ([]model.GeneralAssetAllocation, error)
```

Use existing workflow/order IDs as `PostingKey`; idempotency is proven by the completed order/workflow plus existing flow rows, not a duplicate inventory table. Use conditional updates such as `available_quantity >= ?` and `stock_quantity >= ?`, then verify `RowsAffected`. Every posting writes `general_stock_flows` and changes all related rows in one transaction.

- [ ] **Step 4: Add concurrency and rollback assertions**

Run: `go test ./internal/service -run 'TestGeneralInventory|TestConcurrentGeneralOutbound' -count=5`

Expected: PASS without negative stock or `database is locked` failures.

- [ ] **Step 5: Commit**

```bash
git add internal/service/general_asset_inventory.go internal/service/general_asset_inventory_test.go
git commit -m "feat: add transactional general inventory service"
```

### Task 4: General Lifecycle APIs and Three Outbound Targets

**Files:**
- Create: `internal/handler/general_asset_lifecycle.go`
- Create: `internal/handler/general_asset_lifecycle_test.go`
- Modify: `internal/handler/general_asset.go`
- Modify: `internal/handler/asset_lifecycle_workflow.go`
- Modify: `internal/router/routes.go`
- Modify: `internal/handler/workflow.go`

**Interfaces:**
- Consumes: Task 3 inventory service.
- Produces: category schema, batch, unit, allocation, IT-binding, outbound and inspection endpoints.

- [ ] **Step 1: Write failing handler integration tests**

```go
func TestGeneralOutboundWorkflowAcceptsExactlyThreeTargetFamilies(t *testing.T) {
    router, db := setupLifecycleRouter(t)
    for _, tc := range []struct { name, body string }{
        {"user", `{"item_id":"1","quantity":1,"target_type":"user","target_user_id":"2"}`},
        {"location", `{"item_id":"1","quantity":1,"target_type":"storage_location","target_storage_location":"A仓"}`},
        {"it", `{"item_id":"1","quantity":1,"target_type":"it_asset","target_it_asset_id":"8"}`},
    } {
        t.Run(tc.name, func(t *testing.T) { assertWorkflowCreated(t, router, db, http.MethodPost, "/api/general-assets/outbound-workflows", tc.body) })
    }
}

func TestGeneralOutboundWorkflowRejectsMultipleTargets(t *testing.T) {
    router, _ := setupLifecycleRouter(t)
    assertJSONStatus(t, router, http.MethodPost, "/api/general-assets/outbound-workflows", `{"item_id":"1","quantity":1,"target_type":"user","target_user_id":"2","target_it_asset_id":"8"}`, http.StatusBadRequest)
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/handler -run 'TestGeneralOutboundWorkflowAcceptsExactlyThreeTargetFamilies|TestGeneralOutboundWorkflowRejectsMultipleTargets' -count=1`

Expected: 404 or compile failure.

- [ ] **Step 3: Implement DTOs and route handlers**

```go
type GeneralOutboundWorkflowRequest struct {
    ItemID int64 `json:"item_id,string" binding:"required"`
    Quantity int `json:"quantity" binding:"required,min=1"`
    BatchIDs []int64 `json:"batch_ids"`
    UnitIDs []int64 `json:"unit_ids"`
    TargetType string `json:"target_type" binding:"required"`
    TargetUserID *int64 `json:"target_user_id,string,omitempty"`
    TargetDepartmentID *int64 `json:"target_department_id,string,omitempty"`
    TargetStorageLocation string `json:"target_storage_location,omitempty"`
    TargetITAssetID *int64 `json:"target_it_asset_id,string,omitempty"`
    Remark string `json:"remark"`
}
```

Add read routes for `/api/general-assets/categories/:value/schema`, `/batches`, `/units`, `/allocations`, and `/it-assets/:id/components`; add workflow initiation routes for inbound, outbound, return, and scrap. Validate controlled storage locations and scoped IT assets before creating a workflow. Workflow completion calls Task 3 methods.

- [ ] **Step 4: Run existing and new lifecycle tests**

Run: `GIN_MODE=release go test ./internal/handler -run 'TestGeneral|TestAssetLifecycle' -count=1`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/handler internal/router/routes.go
git commit -m "feat: expose complete general asset lifecycle APIs"
```

### Task 5: Mandatory IT Component Disposition

**Files:**
- Create: `internal/handler/it_component_return.go`
- Create: `internal/handler/it_component_return_test.go`
- Modify: `internal/handler/workflow.go`
- Modify: `internal/model/it_return_order.go`
- Modify: `web/templates/workflow/workflow_return.html`
- Modify: `web/static/js/app-workflow-actions.js`

**Interfaces:**
- Consumes: `ListITBoundComponents` and `PostInspection` from Task 3.
- Produces: `BoundComponentSnapshot` and strict `validateITReturnComponentDecisions`.

- [ ] **Step 1: Write failing atomic host-return tests**

```go
func TestITReturnCannotCompleteWithoutEveryBoundComponentDecision(t *testing.T) {
    h, db, workflow := setupITReturnWithBoundRAMAndDisk(t)
    err := h.completeITReturn(db, workflow, model.FormData{"component_dispositions": []interface{}{map[string]interface{}{"allocation_id": "1", "disposition": "restock"}}})
    require.ErrorContains(t, err, "仍有绑定组件未完成验收")
    assertHostStillAssigned(t, db, workflow.BusinessID)
    assertActiveComponentCount(t, db, workflow.BusinessID, 2)
}

func TestITReturnPostsHostAndAllComponentsAtomically(t *testing.T) {
    h, db, workflow := setupITReturnWithBoundRAMAndDisk(t)
    form := model.FormData{"component_dispositions": []interface{}{
        map[string]interface{}{"allocation_id": "1", "disposition": "keep_bound"},
        map[string]interface{}{"allocation_id": "2", "disposition": "restock", "target_storage_location": "A仓"},
    }}
    require.NoError(t, h.completeITReturn(db, workflow, form))
    assertHostReturned(t, db, workflow.BusinessID)
    assertComponentDisposition(t, db, 1, model.GeneralAllocationStatusActive)
    assertComponentDisposition(t, db, 2, model.GeneralAllocationStatusReturned)
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/handler -run 'TestITReturnCannotComplete|TestITReturnPostsHostAndAllComponentsAtomically' -count=1`

Expected: compile failure for component return integration.

- [ ] **Step 3: Implement snapshot, validation, and one transaction**

```go
type BoundComponentDecision struct {
    AllocationID int64 `json:"allocation_id,string"`
    Quantity int `json:"quantity"`
    Disposition string `json:"disposition"`
    ConditionReport string `json:"condition_report"`
    TargetStorageLocation string `json:"target_storage_location"`
}

func validateITReturnComponentDecisions(bound []model.GeneralAssetAllocation, decisions []BoundComponentDecision) error
```

Snapshot component IDs at initiation, reload active bindings at completion, require a decision for the union, and pass the existing workflow transaction into inventory posting so host and components commit together. `keep_bound` leaves allocation active while other dispositions end or transition it.

- [ ] **Step 4: Run IT lifecycle regression tests**

Run: `GIN_MODE=release go test ./internal/handler -run 'TestITReturn|TestAssetLifecycleWorkflow' -count=1`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/handler/it_component_return.go internal/handler/it_component_return_test.go internal/handler/workflow.go internal/model/it_return_order.go web/templates/workflow/workflow_return.html web/static/js/app-workflow-actions.js
git commit -m "feat: require component inspection during IT return"
```

### Task 6: Administrative Fixed and Consumable Closure

**Files:**
- Modify: `internal/model/workflow.go`
- Modify: `internal/model/workflow_template.go`
- Modify: `internal/handler/admin_asset.go`
- Modify: `internal/handler/asset_lifecycle_workflow.go`
- Modify: `internal/handler/workflow.go`
- Modify: `internal/handler/workflow_test.go`
- Modify: `internal/router/routes.go`
- Modify: `web/static/js/app-admin-assets.js`
- Modify: `web/templates/admin_assets.html`
- Create: `web/templates/workflow/workflow_admin_consumable_return.html`

**Interfaces:**
- Produces: `BusinessTypeAdminConsumableReturn` and a workflow-backed return posting using existing consumable return tables.

- [ ] **Step 1: Extend failing lifecycle tests**

```go
func TestAdminConsumableReturnUsesExistingReturnTables(t *testing.T) {
    router, db := setupAssetLifecycleRouter(t)
    createAdminConsumableHolding(t, db, 4, 7, 3)
    workflowID := postLifecycleWorkflow(t, router, "/api/admin-consumables/4/return-workflow", `{"quantity":2,"disposition":"restock"}`)
    completeLifecycleWorkflow(t, router, workflowID)
    require.Equal(t, int64(1), countRows(t, db, "admin_consumable_return_orders"))
    require.Equal(t, int64(1), countRows(t, db, "admin_consumable_return_order_items"))
    require.Equal(t, 2, adminConsumableStock(t, db, 4))
}

func TestAdminAssetResponseUsesNamesNotRawResponsibleID(t *testing.T) {
    response := getAdminAssets(t, setupAdminAssetRouter(t))
    require.Equal(t, "张三", response.Data[0].ResponsibleUserName)
    require.NotContains(t, response.RenderedText, ">42<")
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/handler -run 'TestAdminConsumableReturnUsesExistingReturnTables|TestAdminAssetResponseUsesNamesNotRawResponsibleID' -count=1`

Expected: missing workflow type/route or failed name assertion.

- [ ] **Step 3: Implement workflow and name response**

```go
const BusinessTypeAdminConsumableReturn = "admin_consumable_return"

type AdminAssetListItem struct {
    AdminAsset model.AdminAsset `json:"asset"`
    ResponsibleUserName string `json:"responsible_user_name"`
    ResponsibleDepartmentName string `json:"responsible_department_name"`
    StorageLocationName string `json:"storage_location_name"`
}
```

Register a default template; post inbound/outbound/return/scrap through existing fixed and consumable order tables. Add fixed and consumable scrap buttons, consumable return for returnable categories, and prohibit direct lifecycle status edits.

- [ ] **Step 4: Run administrative lifecycle tests**

Run: `GIN_MODE=release go test ./internal/handler -run 'TestAdmin|TestAssetLifecycle' -count=1`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/model/workflow.go internal/model/workflow_template.go internal/handler/admin_asset.go internal/handler/asset_lifecycle_workflow.go internal/handler/workflow.go internal/handler/workflow_test.go internal/router/routes.go web/static/js/app-admin-assets.js web/templates/admin_assets.html web/templates/workflow/workflow_admin_consumable_return.html
git commit -m "feat: close administrative asset lifecycle"
```

### Task 7: Intangible Targeted Allocation and Release

**Files:**
- Modify: `internal/model/intangible_outbound_order.go`
- Modify: `internal/handler/intangible_asset.go`
- Modify: `internal/handler/asset_lifecycle_workflow.go`
- Modify: `internal/handler/workflow.go`
- Modify: `internal/handler/workflow_test.go`
- Modify: `web/static/js/app-intangible-assets.js`
- Modify: `web/templates/intangible_assets.html`
- Modify: `web/templates/workflow/workflow_intangible_assign.html`
- Modify: `web/templates/workflow/workflow_intangible_return.html`

**Interfaces:**
- Produces: active authorization rows backed by extended `intangible_outbound_order_items`; no duplicate allocation table.

- [ ] **Step 1: Write failing target and over-release tests**

```go
func TestIntangibleAssignRequiresExactlyOneUserOrDepartment(t *testing.T) {
    router, _ := setupAssetLifecycleRouter(t)
    assertJSONStatus(t, router, http.MethodPost, "/api/intangible-assets/1/assign-workflow", `{"quantity":1}`, http.StatusBadRequest)
    assertJSONStatus(t, router, http.MethodPost, "/api/intangible-assets/1/assign-workflow", `{"quantity":1,"target_user_id":"2","target_department_id":"3"}`, http.StatusBadRequest)
}

func TestIntangibleReturnCannotReleaseMoreThanActiveGrant(t *testing.T) {
    router, db := setupIntangibleGrant(t, 2)
    assertJSONStatus(t, router, http.MethodPost, "/api/intangible-assets/1/return-workflow", `{"outbound_item_id":"1","quantity":3}`, http.StatusConflict)
    require.Equal(t, 2, intangibleAssignedQuantity(t, db, 1))
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/handler -run 'TestIntangibleAssignRequiresExactlyOneUserOrDepartment|TestIntangibleReturnCannotReleaseMoreThanActiveGrant' -count=1`

Expected: failed validation assertions.

- [ ] **Step 3: Extend and reuse outbound item rows**

```go
type IntangibleOutboundOrderItem struct {
    // existing fields remain unchanged
    Status string `gorm:"size:20;not null;default:active;index" json:"status"`
    ReleasedQuantity int `gorm:"default:0" json:"released_quantity"`
    StartedAt *time.Time `json:"started_at,omitempty"`
    EndedAt *time.Time `json:"ended_at,omitempty"`
}
```

Validate one target at initiation, select a specific active outbound item at release, use a conditional update on remaining quantity, and expose searchable user/department selectors in both list and workflow pages.

- [ ] **Step 4: Run intangible lifecycle tests**

Run: `GIN_MODE=release go test ./internal/handler -run 'TestIntangible|TestAssetLifecycle' -count=1`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/model/intangible_outbound_order.go internal/handler/intangible_asset.go internal/handler/asset_lifecycle_workflow.go internal/handler/workflow.go internal/handler/workflow_test.go web/static/js/app-intangible-assets.js web/templates/intangible_assets.html web/templates/workflow/workflow_intangible_assign.html web/templates/workflow/workflow_intangible_return.html
git commit -m "feat: track intangible asset grants and releases"
```

### Task 8: Reliable Modals, Category UI, and Static Versioning

**Files:**
- Modify: `internal/router/routes.go`
- Modify: `web/templates/partials/_scripts.html`
- Modify: `web/templates/general_assets.html`
- Modify: `web/templates/admin_assets.html`
- Modify: `web/templates/intangible_assets.html`
- Modify: `web/static/js/app-general-assets.js`
- Modify: `web/static/js/app-admin-assets.js`
- Modify: `web/static/js/app-intangible-assets.js`
- Modify: `web/static/css/tailwind.css`

**Interfaces:**
- Consumes: lifecycle endpoints from Tasks 4, 6, and 7.
- Produces: one initialization per app, versioned embedded resources, dynamic category fields, and complete modal actions.

- [ ] **Step 1: Add source-level regression tests**

```go
func TestIntangibleAssetScriptLoadedOnceAndStaticAssetsVersioned(t *testing.T) {
    rendered := renderTemplate(t, "intangible_assets.html", gin.H{"static_version": "test-build"})
    require.Equal(t, 1, strings.Count(rendered, "app-intangible-assets.js"))
    require.Contains(t, rendered, "app-intangible-assets.js?v=test-build")
}

func TestAssetPagesContainAllLifecycleActions(t *testing.T) {
    requireTemplateActions(t, "general_assets.html", "入库", "出库", "回收", "报废", "绑定 IT 设备")
    requireTemplateActions(t, "admin_assets.html", "入库", "下发", "回收", "报废")
    requireTemplateActions(t, "intangible_assets.html", "入库", "授权", "回收", "注销")
}
```

- [ ] **Step 2: Run and verify RED**

Run: `go test ./internal/router ./internal/handler -run 'TestIntangibleAssetScriptLoadedOnceAndStaticAssetsVersioned|TestAssetPagesContainAllLifecycleActions' -count=1`

Expected: missing version query and duplicate script assertion failure.

- [ ] **Step 3: Implement static version and idempotent modal initialization**

```go
func staticVersion() string {
    if value := strings.TrimSpace(os.Getenv("APP_STATIC_VERSION")); value != "" { return value }
    if info, ok := debug.ReadBuildInfo(); ok {
        for _, setting := range info.Settings {
            if setting.Key == "vcs.revision" && len(setting.Value) >= 12 { return setting.Value[:12] }
        }
    }
    return "dev"
}

function once(name, initializer) {
  window.__itAssetProInitializers = window.__itAssetProInitializers || {};
  if (window.__itAssetProInitializers[name]) return;
  window.__itAssetProInitializers[name] = true;
  initializer();
}
```

Pass `static_version` to all rendered pages through the router/template data helper, append it to scripts/styles, remove the inline intangible script, and render fields from category schema. Modal roots must explicitly set visible pointer events and focus the first enabled control.

- [ ] **Step 4: Run handler/router tests and build**

Run: `go test ./internal/router ./internal/handler -count=1 && go build ./...`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/router/routes.go web/templates web/static/js web/static/css/tailwind.css
git commit -m "fix: make asset lifecycle modals reliable"
```

### Task 9: Database-Copy, Full-Suite, and Browser Verification

**Files:**
- Create: `scripts/verify_asset_lifecycle_migration.sh`
- Create: `internal/model/asset_lifecycle_copy_test.go`
- Modify: `docs/superpowers/specs/2026-07-15-asset-lifecycle-closure-design.md` only if verified implementation details differ.

**Interfaces:**
- Consumes: all earlier tasks.
- Produces: reproducible migration and end-to-end evidence.

- [ ] **Step 1: Add copied-database verifier test**

```go
func TestAssetLifecycleMigrationOnDatabaseCopy(t *testing.T) {
    source := os.Getenv("ITASSETPRO_MIGRATION_SOURCE")
    if source == "" { t.Skip("set ITASSETPRO_MIGRATION_SOURCE for real database copy verification") }
    before := snapshotCriticalCounts(t, source)
    copyPath := copySQLiteDatabase(t, source)
    db := openSQLitePath(t, copyPath)
    require.NoError(t, autoMigrateFor(db))
    after := snapshotCriticalCounts(t, copyPath)
    require.Equal(t, before.CriticalRows, after.CriticalRows)
    require.Equal(t, before.GeneralStockByItem, after.GeneralStockByItem)
    requireBatchTotalsMatchAggregateStock(t, db)
}
```

- [ ] **Step 2: Run focused lifecycle suites**

Run: `GIN_MODE=release go test ./internal/model ./internal/service ./internal/handler -run 'General|Admin|Intangible|ITReturn|AssetLifecycle' -count=1`

Expected: PASS.

- [ ] **Step 3: Run real copied-database migration verifier**

Run: `ITASSETPRO_MIGRATION_SOURCE="$PWD/data/itassetpro.db" go test ./internal/model -run TestAssetLifecycleMigrationOnDatabaseCopy -count=1 -v`

Expected: PASS with unchanged critical row counts and matching stock totals.

- [ ] **Step 4: Run full backend verification**

Run: `GIN_MODE=release go test ./... -count=1`

Expected: PASS.

Run: `go build ./...`

Expected: PASS.

- [ ] **Step 5: Run browser verification against a temporary database**

Launch the built binary with a temp SQLite path, then use the in-app browser to log in and verify:

1. General asset modal opens; category changes fields; a serialized RAM/disk can be entered; user/location/IT targets are selectable.
2. IT return shows bound RAM/disk and refuses submission until every component disposition is selected.
3. Administrative fixed and consumable tabs expose all four lifecycle actions; responsible user is a name.
4. Intangible authorization requires a user or department and return selects an active grant.
5. Browser console has no JavaScript errors; each asset app initializes once.

Expected: all five checks pass.

- [ ] **Step 6: Review final diff and commit verification artifacts**

Run: `git diff --check && git status --short && git log --oneline --decorate -12`

Expected: no whitespace errors and only intended files.

```bash
git add scripts/verify_asset_lifecycle_migration.sh internal/model/asset_lifecycle_copy_test.go docs/superpowers/specs/2026-07-15-asset-lifecycle-closure-design.md
git commit -m "test: verify asset lifecycle migration and closure"
```

---

## Final Requirement Audit

- Four original breakpoints have direct handler/UI regression tests.
- General asset category fields cover optical discs, batteries, mice, keyboards, RAM, and disks.
- Bulk and serialized tracking are both tested.
- User, department/location, and IT host targets are all tested.
- IT host return queries current active bindings and blocks incomplete component dispositions.
- Existing administrative consumable and intangible outbound tables are reused.
- Migration is append-only, idempotent, and verified on a database copy.
- Focused tests, full `go test ./...`, `go build ./...`, and browser checks are all required before completion.
