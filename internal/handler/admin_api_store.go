package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// APIStorePage API 开放平台管理页面
func (h *AdminHandler) APIStorePage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	// 获取统计概览
	stats, _ := model.GetAPIAccessStats(time.Time{})
	// 获取所有 Key 列表
	keys, _ := model.ListAPIKeys("")
	// 获取所有 Scope 定义
	scopes := model.AllAPIScopes()
	categoryOptions := make([]model.AssetCategory, 0)
	for _, category := range model.AssetCategoryOptions() {
		if category.AssetType == "" || category.AssetType == model.AssetTypeIT {
			categoryOptions = append(categoryOptions, category)
		}
	}

	c.HTML(http.StatusOK, "admin_api_store.html", gin.H{
		"title":            util.TitleWithSystemName("API 开放平台"),
		"page_title":       "API 开放平台",
		"user":             user,
		"role":             role,
		"stats":            stats,
		"keys":             keys,
		"scopes":           scopes,
		"asset_categories": categoryOptions,
	})
}

// ListAPIKeys 获取 API Key 列表
func (h *AdminHandler) ListAPIKeys(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	keys, err := model.ListAPIKeys(keyword)
	if err != nil {
		util.InternalError(c, "查询 API Key 失败: "+err.Error())
		return
	}
	util.Success(c, keys)
}

// CreateAPIKey 创建 API Key
func (h *AdminHandler) CreateAPIKey(c *gin.Context) {
	var input struct {
		Name            string           `json:"name"`
		Description     string           `json:"description"`
		Scopes          model.StringList `json:"scopes"`
		AssetCategories model.StringList `json:"asset_categories"`
		RateLimit       int              `json:"rate_limit"`
		ExpiresAt       *time.Time       `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}

	userID, _ := c.Get("user_id")
	uid, _ := userID.(int64)

	key, plain, err := model.CreateAPIKey(input.Name, input.Description, input.Scopes, input.AssetCategories, input.RateLimit, input.ExpiresAt, uid)
	if err != nil {
		util.Error(c, 400, err.Error())
		return
	}

	util.Success(c, map[string]interface{}{
		"key":       key,
		"plain_key": plain,
		"message":   "API Key 创建成功，请立即复制保存，此 Key 仅显示一次",
	})
}

// UpdateAPIKey 更新 API Key
func (h *AdminHandler) UpdateAPIKey(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的 ID")
		return
	}

	var input struct {
		Name            string           `json:"name"`
		Description     string           `json:"description"`
		Scopes          model.StringList `json:"scopes"`
		AssetCategories model.StringList `json:"asset_categories"`
		RateLimit       int              `json:"rate_limit"`
		Enabled         bool             `json:"enabled"`
		ExpiresAt       *time.Time       `json:"expires_at"`
	}
	if operationErr := c.ShouldBindJSON(&input); operationErr != nil {
		util.Error(c, 400, "请求参数无效: "+operationErr.Error())
		return
	}

	key, err := model.UpdateAPIKey(id, input.Name, input.Description, input.Scopes, input.AssetCategories, input.RateLimit, input.Enabled, input.ExpiresAt)
	if err != nil {
		util.Error(c, 400, err.Error())
		return
	}
	util.Success(c, key)
}

// RevokeAPIKey 撤销 API Key
func (h *AdminHandler) RevokeAPIKey(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的 ID")
		return
	}
	if err := model.RevokeAPIKey(id); err != nil {
		util.Error(c, 400, err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"message": "API Key 已撤销"})
}

// RegenerateAPIKey 重新生成 API Key
func (h *AdminHandler) RegenerateAPIKey(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的 ID")
		return
	}

	key, plain, err := model.RegenerateAPIKey(id)
	if err != nil {
		util.Error(c, 400, err.Error())
		return
	}
	util.Success(c, map[string]interface{}{
		"key":       key,
		"plain_key": plain,
		"message":   "API Key 已重新生成，旧 Key 已失效",
	})
}

// ListAccessLogs 调用日志列表
func (h *AdminHandler) ListAccessLogs(c *gin.Context) {
	apiKeyID, _ := strconv.ParseInt(c.Query("api_key_id"), 10, 64)
	method := strings.TrimSpace(c.Query("method"))
	path := strings.TrimSpace(c.Query("path"))
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	logs, total, err := model.ListAPIAccessLogs(apiKeyID, method, path, startDate, endDate, page, pageSize)
	if err != nil {
		util.InternalError(c, "查询调用日志失败: "+err.Error())
		return
	}
	util.SuccessPage(c, logs, total, page, pageSize)
}

// GetAccessStats 调用统计
func (h *AdminHandler) GetAccessStats(c *gin.Context) {
	now := time.Now()
	stats, _ := model.GetAPIAccessStats(now)
	byKeys, _ := model.GetAPIAccessStatsByKeys(now.Add(-7 * 24 * time.Hour))
	byEndpoints, _ := model.GetAPIAccessStatsByEndpoints(now.Add(-7 * 24 * time.Hour))
	daily, _ := model.GetAPIAccessDailyTrend(7)

	util.Success(c, map[string]interface{}{
		"overview":     stats,
		"by_keys":      byKeys,
		"by_endpoints": byEndpoints,
		"daily_trend":  daily,
	})
}

// TestAPICall 在线测试 API 调用
func (h *AdminHandler) TestAPICall(c *gin.Context) {
	var input struct {
		KeyID  string            `json:"key_id"`
		Method string            `json:"method"`
		Path   string            `json:"path"`
		Params map[string]string `json:"params"`
		Body   interface{}       `json:"body"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效")
		return
	}

	// 解析 KeyID（字符串避免 JS 大数精度丢失）
	keyID, err := strconv.ParseInt(input.KeyID, 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的 Key ID")
		return
	}

	// 查找 Key
	apiKey, err := model.GetAPIKeyByID(keyID)
	if err != nil {
		util.Error(c, 404, "API Key 不存在")
		return
	}

	// 构建测试结果（模拟调用，实际从本系统内部获取数据）
	result := map[string]interface{}{
		"key_name":         apiKey.Name,
		"key_prefix":       apiKey.KeyPrefix,
		"method":           strings.ToUpper(input.Method),
		"path":             input.Path,
		"params":           input.Params,
		"scopes":           apiKey.Scopes,
		"asset_categories": apiKey.AssetCategories,
		"rate_limit":       apiKey.RateLimit,
		"test_url":         "/open/v1" + input.Path,
	}

	// 将 params 转为 query string 说明
	if len(input.Params) > 0 {
		result["note"] = "请使用 curl 或 HTTP 客户端调用上述 URL，携带 X-API-Key 头"
	}

	bodyJSON, _ := json.Marshal(map[string]interface{}{
		"message": "测试请求已生成，请复制以下命令进行测试",
		"curl":    buildCurlCommand(apiKey, input.Method, input.Path, input.Params),
		"result":  result,
	})
	util.Success(c, json.RawMessage(bodyJSON))
}

// buildCurlCommand 构建 curl 测试命令
func buildCurlCommand(apiKey *model.APIKey, method, path string, params map[string]string) string {
	baseURL := "http://localhost:8888"
	url := baseURL + "/open/v1" + path

	// 添加 query 参数
	if len(params) > 0 && strings.ToUpper(method) == "GET" {
		parts := make([]string, 0)
		for k, v := range params {
			parts = append(parts, k+"="+v)
		}
		url += "?" + strings.Join(parts, "&")
	}

	cmd := "curl"
	upperMethod := strings.ToUpper(method)
	if upperMethod != "GET" {
		cmd += " -X " + upperMethod
	}
	cmd += " -H 'X-API-Key: <your-api-key>'"
	if upperMethod != "GET" {
		cmd += " -H 'Content-Type: application/json'"
		cmd += " -d '{...}'"
	}
	cmd += " '" + url + "'"
	return cmd
}
