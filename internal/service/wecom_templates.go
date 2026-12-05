package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
)

// WeComTemplatePreview 企业微信模板预览信息
// NOTE: 用于 /admin/message-queue 统一展示预览样式。
type WeComTemplatePreview struct {
	TriggerType string            `json:"trigger_type"`
	Label       string            `json:"label"`
	Description string            `json:"description"`
	Card        util.TemplateCard `json:"card"`
}

func BuildWeComWorkflowDelegatedFromCard(instance *model.WorkflowInstance, stepName, toUserName, actionURL string) util.TemplateCard {
	if instance == nil {
		return buildWeComTemplateCard("流程已转办", "", nil, actionURL)
	}
	if strings.TrimSpace(toUserName) == "" {
		toUserName = "-"
	}
	horizontal := []util.HorizontalContent{
		{KeyName: "流程ID", Value: instance.ID},
		{KeyName: "流程类型", Value: instance.GetBusinessTypeName()},
		{KeyName: "当前步骤", Value: stepName},
		{KeyName: "转办给", Value: toUserName},
	}
	return buildWeComTemplateCard("流程已转办", "你已将待办转办给他人", horizontal, actionURL)
}

func BuildWeComWorkflowDelegatedToCard(instance *model.WorkflowInstance, stepName, fromUserName, actionURL string) util.TemplateCard {
	if instance == nil {
		return buildWeComTemplateCard("收到转办待办", "", nil, actionURL)
	}
	if strings.TrimSpace(fromUserName) == "" {
		fromUserName = "-"
	}
	horizontal := []util.HorizontalContent{
		{KeyName: "流程ID", Value: instance.ID},
		{KeyName: "流程类型", Value: instance.GetBusinessTypeName()},
		{KeyName: "当前步骤", Value: stepName},
		{KeyName: "转办人", Value: fromUserName},
	}
	return buildWeComTemplateCard("收到转办待办", "请及时处理该流程", horizontal, actionURL)
}

var wecomTemplateLabels = map[string]string{
	model.TodoTriggerImmediate:               "即时提醒",
	model.TodoTriggerOverdue:                 "逾期提醒",
	model.TodoTriggerWarrantyExpiring:        "质保到期提醒",
	model.TodoTriggerPurchaseEntryAssetAdmin: "采购入库-资产接收提醒",
	model.TodoTriggerPurchaseEntryITEngineer: "采购入库-IT确认提醒",
	model.TodoTriggerPurchaseEntryFinance:    "采购入库-财务建卡提醒",
	model.TodoTriggerScrapITEngineer:         "报废-IT评估提醒",
	model.TodoTriggerScrapAssetAdmin:         "报废-资产管理员提醒",
	model.TodoTriggerScrapFinance:            "报废-财务确认提醒",
	model.TodoTriggerScrapPurchase:           "报废-采购处理提醒",
	model.TodoTriggerRepairCreated:           "维修申请提醒",
	model.TodoTriggerUpgradeCreated:          "扩容申请提醒",
	model.TodoTriggerAssetAssigned:           "资产分配提醒",
	model.TodoTriggerAssetReceiveConfirmed:   "资产领用确认提醒",
	model.TodoTriggerAssetReceiveCanceled:    "资产领用取消提醒",
	model.TodoTriggerAssetReturnCreated:      "资产回收提醒",
	model.TodoTriggerTransferCompleted:       "资产转移完成提醒",
	model.TodoTriggerPurchaseEntryCompleted:  "采购入库完成提醒",
	model.TodoTriggerInventoryOverdue:        "盘点任务逾期提醒",
	model.TodoTriggerInventoryAssigned:       "盘点任务下发提醒",
	model.TodoTriggerWorkflowDelegatedFrom:   "流程转办通知-发起人",
	model.TodoTriggerWorkflowDelegatedTo:     "流程转办通知-接收人",
}

// BuildWeComTemplatePreviews returns preview cards aligned with the real WeCom template style.
func BuildWeComTemplatePreviews(baseURL string) []WeComTemplatePreview {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = resolveWeComTemplateBaseURL()
	}
	workflowSample, workflowStep := loadLatestWorkflowSample("", model.WorkflowStatusPending)
	overdueSample, overdueTotal := loadOverdueWorkflowSample()
	purchaseSample, purchaseStep := loadLatestWorkflowSample(model.BusinessTypePurchaseEntry, model.WorkflowStatusPending)
	scrapSample, scrapStep := loadLatestWorkflowSample(model.BusinessTypeScrap, model.WorkflowStatusPending)
	transferSample, transferStep := loadLatestWorkflowSample(model.BusinessTypeTransfer, model.WorkflowStatusCompleted)
	purchaseCompletedSample, _ := loadLatestWorkflowSample(model.BusinessTypePurchaseEntry, model.WorkflowStatusCompleted)
	repairSample, repairAsset, repairApplicant := loadLatestRepairRequest(model.RequestCategoryRepair)
	upgradeSample, upgradeAsset, upgradeApplicant := loadLatestRepairRequest(model.RequestCategoryUpgrade)
	assignedAsset, assignedEventID := loadLatestAssetReceiveEvent()
	confirmedAsset, confirmedOperator := loadLatestAssetFlow(model.FlowTypeAccept)
	canceledAsset, canceledOperator := loadLatestAssetFlow(model.FlowTypeReject)
	returnAsset, returnRequester := loadLatestReturnAsset()
	inventoryAssignedTasks, inventoryAssignee := loadLatestInventoryTasks(false)
	inventoryOverdueTasks, inventoryOverdueAssignee := loadLatestInventoryTasks(true)
	warrantySample, warrantyTotal := loadLatestWarrantyExpiring()
	if assignedAsset == nil {
		assignedAsset = &model.ITAsset{}
		assignedEventID = ""
	}
	if confirmedAsset == nil {
		confirmedAsset = &model.ITAsset{}
	}
	if canceledAsset == nil {
		canceledAsset = &model.ITAsset{}
	}
	if returnAsset == nil {
		returnAsset = &model.ITAsset{}
	}
	if strings.TrimSpace(confirmedOperator) == "" {
		confirmedOperator = "-"
	}
	if strings.TrimSpace(canceledOperator) == "" {
		canceledOperator = "-"
	}
	if strings.TrimSpace(returnRequester) == "" {
		returnRequester = "-"
	}
	templates := []WeComTemplatePreview{
		{
			TriggerType: model.TodoTriggerImmediate,
			Label:       wecomTemplateLabels[model.TodoTriggerImmediate],
			Description: "业务流程进入待办时发送给当前处理角色。",
			Card:        BuildWeComWorkflowCard(workflowSample, workflowStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerOverdue,
			Label:       wecomTemplateLabels[model.TodoTriggerOverdue],
			Description: "待办超时后按配置周期提醒相关角色。",
			Card:        BuildWeComOverdueCard(overdueSample, overdueTotal, baseURL+"/workflow/pending"),
		},
		{
			TriggerType: model.TodoTriggerWarrantyExpiring,
			Label:       wecomTemplateLabels[model.TodoTriggerWarrantyExpiring],
			Description: "质保到期前提醒相关负责人关注。",
			Card:        BuildWeComWarrantyExpiringCard(warrantySample, warrantyTotal, baseURL+"/assets"),
		},
		{
			TriggerType: model.TodoTriggerPurchaseEntryAssetAdmin,
			Label:       wecomTemplateLabels[model.TodoTriggerPurchaseEntryAssetAdmin],
			Description: "采购入库流程进入资产接收步骤时提醒资产管理员。",
			Card:        BuildWeComWorkflowCard(purchaseSample, purchaseStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerPurchaseEntryITEngineer,
			Label:       wecomTemplateLabels[model.TodoTriggerPurchaseEntryITEngineer],
			Description: "采购入库流程进入 IT 确认步骤时提醒 IT 工程师。",
			Card:        BuildWeComWorkflowCard(purchaseSample, purchaseStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerPurchaseEntryFinance,
			Label:       wecomTemplateLabels[model.TodoTriggerPurchaseEntryFinance],
			Description: "采购入库流程进入财务建卡步骤时提醒财务。",
			Card:        BuildWeComWorkflowCard(purchaseSample, purchaseStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerScrapITEngineer,
			Label:       wecomTemplateLabels[model.TodoTriggerScrapITEngineer],
			Description: "报废流程进入 IT 评估步骤时提醒 IT 工程师。",
			Card:        BuildWeComWorkflowCard(scrapSample, scrapStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerScrapAssetAdmin,
			Label:       wecomTemplateLabels[model.TodoTriggerScrapAssetAdmin],
			Description: "报废流程进入资产管理员核对步骤时提醒资产管理员。",
			Card:        BuildWeComWorkflowCard(scrapSample, scrapStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerScrapFinance,
			Label:       wecomTemplateLabels[model.TodoTriggerScrapFinance],
			Description: "报废流程进入财务确认步骤时提醒财务。",
			Card:        BuildWeComWorkflowCard(scrapSample, scrapStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerScrapPurchase,
			Label:       wecomTemplateLabels[model.TodoTriggerScrapPurchase],
			Description: "报废流程进入采购处理步骤时提醒采购。",
			Card:        BuildWeComWorkflowCard(scrapSample, scrapStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerRepairCreated,
			Label:       wecomTemplateLabels[model.TodoTriggerRepairCreated],
			Description: "员工提交维修/扩容申请后通知资产/IT角色。",
			Card:        BuildWeComRepairRequestCard(repairSample, repairAsset, repairApplicant, baseURL+"/workflow/pending"),
		},
		{
			TriggerType: model.TodoTriggerUpgradeCreated,
			Label:       wecomTemplateLabels[model.TodoTriggerUpgradeCreated],
			Description: "员工提交扩容申请后通知资产/IT角色。",
			Card:        BuildWeComRepairRequestCard(upgradeSample, upgradeAsset, upgradeApplicant, baseURL+"/workflow/pending"),
		},
		{
			TriggerType: model.TodoTriggerAssetAssigned,
			Label:       wecomTemplateLabels[model.TodoTriggerAssetAssigned],
			Description: "资产分配后通知员工确认领用。",
			Card:        BuildWeComAssetAssignedCard(assignedAsset, assignedEventID, buildAssetReceiveURL(baseURL, assignedAsset, assignedEventID)),
		},
		{
			TriggerType: model.TodoTriggerInventoryAssigned,
			Label:       wecomTemplateLabels[model.TodoTriggerInventoryAssigned],
			Description: "盘点任务下发给负责人时推送提醒。",
			Card:        BuildWeComInventoryAssignedCard(inventoryAssignedTasks, inventoryAssignee, baseURL+"/workflow/pending?status=pending&tab=inventory&open_inventory=1"),
		},
		{
			TriggerType: model.TodoTriggerInventoryOverdue,
			Label:       wecomTemplateLabels[model.TodoTriggerInventoryOverdue],
			Description: "盘点任务逾期时提醒负责人及时处理。",
			Card:        BuildWeComInventoryOverdueCard(inventoryOverdueTasks, inventoryOverdueAssignee, baseURL+"/workflow/pending?status=pending&tab=inventory"),
		},
		{
			TriggerType: model.TodoTriggerAssetReceiveConfirmed,
			Label:       wecomTemplateLabels[model.TodoTriggerAssetReceiveConfirmed],
			Description: "员工确认领用后通知资产/IT角色。",
			Card:        BuildWeComAssetReceiveConfirmedCard(confirmedAsset, confirmedOperator, buildAssetDetailURL(baseURL, confirmedAsset)),
		},
		{
			TriggerType: model.TodoTriggerAssetReceiveCanceled,
			Label:       wecomTemplateLabels[model.TodoTriggerAssetReceiveCanceled],
			Description: "员工取消领用后通知资产/IT角色。",
			Card:        BuildWeComAssetReceiveCanceledCard(canceledAsset, canceledOperator, buildAssetDetailURL(baseURL, canceledAsset)),
		},
		{
			TriggerType: model.TodoTriggerAssetReturnCreated,
			Label:       wecomTemplateLabels[model.TodoTriggerAssetReturnCreated],
			Description: "员工提交资产归还申请后通知资产/IT角色。",
			Card:        BuildWeComAssetReturnRequestCard(returnAsset, returnRequester, baseURL+"/assets"),
		},
		{
			TriggerType: model.TodoTriggerTransferCompleted,
			Label:       wecomTemplateLabels[model.TodoTriggerTransferCompleted],
			Description: "资产转移完成后通知资产管理员与 IT 工程师。",
			Card:        BuildWeComWorkflowCard(transferSample, transferStep, baseURL+"/workflow/pending", false),
		},
		{
			TriggerType: model.TodoTriggerPurchaseEntryCompleted,
			Label:       wecomTemplateLabels[model.TodoTriggerPurchaseEntryCompleted],
			Description: "采购入库流程完成后通知相关角色。",
			Card:        BuildWeComPurchaseEntryCompletedCard(purchaseCompletedSample, baseURL+"/workflow/pending"),
		},
	}
	for i := range templates {
		if strings.TrimSpace(templates[i].Label) == "" {
			templates[i].Label = templates[i].TriggerType
		}
		if strings.TrimSpace(templates[i].Card.CardType) == "" || templates[i].Card.Source == nil {
			templates[i].Card = util.NormalizeTemplateCard(templates[i].Card)
		}
		if lastCard := loadLatestWeComCard(templates[i].TriggerType); lastCard != nil {
			templates[i].Card = *lastCard
		}
	}
	return templates
}

func loadLatestWeComCard(triggerType string) *util.TemplateCard {
	if model.DB == nil || strings.TrimSpace(triggerType) == "" {
		return nil
	}
	query := model.DB.Where("trigger_type = ? AND channel = ? AND card_payload <> ''", triggerType, model.NotificationChannelWeChat)
	var log model.NotificationLog
	if err := query.Where("status = ?", model.NotificationStatusSuccess).Order("created_at DESC, id DESC").First(&log).Error; err != nil {
		if err := query.Order("created_at DESC, id DESC").First(&log).Error; err != nil {
			return nil
		}
	}
	if strings.TrimSpace(log.CardPayload) == "" {
		return nil
	}
	var card util.TemplateCard
	if err := json.Unmarshal([]byte(log.CardPayload), &card); err != nil {
		return nil
	}
	card = util.NormalizeTemplateCard(card)
	return &card
}

func loadLatestWorkflowSample(businessType, status string) (*model.WorkflowInstance, string) {
	if model.DB == nil {
		return nil, ""
	}
	query := model.DB.Preload("Initiator")
	if strings.TrimSpace(businessType) != "" {
		query = query.Where("business_type = ?", businessType)
	}
	if strings.TrimSpace(status) != "" {
		query = query.Where("status = ?", status)
	}
	var instance model.WorkflowInstance
	if err := query.Order("updated_at DESC").First(&instance).Error; err != nil {
		return nil, ""
	}
	stepName := strings.TrimSpace(model.GetWorkflowStepName(instance.BusinessType, instance.CurrentStep))
	if stepName == "" {
		stepName = fmt.Sprintf("步骤%d", instance.CurrentStep)
	}
	return &instance, stepName
}

func loadOverdueWorkflowSample() (model.WorkflowInstance, int) {
	if model.DB == nil {
		return model.WorkflowInstance{}, 0
	}
	var total int64
	model.DB.Model(&model.WorkflowInstance{}).Where("status = ?", model.WorkflowStatusPending).Count(&total)
	var instance model.WorkflowInstance
	if err := model.DB.Where("status = ?", model.WorkflowStatusPending).Order("updated_at DESC").First(&instance).Error; err != nil {
		return model.WorkflowInstance{}, int(total)
	}
	return instance, int(total)
}

func loadLatestRepairRequest(category string) (*model.ITRepairOrder, *model.ITAsset, *model.User) {
	if model.DB == nil {
		return nil, nil, nil
	}
	query := model.DB
	if strings.TrimSpace(category) != "" {
		query = query.Where("request_category = ?", category)
	}
	var repair model.ITRepairOrder
	if err := query.Order("created_at DESC").First(&repair).Error; err != nil {
		return nil, nil, nil
	}
	var asset model.ITAsset
	if repair.AssetID > 0 {
		_ = model.DB.First(&asset, repair.AssetID).Error
	}
	var applicant model.User
	if repair.ApplicantID > 0 {
		_ = model.DB.First(&applicant, repair.ApplicantID).Error
	}
	return &repair, &asset, &applicant
}

func loadLatestInventoryTasks(overdue bool) ([]model.InventoryTask, *model.User) {
	if model.DB == nil {
		return nil, nil
	}
	query := model.DB.Preload("Plan").Preload("Asset").Preload("Assignee")
	if overdue {
		query = query.Where("due_date < ?", time.Now())
	}
	var first model.InventoryTask
	if err := query.Order("due_date DESC").First(&first).Error; err != nil {
		return nil, nil
	}
	assigneeID := first.AssigneeID
	if assigneeID == 0 {
		return []model.InventoryTask{first}, first.Assignee
	}
	var tasks []model.InventoryTask
	query = model.DB.Preload("Plan").Preload("Asset").Preload("Assignee").Where("assignee_id = ?", assigneeID)
	if overdue {
		query = query.Where("due_date < ?", time.Now())
	}
	if err := query.Order("due_date DESC").Limit(10).Find(&tasks).Error; err != nil || len(tasks) == 0 {
		return []model.InventoryTask{first}, first.Assignee
	}
	return tasks, first.Assignee
}

func loadLatestWarrantyExpiring() (WarrantyExpiringItem, int) {
	if model.DB == nil {
		return WarrantyExpiringItem{}, 0
	}
	var assets []model.ITAsset
	if err := model.DB.Find(&assets).Error; err != nil {
		return WarrantyExpiringItem{}, 0
	}
	now := time.Now()
	deadline := now.AddDate(0, 0, 90)
	items := make([]WarrantyExpiringItem, 0)
	for _, asset := range assets {
		end := effectiveWarrantyEnd(asset)
		if end == nil {
			continue
		}
		if end.Before(now) || end.After(deadline) {
			continue
		}
		days := int(end.Sub(now).Hours() / 24)
		if days < 0 {
			days = 0
		}
		item := WarrantyExpiringItem{End: *end, Days: days}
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
			ID:                      asset.ID,
			AssetNo:                 asset.AssetNo,
			Name:                    asset.Name,
			WarrantyYears:           asset.WarrantyYears,
			WarrantyEnd:             asset.WarrantyEndDate,
			PurchaseDate:            asset.PurchaseDate,
			CreatedAt:               asset.CreatedAt,
			ResponsibleUserID:       asset.ResponsibleUserID,
			ResponsibleDepartmentID: asset.ResponsibleDepartmentID,
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return WarrantyExpiringItem{}, 0
	}
	sort.Slice(items, func(i, j int) bool { return items[i].End.Before(items[j].End) })
	return items[0], len(items)
}

func effectiveWarrantyEnd(asset model.ITAsset) *time.Time {
	if asset.WarrantyEndDate != nil {
		return asset.WarrantyEndDate
	}
	if asset.WarrantyYears <= 0 {
		return nil
	}
	if asset.PurchaseDate != nil {
		end := asset.PurchaseDate.AddDate(asset.WarrantyYears, 0, 0)
		return &end
	}
	if !asset.CreatedAt.IsZero() {
		end := asset.CreatedAt.AddDate(asset.WarrantyYears, 0, 0)
		return &end
	}
	return nil
}

func loadLatestAssetReceiveEvent() (*model.ITAsset, string) {
	if model.DB == nil {
		return nil, ""
	}
	var event model.AssetReceiveEvent
	if err := model.DB.Order("created_at DESC").First(&event).Error; err != nil {
		return nil, ""
	}
	var asset model.ITAsset
	if err := model.DB.First(&asset, event.AssetID).Error; err != nil {
		return nil, event.EventID
	}
	return &asset, event.EventID
}

func loadLatestAssetFlow(flowType string) (*model.ITAsset, string) {
	if model.DB == nil {
		return nil, ""
	}
	var flow model.ITAssetFlow
	if err := model.DB.Where("flow_type = ?", flowType).Order("created_at DESC").First(&flow).Error; err != nil {
		return nil, ""
	}
	var asset model.ITAsset
	if flow.AssetID > 0 {
		_ = model.DB.First(&asset, flow.AssetID).Error
	}
	operatorName := ""
	if flow.OperatorID > 0 {
		var operator model.User
		if err := model.DB.First(&operator, flow.OperatorID).Error; err == nil {
			operatorName = strings.TrimSpace(operator.RealName)
			if operatorName == "" {
				operatorName = strings.TrimSpace(operator.Username)
			}
		}
	}
	return &asset, operatorName
}

func loadLatestReturnAsset() (*model.ITAsset, string) {
	if model.DB == nil {
		return nil, ""
	}
	var asset model.ITAsset
	if err := model.DB.Where("status = ?", model.ITAssetStatusPendingReturn).Order("return_requested_at DESC").First(&asset).Error; err != nil {
		return nil, ""
	}
	requesterName := ""
	if asset.ReturnRequestedByID != nil {
		var user model.User
		if err := model.DB.First(&user, *asset.ReturnRequestedByID).Error; err == nil {
			requesterName = strings.TrimSpace(user.RealName)
			if requesterName == "" {
				requesterName = strings.TrimSpace(user.Username)
			}
		}
	}
	return &asset, requesterName
}

func buildAssetReceiveURL(baseURL string, asset *model.ITAsset, eventID string) string {
	if asset == nil {
		return baseURL + "/assets"
	}
	assetNo := url.PathEscape(strings.TrimSpace(asset.AssetNo))
	if strings.TrimSpace(eventID) == "" {
		return baseURL + "/assets/" + assetNo
	}
	return fmt.Sprintf("%s/asset-receive/%s/%s", baseURL, assetNo, url.PathEscape(strings.TrimSpace(eventID)))
}

func buildAssetDetailURL(baseURL string, asset *model.ITAsset) string {
	if asset == nil {
		return baseURL + "/assets"
	}
	assetNo := url.PathEscape(strings.TrimSpace(asset.AssetNo))
	return baseURL + "/assets/" + assetNo
}

func buildWeComTemplateCard(title, subtitle string, rows []util.HorizontalContent, actionURL string) util.TemplateCard {
	card := util.TemplateCard{
		MainTitle: &util.MainTitle{
			Title: title,
		},
		SubTitleText:          subtitle,
		HorizontalContentList: rows,
	}
	if strings.TrimSpace(actionURL) != "" {
		card.CardAction = &util.CardAction{Type: 1, URL: actionURL}
	}
	return util.NormalizeTemplateCard(card)
}

type WarrantyExpiringItem struct {
	Asset struct {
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
	End  time.Time
	Days int
}

func BuildWeComWorkflowCard(instance *model.WorkflowInstance, stepName, actionURL string, overdue bool) util.TemplateCard {
	if instance == nil {
		return buildWeComTemplateCard("新的待办", "", nil, actionURL)
	}
	title := fmt.Sprintf("%s待办：%s", map[bool]string{true: "逾期", false: ""}[overdue], instance.GetBusinessTypeName())
	if !overdue {
		title = fmt.Sprintf("新的待办：%s", instance.GetBusinessTypeName())
	}
	subTitle := fmt.Sprintf("当前步骤：%s", stepName)
	if overdue {
		subTitle = fmt.Sprintf("%s · 已超时", stepName)
	}
	horizontal := []util.HorizontalContent{
		{KeyName: "流程ID", Value: instance.ID},
		{KeyName: "发起人", Value: instance.InitiatorName()},
		{KeyName: "创建时间", Value: instance.CreatedAt.Format("2006-01-02 15:04")},
	}
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComOverdueCard(sample model.WorkflowInstance, total int, actionURL string) util.TemplateCard {
	title := fmt.Sprintf("逾期待办 %d 条", total)
	subTitle := fmt.Sprintf("最近超时流程：%s · 步骤%d", sample.GetBusinessTypeName(), sample.CurrentStep)
	horizontal := []util.HorizontalContent{
		{KeyName: "最新超时", Value: sample.UpdatedAt.Format("2006-01-02 15:04")},
		{KeyName: "流程ID", Value: sample.ID},
	}
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComInventoryOverdueCard(tasks []model.InventoryTask, assignee *model.User, actionURL string) util.TemplateCard {
	total := len(tasks)
	assigneeName := "-"
	if assignee != nil {
		assigneeName = strings.TrimSpace(assignee.RealName)
		if assigneeName == "" {
			assigneeName = strings.TrimSpace(assignee.Username)
		}
	}
	if total == 0 {
		return buildWeComTemplateCard(
			"盘点任务逾期 · 0 条",
			fmt.Sprintf("%s 需尽快处理", assigneeName),
			[]util.HorizontalContent{
				{KeyName: "计划", Value: "-"},
				{KeyName: "资产", Value: "0 条资产"},
				{KeyName: "截止日期", Value: "-"},
			},
			actionURL,
		)
	}
	title := fmt.Sprintf("盘点任务逾期 · %d 条", total)
	subTitle := fmt.Sprintf("%s 需尽快处理", assigneeName)
	first := tasks[0]
	planName := ""
	if first.Plan != nil {
		planName = first.Plan.Name
	}
	assetName := ""
	if first.Asset != nil {
		assetName = fmt.Sprintf("%s (%s)", weComAssetDisplayName(first.Asset), first.Asset.AssetNo)
	}
	assetSummary := fmt.Sprintf("%d 条资产", total)
	if assetName != "" {
		assetSummary = fmt.Sprintf("%s · %s", assetSummary, assetName)
	}
	dueDate := "-"
	if !first.DueDate.IsZero() {
		dueDate = first.DueDate.Format("2006-01-02")
	}
	horizontal := []util.HorizontalContent{
		{KeyName: "计划", Value: planName},
		{KeyName: "资产", Value: assetSummary},
		{KeyName: "截止日期", Value: dueDate},
	}
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComInventoryAssignedCard(tasks []model.InventoryTask, assignee *model.User, actionURL string) util.TemplateCard {
	if len(tasks) == 0 {
		// Return empty card when no tasks
		return util.TemplateCard{}
	}
	total := len(tasks)
	if total == 0 {
		total = 1
	}
	title := "新的盘点任务"
	assigneeName := "-"
	if assignee != nil {
		assigneeName = strings.TrimSpace(assignee.RealName)
		if assigneeName == "" {
			assigneeName = strings.TrimSpace(assignee.Username)
		}
	}
	subTitle := fmt.Sprintf("%s 收到新的盘点任务", assigneeName)
	first := tasks[0]
	planName := ""
	if first.Plan != nil {
		planName = first.Plan.Name
	}
	assetSummary := fmt.Sprintf("%d 条资产", total)
	dueDate := "-"
	if !first.DueDate.IsZero() {
		dueDate = first.DueDate.Format("2006-01-02")
	}
	horizontal := []util.HorizontalContent{
		{KeyName: "计划", Value: planName},
		{KeyName: "资产", Value: assetSummary},
		{KeyName: "截止日期", Value: dueDate},
	}
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComRepairRequestCard(repair *model.ITRepairOrder, asset *model.ITAsset, applicant *model.User, actionURL string) util.TemplateCard {
	categoryName := "维修"
	if repair != nil && repair.RequestCategory == model.RequestCategoryUpgrade {
		categoryName = "扩容"
	}
	assetName := "-"
	assetNo := "-"
	if asset != nil {
		assetName = weComAssetDisplayName(asset)
		assetNo = asset.AssetNo
	}
	applicantName := "-"
	if applicant != nil {
		applicantName = strings.TrimSpace(applicant.RealName)
		if applicantName == "" {
			applicantName = strings.TrimSpace(applicant.Username)
		}
	}
	createdAt := time.Now()
	if repair != nil && !repair.CreatedAt.IsZero() {
		createdAt = repair.CreatedAt
	}
	fault := ""
	if repair != nil {
		fault = repair.FaultDescription
	}
	return buildWeComTemplateCard(
		fmt.Sprintf("新的%s申请", categoryName),
		fmt.Sprintf("资产：%s (%s)", assetName, assetNo),
		[]util.HorizontalContent{{KeyName: "申请人", Value: applicantName}, {KeyName: "描述", Value: fault}, {KeyName: "申请时间", Value: createdAt.Format("2006-01-02 15:04")}},
		actionURL,
	)
}

func BuildWeComPurchaseEntryCompletedCard(instance *model.WorkflowInstance, actionURL string) util.TemplateCard {
	workflowNo := "-"
	initiator := "-"
	if instance != nil {
		workflowNo = instance.DisplayNo()
		initiator = instance.InitiatorName()
	}
	return buildWeComTemplateCard(
		"采购入库已完成",
		fmt.Sprintf("流程#%s 已完成（财务建卡完成）", workflowNo),
		[]util.HorizontalContent{{KeyName: "流程编号", Value: workflowNo}, {KeyName: "发起人", Value: initiator}, {KeyName: "完成时间", Value: time.Now().Format("2006-01-02 15:04")}},
		actionURL,
	)
}

func BuildWeComWarrantyExpiringCard(sample WarrantyExpiringItem, total int, actionURL string) util.TemplateCard {
	title := fmt.Sprintf("质保即将到期 %d 台", total)
	subTitle := fmt.Sprintf("最早到期：%s · %s", sample.Asset.AssetNo, sample.End.Format("2006-01-02"))
	horizontal := []util.HorizontalContent{
		{KeyName: "最早到期", Value: sample.End.Format("2006-01-02")},
		{KeyName: "剩余天数", Value: fmt.Sprintf("%d 天", sample.Days)},
		{KeyName: "资产编号", Value: sample.Asset.AssetNo},
	}
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func buildWeComAssetListRows(assets []*model.ITAsset) []util.HorizontalContent {
	if len(assets) == 0 {
		return []util.HorizontalContent{
			{KeyName: "资产编号", Value: "-"},
			{KeyName: "资产名称", Value: "-"},
			{KeyName: "品牌型号", Value: "-"},
		}
	}
	rows := make([]util.HorizontalContent, 0, len(assets)*3)
	for _, asset := range assets {
		if asset == nil {
			rows = append(rows,
				util.HorizontalContent{KeyName: "资产编号", Value: "-"},
				util.HorizontalContent{KeyName: "资产名称", Value: "-"},
				util.HorizontalContent{KeyName: "品牌型号", Value: "-"},
			)
			continue
		}
		brand := strings.TrimSpace(asset.Brand)
		modelName := strings.TrimSpace(asset.Model)
		brandModel := strings.TrimSpace(strings.Join([]string{brand, modelName}, " "))
		if brandModel == "" {
			brandModel = "-"
		}
		rows = append(rows,
			util.HorizontalContent{KeyName: "资产编号", Value: asset.AssetNo},
			util.HorizontalContent{KeyName: "资产名称", Value: weComAssetDisplayName(asset)},
			util.HorizontalContent{KeyName: "品牌型号", Value: brandModel},
		)
	}
	return rows
}

func weComAssetDisplayName(asset *model.ITAsset) string {
	if asset == nil {
		return "-"
	}
	if modelName := strings.TrimSpace(asset.Model); modelName != "" {
		return modelName
	}
	if name := strings.TrimSpace(asset.Name); name != "" {
		return name
	}
	return "-"
}

func BuildWeComAssetsReceiveCard(assets []*model.ITAsset, batchEventID, actionURL string) util.TemplateCard {
	title := fmt.Sprintf("资产分配确认（%d件）", len(assets))
	subTitle := "点击确认/拒绝，支持批量处理"
	horizontal := buildWeComAssetListRows(assets)
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComAssetsAssignedCard(assets []*model.ITAsset, actionURL string) util.TemplateCard {
	title := fmt.Sprintf("资产分配通知（%d件）", len(assets))
	subTitle := "您有新的资产已分配，请查收"
	horizontal := buildWeComAssetListRows(assets)
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComAssetAssignedCard(asset *model.ITAsset, eventID, actionURL string) util.TemplateCard {
	if asset != nil && asset.Status == model.ITAssetStatusPendingAccept && strings.TrimSpace(eventID) != "" {
		horizontal := []util.HorizontalContent{
			{KeyName: "资产编号", Value: asset.AssetNo},
			{KeyName: "资产名称", Value: weComAssetDisplayName(asset)},
			{KeyName: "品牌型号", Value: fmt.Sprintf("%s %s", asset.Brand, asset.Model)},
		}
		if asset.PendingLocation != "" {
			horizontal = append(horizontal, util.HorizontalContent{KeyName: "存放位置", Value: asset.PendingLocation})
		}
		return buildWeComTemplateCard(
			"资产分配确认",
			"您有新的资产待确认领用，点击打开确认页面",
			horizontal,
			actionURL,
		)
	}
	title := "资产分配通知"
	subTitle := "您有新的资产已分配，请查收"
	horizontal := []util.HorizontalContent{
		{KeyName: "资产编号", Value: asset.AssetNo},
		{KeyName: "资产名称", Value: weComAssetDisplayName(asset)},
		{KeyName: "品牌型号", Value: fmt.Sprintf("%s %s", asset.Brand, asset.Model)},
	}
	if asset.Location != "" {
		horizontal = append(horizontal, util.HorizontalContent{KeyName: "存放位置", Value: asset.Location})
	}
	return buildWeComTemplateCard(title, subTitle, horizontal, actionURL)
}

func BuildWeComAssetReceiveConfirmedCard(asset *model.ITAsset, operatorName, actionURL string) util.TemplateCard {
	return buildWeComTemplateCard(
		"资产领用已确认",
		fmt.Sprintf("%s 已确认领用资产", operatorName),
		[]util.HorizontalContent{{KeyName: "资产编号", Value: asset.AssetNo}, {KeyName: "资产名称", Value: weComAssetDisplayName(asset)}, {KeyName: "确认人", Value: operatorName}, {KeyName: "时间", Value: time.Now().Format("2006-01-02 15:04")}},
		actionURL,
	)
}

func BuildWeComAssetReceiveCanceledCard(asset *model.ITAsset, operatorName, actionURL string) util.TemplateCard {
	return buildWeComTemplateCard(
		"资产领用已取消",
		fmt.Sprintf("%s 已取消领用资产", operatorName),
		[]util.HorizontalContent{{KeyName: "资产编号", Value: asset.AssetNo}, {KeyName: "资产名称", Value: weComAssetDisplayName(asset)}, {KeyName: "操作人", Value: operatorName}, {KeyName: "时间", Value: time.Now().Format("2006-01-02 15:04")}},
		actionURL,
	)
}

func BuildWeComAssetReturnRequestCard(asset *model.ITAsset, requesterName, actionURL string) util.TemplateCard {
	subTitle := fmt.Sprintf("%s 申请归还资产，请及时处理", requesterName)
	horizontal := []util.HorizontalContent{
		{KeyName: "资产编号", Value: asset.AssetNo},
		{KeyName: "资产名称", Value: weComAssetDisplayName(asset)},
		{KeyName: "申请人", Value: requesterName},
	}
	if asset.ReturnRequestRemark != "" {
		horizontal = append(horizontal, util.HorizontalContent{KeyName: "备注", Value: asset.ReturnRequestRemark})
	}
	return buildWeComTemplateCard("资产归还申请", subTitle, horizontal, actionURL)
}

func resolveWeComTemplateBaseURL() string {
	if v, err := model.GetSettingValue("server.base_url"); err == nil {
		v = strings.TrimSpace(v)
		if v != "" {
			return strings.TrimRight(v, "/")
		}
	}
	if cfg := config.GetConfig(); cfg != nil {
		baseURL := strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
		return strings.TrimRight(baseURL, "/")
	}
	return ""
}
