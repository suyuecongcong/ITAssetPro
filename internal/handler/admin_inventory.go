package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InventoryTaskStats struct {
	Total     int64 `json:"total"`
	Pending   int64 `json:"pending"`
	Completed int64 `json:"completed"`
	Expired   int64 `json:"expired"`
}

// GetInventoryHealthMetrics 提供盘点健康度概览数据
func (h *AdminHandler) GetInventoryHealthMetrics(c *gin.Context) {
	metrics, err := service.GetInventoryHealthMetrics(c.Request.Context())
	if err != nil {
		util.InternalError(c, "获取盘点健康度失败: "+err.Error())
		return
	}
	util.Success(c, metrics)
}

// ListInventoryAssetHistory 返回资产盘点历史记录
func (h *AdminHandler) ListInventoryAssetHistory(c *gin.Context) {
	assetIDStr := c.Param("asset_id")
	assetID, err := strconv.ParseInt(assetIDStr, 10, 64)
	if err != nil || assetID <= 0 {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	resultFilter := strings.TrimSpace(c.DefaultQuery("result", ""))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	records, total, err := service.ListInventoryHistory(c.Request.Context(), assetID, resultFilter, page, pageSize)
	if err != nil {
		if errors.Is(err, model.ErrInvalidArgument) {
			util.BadRequest(c, err.Error())
			return
		}
		util.InternalError(c, "获取盘点历史失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{
		"asset_id": assetID,
		"records":  records,
		"total":    total,
		"page":     page,
		"page_size": func() int {
			if pageSize <= 0 {
				return 20
			}
			return pageSize
		}(),
	})
}

type InventoryPlanResponse struct {
	ID          int64              `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Status      string             `json:"status"`
	DueDate     time.Time          `json:"due_date"`
	CreatedBy   UserBasic          `json:"created_by"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
	TaskStats   InventoryTaskStats `json:"task_stats"`
}

type InventoryTaskResponse struct {
	ID            int64                       `json:"id"`
	PlanID        int64                       `json:"plan_id"`
	AssetID       int64                       `json:"asset_id"`
	AssetNo       string                      `json:"asset_no"`
	AssetName     string                      `json:"asset_name"`
	AssetModel    string                      `json:"asset_model"`
	AssetCategory string                      `json:"asset_category"`
	AssigneeID    int64                       `json:"assignee_id"`
	AssigneeName  string                      `json:"assignee_name"`
	WorkflowID    string                      `json:"workflow_id"`
	Status        string                      `json:"status"`
	DueDate       time.Time                   `json:"due_date"`
	CheckedAt     *time.Time                  `json:"checked_at"`
	Remark        string                      `json:"remark"`
	CheckedByID   int64                       `json:"checked_by_id,omitempty"`
	CheckedBy     string                      `json:"checked_by_name,omitempty"`
	LastResult    string                      `json:"last_result,omitempty"`
	LastMessage   string                      `json:"last_message,omitempty"`
	ClientIP      string                      `json:"client_ip,omitempty"`
	LastPhotos    *InventoryTaskPhotoResponse `json:"last_photos,omitempty"`
}

type InventoryTaskPhotoResponse struct {
	LabelPhotoURL    string `json:"label_photo_url,omitempty"`
	SerialPhotoURL   string `json:"serial_photo_url,omitempty"`
	OverviewPhotoURL string `json:"overview_photo_url,omitempty"`
}

func loadLatestInventoryRecordsByTaskIDs(taskIDs []int64, withUser bool) (map[int64]model.InventoryRecord, error) {
	result := make(map[int64]model.InventoryRecord)
	if len(taskIDs) == 0 {
		return result, nil
	}

	latestSubQuery := model.DB.Model(&model.InventoryRecord{}).
		Select("MAX(id)").
		Where("task_id IN ?", taskIDs).
		Group("task_id")

	query := model.DB.Where("id IN (?)", latestSubQuery)
	if withUser {
		query = query.Preload("User")
	}

	var records []model.InventoryRecord
	if err := query.Find(&records).Error; err != nil {
		return nil, err
	}

	for _, rec := range records {
		if rec.TaskID != nil && *rec.TaskID != 0 {
			result[*rec.TaskID] = rec
		}
	}

	return result, nil
}

type CreateInventoryPlanRequest struct {
	Name        string   `json:"name" binding:"required"`
	Description string   `json:"description"`
	DueDate     string   `json:"due_date" binding:"required"`
	AssetIDs    []int64  `json:"asset_ids"`
	Type        string   `json:"type"`
	Categories  []string `json:"categories"`
}

type UpdateInventoryPlanRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	DueDate     string `json:"due_date" binding:"required"`
}

var updateInventoryPlanBeforeTransactionHook func(planID int64) error
var notifyInventoryTasksAssignedHook func(tasks []model.InventoryTask)
var errInventoryPlanNotRunning = errors.New("inventory plan is not running")
var errInventoryTaskWorkflowNotFound = errors.New("inventory task workflow not found")

func enqueueInventoryTaskAssignmentNotifications(taskIDs []int64) {
	if len(taskIDs) == 0 {
		return
	}

	seen := make(map[int64]struct{}, len(taskIDs))
	orderedIDs := make([]int64, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		if taskID <= 0 {
			continue
		}
		if _, exists := seen[taskID]; exists {
			continue
		}
		seen[taskID] = struct{}{}
		orderedIDs = append(orderedIDs, taskID)
	}
	if len(orderedIDs) == 0 {
		return
	}

	var tasks []model.InventoryTask
	if err := model.DB.
		Preload("Plan").
		Preload("Asset", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Where("id IN ?", orderedIDs).
		Find(&tasks).Error; err != nil {
		log.Printf("load inventory tasks for notification failed: %v", err)
		return
	}
	if len(tasks) == 0 {
		return
	}

	taskByID := make(map[int64]model.InventoryTask, len(tasks))
	for _, task := range tasks {
		taskByID[task.ID] = task
	}

	orderedTasks := make([]model.InventoryTask, 0, len(orderedIDs))
	for _, taskID := range orderedIDs {
		task, ok := taskByID[taskID]
		if !ok {
			continue
		}
		orderedTasks = append(orderedTasks, task)
	}
	if len(orderedTasks) == 0 {
		return
	}

	if notifyInventoryTasksAssignedHook != nil {
		cloned := make([]model.InventoryTask, len(orderedTasks))
		copy(cloned, orderedTasks)
		notifyInventoryTasksAssignedHook(cloned)
		return
	}

	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyInventoryTasksAssigned(context.Background(), orderedTasks)
		}
	})
}

func (h *AdminHandler) InventoryPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	plans, err := h.loadInventoryPlanResponses()
	if err != nil {
		util.InternalError(c, "加载盘点计划失败: "+err.Error())
		return
	}

	c.HTML(http.StatusOK, "admin_inventory.html", gin.H{
		"title":      util.TitleWithSystemName("资产盘点"),
		"page_title": "资产盘点",
		"user":       user,
		"role":       role,
		"plans":      plans,
	})
}

func (h *AdminHandler) ListInventoryPlans(c *gin.Context) {
	plans, err := h.loadInventoryPlanResponses()
	if err != nil {
		util.InternalError(c, "获取盘点计划失败: "+err.Error())
		return
	}
	util.Success(c, plans)
}

func (h *AdminHandler) CreateInventoryPlan(c *gin.Context) {
	var req CreateInventoryPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		util.BadRequest(c, "计划名称不能为空")
		return
	}

	planType := strings.TrimSpace(req.Type)
	if planType == "" {
		planType = "mixed"
	}
	switch planType {
	case "mixed", "responsible", "idle", "admin":
	default:
		util.BadRequest(c, "盘点类型无效")
		return
	}

	dueDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(req.DueDate), time.Local)
	if err != nil {
		util.BadRequest(c, "截止日期格式应为 YYYY-MM-DD")
		return
	}

	var assets []model.ITAsset
	categories := make([]string, 0, len(req.Categories))
	for _, cat := range req.Categories {
		cat = strings.TrimSpace(cat)
		if cat != "" {
			categories = append(categories, cat)
		}
	}

	// 资产范围优先使用显式资产 ID；若未提供，则按类别全选。
	query := model.DB.Model(&model.ITAsset{})
	if len(req.AssetIDs) > 0 {
		query = query.Where("id IN ?", req.AssetIDs)
	} else if len(categories) > 0 {
		query = query.Where("category IN ?", categories)
	} else {
		util.BadRequest(c, "请选择盘点类别")
		return
	}

	if operationErr := query.Find(&assets).Error; operationErr != nil {
		util.InternalError(c, "查询资产失败: "+operationErr.Error())
		return
	}
	if len(assets) == 0 {
		msg := "未找到任何资产，请调整类别"
		if len(req.AssetIDs) > 0 {
			msg = "未找到任何资产，请检查资产选择"
		}
		util.BadRequest(c, msg)
		return
	}

	userID := middleware.GetCurrentUserID(c)
	plan := model.InventoryPlan{
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		DueDate:     dueDate,
		Status:      model.InventoryPlanStatusRunning,
		CreatedByID: userID,
	}

	var skippedAssets []int64
	var createdTasks []model.InventoryTask
	resolveDepartmentITAssigneeIDs := func(deptID int64) ([]int64, error) {
		if deptID <= 0 {
			return nil, nil
		}
		if roleIDs, _, roleErr := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleITEngineer); roleErr != nil {
			return nil, roleErr
		} else if len(roleIDs) > 0 {
			return roleIDs, nil
		}
		itIDs, _, itErr := model.ResolveDepartmentITEngineerUserIDs(deptID)
		if itErr != nil {
			return nil, itErr
		}
		return itIDs, nil
	}
	type locationRoleResolution struct {
		userIDs []int64
		err     error
	}
	locationRoleCache := make(map[string]locationRoleResolution)
	resolveLocationRoleAssigneeIDs := func(asset *model.ITAsset, role string) ([]int64, error) {
		if asset == nil {
			return nil, nil
		}
		location := strings.TrimSpace(asset.PendingLocation)
		if location == "" {
			location = strings.TrimSpace(asset.Location)
		}
		if location == "" {
			return nil, nil
		}
		key := strings.ToLower(location) + "\x00" + strings.TrimSpace(role)
		if cached, ok := locationRoleCache[key]; ok {
			return cached.userIDs, cached.err
		}
		userIDs, _, resolveErr := model.ResolveLocationRoleUserIDs(location, role)
		locationRoleCache[key] = locationRoleResolution{userIDs: userIDs, err: resolveErr}
		return userIDs, resolveErr
	}

	// 兜底指派优先使用资产区域人员；区域无配置时再使用部门人员。
	needsFallbackAssignee := planType == "mixed" || planType == "idle" || planType == "admin"

	// 预校验将使用到的用户是否存在，避免因历史责任人被删而中断创建
	requiredUserIDs := make(map[int64]struct{})
	if needsFallbackAssignee {
		seenDeptIDs := make(map[int64]struct{})
		for i := range assets {
			asset := &assets[i]
			for _, role := range []string{model.RoleITEngineer, model.RoleAssetAdmin} {
				locationUserIDs, resolveErr := resolveLocationRoleAssigneeIDs(asset, role)
				if resolveErr != nil {
					util.InternalError(c, "解析资产区域负责人失败: "+resolveErr.Error())
					return
				}
				for _, uid := range locationUserIDs {
					if uid > 0 {
						requiredUserIDs[uid] = struct{}{}
					}
				}
			}

			deptID := inventoryTaskDepartmentID(asset)
			if deptID <= 0 {
				continue
			}
			if _, exists := seenDeptIDs[deptID]; exists {
				continue
			}
			seenDeptIDs[deptID] = struct{}{}

			itUserIDs, resolveErr := resolveDepartmentITAssigneeIDs(deptID)
			if resolveErr != nil {
				util.InternalError(c, "解析部门 IT 负责人失败: "+resolveErr.Error())
				return
			}
			for _, uid := range itUserIDs {
				if uid > 0 {
					requiredUserIDs[uid] = struct{}{}
				}
			}

			assetAdminIDs, _, resolveRoleErr := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin)
			if resolveRoleErr != nil {
				util.InternalError(c, "解析部门资产管理员失败: "+resolveRoleErr.Error())
				return
			}
			for _, uid := range assetAdminIDs {
				if uid > 0 {
					requiredUserIDs[uid] = struct{}{}
				}
			}
		}
	}
	if planType == "responsible" || planType == "mixed" || planType == "admin" {
		for _, asset := range assets {
			if uid := inventoryTaskResponsibleUserID(&asset); uid > 0 {
				requiredUserIDs[uid] = struct{}{}
			}
		}
	}
	existingUsers := make(map[int64]struct{})
	if len(requiredUserIDs) > 0 {
		ids := make([]int64, 0, len(requiredUserIDs))
		for id := range requiredUserIDs {
			ids = append(ids, id)
		}
		var users []model.User
		if operationErr := model.DB.Select("id").Where("id IN ? AND status = ?", ids, model.UserStatusActive).Find(&users).Error; operationErr != nil {
			util.InternalError(c, "校验盘点责任人失败: "+operationErr.Error())
			return
		}
		for _, u := range users {
			existingUsers[u.ID] = struct{}{}
		}
	}
	hasUser := func(id int64) bool {
		_, ok := existingUsers[id]
		return ok
	}

	departmentITFallbackCache := make(map[int64]int64)
	departmentAssetAdminFallbackCache := make(map[int64]int64)
	getDepartmentITFallbackAssignee := func(asset *model.ITAsset) int64 {
		deptID := inventoryTaskDepartmentID(asset)
		if deptID <= 0 {
			return 0
		}
		if cached, ok := departmentITFallbackCache[deptID]; ok {
			return cached
		}

		itUserIDs, resolveErr := resolveDepartmentITAssigneeIDs(deptID)
		if resolveErr != nil {
			departmentITFallbackCache[deptID] = 0
			return 0
		}
		for _, uid := range itUserIDs {
			if hasUser(uid) {
				departmentITFallbackCache[deptID] = uid
				return uid
			}
		}
		departmentITFallbackCache[deptID] = 0
		return 0
	}
	getDepartmentAssetAdminFallbackAssignee := func(asset *model.ITAsset) int64 {
		deptID := inventoryTaskDepartmentID(asset)
		if deptID <= 0 {
			return 0
		}
		if cached, ok := departmentAssetAdminFallbackCache[deptID]; ok {
			return cached
		}

		assetAdminIDs, _, resolveErr := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin)
		if resolveErr != nil {
			departmentAssetAdminFallbackCache[deptID] = 0
			return 0
		}
		for _, uid := range assetAdminIDs {
			if hasUser(uid) {
				departmentAssetAdminFallbackCache[deptID] = uid
				return uid
			}
		}
		departmentAssetAdminFallbackCache[deptID] = 0
		return 0
	}
	getLocationFallbackAssignee := func(asset *model.ITAsset, role string) int64 {
		userIDs, resolveErr := resolveLocationRoleAssigneeIDs(asset, role)
		if resolveErr != nil {
			return 0
		}
		for _, uid := range userIDs {
			if hasUser(uid) {
				return uid
			}
		}
		return 0
	}
	getFallbackAssignee := func(asset *model.ITAsset) int64 {
		if assigneeID := getLocationFallbackAssignee(asset, model.RoleITEngineer); assigneeID > 0 {
			return assigneeID
		}
		if assigneeID := getLocationFallbackAssignee(asset, model.RoleAssetAdmin); assigneeID > 0 {
			return assigneeID
		}
		if assigneeID := getDepartmentITFallbackAssignee(asset); assigneeID > 0 {
			return assigneeID
		}
		if assigneeID := getDepartmentAssetAdminFallbackAssignee(asset); assigneeID > 0 {
			return assigneeID
		}
		return 0
	}

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if operationErr := tx.Create(&plan).Error; operationErr != nil {
			return operationErr
		}

		for _, asset := range assets {
			responsibleID := inventoryTaskResponsibleUserID(&asset)
			if responsibleID != 0 && !hasUser(responsibleID) {
				responsibleID = 0
			}

			switch planType {
			case "responsible":
				// 仅向责任人派发；无责任人资产直接跳过
				if responsibleID == 0 {
					skippedAssets = append(skippedAssets, asset.ID)
					continue
				}
				if operationErr := createInventoryTaskWithWorkflow(tx, &plan, &asset, responsibleID, dueDate, userID, &createdTasks); operationErr != nil {
					return operationErr
				}

			case "admin":
				if responsibleID != 0 {
					if operationErr := createInventoryTaskWithWorkflow(tx, &plan, &asset, responsibleID, dueDate, userID, &createdTasks); operationErr != nil {
						return operationErr
					}
					continue
				}
				fallbackID := getFallbackAssignee(&asset)
				if fallbackID != 0 && !hasUser(fallbackID) {
					fallbackID = 0
				}
				if fallbackID == 0 {
					skippedAssets = append(skippedAssets, asset.ID)
					continue
				}
				if operationErr := createInventoryTaskWithWorkflow(tx, &plan, &asset, fallbackID, dueDate, userID, &createdTasks); operationErr != nil {
					return operationErr
				}

			case "idle":
				// 仅盘点无责任人资产；已有责任人的资产不生成任务。
				if responsibleID != 0 {
					continue
				}
				fallbackID := getFallbackAssignee(&asset)
				if fallbackID != 0 && !hasUser(fallbackID) {
					fallbackID = 0
				}
				if fallbackID == 0 {
					skippedAssets = append(skippedAssets, asset.ID)
					continue
				}
				if operationErr := createInventoryTaskWithWorkflow(tx, &plan, &asset, fallbackID, dueDate, userID, &createdTasks); operationErr != nil {
					return operationErr
				}

			case "mixed":
				if responsibleID != 0 {
					if operationErr := createInventoryTaskWithWorkflow(tx, &plan, &asset, responsibleID, dueDate, userID, &createdTasks); operationErr != nil {
						return operationErr
					}
					continue
				}
				fallbackID := getFallbackAssignee(&asset)
				if fallbackID != 0 && !hasUser(fallbackID) {
					fallbackID = 0
				}
				if fallbackID == 0 {
					skippedAssets = append(skippedAssets, asset.ID)
					continue
				}
				if operationErr := createInventoryTaskWithWorkflow(tx, &plan, &asset, fallbackID, dueDate, userID, &createdTasks); operationErr != nil {
					return operationErr
				}
			}
		}
		return nil
	})
	if err != nil {
		util.InternalError(c, "创建盘点计划失败: "+err.Error())
		return
	}

	model.DB.Preload("CreatedBy").First(&plan, plan.ID)
	resp, err := h.buildInventoryPlanResponse(&plan)
	if err != nil {
		util.InternalError(c, "构建响应失败: "+err.Error())
		return
	}

	util.Success(c, gin.H{
		"plan":                resp,
		"skipped_asset_ids":   skippedAssets,
		"assigned_task_count": resp.TaskStats.Total,
	})

	if len(createdTasks) > 0 {
		taskIDs := make([]int64, 0, len(createdTasks))
		for _, task := range createdTasks {
			taskIDs = append(taskIDs, task.ID)
		}
		enqueueInventoryTaskAssignmentNotifications(taskIDs)
	}
}

func (h *AdminHandler) UpdateInventoryPlan(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || planID <= 0 {
		util.BadRequest(c, "无效的计划ID")
		return
	}

	var req UpdateInventoryPlanRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		util.BadRequest(c, "计划名称不能为空")
		return
	}

	dueDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(req.DueDate), time.Local)
	if err != nil {
		util.BadRequest(c, "截止日期格式应为 YYYY-MM-DD")
		return
	}

	var plan model.InventoryPlan
	if operationErr := model.DB.Preload("CreatedBy").First(&plan, planID).Error; operationErr != nil {
		if errors.Is(operationErr, gorm.ErrRecordNotFound) {
			util.NotFound(c, "盘点计划不存在")
			return
		}
		util.InternalError(c, "查询计划失败: "+operationErr.Error())
		return
	}

	if plan.Status != model.InventoryPlanStatusRunning {
		util.BadRequest(c, "只有进行中的盘点计划可编辑")
		return
	}

	if updateInventoryPlanBeforeTransactionHook != nil {
		if operationErr := updateInventoryPlanBeforeTransactionHook(plan.ID); operationErr != nil {
			util.InternalError(c, "更新盘点计划失败: "+operationErr.Error())
			return
		}
	}

	var affectedTaskIDs []int64
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var lockedPlan model.InventoryPlan
		if operationErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&lockedPlan, plan.ID).Error; operationErr != nil {
			if errors.Is(operationErr, gorm.ErrRecordNotFound) {
				return model.ErrNotFound
			}
			return operationErr
		}

		if lockedPlan.Status != model.InventoryPlanStatusRunning {
			return errInventoryPlanNotRunning
		}

		if operationErr := tx.Model(&model.InventoryTask{}).
			Where("plan_id = ? AND status IN ?", lockedPlan.ID, []string{model.InventoryTaskStatusPending, model.InventoryTaskStatusExpired}).
			Order("id ASC").
			Pluck("id", &affectedTaskIDs).Error; operationErr != nil {
			return operationErr
		}

		if operationErr := tx.Model(&model.InventoryPlan{}).
			Where("id = ?", lockedPlan.ID).
			Updates(map[string]interface{}{
				"name":        name,
				"description": strings.TrimSpace(req.Description),
				"due_date":    dueDate,
			}).Error; operationErr != nil {
			return operationErr
		}

		if operationErr := tx.Model(&model.InventoryTask{}).
			Where("plan_id = ? AND status = ?", lockedPlan.ID, model.InventoryTaskStatusPending).
			Update("due_date", dueDate).Error; operationErr != nil {
			return operationErr
		}

		if operationErr := tx.Model(&model.InventoryTask{}).
			Where("plan_id = ? AND status = ?", lockedPlan.ID, model.InventoryTaskStatusExpired).
			Updates(map[string]interface{}{
				"due_date": dueDate,
				"status":   model.InventoryTaskStatusPending,
			}).Error; operationErr != nil {
			return operationErr
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, model.ErrNotFound) || errors.Is(err, errInventoryPlanNotRunning) {
			util.BadRequest(c, "只有进行中的盘点计划可编辑")
			return
		}
		util.InternalError(c, "更新盘点计划失败: "+err.Error())
		return
	}

	if operationErr := model.DB.Preload("CreatedBy").First(&plan, plan.ID).Error; operationErr != nil {
		util.InternalError(c, "查询计划失败: "+operationErr.Error())
		return
	}

	resp, err := h.buildInventoryPlanResponse(&plan)
	if err != nil {
		util.InternalError(c, "构建响应失败: "+err.Error())
		return
	}

	util.Success(c, gin.H{
		"plan": resp,
	})

	enqueueInventoryTaskAssignmentNotifications(affectedTaskIDs)
}

// CancelInventoryPlan 撤销盘点计划，并将未完成任务标记为过期
func (h *AdminHandler) CancelInventoryPlan(c *gin.Context) {
	planIDStr := c.Param("id")
	planID, err := strconv.ParseInt(planIDStr, 10, 64)
	if err != nil || planID <= 0 {
		util.BadRequest(c, "无效的计划ID")
		return
	}

	var plan model.InventoryPlan
	if operationErr := model.DB.Preload("CreatedBy").First(&plan, planID).Error; operationErr != nil {
		if errors.Is(operationErr, gorm.ErrRecordNotFound) {
			util.NotFound(c, "盘点计划不存在")
		} else {
			util.InternalError(c, "查询计划失败: "+operationErr.Error())
		}
		return
	}

	if plan.Status == model.InventoryPlanStatusCancelled {
		util.BadRequest(c, "该计划已撤销")
		return
	}

	userID := middleware.GetCurrentUserID(c)
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		return service.CloseInventoryPlanTx(tx, plan.ID, model.InventoryPlanStatusCancelled, "管理员手动结束了本次盘点计划", &userID, model.RoleAdmin)
	})
	if err != nil {
		util.InternalError(c, "撤销计划失败: "+err.Error())
		return
	}

	model.DB.Preload("CreatedBy").First(&plan, plan.ID)
	resp, err := h.buildInventoryPlanResponse(&plan)
	if err != nil {
		util.InternalError(c, "构建响应失败: "+err.Error())
		return
	}

	util.Success(c, gin.H{
		"plan": resp,
	})
}

// RollbackInventoryTask 重新下发已过期或已完成的盘点任务，让用户重新盘点
func (h *AdminHandler) RollbackInventoryTask(c *gin.Context) {
	taskIDStr := c.Param("id")
	taskID, err := strconv.ParseInt(taskIDStr, 10, 64)
	if err != nil || taskID <= 0 {
		util.BadRequest(c, "无效的任务ID")
		return
	}

	var task model.InventoryTask
	if operationErr := model.DB.First(&task, taskID).Error; operationErr != nil {
		util.NotFound(c, "盘点任务不存在")
		return
	}

	if task.Status != model.InventoryTaskStatusExpired && task.Status != model.InventoryTaskStatusCompleted {
		util.BadRequest(c, "只能重新下发已过期或已完成的盘点任务")
		return
	}

	var plan model.InventoryPlan
	if operationErr := model.DB.First(&plan, task.PlanID).Error; operationErr != nil {
		if errors.Is(operationErr, gorm.ErrRecordNotFound) {
			util.NotFound(c, "盘点计划不存在")
			return
		}
		util.InternalError(c, "查询盘点计划失败: "+operationErr.Error())
		return
	}

	if plan.Status != model.InventoryPlanStatusRunning {
		util.BadRequest(c, "只有进行中的盘点计划可重新下发任务")
		return
	}

	adminID := middleware.GetCurrentUserID(c)

	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var lockedTask model.InventoryTask
		if operationErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&lockedTask, taskID).Error; operationErr != nil {
			if errors.Is(operationErr, gorm.ErrRecordNotFound) {
				return model.ErrNotFound
			}
			return operationErr
		}

		var lockedPlan model.InventoryPlan
		if operationErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&lockedPlan, lockedTask.PlanID).Error; operationErr != nil {
			if errors.Is(operationErr, gorm.ErrRecordNotFound) {
				return model.ErrNotFound
			}
			return operationErr
		}

		if lockedPlan.Status != model.InventoryPlanStatusRunning {
			return errInventoryPlanNotRunning
		}
		if lockedTask.Status != model.InventoryTaskStatusExpired && lockedTask.Status != model.InventoryTaskStatusCompleted {
			return model.ErrInvalidArgument
		}

		reopenedRole := strings.TrimSpace(model.GetWorkflowCurrentRoleForAssetType(lockedTask.AssetType, model.BusinessTypeInventory, 1))
		if reopenedRole == "" {
			reopenedRole = model.RoleAssetAdmin
		}

		// 1. 重新打开任务，同步计划截止时间，并清空盘点完成时间
		if operationErr := tx.Model(&model.InventoryTask{}).
			Where("id = ?", taskID).
			Updates(map[string]interface{}{
				"status":     model.InventoryTaskStatusPending,
				"due_date":   lockedPlan.DueDate,
				"checked_at": nil,
				"remark":     "",
			}).Error; operationErr != nil {
			return operationErr
		}

		// 2. 已完成任务仅删除最近一条盘点记录，过期任务保留历史记录
		if lockedTask.Status == model.InventoryTaskStatusCompleted {
			var latestRecord model.InventoryRecord
			if operationErr := tx.Where("task_id = ?", taskID).
				Order("created_at DESC, id DESC").
				Limit(1).
				Find(&latestRecord).Error; operationErr != nil {
				return operationErr
			}
			if latestRecord.ID != 0 {
				if operationErr := tx.Delete(&latestRecord).Error; operationErr != nil {
					return operationErr
				}
			}
		}

		// 3. 重新激活关联的工作流
		if lockedTask.WorkflowID != "" {
			var workflow model.WorkflowInstance
			if operationErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ?", lockedTask.WorkflowID).
				Limit(1).
				Find(&workflow).Error; operationErr != nil {
				return operationErr
			}
			if workflow.ID == "" {
				return errInventoryTaskWorkflowNotFound
			}

			if operationErr := tx.Model(&model.WorkflowInstance{}).
				Where("id = ?", lockedTask.WorkflowID).
				Updates(map[string]interface{}{
					"status":       model.WorkflowStatusPending,
					"current_step": 1,
					"current_role": reopenedRole,
				}).Error; operationErr != nil {
				return operationErr
			}

			// 已完成任务需要去掉最后的完成步骤，过期任务保留历史处理记录
			if lockedTask.Status == model.InventoryTaskStatusCompleted {
				var lastStep model.WorkflowStep
				if operationErr := tx.Where("instance_id = ?", lockedTask.WorkflowID).
					Order("created_at DESC, id DESC").
					Limit(1).
					Find(&lastStep).Error; operationErr != nil {
					return operationErr
				}
				if lastStep.ID != 0 {
					if operationErr := tx.Delete(&lastStep).Error; operationErr != nil {
						return operationErr
					}
				}
			}
		}

		return nil
	})

	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			util.NotFound(c, "盘点任务不存在")
			return
		}
		if errors.Is(err, model.ErrInvalidArgument) {
			util.BadRequest(c, "只能重新下发已过期或已完成的盘点任务")
			return
		}
		if errors.Is(err, errInventoryPlanNotRunning) {
			util.BadRequest(c, "只有进行中的盘点计划可重新下发任务")
			return
		}
		if errors.Is(err, errInventoryTaskWorkflowNotFound) {
			util.InternalError(c, "回退失败: 关联工作流不存在")
			return
		}
		util.InternalError(c, "回退失败: "+err.Error())
		return
	}

	_ = adminID
	util.SuccessWithMessage(c, "已回退，用户可重新盘点", nil)

	enqueueInventoryTaskAssignmentNotifications([]int64{taskID})
}

func (h *AdminHandler) ListInventoryTasks(c *gin.Context) {
	planIDStr := c.Param("id")
	planID, err := strconv.ParseInt(planIDStr, 10, 64)
	if err != nil || planID <= 0 {
		util.BadRequest(c, "无效的计划ID")
		return
	}

	statusFilter := strings.ToLower(strings.TrimSpace(c.DefaultQuery("status", "")))
	keyword := strings.TrimSpace(c.DefaultQuery("keyword", ""))
	sortBy := strings.ToLower(strings.TrimSpace(c.DefaultQuery("sort_by", "status")))
	sortOrder := strings.ToLower(strings.TrimSpace(c.DefaultQuery("order", "asc")))
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "asc"
	}

	var plan model.InventoryPlan
	if err := model.DB.First(&plan, planID).Error; err != nil {
		util.NotFound(c, "盘点计划不存在")
		return
	}

	if err := markExpiredInventoryTasks(); err != nil {
		util.InternalError(c, "更新盘点任务状态失败: "+err.Error())
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 500 {
		pageSize = 500
	}

	var total int64
	query := model.DB.Model(&model.InventoryTask{}).
		Preload("Asset", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Preload("Assignee").
		Where("plan_id = ?", planID)

	switch statusFilter {
	case "pending", "completed", "expired":
		query = query.Where("status = ?", statusFilter)
	case "", "all":
		// no-op
	default:
		util.BadRequest(c, "无效的任务状态")
		return
	}

	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.
			Joins("LEFT JOIN it_assets a ON a.id = inventory_tasks.asset_id").
			Joins("LEFT JOIN users u ON u.id = inventory_tasks.assignee_id").
			Where("a.asset_no LIKE ? OR a.name LIKE ? OR u.real_name LIKE ? OR u.username LIKE ? OR inventory_tasks.remark LIKE ?",
				like, like, like, like, like)
	}

	// sort — 使用白名单映射防止SQL注入
	sortWhitelist := map[string]string{
		"due_date":   "due_date",
		"status":     "inventory_tasks.status",
		"checked_at": "checked_at",
	}
	orderExpr := "inventory_tasks.status ASC, due_date ASC"
	if col, ok := sortWhitelist[sortBy]; ok {
		// sortOrder 已校验为 asc 或 desc
		orderExpr = col + " " + sortOrder + ", due_date ASC"
	}

	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "获取盘点任务失败: "+err.Error())
		return
	}

	var tasks []model.InventoryTask
	if err := query.Order(orderExpr).Offset((page - 1) * pageSize).Limit(pageSize).Find(&tasks).Error; err != nil {
		util.InternalError(c, "获取盘点任务失败: "+err.Error())
		return
	}

	// 查询每个任务最新一条盘点记录（含用户/客户端IP），避免全量历史记录拉取
	lastRecords := make(map[int64]model.InventoryRecord)
	if len(tasks) > 0 {
		taskIDs := make([]int64, 0, len(tasks))
		for _, t := range tasks {
			taskIDs = append(taskIDs, t.ID)
		}
		if latest, err := loadLatestInventoryRecordsByTaskIDs(taskIDs, true); err == nil {
			lastRecords = latest
		} else {
			log.Printf("[warn] list inventory tasks: load latest records failed: %v", err)
		}
	}

	resp := make([]InventoryTaskResponse, 0, len(tasks))
	for _, task := range tasks {
		assigneeName := ""
		if task.Assignee != nil {
			assigneeName = strings.TrimSpace(task.Assignee.RealName)
			if assigneeName == "" {
				assigneeName = strings.TrimSpace(task.Assignee.Username)
			}
		}
		if assigneeName == "" {
			if names, err := service.GetInventoryTaskCandidateNames(c.Request.Context(), task.ID); err == nil && len(names) > 0 {
				assigneeName = strings.Join(names, " / ")
			}
		}
		assetNo := ""
		assetName := ""
		assetModel := ""
		assetCategory := ""
		if task.Asset != nil {
			assetNo = task.Asset.AssetNo
			assetName = task.Asset.Name
			assetModel = task.Asset.Model
			if task.Asset.Category != "" {
				assetCategory = task.Asset.GetCategoryName()
			}
		}

		var checkedByID int64
		checkedByName := ""
		lastResult := ""
		lastMessage := ""
		clientIP := ""
		var lastPhotos *InventoryTaskPhotoResponse
		if rec, ok := lastRecords[task.ID]; ok {
			lastResult = rec.Result
			lastMessage = rec.Message
			clientIP = rec.ClientIP
			labelPhotoURL := service.BuildInventoryRecordPhotoAccessURL(rec.ID, "label", rec.LabelPhotoPath)
			serialPhotoURL := service.BuildInventoryRecordPhotoAccessURL(rec.ID, "serial", rec.SerialPhotoPath)
			overviewPhotoURL := service.BuildInventoryRecordPhotoAccessURL(rec.ID, "overview", rec.OverviewPhotoPath)
			if labelPhotoURL != "" || serialPhotoURL != "" || overviewPhotoURL != "" {
				lastPhotos = &InventoryTaskPhotoResponse{
					LabelPhotoURL:    labelPhotoURL,
					SerialPhotoURL:   serialPhotoURL,
					OverviewPhotoURL: overviewPhotoURL,
				}
			}
			if rec.User != nil {
				checkedByID = rec.User.ID
				checkedByName = strings.TrimSpace(rec.User.RealName)
				if checkedByName == "" {
					checkedByName = strings.TrimSpace(rec.User.Username)
				}
			}
		}

		resp = append(resp, InventoryTaskResponse{
			ID:            task.ID,
			PlanID:        task.PlanID,
			AssetID:       task.AssetID,
			AssetNo:       assetNo,
			AssetName:     assetName,
			AssetModel:    assetModel,
			AssetCategory: assetCategory,
			AssigneeID:    task.AssigneeID,
			AssigneeName:  assigneeName,
			WorkflowID:    task.WorkflowID,
			Status:        task.Status,
			DueDate:       task.DueDate,
			CheckedAt:     task.CheckedAt,
			Remark:        task.Remark,
			CheckedByID:   checkedByID,
			CheckedBy:     checkedByName,
			LastResult:    lastResult,
			LastMessage:   lastMessage,
			ClientIP:      clientIP,
			LastPhotos:    lastPhotos,
		})
	}

	util.Success(c, gin.H{
		"plan":      planID,
		"tasks":     resp,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// ExportInventoryTasks 导出盘点任务列表为xlsx
func (h *AdminHandler) ExportInventoryTasks(c *gin.Context) {
	planIDStr := c.Param("id")
	planID, err := strconv.ParseInt(planIDStr, 10, 64)
	if err != nil || planID <= 0 {
		util.BadRequest(c, "无效的计划ID")
		return
	}

	embedPhotos := false
	switch strings.ToLower(strings.TrimSpace(c.DefaultQuery("embed_photos", "0"))) {
	case "1", "true", "yes", "on":
		embedPhotos = true
	}

	if operationErr := markExpiredInventoryTasks(); operationErr != nil {
		// 导出不应被前置过期标记写事务阻断；仅记录日志后继续
		log.Printf("[warn] inventory export: markExpiredInventoryTasks failed: %v", operationErr)
	}

	var plan model.InventoryPlan
	if operationErr := model.DB.First(&plan, planID).Error; operationErr != nil {
		if errors.Is(operationErr, gorm.ErrRecordNotFound) {
			util.NotFound(c, "盘点计划不存在")
			return
		}
		util.InternalError(c, "查询盘点计划失败: "+operationErr.Error())
		return
	}

	var tasks []model.InventoryTask
	if operationErr := model.DB.
		Preload("Asset", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Preload("Asset.ResponsibleDepartment").
		Preload("Assignee").
		Where("plan_id = ?", planID).
		Order("status ASC, due_date ASC").
		Find(&tasks).Error; operationErr != nil {
		util.InternalError(c, "获取盘点任务失败: "+operationErr.Error())
		return
	}

	// 加载部门路径缓存，用于导出本地部门全路径
	deptPathMap, _ := model.LoadDepartmentFullPathMap()

	// 查询每个任务最新一条盘点记录（含用户/客户端IP），避免全量历史记录拉取
	lastRecords := make(map[int64]model.InventoryRecord)
	if len(tasks) > 0 {
		taskIDs := make([]int64, 0, len(tasks))
		for _, t := range tasks {
			taskIDs = append(taskIDs, t.ID)
		}
		if latest, operationErr := loadLatestInventoryRecordsByTaskIDs(taskIDs, true); operationErr == nil {
			lastRecords = latest
		} else {
			log.Printf("[warn] inventory export: load latest records failed: %v", operationErr)
		}
	}

	f := excelize.NewFile()
	sheet := "盘点任务"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		util.InternalError(c, "创建Excel工作表失败: "+err.Error())
		return
	}
	if exportErr := f.DeleteSheet("Sheet1"); exportErr != nil {
		util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
		return
	}
	f.SetActiveSheet(idx)

	headers := []string{"序号", "资产名称", "设备型号", "资产编号", "序列号", "设备类别", "责任人", "本地部门", "状态", "截止日期", "盘点结果", "盘点人", "盘点IP", "盘点时间", "备注", "资产标签照片", "设备序列号照片", "总体照片"}
	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for i, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if exportErr := f.SetCellValue(sheet, cell, header); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheet, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		col, _ := excelize.ColumnNumberToName(i + 1)
		if exportErr := f.SetColWidth(sheet, col, col, 18); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}

	// 三个照片列（P/Q/R）已由上方头部循环统一设置列宽 18，此处仅统一行高。
	photoRowHeight := 60.0

	statusMap := map[string]string{
		model.InventoryTaskStatusPending:   "待盘点",
		model.InventoryTaskStatusCompleted: "已完成",
		model.InventoryTaskStatusExpired:   "已逾期",
	}
	resultMap := map[string]string{
		model.InventoryRecordResultMatched:  "正常",
		model.InventoryRecordResultMissing:  "缺失",
		model.InventoryRecordResultMismatch: "异常",
	}

	for rowIdx, task := range tasks {
		row := rowIdx + 2
		_ = f.SetRowHeight(sheet, row, photoRowHeight)
		assetName := ""
		assetModel := ""
		assetNo := ""
		assetSN := ""
		assetCategory := ""
		deptPath := ""
		if task.Asset != nil {
			assetName = task.Asset.Name
			assetModel = task.Asset.Model
			assetNo = task.Asset.AssetNo
			assetSN = task.Asset.SN
			if task.Asset.Category != "" {
				assetCategory = acceptanceCategoryLabel(task.Asset.Category)
			}
			if task.Asset.ResponsibleDepartment != nil {
				if path, ok := deptPathMap[task.Asset.ResponsibleDepartment.ID]; ok && path != "" {
					deptPath = path
				} else {
					deptPath = task.Asset.ResponsibleDepartment.Name
				}
			}
		}

		responsible := ""
		if task.Assignee != nil {
			responsible = strings.TrimSpace(task.Assignee.RealName)
			if responsible == "" {
				responsible = strings.TrimSpace(task.Assignee.Username)
			}
		}

		statusLabel := statusMap[task.Status]
		if statusLabel == "" {
			statusLabel = task.Status
		}
		dueDate := "-"
		if !task.DueDate.IsZero() {
			dueDate = task.DueDate.Format("2006-01-02")
		}

		result := ""
		message := ""
		checkedBy := ""
		ip := ""
		checkedAt := ""
		labelPhotoURL := ""
		serialPhotoURL := ""
		overviewPhotoURL := ""
		if rec, ok := lastRecords[task.ID]; ok {
			result = resultMap[rec.Result]
			if result == "" {
				result = rec.Result
			}
			message = rec.Message
			ip = rec.ClientIP
			if rec.User != nil {
				checkedBy = strings.TrimSpace(rec.User.RealName)
				if checkedBy == "" {
					checkedBy = strings.TrimSpace(rec.User.Username)
				}
			}
			if !rec.CreatedAt.IsZero() {
				checkedAt = rec.CreatedAt.Format("2006-01-02 15:04:05")
			}
			labelPhotoURL = service.BuildInventoryRecordPhotoAccessURL(rec.ID, "label", rec.LabelPhotoPath)
			serialPhotoURL = service.BuildInventoryRecordPhotoAccessURL(rec.ID, "serial", rec.SerialPhotoPath)
			overviewPhotoURL = service.BuildInventoryRecordPhotoAccessURL(rec.ID, "overview", rec.OverviewPhotoPath)
		}

		cells := []interface{}{
			rowIdx + 1,
			assetName,
			assetModel,
			assetNo,
			assetSN,
			assetCategory,
			responsible,
			deptPath,
			statusLabel,
			dueDate,
			result,
			checkedBy,
			ip,
			checkedAt,
			message,
			labelPhotoURL,
			serialPhotoURL,
			overviewPhotoURL,
		}
		for colIdx, val := range cells {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, row)
			if exportErr := f.SetCellValue(sheet, cell, val); exportErr != nil {
				util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
				return
			}
		}

		// 计算三个照片列的列字母（16/17/18 → P/Q/R）
		col16, _ := excelize.ColumnNumberToName(16)
		col17, _ := excelize.ColumnNumberToName(17)
		col18, _ := excelize.ColumnNumberToName(18)
		labelAxis := fmt.Sprintf("%s%d", col16, row)
		serialAxis := fmt.Sprintf("%s%d", col17, row)
		overviewAxis := fmt.Sprintf("%s%d", col18, row)
		if embedPhotos {
			rec, ok := lastRecords[task.ID]
			if !ok {
				continue
			}
			embedInventoryPhoto(f, sheet, labelAxis, rec.LabelPhotoPath)
			embedInventoryPhoto(f, sheet, serialAxis, rec.SerialPhotoPath)
			embedInventoryPhoto(f, sheet, overviewAxis, rec.OverviewPhotoPath)
		}
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		util.InternalError(c, "导出失败: "+err.Error())
		return
	}

	ts := time.Now().Format("20060102")
	planName := strings.TrimSpace(plan.Name)
	if planName == "" {
		planName = "盘点计划"
	}
	fileName := url.QueryEscape(fmt.Sprintf("%s_%s.xlsx", planName, ts))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

// embedInventoryPhoto 将一张盘点照片嵌入指定单元格；照片缺失/读取失败时静默跳过，不阻断导出。
func embedInventoryPhoto(f *excelize.File, sheet, axis, relPath string) {
	if f == nil || relPath == "" || axis == "" {
		return
	}
	absPath, err := service.InventoryPhotoAbsolutePath(relPath)
	if err != nil || absPath == "" {
		return
	}
	// #nosec G304 -- InventoryPhotoAbsolutePath constrains path to inventory upload root.
	data, err := os.ReadFile(absPath)
	if err != nil || len(data) == 0 {
		return
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	if ext == "" {
		ext = ".jpg"
	}
	// 按目标显示高度(50pt，配合行高 60pt 留余量)反算等比缩放，
	// 避免大图撑爆单元格 / 小图看不清。DecodeConfig 失败时回退默认 0.05。
	const targetHeightPt = 50.0
	scaleX, scaleY := 0.05, 0.05
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Height > 0 {
		if s := targetHeightPt / float64(cfg.Height); s > 0 && s < 1 {
			scaleX, scaleY = s, s
		}
	}
	pic := &excelize.Picture{
		Extension: ext,
		File:      data,
		Format: &excelize.GraphicOptions{
			LockAspectRatio: false,
			ScaleX:          scaleX,
			ScaleY:          scaleY,
			OffsetX:         1,
			OffsetY:         1,
		},
	}
	if err := f.AddPictureFromBytes(sheet, axis, pic); err != nil {
		log.Printf("[warn] inventory export: embed photo %s failed: %v", relPath, err)
	}
}

func (h *AdminHandler) loadInventoryPlanResponses() ([]InventoryPlanResponse, error) {
	if err := markExpiredInventoryTasks(); err != nil {
		return nil, err
	}

	var plans []model.InventoryPlan
	if err := model.DB.Preload("CreatedBy").Order("created_at DESC").Find(&plans).Error; err != nil {
		return nil, err
	}

	result := make([]InventoryPlanResponse, 0, len(plans))
	for i := range plans {
		resp, err := h.buildInventoryPlanResponse(&plans[i])
		if err != nil {
			return nil, err
		}
		result = append(result, resp)
	}
	return result, nil
}

func (h *AdminHandler) buildInventoryPlanResponse(plan *model.InventoryPlan) (InventoryPlanResponse, error) {
	var creator UserBasic
	if plan.CreatedBy != nil {
		dept := ""
		if plan.CreatedBy.Department != nil {
			dept = plan.CreatedBy.Department.Name
		}
		creator = UserBasic{
			ID:         plan.CreatedBy.ID,
			RealName:   plan.CreatedBy.RealName,
			Username:   plan.CreatedBy.Username,
			Department: dept,
		}
	}

	stats, err := loadInventoryTaskStats(plan.ID)
	if err != nil {
		return InventoryPlanResponse{}, err
	}

	// 自动完成：running 状态的计划，若所有任务都已完成或已过期，则标记为 completed
	effectiveStatus := plan.Status
	if plan.Status == model.InventoryPlanStatusRunning && stats.Pending == 0 && stats.Total > 0 {
		effectiveStatus = model.InventoryPlanStatusCompleted
		if plan.Status != effectiveStatus {
			model.DB.Model(&model.InventoryPlan{}).Where("id = ?", plan.ID).
				Update("status", effectiveStatus)
		}
	}

	return InventoryPlanResponse{
		ID:          plan.ID,
		Name:        plan.Name,
		Description: plan.Description,
		Status:      effectiveStatus,
		DueDate:     plan.DueDate,
		CreatedBy:   creator,
		CreatedAt:   plan.CreatedAt,
		UpdatedAt:   plan.UpdatedAt,
		TaskStats:   stats,
	}, nil
}

func loadInventoryTaskStats(planID int64) (InventoryTaskStats, error) {
	var stats InventoryTaskStats
	type counter struct {
		Status string
		Count  int64
	}
	var rows []counter
	if err := model.DB.Model(&model.InventoryTask{}).
		Select("status, COUNT(*) as count").
		Where("plan_id = ?", planID).
		Group("status").
		Scan(&rows).Error; err != nil {
		return stats, err
	}
	for _, row := range rows {
		stats.Total += row.Count
		switch row.Status {
		case model.InventoryTaskStatusPending:
			stats.Pending = row.Count
		case model.InventoryTaskStatusCompleted:
			stats.Completed = row.Count
		case model.InventoryTaskStatusExpired:
			stats.Expired = row.Count
		}
	}
	return stats, nil
}

func inventoryTaskResponsibleUserID(asset *model.ITAsset) int64 {
	return service.ResolveInventoryTaskResponsibleUserID(asset)
}

func inventoryTaskDepartmentID(asset *model.ITAsset) int64 {
	return service.ResolveInventoryTaskDepartmentID(asset)
}

func markExpiredInventoryTasks() error {
	return service.ExpireOverdueInventoryTasks(context.Background())
}

// createInventoryTaskWithWorkflow 创建盘点任务并生成关联的workflow实例
func createInventoryTaskWithWorkflow(tx *gorm.DB, plan *model.InventoryPlan, asset *model.ITAsset, assigneeID int64, dueDate time.Time, initiatorID int64, createdTasks *[]model.InventoryTask) error {
	// 生成workflow ID
	workflowID, err := model.GenerateWorkflowID(tx)
	if err != nil {
		return err
	}

	// 获取责任人信息
	var assignee model.User
	if err := tx.Where("id = ? AND status = ?", assigneeID, model.UserStatusActive).First(&assignee).Error; err != nil {
		return err
	}

	// 创建workflow实例
	workflow := model.WorkflowInstance{
		ID:           workflowID,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   0, // 将在创建task后更新
		CurrentStep:  1,
		CurrentRole:  assignee.Role,
		TotalSteps:   1,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  initiatorID,
		FormData: model.FormData{
			"plan_id":       plan.ID,
			"plan_name":     plan.Name,
			"asset_id":      asset.ID,
			"asset_no":      asset.AssetNo,
			"asset_name":    asset.Name,
			"assignee_id":   assigneeID,
			"assignee_name": assignee.RealName,
			"due_date":      dueDate.Format("2006-01-02"),
		},
	}
	if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
		return err
	}
	if err := tx.Create(&workflow).Error; err != nil {
		return err
	}

	// 创建盘点任务
	task := model.InventoryTask{
		PlanID:     plan.ID,
		AssetID:    asset.ID,
		AssigneeID: assigneeID,
		WorkflowID: workflowID,
		DueDate:    dueDate,
		Status:     model.InventoryTaskStatusPending,
	}
	if err := tx.Create(&task).Error; err != nil {
		return err
	}

	// 更新workflow的business_id为task_id
	if err := tx.Model(&workflow).Update("business_id", task.ID).Error; err != nil {
		return err
	}

	*createdTasks = append(*createdTasks, task)
	return nil
}

// DownloadInventoryPlanPhotos 下载某个盘点计划的所有照片（打包成ZIP）
func (h *AdminHandler) DownloadInventoryPlanPhotos(c *gin.Context) {
	planIDStr := c.Param("id")
	planID, err := strconv.ParseInt(planIDStr, 10, 64)
	if err != nil || planID <= 0 {
		util.BadRequest(c, "无效的计划ID")
		return
	}

	var plan model.InventoryPlan
	if err := model.DB.First(&plan, planID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "盘点计划不存在")
		} else {
			util.InternalError(c, "查询盘点计划失败: "+err.Error())
		}
		return
	}

	// 获取所有盘点任务
	var tasks []model.InventoryTask
	if err := model.DB.
		Preload("Asset").
		Where("plan_id = ?", planID).
		Find(&tasks).Error; err != nil {
		util.InternalError(c, "获取盘点任务失败: "+err.Error())
		return
	}

	if len(tasks) == 0 {
		util.NotFound(c, "该盘点计划暂无任务")
		return
	}

	latestOnly := true
	switch strings.ToLower(strings.TrimSpace(c.DefaultQuery("latest_only", "1"))) {
	case "0", "false", "no", "off":
		latestOnly = false
	}

	// 查询盘点记录（默认仅取每任务最新一条，避免全量拉取导致内存/CPU 激增）
	taskIDs := make([]int64, 0, len(tasks))
	for _, t := range tasks {
		taskIDs = append(taskIDs, t.ID)
	}

	records := make([]model.InventoryRecord, 0, len(tasks))
	if latestOnly {
		latestRecords, latestErr := loadLatestInventoryRecordsByTaskIDs(taskIDs, true)
		if latestErr != nil {
			util.InternalError(c, "获取盘点记录失败: "+latestErr.Error())
			return
		}
		for _, t := range tasks {
			if rec, ok := latestRecords[t.ID]; ok {
				records = append(records, rec)
			}
		}
	} else {
		if err := model.DB.
			Preload("User").
			Where("task_id IN ?", taskIDs).
			Find(&records).Error; err != nil {
			util.InternalError(c, "获取盘点记录失败: "+err.Error())
			return
		}
	}

	if len(records) == 0 {
		util.NotFound(c, "该盘点计划暂无照片记录")
		return
	}

	// 先检查是否存在至少一张照片，避免返回空 ZIP
	hasPhoto := false
	for _, rec := range records {
		if strings.TrimSpace(rec.LabelPhotoPath) != "" || strings.TrimSpace(rec.SerialPhotoPath) != "" || strings.TrimSpace(rec.OverviewPhotoPath) != "" {
			hasPhoto = true
			break
		}
	}
	if !hasPhoto {
		util.NotFound(c, "该盘点计划暂无照片记录")
		return
	}

	// 设置响应头
	ts := time.Now().Format("20060102_150405")
	planName := strings.TrimSpace(plan.Name)
	if planName == "" {
		planName = "盘点计划"
	}
	fileName := url.QueryEscape(fmt.Sprintf("%s_%s_照片.zip", planName, ts))

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Header("Content-Transfer-Encoding", "binary")
	c.Writer.WriteHeader(http.StatusOK)

	zipWriter := zip.NewWriter(c.Writer)
	defer func() {
		if closeErr := zipWriter.Close(); closeErr != nil {
			log.Printf("[warn] inventory photo download: close zip failed: %v", closeErr)
		}
	}()

	taskMap := make(map[int64]model.InventoryTask, len(tasks))
	for _, task := range tasks {
		taskMap[task.ID] = task
	}

	recordSeqByTask := make(map[int64]int)
	for _, rec := range records {
		if rec.TaskID == nil || *rec.TaskID <= 0 {
			continue
		}
		task, ok := taskMap[*rec.TaskID]
		if !ok {
			continue
		}

		assetNo := "未知资产"
		if task.Asset != nil {
			assetNo = strings.TrimSpace(task.Asset.AssetNo)
			if assetNo == "" {
				assetNo = fmt.Sprintf("Asset_%d", task.AssetID)
			}
		}

		userName := "未知用户"
		if rec.User != nil {
			userName = strings.TrimSpace(rec.User.RealName)
			if userName == "" {
				userName = strings.TrimSpace(rec.User.Username)
			}
		}

		recordSeqByTask[*rec.TaskID]++
		timestamp := rec.CreatedAt.Format("20060102_150405")
		prefix := fmt.Sprintf("%s_%s_%s_%d", sanitizeInventoryZipNamePart(assetNo), sanitizeInventoryZipNamePart(userName), timestamp, recordSeqByTask[*rec.TaskID])

		addInventoryPhotoToZip(zipWriter, fmt.Sprintf("%s_资产标签.%s", prefix, inventoryPhotoZipExt(rec.LabelPhotoPath)), rec.LabelPhotoPath)
		addInventoryPhotoToZip(zipWriter, fmt.Sprintf("%s_序列号.%s", prefix, inventoryPhotoZipExt(rec.SerialPhotoPath)), rec.SerialPhotoPath)
		addInventoryPhotoToZip(zipWriter, fmt.Sprintf("%s_总体.%s", prefix, inventoryPhotoZipExt(rec.OverviewPhotoPath)), rec.OverviewPhotoPath)
	}
}

func addInventoryPhotoToZip(zipWriter *zip.Writer, entryName, relPath string) {
	if zipWriter == nil || strings.TrimSpace(entryName) == "" || strings.TrimSpace(relPath) == "" {
		return
	}
	absPath, err := service.InventoryPhotoAbsolutePath(relPath)
	if err != nil || strings.TrimSpace(absPath) == "" {
		return
	}
	// #nosec G304 -- InventoryPhotoAbsolutePath constrains path to inventory upload root.
	file, err := os.Open(absPath)
	if err != nil {
		return
	}
	defer file.Close()

	writer, err := zipWriter.Create(entryName)
	if err != nil {
		return
	}
	if _, err := io.Copy(writer, file); err != nil {
		log.Printf("[warn] inventory photo download: write zip entry %s failed: %v", entryName, err)
	}
}

func inventoryPhotoZipExt(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(path))), ".")
	switch ext {
	case "jpg", "jpeg", "png", "gif", "webp", "bmp":
		if ext == "jpeg" {
			return "jpg"
		}
		return ext
	default:
		return "jpg"
	}
}

func sanitizeInventoryZipNamePart(value string) string {
	cleaned := strings.TrimSpace(value)
	if cleaned == "" {
		return "unknown"
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	cleaned = replacer.Replace(cleaned)
	if cleaned == "" {
		return "unknown"
	}
	return cleaned
}

// GetInventoryPlanPhotoStats 统计某个盘点计划的照片完整度
func (h *AdminHandler) GetInventoryPlanPhotoStats(c *gin.Context) {
	planIDStr := c.Param("id")
	planID, err := strconv.ParseInt(planIDStr, 10, 64)
	if err != nil || planID <= 0 {
		util.BadRequest(c, "无效的计划ID")
		return
	}

	stats, err := service.GetInventoryPlanPhotoStats(c.Request.Context(), planID)
	if err != nil {
		util.InternalError(c, "获取照片统计失败: "+err.Error())
		return
	}

	util.Success(c, stats)
}
