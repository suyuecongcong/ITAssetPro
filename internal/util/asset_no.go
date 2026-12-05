package util

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"ITAssetPro/internal/model"
)

// 资产类别代码映射
var categoryCodeMap = map[string]string{
	"SVR": "SVR", // 服务器(机架式)
	"SVT": "SVT", // 服务器(塔式)
	"PC":  "PC",  // 台式机
	"NB":  "NB",  // 笔记本
	"WST": "WST", // 工作站
	"MON": "MON", // 显示器
	"GPU": "GPU", // GPU
	"MHD": "MHD", // 移动硬盘
	"STO": "STO", // 存储设备
	"SW":  "SW",  // 交换机
	"RT":  "RT",  // 路由器
	"FW":  "FW",  // 防火墙
	"AC":  "AC",  // AC (控制器)
	"AP":  "AP",  // AP (接入点)
	"PTR": "PTR", // 打印机
	"PRJ": "PRJ", // 投影仪

	// 历史值兼容
	"laptop":        "NB",
	"desktop":       "PC",
	"display":       "MON",
	"monitor":       "MON",
	"printer":       "PTR",
	"projector":     "PRJ",
	"server":        "SVR",
	"workstation":   "WST",
	"industrial_pc": "WST",
	"network":       "SW",
	"other":         "WST",
}

var assetNoMutex sync.Mutex

// GenerateAssetNo 生成资产编号（序号持久化到数据库，重启不重复）
// 格式: ZC-YYYY-XX-NNNNNNNN
// ZC: 资产前缀
// YYYY: 年份
// XX: 类别代码
// NNNNNNNN: 8位序号
func GenerateAssetNo(category string) string {
	assetNoMutex.Lock()
	defer assetNoMutex.Unlock()

	now := time.Now()
	year := now.Format("2006")

	// 获取类别代码
	code, ok := categoryCodeMap[category]
	if !ok {
		code = "OT"
	}

	// 使用 AppSetting 表持久化序号，key 格式: asset_no_seq_2026_SVR
	settingKey := fmt.Sprintf("asset_no_seq_%s_%s", year, code)

	var seq int64
	if model.DB != nil {
		var setting model.AppSetting
		if err := model.DB.Where("`key` = ?", settingKey).First(&setting).Error; err == nil {
			seq, _ = strconv.ParseInt(setting.Value, 10, 64)
		}
	}

	seq++

	if model.DB != nil {
		model.DB.Where("`key` = ?", settingKey).Assign(model.AppSetting{
			Key:   settingKey,
			Value: strconv.FormatInt(seq, 10),
		}).FirstOrCreate(&model.AppSetting{})
	}

	return fmt.Sprintf("ZC-%s-%s-%08d", year, code, seq)
}

// GetCategoryCode 获取类别代码
func GetCategoryCode(category string) string {
	normalized := strings.TrimSpace(category)
	if normalized == "" {
		return "OT"
	}
	if code, ok := categoryCodeMap[normalized]; ok {
		return code
	}
	lower := strings.ToLower(normalized)
	if code, ok := categoryCodeMap[lower]; ok {
		return code
	}
	upper := strings.ToUpper(normalized)
	if code, ok := categoryCodeMap[upper]; ok {
		return code
	}
	switch normalized {
	case "台式机":
		return "PC"
	case "笔记本":
		return "NB"
	case "显示器":
		return "MON"
	case "打印机":
		return "PTR"
	case "投影仪":
		return "PRJ"
	case "服务器(机架式)", "服务器":
		return "SVR"
	case "工作站":
		return "WST"
	}
	if strings.IndexFunc(upper, func(r rune) bool {
		return !(r == '_' || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z'))
	}) == -1 {
		return upper
	}
	return "OT"
}
