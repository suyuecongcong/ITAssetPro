package handler

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func parseWxCodeID(code string) (int, bool) {
	normalized := strings.ToUpper(strings.TrimSpace(code))
	prefixes := []string{"QYWX-", "WXM-", "WX-", "WXM", "WX"}
	for _, prefix := range prefixes {
		if !strings.HasPrefix(normalized, prefix) {
			continue
		}
		numStr := strings.TrimSpace(strings.TrimPrefix(normalized, prefix))
		if numStr == "" {
			return 0, false
		}
		for _, ch := range numStr {
			if ch < '0' || ch > '9' {
				return 0, false
			}
		}
		wxID, err := strconv.Atoi(numStr)
		if err != nil || wxID <= 0 {
			return 0, false
		}
		return wxID, true
	}
	return 0, false
}

func remapDepartmentRefIfExists(tx *gorm.DB, tableName, columnName string, legacyID, targetID int64) error {
	if !tx.Migrator().HasTable(tableName) {
		return nil
	}
	if !tx.Migrator().HasColumn(tableName, columnName) {
		return nil
	}
	query := fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s = ?", tableName, columnName, columnName)
	return tx.Exec(query, targetID, legacyID).Error
}

func normalizeLegacyWxDepartments(tx *gorm.DB) error {
	var departments []model.Department
	if err := tx.Where("code LIKE ? OR code LIKE ?", "WX%", "WXM%").Find(&departments).Error; err != nil {
		return err
	}

	for _, legacy := range departments {
		wxID, ok := parseWxCodeID(legacy.Code)
		if !ok {
			continue
		}

		targetCode := fmt.Sprintf("QYWX-%d", wxID)
		if legacy.Code == targetCode {
			continue
		}

		var target model.Department
		err := tx.Where("code = ?", targetCode).First(&target).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if operationErr := tx.Model(&model.Department{}).Where("id = ?", legacy.ID).Update("code", targetCode).Error; operationErr != nil {
				return operationErr
			}
			continue
		case err != nil:
			return err
		}

		if legacy.ID == target.ID {
			continue
		}

		if err := tx.Exec(`
			INSERT OR IGNORE INTO department_role_assignments (department_id, user_id, role, created_at)
			SELECT ?, user_id, role, created_at
			FROM department_role_assignments
			WHERE department_id = ?
		`, target.ID, legacy.ID).Error; err != nil {
			return err
		}
		if err := tx.Where("department_id = ?", legacy.ID).Delete(&model.DepartmentRoleAssignment{}).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			INSERT OR IGNORE INTO user_department_assignments (user_id, department_id)
			SELECT user_id, ?
			FROM user_department_assignments
			WHERE department_id = ?
		`, target.ID, legacy.ID).Error; err != nil {
			return err
		}
		if err := tx.Where("department_id = ?", legacy.ID).Delete(&model.UserDepartmentAssignment{}).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			INSERT OR IGNORE INTO department_manager_assignments (department_id, user_id, created_at)
			SELECT ?, user_id, created_at
			FROM department_manager_assignments
			WHERE department_id = ?
		`, target.ID, legacy.ID).Error; err != nil {
			return err
		}
		if err := tx.Where("department_id = ?", legacy.ID).Delete(&model.DepartmentManagerAssignment{}).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			INSERT OR IGNORE INTO department_it_engineer_assignments (department_id, user_id, created_at)
			SELECT ?, user_id, created_at
			FROM department_it_engineer_assignments
			WHERE department_id = ?
		`, target.ID, legacy.ID).Error; err != nil {
			return err
		}
		if err := tx.Where("department_id = ?", legacy.ID).Delete(&model.DepartmentITEngineerAssignment{}).Error; err != nil {
			return err
		}

		if err := tx.Model(&model.User{}).Where("department_id = ?", legacy.ID).Update("department_id", target.ID).Error; err != nil {
			return err
		}

		assetRefMigrations := []struct {
			table  string
			column string
		}{
			{table: "it_assets", column: "responsible_department_id"},
			{table: "it_assets", column: "pending_department_id"},
			{table: "assets", column: "responsible_department_id"},
			{table: "assets", column: "pending_department_id"},
			{table: "admin_assets", column: "responsible_department_id"},
			{table: "intangible_assets", column: "responsible_department_id"},
			{table: "general_items", column: "department_id"},
			{table: "admin_outbound_orders", column: "target_department_id"},
			{table: "admin_consumable_outbound_orders", column: "target_department_id"},
			{table: "general_outbound_orders", column: "target_department_id"},
			{table: "intangible_outbound_orders", column: "target_department_id"},
			{table: "it_outbound_orders", column: "target_department_id"},
		}
		for _, ref := range assetRefMigrations {
			if err := remapDepartmentRefIfExists(tx, ref.table, ref.column, legacy.ID, target.ID); err != nil {
				return err
			}
		}

		if err := tx.Model(&model.Department{}).Where("parent_id = ?", legacy.ID).Update("parent_id", target.ID).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.Department{}, legacy.ID).Error; err != nil {
			return err
		}
	}

	return nil
}

// DepartmentHandler 部门管理处理器
type DepartmentHandler struct{}

// NewDepartmentHandler 创建部门管理处理器
func NewDepartmentHandler() *DepartmentHandler {
	return &DepartmentHandler{}
}

// CreateDepartmentRequest 创建部门请求
type CreateDepartmentRequest struct {
	Name     string `json:"name" binding:"required"`
	Code     string `json:"code" binding:"required"`
	ParentID *int64 `json:"parent_id"`
}

// UpdateDepartmentRequest 更新部门请求
type UpdateDepartmentRequest struct {
	Name     string `json:"name"`
	Code     string `json:"code"`
	ParentID *int64 `json:"parent_id"`
}

// AssignUsersRequest 分配用户到部门请求
type AssignUsersRequest struct {
	UserIDs FlexibleStringList `json:"user_ids" binding:"required"`
}

// AssignFromWxRequest 从企微部门分配成员请求
type AssignFromWxRequest struct {
	WxDepartmentID *int               `json:"wx_department_id"`
	UserIDs        FlexibleStringList `json:"user_ids"`
}

// Create 创建本地部门
func (h *DepartmentHandler) Create(c *gin.Context) {
	var req CreateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	dept := model.Department{
		Name:     req.Name,
		Code:     req.Code,
		ParentID: req.ParentID,
	}
	if err := model.DB.Create(&dept).Error; err != nil {
		util.InternalError(c, "创建部门失败: "+err.Error())
		return
	}

	model.InvalidateDepartmentPathCache()
	util.SuccessWithMessage(c, "创建成功", dept)
}

// Update 编辑本地部门
func (h *DepartmentHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	var req UpdateDepartmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	updates := map[string]interface{}{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Code != "" {
		updates["code"] = req.Code
	}
	if req.ParentID != nil {
		// 防止将部门设为自己的子部门
		if *req.ParentID == id {
			util.BadRequest(c, "不能将部门设为自己的子部门")
			return
		}
		updates["parent_id"] = *req.ParentID
	}

	if len(updates) == 0 {
		util.BadRequest(c, "没有需要更新的字段")
		return
	}

	if err := model.DB.Model(&model.Department{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		util.InternalError(c, "更新部门失败: "+err.Error())
		return
	}

	model.InvalidateDepartmentPathCache()
	util.SuccessWithMessage(c, "更新成功", nil)
}

// Delete 删除本地部门
func (h *DepartmentHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	// 检查是否有子部门
	var childCount int64
	model.DB.Model(&model.Department{}).Where("parent_id = ?", id).Count(&childCount)
	if childCount > 0 {
		util.BadRequest(c, fmt.Sprintf("该部门下还有 %d 个子部门，请先删除或移动子部门", childCount))
		return
	}

	// 将该部门下的用户从关联表移除（保留其他部门归属）
	userIDs, _ := model.GetDepartmentUserIDs(id)
	for _, uid := range userIDs {
		if membershipErr := model.RemoveUserFromDepartment(uid, id); membershipErr != nil {
			// Earlier removals may already be committed. Preserve the existing
			// best-effort cleanup contract and continue deleting the department.
			logger.Error("Department membership cleanup failed during deletion", "user_id", uid, "department_id", id, "error", membershipErr)
		}
	}

	if err := model.DB.Delete(&model.Department{}, id).Error; err != nil {
		util.InternalError(c, "删除部门失败: "+err.Error())
		return
	}

	model.InvalidateDepartmentPathCache()
	util.SuccessWithMessage(c, "删除成功", nil)
}

// AssignUsers 批量分配用户到部门
func (h *DepartmentHandler) AssignUsers(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	var req AssignUsersRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}

	// 验证部门存在
	var dept model.Department
	if operationErr := model.DB.Where("id = ?", id).First(&dept).Error; operationErr != nil {
		util.BadRequest(c, "部门不存在")
		return
	}

	// 多部门语义：将用户追加到当前部门（已存在则跳过）
	userIDs, err := req.UserIDs.ToInt64Slice()
	if err != nil || len(userIDs) == 0 {
		util.BadRequest(c, "无效的用户ID列表")
		return
	}

	added := 0
	for _, uid := range userIDs {
		if err := model.AddUserToDepartment(uid, id); err == nil {
			added++
		}
	}

	util.SuccessWithMessage(c, fmt.Sprintf("成功分配 %d 个用户", added), nil)
}

// RemoveUser 移除用户部门关联
func (h *DepartmentHandler) RemoveUser(c *gin.Context) {
	deptID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的用户ID")
		return
	}

	result := model.RemoveUserFromDepartment(userID, deptID)
	if result != nil {
		util.InternalError(c, "移除用户失败: "+result.Error())
		return
	}

	util.SuccessWithMessage(c, "已移除用户", nil)
}

// GetUsers 获取部门下用户列表
func (h *DepartmentHandler) GetUsers(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	var users []model.User
	users, err = model.GetUsersInDepartment(id)
	if err != nil {
		util.InternalError(c, "查询用户失败: "+err.Error())
		return
	}

	type userWithStringID struct {
		model.User
		IDStr string `json:"id_str"`
	}

	result := make([]userWithStringID, len(users))
	for i, u := range users {
		result[i] = userWithStringID{
			User:  u,
			IDStr: strconv.FormatInt(u.ID, 10),
		}
	}

	util.Success(c, result)
}

// GetWxDepartments 获取企微部门参考树
func (h *DepartmentHandler) GetWxDepartments(c *gin.Context) {
	var wxDepts []model.WxDepartment
	if err := model.DB.Order("parent_wx_id ASC, \"order\" ASC").Find(&wxDepts).Error; err != nil {
		util.InternalError(c, "查询企微部门失败: "+err.Error())
		return
	}

	// 为每个部门附带成员数量
	type WxDeptWithCount struct {
		model.WxDepartment
		MemberCount int64 `json:"member_count"`
	}

	var result []WxDeptWithCount
	for _, dept := range wxDepts {
		var count int64
		model.DB.Model(&model.User{}).Where("wx_department_id = ?", dept.WxID).Count(&count)
		result = append(result, WxDeptWithCount{
			WxDepartment: dept,
			MemberCount:  count,
		})
	}

	util.Success(c, result)
}

// GetWxDepartmentMembers 获取企微部门下的本地用户
func (h *DepartmentHandler) GetWxDepartmentMembers(c *gin.Context) {
	wxID, err := strconv.Atoi(c.Param("wx_id"))
	if err != nil {
		util.BadRequest(c, "无效的企微部门ID")
		return
	}

	var users []model.User
	if err := model.DB.Where("wx_department_id = ?", wxID).Find(&users).Error; err != nil {
		util.InternalError(c, "查询用户失败: "+err.Error())
		return
	}

	util.Success(c, users)
}

// ImportFromWxRequest 从企微导入架构请求
type ImportFromWxRequest struct {
	AssignMembers bool `json:"assign_members"`
}

// ImportFromWxResult 导入结果
type ImportFromWxResult struct {
	Created         int `json:"created"`
	Skipped         int `json:"skipped"`
	MembersAssigned int `json:"members_assigned"`
}

// ImportFromWx 一键将企微部门导入为本地部门
func (h *DepartmentHandler) ImportFromWx(c *gin.Context) {
	var req ImportFromWxRequest
	_ = c.ShouldBindJSON(&req)

	// 1. 读取企微部门列表
	var wxDepts []model.WxDepartment
	if err := model.DB.Order("parent_wx_id ASC, \"order\" ASC").Find(&wxDepts).Error; err != nil {
		util.InternalError(c, "查询企微部门失败: "+err.Error())
		return
	}
	if len(wxDepts) == 0 {
		util.BadRequest(c, "暂无企微部门数据，请先在「企业微信用户」标签页同步企微数据")
		return
	}

	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		return normalizeLegacyWxDepartments(tx)
	}); err != nil {
		util.InternalError(c, "归一化旧部门编码失败: "+err.Error())
		return
	}

	// 2. 查询已有本地部门（按 code 前缀 QYWX- 匹配）
	existingDepts := make(map[string]int64) // code -> local ID
	var localDepts []model.Department
	model.DB.Where("code LIKE ?", "QYWX-%").Find(&localDepts)
	for _, d := range localDepts {
		existingDepts[d.Code] = d.ID
	}

	// 3. 构建 wx_id -> 本地ID 映射，递归创建
	wxToLocal := make(map[int]int64) // wx_id -> local department ID
	for _, d := range localDepts {
		// 从 code 中提取 wx_id（QYWX-{wx_id}）
		var wxID int
		if _, err := fmt.Sscanf(d.Code, "QYWX-%d", &wxID); err == nil {
			wxToLocal[wxID] = d.ID
		}
	}

	result := ImportFromWxResult{}

	// 按 parent_wx_id 排序确保父部门先创建
	for _, wxDept := range wxDepts {
		code := fmt.Sprintf("QYWX-%d", wxDept.WxID)

		if _, exists := existingDepts[code]; exists {
			result.Skipped++
			continue
		}

		// 查找父部门
		var parentID *int64
		if wxDept.ParentWxID > 0 {
			if pid, ok := wxToLocal[wxDept.ParentWxID]; ok {
				parentID = &pid
			}
		}

		dept := model.Department{
			Name:     wxDept.Name,
			Code:     code,
			ParentID: parentID,
		}
		if err := model.DB.Create(&dept).Error; err != nil {
			continue // 跳过创建失败的
		}

		wxToLocal[wxDept.WxID] = dept.ID
		existingDepts[code] = dept.ID
		result.Created++
	}

	// 4. 分配成员：将 wx_department_id 匹配的用户分配到对应本地部门
	if req.AssignMembers && result.Created > 0 {
		for wxID, localID := range wxToLocal {
			var userIDs []int64
			model.DB.Model(&model.User{}).
				Where("wx_department_id = ?", wxID).
				Pluck("id", &userIDs)
			for _, uid := range userIDs {
				if model.AddUserToDepartment(uid, localID) == nil {
					result.MembersAssigned++
				}
			}
		}
	}

	model.InvalidateDepartmentPathCache()
	util.SuccessWithMessage(c, fmt.Sprintf("导入完成：新建 %d 个部门，跳过 %d 个已存在，分配 %d 个成员",
		result.Created, result.Skipped, result.MembersAssigned), result)
}

// AssignFromWx 将企微部门成员分配到本地部门
func (h *DepartmentHandler) AssignFromWx(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	var req AssignFromWxRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 验证部门存在
	var dept model.Department
	if err := model.DB.Where("id = ?", id).First(&dept).Error; err != nil {
		util.BadRequest(c, "部门不存在")
		return
	}

	var userIDs []int64
	if len(req.UserIDs) > 0 {
		// 指定用户
		parsed, err := req.UserIDs.ToInt64Slice()
		if err != nil || len(parsed) == 0 {
			util.BadRequest(c, "无效的用户ID列表")
			return
		}
		userIDs = parsed
	} else if req.WxDepartmentID != nil {
		// 按企微部门分配所有成员
		if err := model.DB.Model(&model.User{}).
			Where("wx_department_id = ?", *req.WxDepartmentID).
			Pluck("id", &userIDs).Error; err != nil {
			util.InternalError(c, "查询企微部门成员失败: "+err.Error())
			return
		}
	} else {
		util.BadRequest(c, "请指定 user_ids 或 wx_department_id")
		return
	}

	if len(userIDs) == 0 {
		util.SuccessWithMessage(c, "没有需要分配的用户", nil)
		return
	}

	added := 0
	for _, uid := range userIDs {
		if model.AddUserToDepartment(uid, id) == nil {
			added++
		}
	}

	util.SuccessWithMessage(c, fmt.Sprintf("成功分配 %d 个用户到 %s", added, dept.Name), nil)
}
