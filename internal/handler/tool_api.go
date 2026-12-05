package handler

import (
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ToolHandler exposes safe tool APIs for intent execution.
type ToolHandler struct{}

func NewToolHandler() *ToolHandler {
	return &ToolHandler{}
}

type toolListResponse struct {
	Total int64       `json:"total"`
	Items interface{} `json:"items"`
}

func applyScopedAssetQuery(query *gorm.DB, scopedDeptIDs []int64) *gorm.DB {
	if query == nil || len(scopedDeptIDs) == 0 {
		return query
	}
	return query.Where(
		"(responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR pending_user_id IN (SELECT id FROM users WHERE department_id IN ?))",
		scopedDeptIDs,
		scopedDeptIDs,
		scopedDeptIDs,
		scopedDeptIDs,
	)
}

// AssetsCount returns count of assets with filters.
func (h *ToolHandler) AssetsCount(c *gin.Context) {
	query := buildToolAssetQuery(c)
	var total int64
	if err := query.Model(&model.ITAsset{}).Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{"total": total})
}

// AssetsList returns asset list with filters and pagination.
func (h *ToolHandler) AssetsList(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}

	query := buildToolAssetQuery(c)
	var total int64
	countQuery := query
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		countQuery = countQuery.Distinct("it_assets.id")
	}
	if err := countQuery.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var assets []model.ITAsset
	dataQuery := query
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		dataQuery = dataQuery.Select("it_assets.*")
	}
	if err := dataQuery.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		Preload("ReturnRequestedBy").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&assets).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	if deptPaths, err := model.LoadDepartmentFullPathMap(); err == nil {
		for i := range assets {
			if assets[i].ResponsibleDepartment != nil {
				if path, ok := deptPaths[assets[i].ResponsibleDepartment.ID]; ok {
					assets[i].ResponsibleDepartment.FullPath = path
				}
			}
			if assets[i].PendingDepartment != nil {
				if path, ok := deptPaths[assets[i].PendingDepartment.ID]; ok {
					assets[i].PendingDepartment.FullPath = path
				}
			}
		}
	}

	util.Success(c, toolListResponse{Total: total, Items: assets})
}

// AssetDetail returns a single asset by id or asset_no.
func (h *ToolHandler) AssetDetail(c *gin.Context) {
	identifier := strings.TrimSpace(c.Query("id"))
	if identifier == "" {
		identifier = strings.TrimSpace(c.Query("asset_no"))
	}
	if identifier == "" {
		util.BadRequest(c, "参数错误")
		return
	}

	base := model.DB.Model(&model.ITAsset{})
	if !canViewAllAssets(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			base = applyScopedAssetQuery(base, scopedDeptIDs)
		} else {
			base = base.Where("responsible_user_id = ? OR pending_user_id = ?", userID, userID)
		}
	}

	var asset model.ITAsset
	if err := loadAssetByIdentifier(identifier, base, &asset); err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	if asset.ID == 0 {
		util.NotFound(c, "未找到资产")
		return
	}
	if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		Preload("ReturnRequestedBy").First(&asset, asset.ID).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, asset)
}

// AssetFlowsList returns asset flow list.
func (h *ToolHandler) AssetFlowsList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}

	query := model.DB.Model(&model.ITAssetFlow{})
	if assetIDStr := strings.TrimSpace(c.Query("asset_id")); assetIDStr != "" {
		if assetID, err := strconv.ParseInt(assetIDStr, 10, 64); err == nil && assetID > 0 {
			query = query.Where("asset_id = ?", assetID)
		}
	}
	if userIDStr := strings.TrimSpace(c.Query("user_id")); userIDStr != "" {
		if uid, err := strconv.ParseInt(userIDStr, 10, 64); err == nil && uid > 0 {
			query = query.Where("from_user_id = ? OR to_user_id = ?", uid, uid)
		}
	}

	if !canViewAllAssets(c) {
		currentUserID := middleware.GetCurrentUserID(c)
		if currentUserID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = query.Where(
				"asset_id IN (SELECT id FROM it_assets WHERE responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR pending_user_id IN (SELECT id FROM users WHERE department_id IN ?))",
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
			)
		} else {
			query = query.Where("from_user_id = ? OR to_user_id = ? OR operator_id = ?", currentUserID, currentUserID, currentUserID)
		}
	}

	var flows []model.ITAssetFlow
	if err := query.Preload("Asset").Preload("FromUser").Preload("ToUser").
		Order("created_at DESC").Limit(limit).Find(&flows).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{"items": flows})
}

// AssetFlowsStats returns flow statistics grouped by flow type.
func (h *ToolHandler) AssetFlowsStats(c *gin.Context) {
	query := model.DB.Model(&model.ITAssetFlow{})
	if assetIDStr := strings.TrimSpace(c.Query("asset_id")); assetIDStr != "" {
		if assetID, err := strconv.ParseInt(assetIDStr, 10, 64); err == nil && assetID > 0 {
			query = query.Where("asset_id = ?", assetID)
		}
	}
	if userIDStr := strings.TrimSpace(c.Query("user_id")); userIDStr != "" {
		if uid, err := strconv.ParseInt(userIDStr, 10, 64); err == nil && uid > 0 {
			query = query.Where("from_user_id = ? OR to_user_id = ? OR operator_id = ?", uid, uid, uid)
		}
	}

	if !canViewAllAssets(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = query.Where(
				"asset_id IN (SELECT id FROM it_assets WHERE responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR pending_user_id IN (SELECT id FROM users WHERE department_id IN ?))",
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
			)
		} else {
			query = query.Where("from_user_id = ? OR to_user_id = ? OR operator_id = ?", userID, userID, userID)
		}
	}

	type row struct {
		FlowType string
		Cnt      int64
	}
	var rows []row
	if err := query.Select("flow_type, count(*) as cnt").Group("flow_type").Find(&rows).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	byType := gin.H{}
	for _, r := range rows {
		label := (&model.ITAssetFlow{FlowType: r.FlowType}).GetFlowTypeName()
		if strings.TrimSpace(label) == "" {
			label = r.FlowType
		}
		byType[label] = r.Cnt
	}

	util.Success(c, gin.H{"total": total, "by_type": byType})
}

// RepairsList returns repair requests.
func (h *ToolHandler) RepairsList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}

	query := model.DB.Model(&model.ITRepairOrder{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if assetIDStr := strings.TrimSpace(c.Query("asset_id")); assetIDStr != "" {
		if assetID, err := strconv.ParseInt(assetIDStr, 10, 64); err == nil && assetID > 0 {
			query = query.Where("asset_id = ?", assetID)
		}
	}
	if applicantIDStr := strings.TrimSpace(c.Query("applicant_id")); applicantIDStr != "" {
		if applicantID, err := strconv.ParseInt(applicantIDStr, 10, 64); err == nil && applicantID > 0 {
			query = query.Where("applicant_id = ?", applicantID)
		}
	}

	var repairs []model.ITRepairOrder
	if err := query.Preload("Applicant").Preload("Asset").
		Order("created_at DESC").Limit(limit).Find(&repairs).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{"items": repairs})
}

// InventoryLatest returns latest inventory plan summary.
func (h *ToolHandler) InventoryLatest(c *gin.Context) {
	var plan model.InventoryPlan
	if err := model.DB.Preload("CreatedBy").Order("created_at DESC").First(&plan).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			util.Success(c, gin.H{"item": gin.H{"message": "暂无盘点计划"}})
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	item := gin.H{
		"计划名称": plan.Name,
		"状态":   plan.Status,
		"截止日期": plan.DueDate.Format("2006-01-02"),
		"创建时间": plan.CreatedAt.Format("2006-01-02 15:04"),
	}
	if plan.Description != "" {
		item["描述"] = plan.Description
	}
	if plan.CreatedBy != nil {
		item["创建人"] = plan.CreatedBy.RealName
	}

	var taskTotal, taskCompleted int64
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ?", plan.ID).Count(&taskTotal)
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ? AND status = ?", plan.ID, "completed").Count(&taskCompleted)
	item["任务总数"] = taskTotal
	item["已完成"] = taskCompleted
	item["未完成"] = taskTotal - taskCompleted

	util.Success(c, gin.H{"item": item})
}

// InventoryStats returns inventory task/record statistics.
func (h *ToolHandler) InventoryStats(c *gin.Context) {
	planID, _ := strconv.ParseInt(strings.TrimSpace(c.Query("plan_id")), 10, 64)
	if planID == 0 {
		var latest model.InventoryPlan
		if err := model.DB.Order("created_at DESC").First(&latest).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				util.Success(c, gin.H{"message": "暂无盘点计划"})
				return
			}
			util.InternalError(c, "查询失败: "+err.Error())
			return
		}
		planID = latest.ID
	}

	var taskTotal, taskCompleted, taskPending, taskExpired int64
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ?", planID).Count(&taskTotal)
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ? AND status = ?", planID, "completed").Count(&taskCompleted)
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ? AND status = ?", planID, "pending").Count(&taskPending)
	model.DB.Model(&model.InventoryTask{}).Where("plan_id = ? AND status = ?", planID, "expired").Count(&taskExpired)

	var recordTotal, recordMatched, recordMissing, recordMismatch int64
	recordBase := model.DB.Model(&model.InventoryRecord{}).
		Joins("LEFT JOIN inventory_tasks ON inventory_records.task_id = inventory_tasks.id").
		Where("inventory_tasks.plan_id = ?", planID)
	recordBase.Count(&recordTotal)
	model.DB.Model(&model.InventoryRecord{}).
		Joins("LEFT JOIN inventory_tasks ON inventory_records.task_id = inventory_tasks.id").
		Where("inventory_tasks.plan_id = ? AND inventory_records.result = ?", planID, "matched").Count(&recordMatched)
	model.DB.Model(&model.InventoryRecord{}).
		Joins("LEFT JOIN inventory_tasks ON inventory_records.task_id = inventory_tasks.id").
		Where("inventory_tasks.plan_id = ? AND inventory_records.result = ?", planID, "missing").Count(&recordMissing)
	model.DB.Model(&model.InventoryRecord{}).
		Joins("LEFT JOIN inventory_tasks ON inventory_records.task_id = inventory_tasks.id").
		Where("inventory_tasks.plan_id = ? AND inventory_records.result = ?", planID, "mismatch").Count(&recordMismatch)

	util.Success(c, gin.H{
		"盘点计划ID": planID,
		"任务总数":   taskTotal,
		"已完成任务":  taskCompleted,
		"待盘点任务":  taskPending,
		"已过期任务":  taskExpired,
		"盘点记录总数": recordTotal,
		"正常":     recordMatched,
		"缺失":     recordMissing,
		"异常":     recordMismatch,
	})
}

// InventoryPlanList returns inventory plans list.
func (h *ToolHandler) InventoryPlanList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "5"))
	if limit <= 0 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}

	query := model.DB.Model(&model.InventoryPlan{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	var plans []model.InventoryPlan
	if err := query.Preload("CreatedBy").Order("created_at DESC").Limit(limit).Find(&plans).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	items := make([]gin.H, 0, len(plans))
	for _, p := range plans {
		item := gin.H{
			"计划名称": p.Name,
			"状态":   p.Status,
			"截止日期": p.DueDate.Format("2006-01-02"),
			"创建时间": p.CreatedAt.Format("2006-01-02"),
		}
		if p.CreatedBy != nil {
			item["创建人"] = p.CreatedBy.RealName
		}
		items = append(items, item)
	}

	util.Success(c, toolListResponse{Total: int64(len(items)), Items: items})
}

// AssetsOverview returns status summary for all assets.
func (h *ToolHandler) AssetsOverview(c *gin.Context) {
	statuses := []string{"in_use", "idle", "maintenance", "pending_accept", "pending_return", "disposed"}
	labels := map[string]string{
		"in_use": "在用", "idle": "闲置", "maintenance": "维修中",
		"pending_accept": "待接受", "pending_return": "待归还", "disposed": "已处置",
	}
	query := buildToolAssetQuery(c)
	result := gin.H{}
	var total int64
	if err := query.Model(&model.ITAsset{}).Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	result["总数"] = total
	for _, status := range statuses {
		var cnt int64
		if err := buildToolAssetQuery(c).Where("status = ?", status).Model(&model.ITAsset{}).Count(&cnt).Error; err != nil {
			util.InternalError(c, "统计失败: "+err.Error())
			return
		}
		result[labels[status]] = cnt
	}
	util.Success(c, result)
}

// AssetsCategoryOverview returns grouped count by category.
func (h *ToolHandler) AssetsCategoryOverview(c *gin.Context) {
	type row struct {
		Category string
		Cnt      int64
	}
	categoryLabels := map[string]string{
		"laptop": "笔记本", "desktop": "台式机", "display": "显示屏",
		"printer": "打印机", "server": "服务器", "workstation": "工作站",
		"industrial_pc": "工控机", "projector": "投影仪",
	}
	var rows []row
	if err := buildToolAssetQuery(c).Select("category, count(*) as cnt").Group("category").Find(&rows).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	result := gin.H{}
	for _, r := range rows {
		label := categoryLabels[r.Category]
		if label == "" {
			label = r.Category
		}
		if label == "" {
			label = "未分类"
		}
		result[label] = r.Cnt
	}
	util.Success(c, result)
}

// AssetsBrandOverview returns grouped count by brand.
func (h *ToolHandler) AssetsBrandOverview(c *gin.Context) {
	type row struct {
		Brand string
		Cnt   int64
	}
	var rows []row
	if err := buildToolAssetQuery(c).
		Select("brand, count(*) as cnt").
		Where("brand != ''").
		Group("brand").Order("cnt DESC").Limit(20).
		Find(&rows).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	result := gin.H{}
	for _, r := range rows {
		brand := strings.TrimSpace(r.Brand)
		if brand == "" {
			brand = "未知"
		}
		result[brand] = r.Cnt
	}
	util.Success(c, result)
}

// AssetsDepartmentOverview returns grouped count by department.
func (h *ToolHandler) AssetsDepartmentOverview(c *gin.Context) {
	type row struct {
		DeptID int64
		Cnt    int64
	}
	var rows []row
	if err := buildToolAssetQuery(c).
		Select("responsible_department_id as dept_id, count(*) as cnt").
		Where("responsible_department_id IS NOT NULL AND responsible_department_id > 0").
		Group("responsible_department_id").Order("cnt DESC").Limit(30).
		Find(&rows).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	deptIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		deptIDs = append(deptIDs, r.DeptID)
	}
	var depts []model.Department
	if len(deptIDs) > 0 {
		model.DB.Where("id IN ?", deptIDs).Find(&depts)
	}
	deptNames := map[int64]string{}
	for _, d := range depts {
		deptNames[d.ID] = d.Name
	}
	result := gin.H{}
	for _, r := range rows {
		name := deptNames[r.DeptID]
		if name == "" {
			name = strconv.FormatInt(r.DeptID, 10)
		}
		result[name] = r.Cnt
	}
	util.Success(c, result)
}

// SuppliersList returns supplier list.
func (h *ToolHandler) SuppliersList(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	query := model.DB.Model(&model.Supplier{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR contact LIKE ?", like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	var suppliers []model.Supplier
	if err := query.Order("updated_at DESC").Limit(limit).Find(&suppliers).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	items := make([]gin.H, 0, len(suppliers))
	for _, s := range suppliers {
		item := gin.H{"名称": s.Name}
		if s.Contact != "" {
			item["联系人"] = s.Contact
		}
		if s.Phone != "" {
			item["电话"] = s.Phone
		}
		if s.Address != "" {
			item["地址"] = s.Address
		}
		items = append(items, item)
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// ReceiveEventsStats returns statistics for single/batch receive events.
func (h *ToolHandler) ReceiveEventsStats(c *gin.Context) {
	singleQuery := model.DB.Model(&model.AssetReceiveEvent{})
	batchQuery := model.DB.Model(&model.AssetReceiveBatchEvent{})

	if targetUserIDStr := strings.TrimSpace(c.Query("target_user_id")); targetUserIDStr != "" {
		if targetUserID, err := strconv.ParseInt(targetUserIDStr, 10, 64); err == nil && targetUserID > 0 {
			singleQuery = singleQuery.Where("target_user_id = ?", targetUserID)
			batchQuery = batchQuery.Where("target_user_id = ?", targetUserID)
		}
	}
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		singleQuery = singleQuery.Where("action = ?", action)
		batchQuery = batchQuery.Where("action = ?", action)
	}

	if !canViewAllAssets(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			singleQuery = singleQuery.Where("target_user_id IN (SELECT id FROM users WHERE department_id IN ?)", scopedDeptIDs)
			batchQuery = batchQuery.Where("target_user_id IN (SELECT id FROM users WHERE department_id IN ?)", scopedDeptIDs)
		} else {
			singleQuery = singleQuery.Where("target_user_id = ?", userID)
			batchQuery = batchQuery.Where("target_user_id = ?", userID)
		}
	}

	var singleTotal, singleConfirm, singleCancel, singleUsed int64
	singleQuery.Count(&singleTotal)
	singleQuery.Where("action = ?", "confirm").Count(&singleConfirm)
	singleQuery.Where("action = ?", "cancel").Count(&singleCancel)
	singleQuery.Where("used_at IS NOT NULL").Count(&singleUsed)

	var batchTotal, batchConfirm, batchCancel, batchUsed int64
	batchQuery.Count(&batchTotal)
	batchQuery.Where("action = ?", "confirm").Count(&batchConfirm)
	batchQuery.Where("action = ?", "cancel").Count(&batchCancel)
	batchQuery.Where("used_at IS NOT NULL").Count(&batchUsed)

	util.Success(c, gin.H{
		"single_total":       singleTotal,
		"single_confirm":     singleConfirm,
		"single_cancel":      singleCancel,
		"single_used":        singleUsed,
		"batch_total":        batchTotal,
		"batch_confirm":      batchConfirm,
		"batch_cancel":       batchCancel,
		"batch_used":         batchUsed,
		"all_total":          singleTotal + batchTotal,
		"all_confirm":        singleConfirm + batchConfirm,
		"all_cancel":         singleCancel + batchCancel,
		"all_used":           singleUsed + batchUsed,
		"all_pending_or_new": (singleTotal + batchTotal) - (singleUsed + batchUsed),
	})
}

// DepartmentsList returns departments list with path.
func (h *ToolHandler) DepartmentsList(c *gin.Context) {
	var depts []model.Department
	if err := model.DB.Order("id ASC").Find(&depts).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	pathMap := model.BuildDepartmentPathMap(depts)
	items := make([]gin.H, 0, len(depts))
	for _, d := range depts {
		item := gin.H{"名称": d.Name}
		if path, ok := pathMap[d.ID]; ok && path != d.Name {
			item["完整路径"] = path
		}
		items = append(items, item)
	}
	util.Success(c, toolListResponse{Total: int64(len(items)), Items: items})
}

// UsersList returns active users with optional role/keyword.
func (h *ToolHandler) UsersList(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	role := strings.TrimSpace(c.Query("role"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	query := model.DB.Model(&model.User{}).Where("status = ?", model.UserStatusActive)
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("real_name LIKE ? OR username LIKE ?", like, like)
	}
	if role != "" {
		query = query.Where("role = ?", role)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}
	var users []model.User
	if err := query.Preload("Department").Order("id ASC").Limit(limit).Find(&users).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	items := make([]gin.H, 0, len(users))
	for _, u := range users {
		name := strings.TrimSpace(u.RealName)
		if name == "" {
			name = u.Username
		}
		item := gin.H{"姓名": name, "角色": u.Role}
		if u.Department != nil {
			item["部门"] = u.Department.Name
		}
		items = append(items, item)
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// UserAssets returns assets for user matched by name or username.
func (h *ToolHandler) UserAssets(c *gin.Context) {
	name := strings.TrimSpace(c.Query("name"))
	if name == "" {
		util.BadRequest(c, "参数错误")
		return
	}
	like := "%" + name + "%"
	var targetUser model.User
	if err := model.DB.Where("real_name LIKE ? OR username LIKE ?", like, like).First(&targetUser).Error; err != nil {
		util.NotFound(c, "未找到用户")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := model.DB.Model(&model.ITAsset{}).Where("responsible_user_id = ?", targetUser.ID)
	if !canViewAllAssets(c) {
		currentUserID := middleware.GetCurrentUserID(c)
		if currentUserID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = applyScopedAssetQuery(query, scopedDeptIDs)
		} else {
			query = query.Where("responsible_user_id = ? OR pending_user_id = ?", currentUserID, currentUserID)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var assets []model.ITAsset
	if err := query.Preload("ResponsibleUser").Preload("ResponsibleDepartment").
		Preload("PendingUser").Preload("PendingDepartment").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&assets).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	generalHoldings, err := listGeneralHoldingsForUser(targetUser.ID)
	if err != nil {
		util.InternalError(c, "通用资产查询失败: "+err.Error())
		return
	}

	util.Success(c, gin.H{
		"total":            total,
		"items":            assets,
		"general_holdings": generalHoldings,
	})
}

// RepairsStats returns repair requests count by status.
func (h *ToolHandler) RepairsStats(c *gin.Context) {
	var total, pending, processing, completed, rejected int64
	model.DB.Model(&model.ITRepairOrder{}).Count(&total)
	model.DB.Model(&model.ITRepairOrder{}).Where("status = ?", "pending").Count(&pending)
	model.DB.Model(&model.ITRepairOrder{}).Where("status = ?", "processing").Count(&processing)
	model.DB.Model(&model.ITRepairOrder{}).Where("status = ?", "completed").Count(&completed)
	model.DB.Model(&model.ITRepairOrder{}).Where("status = ?", "rejected").Count(&rejected)
	util.Success(c, gin.H{
		"总数":  total,
		"待处理": pending,
		"处理中": processing,
		"已完成": completed,
		"已拒绝": rejected,
	})
}

// WorkflowPendingList proxies pending workflow list for tool calling.
func (h *ToolHandler) WorkflowPendingList(c *gin.Context) {
	NewWorkflowHandler().GetPendingList(c)
}

// WorkflowPendingStats proxies pending workflow stats for tool calling.
func (h *ToolHandler) WorkflowPendingStats(c *gin.Context) {
	NewWorkflowHandler().GetPendingStats(c)
}

// InventoryMyTasks proxies current user's inventory tasks for tool calling.
func (h *ToolHandler) InventoryMyTasks(c *gin.Context) {
	NewInventoryHandler().GetMyInventoryTasks(c)
}

// RepairsMyList proxies current user's repair requests for tool calling.
func (h *ToolHandler) RepairsMyList(c *gin.Context) {
	NewRepairHandler().GetMyRepairs(c)
}

// DashboardFinanceTrend proxies finance trend stats for tool calling.
func (h *ToolHandler) DashboardFinanceTrend(c *gin.Context) {
	NewDashboardHandler().GetFinanceTrend(c)
}

// DashboardDataPanel proxies dashboard data panel stats for tool calling.
func (h *ToolHandler) DashboardDataPanel(c *gin.Context) {
	NewDashboardHandler().GetDataPanelStats(c)
}

// DashboardDepartmentCosts proxies department cost stats for tool calling.
func (h *ToolHandler) DashboardDepartmentCosts(c *gin.Context) {
	NewDashboardHandler().GetDepartmentCostStats(c)
}

// WorkflowMyAssetFlows proxies current user's workflow asset flows.
func (h *ToolHandler) WorkflowMyAssetFlows(c *gin.Context) {
	NewWorkflowHandler().GetMyAssetFlows(c)
}

// RepairsMyAssets proxies current user's assets that can create repair requests.
func (h *ToolHandler) RepairsMyAssets(c *gin.Context) {
	NewRepairHandler().GetMyAssets(c)
}

// ReceiveEventsList returns asset receive events list.
func (h *ToolHandler) ReceiveEventsList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := model.DB.Model(&model.AssetReceiveEvent{})
	if assetIDStr := strings.TrimSpace(c.Query("asset_id")); assetIDStr != "" {
		if assetID, err := strconv.ParseInt(assetIDStr, 10, 64); err == nil && assetID > 0 {
			query = query.Where("asset_id = ?", assetID)
		}
	}
	if targetUserIDStr := strings.TrimSpace(c.Query("target_user_id")); targetUserIDStr != "" {
		if targetUserID, err := strconv.ParseInt(targetUserIDStr, 10, 64); err == nil && targetUserID > 0 {
			query = query.Where("target_user_id = ?", targetUserID)
		}
	}
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		query = query.Where("action = ?", action)
	}

	if !canViewAllAssets(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = query.Where("target_user_id IN (SELECT id FROM users WHERE department_id IN ?)", scopedDeptIDs)
		} else {
			query = query.Where("target_user_id = ?", userID)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var items []model.AssetReceiveEvent
	if err := query.Order("created_at DESC").Limit(limit).Find(&items).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// ReceiveBatchEventsList returns batch receive events list.
func (h *ToolHandler) ReceiveBatchEventsList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := model.DB.Model(&model.AssetReceiveBatchEvent{})
	if targetUserIDStr := strings.TrimSpace(c.Query("target_user_id")); targetUserIDStr != "" {
		if targetUserID, err := strconv.ParseInt(targetUserIDStr, 10, 64); err == nil && targetUserID > 0 {
			query = query.Where("target_user_id = ?", targetUserID)
		}
	}
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		query = query.Where("action = ?", action)
	}

	if !canViewAllAssets(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = query.Where("target_user_id IN (SELECT id FROM users WHERE department_id IN ?)", scopedDeptIDs)
		} else {
			query = query.Where("target_user_id = ?", userID)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var items []model.AssetReceiveBatchEvent
	if err := query.Order("created_at DESC").Limit(limit).Find(&items).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// OperationLogsList returns operation logs for tools.
func (h *ToolHandler) OperationLogsList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := model.DB.Model(&model.OperationLog{})
	if opType := strings.TrimSpace(c.Query("op_type")); opType != "" {
		query = query.Where("op_type = ?", opType)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("target_name LIKE ? OR description LIKE ? OR username LIKE ?", like, like, like)
	}

	if !middleware.HasRole(c, model.RoleAdmin) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		query = query.Where("user_id = ?", userID)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var items []model.OperationLog
	if err := query.Preload("User").Order("created_at DESC").Limit(limit).Find(&items).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// ChatSessionsList returns chat session list for tools.
func (h *ToolHandler) ChatSessionsList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := model.DB.Model(&model.ChatSession{})
	if !middleware.HasRole(c, model.RoleAdmin) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		query = query.Where("user_id = ?", userID)
	} else if userIDStr := strings.TrimSpace(c.Query("user_id")); userIDStr != "" {
		if uid, err := strconv.ParseInt(userIDStr, 10, 64); err == nil && uid > 0 {
			query = query.Where("user_id = ?", uid)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var items []model.ChatSession
	if err := query.Order("updated_at DESC").Limit(limit).Find(&items).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// ChatHistoriesList returns chat histories for tools.
func (h *ToolHandler) ChatHistoriesList(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}

	query := model.DB.Model(&model.ChatHistory{})
	if sessionIDStr := strings.TrimSpace(c.Query("session_id")); sessionIDStr != "" {
		if sid, err := strconv.ParseInt(sessionIDStr, 10, 64); err == nil && sid > 0 {
			query = query.Where("session_id = ?", sid)
		}
	}

	if !middleware.HasRole(c, model.RoleAdmin) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		query = query.Where("user_id = ?", userID)
	} else if userIDStr := strings.TrimSpace(c.Query("user_id")); userIDStr != "" {
		if uid, err := strconv.ParseInt(userIDStr, 10, 64); err == nil && uid > 0 {
			query = query.Where("user_id = ?", uid)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		util.InternalError(c, "统计失败: "+err.Error())
		return
	}

	var items []model.ChatHistory
	if err := query.Order("id DESC").Limit(limit).Find(&items).Error; err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, toolListResponse{Total: total, Items: items})
}

// ChatUsageStats returns chat usage statistics.
func (h *ToolHandler) ChatUsageStats(c *gin.Context) {
	chatSessionQuery := model.DB.Model(&model.ChatSession{})
	chatHistoryQuery := model.DB.Model(&model.ChatHistory{})

	if !middleware.HasRole(c, model.RoleAdmin) {
		userID := middleware.GetCurrentUserID(c)
		if userID == 0 {
			util.Forbidden(c, "无法识别当前用户")
			return
		}
		chatSessionQuery = chatSessionQuery.Where("user_id = ?", userID)
		chatHistoryQuery = chatHistoryQuery.Where("user_id = ?", userID)
	} else if userIDStr := strings.TrimSpace(c.Query("user_id")); userIDStr != "" {
		if uid, err := strconv.ParseInt(userIDStr, 10, 64); err == nil && uid > 0 {
			chatSessionQuery = chatSessionQuery.Where("user_id = ?", uid)
			chatHistoryQuery = chatHistoryQuery.Where("user_id = ?", uid)
		}
	}

	var sessionTotal, historyTotal int64
	chatSessionQuery.Count(&sessionTotal)
	chatHistoryQuery.Count(&historyTotal)

	var latestSessionAt time.Time
	var latestMessageAt time.Time
	if raw := scanSQLiteMaxTime(chatSessionQuery, "MAX(updated_at)", time.Local); !raw.IsZero() {
		latestSessionAt = raw
	}
	if raw := scanSQLiteMaxTime(chatHistoryQuery, "MAX(created_at)", time.Local); !raw.IsZero() {
		latestMessageAt = raw
	}

	thirtyDaysAgo := time.Now().AddDate(0, 0, -30)
	var activeSessions30d int64
	chatSessionQuery.Where("updated_at >= ?", thirtyDaysAgo).Count(&activeSessions30d)

	result := gin.H{
		"session_total":       sessionTotal,
		"message_total":       historyTotal,
		"active_sessions_30d": activeSessions30d,
	}
	if !latestSessionAt.IsZero() {
		result["latest_session_at"] = latestSessionAt.Format("2006-01-02 15:04:05")
	}
	if !latestMessageAt.IsZero() {
		result["latest_message_at"] = latestMessageAt.Format("2006-01-02 15:04:05")
	}

	util.Success(c, result)
}

func buildToolAssetQuery(c *gin.Context) *gorm.DB {
	userID := middleware.GetCurrentUserID(c)
	status := c.Query("status")
	keyword := strings.TrimSpace(c.Query("keyword"))
	category := strings.TrimSpace(c.Query("category"))
	respDeptIDStr := strings.TrimSpace(c.Query("responsible_department_id"))
	warrantyScope := strings.TrimSpace(strings.ToLower(c.Query("warranty")))

	query := model.DB.Model(&model.ITAsset{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if respDeptIDStr != "" {
		if deptID, err := strconv.ParseInt(respDeptIDStr, 10, 64); err == nil && deptID > 0 {
			query = query.Where("responsible_department_id = ?", deptID)
		}
	}
	switch warrantyScope {
	case "expiring_90":
		now := time.Now()
		upper := now.AddDate(0, 0, 90)
		query = query.Where("warranty_end_date IS NOT NULL AND warranty_end_date BETWEEN ? AND ?", now, upper)
	case "expired":
		now := time.Now()
		query = query.Where("warranty_end_date IS NOT NULL AND warranty_end_date < ?", now)
	case "normal":
		now := time.Now()
		query = query.Where("(warranty_end_date IS NULL) OR (warranty_end_date >= ?)", now)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		categoryCodes, statusCodes := resolveAssetSearchAliases(keyword)
		clauses := []string{
			`it_assets.name LIKE ? OR it_assets.asset_no LIKE ? OR it_assets.sn LIKE ? OR it_assets.brand LIKE ? OR it_assets.model LIKE ? OR it_assets.category LIKE ? OR it_assets.status LIKE ? OR it_assets.location LIKE ? OR it_assets.contract_no LIKE ? OR it_assets.supplier LIKE ? OR it_assets.purchase_order_no LIKE ? OR it_assets.purchase_request_no LIKE ? OR it_assets.finance_asset_no LIKE ? OR it_assets.invoice_no LIKE ? OR it_assets.specifications LIKE ? OR json_extract(it_assets.specifications, '$.cpu') LIKE ? OR json_extract(it_assets.specifications, '$.memory') LIKE ? OR ru.real_name LIKE ? OR ru.username LIKE ? OR rd.name LIKE ? OR pu.real_name LIKE ? OR pu.username LIKE ? OR pd.name LIKE ?`,
		}
		args := []interface{}{like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like}
		if len(categoryCodes) > 0 {
			clauses = append(clauses, "it_assets.category IN ?")
			args = append(args, categoryCodes)
		}
		if len(statusCodes) > 0 {
			clauses = append(clauses, "it_assets.status IN ?")
			args = append(args, statusCodes)
		}
		if years, ok := parseAssetWarrantyYearsKeyword(keyword); ok {
			clauses = append(clauses, "it_assets.warranty_years = ?")
			args = append(args, years)
		}
		whereSQL := "(" + strings.Join(clauses, " OR ") + ")"
		query = query.
			Joins("LEFT JOIN users ru ON ru.id = it_assets.responsible_user_id").
			Joins("LEFT JOIN departments rd ON rd.id = it_assets.responsible_department_id").
			Joins("LEFT JOIN users pu ON pu.id = it_assets.pending_user_id").
			Joins("LEFT JOIN departments pd ON pd.id = it_assets.pending_department_id").
			Where(whereSQL, args...)
	}

	if !canViewAllAssets(c) {
		if userID == 0 {
			return query.Where("1=0")
		}
		if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			query = applyScopedAssetQuery(query, scopedDeptIDs)
		} else {
			query = query.Where("responsible_user_id = ? OR pending_user_id = ?", userID, userID)
		}
	}
	return query
}
