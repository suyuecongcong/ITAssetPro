package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"

	chromem "github.com/philippgille/chromem-go"
)

// VectorSyncScheduler manages periodic vector database synchronization.
type VectorSyncScheduler struct {
	mu       sync.Mutex
	cancel   context.CancelFunc
	running  atomic.Bool
	lastRun  time.Time
	lastErr  error
	settings *model.VectorSyncSettings
}

var (
	vectorSyncScheduler     *VectorSyncScheduler
	vectorSyncSchedulerOnce sync.Once
)

// InitVectorSyncScheduler creates and optionally starts the sync scheduler.
func InitVectorSyncScheduler(ctx context.Context) {
	vectorSyncSchedulerOnce.Do(func() {
		vectorSyncScheduler = &VectorSyncScheduler{}
		settings, err := model.LoadVectorSyncSettings()
		if err != nil {
			logger.Error("[VectorSync] 加载同步设置失败:", "error", err)

			return
		}
		vectorSyncScheduler.settings = settings
		if settings.Enabled {
			vectorSyncScheduler.start(ctx)
		}
	})
}

// GetVectorSyncScheduler returns the singleton scheduler.
func GetVectorSyncScheduler() *VectorSyncScheduler {
	return vectorSyncScheduler
}

func (s *VectorSyncScheduler) start(parentCtx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	s.cancel = cancel
	go s.loop(ctx)
}

func (s *VectorSyncScheduler) loop(ctx context.Context) {
	settings := s.settings
	if settings == nil {
		return
	}

	var ticker *time.Ticker
	if settings.Mode == "interval" {
		d := time.Duration(settings.IntervalMinutes) * time.Minute
		if d < time.Minute {
			d = 30 * time.Minute
		}
		ticker = time.NewTicker(d)
	} else {
		// daily mode: check every minute
		ticker = time.NewTicker(1 * time.Minute)
	}
	defer ticker.Stop()

	logger.Info("[VectorSync] 调度器已启动 mode=", "data", settings.Mode)

	for {
		select {
		case <-ctx.Done():
			logger.Info("[VectorSync] 调度器已停止")

			return
		case t := <-ticker.C:
			if settings.Mode == "daily" {
				target := settings.DailyTime
				now := t.Format("15:04")
				if now != target {
					continue
				}
			}
			s.runSync(ctx)
		}
	}
}

// ReloadSettings updates settings and restarts the scheduler.
func (s *VectorSyncScheduler) ReloadSettings(parentCtx context.Context, settings *model.VectorSyncSettings) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.settings = settings
	s.mu.Unlock()

	if settings.Enabled {
		s.start(parentCtx)
	}
}

// ManualRun triggers an immediate sync.
func (s *VectorSyncScheduler) ManualRun(ctx context.Context) (map[string]interface{}, error) {
	if s.running.Load() {
		return nil, fmt.Errorf("同步任务正在执行中")
	}
	result := s.runSync(ctx)
	return result, s.lastErr
}

// Status returns the scheduler status.
func (s *VectorSyncScheduler) Status() map[string]interface{} {
	return map[string]interface{}{
		"running":  s.running.Load(),
		"last_run": s.lastRun,
		"last_err": fmt.Sprintf("%v", s.lastErr),
		"settings": s.settings,
	}
}

func syncWithLog(ctx context.Context, key, label string, fn func(context.Context) (int, error), results map[string]interface{}, syncErrors *[]string) {
	stepStart := time.Now()
	AppLog("vector_sync", fmt.Sprintf("%s 开始同步...", label))
	count, err := fn(ctx)
	results[key] = count
	if err != nil {
		*syncErrors = append(*syncErrors, key+": "+err.Error())
		AppLog("vector_sync", fmt.Sprintf("%s 同步失败: %v", label, err))
		return
	}
	AppLog("vector_sync", fmt.Sprintf("%s 同步完成: %d 条，耗时=%s", label, count, time.Since(stepStart)))
}

func (s *VectorSyncScheduler) runSync(ctx context.Context) map[string]interface{} {
	if !s.running.CompareAndSwap(false, true) {
		return nil
	}
	defer s.running.Store(false)

	start := time.Now()
	logger.Info("[VectorSync] 开始同步...")

	if cfg := config.GetConfig(); cfg != nil {
		embType := strings.TrimSpace(cfg.AI.EmbeddingType)
		if embType == "" {
			embType = "local"
		}
		AppLog("vector_sync", fmt.Sprintf("同步启动: 嵌入模式=%s model=%s base=%s", embType, cfg.AI.Vector.Model, cfg.AI.Vector.BaseURL))
	}

	settings := s.settings
	if settings == nil {
		settings, _ = model.LoadVectorSyncSettings()
	}
	if settings == nil {
		settings = &model.VectorSyncSettings{
			SyncAssets: true, SyncFlows: true, SyncRepairs: true,
			SyncKnowledge: true, SyncLogs: true,
			SyncOperationLogs: true, SyncMessageQueue: true, SyncInventory: true,
			SyncToolDefs: true, SyncAppSettings: true,
			SyncSuppliers: true, SyncDepartments: true,
			SyncUsers:           true,
			SyncAssetCategories: true,
			SyncWorkflows:       true, SyncWorkflowSteps: true, SyncWorkflowTemplates: true,
			SyncAssetSnapshots: true,
			SyncReceiveEvents:  true, SyncReceiveBatches: true,
			SyncWecomSyncLogs: true, SyncWxUsers: true, SyncWxMessages: true,
			SyncTodoSettings:    true,
			SyncSessionTokens:   true,
			SyncDeptManagers:    true,
			SyncDeptITEngineers: true,
			SyncInventoryTasks:  true,
			SyncVectorDocuments: true,
		}
	}

	results := map[string]interface{}{}
	var syncErrors []string
	if cleaned, err := cleanupLegacyChatVectors(ctx); err != nil {
		logger.Error("[VectorSync] 清理历史聊天向量失败:", "error", err)

	} else if cleaned > 0 {
		results["chat_vectors_cleanup"] = cleaned
	}

	if settings.SyncAssets {
		syncWithLog(ctx, "assets", "资产数据", syncAssetsToChromem, results, &syncErrors)
	}

	if settings.SyncFlows {
		syncWithLog(ctx, "asset_flows", "资产流转", syncAssetFlowsToChromem, results, &syncErrors)
	}

	if settings.SyncRepairs {
		syncWithLog(ctx, "repairs", "维修记录", syncRepairsToChromem, results, &syncErrors)
	}

	if settings.SyncKnowledge {
		syncWithLog(ctx, "knowledge", "知识库", syncKnowledgeToChromem, results, &syncErrors)
	}

	if settings.SyncOperationLogs {
		syncWithLog(ctx, "operation_logs", "操作日志", syncOperationLogsToChromem, results, &syncErrors)
	}

	if settings.SyncMessageQueue {
		syncWithLog(ctx, "notification_logs", "消息队列日志", syncNotificationLogsToChromem, results, &syncErrors)
	}

	if settings.SyncInventory {
		syncWithLog(ctx, "inventory", "盘点记录", syncInventoryToChromem, results, &syncErrors)
	}

	if settings.SyncToolDefs {
		syncWithLog(ctx, "tool_definitions", "工具定义", syncToolDefinitionsToChromem, results, &syncErrors)
	}

	if settings.SyncAppSettings {
		syncWithLog(ctx, "app_settings", "系统设置", syncAppSettingsToChromem, results, &syncErrors)
	}

	if settings.SyncSuppliers {
		syncWithLog(ctx, "suppliers", "供应商", syncSuppliersToChromem, results, &syncErrors)
	}

	if settings.SyncDepartments {
		syncWithLog(ctx, "departments", "部门", syncDepartmentsToChromem, results, &syncErrors)
	}

	if settings.SyncUsers {
		syncWithLog(ctx, "users", "用户", syncUsersToChromem, results, &syncErrors)
	}

	if settings.SyncAssetCategories {
		syncWithLog(ctx, "asset_categories", "资产分类", syncAssetCategoriesToChromem, results, &syncErrors)
	}

	if settings.SyncWorkflows {
		syncWithLog(ctx, "workflows", "工作流", syncWorkflowsToChromem, results, &syncErrors)
	}

	if settings.SyncWorkflowSteps {
		syncWithLog(ctx, "workflow_steps", "工作流步骤", syncWorkflowStepsToChromem, results, &syncErrors)
	}

	if settings.SyncWorkflowTemplates {
		syncWithLog(ctx, "workflow_templates", "工作流模板", syncWorkflowTemplatesToChromem, results, &syncErrors)
	}

	if settings.SyncAssetSnapshots {
		syncWithLog(ctx, "asset_snapshots", "资产快照", syncAssetSnapshotsToChromem, results, &syncErrors)
	}

	if settings.SyncReceiveEvents {
		syncWithLog(ctx, "asset_receive_events", "资产领用事件", syncReceiveEventsToChromem, results, &syncErrors)
	}

	if settings.SyncReceiveBatches {
		syncWithLog(ctx, "asset_receive_batches", "资产批量领用", syncReceiveBatchEventsToChromem, results, &syncErrors)
	}

	if settings.SyncWecomSyncLogs {
		count, err := syncWecomSyncLogsToChromem(ctx)
		results["wecom_sync_logs"] = count
		if err != nil {
			syncErrors = append(syncErrors, "wecom_sync_logs: "+err.Error())
		}
	}

	if settings.SyncWxUsers {
		count, err := syncWxUsersToChromem(ctx)
		results["wx_users"] = count
		if err != nil {
			syncErrors = append(syncErrors, "wx_users: "+err.Error())
		}
	}

	if settings.SyncWxMessages {
		count, err := syncWxMessagesToChromem(ctx)
		results["wx_messages"] = count
		if err != nil {
			syncErrors = append(syncErrors, "wx_messages: "+err.Error())
		}
	}

	if settings.SyncTodoSettings {
		count, err := syncTodoSettingsToChromem(ctx)
		results["todo_settings"] = count
		if err != nil {
			syncErrors = append(syncErrors, "todo_settings: "+err.Error())
		}
	}

	if settings.SyncSessionTokens {
		count, err := syncSessionTokensToChromem(ctx)
		results["session_tokens"] = count
		if err != nil {
			syncErrors = append(syncErrors, "session_tokens: "+err.Error())
		}
	}

	if settings.SyncDeptManagers {
		count, err := syncDepartmentManagersToChromem(ctx)
		results["department_managers"] = count
		if err != nil {
			syncErrors = append(syncErrors, "department_managers: "+err.Error())
		}
	}

	if settings.SyncDeptITEngineers {
		count, err := syncDepartmentITEngineersToChromem(ctx)
		results["department_it_engineers"] = count
		if err != nil {
			syncErrors = append(syncErrors, "department_it_engineers: "+err.Error())
		}
	}

	if settings.SyncInventoryTasks {
		count, err := syncInventoryTasksToChromem(ctx)
		results["inventory_tasks"] = count
		if err != nil {
			syncErrors = append(syncErrors, "inventory_tasks: "+err.Error())
		}
	}

	if settings.SyncVectorDocuments {
		count, err := syncVectorDocumentsToChromem(ctx)
		results["vector_documents"] = count
		if err != nil {
			syncErrors = append(syncErrors, "vector_documents: "+err.Error())
		}
	}

	elapsed := time.Since(start)
	results["elapsed"] = elapsed.String()

	if len(syncErrors) > 0 {
		s.lastErr = fmt.Errorf("%s", strings.Join(syncErrors, "; "))
		results["errors"] = syncErrors
	} else {
		s.lastErr = nil
	}
	s.lastRun = time.Now()

	logger.Info("[VectorSync] 同步完成 耗时=%s results=", "data", elapsed, results)

	// 记录同步日志到向量数据库
	logContent := fmt.Sprintf("向量同步完成: %v 耗时=%s", results, elapsed)
	AppLog("vector_sync", logContent)

	return results
}

func cleanupLegacyChatVectors(ctx context.Context) (int, error) {
	deletedSessions, err := PurgeCollection(ctx, collectionChatSessions, 200)
	if err != nil {
		return deletedSessions, err
	}
	deletedHistory, err := PurgeCollection(ctx, collectionChatHistory, 200)
	if err != nil {
		return deletedSessions + deletedHistory, err
	}
	return deletedSessions + deletedHistory, nil
}

func syncAssetsToChromem(ctx context.Context) (int, error) {
	var assets []model.Asset
	if err := model.DB.WithContext(ctx).
		Preload("ResponsibleDepartment").
		Preload("PendingDepartment").
		Preload("ResponsibleUser").
		Order("id DESC").
		Find(&assets).Error; err != nil {
		return 0, err
	}

	deptPaths, _ := model.LoadDepartmentFullPathMap()
	docs := make([]chromem.Document, 0, len(assets))

	for _, asset := range assets {
		content := buildAssetDocText(asset, deptPaths)
		docID := fmt.Sprintf("asset_%d", asset.ID)
		meta := map[string]string{
			"source_type": "asset",
			"source_id":   fmt.Sprintf("%d", asset.ID),
			"asset_no":    asset.AssetNo,
			"status":      asset.Status,
		}
		if asset.Status == model.AssetStatusIdle {
			content += "\n标签: 闲置设备 空闲 未使用 闲置资产"
			meta["status_tag"] = "idle"
			meta["keywords"] = "闲置,空闲,未使用,闲置设备"
		}
		if asset.ResponsibleUserID != nil {
			meta["responsible_user_id"] = fmt.Sprintf("%d", *asset.ResponsibleUserID)
			if asset.ResponsibleUser != nil && asset.ResponsibleUser.Username != "" {
				meta["responsible_username"] = asset.ResponsibleUser.Username
			}
		}
		docs = append(docs, chromem.Document{
			ID:       docID,
			Content:  content,
			Metadata: meta,
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	// 批量添加
	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionAssets, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步资产批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

func syncToolDefinitionsToChromem(ctx context.Context) (int, error) {
	return reconcileAIToolVectorCollection(ctx, model.DB)
}

func syncAppSettingsToChromem(ctx context.Context) (int, error) {
	var settings []model.AppSetting
	if err := model.DB.WithContext(ctx).Order("key ASC").Find(&settings).Error; err != nil {
		return 0, err
	}
	if len(settings) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(settings))
	for _, s := range settings {
		content := fmt.Sprintf("配置项:%s\n值:%s", s.Key, s.Value)
		meta := map[string]string{"source_type": "app_setting", "source_id": s.Key}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("setting_%s", s.Key), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionAppSettings, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步配置项批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncSuppliersToChromem(ctx context.Context) (int, error) {
	var suppliers []model.Supplier
	if err := model.DB.WithContext(ctx).Order("updated_at DESC").Find(&suppliers).Error; err != nil {
		return 0, err
	}
	if len(suppliers) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(suppliers))
	for _, s := range suppliers {
		content := fmt.Sprintf("供应商:%s\n联系人:%s\n电话:%s\n地址:%s", s.Name, s.Contact, s.Phone, s.Address)
		meta := map[string]string{"source_type": "supplier", "source_id": fmt.Sprintf("%d", s.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("supplier_%d", s.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionSuppliers, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步供应商批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncDepartmentsToChromem(ctx context.Context) (int, error) {
	var depts []model.Department
	if err := model.DB.WithContext(ctx).Order("id ASC").Find(&depts).Error; err != nil {
		return 0, err
	}
	if len(depts) == 0 {
		return 0, nil
	}
	paths := model.BuildDepartmentPathMap(depts)
	docs := make([]chromem.Document, 0, len(depts))
	for _, d := range depts {
		path := paths[d.ID]
		content := fmt.Sprintf("部门:%s\n路径:%s", d.Name, path)
		meta := map[string]string{"source_type": "department", "source_id": fmt.Sprintf("%d", d.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("dept_%d", d.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionDepartments, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步部门批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncUsersToChromem(ctx context.Context) (int, error) {
	var users []model.User
	if err := model.DB.WithContext(ctx).Preload("Department").Order("id ASC").Find(&users).Error; err != nil {
		return 0, err
	}
	if len(users) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(users))
	for _, u := range users {
		name := u.RealName
		if name == "" {
			name = u.Username
		}
		dept := ""
		if u.Department != nil {
			dept = u.Department.Name
		}
		content := fmt.Sprintf("用户:%s\n用户名:%s\n角色:%s\n部门:%s", name, u.Username, u.Role, dept)
		meta := map[string]string{"source_type": "user", "source_id": fmt.Sprintf("%d", u.ID), "role": u.Role}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("user_%d", u.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionUsers, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步用户批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncAssetCategoriesToChromem(ctx context.Context) (int, error) {
	var categories []model.AssetCategory
	if err := model.DB.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&categories).Error; err != nil {
		return 0, err
	}
	if len(categories) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(categories))
	for _, c := range categories {
		content := fmt.Sprintf("资产分类:%s\n编码:%s\n范围:%s", c.Label, c.Value, c.Scope)
		meta := map[string]string{"source_type": "asset_category", "source_id": fmt.Sprintf("%d", c.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("asset_cat_%d", c.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionAssetCategories, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步资产分类批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncWorkflowsToChromem(ctx context.Context) (int, error) {
	var workflows []model.WorkflowInstance
	if err := model.DB.WithContext(ctx).Preload("Initiator").Order("created_at DESC").Find(&workflows).Error; err != nil {
		return 0, err
	}
	if len(workflows) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(workflows))
	for _, w := range workflows {
		name := w.InitiatorName()
		content := fmt.Sprintf("流程:%s\n类型:%s\n状态:%s\n发起人:%s\n当前步骤:%d", w.DisplayNo(), w.GetBusinessTypeName(), w.GetStatusName(), name, w.CurrentStep)
		meta := map[string]string{"source_type": "workflow", "source_id": w.ID, "business_type": w.BusinessType, "status": w.Status}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("workflow_%s", w.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionWorkflows, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步流程批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncWorkflowStepsToChromem(ctx context.Context) (int, error) {
	var steps []model.WorkflowStep
	if err := model.DB.WithContext(ctx).Preload("Handler").Order("created_at DESC").Find(&steps).Error; err != nil {
		return 0, err
	}
	if len(steps) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(steps))
	for _, s := range steps {
		handler := ""
		if s.Handler != nil {
			handler = s.Handler.RealName
			if handler == "" {
				handler = s.Handler.Username
			}
		}
		content := fmt.Sprintf("流程步骤: 实例=%s\n步骤:%d\n角色:%s\n处理人:%s\n动作:%s", s.InstanceID, s.StepNo, s.Role, handler, s.GetActionName())
		meta := map[string]string{"source_type": "workflow_step", "source_id": fmt.Sprintf("%d", s.ID), "instance_id": s.InstanceID}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("workflow_step_%d", s.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionWorkflowSteps, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步流程步骤批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncWorkflowTemplatesToChromem(ctx context.Context) (int, error) {
	var templates []model.WorkflowTemplate
	if err := model.DB.WithContext(ctx).Order("updated_at DESC").Find(&templates).Error; err != nil {
		return 0, err
	}
	if len(templates) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(templates))
	for _, t := range templates {
		content := fmt.Sprintf("流程模板:%s\n类型:%s\n步骤数:%d", t.Name, t.BusinessType, len(t.Steps))
		meta := map[string]string{"source_type": "workflow_template", "source_id": fmt.Sprintf("%d", t.ID), "business_type": t.BusinessType}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("workflow_tpl_%d", t.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionWorkflowTpls, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步流程模板批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncAssetSnapshotsToChromem(ctx context.Context) (int, error) {
	var snaps []model.AssetSnapshot
	if err := model.DB.WithContext(ctx).Order("generated_at DESC").Find(&snaps).Error; err != nil {
		return 0, err
	}
	if len(snaps) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(snaps))
	for _, s := range snaps {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("资产快照:\n资产编号: %s\n名称: %s", s.AssetNo, s.Name))
		if s.Model != "" {
			sb.WriteString(fmt.Sprintf("\n型号: %s", s.Model))
		}
		if s.Brand != "" {
			sb.WriteString(fmt.Sprintf("\n品牌: %s", s.Brand))
		}
		if s.SN != "" {
			sb.WriteString(fmt.Sprintf("\n序列号: %s", s.SN))
		}
		if s.StatusName != "" {
			sb.WriteString(fmt.Sprintf("\n状态: %s", s.StatusName))
		}
		if s.ResponsibleUserName != "" {
			sb.WriteString(fmt.Sprintf("\n使用人: %s", s.ResponsibleUserName))
		}
		if s.ResponsibleDeptName != "" {
			sb.WriteString(fmt.Sprintf("\n部门: %s", s.ResponsibleDeptName))
		}
		if s.Location != "" {
			sb.WriteString(fmt.Sprintf("\n位置: %s", s.Location))
		}
		if s.Category != "" {
			sb.WriteString(fmt.Sprintf("\n类别: %s", s.Category))
		}
		// 硬件配置（过滤纯数字垃圾数据）
		var snapSpecs []string
		if s.CPU != "" && !isNumericOnly(s.CPU) {
			snapSpecs = append(snapSpecs, "CPU:"+s.CPU)
		}
		if s.Memory != "" && !isNumericOnly(s.Memory) {
			snapSpecs = append(snapSpecs, "内存:"+s.Memory)
		}
		if s.Storage != "" && !isNumericOnly(s.Storage) {
			snapSpecs = append(snapSpecs, "存储:"+s.Storage)
		}
		if s.GPU != "" && !isNumericOnly(s.GPU) {
			snapSpecs = append(snapSpecs, "GPU:"+s.GPU)
		}
		if len(snapSpecs) > 0 {
			sb.WriteString(fmt.Sprintf("\n硬件配置: %s", strings.Join(snapSpecs, ", ")))
		}
		sb.WriteString(fmt.Sprintf("\n快照时间: %s", s.GeneratedAt.Format("2006-01-02 15:04")))
		meta := map[string]string{"source_type": "asset_snapshot", "source_id": fmt.Sprintf("%d", s.ID), "asset_no": s.AssetNo}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("asset_snapshot_%d", s.ID), Content: sb.String(), Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionAssetSnapshots, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步资产快照批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncReceiveEventsToChromem(ctx context.Context) (int, error) {
	var events []model.AssetReceiveEvent
	if err := model.DB.WithContext(ctx).Order("created_at DESC").Find(&events).Error; err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(events))
	for _, e := range events {
		content := fmt.Sprintf("领用事件:%s\n资产ID:%d\n目标用户:%d\n动作:%s\n创建:%s", e.EventID, e.AssetID, e.TargetUserID, e.Action, e.CreatedAt.Format("2006-01-02 15:04"))
		meta := map[string]string{"source_type": "receive_event", "source_id": e.EventID}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("receive_event_%s", e.EventID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionReceiveEvents, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步领用事件批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncReceiveBatchEventsToChromem(ctx context.Context) (int, error) {
	var events []model.AssetReceiveBatchEvent
	if err := model.DB.WithContext(ctx).Order("created_at DESC").Find(&events).Error; err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(events))
	for _, e := range events {
		content := fmt.Sprintf("批量领用事件:%s\n目标用户:%d\n资产列表:%s\n动作:%s\n创建:%s", e.EventID, e.TargetUserID, e.AssetIDs, e.Action, e.CreatedAt.Format("2006-01-02 15:04"))
		meta := map[string]string{"source_type": "receive_batch", "source_id": e.EventID}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("receive_batch_%s", e.EventID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionReceiveBatch, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步批量领用批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncWecomSyncLogsToChromem(ctx context.Context) (int, error) {
	var logs []model.WeComSyncLog
	if err := model.DB.WithContext(ctx).Order("created_at DESC").Find(&logs).Error; err != nil {
		return 0, err
	}
	if len(logs) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(logs))
	for _, l := range logs {
		content := fmt.Sprintf("企业微信同步:%s\n状态:%s\n摘要:%s\n开始:%s", l.Mode, l.Status, l.Summary, l.StartedAt.Format("2006-01-02 15:04"))
		meta := map[string]string{"source_type": "wecom_sync_log", "source_id": fmt.Sprintf("%d", l.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("wecom_log_%d", l.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionWecomSyncLogs, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步企业微信日志批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncWxUsersToChromem(ctx context.Context) (int, error) {
	var users []model.WxUser
	if err := model.DB.WithContext(ctx).Preload("User").Order("id ASC").Find(&users).Error; err != nil {
		return 0, err
	}
	if len(users) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(users))
	for _, u := range users {
		name := ""
		if u.User != nil {
			name = u.User.RealName
			if name == "" {
				name = u.User.Username
			}
		}
		content := fmt.Sprintf("企业微信用户:%s\nWxUserID:%s", name, u.WxUserID)
		meta := map[string]string{"source_type": "wx_user", "source_id": fmt.Sprintf("%d", u.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("wx_user_%d", u.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionWxUsers, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步企业微信用户批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncWxMessagesToChromem(ctx context.Context) (int, error) {
	var messages []model.WxMessage
	if err := model.DB.WithContext(ctx).Order("created_at DESC").Limit(2000).Find(&messages).Error; err != nil {
		return 0, err
	}
	if len(messages) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(messages))
	for _, m := range messages {
		content := fmt.Sprintf("企业微信消息: to=%s 类型=%s\n内容:%v\n响应:%v", m.ToUser, m.MsgType, m.CardContent, m.Response)
		meta := map[string]string{"source_type": "wx_message", "source_id": fmt.Sprintf("%d", m.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("wx_msg_%d", m.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionWxMessages, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步企业微信消息批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncTodoSettingsToChromem(ctx context.Context) (int, error) {
	var items []model.TodoNotificationSetting
	if err := model.DB.WithContext(ctx).Order("updated_at DESC").Find(&items).Error; err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(items))
	for _, s := range items {
		content := fmt.Sprintf("待办设置:%s\n触发:%s\n启用:%v\n角色:%v", s.Name, s.TriggerType, s.Enabled, s.TargetRoles)
		meta := map[string]string{"source_type": "todo_setting", "source_id": fmt.Sprintf("%d", s.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("todo_%d", s.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionTodoSettings, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步待办设置批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncSessionTokensToChromem(ctx context.Context) (int, error) {
	var tokens []model.SessionToken
	if err := model.DB.WithContext(ctx).Order("id ASC").Find(&tokens).Error; err != nil {
		return 0, err
	}
	if len(tokens) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(tokens))
	for _, t := range tokens {
		content := fmt.Sprintf("会话令牌:%s\n用户:%d\n创建:%s", t.Token, t.UserID, t.CreatedAt.Format("2006-01-02 15:04"))
		meta := map[string]string{"source_type": "session_token", "source_id": fmt.Sprintf("%d", t.ID)}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("session_token_%d", t.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionSessionTokens, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步会话令牌批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncDepartmentManagersToChromem(ctx context.Context) (int, error) {
	var managers []model.DepartmentManagerAssignment
	if err := model.DB.WithContext(ctx).Order("created_at DESC").Find(&managers).Error; err != nil {
		return 0, err
	}
	if len(managers) == 0 {
		return 0, nil
	}
	// 预加载部门和用户名称，提升向量文档质量
	userCache := map[int64]string{}
	deptCache := map[int64]string{}
	for _, m := range managers {
		if _, ok := userCache[m.UserID]; !ok {
			var u model.User
			if err := model.DB.First(&u, m.UserID).Error; err == nil {
				name := u.RealName
				if name == "" {
					name = u.Username
				}
				userCache[m.UserID] = name
			}
		}
		if _, ok := deptCache[m.DepartmentID]; !ok {
			var d model.Department
			if err := model.DB.First(&d, m.DepartmentID).Error; err == nil {
				deptCache[m.DepartmentID] = d.Name
			}
		}
	}
	docs := make([]chromem.Document, 0, len(managers))
	for _, m := range managers {
		userName := userCache[m.UserID]
		deptName := deptCache[m.DepartmentID]
		content := fmt.Sprintf("部门负责人\n部门: %s\n负责人: %s", deptName, userName)
		meta := map[string]string{
			"source_type":   "department_manager",
			"department_id": fmt.Sprintf("%d", m.DepartmentID),
			"user_id":       fmt.Sprintf("%d", m.UserID),
		}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("department_manager_%d_%d", m.DepartmentID, m.UserID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionDeptManagers, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步部门负责人批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncDepartmentITEngineersToChromem(ctx context.Context) (int, error) {
	var engineers []model.DepartmentITEngineerAssignment
	if err := model.DB.WithContext(ctx).Order("created_at DESC").Find(&engineers).Error; err != nil {
		return 0, err
	}
	if len(engineers) == 0 {
		return 0, nil
	}
	// 预加载部门和用户名称
	userCache := map[int64]string{}
	deptCache := map[int64]string{}
	for _, e := range engineers {
		if _, ok := userCache[e.UserID]; !ok {
			var u model.User
			if err := model.DB.First(&u, e.UserID).Error; err == nil {
				name := u.RealName
				if name == "" {
					name = u.Username
				}
				userCache[e.UserID] = name
			}
		}
		if _, ok := deptCache[e.DepartmentID]; !ok {
			var d model.Department
			if err := model.DB.First(&d, e.DepartmentID).Error; err == nil {
				deptCache[e.DepartmentID] = d.Name
			}
		}
	}
	docs := make([]chromem.Document, 0, len(engineers))
	for _, e := range engineers {
		userName := userCache[e.UserID]
		deptName := deptCache[e.DepartmentID]
		content := fmt.Sprintf("部门IT工程师\n部门: %s\nIT工程师: %s", deptName, userName)
		meta := map[string]string{
			"source_type":   "department_it_engineer",
			"department_id": fmt.Sprintf("%d", e.DepartmentID),
			"user_id":       fmt.Sprintf("%d", e.UserID),
		}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("department_it_engineer_%d_%d", e.DepartmentID, e.UserID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionDeptITEngineers, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步部门IT工程师批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncInventoryTasksToChromem(ctx context.Context) (int, error) {
	var tasks []model.InventoryTask
	if err := model.DB.WithContext(ctx).Preload("Plan").Preload("Assignee").Order("id ASC").Find(&tasks).Error; err != nil {
		return 0, err
	}
	if len(tasks) == 0 {
		return 0, nil
	}
	docs := make([]chromem.Document, 0, len(tasks))
	for _, t := range tasks {
		planName := ""
		if t.Plan != nil {
			planName = t.Plan.Name
		}
		assignee := ""
		if t.Assignee != nil {
			assignee = t.Assignee.RealName
			if assignee == "" {
				assignee = t.Assignee.Username
			}
		}
		content := fmt.Sprintf("盘点任务\n计划:%s\n资产ID:%d\n负责人:%s\n状态:%s", planName, t.AssetID, assignee, t.Status)
		meta := map[string]string{"source_type": "inventory_task", "source_id": fmt.Sprintf("%d", t.ID), "status": t.Status}
		docs = append(docs, chromem.Document{ID: fmt.Sprintf("inventory_task_%d", t.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(docs); i += 50 {
		end := i + 50
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionInventoryTasks, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步盘点任务批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(docs), nil
}

func syncVectorDocumentsToChromem(ctx context.Context) (int, error) {
	var docs []model.VectorDocument
	if err := model.DB.WithContext(ctx).Order("id ASC").Find(&docs).Error; err != nil {
		return 0, err
	}
	if len(docs) == 0 {
		return 0, nil
	}
	vectorDocs := make([]chromem.Document, 0, len(docs))
	for _, d := range docs {
		content := fmt.Sprintf("向量文档\n来源:%s\n范围:%s\n内容:%s", d.SourceType, d.Scope, d.Content)
		meta := map[string]string{
			"source_type": "vector_document",
			"source_id":   fmt.Sprintf("%d", d.ID),
			"scope":       d.Scope,
		}
		vectorDocs = append(vectorDocs, chromem.Document{ID: fmt.Sprintf("vector_document_%d", d.ID), Content: content, Metadata: meta})
	}
	for i := 0; i < len(vectorDocs); i += 50 {
		end := i + 50
		if end > len(vectorDocs) {
			end = len(vectorDocs)
		}
		if err := AddDocumentsToCollection(ctx, collectionVectorDocuments, vectorDocs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步向量文档批次-%d 失败:", "data", i, end, "error", err)

		}
	}
	return len(vectorDocs), nil
}

func buildAssetDocText(asset model.Asset, deptPaths map[int64]string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("资产编号: %s\n名称: %s", asset.AssetNo, asset.Name))
	if asset.Category != "" {
		sb.WriteString(fmt.Sprintf("\n类别: %s", asset.GetCategoryName()))
	}
	if asset.Brand != "" {
		sb.WriteString(fmt.Sprintf("\n品牌: %s", asset.Brand))
	}
	if asset.Model != "" {
		sb.WriteString(fmt.Sprintf("\n型号: %s", asset.Model))
	}
	if asset.SN != "" {
		sb.WriteString(fmt.Sprintf("\n序列号: %s", asset.SN))
	}
	if asset.Status != "" {
		sb.WriteString(fmt.Sprintf("\n状态: %s", asset.GetStatusName()))
	}
	sb.WriteString(fmt.Sprintf("\n归属: %s", asset.GetOwnershipName()))
	if asset.Location != "" {
		sb.WriteString(fmt.Sprintf("\n位置: %s", asset.Location))
	}
	if asset.ResponsibleDepartmentID != nil {
		if path, ok := deptPaths[*asset.ResponsibleDepartmentID]; ok {
			sb.WriteString(fmt.Sprintf("\n部门: %s", path))
		}
	}
	// 硬件配置（过滤纯数字的垃圾数据，可能是数据库ID）
	var specs []string
	if v := asset.Specifications.CPU; v != "" && !isNumericOnly(v) {
		specs = append(specs, "CPU:"+v)
	}
	if v := asset.Specifications.Memory; v != "" && !isNumericOnly(v) {
		specs = append(specs, "内存:"+v)
	}
	if v := asset.Specifications.Storage; v != "" && !isNumericOnly(v) {
		specs = append(specs, "存储:"+v)
	}
	if v := asset.Specifications.GPU; v != "" && !isNumericOnly(v) {
		specs = append(specs, "GPU:"+v)
	}
	if v := asset.Specifications.Screen; v != "" && !isNumericOnly(v) {
		specs = append(specs, "屏幕:"+v)
	}
	if v := asset.Specifications.Other; v != "" && !isNumericOnly(v) {
		specs = append(specs, "其他:"+v)
	}
	if len(specs) > 0 {
		sb.WriteString(fmt.Sprintf("\n硬件配置: %s", strings.Join(specs, ", ")))
	}
	// 使用人信息
	if asset.ResponsibleUserID != nil {
		if asset.ResponsibleUser != nil {
			name := asset.ResponsibleUser.RealName
			if name == "" {
				name = asset.ResponsibleUser.Username
			}
			sb.WriteString(fmt.Sprintf("\n使用人: %s", name))
			if asset.ResponsibleUser.Username != "" {
				sb.WriteString(fmt.Sprintf("\n使用人用户名: %s", asset.ResponsibleUser.Username))
			}
		}
	}
	// 采购与保修信息（过滤纯数字的垃圾数据）
	if asset.Supplier != "" && !isNumericOnly(asset.Supplier) {
		sb.WriteString(fmt.Sprintf("\n供应商: %s", asset.Supplier))
	}
	if asset.PurchaseDate != nil {
		sb.WriteString(fmt.Sprintf("\n采购日期: %s", asset.PurchaseDate.Format("2006-01-02")))
	}
	if asset.PurchasePrice > 0 {
		sb.WriteString(fmt.Sprintf("\n采购价格: %.2f元", asset.PurchasePrice))
	}
	if asset.WarrantyEndDate != nil {
		sb.WriteString(fmt.Sprintf("\n保修到期: %s", asset.WarrantyEndDate.Format("2006-01-02")))
	} else if asset.WarrantyYears > 0 && asset.WarrantyYears <= 100 {
		sb.WriteString(fmt.Sprintf("\n保修年限: %d年", asset.WarrantyYears))
		if asset.PurchaseDate != nil {
			end := asset.PurchaseDate.AddDate(asset.WarrantyYears, 0, 0)
			sb.WriteString(fmt.Sprintf("(预计到期: %s)", end.Format("2006-01-02")))
		}
	}
	sb.WriteString(fmt.Sprintf("\n更新时间: %s", asset.UpdatedAt.Format("2006-01-02")))
	return sb.String()
}

func syncAssetFlowsToChromem(ctx context.Context) (int, error) {
	var flows []model.AssetFlow
	if err := model.DB.WithContext(ctx).
		Preload("FromUser").Preload("ToUser").Preload("Asset").
		Order("created_at DESC").
		Find(&flows).Error; err != nil {
		return 0, err
	}

	docs := make([]chromem.Document, 0, len(flows))
	for _, flow := range flows {
		var sb strings.Builder
		assetNo := ""
		sb.WriteString("资产流转:")
		if flow.Asset != nil {
			assetNo = flow.Asset.AssetNo
			sb.WriteString(fmt.Sprintf("\n资产编号: %s\n资产名称: %s", flow.Asset.AssetNo, flow.Asset.Name))
		}
		sb.WriteString(fmt.Sprintf("\n类型: %s", flow.FlowType))
		if flow.FromUser != nil {
			name := flow.FromUser.RealName
			if name == "" {
				name = flow.FromUser.Username
			}
			sb.WriteString(fmt.Sprintf("\n原使用人: %s", name))
		}
		if flow.ToUser != nil {
			name := flow.ToUser.RealName
			if name == "" {
				name = flow.ToUser.Username
			}
			sb.WriteString(fmt.Sprintf("\n新使用人: %s", name))
		}
		if strings.TrimSpace(flow.Reason) != "" {
			sb.WriteString(fmt.Sprintf("\n原因: %s", strings.TrimSpace(flow.Reason)))
		}
		if strings.TrimSpace(flow.Remark) != "" {
			sb.WriteString(fmt.Sprintf("\n备注: %s", strings.TrimSpace(flow.Remark)))
		}
		sb.WriteString(fmt.Sprintf("\n时间: %s", flow.CreatedAt.Format("2006-01-02 15:04")))

		meta := map[string]string{
			"source_type": "asset_flow",
			"source_id":   fmt.Sprintf("%d", flow.ID),
			"flow_type":   flow.FlowType,
		}
		if assetNo != "" {
			meta["asset_no"] = assetNo
		}
		if flow.ToUserID != nil {
			meta["to_user_id"] = fmt.Sprintf("%d", *flow.ToUserID)
		}
		docID := fmt.Sprintf("flow_%d", flow.ID)
		docs = append(docs, chromem.Document{
			ID:       docID,
			Content:  sb.String(),
			Metadata: meta,
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionAssetFlows, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步流转批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

func syncRepairsToChromem(ctx context.Context) (int, error) {
	var repairs []model.RepairRequest
	if err := model.DB.WithContext(ctx).
		Preload("Applicant").Preload("Asset").
		Order("created_at DESC").
		Find(&repairs).Error; err != nil {
		return 0, err
	}

	docs := make([]chromem.Document, 0, len(repairs))
	for _, req := range repairs {
		var sb strings.Builder
		assetNo := ""
		sb.WriteString("维修/扩容:")
		if req.Asset != nil {
			assetNo = req.Asset.AssetNo
			sb.WriteString(fmt.Sprintf("\n资产编号: %s\n资产名称: %s", req.Asset.AssetNo, req.Asset.Name))
		}
		sb.WriteString(fmt.Sprintf("\n类别: %s", req.RequestCategory))
		if req.Applicant != nil {
			name := req.Applicant.RealName
			if name == "" {
				name = req.Applicant.Username
			}
			sb.WriteString(fmt.Sprintf("\n申请人: %s", name))
		}
		if strings.TrimSpace(req.FaultDescription) != "" {
			sb.WriteString(fmt.Sprintf("\n描述: %s", strings.TrimSpace(req.FaultDescription)))
		}
		if strings.TrimSpace(req.HandleResult) != "" {
			sb.WriteString(fmt.Sprintf("\n结果: %s", strings.TrimSpace(req.HandleResult)))
		}
		sb.WriteString(fmt.Sprintf("\n状态: %s\n时间: %s", req.Status, req.CreatedAt.Format("2006-01-02 15:04")))

		meta := map[string]string{
			"source_type":  "repair",
			"source_id":    fmt.Sprintf("%d", req.ID),
			"status":       req.Status,
			"applicant_id": fmt.Sprintf("%d", req.ApplicantID),
		}
		if assetNo != "" {
			meta["asset_no"] = assetNo
		}
		docID := fmt.Sprintf("repair_%d", req.ID)
		docs = append(docs, chromem.Document{
			ID:       docID,
			Content:  sb.String(),
			Metadata: meta,
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionRepairs, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步维修批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

func syncKnowledgeToChromem(ctx context.Context) (int, error) {
	var entries []model.KnowledgeBaseEntry
	if err := model.DB.WithContext(ctx).Order("id DESC").Find(&entries).Error; err != nil {
		return 0, err
	}

	docs := make([]chromem.Document, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry.Content) == "" {
			continue
		}
		content := fmt.Sprintf("知识库:%s\n%s", strings.TrimSpace(entry.Title), strings.TrimSpace(entry.Content))
		if strings.TrimSpace(entry.Tags) != "" {
			content = fmt.Sprintf("知识库:%s\n标签:%s\n%s", strings.TrimSpace(entry.Title), entry.Tags, strings.TrimSpace(entry.Content))
		}
		docID := fmt.Sprintf("kb_%d", entry.ID)
		docs = append(docs, chromem.Document{
			ID:      docID,
			Content: content,
			Metadata: map[string]string{
				"source_type": "knowledge",
				"source_id":   fmt.Sprintf("%d", entry.ID),
				"title":       entry.Title,
			},
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionKnowledge, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步知识库批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

func syncOperationLogsToChromem(ctx context.Context) (int, error) {
	var logs []model.OperationLog
	if err := model.DB.WithContext(ctx).
		Preload("User").
		Order("created_at DESC").
		Limit(2000).
		Find(&logs).Error; err != nil {
		return 0, err
	}

	docs := make([]chromem.Document, 0, len(logs))
	for _, ol := range logs {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("操作日志: %s", ol.GetOpTypeName()))
		userName := ol.Username
		if ol.User != nil {
			if ol.User.RealName != "" {
				userName = ol.User.RealName
			}
		}
		if userName != "" {
			sb.WriteString(fmt.Sprintf("\n操作人: %s", userName))
		}
		if ol.Username != "" {
			sb.WriteString(fmt.Sprintf("\n操作人用户名: %s", ol.Username))
		}
		if ol.UserRole != "" {
			sb.WriteString(fmt.Sprintf("\n角色: %s", ol.GetUserRoleName()))
		}
		if ol.TargetName != "" {
			sb.WriteString(fmt.Sprintf("\n操作对象: %s", ol.TargetName))
		}
		if ol.Description != "" {
			sb.WriteString(fmt.Sprintf("\n描述: %s", ol.Description))
		}
		sb.WriteString(fmt.Sprintf("\n时间: %s", ol.CreatedAt.Format("2006-01-02 15:04")))

		meta := map[string]string{
			"source_type": "operation_log",
			"source_id":   fmt.Sprintf("%d", ol.ID),
			"op_type":     ol.OpType,
			"user_id":     fmt.Sprintf("%d", ol.UserID),
		}
		if ol.Username != "" {
			meta["username"] = ol.Username
		}
		docID := fmt.Sprintf("oplog_%d", ol.ID)
		docs = append(docs, chromem.Document{
			ID:       docID,
			Content:  sb.String(),
			Metadata: meta,
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionOperationLogs, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步操作日志批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

func syncNotificationLogsToChromem(ctx context.Context) (int, error) {
	var logs []model.NotificationLog
	if err := model.DB.WithContext(ctx).
		Order("created_at DESC").
		Limit(1000).
		Find(&logs).Error; err != nil {
		return 0, err
	}

	docs := make([]chromem.Document, 0, len(logs))
	for _, nl := range logs {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("消息通知: 类型=%s", nl.TriggerType))
		if nl.Channel != "" {
			sb.WriteString(fmt.Sprintf(" 渠道=%s", nl.Channel))
		}
		if nl.Role != "" {
			sb.WriteString(fmt.Sprintf(" 角色=%s", nl.Role))
		}
		if nl.Recipients != "" {
			sb.WriteString(fmt.Sprintf("\n收件人: %s", nl.Recipients))
		}
		sb.WriteString(fmt.Sprintf("\n状态: %s", nl.Status))
		if nl.ErrorMsg != "" {
			sb.WriteString(fmt.Sprintf("\n错误: %s", nl.ErrorMsg))
		}
		sb.WriteString(fmt.Sprintf("\n时间: %s", nl.CreatedAt.Format("2006-01-02 15:04")))

		meta := map[string]string{
			"source_type":  "notification_log",
			"source_id":    fmt.Sprintf("%d", nl.ID),
			"trigger_type": nl.TriggerType,
			"status":       nl.Status,
			"channel":      nl.Channel,
		}
		docID := fmt.Sprintf("notif_%d", nl.ID)
		docs = append(docs, chromem.Document{
			ID:       docID,
			Content:  sb.String(),
			Metadata: meta,
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionNotificationLogs, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步通知日志批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

func syncInventoryToChromem(ctx context.Context) (int, error) {
	var records []model.InventoryRecord
	if err := model.DB.WithContext(ctx).
		Preload("Asset").
		Preload("User").
		Preload("Task").
		Preload("Task.Plan").
		Order("created_at DESC").
		Limit(2000).
		Find(&records).Error; err != nil {
		return 0, err
	}

	docs := make([]chromem.Document, 0, len(records))
	for _, rec := range records {
		var sb strings.Builder
		sb.WriteString("盘点记录:")
		if rec.Task != nil && rec.Task.Plan != nil {
			sb.WriteString(fmt.Sprintf(" 计划=%s", rec.Task.Plan.Name))
		}
		if rec.Asset != nil {
			sb.WriteString(fmt.Sprintf("\n资产编号: %s", rec.Asset.AssetNo))
			sb.WriteString(fmt.Sprintf("\n资产名称: %s", rec.Asset.Name))
		}
		if rec.User != nil {
			name := rec.User.RealName
			if name == "" {
				name = rec.User.Username
			}
			sb.WriteString(fmt.Sprintf("\n盘点人: %s", name))
			if rec.User.Username != "" {
				sb.WriteString(fmt.Sprintf("\n盘点人用户名: %s", rec.User.Username))
			}
		}
		resultName := rec.Result
		switch rec.Result {
		case model.InventoryRecordResultMatched:
			resultName = "盘点正常"
		case model.InventoryRecordResultMissing:
			resultName = "资产缺失"
		case model.InventoryRecordResultMismatch:
			resultName = "信息不符"
		}
		sb.WriteString(fmt.Sprintf("\n结果: %s", resultName))
		if rec.Message != "" {
			sb.WriteString(fmt.Sprintf("\n备注: %s", rec.Message))
		}
		sb.WriteString(fmt.Sprintf("\n时间: %s", rec.CreatedAt.Format("2006-01-02 15:04")))

		meta := map[string]string{
			"source_type": "inventory_record",
			"source_id":   fmt.Sprintf("%d", rec.ID),
			"result":      rec.Result,
			"user_id":     fmt.Sprintf("%d", rec.UserID),
		}
		docID := fmt.Sprintf("inv_%d", rec.ID)
		docs = append(docs, chromem.Document{
			ID:       docID,
			Content:  sb.String(),
			Metadata: meta,
		})
	}

	if len(docs) == 0 {
		return 0, nil
	}

	batchSize := 50
	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}
		if err := AddDocumentsToCollection(ctx, collectionInventory, docs[i:end]); err != nil {
			logger.Error("[VectorSync] 同步盘点记录批次-%d 失败:", "data", i, end, "error", err)

		}
	}

	return len(docs), nil
}

// TriggerFullSync runs a full synchronization of all data to the vector database.
func TriggerFullSync(ctx context.Context) (map[string]interface{}, error) {
	cfg := config.GetConfig()
	if cfg == nil || !cfg.AI.EnableVector {
		return nil, fmt.Errorf("向量检索未启用")
	}

	if GetChromemDB() == nil {
		return nil, fmt.Errorf("向量数据库未初始化")
	}

	s := GetVectorSyncScheduler()
	if s != nil {
		return s.ManualRun(ctx)
	}

	// Fallback: run sync directly
	defaultSettings := &model.VectorSyncSettings{
		SyncAssets: true, SyncFlows: true, SyncRepairs: true,
		SyncKnowledge: true, SyncLogs: true,
		SyncOperationLogs: true, SyncMessageQueue: true, SyncInventory: true,
		SyncToolDefs: true, SyncAppSettings: true,
		SyncSuppliers: true, SyncDepartments: true,
		SyncUsers:           true,
		SyncAssetCategories: true,
		SyncWorkflows:       true, SyncWorkflowSteps: true, SyncWorkflowTemplates: true,
		SyncAssetSnapshots: true,
		SyncReceiveEvents:  true, SyncReceiveBatches: true,
		SyncWecomSyncLogs: true, SyncWxUsers: true, SyncWxMessages: true,
		SyncTodoSettings:    true,
		SyncSessionTokens:   true,
		SyncDeptManagers:    true,
		SyncDeptITEngineers: true,
		SyncInventoryTasks:  true,
		SyncVectorDocuments: true,
	}
	tmpScheduler := &VectorSyncScheduler{settings: defaultSettings}
	return tmpScheduler.ManualRun(ctx)
}

// TriggerFullSyncAsync starts a full sync in background if not already running.
func TriggerFullSyncAsync(ctx context.Context) error {
	cfg := config.GetConfig()
	if cfg == nil || !cfg.AI.EnableVector {
		return fmt.Errorf("向量检索未启用")
	}

	if GetChromemDB() == nil {
		return fmt.Errorf("向量数据库未初始化")
	}

	s := GetVectorSyncScheduler()
	if s == nil {
		return fmt.Errorf("同步调度器未初始化")
	}
	if s.running.Load() {
		return fmt.Errorf("同步任务正在执行中")
	}

	EnqueueNotify(func() {
		_, _ = s.ManualRun(ctx)
	})
	return nil
}
