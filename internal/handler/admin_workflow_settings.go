package handler

import (
	"errors"
	"net/http"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *AdminHandler) WorkflowSettingsPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "admin_workflow_settings.html", gin.H{
		"title":      util.TitleWithSystemName("流程设置"),
		"page_title": "流程设置",
		"user":       user,
		"role":       role,
	})
}

func (h *AdminHandler) ListWorkflowTemplates(c *gin.Context) {
	var templates []model.WorkflowTemplate
	if err := model.DB.Order("asset_type ASC").Order("business_type ASC").Find(&templates).Error; err != nil {
		util.InternalError(c, "获取流程模板失败: "+err.Error())
		return
	}
	util.Success(c, templates)
}

type UpdateWorkflowTemplateRequest struct {
	Name    string                      `json:"name"`
	Enabled *bool                       `json:"enabled"`
	Steps   model.WorkflowTemplateSteps `json:"steps"`
}

func (h *AdminHandler) UpdateWorkflowTemplate(c *gin.Context) {
	businessType := strings.TrimSpace(c.Param("business_type"))
	if businessType == "" {
		util.BadRequest(c, "business_type不能为空")
		return
	}
	assetType := model.NormalizeWorkflowAssetType(c.DefaultQuery("asset_type", model.AssetTypeIT))

	var req UpdateWorkflowTemplateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.Steps != nil {
		if err := model.ValidateWorkflowTemplateSteps(req.Steps); err != nil {
			util.BadRequest(c, err.Error())
			return
		}
	}

	var tpl model.WorkflowTemplate
	if err := model.DB.Where("asset_type = ? AND business_type = ?", assetType, businessType).First(&tpl).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			tpl = model.WorkflowTemplate{AssetType: assetType, BusinessType: businessType}
			tpl.Name = strings.TrimSpace(req.Name)
			if tpl.Name == "" {
				tpl.Name = model.GetWorkflowBusinessNameForAssetType(assetType, businessType)
			}
			if req.Enabled != nil {
				tpl.Enabled = *req.Enabled
			} else {
				tpl.Enabled = true
			}
			tpl.Steps = req.Steps
			if operationErr := model.DB.Select("AssetType", "BusinessType", "Name", "Enabled", "Steps").Create(&tpl).Error; operationErr != nil {
				util.InternalError(c, "创建流程模板失败: "+operationErr.Error())
				return
			}
			if req.Enabled != nil && !*req.Enabled {
				if operationErr := model.DB.Model(&tpl).UpdateColumn("enabled", false).Error; operationErr != nil {
					util.InternalError(c, "创建流程模板失败: "+operationErr.Error())
					return
				}
				tpl.Enabled = false
			}
			model.InvalidateWorkflowTemplateCache(assetType, businessType)
			util.SuccessWithMessage(c, "保存成功", tpl)
			return
		}
		util.InternalError(c, "获取流程模板失败: "+err.Error())
		return
	}

	updates := map[string]interface{}{}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if req.Steps != nil {
		updates["steps"] = req.Steps
	}

	if len(updates) == 0 {
		util.SuccessWithMessage(c, "保存成功", tpl)
		return
	}
	if err := model.DB.Model(&tpl).Updates(updates).Error; err != nil {
		util.InternalError(c, "保存失败: "+err.Error())
		return
	}

	model.InvalidateWorkflowTemplateCache(assetType, businessType)
	model.DB.Where("asset_type = ? AND business_type = ?", assetType, businessType).First(&tpl)
	util.SuccessWithMessage(c, "保存成功", tpl)
}

// RoleUserDTO 流程模拟展示用的最小用户信息（不泄露密码 / 邮箱 / 手机号）
type RoleUserDTO struct {
	ID       int64  `json:"id"`
	RealName string `json:"real_name"`
	Username string `json:"username"`
}

// WorkflowRoleUsers 流程模拟时获取某角色下的全部在职成员（去重），
// 用于前端编辑器模拟面板展示「可处理人」。
func (h *AdminHandler) WorkflowRoleUsers(c *gin.Context) {
	role := strings.TrimSpace(c.Query("role"))
	if role == "" {
		util.BadRequest(c, "role不能为空")
		return
	}
	users, err := model.GetUsersByDepartmentRole(role)
	if err != nil {
		util.InternalError(c, "获取角色成员失败: "+err.Error())
		return
	}
	out := make([]RoleUserDTO, 0, len(users))
	for _, u := range users {
		out = append(out, RoleUserDTO{
			ID:       u.ID,
			RealName: u.RealName,
			Username: u.Username,
		})
	}
	util.Success(c, out)
}
