# 授权码（License Key）功能设计

> 日期：2026-04-07
> 状态：已审查
> 作者：Claude & TR

## 1. 概述

为 ITAssetPro 添加基于资产数量的授权码系统，实现商业化分级计费。

**核心模型**：
- 社区版：免费，最多 1000 个资产
- 商业版：通过授权码增加资产数量上限，支持有效期限制

**授权绑定**：机器绑定（设备码 = 物理网卡 MAC + 系统盘序列号的 SHA256 哈希）

**验证方式**：离线验证，RSA 2048 非对称签名

## 2. 业务流程

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│   客户程序       │     │   客户           │     │   管理员（你）    │
│                 │     │                 │     │                 │
│ 生成设备码       │────>│ 复制设备码       │────>│ 收到设备码       │
│                 │     │                 │     │                 │
│                 │     │                 │     │ 用生成工具签发    │
│                 │     │                 │     │ 授权码           │
│                 │     │                 │     │                 │
│                 │<────│ 输入授权码       │<────│ 发送授权码       │
│ 验签 + 激活      │     │                 │     │                 │
└─────────────────┘     └─────────────────┘     └─────────────────┘
```

## 3. 系统架构

系统由两个独立项目组成：

### 3.1 授权码生成工具（独立项目）

**位置**：`D:\vs\ITAssetPro\license_gen\`（独立于主程序项目）

**原因**：防止私钥和签发逻辑意外打包进主程序。

```
license_gen/
  main.go          → CLI 入口（cobra 或标准 flag）
  keygen.go        → RSA 2048 密钥对生成
  license.go       → 授权码签发逻辑
  keys/
    private.pem    → RSA 私钥（仅管理员持有，不纳入版本控制）
    public.pem     → RSA 公钥（需复制到主程序中嵌入）
```

**命令**：
```bash
# 生成 RSA 密钥对（仅首次）
go run . keygen

# 签发授权码
go run . issue --device DEV-XXXX --assets 5000 --expire 2027-04-07

# 查看授权码内容（调试用）
go run . decode <license-key>
```

### 3.2 主程序授权验证（`internal/license/`）

```
internal/license/
  device.go    → 设备码采集（跨平台：Windows/Linux/Mac）
  verify.go    → RSA 公钥验签 + payload 解析
  license.go   → 授权状态管理（额度查询、过期检查）
  public.pem   → RSA 公钥（go:embed 嵌入）
```

## 4. 数据结构

### 4.1 授权码 Payload（签名明文）

```go
type LicensePayload struct {
    DeviceCode string `json:"dev"`    // 设备码
    AssetLimit int    `json:"lim"`    // 资产数量上限（含免费额度）
    ExpiresAt  int64  `json:"exp"`    // 过期时间戳（Unix）
    IssuedAt   int64  `json:"iat"`    // 签发时间戳（Unix）
    Issuer     string `json:"iss"`    // 签发者标识
}
```

> **注意**：免费额度不在 payload 中，由程序硬编码为 1000。AssetLimit 是总上限（包含免费额度），例如 5000 表示总共可管理 5000 个资产。

### 4.2 授权码格式

```
ITAP.<Base64URL(payload_json)>.<Base64URL(rsa_signature)>
```

使用 `.` 作为分隔符，避免与 Base64URL 中的 `-` 字符冲突。

总长度约 400-500 字符。客户端使用多行文本框粘贴。

### 4.3 设备码格式

```
DEV-<Base64URL(SHA256(physical_mac|system_disk_serial)[:16])>
```

- 仅取第一个**物理网卡**的 MAC 地址（过滤 Loopback、Docker、VMware 等虚拟网卡）
- 仅取系统盘（OS 所在盘）的序列号
- 不包含主机名（主机名易变更，且不增加唯一性）

总长度约 28 字符。

### 4.4 数据库模型

```go
type License struct {
    ID          int64      `gorm:"primaryKey;autoIncrement"`
    LicenseKey  string     `gorm:"type:text;not null"`           // RSA 签名授权码（完整 Base64 字符串）
    DeviceCode  string     `gorm:"type:varchar(64);not null"`    // 激活时的设备码
    ActivatedAt time.Time  `gorm:"not null"`                     // 激活时间
    Status      string     `gorm:"type:varchar(20);not null"`    // active / expired / revoked
    CreatedAt   time.Time
}
```

**关键安全设计**：不单独存储 `AssetLimit`、`ExpiresAt` 等可被篡改的字段。每次检查时从 `LicenseKey` 验签后实时解析派生。

## 5. 安全机制

### 5.1 防篡改策略

| 攻击向量 | 防御机制 |
|---------|---------|
| 修改 DB 中的资产上限字段 | 不存储明文上限，从签名授权码实时派生 |
| 删除授权记录回到免费版 | 删除后资产上限回到 1000，没有实际收益 |
| 添加伪造授权记录 | RSA 公钥验签，无私钥无法伪造有效签名 |
| 修改系统时间绕过过期 | 离线场景无法完全防御；采用"最后已知时间"锚点缓解（见 5.4） |
| 直接修改资产表记录数 | 资产数量由 `SELECT COUNT(*)` 实时统计 |
| 逆向提取私钥 | 私钥仅在独立项目中，不进入主程序代码库 |
| 授权码被盗用/误发 | 支持管理员在后台手动吊销（status → revoked） |

### 5.2 验证流程

每次资产创建时执行：

```
1. 检查内存缓存（见 5.5 缓存策略），命中且未过期 → 直接使用缓存的额度
2. 从 DB 读取所有 active 状态的 LicenseKey（跳过 revoked 和 expired）
3. 对每个 LicenseKey 执行 RSA 公钥验签
   ├── 验签失败 → 跳过该条记录
   └── 验签成功 → 解析 payload
4. 校验 DeviceCode 是否匹配当前设备
   ├── 不匹配 → 跳过
   └── 匹配 → 继续
5. 校验有效期（ExpiresAt > now）
   ├── 过期 → 标记为 expired，跳过
   └── 有效 → 取该条记录的 AssetLimit
6. 取所有有效授权中最大的 AssetLimit（不支持累加，仅取最大值）
7. 若无有效授权，AssetLimit = 硬编码免费额度 1000
8. SELECT COUNT(*) FROM assets → 对比 AssetLimit
9. 未超限 → 允许创建；超限 → 返回错误
10. 更新内存缓存
```

### 5.3 免费额度

无需授权码即可使用。程序内硬编码 `FreeQuota = 1000`，不存储在 payload 中。

### 5.4 时钟回拨缓解（已知限制）

纯离线场景下无法完全防御系统时钟篡改。采用以下缓解措施：

- 程序每次启动和每次授权检查后，将当前时间写入数据库 `AppSetting`（key: `last_known_time`）
- 如果 `time.Now()` 早于 `last_known_time` 超过 1 小时，在管理后台显示警告：「检测到系统时间异常，请检查服务器时间配置」
- **不阻止操作**（管理员可能合法地修正时钟），但记录日志并在 UI 提示

这是离线授权的固有局限，对于企业私有部署场景已足够。

### 5.5 硬件变更处理

设备码由物理网卡 MAC + 系统盘序列号组成。单个组件变更的处理：

| 场景 | 处理方式 |
|------|---------|
| 添加/更换非系统盘 | 不影响设备码 |
| 添加虚拟网卡 | 已过滤，不影响设备码 |
| 更换物理网卡 | 设备码变化，需重新申请授权 |
| 更换系统盘 | 设备码变化，需重新申请授权 |
| 主机名修改 | 不影响设备码（已从设备码中排除） |

**硬件变更流程**：客户更换硬件后，在管理后台重新复制设备码发给管理员，管理员签发新授权码。旧授权码在新设备码下自动无效。

### 5.6 缓存策略

为避免批量导入场景下重复验签：

- 内存中缓存当前有效额度（`cachedLimit`）和上次检查时间
- 缓存有效期：60 秒
- 以下情况立即刷新缓存：
  - 激活新授权码
  - 吊销授权码
  - 批量导入前预检（计算 `count + importCount <= limit`）
- 对于批量导入，使用预检模式：一次检查 `当前资产数 + 本次导入数量 <= 上限`，无需逐条检查

## 6. 集成点

### 6.1 需要额度检查的位置

所有创建 IT 资产（`Asset` 表）的入口都必须检查额度：

| 入口 | 文件 | 函数 | 说明 |
|------|------|------|------|
| 手动创建 | `asset.go` | `CreateAsset` | 单个资产创建 |
| 批量导入 | `asset_import_export.go` | `ImportAssets` | Excel/CSV 批量导入（预检 count+N） |
| 采购入库工作流 | `workflow.go` | `createAssetFromWorkflow` | **主要入口**：审批通过后批量创建资产 |
| 采购闲置资产 | `workflow.go` | `createAssetFromWorkflowIdle` | 创建闲置资产的工作流 |

**不纳入额度控制**：
- `general_asset.go`（通用资产/低值易耗品）— 业务上不属于 IT 资产，单独管理，不计入资产额度

检查逻辑：
```go
// 单条创建检查
func checkAssetQuota(db *gorm.DB) error {
    var count int64
    db.Model(&model.Asset{}).Count(&count)
    limit := license.GetAssetLimit(db)
    if count >= int64(limit) {
        return fmt.Errorf("资产数量已达上限（%d/%d），请联系管理员升级授权", count, limit)
    }
    return nil
}

// 批量导入/工作流预检
func checkAssetQuotaBatch(db *gorm.DB, batchSize int) error {
    var count int64
    db.Model(&model.Asset{}).Count(&count)
    limit := license.GetAssetLimit(db)
    if count + int64(batchSize) > int64(limit) {
        return fmt.Errorf("导入后资产数量将超出上限（当前 %d + 导入 %d > 上限 %d）", count, batchSize, limit)
    }
    return nil
}
```

### 6.2 管理后台路由

在 `internal/router/routes.go` 的 admin 分组下添加：

```
GET  /admin/license         → license.ListPage()    // 授权管理页面
GET  /admin/license/device  → license.GetDeviceCode() // 获取设备码（JSON API）
POST /admin/license/activate → license.Activate()    // 激活授权码
POST /admin/license/revoke   → license.Revoke()      // 吊销授权码
GET  /admin/license/status   → license.GetStatus()   // 当前授权状态（JSON API）
```

### 6.3 文件变更清单

**主程序（ITAssetPro）新增文件**：

| 文件 | 说明 |
|------|------|
| `internal/model/license.go` | License 模型、数据库迁移 |
| `internal/license/device.go` | 设备码生成（跨平台） |
| `internal/license/verify.go` | RSA 验签、payload 解析 |
| `internal/license/license.go` | 授权状态管理 |
| `internal/license/public.pem` | RSA 公钥 |
| `internal/handler/license.go` | 授权管理 handler |
| `web/templates/admin/license.html` | 授权管理页面模板 |

**主程序修改文件**：

| 文件 | 变更 |
|------|------|
| `internal/router/routes.go` | admin 分组添加授权管理路由 |
| `internal/handler/asset.go` | CreateAsset 添加额度检查 |
| `internal/handler/asset_import_export.go` | ImportAssets 添加额度检查（批量预检） |
| `internal/handler/workflow.go` | createAssetFromWorkflow、createAssetFromWorkflowIdle 添加额度检查 |
| `web/templates/admin/index.html` | 导航添加「授权管理」入口 |
| `main.go` | 启动时初始化授权系统，打印授权状态日志 |

**独立项目（license_gen）新增文件**：

| 文件 | 说明 |
|------|------|
| `main.go` | CLI 入口 |
| `keygen.go` | RSA 密钥对生成 |
| `license.go` | 授权码签发 |
| `go.mod` | Go 模块定义 |

## 7. 管理后台 UI

在现有后台管理的侧边栏中新增「授权管理」页面：

### 页面内容

1. **授权状态卡片**
   - 当前版本：社区版 / 已授权
   - 资产使用量：`387 / 1000`（进度条）
   - 到期时间：`2027-04-07` 或 `社区版无到期限制`

2. **设备码区域**
   - 显示当前设备码（可一键复制）
   - 说明文字：「请将设备码发送给管理员以获取授权码」

3. **激活授权码**
   - 文本输入框（支持粘贴）
   - 「激活」按钮
   - 激活成功/失败提示

4. **授权历史列表**
   - 序号 | 授权码（部分掩码） | 激活时间 | 资产上限 | 到期时间 | 状态

### 超限提示

当资产数量达到上限时，前端创建/导入操作显示友好提示：
- 弹窗/Toast 提示：「资产数量已达上限，请联系管理员升级授权」
- 管理后台的授权状态卡片变为警告色

## 8. 跨平台设备码采集

需要支持 Windows（主要部署环境）和 Linux：

| 信息 | Windows | Linux | 说明 |
|------|---------|-------|------|
| 物理网卡 MAC | `net.Interfaces()` + 过滤虚拟网卡 | 同左 | 取第一个物理网卡，过滤 Docker/VMware/Loopback |
| 系统盘序列号 | WMI 查询或 `wmic diskdrive` | `lsblk` 或 `/sys/block/` | 仅取 OS 所在盘 |

使用 Go 标准库 + 条件编译（`_windows.go` / `_linux.go`）实现。优先使用纯 Go 方案，必要时 fallback 到命令行调用。

**虚拟机环境说明**：虚拟机的 MAC 和磁盘序列号可能随迁移变化。文档中已明确硬件变更后需重新申请授权，VM 迁移属于此场景。

## 9. 授权到期处理

- 到期后资产上限回到免费额度（1000）
- 已有资产和所有功能正常使用
- 仅禁止新增资产（手动创建 + 批量导入）
- 管理后台显示「授权已过期」警告
- 客户续费后输入新授权码即可恢复

## 10. 后续可选扩展（本次不实现）

- 按功能模块解锁（如盘点、AI 问答独立授权）
- 在线激活服务器
- 多设备浮动授权
- 授权用量统计报表
