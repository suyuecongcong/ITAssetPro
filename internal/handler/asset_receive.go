package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *AssetHandler) ReceiveConfirmPage(c *gin.Context) {
	assetNo := strings.TrimSpace(c.Param("assetNo"))
	eventID := strings.TrimSpace(c.Param("eventId"))
	if assetNo == "" || eventID == "" {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接参数不完整"})
		return
	}

	var ev model.AssetReceiveEvent
	now := time.Now()
	if err := model.DB.Where("event_id = ? AND used_at IS NULL AND expires_at > ?", eventID, now).First(&ev).Error; err != nil {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接不存在或已过期"})
		return
	}

	var asset model.ITAsset
	baseQuery := model.DB.Preload("PendingUser").Preload("PendingDepartment")
	if err := loadAssetByIdentifier(assetNo, baseQuery, &asset); err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{"title": "资产不存在", "message": "未找到指定资产"})
		return
	}
	if ev.AssetID != asset.ID {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接与资产不匹配"})
		return
	}
	if asset.Status != model.ITAssetStatusPendingAccept || asset.PendingUserID == nil {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "无需确认", "message": "该资产当前无需领用确认"})
		return
	}
	if *asset.PendingUserID != ev.TargetUserID {
		c.HTML(http.StatusForbidden, "error.html", gin.H{"title": "无权限", "message": "该确认链接不属于当前领用人"})
		return
	}

	assetNoEscaped := url.PathEscape(strings.TrimSpace(asset.AssetNo))
	eventEscaped := url.PathEscape(eventID)
	confirmURL := "/asset-receive/" + assetNoEscaped + "/" + eventEscaped + "/confirm"
	cancelURL := "/asset-receive/" + assetNoEscaped + "/" + eventEscaped + "/cancel"

	c.HTML(http.StatusOK, "assets_receive_confirm.html", gin.H{
		"title":       "资产领用确认",
		"asset":       asset,
		"event_id":    eventID,
		"expires_at":  ev.ExpiresAt.Format("2006-01-02 15:04"),
		"confirm_url": confirmURL,
		"cancel_url":  cancelURL,
	})
}

// syncAssetReceiveWorkflow 将资产领用确认/取消动作同步到资产领用工作流，避免待办残留
func syncAssetReceiveWorkflow(assetID int64, operatorID int64, action string) (string, error) {
	if assetID == 0 {
		return "", nil
	}

	var workflow model.WorkflowInstance
	err := model.DB.
		Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeAssetReceive, assetID, model.WorkflowStatusPending).
		Order("updated_at DESC").
		First(&workflow).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", fmt.Errorf("load workflow failed: %w", err)
	}

	now := time.Now()
	stepAction := model.StepActionApprove
	comment := "用户网页确认领用"
	status := model.WorkflowStatusCompleted
	if action != "confirm" {
		stepAction = model.StepActionReject
		comment = "用户网页取消领用"
		status = model.WorkflowStatusRejected
	}
	role := strings.TrimSpace(workflow.CurrentRole)
	if role == "" {
		role = workflow.GetCurrentStepRole()
	}

	step := model.WorkflowStep{
		ID:         util.GenerateID(),
		InstanceID: workflow.ID,
		StepNo:     workflow.CurrentStep,
		Role:       role,
		HandlerID:  &operatorID,
		Action:     stepAction,
		Comment:    comment,
		HandledAt:  &now,
	}
	if err := model.DB.Create(&step).Error; err != nil {
		return "", fmt.Errorf("create workflow step failed: %w", err)
	}

	workflow.Status = status
	workflow.CurrentRole = ""
	workflow.CurrentStep = workflow.TotalSteps
	if err := model.DB.Save(&workflow).Error; err != nil {
		return "", fmt.Errorf("update workflow status failed: %w", err)
	}

	return workflow.ID, nil
}

func (h *AssetHandler) ReceiveConfirm(c *gin.Context) {
	h.handleReceiveAction(c, "confirm")
}

func (h *AssetHandler) ReceiveCancel(c *gin.Context) {
	h.handleReceiveAction(c, "cancel")
}

// BatchReceivePage 返回批量领用确认页面
func (h *AssetHandler) BatchReceivePage(c *gin.Context) {
	eventID := strings.TrimSpace(c.Param("eventId"))
	if eventID == "" {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接参数不完整"})
		return
	}

	var ev model.AssetReceiveBatchEvent
	now := time.Now()
	if err := model.DB.Where("event_id = ? AND used_at IS NULL AND expires_at > ?", eventID, now).First(&ev).Error; err != nil {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接不存在或已过期"})
		return
	}

	var assetIDs []int64
	_ = json.Unmarshal([]byte(ev.AssetIDs), &assetIDs)

	var assets []model.ITAsset
	if len(assetIDs) > 0 {
		model.DB.
			Where("id IN ?", assetIDs).
			Preload("PendingUser").Preload("PendingDepartment").
			Preload("ResponsibleUser").Preload("ResponsibleDepartment").
			Find(&assets)
	}

	categoryLabelMap := make(map[string]string)
	for _, cat := range model.AssetCategoryOptions() {
		v := strings.TrimSpace(cat.Value)
		l := strings.TrimSpace(cat.Label)
		if v != "" && l != "" {
			categoryLabelMap[v] = l
		}
	}

	// 将ID转换为字符串，避免前端大整数精度丢失
	type AssetWithStringID struct {
		model.ITAsset
		IDStr         string `json:"id_str"`
		CategoryLabel string `json:"category_label"`
	}
	respAssets := make([]AssetWithStringID, len(assets))
	for i, a := range assets {
		label := categoryLabelMap[a.Category]
		if label == "" {
			label = a.GetCategoryName()
		}
		respAssets[i] = AssetWithStringID{ITAsset: a, IDStr: fmt.Sprintf("%d", a.ID), CategoryLabel: label}
	}

	data, _ := json.Marshal(gin.H{
		"event_id":   ev.EventID,
		"expires_at": ev.ExpiresAt.Format("2006-01-02 15:04"),
		"assets":     respAssets,
	})

	c.HTML(http.StatusOK, "assets_receive_batch.html", gin.H{
		"event_id":    ev.EventID,
		"expires_at":  ev.ExpiresAt.Format("2006-01-02 15:04"),
		"data_json":   template.JS(data),
		"assets":      respAssets,
		"asset_count": len(respAssets),
	})
}

type batchReceiveRequest struct {
	AssetIDs []util.FlexInt64 `json:"asset_ids"`
}

func (h *AssetHandler) BatchReceiveConfirm(c *gin.Context) {
	h.handleBatchReceiveAction(c, "confirm")
}

func (h *AssetHandler) BatchReceiveCancel(c *gin.Context) {
	h.handleBatchReceiveAction(c, "cancel")
}

func (h *AssetHandler) handleBatchReceiveAction(c *gin.Context, action string) {
	eventID := strings.TrimSpace(c.Param("eventId"))
	if eventID == "" {
		util.BadRequest(c, "链接参数不完整")
		return
	}

	var req batchReceiveRequest
	_ = c.ShouldBindJSON(&req)

	convertIDs := func(list []util.FlexInt64) []int64 {
		out := make([]int64, 0, len(list))
		for _, v := range list {
			if v.Int64() != 0 {
				out = append(out, v.Int64())
			}
		}
		return out
	}

	selectedIDs := convertIDs(req.AssetIDs)
	if len(selectedIDs) == 0 {
		util.BadRequest(c, "请至少勾选一台资产")
		return
	}

	now := time.Now()
	tx := model.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			logger.Error("BatchReceiveConfirm panic recovered", "error", r)
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{"title": "操作失败", "message": "处理过程中发生错误，请重试"})
		}
	}()

	var ev model.AssetReceiveBatchEvent
	if err := tx.Where("event_id = ? AND used_at IS NULL AND expires_at > ?", eventID, now).First(&ev).Error; err != nil {
		tx.Rollback()
		util.BadRequest(c, "链接不存在或已过期")
		return
	}

	var assetIDs []int64
	_ = json.Unmarshal([]byte(ev.AssetIDs), &assetIDs)
	allowed := map[int64]struct{}{}
	for _, id := range assetIDs {
		allowed[id] = struct{}{}
	}
	// filter target list（仅处理勾选且属于本事件的资产）
	targetIDs := []int64{}
	for _, id := range selectedIDs {
		if _, ok := allowed[id]; ok {
			targetIDs = append(targetIDs, id)
		}
	}
	if len(targetIDs) == 0 {
		tx.Rollback()
		util.BadRequest(c, "未选择可处理的资产")
		return
	}

	successIDs := []int64{}
	failed := []gin.H{}
	for _, aid := range targetIDs {
		var asset model.ITAsset
		if err := tx.First(&asset, aid).Error; err != nil {
			failed = append(failed, gin.H{"asset_id": aid, "reason": "资产不存在"})
			continue
		}
		if asset.Status != model.ITAssetStatusPendingAccept || asset.PendingUserID == nil || *asset.PendingUserID != ev.TargetUserID {
			failed = append(failed, gin.H{"asset_id": aid, "reason": "状态已变更，无法处理"})
			continue
		}

		fromUserID := asset.ResponsibleUserID
		fromDeptID := asset.ResponsibleDepartmentID
		operatorID := ev.TargetUserID

		if action == "confirm" {
			asset.ResponsibleUserID = asset.PendingUserID
			asset.ResponsibleDepartmentID = asset.PendingDepartmentID
			asset.Location = asset.PendingLocation
			asset.PendingUserID = nil
			asset.PendingDepartmentID = nil
			asset.PendingLocation = ""
			asset.Status = model.ITAssetStatusInUse
			if err := tx.Save(&asset).Error; err != nil {
				failed = append(failed, gin.H{"asset_id": aid, "reason": err.Error()})
				continue
			}
			flow := model.ITAssetFlow{
				ID:         util.GenerateID(),
				AssetID:    asset.ID,
				FlowType:   model.ITFlowTypeOutbound,
				FromUserID: fromUserID,
				ToUserID:   asset.ResponsibleUserID,
				FromDeptID: fromDeptID,
				ToDeptID:   asset.ResponsibleDepartmentID,
				OperatorID: operatorID,
				Reason:     "批量确认领用",
			}
			tx.Create(&flow)
			syncAssetReceiveWorkflowWithTx(tx, asset.ID, operatorID, action)
			successIDs = append(successIDs, aid)
		} else {
			asset.PendingUserID = nil
			asset.PendingDepartmentID = nil
			asset.PendingLocation = ""
			asset.Status = model.ITAssetStatusIdle
			if err := tx.Save(&asset).Error; err != nil {
				failed = append(failed, gin.H{"asset_id": aid, "reason": err.Error()})
				continue
			}
			flow := model.ITAssetFlow{
				ID:         util.GenerateID(),
				AssetID:    asset.ID,
				FlowType:   model.ITFlowTypeOutbound,
				FromUserID: fromUserID,
				FromDeptID: fromDeptID,
				OperatorID: operatorID,
				Reason:     "批量拒绝领用",
			}
			tx.Create(&flow)
			syncAssetReceiveWorkflowWithTx(tx, asset.ID, operatorID, action)
			successIDs = append(successIDs, aid)
		}
	}

	// 更新事件状态
	if len(successIDs) > 0 {
		update := map[string]interface{}{
			"action":     action,
			"used_at":    &now,
			"remote_ip":  c.ClientIP(),
			"user_agent": c.GetHeader("User-Agent"),
		}
		tx.Model(&model.AssetReceiveBatchEvent{}).Where("event_id = ? AND used_at IS NULL", ev.EventID).Updates(update)
	}

	if err := tx.Commit().Error; err != nil {
		util.InternalError(c, "提交失败: "+err.Error())
		return
	}

	util.Success(c, gin.H{
		"action":      action,
		"success_ids": successIDs,
		"failed":      failed,
	})
}

// syncAssetReceiveWorkflowWithTx 标记资产领用工作流已处理（批量场景）
func syncAssetReceiveWorkflowWithTx(db *gorm.DB, assetID int64, operatorID int64, action string) {
	if db == nil {
		db = model.DB
	}
	if assetID == 0 {
		return
	}

	var workflow model.WorkflowInstance
	err := db.Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeAssetReceive, assetID, model.WorkflowStatusPending).
		Order("updated_at DESC").
		First(&workflow).Error
	if err != nil {
		return
	}

	now := time.Now()
	stepAction := model.StepActionApprove
	comment := "批量确认领用"
	status := model.WorkflowStatusCompleted
	if action != "confirm" {
		stepAction = model.StepActionReject
		comment = "批量拒绝领用"
		status = model.WorkflowStatusRejected
	}
	role := strings.TrimSpace(workflow.CurrentRole)
	if role == "" {
		role = workflow.GetCurrentStepRole()
	}

	step := model.WorkflowStep{
		ID:         util.GenerateID(),
		InstanceID: workflow.ID,
		StepNo:     workflow.CurrentStep,
		Role:       role,
		HandlerID:  &operatorID,
		Action:     stepAction,
		Comment:    comment,
		HandledAt:  &now,
	}
	if err := db.Create(&step).Error; err != nil {
		return
	}

	workflow.Status = status
	workflow.CurrentRole = ""
	workflow.CurrentStep = workflow.TotalSteps
	_ = db.Save(&workflow).Error
}

func (h *AssetHandler) handleReceiveAction(c *gin.Context, action string) {
	assetNo := strings.TrimSpace(c.Param("assetNo"))
	eventID := strings.TrimSpace(c.Param("eventId"))
	if assetNo == "" || eventID == "" {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接参数不完整"})
		return
	}
	if action != "confirm" && action != "cancel" {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "无效操作", "message": "无效操作"})
		return
	}

	now := time.Now()
	tx := model.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			logger.Error("ReceiveConfirm panic recovered", "error", r)
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{"title": "操作失败", "message": "处理过程中发生错误，请重试"})
		}
	}()

	var ev model.AssetReceiveEvent
	if err := tx.Where("event_id = ? AND used_at IS NULL AND expires_at > ?", eventID, now).First(&ev).Error; err != nil {
		tx.Rollback()
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接不存在或已过期"})
		return
	}

	var asset model.ITAsset
	if err := tx.First(&asset, ev.AssetID).Error; err != nil {
		tx.Rollback()
		c.HTML(http.StatusNotFound, "error.html", gin.H{"title": "资产不存在", "message": "未找到指定资产"})
		return
	}
	if strings.TrimSpace(asset.AssetNo) != assetNo {
		tx.Rollback()
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接与资产不匹配"})
		return
	}
	if asset.Status != model.ITAssetStatusPendingAccept || asset.PendingUserID == nil {
		tx.Rollback()
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "无需确认", "message": "该资产无需确认"})
		return
	}
	if *asset.PendingUserID != ev.TargetUserID {
		tx.Rollback()
		c.HTML(http.StatusForbidden, "error.html", gin.H{"title": "无权限", "message": "该确认链接不属于当前领用人"})
		return
	}

	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID
	operatorID := ev.TargetUserID

	if action == "confirm" {
		toUserID := *asset.PendingUserID
		asset.ResponsibleUserID = asset.PendingUserID
		asset.ResponsibleDepartmentID = asset.PendingDepartmentID
		asset.Location = asset.PendingLocation
		asset.PendingUserID = nil
		asset.PendingDepartmentID = nil
		asset.PendingLocation = ""
		asset.Status = model.ITAssetStatusInUse
		if err := tx.Save(&asset).Error; err != nil {
			tx.Rollback()
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{"title": "操作失败", "message": "接受资产失败: " + err.Error()})
			return
		}
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   model.ITFlowTypeOutbound,
			FromUserID: fromUserID,
			ToUserID:   &toUserID,
			FromDeptID: fromDeptID,
			ToDeptID:   asset.ResponsibleDepartmentID,
			OperatorID: operatorID,
			Reason:     "网页确认领用",
		}
		tx.Create(&flow)
	} else {
		asset.PendingUserID = nil
		asset.PendingDepartmentID = nil
		asset.PendingLocation = ""
		asset.Status = model.ITAssetStatusIdle
		if err := tx.Save(&asset).Error; err != nil {
			tx.Rollback()
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{"title": "操作失败", "message": "取消领用失败: " + err.Error()})
			return
		}
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   model.ITFlowTypeOutbound,
			FromUserID: fromUserID,
			FromDeptID: fromDeptID,
			OperatorID: operatorID,
			Reason:     "网页取消领用",
		}
		tx.Create(&flow)
	}

	update := map[string]interface{}{
		"action":     action,
		"used_at":    &now,
		"remote_ip":  c.ClientIP(),
		"user_agent": c.GetHeader("User-Agent"),
	}
	if res := tx.Model(&model.AssetReceiveEvent{}).Where("event_id = ? AND used_at IS NULL", ev.EventID).Updates(update); res.Error != nil {
		tx.Rollback()
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"title": "操作失败", "message": "更新事件状态失败: " + res.Error.Error()})
		return
	} else if res.RowsAffected == 0 {
		tx.Rollback()
		c.HTML(http.StatusBadRequest, "error.html", gin.H{"title": "链接无效", "message": "链接已被使用"})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"title": "操作失败", "message": "提交失败: " + err.Error()})
		return
	}

	workflowID, err := syncAssetReceiveWorkflow(asset.ID, operatorID, action)
	if err != nil {
		logger.Error("asset receive: sync workflow failed (assetID=%d, action=%s):", "data", asset.ID, action, "error", err)

	}

	var operator model.User
	model.DB.Select("id", "username", "real_name", "role").First(&operator, operatorID)
	operatorName := strings.TrimSpace(operator.RealName)
	if operatorName == "" {
		operatorName = strings.TrimSpace(operator.Username)
	}
	if operatorName == "" {
		operatorName = fmt.Sprintf("%d", operatorID)
	}
	operatorRole := strings.TrimSpace(operator.Role)
	if operatorRole == "" {
		operatorRole = model.RoleEmployee
	}

	// 优先使用同步到的领用流程ID作为日志目标
	logTargetType := "asset"
	var logTargetID interface{} = asset.ID
	logTargetName := asset.AssetNo
	if strings.TrimSpace(workflowID) != "" {
		logTargetType = "workflow"
		logTargetID = workflowID
		logTargetName = fmt.Sprintf("流程#%s", workflowID)
	}

	if action == "confirm" {
		LogOperationWithDetailAs(
			c,
			operatorID,
			operatorRole,
			model.OpTypeAssetAccept,
			logTargetType,
			logTargetID,
			logTargetName,
			fmt.Sprintf("用户网页确认领用：%s，确认人：%s", asset.AssetNo, operatorName),
			gin.H{
				"action":           "confirm",
				"source":           "asset_receive_link",
				"event_id":         ev.EventID,
				"workflow_id":      workflowID,
				"asset_id":         asset.ID,
				"asset_no":         asset.AssetNo,
				"operator_id":      operatorID,
				"operator":         gin.H{"id": operator.ID, "username": operator.Username, "real_name": operator.RealName, "role": operator.Role},
				"previous_user_id": fromUserID,
				"previous_dept_id": fromDeptID,
				"new_status":       asset.Status,
				"remote_ip":        c.ClientIP(),
				"user_agent":       c.GetHeader("User-Agent"),
			},
		)
	} else {
		LogOperationWithDetailAs(
			c,
			operatorID,
			operatorRole,
			model.OpTypeAssetAccept,
			logTargetType,
			logTargetID,
			logTargetName,
			fmt.Sprintf("用户网页取消领用：%s，操作人：%s", asset.AssetNo, operatorName),
			gin.H{
				"action":           "cancel",
				"source":           "asset_receive_link",
				"event_id":         ev.EventID,
				"workflow_id":      workflowID,
				"asset_id":         asset.ID,
				"asset_no":         asset.AssetNo,
				"operator_id":      operatorID,
				"operator":         gin.H{"id": operator.ID, "username": operator.Username, "real_name": operator.RealName, "role": operator.Role},
				"previous_user_id": fromUserID,
				"previous_dept_id": fromDeptID,
				"new_status":       asset.Status,
				"remote_ip":        c.ClientIP(),
				"user_agent":       c.GetHeader("User-Agent"),
			},
		)
	}

	service.EnqueueNotify(func() {
		notifier := service.GetTodoNotifier()
		if notifier == nil {
			return
		}
		if action == "confirm" {
			notifier.NotifyAssetReceiveConfirmed(context.Background(), asset.ID, operatorID)
			return
		}
		notifier.NotifyAssetReceiveCanceled(context.Background(), asset.ID, operatorID)
	})

	redirectURL := "/assets"
	autoLoginVal, _ := model.GetSettingValue("wecom.auto_login")
	autoLoginVal = strings.TrimSpace(strings.ToLower(autoLoginVal))
	autoLogin := autoLoginVal == "1" || autoLoginVal == "true" || autoLoginVal == "yes" || autoLoginVal == "on"
	if autoLogin {
		roles := collectAvailableRoles(&operator)
		roleForToken := operatorRole
		if len(roles) > 0 {
			roleForToken = roles[0]
		}
		cfg := config.GetConfig()
		if token, err := util.GenerateToken(operator.ID, operator.Username, roleForToken, cfg.JWT.ExpireHours); err == nil {
			c.SetCookie("token", token, cfg.JWT.ExpireHours*3600, "/", "", cfg.Server.Mode == "release", true)
		}
	}
	if action == "confirm" {
		c.HTML(http.StatusOK, "assets_receive_result.html", gin.H{
			"title":        "领用成功",
			"message":      "感谢您的配合，您已经领用该资产，请妥善保管此资产。",
			"asset":        asset,
			"event_id":     ev.EventID,
			"redirect_url": redirectURL,
		})
		return
	}
	// cancel
	c.HTML(http.StatusOK, "assets_receive_result.html", gin.H{
		"title":        "已拒绝领用",
		"message":      "感谢您的配合，您已经拒绝领用该资产，如果误触取消，请与管理员联系。",
		"asset":        asset,
		"event_id":     ev.EventID,
		"redirect_url": redirectURL,
	})
}
