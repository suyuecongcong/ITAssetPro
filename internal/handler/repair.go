package handler

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// RepairHandler 维修处理器
type RepairHandler struct{}

// NewRepairHandler 创建维修处理器
func NewRepairHandler() *RepairHandler {
	return &RepairHandler{}
}

// Create 兼容旧路由别名，调用 CreateRepair
func (h *RepairHandler) Create(c *gin.Context) {
	h.CreateRepair(c)
}

// Get 获取单条维修/扩容申请详情
func (h *RepairHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var repair model.ITRepairOrder
	if err := model.DB.
		Preload("Asset").
		Preload("Asset.ResponsibleUser").
		Preload("Asset.PendingUser").
		Preload("Applicant").
		Preload("Handler").
		First(&repair, id).Error; err != nil {
		util.NotFound(c, "维修申请不存在")
		return
	}
	util.Success(c, repair)
}

// List 维修列表API
func (h *RepairHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.Query("status")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.ITRepairOrder{})

	if status != "" {
		query = query.Where("status = ?", status)
	}

	var total int64
	query.Count(&total)

	var repairs []model.ITRepairOrder
	repairQuery := model.DB.
		Preload("Asset").
		Preload("Asset.ResponsibleUser").
		Preload("Asset.PendingUser").
		Preload("Applicant").
		Preload("Handler")
	if status != "" {
		repairQuery = repairQuery.Where("status = ?", status)
	}
	repairQuery.Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&repairs)

	// 将ID转换为字符串，避免JavaScript大整数精度丢失
	type RepairWithStringID struct {
		model.ITRepairOrder
		IDStr string `json:"id_str"`
	}
	response := make([]RepairWithStringID, len(repairs))
	for i, r := range repairs {
		response[i] = RepairWithStringID{
			ITRepairOrder: r,
			IDStr:         strconv.FormatInt(r.ID, 10),
		}
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// CreateRepairRequest 创建维修/扩容申请请求
type CreateRepairRequest struct {
	AssetID          string `json:"asset_id" binding:"required"`
	FaultDescription string `json:"fault_description" binding:"required"`
	RequestCategory  string `json:"request_category"`
	DepartmentID     *int64 `json:"department_id"`
}

// CreateRepair 创建维修/扩容申请
func (h *RepairHandler) CreateRepair(c *gin.Context) {
	var req CreateRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	userID := middleware.GetCurrentUserID(c)

	// 解析资产ID
	assetID, err := strconv.ParseInt(req.AssetID, 10, 64)
	if err != nil {
		util.BadRequest(c, "资产ID格式错误")
		return
	}

	// 检查资产是否存在
	var asset model.ITAsset
	if operationErr := model.DB.First(&asset, assetID).Error; operationErr != nil {
		util.NotFound(c, "资产不存在")
		return
	}

	// 普通员工只能对自己名下的资产提交申请
	if middleware.HasRole(c, model.RoleEmployee) {
		if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != userID {
			util.Forbidden(c, "只能对自己名下的资产提交维修/扩容申请")
			return
		}
	}

	// 检查是否已有进行中的维修/扩容流程（以工作流状态为准，避免工单与流程状态不一致）
	var existingCount int64
	model.DB.Model(&model.WorkflowInstance{}).
		Where("business_type = ? AND status = ? AND business_id = ?",
			model.BusinessTypeRepair, model.WorkflowStatusPending, assetID).
		Count(&existingCount)
	if existingCount > 0 {
		util.BadRequest(c, "该资产已有待处理的维修/扩容申请")
		return
	}
	if operationErr := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeRepair); operationErr != nil {
		util.BadRequest(c, operationErr.Error())
		return
	}

	// 确定请求类别
	requestCategory := model.ITRepairCategoryRepair
	if req.RequestCategory == model.ITRepairCategoryUpgrade {
		requestCategory = model.ITRepairCategoryUpgrade
	}

	repair := model.ITRepairOrder{
		ID:               util.GenerateID(),
		OrderNo:          fmt.Sprintf("WX-REP-%d", util.GenerateID()),
		AssetID:          assetID,
		ApplicantID:      userID,
		FaultDescription: req.FaultDescription,
		RepairType:       model.ITRepairTypeManual,
		RequestCategory:  requestCategory,
		Status:           model.ITOrderStatusPending,
	}

	if operationErr := model.DB.Create(&repair).Error; operationErr != nil {
		util.InternalError(c, "创建申请失败: "+operationErr.Error())
		return
	}

	flowReason := "申请维修"
	if requestCategory == model.ITRepairCategoryUpgrade {
		flowReason = "申请扩容"
	}
	flow := model.ITAssetFlow{
		ID:         util.GenerateID(),
		AssetID:    assetID,
		FlowType:   model.ITFlowTypeRepair,
		OperatorID: userID,
		Reason:     flowReason,
		Remark:     strings.TrimSpace(req.FaultDescription),
	}
	model.DB.Create(&flow)

	// 创建维修/扩容工作流实例，进入工作流待办
	workflowID, err := model.GenerateWorkflowID(model.DB)
	if err != nil {
		util.InternalError(c, "生成流程编号失败: "+err.Error())
		return
	}
	workflowDeptID := int64(0)
	// 1. 优先使用用户明确选择的部门
	if req.DepartmentID != nil && *req.DepartmentID > 0 {
		userDeptIDs, _ := model.GetUserAllDepartmentIDs(userID)
		for _, dID := range userDeptIDs {
			if dID == *req.DepartmentID {
				workflowDeptID = *req.DepartmentID
				break
			}
		}
	}
	// 2. 未选择：回退到资产的责任部门
	if workflowDeptID == 0 && asset.ResponsibleDepartmentID != nil {
		workflowDeptID = *asset.ResponsibleDepartmentID
	}
	// 3. 最终兜底：回退到用户主部门
	if workflowDeptID == 0 {
		if id, err := model.GetUserDepartmentID(userID); err == nil && id > 0 {
			workflowDeptID = id
		}
	}
	workflow := model.WorkflowInstance{
		ID:           workflowID,
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeRepair,
		BusinessID:   asset.ID,
		CurrentStep:  1,
		TotalSteps:   2,
		Status:       model.WorkflowStatusPending,
		InitiatorID:  userID,
		FormData: model.FormData{
			// 使用字符串避免 JSON 反序列化为 float64 导致雪花 ID 精度丢失
			"repair_id":         fmt.Sprintf("%d", repair.ID),
			"asset_id":          fmt.Sprintf("%d", asset.ID),
			"department_id":     fmt.Sprintf("%d", workflowDeptID),
			"asset_no":          asset.AssetNo,
			"asset_name":        asset.Name,
			"request_category":  requestCategory,
			"fault_description": strings.TrimSpace(req.FaultDescription),
		},
	}
	if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
		util.BadRequest(c, err.Error())
		return
	}
	if err := model.DB.Create(&workflow).Error; err != nil {
		util.InternalError(c, "创建维修流程失败: "+err.Error())
		return
	}
	// 提交步骤记录
	now := time.Now()
	step := model.WorkflowStep{
		ID:         util.GenerateID(),
		InstanceID: workflow.ID,
		StepNo:     1,
		Role:       model.RoleEmployee,
		HandlerID:  &userID,
		Action:     model.StepActionApprove,
		Comment:    "提交申请",
		HandledAt:  &now,
		FormData: model.FormData{
			"fault_description": strings.TrimSpace(req.FaultDescription),
		},
	}
	model.DB.Create(&step)
	// 推进到下一步，严格按流程模板
	model.SetWorkflowCurrentStep(&workflow, 2)
	model.DB.Save(&workflow)

	// 记录操作日志
	opType := model.OpTypeRepairCreate
	if requestCategory == model.ITRepairCategoryUpgrade {
		opType = model.OpTypeUpgradeCreate
	}
	var applicant model.User
	model.DB.Select("id", "username", "real_name").First(&applicant, userID)
	applicantName := strings.TrimSpace(applicant.RealName)
	if applicantName == "" {
		applicantName = strings.TrimSpace(applicant.Username)
	}
	if applicantName == "" {
		applicantName = strconv.FormatInt(userID, 10)
	}

	LogOperationWithDetail(
		c,
		opType,
		"workflow",
		workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("提交%s申请（流程#%s）：资产%s（%s），申请人：%s，描述：%s", repair.GetRequestCategoryName(), workflow.DisplayNo(), asset.AssetNo, asset.Name, applicantName, strings.TrimSpace(req.FaultDescription)),
		gin.H{
			"workflow_id":       workflow.ID,
			"repair_id":         repair.ID,
			"request_category":  requestCategory,
			"asset_id":          asset.ID,
			"asset_no":          asset.AssetNo,
			"asset_name":        asset.Name,
			"applicant_id":      userID,
			"applicant":         gin.H{"id": applicant.ID, "username": applicant.Username, "real_name": applicant.RealName},
			"fault_description": strings.TrimSpace(req.FaultDescription),
			"status":            repair.Status,
		},
	)

	// 通知资产管理专员和IT工程师（只使用NotifyRepairRequestCreated，避免重复通知）
	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyRepairRequestCreated(context.Background(), repair.ID, workflow.ID)
		}
	})

	categoryName := "维修"
	if requestCategory == model.ITRepairCategoryUpgrade {
		categoryName = "扩容"
	}
	util.SuccessWithMessage(c, categoryName+"申请已提交", repair)
}

// HandleRepairRequest 处理维修请求
type HandleRepairRequest struct {
	Action       string `json:"action" binding:"required"` // accept/reject/complete
	HandleResult string `json:"handle_result"`
	RejectReason string `json:"reject_reason"` // no_need/no_value
	// 扩容/维修完成时更新的资产规格
	UpdateCPU         string   `json:"update_cpu"`
	UpdateMemory      string   `json:"update_memory"`
	UpdateStorage     string   `json:"update_storage"`
	UpdateMemoryList  []string `json:"update_memory_list"`
	UpdateStorageList []string `json:"update_storage_list"`
	UpdateGPU         string   `json:"update_gpu"`
	UpdateOther       string   `json:"update_other"`
}

// Handle 处理维修申请
func (h *RepairHandler) Handle(c *gin.Context) {
	if !hasRepairHandlePermission(c) {
		util.Forbidden(c, "无权限处理维修申请")
		return
	}
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)

	var repair model.ITRepairOrder
	if err := model.DB.First(&repair, id).Error; err != nil {
		util.NotFound(c, "维修申请不存在")
		return
	}

	var req HandleRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	now := time.Now()

	switch req.Action {
	case "accept":
		if repair.Status != model.ITOrderStatusPending {
			util.BadRequest(c, "只能接受待处理的维修申请")
			return
		}
		repair.Status = model.ITOrderStatusApproved
		repair.HandlerID = &userID
		repair.HandledAt = &now

		// 更新资产状态为维修中
		model.DB.Model(&model.ITAsset{}).Where("id = ?", repair.AssetID).Update("status", model.ITAssetStatusMaintenance)

		flowReason := "接受维修"
		if repair.RequestCategory == model.ITRepairCategoryUpgrade {
			flowReason = "接受扩容"
		}
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    repair.AssetID,
			FlowType:   model.ITFlowTypeRepair,
			OperatorID: userID,
			Reason:     flowReason,
		}
		model.DB.Create(&flow)

		var handler model.User
		model.DB.Select("id", "username", "real_name").First(&handler, userID)
		handlerName := strings.TrimSpace(handler.RealName)
		if handlerName == "" {
			handlerName = strings.TrimSpace(handler.Username)
		}
		if handlerName == "" {
			handlerName = strconv.FormatInt(userID, 10)
		}

		var asset model.ITAsset
		model.DB.Select("id", "asset_no", "name").First(&asset, repair.AssetID)
		opType := model.OpTypeRepairHandle
		if repair.RequestCategory == model.ITRepairCategoryUpgrade {
			opType = model.OpTypeUpgradeHandle
		}
		LogOperationWithDetail(
			c,
			opType,
			"repair",
			repair.ID,
			asset.AssetNo,
			fmt.Sprintf("受理%s申请：资产%s（%s），处理人：%s", repair.GetRequestCategoryName(), asset.AssetNo, asset.Name, handlerName),
			gin.H{
				"repair_id":        repair.ID,
				"request_category": repair.RequestCategory,
				"action":           "accept",
				"asset_id":         asset.ID,
				"asset_no":         asset.AssetNo,
				"asset_name":       asset.Name,
				"handler_id":       userID,
				"handler":          gin.H{"id": handler.ID, "username": handler.Username, "real_name": handler.RealName},
				"status":           repair.Status,
			},
		)

	case "reject":
		if repair.Status != model.ITOrderStatusPending {
			util.BadRequest(c, "只能拒绝待处理的维修申请")
			return
		}
		repair.Status = model.ITOrderStatusRejected
		repair.HandlerID = &userID
		repair.HandleResult = req.HandleResult
		repair.RejectReason = req.RejectReason
		repair.HandledAt = &now

		flowReason := "拒绝维修"
		if repair.RequestCategory == model.ITRepairCategoryUpgrade {
			flowReason = "拒绝扩容"
		}
		flowRemark := strings.TrimSpace(req.HandleResult)
		if strings.TrimSpace(req.RejectReason) != "" {
			if flowRemark != "" {
				flowRemark = strings.TrimSpace(req.RejectReason) + "；" + flowRemark
			} else {
				flowRemark = strings.TrimSpace(req.RejectReason)
			}
		}
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    repair.AssetID,
			FlowType:   model.ITFlowTypeRepair,
			OperatorID: userID,
			Reason:     flowReason,
			Remark:     flowRemark,
		}
		model.DB.Create(&flow)

		var handler model.User
		model.DB.Select("id", "username", "real_name").First(&handler, userID)
		handlerName := strings.TrimSpace(handler.RealName)
		if handlerName == "" {
			handlerName = strings.TrimSpace(handler.Username)
		}
		if handlerName == "" {
			handlerName = strconv.FormatInt(userID, 10)
		}

		var asset model.ITAsset
		model.DB.Select("id", "asset_no", "name").First(&asset, repair.AssetID)
		opType := model.OpTypeRepairHandle
		if repair.RequestCategory == model.ITRepairCategoryUpgrade {
			opType = model.OpTypeUpgradeHandle
		}
		LogOperationWithDetail(
			c,
			opType,
			"repair",
			repair.ID,
			asset.AssetNo,
			fmt.Sprintf("拒绝%s申请：资产%s（%s），处理人：%s，原因：%s，备注：%s", repair.GetRequestCategoryName(), asset.AssetNo, asset.Name, handlerName, strings.TrimSpace(req.RejectReason), strings.TrimSpace(req.HandleResult)),
			gin.H{
				"repair_id":        repair.ID,
				"request_category": repair.RequestCategory,
				"action":           "reject",
				"asset_id":         asset.ID,
				"asset_no":         asset.AssetNo,
				"asset_name":       asset.Name,
				"handler_id":       userID,
				"handler":          gin.H{"id": handler.ID, "username": handler.Username, "real_name": handler.RealName},
				"reject_reason":    req.RejectReason,
				"handle_result":    strings.TrimSpace(req.HandleResult),
				"status":           repair.Status,
			},
		)

	case "complete":
		if repair.Status != model.ITOrderStatusApproved {
			util.BadRequest(c, "只能完成已接受的维修申请")
			return
		}
		repair.Status = model.ITOrderStatusCompleted
		repair.HandledAt = &now

		// 保存更新的规格信息到维修记录
		repair.UpdateCPU = req.UpdateCPU
		memoryStr := req.UpdateMemory
		storageStr := req.UpdateStorage
		if len(req.UpdateMemoryList) > 0 {
			memoryStr = strings.Join(req.UpdateMemoryList, "+")
		}
		if len(req.UpdateStorageList) > 0 {
			storageStr = strings.Join(req.UpdateStorageList, "+")
		}
		repair.UpdateMemory = memoryStr
		repair.UpdateStorage = storageStr
		repair.UpdateGPU = req.UpdateGPU
		repair.UpdateOther = req.UpdateOther

		// 获取资产信息
		var asset model.ITAsset
		if err := model.DB.First(&asset, repair.AssetID).Error; err != nil {
			util.InternalError(c, "获取资产信息失败")
			return
		}

		// 更新资产状态为在用
		model.DB.Model(&model.ITAsset{}).Where("id = ?", repair.AssetID).Update("status", model.ITAssetStatusInUse)

		// 如果有规格更新，同步更新资产信息
		specs := asset.Specifications
		specUpdated := false
		if req.UpdateCPU != "" {
			specs.CPU = req.UpdateCPU
			specUpdated = true
		}
		if memoryStr != "" {
			specs.Memory = memoryStr
			specUpdated = true
		}
		if storageStr != "" {
			specs.Storage = storageStr
			specUpdated = true
		}
		if req.UpdateGPU != "" {
			specs.GPU = req.UpdateGPU
			specUpdated = true
		}
		if req.UpdateOther != "" {
			specs.Other = req.UpdateOther
			specUpdated = true
		}
		if specUpdated {
			model.DB.Model(&asset).Update("specifications", specs)
		}

		// 构建流转记录的备注信息，并在未填写时回填处理结果
		categoryName := repair.GetRequestCategoryName()
		flowReason := "完成" + categoryName
		handleResult := strings.TrimSpace(req.HandleResult)
		flowRemark := handleResult
		if specUpdated {
			specInfo := []string{}
			if req.UpdateCPU != "" {
				specInfo = append(specInfo, "CPU: "+req.UpdateCPU)
			}
			if req.UpdateMemory != "" {
				specInfo = append(specInfo, "内存: "+req.UpdateMemory)
			}
			if req.UpdateStorage != "" {
				specInfo = append(specInfo, "存储: "+req.UpdateStorage)
			}
			if req.UpdateGPU != "" {
				specInfo = append(specInfo, "GPU: "+req.UpdateGPU)
			}
			if req.UpdateOther != "" {
				specInfo = append(specInfo, "其他: "+req.UpdateOther)
			}
			if len(specInfo) > 0 {
				specStr := "更新规格: " + strings.Join(specInfo, ", ")
				if flowRemark != "" {
					flowRemark += "；" + specStr
				} else {
					flowRemark = specStr
				}
				if handleResult == "" {
					handleResult = specStr
				}
			}
		}

		// 如果未填写处理结果，且有规格更新，回填到处理结果字段
		if handleResult != "" {
			repair.HandleResult = handleResult
		} else {
			repair.HandleResult = req.HandleResult
		}

		// 记录流转
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    repair.AssetID,
			FlowType:   model.ITFlowTypeRepair,
			OperatorID: userID,
			Reason:     flowReason,
			Remark:     flowRemark,
		}
		model.DB.Create(&flow)

		// 记录操作日志
		opType := model.OpTypeRepairHandle
		if repair.RequestCategory == model.ITRepairCategoryUpgrade {
			opType = model.OpTypeUpgradeHandle
		}
		var handler model.User
		model.DB.Select("id", "username", "real_name").First(&handler, userID)
		handlerName := strings.TrimSpace(handler.RealName)
		if handlerName == "" {
			handlerName = strings.TrimSpace(handler.Username)
		}
		if handlerName == "" {
			handlerName = strconv.FormatInt(userID, 10)
		}
		LogOperationWithDetail(
			c,
			opType,
			"asset",
			asset.ID,
			asset.AssetNo,
			fmt.Sprintf("完成%s：资产%s（%s），处理人：%s，结果：%s", repair.GetRequestCategoryName(), asset.AssetNo, asset.Name, handlerName, strings.TrimSpace(req.HandleResult)),
			gin.H{
				"repair_id":        repair.ID,
				"request_category": repair.RequestCategory,
				"action":           "complete",
				"asset_id":         asset.ID,
				"asset_no":         asset.AssetNo,
				"asset_name":       asset.Name,
				"handler_id":       userID,
				"handler":          gin.H{"id": handler.ID, "username": handler.Username, "real_name": handler.RealName},
				"handle_result":    strings.TrimSpace(req.HandleResult),
				"spec_updated":     specUpdated,
				"updated_specs": gin.H{
					"cpu":     strings.TrimSpace(req.UpdateCPU),
					"memory":  strings.TrimSpace(req.UpdateMemory),
					"storage": strings.TrimSpace(req.UpdateStorage),
					"gpu":     strings.TrimSpace(req.UpdateGPU),
					"other":   strings.TrimSpace(req.UpdateOther),
				},
				"flow_reason": flowReason,
				"flow_remark": flowRemark,
				"status":      repair.Status,
			},
		)

	default:
		util.BadRequest(c, "无效的操作")
		return
	}

	if err := model.DB.Save(&repair).Error; err != nil {
		util.InternalError(c, "处理维修申请失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "处理成功", repair)
}

// GetMyRepairs 获取我的维修申请
func (h *RepairHandler) GetMyRepairs(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)

	var repairs []model.ITRepairOrder
	model.DB.Where("applicant_id = ?", userID).
		Preload("Asset").Preload("Handler").
		Order("created_at DESC").Find(&repairs)

	util.Success(c, repairs)
}

// GetMyAssets 获取我名下的资产（用于选择维修资产）
func (h *RepairHandler) GetMyAssets(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)

	statusParam := strings.TrimSpace(c.Query("status"))
	statuses := []string{model.ITAssetStatusInUse, model.ITAssetStatusIdle}
	if statusParam != "" {
		statuses = strings.Split(statusParam, ",")
	}

	var assets []model.ITAsset
	model.DB.Where("responsible_user_id = ? AND status IN ?", userID, statuses).Find(&assets)

	// 将ID转换为字符串，避免JavaScript大整数精度丢失
	type AssetWithStringID struct {
		model.ITAsset
		IDStr string `json:"id_str"`
	}
	response := make([]AssetWithStringID, len(assets))
	for i, a := range assets {
		response[i] = AssetWithStringID{
			ITAsset: a,
			IDStr:   strconv.FormatInt(a.ID, 10),
		}
	}

	util.Success(c, response)
}
