package handler

import (
	"net/http"
	"strings"

	"ITAssetPro/internal/pkg/logger"

	"github.com/gin-gonic/gin"

	"ITAssetPro/internal/util"
)

// GetWeComJSConfig 返回企业微信 JS-SDK 配置签名（供 wx.config 使用）
// 请求参数：url（当前页面完整 URL，不含 hash）
func GetWeComJSConfig(c *gin.Context) {
	client, err := util.GetDefaultWeChatClient()
	if err != nil || client == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未配置企业微信参数"})
		return
	}
	url := strings.TrimSpace(c.Query("url"))
	if url == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 url 参数"})
		return
	}
	cfg, err := client.BuildJSConfig(url)
	if err != nil {
		logger.Error("GetWeComJSConfig: build jsconfig failed", "url", url, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "生成签名失败",
			"detail": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": cfg})
}
