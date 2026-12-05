package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	csrfTokenLength = 32
	csrfHeader      = "X-CSRF-Token"
	csrfCookie      = "csrf_token"
)

// CSRF 提供 Double-Submit Cookie 模式的 CSRF 保护中间件
func CSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// 豁免路径：API Key 认证、企微回调、登录、资产领用邮件链接
		if strings.HasPrefix(path, "/open/v1/") ||
			strings.HasPrefix(path, "/wx/callback") ||
			path == "/api/login" ||
			strings.HasPrefix(path, "/asset-receive/") {
			c.Next()
			return
		}

		// 安全方法：确保 CSRF cookie 存在
		if c.Request.Method == "GET" || c.Request.Method == "HEAD" ||
			c.Request.Method == "OPTIONS" {
			ensureCSRFToken(c)
			c.Next()
			return
		}

		// 状态变更方法：验证 CSRF token
		cookieToken, err := c.Cookie(csrfCookie)
		if err != nil || cookieToken == "" {
			if abortAIChatStreamForbidden(c, "CSRF cookie is missing") {
				return
			}
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    403,
				"message": "缺少 CSRF token，请刷新页面重试",
			})
			return
		}

		headerToken := c.GetHeader(csrfHeader)
		if headerToken == "" {
			headerToken = c.PostForm("csrf_token")
		}

		if headerToken == "" || headerToken != cookieToken {
			if abortAIChatStreamForbidden(c, "CSRF token does not match") {
				return
			}
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    403,
				"message": "CSRF token 不匹配，请刷新页面重试",
			})
			return
		}

		c.Next()
	}
}

func ensureCSRFToken(c *gin.Context) {
	if _, err := c.Cookie(csrfCookie); err != nil {
		token := generateCSRFToken()
		c.SetCookie(csrfCookie, token, 86400, "/", "", false, false)
		c.Set("csrf_token", token)
	} else {
		token, _ := c.Cookie(csrfCookie)
		c.Set("csrf_token", token)
	}
}

func generateCSRFToken() string {
	b := make([]byte, csrfTokenLength)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// GetCSRFToken 从上下文中获取当前请求的 CSRF token
func GetCSRFToken(c *gin.Context) string {
	if token, err := c.Cookie(csrfCookie); err == nil {
		return token
	}
	return ""
}
