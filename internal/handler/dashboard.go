package handler

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// DashboardHandler 仪表盘处理器
type DashboardHandler struct{}

// NewDashboardHandler 创建仪表盘处理器
func NewDashboardHandler() *DashboardHandler {
	return &DashboardHandler{}
}

// Index 仪表盘首页
func (h *DashboardHandler) Index(c *gin.Context) {
	userID, _ := c.Get("user_id")
	username, _ := c.Get("username")
	roleValue, _ := c.Get("role")
	role, _ := roleValue.(string)
	roles := getRequestRoles(c)
	redirectScopeVal, _ := model.GetSettingValue("permission.dashboard_redirect_scope")
	redirectScope := "admins"
	if strings.TrimSpace(strings.ToLower(redirectScopeVal)) == "all" {
		redirectScope = "all"
	}
	financeTrendAllowed := dashboardHasFinanceTrendPermission(c)
	departmentCostAllowed := dashboardHasDepartmentCostPermission(c)
	recordAllowed := dashboardHasRecordPermission(c)

	// 获取用户信息
	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	// 获取统计数据，传入用户ID用于员工待办计算
	uid, _ := userID.(int64)
	uname, _ := username.(string)
	stats := h.getStatsForUser(roles, uid, uname)

	c.HTML(http.StatusOK, "dashboard.html", gin.H{
		"title":                             util.TitleWithSystemName("仪表盘"),
		"page_title":                        "仪表盘",
		"user":                              user,
		"username":                          username,
		"role":                              role,
		"roles":                             roles,
		"roles_str":                         strings.Join(roles, ","),
		"is_admin":                          containsRole(roles, model.RoleAdmin),
		"is_purchase":                       containsRole(roles, model.RolePurchase),
		"is_asset_admin":                    containsRole(roles, model.RoleAssetAdmin),
		"is_it_engineer":                    containsRole(roles, model.RoleITEngineer),
		"is_finance":                        containsRole(roles, model.RoleFinance),
		"stats":                             stats,
		"dashboard_redirect_scope":          redirectScope,
		"dashboard_finance_trend_allowed":   financeTrendAllowed,
		"dashboard_department_cost_allowed": departmentCostAllowed,
		"dashboard_record_allowed":          recordAllowed,
	})
}

// Stats 统计数据结构
type Stats struct {
	TotalAssets      int64 `json:"total_assets"`
	InUseAssets      int64 `json:"in_use_assets"`
	PendingWorkflows int64 `json:"pending_workflows"`
	PendingRepairs   int64 `json:"pending_repairs"`
	TotalSuppliers   int64 `json:"total_suppliers"`
	TotalUsers       int64 `json:"total_users"`
	TotalDepartments int64 `json:"total_departments"`
	PendingInventory int64 `json:"pending_inventory_tasks"`
	// 多资产类型统计
	TotalAdminAssets      int64 `json:"total_admin_assets"`
	TotalIntangibleAssets int64 `json:"total_intangible_assets"`
	ExpiringIntangible    int64 `json:"expiring_intangible_assets"`
	TotalAdminConsumables int64 `json:"total_admin_consumables"`
}

func getAssetScopedDepartmentIDsForUser(userID int64) ([]int64, bool) {
	if userID <= 0 {
		return nil, false
	}
	scopedSet := map[int64]struct{}{}
	roleScoped, roleErr := model.GetUserRoleScopedDepartmentIDs(userID, []string{
		model.RoleAssetAdmin,
		model.RoleITEngineer,
		model.RolePurchase,
		model.RoleFinance,
	})
	if roleErr == nil {
		for _, id := range roleScoped {
			if id > 0 {
				scopedSet[id] = struct{}{}
			}
		}
	}
	handled, _, itErr := model.ResolveDepartmentITEngineerScopeForUser(userID)
	if itErr == nil {
		for _, id := range handled {
			if id > 0 {
				scopedSet[id] = struct{}{}
			}
		}
	}
	if len(scopedSet) == 0 {
		return nil, false
	}
	ids := make([]int64, 0, len(scopedSet))
	for id := range scopedSet {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, false
	}
	return ids, true
}

func applyAssetVisibilityScopeForUser(query *gorm.DB, roles []string, userID int64) *gorm.DB {
	if query == nil {
		return query
	}
	if containsRole(roles, model.RoleAdmin) {
		return query
	}
	if userID <= 0 {
		return query.Where("1 = 0")
	}
	if scopedLocations, ok := model.GetUserScopedLocationRules(userID, roles); ok && len(scopedLocations) > 0 {
		return applyLocationScopeQuery(query, scopedLocations)
	}
	if scopedDeptIDs, ok := getAssetScopedDepartmentIDsForUser(userID); ok && len(scopedDeptIDs) > 0 {
		if !hasCompanyWideAssetScope(scopedDeptIDs) {
			scopedUserIDs, _ := model.GetUserIDsInDepartmentScope(scopedDeptIDs)
			query = query.Where(
				"(responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN ? OR pending_user_id IN ? OR (it_assets.status = ? AND it_assets.responsible_department_id IS NULL AND it_assets.pending_department_id IS NULL AND it_assets.responsible_user_id IS NULL AND it_assets.pending_user_id IS NULL AND it_assets.id IN (SELECT DISTINCT af.asset_id FROM it_asset_flows af WHERE af.flow_type = ? AND af.operator_id IN ?)))",
				scopedDeptIDs,
				scopedDeptIDs,
				scopedUserIDs,
				scopedUserIDs,
				model.ITAssetStatusIdle,
				model.ITFlowTypeInbound,
				scopedUserIDs,
			)
		}
		return query
	}
	return query.Where("responsible_user_id = ? OR pending_user_id = ?", userID, userID)
}

func countVisibleAssetsForUser(roles []string, userID int64, status string) int64 {
	query := applyAssetVisibilityScopeForUser(model.DB.Model(&model.ITAsset{}), roles, userID)
	if strings.TrimSpace(status) != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	query.Count(&total)
	return total
}

func getRequestRoles(c *gin.Context) []string {
	roles := middleware.GetCurrentRoles(c)
	if len(roles) > 0 {
		return roles
	}
	if role := strings.TrimSpace(middleware.GetCurrentRole(c)); role != "" {
		return []string{role}
	}
	return nil
}

func dashboardHasFinanceTrendPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, dashboardFinanceTrendRolesSettingKey, defaultDashboardFinanceTrendRoles)
}

func dashboardHasDepartmentCostPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, dashboardDepartmentCostRolesSettingKey, defaultDashboardDepartmentCostRoles)
}

func requireDashboardFinanceTrendPermission(c *gin.Context) bool {
	if dashboardHasFinanceTrendPermission(c) {
		return true
	}
	util.Forbidden(c, "无权限查看资产价值曲线")
	return false
}

func requireDashboardDepartmentCostPermission(c *gin.Context) bool {
	if dashboardHasDepartmentCostPermission(c) {
		return true
	}
	util.Forbidden(c, "无权限查看部门费用统计")
	return false
}

// getStatsForUser 获取统计数据，支持用户ID用于员工待办计算
func (h *DashboardHandler) getStatsForUser(roles []string, userID int64, username string) Stats {
	var stats Stats
	realName := ""
	if userID > 0 {
		var currentUser model.User
		if err := model.DB.Select("username", "real_name").First(&currentUser, userID).Error; err == nil {
			if strings.TrimSpace(username) == "" {
				username = currentUser.Username
			}
			realName = currentUser.RealName
		}
	}

	// 资产统计口径与 /assets 列表保持一致（按当前用户可见范围统计）
	stats.TotalAssets = countVisibleAssetsForUser(roles, userID, "")
	stats.InUseAssets = countVisibleAssetsForUser(roles, userID, model.ITAssetStatusInUse)

	// 待办工作流：与 /workflow/pending 与 /workflow/pending-stats 使用同一过滤逻辑，避免口径不一致
	stats.PendingWorkflows = countPendingWorkflowsForUser(roles, userID, username, realName)
	// 归还流程已通过工作流统计，不再单独计数待确认归还资产，避免重复

	// 待处理维修
	repairQuery := model.DB.Model(&model.ITRepairOrder{}).Where("it_repair_orders.status = ?", model.ITOrderStatusPending)
	if scopeIDs, scoped := getITEngineerScopedDepartmentIDsForUser(roles, userID); scoped {
		repairQuery = repairQuery.Joins("LEFT JOIN it_assets a ON a.id = it_repair_orders.asset_id").
			Where("(a.responsible_department_id IN ? OR a.pending_department_id IN ? OR a.responsible_user_id = ? OR a.pending_user_id = ?)", scopeIDs, scopeIDs, userID, userID)
	}
	repairQuery.Count(&stats.PendingRepairs)

	// 用户和部门
	model.DB.Model(&model.User{}).Count(&stats.TotalUsers)
	model.DB.Model(&model.Department{}).Count(&stats.TotalDepartments)
	model.DB.Model(&model.Supplier{}).Count(&stats.TotalSuppliers)

	// 多资产类型统计（仅管理员可见）
	if containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin) {
		model.DB.Model(&model.AdminAsset{}).Count(&stats.TotalAdminAssets)
		model.DB.Model(&model.IntangibleAsset{}).Count(&stats.TotalIntangibleAssets)
		model.DB.Model(&model.IntangibleAsset{}).
			Where("expiry_date IS NOT NULL AND expiry_date BETWEEN ? AND ?", time.Now(), time.Now().AddDate(0, 0, 90)).
			Count(&stats.ExpiringIntangible)
		model.DB.Model(&model.AdminConsumableItem{}).Where("enabled = ?", true).Count(&stats.TotalAdminConsumables)
	}

	// 盘点任务
	switch {
	case containsRole(roles, model.RoleAdmin), containsRole(roles, model.RoleAssetAdmin), containsRole(roles, model.RoleITEngineer):
		model.DB.Model(&model.InventoryTask{}).
			Where("status = ?", model.InventoryTaskStatusPending).
			Count(&stats.PendingInventory)
	default:
		if userID > 0 {
			model.DB.Model(&model.InventoryTask{}).
				Where("assignee_id = ? AND status = ?", userID, model.InventoryTaskStatusPending).
				Count(&stats.PendingInventory)
		}
	}

	return stats
}

func countPendingWorkflowsForUser(roles []string, userID int64, username, realName string) int64 {
	query := model.DB.Model(&model.WorkflowInstance{}).Where("workflow_instances.status = ?", model.WorkflowStatusPending)
	var workflows []model.WorkflowInstance
	if err := applyPendingWorkflowFilterSelect(query).Find(&workflows).Error; err != nil {
		return 0
	}
	return int64(len(filterPendingWorkflowsForUser(workflows, userID, roles, username, realName)))
}

func getITEngineerScopedDepartmentIDsForUser(roles []string, userID int64) ([]int64, bool) {
	if userID <= 0 {
		return nil, false
	}
	for _, r := range roles {
		if r == model.RoleAdmin {
			return nil, false
		}
		if r != model.RoleITEngineer && r != model.RoleEmployee {
			return nil, false
		}
	}
	handled, _, err := model.ResolveDepartmentITEngineerScopeForUser(userID)
	if err != nil || len(handled) == 0 {
		return nil, false
	}
	seen := map[int64]struct{}{}
	ids := make([]int64, 0, len(handled))
	for _, id := range handled {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, false
	}
	return ids, true
}

// GetStats API获取统计数据
func (h *DashboardHandler) GetStats(c *gin.Context) {
	role := middleware.GetCurrentRole(c)
	roles := middleware.GetCurrentRoles(c)
	if len(roles) == 0 && strings.TrimSpace(role) != "" {
		roles = []string{role}
	}
	userID := middleware.GetCurrentUserID(c)
	username, _ := c.Get("username")
	usernameText, _ := username.(string)
	stats := h.getStatsForUser(roles, userID, usernameText)
	util.Success(c, stats)
}

// FinanceTrendPoint 财务资产价值趋势点
type FinanceTrendPoint struct {
	Month        string  `json:"month"`
	TotalValue   float64 `json:"total_value"`
	Depreciation float64 `json:"depreciation"`
	Remaining    float64 `json:"remaining_value"`
}

// GetFinanceTrend 获取资产价值曲线（总值、折旧、剩余价值）
func (h *DashboardHandler) GetFinanceTrend(c *gin.Context) {
	if !requireDashboardFinanceTrendPermission(c) {
		return
	}
	roles := getRequestRoles(c)
	userID := middleware.GetCurrentUserID(c)

	startRaw := strings.TrimSpace(c.Query("start"))
	endRaw := strings.TrimSpace(c.Query("end"))

	type financeAsset struct {
		OriginalValue     float64
		DepreciationYears int
		PurchaseDate      *time.Time
		CreatedAt         time.Time
	}
	var assets []financeAsset
	applyAssetVisibilityScopeForUser(model.DB.Model(&model.ITAsset{}), roles, userID).
		Select("original_value, depreciation_years, purchase_date, created_at").
		Where("original_value > 0").
		Find(&assets)

	loc := time.Now().Location()
	now := time.Now().In(loc)
	startDate := time.Time{}
	endDate := time.Time{}
	if startRaw != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", startRaw, loc); err == nil {
			startDate = parsed
		}
	}
	if endRaw != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", endRaw, loc); err == nil {
			endDate = parsed
		}
	}
	if startDate.IsZero() || endDate.IsZero() || startDate.After(endDate) {
		endDate = now
		startDate = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -11, 0)
	}

	startOfStart := time.Date(startDate.Year(), startDate.Month(), 1, 0, 0, 0, 0, loc)
	startOfEnd := time.Date(endDate.Year(), endDate.Month(), 1, 0, 0, 0, 0, loc)
	monthsTotal := diffMonths(startOfStart, startOfEnd) + 1
	if monthsTotal < 1 {
		monthsTotal = 1
	}

	months := make([]time.Time, monthsTotal)
	for i := 0; i < monthsTotal; i++ {
		months[i] = startOfStart.AddDate(0, i, 0)
	}

	points := make([]FinanceTrendPoint, len(months))

	for idx, monthStart := range months {
		monthEnd := monthStart.AddDate(0, 1, 0)
		var totalValue, totalDep, totalRemain float64

		for _, a := range assets {
			effectiveDate := a.CreatedAt
			if a.PurchaseDate != nil {
				effectiveDate = *a.PurchaseDate
			}
			if effectiveDate.After(monthEnd) {
				continue
			}
			original := a.OriginalValue
			if original <= 0 {
				continue
			}
			depMonths := a.DepreciationYears * 12
			monthsElapsed := diffMonths(effectiveDate, monthEnd)
			if monthsElapsed < 0 {
				continue
			}
			var depreciation float64
			if depMonths > 0 {
				depreciation = (float64(monthsElapsed) / float64(depMonths)) * original
				if depreciation > original {
					depreciation = original
				}
			}
			remaining := original - depreciation
			if remaining < 0 {
				remaining = 0
			}
			totalValue += original
			totalDep += depreciation
			totalRemain += remaining
		}

		points[idx] = FinanceTrendPoint{
			Month:        monthStart.Format("2006-01"),
			TotalValue:   round2(totalValue),
			Depreciation: round2(totalDep),
			Remaining:    round2(totalRemain),
		}
	}

	util.Success(c, points)
}

// DepartmentCostStat 部门成本统计
type DepartmentCostStat struct {
	DepartmentID   int64   `json:"department_id"`
	DepartmentName string  `json:"department_name"`
	AssetCount     int64   `json:"asset_count"`
	TotalCost      float64 `json:"total_cost"`
	Depreciation   float64 `json:"depreciation"`
	RemainingValue float64 `json:"remaining_value"`
}

// DepartmentCostSummary 部门成本统计汇总
type DepartmentCostSummary struct {
	StartDate         string               `json:"start_date"`
	EndDate           string               `json:"end_date"`
	TotalAssets       int64                `json:"total_assets"`
	TotalCost         float64              `json:"total_cost"`
	TotalDepreciation float64              `json:"total_depreciation"`
	TotalRemaining    float64              `json:"total_remaining"`
	Items             []DepartmentCostStat `json:"items"`
}

func resolveDepartmentCostRange(startRaw string, endRaw string) (time.Time, time.Time) {
	loc := time.Now().Location()
	now := time.Now().In(loc)
	endDefault := now
	startDefault := endDefault.AddDate(0, -1, 0)
	// SQLite returns datetime MIN(...) as a plain string; use the shared helper
	// that scans via NullString and parses the result. Avoids the
	// "unsupported Scan, storing driver.Value type string into type *time.Time"
	// error on the go-sqlite3 driver.
	if parsed := scanSQLiteMinTime(model.DB.Model(&model.ITAsset{}),
		"MIN(COALESCE(purchase_date, created_at))", loc); !parsed.IsZero() {
		startDefault = parsed
	}

	parseDate := func(val string, fallback time.Time) time.Time {
		val = strings.TrimSpace(val)
		if val == "" {
			return fallback
		}
		parsed, err := time.ParseInLocation("2006-01-02", val, loc)
		if err != nil {
			return fallback
		}
		return parsed
	}

	startDate := parseDate(startRaw, startDefault)
	endDate := parseDate(endRaw, endDefault)
	if !startDate.Before(endDate) {
		startDate = startDefault
		endDate = endDefault
	}
	return startDate, endDate
}

func buildDepartmentCostSummary(startDate, endDate time.Time, roles []string, userID int64) DepartmentCostSummary {
	type deptAsset struct {
		ResponsibleDepartmentID *int64
		PurchasePrice           float64
		OriginalValue           float64
		DepreciationYears       int
		PurchaseDate            *time.Time
		CreatedAt               time.Time
	}
	var assets []deptAsset
	applyAssetVisibilityScopeForUser(model.DB.Model(&model.ITAsset{}), roles, userID).
		Select("responsible_department_id, purchase_price, original_value, depreciation_years, purchase_date, created_at").
		Where("COALESCE(purchase_date, created_at) >= ? AND COALESCE(purchase_date, created_at) < ?", startDate, endDate).
		Find(&assets)

	var departments []model.Department
	model.DB.Find(&departments)
	deptPathMap := model.BuildDepartmentPathMap(departments)
	deptMap := buildDepartmentMap(departments)

	statsMap := make(map[int64]*DepartmentCostStat)
	var totalAssets int64
	var totalCost, totalDep, totalRemaining float64

	calcDep := func(original float64, depYears int, from time.Time, to time.Time) float64 {
		if original <= 0 || depYears <= 0 {
			return 0
		}
		depMonths := depYears * 12
		monthsElapsed := diffMonths(from, to)
		if monthsElapsed <= 0 {
			return 0
		}
		dep := (float64(monthsElapsed) / float64(depMonths)) * original
		if dep > original {
			return original
		}
		return dep
	}

	for _, a := range assets {
		effectiveDate := a.CreatedAt
		if a.PurchaseDate != nil {
			effectiveDate = *a.PurchaseDate
		}
		deptID := int64(0)
		if a.ResponsibleDepartmentID != nil {
			deptID = resolveSecondLevelDepartmentID(*a.ResponsibleDepartmentID, deptMap)
		}
		stat := statsMap[deptID]
		if stat == nil {
			name := deptPathMap[deptID]
			if name == "" {
				name = "未分配"
			}
			stat = &DepartmentCostStat{
				DepartmentID:   deptID,
				DepartmentName: name,
			}
			statsMap[deptID] = stat
		}
		original := a.OriginalValue
		cost := original
		dep := calcDep(original, a.DepreciationYears, effectiveDate, endDate)
		remaining := original - dep
		if remaining < 0 {
			remaining = 0
		}

		stat.AssetCount++
		stat.TotalCost += cost
		stat.Depreciation += dep
		stat.RemainingValue += remaining
		totalAssets++
		totalCost += cost
		totalDep += dep
		totalRemaining += remaining
	}

	items := make([]DepartmentCostStat, 0, len(statsMap))
	for _, stat := range statsMap {
		stat.TotalCost = round2(stat.TotalCost)
		stat.Depreciation = round2(stat.Depreciation)
		stat.RemainingValue = round2(stat.RemainingValue)
		items = append(items, *stat)
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].TotalCost > items[j].TotalCost
	})

	return DepartmentCostSummary{
		StartDate:         startDate.Format("2006-01-02"),
		EndDate:           endDate.Format("2006-01-02"),
		TotalAssets:       totalAssets,
		TotalCost:         round2(totalCost),
		TotalDepreciation: round2(totalDep),
		TotalRemaining:    round2(totalRemaining),
		Items:             items,
	}
}

func dashboardRecordTypeName(recordType string) string {
	switch strings.TrimSpace(recordType) {
	case dashboardRecordTypeInOut:
		return "出入库"
	case dashboardRecordTypeReceiveReturn:
		return "领用归还"
	case dashboardRecordTypeScrap:
		return "报废"
	case dashboardRecordTypeMaintenance:
		return "维修"
	default:
		return recordType
	}
}

func dashboardUniqueRecordTypes(recordTypes []string) []string {
	if len(recordTypes) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(recordTypes))
	unique := make([]string, 0, len(recordTypes))
	for _, t := range recordTypes {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		unique = append(unique, t)
	}
	return unique
}

func dashboardRecordTypeSummary(recordTypes []string) string {
	unique := dashboardUniqueRecordTypes(recordTypes)
	if len(unique) == 0 {
		return ""
	}
	labels := make([]string, 0, len(unique))
	for _, t := range unique {
		labels = append(labels, dashboardRecordTypeName(t))
	}
	return strings.Join(labels, " / ")
}

func dashboardRecordHasType(record DashboardAllRecord, recordType string) bool {
	recordType = strings.TrimSpace(recordType)
	if recordType == "" {
		return true
	}
	for _, t := range record.RecordTypes {
		if strings.TrimSpace(t) == recordType {
			return true
		}
	}
	return false
}

func dashboardFilterAllRecords(items []DashboardAllRecord, recordType, assetNo string) []DashboardAllRecord {
	recordType = strings.TrimSpace(recordType)
	assetNo = strings.TrimSpace(assetNo)
	if len(items) == 0 {
		return nil
	}
	filtered := make([]DashboardAllRecord, 0, len(items))
	for _, item := range items {
		if recordType != "" && !dashboardRecordHasType(item, recordType) {
			continue
		}
		if assetNo != "" && strings.TrimSpace(item.AssetNo) != assetNo {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func dashboardRecordTypeTotals(items []DashboardAllRecord) map[string]int64 {
	totals := map[string]int64{
		"all":                            int64(len(items)),
		dashboardRecordTypeInOut:         0,
		dashboardRecordTypeReceiveReturn: 0,
		dashboardRecordTypeScrap:         0,
		dashboardRecordTypeMaintenance:   0,
	}
	for _, item := range items {
		seen := map[string]struct{}{}
		for _, t := range item.RecordTypes {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			totals[t]++
		}
	}
	return totals
}

func queryDashboardAllRecords(c *gin.Context, limit int) ([]DashboardAllRecord, int64, dashboardRecordRange, error) {
	inoutItems, _, rng, err := queryDashboardInOutRecords(c, 0)
	if err != nil {
		return nil, 0, rng, err
	}
	receiveReturnItems, _, _, err := queryDashboardReceiveReturnRecords(c, 0)
	if err != nil {
		return nil, 0, rng, err
	}
	scrapItems, _, _, err := queryDashboardScrapRecords(c, 0)
	if err != nil {
		return nil, 0, rng, err
	}
	maintenanceItems, _, _, err := queryDashboardMaintenanceRecords(c, 0)
	if err != nil {
		return nil, 0, rng, err
	}

	type mergedRecord struct {
		record DashboardAllRecord
	}

	merged := make(map[string]*mergedRecord)

	upsert := func(key string, build func(existing *DashboardAllRecord) DashboardAllRecord, appendType string) {
		item, ok := merged[key]
		if !ok {
			built := build(nil)
			built.RecordTypes = dashboardUniqueRecordTypes([]string{appendType})
			built.RecordTypeText = dashboardRecordTypeSummary(built.RecordTypes)
			merged[key] = &mergedRecord{record: built}
			return
		}
		item.record = build(&item.record)
		item.record.RecordTypes = dashboardUniqueRecordTypes(append(item.record.RecordTypes, appendType))
		item.record.RecordTypeText = dashboardRecordTypeSummary(item.record.RecordTypes)
	}

	for _, item := range inoutItems {
		row := item
		key := fmt.Sprintf("flow:%d", row.FlowID)
		upsert(key, func(existing *DashboardAllRecord) DashboardAllRecord {
			if existing != nil {
				next := *existing
				if strings.TrimSpace(next.Direction) == "" {
					next.Direction = row.Direction
				}
				if strings.TrimSpace(next.Source) == "" {
					next.Source = row.Source
				}
				return next
			}
			return DashboardAllRecord{
				OccurredAt:     row.CreatedAt,
				SourceTable:    "asset_flows",
				SourceID:       row.FlowID,
				AssetNo:        row.AssetNo,
				AssetName:      row.AssetName,
				Department:     row.Department,
				Responsible:    row.Responsible,
				Operator:       row.Operator,
				Action:         strings.TrimSpace(row.Direction + " " + row.Source),
				Description:    row.Description,
				Direction:      row.Direction,
				Source:         row.Source,
				RecordTypeText: dashboardRecordTypeName(dashboardRecordTypeInOut),
			}
		}, dashboardRecordTypeInOut)
	}

	for _, item := range receiveReturnItems {
		row := item
		key := fmt.Sprintf("flow:%d", row.FlowID)
		upsert(key, func(existing *DashboardAllRecord) DashboardAllRecord {
			if existing != nil {
				next := *existing
				if strings.TrimSpace(next.Action) == "" {
					next.Action = row.FlowType
				}
				if strings.TrimSpace(next.Description) == "" {
					next.Description = row.Description
				}
				if strings.TrimSpace(next.Operator) == "" {
					next.Operator = row.Operator
				}
				if strings.TrimSpace(next.Responsible) == "" {
					next.Responsible = strings.TrimSpace(strings.Join([]string{row.FromUser, row.ToUser}, " -> "))
				}
				if strings.TrimSpace(next.FlowType) == "" {
					next.FlowType = row.FlowType
				}
				if strings.TrimSpace(next.FromUser) == "" {
					next.FromUser = row.FromUser
				}
				if strings.TrimSpace(next.ToUser) == "" {
					next.ToUser = row.ToUser
				}
				return next
			}
			responsible := strings.TrimSpace(strings.Join([]string{row.FromUser, row.ToUser}, " -> "))
			if responsible == "->" {
				responsible = ""
			}
			return DashboardAllRecord{
				OccurredAt:     row.CreatedAt,
				SourceTable:    "asset_flows",
				SourceID:       row.FlowID,
				AssetNo:        row.AssetNo,
				AssetName:      row.AssetName,
				Responsible:    responsible,
				Operator:       row.Operator,
				Action:         row.FlowType,
				Description:    row.Description,
				FlowType:       row.FlowType,
				FromUser:       row.FromUser,
				ToUser:         row.ToUser,
				RecordTypeText: dashboardRecordTypeName(dashboardRecordTypeReceiveReturn),
			}
		}, dashboardRecordTypeReceiveReturn)
	}

	for _, item := range scrapItems {
		row := item
		key := fmt.Sprintf("flow:%d", row.FlowID)
		upsert(key, func(existing *DashboardAllRecord) DashboardAllRecord {
			if existing != nil {
				next := *existing
				next.Action = "报废"
				if strings.TrimSpace(next.Description) == "" {
					next.Description = dashboardMergeDescription(row.Reason, row.Remark)
				}
				if strings.TrimSpace(next.Department) == "" {
					next.Department = row.Department
				}
				if strings.TrimSpace(next.Responsible) == "" {
					next.Responsible = row.Responsible
				}
				if strings.TrimSpace(next.Operator) == "" {
					next.Operator = row.Operator
				}
				if strings.TrimSpace(next.AssetStatus) == "" {
					next.AssetStatus = row.AssetStatus
				}
				if strings.TrimSpace(next.Reason) == "" {
					next.Reason = row.Reason
				}
				if strings.TrimSpace(next.Remark) == "" {
					next.Remark = row.Remark
				}
				return next
			}
			return DashboardAllRecord{
				OccurredAt:     row.CreatedAt,
				SourceTable:    "asset_flows",
				SourceID:       row.FlowID,
				AssetNo:        row.AssetNo,
				AssetName:      row.AssetName,
				Department:     row.Department,
				Responsible:    row.Responsible,
				Operator:       row.Operator,
				Action:         "报废",
				Description:    dashboardMergeDescription(row.Reason, row.Remark),
				AssetStatus:    row.AssetStatus,
				Reason:         row.Reason,
				Remark:         row.Remark,
				RecordTypeText: dashboardRecordTypeName(dashboardRecordTypeScrap),
			}
		}, dashboardRecordTypeScrap)
	}

	for _, item := range maintenanceItems {
		row := item
		key := fmt.Sprintf("repair:%d", row.RepairID)
		action := strings.TrimSpace(strings.TrimSpace(row.RequestCategory) + " / " + strings.TrimSpace(row.Status))
		desc := strings.TrimSpace(strings.TrimSpace(row.FaultDesc) + "；" + strings.TrimSpace(row.Result))
		desc = strings.Trim(desc, "；")
		upsert(key, func(existing *DashboardAllRecord) DashboardAllRecord {
			if existing != nil {
				next := *existing
				if strings.TrimSpace(next.HandledAt) == "" {
					next.HandledAt = row.HandledAt
				}
				if strings.TrimSpace(next.Applicant) == "" {
					next.Applicant = row.Applicant
				}
				if strings.TrimSpace(next.Handler) == "" {
					next.Handler = row.Handler
				}
				if strings.TrimSpace(next.RequestCategory) == "" {
					next.RequestCategory = row.RequestCategory
				}
				if strings.TrimSpace(next.Status) == "" {
					next.Status = row.Status
				}
				if strings.TrimSpace(next.FaultDescription) == "" {
					next.FaultDescription = row.FaultDesc
				}
				if strings.TrimSpace(next.Result) == "" {
					next.Result = row.Result
				}
				return next
			}
			return DashboardAllRecord{
				OccurredAt:       row.CreatedAt,
				SourceTable:      "repair_requests",
				SourceID:         row.RepairID,
				AssetNo:          row.AssetNo,
				AssetName:        row.AssetName,
				Responsible:      row.Applicant,
				Operator:         row.Handler,
				Action:           action,
				Description:      desc,
				HandledAt:        row.HandledAt,
				Applicant:        row.Applicant,
				Handler:          row.Handler,
				RequestCategory:  row.RequestCategory,
				Status:           row.Status,
				FaultDescription: row.FaultDesc,
				Result:           row.Result,
				RecordTypeText:   dashboardRecordTypeName(dashboardRecordTypeMaintenance),
			}
		}, dashboardRecordTypeMaintenance)
	}

	items := make([]DashboardAllRecord, 0, len(merged))
	for _, item := range merged {
		record := item.record
		record.RecordTypes = dashboardUniqueRecordTypes(record.RecordTypes)
		record.RecordTypeText = dashboardRecordTypeSummary(record.RecordTypes)
		items = append(items, record)
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].OccurredAt > items[j].OccurredAt
	})

	total := int64(len(items))
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, total, rng, nil
}

// GetDepartmentCostStats 获取部门采购成本与折旧统计
func (h *DashboardHandler) GetDepartmentCostStats(c *gin.Context) {
	if !requireDashboardDepartmentCostPermission(c) {
		return
	}
	roles := getRequestRoles(c)
	userID := middleware.GetCurrentUserID(c)

	startDate, endDate := resolveDepartmentCostRange(c.Query("start"), c.Query("end"))
	summary := buildDepartmentCostSummary(startDate, endDate, roles, userID)
	util.Success(c, summary)
}

// ExportDepartmentCostStats 导出部门费用统计Excel
func (h *DashboardHandler) ExportDepartmentCostStats(c *gin.Context) {
	if !requireDashboardDepartmentCostPermission(c) {
		return
	}
	roles := getRequestRoles(c)
	userID := middleware.GetCurrentUserID(c)

	startDate, endDate := resolveDepartmentCostRange(c.Query("start"), c.Query("end"))
	summary := buildDepartmentCostSummary(startDate, endDate, roles, userID)

	f := excelize.NewFile()
	sheet := "部门费用统计"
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

	headers := []string{"部门", "新增设备数", "采购成本", "折旧金额", "剩余价值"}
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
		colName, _ := excelize.ColumnNumberToName(i + 1)
		if exportErr := f.SetColWidth(sheet, colName, colName, 18); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}

	for rowIdx, item := range summary.Items {
		row := rowIdx + 2
		cells := []interface{}{
			item.DepartmentName,
			item.AssetCount,
			item.TotalCost,
			item.Depreciation,
			item.RemainingValue,
		}
		for colIdx, val := range cells {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, row)
			if exportErr := f.SetCellValue(sheet, cell, val); exportErr != nil {
				util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
				return
			}
		}
	}

	// 合计行
	row := len(summary.Items) + 2
	footer := []interface{}{"合计", summary.TotalAssets, summary.TotalCost, summary.TotalDepreciation, summary.TotalRemaining}
	for colIdx, val := range footer {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, row)
		if exportErr := f.SetCellValue(sheet, cell, val); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheet, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		util.InternalError(c, "导出失败: "+err.Error())
		return
	}

	fileName := url.QueryEscape(fmt.Sprintf("部门费用统计_%s_%s.xlsx", startDate.Format("20060102"), endDate.Format("20060102")))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

type dashboardRecordRange struct {
	Start        time.Time
	End          time.Time
	StartText    string
	EndText      string
	FileStart    string
	FileEnd      string
	EndExclusive time.Time
}

type dashboardFlowRow struct {
	FlowID          int64     `gorm:"column:flow_id"`
	FlowType        string    `gorm:"column:flow_type"`
	Reason          string    `gorm:"column:reason"`
	Remark          string    `gorm:"column:remark"`
	CreatedAt       time.Time `gorm:"column:created_at"`
	AssetNo         string    `gorm:"column:asset_no"`
	AssetName       string    `gorm:"column:asset_name"`
	AssetStatus     string    `gorm:"column:asset_status"`
	AssetLevel      string    `gorm:"column:asset_level"`
	PurchasePrice   float64   `gorm:"column:purchase_price"`
	FinanceAssetNo  string    `gorm:"column:finance_asset_no"`
	ResponsibleName string    `gorm:"column:responsible_name"`
	DepartmentName  string    `gorm:"column:department_name"`
	FromUserName    string    `gorm:"column:from_user_name"`
	ToUserName      string    `gorm:"column:to_user_name"`
	OperatorName    string    `gorm:"column:operator_name"`
}

type dashboardRepairRow struct {
	RepairID         int64      `gorm:"column:repair_id"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	HandledAt        *time.Time `gorm:"column:handled_at"`
	AssetNo          string     `gorm:"column:asset_no"`
	AssetName        string     `gorm:"column:asset_name"`
	ApplicantName    string     `gorm:"column:applicant_name"`
	HandlerName      string     `gorm:"column:handler_name"`
	RequestCategory  string     `gorm:"column:request_category"`
	Status           string     `gorm:"column:status"`
	FaultDescription string     `gorm:"column:fault_description"`
	HandleResult     string     `gorm:"column:handle_result"`
	RejectReason     string     `gorm:"column:reject_reason"`
}

type DashboardInOutRecord struct {
	FlowID      int64  `json:"flow_id"`
	CreatedAt   string `json:"created_at"`
	Direction   string `json:"direction"`
	Source      string `json:"source"`
	AssetNo     string `json:"asset_no"`
	AssetName   string `json:"asset_name"`
	Department  string `json:"department"`
	Responsible string `json:"responsible"`
	Operator    string `json:"operator"`
	Description string `json:"description"`
}

type DashboardReceiveReturnRecord struct {
	FlowID         int64   `json:"flow_id"`
	CreatedAt      string  `json:"created_at"`
	FlowType       string  `json:"flow_type"`
	AssetType      string  `json:"asset_type"`
	AssetNo        string  `json:"asset_no"`
	AssetName      string  `json:"asset_name"`
	AssetLevel     string  `json:"asset_level"`
	PurchasePrice  float64 `json:"purchase_price"`
	FinanceAssetNo string  `json:"finance_asset_no"`
	Department     string  `json:"department"`
	FromUser       string  `json:"from_user"`
	ToUser         string  `json:"to_user"`
	Operator       string  `json:"operator"`
	Description    string  `json:"description"`
}

type DashboardScrapRecord struct {
	FlowID      int64  `json:"flow_id"`
	CreatedAt   string `json:"created_at"`
	AssetNo     string `json:"asset_no"`
	AssetName   string `json:"asset_name"`
	AssetStatus string `json:"asset_status"`
	Department  string `json:"department"`
	Responsible string `json:"responsible"`
	Operator    string `json:"operator"`
	Reason      string `json:"reason"`
	Remark      string `json:"remark"`
}

type DashboardMaintenanceRecord struct {
	RepairID        int64  `json:"repair_id"`
	CreatedAt       string `json:"created_at"`
	HandledAt       string `json:"handled_at"`
	AssetNo         string `json:"asset_no"`
	AssetName       string `json:"asset_name"`
	Applicant       string `json:"applicant"`
	Handler         string `json:"handler"`
	RequestCategory string `json:"request_category"`
	Status          string `json:"status"`
	FaultDesc       string `json:"fault_description"`
	Result          string `json:"result"`
}

type DashboardAllRecord struct {
	OccurredAt       string   `json:"occurred_at"`
	RecordTypes      []string `json:"record_types"`
	RecordTypeText   string   `json:"record_type_text"`
	SourceTable      string   `json:"source_table"`
	SourceID         int64    `json:"source_id"`
	AssetNo          string   `json:"asset_no"`
	AssetName        string   `json:"asset_name"`
	Department       string   `json:"department"`
	Responsible      string   `json:"responsible"`
	Operator         string   `json:"operator"`
	Action           string   `json:"action"`
	Description      string   `json:"description"`
	Direction        string   `json:"direction,omitempty"`
	Source           string   `json:"source,omitempty"`
	FlowType         string   `json:"flow_type,omitempty"`
	FromUser         string   `json:"from_user,omitempty"`
	ToUser           string   `json:"to_user,omitempty"`
	AssetStatus      string   `json:"asset_status,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	Remark           string   `json:"remark,omitempty"`
	HandledAt        string   `json:"handled_at,omitempty"`
	Applicant        string   `json:"applicant,omitempty"`
	Handler          string   `json:"handler,omitempty"`
	RequestCategory  string   `json:"request_category,omitempty"`
	Status           string   `json:"status,omitempty"`
	FaultDescription string   `json:"fault_description,omitempty"`
	Result           string   `json:"result,omitempty"`
}

const (
	dashboardRecordTypeInOut         = "inout"
	dashboardRecordTypeReceiveReturn = "receive_return"
	dashboardRecordTypeScrap         = "scrap"
	dashboardRecordTypeMaintenance   = "maintenance"
)

func dashboardHasRecordPermission(c *gin.Context) bool {
	return hasPermissionByRoles(c, dashboardRecordRolesSettingKey, defaultDashboardRecordRoles)
}

func requireDashboardRecordPermission(c *gin.Context) bool {
	if dashboardHasRecordPermission(c) {
		return true
	}
	util.Forbidden(c, "无权限查看仪表盘记录")
	return false
}

func resolveDashboardRecordRange(c *gin.Context) dashboardRecordRange {
	loc := time.Now().Location()
	now := time.Now().In(loc)
	defaultEnd := now
	defaultStart := now.AddDate(0, 0, -30)

	// 支持按月快捷导出：month=YYYY-MM 优先于 start/end
	if month := strings.TrimSpace(c.Query("month")); month != "" {
		if t, err := time.ParseInLocation("2006-01", month, loc); err == nil {
			startDate := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
			endExclusive := startDate.AddDate(0, 1, 0)
			endDate := endExclusive.AddDate(0, 0, -1)
			return dashboardRecordRange{
				Start:        startDate,
				End:          endDate,
				StartText:    startDate.Format("2006-01-02"),
				EndText:      endDate.Format("2006-01-02"),
				FileStart:    startDate.Format("200601"),
				FileEnd:      startDate.Format("200601"),
				EndExclusive: endExclusive,
			}
		}
	}

	parseDate := func(raw string) (time.Time, bool) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return time.Time{}, false
		}
		t, err := time.ParseInLocation("2006-01-02", raw, loc)
		if err != nil {
			return time.Time{}, false
		}
		return t, true
	}

	startDate, okStart := parseDate(c.Query("start"))
	endDate, okEnd := parseDate(c.Query("end"))
	if !okStart {
		startDate = time.Date(defaultStart.Year(), defaultStart.Month(), defaultStart.Day(), 0, 0, 0, 0, loc)
	}
	if !okEnd {
		endDate = time.Date(defaultEnd.Year(), defaultEnd.Month(), defaultEnd.Day(), 0, 0, 0, 0, loc)
	}
	if !startDate.Before(endDate.AddDate(0, 0, 1)) {
		startDate = time.Date(defaultStart.Year(), defaultStart.Month(), defaultStart.Day(), 0, 0, 0, 0, loc)
		endDate = time.Date(defaultEnd.Year(), defaultEnd.Month(), defaultEnd.Day(), 0, 0, 0, 0, loc)
	}

	endExclusive := endDate.AddDate(0, 0, 1)
	return dashboardRecordRange{
		Start:        startDate,
		End:          endDate,
		StartText:    startDate.Format("2006-01-02"),
		EndText:      endDate.Format("2006-01-02"),
		FileStart:    startDate.Format("20060102"),
		FileEnd:      endDate.Format("20060102"),
		EndExclusive: endExclusive,
	}
}

func parseDashboardRecordLimit(c *gin.Context, fallback int) int {
	if fallback <= 0 {
		fallback = 100
	}
	limit, err := strconv.Atoi(strings.TrimSpace(c.DefaultQuery("limit", strconv.Itoa(fallback))))
	if err != nil || limit <= 0 {
		limit = fallback
	}
	if limit > 500 {
		limit = 500
	}
	return limit
}

func applyDashboardFlowScope(c *gin.Context, query *gorm.DB) *gorm.DB {
	if query == nil {
		return query
	}
	if canViewAllAssets(c) {
		return query
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return query.Where("1 = 0")
	}
	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
		if !hasCompanyWideAssetScope(scopedDeptIDs) {
			query = query.Where(
				"(a.responsible_department_id IN ? OR a.pending_department_id IN ? OR a.responsible_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR a.pending_user_id IN (SELECT id FROM users WHERE department_id IN ?))",
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
			)
		}
		return query
	}
	return query.Where(
		"(a.responsible_user_id = ? OR a.pending_user_id = ? OR it_asset_flows.from_user_id = ? OR it_asset_flows.to_user_id = ? OR it_asset_flows.operator_id = ?)",
		userID,
		userID,
		userID,
		userID,
		userID,
	)
}

func applyDashboardRepairScope(c *gin.Context, query *gorm.DB) *gorm.DB {
	if query == nil {
		return query
	}
	if canViewAllAssets(c) {
		return query
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return query.Where("1 = 0")
	}
	if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
		if !hasCompanyWideAssetScope(scopedDeptIDs) {
			query = query.Where(
				"(a.responsible_department_id IN ? OR a.pending_department_id IN ? OR a.responsible_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR a.pending_user_id IN (SELECT id FROM users WHERE department_id IN ?))",
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
				scopedDeptIDs,
			)
		}
		return query
	}
	return query.Where(
		"(it_repair_orders.applicant_id = ? OR it_repair_orders.handler_id = ? OR a.responsible_user_id = ? OR a.pending_user_id = ?)",
		userID,
		userID,
		userID,
		userID,
	)
}

func dashboardFlowTypeName(flowType, reason string) string {
	flow := model.ITAssetFlow{FlowType: flowType, Reason: reason}
	return flow.GetFlowTypeName()
}

func dashboardAssetStatusName(status string) string {
	asset := model.ITAsset{Status: status}
	return asset.GetStatusName()
}

func dashboardRepairStatusName(status string) string {
	repair := model.ITRepairOrder{Status: status}
	return repair.GetStatusName()
}

func dashboardRepairCategoryName(category string) string {
	repair := model.ITRepairOrder{RequestCategory: category}
	return repair.GetRequestCategoryName()
}

func formatDashboardDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func dashboardMergeDescription(reason, remark string) string {
	reason = strings.TrimSpace(reason)
	remark = strings.TrimSpace(remark)
	switch {
	case reason == "":
		return remark
	case remark == "":
		return reason
	default:
		return reason + "；" + remark
	}
}

func queryDashboardInOutRecords(c *gin.Context, limit int) ([]DashboardInOutRecord, int64, dashboardRecordRange, error) {
	rng := resolveDashboardRecordRange(c)
	types := []string{model.ITFlowTypeInbound, model.ITFlowTypeOutbound, model.ITFlowTypeReturn}
	query := model.DB.Table("it_asset_flows").
		Joins("LEFT JOIN it_assets a ON a.id = it_asset_flows.asset_id").
		Joins("LEFT JOIN users ru ON ru.id = a.responsible_user_id").
		Joins("LEFT JOIN departments rd ON rd.id = a.responsible_department_id").
		Joins("LEFT JOIN users op ON op.id = it_asset_flows.operator_id").
		Where("it_asset_flows.flow_type IN ?", types).
		Where("it_asset_flows.created_at >= ? AND it_asset_flows.created_at < ?", rng.Start, rng.EndExclusive)
	query = applyDashboardFlowScope(c, query)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, rng, err
	}

	if limit > 0 {
		query = query.Limit(limit)
	}

	var rows []dashboardFlowRow
	err := query.
		Select(`
			it_asset_flows.id AS flow_id,
			it_asset_flows.flow_type,
			it_asset_flows.reason,
			it_asset_flows.remark,
			it_asset_flows.created_at,
			COALESCE(a.asset_no, '') AS asset_no,
			COALESCE(a.name, '') AS asset_name,
			COALESCE(a.status, '') AS asset_status,
			COALESCE(ru.real_name, ru.username, '') AS responsible_name,
			COALESCE(rd.name, '') AS department_name,
			'' AS from_user_name,
			'' AS to_user_name,
			COALESCE(op.real_name, op.username, '') AS operator_name`).
		Order("it_asset_flows.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, 0, rng, err
	}

	items := make([]DashboardInOutRecord, 0, len(rows))
	for _, row := range rows {
		direction := "出库"
		if row.FlowType == model.ITFlowTypeInbound || row.FlowType == model.ITFlowTypeReturn {
			direction = "入库"
		}
		items = append(items, DashboardInOutRecord{
			FlowID:      row.FlowID,
			CreatedAt:   formatDashboardDateTime(row.CreatedAt),
			Direction:   direction,
			Source:      dashboardFlowTypeName(row.FlowType, row.Reason),
			AssetNo:     row.AssetNo,
			AssetName:   row.AssetName,
			Department:  row.DepartmentName,
			Responsible: row.ResponsibleName,
			Operator:    row.OperatorName,
			Description: dashboardMergeDescription(row.Reason, row.Remark),
		})
	}
	return items, total, rng, nil
}

func queryDashboardReceiveReturnRecords(c *gin.Context, limit int) ([]DashboardReceiveReturnRecord, int64, dashboardRecordRange, error) {
	rng := resolveDashboardRecordRange(c)
	// type=receive 仅领用（出库），type=return 仅归还，默认全部
	recordType := strings.TrimSpace(strings.ToLower(c.Query("type")))
	types := []string{model.ITFlowTypeOutbound, model.ITFlowTypeReturn}
	switch recordType {
	case "receive":
		types = []string{model.ITFlowTypeOutbound}
	case "return":
		types = []string{model.ITFlowTypeReturn}
	}
	query := model.DB.Table("it_asset_flows").
		Joins("LEFT JOIN it_assets a ON a.id = it_asset_flows.asset_id").
		Joins("LEFT JOIN users fu ON fu.id = it_asset_flows.from_user_id").
		Joins("LEFT JOIN users tu ON tu.id = it_asset_flows.to_user_id").
		Joins("LEFT JOIN users op ON op.id = it_asset_flows.operator_id").
		Joins("LEFT JOIN departments dp ON dp.id = a.responsible_department_id").
		Where("it_asset_flows.flow_type IN ?", types).
		Where("it_asset_flows.created_at >= ? AND it_asset_flows.created_at < ?", rng.Start, rng.EndExclusive)
	query = applyDashboardFlowScope(c, query)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, rng, err
	}

	if limit > 0 {
		query = query.Limit(limit)
	}

	var rows []dashboardFlowRow
	err := query.
		Select(`
			it_asset_flows.id AS flow_id,
			it_asset_flows.flow_type,
			it_asset_flows.reason,
			it_asset_flows.remark,
			it_asset_flows.created_at,
			COALESCE(a.asset_no, '') AS asset_no,
			COALESCE(a.name, '') AS asset_name,
			COALESCE(a.status, '') AS asset_status,
			COALESCE(a.asset_level, '') AS asset_level,
			COALESCE(a.purchase_price, 0) AS purchase_price,
			COALESCE(a.finance_asset_no, '') AS finance_asset_no,
			COALESCE(dp.name, '') AS department_name,
			'' AS responsible_name,
			COALESCE(fu.real_name, fu.username, '') AS from_user_name,
			COALESCE(tu.real_name, tu.username, '') AS to_user_name,
			COALESCE(op.real_name, op.username, '') AS operator_name`).
		Order("it_asset_flows.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, 0, rng, err
	}

	items := make([]DashboardReceiveReturnRecord, 0, len(rows))
	for _, row := range rows {
		items = append(items, DashboardReceiveReturnRecord{
			FlowID:         row.FlowID,
			CreatedAt:      formatDashboardDateTime(row.CreatedAt),
			FlowType:       dashboardFlowTypeName(row.FlowType, row.Reason),
			AssetType:      "IT资产",
			AssetNo:        row.AssetNo,
			AssetName:      row.AssetName,
			AssetLevel:     model.AssetLevelName(row.AssetLevel),
			PurchasePrice:  row.PurchasePrice,
			FinanceAssetNo: row.FinanceAssetNo,
			Department:     row.DepartmentName,
			FromUser:       row.FromUserName,
			ToUser:         row.ToUserName,
			Operator:       row.OperatorName,
			Description:    dashboardMergeDescription(row.Reason, row.Remark),
		})
	}

	// 行政资产领用（下发）/归还流水合并进同一记录表，供财务统一对账
	adminItems, adminTotal, err := queryAdminReceiveReturnRecords(c, rng, recordType, limit)
	if err != nil {
		return nil, 0, rng, err
	}
	total += adminTotal
	items = append(items, adminItems...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, total, rng, nil
}

// queryAdminReceiveReturnRecords 查询行政资产领用（checkout）/归还（return）流水
func queryAdminReceiveReturnRecords(c *gin.Context, rng dashboardRecordRange, recordType string, limit int) ([]DashboardReceiveReturnRecord, int64, error) {
	flowTypes := []string{"checkout", "return"}
	switch recordType {
	case "receive":
		flowTypes = []string{"checkout"}
	case "return":
		flowTypes = []string{"return"}
	}
	query := model.DB.Table("admin_asset_flows").
		Joins("LEFT JOIN admin_assets a ON a.id = admin_asset_flows.asset_id").
		Joins("LEFT JOIN users fu ON fu.id = admin_asset_flows.from_user_id").
		Joins("LEFT JOIN users tu ON tu.id = admin_asset_flows.to_user_id").
		Joins("LEFT JOIN users op ON op.id = admin_asset_flows.operator_id").
		Joins("LEFT JOIN departments dp ON dp.id = a.responsible_dept_id").
		Where("admin_asset_flows.flow_type IN ?", flowTypes).
		Where("admin_asset_flows.created_at >= ? AND admin_asset_flows.created_at < ?", rng.Start, rng.EndExclusive)
	if !canViewAllAssets(c) {
		userID := middleware.GetCurrentUserID(c)
		if userID <= 0 {
			return nil, 0, nil
		}
		query = query.Where("(admin_asset_flows.from_user_id = ? OR admin_asset_flows.to_user_id = ? OR admin_asset_flows.operator_id = ? OR a.responsible_user_id = ?)", userID, userID, userID, userID)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit > 0 {
		query = query.Limit(limit)
	}

	type adminFlowRow struct {
		FlowID         int64     `gorm:"column:flow_id"`
		FlowType       string    `gorm:"column:flow_type"`
		Reason         string    `gorm:"column:reason"`
		Remark         string    `gorm:"column:remark"`
		CreatedAt      time.Time `gorm:"column:created_at"`
		AssetNo        string    `gorm:"column:asset_no"`
		AssetName      string    `gorm:"column:asset_name"`
		AssetLevel     string    `gorm:"column:asset_level"`
		PurchasePrice  float64   `gorm:"column:purchase_price"`
		FinanceAssetNo string    `gorm:"column:finance_asset_no"`
		DepartmentName string    `gorm:"column:department_name"`
		FromUserName   string    `gorm:"column:from_user_name"`
		ToUserName     string    `gorm:"column:to_user_name"`
		OperatorName   string    `gorm:"column:operator_name"`
	}
	var rows []adminFlowRow
	if err := query.
		Select(`
			admin_asset_flows.id AS flow_id,
			admin_asset_flows.flow_type,
			admin_asset_flows.reason,
			admin_asset_flows.remark,
			admin_asset_flows.created_at,
			COALESCE(a.asset_no, '') AS asset_no,
			COALESCE(a.name, '') AS asset_name,
			COALESCE(a.asset_level, '') AS asset_level,
			COALESCE(a.purchase_price, 0) AS purchase_price,
			COALESCE(a.finance_asset_no, '') AS finance_asset_no,
			COALESCE(dp.name, '') AS department_name,
			COALESCE(fu.real_name, fu.username, '') AS from_user_name,
			COALESCE(tu.real_name, tu.username, '') AS to_user_name,
			COALESCE(op.real_name, op.username, '') AS operator_name`).
		Order("admin_asset_flows.created_at DESC").
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	items := make([]DashboardReceiveReturnRecord, 0, len(rows))
	for _, row := range rows {
		typeName := "领用"
		if row.FlowType == "return" {
			typeName = "归还"
		}
		items = append(items, DashboardReceiveReturnRecord{
			FlowID:         row.FlowID,
			CreatedAt:      formatDashboardDateTime(row.CreatedAt),
			FlowType:       typeName,
			AssetType:      "行政资产",
			AssetNo:        row.AssetNo,
			AssetName:      row.AssetName,
			AssetLevel:     model.AssetLevelName(row.AssetLevel),
			PurchasePrice:  row.PurchasePrice,
			FinanceAssetNo: row.FinanceAssetNo,
			Department:     row.DepartmentName,
			FromUser:       row.FromUserName,
			ToUser:         row.ToUserName,
			Operator:       row.OperatorName,
			Description:    dashboardMergeDescription(row.Reason, row.Remark),
		})
	}
	return items, total, nil
}

func queryDashboardScrapRecords(c *gin.Context, limit int) ([]DashboardScrapRecord, int64, dashboardRecordRange, error) {
	rng := resolveDashboardRecordRange(c)
	query := model.DB.Table("it_asset_flows").
		Joins("LEFT JOIN it_assets a ON a.id = it_asset_flows.asset_id").
		Joins("LEFT JOIN users ru ON ru.id = a.responsible_user_id").
		Joins("LEFT JOIN departments rd ON rd.id = a.responsible_department_id").
		Joins("LEFT JOIN users op ON op.id = it_asset_flows.operator_id").
		Where("it_asset_flows.flow_type = ?", model.ITFlowTypeScrap).
		Where("it_asset_flows.created_at >= ? AND it_asset_flows.created_at < ?", rng.Start, rng.EndExclusive)
	query = applyDashboardFlowScope(c, query)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, rng, err
	}

	if limit > 0 {
		query = query.Limit(limit)
	}

	var rows []dashboardFlowRow
	err := query.
		Select(`
			it_asset_flows.id AS flow_id,
			it_asset_flows.flow_type,
			it_asset_flows.reason,
			it_asset_flows.remark,
			it_asset_flows.created_at,
			COALESCE(a.asset_no, '') AS asset_no,
			COALESCE(a.name, '') AS asset_name,
			COALESCE(a.status, '') AS asset_status,
			COALESCE(ru.real_name, ru.username, '') AS responsible_name,
			COALESCE(rd.name, '') AS department_name,
			'' AS from_user_name,
			'' AS to_user_name,
			COALESCE(op.real_name, op.username, '') AS operator_name`).
		Order("it_asset_flows.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, 0, rng, err
	}

	items := make([]DashboardScrapRecord, 0, len(rows))
	for _, row := range rows {
		items = append(items, DashboardScrapRecord{
			FlowID:      row.FlowID,
			CreatedAt:   formatDashboardDateTime(row.CreatedAt),
			AssetNo:     row.AssetNo,
			AssetName:   row.AssetName,
			AssetStatus: dashboardAssetStatusName(row.AssetStatus),
			Department:  row.DepartmentName,
			Responsible: row.ResponsibleName,
			Operator:    row.OperatorName,
			Reason:      row.Reason,
			Remark:      row.Remark,
		})
	}
	return items, total, rng, nil
}

func queryDashboardMaintenanceRecords(c *gin.Context, limit int) ([]DashboardMaintenanceRecord, int64, dashboardRecordRange, error) {
	rng := resolveDashboardRecordRange(c)
	query := model.DB.Table("it_repair_orders").
		Joins("LEFT JOIN it_assets a ON a.id = it_repair_orders.asset_id").
		Joins("LEFT JOIN users ap ON ap.id = it_repair_orders.applicant_id").
		Joins("LEFT JOIN users hd ON hd.id = it_repair_orders.handler_id").
		Where("it_repair_orders.created_at >= ? AND it_repair_orders.created_at < ?", rng.Start, rng.EndExclusive)
	query = applyDashboardRepairScope(c, query)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, rng, err
	}

	if limit > 0 {
		query = query.Limit(limit)
	}

	var rows []dashboardRepairRow
	err := query.
		Select(`
			it_repair_orders.id AS repair_id,
			it_repair_orders.created_at,
			it_repair_orders.handled_at,
			COALESCE(a.asset_no, '') AS asset_no,
			COALESCE(a.name, '') AS asset_name,
			COALESCE(ap.real_name, ap.username, '') AS applicant_name,
			COALESCE(hd.real_name, hd.username, '') AS handler_name,
			it_repair_orders.request_category,
			it_repair_orders.status,
			COALESCE(it_repair_orders.fault_description, '') AS fault_description,
			COALESCE(it_repair_orders.handle_result, '') AS handle_result,
			COALESCE(it_repair_orders.reject_reason, '') AS reject_reason`).
		Order("it_repair_orders.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, 0, rng, err
	}

	items := make([]DashboardMaintenanceRecord, 0, len(rows))
	for _, row := range rows {
		result := strings.TrimSpace(row.HandleResult)
		if result == "" {
			result = strings.TrimSpace(row.RejectReason)
		}
		handledAt := ""
		if row.HandledAt != nil {
			handledAt = formatDashboardDateTime(*row.HandledAt)
		}
		items = append(items, DashboardMaintenanceRecord{
			RepairID:        row.RepairID,
			CreatedAt:       formatDashboardDateTime(row.CreatedAt),
			HandledAt:       handledAt,
			AssetNo:         row.AssetNo,
			AssetName:       row.AssetName,
			Applicant:       row.ApplicantName,
			Handler:         row.HandlerName,
			RequestCategory: dashboardRepairCategoryName(row.RequestCategory),
			Status:          dashboardRepairStatusName(row.Status),
			FaultDesc:       row.FaultDescription,
			Result:          result,
		})
	}
	return items, total, rng, nil
}

func writeDashboardRecordsExcel(c *gin.Context, sheetName string, fileName string, headers []string, rows [][]interface{}) {
	f := excelize.NewFile()
	idx, err := f.NewSheet(sheetName)
	if err != nil {
		util.InternalError(c, "创建Excel工作表失败: "+err.Error())
		return
	}
	if exportErr := f.DeleteSheet("Sheet1"); exportErr != nil {
		util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
		return
	}
	f.SetActiveSheet(idx)

	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for i, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if exportErr := f.SetCellValue(sheetName, cell, header); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheetName, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		colName, _ := excelize.ColumnNumberToName(i + 1)
		if exportErr := f.SetColWidth(sheetName, colName, colName, 20); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}

	for rowIdx, values := range rows {
		for colIdx, value := range values {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			if exportErr := f.SetCellValue(sheetName, cell, value); exportErr != nil {
				util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
				return
			}
		}
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		util.InternalError(c, "导出失败: "+err.Error())
		return
	}
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.QueryEscape(fileName)))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

// GetInOutRecords 获取出入库记录
func (h *DashboardHandler) GetInOutRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	limit := parseDashboardRecordLimit(c, 100)
	items, total, rng, err := queryDashboardInOutRecords(c, limit)
	if err != nil {
		util.InternalError(c, "查询出入库记录失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{
		"start_date": rng.StartText,
		"end_date":   rng.EndText,
		"total":      total,
		"limit":      limit,
		"items":      items,
	})
}

// ExportInOutRecords 导出出入库记录
func (h *DashboardHandler) ExportInOutRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	items, _, rng, err := queryDashboardInOutRecords(c, 0)
	if err != nil {
		util.InternalError(c, "查询出入库记录失败: "+err.Error())
		return
	}
	headers := []string{"时间", "方向", "来源", "资产编码", "资产名称", "责任部门", "责任人", "操作人", "说明"}
	rows := make([][]interface{}, 0, len(items))
	for _, item := range items {
		rows = append(rows, []interface{}{item.CreatedAt, item.Direction, item.Source, item.AssetNo, item.AssetName, item.Department, item.Responsible, item.Operator, item.Description})
	}
	writeDashboardRecordsExcel(c, "出入库记录", fmt.Sprintf("出入库记录_%s_%s.xlsx", rng.FileStart, rng.FileEnd), headers, rows)
}

// GetReceiveReturnRecords 获取领用与归还记录
func (h *DashboardHandler) GetReceiveReturnRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	limit := parseDashboardRecordLimit(c, 100)
	items, total, rng, err := queryDashboardReceiveReturnRecords(c, limit)
	if err != nil {
		util.InternalError(c, "查询领用归还记录失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{
		"start_date": rng.StartText,
		"end_date":   rng.EndText,
		"total":      total,
		"limit":      limit,
		"items":      items,
	})
}

// ExportReceiveReturnRecords 导出领用与归还记录
func (h *DashboardHandler) ExportReceiveReturnRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	items, _, rng, err := queryDashboardReceiveReturnRecords(c, 0)
	if err != nil {
		util.InternalError(c, "查询领用归还记录失败: "+err.Error())
		return
	}
	headers := []string{"时间", "类型", "资产类别", "资产编码", "资产名称", "资产等级", "单价", "财务资产编号", "所属部门", "移交人", "接收人", "操作人", "说明"}
	rows := make([][]interface{}, 0, len(items))
	for _, item := range items {
		rows = append(rows, []interface{}{item.CreatedAt, item.FlowType, item.AssetType, item.AssetNo, item.AssetName, item.AssetLevel, item.PurchasePrice, item.FinanceAssetNo, item.Department, item.FromUser, item.ToUser, item.Operator, item.Description})
	}
	titlePrefix := "领用归还记录"
	switch strings.TrimSpace(strings.ToLower(c.Query("type"))) {
	case "receive":
		titlePrefix = "领用记录"
	case "return":
		titlePrefix = "归还记录"
	}
	fileTag := fmt.Sprintf("%s_%s", rng.FileStart, rng.FileEnd)
	if rng.FileStart == rng.FileEnd {
		fileTag = rng.FileStart
	}
	writeDashboardRecordsExcel(c, titlePrefix, fmt.Sprintf("%s_%s.xlsx", titlePrefix, fileTag), headers, rows)
}

// GetScrapRecords 获取报废记录
func (h *DashboardHandler) GetScrapRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	limit := parseDashboardRecordLimit(c, 100)
	items, total, rng, err := queryDashboardScrapRecords(c, limit)
	if err != nil {
		util.InternalError(c, "查询报废记录失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{
		"start_date": rng.StartText,
		"end_date":   rng.EndText,
		"total":      total,
		"limit":      limit,
		"items":      items,
	})
}

// ExportScrapRecords 导出报废记录
func (h *DashboardHandler) ExportScrapRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	items, _, rng, err := queryDashboardScrapRecords(c, 0)
	if err != nil {
		util.InternalError(c, "查询报废记录失败: "+err.Error())
		return
	}
	headers := []string{"时间", "资产编码", "资产名称", "资产状态", "责任部门", "责任人", "操作人", "报废原因", "备注"}
	rows := make([][]interface{}, 0, len(items))
	for _, item := range items {
		rows = append(rows, []interface{}{item.CreatedAt, item.AssetNo, item.AssetName, item.AssetStatus, item.Department, item.Responsible, item.Operator, item.Reason, item.Remark})
	}
	writeDashboardRecordsExcel(c, "报废记录", fmt.Sprintf("报废记录_%s_%s.xlsx", rng.FileStart, rng.FileEnd), headers, rows)
}

// GetMaintenanceRecords 获取维修记录
func (h *DashboardHandler) GetMaintenanceRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	limit := parseDashboardRecordLimit(c, 100)
	items, total, rng, err := queryDashboardMaintenanceRecords(c, limit)
	if err != nil {
		util.InternalError(c, "查询维修记录失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{
		"start_date": rng.StartText,
		"end_date":   rng.EndText,
		"total":      total,
		"limit":      limit,
		"items":      items,
	})
}

// ExportMaintenanceRecords 导出维修记录
func (h *DashboardHandler) ExportMaintenanceRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	items, _, rng, err := queryDashboardMaintenanceRecords(c, 0)
	if err != nil {
		util.InternalError(c, "查询维修记录失败: "+err.Error())
		return
	}
	headers := []string{"申请时间", "处理时间", "资产编码", "资产名称", "申请人", "处理人", "请求类别", "状态", "故障描述", "处理结果"}
	rows := make([][]interface{}, 0, len(items))
	for _, item := range items {
		rows = append(rows, []interface{}{item.CreatedAt, item.HandledAt, item.AssetNo, item.AssetName, item.Applicant, item.Handler, item.RequestCategory, item.Status, item.FaultDesc, item.Result})
	}
	writeDashboardRecordsExcel(c, "维修记录", fmt.Sprintf("维修记录_%s_%s.xlsx", rng.FileStart, rng.FileEnd), headers, rows)
}

// GetAllRecords 获取设备总表记录
func (h *DashboardHandler) GetAllRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	limit := parseDashboardRecordLimit(c, 200)
	if strings.TrimSpace(c.Query("limit")) == "0" {
		limit = 0
	}
	recordType := strings.TrimSpace(c.Query("record_type"))
	assetNo := strings.TrimSpace(c.Query("asset_no"))
	items, _, rng, err := queryDashboardAllRecords(c, 0)
	if err != nil {
		util.InternalError(c, "查询设备总表记录失败: "+err.Error())
		return
	}
	items = dashboardFilterAllRecords(items, recordType, assetNo)
	typeTotals := dashboardRecordTypeTotals(items)
	total := int64(len(items))
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	util.Success(c, gin.H{
		"start_date":  rng.StartText,
		"end_date":    rng.EndText,
		"total":       total,
		"limit":       limit,
		"type_totals": typeTotals,
		"record_type": recordType,
		"asset_no":    assetNo,
		"items":       items,
	})
}

// ExportAllRecords 导出设备总表记录
func (h *DashboardHandler) ExportAllRecords(c *gin.Context) {
	if !requireDashboardRecordPermission(c) {
		return
	}
	recordType := strings.TrimSpace(c.Query("record_type"))
	assetNo := strings.TrimSpace(c.Query("asset_no"))
	items, _, rng, err := queryDashboardAllRecords(c, 0)
	if err != nil {
		util.InternalError(c, "查询设备总表记录失败: "+err.Error())
		return
	}
	items = dashboardFilterAllRecords(items, recordType, assetNo)

	sheetName := "设备总记录"
	filePrefix := "设备总记录"
	headers := []string{"时间", "记录类型", "来源表", "来源ID", "资产编码", "资产名称", "责任部门", "责任人", "操作人", "操作", "说明"}
	rows := make([][]interface{}, 0, len(items))

	switch recordType {
	case dashboardRecordTypeInOut:
		sheetName = "出入库记录"
		filePrefix = "出入库记录"
		headers = []string{"时间", "方向", "来源", "资产编码", "资产名称", "责任部门", "责任人", "操作人", "说明"}
		for _, item := range items {
			rows = append(rows, []interface{}{item.OccurredAt, item.Direction, item.Source, item.AssetNo, item.AssetName, item.Department, item.Responsible, item.Operator, item.Description})
		}
	case dashboardRecordTypeReceiveReturn:
		sheetName = "领用归还记录"
		filePrefix = "领用归还记录"
		headers = []string{"时间", "类型", "资产编码", "资产名称", "移交人", "接收人", "操作人", "说明"}
		for _, item := range items {
			rows = append(rows, []interface{}{item.OccurredAt, item.FlowType, item.AssetNo, item.AssetName, item.FromUser, item.ToUser, item.Operator, item.Description})
		}
	case dashboardRecordTypeScrap:
		sheetName = "报废记录"
		filePrefix = "报废记录"
		headers = []string{"时间", "资产编码", "资产名称", "资产状态", "责任部门", "责任人", "操作人", "报废原因", "备注"}
		for _, item := range items {
			rows = append(rows, []interface{}{item.OccurredAt, item.AssetNo, item.AssetName, item.AssetStatus, item.Department, item.Responsible, item.Operator, item.Reason, item.Remark})
		}
	case dashboardRecordTypeMaintenance:
		sheetName = "维修记录"
		filePrefix = "维修记录"
		headers = []string{"申请时间", "处理时间", "资产编码", "资产名称", "申请人", "处理人", "请求类别", "状态", "故障描述", "处理结果"}
		for _, item := range items {
			rows = append(rows, []interface{}{item.OccurredAt, item.HandledAt, item.AssetNo, item.AssetName, item.Applicant, item.Handler, item.RequestCategory, item.Status, item.FaultDescription, item.Result})
		}
	default:
		for _, item := range items {
			rows = append(rows, []interface{}{item.OccurredAt, item.RecordTypeText, item.SourceTable, item.SourceID, item.AssetNo, item.AssetName, item.Department, item.Responsible, item.Operator, item.Action, item.Description})
		}
	}

	writeDashboardRecordsExcel(c, sheetName, fmt.Sprintf("%s_%s_%s.xlsx", filePrefix, rng.FileStart, rng.FileEnd), headers, rows)
}

// diffMonths 计算 from 到 to 之间经过的整月数（不足1个月按0）
func diffMonths(from time.Time, to time.Time) int {
	y1, m1, d1 := from.Date()
	y2, m2, d2 := to.Date()
	months := (y2-y1)*12 + int(m2-m1)
	if d2 < d1 {
		months--
	}
	return months
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

// resolveSecondLevelDepartmentID 将任意部门ID映射到其二级部门ID（父级为根的子节点）
// 若找不到或部门链异常，则返回0
func resolveSecondLevelDepartmentID(deptID int64, deptMap map[int64]*model.Department) int64 {
	if deptID <= 0 {
		return 0
	}
	visited := map[int64]struct{}{}
	current := deptMap[deptID]
	for current != nil {
		if _, ok := visited[current.ID]; ok {
			return 0
		}
		visited[current.ID] = struct{}{}
		if current.ParentID == nil || *current.ParentID == 0 {
			return 0 // 根节点，没有上级视为无效
		}
		parent := deptMap[*current.ParentID]
		if parent == nil {
			return 0
		}
		if parent.ParentID == nil || *parent.ParentID == 0 {
			return current.ID
		}
		current = parent
	}
	return 0
}

func buildDepartmentMap(departments []model.Department) map[int64]*model.Department {
	deptMap := make(map[int64]*model.Department, len(departments))
	for i := range departments {
		dept := departments[i]
		deptMap[dept.ID] = &dept
	}
	return deptMap
}

// CategoryStat 资产种类统计
type CategoryStat struct {
	Category string  `json:"category"`
	Label    string  `json:"label"`
	Count    int64   `json:"count"`
	Percent  float64 `json:"percent"`
}

// DepartmentStat 部门设备统计
type DepartmentStat struct {
	DepartmentID   int64   `json:"department_id"`
	DepartmentName string  `json:"department_name"`
	Count          int64   `json:"count"`
	Percent        float64 `json:"percent"`
}

// WarrantyExpiringStat 临近质保期设备
type WarrantyExpiringStat struct {
	ID              int64     `json:"id"`
	AssetNo         string    `json:"asset_no"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	CategoryLabel   string    `json:"category_label"`
	WarrantyEndDate time.Time `json:"warranty_end_date"`
	DaysRemaining   int       `json:"days_remaining"`
}

// DataPanelStats 数据面板统计
type DataPanelStats struct {
	CategoryStats          []CategoryStat         `json:"category_stats"`
	DepartmentStats        []DepartmentStat       `json:"department_stats"`
	WarrantyExpiring       []WarrantyExpiringStat `json:"warranty_expiring"`
	TotalAssets            int64                  `json:"total_assets"`
	TotalDepartments       int64                  `json:"total_departments"`
	WarrantyExpiring90Days int64                  `json:"warranty_expiring_90_days"`
	WarrantyExpired        int64                  `json:"warranty_expired"`
	WarrantyNormal         int64                  `json:"warranty_normal"`
}

// GetDataPanelStats API获取数据面板统计
func (h *DashboardHandler) GetDataPanelStats(c *gin.Context) {
	var stats DataPanelStats
	roles := getRequestRoles(c)
	userID := middleware.GetCurrentUserID(c)
	assetQuery := func() *gorm.DB {
		return applyAssetVisibilityScopeForUser(model.DB.Model(&model.ITAsset{}), roles, userID)
	}

	// 获取资产总数
	assetQuery().Count(&stats.TotalAssets)

	// 1. 资产种类统计
	type categoryCount struct {
		Category string
		Count    int64
	}
	var categoryCounts []categoryCount
	assetQuery().
		Select("category, COUNT(*) as count").
		Group("category").
		Order("count DESC").
		Scan(&categoryCounts)

	// 获取类别标签映射
	categories := model.AssetCategoryOptions()
	categoryLabelMap := make(map[string]string)
	for _, cat := range categories {
		categoryLabelMap[cat.Value] = cat.Label
	}

	for _, cc := range categoryCounts {
		percent := float64(0)
		if stats.TotalAssets > 0 {
			percent = float64(cc.Count) * 100 / float64(stats.TotalAssets)
		}
		label := categoryLabelMap[cc.Category]
		if label == "" {
			label = cc.Category
		}
		stats.CategoryStats = append(stats.CategoryStats, CategoryStat{
			Category: cc.Category,
			Label:    label,
			Count:    cc.Count,
			Percent:  percent,
		})
	}

	// 2. 部门设备统计
	type deptCount struct {
		DepartmentID int64
		Count        int64
	}
	var deptCounts []deptCount
	assetQuery().
		Select("responsible_department_id as department_id, COUNT(*) as count").
		Where("responsible_department_id IS NOT NULL").
		Group("responsible_department_id").
		Order("count DESC").
		Scan(&deptCounts)

	// 获取部门名称映射
	var departments []model.Department
	model.DB.Find(&departments)
	deptNameMap := make(map[int64]string)
	for _, dept := range departments {
		deptNameMap[dept.ID] = dept.Name
	}
	deptMap := buildDepartmentMap(departments)

	// 聚合到二级部门
	aggregated := make(map[int64]int64)
	for _, dc := range deptCounts {
		ancestor := resolveSecondLevelDepartmentID(dc.DepartmentID, deptMap)
		if ancestor == 0 {
			continue
		}
		aggregated[ancestor] += dc.Count
	}

	// 计算有部门的资产总数
	var totalWithDept int64
	for _, cnt := range aggregated {
		totalWithDept += cnt
	}

	for deptID, cnt := range aggregated {
		percent := float64(0)
		if totalWithDept > 0 {
			percent = float64(cnt) * 100 / float64(totalWithDept)
		}
		deptName := deptNameMap[deptID]
		if deptName == "" {
			deptName = "未知部门"
		}
		stats.DepartmentStats = append(stats.DepartmentStats, DepartmentStat{
			DepartmentID:   deptID,
			DepartmentName: deptName,
			Count:          cnt,
			Percent:        percent,
		})
	}
	stats.TotalDepartments = int64(len(stats.DepartmentStats))

	// 3. 质保统计（口径与资产导出/详情页一致：warranty_end_date 为空时按 purchase_date/created_at + warranty_years 推导）
	now := time.Now()
	warrantyDeadline := now.AddDate(0, 0, 90)

	type warrantyAsset struct {
		ID            int64
		AssetNo       string
		Name          string
		Category      string
		WarrantyYears int
		WarrantyEnd   *time.Time
		PurchaseDate  *time.Time
		CreatedAt     time.Time
	}
	var assets []warrantyAsset
	assetQuery().
		Select("id, asset_no, name, category, warranty_years, warranty_end_date as warranty_end, purchase_date, created_at").
		Find(&assets)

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

	var expiringList []WarrantyExpiringStat
	for _, a := range assets {
		end := effectiveEnd(a)
		if end == nil {
			continue
		}
		if end.Before(now) {
			stats.WarrantyExpired++
			continue
		}
		if (end.Equal(now) || end.After(now)) && (end.Equal(warrantyDeadline) || end.Before(warrantyDeadline)) {
			stats.WarrantyExpiring90Days++
		}
		label := categoryLabelMap[a.Category]
		if label == "" {
			label = a.Category
		}
		daysRemaining := int(end.Sub(now).Hours() / 24)
		if daysRemaining < 0 {
			daysRemaining = 0
		}
		expiringList = append(expiringList, WarrantyExpiringStat{
			ID:              a.ID,
			AssetNo:         a.AssetNo,
			Name:            a.Name,
			Category:        a.Category,
			CategoryLabel:   label,
			WarrantyEndDate: *end,
			DaysRemaining:   daysRemaining,
		})
	}

	// 质保正常：总资产 - 90天内到期 - 已过期（无质保信息也归为“正常”）
	stats.WarrantyNormal = stats.TotalAssets - stats.WarrantyExpiring90Days - stats.WarrantyExpired
	if stats.WarrantyNormal < 0 {
		stats.WarrantyNormal = 0
	}

	sort.Slice(expiringList, func(i, j int) bool {
		return expiringList[i].WarrantyEndDate.Before(expiringList[j].WarrantyEndDate)
	})
	if len(expiringList) > 10 {
		expiringList = expiringList[:10]
	}
	stats.WarrantyExpiring = expiringList

	util.Success(c, stats)
}
