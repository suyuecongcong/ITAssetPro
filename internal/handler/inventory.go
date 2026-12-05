package handler

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// InventoryHandler 员工盘点任务相关接口
// 负责：
//   - 列出当前用户的盘点任务
//   - 获取单个盘点任务详情（含资产信息）
//   - 提交盘点结果（完成任务 + 记录差异）
//   - 标记任务为已检查（可附带备注）
//
// 注意：盘点任务仅对责任人可见，管理员可通过 admin 接口查看。
//
// 后续可扩展的功能：
//   - 扫码跳转链接校验（结合 assetNo / 任务ID）
//   - 上传照片或定位信息
//   - 批量提交
//
// 本 Handler 仅负责 API 层，核心逻辑在 service/inventory_task.go。
type InventoryHandler struct{}

func NewInventoryHandler() *InventoryHandler {
	return &InventoryHandler{}
}

// InventoryTaskListResponse 员工盘点任务列表响应
// 包含任务基本信息以及资产与计划上下文
type InventoryTaskListResponse struct {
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
	Status        string     `json:"status"`
	DueDate       time.Time  `json:"due_date"`
	CheckedAt     *time.Time `json:"checked_at"`
	Remark        string     `json:"remark"`
}

// GetMyInventoryTasks 列出当前用户的盘点任务
// 支持 status 过滤（pending/completed/expired/all）
func (h *InventoryHandler) GetMyInventoryTasks(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)
	status := c.DefaultQuery("status", "pending")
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

	tasks, total, err := service.ListInventoryTasksForUser(c.Request.Context(), userID, roles, status, page, pageSize)
	if err != nil {
		util.InternalError(c, "获取盘点任务失败: "+err.Error())
		return
	}

	resp := make([]InventoryTaskListResponse, 0, len(tasks))
	for _, task := range tasks {
		resp = append(resp, InventoryTaskListResponse{
			ID:            task.ID,
			PlanID:        task.PlanID,
			PlanName:      task.PlanName,
			PlanDueDate:   task.PlanDueDate,
			AssetID:       task.AssetID,
			AssetNo:       task.AssetNo,
			AssetName:     task.AssetName,
			AssetModel:    task.AssetModel,
			AssetBrand:    task.AssetBrand,
			AssetSN:       task.AssetSN,
			AssetCategory: task.AssetCategory,
			Status:        task.Status,
			DueDate:       task.DueDate,
			CheckedAt:     task.CheckedAt,
			Remark:        task.Remark,
		})
	}

	util.SuccessPage(c, resp, total, page, pageSize)
}

// GetInventoryTaskDetail 返回某个盘点任务的详细信息
func (h *InventoryHandler) GetInventoryTaskDetail(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的任务ID")
		return
	}

	userID := middleware.GetCurrentUserID(c)
	task, err := service.GetInventoryTaskDetail(c.Request.Context(), userID, taskID)
	if err != nil {
		respondInventoryError(c, err, "获取任务详情失败")
		return
	}

	util.Success(c, task)
}

// CompleteInventoryTask 员工提交盘点结果（multipart/form-data 形式）
// 字段：result, message, remark (文本) + photo_label, photo_serial, photo_overview (文件)
func (h *InventoryHandler) CompleteInventoryTask(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的任务ID")
		return
	}

	result := strings.TrimSpace(c.PostForm("result"))
	message := strings.TrimSpace(c.PostForm("message"))
	remark := strings.TrimSpace(c.PostForm("remark"))
	if result == "" {
		util.BadRequest(c, "参数错误: result 为必填")
		return
	}

	maxSize := service.InventoryUploadMaxSize()
	label, err := readInventoryPhotoPart(c, "photo_label", maxSize)
	if err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}
	serial, err := readInventoryPhotoPart(c, "photo_serial", maxSize)
	if err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}
	overview, err := readInventoryPhotoPart(c, "photo_overview", maxSize)
	if err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}

	userID := middleware.GetCurrentUserID(c)
	clientIP := c.ClientIP()
	if err := service.CompleteInventoryTask(c.Request.Context(), userID, taskID, result, message, remark, clientIP, service.InventoryPhotoFiles{
		Label:    label,
		Serial:   serial,
		Overview: overview,
	}); err != nil {
		respondInventoryError(c, err, "提交盘点结果失败")
		return
	}

	util.Success(c, gin.H{"task_id": taskID})
}

// readInventoryPhotoPart 从 multipart 表单读取一张照片为字节，按声明大小早拒超大文件。
func readInventoryPhotoPart(c *gin.Context, field string, maxSize int64) (service.InventoryPhotoFile, error) {
	fh, err := c.FormFile(field)
	if err != nil {
		return service.InventoryPhotoFile{}, fmt.Errorf("%w: missing %s photo", model.ErrInvalidArgument, field)
	}
	if maxSize > 0 && fh.Size > maxSize {
		return service.InventoryPhotoFile{}, fmt.Errorf("%w: photo too large", model.ErrInvalidArgument)
	}

	f, err := fh.Open()
	if err != nil {
		return service.InventoryPhotoFile{}, err
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return service.InventoryPhotoFile{}, err
	}
	return service.InventoryPhotoFile{Data: data}, nil
}

// ConfirmInventoryTask 仅提交备注（不带记录），用于"已盘点"但无差异
func (h *InventoryHandler) ConfirmInventoryTask(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的任务ID")
		return
	}

	req := struct {
		Remark string `json:"remark"`
	}{}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	userID := middleware.GetCurrentUserID(c)
	clientIP := c.ClientIP()
	if err := service.ConfirmInventoryTask(c.Request.Context(), userID, taskID, req.Remark, clientIP); err != nil {
		respondInventoryError(c, err, "更新盘点任务失败")
		return
	}

	util.Success(c, gin.H{"task_id": taskID})
}

// InventoryTaskQRCodeResponse 用于生成任务二维码链接（员工扫码）
type InventoryTaskQRCodeResponse struct {
	TaskID  int64  `json:"task_id"`
	AssetID int64  `json:"asset_id"`
	URL     string `json:"url"`
	Base64  string `json:"base64"`
}

// GetInventoryTaskQRCode 生成任务二维码，用于打印粘贴
func (h *InventoryHandler) GetInventoryTaskQRCode(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的任务ID")
		return
	}

	task, err := service.GetInventoryTaskBasic(c.Request.Context(), taskID)
	if err != nil {
		respondInventoryError(c, err, "获取任务失败")
		return
	}

	qrResp, err := buildInventoryTaskQRCode(task.ID, task.AssetID)
	if err != nil {
		util.InternalError(c, err.Error())
		return
	}

	util.Success(c, qrResp)
}

// GetMyInventoryTaskQRCode 员工自助获取自身盘点任务二维码
func (h *InventoryHandler) GetMyInventoryTaskQRCode(c *gin.Context) {
	taskID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的任务ID")
		return
	}
	userID := middleware.GetCurrentUserID(c)
	detail, err := service.GetInventoryTaskDetail(c.Request.Context(), userID, taskID)
	if err != nil {
		respondInventoryError(c, err, "获取任务失败")
		return
	}

	qrResp, err := buildInventoryTaskQRCode(taskID, detail.Task.AssetID)
	if err != nil {
		util.InternalError(c, err.Error())
		return
	}
	util.Success(c, qrResp)
}

func buildInventoryTaskQRCode(taskID, assetID int64) (*InventoryTaskQRCodeResponse, error) {
	baseURL := service.GetPublicBaseURL()
	if baseURL == "" {
		return nil, fmt.Errorf("系统未配置 BASE_URL，无法生成二维码")
	}

	qrURL := fmt.Sprintf("%s/inventory/tasks/%d?asset=%d", baseURL, taskID, assetID)
	qrImg, err := util.GenerateQRCodeBase64(qrURL, 256)
	if err != nil {
		return nil, fmt.Errorf("生成二维码失败: %s", err.Error())
	}

	return &InventoryTaskQRCodeResponse{
		TaskID:  taskID,
		AssetID: assetID,
		URL:     qrURL,
		Base64:  qrImg,
	}, nil
}

func respondInventoryError(c *gin.Context, err error, fallbackMsg string) {
	if err == nil {
		util.InternalError(c, fallbackMsg)
		return
	}
	if errors.Is(err, model.ErrInvalidArgument) {
		util.BadRequest(c, strings.TrimSpace(err.Error()))
		return
	}
	if errors.Is(err, model.ErrNotFound) {
		util.NotFound(c, strings.TrimSpace(err.Error()))
		return
	}
	if errors.Is(err, model.ErrForbidden) {
		util.Forbidden(c, strings.TrimSpace(err.Error()))
		return
	}
	util.InternalError(c, fmt.Sprintf("%s: %s", fallbackMsg, err.Error()))
}

// GetInventoryRecordPhoto 返回盘点记录照片（资产标签/序列号/总体）
func (h *InventoryHandler) GetInventoryRecordPhoto(c *gin.Context) {
	recordID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || recordID <= 0 {
		util.BadRequest(c, "无效的记录ID")
		return
	}
	kind := strings.TrimSpace(c.Param("kind"))
	userID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)

	photoPath, err := service.GetInventoryRecordPhotoPath(c.Request.Context(), recordID, kind, userID, roles)
	if err != nil {
		respondInventoryError(c, err, "获取盘点照片失败")
		return
	}
	c.File(photoPath)
}

// CheckInventoryTaskByAsset 校验当前用户对扫描资产是否有待办盘点任务
// Query 参数：
//   - identifier: 资产编号或 ID（可选）
//   - asset_no: 资产编号（可选，若 identifier 为空则使用该字段）
func (h *InventoryHandler) CheckInventoryTaskByAsset(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)
	if userID == 0 {
		util.Forbidden(c, "未登录")
		return
	}

	identifier := strings.TrimSpace(c.Query("identifier"))
	if identifier == "" {
		identifier = strings.TrimSpace(c.Query("asset_no"))
	}
	if identifier == "" {
		util.BadRequest(c, "缺少资产编号")
		return
	}

	asset, err := findAssetForInventoryCheck(identifier)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			util.NotFound(c, "资产不存在")
			return
		}
		util.InternalError(c, err.Error())
		return
	}

	// 仅盘点协作角色（管理员/资产管理员/IT工程师）或资产现任责任人可查看完整资产元数据，
	// 其它用户只返回其自身是否有待办盘点任务（避免越权暴露责任人/位置/部门信息）。
	// 详见 canCallerViewInventoryAssetMetadata — 单元测试见 inventory_test.go。
	canViewAssetMetadata := canCallerViewInventoryAssetMetadata(roles, userID, asset.ResponsibleUserID)

	resp := gin.H{
		"owned": false,
	}
	if canViewAssetMetadata {
		resp["asset"] = gin.H{
			"id":                        asset.ID,
			"asset_no":                  asset.AssetNo,
			"name":                      asset.Name,
			"location":                  asset.Location,
			"responsible_user_id":       asset.ResponsibleUserID,
			"responsible_user_name":     getUserName(asset.ResponsibleUser),
			"responsible_department_id": asset.ResponsibleDepartmentID,
		}
		if asset.ResponsibleDepartment != nil {
			if assetResponse, ok := resp["asset"].(gin.H); ok {
				assetResponse["responsible_department_name"] = asset.ResponsibleDepartment.Name
			}
		}
	} else {
		resp["asset_no"] = asset.AssetNo
	}

	task, err := service.FindPendingInventoryTaskForUserAsset(c.Request.Context(), userID, asset.ID)
	if err != nil {
		if !errors.Is(err, model.ErrNotFound) {
			util.InternalError(c, err.Error())
			return
		}
		resp["owned"] = false
		util.Success(c, resp)
		return
	}

	resp["owned"] = true
	if canViewAssetMetadata {
		resp["task"] = task
	}
	util.Success(c, resp)
}

func getUserName(u *model.User) string {
	if u == nil {
		return ""
	}
	if strings.TrimSpace(u.RealName) != "" {
		return u.RealName
	}
	if strings.TrimSpace(u.Username) != "" {
		return u.Username
	}
	return ""
}

// IDOR fix guard. Computes whether the calling user is allowed to see the
// full asset metadata block (id, asset_no, name, location, responsible_*)
// when querying /api/inventory/check-by-asset, or whether they should
// receive only the minimal {owned, asset_no} envelope.
//
// Returns true for admins / asset admins / IT engineers (the inventory
// collaboration roles) and for the asset's current responsible user.
// Returns false for any other authenticated caller (regular employees,
// delegates without role, etc.).
func canCallerViewInventoryAssetMetadata(roles []string, callerUserID int64, assetResponsibleUserID *int64) bool {
	for _, role := range roles {
		switch role {
		case model.RoleAdmin, model.RoleAssetAdmin, model.RoleITEngineer:
			return true
		}
	}
	if assetResponsibleUserID != nil && *assetResponsibleUserID == callerUserID {
		return true
	}
	return false
}

func findAssetForInventoryCheck(identifier string) (*model.ITAsset, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, model.ErrInvalidArgument
	}

	db := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment")
	var asset model.ITAsset
	if err := db.Where("asset_no = ?", identifier).First(&asset).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if id, convErr := strconv.ParseInt(identifier, 10, 64); convErr == nil {
				if operationErr := db.Where("id = ?", id).First(&asset).Error; operationErr != nil {
					if errors.Is(operationErr, gorm.ErrRecordNotFound) {
						return nil, model.ErrNotFound
					}
					return nil, operationErr
				}
				return &asset, nil
			}
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return &asset, nil
}
