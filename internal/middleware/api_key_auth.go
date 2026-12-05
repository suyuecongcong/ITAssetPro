package middleware

import (
	"bytes"
	"io"
	"log"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// APIKeyAuth API Key 认证中间件
func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		// 1. 提取 API Key
		key := extractAPIKey(c)
		if key == "" {
			util.Error(c, 401, "缺少 API Key，请在 X-API-Key 头或 Authorization: Bearer 中提供")
			c.Abort()
			return
		}

		// 2. 校验格式
		if !strings.HasPrefix(key, "itap_") || len(key) < 37 {
			util.Error(c, 401, "无效的 API Key 格式")
			c.Abort()
			return
		}

		// 3. 查询数据库
		apiKey, err := model.GetAPIKeyByHash(key)
		if err != nil {
			util.Error(c, 401, "无效或已过期的 API Key")
			c.Abort()
			return
		}

		// 4. 注入上下文
		c.Set("api_key_id", apiKey.ID)
		c.Set("api_key_name", apiKey.Name)
		c.Set("api_key_scopes", apiKey.Scopes)
		c.Set("api_key_asset_categories", apiKey.AssetCategories)
		c.Set("api_key_rate_limit", apiKey.RateLimit)

		// 5. 读取请求体（用于日志记录）
		var requestBody string
		if c.Request.Body != nil && (c.Request.Method == "POST" || c.Request.Method == "PUT" || c.Request.Method == "PATCH") {
			bodyBytes, _ := io.ReadAll(c.Request.Body)
			requestBody = string(bodyBytes)
			// 恢复请求体供后续 handler 使用
			c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		}

		// 6. 执行限流检查
		rateLimit := apiKey.RateLimit
		if rateLimit <= 0 {
			rateLimit = 60
		}
		if !GlobalAPIRateLimiter.Allow(apiKey.ID, rateLimit) {
			util.Error(c, 429, "API 请求频率超限，请稍后再试")
			c.Abort()

			// 记录 429 日志
			go logAPIAccess(apiKey, c, 429, 0, requestBody, time.Since(start), "rate limit exceeded")
			return
		}

		c.Next()

		// 7. 记录调用日志 + 更新最后使用时间
		latency := time.Since(start)
		statusCode := c.Writer.Status()
		errMsg := ""
		if statusCode >= 400 {
			errMsg = "请求处理失败"
		}
		go logAPIAccess(apiKey, c, statusCode, int(latency.Milliseconds()), requestBody, latency, errMsg)
		go apiKey.UpdateLastUsedAt()
	}
}

// RequireScope 检查 API Key 是否拥有指定 scope
func RequireScope(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		scopesVal, exists := c.Get("api_key_scopes")
		if !exists {
			util.Error(c, 403, "权限不足: 缺少 API Key 上下文")
			c.Abort()
			return
		}

		scopes, ok := scopesVal.(model.StringList)
		if !ok {
			util.Error(c, 403, "权限不足: 无效的 Scope 数据")
			c.Abort()
			return
		}

		allowed := false
		for _, s := range scopes {
			if s == model.ScopeAll || s == scope {
				allowed = true
				break
			}
		}

		if !allowed {
			util.Error(c, 403, "权限不足: 需要 "+scope+" 权限")
			c.Abort()
			return
		}
		c.Next()
	}
}

// extractAPIKey 从请求中提取 API Key
func extractAPIKey(c *gin.Context) string {
	// 优先 X-API-Key 头
	if key := strings.TrimSpace(c.GetHeader("X-API-Key")); key != "" {
		return key
	}
	// 备选 Authorization: Bearer itap_xxx
	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if strings.HasPrefix(token, "itap_") {
			return token
		}
	}
	return ""
}

// logAPIAccess 异步记录 API 调用日志
func logAPIAccess(apiKey *model.APIKey, c *gin.Context, statusCode, latencyMs int, requestBody string, latency time.Duration, errMsg string) {
	entry := &model.APIAccessLog{
		APIKeyID:     apiKey.ID,
		APIKeyPrefix: apiKey.KeyPrefix,
		APIKeyName:   apiKey.Name,
		Method:       c.Request.Method,
		Path:         c.Request.URL.Path,
		StatusCode:   statusCode,
		LatencyMs:    latencyMs,
		RequestBody:  truncate(requestBody, 4096),
		ErrorMessage: truncate(errMsg, 500),
		ClientIP:     c.ClientIP(),
		UserAgent:    truncate(c.Request.UserAgent(), 500),
	}
	if err := model.CreateAPIAccessLog(entry); err != nil {
		log.Printf("Failed to persist API access log: %v", err)
	}
}

// GetAPIKeyID 从上下文获取 API Key ID
func GetAPIKeyID(c *gin.Context) int64 {
	if v, ok := c.Get("api_key_id"); ok {
		if id, ok := v.(int64); ok {
			return id
		}
	}
	return 0
}

// GetAPIKeyScopes 从上下文获取 API Key Scopes
func GetAPIKeyScopes(c *gin.Context) model.StringList {
	if v, ok := c.Get("api_key_scopes"); ok {
		if scopes, ok := v.(model.StringList); ok {
			return scopes
		}
	}
	return model.StringList{}
}

// GetAPIKeyAssetCategories returns the asset category allowlist for the current API key.
func GetAPIKeyAssetCategories(c *gin.Context) model.StringList {
	if v, ok := c.Get("api_key_asset_categories"); ok {
		if categories, ok := v.(model.StringList); ok {
			return categories
		}
	}
	return nil
}

// GetAPIKeyRateLimit 从上下文获取限流配置
func GetAPIKeyRateLimit(c *gin.Context) int {
	if v, ok := c.Get("api_key_rate_limit"); ok {
		if r, ok := v.(int); ok && r > 0 {
			return r
		}
	}
	return 60
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
