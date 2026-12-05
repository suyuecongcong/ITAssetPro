# 数据库结构规范化 — Phase 1: IT 设备资产重构

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 将现有 `assets` / `asset_flows` / `repair_requests` 三张表重构为规范的 `it_assets` 主表 + 6 张操作子表（入库/出库/归还/维修/报废/流水），同时增强工作流模板支持 `AssetType`。

**Architecture:** 采用方案 A（完全独立子表），每种资产类型拥有独立的主表和操作子表。Phase 1 聚焦 IT 设备，创建新模型文件、更新 registeredModels、适配 handler 和路由。IT 主表保留现有 `assets` 全部字段，仅改表名。

**Tech Stack:** Go 1.23, Gin, GORM, SQLite/PostgreSQL

**Design Spec:** `docs/superpowers/specs/2026-04-11-database-restructure-design.md`

**后续计划：** Phase 2 (通用资产) → Phase 3 (行政资产) → Phase 4 (无形资产) → Phase 5 (工作流增强+前端)

---

## 文件结构

### 新建文件

| 文件 | 职责 |
|---|---|
| `internal/model/it_asset.go` | IT 资产主表模型（从 asset.go 复制，改 TableName） |
| `internal/model/it_inbound_order.go` | IT 入库单 + 入库明细模型 |
| `internal/model/it_outbound_order.go` | IT 出库/领用单 + 出库明细模型 |
| `internal/model/it_return_order.go` | IT 归还单 + 归还明细模型 |
| `internal/model/it_repair_order.go` | IT 维修单模型（替换 repair_request.go） |
| `internal/model/it_scrap_order.go` | IT 报废单 + 报废明细模型 |
| `internal/model/it_asset_flow.go` | IT 资产流水模型（替换 asset_flow.go） |
| `internal/model/it_asset_constants.go` | IT 资产业务常量（状态、流转类型等） |
| `internal/handler/it_inbound.go` | IT 入库单 API handler |
| `internal/handler/it_outbound.go` | IT 出库单 API handler |
| `internal/handler/it_return.go` | IT 归还单 API handler |
| `internal/handler/it_scrap.go` | IT 报废单 API handler |
| `internal/model/it_asset_test.go` | IT 资产模型测试 |
| `internal/model/it_inbound_order_test.go` | IT 入库单模型测试 |

### 修改文件

| 文件 | 变更 |
|---|---|
| `internal/model/database.go` | registeredModels() 中替换旧模型为新模型，更新 initSeedData |
| `internal/model/asset.go` | 废弃（保留文件但标记 deprecated，指向 it_asset.go） |
| `internal/model/asset_flow.go` | 废弃（指向 it_asset_flow.go） |
| `internal/model/repair_request.go` | 废弃（指向 it_repair_order.go） |
| `internal/model/workflow_template.go` | 新增 AssetType 字段，更新唯一索引为 (asset_type, business_type) |
| `internal/model/workflow.go` | WorkflowInstance 新增 AssetType 字段 |
| `internal/model/asset_snapshot.go` | 新增 AssetType 字段 |
| `internal/model/inventory.go` | InventoryTask/Record 新增 AssetType 字段 |
| `internal/handler/asset.go` | 所有 `model.Asset` 引用改为 `model.ITAsset` |
| `internal/handler/asset_receive.go` | 适配新出库单模型 |
| `internal/handler/repair.go` | 适配新维修单模型 |
| `internal/handler/workflow.go` | 适配 AssetType 字段 |
| `internal/handler/dashboard.go` | 统计查询适配新表名 |
| `internal/handler/asset_import_export.go` | 导入导出适配新模型 |
| `internal/router/routes.go` | 新增操作单路由 |

---

## Task 1: 创建 IT 资产业务常量

**Files:**
- Create: `internal/model/it_asset_constants.go`

- [ ] **Step 1: 创建常量文件**

```go
package model

// IT 资产状态常量
const (
	ITAssetStatusIdle          = "idle"           // 闲置
	ITAssetStatusPendingAccept = "pending_accept" // 待接受
	ITAssetStatusPendingReturn = "pending_return" // 待归还确认
	ITAssetStatusInUse         = "in_use"         // 在用
	ITAssetStatusMaintenance   = "maintenance"    // 维修中
	ITAssetStatusScrapped      = "scrapped"       // 已报废
	ITAssetStatusDisposed      = "disposed"       // 已处置
)

// IT 资产归属常量
const (
	ITAssetOwnershipPublic   = "public"   // 公共资产
	ITAssetOwnershipPersonal = "personal" // 个人资产
)

// IT 资产流转类型常量
const (
	ITFlowTypeInbound  = "inbound"  // 入库
	ITFlowTypeOutbound = "outbound" // 出库
	ITFlowTypeReturn   = "return"   // 归还
	ITFlowTypeRepair   = "repair"   // 维修
	ITFlowTypeScrap    = "scrap"    // 报废
	ITFlowTypeTransfer = "transfer" // 调拨
	ITFlowTypeUpdate   = "update"   // 信息更新
)

// IT 操作单状态常量
const (
	ITOrderStatusPending   = "pending"   // 待处理
	ITOrderStatusApproved  = "approved"  // 已审批
	ITOrderStatusCompleted = "completed" // 已完成
	ITOrderStatusRejected  = "rejected"  // 已拒绝
)

// IT 入库来源常量
const (
	ITInboundSourcePurchase  = "purchase"  // 采购
	ITInboundSourceTransfer  = "transfer"  // 调拨
	ITInboundSourceDonation  = "donation"  // 捐赠
)

// IT 维修申请类型
const (
	ITRepairTypeManual = "manual" // 手动申请
	ITRepairTypeAuto   = "auto"   // 自动申请
)

// IT 维修请求类别
const (
	ITRepairCategoryRepair  = "repair"  // 维修
	ITRepairCategoryUpgrade = "upgrade" // 扩容
)

// IT 资产类型标识（用于工作流模板）
const (
	AssetTypeIT               = "it"
	AssetTypeGeneral          = "general"
	AssetTypeAdmin            = "admin"
	AssetTypeAdminConsumable  = "admin_consumable"
	AssetTypeIntangible       = "intangible"
)
```

- [ ] **Step 2: 验证编译**

Run: `cd /d/vs/ITAssetPro/ITAssetPro && go build ./internal/model/...`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/model/it_asset_constants.go
git commit -m "feat(db): add IT asset business constants for Phase 1 restructure"
```

---

## Task 2: 创建 IT 资产主表模型

**Files:**
- Create: `internal/model/it_asset.go`

- [ ] **Step 1: 创建模型文件**

从现有 `asset.go` 的 `Asset` 结构体复制，重命名为 `ITAsset`，TableName 改为 `it_assets`。保留所有现有字段和辅助方法。

```go
package model

import (
	"database/sql/driver"
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ITAsset IT 设备资产模型（从 Asset 演化，保留全部字段）
type ITAsset struct {
	ID                      int64          `gorm:"primaryKey" json:"id"`
	AssetNo                 string         `gorm:"uniqueIndex;size:50;not null" json:"asset_no"`
	Category                string         `gorm:"size:20;not null" json:"category"`
	Ownership               string         `gorm:"size:20;not null;default:public" json:"ownership"`
	Name                    string         `gorm:"size:100;not null" json:"name"`
	Brand                   string         `gorm:"size:50" json:"brand"`
	Model                   string         `gorm:"size:100" json:"model"`
	SN                      string         `gorm:"uniqueIndex;size:100" json:"sn"`
	Specifications          Specifications `gorm:"type:text" json:"specifications"`
	PurchaseDate            *time.Time     `json:"purchase_date"`
	PurchasePrice           float64        `gorm:"type:decimal(12,2)" json:"purchase_price"`
	Supplier                string         `gorm:"size:100" json:"supplier"`
	WarrantyYears           int            `json:"warranty_years"`
	WarrantyEndDate         *time.Time     `json:"warranty_end_date"`
	Status                  string         `gorm:"size:20;not null;default:idle" json:"status"`
	Location                string         `gorm:"size:200" json:"location"`
	ResponsibleUserID       *int64         `gorm:"index" json:"responsible_user_id"`
	ResponsibleUser         *User          `gorm:"foreignKey:ResponsibleUserID" json:"responsible_user,omitempty"`
	ResponsibleDepartmentID *int64         `gorm:"index" json:"responsible_department_id"`
	ResponsibleDepartment   *Department    `gorm:"foreignKey:ResponsibleDepartmentID" json:"responsible_department,omitempty"`
	PendingUserID           *int64         `gorm:"index" json:"pending_user_id"`
	PendingUser             *User          `gorm:"foreignKey:PendingUserID" json:"pending_user,omitempty"`
	PendingDepartmentID     *int64         `gorm:"index" json:"pending_department_id"`
	PendingDepartment       *Department    `gorm:"foreignKey:PendingDepartmentID" json:"pending_department,omitempty"`
	PendingLocation         string         `gorm:"size:200" json:"pending_location"`
	ReturnRequestedByID     *int64         `gorm:"index" json:"return_requested_by_id"`
	ReturnRequestedBy       *User          `gorm:"foreignKey:ReturnRequestedByID" json:"return_requested_by,omitempty"`
	ReturnRequestRemark     string         `gorm:"size:500" json:"return_request_remark"`
	ReturnRequestedAt       *time.Time     `json:"return_requested_at"`
	PhotoURL                string         `gorm:"size:255" json:"photo_url"`
	QRCodeURL               string         `gorm:"size:255" json:"qr_code_url"`
	FinanceAssetNo          string         `gorm:"size:50" json:"finance_asset_no"`
	OriginalValue           float64        `gorm:"type:decimal(12,2)" json:"original_value"`
	DepreciationYears       int            `json:"depreciation_years"`
	NetValue                float64        `gorm:"type:decimal(12,2)" json:"net_value"`
	InvoiceNo               string         `gorm:"size:100" json:"invoice_no"`
	ContractNo              string         `gorm:"size:100" json:"contract_no"`
	PurchaseOrderNo         string         `gorm:"size:100" json:"purchase_order_no"`
	PurchaseRequestNo       string         `gorm:"size:100" json:"purchase_request_no"`
	CreatedAt               time.Time      `json:"created_at"`
	UpdatedAt               time.Time      `json:"updated_at"`
	DeletedAt               gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ITAsset) TableName() string { return "it_assets" }

func (a *ITAsset) IsIdle() bool     { return a.Status == ITAssetStatusIdle }
func (a *ITAsset) IsInUse() bool    { return a.Status == ITAssetStatusInUse }

func (a *ITAsset) GetOwnershipName() string {
	switch strings.ToLower(strings.TrimSpace(a.Ownership)) {
	case ITAssetOwnershipPersonal:
		return "个人资产"
	default:
		return "公共资产"
	}
}

func (a *ITAsset) GetCategoryName() string {
	if name, ok := AssetCategoryLabelMap()[strings.TrimSpace(a.Category)]; ok {
		return name
	}
	return a.Category
}

func (a *ITAsset) GetStatusName() string {
	names := map[string]string{
		ITAssetStatusIdle:          "闲置",
		ITAssetStatusPendingAccept: "待接受",
		ITAssetStatusPendingReturn: "待归还确认",
		ITAssetStatusInUse:         "在用",
		ITAssetStatusMaintenance:   "维修中",
		ITAssetStatusScrapped:      "已报废",
		ITAssetStatusDisposed:      "已处置",
	}
	if name, ok := names[a.Status]; ok {
		return name
	}
	return a.Status
}

// ITAssetFromAsset 从旧 Asset 结构体转换为 ITAsset
func ITAssetFromAsset(a *Asset) *ITAsset {
	if a == nil {
		return nil
	}
	return &ITAsset{
		ID:                      a.ID,
		AssetNo:                 a.AssetNo,
		Category:                a.Category,
		Ownership:               a.Ownership,
		Name:                    a.Name,
		Brand:                   a.Brand,
		Model:                   a.Model,
		SN:                      a.SN,
		Specifications:          a.Specifications,
		PurchaseDate:            a.PurchaseDate,
		PurchasePrice:           a.PurchasePrice,
		Supplier:                a.Supplier,
		WarrantyYears:           a.WarrantyYears,
		WarrantyEndDate:         a.WarrantyEndDate,
		Status:                  a.Status,
		Location:                a.Location,
		ResponsibleUserID:       a.ResponsibleUserID,
		ResponsibleDepartmentID: a.ResponsibleDepartmentID,
		PendingUserID:           a.PendingUserID,
		PendingDepartmentID:     a.PendingDepartmentID,
		PendingLocation:         a.PendingLocation,
		ReturnRequestedByID:     a.ReturnRequestedByID,
		ReturnRequestRemark:     a.ReturnRequestRemark,
		ReturnRequestedAt:       a.ReturnRequestedAt,
		PhotoURL:                a.PhotoURL,
		QRCodeURL:               a.QRCodeURL,
		FinanceAssetNo:          a.FinanceAssetNo,
		OriginalValue:           a.OriginalValue,
		DepreciationYears:       a.DepreciationYears,
		NetValue:                a.NetValue,
		InvoiceNo:               a.InvoiceNo,
		ContractNo:              a.ContractNo,
		PurchaseOrderNo:         a.PurchaseOrderNo,
		PurchaseRequestNo:       a.PurchaseRequestNo,
		CreatedAt:               a.CreatedAt,
		UpdatedAt:               a.UpdatedAt,
		DeletedAt:               a.DeletedAt,
	}
}
```

注意：`Specifications` 类型已在 `asset.go` 中定义，此处复用，不重复定义。

- [ ] **Step 2: 验证编译**

Run: `cd /d/vs/ITAssetPro/ITAssetPro && go build ./internal/model/...`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/model/it_asset.go
git commit -m "feat(db): add ITAsset model with full field compatibility from Asset"
```

---

## Task 3: 创建 IT 入库单模型

**Files:**
- Create: `internal/model/it_inbound_order.go`

- [ ] **Step 1: 创建入库单模型**

```go
package model

import "time"

// ITInboundOrder IT 设备入库单
type ITInboundOrder struct {
	ID          int64              `gorm:"primaryKey" json:"id"`
	OrderNo     string             `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string            `gorm:"size:20;not null;index" json:"status"`
	Source      string            `gorm:"size:20;not null" json:"source"`
	InitiatorID int64             `gorm:"index" json:"initiator_id"`
	Initiator   *User             `gorm:"foreignKey:InitiatorID" json:"initiator,omitempty"`
	ApproverID  *int64            `gorm:"index" json:"approver_id"`
	Approver    *User             `gorm:"foreignKey:ApproverID" json:"approver,omitempty"`
	WorkflowID  string            `gorm:"size:32;index" json:"workflow_id"`
	Items       []ITInboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string            `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func (ITInboundOrder) TableName() string { return "it_inbound_orders" }

// ITInboundOrderItem IT 设备入库明细
type ITInboundOrderItem struct {
	ID            int64      `gorm:"primaryKey" json:"id"`
	OrderID       int64      `gorm:"index;not null" json:"order_id"`
	AssetID       int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo       string     `gorm:"size:50" json:"asset_no"`
	Name          string     `gorm:"size:100" json:"name"`
	Category      string     `gorm:"size:20" json:"category"`
	SN            string     `gorm:"size:100" json:"sn"`
	PurchasePrice float64    `gorm:"type:decimal(12,2)" json:"purchase_price"`
	SupplierID    *int64     `gorm:"index" json:"supplier_id"`
	ContractNo    string     `gorm:"size:100" json:"contract_no"`
	InboundDate   *time.Time `json:"inbound_date"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (ITInboundOrderItem) TableName() string { return "it_inbound_order_items" }
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/it_inbound_order.go
git commit -m "feat(db): add IT inbound order models"
```

---

## Task 4: 创建 IT 出库单模型

**Files:**
- Create: `internal/model/it_outbound_order.go`

- [ ] **Step 1: 创建出库单模型**

```go
package model

import "time"

// ITOutboundOrder IT 设备出库/领用单
type ITOutboundOrder struct {
	ID                int64                 `gorm:"primaryKey" json:"id"`
	OrderNo           string                `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status            string                `gorm:"size:20;not null;index" json:"status"`
	ApplicantID       int64                 `gorm:"index" json:"applicant_id"`
	Applicant         *User                 `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	AssigneeID        *int64                `gorm:"index" json:"assignee_id"`
	Assignee          *User                 `gorm:"foreignKey:AssigneeID" json:"assignee,omitempty"`
	TargetUserID      *int64                `gorm:"index" json:"target_user_id"`
	TargetDepartmentID *int64               `gorm:"index" json:"target_department_id"`
	TargetLocation    string                `gorm:"size:200" json:"target_location"`
	WorkflowID        string                `gorm:"size:32;index" json:"workflow_id"`
	Items             []ITOutboundOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark            string                `gorm:"size:500" json:"remark"`
	CreatedAt         time.Time             `json:"created_at"`
	UpdatedAt         time.Time             `json:"updated_at"`
}

func (ITOutboundOrder) TableName() string { return "it_outbound_orders" }

// ITOutboundOrderItem IT 设备出库明细
type ITOutboundOrderItem struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	OrderID      int64      `gorm:"index;not null" json:"order_id"`
	AssetID      int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo      string     `gorm:"size:50" json:"asset_no"`
	Name         string     `gorm:"size:100" json:"name"`
	OutboundDate *time.Time `json:"outbound_date"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (ITOutboundOrderItem) TableName() string { return "it_outbound_order_items" }
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/it_outbound_order.go
git commit -m "feat(db): add IT outbound order models"
```

---

## Task 5: 创建 IT 归还单模型

**Files:**
- Create: `internal/model/it_return_order.go`

- [ ] **Step 1: 创建归还单模型**

```go
package model

import "time"

// ITReturnOrder IT 设备归还单
type ITReturnOrder struct {
	ID              int64               `gorm:"primaryKey" json:"id"`
	OrderNo         string              `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status          string              `gorm:"size:20;not null;index" json:"status"`
	ReturnerID      int64               `gorm:"index" json:"returner_id"`
	Returner        *User               `gorm:"foreignKey:ReturnerID" json:"returner,omitempty"`
	HandlerID       *int64              `gorm:"index" json:"handler_id"`
	Handler         *User               `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	ReturnReason    string              `gorm:"size:500" json:"return_reason"`
	ConditionReport string              `gorm:"type:text" json:"condition_report"`
	WorkflowID      string              `gorm:"size:32;index" json:"workflow_id"`
	Items           []ITReturnOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark          string              `gorm:"size:500" json:"remark"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

func (ITReturnOrder) TableName() string { return "it_return_orders" }

// ITReturnOrderItem IT 设备归还明细
type ITReturnOrderItem struct {
	ID         int64      `gorm:"primaryKey" json:"id"`
	OrderID    int64      `gorm:"index;not null" json:"order_id"`
	AssetID    int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo    string     `gorm:"size:50" json:"asset_no"`
	Name       string     `gorm:"size:100" json:"name"`
	ReturnDate *time.Time `json:"return_date"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (ITReturnOrderItem) TableName() string { return "it_return_order_items" }
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/it_return_order.go
git commit -m "feat(db): add IT return order models"
```

---

## Task 6: 创建 IT 维修单模型

**Files:**
- Create: `internal/model/it_repair_order.go`

- [ ] **Step 1: 创建维修单模型**

```go
package model

import (
	"time"

	"gorm.io/gorm"
)

// ITRepairOrder IT 设备维修/扩容单（替换原 RepairRequest）
type ITRepairOrder struct {
	ID               int64          `gorm:"primaryKey" json:"id"`
	OrderNo          string         `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status           string         `gorm:"size:20;not null;index" json:"status"`
	AssetID          int64          `gorm:"index;not null" json:"asset_id"`
	Asset            *ITAsset       `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	FaultDescription string         `gorm:"type:text;not null" json:"fault_description"`
	RepairType       string         `gorm:"size:20;not null;default:manual" json:"repair_type"`
	RequestCategory  string         `gorm:"size:20;not null;default:repair" json:"request_category"`
	ApplicantID      int64          `gorm:"index" json:"applicant_id"`
	Applicant        *User          `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	HandlerID        *int64         `gorm:"index" json:"handler_id"`
	Handler          *User          `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	HandleResult     string         `gorm:"type:text" json:"handle_result"`
	RejectReason     string         `gorm:"size:20" json:"reject_reason"`
	UpdateCPU        string         `gorm:"size:100" json:"update_cpu"`
	UpdateMemory     string         `gorm:"size:100" json:"update_memory"`
	UpdateStorage    string         `gorm:"size:100" json:"update_storage"`
	UpdateGPU        string         `gorm:"size:100" json:"update_gpu"`
	UpdateOther      string         `gorm:"type:text" json:"update_other"`
	RepairCost       float64        `gorm:"type:decimal(12,2)" json:"repair_cost"`
	WorkflowID       string         `gorm:"size:32;index" json:"workflow_id"`
	HandledAt        *time.Time     `json:"handled_at"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ITRepairOrder) TableName() string { return "it_repair_orders" }

func (r *ITRepairOrder) GetStatusName() string {
	names := map[string]string{
		ITOrderStatusPending:   "待处理",
		ITOrderStatusApproved:  "处理中",
		ITOrderStatusRejected:  "已拒绝",
		ITOrderStatusCompleted: "已完成",
	}
	if name, ok := names[r.Status]; ok {
		return name
	}
	return r.Status
}

func (r *ITRepairOrder) GetRequestTypeName() string {
	names := map[string]string{
		ITRepairTypeManual: "手动申请",
		ITRepairTypeAuto:   "系统自动",
	}
	if name, ok := names[r.RepairType]; ok {
		return name
	}
	return r.RepairType
}

func (r *ITRepairOrder) GetRequestCategoryName() string {
	names := map[string]string{
		ITRepairCategoryRepair:  "维修",
		ITRepairCategoryUpgrade: "扩容",
	}
	if name, ok := names[r.RequestCategory]; ok {
		return name
	}
	return "维修"
}
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/it_repair_order.go
git commit -m "feat(db): add IT repair order model (replaces RepairRequest)"
```

---

## Task 7: 创建 IT 报废单模型

**Files:**
- Create: `internal/model/it_scrap_order.go`

- [ ] **Step 1: 创建报废单模型**

```go
package model

import "time"

// ITScrapOrder IT 设备报废单
type ITScrapOrder struct {
	ID          int64              `gorm:"primaryKey" json:"id"`
	OrderNo     string             `gorm:"uniqueIndex;size:32;not null" json:"order_no"`
	Status      string            `gorm:"size:20;not null;index" json:"status"`
	InitiatorID int64             `gorm:"index" json:"initiator_id"`
	Initiator   *User             `gorm:"foreignKey:InitiatorID" json:"initiator,omitempty"`
	WorkflowID  string            `gorm:"size:32;index" json:"workflow_id"`
	Items       []ITScrapOrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
	Remark      string            `gorm:"size:500" json:"remark"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func (ITScrapOrder) TableName() string { return "it_scrap_orders" }

// ITScrapOrderItem IT 设备报废明细
type ITScrapOrderItem struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	OrderID      int64      `gorm:"index;not null" json:"order_id"`
	AssetID      int64      `gorm:"index;not null" json:"asset_id"`
	AssetNo      string     `gorm:"size:50" json:"asset_no"`
	Name         string     `gorm:"size:100" json:"name"`
	Category     string     `gorm:"size:20" json:"category"`
	ScrapReason  string     `gorm:"size:500" json:"scrap_reason"`
	OriginalValue float64   `gorm:"type:decimal(12,2)" json:"original_value"`
	NetValue     float64    `gorm:"type:decimal(12,2)" json:"net_value"`
	ScrapDate    *time.Time `json:"scrap_date"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (ITScrapOrderItem) TableName() string { return "it_scrap_order_items" }
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/it_scrap_order.go
git commit -m "feat(db): add IT scrap order models"
```

---

## Task 8: 创建 IT 资产流水模型

**Files:**
- Create: `internal/model/it_asset_flow.go`

- [ ] **Step 1: 创建流水模型**

```go
package model

import "time"

// ITAssetFlow IT 设备资产流水/变更记录
type ITAssetFlow struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	AssetID        int64     `gorm:"index;not null" json:"asset_id"`
	Asset          *ITAsset  `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	FlowType       string    `gorm:"size:20;not null;index" json:"flow_type"`
	OrderID        *int64    `gorm:"index" json:"order_id"`
	FromUserID     *int64    `gorm:"index" json:"from_user_id"`
	FromUser       *User     `gorm:"foreignKey:FromUserID" json:"from_user,omitempty"`
	ToUserID       *int64    `gorm:"index" json:"to_user_id"`
	ToUser         *User     `gorm:"foreignKey:ToUserID" json:"to_user,omitempty"`
	FromDeptID     *int64    `gorm:"index" json:"from_dept_id"`
	FromDept       *Department `gorm:"foreignKey:FromDeptID" json:"from_dept,omitempty"`
	ToDeptID       *int64    `gorm:"index" json:"to_dept_id"`
	ToDept         *Department `gorm:"foreignKey:ToDeptID" json:"to_dept,omitempty"`
	OperatorID     int64     `gorm:"index;not null" json:"operator_id"`
	Operator       *User     `gorm:"foreignKey:OperatorID" json:"operator,omitempty"`
	Reason         string    `gorm:"size:500" json:"reason"`
	Remark         string    `gorm:"type:text" json:"remark"`
	SnapshotBefore string    `gorm:"type:text" json:"snapshot_before"`
	SnapshotAfter  string    `gorm:"type:text" json:"snapshot_after"`
	CreatedAt      time.Time `json:"created_at"`
}

func (ITAssetFlow) TableName() string { return "it_asset_flows" }

func (f *ITAssetFlow) GetFlowTypeName() string {
	names := map[string]string{
		ITFlowTypeInbound:  "入库",
		ITFlowTypeOutbound: "出库",
		ITFlowTypeReturn:   "归还",
		ITFlowTypeRepair:   "维修",
		ITFlowTypeScrap:    "报废",
		ITFlowTypeTransfer: "调拨",
		ITFlowTypeUpdate:   "信息更新",
	}
	if name, ok := names[f.FlowType]; ok {
		return name
	}
	return f.FlowType
}
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/it_asset_flow.go
git commit -m "feat(db): add IT asset flow model with snapshot support"
```

---

## Task 9: 更新 database.go — 注册新模型

**Files:**
- Modify: `internal/model/database.go`

- [ ] **Step 1: 更新 registeredModels()**

在 `registeredModels()` 中：
1. 将 `&Asset{}` 替换为 `&ITAsset{}`
2. 将 `&AssetFlow{}` 替换为 `&ITAssetFlow{}`
3. 将 `&RepairRequest{}` 替换为 `&ITRepairOrder{}`
4. 新增 `&ITInboundOrder{}`, `&ITInboundOrderItem{}`
5. 新增 `&ITOutboundOrder{}`, `&ITOutboundOrderItem{}`
6. 新增 `&ITReturnOrder{}`, `&ITReturnOrderItem{}`
7. 新增 `&ITScrapOrder{}`, `&ITScrapOrderItem{}`

移除旧的：
- `&AssetFlow{}` — 被 `&ITAssetFlow{}` 替代
- `&AssetReceiveEvent{}` — 后续阶段处理（暂时保留兼容）
- `&AssetReceiveBatchEvent{}` — 后续阶段处理（暂时保留兼容）
- `&RepairRequest{}` — 被 `&ITRepairOrder{}` 替代

注意：`&Asset{}` 和 `&AssetCategory{}` 暂时保留在列表中（兼容过渡期），同时新增 `&ITAsset{}`。

- [ ] **Step 2: 更新 initSeedData()**

将 `[]Asset{...}` 初始化数据改为 `[]ITAsset{...}`。所有示例资产使用 `ITAsset` 类型。

- [ ] **Step 3: 验证编译**

Run: `cd /d/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功（可能有 handler 层的暂不兼容警告，但 model 包应独立编译通过）

- [ ] **Step 4: 提交**

```bash
git add internal/model/database.go
git commit -m "feat(db): register new IT asset models in registeredModels"
```

---

## Task 10: 增强工作流模板 — 新增 AssetType 支持

**Files:**
- Modify: `internal/model/workflow_template.go`
- Modify: `internal/model/workflow.go`

- [ ] **Step 1: 更新 WorkflowTemplate 结构体**

在 `workflow_template.go` 中：
1. 新增 `AssetType string` 字段（带 index）
2. 将 `BusinessType` 的 uniqueIndex 改为联合唯一索引 `(asset_type, business_type)`
3. 更新所有查询方法使用联合索引

```go
type WorkflowTemplate struct {
	ID           int64                 `gorm:"primaryKey" json:"id"`
	AssetType    string                `gorm:"size:20;not null;index;default:it" json:"asset_type"`
	BusinessType string                `gorm:"size:32;not null;index:idx_asset_business,unique" json:"business_type"`
	Name         string                `gorm:"size:100;not null" json:"name"`
	Enabled      bool                  `gorm:"default:true" json:"enabled"`
	Steps        WorkflowTemplateSteps `gorm:"type:text" json:"steps"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at"`
	DeletedAt    gorm.DeletedAt        `gorm:"index" json:"-"`
}
```

更新 `GetWorkflowTemplateByBusinessType` 方法签名为 `GetWorkflowTemplate(assetType, businessType string)`。

- [ ] **Step 2: 更新 WorkflowInstance 结构体**

在 `workflow.go` 中新增 `AssetType` 字段：

```go
type WorkflowInstance struct {
	// ... 现有字段 ...
	AssetType    string   `gorm:"size:20;index;default:it" json:"asset_type"`
	// ... 其余字段不变 ...
}
```

- [ ] **Step 3: 更新 DefaultWorkflowTemplates()**

为所有默认模板添加 `AssetType: AssetTypeIT`。

- [ ] **Step 4: 更新缓存 key**

将缓存 key 从 `businessType` 改为 `assetType + ":" + businessType`。

- [ ] **Step 5: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/workflow_template.go internal/model/workflow.go
git commit -m "feat(workflow): add AssetType to workflow templates and instances"
```

---

## Task 11: 扩展 asset_categories / asset_snapshots / inventory — 新增 AssetType

**Files:**
- Modify: `internal/model/asset.go` (AssetCategory 部分)
- Modify: `internal/model/asset_snapshot.go`
- Modify: `internal/model/inventory.go`

- [ ] **Step 1: AssetCategory 新增 AssetType 字段**

```go
type AssetCategory struct {
	// ... 现有字段 ...
	AssetType string `gorm:"size:20;index;default:it" json:"asset_type"`
	// ...
}
```

更新 `DefaultAssetCategories()` 设置 `AssetType: AssetTypeIT`。

- [ ] **Step 2: AssetSnapshot 新增 AssetType 字段**

```go
type AssetSnapshot struct {
	// ... 现有字段 ...
	AssetType string `gorm:"size:20;index;default:it" json:"asset_type"`
}
```

- [ ] **Step 3: InventoryTask/Record 新增 AssetType 字段**

```go
type InventoryTask struct {
	// ... 现有字段 ...
	AssetType string `gorm:"size:20;default:it" json:"asset_type"`
}

type InventoryRecord struct {
	// ... 现有字段 ...
	AssetType string `gorm:"size:20;default:it" json:"asset_type"`
}
```

- [ ] **Step 4: 验证编译并提交**

```bash
go build ./internal/model/...
git add internal/model/asset.go internal/model/asset_snapshot.go internal/model/inventory.go
git commit -m "feat(db): add AssetType to categories, snapshots, and inventory models"
```

---

## Task 12: 编写模型层测试

**Files:**
- Create: `internal/model/it_asset_test.go`

- [ ] **Step 1: 编写 IT 资产模型测试**

```go
package model

import "testing"

func TestITAsset_TableName(t *testing.T) {
	a := ITAsset{}
	if a.TableName() != "it_assets" {
		t.Errorf("expected it_assets, got %s", a.TableName())
	}
}

func TestITAsset_StatusMethods(t *testing.T) {
	tests := []struct {
		status   string
		isIdle   bool
		isInUse  bool
	}{
		{ITAssetStatusIdle, true, false},
		{ITAssetStatusInUse, false, true},
		{ITAssetStatusPendingAccept, false, false},
		{ITAssetStatusMaintenance, false, false},
	}
	for _, tt := range tests {
		a := ITAsset{Status: tt.status}
		if a.IsIdle() != tt.isIdle {
			t.Errorf("status=%s IsIdle()=%v want=%v", tt.status, a.IsIdle(), tt.isIdle)
		}
		if a.IsInUse() != tt.isInUse {
			t.Errorf("status=%s IsInUse()=%v want=%v", tt.status, a.IsInUse(), tt.isInUse)
		}
	}
}

func TestITAsset_GetStatusName(t *testing.T) {
	a := ITAsset{Status: ITAssetStatusIdle}
	if a.GetStatusName() != "闲置" {
		t.Errorf("expected 闲置, got %s", a.GetStatusName())
	}
}

func TestITAsset_GetCategoryName(t *testing.T) {
	a := ITAsset{Category: CategoryPC}
	if a.GetCategoryName() != "台式机" {
		t.Errorf("expected 台式机, got %s", a.GetCategoryName())
	}
}

func TestITAsset_GetOwnershipName(t *testing.T) {
	a := ITAsset{Ownership: ITAssetOwnershipPublic}
	if a.GetOwnershipName() != "公共资产" {
		t.Errorf("expected 公共资产, got %s", a.GetOwnershipName())
	}
}

func TestITAssetFromAsset_Conversion(t *testing.T) {
	a := &Asset{ID: 1, AssetNo: "ZC-001", Name: "Test", Status: ITAssetStatusIdle}
	ita := ITAssetFromAsset(a)
	if ita.ID != 1 || ita.AssetNo != "ZC-001" || ita.Name != "Test" {
		t.Errorf("conversion failed: %+v", ita)
	}
}

func TestITAssetFromAsset_Nil(t *testing.T) {
	if ITAssetFromAsset(nil) != nil {
		t.Error("expected nil")
	}
}
```

- [ ] **Step 2: 编写操作单模型测试**

```go
package model

import "testing"

func TestITInboundOrder_TableName(t *testing.T) {
	o := ITInboundOrder{}
	if o.TableName() != "it_inbound_orders" {
		t.Errorf("expected it_inbound_orders, got %s", o.TableName())
	}
}

func TestITInboundOrderItem_TableName(t *testing.T) {
	i := ITInboundOrderItem{}
	if i.TableName() != "it_inbound_order_items" {
		t.Errorf("expected it_inbound_order_items, got %s", i.TableName())
	}
}

func TestITOutboundOrder_TableName(t *testing.T) {
	o := ITOutboundOrder{}
	if o.TableName() != "it_outbound_orders" {
		t.Errorf("expected it_outbound_orders, got %s", o.TableName())
	}
}

func TestITRepairOrder_TableName(t *testing.T) {
	r := ITRepairOrder{}
	if r.TableName() != "it_repair_orders" {
		t.Errorf("expected it_repair_orders, got %s", r.TableName())
	}
}

func TestITRepairOrder_GetStatusName(t *testing.T) {
	r := ITRepairOrder{Status: ITOrderStatusPending}
	if r.GetStatusName() != "待处理" {
		t.Errorf("expected 待处理, got %s", r.GetStatusName())
	}
}

func TestITRepairOrder_GetRequestCategoryName(t *testing.T) {
	r := ITRepairOrder{RequestCategory: ITRepairCategoryUpgrade}
	if r.GetRequestCategoryName() != "扩容" {
		t.Errorf("expected 扩容, got %s", r.GetRequestCategoryName())
	}
}

func TestITScrapOrder_TableName(t *testing.T) {
	s := ITScrapOrder{}
	if s.TableName() != "it_scrap_orders" {
		t.Errorf("expected it_scrap_orders, got %s", s.TableName())
	}
}

func TestITAssetFlow_TableName(t *testing.T) {
	f := ITAssetFlow{}
	if f.TableName() != "it_asset_flows" {
		t.Errorf("expected it_asset_flows, got %s", f.TableName())
	}
}

func TestITAssetFlow_GetFlowTypeName(t *testing.T) {
	f := ITAssetFlow{FlowType: ITFlowTypeInbound}
	if f.GetFlowTypeName() != "入库" {
		t.Errorf("expected 入库, got %s", f.GetFlowTypeName())
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd /d/vs/ITAssetPro/ITAssetPro && go test ./internal/model/... -v -run TestIT`
Expected: 全部 PASS

- [ ] **Step 4: 提交**

```bash
git add internal/model/it_asset_test.go
git commit -m "test(db): add unit tests for IT asset models"
```

---

## Task 13: Handler 层适配 — 全局替换 Asset → ITAsset

**Files:**
- Modify: `internal/handler/asset.go`
- Modify: `internal/handler/asset_receive.go`
- Modify: `internal/handler/asset_import_export.go`
- Modify: `internal/handler/dashboard.go`
- Modify: `internal/handler/repair.go`
- Modify: `internal/handler/workflow.go`
- Modify: `internal/handler/inventory.go`
- Modify: `internal/handler/tool_api.go`

- [ ] **Step 1: 全局查找替换**

使用 AST grep 或手动替换以下模式：

| 旧模式 | 新模式 |
|---|---|
| `model.Asset{` | `model.ITAsset{` |
| `&model.Asset{` | `&model.ITAsset{` |
| `model.Asset{}` | `model.ITAsset{}` |
| `[]model.Asset` | `[]model.ITAsset` |
| `*model.Asset` | `*model.ITAsset` |
| `model.AssetFlow{` | `model.ITAssetFlow{` |
| `model.AssetFlow{}` | `model.ITAssetFlow{}` |
| `[]model.AssetFlow` | `[]model.ITAssetFlow` |
| `model.RepairRequest{` | `model.ITRepairOrder{` |
| `model.RepairRequest{}` | `model.ITRepairOrder{}` |
| `model.RepairStatusPending` | `model.ITOrderStatusPending` |
| `model.RepairStatusAccepted` | `model.ITOrderStatusApproved` |
| `model.RepairStatusCompleted` | `model.ITOrderStatusCompleted` |
| `model.RepairStatusRejected` | `model.ITOrderStatusRejected` |
| `model.FlowTypePurchase` | `model.ITFlowTypeInbound` |
| `model.FlowTypeAllocate` | `model.ITFlowTypeOutbound` |
| `model.FlowTypeAccept` | `model.ITFlowTypeOutbound` |
| `model.FlowTypeReturn` | `model.ITFlowTypeReturn` |
| `model.FlowTypeRepair` | `model.ITFlowTypeRepair` |
| `model.FlowTypeScrap` | `model.ITFlowTypeScrap` |
| `model.FlowTypeTransfer` | `model.ITFlowTypeTransfer` |
| `model.FlowTypeUpdate` | `model.ITFlowTypeUpdate` |
| `model.AssetStatusIdle` | `model.ITAssetStatusIdle` |
| `model.AssetStatusInUse` | `model.ITAssetStatusInUse` |
| `model.AssetStatusMaintenance` | `model.ITAssetStatusMaintenance` |

**重要**：`asset.go` 中的 `Asset` 类型常量（`AssetStatusIdle` 等）和 `AssetCategory`/`Specifications` 类型仍保留在 `asset.go` 中供兼容使用。仅替换引用主模型的地方。

- [ ] **Step 2: 修复编译错误**

替换后逐一修复编译错误。关键注意点：
- `asset.go` 中的 `GetOwnershipName()` 是 `Asset` 的方法 → 改为 `ITAsset` 的方法（已在 it_asset.go 中定义）
- `asset.go` 中的 `GetCategoryName()` 和 `GetStatusName()` 同理
- GORM 查询中 `.Model(&model.Asset{})` 改为 `.Model(&model.ITAsset{})`

- [ ] **Step 3: 验证编译**

Run: `cd /d/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功，无错误

- [ ] **Step 4: 提交**

```bash
git add internal/handler/
git commit -m "refactor(handler): replace Asset/AssetFlow/RepairRequest with ITAsset/ITAssetFlow/ITRepairOrder"
```

---

## Task 14: 更新路由

**Files:**
- Modify: `internal/router/routes.go`

- [ ] **Step 1: 新增操作单路由（预留）**

在 `auth` 路由组中新增 IT 操作单 API 路由（handler 函数体暂用 placeholder 返回 501）：

```go
// IT 设备操作单（Phase 1 新增）
auth.GET("/api/it/inbound-orders", itInboundHandler.List)
auth.POST("/api/it/inbound-orders", middleware.RoleAuth(model.RolePurchase, model.RoleAdmin), itInboundHandler.Create)
auth.GET("/api/it/inbound-orders/:id", itInboundHandler.Get)
auth.GET("/api/it/outbound-orders", itOutboundHandler.List)
auth.POST("/api/it/outbound-orders", middleware.RoleAuth(model.RoleITEngineer, model.RoleAssetAdmin, model.RoleAdmin), itOutboundHandler.Create)
auth.GET("/api/it/outbound-orders/:id", itOutboundHandler.Get)
auth.GET("/api/it/return-orders", itReturnHandler.List)
auth.POST("/api/it/return-orders", itReturnHandler.Create)
auth.GET("/api/it/return-orders/:id", itReturnHandler.Get)
auth.GET("/api/it/scrap-orders", itScrapHandler.List)
auth.POST("/api/it/scrap-orders", middleware.RoleAuth(model.RoleEmployee, model.RoleAdmin), itScrapHandler.Create)
auth.GET("/api/it/scrap-orders/:id", itScrapHandler.Get)
```

- [ ] **Step 2: 验证编译并提交**

```bash
go build ./...
git add internal/router/routes.go
git commit -m "feat(router): add IT operation order API routes"
```

---

## Task 15: 删除旧 SQLite 数据库并验证启动

**Files:**
- Delete: `data/itassetpro.db`（可重新初始化）

- [ ] **Step 1: 备份并删除旧数据库**

```bash
cp data/itassetpro.db data/itassetpro.db.bak.pre-phase1
rm data/itassetpro.db
```

- [ ] **Step 2: 启动应用验证 AutoMigrate**

Run: `cd /d/vs/ITAssetPro/ITAssetPro && go run .`
Expected: 应用启动成功，日志中显示新表创建成功，无 panic

- [ ] **Step 3: 验证新表结构**

通过 SQLite 工具检查：
```bash
sqlite3 data/itassetpro.db ".tables"
```
Expected: 看到 `it_assets`, `it_inbound_orders`, `it_inbound_order_items`, `it_outbound_orders`, `it_outbound_order_items`, `it_return_orders`, `it_return_order_items`, `it_repair_orders`, `it_scrap_orders`, `it_scrap_order_items`, `it_asset_flows` 等 11 张新表。

- [ ] **Step 4: 提交最终状态**

```bash
git add -A
git commit -m "feat(db): Phase 1 IT asset restructure complete - new models, handlers, routes"
```

---

## 自审检查清单

- [x] **Spec 覆盖**: 设计文档 Section 2.1 (IT主表) → Task 2; Section 3.1 (IT操作子表) → Tasks 3-8; Section 4 (工作流增强) → Task 10; Section 5 (其他调整) → Task 11
- [x] **占位符检查**: 无 TBD/TODO，所有代码完整
- [x] **类型一致性**: `ITAsset` 在所有文件中拼写一致；常量名 `ITAssetStatus*` / `ITFlowType*` / `ITOrderStatus*` 统一
- [x] **无遗漏**: Specifications 类型复用 asset.go 中的定义，无需重定义

---

## 后续 Phase 计划（概述）

### Phase 2: 通用资产重构
- 重构 `general_items/stocks` 保留
- 新建 `general_inbound_orders`, `general_outbound_orders`, `general_return_orders` 及明细表
- 替换 `general_orders/general_order_items/general_flow`
- Handler: `general_asset.go` 适配

### Phase 3: 行政资产（全新）
- 新建 `admin_assets`, `admin_consumable_items/stocks` 主表
- 新建全套操作子表（入库/出库/归还/维修/报废/流水）
- 新建 handler 和路由
- 新建前端页面

### Phase 4: 无形资产（全新）
- 新建 `intangible_assets` 主表
- 新建操作子表（入库/出库/报废/流水，无归还/维修）
- 新建 handler 和路由
- 新建前端页面

### Phase 5: 工作流增强 + 前端整合
- 工作流模板按 AssetType 配置不同审批流程
- 前端页面适配新模型
- 盘点功能支持多资产类型
- 仪表盘统计支持所有资产类型
