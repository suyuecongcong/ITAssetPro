# 资产模板差异化实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为无形资产、行政资产、通用资产实现分类差异化字段模板和扩展流程

**Architecture:** 在现有模型表上直接新增扩展列，前端根据分类动态渲染表单。新增AES加密工具用于密码字段。通用资产新增维修单表和报废流程。

**Tech Stack:** Go 1.23 + Gin + GORM + SQLite, HTML模板 + Tailwind CSS + Vanilla JS, crypto/aes for password encryption

---

## File Structure

### 新建文件
- `internal/util/crypto.go` — AES加解密工具
- `internal/model/general_repair.go` — 通用资产维修单模型
- `internal/handler/general_repair.go` — 通用资产维修单handler
- `web/static/js/app-general-repairs.js` — 维修单前端JS（可选，也可合并到通用资产JS）

### 修改文件
- `internal/model/intangible_asset.go` — 新增8个扩展列
- `internal/model/admin_asset.go` — 新增8个扩展列
- `internal/model/database.go` — 注册GeneralRepairOrder模型
- `internal/handler/intangible_asset.go` — 更新请求结构体和handler逻辑
- `internal/handler/admin_asset.go` — 更新请求结构体和handler逻辑
- `internal/handler/general_asset.go` — 新增报废API
- `internal/router/routes.go` — 注册维修单和报废路由
- `web/templates/intangible_assets.html` — 动态表单
- `web/static/js/app-intangible-assets.js` — 分类动态渲染逻辑
- `web/templates/admin_assets.html` — 动态表单
- `web/static/js/app-admin-assets.js` — 分类动态渲染逻辑
- `web/templates/general_assets.html` — 维修/报废UI
- `web/static/js/app-general-assets.js` — 维修/报废交互

---

## Task 1: AES加密工具

**Files:**
- Create: `internal/util/crypto.go`

- [ ] **Step 1: 创建 crypto.go**

```go
package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
)

// encryptionKey 从环境变量读取，fallback为默认key（仅开发用）
func encryptionKey() []byte {
	key := strings.TrimSpace(os.Getenv("AES_ENCRYPTION_KEY"))
	if key == "" {
		key = "ITAssetPro2026!!" // 16 bytes for AES-128
	}
	if len(key) < 16 {
		key = key + strings.Repeat("0", 16-len(key))
	}
	return []byte(key[:16])
}

// EncryptAES 使用AES-GCM加密明文，返回base64编码密文
func EncryptAES(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(encryptionKey())
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := aesGCM.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptAES 解密base64编码的AES-GCM密文
func DecryptAES(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(encryptionKey())
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := aesGCM.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// MaskPassword 返回脱敏密码（显示为 ****）
func MaskPassword(password string) string {
	if password == "" {
		return ""
	}
	return "****"
}
```

- [ ] **Step 2: 编译验证**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build ./internal/util/`
Expected: 编译成功无错误

- [ ] **Step 3: 提交**

```bash
git add internal/util/crypto.go
git commit -m "feat(util): add AES-GCM encryption utility for sensitive fields"
```

---

## Task 2: 无形资产模型扩展

**Files:**
- Modify: `internal/model/intangible_asset.go`

- [ ] **Step 1: 在 IntangibleAsset 结构体中新增8个字段**

在 `Remark` 字段之前插入以下字段：

```go
	AccountUsername    string     `gorm:"size:200" json:"account_username"`
	AccountPassword    string     `gorm:"size:500" json:"account_password"`
	AccountBalance     float64    `gorm:"type:decimal(12,2)" json:"account_balance"`
	BoundPhone         string     `gorm:"size:50" json:"bound_phone"`
	BoundEmail         string     `gorm:"size:200" json:"bound_email"`
	MembershipLevel    string     `gorm:"size:50" json:"membership_level"`
	MembershipStartDate *time.Time `json:"membership_start_date"`
	RemainingCredits   int        `json:"remaining_credits"`
```

- [ ] **Step 2: 更新 intangibleCategoryLabels map，新增 account 和 membership**

在 `internal/model/intangible_asset.go` 的 `intangibleCategoryLabels` 变量中添加：

```go
"account":    "账号资产",
"membership": "会员资产",
```

- [ ] **Step 3: 更新 Create handler 中的 validCategories map**

在 `internal/handler/intangible_asset.go` 的 `Create` 方法中，找到 `validCategories` map，添加：

```go
"account":    true,
"membership": true,
```

- [ ] **Step 4: 更新 CreateIntangibleAssetRequest 结构体**

在 `internal/handler/intangible_asset.go` 的 `CreateIntangibleAssetRequest` 中，在 `Remark` 字段前添加：

```go
	AccountUsername    string  `json:"account_username"`
	AccountPassword    string  `json:"account_password"`
	AccountBalance     float64 `json:"account_balance"`
	BoundPhone         string  `json:"bound_phone"`
	BoundEmail         string  `json:"bound_email"`
	MembershipLevel    string  `json:"membership_level"`
	MembershipStartDate string  `json:"membership_start_date"`
	RemainingCredits   int     `json:"remaining_credits"`
```

- [ ] **Step 5: 更新 Create handler 中 asset 构建逻辑**

在 `internal/handler/intangible_asset.go` 的 `Create` 方法中，`asset := model.IntangibleAsset{...}` 赋值块中添加：

```go
		AccountUsername:   strings.TrimSpace(req.AccountUsername),
		AccountBalance:    req.AccountBalance,
		BoundPhone:        strings.TrimSpace(req.BoundPhone),
		BoundEmail:        strings.TrimSpace(req.BoundEmail),
		MembershipLevel:   strings.TrimSpace(req.MembershipLevel),
		RemainingCredits:  req.RemainingCredits,
```

在日期解析块之后，添加密码加密和会员日期解析：

```go
		// 密码加密
		if req.AccountPassword != "" {
			encrypted, err := util.EncryptAES(strings.TrimSpace(req.AccountPassword))
			if err != nil {
				util.InternalError(c, "密码加密失败")
				return
			}
			asset.AccountPassword = encrypted
		}
		// 会员开始日期
		if req.MembershipStartDate != "" {
			if t, err := time.Parse("2006-01-02", req.MembershipStartDate); err == nil {
				asset.MembershipStartDate = &t
			}
		}
```

- [ ] **Step 6: 更新 UpdateIntangibleAssetRequest 结构体**

在 `UpdateIntangibleAssetRequest` 中，`Remark` 字段前添加：

```go
	AccountUsername    string   `json:"account_username"`
	AccountPassword    string   `json:"account_password"`
	AccountBalance     *float64 `json:"account_balance"`
	BoundPhone         string   `json:"bound_phone"`
	BoundEmail         string   `json:"bound_email"`
	MembershipLevel    string   `json:"membership_level"`
	MembershipStartDate string   `json:"membership_start_date"`
	RemainingCredits   *int     `json:"remaining_credits"`
```

- [ ] **Step 7: 更新 Update handler 的 updates map 逻辑**

在 `Update` 方法中，`updates := map[string]interface{}{}` 之后添加新字段处理：

```go
		if req.AccountUsername != "" {
			updates["account_username"] = req.AccountUsername
		}
		if req.AccountPassword != "" {
			encrypted, err := util.EncryptAES(req.AccountPassword)
			if err != nil {
				util.InternalError(c, "密码加密失败")
				return
			}
			updates["account_password"] = encrypted
		}
		if req.AccountBalance != nil {
			updates["account_balance"] = *req.AccountBalance
		}
		if req.BoundPhone != "" {
			updates["bound_phone"] = req.BoundPhone
		}
		if req.BoundEmail != "" {
			updates["bound_email"] = req.BoundEmail
		}
		if req.MembershipLevel != "" {
			updates["membership_level"] = req.MembershipLevel
		}
		if req.RemainingCredits != nil {
			updates["remaining_credits"] = *req.RemainingCredits
		}
		if membershipStartStr := strings.TrimSpace(req.MembershipStartDate); membershipStartStr != "" {
			if t, err := time.Parse("2006-01-02", membershipStartStr); err == nil {
				updates["membership_start_date"] = &t
			}
		}
```

- [ ] **Step 8: 更新 Get/List handler 中的密码脱敏**

在 `Get` 和 `List` 方法中，返回数据前对密码字段脱敏。在 `List` 方法中，response 构建循环内添加：

```go
			if a.AccountPassword != "" {
				asset := response[i].IntangibleAsset
				asset.AccountPassword = util.MaskPassword(a.AccountPassword)
				response[i].IntangibleAsset = asset
			}
```

在 `Get` 方法中，返回前添加：

```go
	if asset.AccountPassword != "" {
		asset.AccountPassword = util.MaskPassword(asset.AccountPassword)
	}
```

- [ ] **Step 9: 编译验证**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`
Expected: 编译成功

- [ ] **Step 10: 提交**

```bash
git add internal/model/intangible_asset.go internal/handler/intangible_asset.go
git commit -m "feat(intangible): add account/membership categories with extended fields"
```

---

## Task 3: 无形资产前端动态表单

**Files:**
- Modify: `web/templates/intangible_assets.html`
- Modify: `web/static/js/app-intangible-assets.js`

- [ ] **Step 1: 在 intangible_assets.html 的创建/编辑模态框中添加分类专属字段区域**

找到表单模态框，在现有字段（如 `formLicensedQuantity`、`formScope`）的 `<div>` 容器之后，添加分类专属字段组，每组用 `data-category-group` 属性标识：

```html
<!-- 账号资产字段 -->
<div data-category-group="account" class="hidden space-y-3">
    <div>
        <label class="form-label">账号/用户名 <span class="text-red-500">*</span></label>
        <input type="text" id="formAccountUsername" class="form-input form-input-sm" placeholder="登录账号">
    </div>
    <div>
        <label class="form-label">密码</label>
        <div class="flex gap-2">
            <input type="password" id="formAccountPassword" class="form-input form-input-sm flex-1" placeholder="输入密码">
            <button type="button" id="togglePasswordBtn" class="btn btn-secondary btn-sm" onclick="togglePasswordField()">显示</button>
        </div>
    </div>
    <div>
        <label class="form-label">余额</label>
        <input type="number" step="0.01" id="formAccountBalance" class="form-input form-input-sm" placeholder="0.00">
    </div>
    <div>
        <label class="form-label">绑定手机号</label>
        <input type="text" id="formBoundPhone" class="form-input form-input-sm" placeholder="手机号">
    </div>
    <div>
        <label class="form-label">绑定邮箱</label>
        <input type="email" id="formBoundEmail" class="form-input form-input-sm" placeholder="邮箱地址">
    </div>
</div>

<!-- 会员资产字段 -->
<div data-category-group="membership" class="hidden space-y-3">
    <div>
        <label class="form-label">账号/用户名 <span class="text-red-500">*</span></label>
        <input type="text" id="formMembershipUsername" class="form-input form-input-sm" placeholder="登录账号">
    </div>
    <div>
        <label class="form-label">密码</label>
        <input type="password" id="formMembershipPassword" class="form-input form-input-sm" placeholder="输入密码">
    </div>
    <div>
        <label class="form-label">会员等级</label>
        <input type="text" id="formMembershipLevel" class="form-input form-input-sm" placeholder="如：VIP、黄金、钻石">
    </div>
    <div>
        <label class="form-label">会员开始日期</label>
        <input type="date" id="formMembershipStartDate" class="form-input form-input-sm">
    </div>
    <div>
        <label class="form-label">剩余次数/点数</label>
        <input type="number" id="formRemainingCredits" class="form-input form-input-sm" placeholder="0">
    </div>
</div>
```

- [ ] **Step 2: 在 app-intangible-assets.js 中添加分类字段映射和动态渲染逻辑**

在JS文件中添加分类字段映射：

```javascript
// 分类字段映射：哪些字段组在哪个分类下显示
var categoryFieldGroups = {
    software_license: ['software_group'],
    patent: ['ip_group'],
    trademark: ['ip_group'],
    domain: ['ip_group'],
    copyright: ['ip_group'],
    account: ['account_group'],
    membership: ['membership_group'],
};

function updateCategoryFields(category) {
    // 隐藏所有分类专属字段组
    document.querySelectorAll('[data-category-group]').forEach(function(el) {
        el.classList.add('hidden');
    });
    // 显示当前分类的字段组
    var groups = categoryFieldGroups[category] || [];
    groups.forEach(function(group) {
        var groupMap = {
            software_group: 'software_license',
            ip_group: 'ip',
            account_group: 'account',
            membership_group: 'membership',
        };
        var groupName = groupMap[group] || group;
        var el = document.querySelector('[data-category-group="' + groupName + '"]');
        if (el) el.classList.remove('hidden');
    });
}
```

给 `formCategory` 下拉框添加 `onchange` 事件监听，触发 `updateCategoryFields`。

- [ ] **Step 3: 更新表单提交逻辑，收集新字段**

在保存/提交函数中，根据当前分类收集对应的额外字段值，添加到 payload 中：

```javascript
// 在构建payload的地方添加
var category = formCategoryInput.value.trim();
if (category === 'account') {
    payload.account_username = document.getElementById('formAccountUsername').value.trim();
    payload.account_password = document.getElementById('formAccountPassword').value.trim();
    payload.account_balance = parseFloat(document.getElementById('formAccountBalance').value) || 0;
    payload.bound_phone = document.getElementById('formBoundPhone').value.trim();
    payload.bound_email = document.getElementById('formBoundEmail').value.trim();
} else if (category === 'membership') {
    payload.account_username = document.getElementById('formMembershipUsername').value.trim();
    payload.account_password = document.getElementById('formMembershipPassword').value.trim();
    payload.membership_level = document.getElementById('formMembershipLevel').value.trim();
    payload.membership_start_date = document.getElementById('formMembershipStartDate').value;
    payload.remaining_credits = parseInt(document.getElementById('formRemainingCredits').value) || 0;
}
```

- [ ] **Step 4: 更新表单填充逻辑（编辑时回填）**

在编辑弹窗打开时，根据资产分类回填新字段值：

```javascript
// 在打开编辑弹窗的函数中，填充数据后添加
if (data.category === 'account') {
    var usernameEl = document.getElementById('formAccountUsername');
    if (usernameEl) usernameEl.value = data.account_username || '';
    var balanceEl = document.getElementById('formAccountBalance');
    if (balanceEl) balanceEl.value = data.account_balance || '';
    var phoneEl = document.getElementById('formBoundPhone');
    if (phoneEl) phoneEl.value = data.bound_phone || '';
    var emailEl = document.getElementById('formBoundEmail');
    if (emailEl) emailEl.value = data.bound_email || '';
    // 密码不回填（脱敏的****不回填，留空表示不修改）
} else if (data.category === 'membership') {
    var mUsernameEl = document.getElementById('formMembershipUsername');
    if (mUsernameEl) mUsernameEl.value = data.account_username || '';
    var mLevelEl = document.getElementById('formMembershipLevel');
    if (mLevelEl) mLevelEl.value = data.membership_level || '';
    var mStartEl = document.getElementById('formMembershipStartDate');
    if (mStartEl && data.membership_start_date) mStartEl.value = data.membership_start_date.substring(0, 10);
    var creditsEl = document.getElementById('formRemainingCredits');
    if (creditsEl) creditsEl.value = data.remaining_credits || '';
}
updateCategoryFields(data.category);
```

- [ ] **Step 5: 重新编译验证模板嵌入**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`
Expected: 编译成功

- [ ] **Step 6: 提交**

```bash
git add web/templates/intangible_assets.html web/static/js/app-intangible-assets.js
git commit -m "feat(intangible): add dynamic form rendering for account/membership categories"
```

---

## Task 4: 行政资产模型扩展

**Files:**
- Modify: `internal/model/admin_asset.go`
- Modify: `internal/handler/admin_asset.go`

- [ ] **Step 1: 在 AdminAsset 结构体中新增8个字段**

在 `Remark` 字段之前插入：

```go
	Material        string     `gorm:"size:50" json:"material"`
	LocationDetail  string     `gorm:"size:200" json:"location_detail"`
	SN              string     `gorm:"size:100" json:"sn"`
	WarrantyEndDate *time.Time `json:"warranty_end_date"`
	PlateNumber     string     `gorm:"size:50" json:"plate_number"`
	EngineNo        string     `gorm:"size:100" json:"engine_no"`
	InsuranceDate   *time.Time `json:"insurance_date"`
	PowerRating     string     `gorm:"size:50" json:"power_rating"`
```

- [ ] **Step 2: 更新 CreateAdminAssetRequest**

在 `Remark` 字段前添加：

```go
	Material        string  `json:"material"`
	LocationDetail  string  `json:"location_detail"`
	SN              string  `json:"sn"`
	WarrantyEndDate string  `json:"warranty_end_date"`
	PlateNumber     string  `json:"plate_number"`
	EngineNo        string  `json:"engine_no"`
	InsuranceDate   string  `json:"insurance_date"`
	PowerRating     string  `json:"power_rating"`
```

- [ ] **Step 3: 更新 UpdateAdminAssetRequest**

在 `Remark` 字段前添加：

```go
	Material        string   `json:"material"`
	LocationDetail  string   `json:"location_detail"`
	SN              string   `json:"sn"`
	WarrantyEndDate string   `json:"warranty_end_date"`
	PlateNumber     string   `json:"plate_number"`
	EngineNo        string   `json:"engine_no"`
	InsuranceDate   string   `json:"insurance_date"`
	PowerRating     string   `json:"power_rating"`
```

- [ ] **Step 4: 更新 Create handler 中 asset 构建**

在 `asset := model.AdminAsset{...}` 赋值块中添加：

```go
		Material:       strings.TrimSpace(req.Material),
		LocationDetail: strings.TrimSpace(req.LocationDetail),
		SN:             strings.TrimSpace(req.SN),
		PlateNumber:    strings.TrimSpace(req.PlateNumber),
		EngineNo:       strings.TrimSpace(req.EngineNo),
		PowerRating:    strings.TrimSpace(req.PowerRating),
```

在日期解析块之后添加：

```go
		if req.WarrantyEndDate != "" {
			if t, err := parseTimeFlexible(req.WarrantyEndDate); err == nil {
				asset.WarrantyEndDate = &t
			}
		}
		if req.InsuranceDate != "" {
			if t, err := parseTimeFlexible(req.InsuranceDate); err == nil {
				asset.InsuranceDate = &t
			}
		}
```

- [ ] **Step 5: 更新 Update handler 的 updates map**

在 Update 方法中添加新字段处理：

```go
		if req.Material != "" {
			updates["material"] = req.Material
		}
		if req.LocationDetail != "" {
			updates["location_detail"] = req.LocationDetail
		}
		if req.SN != "" {
			updates["sn"] = req.SN
		}
		if req.PlateNumber != "" {
			updates["plate_number"] = req.PlateNumber
		}
		if req.EngineNo != "" {
			updates["engine_no"] = req.EngineNo
		}
		if req.PowerRating != "" {
			updates["power_rating"] = req.PowerRating
		}
		if warrantyEndStr := strings.TrimSpace(req.WarrantyEndDate); warrantyEndStr != "" {
			if t, err := parseTimeFlexible(warrantyEndStr); err == nil {
				updates["warranty_end_date"] = &t
			}
		}
		if insuranceStr := strings.TrimSpace(req.InsuranceDate); insuranceStr != "" {
			if t, err := parseTimeFlexible(insuranceStr); err == nil {
				updates["insurance_date"] = &t
			}
		}
```

- [ ] **Step 6: 编译验证**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`
Expected: 编译成功

- [ ] **Step 7: 提交**

```bash
git add internal/model/admin_asset.go internal/handler/admin_asset.go
git commit -m "feat(admin-asset): add extended fields for enterprise category templates"
```

---

## Task 5: 行政资产前端动态表单

**Files:**
- Modify: `web/templates/admin_assets.html`
- Modify: `web/static/js/app-admin-assets.js`

- [ ] **Step 1: 在 admin_assets.html 的固定资产表单中添加分类专属字段区域**

找到固定资产创建/编辑模态框，在现有字段之后添加分类专属字段组：

```html
<!-- 办公家具字段 -->
<div data-category-group="furniture" class="hidden space-y-3">
    <div>
        <label class="form-label">材质</label>
        <input type="text" id="fixedMaterial" class="form-input form-input-sm" placeholder="如实木、板材、金属">
    </div>
    <div>
        <label class="form-label">具体位置</label>
        <input type="text" id="fixedLocationDetail" class="form-input form-input-sm" placeholder="如3楼A区302">
    </div>
</div>

<!-- 办公设备/交通工具字段 -->
<div data-category-group="equipment" class="hidden space-y-3">
    <div>
        <label class="form-label">序列号</label>
        <input type="text" id="fixedSN" class="form-input form-input-sm" placeholder="SN序列号">
    </div>
    <div>
        <label class="form-label">质保到期日</label>
        <input type="date" id="fixedWarrantyEndDate" class="form-input form-input-sm">
    </div>
</div>

<!-- 家电字段 -->
<div data-category-group="appliance" class="hidden space-y-3">
    <div>
        <label class="form-label">功率</label>
        <input type="text" id="fixedPowerRating" class="form-input form-input-sm" placeholder="如1500W">
    </div>
    <div>
        <label class="form-label">质保到期日</label>
        <input type="date" id="fixedWarrantyEndDateAppliance" class="form-input form-input-sm">
    </div>
</div>

<!-- 车辆字段 -->
<div data-category-group="vehicle" class="hidden space-y-3">
    <div>
        <label class="form-label">车牌号</label>
        <input type="text" id="fixedPlateNumber" class="form-input form-input-sm" placeholder="如京A12345">
    </div>
    <div>
        <label class="form-label">发动机号</label>
        <input type="text" id="fixedEngineNo" class="form-input form-input-sm" placeholder="发动机号">
    </div>
    <div>
        <label class="form-label">保险到期日</label>
        <input type="date" id="fixedInsuranceDate" class="form-input form-input-sm">
    </div>
</div>

<!-- 装饰/绿化字段 -->
<div data-category-group="decoration" class="hidden space-y-3">
    <div>
        <label class="form-label">材质</label>
        <input type="text" id="fixedMaterialDecor" class="form-input form-input-sm" placeholder="材质">
    </div>
</div>
```

- [ ] **Step 2: 更新分类下拉选项**

将固定资产表单的 category `<select>` 选项更新为6种企业分类：

```html
<option value="furniture">办公家具</option>
<option value="office_equipment">办公设备</option>
<option value="appliance">家电</option>
<option value="vehicle">车辆</option>
<option value="transport">交通工具</option>
<option value="decoration">装饰/绿化</option>
```

- [ ] **Step 3: 在 app-admin-assets.js 中添加分类动态切换逻辑**

```javascript
var adminCategoryFieldGroups = {
    furniture: ['furniture'],
    office_equipment: ['equipment'],
    appliance: ['appliance'],
    vehicle: ['vehicle'],
    transport: ['equipment'],
    decoration: ['decoration'],
};

function updateAdminCategoryFields(category) {
    document.querySelectorAll('[data-category-group]').forEach(function(el) {
        el.classList.add('hidden');
    });
    var groups = adminCategoryFieldGroups[category] || [];
    groups.forEach(function(group) {
        var el = document.querySelector('[data-category-group="' + group + '"]');
        if (el) el.classList.remove('hidden');
    });
}
```

- [ ] **Step 4: 更新表单提交逻辑收集新字段**

在保存函数的 payload 构建处添加新字段收集：

```javascript
var category = fixedCategoryInput.value.trim();
payload.material = '';
payload.location_detail = '';
payload.sn = '';
payload.plate_number = '';
payload.engine_no = '';
payload.power_rating = '';
payload.warranty_end_date = '';
payload.insurance_date = '';

if (category === 'furniture') {
    payload.material = document.getElementById('fixedMaterial').value.trim();
    payload.location_detail = document.getElementById('fixedLocationDetail').value.trim();
} else if (category === 'office_equipment' || category === 'transport') {
    payload.sn = document.getElementById('fixedSN').value.trim();
    payload.warranty_end_date = document.getElementById('fixedWarrantyEndDate').value;
} else if (category === 'appliance') {
    payload.power_rating = document.getElementById('fixedPowerRating').value.trim();
    payload.warranty_end_date = document.getElementById('fixedWarrantyEndDateAppliance').value;
} else if (category === 'vehicle') {
    payload.plate_number = document.getElementById('fixedPlateNumber').value.trim();
    payload.engine_no = document.getElementById('fixedEngineNo').value.trim();
    payload.insurance_date = document.getElementById('fixedInsuranceDate').value;
} else if (category === 'decoration') {
    payload.material = document.getElementById('fixedMaterialDecor').value.trim();
}
```

- [ ] **Step 5: 更新编辑回填逻辑**

编辑弹窗打开时，根据分类回填新字段并触发 `updateAdminCategoryFields`。

- [ ] **Step 6: 重新编译验证**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`

- [ ] **Step 7: 提交**

```bash
git add web/templates/admin_assets.html web/static/js/app-admin-assets.js
git commit -m "feat(admin-asset): add dynamic form rendering for enterprise category templates"
```

---

## Task 6: 通用资产维修单模型和handler

**Files:**
- Create: `internal/model/general_repair.go`
- Create: `internal/handler/general_repair.go`
- Modify: `internal/model/database.go`
- Modify: `internal/router/routes.go`

- [ ] **Step 1: 创建 general_repair.go 模型**

```go
package model

import "time"

// GeneralRepairOrder 通用资产维修单
type GeneralRepairOrder struct {
	ID               int64      `gorm:"primaryKey" json:"id"`
	ItemID           int64      `gorm:"index;not null" json:"item_id"`
	Item             *GeneralItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	ApplicantID      int64      `gorm:"index" json:"applicant_id"`
	Applicant        *User      `gorm:"foreignKey:ApplicantID" json:"applicant,omitempty"`
	HandlerID        *int64     `gorm:"index" json:"handler_id"`
	Handler          *User      `gorm:"foreignKey:HandlerID" json:"handler,omitempty"`
	RequestCategory  string     `gorm:"size:50" json:"request_category"`
	FaultDescription string     `gorm:"type:text" json:"fault_description"`
	HandleResult     string     `gorm:"type:text" json:"handle_result"`
	RejectReason     string     `gorm:"size:500" json:"reject_reason"`
	Status           string     `gorm:"size:20;not null;default:pending;index" json:"status"`
	Remark           string     `gorm:"size:500" json:"remark"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	HandledAt        *time.Time `json:"handled_at"`
}

func (GeneralRepairOrder) TableName() string { return "general_repair_orders" }

// GeneralRepairOrder status constants
const (
	GeneralRepairStatusPending   = "pending"
	GeneralRepairStatusApproved  = "approved"
	GeneralRepairStatusRejected  = "rejected"
	GeneralRepairStatusCompleted = "completed"
)
```

- [ ] **Step 2: 在 database.go 的 registeredModels() 中注册**

在 `&GeneralFlow{},` 之后添加：

```go
		&GeneralRepairOrder{},
```

- [ ] **Step 3: 创建 general_repair.go handler**

```go
package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GeneralRepairHandler struct{}

func NewGeneralRepairHandler() *GeneralRepairHandler {
	return &GeneralRepairHandler{}
}

type CreateGeneralRepairRequest struct {
	ItemID           util.FlexInt64 `json:"item_id" binding:"required"`
	FaultDescription string         `json:"fault_description"`
	RequestCategory  string         `json:"request_category"`
	Remark           string         `json:"remark"`
}

type HandleGeneralRepairRequest struct {
	Status       string `json:"status" binding:"required"`
	HandleResult string `json:"handle_result"`
	RejectReason string `json:"reject_reason"`
}

// List 维修单列表
func (h *GeneralRepairHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := strings.TrimSpace(c.Query("status"))

	if page < 1 { page = 1 }
	if pageSize < 1 || pageSize > 200 { pageSize = 20 }

	query := model.DB.Model(&model.GeneralRepairOrder{}).
		Preload("Item").Preload("Applicant").Preload("Handler")

	if status != "" {
		query = query.Where("general_repair_orders.status = ?", status)
	}

	var total int64
	query.Count(&total)

	var orders []model.GeneralRepairOrder
	query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&orders)

	util.SuccessPage(c, orders, total, page, pageSize)
}

// Create 创建维修申请
func (h *GeneralRepairHandler) Create(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var req CreateGeneralRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	itemID := req.ItemID.Int64()
	if itemID <= 0 {
		util.BadRequest(c, "请选择物品")
		return
	}

	var item model.GeneralItem
	if err := model.DB.First(&item, itemID).Error; err != nil {
		util.NotFound(c, "物品不存在")
		return
	}

	order := model.GeneralRepairOrder{
		ID:               util.GenerateID(),
		ItemID:           itemID,
		ApplicantID:      userID,
		RequestCategory:  strings.TrimSpace(req.RequestCategory),
		FaultDescription: strings.TrimSpace(req.FaultDescription),
		Status:           model.GeneralRepairStatusPending,
		Remark:           strings.TrimSpace(req.Remark),
	}

	if err := model.DB.Create(&order).Error; err != nil {
		util.InternalError(c, "创建维修申请失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "维修申请已提交", order)
}

// Handle 处理维修单
func (h *GeneralRepairHandler) Handle(c *gin.Context) {
	id := c.Param("id")
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var order model.GeneralRepairOrder
	if err := model.DB.First(&order, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "维修单不存在")
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	if order.Status != model.GeneralRepairStatusPending {
		util.BadRequest(c, fmt.Sprintf("当前状态 %s 不可操作", order.Status))
		return
	}

	var req HandleGeneralRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	now := time.Now()
	updates := map[string]interface{}{
		"handler_id": operatorID,
		"handled_at": &now,
	}

	switch req.Status {
	case model.GeneralRepairStatusApproved:
		updates["status"] = model.GeneralRepairStatusApproved
		updates["handle_result"] = strings.TrimSpace(req.HandleResult)
	case model.GeneralRepairStatusRejected:
		updates["status"] = model.GeneralRepairStatusRejected
		updates["reject_reason"] = strings.TrimSpace(req.RejectReason)
	case model.GeneralRepairStatusCompleted:
		updates["status"] = model.GeneralRepairStatusCompleted
		updates["handle_result"] = strings.TrimSpace(req.HandleResult)
	default:
		util.BadRequest(c, "无效的状态: "+req.Status)
		return
	}

	if err := model.DB.Model(&order).Updates(updates).Error; err != nil {
		util.InternalError(c, "处理失败: "+err.Error())
		return
	}

	model.DB.Preload("Item").Preload("Applicant").Preload("Handler").First(&order, order.ID)
	util.SuccessWithMessage(c, "处理成功", order)
}

// Get 获取维修单详情
func (h *GeneralRepairHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var order model.GeneralRepairOrder
	if err := model.DB.Preload("Item").Preload("Applicant").Preload("Handler").First(&order, id).Error; err != nil {
		util.NotFound(c, "维修单不存在")
		return
	}
	util.Success(c, order)
}
```

- [ ] **Step 4: 在 routes.go 中注册路由**

在通用资产路由组中添加：

```go
		auth.GET("/api/general-repairs", generalRepairHandler.List)
		auth.GET("/api/general-repairs/:id", generalRepairHandler.Get)
		auth.POST("/api/general-repairs", generalRepairHandler.Create)
		auth.PUT("/api/general-repairs/:id", generalRepairHandler.Handle)
```

在 routes.go 的 handler 初始化区域添加：

```go
		generalRepairHandler := handler.NewGeneralRepairHandler()
```

- [ ] **Step 5: 在 general_asset.go handler 中添加报废API**

```go
type GeneralScrapRequest struct {
	ItemID util.FlexInt64 `json:"item_id" binding:"required"`
	Reason string         `json:"reason"`
}

func (h *GeneralAssetHandler) Scrap(c *gin.Context) {
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req GeneralScrapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	itemID := req.ItemID.Int64()
	if itemID <= 0 {
		util.BadRequest(c, "请选择物品")
		return
	}

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var item model.GeneralItem
		if err := tx.First(&item, itemID).Error; err != nil {
			return err
		}
		if !item.Enabled {
			return fmt.Errorf("物品已停用")
		}
		// 更新状态为停用（报废）
		if err := tx.Model(&item).Update("enabled", false).Error; err != nil {
			return err
		}
		// 清零库存
		if err := tx.Model(&model.GeneralStock{}).Where("item_id = ?", itemID).Update("stock_quantity", 0).Error; err != nil {
			return err
		}
		// 记录流水
		flow := model.GeneralFlow{
			ID:         util.GenerateID(),
			ItemID:     itemID,
			FlowType:   "scrap",
			OperatorID: operatorID,
			Remark:     "报废: " + strings.TrimSpace(req.Reason),
		}
		return tx.Create(&flow).Error
	})
	if err != nil {
		util.InternalError(c, "报废失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "报废成功", nil)
}
```

- [ ] **Step 6: 在 routes.go 中添加报废路由**

```go
		auth.POST("/api/general-items/scrap", generalAssetHandler.Scrap)
```

- [ ] **Step 7: 编译验证**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`
Expected: 编译成功

- [ ] **Step 8: 提交**

```bash
git add internal/model/general_repair.go internal/model/database.go internal/handler/general_repair.go internal/handler/general_asset.go internal/router/routes.go
git commit -m "feat(general-asset): add repair orders and scrap lifecycle"
```

---

## Task 7: 通用资产维修/报废前端

**Files:**
- Modify: `web/templates/general_assets.html`
- Modify: `web/static/js/app-general-assets.js`

- [ ] **Step 1: 在 general_assets.html 中添加维修/报废按钮和模态框**

在物品操作区域添加"报修"和"报废"按钮：

```html
<button type="button" id="btnNewRepair" class="btn btn-warning btn-sm hidden" onclick="openRepairModal()">
    报修
</button>
<button type="button" id="btnScrap" class="btn btn-danger btn-sm hidden" onclick="openScrapModal()">
    报废
</button>
```

添加维修申请模态框：

```html
<div id="repairModal" class="modal-overlay hidden">
    <div class="modal-panel modal-panel-sm">
        <div class="modal-header">
            <h3 class="modal-title">报修申请</h3>
            <button type="button" class="btn btn-secondary btn-sm" onclick="closeRepairModal()">✕</button>
        </div>
        <div class="modal-body space-y-3">
            <div>
                <label class="form-label">物品</label>
                <p id="repairItemName" class="text-sm text-gray-700 font-medium"></p>
            </div>
            <div>
                <label class="form-label">故障描述 <span class="text-red-500">*</span></label>
                <textarea id="repairFaultDesc" class="form-input form-input-sm" rows="3" placeholder="请描述故障情况"></textarea>
            </div>
            <div>
                <label class="form-label">备注</label>
                <input type="text" id="repairRemark" class="form-input form-input-sm" placeholder="备注">
            </div>
        </div>
        <div class="modal-footer">
            <button type="button" class="btn btn-secondary btn-sm" onclick="closeRepairModal()">取消</button>
            <button type="button" class="btn btn-primary btn-sm" onclick="submitRepair()">提交</button>
        </div>
    </div>
</div>
```

添加报废确认模态框：

```html
<div id="scrapModal" class="modal-overlay hidden">
    <div class="modal-panel modal-panel-sm">
        <div class="modal-header">
            <h3 class="modal-title">确认报废</h3>
            <button type="button" class="btn btn-secondary btn-sm" onclick="closeScrapModal()">✕</button>
        </div>
        <div class="modal-body space-y-3">
            <p>确认报废物品 <strong id="scrapItemName"></strong>？此操作不可撤销。</p>
            <div>
                <label class="form-label">报废原因</label>
                <textarea id="scrapReason" class="form-input form-input-sm" rows="2" placeholder="请填写报废原因"></textarea>
            </div>
        </div>
        <div class="modal-footer">
            <button type="button" class="btn btn-secondary btn-sm" onclick="closeScrapModal()">取消</button>
            <button type="button" class="btn btn-danger btn-sm" onclick="confirmScrap()">确认报废</button>
        </div>
    </div>
</div>
```

- [ ] **Step 2: 在 app-general-assets.js 中添加维修/报废交互函数**

```javascript
var currentRepairItemId = 0;
var currentScrapItemId = 0;

function openRepairModal() {
    // 从选中行获取 itemID 和名称
    openRepairModalFor(currentRepairItemId);
}

function openRepairModalFor(itemId) {
    currentRepairItemId = itemId;
    document.getElementById('repairFaultDesc').value = '';
    document.getElementById('repairRemark').value = '';
    document.getElementById('repairModal').classList.remove('hidden');
}

function closeRepairModal() {
    document.getElementById('repairModal').classList.add('hidden');
}

function submitRepair() {
    var faultDesc = document.getElementById('repairFaultDesc').value.trim();
    if (!faultDesc) { alert('请填写故障描述'); return; }
    fetch('/api/general-repairs', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
            item_id: currentRepairItemId,
            fault_description: faultDesc,
            remark: document.getElementById('repairRemark').value.trim(),
        })
    }).then(function(r) { return r.json(); })
    .then(function(data) {
        if (data.code === 0) {
            closeRepairModal();
            loadItems();
        } else {
            alert(data.message || '提交失败');
        }
    });
}

function openScrapModal() {
    openScrapModalFor(currentScrapItemId);
}

function openScrapModalFor(itemId) {
    currentScrapItemId = itemId;
    document.getElementById('scrapReason').value = '';
    document.getElementById('scrapModal').classList.remove('hidden');
}

function closeScrapModal() {
    document.getElementById('scrapModal').classList.add('hidden');
}

function confirmScrap() {
    fetch('/api/general-items/scrap', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
            item_id: currentScrapItemId,
            reason: document.getElementById('scrapReason').value.trim(),
        })
    }).then(function(r) { return r.json(); })
    .then(function(data) {
        if (data.code === 0) {
            closeScrapModal();
            loadItems();
        } else {
            alert(data.message || '报废失败');
        }
    });
}
```

- [ ] **Step 3: 重新编译验证**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`

- [ ] **Step 4: 提交**

```bash
git add web/templates/general_assets.html web/static/js/app-general-assets.js
git commit -m "feat(general-asset): add repair and scrap UI"
```

---

## Task 8: 集成编译和冒烟测试

**Files:** 无新文件

- [ ] **Step 1: 完整编译**

Run: `cd D:\vs\ITAssetPro\ITAssetPro\.claude\worktrees\db-restructure-phase1 && go build .`
Expected: 编译成功

- [ ] **Step 2: 启动应用**

Run: `./ITAssetPro.exe -sqlite ./data/itassetpro.db`

- [ ] **Step 3: 验证无形资产页面**

访问 http://localhost:8888/intangible-assets ，验证：
- 创建时选择"账号资产"显示专属字段
- 创建时选择"会员资产"显示专属字段
- 选择其他分类不显示这些字段
- 密码字段在列表中显示为 `****`

- [ ] **Step 4: 验证行政资产页面**

访问 http://localhost:8888/admin-assets ，验证：
- 创建时选择"办公家具"显示材质、具体位置字段
- 选择"车辆"显示车牌号、发动机号、保险到期日
- 其他分类对应不同字段

- [ ] **Step 5: 验证通用资产页面**

访问 http://localhost:8888/general-assets ，验证：
- 报修按钮可打开维修申请弹窗
- 报废按钮可打开确认弹窗

- [ ] **Step 6: 最终提交（如有修复）**

```bash
git add -A
git commit -m "fix: integration fixes after asset template differentiation"
```
