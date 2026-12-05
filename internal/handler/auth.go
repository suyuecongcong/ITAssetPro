package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// AuthHandler 认证处理器
type AuthHandler struct{}

// NewAuthHandler 创建认证处理器
func NewAuthHandler() *AuthHandler {
	return &AuthHandler{}
}

// LoginPage 登录页面
func (h *AuthHandler) LoginPage(c *gin.Context) {
	wecomEnabled := false
	// 普通访问不再自动跳转企业微信，仅卡片/回调场景自动登录
	wecomAuto := false
	wecomOAuth := true
	wecomWeb := true
	passwordEnabled := isPasswordEnabled()
	cfg := config.GetConfig()
	if cfg.WeChat.CorpID != "" && cfg.WeChat.Secret != "" && cfg.WeChat.AgentID != 0 {
		wecomEnabled = true
		if oauthVal, err := model.GetSettingValue("wecom.oauth_login"); err == nil && strings.TrimSpace(oauthVal) != "" {
			val := strings.TrimSpace(strings.ToLower(oauthVal))
			wecomOAuth = val == "1" || val == "true" || val == "yes" || val == "on" || val == "enabled"
		}
		if webVal, err := model.GetSettingValue("wecom.web_login"); err == nil && strings.TrimSpace(webVal) != "" {
			val := strings.TrimSpace(strings.ToLower(webVal))
			wecomWeb = val == "1" || val == "true" || val == "yes" || val == "on" || val == "enabled"
		}
	}
	c.HTML(http.StatusOK, "login.html", gin.H{
		"title":             util.TitleWithSystemName("登录"),
		"wecom_enabled":     wecomEnabled,
		"wecom_auto_login":  wecomAuto,
		"wecom_oauth":       wecomOAuth,
		"wecom_web_login":   wecomWeb,
		"wecom_agent_ready": wecomEnabled,
		"password_enabled":  passwordEnabled,
	})
}

// LoginRequest 登录请求
type LoginRequest struct {
	Username string `json:"username" form:"username" binding:"required"`
	Password string `json:"password" form:"password" binding:"required"`
	Role     string `json:"role" form:"role"`
}

// Login 登录接口
func (h *AuthHandler) Login(c *gin.Context) {
	if !isPasswordEnabled() {
		util.Error(c, http.StatusForbidden, "已关闭密码登录，请使用企业微信登录")
		return
	}
	var req LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		util.BadRequest(c, "用户名和密码不能为空")
		return
	}

	// 查询用户
	var user model.User
	if err := model.DB.Where("username = ?", req.Username).First(&user).Error; err != nil {
		middleware.LoginRateLimiter.RecordFailure(c.ClientIP())
		util.Error(c, 401, "用户名或密码错误")
		return
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		middleware.LoginRateLimiter.RecordFailure(c.ClientIP())
		util.Error(c, 401, "用户名或密码错误")
		return
	}

	// 检查用户状态
	if !user.IsActive() {
		util.Error(c, 403, "账号已被禁用")
		return
	}

	// 计算可选角色并确定生效角色：默认使用系统优先级最高的角色，无需用户选择
	availableRoles := collectAvailableRoles(&user)
	selectedRole := strings.TrimSpace(req.Role)
	effectiveRole := determineEffectiveRole(&user)
	if selectedRole != "" && containsRole(availableRoles, selectedRole) {
		effectiveRole = selectedRole
	}

	// 生成Token
	cfg := config.GetConfig()
	token, err := util.GenerateToken(user.ID, user.Username, effectiveRole, cfg.JWT.ExpireHours)
	if err != nil {
		util.InternalError(c, "生成Token失败")
		return
	}

	// 记录会话到数据库
	if err := model.CreateSessionToken(token, user.ID, time.Now().Add(time.Duration(cfg.JWT.ExpireHours)*time.Hour)); err != nil {
		util.InternalError(c, "保存登录会话失败")
		return
	}

	// 设置Cookie
	c.SetCookie("token", token, cfg.JWT.ExpireHours*3600, "/", "", cfg.Server.Mode == "release", true)

	// 写入登录日志（登录成功时记录）
	c.Set("user_id", user.ID)
	c.Set("role", effectiveRole)
	LogOperationWithDetail(
		c,
		model.OpTypeLogin,
		"user",
		user.ID,
		user.Username,
		"用户登录："+user.Username,
		gin.H{
			"user_id":    user.ID,
			"username":   user.Username,
			"real_name":  user.RealName,
			"role":       effectiveRole,
			"roles":      availableRoles,
			"login_type": "password",
		},
	)

	if c.GetHeader("HX-Request") == "true" {
		c.Header("HX-Redirect", "/dashboard")
	}

	util.Success(c, gin.H{
		"user": gin.H{
			"id":        user.ID,
			"username":  user.Username,
			"real_name": user.RealName,
			"role":      effectiveRole,
			"roles":     availableRoles,
		},
		"redirect_url": "/dashboard",
	})
}

// WeComLogin 发起企业微信网页授权登录
func (h *AuthHandler) WeComLogin(c *gin.Context) {
	client, err := util.GetDefaultWeChatClient()
	if err != nil || client == nil {
		util.Error(c, http.StatusBadRequest, "未配置企业微信参数")
		return
	}

	baseURL := getPublicBaseURL()
	callbackURL := fmt.Sprintf("%s/login/wecom/callback", strings.TrimRight(baseURL, "/"))
	state := generateStateToken()
	c.SetCookie("wecom_state", state, 600, "/", "", false, true)
	authURL, err := client.BuildOAuthURL(callbackURL, state, "snsapi_base")
	if err != nil {
		util.InternalError(c, "生成授权链接失败")
		return
	}
	c.Redirect(http.StatusFound, authURL)
}

// WeComCallback 企业微信网页授权回调
func (h *AuthHandler) WeComCallback(c *gin.Context) {
	code := strings.TrimSpace(c.Query("code"))
	state := strings.TrimSpace(c.Query("state"))
	if code == "" || state == "" {
		util.BadRequest(c, "缺少code或state")
		return
	}
	stateCookie, _ := c.Cookie("wecom_state")
	if stateCookie == "" || stateCookie != state {
		util.Unauthorized(c, "state不匹配，请重试")
		return
	}
	// 清理一次性 state
	c.SetCookie("wecom_state", "", -1, "/", "", false, true)

	client, err := util.GetDefaultWeChatClient()
	if err != nil || client == nil {
		util.Error(c, http.StatusBadRequest, "未配置企业微信参数")
		return
	}
	wecomUserID, err := client.GetUserIDByCode(code)
	if err != nil {
		util.Error(c, http.StatusUnauthorized, "获取企业微信用户失败: "+err.Error())
		return
	}

	user, ok := resolveUserByWeComID(wecomUserID)
	if !ok || user == nil {
		util.Unauthorized(c, "未找到对应的系统用户")
		return
	}
	if !user.IsActive() {
		util.Error(c, 403, "账号已被禁用")
		return
	}

	availableRoles := collectAvailableRoles(user)
	effectiveRole := determineEffectiveRole(user)

	cfg := config.GetConfig()
	token, err := util.GenerateToken(user.ID, user.Username, effectiveRole, cfg.JWT.ExpireHours)
	if err != nil {
		util.InternalError(c, "生成Token失败")
		return
	}
	if err := model.CreateSessionToken(token, user.ID, time.Now().Add(time.Duration(cfg.JWT.ExpireHours)*time.Hour)); err != nil {
		util.InternalError(c, "保存登录会话失败")
		return
	}
	c.SetCookie("token", token, cfg.JWT.ExpireHours*3600, "/", "", cfg.Server.Mode == "release", true)

	c.Set("user_id", user.ID)
	c.Set("role", effectiveRole)
	LogOperationWithDetail(
		c,
		model.OpTypeLogin,
		"user",
		user.ID,
		user.Username,
		"用户登录："+user.Username,
		gin.H{
			"user_id":    user.ID,
			"username":   user.Username,
			"real_name":  user.RealName,
			"role":       effectiveRole,
			"roles":      availableRoles,
			"login_type": "wecom",
		},
	)

	c.Redirect(http.StatusFound, "/dashboard")
}

// WeComWebLogin 企业微信网页登录（扫码）入口
func (h *AuthHandler) WeComWebLogin(c *gin.Context) {
	client, err := util.GetDefaultWeChatClient()
	if err != nil || client == nil {
		util.Error(c, http.StatusBadRequest, "未配置企业微信参数")
		return
	}

	baseURL := getPublicBaseURL()
	callbackURL := fmt.Sprintf("%s/login/wecom/web/callback", strings.TrimRight(baseURL, "/"))
	state := generateStateToken()
	c.SetCookie("wecom_web_state", state, 600, "/", "", false, true)
	authURL, err := client.BuildWebLoginURL(callbackURL, state)
	if err != nil {
		util.InternalError(c, "生成扫码登录链接失败")
		return
	}
	c.Redirect(http.StatusFound, authURL)
}

// WeComWebCallback 企业微信网页登录回调
func (h *AuthHandler) WeComWebCallback(c *gin.Context) {
	code := strings.TrimSpace(c.Query("code"))
	if code == "" {
		// 一些场景返回 auth_code 字段
		code = strings.TrimSpace(c.Query("auth_code"))
	}
	state := strings.TrimSpace(c.Query("state"))
	if code == "" || state == "" {
		util.BadRequest(c, "缺少code或state")
		return
	}
	stateCookie, _ := c.Cookie("wecom_web_state")
	if stateCookie == "" || stateCookie != state {
		util.Unauthorized(c, "state不匹配，请重试")
		return
	}
	c.SetCookie("wecom_web_state", "", -1, "/", "", false, true)

	client, err := util.GetDefaultWeChatClient()
	if err != nil || client == nil {
		util.Error(c, http.StatusBadRequest, "未配置企业微信参数")
		return
	}
	wecomUserID, err := client.GetUserIDByCode(code)
	if err != nil {
		util.Error(c, http.StatusUnauthorized, "获取企业微信用户失败: "+err.Error())
		return
	}
	h.loginWithWeComUser(c, wecomUserID)
}

// 复用登录流程
func (h *AuthHandler) loginWithWeComUser(c *gin.Context, wecomUserID string) {
	user, ok := resolveUserByWeComID(wecomUserID)
	if !ok || user == nil {
		util.Unauthorized(c, "未找到对应的系统用户")
		return
	}
	if !user.IsActive() {
		util.Error(c, 403, "账号已被禁用")
		return
	}

	availableRoles := collectAvailableRoles(user)
	effectiveRole := determineEffectiveRole(user)

	cfg := config.GetConfig()
	token, err := util.GenerateToken(user.ID, user.Username, effectiveRole, cfg.JWT.ExpireHours)
	if err != nil {
		util.InternalError(c, "生成Token失败")
		return
	}
	if err := model.CreateSessionToken(token, user.ID, time.Now().Add(time.Duration(cfg.JWT.ExpireHours)*time.Hour)); err != nil {
		util.InternalError(c, "保存登录会话失败")
		return
	}
	c.SetCookie("token", token, cfg.JWT.ExpireHours*3600, "/", "", cfg.Server.Mode == "release", true)

	c.Set("user_id", user.ID)
	c.Set("role", effectiveRole)
	LogOperationWithDetail(
		c,
		model.OpTypeLogin,
		"user",
		user.ID,
		user.Username,
		"用户登录："+user.Username,
		gin.H{
			"user_id":    user.ID,
			"username":   user.Username,
			"real_name":  user.RealName,
			"role":       effectiveRole,
			"roles":      availableRoles,
			"login_type": "wecom",
		},
	)

	c.Redirect(http.StatusFound, "/dashboard")
}

// Logout 登出
func (h *AuthHandler) Logout(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)
	// 取出 token 用于注销
	tokenStr, _ := c.Cookie("token")
	if userID > 0 {
		if err := service.InvalidateUserPendingProposals(c.Request.Context(), model.DB, userID); err != nil {
			util.InternalError(c, "登出失败")
			return
		}
		LogOperationWithDetail(
			c,
			model.OpTypeLogout,
			"user",
			userID,
			"-",
			"用户登出",
			gin.H{
				"user_id": userID,
				"role":    role,
			},
		)
	}

	// 标记数据库中的会话为注销
	if tokenStr != "" {
		_ = model.RevokeSessionToken(tokenStr)
		middleware.InvalidateJWTAuthCache(tokenStr)
	}

	cfg := config.GetConfig()
	c.SetCookie("token", "", -1, "/", "", cfg.Server.Mode == "release", true)

	// 判断是否是HTMX请求
	if c.GetHeader("HX-Request") == "true" {
		c.Header("HX-Redirect", "/login")
		c.Status(http.StatusOK)
		return
	}

	c.Redirect(http.StatusFound, "/login")
}

// GetCurrentUser 获取当前用户信息
func (h *AuthHandler) GetCurrentUser(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var user model.User
	if err := model.DB.Preload("Department").First(&user, userID).Error; err != nil {
		util.NotFound(c, "用户不存在")
		return
	}

	util.Success(c, gin.H{
		"id":         user.ID,
		"username":   user.Username,
		"real_name":  user.RealName,
		"email":      user.Email,
		"phone":      user.Phone,
		"role":       determineEffectiveRole(&user),
		"roles":      collectAvailableRoles(&user),
		"department": user.Department,
	})
}

// determineEffectiveRole 根据用户拥有的角色决定当前登录态角色
func determineEffectiveRole(user *model.User) string {
	roles := collectAvailableRoles(user)
	if len(roles) == 0 {
		return model.RoleEmployee
	}
	return roles[0]
}

func fetchUserRoles(user *model.User) []string {
	if user == nil || user.ID <= 0 {
		return nil
	}

	seen := make(map[string]struct{})
	roles := make([]string, 0)
	appendUnique := func(values []string) {
		for _, role := range values {
			role = strings.TrimSpace(role)
			if role == "" {
				continue
			}
			if _, ok := seen[role]; ok {
				continue
			}
			seen[role] = struct{}{}
			roles = append(roles, role)
		}
	}

	if user.DepartmentID != nil && *user.DepartmentID > 0 {
		if resolvedRoles, err := model.GetUserEffectiveRolesInDepartment(user.ID, *user.DepartmentID); err == nil {
			appendUnique(resolvedRoles)
		}
	}

	if assignedRoles, err := model.GetUserAssignedDepartmentRoles(user.ID); err == nil {
		appendUnique(assignedRoles)
	}
	if assignedRoles, err := model.GetUserAssignedLocationRoles(user.ID); err == nil {
		appendUnique(assignedRoles)
	}

	return roles
}

func resolveUserByWeComID(wecomUserID string) (*model.User, bool) {
	wecomUserID = strings.TrimSpace(wecomUserID)
	if wecomUserID == "" {
		return nil, false
	}
	wecomUserIDLower := strings.ToLower(wecomUserID)

	var wxBind model.WxUser
	if err := model.DB.Where("LOWER(wx_user_id) = ?", wecomUserIDLower).First(&wxBind).Error; err == nil && wxBind.UserID > 0 {
		var user model.User
		if err := model.DB.First(&user, wxBind.UserID).Error; err == nil {
			return &user, true
		}
	}

	var user model.User
	if err := model.DB.Where("LOWER(wx_user_id) = ?", wecomUserIDLower).First(&user).Error; err == nil && user.ID > 0 {
		return &user, true
	}
	if err := model.DB.Where("LOWER(username) = ?", wecomUserIDLower).First(&user).Error; err == nil && user.ID > 0 {
		return &user, true
	}
	return nil, false
}

func collectAvailableRoles(user *model.User) []string {
	if user == nil {
		return nil
	}
	var result []string
	add := func(role string) {
		if role == "" {
			return
		}
		if !containsRole(result, role) {
			result = append(result, role)
		}
	}
	if user.Role == model.RoleAdmin {
		add(model.RoleAdmin)
	}
	assigned := fetchUserRoles(user)
	order := model.SpecialRoles()
	for _, prefer := range order {
		for _, role := range assigned {
			if role == prefer {
				add(role)
			}
		}
	}
	for _, role := range assigned {
		add(role)
	}
	// 默认每个用户都具备员工基础角色，避免特殊角色缺失员工权限视图
	add(model.RoleEmployee)
	return result
}

func containsRole(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func generateStateToken() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("state-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func getPublicBaseURL() string {
	baseURL, err := model.GetSettingValue("server.base_url")
	if err == nil {
		baseURL = strings.TrimSpace(baseURL)
	}
	if baseURL == "" {
		cfg := config.GetConfig()
		baseURL = strings.TrimSpace(cfg.Server.BaseURL)
		if baseURL == "" {
			baseURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
	}
	return strings.TrimRight(baseURL, "/")
}

func isPasswordEnabled() bool {
	val, err := model.GetSettingValue("auth.password_enabled")
	if err != nil {
		return true
	}
	val = strings.TrimSpace(strings.ToLower(val))
	if val == "" {
		return true
	}
	return val == "1" || val == "true" || val == "yes" || val == "on" || val == "enabled"
}
