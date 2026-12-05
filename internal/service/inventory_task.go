package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InventoryTaskDTO represents a simplified task payload for listings.
type InventoryTaskDTO struct {
	ID            int64      `json:"id"`
	PlanID        int64      `json:"plan_id"`
	PlanName      string     `json:"plan_name"`
	PlanDueDate   time.Time  `json:"plan_due_date"`
	AssetID       int64      `json:"asset_id"`
	AssetNo       string     `json:"asset_no"`
	AssetName     string     `json:"asset_name"`
	AssetModel    string     `json:"asset_model"`
	AssetBrand    string     `json:"asset_brand"`
	AssetSN       string     `json:"asset_sn"`
	AssetCategory string     `json:"asset_category"`
	WorkflowID    string     `json:"workflow_id"`
	Status        string     `json:"status"`
	DueDate       time.Time  `json:"due_date"`
	CheckedAt     *time.Time `json:"checked_at"`
	Remark        string     `json:"remark"`
	AssigneeID    int64      `json:"assignee_id"`
}

// GetInventoryHealthMetrics aggregates key stats for admin dashboards.
func GetInventoryHealthMetrics(ctx context.Context) (*InventoryHealthMetrics, error) {
	metrics := &InventoryHealthMetrics{}
	db := model.DB.WithContext(ctx)

	var totalTasks int64
	if err := db.Model(&model.InventoryTask{}).Count(&totalTasks).Error; err != nil {
		return nil, err
	}

	var completed int64
	if err := db.Model(&model.InventoryTask{}).
		Where("status = ?", model.InventoryTaskStatusCompleted).
		Count(&completed).Error; err != nil {
		return nil, err
	}

	var overdue int64
	now := time.Now()
	if err := db.Model(&model.InventoryTask{}).
		Where("status = ?", model.InventoryTaskStatusExpired).
		Or("status = ? AND due_date < ?", model.InventoryTaskStatusPending, now).
		Count(&overdue).Error; err != nil {
		return nil, err
	}

	var exceptions int64
	if err := db.Model(&model.InventoryRecord{}).
		Where("created_at >= ? AND result IN ?", now.AddDate(0, 0, -30), []string{model.InventoryRecordResultMissing, model.InventoryRecordResultMismatch}).
		Count(&exceptions).Error; err != nil {
		return nil, err
	}

	var totalAssets int64
	if err := db.Model(&model.ITAsset{}).Count(&totalAssets).Error; err != nil {
		return nil, err
	}
	var responsibleAssets int64
	if err := db.Model(&model.ITAsset{}).
		Where("responsible_user_id IS NOT NULL AND responsible_user_id <> 0").
		Count(&responsibleAssets).Error; err != nil {
		return nil, err
	}

	if totalTasks > 0 {
		metrics.CompletionRate = float64(completed) / float64(totalTasks)
	}
	metrics.CompletionMeta = fmt.Sprintf("完成 %d / %d", completed, totalTasks)
	metrics.OverdueTasks = overdue
	metrics.OverdueMeta = fmt.Sprintf("逾期 %d 条", overdue)
	metrics.Exceptions = exceptions
	metrics.ExceptionMeta = "近30天异常记录"
	if totalAssets > 0 {
		metrics.CoverageRate = float64(responsibleAssets) / float64(totalAssets)
	}
	metrics.CoverageMeta = fmt.Sprintf("责任人覆盖 %d / %d", responsibleAssets, totalAssets)
	return metrics, nil
}

// ListInventoryHistory returns paged historic records for a given asset.
func ListInventoryHistory(ctx context.Context, assetID int64, result string, page, pageSize int) ([]InventoryHistoryRecord, int64, error) {
	if assetID <= 0 {
		return nil, 0, model.ErrInvalidArgument
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 500 {
		pageSize = 500
	}

	query := model.DB.WithContext(ctx).
		Model(&model.InventoryRecord{}).
		Where("asset_id = ?", assetID).
		Preload("User")

	result = strings.TrimSpace(result)
	if result != "" && result != "all" {
		if _, ok := allowedResults[result]; !ok {
			return nil, 0, model.ErrInvalidArgument
		}
		query = query.Where("result = ?", result)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var records []model.InventoryRecord
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&records).Error; err != nil {
		return nil, 0, err
	}

	resp := make([]InventoryHistoryRecord, 0, len(records))
	for _, r := range records {
		var userID int64
		var userName string
		if r.User != nil {
			userID = r.User.ID
			userName = strings.TrimSpace(r.User.RealName)
			if userName == "" {
				userName = strings.TrimSpace(r.User.Username)
			}
		}
		resp = append(resp, InventoryHistoryRecord{
			ID:               r.ID,
			TaskID:           r.TaskID,
			AssetID:          r.AssetID,
			Result:           r.Result,
			Message:          r.Message,
			ClientIP:         r.ClientIP,
			UserID:           userID,
			UserName:         userName,
			LabelPhotoURL:    buildInventoryRecordPhotoAccessPath(r.ID, "label", r.LabelPhotoPath),
			SerialPhotoURL:   buildInventoryRecordPhotoAccessPath(r.ID, "serial", r.SerialPhotoPath),
			OverviewPhotoURL: buildInventoryRecordPhotoAccessPath(r.ID, "overview", r.OverviewPhotoPath),
			CreatedAt:        r.CreatedAt,
		})
	}

	return resp, total, nil
}

// InventoryRecordDTO captures the last submission info.
type InventoryRecordDTO struct {
	ID               int64     `json:"id"`
	Result           string    `json:"result"`
	Message          string    `json:"message"`
	LabelPhotoURL    string    `json:"label_photo_url,omitempty"`
	SerialPhotoURL   string    `json:"serial_photo_url,omitempty"`
	OverviewPhotoURL string    `json:"overview_photo_url,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	ClientIP         string    `json:"client_ip"`
}

// InventoryHealthMetrics aggregates overall plan/task status for dashboards.
type InventoryHealthMetrics struct {
	CompletionRate float64 `json:"completion_rate"`
	CompletionMeta string  `json:"completion_meta"`
	OverdueTasks   int64   `json:"overdue_tasks"`
	OverdueMeta    string  `json:"overdue_meta"`
	Exceptions     int64   `json:"exceptions"`
	ExceptionMeta  string  `json:"exception_meta"`
	CoverageRate   float64 `json:"coverage_rate"`
	CoverageMeta   string  `json:"coverage_meta"`
}

// InventoryHistoryRecord describes a single historical submission for an asset.
type InventoryHistoryRecord struct {
	ID               int64     `json:"id"`
	TaskID           *int64    `json:"task_id,omitempty"`
	AssetID          int64     `json:"asset_id"`
	Result           string    `json:"result"`
	Message          string    `json:"message"`
	ClientIP         string    `json:"client_ip"`
	UserID           int64     `json:"user_id"`
	UserName         string    `json:"user_name"`
	LabelPhotoURL    string    `json:"label_photo_url,omitempty"`
	SerialPhotoURL   string    `json:"serial_photo_url,omitempty"`
	OverviewPhotoURL string    `json:"overview_photo_url,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

// InventoryTaskDetail includes additional asset/plan info for the detail page.
type InventoryTaskDetail struct {
	Task       InventoryTaskDTO    `json:"task"`
	PlanDesc   string              `json:"plan_description"`
	AssetNo    string              `json:"asset_no"`
	AssetName  string              `json:"asset_name"`
	AssetModel string              `json:"asset_model"`
	Location   string              `json:"location"`
	PlanDue    time.Time           `json:"plan_due_date"`
	LastRecord *InventoryRecordDTO `json:"last_record,omitempty"`
}

var allowedResults = map[string]struct{}{
	model.InventoryRecordResultMatched:  {},
	model.InventoryRecordResultMissing:  {},
	model.InventoryRecordResultMismatch: {},
}

// RefreshInventoryTaskStatuses marks overdue pending tasks as expired.
func RefreshInventoryTaskStatuses(ctx context.Context) error {
	return ExpireOverdueInventoryTasks(ctx)
}

// ExpireOverdueInventoryTasks 过期未处理的盘点任务，并关闭关联的 workflow
func ExpireOverdueInventoryTasks(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	return model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var planIDs []int64
		if err := tx.Model(&model.InventoryPlan{}).
			Where("status = ? AND due_date < ?", model.InventoryPlanStatusRunning, now).
			Pluck("id", &planIDs).Error; err != nil {
			return err
		}
		for _, planID := range planIDs {
			if planID <= 0 {
				continue
			}
			if err := CloseInventoryPlanTx(tx, planID, model.InventoryPlanStatusCompleted, "盘点计划到期自动结束", nil, ""); err != nil {
				return err
			}
		}
		return nil
	})
}

// CloseInventoryPlanTx closes all pending work under one plan and updates plan status in a single transaction.
func CloseInventoryPlanTx(tx *gorm.DB, planID int64, targetStatus, comment string, handlerID *int64, role string) error {
	if tx == nil || planID <= 0 {
		return model.ErrInvalidArgument
	}
	if targetStatus != model.InventoryPlanStatusCompleted && targetStatus != model.InventoryPlanStatusCancelled {
		return model.ErrInvalidArgument
	}
	var plan model.InventoryPlan
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&plan, planID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ErrNotFound
		}
		return err
	}
	if plan.Status == model.InventoryPlanStatusCompleted || plan.Status == model.InventoryPlanStatusCancelled {
		return nil
	}

	var workflowIDs []string
	if err := tx.Model(&model.WorkflowInstance{}).
		Select("workflow_instances.id").
		Joins("JOIN inventory_tasks ON inventory_tasks.workflow_id = workflow_instances.id").
		Where("inventory_tasks.plan_id = ? AND workflow_instances.status <> ?", planID, model.WorkflowStatusCompleted).
		Pluck("workflow_instances.id", &workflowIDs).Error; err != nil {
		return err
	}

	if err := tx.Model(&model.InventoryTask{}).
		Where("plan_id = ? AND status = ?", planID, model.InventoryTaskStatusPending).
		Update("status", model.InventoryTaskStatusExpired).Error; err != nil {
		return err
	}

	if err := CloseInventoryWorkflowsTx(tx, workflowIDs, comment, handlerID, role); err != nil {
		return err
	}

	return tx.Model(&model.InventoryPlan{}).
		Where("id = ?", planID).
		Updates(map[string]interface{}{"status": targetStatus, "updated_at": time.Now()}).Error
}

func closeInventoryPlanIfNoPendingTx(tx *gorm.DB, planID int64, handlerID *int64, role string) error {
	if tx == nil || planID <= 0 {
		return nil
	}
	var pendingCount int64
	if err := tx.Model(&model.InventoryTask{}).
		Where("plan_id = ? AND status = ?", planID, model.InventoryTaskStatusPending).
		Count(&pendingCount).Error; err != nil {
		return err
	}
	if pendingCount > 0 {
		return nil
	}
	return CloseInventoryPlanTx(tx, planID, model.InventoryPlanStatusCompleted, "盘点任务已全部收口，计划自动结束", handlerID, role)
}

// CloseInventoryWorkflowsTx 将盘点相关的workflow标记为已完成并记录原因（事务内调用）
func CloseInventoryWorkflowsTx(tx *gorm.DB, workflowIDs []string, comment string, handlerID *int64, role string) error {
	ids := dedupeWorkflowIDs(workflowIDs)
	if len(ids) == 0 {
		return nil
	}
	now := time.Now()
	updates := map[string]interface{}{
		"status":       model.WorkflowStatusCompleted,
		"current_role": "",
		"current_step": 1,
		"updated_at":   now,
	}
	if err := tx.Model(&model.WorkflowInstance{}).
		Where("id IN ?", ids).
		Updates(updates).Error; err != nil {
		return err
	}

	steps := make([]model.WorkflowStep, 0, len(ids))
	for _, id := range ids {
		steps = append(steps, model.WorkflowStep{
			InstanceID: id,
			StepNo:     1,
			Role:       role,
			HandlerID:  handlerID,
			Action:     model.StepActionReject,
			Comment:    comment,
			FormData:   model.FormData{},
			HandledAt:  &now,
		})
	}
	return tx.Create(&steps).Error
}

func dedupeWorkflowIDs(ids []string) []string {
	m := make(map[string]struct{}, len(ids))
	res := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := m[id]; ok {
			continue
		}
		m[id] = struct{}{}
		res = append(res, id)
	}
	return res
}

// ListInventoryTasks returns tasks filtered by status; when assigneeID>0, only that user's tasks are returned.
func ListInventoryTasks(ctx context.Context, assigneeID int64, status string) ([]InventoryTaskDTO, error) {
	results, _, err := ListInventoryTasksPaged(ctx, assigneeID, status, 1, 0)
	return results, err
}

// ListInventoryTasksPaged returns tasks with pagination; when assigneeID>0, only that user's tasks are returned.
func ListInventoryTasksPaged(ctx context.Context, assigneeID int64, status string, page, pageSize int) ([]InventoryTaskDTO, int64, error) {
	if assigneeID < 0 {
		return nil, 0, model.ErrInvalidArgument
	}
	if err := RefreshInventoryTaskStatuses(ctx); err != nil {
		return nil, 0, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 0 {
		pageSize = 0
	}
	if pageSize > 0 && pageSize > 500 {
		pageSize = 500
	}

	db := model.DB.WithContext(ctx).
		Model(&model.InventoryTask{}).
		Preload("Plan").
		Preload("Asset")
	if assigneeID > 0 {
		db = db.Where("assignee_id = ?", assigneeID)
	}

	switch status {
	case "pending", "completed", "expired":
		db = db.Where("status = ?", status)
	case "all":
		// no-op
	default:
		return nil, 0, model.ErrInvalidArgument
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if pageSize > 0 {
		db = db.Offset((page - 1) * pageSize).Limit(pageSize)
	}

	var tasks []model.InventoryTask
	if err := db.Order("due_date ASC").Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	// 兜底：若预加载失败，补齐关联，避免前端看到空计划/资产
	for i := range tasks {
		if tasks[i].Plan == nil {
			var plan model.InventoryPlan
			if err := model.DB.WithContext(ctx).First(&plan, tasks[i].PlanID).Error; err == nil {
				tasks[i].Plan = &plan
			}
		}
		if tasks[i].Asset == nil {
			var asset model.ITAsset
			if err := model.DB.WithContext(ctx).First(&asset, tasks[i].AssetID).Error; err == nil {
				tasks[i].Asset = &asset
			}
		}
	}

	results := make([]InventoryTaskDTO, 0, len(tasks))
	for i := range tasks {
		results = append(results, makeTaskDTO(&tasks[i]))
	}
	return results, total, nil
}

// ListInventoryTasksForUser lists tasks for a user, including scoped IT engineer candidates.
func ListInventoryTasksForUser(ctx context.Context, userID int64, roles []string, status string, page, pageSize int) ([]InventoryTaskDTO, int64, error) {
	if userID <= 0 {
		return nil, 0, model.ErrInvalidArgument
	}
	if err := RefreshInventoryTaskStatuses(ctx); err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 500 {
		pageSize = 500
	}

	if containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin) {
		return ListInventoryTasksPaged(ctx, 0, status, page, pageSize)
	}

	conditions := []string{"inventory_tasks.assignee_id = ?"}
	args := []interface{}{userID}

	if containsRole(roles, model.RoleITEngineer) {
		handled, assigned, _ := model.ResolveDepartmentITEngineerScopeForUser(userID)
		if len(handled) > 0 {
			conditions = append(conditions, "(a.responsible_department_id IN ? OR a.responsible_department_id IS NULL OR a.responsible_department_id = 0 OR a.responsible_department_id NOT IN ?)")
			args = append(args, handled, assigned)
		} else if len(assigned) > 0 {
			conditions = append(conditions, "(a.responsible_department_id IS NULL OR a.responsible_department_id = 0 OR a.responsible_department_id NOT IN ?)")
			args = append(args, assigned)
		} else {
			conditions = append(conditions, "1=1")
		}
	}

	query := model.DB.WithContext(ctx).
		Model(&model.InventoryTask{}).
		Preload("Plan").
		Preload("Asset").
		Joins("LEFT JOIN assets a ON a.id = inventory_tasks.asset_id")

	query = query.Where("("+strings.Join(conditions, " OR ")+")", args...)

	switch status {
	case "pending", "completed", "expired":
		query = query.Where("inventory_tasks.status = ?", status)
	case "all":
		// no-op
	default:
		return nil, 0, model.ErrInvalidArgument
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var tasks []model.InventoryTask
	if err := query.Order("inventory_tasks.due_date ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	for i := range tasks {
		if tasks[i].Plan == nil {
			var plan model.InventoryPlan
			if err := model.DB.WithContext(ctx).First(&plan, tasks[i].PlanID).Error; err == nil {
				tasks[i].Plan = &plan
			}
		}
		if tasks[i].Asset == nil {
			var asset model.ITAsset
			if err := model.DB.WithContext(ctx).First(&asset, tasks[i].AssetID).Error; err == nil {
				tasks[i].Asset = &asset
			}
		}
	}

	results := make([]InventoryTaskDTO, 0, len(tasks))
	for i := range tasks {
		results = append(results, makeTaskDTO(&tasks[i]))
	}
	return results, total, nil
}

// FindPendingInventoryTaskForUserAsset returns the first pending task for an asset that the user can handle.
func FindPendingInventoryTaskForUserAsset(ctx context.Context, userID, assetID int64) (*InventoryTaskDTO, error) {
	if userID <= 0 || assetID <= 0 {
		return nil, model.ErrInvalidArgument
	}
	var tasks []model.InventoryTask
	err := model.DB.WithContext(ctx).
		Preload("Plan").
		Preload("Asset").
		Where("asset_id = ? AND status = ?", assetID, model.InventoryTaskStatusPending).
		Order("due_date ASC").
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		allowed, allowErr := canUserHandleInventoryTask(ctx, userID, &tasks[i])
		if allowErr != nil {
			return nil, allowErr
		}
		if !allowed {
			continue
		}
		dto := makeTaskDTO(&tasks[i])
		return &dto, nil
	}
	return nil, model.ErrNotFound
}

// GetInventoryTaskDetail loads a task ensuring the user can handle it.
func GetInventoryTaskDetail(ctx context.Context, userID, taskID int64) (*InventoryTaskDetail, error) {
	task, err := loadInventoryTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	allowed, err := canUserHandleInventoryTask(ctx, userID, task)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, model.ErrForbidden
	}

	detail := &InventoryTaskDetail{
		Task:       makeTaskDTO(task),
		PlanDesc:   "",
		AssetNo:    "",
		AssetName:  "",
		AssetModel: "",
		Location:   "",
		PlanDue:    task.Plan.DueDate,
	}
	if task.Plan != nil {
		detail.PlanDesc = task.Plan.Description
	}
	if task.Asset != nil {
		detail.AssetNo = task.Asset.AssetNo
		detail.AssetName = task.Asset.Name
		detail.AssetModel = task.Asset.Model
		detail.Location = task.Asset.Location
	}

	var record model.InventoryRecord
	if err := model.DB.WithContext(ctx).
		Where("task_id = ?", task.ID).
		Order("id DESC").
		Limit(1).
		First(&record).Error; err == nil {
		detail.LastRecord = &InventoryRecordDTO{
			ID:               record.ID,
			Result:           record.Result,
			Message:          record.Message,
			LabelPhotoURL:    buildInventoryRecordPhotoAccessPath(record.ID, "label", record.LabelPhotoPath),
			SerialPhotoURL:   buildInventoryRecordPhotoAccessPath(record.ID, "serial", record.SerialPhotoPath),
			OverviewPhotoURL: buildInventoryRecordPhotoAccessPath(record.ID, "overview", record.OverviewPhotoPath),
			CreatedAt:        record.CreatedAt,
			ClientIP:         record.ClientIP,
		}
	}

	return detail, nil
}

// CompleteInventoryTask marks a task as completed with a result and record entry.
func CompleteInventoryTask(ctx context.Context, userID, taskID int64, result, message, remark, clientIP string, files InventoryPhotoFiles) error {
	if _, ok := allowedResults[strings.TrimSpace(result)]; !ok {
		return fmt.Errorf("%w: invalid result", model.ErrInvalidArgument)
	}
	if err := validateInventoryPhotoFiles(files); err != nil {
		return err
	}

	// 事务外：先把照片写盘（文件 I/O 不再持有 DB 连接）。
	photoPaths, err := saveInventoryRecordPhotos(taskID, userID, files)
	if err != nil {
		return err
	}
	writtenPaths := []string{photoPaths.Label, photoPaths.Serial, photoPaths.Overview}

	// 事务外预取：candidate-user 校验与处理人角色查询必须在事务外完成，
	// 否则在 SetMaxOpenConns(1) 下会与事务持有的连接互相等待导致死锁。
	var preTask model.InventoryTask
	if firstErr := model.DB.WithContext(ctx).
		Preload("Plan").
		Preload("Asset").
		First(&preTask, taskID).Error; firstErr != nil {
		if errors.Is(firstErr, gorm.ErrRecordNotFound) {
			return model.ErrNotFound
		}
		return firstErr
	}
	preCanHandle, err := canUserHandleInventoryTask(ctx, userID, &preTask)
	if err != nil {
		return fmt.Errorf("check inventory task handler: %w", err)
	}
	if !preCanHandle {
		return model.ErrForbidden
	}
	preHandlerRoles, _ := model.GetUserAssignedDepartmentRoles(userID)

	// 事务内：只做 DB 操作。
	txErr := model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := lockInventoryTask(tx, taskID)
		if err != nil {
			return err
		}
		if !preCanHandle {
			return model.ErrForbidden
		}
		if task.Status == model.InventoryTaskStatusCompleted {
			return fmt.Errorf("task already completed")
		}

		now := time.Now()
		task.Status = model.InventoryTaskStatusCompleted
		task.CheckedAt = &now
		task.Remark = strings.TrimSpace(remark)
		if err := tx.Save(task).Error; err != nil {
			return err
		}

		record := model.InventoryRecord{
			TaskID:            &task.ID,
			AssetID:           task.AssetID,
			UserID:            userID,
			Result:            strings.TrimSpace(result),
			Message:           strings.TrimSpace(message),
			LabelPhotoPath:    photoPaths.Label,
			SerialPhotoPath:   photoPaths.Serial,
			OverviewPhotoPath: photoPaths.Overview,
			ClientIP:          strings.TrimSpace(clientIP),
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}

		// 更新关联的workflow状态为completed
		if task.WorkflowID != "" {
			if err := tx.Model(&model.WorkflowInstance{}).
				Where("id = ?", task.WorkflowID).
				Updates(map[string]interface{}{
					"status":       model.WorkflowStatusCompleted,
					"current_step": 1,
					"updated_at":   now,
				}).Error; err != nil {
				return err
			}

			// 创建workflow步骤记录
			step := model.WorkflowStep{
				InstanceID: task.WorkflowID,
				StepNo:     1,
				Role:       "", // 将在下面查询后设置
				HandlerID:  &userID,
				Action:     model.StepActionApprove,
				Comment:    fmt.Sprintf("盘点结果：%s", result),
				FormData: model.FormData{
					"result":  result,
					"message": message,
					"remark":  remark,
				},
				HandledAt: &now,
			}

			// 使用事务外预取的处理人角色，避免在事务内访问全局 DB。
			if len(preHandlerRoles) > 0 {
				step.Role = preHandlerRoles[0]
			}

			if err := tx.Create(&step).Error; err != nil {
				return err
			}
		}

		handlerID := &userID
		return closeInventoryPlanIfNoPendingTx(tx, task.PlanID, handlerID, "")
	})

	if txErr != nil {
		// 事务失败：删除已写照片，避免孤儿文件。
		deleteInventoryPhotoByRelPaths(writtenPaths)
		return txErr
	}
	return nil
}

// ConfirmInventoryTask marks a task completed without explicit result; still writes a record for traceability.
func ConfirmInventoryTask(ctx context.Context, userID, taskID int64, remark, clientIP string) error {
	if err := RefreshInventoryTaskStatuses(ctx); err != nil {
		return err
	}

	// 事务外预取：candidate-user 校验与处理人角色查询必须在事务外完成，
	// 否则在 SetMaxOpenConns(1) 下会与事务持有的连接互相等待导致死锁。
	var preTask model.InventoryTask
	if err := model.DB.WithContext(ctx).
		Preload("Plan").
		Preload("Asset").
		First(&preTask, taskID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ErrNotFound
		}
		return err
	}
	preCanHandle, err := canUserHandleInventoryTask(ctx, userID, &preTask)
	if err != nil {
		return fmt.Errorf("check inventory task handler: %w", err)
	}
	if !preCanHandle {
		return model.ErrForbidden
	}
	preHandlerRoles, _ := model.GetUserAssignedDepartmentRoles(userID)

	return model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := lockInventoryTask(tx, taskID)
		if err != nil {
			return err
		}
		// 防御性重复检查（事务外已校验；此处保留以防预取与锁定之间状态被并发修改）。
		if !preCanHandle {
			return model.ErrForbidden
		}
		if task.Status == model.InventoryTaskStatusCompleted {
			return fmt.Errorf("task already completed")
		}

		now := time.Now()
		task.Status = model.InventoryTaskStatusCompleted
		task.CheckedAt = &now
		task.Remark = strings.TrimSpace(remark)
		if err := tx.Save(task).Error; err != nil {
			return err
		}

		record := model.InventoryRecord{
			TaskID:   &task.ID,
			AssetID:  task.AssetID,
			UserID:   userID,
			Result:   model.InventoryRecordResultMatched,
			Message:  strings.TrimSpace(remark),
			ClientIP: strings.TrimSpace(clientIP),
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}

		// 更新关联的workflow状态为completed
		if task.WorkflowID != "" {
			if err := tx.Model(&model.WorkflowInstance{}).
				Where("id = ?", task.WorkflowID).
				Updates(map[string]interface{}{
					"status":       model.WorkflowStatusCompleted,
					"current_step": 1,
					"updated_at":   now,
				}).Error; err != nil {
				return err
			}

			// 创建workflow步骤记录
			step := model.WorkflowStep{
				InstanceID: task.WorkflowID,
				StepNo:     1,
				Role:       "",
				HandlerID:  &userID,
				Action:     model.StepActionApprove,
				Comment:    "盘点确认",
				FormData: model.FormData{
					"result": model.InventoryRecordResultMatched,
					"remark": remark,
				},
				HandledAt: &now,
			}

			// 使用事务外预取的处理人角色，避免在事务内访问全局 DB。
			if len(preHandlerRoles) > 0 {
				step.Role = preHandlerRoles[0]
			}

			if err := tx.Create(&step).Error; err != nil {
				return err
			}
		}

		handlerID := &userID
		return closeInventoryPlanIfNoPendingTx(tx, task.PlanID, handlerID, "")
	})
}

// GetInventoryTaskBasic fetches a task by ID.
func GetInventoryTaskBasic(ctx context.Context, taskID int64) (*model.InventoryTask, error) {
	if taskID <= 0 {
		return nil, model.ErrInvalidArgument
	}
	var task model.InventoryTask
	if err := model.DB.WithContext(ctx).First(&task, taskID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return &task, nil
}

func canUserHandleInventoryTask(ctx context.Context, userID int64, task *model.InventoryTask) (bool, error) {
	if task == nil || userID <= 0 {
		return false, model.ErrInvalidArgument
	}
	if workflowUserIDs, hasWorkflowAuthority, err := resolveInventoryTaskWorkflowUserIDs(ctx, task); err != nil {
		return false, err
	} else if hasWorkflowAuthority {
		for _, id := range workflowUserIDs {
			if id == userID {
				return true, nil
			}
		}
		return false, nil
	}
	if task.AssigneeID == userID {
		return true, nil
	}
	ids, err := resolveInventoryTaskCandidateUserIDs(ctx, task)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if id == userID {
			return true, nil
		}
	}
	return false, nil
}

func resolveInventoryTaskWorkflowUserIDs(ctx context.Context, task *model.InventoryTask) ([]int64, bool, error) {
	if task == nil || strings.TrimSpace(task.WorkflowID) == "" {
		return nil, false, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var workflow model.WorkflowInstance
	if err := model.DB.WithContext(ctx).First(&workflow, "id = ?", strings.TrimSpace(task.WorkflowID)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if workflow.Status != model.WorkflowStatusPending || workflow.BusinessType != model.BusinessTypeInventory {
		return nil, false, nil
	}

	expectedRole := strings.TrimSpace(workflow.GetCurrentStepRole())
	if expectedRole == "" {
		expectedRole = strings.TrimSpace(workflow.CurrentRole)
	}
	if delegatedTo, err := resolveInventoryWorkflowDelegatedToUserID(ctx, &workflow, task.AssigneeID, expectedRole); err != nil {
		return nil, false, err
	} else if delegatedTo > 0 {
		return []int64{delegatedTo}, true, nil
	}

	ids := []int64{}
	seen := map[int64]struct{}{}
	addIDs := func(values ...int64) {
		for _, id := range values {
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

	addIDs(task.AssigneeID)

	deptID := ResolveInventoryTaskDepartmentID(task.Asset)
	if deptID == 0 && task.AssigneeID > 0 {
		if assigneeDeptID, err := model.GetUserDepartmentID(task.AssigneeID); err == nil && assigneeDeptID > 0 {
			deptID = assigneeDeptID
		}
	}
	if deptID > 0 {
		if adminIDs, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil {
			addIDs(adminIDs...)
		}
		if engineerIDs := resolveInventoryTaskITEngineerUserIDs(deptID); len(engineerIDs) > 0 {
			addIDs(engineerIDs...)
		}
	}

	var admins []int64
	if err := model.DB.WithContext(ctx).
		Model(&model.User{}).
		Where("status = ? AND role = ?", model.UserStatusActive, model.RoleAdmin).
		Pluck("id", &admins).Error; err != nil {
		return nil, false, err
	}
	addIDs(admins...)

	return ids, true, nil
}

func resolveInventoryWorkflowDelegatedToUserID(ctx context.Context, workflow *model.WorkflowInstance, taskAssigneeID int64, expectedRole string) (int64, error) {
	if workflow == nil || strings.TrimSpace(workflow.ID) == "" || workflow.CurrentStep <= 0 {
		return 0, nil
	}
	expectedRole = strings.TrimSpace(expectedRole)
	if expectedRole == "" {
		return 0, nil
	}
	var delegation model.WorkflowDelegation
	if err := model.DB.WithContext(ctx).
		Where("workflow_id = ? AND step_no = ?", strings.TrimSpace(workflow.ID), workflow.CurrentStep).
		Order("id DESC").
		First(&delegation).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, nil
		}
		return 0, err
	}
	if strings.TrimSpace(delegation.Role) != expectedRole || delegation.ToUserID <= 0 {
		return 0, nil
	}
	return delegation.ToUserID, nil
}

func resolveInventoryTaskITEngineerUserIDs(deptID int64) []int64 {
	if deptID <= 0 {
		return nil
	}
	if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleITEngineer); err == nil && len(ids) > 0 {
		return ids
	}
	if ids, _, err := model.ResolveDepartmentITEngineerUserIDs(deptID); err == nil && len(ids) > 0 {
		return ids
	}
	return nil
}

func resolveInventoryTaskCandidateUserIDs(ctx context.Context, task *model.InventoryTask) ([]int64, error) {
	users, err := resolveInventoryTaskCandidateUsers(ctx, task)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(users))
	seen := map[int64]struct{}{}
	for i := range users {
		id := users[i].ID
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

// GetInventoryTaskCandidateNames returns candidate handler names for an inventory task.
func GetInventoryTaskCandidateNames(ctx context.Context, taskID int64) ([]string, error) {
	if taskID <= 0 {
		return nil, model.ErrInvalidArgument
	}
	task, err := loadInventoryTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	users, err := resolveInventoryTaskCandidateUsers(ctx, task)
	if err != nil {
		return nil, err
	}
	return inventoryCandidateNames(users), nil
}

func resolveInventoryTaskCandidateUsers(ctx context.Context, task *model.InventoryTask) ([]model.User, error) {
	if task == nil {
		return nil, model.ErrInvalidArgument
	}
	if ctx == nil {
		ctx = context.Background()
	}
	asset := task.Asset
	if asset == nil && task.AssetID > 0 {
		var loaded model.ITAsset
		if err := model.DB.WithContext(ctx).Select("id", "responsible_department_id", "responsible_user_id").First(&loaded, task.AssetID).Error; err == nil {
			asset = &loaded
		}
	}

	deptID := int64(0)
	if asset != nil {
		if asset.ResponsibleDepartmentID != nil {
			deptID = *asset.ResponsibleDepartmentID
		}
		if deptID == 0 && asset.ResponsibleUserID != nil {
			if id, err := model.GetUserDepartmentID(*asset.ResponsibleUserID); err == nil {
				deptID = id
			}
		}
	}

	candidateUsers := make([]model.User, 0)
	candidateUserIDs := map[int64]struct{}{}
	pendingUserIDs := map[int64]struct{}{}
	addUsers := func(users []model.User) {
		for i := range users {
			id := users[i].ID
			if id <= 0 {
				continue
			}
			if _, ok := candidateUserIDs[id]; ok {
				continue
			}
			candidateUserIDs[id] = struct{}{}
			candidateUsers = append(candidateUsers, users[i])
		}
	}
	addUserIDs := func(ids []int64) {
		for _, id := range ids {
			if id <= 0 {
				continue
			}
			if _, ok := candidateUserIDs[id]; ok {
				continue
			}
			pendingUserIDs[id] = struct{}{}
		}
	}

	if task.AssigneeID > 0 {
		var assignee model.User
		if err := model.DB.WithContext(ctx).
			Where("id = ? AND status = ?", task.AssigneeID, model.UserStatusActive).
			First(&assignee).Error; err == nil {
			addUsers([]model.User{assignee})
		}
	}

	if deptID > 0 {
		if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil && len(ids) > 0 {
			addUserIDs(ids)
		}
	}

	if deptID > 0 {
		if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleITEngineer); err == nil && len(ids) > 0 {
			addUserIDs(ids)
		} else if ids, _, itErr := model.ResolveDepartmentITEngineerUserIDs(deptID); itErr == nil && len(ids) > 0 {
			addUserIDs(ids)
		}
	}

	if len(pendingUserIDs) > 0 {
		ids := make([]int64, 0, len(pendingUserIDs))
		for id := range pendingUserIDs {
			ids = append(ids, id)
		}
		var scopedUsers []model.User
		if err := model.DB.WithContext(ctx).
			Where("id IN ? AND status = ?", ids, model.UserStatusActive).
			Find(&scopedUsers).Error; err != nil {
			return nil, err
		}
		addUsers(scopedUsers)
	}
	return candidateUsers, nil
}

func inventoryCandidateNames(users []model.User) []string {
	if len(users) == 0 {
		return nil
	}
	names := make([]string, 0, len(users))
	seen := map[string]struct{}{}
	for i := range users {
		name := strings.TrimSpace(users[i].RealName)
		if name == "" {
			name = strings.TrimSpace(users[i].Username)
		}
		if name == "" {
			name = fmt.Sprintf("%d", users[i].ID)
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

type inventoryRecordPhotoPaths struct {
	Label    string
	Serial   string
	Overview string
}

func saveInventoryRecordPhotos(taskID, userID int64, files InventoryPhotoFiles) (*inventoryRecordPhotoPaths, error) {
	uploadRoot := resolveInventoryUploadRoot()

	labelPath, err := saveInventoryPhotoFileTo(uploadRoot, taskID, userID, "label", files.Label.Data)
	if err != nil {
		return nil, err
	}
	serialPath, err := saveInventoryPhotoFileTo(uploadRoot, taskID, userID, "serial", files.Serial.Data)
	if err != nil {
		deleteInventoryPhotoByRelPathsUnder(uploadRoot, []string{labelPath})
		return nil, err
	}
	overviewPath, err := saveInventoryPhotoFileTo(uploadRoot, taskID, userID, "overview", files.Overview.Data)
	if err != nil {
		deleteInventoryPhotoByRelPathsUnder(uploadRoot, []string{labelPath, serialPath})
		return nil, err
	}

	return &inventoryRecordPhotoPaths{
		Label:    labelPath,
		Serial:   serialPath,
		Overview: overviewPath,
	}, nil
}

func imageExtensionForMIME(mimeType string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg", "image/jpg":
		return "jpg", true
	case "image/png":
		return "png", true
	case "image/webp":
		return "webp", true
	case "image/heic":
		return "heic", true
	case "image/heif":
		return "heif", true
	default:
		return "", false
	}
}

func inventoryUploadRoot() string {
	cfg := config.GetConfig()
	if cfg == nil {
		return "./uploads"
	}
	root := strings.TrimSpace(cfg.Upload.Path)
	if root == "" {
		return "./uploads"
	}
	return root
}

func inventoryUploadMaxSize() int64 {
	cfg := config.GetConfig()
	if cfg == nil || cfg.Upload.MaxSize <= 0 {
		return 10 * 1024 * 1024
	}
	return cfg.Upload.MaxSize
}

// InventoryPhotoFile 表示一张已解包的照片字节（multipart 读取后、落盘前）。
type InventoryPhotoFile struct {
	Data []byte
}

// InventoryPhotoFiles 三张盘点证据照片（全部必填）。
type InventoryPhotoFiles struct {
	Label    InventoryPhotoFile
	Serial   InventoryPhotoFile
	Overview InventoryPhotoFile
}

// InventoryUploadMaxSize 导出单张照片大小上限，供 handler 早拒超大文件。
func InventoryUploadMaxSize() int64 {
	return inventoryUploadMaxSize()
}

// validateInventoryPhotoFiles 校验三张照片字节均非空（全部必填）。
func validateInventoryPhotoFiles(files InventoryPhotoFiles) error {
	if len(files.Label.Data) == 0 {
		return fmt.Errorf("%w: missing label photo", model.ErrInvalidArgument)
	}
	if len(files.Serial.Data) == 0 {
		return fmt.Errorf("%w: missing serial photo", model.ErrInvalidArgument)
	}
	if len(files.Overview.Data) == 0 {
		return fmt.Errorf("%w: missing overview photo", model.ErrInvalidArgument)
	}
	return nil
}

// saveInventoryPhotoFileTo 把照片字节写入 uploadRoot 下的 inventory/{YYYYMMDD}/ 目录，
// 返回相对路径（相对 uploadRoot）。可测试：uploadRoot 由参数注入。
func saveInventoryPhotoFileTo(uploadRoot string, taskID, userID int64, kind string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: empty %s photo", model.ErrInvalidArgument, kind)
	}

	if _, ok := normalizeInventoryPhotoKind(kind); !ok {
		return "", fmt.Errorf("%w: invalid photo kind", model.ErrInvalidArgument)
	}

	mimeType := http.DetectContentType(data)
	ext, ok := imageExtensionForMIME(mimeType)
	if !ok {
		return "", fmt.Errorf("%w: unsupported image type", model.ErrInvalidArgument)
	}

	maxSize := inventoryUploadMaxSize()
	if maxSize > 0 && int64(len(data)) > maxSize {
		return "", fmt.Errorf("%w: photo too large", model.ErrInvalidArgument)
	}

	dateDir := time.Now().Format("20060102")
	relDir := filepath.Join("inventory", dateDir)
	absDir := filepath.Join(uploadRoot, relDir)
	if err := os.MkdirAll(absDir, 0o750); err != nil {
		return "", err
	}

	filename := fmt.Sprintf("task_%d_user_%d_%d_%s.%s", taskID, userID, time.Now().UnixNano(), kind, ext)
	absPath := filepath.Join(absDir, filename)
	if err := os.WriteFile(absPath, data, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(relDir, filename)), nil
}

// deleteInventoryPhotoByRelPathsUnder 删除 uploadRoot 下指定的相对路径文件，已不存在则忽略。
// 可测试：uploadRoot 由参数注入。
func deleteInventoryPhotoByRelPathsUnder(uploadRoot string, relPaths []string) {
	root := filepath.Clean(uploadRoot)
	sep := string(os.PathSeparator)
	for _, rel := range relPaths {
		trimmed := strings.TrimSpace(rel)
		if trimmed == "" {
			continue
		}
		// 拒绝目录穿越输入
		if trimmed == "." || strings.HasPrefix(trimmed, "..") {
			continue
		}
		abs := filepath.Clean(filepath.Join(root, filepath.FromSlash(trimmed)))
		// 最终路径必须位于 uploadRoot 之内
		if abs == root || !strings.HasPrefix(abs, root+sep) {
			continue
		}
		_ = os.Remove(abs)
	}
}

// resolveInventoryUploadRoot 解析上传根目录，空配置兜底为 ./uploads。
func resolveInventoryUploadRoot() string {
	return inventoryUploadRoot()
}

// deleteInventoryPhotoByRelPaths 删除当前配置上传根目录下的指定相对路径文件。
func deleteInventoryPhotoByRelPaths(relPaths []string) {
	deleteInventoryPhotoByRelPathsUnder(resolveInventoryUploadRoot(), relPaths)
}

func normalizeInventoryPhotoKind(kind string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "label":
		return "label", true
	case "serial":
		return "serial", true
	case "overview":
		return "overview", true
	default:
		return "", false
	}
}

func buildInventoryRecordPhotoAccessPath(recordID int64, kind, storedPath string) string {
	if recordID <= 0 || strings.TrimSpace(storedPath) == "" {
		return ""
	}
	normalized, ok := normalizeInventoryPhotoKind(kind)
	if !ok {
		return ""
	}
	return fmt.Sprintf("/api/inventory/records/%d/photos/%s", recordID, url.PathEscape(normalized))
}

// BuildInventoryRecordPhotoAccessURL builds absolute photo access URL for exports and notifications.
func BuildInventoryRecordPhotoAccessURL(recordID int64, kind, storedPath string) string {
	path := buildInventoryRecordPhotoAccessPath(recordID, kind, storedPath)
	if path == "" {
		return ""
	}
	return GetPublicBaseURL() + path
}

func resolveInventoryPhotoAbsolutePath(storedPath string) (string, error) {
	cleanRelative := filepath.Clean(strings.TrimSpace(storedPath))
	if cleanRelative == "" || cleanRelative == "." || strings.HasPrefix(cleanRelative, "..") {
		return "", fmt.Errorf("%w: invalid photo path", model.ErrInvalidArgument)
	}

	uploadRoot := filepath.Clean(inventoryUploadRoot())
	absPath := filepath.Clean(filepath.Join(uploadRoot, cleanRelative))
	if absPath != uploadRoot && !strings.HasPrefix(absPath, uploadRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: invalid photo path", model.ErrInvalidArgument)
	}
	return absPath, nil
}

func hasInventoryElevatedRole(roles []string) bool {
	return containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin) || containsRole(roles, model.RoleITEngineer)
}

// GetInventoryRecordPhotoPath validates permissions and returns absolute photo path by record ID and photo kind.
func GetInventoryRecordPhotoPath(ctx context.Context, recordID int64, kind string, userID int64, roles []string) (string, error) {
	if recordID <= 0 || userID <= 0 {
		return "", fmt.Errorf("%w: invalid record request", model.ErrInvalidArgument)
	}

	normalizedKind, ok := normalizeInventoryPhotoKind(kind)
	if !ok {
		return "", fmt.Errorf("%w: invalid photo kind", model.ErrInvalidArgument)
	}

	var record model.InventoryRecord
	if err := model.DB.WithContext(ctx).Preload("Task").First(&record, recordID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", model.ErrNotFound
		}
		return "", err
	}

	if !hasInventoryElevatedRole(roles) {
		if record.UserID != userID {
			if record.Task == nil || record.Task.AssigneeID != userID {
				return "", model.ErrForbidden
			}
		}
	}

	storedPath := ""
	switch normalizedKind {
	case "label":
		storedPath = record.LabelPhotoPath
	case "serial":
		storedPath = record.SerialPhotoPath
	case "overview":
		storedPath = record.OverviewPhotoPath
	}

	if strings.TrimSpace(storedPath) == "" {
		return "", model.ErrNotFound
	}
	absPath, err := resolveInventoryPhotoAbsolutePath(storedPath)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Stat(absPath); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return "", model.ErrNotFound
		}
		return "", statErr
	}
	return absPath, nil
}

func containsRole(roles []string, role string) bool {
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}

// GetPublicBaseURL returns the configured base URL used for QR codes.
func GetPublicBaseURL() string {
	baseURL, err := model.GetSettingValue("server.base_url")
	if err == nil {
		baseURL = strings.TrimSpace(baseURL)
	}
	if baseURL == "" {
		cfg := config.GetConfig()
		baseURL = strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
	}
	return strings.TrimRight(baseURL, "/")
}

func makeTaskDTO(task *model.InventoryTask) InventoryTaskDTO {
	dto := InventoryTaskDTO{
		ID:         task.ID,
		PlanID:     task.PlanID,
		AssetID:    task.AssetID,
		WorkflowID: task.WorkflowID,
		Status:     task.Status,
		DueDate:    task.DueDate,
		CheckedAt:  task.CheckedAt,
		Remark:     task.Remark,
		AssigneeID: task.AssigneeID,
	}
	if task.Plan != nil {
		dto.PlanName = task.Plan.Name
		dto.PlanDueDate = task.Plan.DueDate
	}
	if task.Asset != nil {
		dto.AssetNo = task.Asset.AssetNo
		dto.AssetName = task.Asset.Name
		dto.AssetModel = task.Asset.Model
		dto.AssetBrand = task.Asset.Brand
		dto.AssetSN = task.Asset.SN
		if task.Asset.Category != "" {
			dto.AssetCategory = task.Asset.GetCategoryName()
		}
	}
	return dto
}

func loadInventoryTask(ctx context.Context, taskID int64) (*model.InventoryTask, error) {
	if taskID <= 0 {
		return nil, model.ErrInvalidArgument
	}
	var task model.InventoryTask
	err := model.DB.WithContext(ctx).
		Preload("Plan").
		Preload("Asset").
		First(&task, taskID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return &task, nil
}

func lockInventoryTask(tx *gorm.DB, taskID int64) (*model.InventoryTask, error) {
	if taskID <= 0 {
		return nil, model.ErrInvalidArgument
	}
	var task model.InventoryTask
	err := tx.Preload("Plan").Preload("Asset").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&task, taskID).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return &task, nil
}

// InventoryPlanPhotoStats 盘点计划照片统计
type InventoryPlanPhotoStats struct {
	TotalTasks         int64   `json:"total_tasks"`
	CompletedTasks     int64   `json:"completed_tasks"`
	TasksWithPhotos    int64   `json:"tasks_with_photos"`
	TasksWithoutPhotos int64   `json:"tasks_without_photos"`
	PhotoCompleteness  float64 `json:"photo_completeness"` // 照片完整度百分比
	TotalPhotos        int64   `json:"total_photos"`
	LabelPhotos        int64   `json:"label_photos"`
	SerialPhotos       int64   `json:"serial_photos"`
	OverviewPhotos     int64   `json:"overview_photos"`
}

// CreateInventoryPhotosZip 创建包含所有盘点照片的ZIP文件
func CreateInventoryPhotosZip(plan *model.InventoryPlan, tasks []model.InventoryTask, records []model.InventoryRecord) (*bytes.Buffer, error) {
	buf := new(bytes.Buffer)
	zipWriter := NewZipWriter(buf)
	defer zipWriter.Close()

	// 为每个盘点记录添加照片到ZIP
	recordMap := make(map[int64][]model.InventoryRecord)
	for _, rec := range records {
		taskID := int64(0)
		if rec.TaskID != nil {
			taskID = *rec.TaskID
		}
		if taskID != 0 {
			recordMap[taskID] = append(recordMap[taskID], rec)
		}
	}

	// 创建任务映射
	taskMap := make(map[int64]model.InventoryTask)
	for _, task := range tasks {
		taskMap[task.ID] = task
	}

	// 遍历所有任务，添加照片
	for taskID, taskRecords := range recordMap {
		task := taskMap[taskID]
		assetNo := "未知资产"
		if task.Asset != nil {
			assetNo = task.Asset.AssetNo
			if assetNo == "" {
				assetNo = fmt.Sprintf("Asset_%d", task.AssetID)
			}
		}

		for idx, rec := range taskRecords {
			timestamp := rec.CreatedAt.Format("20060102_150405")
			userName := "未知用户"
			if rec.User != nil {
				userName = rec.User.RealName
				if userName == "" {
					userName = rec.User.Username
				}
			}
			prefix := fmt.Sprintf("%s_%s_%s_%d", assetNo, userName, timestamp, idx+1)

			// 添加资产标签照片
			if rec.LabelPhotoPath != "" {
				if absPath, err := resolveInventoryPhotoAbsolutePath(rec.LabelPhotoPath); err == nil {
					// #nosec G304 -- resolveInventoryPhotoAbsolutePath constrains path to inventory upload root.
					if data, err := os.ReadFile(absPath); err == nil {
						zipWriter.AddFile(fmt.Sprintf("%s_资产标签.%s", prefix, getImageExtension(rec.LabelPhotoPath)), data)
					}
				}
			}

			// 添加序列号照片
			if rec.SerialPhotoPath != "" {
				if absPath, err := resolveInventoryPhotoAbsolutePath(rec.SerialPhotoPath); err == nil {
					// #nosec G304 -- resolveInventoryPhotoAbsolutePath constrains path to inventory upload root.
					if data, err := os.ReadFile(absPath); err == nil {
						zipWriter.AddFile(fmt.Sprintf("%s_序列号.%s", prefix, getImageExtension(rec.SerialPhotoPath)), data)
					}
				}
			}

			// 添加总体照片
			if rec.OverviewPhotoPath != "" {
				if absPath, err := resolveInventoryPhotoAbsolutePath(rec.OverviewPhotoPath); err == nil {
					// #nosec G304 -- resolveInventoryPhotoAbsolutePath constrains path to inventory upload root.
					if data, err := os.ReadFile(absPath); err == nil {
						zipWriter.AddFile(fmt.Sprintf("%s_总体.%s", prefix, getImageExtension(rec.OverviewPhotoPath)), data)
					}
				}
			}
		}
	}

	if err := zipWriter.Close(); err != nil {
		return nil, err
	}

	return buf, nil
}

// GetInventoryPlanPhotoStats 获取盘点计划的照片统计信息
func GetInventoryPlanPhotoStats(ctx context.Context, planID int64) (*InventoryPlanPhotoStats, error) {
	stats := &InventoryPlanPhotoStats{}

	db := model.DB.WithContext(ctx)

	// 获取总任务数
	if err := db.Model(&model.InventoryTask{}).
		Where("plan_id = ?", planID).
		Count(&stats.TotalTasks).Error; err != nil {
		return nil, err
	}

	// 获取已完成任务数
	if err := db.Model(&model.InventoryTask{}).
		Where("plan_id = ? AND status = ?", planID, model.InventoryTaskStatusCompleted).
		Count(&stats.CompletedTasks).Error; err != nil {
		return nil, err
	}

	// 获取所有盘点记录
	var records []model.InventoryRecord
	if err := db.Where("task_id IN (SELECT id FROM inventory_tasks WHERE plan_id = ?)", planID).
		Find(&records).Error; err != nil {
		return nil, err
	}

	// 统计有照片的任务数
	tasksWithPhotos := make(map[int64]bool)
	for _, rec := range records {
		if rec.TaskID != nil && (*rec.TaskID) != 0 {
			if rec.LabelPhotoPath != "" || rec.SerialPhotoPath != "" || rec.OverviewPhotoPath != "" {
				tasksWithPhotos[*rec.TaskID] = true
			}
		}
	}
	stats.TasksWithPhotos = int64(len(tasksWithPhotos))
	stats.TasksWithoutPhotos = stats.CompletedTasks - stats.TasksWithPhotos

	// 计算完整度
	if stats.CompletedTasks > 0 {
		stats.PhotoCompleteness = float64(stats.TasksWithPhotos) / float64(stats.CompletedTasks) * 100
	}

	// 统计照片总数
	for _, rec := range records {
		if rec.LabelPhotoPath != "" {
			stats.LabelPhotos++
		}
		if rec.SerialPhotoPath != "" {
			stats.SerialPhotos++
		}
		if rec.OverviewPhotoPath != "" {
			stats.OverviewPhotos++
		}
	}
	stats.TotalPhotos = stats.LabelPhotos + stats.SerialPhotos + stats.OverviewPhotos

	return stats, nil
}

func getImageExtension(path string) string {
	path = strings.ToLower(path)
	if strings.HasSuffix(path, ".jpg") || strings.HasSuffix(path, ".jpeg") {
		return "jpg"
	}
	if strings.HasSuffix(path, ".png") {
		return "png"
	}
	if strings.HasSuffix(path, ".gif") {
		return "gif"
	}
	if strings.HasSuffix(path, ".webp") {
		return "webp"
	}
	return "jpg"
}

// ZipWriter 简单的ZIP写入器
type ZipWriter struct {
	writer *bytes.Buffer
	files  map[string][]byte
}

func NewZipWriter(w *bytes.Buffer) *ZipWriter {
	return &ZipWriter{
		writer: w,
		files:  make(map[string][]byte),
	}
}

func (z *ZipWriter) AddFile(name string, data []byte) {
	z.files[name] = data
}

func (z *ZipWriter) Close() error {
	// 使用archive/zip创建ZIP文件
	zipFile := bytes.NewBuffer(nil)
	zipWriter := zip.NewWriter(zipFile)

	for name, data := range z.files {
		w, err := zipWriter.Create(name)
		if err != nil {
			continue
		}
		if _, writeErr := w.Write(data); writeErr != nil {
			return writeErr
		}
	}

	if closeErr := zipWriter.Close(); closeErr != nil {
		return closeErr
	}
	_, _ = z.writer.Write(zipFile.Bytes()) // bytes.Buffer.Write always succeeds.
	return nil
}
