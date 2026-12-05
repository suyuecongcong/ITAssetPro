# 授权码（License Key）功能实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 ITAssetPro 添加基于资产数量的 RSA 签名离线授权码系统，实现社区版（1000 资产免费）和商业版分级计费。

**Architecture:** RSA 2048 非对称签名，程序内嵌公钥验签，独立工具持私钥签发。机器绑定（物理 MAC + 系统盘序列号）。额度检查注入到所有资产创建入口。

**Tech Stack:** Go 1.23, crypto/rsa, crypto/sha256, encoding/base64, go:embed（公钥嵌入）

**Spec:** `docs/superpowers/specs/2026-04-07-license-key-design.md`

---

## 文件结构

### 新增文件（主程序）

| 文件 | 职责 |
|------|------|
| `internal/model/license.go` | License GORM 模型，数据库迁移注册 |
| `internal/license/verify.go` | RSA 公钥验签，payload 解析，LicensePayload 结构体 |
| `internal/license/device.go` | 设备码生成（跨平台，条件编译） |
| `internal/license/device_windows.go` | Windows 平台：系统盘序列号获取 |
| `internal/license/device_linux.go` | Linux 平台：系统盘序列号获取 |
| `internal/license/license.go` | 授权状态管理，额度查询，缓存，时间锚点 |
| `internal/license/public.pem` | RSA 公钥（初始为占位符，由生成工具生成后替换） |
| `internal/license_test/verify_test.go` | 验签和 payload 解析的单元测试 |
| `internal/license_test/device_test.go` | 设备码生成的单元测试 |
| `internal/license_test/license_test.go` | 额度检查和缓存的单元测试 |
| `internal/handler/license.go` | 授权管理 handler（页面渲染 + API） |
| `web/templates/admin/license.html` | 授权管理页面模板 |

### 新增文件（独立项目）

| 文件 | 职责 |
|------|------|
| `D:\vs\ITAssetPro\license_gen\go.mod` | Go 模块定义 |
| `D:\vs\ITAssetPro\license_gen\main.go` | CLI 入口（keygen / issue / decode 命令） |
| `D:\vs\ITAssetPro\license_gen\keygen.go` | RSA 2048 密钥对生成 |
| `D:\vs\ITAssetPro\license_gen\license.go` | 授权码签发和解析 |

### 修改文件

| 文件 | 变更内容 |
|------|---------|
| `internal/model/database.go` | `registeredModels()` 中添加 `&License{}` |
| `internal/router/routes.go` | admin 分组添加 5 条授权管理路由 |
| `internal/handler/asset.go` | `CreateAsset` 中添加 `CheckAssetQuota()` 调用 |
| `internal/handler/asset_import_export.go` | `ImportAssets` 中添加 `CheckAssetQuotaBatch()` 调用 |
| `internal/handler/workflow.go` | `createAssetFromWorkflow` 和 `createAssetFromWorkflowIdle` 中添加批量预检 |
| `web/templates/admin/index.html` | 卡片网格中添加「授权管理」入口 |
| `main.go` | 启动时初始化授权系统，打印授权状态日志 |

---

## Task 1: License 数据模型

**Files:**
- Create: `internal/model/license.go`
- Modify: `internal/model/database.go:391-421`（`registeredModels` 函数）

- [ ] **Step 1: 创建 License 模型文件**

```go
// internal/model/license.go
package model

import "time"

// LicenseStatus 授权状态常量
const (
	LicenseStatusActive  = "active"
	LicenseStatusExpired = "expired"
	LicenseStatusRevoked = "revoked"
)

// License 授权记录
type License struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	LicenseKey  string    `gorm:"type:text;not null" json:"-"`
	DeviceCode  string    `gorm:"type:varchar(64);not null" json:"device_code"`
	ActivatedAt time.Time `gorm:"not null" json:"activated_at"`
	Status      string    `gorm:"type:varchar(20);not null;default:active" json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (License) TableName() string {
	return "licenses"
}
```

- [ ] **Step 2: 注册到 AutoMigrate**

在 `internal/model/database.go` 的 `registeredModels()` 函数末尾（`&ToolDefinition{}` 或最后一个模型之后）添加：

```go
&License{},
```

- [ ] **Step 3: 验证数据库迁移**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go build .`
预期: 编译成功，无错误

- [ ] **Step 4: 提交**

```bash
git add internal/model/license.go internal/model/database.go
git commit -m "feat: add License model and DB migration"
```

---

## Task 2: 授权码验签核心（verify.go）

**Files:**
- Create: `internal/license/verify.go`
- Create: `internal/license/public.pem`（占位符）
- Create: `internal/license_test/verify_test.go`

- [ ] **Step 1: 创建占位公钥文件**

`internal/license/public.pem` — 初始内容（后续由生成工具替换）：

```
PLACEHOLDER_RUN_LICENSE_GEN_KEYGEN_FIRST
```

- [ ] **Step 2: 编写验签测试**

```go
// internal/license_test/verify_test.go
package license_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"ITAssetPro/internal/license"
)

// testVerifyPayload 测试辅助：用私钥签名 payload 并验证
func TestVerifyPayload_ValidSignature(t *testing.T) {
	// 生成测试密钥对
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	payload := license.LicensePayload{
		DeviceCode: "DEV-test123",
		AssetLimit: 5000,
		ExpiresAt:  1735689600,
		IssuedAt:   1712534400,
		Issuer:     "test",
	}

	payloadJSON, _ := json.Marshal(payload)
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		t.Fatal(err)
	}

	// 构造授权码字符串
	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	// 用公钥验证
	result, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err != nil {
		t.Fatalf("VerifyWithPublicKey failed: %v", err)
	}
	if result.DeviceCode != "DEV-test123" {
		t.Errorf("expected device code DEV-test123, got %s", result.DeviceCode)
	}
	if result.AssetLimit != 5000 {
		t.Errorf("expected asset limit 5000, got %d", result.AssetLimit)
	}
}

func TestVerifyPayload_InvalidSignature(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	licenseKey := "ITAP.aW52YWxpZA.invalidsignature"

	_, err := license.VerifyWithPublicKey(licenseKey, &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for invalid signature, got nil")
	}
}

func TestVerifyPayload_InvalidFormat(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	// 缺少分隔符
	_, err := license.VerifyWithPublicKey("INVALID_KEY", &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for invalid format, got nil")
	}
}

func TestVerifyPayload_WrongPrefix(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	_, err := license.VerifyWithPublicKey("WRONG.payload.sig", &privKey.PublicKey)
	if err == nil {
		t.Error("expected error for wrong prefix, got nil")
	}
}
```

- [ ] **Step 3: 运行测试确认失败**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license_test/ -v -run TestVerifyPayload`
预期: 编译失败（`license.VerifyWithPublicKey` 未定义）

- [ ] **Step 4: 实现验签逻辑**

```go
// internal/license/verify.go
package license

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// LicensePayload 授权码内部数据（签名明文）
type LicensePayload struct {
	DeviceCode string `json:"dev"`
	AssetLimit int    `json:"lim"`
	ExpiresAt  int64  `json:"exp"`
	IssuedAt   int64  `json:"iat"`
	Issuer     string `json:"iss"`
}

// VerifyWithPublicKey 使用指定公钥验证授权码并返回 payload
func VerifyWithPublicKey(licenseKey string, pubKey *rsa.PublicKey) (*LicensePayload, error) {
	// 校验前缀
	if !strings.HasPrefix(licenseKey, "ITAP.") {
		return nil, fmt.Errorf("invalid license key format: missing ITAP prefix")
	}

	// 按 . 分割：ITAP.<payload>.<signature>
	parts := strings.SplitN(licenseKey, ".", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid license key format: expected 3 parts separated by .")
	}

	payloadB64 := parts[1]
	sigB64 := parts[2]

	// 解码 payload
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode payload: %w", err)
	}

	// 解码签名
	sigBytes, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode signature: %w", err)
	}

	// 验证 RSA 签名
	hashed := sha256.Sum256(payloadBytes)
	err = rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], sigBytes)
	if err != nil {
		return nil, fmt.Errorf("signature verification failed: %w", err)
	}

	// 解析 payload
	var payload LicensePayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse payload: %w", err)
	}

	return &payload, nil
}
```

- [ ] **Step 5: 运行测试确认通过**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license_test/ -v -run TestVerifyPayload`
预期: 4 个测试全部 PASS

- [ ] **Step 6: 提交**

```bash
git add internal/license/verify.go internal/license/public.pem internal/license_test/verify_test.go
git commit -m "feat: add license RSA signature verification"
```

---

## Task 3: 设备码生成（跨平台）

**Files:**
- Create: `internal/license/device.go`
- Create: `internal/license/device_windows.go`
- Create: `internal/license/device_linux.go`
- Create: `internal/license_test/device_test.go`

- [ ] **Step 1: 编写设备码测试**

```go
// internal/license_test/device_test.go
package license_test

import (
	"strings"
	"testing"

	"ITAssetPro/internal/license"
)

func TestGenerateDeviceCode_Format(t *testing.T) {
	code, err := license.GenerateDeviceCode()
	if err != nil {
		t.Fatalf("GenerateDeviceCode failed: %v", err)
	}

	if !strings.HasPrefix(code, "DEV-") {
		t.Errorf("expected DEV- prefix, got %s", code)
	}

	// DEV- + 至少 10 字符的 base64
	if len(code) < 14 {
		t.Errorf("device code too short: %s", code)
	}

	t.Logf("Device code: %s", code)
}

func TestGenerateDeviceCode_Stable(t *testing.T) {
	// 多次调用应返回相同设备码（同一台机器）
	code1, err := license.GenerateDeviceCode()
	if err != nil {
		t.Fatal(err)
	}
	code2, err := license.GenerateDeviceCode()
	if err != nil {
		t.Fatal(err)
	}

	if code1 != code2 {
		t.Errorf("device code not stable: %s != %s", code1, code2)
	}
}

func TestFilterVirtualInterfaces(t *testing.T) {
	tests := []struct {
		name     string
		expected bool
	}{
		{"lo", true},
		{"docker0", true},
		{"veth1234", true},
		{"br-1234", true},
		{"VMware Virtual Ethernet Adapter", true},
		{"Hyper-V Virtual Ethernet Adapter", true},
		{"Wi-Fi (Intel)", false},
		{"Ethernet (Realtek)", false},
		{"以太网", false},
	}

	for _, tt := range tests {
		result := license.IsVirtualInterface(tt.name)
		if result != tt.expected {
			t.Errorf("IsVirtualInterface(%q) = %v, expected %v", tt.name, result, tt.expected)
		}
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license_test/ -v -run TestGenerate`
预期: 编译失败

- [ ] **Step 3: 实现设备码核心逻辑**

```go
// internal/license/device.go
package license

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
)

// GenerateDeviceCode 生成当前设备的设备码
// 格式: DEV-<Base64URL(SHA256(physical_mac|system_disk_serial)[:16])>
func GenerateDeviceCode() (string, error) {
	mac, err := getPhysicalMAC()
	if err != nil {
		return "", fmt.Errorf("failed to get MAC: %w", err)
	}

	diskSerial, err := getSystemDiskSerial()
	if err != nil {
		// 磁盘序列号获取失败时仍可使用，只依赖 MAC
		diskSerial = "unknown"
	}

	raw := mac + "|" + diskSerial
	hash := sha256.Sum256([]byte(raw))
	encoded := base64.RawURLEncoding.EncodeToString(hash[:16])

	return "DEV-" + encoded, nil
}

// getPhysicalMAC 获取第一个物理网卡的 MAC 地址
func getPhysicalMAC() (string, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}

	for _, iface := range interfaces {
		// 跳过虚拟网卡和 loopback
		if IsVirtualInterface(iface.Name) {
			continue
		}
		// 跳过未启用的网卡
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		// 跳过 loopback
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// 需要有 MAC 地址
		if len(iface.HardwareAddr) == 0 {
			continue
		}

		return iface.HardwareAddr.String(), nil
	}

	return "", fmt.Errorf("no physical network interface found")
}

// IsVirtualInterface 判断是否为虚拟网卡
func IsVirtualInterface(name string) bool {
	n := strings.ToLower(name)
	virtualPrefixes := []string{"lo", "docker", "veth", "br-", "virbr", "vmnet", "vnic"}
	virtualContains := []string{"vmware", "virtualbox", "hyper-v", "virtual", "loopback"}

	for _, prefix := range virtualPrefixes {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	for _, substr := range virtualContains {
		if strings.Contains(n, substr) {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: 实现 Windows 平台磁盘序列号获取**

```go
// internal/license/device_windows.go
//go:build windows

package license

import (
	"fmt"
	"os/exec"
	"strings"
)

func getSystemDiskSerial() (string, error) {
	// 使用 wmic 获取系统盘序列号
	cmd := exec.Command("wmic", "diskdrive", "get", "serialnumber")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get disk serial: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 2 {
		return "", fmt.Errorf("no disk serial found")
	}

	// 第一行是标题 "SerialNumber"，取第二行
	serial := strings.TrimSpace(lines[1])
	if serial == "" {
		return "", fmt.Errorf("empty disk serial")
	}

	return serial, nil
}
```

- [ ] **Step 5: 实现 Linux 平台磁盘序列号获取**

```go
// internal/license/device_linux.go
//go:build linux

package license

import (
	"fmt"
	"os/exec"
	"strings"
)

func getSystemDiskSerial() (string, error) {
	// 尝试使用 lsblk 获取系统盘序列号
	cmd := exec.Command("lsblk", "-ndo", "SERIAL", "/dev/sda")
	output, err := cmd.Output()
	if err != nil {
		// fallback: 尝试从 /sys/block/ 读取
		cmd = exec.Command("cat", "/sys/block/sda/device/serial")
		output, err = cmd.Output()
		if err != nil {
			return "", fmt.Errorf("failed to get disk serial: %w", err)
		}
	}

	serial := strings.TrimSpace(string(output))
	if serial == "" {
		return "", fmt.Errorf("empty disk serial")
	}

	return serial, nil
}
```

- [ ] **Step 6: 运行测试确认通过**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license_test/ -v -run "TestGenerateDeviceCode|TestFilterVirtual"`
预期: 3 个测试 PASS（TestGenerateDeviceCode_Format, TestGenerateDeviceCode_Stable, TestFilterVirtualInterfaces）

- [ ] **Step 7: 提交**

```bash
git add internal/license/device.go internal/license/device_windows.go internal/license/device_linux.go internal/license_test/device_test.go
git commit -m "feat: add cross-platform device code generation"
```

---

## Task 4: 授权状态管理（license.go）

**Files:**
- Create: `internal/license/license.go`
- Create: `internal/license_test/license_test.go`

- [ ] **Step 1: 编写额度检查测试**

```go
// internal/license_test/license_test.go
package license_test

import (
	"testing"
	"time"

	"ITAssetPro/internal/license"
)

func TestGetFreeQuota(t *testing.T) {
	quota := license.FreeQuota
	if quota != 1000 {
		t.Errorf("expected FreeQuota=1000, got %d", quota)
	}
}

func TestParseValidPayload(t *testing.T) {
	// 测试 payload 的时间校验
	now := time.Now().Unix()
	payload := &license.LicensePayload{
		DeviceCode: "DEV-test",
		AssetLimit: 5000,
		ExpiresAt:  now + 86400*365, // 一年后
		IssuedAt:   now,
		Issuer:     "test",
	}

	if payload.ExpiresAt <= now {
		t.Error("payload should not be expired")
	}
	if payload.AssetLimit <= license.FreeQuota {
		t.Error("payload AssetLimit should be > FreeQuota")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license_test/ -v -run "TestGetFreeQuota|TestParseValid"`
预期: 编译失败（license.FreeQuota 未定义）

- [ ] **Step 3: 实现授权状态管理**

```go
// internal/license/license.go
package license

import (
	_ "embed"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log"
	"sync"
	"time"

	"ITAssetPro/internal/model"
)

//go:embed public.pem
var publicKeyPEM string

// FreeQuota 免费资产额度
const FreeQuota = 1000

// 缓存
var (
	cacheMu      sync.RWMutex
	cachedLimit  int
	cacheExpiry  time.Time
	cacheTTL     = 60 * time.Second
	publicKey    *rsa.PublicKey
	publicKeyOnce sync.Once
)

// getPublicKey 加载内嵌的 RSA 公钥
func getPublicKey() (*rsa.PublicKey, error) {
	var err error
	publicKeyOnce.Do(func() {
		block, _ := pem.Decode([]byte(publicKeyPEM))
		if block == nil {
			err = fmt.Errorf("failed to decode public key PEM")
			return
		}

		pub, parseErr := x509.ParsePKIXPublicKey(block.Bytes)
		if parseErr != nil {
			err = fmt.Errorf("failed to parse public key: %w", parseErr)
			return
		}

		var ok bool
		publicKey, ok = pub.(*rsa.PublicKey)
		if !ok {
			err = fmt.Errorf("not an RSA public key")
		}
	})
	return publicKey, err
}

// InvalidateCache 清除缓存（激活/吊销时调用）
func InvalidateCache() {
	cacheMu.Lock()
	cachedLimit = 0
	cacheExpiry = time.Time{}
	cacheMu.Unlock()
}

// GetAssetLimit 获取当前有效的资产上限
// 返回所有有效授权中的最大 AssetLimit，无有效授权时返回 FreeQuota
func GetAssetLimit() int {
	// 检查缓存
	cacheMu.RLock()
	if time.Now().Before(cacheExpiry) && cachedLimit > 0 {
		limit := cachedLimit
		cacheMu.RUnlock()
		return limit
	}
	cacheMu.RUnlock()

	// 计算有效额度
	limit := computeAssetLimit()

	// 更新缓存
	cacheMu.Lock()
	cachedLimit = limit
	cacheExpiry = time.Now().Add(cacheTTL)
	cacheMu.Unlock()

	return limit
}

// computeAssetLimit 从数据库中读取所有授权，验签后取最大有效额度
func computeAssetLimit() int {
	pubKey, err := getPublicKey()
	if err != nil {
		log.Printf("[LICENSE] Failed to load public key: %v", err)
		return FreeQuota
	}

	var licenses []model.License
	if err := model.DB.Where("status = ?", model.LicenseStatusActive).Find(&licenses).Error; err != nil {
		log.Printf("[LICENSE] Failed to query licenses: %v", err)
		return FreeQuota
	}

	maxLimit := FreeQuota
	deviceCode, _ := GenerateDeviceCode()
	now := time.Now().Unix()

	for _, lic := range licenses {
		payload, err := VerifyWithPublicKey(lic.LicenseKey, pubKey)
		if err != nil {
			log.Printf("[LICENSE] Verify failed for license %d: %v", lic.ID, err)
			continue
		}

		// 校验设备码
		if payload.DeviceCode != deviceCode {
			continue
		}

		// 校验有效期
		if payload.ExpiresAt <= now {
			// 标记过期
			model.DB.Model(&model.License{}).Where("id = ?", lic.ID).
				Update("status", model.LicenseStatusExpired)
			continue
		}

		if payload.AssetLimit > maxLimit {
			maxLimit = payload.AssetLimit
		}
	}

	// 更新时间锚点
	updateTimeAnchor()

	return maxLimit
}

// CheckAssetQuota 检查单条资产创建额度
func CheckAssetQuota() error {
	var count int64
	model.DB.Model(&model.Asset{}).Count(&count)
	limit := GetAssetLimit()
	if count >= int64(limit) {
		return fmt.Errorf("资产数量已达上限（%d/%d），请联系管理员升级授权", count, limit)
	}
	return nil
}

// CheckAssetQuotaBatch 检查批量导入额度
func CheckAssetQuotaBatch(batchSize int) error {
	var count int64
	model.DB.Model(&model.Asset{}).Count(&count)
	limit := GetAssetLimit()
	if count+int64(batchSize) > int64(limit) {
		return fmt.Errorf("导入后资产数量将超出上限（当前 %d + 导入 %d > 上限 %d）", count, batchSize, limit)
	}
	return nil
}

// updateTimeAnchor 更新时间锚点（用于时钟回拨检测）
func updateTimeAnchor() {
	now := time.Now().Format(time.RFC3339)
	model.SetSettingValue("last_known_time", now)
}

// CheckClockAnomaly 检测时钟回拨异常，返回警告信息（空字符串表示正常）
func CheckClockAnomaly() string {
	lastTimeStr, err := model.GetSettingValue("last_known_time")
	if err != nil || lastTimeStr == "" {
		return ""
	}

	lastTime, err := time.Parse(time.RFC3339, lastTimeStr)
	if err != nil {
		return ""
	}

	now := time.Now()
	if now.Before(lastTime.Add(-1 * time.Hour)) {
		return "检测到系统时间异常，请检查服务器时间配置"
	}
	return ""
}

// GetLicenseStatus 获取当前授权状态摘要
func GetLicenseStatus() map[string]interface{} {
	var assetCount int64
	model.DB.Model(&model.Asset{}).Count(&assetCount)

	limit := GetAssetLimit()
	deviceCode, _ := GenerateDeviceCode()
	clockWarning := CheckClockAnomaly()

	// 查询授权详情
	pubKey, _ := getPublicKey()
	var licenses []model.License
	model.DB.Where("status = ?", model.LicenseStatusActive).Find(&licenses)

	var expiresAt string
	var isLicensed bool
	for _, lic := range licenses {
		payload, err := VerifyWithPublicKey(lic.LicenseKey, pubKey)
		if err != nil {
			continue
		}
		if payload.DeviceCode == deviceCode && payload.ExpiresAt > time.Now().Unix() {
			isLicensed = true
			expiresAt = time.Unix(payload.ExpiresAt, 0).Format("2006-01-02")
			break
		}
	}

	version := "社区版"
	if isLicensed {
		version = "商业版"
	}

	return map[string]interface{}{
		"version":       version,
		"asset_count":   assetCount,
		"asset_limit":   limit,
		"device_code":   deviceCode,
		"expires_at":    expiresAt,
		"is_licensed":   isLicensed,
		"clock_warning": clockWarning,
	}
}

// ActivateLicense 激活授权码
func ActivateLicense(licenseKey string) error {
	pubKey, err := getPublicKey()
	if err != nil {
		return fmt.Errorf("授权系统未初始化: %w", err)
	}

	payload, err := VerifyWithPublicKey(licenseKey, pubKey)
	if err != nil {
		return fmt.Errorf("授权码无效: %w", err)
	}

	// 校验设备码
	deviceCode, _ := GenerateDeviceCode()
	if payload.DeviceCode != deviceCode {
		return fmt.Errorf("授权码与当前设备不匹配")
	}

	// 校验有效期
	if payload.ExpiresAt <= time.Now().Unix() {
		return fmt.Errorf("授权码已过期")
	}

	// 检查是否已激活相同的授权码
	var count int64
	model.DB.Model(&model.License{}).Where("license_key = ?", licenseKey).Count(&count)
	if count > 0 {
		return fmt.Errorf("该授权码已被激活")
	}

	// 保存到数据库
	lic := model.License{
		LicenseKey:  licenseKey,
		DeviceCode:  deviceCode,
		ActivatedAt: time.Now(),
		Status:      model.LicenseStatusActive,
	}
	if err := model.DB.Create(&lic).Error; err != nil {
		return fmt.Errorf("保存授权码失败: %w", err)
	}

	// 清除缓存
	InvalidateCache()

	log.Printf("[LICENSE] License activated: limit=%d, expires=%d", payload.AssetLimit, payload.ExpiresAt)
	return nil
}

// RevokeLicense 吊销授权码
func RevokeLicense(licenseID int64) error {
	result := model.DB.Model(&model.License{}).
		Where("id = ? AND status = ?", licenseID, model.LicenseStatusActive).
		Update("status", model.LicenseStatusRevoked)

	if result.RowsAffected == 0 {
		return fmt.Errorf("授权记录不存在或已失效")
	}

	InvalidateCache()
	log.Printf("[LICENSE] License revoked: id=%d", licenseID)
	return nil
}
```

- [ ] **Step 4: 运行测试确认通过**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license/... -v`
预期: 所有测试 PASS

- [ ] **Step 5: 提交**

```bash
git add internal/license/license.go internal/license_test/license_test.go
git commit -m "feat: add license state management with caching"
```

---

## Task 5: 授权码生成工具（独立项目）

**Files:**
- Create: `D:\vs\ITAssetPro\license_gen\go.mod`
- Create: `D:\vs\ITAssetPro\license_gen\main.go`
- Create: `D:\vs\ITAssetPro\license_gen\keygen.go`
- Create: `D:\vs\ITAssetPro\license_gen\license.go`

> **重要**：此项目在 ITAssetPro 主项目外部，位于 `D:\vs\ITAssetPro\license_gen\`

- [ ] **Step 1: 初始化项目**

```bash
mkdir -p "D:/vs/ITAssetPro/license_gen/keys"
cd "D:/vs/ITAssetPro/license_gen"
go mod init license_gen
```

- [ ] **Step 2: 实现 RSA 密钥对生成**

```go
// keygen.go
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
)

func runKeygen() error {
	keysDir := "keys"
	privPath := filepath.Join(keysDir, "private.pem")
	pubPath := filepath.Join(keysDir, "public.pem")

	// 检查是否已存在
	if _, err := os.Stat(privPath); err == nil {
		return fmt.Errorf("密钥文件已存在: %s（如需重新生成请先删除）", privPath)
	}

	// 生成 RSA 2048 密钥对
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("生成密钥失败: %w", err)
	}

	// 确保目录存在
	if err := os.MkdirAll(keysDir, 0700); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}

	// 保存私钥
	privFile, err := os.OpenFile(privPath, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("创建私钥文件失败: %w", err)
	}
	defer privFile.Close()

	privBytes := x509.MarshalPKCS1PrivateKey(privKey)
	if err := pem.Encode(privFile, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: privBytes}); err != nil {
		return fmt.Errorf("写入私钥失败: %w", err)
	}

	// 保存公钥
	pubFile, err := os.Create(pubPath)
	if err != nil {
		return fmt.Errorf("创建公钥文件失败: %w", err)
	}
	defer pubFile.Close()

	pubBytes, err := x509.MarshalPKIXPublicKey(&privKey.PublicKey)
	if err != nil {
		return fmt.Errorf("序列化公钥失败: %w", err)
	}
	if err := pem.Encode(pubFile, &pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes}); err != nil {
		return fmt.Errorf("写入公钥失败: %w", err)
	}

	fmt.Printf("密钥对已生成:\n  私钥: %s\n  公钥: %s\n", privPath, pubPath)
	fmt.Println("\n请将公钥复制到主程序 internal/license/public.pem 中")
	return nil
}
```

- [ ] **Step 3: 实现授权码签发**

```go
// license.go
package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type licensePayload struct {
	DeviceCode string `json:"dev"`
	AssetLimit int    `json:"lim"`
	ExpiresAt  int64  `json:"exp"`
	IssuedAt   int64  `json:"iat"`
	Issuer     string `json:"iss"`
}

func loadPrivateKey() (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(filepath.Join("keys", "private.pem"))
	if err != nil {
		return nil, fmt.Errorf("读取私钥失败: %w（请先运行 keygen 命令）", err)
	}

	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("解析私钥 PEM 失败")
	}

	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func runIssue(deviceCode string, assetLimit int, expireDate string) error {
	privKey, err := loadPrivateKey()
	if err != nil {
		return err
	}

	// 解析过期日期
	expiresAt, err := time.Parse("2006-01-02", expireDate)
	if err != nil {
		return fmt.Errorf("日期格式错误，请使用 YYYY-MM-DD: %w", err)
	}

	if expiresAt.Before(time.Now()) {
		return fmt.Errorf("过期日期不能早于当前时间")
	}

	if assetLimit <= 1000 {
		return fmt.Errorf("资产上限必须大于免费额度 1000")
	}

	// 构造 payload
	payload := licensePayload{
		DeviceCode: deviceCode,
		AssetLimit: assetLimit,
		ExpiresAt:  expiresAt.Unix(),
		IssuedAt:   time.Now().Unix(),
		Issuer:     "ITAssetPro",
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化 payload 失败: %w", err)
	}

	// RSA 签名
	hashed := sha256.Sum256(payloadJSON)
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, hashed[:])
	if err != nil {
		return fmt.Errorf("签名失败: %w", err)
	}

	// 构造授权码
	licenseKey := fmt.Sprintf("ITAP.%s.%s",
		base64.RawURLEncoding.EncodeToString(payloadJSON),
		base64.RawURLEncoding.EncodeToString(sig),
	)

	fmt.Println("========== 授权码 ==========")
	fmt.Println(licenseKey)
	fmt.Println("============================")
	fmt.Printf("\n设备码: %s\n", deviceCode)
	fmt.Printf("资产上限: %d\n", assetLimit)
	fmt.Printf("过期时间: %s\n", expiresAt.Format("2006-01-02"))

	return nil
}

func runDecode(licenseKey string) error {
	privKey, err := loadPrivateKey()
	if err != nil {
		return err
	}

	// 导入 VerifyWithPublicKey 相同的解析逻辑
	if len(licenseKey) < 5 || licenseKey[:5] != "ITAP." {
		return fmt.Errorf("无效的授权码格式")
	}

	// 找第二个和第三个 .
	firstDot := 4 // "ITAP."
	secondDot := -1
	for i := firstDot + 1; i < len(licenseKey); i++ {
		if licenseKey[i] == '.' {
			secondDot = i
			break
		}
	}
	if secondDot == -1 {
		return fmt.Errorf("无效的授权码格式: 找不到分隔符")
	}

	payloadB64 := licenseKey[firstDot+1 : secondDot]
	sigB64 := licenseKey[secondDot+1:]

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return fmt.Errorf("解码 payload 失败: %w", err)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return fmt.Errorf("解码签名失败: %w", err)
	}

	// 验签
	hashed := sha256.Sum256(payloadBytes)
	if err := rsa.VerifyPKCS1v15(&privKey.PublicKey, crypto.SHA256, hashed[:], sigBytes); err != nil {
		return fmt.Errorf("签名验证失败: %w", err)
	}

	var payload licensePayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return fmt.Errorf("解析 payload 失败: %w", err)
	}

	fmt.Println("========== 授权码内容 ==========")
	fmt.Printf("设备码:   %s\n", payload.DeviceCode)
	fmt.Printf("资产上限: %d\n", payload.AssetLimit)
	fmt.Printf("过期时间: %s\n", time.Unix(payload.ExpiresAt, 0).Format("2006-01-02 15:04:05"))
	fmt.Printf("签发时间: %s\n", time.Unix(payload.IssuedAt, 0).Format("2006-01-02 15:04:05"))
	fmt.Printf("签发者:   %s\n", payload.Issuer)
	fmt.Println("签名验证: 通过 ✓")

	return nil
}
```

- [ ] **Step 4: 实现 CLI 入口**

```go
// main.go
package main

import (
	"fmt"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "keygen":
		err = runKeygen()
	case "issue":
		err = runIssueCmd(os.Args[2:])
	case "decode":
		if len(os.Args) < 3 {
			fmt.Println("用法: license_gen decode <授权码>")
			os.Exit(1)
		}
		err = runDecode(os.Args[2])
	default:
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func runIssueCmd(args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("用法: license_gen issue --device <设备码> --assets <数量> --expire <YYYY-MM-DD>")
	}

	var deviceCode, expireDate string
	var assetLimit int

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--device":
			i++
			if i < len(args) {
				deviceCode = args[i]
			}
		case "--assets":
			i++
			if i < len(args) {
				n, err := strconv.Atoi(args[i])
				if err != nil {
					return fmt.Errorf("无效的资产数量: %s", args[i])
				}
				assetLimit = n
			}
		case "--expire":
			i++
			if i < len(args) {
				expireDate = args[i]
			}
		}
	}

	if deviceCode == "" || assetLimit == 0 || expireDate == "" {
		return fmt.Errorf("缺少必要参数: --device, --assets, --expire")
	}

	return runIssue(deviceCode, assetLimit, expireDate)
}

func printUsage() {
	fmt.Println("ITAssetPro 授权码生成工具")
	fmt.Println()
	fmt.Println("命令:")
	fmt.Println("  keygen                          生成 RSA 密钥对")
	fmt.Println("  issue --device DEV --assets N --expire YYYY-MM-DD")
	fmt.Println("                                  签发授权码")
	fmt.Println("  decode <license-key>            解析授权码内容")
}
```

- [ ] **Step 5: 验证工具可运行**

```bash
cd "D:/vs/ITAssetPro/license_gen"
go build .
```

预期: 编译成功

- [ ] **Step 6: 提交**

在 `license_gen` 目录中初始化 git 并提交：

```bash
cd "D:/vs/ITAssetPro/license_gen"
echo "keys/" > .gitignore
git init
git add -A
git commit -m "feat: add license key generation tool"
```

---

## Task 6: 生成密钥对并替换占位公钥

**Files:**
- Modify: `internal/license/public.pem`

- [ ] **Step 1: 运行生成工具创建密钥对**

```bash
cd "D:/vs/ITAssetPro/license_gen"
go run . keygen
```

预期: 输出密钥文件路径

- [ ] **Step 2: 复制公钥到主程序**

将 `license_gen/keys/public.pem` 的内容完整复制到 `ITAssetPro/internal/license/public.pem`

- [ ] **Step 3: 验证主程序编译**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go build .`
预期: 编译成功

- [ ] **Step 4: 在主程序中提交公钥**

```bash
cd D:/vs/ITAssetPro/ITAssetPro
git add internal/license/public.pem
git commit -m "feat: add RSA public key for license verification"
```

> **注意**: `license_gen/keys/private.pem` 已被 `.gitignore` 排除，不会提交

---

## Task 7: 授权管理 Handler

**Files:**
- Create: `internal/handler/license.go`
- Modify: `internal/router/routes.go`

- [ ] **Step 1: 实现 License Handler**

```go
// internal/handler/license.go
package handler

import (
	"net/http"
	"strconv"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// LicenseHandler 授权管理处理器
type LicenseHandler struct{}

// NewLicenseHandler 创建授权管理处理器
func NewLicenseHandler() *LicenseHandler {
	return &LicenseHandler{}
}

// ListPage 授权管理页面
func (h *LicenseHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	status := license.GetLicenseStatus()

	var licenses []model.License
	model.DB.Order("created_at DESC").Find(&licenses)

	c.HTML(http.StatusOK, "admin_license.html", gin.H{
		"title":    util.TitleWithSystemName("授权管理"),
		"user":     user,
		"role":     role,
		"status":   status,
		"licenses": licenses,
	})
}

// GetDeviceCode 获取设备码 API
func (h *LicenseHandler) GetDeviceCode(c *gin.Context) {
	code, err := license.GenerateDeviceCode()
	if err != nil {
		util.InternalError(c, "获取设备码失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{"device_code": code})
}

// Activate 激活授权码
func (h *LicenseHandler) Activate(c *gin.Context) {
	var req struct {
		LicenseKey string `json:"license_key" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "请输入授权码")
		return
	}

	if err := license.ActivateLicense(req.LicenseKey); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	util.SuccessWithMessage(c, "授权码激活成功", nil)
}

// Revoke 吊销授权码
func (h *LicenseHandler) Revoke(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的授权记录 ID")
		return
	}

	if err := license.RevokeLicense(id); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	util.SuccessWithMessage(c, "授权码已吊销", nil)
}

// GetStatus 获取当前授权状态 API
func (h *LicenseHandler) GetStatus(c *gin.Context) {
	status := license.GetLicenseStatus()
	util.Success(c, status)
}
```

- [ ] **Step 2: 添加路由**

在 `internal/router/routes.go` 的 admin 分组（`admin.Use(middleware.RoleAuth(model.RoleAdmin))` 之后的花括号内）添加：

```go
// 授权管理
licenseHandler := handler.NewLicenseHandler()
admin.GET("/admin/license", licenseHandler.ListPage)
admin.GET("/admin/license/device", licenseHandler.GetDeviceCode)
admin.POST("/admin/license/activate", licenseHandler.Activate)
admin.POST("/admin/license/revoke/:id", licenseHandler.Revoke)
admin.GET("/admin/license/status", licenseHandler.GetStatus)
```

- [ ] **Step 3: 验证编译**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go build .`
预期: 编译成功

- [ ] **Step 4: 提交**

```bash
git add internal/handler/license.go internal/router/routes.go
git commit -m "feat: add license management handler and routes"
```

---

## Task 8: 授权管理页面模板

**Files:**
- Create: `web/templates/admin/license.html`

- [ ] **Step 1: 创建授权管理页面**

模板使用 `{{define "admin_license.html"}}` 定义名称（与 handler 中 `c.HTML` 调用匹配），遵循现有 admin 页面风格（参考 `admin/notifications.html` 和 `admin/index.html` 的卡片布局）。

```html
{{define "admin_license.html"}}
<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.title}}</title>
    <link rel="stylesheet" href="/static/css/tailwind.css">
</head>
<body class="bg-gray-100 min-h-screen" data-page="admin-license" data-role="{{.role}}">
    {{template "_nav" .}}
    <main class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8 space-y-8">
        <!-- 页面内容 -->
    </main>
    {{template "_scripts" .}}
</body>
</html>
{{end}}
```

关键元素：
- 授权状态卡片（版本、使用量进度条、到期时间）
- 时钟异常警告条（`clock_warning` 非空时显示）
- 设备码区域（显示 + 一键复制按钮）
- 激活授权码（多行 textarea + 激活按钮）
- 授权历史列表（表格）
- 列表中每行有「吊销」按钮（仅 active 状态显示）

页面顶部使用 `{{template "_nav" .}}`，底部使用 `{{template "_scripts" .}}`。

JavaScript 交互：
- 复制设备码：`navigator.clipboard.writeText()`
- 激活授权码：`fetch('/admin/license/activate', {method: 'POST', ...})`
- 吊销：`fetch('/admin/license/revoke/' + id, {method: 'POST', ...})`

- [ ] **Step 2: 验证页面渲染**

运行程序，访问 `/admin/license` 确认页面正常显示。

- [ ] **Step 3: 提交**

```bash
git add web/templates/admin/license.html
git commit -m "feat: add license management admin page"
```

---

## Task 9: 管理后台导航入口

**Files:**
- Modify: `web/templates/admin/index.html`

- [ ] **Step 1: 在卡片网格中添加授权管理入口**

在 `admin/index.html` 的卡片网格中（最后一个 `<a>` 卡片之后，`</div>` 闭合标签之前），添加授权管理卡片：

```html
<a href="/admin/license" class="group rounded-2xl border border-dashed border-violet-200 bg-violet-50/40 p-3 sm:p-4 flex flex-col gap-2 hover:border-violet-400 hover:bg-violet-50 transition mobile-card">
    <div class="text-xs sm:text-sm text-violet-600 font-semibold">授权管理</div>
    <p class="text-xs text-violet-600/80">查看授权状态、管理设备码与商业授权。</p>
    <span class="text-xs text-violet-400 group-hover:text-violet-600">进入管理 &rarr;</span>
</a>
```

- [ ] **Step 2: 提交**

```bash
git add web/templates/admin/index.html
git commit -m "feat: add license management entry in admin dashboard"
```

---

## Task 10: 额度检查集成

**Files:**
- Modify: `internal/handler/asset.go` — `CreateAsset` 函数
- Modify: `internal/handler/asset_import_export.go` — 导入函数
- Modify: `internal/handler/workflow.go` — `createAssetFromWorkflow` 和 `createAssetFromWorkflowIdle`

- [ ] **Step 1: 在 asset.go 的 CreateAsset 中添加额度检查**

在 `internal/handler/asset.go` 的 `CreateAsset` 函数中，在 `var req CreateAssetRequest` 解析成功后、`assetNo := util.GenerateAssetNo(...)` 之前，添加：

```go
// 检查资产额度
if err := license.CheckAssetQuota(); err != nil {
    util.BadRequest(c, err.Error())
    return
}
```

同时在文件顶部添加 import: `"ITAssetPro/internal/license"`

- [ ] **Step 2: 在 asset_import_export.go 的导入函数中添加批量预检**

找到导入资产的入口函数（通常在解析 Excel 得到 `parsedRows` 之后、实际写入数据库之前），添加：

```go
// 预检资产额度（使用解析行数作为上限，保守预检）
if err := license.CheckAssetQuotaBatch(len(parsedRows)); err != nil {
    util.BadRequest(c, err.Error())
    return
}
```

> **注意**：`len(parsedRows)` 是保守估计（部分行可能是更新而非新增），但作为预检上限是合理的。

- [ ] **Step 3: 在 workflow.go 的 createAssetFromWorkflow 中添加预检**

**重要**：`createAssetFromWorkflow` 当前是无返回值的私有方法。需要将其改为返回 `error`，并在创建循环之前添加预检。

修改函数签名：
```go
func (h *WorkflowHandler) createAssetFromWorkflow(workflow *model.WorkflowInstance) error {
```

在获取 `assetList` 之后、循环创建资产之前，添加：

```go
// 预检资产额度
if err := license.CheckAssetQuotaBatch(len(assetList)); err != nil {
    log.Printf("[WARN] Workflow %d blocked by license: %v", workflow.ID, err)
    return fmt.Errorf("资产数量已达上限，授权不足: %w", err)
}
```

同时需要更新所有调用 `createAssetFromWorkflow` 的地方，处理返回的 error。在函数末尾添加 `return nil`。

- [ ] **Step 4: 在 createAssetFromWorkflowIdle 中添加预检**

同 Step 3，修改函数签名为返回 `error`，在创建循环之前添加相同的预检逻辑，并更新调用方处理 error。

- [ ] **Step 5: 验证编译**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go build .`
预期: 编译成功

- [ ] **Step 6: 提交**

```bash
git add internal/handler/asset.go internal/handler/asset_import_export.go internal/handler/workflow.go
git commit -m "feat: integrate license quota checks in asset creation paths"
```

---

## Task 11: 启动初始化

**Files:**
- Modify: `main.go`

- [ ] **Step 1: 在 main.go 中添加授权系统初始化**

在 `main.go` 的数据库初始化（`model.InitDB`，约第 106 行）之后、AI 配置加载（`_ = util.GetAIConfig()`，约第 111 行）之前，添加：

```go
// 初始化授权系统
{
    status := license.GetLicenseStatus()
    log.Printf("[LICENSE] 授权状态: %s | 资产: %v/%v | 设备码: %s",
        status["version"], status["asset_count"], status["asset_limit"], status["device_code"])
    if warning, ok := status["clock_warning"].(string); ok && warning != "" {
        log.Printf("[LICENSE] 警告: %s", warning)
    }
}
```

同时在 import 中添加: `"ITAssetPro/internal/license"`

- [ ] **Step 2: 验证编译和启动日志**

运行: `cd D:/vs/ITAssetPro/ITAssetPro && go build .`
预期: 编译成功。启动后日志应显示类似：

```
[LICENSE] 授权状态: 社区版 | 资产: 387/1000 | 设备码: DEV-xxxxx
```

- [ ] **Step 3: 提交**

```bash
git add main.go
git commit -m "feat: add license system initialization on startup"
```

---

## Task 12: 端到端验证

- [ ] **Step 1: 运行所有单元测试**

```bash
cd D:/vs/ITAssetPro/ITAssetPro && go test ./internal/license_test/ -v
```

预期: 所有测试 PASS

- [ ] **Step 2: 启动程序验证授权管理页面**

```bash
cd D:/vs/ITAssetPro/ITAssetPro && go run .
```

- 访问 `/admin` → 应看到「授权管理」卡片
- 点击进入 `/admin/license` → 应显示社区版、设备码
- 复制设备码

- [ ] **Step 3: 用生成工具签发测试授权码**

```bash
cd D:/vs/ITAssetPro/license_gen
go run . issue --device "上一步复制的设备码" --assets 5000 --expire 2027-12-31
```

- [ ] **Step 4: 在管理后台激活授权码**

- 在 `/admin/license` 页面粘贴授权码
- 点击激活
- 验证状态变为「商业版」，额度显示 5000

- [ ] **Step 5: 验证额度限制**

- 如果当前资产数 < 5000，应能正常创建
- 测试吊销功能，吊销后状态回到社区版

- [ ] **Step 6: 最终提交**

如有任何修复，提交所有变更：

```bash
cd D:/vs/ITAssetPro/ITAssetPro
git add -A
git commit -m "feat: complete license key system end-to-end"
```
