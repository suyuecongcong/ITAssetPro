package handler

import (
	"strconv"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// ListToolDefinitions returns tool definitions.
func (h *AdminHandler) ListToolDefinitions(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	items, err := model.LoadToolDefinitions(keyword)
	if err != nil {
		util.InternalError(c, "加载工具失败: "+err.Error())
		return
	}
	util.Success(c, items)
}

// UpsertToolDefinition creates or updates tool definition.
func (h *AdminHandler) UpsertToolDefinition(c *gin.Context) {
	var req model.ToolDefinition
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.ID == 0 {
		if paramID, err := util.ParseIDParam(c, "id"); err == nil && paramID > 0 {
			req.ID = paramID
		}
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.Endpoint) == "" || strings.TrimSpace(req.Method) == "" {
		util.BadRequest(c, "名称、标题、接口、方法不能为空")
		return
	}
	result, err := model.UpsertToolDefinition(req)
	if err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}
	if _, err := service.SyncSingleToolDefinition(c.Request.Context(), result); err != nil {
		util.InternalError(c, "同步失败: "+err.Error())
		return
	}
	util.Success(c, result)
}

// DeleteToolDefinition preserves the logical record and disables all execution paths.
func (h *AdminHandler) DeleteToolDefinition(c *gin.Context) {
	id, err := util.ParseIDParam(c, "id")
	if err != nil || id == 0 {
		util.BadRequest(c, "参数错误")
		return
	}
	result := model.DB.Model(&model.ToolDefinition{}).Where("id = ?", id).
		Updates(map[string]any{"enabled": false, "ai_enabled": false})
	if result.Error != nil {
		util.InternalError(c, "停用失败: "+result.Error.Error())
		return
	}
	if result.RowsAffected != 1 {
		util.NotFound(c, "工具不存在")
		return
	}
	util.SuccessWithMessage(c, "工具已停用", gin.H{
		"id": strconv.FormatInt(id, 10), "action": "disabled", "enabled": false, "ai_enabled": false,
	})
}

// RefreshToolDefinitions triggers re-sync of tool definitions to vector DB.
func (h *AdminHandler) RefreshToolDefinitions(c *gin.Context) {
	count, err := service.RefreshToolDefinitionEmbeddings(c.Request.Context())
	if err != nil {
		util.InternalError(c, "刷新失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "刷新完成", gin.H{"count": count})
}
