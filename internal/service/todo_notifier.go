package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
)

// TodoNotifier 负责待办消息推送与定时检查。
type TodoNotifier struct {
	baseURL      string
	wechatClient *util.WeChatClient
	httpClient   *http.Client
	ticker       *time.Ticker
	stopChan     chan struct{}
}

func collectPurchaseEntryDepartmentIDsFromFormData(formData map[string]interface{}) []int64 {
	if len(formData) == 0 {
		return nil
	}
	deptSet := make(map[int64]struct{})
	addDeptID := func(v interface{}) {
		if deptID := toInt64Value(v); deptID > 0 {
			deptSet[deptID] = struct{}{}
		}
	}
	if rawDeptIDs, ok := formData["department_ids"]; ok {
		switch ids := rawDeptIDs.(type) {
		case []int64:
			for _, id := range ids {
				addDeptID(id)
			}
		case []interface{}:
			for _, id := range ids {
				addDeptID(id)
			}
		}
	}
	if deptID := toInt64Value(formData["department_id"]); deptID > 0 {
		deptSet[deptID] = struct{}{}
	}
	if rawAssetList, ok := formData["asset_list"]; ok && rawAssetList != nil {
		assetList := make([]map[string]interface{}, 0)
		switch typed := rawAssetList.(type) {
		case []interface{}:
			for _, raw := range typed {
				item, ok := raw.(map[string]interface{})
				if ok {
					assetList = append(assetList, item)
				}
			}
		default:
			if bytes, err := json.Marshal(rawAssetList); err == nil {
				_ = json.Unmarshal(bytes, &assetList)
			}
		}
		for _, item := range assetList {
			addDeptID(item["department_id"])
		}
	}
	ids := make([]int64, 0, len(deptSet))
	for id := range deptSet {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// NotifyAssetsAssignedBatch 使用批量卡片通知同一用户的多件资产分配（带批量领用事件）
func (n *TodoNotifier) NotifyAssetsAssignedBatch(ctx context.Context, assets []*model.ITAsset, batchEventID string) {
	if n == nil || len(assets) == 0 {
		return
	}
	// 按用户分组
	userAssets := make(map[int64][]*model.ITAsset)
	for _, asset := range assets {
		if asset == nil || asset.ResponsibleUserID == nil {
			continue
		}
		userAssets[*asset.ResponsibleUserID] = append(userAssets[*asset.ResponsibleUserID], asset)
	}
	for userID, assetList := range userAssets {
		if len(assetList) == 0 {
			continue
		}
		workflowID := strings.TrimSpace(batchEventID)
		if workflowID == "" {
			workflowID = fmt.Sprintf("batch-%d", userID)
		}
		var wxUser model.WxUser
		if err := model.DB.Where("user_id = ?", userID).First(&wxUser).Error; err != nil || strings.TrimSpace(wxUser.WxUserID) == "" {
			errMsg := "wechat user not bound"
			if err != nil {
				errMsg = err.Error()
			}
			n.logNotification(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, fmt.Sprintf("%d", userID), model.NotificationChannelWeChat, model.NotificationStatusFailed, errMsg)
			continue
		}
		var user model.User
		model.DB.First(&user, userID)

		urlPath := n.effectiveBaseURL() + "/asset-receive/batch/" + url.PathEscape(strings.TrimSpace(batchEventID))
		card := BuildWeComAssetsReceiveCard(assetList, batchEventID, urlPath)
		if n.wechatClient == nil {
			n.logNotification(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, wxUser.WxUserID, model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized")
			continue
		}
		if _, err := n.wechatClient.SendTemplateCard(wxUser.WxUserID, card); err != nil {
			logger.Error("todo notifier: failed to notify user  about  assets (batch)", "data", userID, len(assetList), "error", err)
			n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, wxUser.WxUserID, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		} else {
			logger.Info("todo notifier: notified user  about  assets (batch)", "data", userID, len(assetList))
			n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, wxUser.WxUserID, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
		}
	}
}

// NotifyTransferCompleted 资产转移完成后通知资产管理员和IT工程师
func (n *TodoNotifier) NotifyTransferCompleted(ctx context.Context, workflowID string) {
	if n == nil {
		return
	}
	var instance model.WorkflowInstance
	if err := model.DB.First(&instance, workflowID).Error; err != nil {
		logger.Info("todo notifier: transfer workflow not found:", "data", workflowID, "error", err)

		return
	}

	settings, err := n.loadSettings(model.TodoTriggerTransferCompleted)
	if err != nil {
		logger.Error("todo notifier: load transfer completed settings failed:", "error", err)

		return
	}
	if len(settings) == 0 {
		return
	}

	targetRoles := []string{model.RoleAssetAdmin, model.RoleITEngineer}
	notifiedWeChat := make(map[string]struct{})
	for _, setting := range settings {
		if setting == nil || !setting.Enabled {
			continue
		}
		for _, role := range targetRoles {
			local := *setting
			if !local.IncludesRole(role) {
				local.TargetRoles = append(local.TargetRoles, role)
			}
			if dispatchErr := n.dispatchWorkflowNotification(ctx, &instance, &local, model.TodoTriggerTransferCompleted, instance.GetCurrentStepRole(), role, notifiedWeChat); dispatchErr != nil {
				logger.Error("todo notifier: transfer completed dispatch failed", "workflow_id", workflowID, "role", role, "error", dispatchErr)
			}
		}
	}
}

func (n *TodoNotifier) effectiveBaseURL() string {
	if n == nil {
		return ""
	}
	// 优先使用动态配置（/admin/notifications 中设置的 server.base_url）
	if v, err := model.GetSettingValue("server.base_url"); err == nil {
		v = strings.TrimSpace(v)
		if v != "" {
			v = strings.TrimRight(v, "/")
			// 允许更新缓存，确保改了配置后能生效
			n.baseURL = v
			return v
		}
	}
	// 其次使用已缓存的 baseURL，避免频繁查询 app_settings
	if strings.TrimSpace(n.baseURL) != "" {
		return strings.TrimRight(n.baseURL, "/")
	}
	// 回退配置文件中的 base_url（或本地端口）
	if cfg := config.GetConfig(); cfg != nil {
		baseURL := strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
		baseURL = strings.TrimRight(baseURL, "/")
		n.baseURL = baseURL
		return baseURL
	}
	return ""
}

// NotifyRepairRequestCreated 通知相关角色有新的维修/扩容申请（可通过 /admin/notifications 配置）
// workflowID 用于在通知日志中记录流程号，便于后台展示。
func (n *TodoNotifier) NotifyRepairRequestCreated(ctx context.Context, repairID int64, workflowID string) {
	if n == nil {
		return
	}
	workflowID = strings.TrimSpace(workflowID)
	var repair model.ITRepairOrder
	if err := model.DB.First(&repair, repairID).Error; err != nil {
		logger.Info("todo notifier: repair not found:", "data", repairID, "error", err)

		return
	}
	var asset model.ITAsset
	if err := model.DB.First(&asset, repair.AssetID).Error; err != nil {
		logger.Info("todo notifier: asset not found for repair:", "data", repair.AssetID, repairID, "error", err)

		return
	}
	var applicant model.User
	model.DB.First(&applicant, repair.ApplicantID)

	triggerType := model.TodoTriggerRepairCreated
	if repair.RequestCategory == model.RequestCategoryUpgrade {
		triggerType = model.TodoTriggerUpgradeCreated
	}
	settings, err := n.loadSettings(triggerType)
	if err != nil {
		logger.Error("todo notifier: load settings failed:", "error", err)

		return
	}
	if len(settings) == 0 && triggerType != model.TodoTriggerImmediate {
		settings, err = n.loadSettings(model.TodoTriggerImmediate)
		if err != nil {
			logger.Error("todo notifier: load settings failed:", "error", err)

			return
		}
		triggerType = model.TodoTriggerImmediate
	}
	if len(settings) == 0 {
		id := workflowID
		if strings.TrimSpace(id) == "" {
			id = fmt.Sprintf("%d", repair.ID)
		}
		n.logNotification(0, triggerType, id, "", "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no notification settings")
		return
	}

	card := BuildWeComRepairRequestCard(&repair, &asset, &applicant, n.effectiveBaseURL()+"/workflow/pending")

	role := ""
	assigneeUserIDs := []int64{}
	if workflowID != "" {
		var instance model.WorkflowInstance
		if err := model.DB.Preload("Initiator").Where("id = ?", workflowID).First(&instance).Error; err != nil {
			logger.Info("todo notifier: repair workflow not found:", "data", workflowID, "error", err)

		} else {
			role = instance.GetCurrentStepRole()
			assigneeUserIDs = resolveWorkflowPendingUserIDs(&instance, role)
		}
	}

	for _, setting := range settings {
		if setting == nil || !setting.Enabled {
			continue
		}
		clone := *setting
		clone.TargetUserIDs = nil
		resolvedRole := strings.TrimSpace(role)
		if resolvedRole != "" && isDepartmentEscalationRole(resolvedRole) && len(assigneeUserIDs) == 0 {
			id := workflowID
			if strings.TrimSpace(id) == "" {
				id = fmt.Sprintf("%d", repair.ID)
			}
			n.logNotificationWithCard(setting.ID, triggerType, id, resolvedRole, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no department assignees resolved", card)
			continue
		}
		if resolvedRole != "" {
			clone.TargetRoles = model.StringList{resolvedRole}
		} else {
			clone.TargetRoles = model.StringList{}
		}
		if len(assigneeUserIDs) > 0 {
			clone.TargetUserIDs = assigneeUserIDs
			clone.TargetRoles = model.StringList{}
			resolvedRole = ""
		}
		logRole := resolvedRole
		if logRole == "" {
			logRole = role
		}
		wechatIDSet := map[string]struct{}{}
		recipients, err := n.resolveRecipients(&clone, resolvedRole)
		if err != nil {
			id := workflowID
			if strings.TrimSpace(id) == "" {
				id = fmt.Sprintf("%d", repair.ID)
			}
			n.logNotification(setting.ID, triggerType, id, logRole, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error())
			continue
		}
		for _, wxID := range recipients.WeChatUserIDs {
			if strings.TrimSpace(wxID) == "" {
				continue
			}
			wechatIDSet[wxID] = struct{}{}
		}

		if setting.WebhookURL != "" {
			if err := n.sendWebhook(setting.WebhookURL, card); err != nil {
				logger.Error("todo notifier: webhook repair/upgrade failed:", "error", err)

				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", repair.ID)
				}
				n.logNotification(setting.ID, triggerType, id, logRole, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error())
			} else {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", repair.ID)
				}
				n.logNotification(setting.ID, triggerType, id, logRole, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "")
			}
		}

		if len(wechatIDSet) > 0 {
			if n.wechatClient == nil {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", repair.ID)
				}
				n.logNotificationWithCard(setting.ID, triggerType, id, logRole, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
				continue
			}
			wxIDs := make([]string, 0, len(wechatIDSet))
			for id := range wechatIDSet {
				wxIDs = append(wxIDs, id)
			}
			toUser := strings.Join(wxIDs, "|")
			if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
				logger.Error("todo notifier: wechat repair/upgrade failed:", "error", err)

				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", repair.ID)
				}
				n.logNotificationWithCard(setting.ID, triggerType, id, logRole, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
			} else {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", repair.ID)
				}
				n.logNotificationWithCard(setting.ID, triggerType, id, logRole, toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
			}
		} else {
			id := workflowID
			if strings.TrimSpace(id) == "" {
				id = fmt.Sprintf("%d", repair.ID)
			}
			n.logNotificationWithCard(setting.ID, triggerType, id, logRole, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no wechat recipients resolved", card)
		}
	}
}

// NotifyInventoryTasksAssigned 通知员工盘点任务已分配
func (n *TodoNotifier) NotifyInventoryTasksAssigned(ctx context.Context, tasks []model.InventoryTask) {
	if n == nil || len(tasks) == 0 {
		return
	}
	groups := n.groupInventoryTasksByAssignee(tasks)
	if len(groups) == 0 {
		return
	}
	n.ensureInventoryGroupUsers(ctx, groups)

	settings, err := n.loadSettings(model.TodoTriggerInventoryAssigned)
	if err != nil {
		logger.Error("todo notifier: load inventory assignment settings failed:", "error", err)

		return
	}
	if len(settings) == 0 {
		settings = []*model.TodoNotificationSetting{{
			ID:          0,
			Name:        "(默认)盘点任务分配提醒",
			TriggerType: model.TodoTriggerInventoryAssigned,
			Enabled:     true,
		}}
	}

	for _, group := range groups {
		if group == nil || len(group.Tasks) == 0 || group.AssigneeID == 0 {
			continue
		}
		entityID := group.Tasks[0].ID
		card := BuildWeComInventoryAssignedCard(group.Tasks, group.Assignee, n.inventoryTasksURL(entityID, true))
		assigneeIDs := []int64{group.AssigneeID}
		primaryAssigneeID := group.AssigneeID
		if primaryAssigneeID <= 0 && len(assigneeIDs) > 0 {
			primaryAssigneeID = assigneeIDs[0]
		}
		for _, setting := range settings {
			if setting == nil || !setting.Enabled {
				continue
			}
			clone := *setting
			clone.TargetRoles = model.StringList{}
			clone.TargetUserIDs = append(model.Int64List{}, assigneeIDs...)
			n.dispatchInventoryNotification(&clone, model.TodoTriggerInventoryAssigned, fmt.Sprintf("%d", entityID), group.Assignee, primaryAssigneeID, nil, card)
		}
	}
}

func (n *TodoNotifier) groupInventoryTasksByAssignee(tasks []model.InventoryTask) []*inventoryTaskGroup {
	groups := make(map[int64]*inventoryTaskGroup)
	for _, task := range tasks {
		if task.AssigneeID == 0 {
			continue
		}
		group, exists := groups[task.AssigneeID]
		if !exists {
			group = &inventoryTaskGroup{
				AssigneeID: task.AssigneeID,
			}
			groups[task.AssigneeID] = group
		}
		if group.Assignee == nil && task.Assignee != nil {
			group.Assignee = task.Assignee
		}
		group.Tasks = append(group.Tasks, task)
	}
	result := make([]*inventoryTaskGroup, 0, len(groups))
	for _, g := range groups {
		if g != nil && len(g.Tasks) > 0 {
			sort.Slice(g.Tasks, func(i, j int) bool {
				return g.Tasks[i].DueDate.Before(g.Tasks[j].DueDate)
			})
			result = append(result, g)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].AssigneeID < result[j].AssigneeID
	})
	return result
}

func (n *TodoNotifier) ensureInventoryGroupUsers(ctx context.Context, groups []*inventoryTaskGroup) {
	missing := make([]int64, 0)
	for _, group := range groups {
		if group == nil {
			continue
		}
		if group.Assignee == nil && group.AssigneeID > 0 {
			missing = append(missing, group.AssigneeID)
		}
	}
	if len(missing) == 0 {
		return
	}
	var users []model.User
	if err := model.DB.WithContext(ctx).Where("id IN ?", missing).Find(&users).Error; err != nil {
		logger.Error("todo notifier: failed to load inventory assignees:", "error", err)

		return
	}
	userMap := make(map[int64]*model.User, len(users))
	for i := range users {
		user := users[i]
		userMap[user.ID] = &user
	}
	for _, group := range groups {
		if group == nil || group.Assignee != nil {
			continue
		}
		if u, ok := userMap[group.AssigneeID]; ok {
			group.Assignee = u
		}
	}
}

func (n *TodoNotifier) dispatchInventoryNotification(setting *model.TodoNotificationSetting, triggerType string, entityID string, assignee *model.User, assigneeID int64, roles []string, card util.TemplateCard) {
	if setting == nil || !setting.Enabled {
		return
	}
	roleLabels := make([]string, 0, len(roles)+1)
	if assigneeID > 0 {
		roleLabels = append(roleLabels, "assignee")
	}
	roleLabels = append(roleLabels, roles...)

	wechatIDSet := map[string]struct{}{}

	localSetting := *setting
	localSetting.TargetUserIDs = append(model.Int64List{}, setting.TargetUserIDs...)
	if assigneeID > 0 {
		localSetting.TargetUserIDs = append(localSetting.TargetUserIDs, assigneeID)
	}
	if rec, err := n.resolveRecipients(&localSetting, ""); err != nil {
		n.logNotification(setting.ID, triggerType, entityID, "assignee", "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error())
	} else {
		for _, wxID := range rec.WeChatUserIDs {
			wxID = strings.TrimSpace(wxID)
			if wxID == "" {
				continue
			}
			wechatIDSet[wxID] = struct{}{}
		}
	}

	for _, role := range roles {
		if strings.TrimSpace(role) == "" || !setting.IncludesRole(role) {
			continue
		}
		rec, err := n.resolveRecipients(setting, role)
		if err != nil {
			n.logNotification(setting.ID, triggerType, entityID, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error())
			continue
		}
		for _, wxID := range rec.WeChatUserIDs {
			wxID = strings.TrimSpace(wxID)
			if wxID == "" {
				continue
			}
			wechatIDSet[wxID] = struct{}{}
		}
	}

	if setting.WebhookURL != "" {
		if err := n.sendWebhook(setting.WebhookURL, card); err != nil {
			n.logNotification(setting.ID, triggerType, entityID, strings.Join(roleLabels, ","), setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error())
		} else {
			n.logNotification(setting.ID, triggerType, entityID, strings.Join(roleLabels, ","), setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "")
		}
	}

	if len(wechatIDSet) == 0 {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, strings.Join(roleLabels, ","), "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no wechat recipients resolved", card)
		return
	}
	if n.wechatClient == nil {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, strings.Join(roleLabels, ","), "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
		return
	}
	wxIDs := make([]string, 0, len(wechatIDSet))
	for wxID := range wechatIDSet {
		wxIDs = append(wxIDs, wxID)
	}
	sort.Strings(wxIDs)
	toUser := strings.Join(wxIDs, "|")
	if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, strings.Join(roleLabels, ","), toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		return
	}
	n.logNotificationWithCard(setting.ID, triggerType, entityID, strings.Join(roleLabels, ","), toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
}

func (n *TodoNotifier) inventoryTasksURL(taskID int64, autoOpen bool) string {
	params := url.Values{}
	params.Set("status", "pending")
	params.Set("tab", "inventory")
	if autoOpen {
		params.Set("open_inventory", "1")
	}
	if taskID > 0 {
		params.Set("inventory_task_id", strconv.FormatInt(taskID, 10))
	}
	return n.effectiveBaseURL() + "/workflow/pending?" + params.Encode()
}

// NotifyPurchaseEntryCompleted 采购入库流程完成后通知（可通过 /admin/notifications 配置）
func (n *TodoNotifier) NotifyPurchaseEntryCompleted(ctx context.Context, workflowID string) {
	if n == nil {
		return
	}
	var instance model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", workflowID).First(&instance).Error; err != nil {
		logger.Error("todo notifier: failed to load workflow:", "data", workflowID, "error", err)

		return
	}
	if instance.BusinessType != model.BusinessTypePurchaseEntry {
		return
	}
	settings, err := n.loadSettings(model.TodoTriggerPurchaseEntryCompleted)
	if err != nil {
		logger.Error("todo notifier: load settings failed:", "error", err)

		return
	}
	if len(settings) == 0 {
		return
	}
	card := BuildWeComPurchaseEntryCompletedCard(&instance, n.effectiveBaseURL()+"/workflow/pending")
	for _, setting := range settings {
		if setting == nil || !setting.Enabled {
			continue
		}
		roles := []string(setting.TargetRoles)
		if len(roles) == 0 {
			roles = []string{model.RoleAssetAdmin, model.RoleITEngineer}
		}
		for _, role := range roles {
			n.dispatchTemplateCard(ctx, model.TodoTriggerPurchaseEntryCompleted, instance.ID, setting, role, card)
		}
	}
}

func (n *TodoNotifier) dispatchTemplateCard(ctx context.Context, triggerType string, entityID string, setting *model.TodoNotificationSetting, role string, card util.TemplateCard) {
	if setting == nil || !setting.Enabled {
		return
	}
	recipients, err := n.resolveRecipients(setting, role)
	if err != nil {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		return
	}
	if setting.WebhookURL != "" {
		if err := n.sendWebhook(setting.WebhookURL, card); err != nil {
			n.logNotification(setting.ID, triggerType, entityID, role, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error())
		} else {
			n.logNotification(setting.ID, triggerType, entityID, role, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "")
		}
	}
	if len(recipients.WeChatUserIDs) == 0 {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no wechat recipients resolved", card)
		return
	}
	if n.wechatClient == nil {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
		return
	}
	toUser := strings.Join(recipients.WeChatUserIDs, "|")
	if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
		n.logNotificationWithCard(setting.ID, triggerType, entityID, role, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		return
	}
	n.logNotificationWithCard(setting.ID, triggerType, entityID, role, toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
}

type inventoryTaskGroup struct {
	AssigneeID int64
	Assignee   *model.User
	Tasks      []model.InventoryTask
}

var (
	defaultTodoNotifier *TodoNotifier
	notifierOnce        sync.Once
)

// InitTodoNotifier 初始化通知服务
func InitTodoNotifier(cfg *config.Config) {
	notifierOnce.Do(func() {
		client, err := util.GetDefaultWeChatClient()
		if err != nil {
			logger.Error("todo notifier: failed to get wechat client:", "error", err)

		}
		if client == nil {
			logger.Info("todo notifier: wechat client is nil, notifications will not be sent via wechat")

		} else {
			logger.Info("todo notifier: wechat client initialized successfully")

		}
		baseURL := cfg.Server.BaseURL
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
		defaultTodoNotifier = &TodoNotifier{
			baseURL:      strings.TrimRight(baseURL, "/"),
			wechatClient: client,
			httpClient:   &http.Client{Timeout: 8 * time.Second},
			stopChan:     make(chan struct{}),
		}
		logger.Info("todo notifier: initialized with baseURL=", "data", defaultTodoNotifier.baseURL)

	})
}

// GetTodoNotifier 返回默认通知服务
func GetTodoNotifier() *TodoNotifier {
	return defaultTodoNotifier
}

// StartScheduler 启动逾期待办扫描任务
func (n *TodoNotifier) StartScheduler(ctx context.Context) {
	if n == nil {
		return
	}
	if n.ticker != nil {
		return
	}
	n.ticker = time.NewTicker(time.Minute)
	go n.runScheduler(ctx)
}

// Stop 停止调度器，等待 goroutine 退出
func (n *TodoNotifier) Stop() {
	if n == nil || n.ticker == nil {
		return
	}
	n.ticker.Stop()
	close(n.stopChan)
	n.ticker = nil
}

func (n *TodoNotifier) runScheduler(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.stopChan:
			return
		case <-n.ticker.C:
			if err := n.scanOverdue(ctx); err != nil {
				logger.Error("todo notifier: overdue scan failed:", "error", err)

			}
			if err := n.scanWarrantyExpiring(ctx); err != nil {
				logger.Error("todo notifier: warranty expiring scan failed:", "error", err)

			}
		}
	}
}

func (n *TodoNotifier) scanOverdue(ctx context.Context) error {
	settings, err := n.loadSettings(model.TodoTriggerOverdue)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, setting := range settings {
		if !setting.Enabled {
			continue
		}
		if setting.LastRunAt != nil {
			var count int64
			model.DB.Model(&model.NotificationLog{}).Where("setting_id = ?", setting.ID).Count(&count)
			if count == 0 {
				logEntry := model.NotificationLog{
					SettingID:   setting.ID,
					TriggerType: model.TodoTriggerOverdue,
					WorkflowID:  "",
					Role:        "",
					Recipients:  "",
					Channel:     "system",
					Status:      model.NotificationStatusSuccess,
					ErrorMsg:    "historical run has no logs",
					CreatedAt:   *setting.LastRunAt,
				}
				model.DB.Create(&logEntry)
			}
		}
		if setting.LastRunAt != nil && now.Sub(*setting.LastRunAt) < setting.IntervalDuration() {
			continue
		}
		if err := n.sendOverdueNotifications(ctx, setting); err != nil {
			logger.Error("todo notifier: failed to send overdue notification for setting:", "data", setting.ID, "error", err)

			continue
		}
		setting.LastRunAt = &now
		model.DB.Save(setting)
	}
	return nil
}

func (n *TodoNotifier) scanWarrantyExpiring(ctx context.Context) error {
	settings, err := n.loadSettings(model.TodoTriggerWarrantyExpiring)
	if err != nil {
		return err
	}
	if len(settings) == 0 {
		if err := n.sendWarrantyExpiringNotifications(ctx, nil); err != nil {
			logger.Error("todo notifier: failed to send warranty expiring workflows:", "error", err)

		}
		return nil
	}
	now := time.Now()
	for _, setting := range settings {
		if setting == nil {
			continue
		}
		if setting.LastRunAt != nil && now.Sub(*setting.LastRunAt) < setting.IntervalDuration() {
			continue
		}
		if err := n.sendWarrantyExpiringNotifications(ctx, setting); err != nil {
			logger.Error("todo notifier: failed to send warranty expiring notification for setting:", "data", setting.ID, "error", err)

			continue
		}
		setting.LastRunAt = &now
		model.DB.Save(setting)
	}
	return nil
}

func (n *TodoNotifier) sendWarrantyExpiringNotifications(ctx context.Context, setting *model.TodoNotificationSetting) error {
	type warrantyAsset struct {
		ID                      int64
		AssetNo                 string
		Name                    string
		WarrantyYears           int
		WarrantyEnd             *time.Time
		PurchaseDate            *time.Time
		CreatedAt               time.Time
		ResponsibleUserID       *int64
		ResponsibleDepartmentID *int64
	}

	var assets []warrantyAsset
	if err := model.DB.Model(&model.ITAsset{}).
		Select("id, asset_no, name, warranty_years, warranty_end_date as warranty_end, purchase_date, created_at, responsible_user_id, responsible_department_id").
		Find(&assets).Error; err != nil {
		return err
	}

	now := time.Now()
	deadline := now.AddDate(0, 0, 90)

	effectiveEnd := func(a warrantyAsset) *time.Time {
		if a.WarrantyEnd != nil {
			return a.WarrantyEnd
		}
		if a.WarrantyYears > 0 {
			if a.PurchaseDate != nil {
				end := a.PurchaseDate.AddDate(a.WarrantyYears, 0, 0)
				return &end
			}
			if !a.CreatedAt.IsZero() {
				end := a.CreatedAt.AddDate(a.WarrantyYears, 0, 0)
				return &end
			}
		}
		return nil
	}

	items := make([]WarrantyExpiringItem, 0)
	for _, a := range assets {
		endPtr := effectiveEnd(a)
		if endPtr == nil {
			continue
		}
		end := *endPtr
		// 已过期不通知
		if end.Before(now) {
			continue
		}
		if end.After(deadline) {
			continue
		}
		days := int(end.Sub(now).Hours() / 24)
		if days < 0 {
			days = 0
		}
		item := WarrantyExpiringItem{End: end, Days: days}
		item.Asset = struct {
			ID                      int64
			AssetNo                 string
			Name                    string
			WarrantyYears           int
			WarrantyEnd             *time.Time
			PurchaseDate            *time.Time
			CreatedAt               time.Time
			ResponsibleUserID       *int64
			ResponsibleDepartmentID *int64
		}{
			ID:                      a.ID,
			AssetNo:                 a.AssetNo,
			Name:                    a.Name,
			WarrantyYears:           a.WarrantyYears,
			WarrantyEnd:             a.WarrantyEnd,
			PurchaseDate:            a.PurchaseDate,
			CreatedAt:               a.CreatedAt,
			ResponsibleUserID:       a.ResponsibleUserID,
			ResponsibleDepartmentID: a.ResponsibleDepartmentID,
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].End.Before(items[j].End)
	})

	for _, item := range items {
		var existingCount int64
		model.DB.Model(&model.WorkflowInstance{}).
			Where("business_type = ? AND business_id = ?", model.BusinessTypeWarrantyExpiring, item.Asset.ID).
			Count(&existingCount)
		if existingCount > 0 {
			continue
		}

		workflowID, err := model.GenerateWorkflowID(model.DB)
		if err != nil {
			logger.Error("todo notifier: failed to generate workflow id for warranty asset:", "data", item.Asset.ID, "error", err)

			continue
		}

		initiatorID := int64(0)
		if item.Asset.ResponsibleUserID != nil {
			initiatorID = *item.Asset.ResponsibleUserID
		}
		deptID := int64(0)
		if item.Asset.ResponsibleDepartmentID != nil {
			deptID = *item.Asset.ResponsibleDepartmentID
		}
		remark := fmt.Sprintf("质保到期日 %s（剩余 %d 天）", item.End.Format("2006-01-02"), item.Days)
		workflow := model.WorkflowInstance{
			ID:           workflowID,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeWarrantyExpiring,
			BusinessID:   item.Asset.ID,
			CurrentStep:  1,
			CurrentRole:  model.RoleITEngineer,
			TotalSteps:   1,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  initiatorID,
			FormData: model.FormData{
				"asset_id":                  item.Asset.ID,
				"asset_no":                  item.Asset.AssetNo,
				"asset_name":                item.Asset.Name,
				"warranty_end_date":         item.End.Format("2006-01-02"),
				"remaining_days":            item.Days,
				"responsible_department_id": deptID,
				"responsible_user_id":       initiatorID,
				"remark":                    remark,
			},
		}
		if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
			logger.Warn("todo notifier: skip warranty workflow because template is not usable",
				"data", item.Asset.ID,
				"error", err)
			continue
		}

		if err := model.DB.Create(&workflow).Error; err != nil {
			logger.Error("todo notifier: failed to create warranty workflow for asset:", "data", item.Asset.ID, "error", err)

			continue
		}
		n.NotifyWorkflowAssigned(ctx, workflow.ID)
	}
	return nil
}

func resolveWorkflowTriggerType(instance *model.WorkflowInstance, role string) string {
	triggerType := model.TodoTriggerImmediate
	if instance == nil {
		return triggerType
	}
	switch instance.BusinessType {
	case model.BusinessTypePurchaseEntry:
		switch role {
		case model.RoleAssetAdmin:
			triggerType = model.TodoTriggerPurchaseEntryAssetAdmin
		case model.RoleITEngineer:
			triggerType = model.TodoTriggerPurchaseEntryITEngineer
		case model.RoleFinance:
			triggerType = model.TodoTriggerPurchaseEntryFinance
		}
	case model.BusinessTypeScrap:
		switch role {
		case model.RoleITEngineer:
			triggerType = model.TodoTriggerScrapITEngineer
		case model.RoleAssetAdmin:
			triggerType = model.TodoTriggerScrapAssetAdmin
		case model.RoleFinance:
			triggerType = model.TodoTriggerScrapFinance
		case model.RolePurchase:
			triggerType = model.TodoTriggerScrapPurchase
		}
	case model.BusinessTypeReturn:
		// 归还流程使用专门的“资产回收提醒”配置，避免与通用待办重复推送
		triggerType = model.TodoTriggerAssetReturnCreated
	}
	return triggerType
}

func resolveWorkflowPendingRoles(instance *model.WorkflowInstance) []string {
	if instance != nil {
		currentRole := strings.TrimSpace(instance.GetCurrentStepRole())
		if delegatedTo := resolveWorkflowDelegatedToUserID(instance, instance.CurrentStep, currentRole); delegatedTo > 0 {
			return []string{currentRole}
		}
	}
	return model.ResolveWorkflowPendingRoles(instance)
}

func isDepartmentEscalationRole(role string) bool {
	role = strings.TrimSpace(role)
	switch role {
	case model.RoleITEngineer, model.RoleAssetAdmin, model.RolePurchase, model.RoleFinance:
		return true
	default:
		return false
	}
}

func resolveWorkflowDelegatedToUserID(instance *model.WorkflowInstance, stepNo int, role string) int64 {
	if instance == nil || strings.TrimSpace(instance.ID) == "" || stepNo <= 0 {
		return 0
	}
	if instance.Status != model.WorkflowStatusPending {
		return 0
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return 0
	}
	var delegation model.WorkflowDelegation
	if err := model.DB.Where("workflow_id = ? AND step_no = ?", strings.TrimSpace(instance.ID), stepNo).
		Order("id DESC").
		First(&delegation).Error; err != nil {
		return 0
	}
	if strings.TrimSpace(delegation.Role) != role {
		return 0
	}
	if delegation.ToUserID <= 0 {
		return 0
	}
	return delegation.ToUserID
}

func resolveUserDisplayNameByID(userID int64) string {
	if userID <= 0 {
		return ""
	}
	var user model.User
	if err := model.DB.Select("id", "username", "real_name").First(&user, userID).Error; err != nil {
		return ""
	}
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

func (n *TodoNotifier) sendWorkflowDelegationMessage(triggerType, workflowID string, userID int64, card util.TemplateCard) {
	if n == nil || userID <= 0 {
		return
	}
	var wxUser model.WxUser
	if err := model.DB.Where("user_id = ?", userID).First(&wxUser).Error; err != nil || strings.TrimSpace(wxUser.WxUserID) == "" {
		errMsg := "wechat user not bound"
		if err != nil {
			errMsg = err.Error()
		}
		n.logNotificationWithCard(0, triggerType, workflowID, "", fmt.Sprintf("%d", userID), model.NotificationChannelWeChat, model.NotificationStatusFailed, errMsg, card)
		return
	}
	toUser := strings.TrimSpace(wxUser.WxUserID)
	if n.wechatClient == nil {
		n.logNotificationWithCard(0, triggerType, workflowID, "", toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
		return
	}
	if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
		n.logNotificationWithCard(0, triggerType, workflowID, "", toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		return
	}
	n.logNotificationWithCard(0, triggerType, workflowID, "", toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
}

func (n *TodoNotifier) NotifyWorkflowDelegated(ctx context.Context, workflowID string, fromUserID, toUserID int64, role string) {
	_ = ctx
	if n == nil || strings.TrimSpace(workflowID) == "" || fromUserID <= 0 || toUserID <= 0 {
		return
	}
	var instance model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", workflowID).First(&instance).Error; err != nil {
		return
	}
	stepName := n.getStepName(instance.BusinessType, instance.CurrentStep)
	actionURL := n.buildHandleURL(&instance, role)
	logger.Info("todo notifier: NotifyWorkflowDelegated",
		"data", workflowID, "business_type", instance.BusinessType, "current_step", instance.CurrentStep, "action_url", actionURL)
	if strings.TrimSpace(actionURL) == "" {
		actionURL = n.effectiveBaseURL() + "/workflow/pending?status=pending"
	}
	fromName := resolveUserDisplayNameByID(fromUserID)
	toName := resolveUserDisplayNameByID(toUserID)
	fromCard := BuildWeComWorkflowDelegatedFromCard(&instance, stepName, toName, actionURL)
	toCard := BuildWeComWorkflowDelegatedToCard(&instance, stepName, fromName, actionURL)
	n.sendWorkflowDelegationMessage(model.TodoTriggerWorkflowDelegatedFrom, workflowID, fromUserID, fromCard)
	n.sendWorkflowDelegationMessage(model.TodoTriggerWorkflowDelegatedTo, workflowID, toUserID, toCard)
}

// NotifyWorkflowAssigned 在流程进入新的待办环节时通知相关人员
func (n *TodoNotifier) NotifyWorkflowAssigned(ctx context.Context, workflowID string) {
	if n == nil {
		logger.Warn("todo notifier: notifier is nil, skipping notification for workflow", "data", workflowID)

		return
	}
	var instance model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", workflowID).First(&instance).Error; err != nil {
		logger.Error("todo notifier: failed to load workflow:", "data", workflowID, "error", err)

		return
	}
	// 资产领用流程在分配时已通过 NotifyAssetAssigned 向被分配人推送确认卡片，
	// 此处如再按“员工”角色广播会导致所有员工收到重复企业微信消息，故直接跳过。
	if instance.BusinessType == model.BusinessTypeAssetReceive && instance.CurrentStep == 2 {
		logger.Warn("todo notifier: skip workflow notification for asset_receive step 2 to avoid duplicate employee broadcast", "data", workflowID)

		return
	}
	roles := resolveWorkflowPendingRoles(&instance)
	if len(roles) == 0 {
		logger.Info("todo notifier: workflow has no pending roles", "data", workflowID)

		return
	}
	logger.Info("todo notifier: workflow  step  requires roles", "data", workflowID, instance.CurrentStep, strings.Join(roles, ","))

	// 避免多角色用户重复收到同一流程的多条待办通知（例如资产管理员/财务/IT/采购同一人）
	notifiedWeChat := make(map[string]struct{})

	notified := false
	for _, role := range roles {
		assigneeUserIDs := resolveWorkflowPendingUserIDs(&instance, role)
		if isDepartmentEscalationRole(role) && len(assigneeUserIDs) == 0 {
			logger.Warn("todo notifier: workflow role has no department assignees, skip global fallback", "data", workflowID, role)

			continue
		}
		triggerType := resolveWorkflowTriggerType(&instance, role)
		settings, err := n.loadSettings(triggerType)
		if err != nil {
			logger.Error("todo notifier: load settings failed:", "error", err)

			continue
		}
		if len(settings) == 0 && triggerType != model.TodoTriggerImmediate {
			settings, err = n.loadSettings(model.TodoTriggerImmediate)
			if err != nil {
				logger.Error("todo notifier: load settings failed:", "error", err)

				continue
			}
			triggerType = model.TodoTriggerImmediate
		}
		if len(settings) == 0 {
			logger.Info("todo notifier: no notification settings found for trigger", "data", triggerType)

			continue
		}

		for _, setting := range settings {
			if !setting.Enabled {
				logger.Info("todo notifier: setting (%d) %s is disabled", "data", setting.ID, setting.Name)

				continue
			}
			// 强制仅按当前步骤角色发送，忽略配置里的多个 TargetRoles，确保与流程模板一致
			clone := *setting
			clone.TargetUserIDs = nil
			clone.TargetRoles = model.StringList{role}
			resolvedRole := role
			if len(assigneeUserIDs) > 0 {
				clone.TargetUserIDs = assigneeUserIDs
				clone.TargetRoles = model.StringList{}
				resolvedRole = ""
			}

			logger.Info("todo notifier: dispatching workflow=%s via setting=(%d) %s to role=%s", "data", workflowID, clone.ID, clone.Name, role)

			if err := n.dispatchWorkflowNotification(ctx, &instance, &clone, triggerType, role, resolvedRole, notifiedWeChat); err != nil {
				logger.Error("todo notifier: dispatch failed for workflow setting:", "data", workflowID, clone.ID, "error", err)

			} else {
				notified = true
			}
		}
	}
	if !notified {
		logger.Info("todo notifier: no notification sent for workflow  roles", "data", workflowID, strings.Join(roles, ","))
	}
}

func (n *TodoNotifier) loadSettings(triggerType string) ([]*model.TodoNotificationSetting, error) {
	var settings []*model.TodoNotificationSetting
	if err := model.DB.Where("trigger_type = ?", triggerType).Order("id ASC").Find(&settings).Error; err != nil {
		return nil, err
	}
	return settings, nil
}

func (n *TodoNotifier) dispatchWorkflowNotification(ctx context.Context, instance *model.WorkflowInstance, setting *model.TodoNotificationSetting, triggerType string, role string, targetRole string, notifiedWeChat map[string]struct{}) error {
	logRole := targetRole
	if strings.TrimSpace(logRole) == "" {
		logRole = role
	}
	recipients, err := n.resolveRecipients(setting, targetRole)
	if err != nil {
		n.logNotification(setting.ID, triggerType, instance.ID, logRole, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error())
		return err
	}
	if len(recipients.WeChatUserIDs) == 0 && setting.WebhookURL == "" {
		logger.Info("todo notifier: no recipients and no webhook for workflow role", "data", instance.ID, logRole)

		n.logNotification(setting.ID, triggerType, instance.ID, logRole, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no recipients or webhook configured")
		return fmt.Errorf("no recipients available")
	}
	stepName := n.getStepName(instance.BusinessType, instance.CurrentStep)
	card := BuildWeComWorkflowCard(instance, stepName, n.buildHandleURL(instance, role), false)
	if setting.WebhookURL != "" {
		logger.Info("todo notifier: sending webhook to", "data", setting.WebhookURL)

		if err := n.sendWebhook(setting.WebhookURL, card); err != nil {
			logger.Error("todo notifier: webhook failed:", "error", err)

			n.logNotification(setting.ID, triggerType, instance.ID, logRole, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error())
			return err
		}
		logger.Info("todo notifier: webhook sent successfully")

		n.logNotification(setting.ID, triggerType, instance.ID, logRole, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "")
	}
	if len(recipients.WeChatUserIDs) > 0 {
		if n.wechatClient == nil {
			logger.Info("todo notifier: wechat client is nil, cannot send to", "data", recipients.WeChatUserIDs)

			n.logNotificationWithCard(setting.ID, triggerType, instance.ID, logRole, strings.Join(recipients.WeChatUserIDs, "|"), model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
			return fmt.Errorf("wechat client not initialized")
		}
		// 过滤已通知的企业微信ID，避免同一用户因多角色收到重复消息
		dedup := make([]string, 0, len(recipients.WeChatUserIDs))
		for _, wxID := range recipients.WeChatUserIDs {
			wxID = strings.TrimSpace(wxID)
			if wxID == "" {
				continue
			}
			if notifiedWeChat != nil {
				if _, exists := notifiedWeChat[wxID]; exists {
					continue
				}
				notifiedWeChat[wxID] = struct{}{}
			}
			dedup = append(dedup, wxID)
		}
		if len(dedup) == 0 {
			logger.Info("todo notifier: all wechat recipients already notified for workflow", "data", instance.ID)

			return nil
		}
		toUser := strings.Join(dedup, "|")
		logger.Info("todo notifier: sending wechat message to users:", "data", toUser)

		if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
			logger.Error("todo notifier: wechat send failed:", "error", err)

			n.logNotificationWithCard(setting.ID, triggerType, instance.ID, logRole, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
			return err
		}
		logger.Info("todo notifier: wechat message sent successfully to", "data", toUser)

		n.logNotificationWithCard(setting.ID, triggerType, instance.ID, logRole, toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
	}
	return nil
}

func resolveWorkflowNotificationLocation(instance *model.WorkflowInstance) string {
	if instance == nil {
		return ""
	}
	for _, key := range []string{"pending_location", "target_location", "target_storage_location", "asset_location", "location", "return_location"} {
		if location := strings.TrimSpace(fmt.Sprintf("%v", instance.FormData[key])); location != "" && location != "<nil>" {
			return location
		}
	}

	assetID := instance.BusinessID
	if instance.BusinessType == model.BusinessTypeInventory {
		assetID = toInt64Value(instance.FormData["asset_id"])
	} else if assetID == 0 {
		assetID = toInt64Value(instance.FormData["asset_id"])
	}
	if assetID <= 0 {
		return ""
	}

	var asset model.ITAsset
	if err := model.DB.Select("location", "pending_location").First(&asset, assetID).Error; err != nil {
		return ""
	}
	if location := strings.TrimSpace(asset.PendingLocation); location != "" {
		return location
	}
	return strings.TrimSpace(asset.Location)
}

func resolveWorkflowNotificationLocationUserIDs(instance *model.WorkflowInstance, role string) []int64 {
	location := resolveWorkflowNotificationLocation(instance)
	if location == "" {
		return nil
	}
	ids, _, err := model.ResolveLocationRoleUserIDs(location, role)
	if err != nil || len(ids) == 0 {
		return nil
	}
	return uniquePositiveIDs(ids)
}

func hasWorkflowNotificationLocationRoleAssignments(instance *model.WorkflowInstance) bool {
	if instance == nil {
		return false
	}
	for _, pendingRole := range model.ResolveWorkflowPendingRoles(instance) {
		if len(resolveWorkflowNotificationLocationUserIDs(instance, pendingRole)) > 0 {
			return true
		}
	}
	return false
}

func resolveWorkflowPendingUserIDs(instance *model.WorkflowInstance, role string) []int64 {
	if instance == nil {
		return nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	if delegatedTo := resolveWorkflowDelegatedToUserID(instance, instance.CurrentStep, role); delegatedTo > 0 {
		return []int64{delegatedTo}
	}
	if model.IsPurchaseEntryBusinessType(instance.BusinessType) && (instance.CurrentStep == 4 || (instance.CurrentStep == 1 && instance.FormData["withdraw_mode"] == "rollback")) && role == model.RolePurchase {
		if instance.InitiatorID > 0 {
			return []int64{instance.InitiatorID}
		}
		return nil
	}
	assignedUserIDs, restricted := model.ResolveWorkflowStepAssigneeUserIDs(instance)
	if restricted {
		return assignedUserIDs
	}
	if ids := resolveWorkflowNotificationLocationUserIDs(instance, role); len(ids) > 0 {
		return uniquePositiveIDs(append(ids, assignedUserIDs...))
	}
	if hasWorkflowNotificationLocationRoleAssignments(instance) {
		return assignedUserIDs
	}
	if instance.BusinessType == model.BusinessTypePurchaseEntry {
		deptIDs := collectPurchaseEntryDepartmentIDsFromFormData(instance.FormData)
		if len(deptIDs) == 0 {
			return nil
		}
		seen := make(map[int64]struct{})
		ids := make([]int64, 0)
		for _, deptID := range deptIDs {
			current, _, err := model.ResolveDepartmentRoleUserIDs(deptID, role)
			if err != nil {
				continue
			}
			for _, id := range current {
				if id <= 0 {
					continue
				}
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
		return ids
	}
	if role == model.RoleEmployee {
		switch instance.BusinessType {
		case model.BusinessTypeTransfer:
			if instance.CurrentStep == 2 || isLegacySingleStepTransferWorkflow(instance) {
				if targetID := resolveWorkflowTargetUserIDFromFormData(instance.FormData); targetID > 0 {
					return []int64{targetID}
				}
			}
		case model.BusinessTypeGeneralAssign:
			if instance.CurrentStep == 2 {
				if targetID := toInt64Value(instance.FormData["target_user_id"]); targetID > 0 {
					return []int64{targetID}
				}
			}
		case model.BusinessTypeAssetReceive:
			if instance.CurrentStep == 2 {
				pendingID := toInt64Value(instance.FormData["pending_user_id"])
				if pendingID == 0 && instance.BusinessID > 0 {
					var asset model.ITAsset
					if err := model.DB.Select("pending_user_id").First(&asset, instance.BusinessID).Error; err == nil {
						if asset.PendingUserID != nil {
							pendingID = *asset.PendingUserID
						}
					}
				}
				if pendingID > 0 {
					return []int64{pendingID}
				}
			}
		}
		if instance.InitiatorID > 0 {
			return []int64{instance.InitiatorID}
		}
		return nil
	}
	if role == model.RoleITEngineer {
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			if taskID > 0 {
				var task model.InventoryTask
				_ = model.DB.Select("assignee_id").First(&task, taskID).Error
				deptID := resolveWorkflowITEngineerDepartmentID(instance)
				if deptID == 0 && task.AssigneeID > 0 {
					if assigneeDeptID, err := model.GetUserDepartmentID(task.AssigneeID); err == nil && assigneeDeptID > 0 {
						deptID = assigneeDeptID
					}
				}
				if deptID > 0 {
					if ids := resolveITEngineerUserIDsForDepartment(deptID); len(ids) > 0 {
						return ids
					}
				}
			}
			return nil
		}
		deptID := resolveWorkflowITEngineerDepartmentID(instance)
		if deptID > 0 {
			if ids := resolveITEngineerUserIDsForDepartment(deptID); len(ids) > 0 {
				return ids
			}
		}
	}
	if role == model.RoleAssetAdmin {
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			var assigneeID int64
			if taskID > 0 {
				var task model.InventoryTask
				_ = model.DB.Select("assignee_id").First(&task, taskID).Error
				assigneeID = task.AssigneeID
				deptID := resolveWorkflowITEngineerDepartmentID(instance)
				if deptID == 0 && task.AssigneeID > 0 {
					if assigneeDeptID, deptErr := model.GetUserDepartmentID(task.AssigneeID); deptErr == nil && assigneeDeptID > 0 {
						deptID = assigneeDeptID
					}
				}
				if deptID > 0 {
					if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil && len(ids) > 0 {
						return uniquePositiveIDs(append(ids, assigneeID))
					}
				}
			}
			if assigneeID > 0 {
				return []int64{assigneeID}
			}
			return nil
		}
	}
	if ids := resolveWorkflowDepartmentRoleUserIDs(instance, role); len(ids) > 0 {
		return ids
	}
	return nil
}

func isLegacySingleStepTransferWorkflow(instance *model.WorkflowInstance) bool {
	if instance == nil {
		return false
	}
	return instance.BusinessType == model.BusinessTypeTransfer && instance.CurrentStep == 1 && instance.TotalSteps <= 1
}

func resolveWorkflowTargetUserIDFromFormData(formData map[string]interface{}) int64 {
	if len(formData) == 0 {
		return 0
	}
	if targetID := toInt64Value(formData["target_user_id"]); targetID > 0 {
		return targetID
	}
	return toInt64Value(formData["to_user_id"])
}

func pickAssetReceiveDepartmentID(pendingDeptID, responsibleDeptID *int64) int64 {
	if pendingDeptID != nil && *pendingDeptID > 0 {
		return *pendingDeptID
	}
	if responsibleDeptID != nil && *responsibleDeptID > 0 {
		return *responsibleDeptID
	}
	return 0
}

func inventoryTaskDepartmentID(asset *model.ITAsset) int64 {
	return ResolveInventoryTaskDepartmentID(asset)
}

func uniquePositiveIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func resolveITEngineerUserIDsForDepartment(deptID int64) []int64 {
	if deptID <= 0 {
		return nil
	}
	if ids, _, err := model.ResolveDepartmentITEngineerUserIDs(deptID); err == nil && len(ids) > 0 {
		return uniquePositiveIDs(ids)
	}
	if roleIDs, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleITEngineer); err == nil && len(roleIDs) > 0 {
		return uniquePositiveIDs(roleIDs)
	}
	return nil
}

func resolveWorkflowITEngineerDepartmentID(instance *model.WorkflowInstance) int64 {
	if instance == nil {
		return 0
	}
	deptID := int64(0)
	switch instance.BusinessType {
	case model.BusinessTypePurchaseEntry:
		deptIDs := collectPurchaseEntryDepartmentIDsFromFormData(instance.FormData)
		if len(deptIDs) > 0 {
			deptID = deptIDs[0]
		}
	case model.BusinessTypeWarrantyExpiring:
		if v, ok := instance.FormData["responsible_department_id"]; ok {
			deptID = toInt64Value(v)
		}
		if deptID == 0 && instance.BusinessID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id").First(&asset, instance.BusinessID).Error; err == nil {
				if asset.ResponsibleDepartmentID != nil {
					deptID = *asset.ResponsibleDepartmentID
				}
			}
		}
	case model.BusinessTypeNewPurchase, model.BusinessTypeRepair, model.BusinessTypeReturn, model.BusinessTypeScrap:
		// 1. 优先使用用户在发起时选择的部门
		if v, ok := instance.FormData["department_id"]; ok {
			if dID := toInt64Value(v); dID > 0 {
				deptID = dID
			}
		}
		// 2. 回退到资产部门
		if deptID == 0 {
			assetID := instance.BusinessID
			if assetID == 0 {
				if v, ok := instance.FormData["asset_id"]; ok {
					assetID = toInt64Value(v)
				}
			}
			if assetID > 0 {
				var asset model.ITAsset
				if err := model.DB.Select("status", "responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id").First(&asset, assetID).Error; err == nil {
					deptID = inventoryTaskDepartmentID(&asset)
				}
			}
		}
		if deptID == 0 {
			if v, ok := instance.FormData["pending_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := instance.FormData["responsible_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		// 3. 扫描用户所有部门，找到有IT工程师配置的
		if deptID == 0 {
			allDeptIDs, _ := model.GetUserAllDepartmentIDs(instance.InitiatorID)
			for _, dID := range allDeptIDs {
				if ids := resolveITEngineerUserIDsForDepartment(dID); len(ids) > 0 {
					deptID = dID
					break
				}
			}
		}
		// 4. 最终兜底：主部门
		if deptID == 0 {
			if id, err := model.GetUserDepartmentID(instance.InitiatorID); err == nil && id > 0 {
				deptID = id
			}
		}
	case model.BusinessTypeAssetReceive:
		assetID := instance.BusinessID
		if assetID == 0 {
			if v, ok := instance.FormData["asset_id"]; ok {
				assetID = toInt64Value(v)
			}
		}
		if assetID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id").First(&asset, assetID).Error; err == nil {
				deptID = pickAssetReceiveDepartmentID(asset.PendingDepartmentID, asset.ResponsibleDepartmentID)
				if deptID == 0 && asset.PendingUserID != nil && *asset.PendingUserID > 0 {
					if pendingUserDeptID, err := model.GetUserDepartmentID(*asset.PendingUserID); err == nil && pendingUserDeptID > 0 {
						deptID = pendingUserDeptID
					}
				}
				if deptID == 0 && asset.ResponsibleUserID != nil && *asset.ResponsibleUserID > 0 {
					if responsibleUserDeptID, err := model.GetUserDepartmentID(*asset.ResponsibleUserID); err == nil && responsibleUserDeptID > 0 {
						deptID = responsibleUserDeptID
					}
				}
			}
		}
		if deptID == 0 && instance.BusinessType == model.BusinessTypeAssetReceive {
			if v, ok := instance.FormData["pending_department"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := instance.FormData["pending_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := instance.FormData["pending_user_id"]; ok {
				pendingUserID := toInt64Value(v)
				if pendingUserID > 0 {
					if pendingUserDeptID, err := model.GetUserDepartmentID(pendingUserID); err == nil && pendingUserDeptID > 0 {
						deptID = pendingUserDeptID
					}
				}
			}
		}
	case model.BusinessTypeInventory:
		taskID := instance.BusinessID
		if taskID == 0 {
			if v, ok := instance.FormData["task_id"]; ok {
				taskID = toInt64Value(v)
			}
		}
		if taskID > 0 {
			var task model.InventoryTask
			if err := model.DB.Select("asset_id").First(&task, taskID).Error; err == nil && task.AssetID > 0 {
				var asset model.ITAsset
				if err := model.DB.Select("status", "responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id").First(&asset, task.AssetID).Error; err == nil {
					deptID = inventoryTaskDepartmentID(&asset)
				}
			}
		}
	}
	if deptID == 0 {
		if id, err := model.GetUserDepartmentID(instance.InitiatorID); err == nil && id > 0 {
			deptID = id
		}
	}
	return deptID
}

func resolveWorkflowDepartmentRoleUserIDs(instance *model.WorkflowInstance, role string) []int64 {
	if instance == nil {
		return nil
	}
	if instance.BusinessType == model.BusinessTypePurchaseEntry {
		if instance.CurrentStep == 4 && strings.TrimSpace(role) == model.RolePurchase {
			if deptID, err := model.GetUserDepartmentID(instance.InitiatorID); err == nil && deptID > 0 {
				ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, role)
				if err == nil && len(ids) > 0 {
					return uniquePositiveIDs(ids)
				}
			}
		}
		deptIDs := collectPurchaseEntryDepartmentIDsFromFormData(instance.FormData)
		if len(deptIDs) == 0 {
			return nil
		}
		seen := make(map[int64]struct{})
		ids := make([]int64, 0)
		for _, deptID := range deptIDs {
			current, _, err := model.ResolveDepartmentRoleUserIDs(deptID, role)
			if err != nil {
				continue
			}
			for _, id := range current {
				if id <= 0 {
					continue
				}
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
		return ids
	}
	deptID := resolveWorkflowITEngineerDepartmentID(instance)
	if deptID <= 0 {
		return nil
	}
	if role == model.RoleITEngineer {
		if ids := resolveITEngineerUserIDsForDepartment(deptID); len(ids) > 0 {
			return ids
		}
		return nil
	}
	ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, role)
	if err != nil || len(ids) == 0 {
		return nil
	}
	return ids
}

func toInt64Value(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	case json.Number:
		id, _ := v.Int64()
		return id
	case string:
		id, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return id
	default:
		return 0
	}
}

type notificationRecipients struct {
	WeChatUserIDs []string
}

func (n *TodoNotifier) resolveRecipients(setting *model.TodoNotificationSetting, role string) (notificationRecipients, error) {
	userIDSet := map[int64]struct{}{}
	userMap := make(map[int64]*model.User) // 保存用户信息用于获取企业微信ID

	for _, uid := range setting.TargetUserIDs {
		userIDSet[uid] = struct{}{}
	}
	if role != "" && setting.IncludesRole(role) {
		users, err := n.getUsersByRole(role)
		if err != nil {
			logger.Error("todo notifier: getUsersByRole(%s) failed:", "data", role, "error", err)

			return notificationRecipients{}, err
		}
		logger.Info("todo notifier: found  users with role", "data", len(users), role)
		for i := range users {
			userIDSet[users[i].ID] = struct{}{}
			userMap[users[i].ID] = &users[i]
		}
	}
	if len(userIDSet) == 0 {
		logger.Info("todo notifier: no target users found for role", "data", role)

		return notificationRecipients{}, nil
	}

	ids := make([]int64, 0, len(userIDSet))
	for id := range userIDSet {
		ids = append(ids, id)
	}
	logger.Info("todo notifier: resolving wechat IDs for  users", "data", len(ids))

	// 首先尝试从 wx_users 表获取绑定
	var wxUsers []model.WxUser
	if err := model.DB.Where("user_id IN ?", ids).Find(&wxUsers).Error; err != nil {
		logger.Error("todo notifier: query wx_users failed:", "error", err)

	}

	// 构建已绑定用户的集合
	boundUserIDs := make(map[int64]string)
	for _, wx := range wxUsers {
		if wx.WxUserID != "" {
			boundUserIDs[wx.UserID] = wx.WxUserID
		}
	}
	logger.Info("todo notifier: found  wechat bindings in wx_users table", "data", len(boundUserIDs))

	// 对于没有绑定的用户，直接使用 User.WxUserID 或 User.Username
	wcIDSet := make(map[string]struct{})
	for _, wxID := range boundUserIDs {
		wcIDSet[wxID] = struct{}{}
	}

	// 查询未绑定的用户，使用其 WxUserID 或 Username
	unboundIDs := make([]int64, 0)
	for id := range userIDSet {
		if _, bound := boundUserIDs[id]; !bound {
			unboundIDs = append(unboundIDs, id)
		}
	}

	if len(unboundIDs) > 0 {
		var users []model.User
		if err := model.DB.Where("id IN ?", unboundIDs).Find(&users).Error; err != nil {
			logger.Error("todo notifier: query users failed:", "error", err)

		} else {
			for _, u := range users {
				wxID := u.GetWxUserID()
				if wxID == "" {
					// 最后兜底使用 userID 字符串，避免完全没有收件人
					wxID = strconv.FormatInt(u.ID, 10)
				}
				if wxID != "" {
					wcIDSet[wxID] = struct{}{}
					logger.Info("todo notifier: using user's wx_userid/username/id:", "data", u.ID, wxID)

				}
			}
		}
	}

	wcIDs := make([]string, 0, len(wcIDSet))
	for wxID := range wcIDSet {
		wcIDs = append(wcIDs, wxID)
	}
	logger.Info("todo notifier: total  wechat recipients resolved", "data", len(wcIDs))
	return notificationRecipients{WeChatUserIDs: wcIDs}, nil
}

func (n *TodoNotifier) getUsersByRole(role string) ([]model.User, error) {
	users, err := model.GetUsersByDepartmentRole(role)
	if err != nil {
		logger.Error("todo notifier: GetUsersByDepartmentRole(%s) error:", "data", role, "error", err)

		return nil, err
	}
	logger.Info("todo notifier: GetUsersByDepartmentRole() returned  users", "data", role, len(users))
	return users, nil
}

func (n *TodoNotifier) getStepName(businessType string, step int) string {
	if step <= 0 {
		return fmt.Sprintf("步骤%d", step)
	}
	// 优先使用流程模板中的名称
	if name := model.GetWorkflowStepName(businessType, step); strings.TrimSpace(name) != "" {
		return name
	}
	// 兜底：按业务类型提供默认名称
	switch businessType {
	case model.BusinessTypePurchaseEntry:
		switch step {
		case 1:
			return "采购申请"
		case 2:
			return "资产接收"
		case 3:
			return "IT分配"
		case 4:
			return "采购报销单"
		case 5:
			return "财务建卡"
		}
	case model.BusinessTypeScrap:
		switch step {
		case 1:
			return "责任人发起"
		case 2:
			return "IT评估利用价值"
		case 3:
			return "资产管理员核对信息"
		case 4:
			return "财务确认原值"
		case 5:
			return "采购联系供应商回收"
		}
	}
	return fmt.Sprintf("步骤%d", step)
}

func (n *TodoNotifier) buildHandleURL(instance *model.WorkflowInstance, role string) string {
	base := n.effectiveBaseURL()
	path := "/workflow/pending"
	if instance != nil && instance.BusinessType == model.BusinessTypeWarrantyExpiring {
		path = fmt.Sprintf("/workflow/%s/warranty-expiring", instance.ID)
		return base + path
	}
	switch instance.BusinessType {
	case model.BusinessTypeNewPurchase:
		path = fmt.Sprintf("/workflow/%s/new-purchase", instance.ID)
	case model.BusinessTypeRepair:
		path = fmt.Sprintf("/workflow/%s/repair", instance.ID)
	case model.BusinessTypeReturn:
		path = fmt.Sprintf("/workflow/%s/return", instance.ID)
	case model.BusinessTypeScrap:
		path = fmt.Sprintf("/workflow/%s/scrap", instance.ID)
	case model.BusinessTypeTransfer:
		path = fmt.Sprintf("/workflow/%s/transfer", instance.ID)
	case model.BusinessTypeGeneralApply:
		path = fmt.Sprintf("/workflow/%s/general-apply", instance.ID)
	case model.BusinessTypeGeneralReturn:
		path = fmt.Sprintf("/workflow/%s/general-return", instance.ID)
	case model.BusinessTypeGeneralAssign:
		path = fmt.Sprintf("/workflow/%s/general-assign", instance.ID)
	case model.BusinessTypeGeneralScrap:
		path = fmt.Sprintf("/workflow/%s/general-scrap", instance.ID)
	case model.BusinessTypeAdminInbound:
		switch instance.CurrentStep {
		case 2:
			path = fmt.Sprintf("/workflow/%s/admin-receive", instance.ID)
		case 3:
			path = fmt.Sprintf("/workflow/%s/admin-finance", instance.ID)
		default:
			path = fmt.Sprintf("/workflow/%s/admin-inbound", instance.ID)
		}
	case model.BusinessTypeAdminInboundLowValue:
		if instance.CurrentStep == 2 {
			path = fmt.Sprintf("/workflow/%s/admin-receive", instance.ID)
		} else {
			path = fmt.Sprintf("/workflow/%s/admin-inbound", instance.ID)
		}
	case model.BusinessTypeAssetStatusChange:
		path = fmt.Sprintf("/workflow/%s/view", instance.ID)
	case model.BusinessTypeAdminCheckout:
		path = fmt.Sprintf("/workflow/%s/admin-checkout", instance.ID)
	case model.BusinessTypeAdminReturn:
		path = fmt.Sprintf("/workflow/%s/admin-return", instance.ID)
	case model.BusinessTypeAdminScrap:
		path = fmt.Sprintf("/workflow/%s/admin-scrap", instance.ID)
	case model.BusinessTypeAdminConsumableApply:
		path = fmt.Sprintf("/workflow/%s/admin-consumable-apply", instance.ID)
	case model.BusinessTypeAdminConsumableScrap:
		path = fmt.Sprintf("/workflow/%s/admin-consumable-scrap", instance.ID)
	case model.BusinessTypeIntangibleInbound:
		switch instance.CurrentStep {
		case 2:
			path = fmt.Sprintf("/workflow/%s/intangible-register", instance.ID)
		case 3:
			path = fmt.Sprintf("/workflow/%s/intangible-finance", instance.ID)
		default:
			path = fmt.Sprintf("/workflow/%s/intangible-inbound", instance.ID)
		}
	case model.BusinessTypeIntangibleAssign:
		path = fmt.Sprintf("/workflow/%s/intangible-assign", instance.ID)
	case model.BusinessTypeIntangibleReturn:
		path = fmt.Sprintf("/workflow/%s/intangible-return", instance.ID)
	case model.BusinessTypeIntangibleScrap:
		path = fmt.Sprintf("/workflow/%s/intangible-scrap", instance.ID)
	case model.BusinessTypeAssetReceive:
		path = fmt.Sprintf("/workflow/%s/asset-receive", instance.ID)
	case model.BusinessTypeITAssign:
		path = fmt.Sprintf("/workflow/%s/it-assign", instance.ID)
	case model.BusinessTypePurchaseEntry:
		switch instance.CurrentStep {
		case 2:
			path = fmt.Sprintf("/workflow/%s/asset-receive", instance.ID)
		case 3:
			path = fmt.Sprintf("/workflow/%s/it-assign", instance.ID)
		case 4:
			path = fmt.Sprintf("/workflow/%s/purchase-reimbursement", instance.ID)
		case 5:
			path = fmt.Sprintf("/workflow/%s/finance-card", instance.ID)
		default:
			path = fmt.Sprintf("/workflow/%s/purchase-entry", instance.ID)
		}
	case model.BusinessTypePurchaseEntryLowValue:
		switch instance.CurrentStep {
		case 2:
			path = fmt.Sprintf("/workflow/%s/asset-receive", instance.ID)
		case 3:
			path = fmt.Sprintf("/workflow/%s/it-assign", instance.ID)
		case 4:
			path = fmt.Sprintf("/workflow/%s/purchase-reimbursement", instance.ID)
		default:
			path = fmt.Sprintf("/workflow/%s/purchase-entry", instance.ID)
		}
	case model.BusinessTypePurchaseEntryGeneral:
		switch instance.CurrentStep {
		case 2:
			path = fmt.Sprintf("/workflow/%s/general-receive", instance.ID)
		case 3:
			path = fmt.Sprintf("/workflow/%s/general-it-confirm", instance.ID)
		case 4:
			path = fmt.Sprintf("/workflow/%s/general-reimbursement", instance.ID)
		default:
			path = fmt.Sprintf("/workflow/%s/purchase-entry", instance.ID)
		}
	case model.BusinessTypeFinanceCard:
		path = fmt.Sprintf("/workflow/%s/finance-card", instance.ID)
	case model.BusinessTypeInventory:
		path = fmt.Sprintf("/workflow/%s/inventory", instance.ID)
	default:
		logger.Warn("todo notifier: unknown business_type in buildHandleURL, falling back to pending list",
			"data", instance.ID, "business_type", instance.BusinessType, "current_step", instance.CurrentStep)
	}
	return base + path
}

func (n *TodoNotifier) sendWebhook(url string, card util.TemplateCard) error {
	payload := map[string]interface{}{
		"msgtype":       "template_card",
		"template_card": card,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// SSRF 防护：校验 webhook URL
	if validateURLErr := util.ValidateURL(url); validateURLErr != nil {
		return fmt.Errorf("webhook地址不安全: %w", validateURLErr)
	}

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook response status %d", resp.StatusCode)
	}
	return nil
}

func (n *TodoNotifier) sendOverdueNotifications(ctx context.Context, setting *model.TodoNotificationSetting) error {
	var workflows []model.WorkflowInstance
	if err := model.DB.Where("status = ?", model.WorkflowStatusPending).
		Order("updated_at asc").
		Find(&workflows).Error; err != nil {
		return err
	}
	if len(workflows) == 0 {
		n.logNotification(setting.ID, model.TodoTriggerOverdue, "", "", "", "system", model.NotificationStatusSuccess, "no pending workflows")
		return nil
	}
	now := time.Now()
	// 按配置阈值（分钟）筛选逾期工作流
	thresholdMinutes := setting.OverdueMinutes
	if thresholdMinutes <= 0 {
		n.logNotification(setting.ID, model.TodoTriggerOverdue, "", "", "", "system", model.NotificationStatusFailed, "overdue_minutes not configured")
		return fmt.Errorf("overdue minutes not configured")
	}
	threshold := time.Duration(thresholdMinutes) * time.Minute
	var overdueWorkflows []model.WorkflowInstance
	for _, wf := range workflows {
		if now.Sub(wf.UpdatedAt) >= threshold {
			overdueWorkflows = append(overdueWorkflows, wf)
		}
	}
	if len(overdueWorkflows) == 0 {
		n.logNotification(setting.ID, model.TodoTriggerOverdue, "", "", "", "system", model.NotificationStatusSuccess, "no overdue workflows")
		return nil
	}
	grouped := make(map[string][]model.WorkflowInstance)
	targetUserFilter := make(map[int64]struct{})
	hasTargetUserFilter := len(setting.TargetUserIDs) > 0
	if hasTargetUserFilter {
		for _, uid := range setting.TargetUserIDs {
			if uid > 0 {
				targetUserFilter[uid] = struct{}{}
			}
		}
	}
	for _, wf := range overdueWorkflows {
		role := wf.GetCurrentStepRole()
		if role == "" {
			continue
		}
		if len(setting.TargetRoles) > 0 && !setting.IncludesRole(role) {
			continue
		}
		grouped[role] = append(grouped[role], wf)
	}
	if len(grouped) == 0 {
		n.logNotification(setting.ID, model.TodoTriggerOverdue, "", "", "", "system", model.NotificationStatusSuccess, "no overdue workflows after role filtering")
		return nil
	}
	pickLatestWorkflow := func(items []model.WorkflowInstance) (model.WorkflowInstance, bool) {
		if len(items) == 0 {
			return model.WorkflowInstance{}, false
		}
		latest := items[0]
		for i := 1; i < len(items); i++ {
			if items[i].UpdatedAt.After(latest.UpdatedAt) {
				latest = items[i]
			}
		}
		return latest, true
	}
	for role, list := range grouped {
		recipientWorkflowMap := make(map[int64][]model.WorkflowInstance)
		for _, wf := range list {
			assigneeUserIDs := uniquePositiveIDs(resolveWorkflowPendingUserIDs(&wf, role))
			if isDepartmentEscalationRole(role) && len(assigneeUserIDs) == 0 {
				continue
			}
			for _, uid := range assigneeUserIDs {
				if hasTargetUserFilter {
					if _, ok := targetUserFilter[uid]; !ok {
						continue
					}
				}
				recipientWorkflowMap[uid] = append(recipientWorkflowMap[uid], wf)
			}
		}
		if len(recipientWorkflowMap) == 0 {
			sampleID := ""
			if len(list) > 0 {
				sampleID = list[0].ID
			}
			n.logNotification(setting.ID, model.TodoTriggerOverdue, sampleID, role, "", "system", model.NotificationStatusSuccess, "no overdue recipients after assignee filtering")
			continue
		}

		visibleRoleWorkflows := make([]model.WorkflowInstance, 0)
		roleWorkflowSeen := make(map[string]struct{})
		recipientUserIDs := make([]int64, 0, len(recipientWorkflowMap))
		for uid, userWorkflows := range recipientWorkflowMap {
			recipientUserIDs = append(recipientUserIDs, uid)
			for _, userWorkflow := range userWorkflows {
				if userWorkflow.ID == "" {
					continue
				}
				if _, exists := roleWorkflowSeen[userWorkflow.ID]; exists {
					continue
				}
				roleWorkflowSeen[userWorkflow.ID] = struct{}{}
				visibleRoleWorkflows = append(visibleRoleWorkflows, userWorkflow)
			}
		}
		sort.Slice(recipientUserIDs, func(i, j int) bool { return recipientUserIDs[i] < recipientUserIDs[j] })

		if setting.WebhookURL != "" {
			if roleSample, ok := pickLatestWorkflow(visibleRoleWorkflows); ok {
				roleCard := BuildWeComOverdueCard(roleSample, len(visibleRoleWorkflows), n.effectiveBaseURL()+"/workflow/pending?status=pending")
				if err := n.sendWebhook(setting.WebhookURL, roleCard); err != nil {
					logger.Error("todo notifier: webhook overdue failed:", "error", err)

					n.logNotification(setting.ID, model.TodoTriggerOverdue, roleSample.ID, role, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error())
				} else {
					n.logNotification(setting.ID, model.TodoTriggerOverdue, roleSample.ID, role, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "")
				}
			}
		}

		for _, recipientUserID := range recipientUserIDs {
			userWorkflows := recipientWorkflowMap[recipientUserID]
			sample, ok := pickLatestWorkflow(userWorkflows)
			if !ok {
				continue
			}
			actionURL := n.effectiveBaseURL() + "/workflow/pending?status=pending"
			card := BuildWeComOverdueCard(sample, len(userWorkflows), actionURL)
			recipientDetail := "recipient_user_id=" + strconv.FormatInt(recipientUserID, 10)

			localSetting := *setting
			localSetting.TargetRoles = model.StringList{}
			localSetting.TargetUserIDs = model.Int64List{recipientUserID}
			recipients, err := n.resolveRecipients(&localSetting, "")
			if err != nil {
				n.logNotification(setting.ID, model.TodoTriggerOverdue, sample.ID, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error()+"; "+recipientDetail)
				continue
			}

			if len(recipients.WeChatUserIDs) == 0 {
				n.logNotificationWithCard(setting.ID, model.TodoTriggerOverdue, sample.ID, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no wechat recipients; "+recipientDetail, card)
				continue
			}

			toUser := strings.Join(recipients.WeChatUserIDs, "|")
			if n.wechatClient == nil {
				n.logNotificationWithCard(setting.ID, model.TodoTriggerOverdue, sample.ID, role, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized; "+recipientDetail, card)
				continue
			}
			if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
				logger.Error("todo notifier: wechat overdue failed:", "error", err)

				n.logNotificationWithCard(setting.ID, model.TodoTriggerOverdue, sample.ID, role, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error()+"; "+recipientDetail, card)
			} else {
				n.logNotificationWithCard(setting.ID, model.TodoTriggerOverdue, sample.ID, role, toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, recipientDetail, card)
			}
		}
	}
	return nil
}

// logNotification 记录通知日志
func (n *TodoNotifier) logNotification(settingID int64, triggerType string, workflowID string, role, recipients, channel, status, errMsg string) {
	logEntry := model.NotificationLog{
		SettingID:   settingID,
		TriggerType: triggerType,
		WorkflowID:  workflowID,
		Role:        role,
		Recipients:  recipients,
		Channel:     channel,
		Status:      status,
		ErrorMsg:    errMsg,
	}
	if err := model.DB.Create(&logEntry).Error; err != nil {
		logger.Error("todo notifier: failed to save notification log:", "error", err)

	}
}

func (n *TodoNotifier) logNotificationWithCard(settingID int64, triggerType string, workflowID string, role, recipients, channel, status, errMsg string, card util.TemplateCard) {
	payload := ""
	if data, err := json.Marshal(util.NormalizeTemplateCard(card)); err == nil {
		payload = string(data)
	}
	logEntry := model.NotificationLog{
		SettingID:   settingID,
		TriggerType: triggerType,
		WorkflowID:  workflowID,
		Role:        role,
		Recipients:  recipients,
		Channel:     channel,
		Status:      status,
		ErrorMsg:    errMsg,
		CardPayload: payload,
	}
	if err := model.DB.Create(&logEntry).Error; err != nil {
		logger.Error("todo notifier: failed to save notification log:", "error", err)

	}
}

func (n *TodoNotifier) NotifyAssetAssigned(ctx context.Context, asset *model.ITAsset, workflowID string) {
	if n == nil || asset == nil || asset.ResponsibleUserID == nil {
		return
	}
	eventID := ""
	if asset.Status == model.ITAssetStatusPendingAccept {
		created, err := n.createAssetReceiveEvent(asset)
		if err != nil {
			logger.Error("todo notifier: create receive event failed:", "error", err)

		} else {
			eventID = created
		}
	}
	// 如果未传 workflowID，尝试根据资产找到最近流程号；找不到则生成一个新的流程号用于日志展示
	workflowID = n.ensureWorkflowIDForAsset(asset.ID, workflowID)

	// 优先走可配置策略：asset_assigned
	settings, err := n.loadSettings(model.TodoTriggerAssetAssigned)
	if err == nil && len(settings) > 0 {
		cardAction := fmt.Sprintf("%s/assets/%s", n.effectiveBaseURL(), url.PathEscape(strings.TrimSpace(asset.AssetNo)))
		if asset.Status == model.ITAssetStatusPendingAccept && strings.TrimSpace(eventID) != "" {
			cardAction = fmt.Sprintf("%s/asset-receive/%s/%s", n.effectiveBaseURL(), url.PathEscape(strings.TrimSpace(asset.AssetNo)), url.PathEscape(strings.TrimSpace(eventID)))
		}
		card := BuildWeComAssetAssignedCard(asset, eventID, cardAction)
		assignedUserID := *asset.ResponsibleUserID
		for _, setting := range settings {
			if setting == nil || !setting.Enabled {
				continue
			}
			// 合并收件人：
			// 1) 永远包含被分配人（assignedUserID）
			// 2) 额外包含配置里指定的用户（TargetUserIDs）
			// 3) 额外包含配置里指定的角色用户（TargetRoles），但忽略 employee（避免误发给所有普通员工）
			local := *setting
			local.TargetUserIDs = append(model.Int64List{}, setting.TargetUserIDs...)
			local.TargetUserIDs = append(local.TargetUserIDs, assignedUserID)
			filteredRoles := make([]string, 0, len(setting.TargetRoles))
			for _, r := range setting.TargetRoles {
				if r == model.RoleEmployee {
					continue
				}
				filteredRoles = append(filteredRoles, r)
			}
			local.TargetRoles = model.StringList(filteredRoles)

			wechatIDSet := map[string]struct{}{}
			// 先解析指定用户（包含被分配人）
			if rec, err := n.resolveRecipients(&local, ""); err == nil {
				for _, wxID := range rec.WeChatUserIDs {
					if strings.TrimSpace(wxID) == "" {
						continue
					}
					wechatIDSet[wxID] = struct{}{}
				}
			} else {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", asset.ID)
				}
				n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
			}
			// 再解析额外角色
			for _, role := range filteredRoles {
				rec, err := n.resolveRecipients(&local, role)
				if err != nil {
					id := workflowID
					if strings.TrimSpace(id) == "" {
						id = fmt.Sprintf("%d", asset.ID)
					}
					n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, role, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
					continue
				}
				for _, wxID := range rec.WeChatUserIDs {
					if strings.TrimSpace(wxID) == "" {
						continue
					}
					wechatIDSet[wxID] = struct{}{}
				}
			}

			// webhook
			if setting.WebhookURL != "" {
				if err := n.sendWebhook(setting.WebhookURL, card); err != nil {
					id := workflowID
					if strings.TrimSpace(id) == "" {
						id = fmt.Sprintf("%d", asset.ID)
					}
					n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error(), card)
				} else {
					id := workflowID
					if strings.TrimSpace(id) == "" {
						id = fmt.Sprintf("%d", asset.ID)
					}
					n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "", card)
				}
			}

			// wechat
			if len(wechatIDSet) == 0 {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", asset.ID)
				}
				n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "no wechat recipients resolved", card)
				continue
			}
			if n.wechatClient == nil {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", asset.ID)
				}
				n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
				continue
			}
			wxIDs := make([]string, 0, len(wechatIDSet))
			for id := range wechatIDSet {
				wxIDs = append(wxIDs, id)
			}
			toUser := strings.Join(wxIDs, "|")
			if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
				id := workflowID
				if strings.TrimSpace(id) == "" {
					id = fmt.Sprintf("%d", asset.ID)
				}
				n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
				continue
			}
			id := workflowID
			if strings.TrimSpace(id) == "" {
				id = fmt.Sprintf("%d", asset.ID)
			}
			n.logNotificationWithCard(setting.ID, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
		}
		return
	}

	// 兼容旧行为：没有配置时仍只通知被分配的员工
	userID := *asset.ResponsibleUserID
	var user model.User
	if err := model.DB.First(&user, userID).Error; err != nil {
		logger.Info("todo notifier: user not found:", "data", userID, "error", err)

		return
	}
	var wxUserID string
	var wxUser model.WxUser
	if err := model.DB.Session(&gorm.Session{Logger: model.DB.Logger.LogMode(0)}).Where("user_id = ?", userID).First(&wxUser).Error; err == nil && wxUser.WxUserID != "" {
		wxUserID = wxUser.WxUserID
	} else {
		wxUserID = user.GetWxUserID()
	}
	if wxUserID == "" {
		id := workflowID
		if strings.TrimSpace(id) == "" {
			id = fmt.Sprintf("%d", asset.ID)
		}
		n.logNotification(0, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, fmt.Sprintf("%d", userID), model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat user not bound")
		return
	}
	cardAction := fmt.Sprintf("%s/assets/%s", n.effectiveBaseURL(), url.PathEscape(strings.TrimSpace(asset.AssetNo)))
	if asset.Status == model.ITAssetStatusPendingAccept && strings.TrimSpace(eventID) != "" {
		cardAction = fmt.Sprintf("%s/asset-receive/%s/%s", n.effectiveBaseURL(), url.PathEscape(strings.TrimSpace(asset.AssetNo)), url.PathEscape(strings.TrimSpace(eventID)))
	}
	card := BuildWeComAssetAssignedCard(asset, eventID, cardAction)
	if n.wechatClient == nil {
		id := workflowID
		if strings.TrimSpace(id) == "" {
			id = fmt.Sprintf("%d", asset.ID)
		}
		n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, wxUserID, model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
		return
	}
	if _, err := n.wechatClient.SendTemplateCard(wxUserID, card); err != nil {
		id := workflowID
		if strings.TrimSpace(id) == "" {
			id = fmt.Sprintf("%d", asset.ID)
		}
		n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, wxUserID, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
	} else {
		id := workflowID
		if strings.TrimSpace(id) == "" {
			id = fmt.Sprintf("%d", asset.ID)
		}
		n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, id, model.RoleEmployee, wxUserID, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
	}
}

func (n *TodoNotifier) createAssetReceiveEvent(asset *model.ITAsset) (string, error) {
	if asset == nil || asset.ID == 0 || asset.ResponsibleUserID == nil {
		return "", fmt.Errorf("invalid asset")
	}
	now := time.Now()
	max := big.NewInt(10000)
	rn, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	eventID := fmt.Sprintf("%s%04d", now.Format("20060102150405"), rn.Int64())
	expiresAt := now.Add(24 * time.Hour)
	record := model.AssetReceiveEvent{
		EventID:      eventID,
		AssetID:      asset.ID,
		TargetUserID: *asset.ResponsibleUserID,
		ExpiresAt:    expiresAt,
	}
	if err := model.DB.Create(&record).Error; err != nil {
		return "", err
	}
	return eventID, nil
}

// NotifyAssetsAssigned 批量通知员工资产分配
func (n *TodoNotifier) NotifyAssetsAssigned(ctx context.Context, assets []*model.ITAsset) {
	if n == nil {
		return
	}
	// 按用户分组
	userAssets := make(map[int64][]*model.ITAsset)
	for _, asset := range assets {
		if asset.ResponsibleUserID != nil {
			userAssets[*asset.ResponsibleUserID] = append(userAssets[*asset.ResponsibleUserID], asset)
		}
	}
	for userID, assetList := range userAssets {
		var wxUser model.WxUser
		if err := model.DB.Where("user_id = ?", userID).First(&wxUser).Error; err != nil || wxUser.WxUserID == "" {
			errMsg := "wechat user not bound"
			if err != nil {
				errMsg = err.Error()
			}
			n.logNotification(0, model.TodoTriggerAssetAssigned, fmt.Sprintf("batch-%d", userID), model.RoleEmployee, fmt.Sprintf("%d", userID), model.NotificationChannelWeChat, model.NotificationStatusFailed, errMsg)
			continue
		}
		var user model.User
		model.DB.First(&user, userID)

		card := BuildWeComAssetsAssignedCard(assetList, n.effectiveBaseURL()+"/assets")
		workflowID := fmt.Sprintf("batch-%d", userID)
		if n.wechatClient == nil {
			n.logNotification(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, wxUser.WxUserID, model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized")
			continue
		}
		if _, err := n.wechatClient.SendTemplateCard(wxUser.WxUserID, card); err != nil {
			logger.Error("todo notifier: failed to notify user  about  assets", "data", userID, len(assetList), "error", err)
			n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, wxUser.WxUserID, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		} else {
			logger.Info("todo notifier: notified user  about  assets", "data", userID, len(assetList))
			n.logNotificationWithCard(0, model.TodoTriggerAssetAssigned, workflowID, model.RoleEmployee, wxUser.WxUserID, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
		}
	}
}

func (n *TodoNotifier) NotifyAssetReceiveConfirmed(ctx context.Context, assetID int64, operatorID int64) {
	if n == nil || assetID <= 0 {
		return
	}
	settings, err := n.loadSettings(model.TodoTriggerAssetReceiveConfirmed)
	if err != nil {
		logger.Error("todo notifier: load settings failed:", "error", err)

		return
	}
	if len(settings) == 0 {
		settings = []*model.TodoNotificationSetting{{
			ID:          0,
			Name:        "(默认)资产领用确认通知",
			TriggerType: model.TodoTriggerAssetReceiveConfirmed,
			Enabled:     true,
			TargetRoles: model.StringList{model.RoleAssetAdmin, model.RoleITEngineer},
		}}
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		return
	}
	operatorName := fmt.Sprintf("%d", operatorID)
	if operatorID > 0 {
		var u model.User
		if err := model.DB.First(&u, operatorID).Error; err == nil {
			operatorName = u.RealName
			if strings.TrimSpace(operatorName) == "" {
				operatorName = u.Username
			}
		}
	}
	assetNoEscaped := url.PathEscape(strings.TrimSpace(asset.AssetNo))
	entityID := n.ensureWorkflowIDForAsset(asset.ID, "")
	card := BuildWeComAssetReceiveConfirmedCard(&asset, operatorName, n.effectiveBaseURL()+"/assets/"+assetNoEscaped)
	n.dispatchAssetReceiveResultCards(ctx, model.TodoTriggerAssetReceiveConfirmed, entityID, settings, &asset, card)
}

func (n *TodoNotifier) NotifyAssetReceiveCanceled(ctx context.Context, assetID int64, operatorID int64) {
	if n == nil || assetID <= 0 {
		return
	}
	settings, err := n.loadSettings(model.TodoTriggerAssetReceiveCanceled)
	if err != nil {
		logger.Error("todo notifier: load settings failed:", "error", err)

		return
	}
	if len(settings) == 0 {
		settings = []*model.TodoNotificationSetting{{
			ID:          0,
			Name:        "(默认)资产领用取消通知",
			TriggerType: model.TodoTriggerAssetReceiveCanceled,
			Enabled:     true,
			TargetRoles: model.StringList{model.RoleAssetAdmin, model.RoleITEngineer},
		}}
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		return
	}
	operatorName := fmt.Sprintf("%d", operatorID)
	if operatorID > 0 {
		var u model.User
		if err := model.DB.First(&u, operatorID).Error; err == nil {
			operatorName = u.RealName
			if strings.TrimSpace(operatorName) == "" {
				operatorName = u.Username
			}
		}
	}
	assetNoEscaped := url.PathEscape(strings.TrimSpace(asset.AssetNo))
	entityID := n.ensureWorkflowIDForAsset(asset.ID, "")
	card := BuildWeComAssetReceiveCanceledCard(&asset, operatorName, n.effectiveBaseURL()+"/assets/"+assetNoEscaped)
	n.dispatchAssetReceiveResultCards(ctx, model.TodoTriggerAssetReceiveCanceled, entityID, settings, &asset, card)
}

func (n *TodoNotifier) dispatchAssetReceiveResultCards(ctx context.Context, triggerType, entityID string, settings []*model.TodoNotificationSetting, asset *model.ITAsset, card util.TemplateCard) {
	_ = ctx
	sent := map[string]struct{}{}
	for _, setting := range settings {
		if setting == nil || !setting.Enabled {
			continue
		}
		roles := []string(setting.TargetRoles)
		if len(roles) == 0 {
			roles = []string{model.RoleAssetAdmin, model.RoleITEngineer}
		}
		roleLabel := strings.Join(roles, ",")
		ids := append([]int64(nil), setting.TargetUserIDs...)
		positionIDs := make([]int64, 0)
		var resolveErr error
		for _, role := range roles {
			var roleIDs []int64
			roleIDs, _, resolveErr = model.ResolveLocationRoleUserIDs(asset.Location, role)
			if resolveErr != nil {
				break
			}
			positionIDs = append(positionIDs, roleIDs...)
		}
		if resolveErr != nil {
			n.logNotificationWithCard(setting.ID, triggerType, entityID, roleLabel, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, resolveErr.Error(), card)
			continue
		}
		if len(positionIDs) > 0 {
			ids = append(ids, positionIDs...)
		} else if asset.ResponsibleDepartmentID != nil {
			for _, role := range roles {
				var roleIDs []int64
				roleIDs, _, resolveErr = model.ResolveDepartmentRoleUserIDs(*asset.ResponsibleDepartmentID, role)
				if resolveErr != nil {
					break
				}
				ids = append(ids, roleIDs...)
			}
		}
		if resolveErr != nil {
			n.logNotificationWithCard(setting.ID, triggerType, entityID, roleLabel, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, resolveErr.Error(), card)
			continue
		}
		localSetting := *setting
		localSetting.TargetRoles = nil
		localSetting.TargetUserIDs = model.Int64List(uniquePositiveIDs(ids))
		recipients, err := n.resolveRecipients(&localSetting, "")
		if err != nil {
			n.logNotificationWithCard(setting.ID, triggerType, entityID, roleLabel, "", model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
			continue
		}
		if setting.WebhookURL != "" {
			if err := n.sendWebhook(setting.WebhookURL, card); err != nil {
				n.logNotification(setting.ID, triggerType, entityID, roleLabel, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusFailed, err.Error())
			} else {
				n.logNotification(setting.ID, triggerType, entityID, roleLabel, setting.WebhookURL, model.NotificationChannelWebhook, model.NotificationStatusSuccess, "")
			}
		}
		toSend := make([]string, 0, len(recipients.WeChatUserIDs))
		for _, wxID := range recipients.WeChatUserIDs {
			if _, exists := sent[wxID]; !exists {
				sent[wxID] = struct{}{}
				toSend = append(toSend, wxID)
			}
		}
		if len(toSend) == 0 {
			continue
		}
		sort.Strings(toSend)
		toUser := strings.Join(toSend, "|")
		if n.wechatClient == nil {
			n.logNotificationWithCard(setting.ID, triggerType, entityID, roleLabel, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, "wechat client not initialized", card)
			continue
		}
		if _, err := n.wechatClient.SendTemplateCard(toUser, card); err != nil {
			n.logNotificationWithCard(setting.ID, triggerType, entityID, roleLabel, toUser, model.NotificationChannelWeChat, model.NotificationStatusFailed, err.Error(), card)
		} else {
			n.logNotificationWithCard(setting.ID, triggerType, entityID, roleLabel, toUser, model.NotificationChannelWeChat, model.NotificationStatusSuccess, "", card)
		}
	}
}

// findWorkflowIDByAsset 尝试根据资产ID查找最近的流程实例（用于通知日志展示流程号）
func (n *TodoNotifier) findWorkflowIDByAsset(assetID int64) string {
	if assetID <= 0 {
		return ""
	}
	var wf model.WorkflowInstance
	if err := model.DB.
		Where("business_id = ?", assetID).
		Order("updated_at DESC").
		First(&wf).Error; err != nil {
		return ""
	}
	return strings.TrimSpace(wf.ID)
}

// ensureWorkflowIDForAsset 优先返回已有流程号，若无则生成新的流程号用于展示
func (n *TodoNotifier) ensureWorkflowIDForAsset(assetID int64, incoming string) string {
	if strings.TrimSpace(incoming) != "" {
		return strings.TrimSpace(incoming)
	}
	if wf := n.findWorkflowIDByAsset(assetID); strings.TrimSpace(wf) != "" {
		return wf
	}
	if id, err := model.GenerateWorkflowID(model.DB); err == nil && strings.TrimSpace(id) != "" {
		return id
	}
	return fmt.Sprintf("%d", assetID)
}

// NotifyAssetReturnRequest 通知资产管理员和IT工程师有归还申请
func (n *TodoNotifier) NotifyAssetReturnRequest(ctx context.Context, asset *model.ITAsset, requester *model.User) {
	if n == nil || asset == nil {
		return
	}
	// 可配置策略：asset_return_created
	settings, err := n.loadSettings(model.TodoTriggerAssetReturnCreated)
	if err != nil {
		logger.Error("todo notifier: load settings failed:", "error", err)

		return
	}
	// 没有配置时，保持旧行为（通知资产管理员+IT工程师）
	if len(settings) == 0 {
		settings = []*model.TodoNotificationSetting{{
			ID:          0,
			Name:        "(默认)资产回收提醒",
			TriggerType: model.TodoTriggerAssetReturnCreated,
			Enabled:     true,
			TargetRoles: model.StringList{model.RoleAssetAdmin, model.RoleITEngineer},
		}}
	}
	requesterName := "-"
	if requester != nil {
		requesterName = requester.RealName
		if strings.TrimSpace(requesterName) == "" {
			requesterName = requester.Username
		}
	}
	card := BuildWeComAssetReturnRequestCard(asset, requesterName, n.effectiveBaseURL()+"/assets")
	forcedSettings := make([]*model.TodoNotificationSetting, 0, len(settings))
	for _, setting := range settings {
		if setting != nil {
			clone := *setting
			clone.TargetRoles = model.StringList{model.RoleAssetAdmin, model.RoleITEngineer}
			forcedSettings = append(forcedSettings, &clone)
		}
	}
	n.dispatchAssetReceiveResultCards(ctx, model.TodoTriggerAssetReturnCreated, fmt.Sprintf("%d", asset.ID), forcedSettings, asset, card)
}
