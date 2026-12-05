package handler

import (
	"net/http"
	"strings"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// SupplierHandler 供应商信息
type SupplierHandler struct{}

// NewSupplierHandler 构造函数
func NewSupplierHandler() *SupplierHandler { return &SupplierHandler{} }

// ListPage 供应商页面
func (h *SupplierHandler) ListPage(c *gin.Context) {
	roles := middleware.GetCurrentRoles(c)
	if !hasSupplierAccess(roles) {
		util.Forbidden(c, "无权限访问供应商页面")
		return
	}
	roleValue, _ := c.Get("role")
	role, _ := roleValue.(string)
	username, _ := c.Get("username")
	var user model.User
	if uid, ok := c.Get("user_id"); ok {
		model.DB.First(&user, uid)
	}

	c.HTML(http.StatusOK, "suppliers.html", gin.H{
		"title":      util.TitleWithSystemName("供应商信息"),
		"page_title": "供应商信息",
		"role":       role,
		"roles":      roles,
		"roles_str":  strings.Join(roles, ","),
		"username":   username,
		"user":       user,
	})
}

// List 列出供应商（名称模糊查询）
func (h *SupplierHandler) List(c *gin.Context) {
	roles := middleware.GetCurrentRoles(c)
	if !hasSupplierAccess(roles) {
		util.Forbidden(c, "无权限查看供应商")
		return
	}

	keyword := strings.TrimSpace(c.Query("keyword"))
	page := util.GetQueryIntDefault(c, "page", 1)
	pageSize := util.GetQueryIntDefault(c, "page_size", 20)
	if pageSize > 200 {
		pageSize = 200
	}

	suppliers, total, err := model.ListSuppliers(keyword, page, pageSize)
	if err != nil {
		util.InternalError(c, "获取供应商失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{
		"items":     suppliers,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// Create 新增或补全供应商（允许有权限的角色创建，删除/修改仅管理员）
func (h *SupplierHandler) Create(c *gin.Context) {
	if !hasSupplierManagePermission(c) {
		util.Forbidden(c, "无权限创建供应商")
		return
	}

	var req struct {
		Name    string `json:"name" binding:"required"`
		Address string `json:"address"`
		Contact string `json:"contact"`
		Phone   string `json:"phone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误：需要 name")
		return
	}

	// 兜底获取创建人
	var createdBy int64
	if uid, ok := c.Get("user_id"); ok {
		if v, ok := uid.(int64); ok {
			createdBy = v
		}
	}

	supplier, err := model.UpsertSupplier(req.Name, req.Address, req.Contact, req.Phone, createdBy)
	if err != nil {
		util.InternalError(c, "保存供应商失败: "+err.Error())
		return
	}
	if supplier == nil {
		util.BadRequest(c, "供应商名称不能为空")
		return
	}
	util.Success(c, supplier)
}

// Update 更新供应商（管理员）
func (h *SupplierHandler) Update(c *gin.Context) {
	if middleware.GetCurrentRole(c) != model.RoleAdmin {
		util.Forbidden(c, "仅管理员可修改供应商")
		return
	}
	id, err := util.ParseIDParam(c, "id")
	if err != nil {
		util.BadRequest(c, "无效ID")
		return
	}

	var req struct {
		Name    string `json:"name" binding:"required"`
		Address string `json:"address"`
		Contact string `json:"contact"`
		Phone   string `json:"phone"`
	}
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误：需要 name")
		return
	}

	supplier, err := model.UpdateSupplier(id, req.Name, req.Address, req.Contact, req.Phone)
	if err != nil {
		util.InternalError(c, "更新供应商失败: "+err.Error())
		return
	}
	if supplier == nil {
		util.BadRequest(c, "供应商名称不能为空")
		return
	}
	util.Success(c, supplier)
}

// Delete 删除供应商（仅管理员）
func (h *SupplierHandler) Delete(c *gin.Context) {
	if middleware.GetCurrentRole(c) != model.RoleAdmin {
		util.Forbidden(c, "仅管理员可删除供应商")
		return
	}
	id, err := util.ParseIDParam(c, "id")
	if err != nil {
		util.BadRequest(c, "无效ID")
		return
	}
	if err := model.DeleteSupplier(id); err != nil {
		util.InternalError(c, "删除失败: "+err.Error())
		return
	}
	util.Success(c, gin.H{"deleted": id})
}

func hasSupplierAccess(roles []string) bool {
	allowed := map[string]struct{}{model.RoleAdmin: {}, model.RolePurchase: {}, model.RoleAssetAdmin: {}, model.RoleITEngineer: {}, model.RoleFinance: {}}
	for _, r := range roles {
		if _, ok := allowed[r]; ok {
			return true
		}
	}
	return false
}
