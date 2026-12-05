package license

import (
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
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
	cacheMu       sync.RWMutex
	cachedLimit   int
	cacheExpiry   time.Time
	cacheTTL      = 60 * time.Second
	publicKey     *rsa.PublicKey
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
func GetAssetLimit() int {
	cacheMu.RLock()
	if time.Now().Before(cacheExpiry) && cachedLimit > 0 {
		limit := cachedLimit
		cacheMu.RUnlock()
		return limit
	}
	cacheMu.RUnlock()

	limit := computeAssetLimit()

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

		if payload.DeviceCode != deviceCode {
			continue
		}

		// ExpiresAt == 0 表示永久授权，永不过期
		if payload.ExpiresAt != 0 && payload.ExpiresAt <= now {
			model.DB.Model(&model.License{}).Where("id = ?", lic.ID).
				Update("status", model.LicenseStatusExpired)
			continue
		}

		if payload.AssetLimit > maxLimit {
			maxLimit = payload.AssetLimit
		}
	}

	updateTimeAnchor()

	return maxLimit
}

// CheckAssetQuota 检查单条资产创建额度
func CheckAssetQuota() error {
	var count int64
	if err := model.DB.Model(&model.ITAsset{}).Count(&count).Error; err != nil {
		return fmt.Errorf("统计资产数量失败: %w", err)
	}
	limit := GetAssetLimit()
	if count >= int64(limit) {
		return fmt.Errorf("资产数量已达上限（%d/%d），请联系管理员升级授权", count, limit)
	}
	return nil
}

// CheckAssetQuotaBatch 检查新增 IT 资产额度，已有资产更新不占用新增额度。
func CheckAssetQuotaBatch(batchSize int) error {
	if batchSize <= 0 {
		return nil
	}
	var count int64
	if err := model.DB.Model(&model.ITAsset{}).Count(&count).Error; err != nil {
		return fmt.Errorf("统计资产数量失败: %w", err)
	}
	limit := GetAssetLimit()
	if count+int64(batchSize) > int64(limit) {
		return fmt.Errorf("导入后资产数量将超出上限（当前 %d + 导入 %d > 上限 %d）", count, batchSize, limit)
	}
	return nil
}

// updateTimeAnchor 更新时间锚点（用于时钟回拨检测）
func updateTimeAnchor() {
	now := time.Now().Format(time.RFC3339)
	if err := model.SetSettingValue("last_known_time", now); err != nil {
		log.Printf("Failed to update license time anchor: %v", err)
	}
}

// CheckClockAnomaly 检测时钟回拨异常，返回警告信息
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
	model.DB.Model(&model.ITAsset{}).Count(&assetCount)

	limit := GetAssetLimit()
	deviceCode, _ := GenerateDeviceCode()
	clockWarning := CheckClockAnomaly()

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
		if payload.DeviceCode == deviceCode && (payload.ExpiresAt == 0 || payload.ExpiresAt > time.Now().Unix()) {
			isLicensed = true
			if payload.ExpiresAt == 0 {
				expiresAt = "永久"
			} else {
				expiresAt = time.Unix(payload.ExpiresAt, 0).Format("2006-01-02")
			}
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

	deviceCode, _ := GenerateDeviceCode()
	if payload.DeviceCode != deviceCode {
		return fmt.Errorf("授权码与当前设备不匹配")
	}

	// ExpiresAt == 0 表示永久授权，不检查过期
	if payload.ExpiresAt != 0 && payload.ExpiresAt <= time.Now().Unix() {
		return fmt.Errorf("授权码已过期")
	}

	var count int64
	model.DB.Model(&model.License{}).Where("license_key = ?", licenseKey).Count(&count)
	if count > 0 {
		return fmt.Errorf("该授权码已被激活")
	}

	lic := model.License{
		LicenseKey:  licenseKey,
		DeviceCode:  deviceCode,
		ActivatedAt: time.Now(),
		Status:      model.LicenseStatusActive,
	}
	if err := model.DB.Create(&lic).Error; err != nil {
		return fmt.Errorf("保存授权码失败: %w", err)
	}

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
