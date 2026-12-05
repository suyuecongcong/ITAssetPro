package handler

import (
	"net/http"
	"strconv"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// LicenseHandler 授权管理处理器
type LicenseHandler struct{}

// NewLicenseHandler 创建授权管理处理器
func NewLicenseHandler() *LicenseHandler {
	return &LicenseHandler{}
}

// ListPage 授权管理页面
func (h *LicenseHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	status := license.GetLicenseStatus()

	var licenses []model.License
	model.DB.Order("created_at DESC").Find(&licenses)

	c.HTML(http.StatusOK, "admin_license.html", gin.H{
		"title":    util.TitleWithSystemName("授权管理"),
		"user":     user,
		"role":     role,
		"status":   status,
		"licenses": licenses,
	})
}

// GetDeviceCode 获取设备码 API
func (h *LicenseHandler) GetDeviceCode(c *gin.Context) {
	code, err := license.GenerateDeviceCode()
	if err != nil {
		util.InternalError(c, "获取设备码失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{"device_code": code})
}

// Activate 激活授权码
func (h *LicenseHandler) Activate(c *gin.Context) {
	var req struct {
		LicenseKey string `json:"license_key" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "请输入授权码")
		return
	}

	if err := license.ActivateLicense(req.LicenseKey); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	util.SuccessWithMessage(c, "授权码激活成功", nil)
}

// Revoke 吊销授权码
func (h *LicenseHandler) Revoke(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的授权记录 ID")
		return
	}

	if err := license.RevokeLicense(id); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	util.SuccessWithMessage(c, "授权码已吊销", nil)
}

// GetStatus 获取当前授权状态 API
func (h *LicenseHandler) GetStatus(c *gin.Context) {
	status := license.GetLicenseStatus()
	util.Success(c, status)
}
