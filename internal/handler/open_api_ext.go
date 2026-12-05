package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// ---- 通用资产 Open API ----

// ListGeneralItems 通用资产列表
func (h *OpenAPIHandler) ListGeneralItems(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.GeneralItem{})
	if category := strings.TrimSpace(c.Query("category")); category != "" {
		query = query.Where("category = ?", category)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR brand LIKE ? OR model LIKE ?", like, like, like)
	}
	var total int64
	query.Count(&total)

	var items []model.GeneralItem
	if err := query.Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&items).Error; err != nil {
		util.Error(c, 500, "查询通用资产失败")
		return
	}
	util.SuccessPage(c, items, total, page, pageSize)
}

// ListGeneralOrders 通用资产订单
func (h *OpenAPIHandler) ListGeneralOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.GeneralOrder{})
	if orderType := strings.TrimSpace(c.Query("order_type")); orderType != "" {
		query = query.Where("order_type = ?", orderType)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	query.Count(&total)

	var orders []model.GeneralOrder
	if err := query.Preload("Applicant").Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&orders).Error; err != nil {
		util.Error(c, 500, "查询订单失败")
		return
	}
	util.SuccessPage(c, orders, total, page, pageSize)
}

// PushGeneralItem 推送通用资产
func (h *OpenAPIHandler) PushGeneralItem(c *gin.Context) {
	var input struct {
		Name        string `json:"name"`
		Category    string `json:"category"`
		Brand       string `json:"brand"`
		Model       string `json:"model"`
		Unit        string `json:"unit"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		util.Error(c, 400, "name 不能为空")
		return
	}
	item := model.GeneralItem{
		ID:          util.GenerateID(),
		Name:        input.Name,
		Category:    input.Category,
		Brand:       input.Brand,
		Model:       input.Model,
		Unit:        input.Unit,
		Description: input.Description,
		Enabled:     true,
	}
	if err := model.DB.Create(&item).Error; err != nil {
		util.Error(c, 500, "创建通用资产失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"action": "created", "id": item.ID})
}

// ---- 无形资产 Open API ----

// ListIntangibleAssets 无形资产列表
func (h *OpenAPIHandler) ListIntangibleAssets(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.IntangibleAsset{})
	if category := strings.TrimSpace(c.Query("category")); category != "" {
		query = query.Where("category = ?", category)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR asset_no LIKE ?", like, like)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	query.Count(&total)

	var assets []model.IntangibleAsset
	if err := query.Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&assets).Error; err != nil {
		util.Error(c, 500, "查询无形资产失败")
		return
	}
	util.SuccessPage(c, assets, total, page, pageSize)
}

// GetExpiringIntangibleAssets 即将到期的无形资产
func (h *OpenAPIHandler) GetExpiringIntangibleAssets(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	if days <= 0 {
		days = 30
	}
	deadline := time.Now().AddDate(0, 0, days)

	var assets []model.IntangibleAsset
	model.DB.Where("expiry_date IS NOT NULL AND expiry_date <= ? AND status != 'expired'", deadline).
		Order("expiry_date ASC").Find(&assets)
	util.Success(c, map[string]interface{}{"total": len(assets), "items": assets, "deadline_days": days})
}

// PushIntangibleAsset 推送无形资产
func (h *OpenAPIHandler) PushIntangibleAsset(c *gin.Context) {
	var input struct {
		AssetNo       string  `json:"asset_no"`
		Name          string  `json:"name"`
		Category      string  `json:"category"`
		Version       string  `json:"version"`
		LicenseKey    string  `json:"license_key"`
		PurchasePrice float64 `json:"purchase_price"`
		Status        string  `json:"status"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		util.Error(c, 400, "name 不能为空")
		return
	}
	status := input.Status
	if status == "" {
		status = "active"
	}
	asset := model.IntangibleAsset{
		ID:            util.GenerateID(),
		AssetNo:       input.AssetNo,
		Name:          input.Name,
		Category:      input.Category,
		Version:       input.Version,
		LicenseKey:    input.LicenseKey,
		PurchasePrice: input.PurchasePrice,
		Status:        status,
	}
	if err := model.DB.Create(&asset).Error; err != nil {
		util.Error(c, 500, "创建无形资产失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"action": "created", "id": asset.ID})
}

// ---- 行政资产 Open API ----

// ListAdminAssets 行政资产列表
func (h *OpenAPIHandler) ListAdminAssets(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.AdminAsset{})
	if category := strings.TrimSpace(c.Query("category")); category != "" {
		query = query.Where("category = ?", category)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR asset_no LIKE ?", like, like)
	}
	var total int64
	query.Count(&total)

	var assets []model.AdminAsset
	if err := query.Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&assets).Error; err != nil {
		util.Error(c, 500, "查询行政资产失败")
		return
	}
	util.SuccessPage(c, assets, total, page, pageSize)
}

// PushAdminAsset 推送行政资产
func (h *OpenAPIHandler) PushAdminAsset(c *gin.Context) {
	var input struct {
		AssetNo       string  `json:"asset_no"`
		Name          string  `json:"name"`
		Category      string  `json:"category"`
		Brand         string  `json:"brand"`
		Model         string  `json:"model"`
		Status        string  `json:"status"`
		Location      string  `json:"location"`
		PurchasePrice float64 `json:"purchase_price"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		util.Error(c, 400, "name 不能为空")
		return
	}
	status := input.Status
	if status == "" {
		status = "idle"
	}
	asset := model.AdminAsset{
		ID:            util.GenerateID(),
		AssetNo:       input.AssetNo,
		Name:          input.Name,
		Category:      input.Category,
		Brand:         input.Brand,
		Model:         input.Model,
		Status:        status,
		Location:      input.Location,
		PurchasePrice: input.PurchasePrice,
	}
	if err := model.DB.Create(&asset).Error; err != nil {
		util.Error(c, 500, "创建行政资产失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"action": "created", "id": asset.ID})
}

// ---- 工作流 Open API ----

// ListPendingWorkflows 待办工作流列表
func (h *OpenAPIHandler) ListPendingWorkflows(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.WorkflowInstance{}).Where("status = ?", "pending")
	if businessType := strings.TrimSpace(c.Query("business_type")); businessType != "" {
		query = query.Where("business_type = ?", businessType)
	}
	var total int64
	query.Count(&total)

	var workflows []model.WorkflowInstance
	if err := query.Preload("Initiator").Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&workflows).Error; err != nil {
		util.Error(c, 500, "查询工作流失败")
		return
	}
	util.SuccessPage(c, workflows, total, page, pageSize)
}

// WorkflowStats 工作流统计
func (h *OpenAPIHandler) WorkflowStats(c *gin.Context) {
	var total, pending, completed, rejected int64
	model.DB.Model(&model.WorkflowInstance{}).Count(&total)
	model.DB.Model(&model.WorkflowInstance{}).Where("status = ?", "pending").Count(&pending)
	model.DB.Model(&model.WorkflowInstance{}).Where("status = ?", "completed").Count(&completed)
	model.DB.Model(&model.WorkflowInstance{}).Where("status = ?", "rejected").Count(&rejected)

	type row struct {
		BusinessType string
		Cnt          int64
	}
	var rows []row
	model.DB.Model(&model.WorkflowInstance{}).Select("business_type, count(*) as cnt").
		Where("status = ?", "pending").Group("business_type").Find(&rows)

	byType := map[string]int64{}
	for _, r := range rows {
		byType[r.BusinessType] = r.Cnt
	}
	util.Success(c, map[string]interface{}{
		"total": total, "pending": pending, "completed": completed, "rejected": rejected,
		"pending_by_type": byType,
	})
}

// ---- 类别 Open API ----

// ListCategories 资产类别列表
func (h *OpenAPIHandler) ListCategories(c *gin.Context) {
	var categories []model.AssetCategory
	query := model.DB.Order("sort_order ASC, id ASC")
	if categoryType := strings.TrimSpace(c.Query("type")); categoryType != "" {
		query = query.Where("asset_type = ?", categoryType)
	}
	if err := query.Find(&categories).Error; err != nil {
		util.Error(c, 500, "查询类别失败")
		return
	}
	util.Success(c, map[string]interface{}{"total": len(categories), "items": categories})
}

// ---- 操作日志 Open API ----

// ListOperationLogs 操作日志列表
func (h *OpenAPIHandler) ListOperationLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.OperationLog{})
	if opType := strings.TrimSpace(c.Query("op_type")); opType != "" {
		query = query.Where("op_type = ?", opType)
	}
	if startDate := strings.TrimSpace(c.Query("start_date")); startDate != "" {
		query = query.Where("created_at >= ?", startDate)
	}
	if endDate := strings.TrimSpace(c.Query("end_date")); endDate != "" {
		query = query.Where("created_at <= ?", endDate+" 23:59:59")
	}
	var total int64
	query.Count(&total)

	var logs []model.OperationLog
	if err := query.Preload("User").Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&logs).Error; err != nil {
		util.Error(c, 500, "查询日志失败")
		return
	}
	util.SuccessPage(c, logs, total, page, pageSize)
}

// ---- 供应商推送 Open API ----

// PushSupplier 推送供应商数据
func (h *OpenAPIHandler) PushSupplier(c *gin.Context) {
	var input struct {
		Name    string `json:"name"`
		Contact string `json:"contact"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		util.Error(c, 400, "name 不能为空")
		return
	}
	supplier := model.Supplier{
		Name:    input.Name,
		Contact: input.Contact,
		Phone:   input.Phone,
		Address: input.Address,
	}
	if err := model.DB.Create(&supplier).Error; err != nil {
		util.Error(c, 500, "创建供应商失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"action": "created", "id": supplier.ID})
}

// ============================================================
// ---- 第三方 API 通用代理 ----
// ============================================================

// callExternalAPI 调用外部 API
func callExternalAPI(apiDef *model.ExternalAPIDef, params map[string]string) ([]byte, int, error) {
	if !apiDef.Enabled {
		return nil, 503, fmt.Errorf("该接口已禁用")
	}
	timeout := 10 * time.Second
	if apiDef.TimeoutSec > 0 {
		timeout = time.Duration(apiDef.TimeoutSec) * time.Second
	}
	targetURL := apiDef.BuildURL(params)

	// 安全：校验目标URL，防止SSRF攻击
	if err := validateExternalURL(targetURL); err != nil {
		return nil, 400, fmt.Errorf("URL校验失败: %v", err)
	}

	method := strings.ToUpper(strings.TrimSpace(apiDef.Method))
	if method == "" {
		method = "GET"
	}

	var reqBody io.Reader
	if method == "POST" {
		reqBody = bytes.NewReader([]byte("{}"))
	}
	req, err := http.NewRequest(method, targetURL, reqBody)
	if err != nil {
		return nil, 500, fmt.Errorf("构造请求失败: %v", err)
	}

	// 解析自定义请求头
	headersStr := strings.TrimSpace(apiDef.Headers)
	if headersStr != "" {
		var headers map[string]string
		if operationErr := json.Unmarshal([]byte(headersStr), &headers); operationErr == nil {
			for k, v := range headers {
				req.Header.Set(k, v)
			}
		}
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 502, fmt.Errorf("外部服务请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 502, fmt.Errorf("读取外部响应失败: %v", err)
	}
	return body, resp.StatusCode, nil
}

// runScript 处理外部API响应数据（脚本执行已禁用，直接返回JSON解析结果）
func runScript(inputJSON []byte, scriptContent, scriptType string) (map[string]interface{}, error) {
	scriptContent = strings.TrimSpace(scriptContent)
	if scriptContent == "" {
		var result map[string]interface{}
		if err := json.Unmarshal(inputJSON, &result); err != nil {
			return nil, fmt.Errorf("解析数据失败: %v", err)
		}
		return result, nil
	}

	// 安全：脚本执行功能已禁用，防止命令注入攻击
	// 如需自定义数据转换，请在服务端通过配置JSON映射实现
	log.Printf("[WARN] 外部API脚本执行已禁用，忽略脚本内容（类型: %s），直接返回原始数据", scriptType)
	var result map[string]interface{}
	if err := json.Unmarshal(inputJSON, &result); err != nil {
		return nil, fmt.Errorf("解析数据失败: %v（脚本执行已禁用）", err)
	}
	return result, nil
}

// validateExternalURL 校验外部API的目标URL，防止SSRF攻击
func validateExternalURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("无效URL: %v", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("不允许的协议 %q（仅支持 http/https）", scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("主机名为空")
	}
	// 阻止明显的内部主机名
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "0.0.0.0" {
		return fmt.Errorf("不允许访问本地回环地址")
	}
	// DNS解析后检查IP范围
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("DNS解析失败 %q: %v", host, err)
	}
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
			return fmt.Errorf("目标地址解析到私有/内部IP %s，不允许访问", ip)
		}
	}
	return nil
}

// extractPlaceholders 从 URL 模板中提取 {xxx} 占位符
func extractPlaceholders(tmpl string) []string {
	var result []string
	start := -1
	for i, ch := range tmpl {
		if ch == '{' {
			start = i + 1
		} else if ch == '}' && start >= 0 {
			result = append(result, tmpl[start:i])
			start = -1
		}
	}
	return result
}

// LookupDevice 查询设备硬件信息（兼容旧路由，从 DB 配置加载）
func (h *OpenAPIHandler) LookupDevice(c *gin.Context) {
	sn := strings.TrimSpace(c.Param("sn"))
	if sn == "" {
		util.Error(c, 400, "SN 不能为空")
		return
	}
	var def model.ExternalAPIDef
	if err := model.DB.Where("enabled = ? AND api_template LIKE ?", true, "%{sn}%").First(&def).Error; err != nil {
		util.Error(c, 404, "未找到可用的设备查询接口，请在「第三方 API」管理中配置")
		return
	}
	body, statusCode, err := callExternalAPI(&def, map[string]string{"sn": sn})
	if err != nil {
		util.Error(c, statusCode, err.Error())
		return
	}
	c.Data(statusCode, "application/json; charset=utf-8", body)
}

// SyncDevice 同步设备硬件信息到资产（兼容旧路由）
func (h *OpenAPIHandler) SyncDevice(c *gin.Context) {
	sn := strings.TrimSpace(c.Param("sn"))
	if sn == "" {
		util.Error(c, 400, "SN 不能为空")
		return
	}
	var def model.ExternalAPIDef
	if err := model.DB.Where("enabled = ? AND api_template LIKE ?", true, "%{sn}%").First(&def).Error; err != nil {
		util.Error(c, 404, "未找到可用的设备查询接口，请在「第三方 API」管理中配置")
		return
	}
	body, statusCode, err := callExternalAPI(&def, map[string]string{"sn": sn})
	if err != nil {
		util.Error(c, statusCode, err.Error())
		return
	}
	processed, scriptErr := runScript(body, def.ScriptContent, def.ScriptType)
	if scriptErr != nil {
		util.Error(c, 500, "脚本处理失败: "+scriptErr.Error())
		return
	}
	var asset model.Asset
	if err := model.DB.Where("sn = ? AND deleted_at IS NULL", sn).First(&asset).Error; err != nil {
		util.Error(c, 404, "未找到 SN 对应的资产记录: "+sn)
		return
	}
	oldSpecs := asset.Specifications
	newSpecs := asset.Specifications
	// 支持多种字段名映射：优先精确匹配，回退到常见别名
	type specMapping struct {
		keys  []string // 按优先级尝试的字段名
		field *string
	}
	for _, m := range []specMapping{
		{[]string{"cpu", "CPU", "processor"}, &newSpecs.CPU},
		{[]string{"memory", "ram", "RAM", "mem"}, &newSpecs.Memory},
		{[]string{"storage", "disk", "hard_disk", "hdd", "ssd"}, &newSpecs.Storage},
		{[]string{"gpu", "GPU", "video_card", "graphics"}, &newSpecs.GPU},
		{[]string{"screen", "display", "monitor"}, &newSpecs.Screen},
		{[]string{"other", "extra", "misc"}, &newSpecs.Other},
	} {
		for _, key := range m.keys {
			if v, ok := processed[key]; ok && v != nil {
				*m.field = fmt.Sprintf("%v", v)
				break
			}
		}
	}
	updates := map[string]interface{}{"specifications": newSpecs, "updated_at": time.Now()}
	if v, ok := processed["hostname"]; ok && v != nil {
		if h := strings.TrimSpace(fmt.Sprintf("%v", v)); h != "" {
			updates["name"] = h
		}
	}
	model.DB.Model(&asset).Updates(updates)
	util.Success(c, map[string]interface{}{
		"message":  "设备硬件信息已同步到资产",
		"asset_id": asset.ID, "asset_no": asset.AssetNo, "sn": sn,
		"old_specs": oldSpecs, "new_specs": newSpecs,
		"raw_data": json.RawMessage(body), "processed": processed,
	})
}

// ============================================================
// ---- 第三方 API 管理 Admin CRUD ----
// ============================================================

// ListExternalAPIs 列出所有第三方 API 配置
func (h *AdminHandler) ListExternalAPIs(c *gin.Context) {
	defs, err := model.ListExternalAPIDefs()
	if err != nil {
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}
	util.Success(c, defs)
}

// CreateExternalAPI 创建第三方 API 配置
func (h *AdminHandler) CreateExternalAPI(c *gin.Context) {
	var input model.ExternalAPIDef
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		util.Error(c, 400, "名称不能为空")
		return
	}
	if strings.TrimSpace(input.APITemplate) == "" {
		util.Error(c, 400, "API 地址模板不能为空")
		return
	}
	if err := model.CreateExternalAPIDef(&input); err != nil {
		util.Error(c, 500, "创建失败: "+err.Error())
		return
	}
	util.Success(c, input)
}

// UpdateExternalAPI 更新第三方 API 配置
func (h *AdminHandler) UpdateExternalAPI(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的 ID")
		return
	}
	var input model.ExternalAPIDef
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	updates := map[string]interface{}{
		"name":           strings.TrimSpace(input.Name),
		"description":    strings.TrimSpace(input.Description),
		"api_template":   strings.TrimSpace(input.APITemplate),
		"method":         input.Method,
		"headers":        input.Headers,
		"enabled":        input.Enabled,
		"timeout_sec":    input.TimeoutSec,
		"scope":          input.Scope,
		"script_type":    input.ScriptType,
		"script_content": input.ScriptContent,
		"updated_at":     time.Now(),
	}
	if err := model.UpdateExternalAPIDef(id, updates); err != nil {
		util.Error(c, 500, "更新失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"message": "更新成功"})
}

// DeleteExternalAPI 删除第三方 API 配置
func (h *AdminHandler) DeleteExternalAPI(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Error(c, 400, "无效的 ID")
		return
	}
	if err := model.DeleteExternalAPIDef(id); err != nil {
		util.Error(c, 500, "删除失败: "+err.Error())
		return
	}
	util.Success(c, map[string]interface{}{"message": "删除成功"})
}

// TestExternalAPI 测试第三方 API 调用 + 脚本
func (h *AdminHandler) TestExternalAPI(c *gin.Context) {
	var input struct {
		ID            int64  `json:"id"`
		TestParam     string `json:"test_param"`
		ScriptContent string `json:"script_content"`
		ScriptType    string `json:"script_type"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}

	apiDef, err := model.GetExternalAPIDef(input.ID)
	if err != nil {
		util.Error(c, 404, "接口配置不存在")
		return
	}

	params := map[string]string{}
	if input.TestParam != "" {
		for _, key := range extractPlaceholders(apiDef.APITemplate) {
			params[key] = input.TestParam
		}
	}

	body, statusCode, err := callExternalAPI(apiDef, params)
	if err != nil {
		util.Error(c, statusCode, "外部 API 请求失败: "+err.Error())
		return
	}

	scriptContent := input.ScriptContent
	scriptType := input.ScriptType
	if scriptContent == "" {
		scriptContent = apiDef.ScriptContent
		scriptType = apiDef.ScriptType
	}

	processed, scriptErr := runScript(body, scriptContent, scriptType)
	if scriptErr != nil {
		util.Success(c, map[string]interface{}{
			"success":      false,
			"raw_data":     json.RawMessage(body),
			"script_error": scriptErr.Error(),
		})
		return
	}

	util.Success(c, map[string]interface{}{
		"success":   true,
		"raw_data":  json.RawMessage(body),
		"processed": processed,
	})
}

// ============================================================
// ---- 批量同步端点（供外部系统主动推送） ----
// ============================================================

// SyncDevicesBatch 批量同步设备硬件信息到资产
// POST /open/v1/devices/sync-batch
func (h *OpenAPIHandler) SyncDevicesBatch(c *gin.Context) {
	var input struct {
		Devices []struct {
			SerialNumber string `json:"serial_number"`
			CPU          string `json:"cpu"`
			RAMInfo      string `json:"ram_info"`
			DisksInfo    string `json:"disks_info"`
			GPU          string `json:"gpu"`
			Hostname     string `json:"hostname"`
			OSVersion    string `json:"os_version"`
			IPAddress    string `json:"ip_address"`
			MACEthernet  string `json:"mac_ethernet"`
			MACWifi      string `json:"mac_wifi"`
		} `json:"devices"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		util.Error(c, 400, "请求参数无效: "+err.Error())
		return
	}
	if len(input.Devices) == 0 {
		util.Error(c, 400, "devices 数组不能为空")
		return
	}
	if len(input.Devices) > 1000 {
		util.Error(c, 400, "单次推送不能超过 1000 条设备")
		return
	}

	// 提取 SN 列表
	sns := make([]string, 0, len(input.Devices))
	snSet := make(map[string]bool)
	for _, d := range input.Devices {
		sn := strings.TrimSpace(d.SerialNumber)
		if sn != "" && !snSet[sn] {
			sns = append(sns, sn)
			snSet[sn] = true
		}
	}
	if len(sns) == 0 {
		util.Error(c, 400, "没有有效的序列号")
		return
	}

	// 批量查询 ITAsset（按 SN）
	var assets []model.ITAsset
	model.DB.Unscoped().Where("sn IN ?", sns).Find(&assets)
	assetMap := make(map[string]*model.ITAsset, len(assets))
	for i := range assets {
		assetMap[assets[i].SN] = &assets[i]
	}

	matched := 0
	updated := 0
	for _, d := range input.Devices {
		sn := strings.TrimSpace(d.SerialNumber)
		if sn == "" {
			continue
		}
		asset, ok := assetMap[sn]
		if !ok {
			continue
		}
		matched++

		newSpecs := asset.Specifications

		if strings.TrimSpace(d.CPU) != "" {
			newSpecs.CPU = strings.TrimSpace(d.CPU)
		}
		if strings.TrimSpace(d.RAMInfo) != "" {
			newSpecs.Memory = strings.TrimSpace(d.RAMInfo)
		}
		if strings.TrimSpace(d.DisksInfo) != "" {
			newSpecs.Storage = strings.TrimSpace(d.DisksInfo)
		}
		if strings.TrimSpace(d.GPU) != "" {
			newSpecs.GPU = strings.TrimSpace(d.GPU)
		}

		// 拼接其他信息到 Other
		var otherParts []string
		if d.Hostname != "" {
			otherParts = append(otherParts, "主机名: "+d.Hostname)
		}
		if d.OSVersion != "" {
			otherParts = append(otherParts, "系统: "+d.OSVersion)
		}
		if d.IPAddress != "" {
			otherParts = append(otherParts, "IP: "+d.IPAddress)
		}
		if d.MACEthernet != "" {
			otherParts = append(otherParts, "有线MAC: "+d.MACEthernet)
		}
		if d.MACWifi != "" {
			otherParts = append(otherParts, "无线MAC: "+d.MACWifi)
		}
		if len(otherParts) > 0 {
			newSpecs.Other = strings.Join(otherParts, "; ")
		}

		updates := map[string]interface{}{
			"specifications": newSpecs,
			"updated_at":     time.Now(),
		}
		model.DB.Model(asset).Updates(updates)
		updated++
	}

	util.Success(c, map[string]interface{}{
		"message":        "批量同步完成",
		"total_received": len(input.Devices),
		"matched":        matched,
		"updated":        updated,
	})
}
