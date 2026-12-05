# 数据库结构规范化设计

**日期**: 2026-04-11
**状态**: 已确认
**方案**: 方案 A — 4 套独立主表 + 独立操作子表

## 1. 背景与目标

### 1.1 现状问题

- `assets` 表有 45+ 字段，混装资产信息、待处理状态、财务信息、采购信息
- `asset_flows` 单表承载所有流转类型（采购/分配/领用/归还/维修/报废/调拨），查询效率低
- 通用资产（`general_*`）是完全独立的体系，与 IT 资产没有统一模式
- 缺少行政资产和无形资产的支持

### 1.2 目标

1. 按 4 种资产类型建立独立的主表和操作子表
2. 操作子表分为：入库(inbound)、出库(outbound)、归还(return)、维修(repair)、报废(scrap)、流水(flow)
3. 工作流引擎增强为模板化，支持按资产类型+业务类型配置审批流程
4. 可以重新初始化数据，无需数据迁移

### 1.3 资产类型定义

| 类型 | 说明 | 跟踪模式 |
|---|---|---|
| IT 设备 | 服务器、台式机、笔记本、显示器、网络设备等 | 个体跟踪 |
| 通用资产 | 低值易耗品（U盘、鼠标、键盘等） | 数量跟踪 |
| 行政资产 | 办公家具/设备（桌椅、空调、饮水机等）+ 行政耗材 | 个体+数量混合 |
| 无形资产 | 软件授权、专利、商标、域名、版权 | 个体跟踪 |

## 2. 主表设计

### 2.1 IT 设备主表 `it_assets`

由现有 `assets` 表演化，**保留所有现有字段**（包括 PendingUserID、ReturnRequestedBy 等功能字段），改表名为 `it_assets`。

```
it_assets
├── ID                      int64          primaryKey
├── AssetNo                 string         uniqueIndex;size:50;not null  资产编号
├── Category                string         size:20;not null;index        类别(SVR/PC/NB/MON等)
├── Ownership               string         size:20;not null;default:public  归属(public/personal)
├── Name                    string         size:100;not null             名称
├── Brand                   string         size:50                       品牌
├── Model                   string         size:100                      型号
├── SN                      string         uniqueIndex;size:100          序列号
├── Specifications          text           JSON                          规格(CPU/Memory/Storage/GPU/Other)
├── PurchaseDate            *time.Time                                   采购日期
├── PurchasePrice           decimal(12,2)                                采购价格
├── Supplier                string         size:100                      供应商名称
├── WarrantyYears           int                                          保修年限
├── WarrantyEndDate         *time.Time                                   保修到期日
├── Status                  string         size:20;not null;default:idle;index  状态
├── Location                string         size:200                      位置
├── ResponsibleUserID       *int64         index                         责任人
├── ResponsibleDepartmentID *int64         index                         责任部门
├── PendingUserID           *int64         index                         待处理用户
├── PendingDepartmentID     *int64         index                         待处理部门
├── PendingLocation         string         size:200                      待处理位置
├── ReturnRequestedByID     *int64         index                         归还申请人
├── ReturnRequestRemark     string         size:500                      归还申请备注
├── ReturnRequestedAt       *time.Time                                   归还申请时间
├── PhotoURL                string         size:255                      照片URL
├── QRCodeURL               string         size:255                      二维码URL
├── FinanceAssetNo          string         size:50                       财务资产编号
├── OriginalValue           decimal(12,2)                                原值
├── DepreciationYears       int                                          折旧年限
├── NetValue                decimal(12,2)                                净值
├── InvoiceNo               string         size:100                      发票号
├── ContractNo              string         size:100                      合同编号
├── PurchaseOrderNo         string         size:100                      采购订单号
├── PurchaseRequestNo       string         size:100                      采购申请单号
├── CreatedAt               time.Time
├── UpdatedAt               time.Time
└── DeletedAt               gorm.DeletedAt index                         软删除
```

状态常量：`idle`(闲置), `pending_accept`(待接受), `pending_return`(待归还确认), `in_use`(在用), `maintenance`(维修中), `scrapped`(已报废), `disposed`(已处置)

### 2.2 通用资产 `general_items` + `general_stocks`

保留现有结构，低值易耗品按数量管理。

```
general_items
├── ID           int64   primaryKey
├── DepartmentID *int64  index             所属部门
├── Category     string  size:50;not null;index  类别
├── Name         string  size:100;not null  名称
├── Brand        string  size:100           品牌
├── Model        string  size:100           型号
├── Unit         string  size:20            单位
├── Description  string  size:255           描述
├── Enabled      bool    default:true       是否启用
├── CreatedAt    time.Time
└── UpdatedAt    time.Time

general_stocks
├── ID            int64 primaryKey
├── ItemID        int64 index;not null      关联 general_items.ID
├── StockQuantity int   default:0           当前库存
├── SafetyStock   int   default:0           安全库存
├── CreatedAt     time.Time
└── UpdatedAt     time.Time
```

### 2.3 行政资产

#### 2.3.1 行政固定资产 `admin_assets`（个体跟踪）

```
admin_assets
├── ID                int64          primaryKey
├── AssetNo           string         uniqueIndex;size:50;not null  资产编号
├── Category          string         size:50;not null;index        类别(办公桌/椅/柜/空调/饮水机等)
├── Name              string         size:100;not null             名称
├── Brand             string         size:50                       品牌
├── Model             string         size:100                      型号
├── Color             string         size:50                       颜色
├── Size              string         size:100                      尺寸规格
├── PurchaseDate      *time.Time                                   采购日期
├── PurchasePrice     decimal(12,2)                                采购价格
├── SupplierID        *int64         index                         供应商ID(→suppliers)
├── FinanceAssetNo    string         size:50                       财务资产编号
├── OriginalValue     decimal(12,2)                                原值
├── NetValue          decimal(12,2)                                净值
├── Status            string         size:20;not null;default:idle;index  状态
├── Location          string         size:200                      位置
├── ResponsibleUserID *int64         index                         责任人
├── ResponsibleDeptID *int64         index                         责任部门
├── PendingUserID     *int64         index                         待处理用户
├── PendingDeptID     *int64         index                         待处理部门
├── PhotoURL          string         size:255                      照片
├── QRCodeURL         string         size:255                      二维码
├── Remark            string         size:500                      备注
├── CreatedAt         time.Time
├── UpdatedAt         time.Time
└── DeletedAt         gorm.DeletedAt index                         软删除
```

#### 2.3.2 行政耗材 `admin_consumable_items` + `admin_consumable_stocks`（数量跟踪）

结构同通用资产模式。

```
admin_consumable_items
├── ID          int64   primaryKey
├── Category    string  size:50;not null;index  类别
├── Name        string  size:100;not null       名称
├── Brand       string  size:100                品牌
├── Model       string  size:100                型号
├── Unit        string  size:20                 单位
├── Description string  size:255                描述
├── Enabled     bool    default:true            是否启用
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

admin_consumable_stocks
├── ID            int64 primaryKey
├── ItemID        int64 index;not null      关联 admin_consumable_items.ID
├── StockQuantity int   default:0           当前库存
├── SafetyStock   int   default:0           安全库存
├── CreatedAt     time.Time
└── UpdatedAt     time.Time
```

### 2.4 无形资产主表 `intangible_assets`（个体跟踪）

```
intangible_assets
├── ID               int64          primaryKey
├── AssetNo          string         uniqueIndex;size:50;not null  资产编号
├── Category         string         size:50;not null;index        类别(software_license/patent/trademark/domain/copyright)
├── Name             string         size:100;not null             名称
├── Version          string         size:50                       版本
├── Description      string         size:255                      描述
├── LicenseKey       string         size:255                      授权密钥
├── RegistrationNo   string         size:100                      注册号/专利号/商标号
├── Registrar        string         size:100                      注册商/颁发机构
├── RegisteredDate   *time.Time                                   注册日期
├── ExpiryDate       *time.Time                                   到期日期
├── LicensedQuantity int                                          授权数量(0=无限)
├── AssignedQuantity int                                          已分配数量
├── Scope            string         size:255                      使用范围
├── PurchaseDate     *time.Time                                   采购日期
├── PurchasePrice    decimal(12,2)                                采购价格
├── SupplierID       *int64         index                         供应商ID(→suppliers)
├── Status           string         size:20;not null;default:idle;index  状态
├── ResponsibleUserID *int64        index                         责任人
├── ResponsibleDeptID *int64        index                         责任部门
├── Remark           string         type:text                     备注
├── CreatedAt        time.Time
├── UpdatedAt        time.Time
└── DeletedAt        gorm.DeletedAt index                         软删除
```

状态常量：`idle`(闲置), `in_use`(在用), `expired`(已过期), `disposed`(已注销)

## 3. 操作子表设计

### 3.1 IT 设备操作子表

#### it_inbound_orders（入库单）

```
it_inbound_orders
├── ID           int64    primaryKey
├── OrderNo      string   uniqueIndex;size:32;not null  入库单号
├── Status       string   size:20;not null;index        状态(pending/approved/completed/rejected)
├── Source       string   size:20;not null              入库来源(purchase/transfer/donation)
├── InitiatorID  int64    index                         发起人
├── ApproverID   *int64   index                         审批人
├── WorkflowID   string   size:32;index                 关联工作流
├── Remark       string   size:500                      备注
├── CreatedAt    time.Time
└── UpdatedAt    time.Time

it_inbound_order_items
├── ID            int64   primaryKey
├── OrderID       int64   index;not null            关联 it_inbound_orders.ID
├── AssetID       int64   index;not null            关联 it_assets.ID
├── AssetNo       string  size:50                   资产编号快照
├── Name          string  size:100                  名称快照
├── Category      string  size:20                   类别快照
├── SN            string  size:100                  SN快照
├── PurchasePrice decimal(12,2)                     采购价格
├── SupplierID    *int64  index                     供应商
├── ContractNo    string  size:100                  合同号
├── InboundDate   *time.Time                       入库日期
├── CreatedAt     time.Time
└── UpdatedAt     time.Time
```

#### it_outbound_orders（出库/领用单）

```
it_outbound_orders
├── ID                int64    primaryKey
├── OrderNo           string   uniqueIndex;size:32;not null
├── Status            string   size:20;not null;index
├── ApplicantID       int64    index                         申请人
├── AssigneeID        *int64   index                         IT分配人
├── TargetUserID      *int64   index                         领用人
├── TargetDepartmentID *int64  index                         领用部门
├── TargetLocation    string   size:200                      领用位置
├── WorkflowID        string   size:32;index
├── Remark            string   size:500
├── CreatedAt         time.Time
└── UpdatedAt         time.Time

it_outbound_order_items
├── ID            int64      primaryKey
├── OrderID       int64      index;not null
├── AssetID       int64      index;not null
├── AssetNo       string     size:50
├── Name          string     size:100
├── OutboundDate  *time.Time
├── CreatedAt     time.Time
└── UpdatedAt     time.Time
```

#### it_return_orders（归还单）

```
it_return_orders
├── ID              int64    primaryKey
├── OrderNo         string   uniqueIndex;size:32;not null
├── Status          string   size:20;not null;index
├── ReturnerID      int64    index                         归还人
├── HandlerID       *int64   index                         接收人(IT工程师)
├── ReturnReason    string   size:500                      归还原因
├── ConditionReport string   type:text                     归还时状况
├── WorkflowID      string   size:32;index
├── Remark          string   size:500
├── CreatedAt       time.Time
└── UpdatedAt       time.Time

it_return_order_items
├── ID          int64      primaryKey
├── OrderID     int64      index;not null
├── AssetID     int64      index;not null
├── AssetNo     string     size:50
├── Name        string     size:100
├── ReturnDate  *time.Time
├── CreatedAt   time.Time
└── UpdatedAt   time.Time
```

#### it_repair_orders（维修单）

维修单为单资产操作（非批量），不含 order_items 子表。

```
it_repair_orders
├── ID               int64    primaryKey
├── OrderNo          string   uniqueIndex;size:32;not null
├── Status           string   size:20;not null;index        (pending/accepted/completed/rejected)
├── AssetID          int64    index;not null                 关联 it_assets.ID
├── FaultDescription string   type:text;not null             故障描述
├── RepairType       string   size:20;not null;default:manual  (manual/auto)
├── RequestCategory  string   size:20;not null;default:repair (repair/upgrade)
├── ApplicantID      int64    index                         申请人
├── HandlerID        *int64   index                         IT工程师
├── HandleResult     string   type:text                     处理结果
├── RejectReason     string   size:20                       拒绝原因(no_need/no_value)
├── UpdateCPU        string   size:100                      扩容后CPU
├── UpdateMemory     string   size:100                      扩容后内存
├── UpdateStorage    string   size:100                      扩容后存储
├── UpdateGPU        string   size:100                      扩容后GPU
├── UpdateOther      string   type:text                     其他更新
├── RepairCost       decimal(12,2)                         维修费用
├── HandledAt        *time.Time                            处理时间
├── WorkflowID       string   size:32;index
├── CreatedAt        time.Time
└── UpdatedAt        time.Time
```

#### it_scrap_orders（报废单）

```
it_scrap_orders
├── ID          int64    primaryKey
├── OrderNo     string   uniqueIndex;size:32;not null
├── Status      string   size:20;not null;index
├── InitiatorID int64    index                         发起人
├── WorkflowID  string   size:32;index
├── Remark      string   size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

it_scrap_order_items
├── ID           int64      primaryKey
├── OrderID      int64      index;not null
├── AssetID      int64      index;not null
├── AssetNo      string     size:50
├── Name         string     size:100
├── Category     string     size:20
├── ScrapReason  string     size:500
├── OriginalValue decimal(12,2)                        报废时原值
├── NetValue     decimal(12,2)                         报废时净值
├── ScrapDate    *time.Time
├── CreatedAt    time.Time
└── UpdatedAt    time.Time
```

#### it_asset_flows（流水/变更记录）

```
it_asset_flows
├── ID             int64    primaryKey
├── AssetID        int64    index;not null
├── FlowType       string   size:20;not null;index   (inbound/outbound/return/repair/scrap/transfer/update)
├── OrderID        *int64   index                    关联的操作单ID
├── FromUserID     *int64   index
├── ToUserID       *int64   index
├── FromDeptID     *int64   index
├── ToDeptID       *int64   index
├── OperatorID     int64    index;not null
├── Reason         string   size:500
├── Remark         string   type:text
├── SnapshotBefore string   type:text                JSON 变更前快照
├── SnapshotAfter  string   type:text                JSON 变更后快照
└── CreatedAt      time.Time
```

### 3.2 通用资产操作子表

#### general_inbound_orders（入库单）

```
general_inbound_orders
├── ID          int64    primaryKey
├── OrderNo     string   uniqueIndex;size:32;not null
├── Status      string   size:20;not null;index
├── InitiatorID int64    index
├── WorkflowID  string   size:32;index
├── Remark      string   size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

general_inbound_order_items
├── ID           int64      primaryKey
├── OrderID      int64      index;not null
├── ItemID       int64      index;not null           关联 general_items.ID
├── ItemName     string     size:100
├── Quantity     int        not null
├── UnitPrice    decimal(12,2)
├── SupplierID   *int64     index
├── PurchaseDate *time.Time
├── CreatedAt    time.Time
└── UpdatedAt    time.Time
```

#### general_outbound_orders（出库/领用单）

```
general_outbound_orders
├── ID                int64    primaryKey
├── OrderNo           string   uniqueIndex;size:32;not null
├── Status            string   size:20;not null;index
├── ApplicantID       int64    index
├── TargetUserID      *int64   index
├── TargetDepartmentID *int64  index
├── WorkflowID        string   size:32;index
├── Remark            string   size:500
├── CreatedAt         time.Time
└── UpdatedAt         time.Time

general_outbound_order_items
├── ID               int64   primaryKey
├── OrderID          int64   index;not null
├── ItemID           int64   index;not null
├── ItemName         string  size:100
├── Quantity         int     not null
├── ApprovedQuantity int     default:0
├── Remark           string  size:255
├── CreatedAt        time.Time
└── UpdatedAt        time.Time
```

#### general_return_orders（退回单）

```
general_return_orders
├── ID         int64    primaryKey
├── OrderNo    string   uniqueIndex;size:32;not null
├── Status     string   size:20;not null;index
├── ReturnerID int64    index
├── HandlerID  *int64   index
├── WorkflowID string   size:32;index
├── Remark     string   size:500
├── CreatedAt  time.Time
└── UpdatedAt  time.Time

general_return_order_items
├── ID        int64     primaryKey
├── OrderID   int64     index;not null
├── ItemID    int64     index;not null
├── ItemName  string    size:100
├── Quantity  int       not null
├── CreatedAt time.Time
└── UpdatedAt time.Time
```

#### general_asset_flows（流水）

```
general_asset_flows
├── ID         int64     primaryKey
├── ItemID     int64     index;not null
├── FlowType   string    size:20;not null;index  (inbound/outbound/return/adjust)
├── OrderID    *int64    index
├── UserID     *int64    index
├── OperatorID int64     index;not null
├── Quantity   int       default:0
├── Remark     string    size:255
└── CreatedAt  time.Time
```

注：通用资产无维修单和报废单，低值易耗品通过库存损耗处理。

### 3.3 行政资产操作子表

#### admin_inbound_orders（入库单）

```
admin_inbound_orders
├── ID          int64    primaryKey
├── OrderNo     string   uniqueIndex;size:32;not null
├── Status      string   size:20;not null;index
├── Source      string   size:20;not null           (purchase/transfer/donation)
├── InitiatorID int64    index
├── WorkflowID  string   size:32;index
├── Remark      string   size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

admin_inbound_order_items
├── ID            int64      primaryKey
├── OrderID       int64      index;not null
├── AssetID       int64      index;not null
├── AssetNo       string     size:50
├── Name          string     size:100
├── PurchasePrice decimal(12,2)
├── SupplierID    *int64     index
├── InboundDate   *time.Time
├── CreatedAt     time.Time
└── UpdatedAt     time.Time
```

#### admin_outbound_orders（出库/领用单）

```
admin_outbound_orders
├── ID                int64    primaryKey
├── OrderNo           string   uniqueIndex;size:32;not null
├── Status            string   size:20;not null;index
├── ApplicantID       int64    index
├── TargetUserID      *int64   index
├── TargetDepartmentID *int64  index
├── TargetLocation    string   size:200
├── WorkflowID        string   size:32;index
├── Remark            string   size:500
├── CreatedAt         time.Time
└── UpdatedAt         time.Time

admin_outbound_order_items
├── ID      int64 primaryKey
├── OrderID int64 index;not null
├── AssetID int64 index;not null
├── AssetNo string size:50
├── Name    string size:100
├── CreatedAt time.Time
└── UpdatedAt time.Time
```

#### admin_return_orders（归还单）

```
admin_return_orders
├── ID              int64    primaryKey
├── OrderNo         string   uniqueIndex;size:32;not null
├── Status          string   size:20;not null;index
├── ReturnerID      int64    index
├── HandlerID       *int64   index
├── ConditionReport string   type:text
├── WorkflowID      string   size:32;index
├── Remark          string   size:500
├── CreatedAt       time.Time
└── UpdatedAt       time.Time

admin_return_order_items
├── ID          int64 primaryKey
├── OrderID     int64 index;not null
├── AssetID     int64 index;not null
├── AssetNo     string size:50
├── Name        string size:100
├── CreatedAt   time.Time
└── UpdatedAt   time.Time
```

#### admin_repair_orders（维修单）

```
admin_repair_orders
├── ID               int64    primaryKey
├── OrderNo          string   uniqueIndex;size:32;not null
├── Status           string   size:20;not null;index
├── AssetID          int64    index;not null
├── FaultDescription string   type:text;not null
├── ApplicantID      int64    index
├── HandlerID        *int64   index
├── HandleResult     string   type:text
├── RepairCost       decimal(12,2)
├── HandledAt        *time.Time
├── WorkflowID       string   size:32;index
├── CreatedAt        time.Time
└── UpdatedAt        time.Time
```

#### admin_scrap_orders（报废单）

```
admin_scrap_orders
├── ID          int64    primaryKey
├── OrderNo     string   uniqueIndex;size:32;not null
├── Status      string   size:20;not null;index
├── InitiatorID int64    index
├── WorkflowID  string   size:32;index
├── Remark      string   size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

admin_scrap_order_items
├── ID            int64   primaryKey
├── OrderID       int64   index;not null
├── AssetID       int64   index;not null
├── AssetNo       string  size:50
├── Name          string  size:100
├── ScrapReason   string  size:500
├── OriginalValue decimal(12,2)
├── NetValue      decimal(12,2)
├── ScrapDate     *time.Time
├── CreatedAt     time.Time
└── UpdatedAt     time.Time
```

#### admin_asset_flows（流水）

```
admin_asset_flows
├── ID         int64     primaryKey
├── AssetID    int64     index;not null
├── FlowType   string    size:20;not null;index
├── OrderID    *int64    index
├── FromUserID *int64    index
├── ToUserID   *int64    index
├── FromDeptID *int64    index
├── ToDeptID   *int64    index
├── OperatorID int64     index;not null
├── Reason     string    size:500
├── Remark     string    type:text
└── CreatedAt  time.Time
```

### 3.4 行政耗材操作子表

结构与通用资产操作子表完全一致，表名前缀为 `admin_consumable_`：
- `admin_consumable_inbound_orders` + `admin_consumable_inbound_order_items`
- `admin_consumable_outbound_orders` + `admin_consumable_outbound_order_items`
- `admin_consumable_return_orders` + `admin_consumable_return_order_items`
- `admin_consumable_flows`

### 3.5 无形资产操作子表

#### intangible_inbound_orders（入库/登记单）

```
intangible_inbound_orders
├── ID          int64    primaryKey
├── OrderNo     string   uniqueIndex;size:32;not null
├── Status      string   size:20;not null;index
├── InitiatorID int64    index
├── WorkflowID  string   size:32;index
├── Remark      string   size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

intangible_inbound_order_items
├── ID             int64      primaryKey
├── OrderID        int64      index;not null
├── AssetID        int64      index;not null
├── AssetNo        string     size:50
├── Name           string     size:100
├── LicenseKey     string     size:255
├── RegistrationNo string     size:100
├── ExpiryDate     *time.Time
├── PurchasePrice  decimal(12,2)
├── SupplierID     *int64     index
├── CreatedAt      time.Time
└── UpdatedAt      time.Time
```

#### intangible_outbound_orders（出库/分配单）

```
intangible_outbound_orders
├── ID                int64    primaryKey
├── OrderNo           string   uniqueIndex;size:32;not null
├── Status            string   size:20;not null;index
├── ApplicantID       int64    index
├── TargetUserID      *int64   index
├── TargetDepartmentID *int64  index
├── WorkflowID        string   size:32;index
├── Remark            string   size:500
├── CreatedAt         time.Time
└── UpdatedAt         time.Time

intangible_outbound_order_items
├── ID               int64 primaryKey
├── OrderID          int64 index;not null
├── AssetID          int64 index;not null
├── AssetNo          string size:50
├── Name             string size:100
├── AssignedQuantity int    default:0
├── CreatedAt        time.Time
└── UpdatedAt        time.Time
```

#### intangible_scrap_orders（报废/注销单）

```
intangible_scrap_orders
├── ID          int64    primaryKey
├── OrderNo     string   uniqueIndex;size:32;not null
├── Status      string   size:20;not null;index
├── InitiatorID int64    index
├── WorkflowID  string   size:32;index
├── Remark      string   size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time

intangible_scrap_order_items
├── ID          int64 primaryKey
├── OrderID     int64 index;not null
├── AssetID     int64 index;not null
├── AssetNo     string size:50
├── Name        string size:100
├── ScrapReason string size:500
├── CreatedAt   time.Time
└── UpdatedAt   time.Time
```

#### intangible_asset_flows（流水）

```
intangible_asset_flows
├── ID         int64     primaryKey
├── AssetID    int64     index;not null
├── FlowType   string    size:20;not null;index  (inbound/outbound/scrap/expire/update)
├── OrderID    *int64    index
├── FromUserID *int64    index
├── ToUserID   *int64    index
├── FromDeptID *int64    index
├── ToDeptID   *int64    index
├── OperatorID int64     index;not null
├── Reason     string    size:500
├── Remark     string    type:text
└── CreatedAt  time.Time
```

注：无形资产无归还/维修。

## 4. 工作流引擎增强

### 4.1 workflow_templates 增强

新增 `AssetType` 和 `BusinessType` 字段，支持按资产类型+业务类型组合查找对应审批流程。

```
workflow_templates（增强）
├── ID           int64    primaryKey
├── Name         string   size:100;not null
├── AssetType    string   size:20;not null;index   新增：it/general/admin/admin_consumable/intangible
├── BusinessType string   size:20;not null;index   新增：inbound/outbound/return/repair/scrap
├── Steps        text     JSON                     步骤配置
├── Enabled      bool     default:true
├── Description  string   size:255
├── CreatedAt    time.Time
└── UpdatedAt    time.Time
```

Steps JSON 格式示例：
```json
[
  { "step": 1, "name": "采购申请", "role": "purchase", "required": true },
  { "step": 2, "name": "资产接收", "role": "asset_admin", "required": true },
  { "step": 3, "name": "IT分配", "role": "it_engineer", "required": true },
  { "step": 4, "name": "财务建卡", "role": "finance", "required": false }
]
```

### 4.2 workflow_instances 增强

新增 `AssetType` 字段，方便按资产类型筛选工作流。

## 5. 其他表调整

| 变更 | 说明 |
|---|---|
| `asset_categories` 保留，新增 `asset_type` 字段 | 类别定义仍统一管理，增加资产类型区分 |
| `suppliers` 保留不变 | 所有资产类型共用供应商表 |
| `acceptance_capitalization_prints` 保留 | 仅 IT 设备使用，保持不变 |
| `asset_receive_events` / `asset_receive_batch_events` 整合 | 合并入 `it_outbound_order_items` 或保留兼容 |
| `inventory_tasks` / `inventory_records` 扩展 | 增加 `asset_type` 字段 |
| `asset_snapshots` 扩展 | 增加 `asset_type` 字段 |
| `departments` / `users` 保留不变 | 组织架构不变 |
| `repair_requests` 替换 | 替换为 `it_repair_orders` + `admin_repair_orders` |

### 废弃的表

| 旧表 | 替代 |
|---|---|
| `assets` | `it_assets` |
| `asset_flows` | `it_asset_flows` + 其他类型流水表 |
| `repair_requests` | `it_repair_orders` + `admin_repair_orders` |
| `general_orders` / `general_order_items` | `general_outbound_orders` + `general_inbound_orders` 等 |
| `general_flow` | `general_asset_flows` |

## 6. 表数量汇总

| 类别 | 表数量 | 表名 |
|---|---|---|
| IT 设备 | 12 | it_assets, it_inbound/outbound/return/repair/scrap_orders, it_inbound/outbound/return/scrap_order_items, it_asset_flows |
| 通用资产 | 8 | general_items, general_stocks, general_inbound/outbound/return_orders, general_inbound/outbound/return_order_items, general_asset_flows |
| 行政固定资产 | 12 | admin_assets, admin_inbound/outbound/return/repair/scrap_orders, admin_inbound/outbound/return/scrap_order_items, admin_asset_flows |
| 行政耗材 | 8 | admin_consumable_items/stocks, admin_consumable_inbound/outbound/return_orders, admin_consumable_inbound/outbound/return_order_items, admin_consumable_flows |
| 无形资产 | 8 | intangible_assets, intangible_inbound/outbound/scrap_orders, intangible_inbound/outbound/scrap_order_items, intangible_asset_flows |
| 工作流 | 3 | workflow_templates, workflow_instances, workflow_steps |
| 公共 | 10+ | users, departments, suppliers, asset_categories, operation_logs, notification_logs, app_settings, session_tokens, wx_*, licenses, ... |
| **合计** | **~61** | |
