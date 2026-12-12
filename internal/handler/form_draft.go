package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// FormDraftRequest 草稿保存请求
type FormDraftRequest struct {
	BusinessType string          `json:"business_type"`
	Title        string          `json:"title"`
	Payload      json.RawMessage `json:"payload"`
}

// 允许暂存的业务类型（入库/采购类单据）
var formDraftAllowedBusinessTypes = map[string]struct{}{
	model.BusinessTypePurchaseEntry:          {},
	model.BusinessTypePurchaseEntryGeneral:   {},
	model.BusinessTypePurchaseEntryLowValue:  {},
	model.BusinessTypeAdminInbound:           {},
	model.BusinessTypeAdminInboundLowValue:   {},
	model.BusinessTypeAdminConsumableInbound: {},
	model.BusinessTypeIntangibleInbound:      {},
}

func normalizeFormDraftBusinessType(raw string) (string, bool) {
	bt := strings.TrimSpace(raw)
	_, ok := formDraftAllowedBusinessTypes[bt]
	return bt, ok
}

func formDraftPayloadSummary(payload json.RawMessage) string {
	var obj map[string]interface{}
	if err := json.Unmarshal(payload, &obj); err != nil {
		return ""
	}
	// 行政入库等单资产表单
	if name, ok := obj["name"].(string); ok && strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	// 采购入库资产清单
	if list, ok := obj["asset_list"].([]interface{}); ok {
		names := make([]string, 0, len(list))
		for _, item := range list {
			if m, ok := item.(map[string]interface{}); ok {
				if name, ok := m["name"].(string); ok && strings.TrimSpace(name) != "" {
					names = append(names, strings.TrimSpace(name))
				}
			}
		}
		if len(names) > 0 {
			if len(names) > 2 {
				return fmt.Sprintf("%s 等%d项", strings.Join(names[:2], "、"), len(names))
			}
			return strings.Join(names, "、")
		}
	}
	return ""
}

// ListFormDrafts 我的草稿列表
func (h *WorkflowHandler) ListFormDrafts(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	query := model.DB.Model(&model.FormDraft{}).Where("initiator_id = ?", userID)
	if bt, ok := normalizeFormDraftBusinessType(c.Query("business_type")); ok {
		query = query.Where("business_type = ?", bt)
	}
	var drafts []model.FormDraft
	if err := query.Order("updated_at DESC").Limit(100).Find(&drafts).Error; err != nil {
		util.InternalError(c, "读取草稿失败: "+err.Error())
		return
	}
	util.Success(c, drafts)
}

// SaveFormDraft 保存（新建）草稿
func (h *WorkflowHandler) SaveFormDraft(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	var req FormDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	bt, ok := normalizeFormDraftBusinessType(req.BusinessType)
	if !ok {
		util.BadRequest(c, "不支持暂存的单据类型")
		return
	}
	if len(req.Payload) == 0 || string(req.Payload) == "null" {
		util.BadRequest(c, "草稿内容不能为空")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = formDraftPayloadSummary(req.Payload)
	}
	if title == "" {
		title = "未命名单据"
	}
	draft := model.FormDraft{
		DraftNo:      fmt.Sprintf("CG-%d", util.GenerateID()),
		BusinessType: bt,
		InitiatorID:  userID,
		Title:        title,
		Payload:      string(req.Payload),
	}
	if err := model.DB.Create(&draft).Error; err != nil {
		util.InternalError(c, "保存草稿失败: "+err.Error())
		return
	}
	LogOperation(c, model.OpTypeWorkflowCreate, "form_draft", draft.DraftNo, title, fmt.Sprintf("暂存草稿（%s）：%s", bt, title))
	util.SuccessWithMessage(c, "草稿已保存", draft)
}

// UpdateFormDraft 更新已有草稿
func (h *WorkflowHandler) UpdateFormDraft(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	draftID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || draftID <= 0 {
		util.BadRequest(c, "无效的草稿ID")
		return
	}
	var draft model.FormDraft
	if err := model.DB.First(&draft, draftID).Error; err != nil {
		util.NotFound(c, "草稿不存在")
		return
	}
	if draft.InitiatorID != userID {
		util.Forbidden(c, "只能修改本人的草稿")
		return
	}
	var req FormDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if len(req.Payload) > 0 && string(req.Payload) != "null" {
		draft.Payload = string(req.Payload)
	}
	if title := strings.TrimSpace(req.Title); title != "" {
		draft.Title = title
	} else if summary := formDraftPayloadSummary(req.Payload); summary != "" {
		draft.Title = summary
	}
	if err := model.DB.Save(&draft).Error; err != nil {
		util.InternalError(c, "更新草稿失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "草稿已更新", draft)
}

// DeleteFormDraft 删除草稿
func (h *WorkflowHandler) DeleteFormDraft(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	draftID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || draftID <= 0 {
		util.BadRequest(c, "无效的草稿ID")
		return
	}
	var draft model.FormDraft
	if err := model.DB.First(&draft, draftID).Error; err != nil {
		util.NotFound(c, "草稿不存在")
		return
	}
	if draft.InitiatorID != userID {
		util.Forbidden(c, "只能删除本人的草稿")
		return
	}
	if err := model.DB.Delete(&draft).Error; err != nil {
		util.InternalError(c, "删除草稿失败: "+err.Error())
		return
	}
	util.SuccessWithMessage(c, "草稿已删除", nil)
}
