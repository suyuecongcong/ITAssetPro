package handler

import (
	"errors"
	"strconv"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

type WeComSyncSettingsRequest struct {
	Enabled         bool   `json:"enabled"`
	Mode            string `json:"mode"`
	IntervalMinutes int    `json:"interval_minutes"`
	DailyTime       string `json:"daily_time"`
	DepartmentID    int    `json:"department_id"`
	IncludeChildren bool   `json:"include_children"`
	DefaultRole     string `json:"default_role"`
	DefaultStatus   string `json:"default_status"`
}

// GetWeComSyncSettings 获取自动同步设置
func (h *AdminHandler) GetWeComSyncSettings(c *gin.Context) {
	settings, err := model.LoadWeComSyncSettings()
	if err != nil {
		util.InternalError(c, "加载同步设置失败: "+err.Error())
		return
	}
	util.Success(c, settings)
}

// UpdateWeComSyncSettings 保存自动同步设置并重载调度
func (h *AdminHandler) UpdateWeComSyncSettings(c *gin.Context) {
	var req WeComSyncSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	settings := &model.WeComSyncSettings{
		Enabled:         req.Enabled,
		Mode:            req.Mode,
		IntervalMinutes: req.IntervalMinutes,
		DailyTime:       req.DailyTime,
		DepartmentID:    req.DepartmentID,
		IncludeChildren: req.IncludeChildren,
		DefaultRole:     req.DefaultRole,
		DefaultStatus:   req.DefaultStatus,
	}
	settings.Normalize()
	if settings.Mode == "interval" && settings.IntervalMinutes < 5 {
		settings.IntervalMinutes = 5
	}
	if err := model.SaveWeComSyncSettings(settings); err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}
	// 重载调度
	if sch := service.GetWeComSyncScheduler(); sch != nil {
		sch.ReloadSettings(settings)
	}
	util.SuccessWithMessage(c, "保存成功", settings)
}

// TriggerWeComSync 立即执行一次
func (h *AdminHandler) TriggerWeComSync(c *gin.Context) {
	if sch := service.GetWeComSyncScheduler(); sch != nil {
		if logEntry, err := sch.ManualRun(c.Request.Context()); err != nil {
			if errors.Is(err, service.ErrWeComSyncRunning) {
				util.SuccessWithMessage(c, "已有同步任务执行中", nil)
			} else {
				util.InternalError(c, "执行失败: "+err.Error())
			}
		} else {
			util.SuccessWithMessage(c, "已执行", logEntry)
		}
		return
	}
	settings, err := model.LoadWeComSyncSettings()
	if err != nil || settings == nil || settings.DepartmentID <= 0 {
		util.BadRequest(c, "请先保存有效的同步设置")
		return
	}
	result, err := service.SyncWeComUsersDirect(settings.DepartmentID, settings.IncludeChildren, settings.DefaultRole, settings.DefaultStatus)
	if err != nil {
		util.InternalError(c, "执行失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "已执行", result)
}

// ListWeComSyncLogs 返回最近日志
func (h *AdminHandler) ListWeComSyncLogs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "0"))
	if limit > 0 {
		// 兼容旧参数
		logs, err := model.ListWeComSyncLogs(limit)
		if err != nil {
			util.InternalError(c, "获取日志失败: "+err.Error())
			return
		}
		util.Success(c, logs)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	logs, total, err := model.ListWeComSyncLogsPaged(page, pageSize)
	if err != nil {
		util.InternalError(c, "获取日志失败: "+err.Error())
		return
	}
	util.SuccessPage(c, logs, total, page, pageSize)
}
