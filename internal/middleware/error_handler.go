package middleware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"ITAssetPro/internal/pkg/logger"

	"github.com/gin-gonic/gin"
)

// ErrorHandler 统一错误处理中间件 (panic recovery + 统一500响应)
func ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				logger.Error("panic recovered",
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
					"client_ip", c.ClientIP(),
					"error", err,
					"stack", string(debug.Stack()),
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"code":    500,
					"message": fmt.Sprintf("服务器内部错误: %v", err),
				})
			}
		}()
		c.Next()
	}
}
