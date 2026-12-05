package handler

import (
	"context"
	"strconv"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// GetVectorSyncSettings 获取向量同步设置
func (h *AdminHandler) GetVectorSyncSettings(c *gin.Context) {
	settings, err := model.LoadVectorSyncSettings()
	if err != nil {
		util.InternalError(c, "加载同步设置失败: "+err.Error())
		return
	}
	util.Success(c, settings)
}

// UpdateVectorSyncSettings 保存向量同步设置并重载调度
func (h *AdminHandler) UpdateVectorSyncSettings(c *gin.Context) {
	var req model.VectorSyncSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	req.Normalize()
	if req.Mode == "interval" && req.IntervalMinutes < 5 {
		req.IntervalMinutes = 5
	}
	if err := model.SaveVectorSyncSettings(&req); err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}
	// 重载调度
	if sch := service.GetVectorSyncScheduler(); sch != nil {
		sch.ReloadSettings(context.Background(), &req)
	}
	util.SuccessWithMessage(c, "保存成功", req)
}

// TriggerVectorSync 立即执行一次向量同步
func (h *AdminHandler) TriggerVectorSync(c *gin.Context) {
	err := service.TriggerFullSyncAsync(context.Background())
	if err != nil {
		util.InternalError(c, "同步失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "同步已开始", nil)
}

// GetChromemStatus 获取向量数据库状态
func (h *AdminHandler) GetChromemStatus(c *gin.Context) {
	status := service.ChromemStatus()
	util.Success(c, status)
}

// GetVectorDiagnostics returns vector DB status with sync scheduler info.
func (h *AdminHandler) GetVectorDiagnostics(c *gin.Context) {
	status := service.ChromemStatus()
	if scheduler := service.GetVectorSyncScheduler(); scheduler != nil {
		status["sync"] = scheduler.Status()
	}
	util.Success(c, status)
}

// QueryVectorLogs 查询向量数据库中的日志
func (h *AdminHandler) QueryVectorLogs(c *gin.Context) {
	query := c.DefaultQuery("query", "")
	logs, err := service.QueryAppLogs(c.Request.Context(), query, 50)
	if err != nil {
		util.InternalError(c, "查询日志失败: "+err.Error())
		return
	}
	util.Success(c, logs)
}

// QueryVectorCollectionDocs 查询指定集合的向量数据
func (h *AdminHandler) QueryVectorCollectionDocs(c *gin.Context) {
	collection := strings.TrimSpace(c.Query("collection"))
	query := strings.TrimSpace(c.DefaultQuery("query", ""))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if collection == "" {
		util.BadRequest(c, "集合不能为空")
		return
	}
	if limit <= 0 {
		limit = 20
	}
	items, err := service.QueryCollectionDocs(c.Request.Context(), collection, query, limit)
	if err != nil {
		util.InternalError(c, "查询集合失败: "+err.Error())
		return
	}
	util.Success(c, items)
}
