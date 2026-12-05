package handler

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// UserHandler 用户处理器
type UserHandler struct{}

// NewUserHandler 创建用户处理器
func NewUserHandler() *UserHandler {
	return &UserHandler{}
}

// PersonnelPage 人员管理页面（统一用户和部门管理）
func (h *UserHandler) PersonnelPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "personnel_index.html", gin.H{
		"title":      util.TitleWithSystemName("人员管理"),
		"page_title": "人员管理",
		"user":       user,
		"role":       role,
	})
}

type CreateRegionRequest struct {
	Name         string `json:"name" binding:"required"`
	CodePrefix   string `json:"code_prefix" binding:"required"`
	DepartmentID int64  `json:"department_id"`
}

type UpdateRegionRolesRequest struct {
	Role    string             `json:"role"`
	UserIDs FlexibleStringList `json:"user_ids"`
}

type CreateStorageLocationRequest struct {
	Name       string `json:"name" binding:"required"`
	ParentName string `json:"parent_name"`
}

type UpdateStorageLocationRolesRequest struct {
	Role    string             `json:"role"`
	UserIDs FlexibleStringList `json:"user_ids"`
}

type UpdateStorageLocationParentRequest struct {
	ParentName string `json:"parent_name"`
}

type storageLocationResponse struct {
	Name            string              `json:"name"`
	ParentName      string              `json:"parent_name,omitempty"`
	Source          string              `json:"source"`
	RoleAssignments map[string][]string `json:"role_assignments,omitempty"`
}

func storageLocationResponses(locations []model.PersonnelStorageLocation) []storageLocationResponse {
	response := make([]storageLocationResponse, 0, len(locations))
	for _, location := range locations {
		item := storageLocationResponse{
			Name:       location.Name,
			ParentName: location.ParentName,
			Source:     location.Source,
		}
		if len(location.RoleAssignments) > 0 {
			item.RoleAssignments = make(map[string][]string, len(location.RoleAssignments))
			for role, userIDs := range location.RoleAssignments {
				role = strings.TrimSpace(role)
				if role == "" || len(userIDs) == 0 {
					continue
				}
				ids := make([]string, 0, len(userIDs))
				for _, userID := range userIDs {
					if userID <= 0 {
						continue
					}
					ids = append(ids, strconv.FormatInt(userID, 10))
				}
				if len(ids) > 0 {
					item.RoleAssignments[role] = ids
				}
			}
			if len(item.RoleAssignments) == 0 {
				item.RoleAssignments = nil
			}
		}
		response = append(response, item)
	}
	return response
}

// ListRegions 获取区域列表（内置 + 自定义）
func (h *UserHandler) ListRegions(c *gin.Context) {
	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		util.InternalError(c, "加载区域失败: "+err.Error())
		return
	}
	util.Success(c, regions)
}

// CreateRegion 新增区域
func (h *UserHandler) CreateRegion(c *gin.Context) {
	var req CreateRegionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		util.BadRequest(c, "区域名称不能为空")
		return
	}
	codePrefix := strings.ToUpper(strings.TrimSpace(req.CodePrefix))
	if codePrefix == "" {
		util.BadRequest(c, "编码抬头不能为空")
		return
	}
	if req.DepartmentID <= 0 {
		util.BadRequest(c, "对应部门不能为空")
		return
	}

	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		util.InternalError(c, "加载区域失败: "+err.Error())
		return
	}

	updated := false
	for i := range regions {
		sameName := strings.EqualFold(strings.TrimSpace(regions[i].Name), name)
		samePrefix := strings.EqualFold(strings.TrimSpace(regions[i].CodePrefix), codePrefix)
		if sameName || samePrefix {
			if !sameName || !samePrefix {
				util.BadRequest(c, "区域名称和编号前缀必须一一对应")
				return
			}
			regions[i] = model.PersonnelRegion{
				Name:            name,
				CodePrefix:      codePrefix,
				DepartmentID:    req.DepartmentID,
				RoleAssignments: regions[i].RoleAssignments,
			}
			updated = true
			break
		}
	}

	if !updated {
		regions = append(regions, model.PersonnelRegion{
			Name:         name,
			CodePrefix:   codePrefix,
			DepartmentID: req.DepartmentID,
		})
	}
	if operationErr := model.SavePersonnelRegions(regions); operationErr != nil {
		util.InternalError(c, "保存区域失败: "+operationErr.Error())
		return
	}

	updatedRegions, err := model.LoadPersonnelRegions()
	if err != nil {
		util.InternalError(c, "加载区域失败: "+err.Error())
		return
	}

	message := "区域添加成功"
	if updated {
		message = "区域映射已更新"
	}
	util.SuccessWithMessage(c, message, updatedRegions)
}

// UpdateRegionRoles 更新存放位置的四角色分配
func (h *UserHandler) UpdateRegionRoles(c *gin.Context) {
	regionName := strings.TrimSpace(c.Param("name"))
	if regionName == "" {
		util.BadRequest(c, "存放位置不能为空")
		return
	}
	var req UpdateRegionRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	role := strings.TrimSpace(req.Role)
	if !model.IsLocationScopedRole(role) {
		util.BadRequest(c, "不支持的角色类型")
		return
	}
	userIDs, _ := req.UserIDs.ToInt64Slice()
	if len(userIDs) > 0 {
		var count int64
		model.DB.Model(&model.User{}).Where("id IN ?", userIDs).Count(&count)
		if int(count) != len(userIDs) {
			util.BadRequest(c, "部分用户不存在")
			return
		}
	}
	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	updated := false
	for i := range regions {
		if !strings.EqualFold(strings.TrimSpace(regions[i].Name), regionName) {
			continue
		}
		if regions[i].RoleAssignments == nil {
			regions[i].RoleAssignments = map[string][]int64{}
		}
		if len(userIDs) == 0 {
			delete(regions[i].RoleAssignments, role)
		} else {
			regions[i].RoleAssignments[role] = userIDs
		}
		updated = true
		break
	}
	if !updated {
		util.NotFound(c, "存放位置不存在")
		return
	}
	if operationErr := model.SavePersonnelRegions(regions); operationErr != nil {
		util.InternalError(c, "保存存放位置角色失败: "+operationErr.Error())
		return
	}
	updatedRegions, err := model.LoadPersonnelRegions()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	LogOperationWithDetail(
		c,
		model.OpTypeRoleAssign,
		"region",
		0,
		regionName,
		fmt.Sprintf("更新存放位置%s的%s角色分配（%d人）", regionName, model.SpecialRoleLabels()[role], len(userIDs)),
		gin.H{"region": regionName, "role": role, "user_ids": userIDs, "user_count": len(userIDs)},
	)
	util.SuccessWithMessage(c, "存放位置角色分配更新成功", updatedRegions)
}

// ListStorageLocations 获取存放位置列表（资产已有位置 + 手动新增）
func (h *UserHandler) ListStorageLocations(c *gin.Context) {
	locations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	util.Success(c, storageLocationResponses(locations))
}

// CreateStorageLocation 手动新增存放位置
func (h *UserHandler) CreateStorageLocation(c *gin.Context) {
	var req CreateStorageLocationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	parentName := strings.TrimSpace(req.ParentName)
	if name == "" {
		util.BadRequest(c, "存放位置不能为空")
		return
	}
	if parentName != "" && !strings.HasPrefix(strings.ToLower(name), strings.ToLower(parentName)+"-") {
		name = parentName + "-" + name
	}
	locations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	for _, location := range locations {
		if strings.EqualFold(strings.TrimSpace(location.Name), name) {
			util.BadRequest(c, "存放位置已存在")
			return
		}
	}
	locations = append(locations, model.PersonnelStorageLocation{
		Name:       name,
		ParentName: parentName,
		Source:     model.StorageLocationSourceManual,
	})
	if operationErr := model.SavePersonnelStorageLocations(locations); operationErr != nil {
		util.InternalError(c, "保存存放位置失败: "+operationErr.Error())
		return
	}
	updatedLocations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	LogOperationWithDetail(
		c,
		"storage_location_create",
		"storage_location",
		0,
		name,
		"新增存放位置："+name,
		gin.H{"location": name, "parent_name": parentName, "source": model.StorageLocationSourceManual},
	)
	util.SuccessWithMessage(c, "存放位置添加成功", storageLocationResponses(updatedLocations))
}

// UpdateStorageLocationParent 移动存放位置到新的上级
func (h *UserHandler) UpdateStorageLocationParent(c *gin.Context) {
	locationName := strings.TrimSpace(c.Param("name"))
	if locationName == "" {
		util.BadRequest(c, "存放位置不能为空")
		return
	}
	var req UpdateStorageLocationParentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	parentName := strings.TrimSpace(req.ParentName)
	if strings.EqualFold(locationName, parentName) {
		util.BadRequest(c, "不能将自己设置为上级")
		return
	}
	if parentName != "" && strings.HasPrefix(strings.ToLower(parentName), strings.ToLower(locationName)+"-") {
		util.BadRequest(c, "不能将下级位置设置为上级")
		return
	}
	locations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	found := false
	parentFound := parentName == ""
	parentByName := map[string]string{}
	for i := range locations {
		name := strings.TrimSpace(locations[i].Name)
		parentByName[strings.ToLower(name)] = strings.TrimSpace(locations[i].ParentName)
		if strings.EqualFold(name, parentName) {
			parentFound = true
		}
		if strings.EqualFold(name, locationName) {
			found = true
		}
	}
	if !found {
		util.NotFound(c, "存放位置不存在")
		return
	}
	if !parentFound {
		util.NotFound(c, "上级存放位置不存在")
		return
	}
	for current := parentName; current != ""; {
		if strings.EqualFold(current, locationName) {
			util.BadRequest(c, "不能将下级位置设置为上级")
			return
		}
		next := parentByName[strings.ToLower(current)]
		if strings.EqualFold(next, current) {
			util.BadRequest(c, "上级位置存在循环关系")
			return
		}
		current = next
	}
	for i := range locations {
		if strings.EqualFold(strings.TrimSpace(locations[i].Name), locationName) {
			locations[i].ParentName = parentName
			locations[i].Source = model.StorageLocationSourceManual
			break
		}
	}
	if operationErr := model.SavePersonnelStorageLocations(locations); operationErr != nil {
		util.InternalError(c, "保存存放位置失败: "+operationErr.Error())
		return
	}
	updatedLocations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	LogOperationWithDetail(
		c,
		model.OpTypeRoleAssign,
		"storage_location",
		0,
		locationName,
		"调整存放位置上级："+locationName,
		gin.H{"location": locationName, "parent_name": parentName},
	)
	util.SuccessWithMessage(c, "存放位置上级已更新", storageLocationResponses(updatedLocations))
}

// UpdateStorageLocationRoles 更新存放位置的四角色分配
func (h *UserHandler) UpdateStorageLocationRoles(c *gin.Context) {
	locationName := strings.TrimSpace(c.Param("name"))
	if locationName == "" {
		util.BadRequest(c, "存放位置不能为空")
		return
	}
	var req UpdateStorageLocationRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	role := strings.TrimSpace(req.Role)
	if !model.IsLocationScopedRole(role) {
		util.BadRequest(c, "不支持的角色类型")
		return
	}
	userIDs, _ := req.UserIDs.ToInt64Slice()
	if len(userIDs) > 0 {
		var count int64
		model.DB.Model(&model.User{}).Where("id IN ?", userIDs).Count(&count)
		if int(count) != len(userIDs) {
			util.BadRequest(c, "部分用户不存在")
			return
		}
	}
	locations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	updated := false
	for i := range locations {
		if !strings.EqualFold(strings.TrimSpace(locations[i].Name), locationName) {
			continue
		}
		if locations[i].RoleAssignments == nil {
			locations[i].RoleAssignments = map[string][]int64{}
		}
		if len(userIDs) == 0 {
			delete(locations[i].RoleAssignments, role)
		} else {
			locations[i].RoleAssignments[role] = userIDs
		}
		updated = true
		break
	}
	if !updated {
		util.NotFound(c, "存放位置不存在")
		return
	}
	if operationErr := model.SavePersonnelStorageLocations(locations); operationErr != nil {
		util.InternalError(c, "保存存放位置角色失败: "+operationErr.Error())
		return
	}
	updatedLocations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "加载存放位置失败: "+err.Error())
		return
	}
	LogOperationWithDetail(
		c,
		model.OpTypeRoleAssign,
		"storage_location",
		0,
		locationName,
		fmt.Sprintf("更新存放位置%s的%s角色分配（%d人）", locationName, model.SpecialRoleLabels()[role], len(userIDs)),
		gin.H{"location": locationName, "role": role, "user_ids": userIDs, "user_count": len(userIDs)},
	)
	util.SuccessWithMessage(c, "存放位置角色分配更新成功", storageLocationResponses(updatedLocations))
}

// ListPage 用户列表页面（保留用于兼容）
func (h *UserHandler) ListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	c.HTML(http.StatusOK, "users_index.html", gin.H{
		"title":      util.TitleWithSystemName("用户管理"),
		"page_title": "用户管理",
		"user":       user,
		"role":       role,
	})
}

// List 用户列表API
func (h *UserHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	role := c.Query("role")
	status := c.Query("status")
	keyword := c.Query("keyword")
	wxOnly := parseBoolQuery(c.DefaultQuery("wx_only", "0"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 1000 {
		pageSize = 20
	}

	query := model.DB.Model(&model.User{})

	if role != "" {
		query = query.Where("role = ?", role)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if wxOnly {
		query = query.Where("(users.wx_user_id IS NOT NULL AND TRIM(users.wx_user_id) <> '') OR EXISTS (SELECT 1 FROM wx_users WHERE wx_users.user_id = users.id)")
	}
	if deptIDParam, ok := c.GetQuery("department_id"); ok {
		if deptIDParam == "" {
			// 未分配到本地部门：无部门 或 部门为 WX 开头的旧企微部门
			localDeptQuery := model.DB.Model(&model.Department{}).Select("id").Where("code NOT LIKE 'WX%'")
			query = query.Where("department_id IS NULL OR department_id = 0 OR department_id NOT IN (?)", localDeptQuery)
		} else if deptID, err := strconv.ParseInt(deptIDParam, 10, 64); err == nil {
			query = query.Where("department_id = ?", deptID)
		}
	}
	if keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Joins("LEFT JOIN departments ON departments.id = users.department_id")
		query = query.Where(
			"users.username LIKE ? OR users.real_name LIKE ? OR departments.name LIKE ? OR departments.code LIKE ?",
			pattern,
			pattern,
			pattern,
			pattern,
		)
	}

	var total int64
	query.Count(&total)

	var users []model.User
	if tx := query.Preload("Department").Preload("Departments").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("users.created_at DESC").Find(&users); tx.Error != nil {
		util.InternalError(c, "加载用户失败: "+tx.Error.Error())
		return
	}

	deptPaths, err := model.LoadDepartmentFullPathMap()
	if err != nil {
		util.InternalError(c, "加载部门信息失败: "+err.Error())
		return
	}
	for i := range users {
		if users[i].Department != nil {
			if path, ok := deptPaths[users[i].Department.ID]; ok {
				users[i].Department.FullPath = path
			}
		}
		if len(users[i].Departments) > 0 {
			for j := range users[i].Departments {
				if path, ok := deptPaths[users[i].Departments[j].ID]; ok {
					users[i].Departments[j].FullPath = path
				}
			}
		}
	}

	type userWithStringID struct {
		model.User
		IDStr string `json:"id_str"`
	}

	response := make([]userWithStringID, len(users))
	for i, u := range users {
		response[i] = userWithStringID{
			User:  u,
			IDStr: strconv.FormatInt(u.ID, 10),
		}
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// Get 获取用户详情
func (h *UserHandler) Get(c *gin.Context) {
	id := c.Param("id")

	var user model.User
	if err := model.DB.Preload("Department").First(&user, id).Error; err != nil {
		util.NotFound(c, "用户不存在")
		return
	}

	if user.Department != nil {
		if paths, err := model.LoadDepartmentFullPathMap(); err == nil {
			if path, ok := paths[user.Department.ID]; ok {
				user.Department.FullPath = path
			}
		}
	}

	util.Success(c, user)
}

// CreateUserRequest 创建用户请求
type CreateUserRequest struct {
	Username     string `json:"username" binding:"required"`
	Password     string `json:"password" binding:"required"`
	RealName     string `json:"real_name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	Role         string `json:"role" binding:"required"`
	DepartmentID *int64 `json:"department_id"`
}

// Create 创建用户
func (h *UserHandler) Create(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// Validate password complexity on user creation too. Without this,
	// admin / API client could create accounts with weak passwords.
	if err := validatePasswordComplexity(req.Password); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	// 检查用户名是否已存在
	var count int64
	model.DB.Model(&model.User{}).Where("username = ?", req.Username).Count(&count)
	if count > 0 {
		util.BadRequest(c, "用户名已存在")
		return
	}

	// 加密密码
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		util.InternalError(c, "密码加密失败")
		return
	}

	user := model.User{
		ID:           util.GenerateID(),
		Username:     req.Username,
		PasswordHash: string(passwordHash),
		RealName:     req.RealName,
		Email:        req.Email,
		Phone:        req.Phone,
		Role:         req.Role,
		DepartmentID: req.DepartmentID,
		Status:       model.UserStatusActive,
	}

	if err := model.DB.Create(&user).Error; err != nil {
		util.InternalError(c, "创建用户失败: "+err.Error())
		return
	}

	// 创建用户-部门关联
	if user.DepartmentID != nil && *user.DepartmentID > 0 {
		if membershipErr := model.AddUserToDepartment(user.ID, *user.DepartmentID); membershipErr != nil {
			// The account is already committed. Preserve creation success so clients
			// do not retry account creation after a best-effort membership failure.
			logger.Error("User created but department membership sync failed", "user_id", user.ID, "department_id", *user.DepartmentID, "error", membershipErr)
		}
	}
	util.SuccessWithMessage(c, "用户创建成功", user)
}

// UpdateUserRequest 更新用户请求
type UpdateUserRequest struct {
	RealName     string `json:"real_name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	Role         string `json:"role"`
	DepartmentID *int64 `json:"department_id"`
	Status       string `json:"status"`
}

// Update 更新用户
func (h *UserHandler) Update(c *gin.Context) {
	id := c.Param("id")

	var user model.User
	if err := model.DB.First(&user, id).Error; err != nil {
		util.NotFound(c, "用户不存在")
		return
	}

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	updates := map[string]interface{}{}
	if req.RealName != "" {
		updates["real_name"] = req.RealName
	}
	if req.Email != "" {
		updates["email"] = req.Email
	}
	if req.Phone != "" {
		updates["phone"] = req.Phone
	}
	if req.Role != "" {
		updates["role"] = req.Role
	}
	if req.DepartmentID != nil {
		updates["department_id"] = req.DepartmentID
		// 同步关联表
		if *req.DepartmentID > 0 {
			if membershipErr := model.SyncUserDepartments(user.ID, []int64{*req.DepartmentID}); membershipErr != nil {
				util.InternalError(c, "更新用户部门关联失败: "+membershipErr.Error())
				return
			}
		} else {
			if membershipErr := model.SyncUserDepartments(user.ID, nil); membershipErr != nil {
				util.InternalError(c, "更新用户部门关联失败: "+membershipErr.Error())
				return
			}
		}
	}
	if req.Status != "" {
		updates["status"] = req.Status
	}

	if err := model.DB.Model(&user).Updates(updates).Error; err != nil {
		util.InternalError(c, "更新用户失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "用户更新成功", user)
}

// validatePasswordComplexity 校验密码复杂度：至少8位，包含大小写字母和数字
func validatePasswordComplexity(password string) error {
	// Count by runes so multi-byte UTF-8 passwords (Chinese, emoji) are
	// measured the same way as the user thinks of them.
	if n := utf8.RuneCountInString(password); n < 8 {
		return fmt.Errorf("密码长度不能少于8位")
	}
	hasUpper := false
	hasLower := false
	hasDigit := false
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper {
		return fmt.Errorf("密码必须包含大写字母")
	}
	if !hasLower {
		return fmt.Errorf("密码必须包含小写字母")
	}
	if !hasDigit {
		return fmt.Errorf("密码必须包含数字")
	}
	return nil
}

// ChangePasswordRequest 修改密码请求（用户自己修改）
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

// ChangePassword 用户修改自己的密码
func (h *UserHandler) ChangePassword(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		util.Unauthorized(c, "请先登录")
		return
	}

	var user model.User
	if err := model.DB.First(&user, userID).Error; err != nil {
		util.NotFound(c, "用户不存在")
		return
	}

	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 验证当前密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		util.BadRequest(c, "当前密码错误")
		return
	}

	// 校验新密码复杂度
	if err := validatePasswordComplexity(req.NewPassword); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	// 加密新密码
	newPasswordHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		util.InternalError(c, "密码加密失败")
		return
	}

	user.PasswordHash = string(newPasswordHash)
	if err := model.DB.Save(&user).Error; err != nil {
		util.InternalError(c, "修改密码失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "密码修改成功", nil)
}

// ResetPasswordRequest 重置密码请求
type ResetPasswordRequest struct {
	Password string `json:"password" binding:"required"`
}

// ResetPassword 重置密码
func (h *UserHandler) ResetPassword(c *gin.Context) {
	id := c.Param("id")

	var user model.User
	if err := model.DB.First(&user, id).Error; err != nil {
		util.NotFound(c, "用户不存在")
		return
	}

	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// Same complexity rule applies to admin-triggered reset.
	if err := validatePasswordComplexity(req.Password); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		util.InternalError(c, "密码加密失败")
		return
	}

	user.PasswordHash = string(passwordHash)
	if err := model.DB.Save(&user).Error; err != nil {
		util.InternalError(c, "重置密码失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "密码重置成功", nil)
}

// Delete 删除用户
func (h *UserHandler) Delete(c *gin.Context) {
	id := c.Param("id")

	var user model.User
	if err := model.DB.First(&user, id).Error; err != nil {
		util.NotFound(c, "用户不存在")
		return
	}

	if err := model.DB.Delete(&user).Error; err != nil {
		util.InternalError(c, "删除用户失败: "+err.Error())
		return
	}

	util.SuccessWithMessage(c, "用户删除成功", nil)
}

// GetDepartments 获取部门列表
func (h *UserHandler) GetDepartments(c *gin.Context) {
	query := model.DB.Preload("Parent").Preload("Manager").Preload("Managers").Preload("ITEngineers")

	// 默认只返回本地部门（排除 WX 前缀的企微同步部门），除非显式请求全部
	if c.Query("include_wx") != "true" {
		query = query.Where("code NOT LIKE 'WX%'")
	}

	var departments []model.Department
	query.Order("id ASC").Find(&departments)
	model.AssignDepartmentFullPaths(departments)

	for i := range departments {
		if departments[i].Manager != nil {
			departments[i].Manager.IDStr = strconv.FormatInt(departments[i].Manager.ID, 10)
		}
		for j := range departments[i].Managers {
			departments[i].Managers[j].IDStr = strconv.FormatInt(departments[i].Managers[j].ID, 10)
		}
		for j := range departments[i].ITEngineers {
			departments[i].ITEngineers[j].IDStr = strconv.FormatInt(departments[i].ITEngineers[j].ID, 10)
		}
	}

	// 加载所有部门的角色分配
	var roleAssignments []model.DepartmentRoleAssignment
	model.DB.Preload("User").Preload("User.Department").Find(&roleAssignments)

	// 按部门ID和角色分组
	rolesByDept := make(map[int64]map[string][]model.User)
	for _, ra := range roleAssignments {
		if ra.User == nil {
			continue
		}
		if rolesByDept[ra.DepartmentID] == nil {
			rolesByDept[ra.DepartmentID] = make(map[string][]model.User)
		}
		user := *ra.User
		user.IDStr = strconv.FormatInt(user.ID, 10)
		rolesByDept[ra.DepartmentID][ra.Role] = append(rolesByDept[ra.DepartmentID][ra.Role], user)
	}

	type DepartmentWithStats struct {
		model.Department
		UserCount       int                     `json:"user_count"`
		RoleAssignments map[string][]model.User `json:"role_assignments,omitempty"`
	}

	result := make([]DepartmentWithStats, len(departments))
	for i, dept := range departments {
		var userCount int64
		model.DB.Model(&model.UserDepartmentAssignment{}).Where("department_id = ?", dept.ID).Count(&userCount)
		result[i] = DepartmentWithStats{
			Department:      dept,
			UserCount:       int(userCount),
			RoleAssignments: rolesByDept[dept.ID],
		}
	}

	util.Success(c, result)
}

// UpdateDepartmentManagersRequest 更新部门负责人请求（支持多个负责人）
type UpdateDepartmentManagersRequest struct {
	ManagerIDs FlexibleStringList `json:"manager_ids"`
}

// UpdateDepartmentManagers 更新部门负责人（支持多个负责人）
func (h *UserHandler) UpdateDepartmentManagers(c *gin.Context) {
	id := c.Param("id")

	var dept model.Department
	if err := model.DB.First(&dept, id).Error; err != nil {
		util.NotFound(c, "部门不存在")
		return
	}

	var req UpdateDepartmentManagersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 转换为 int64 数组
	managerIDs, _ := req.ManagerIDs.ToInt64Slice()

	// 验证所有指定的用户是否存在
	if len(managerIDs) > 0 {
		var count int64
		model.DB.Model(&model.User{}).Where("id IN ?", managerIDs).Count(&count)
		if int(count) != len(managerIDs) {
			util.BadRequest(c, "部分用户不存在")
			return
		}
	}

	// 更新多对多关系表
	if err := model.SetDepartmentManagers(dept.ID, managerIDs); err != nil {
		util.InternalError(c, "更新部门负责人失败: "+err.Error())
		return
	}

	// 更新第一个负责人到manager_id字段（保持向后兼容）
	var managerID *int64
	if len(managerIDs) > 0 {
		managerID = &managerIDs[0]
	}

	if err := model.DB.Model(&dept).Update("manager_id", managerID).Error; err != nil {
		util.InternalError(c, "更新部门负责人失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeDeptUpdate,
		"department",
		int(dept.ID),
		dept.Name,
		fmt.Sprintf("更新部门负责人：%s（%d人）", dept.Name, len(managerIDs)),
		gin.H{
			"department_id": dept.ID,
			"manager_ids":   managerIDs,
			"manager_count": len(managerIDs),
		},
	)

	util.SuccessWithMessage(c, "部门负责人更新成功", nil)
}

// UpdateDepartmentITEngineersRequest 更新部门IT工程师请求
type UpdateDepartmentITEngineersRequest struct {
	UserIDs FlexibleStringList `json:"user_ids"`
}

// UpdateDepartmentITEngineers 更新二级部门IT工程师
func (h *UserHandler) UpdateDepartmentITEngineers(c *gin.Context) {
	id := c.Param("id")

	var dept model.Department
	if err := model.DB.Preload("Parent").First(&dept, id).Error; err != nil {
		util.NotFound(c, "部门不存在")
		return
	}
	var req UpdateDepartmentITEngineersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	userIDs, _ := req.UserIDs.ToInt64Slice()
	if len(userIDs) > 0 {
		var count int64
		model.DB.Model(&model.User{}).Where("id IN ?", userIDs).Count(&count)
		if int(count) != len(userIDs) {
			util.BadRequest(c, "部分用户不存在")
			return
		}
	}

	if err := model.SetDepartmentITEngineers(dept.ID, userIDs); err != nil {
		util.InternalError(c, "更新部门IT工程师失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeDeptUpdate,
		"department",
		int(dept.ID),
		dept.Name,
		fmt.Sprintf("更新部门IT工程师：%s（%d人）", dept.Name, len(userIDs)),
		gin.H{
			"department_id": dept.ID,
			"user_ids":      userIDs,
			"user_count":    len(userIDs),
		},
	)

	util.SuccessWithMessage(c, "部门IT工程师更新成功", nil)
}

// UpdateDepartmentRolesRequest 更新部门角色分配请求
type UpdateDepartmentRolesRequest struct {
	Role    string             `json:"role"`
	UserIDs FlexibleStringList `json:"user_ids"`
}

// UpdateDepartmentRoles 更新部门的角色分配
func (h *UserHandler) UpdateDepartmentRoles(c *gin.Context) {
	id := c.Param("id")

	var dept model.Department
	if err := model.DB.Preload("Parent").First(&dept, id).Error; err != nil {
		util.NotFound(c, "部门不存在")
		return
	}

	var req UpdateDepartmentRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	role := strings.TrimSpace(req.Role)
	if role == "" {
		util.BadRequest(c, "角色不能为空")
		return
	}

	// 验证角色类型：只允许采购、资产管理员、IT工程师、财务
	validRoles := []string{model.RolePurchase, model.RoleAssetAdmin, model.RoleITEngineer, model.RoleFinance}
	if role == model.RoleAdmin {
		// admin只能在一级部门设置
		if dept.ParentID != nil && *dept.ParentID != 0 {
			util.BadRequest(c, "管理员角色只能在一级部门设置")
			return
		}
		validRoles = append(validRoles, model.RoleAdmin)
	}
	isValid := false
	for _, r := range validRoles {
		if r == role {
			isValid = true
			break
		}
	}
	if !isValid {
		util.BadRequest(c, "不支持的角色类型")
		return
	}

	userIDs, _ := req.UserIDs.ToInt64Slice()
	if len(userIDs) > 0 {
		var count int64
		model.DB.Model(&model.User{}).Where("id IN ?", userIDs).Count(&count)
		if int(count) != len(userIDs) {
			util.BadRequest(c, "部分用户不存在")
			return
		}
	}

	if err := model.SetDepartmentRoleUsers(dept.ID, role, userIDs); err != nil {
		util.InternalError(c, "更新部门角色分配失败: "+err.Error())
		return
	}

	roleLabels := model.SpecialRoleLabels()
	roleLabel := roleLabels[role]
	if roleLabel == "" {
		roleLabel = role
	}

	LogOperationWithDetail(
		c,
		model.OpTypeRoleAssign,
		"department",
		int(dept.ID),
		dept.Name,
		fmt.Sprintf("更新部门%s的%s角色分配（%d人）", dept.Name, roleLabel, len(userIDs)),
		gin.H{
			"department_id": dept.ID,
			"role":          role,
			"user_ids":      userIDs,
			"user_count":    len(userIDs),
		},
	)

	util.SuccessWithMessage(c, "部门角色分配更新成功", nil)
}

// GetWeComDepartments 获取企业微信部门列表
func (h *UserHandler) GetWeComDepartments(c *gin.Context) {
	idStr := c.DefaultQuery("id", "1")
	deptID, err := strconv.Atoi(idStr)
	if err != nil || deptID < 0 {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	preferOnline := parseBoolQuery(c.DefaultQuery("online", "0")) || parseBoolQuery(c.DefaultQuery("refresh", "0"))

	localDepartments, localErr := loadLocalWeComDepartments()
	if localErr != nil {
		util.InternalError(c, "加载本地部门失败: "+localErr.Error())
		return
	}

	if !preferOnline && len(localDepartments) > 0 {
		scoped := filterWeComDepartmentsByRoot(localDepartments, deptID)
		util.Success(c, gin.H{
			"source":           "local",
			"department_id":    deptID,
			"total":            len(scoped),
			"departments":      scoped,
			"departments_tree": buildWeComDeptTree(scoped),
		})
		return
	}

	client, err := util.GetDefaultWeChatClient()
	if err != nil {
		if len(localDepartments) > 0 {
			scoped := filterWeComDepartmentsByRoot(localDepartments, deptID)
			util.Success(c, gin.H{
				"source":           "local",
				"department_id":    deptID,
				"total":            len(scoped),
				"departments":      scoped,
				"departments_tree": buildWeComDeptTree(scoped),
				"fallback_reason":  "企业微信未配置: " + err.Error(),
			})
			return
		}
		util.InternalError(c, "企业微信未配置: "+err.Error())
		return
	}

	resp, err := client.GetDepartmentList(deptID)
	if err != nil {
		if len(localDepartments) > 0 {
			scoped := filterWeComDepartmentsByRoot(localDepartments, deptID)
			util.Success(c, gin.H{
				"source":           "local",
				"department_id":    deptID,
				"total":            len(scoped),
				"departments":      scoped,
				"departments_tree": buildWeComDeptTree(scoped),
				"fallback_reason":  "在线获取失败，已降级本地数据: " + err.Error(),
			})
			return
		}
		util.InternalError(c, "获取企业微信部门失败: "+err.Error())
		return
	}

	util.Success(c, gin.H{
		"source":           "online",
		"department_id":    deptID,
		"total":            len(resp.Department),
		"departments":      resp.Department,
		"departments_tree": buildWeComDeptTree(resp.Department),
	})
}

func loadLocalWeComDepartments() ([]util.WeChatDepartment, error) {
	var departments []model.Department
	if err := model.DB.Select("id", "name", "code", "parent_id").Order("id ASC").Find(&departments).Error; err != nil {
		return nil, err
	}

	localToWeComID := make(map[int64]int)
	for _, dept := range departments {
		if weComID, ok := parseWeComDeptCode(dept.Code); ok {
			localToWeComID[dept.ID] = weComID
		}
	}

	if len(localToWeComID) == 0 {
		return []util.WeChatDepartment{}, nil
	}

	result := make([]util.WeChatDepartment, 0, len(localToWeComID))
	for _, dept := range departments {
		weComID, ok := localToWeComID[dept.ID]
		if !ok {
			continue
		}

		parentID := 0
		if dept.ParentID != nil {
			if mappedParentID, ok := localToWeComID[*dept.ParentID]; ok {
				parentID = mappedParentID
			}
		}

		result = append(result, util.WeChatDepartment{
			ID:       weComID,
			Name:     dept.Name,
			ParentID: parentID,
		})
	}

	sort.SliceStable(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})

	return result, nil
}

func parseWeComDeptCode(code string) (int, bool) {
	normalized := strings.TrimSpace(strings.ToUpper(code))
	if !strings.HasPrefix(normalized, "WX") {
		return 0, false
	}
	weComID, err := strconv.Atoi(strings.TrimSpace(normalized[2:]))
	if err != nil || weComID <= 0 {
		return 0, false
	}
	return weComID, true
}

func filterWeComDepartmentsByRoot(departments []util.WeChatDepartment, rootID int) []util.WeChatDepartment {
	if rootID <= 0 {
		return departments
	}

	exists := false
	for _, d := range departments {
		if d.ID == rootID {
			exists = true
			break
		}
	}
	if !exists {
		return departments
	}

	allowed := map[int]struct{}{rootID: {}}
	changed := true
	for changed {
		changed = false
		for _, d := range departments {
			if _, ok := allowed[d.ID]; ok {
				continue
			}
			if _, ok := allowed[d.ParentID]; ok {
				allowed[d.ID] = struct{}{}
				changed = true
			}
		}
	}

	filtered := make([]util.WeChatDepartment, 0, len(allowed))
	for _, d := range departments {
		if _, ok := allowed[d.ID]; ok {
			filtered = append(filtered, d)
		}
	}
	return filtered
}

// weComDeptTreeNode 用于前端展示的部门树
type weComDeptTreeNode struct {
	ID       int                 `json:"id"`
	Name     string              `json:"name"`
	ParentID int                 `json:"parent_id"`
	Children []weComDeptTreeNode `json:"children,omitempty"`
}

// buildWeComDeptTree 将企业微信部门列表构造成树形结构
func buildWeComDeptTree(depts []util.WeChatDepartment) []weComDeptTreeNode {
	if len(depts) == 0 {
		return nil
	}

	nodes := make(map[int]*weComDeptTreeNode, len(depts))
	for _, d := range depts {
		if d.ID <= 0 {
			continue
		}
		nodes[d.ID] = &weComDeptTreeNode{
			ID:       d.ID,
			Name:     d.Name,
			ParentID: d.ParentID,
			Children: []weComDeptTreeNode{},
		}
	}

	var roots []weComDeptTreeNode
	for _, d := range depts {
		if d.ID <= 0 {
			continue
		}
		node := nodes[d.ID]
		// parentID 为 0 或者不存在时认为是根节点
		parent, ok := nodes[d.ParentID]
		if d.ParentID == 0 || !ok {
			roots = append(roots, *node)
			continue
		}
		parent.Children = append(parent.Children, *node)
	}

	// 深度优先排序（按 order，再按 id 保底）
	var sortChildren func(list []weComDeptTreeNode)
	sortChildren = func(list []weComDeptTreeNode) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].ID == list[j].ID {
				return false
			}
			// 企业微信返回已按 order 排序，但仍按 ID 兜底
			return list[i].ID < list[j].ID
		})
		for idx := range list {
			if len(list[idx].Children) > 0 {
				sortChildren(list[idx].Children)
			}
		}
	}
	sortChildren(roots)
	return roots
}

// GetWeComDepartmentMembers 获取企业微信部门成员列表
func (h *UserHandler) GetWeComDepartmentMembers(c *gin.Context) {
	deptIDStr := c.Param("id")
	deptID, err := strconv.Atoi(deptIDStr)
	if err != nil || deptID <= 0 {
		util.BadRequest(c, "无效的部门ID")
		return
	}

	includeChildren := parseBoolQuery(c.DefaultQuery("include_children", "0"))

	client, err := util.GetDefaultWeChatClient()
	if err != nil {
		util.InternalError(c, "企业微信未配置: "+err.Error())
		return
	}

	deptResp, err := client.GetDepartmentList(deptID)
	if err != nil {
		util.InternalError(c, "获取企业微信部门失败: "+err.Error())
		return
	}

	departmentIDs := []int{deptID}
	if includeChildren {
		departmentIDs = collectDepartmentIDs(deptResp.Department, deptID)
	}
	if len(departmentIDs) == 0 {
		departmentIDs = []int{deptID}
	}

	userMap := make(map[string]util.WeChatSimpleUser)
	for _, id := range departmentIDs {
		memberResp, err := client.GetDepartmentSimpleList(id)
		if err != nil {
			util.InternalError(c, fmt.Sprintf("获取部门(%d)成员失败: %v", id, err))
			return
		}
		for _, user := range memberResp.UserList {
			existing, ok := userMap[user.UserID]
			if ok {
				existing.Department = mergeDepartmentIDs(existing.Department, user.Department)
				userMap[user.UserID] = existing
				continue
			}
			userMap[user.UserID] = user
		}
	}

	users := make([]util.WeChatSimpleUser, 0, len(userMap))
	for _, user := range userMap {
		sort.Ints(user.Department)
		users = append(users, user)
	}

	util.Success(c, gin.H{
		"department_id":           deptID,
		"include_children":        includeChildren,
		"selected_department_ids": departmentIDs,
		"departments":             deptResp.Department,
		"total":                   len(users),
		"users":                   users,
	})
}

func parseBoolQuery(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func collectDepartmentIDs(departments []util.WeChatDepartment, rootID int) []int {
	seen := make(map[int]struct{})
	var ids []int
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		if _, ok := seen[dept.ID]; ok {
			continue
		}
		seen[dept.ID] = struct{}{}
		ids = append(ids, dept.ID)
	}
	if rootID > 0 {
		if _, ok := seen[rootID]; !ok {
			ids = append([]int{rootID}, ids...)
		}
	}
	return ids
}

func mergeDepartmentIDs(existing, addition []int) []int {
	seen := make(map[int]struct{}, len(existing))
	for _, id := range existing {
		if id <= 0 {
			continue
		}
		seen[id] = struct{}{}
	}
	for _, id := range addition {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		existing = append(existing, id)
		seen[id] = struct{}{}
	}
	return existing
}

// SyncWeComUsersRequest 同步企业微信成员请求体
type SyncWeComUsersRequest struct {
	DepartmentID    int    `json:"department_id" binding:"required"`
	IncludeChildren bool   `json:"include_children"`
	DefaultRole     string `json:"default_role"`
	DefaultStatus   string `json:"default_status"`
}

// SyncWeComUsers 将企业微信成员同步到本地用户表
func (h *UserHandler) SyncWeComUsers(c *gin.Context) {
	var req SyncWeComUsersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.DepartmentID <= 0 {
		util.BadRequest(c, "部门ID必须大于0")
		return
	}

	result, err := service.SyncWeComUsersDirect(req.DepartmentID, req.IncludeChildren, req.DefaultRole, req.DefaultStatus)
	if err != nil {
		util.InternalError(c, err.Error())
		return
	}

	deptName := fmt.Sprintf("企业微信部门#%d", req.DepartmentID)
	var localDept model.Department
	if err := model.DB.Where("code = ?", fmt.Sprintf("WX%d", req.DepartmentID)).First(&localDept).Error; err == nil {
		if strings.TrimSpace(localDept.Name) != "" {
			deptName = localDept.Name
		}
	}

	LogOperationWithDetail(
		c,
		model.OpTypeWeComSyncUsers,
		"wecom_department",
		req.DepartmentID,
		deptName,
		fmt.Sprintf("同步企微成员：部门 %s（同步 %d，更新 %d，恢复 %d，跳过 %d）", deptName, result.Synced, result.Updated, result.Restored, result.Skipped),
		gin.H{
			"department_id":    req.DepartmentID,
			"include_children": req.IncludeChildren,
			"default_role":     req.DefaultRole,
			"default_status":   req.DefaultStatus,
			"synced":           result.Synced,
			"updated":          result.Updated,
			"restored":         result.Restored,
			"skipped":          result.Skipped,
			"local_department_id": func() interface{} {
				if localDept.ID > 0 {
					return localDept.ID
				}
				return nil
			}(),
		},
	)

	util.SuccessWithMessage(c, "同步完成", result)
}

// GetCurrentUserDepartments 获取当前用户所属部门列表
func (h *UserHandler) GetCurrentUserDepartments(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	departments, err := model.GetUserAllDepartments(userID)
	if err != nil {
		util.InternalError(c, err.Error())
		return
	}
	c.JSON(200, gin.H{"data": departments})
}
