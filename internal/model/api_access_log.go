package model

import (
	"strings"
	"time"
)

// APIAccessLog API 调用日志
type APIAccessLog struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	APIKeyID     int64     `gorm:"index;not null" json:"api_key_id"`
	APIKeyPrefix string    `gorm:"size:8" json:"api_key_prefix"`
	APIKeyName   string    `gorm:"size:100" json:"api_key_name"`
	Method       string    `gorm:"size:10;not null" json:"method"`
	Path         string    `gorm:"size:200;not null" json:"path"`
	StatusCode   int       `json:"status_code"`
	LatencyMs    int       `json:"latency_ms"`
	RequestBody  string    `gorm:"type:text" json:"request_body,omitempty"`
	ResponseCode int       `json:"response_code"`
	ErrorMessage string    `gorm:"size:500" json:"error_message,omitempty"`
	ClientIP     string    `gorm:"size:50" json:"client_ip"`
	UserAgent    string    `gorm:"size:500" json:"user_agent,omitempty"`
	CreatedAt    time.Time `gorm:"index" json:"created_at"`
}

func (APIAccessLog) TableName() string { return "api_access_logs" }

// CreateAPIAccessLog 写入调用日志
func CreateAPIAccessLog(log *APIAccessLog) error {
	if log == nil {
		return nil
	}
	// 截断请求体到 4KB
	if len(log.RequestBody) > 4096 {
		log.RequestBody = log.RequestBody[:4096] + "...(truncated)"
	}
	return DB.Create(log).Error
}

// ListAPIAccessLogs 分页查询调用日志
func ListAPIAccessLogs(apiKeyID int64, method, path, startDate, endDate string, page, pageSize int) ([]APIAccessLog, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	q := DB.Model(&APIAccessLog{})
	if apiKeyID > 0 {
		q = q.Where("api_key_id = ?", apiKeyID)
	}
	if m := strings.TrimSpace(method); m != "" {
		q = q.Where("method = ?", strings.ToUpper(m))
	}
	if p := strings.TrimSpace(path); p != "" {
		q = q.Where("path LIKE ?", "%"+p+"%")
	}
	if sd := strings.TrimSpace(startDate); sd != "" {
		if t, err := time.Parse("2006-01-02", sd); err == nil {
			q = q.Where("created_at >= ?", t)
		}
	}
	if ed := strings.TrimSpace(endDate); ed != "" {
		if t, err := time.Parse("2006-01-02", ed); err == nil {
			q = q.Where("created_at < ?", t.AddDate(0, 0, 1))
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []APIAccessLog
	if err := q.Order("created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

// APIAccessStats API 使用统计
type APIAccessStats struct {
	TotalCalls   int64 `json:"total_calls"`
	Calls24h     int64 `json:"calls_24h"`
	Calls7d      int64 `json:"calls_7d"`
	AvgLatencyMs int   `json:"avg_latency_ms"`
	ErrorCount   int64 `json:"error_count"`
	SuccessCount int64 `json:"success_count"`
}

// APIKeyStats 单个 Key 的统计
type APIKeyStats struct {
	APIKeyID     int64  `json:"api_key_id"`
	APIKeyName   string `json:"api_key_name"`
	APIKeyPrefix string `json:"api_key_prefix"`
	TotalCalls   int64  `json:"total_calls"`
	SuccessCount int64  `json:"success_count"`
	ErrorCount   int64  `json:"error_count"`
	AvgLatencyMs int    `json:"avg_latency_ms"`
}

// APIEndpointStats 单个端点的统计
type APIEndpointStats struct {
	Path         string `json:"path"`
	Method       string `json:"method"`
	TotalCalls   int64  `json:"total_calls"`
	SuccessCount int64  `json:"success_count"`
	ErrorCount   int64  `json:"error_count"`
	AvgLatencyMs int    `json:"avg_latency_ms"`
}

// GetAPIAccessStats 获取总体统计
func GetAPIAccessStats(since time.Time) (*APIAccessStats, error) {
	stats := &APIAccessStats{}
	now := time.Now()

	// 总调用量
	DB.Model(&APIAccessLog{}).Count(&stats.TotalCalls)

	// 24h 调用量
	DB.Model(&APIAccessLog{}).Where("created_at >= ?", now.Add(-24*time.Hour)).Count(&stats.Calls24h)

	// 7d 调用量
	DB.Model(&APIAccessLog{}).Where("created_at >= ?", now.Add(-7*24*time.Hour)).Count(&stats.Calls7d)

	// 成功和错误数
	DB.Model(&APIAccessLog{}).Where("status_code >= 200 AND status_code < 400").Count(&stats.SuccessCount)
	DB.Model(&APIAccessLog{}).Where("status_code >= 400").Count(&stats.ErrorCount)

	// 平均延迟
	type avgResult struct {
		Avg float64
	}
	var avg avgResult
	DB.Model(&APIAccessLog{}).Select("COALESCE(AVG(latency_ms), 0) as avg").Scan(&avg)
	stats.AvgLatencyMs = int(avg.Avg)

	return stats, nil
}

// GetAPIAccessStatsByKeys 按 Key 分组统计
func GetAPIAccessStatsByKeys(since time.Time) ([]APIKeyStats, error) {
	var results []APIKeyStats
	DB.Model(&APIAccessLog{}).
		Select("api_key_id, api_key_name, api_key_prefix, COUNT(*) as total_calls, SUM(CASE WHEN status_code >= 200 AND status_code < 400 THEN 1 ELSE 0 END) as success_count, SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END) as error_count, COALESCE(AVG(latency_ms), 0) as avg_latency_ms").
		Where("created_at >= ?", since).
		Group("api_key_id, api_key_name, api_key_prefix").
		Order("total_calls DESC").
		Find(&results)
	return results, nil
}

// GetAPIAccessStatsByEndpoints 按端点分组统计
func GetAPIAccessStatsByEndpoints(since time.Time) ([]APIEndpointStats, error) {
	var results []APIEndpointStats
	DB.Model(&APIAccessLog{}).
		Select("path, method, COUNT(*) as total_calls, SUM(CASE WHEN status_code >= 200 AND status_code < 400 THEN 1 ELSE 0 END) as success_count, SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END) as error_count, COALESCE(AVG(latency_ms), 0) as avg_latency_ms").
		Where("created_at >= ?", since).
		Group("path, method").
		Order("total_calls DESC").
		Limit(30).
		Find(&results)
	return results, nil
}

// GetAPIAccessDailyTrend 最近 N 天每日调用量
func GetAPIAccessDailyTrend(days int) ([]map[string]interface{}, error) {
	if days <= 0 {
		days = 7
	}
	type dailyRow struct {
		Date  string `json:"date"`
		Total int64  `json:"total"`
	}
	var rows []dailyRow
	since := time.Now().AddDate(0, 0, -days)
	DB.Model(&APIAccessLog{}).
		Select("DATE(created_at) as date, COUNT(*) as total").
		Where("created_at >= ?", since).
		Group("DATE(created_at)").
		Order("date ASC").
		Find(&rows)

	result := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		result = append(result, map[string]interface{}{
			"date":  r.Date,
			"total": r.Total,
		})
	}
	return result, nil
}
