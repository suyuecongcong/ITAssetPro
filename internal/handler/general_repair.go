package handler

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GeneralRepairHandler struct{}

func NewGeneralRepairHandler() *GeneralRepairHandler {
	return &GeneralRepairHandler{}
}

type CreateGeneralRepairRequest struct {
	ItemID           util.FlexInt64 `json:"item_id" binding:"required"`
	FaultDescription string         `json:"fault_description"`
	RequestCategory  string         `json:"request_category"`
	Remark           string         `json:"remark"`
}

type HandleGeneralRepairRequest struct {
	Status       string `json:"status" binding:"required"`
	HandleResult string `json:"handle_result"`
	RejectReason string `json:"reject_reason"`
}

// List 维修单列表
func (h *GeneralRepairHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := strings.TrimSpace(c.Query("status"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}

	query := model.DB.Model(&model.GeneralRepairOrder{}).
		Preload("Item").Preload("Applicant").Preload("Handler")

	if status != "" {
		query = query.Where("general_repair_orders.status = ?", status)
	}

	var total int64
	query.Count(&total)

	var orders []model.GeneralRepairOrder
	query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&orders)

	util.SuccessPage(c, orders, total, page, pageSize)
}

// Create 创建维修申请
func (h *GeneralRepairHandler) Create(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var req CreateGeneralRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	itemID := req.ItemID.Int64()
	if itemID <= 0 {
		util.BadRequest(c, "请选择物品")
		return
	}

	var item model.GeneralItem
	if err := model.DB.First(&item, itemID).Error; err != nil {
		util.NotFound(c, "物品不存在")
		return
	}

	order := model.GeneralRepairOrder{
		ID:               util.GenerateID(),
		ItemID:           itemID,
		ApplicantID:      userID,
		RequestCategory:  strings.TrimSpace(req.RequestCategory),
		FaultDescription: strings.TrimSpace(req.FaultDescription),
		Status:           model.GeneralRepairStatusPending,
		Remark:           strings.TrimSpace(req.Remark),
	}

	if err := model.DB.Create(&order).Error; err != nil {
		util.InternalError(c, "创建维修申请失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "维修申请已提交", order)
}

// Handle 处理维修单（批准/拒绝/完成）
func (h *GeneralRepairHandler) Handle(c *gin.Context) {
	id := c.Param("id")
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var order model.GeneralRepairOrder
	if err := model.DB.First(&order, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "维修单不存在")
			return
		}
		util.InternalError(c, "查询失败: "+err.Error())
		return
	}

	if order.Status != model.GeneralRepairStatusPending && order.Status != model.GeneralRepairStatusApproved {
		util.BadRequest(c, fmt.Sprintf("当前状态 %s 不可操作", order.Status))
		return
	}

	var req HandleGeneralRepairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	now := time.Now()
	updates := map[string]interface{}{
		"handler_id": operatorID,
		"handled_at": &now,
	}

	switch req.Status {
	case model.GeneralRepairStatusApproved:
		updates["status"] = model.GeneralRepairStatusApproved
		updates["handle_result"] = strings.TrimSpace(req.HandleResult)
	case model.GeneralRepairStatusRejected:
		updates["status"] = model.GeneralRepairStatusRejected
		updates["reject_reason"] = strings.TrimSpace(req.RejectReason)
	case model.GeneralRepairStatusCompleted:
		updates["status"] = model.GeneralRepairStatusCompleted
		updates["handle_result"] = strings.TrimSpace(req.HandleResult)
	default:
		util.BadRequest(c, "无效的状态: "+req.Status)
		return
	}

	if err := model.DB.Model(&order).Updates(updates).Error; err != nil {
		util.InternalError(c, "处理失败: "+err.Error())
		return
	}

	model.DB.Preload("Item").Preload("Applicant").Preload("Handler").First(&order, order.ID)
	util.SuccessWithMessage(c, "处理成功", order)
}

// Get 获取维修单详情
func (h *GeneralRepairHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var order model.GeneralRepairOrder
	if err := model.DB.Preload("Item").Preload("Applicant").Preload("Handler").First(&order, id).Error; err != nil {
		util.NotFound(c, "维修单不存在")
		return
	}
	util.Success(c, order)
}
