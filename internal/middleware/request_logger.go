package middleware

import (
	"fmt"
	"time"

	"ITAssetPro/internal/pkg/logger"

	"github.com/gin-gonic/gin"
)

// RequestIDHeader 请求 ID 头
const RequestIDHeader = "X-Request-ID"

// RequestLogger 结构化请求日志中间件
// 记录 method/path/status/latency/client_ip，并注入 request_id
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery
		method := c.Request.Method

		// 生成或复用 request_id
		requestID := c.GetHeader(RequestIDHeader)
		if requestID == "" {
			requestID = generateRequestID()
			c.Header(RequestIDHeader, requestID)
		}

		// 将带 request_id 的 logger 注入 context
		reqLogger := logger.With("request_id", requestID)
		ctx := logger.WithContext(c.Request.Context(), reqLogger)
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		fullPath := path
		if query != "" {
			fullPath = path + "?" + query
		}

		// 根据状态码选择日志级别
		logFn := logger.Info
		if status >= 500 {
			logFn = logger.Error
		} else if status >= 400 {
			logFn = logger.Warn
		}

		logFn("request completed",
			"request_id", requestID,
			"method", method,
			"path", fullPath,
			"status", status,
			"latency", latency.String(),
			"client_ip", c.ClientIP(),
		)
	}
}

// generateRequestID 生成简单的请求 ID
func generateRequestID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
