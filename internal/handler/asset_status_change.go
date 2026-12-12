package handler

import (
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

// 区域资产状态变更类型
const (
	AssetChangeTypeRepairReturn = "repair_return" // 维修寄回总部
	AssetChangeTypeScrapReturn  = "scrap_return"  // 报废寄回总部
	AssetChangeTypeOther        = "other"         // 其他
)

// CreateAssetStatusChangeRequest 区域资产状态变更请求
type CreateAssetStatusChangeRequest struct {
	ChangeType string `json:"change_type"` // repair_return / scrap_return / other
	TrackingNo string `json:"tracking_no"` // 邮寄单号（必填）
	Courier    string `json:"courier"`     // 快递公司
	Reason     string `json:"reason"`      // 变更原因（必填）
	Remark     string `json:"remark"`
}

func assetChangeTypeName(changeType string) string {
	switch strings.TrimSpace(changeType) {
	case AssetChangeTypeRepairReturn:
		return "维修寄回"
	case AssetChangeTypeScrapReturn:
		return "报废寄回"
	default:
		return "其他变更"
	}
}

// CreateAssetStatusChange 区域管理员发起资产状态变更（维修/报废邮寄总部）
// 发起后资产进入“寄回中”状态，总部资产管理员确认收货后变更为目标状态。
func (h *AssetHandler) CreateAssetStatusChange(c *gin.Context) {
	roles := middleware.GetCurrentRoles(c)
	if !containsRole(roles, model.RoleAssetAdmin) && !containsRole(roles, model.RoleAdmin) {
		util.Forbidden(c, "仅区域资产管理员可发起状态变更")
		return
	}
	operatorID := middleware.GetCurrentUserID(c)
	if operatorID <= 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	assetID, parseErr := strconv.ParseInt(c.Param("id"), 10, 64)
	if parseErr != nil || assetID <= 0 {
		util.BadRequest(c, "无效的资产ID")
		return
	}
	var req CreateAssetStatusChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	changeType := strings.TrimSpace(req.ChangeType)
	switch changeType {
	case AssetChangeTypeRepairReturn, AssetChangeTypeScrapReturn, AssetChangeTypeOther:
	default:
		util.BadRequest(c, "无效的变更类型")
		return
	}
	trackingNo := strings.TrimSpace(req.TrackingNo)
	if trackingNo == "" {
		util.BadRequest(c, "请填写邮寄单号")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		util.BadRequest(c, "请填写变更原因")
		return
	}

	var asset model.ITAsset
	if err := model.DB.First(&asset, assetID).Error; err != nil {
		util.NotFound(c, "资产不存在")
		return
	}
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if !assetBelongsToScopedLocations(scopedLocations, &asset) {
			util.Forbidden(c, "仅允许变更自己负责区域内的资产")
			return
		}
	}
	switch asset.Status {
	case model.ITAssetStatusScrapped, model.ITAssetStatusDisposed, model.ITAssetStatusInTransit:
		util.BadRequest(c, fmt.Sprintf("资产当前状态（%s）不允许发起状态变更", asset.GetStatusName()))
		return
	}
	// 同一资产仅允许一个进行中的状态变更流程
	var running int64
	model.DB.Model(&model.WorkflowInstance{}).
		Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeAssetStatusChange, asset.ID, model.WorkflowStatusPending).
		Count(&running)
	if running > 0 {
		util.BadRequest(c, "该资产已有进行中的状态变更流程")
		return
	}
	if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypeAssetStatusChange); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	var operator model.User
	_ = model.DB.Select("id", "username", "real_name").First(&operator, operatorID).Error
	operatorName := strings.TrimSpace(operator.RealName)
	if operatorName == "" {
		operatorName = strings.TrimSpace(operator.Username)
	}

	formData := model.FormData{
		"asset_id":         asset.ID,
		"asset_no":         asset.AssetNo,
		"asset_name":       asset.Name,
		"change_type":      changeType,
		"change_type_name": assetChangeTypeName(changeType),
		"tracking_no":      trackingNo,
		"courier":          strings.TrimSpace(req.Courier),
		"reason":           reason,
		"remark":           strings.TrimSpace(req.Remark),
		"operator_id":      operatorID,
		"operator_name":    operatorName,
		"from_status":      asset.Status,
		"from_location":    strings.TrimSpace(asset.Location),
		"target_location":  "总部",
		"pending_location": "总部",
	}

	var workflowID string
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		id, genErr := model.GenerateWorkflowID(tx)
		if genErr != nil {
			return genErr
		}
		workflow := model.WorkflowInstance{
			ID:           id,
			AssetType:    model.AssetTypeIT,
			BusinessType: model.BusinessTypeAssetStatusChange,
			BusinessID:   asset.ID,
			CurrentStep:  1,
			Status:       model.WorkflowStatusPending,
			InitiatorID:  operatorID,
			FormData:     formData,
		}
		if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
			return err
		}
		if err := tx.Create(&workflow).Error; err != nil {
			return err
		}
		now := time.Now()
		step := model.WorkflowStep{
			ID:         util.GenerateID(),
			InstanceID: workflow.ID,
			StepNo:     1,
			Role:       model.RoleAssetAdmin,
			HandlerID:  &operatorID,
			Action:     model.StepActionApprove,
			Comment:    fmt.Sprintf("区域发起%s：邮寄单号 %s；原因：%s", assetChangeTypeName(changeType), trackingNo, reason),
			FormData:   formData,
			HandledAt:  &now,
		}
		if err := tx.Create(&step).Error; err != nil {
			return err
		}
		// 进入下一步（总部确认收货），并将资产标记为寄回中
		model.SetWorkflowCurrentStep(&workflow, 2)
		if err := tx.Save(&workflow).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.ITAsset{}).Where("id = ?", asset.ID).Update("status", model.ITAssetStatusInTransit).Error; err != nil {
			return err
		}
		flow := model.ITAssetFlow{
			ID:         util.GenerateID(),
			AssetID:    asset.ID,
			FlowType:   model.ITFlowTypeUpdate,
			OperatorID: operatorID,
			Reason:     fmt.Sprintf("区域资产%s（寄回总部）", assetChangeTypeName(changeType)),
			Remark:     fmt.Sprintf("邮寄单号：%s；快递公司：%s；变更原因：%s；流程#%s", trackingNo, strings.TrimSpace(req.Courier), reason, workflow.DisplayNo()),
		}
		if err := tx.Create(&flow).Error; err != nil {
			return err
		}
		workflowID = id
		return nil
	})
	if err != nil {
		util.InternalError(c, "发起状态变更失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeWorkflowCreate,
		"workflow",
		workflowID,
		fmt.Sprintf("资产%s状态变更", asset.AssetNo),
		fmt.Sprintf("区域管理员 %s 发起%s，资产：%s（%s），邮寄单号：%s", operatorName, assetChangeTypeName(changeType), asset.Name, asset.AssetNo, trackingNo),
		gin.H{"workflow_id": workflowID, "asset_id": asset.ID, "change_type": changeType, "tracking_no": trackingNo},
	)
	util.SuccessWithMessage(c, "状态变更已提交，资产进入寄回中，等待总部确认收货", gin.H{"workflow_id": workflowID})
}
