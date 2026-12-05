# 资产模板差异化设计

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task.

**Goal:** 为通用资产、行政资产、无形资产实现按分类区分的字段模板和差异化流程，使用扩展列方案。

**Architecture:** 在现有资产表上直接新增分类专属列，前端根据分类动态渲染表单字段。无形资产只做登记不走领用流程；行政资产扩展企业常见分类；通用资产增加完整生命周期（维修/报废）。

**Tech Stack:** Go + Gin + GORM + SQLite, HTML模板 + Tailwind CSS + Vanilla JS

---

## 1. 无形资产扩展

### 1.1 新增分类

现有5种：`software_license`(软件许可)、`patent`(专利)、`trademark`(商标)、`domain`(域名)、`copyright`(版权)

新增2种：
- `account`(账号资产) — 账号密码、余额、绑定信息
- `membership`(会员资产) — 会员等级、有效期、剩余次数

共7种分类。

### 1.2 IntangibleAsset 新增列

| 列名 | Go类型 | GORM定义 | 说明 | 适用分类 |
|------|--------|---------|------|---------|
| AccountUsername | string | `size:200` | 账号/用户名 | account, membership |
| AccountPassword | string | `size:500` | 密码（AES加密存储，前端脱敏显示） | account, membership |
| AccountBalance | float64 | `type:decimal(12,2)` | 余额 | account |
| BoundPhone | string | `size:50` | 绑定手机号 | account |
| BoundEmail | string | `size:200` | 绑定邮箱 | account |
| MembershipLevel | string | `size:50` | 会员等级 | membership |
| MembershipStartDate | *time.Time | | 会员开始日期 | membership |
| RemainingCredits | int | | 剩余次数/点数 | membership |

复用已有字段：`expiry_date`(到期日)、`registered_date`(注册日)、`purchase_price`(购买价格)、`supplier_id`(供应商)。

### 1.3 分类字段映射

**account（账号资产）必填/显示字段：**
- 基础：asset_no, name, status, purchase_price
- 专属：account_username, account_password, account_balance, bound_phone, bound_email
- 可选：expiry_date, remark

**membership（会员资产）必填/显示字段：**
- 基础：asset_no, name, status, purchase_price
- 专属：account_username, account_password, membership_level, membership_start_date, remaining_credits, expiry_date
- 可选：remark

**software_license（软件许可）：**
- 保持现有字段：license_key, licensed_quantity, assigned_quantity, version, scope

**patent / trademark / domain / copyright：**
- 保持现有字段：registration_no, registrar, registered_date, expiry_date, scope

### 1.4 流程

无形资产所有分类仅做登记管理（CRUD），不走领用/归还/分配工作流。状态流转简化为：
- `idle`(闲置) → `in_use`(在用) → `expired`(已到期) → `scrapped`(已报废)

---

## 2. 行政资产扩展

### 2.1 分类模板

| 分类代码 | 中文名 | 专属字段 |
|---------|--------|---------|
| furniture | 办公家具 | material(材质), location_detail(具体位置), color, size |
| office_equipment | 办公设备 | sn(序列号), warranty_end_date(质保到期日) |
| appliance | 家电 | power_rating(功率), warranty_end_date |
| vehicle | 车辆 | plate_number(车牌号), engine_no(发动机号), insurance_date(保险到期日) |
| transport | 交通工具 | sn(序列号) |
| decoration | 装饰/绿化 | material(材质) |

所有分类共享：asset_no, category, name, brand, model, color, size, purchase_date, purchase_price, supplier_id, finance_asset_no, original_value, net_value, status, location, remark。

### 2.2 AdminAsset 新增列

| 列名 | Go类型 | GORM定义 | 说明 |
|------|--------|---------|------|
| Material | string | `size:50` | 材质（家具/装饰用） |
| LocationDetail | string | `size:200` | 具体位置描述 |
| SN | string | `size:100` | 序列号 |
| WarrantyEndDate | *time.Time | | 质保到期日 |
| PlateNumber | string | `size:50` | 车牌号 |
| EngineNo | string | `size:100` | 发动机号 |
| InsuranceDate | *time.Time | | 保险到期日 |
| PowerRating | string | `size:50` | 功率 |

### 2.3 流程

行政资产保持现有固定资产+耗材库存管理，不做领用工作流。状态保持 `idle`/`in_use`/`scrapped`。

---

## 3. 通用资产生命周期扩展

### 3.1 现有流程保留

- 库存管理：GeneralItem + GeneralStock
- 申请/发放/退回：GeneralOrder + GeneralFlow

### 3.2 新增 GeneralRepairOrder 表

| 列名 | Go类型 | GORM定义 | 说明 |
|------|--------|---------|------|
| ID | int64 | `primaryKey` | 主键 |
| ItemID | int64 | `index;not null` | 关联物品ID |
| ApplicantID | int64 | `index` | 申请人 |
| HandlerID | *int64 | `index` | 处理人 |
| RequestCategory | string | `size:50` | 请求分类 |
| FaultDescription | string | `type:text` | 故障描述 |
| HandleResult | string | `type:text` | 处理结果 |
| RejectReason | string | `size:500` | 拒绝原因 |
| Status | string | `size:20;not null;default:pending` | 状态 |
| CreatedAt | time.Time | | 创建时间 |
| UpdatedAt | time.Time | | 更新时间 |
| HandledAt | *time.Time | | 处理时间 |

维修单状态：`pending`(待处理) → `approved`(已批准) / `rejected`(已拒绝) → `completed`(已完成)

### 3.3 GeneralFlow 新增类型

在现有 `issue`/`return`/`adjust` 基础上新增：
- `scrap` — 报废流出，reason 字段记录报废原因

### 3.4 通用资产状态扩展

在现有 `enabled`/`disabled` 基础上，为 GeneralItem 增加资产状态：
- `enabled`(可用) — 正常可用
- `disabled`(停用) — 已停用
- `scrapped`(已报废) — 已报废

### 3.5 新增 API 端点

**维修单：**
- `POST /general-assets/repairs` — 创建维修申请
- `GET /general-assets/repairs` — 维修单列表
- `PUT /general-assets/repairs/:id` — 处理维修单（批准/拒绝/完成）
- `GET /general-assets/repairs/:id` — 维修单详情

**报废：**
- `POST /general-assets/scrap` — 报废物品（调整库存 + 记录流水 + 更新状态）

---

## 4. 前端表单动态渲染

### 4.1 实现方式

每个资产页面的创建/编辑表单，根据 `category` 选择动态显示/隐藏字段组。通过 JS 监听 category 下拉框变化，控制字段容器的显示。

### 4.2 字段模板定义

每个资产类型维护一个 category → fields 映射（在 JS 中定义），格式：

```js
const categoryFields = {
  account: ['account_username', 'account_password', 'account_balance', 'bound_phone', 'bound_email', 'expiry_date'],
  membership: ['account_username', 'account_password', 'membership_level', 'membership_start_date', 'remaining_credits', 'expiry_date'],
  // ...
};
```

### 4.3 密码字段处理

- 存储时 AES 加密
- 列表页不显示密码
- 详情/编辑页脱敏显示（`****`），提供"显示密码"按钮
- 创建/编辑时明文输入，提交时加密

---

## 5. 实施范围

**本次实施包含：**
1. IntangibleAsset 表新增8列 + 2个新分类 + 前端表单动态渲染 + 密码加密
2. AdminAsset 表新增8列 + 6个分类模板 + 前端表单动态渲染
3. GeneralRepairOrder 新表 + 报废流程 + 通用资产维修/报废 API + 前端页面

**不在本次范围：**
- IT设备资产变更（已完成）
- 工作流引擎变更（通用资产维修/报废用简单审批，不走工作流引擎）
- 通用资产领用/分配流程变更（保持现有）
