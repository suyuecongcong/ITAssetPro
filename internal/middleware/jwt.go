package middleware

import (
	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// jwtAuthCacheTTL is the TTL for the in-process auth-resolution cache.
// Sessions change rarely; this short TTL keeps stale-state windows small
// while eliminating the per-request session+user DB roundtrips that make
// this middleware a load/DoS amplifier when traffic spikes.
const jwtAuthCacheTTL = 30 * time.Second

type jwtAuthCacheEntry struct {
	userID    int64
	username  string
	role      string
	roles     []string
	expiresAt time.Time
	updatedAt time.Time
	cachedAt  time.Time
}

var (
	jwtAuthCacheMu sync.RWMutex
	jwtAuthCache   = make(map[string]jwtAuthCacheEntry)
)

func hashJWTToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func lookupJWTAuthCache(tokenHash string) (jwtAuthCacheEntry, bool) {
	jwtAuthCacheMu.RLock()
	entry, ok := jwtAuthCache[tokenHash]
	jwtAuthCacheMu.RUnlock()
	if !ok {
		return jwtAuthCacheEntry{}, false
	}
	// Honor both cache TTL and the underlying session's DB-side expiry.
	// If the session expires earlier than the cache TTL, evict now so a
	// revoked token cannot be served from cache past its real lifetime.
	if time.Since(entry.cachedAt) > jwtAuthCacheTTL || time.Now().After(entry.expiresAt) {
		jwtAuthCacheMu.Lock()
		delete(jwtAuthCache, tokenHash)
		jwtAuthCacheMu.Unlock()
		return jwtAuthCacheEntry{}, false
	}
	return entry, true
}

func storeJWTAuthCache(tokenHash string, entry jwtAuthCacheEntry) {
	entry.cachedAt = time.Now()
	jwtAuthCacheMu.Lock()
	jwtAuthCache[tokenHash] = entry
	jwtAuthCacheMu.Unlock()
}

func invalidateJWTAuthCache(token string) {
	jwtAuthCacheMu.Lock()
	delete(jwtAuthCache, hashJWTToken(token))
	jwtAuthCacheMu.Unlock()
}

// InvalidateJWTAuthCache 供登出/主动失效时清除 in-process 缓存。
func InvalidateJWTAuthCache(token string) {
	if token == "" {
		return
	}
	invalidateJWTAuthCache(token)
}

// JWTAuth JWT认证中间件

func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractToken(c)

		if token == "" {
			if abortAIChatStreamAuthentication(c, "JWT token is missing") {
				return
			}
			// 如果是页面请求，重定向到登录页
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "请先登录")
			c.Abort()
			return
		}

		// 先尝试 in-process 缓存命中，避免每次都打 DB 校验 session/user/role。
		tokenHash := hashJWTToken(token)
		if entry, ok := lookupJWTAuthCache(tokenHash); ok {
			c.Set("user_id", entry.userID)
			c.Set("username", entry.username)
			c.Set("role", entry.role)
			c.Set("roles", entry.roles)
			c.Next()
			return
		}

		claims, err := util.ParseToken(token)
		if err != nil {
			if abortAIChatStreamAuthentication(c, "JWT token is invalid") {
				return
			}
			// 如果是页面请求，重定向到登录页
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}

		// 数据库侧校验 token 是否仍然有效/未注销
		session, err := model.GetActiveSessionToken(token)
		if err != nil {
			if abortAIChatStreamAuthentication(c, "JWT session is unavailable") {
				return
			}
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}
		if session.UserID != claims.UserID {
			if abortAIChatStreamAuthentication(c, "JWT session user does not match") {
				return
			}
			// 异常场景，直接拒绝
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "登录态异常，请重新登录")
			c.Abort()
			return
		}
		// 额外兜底：若数据库记录的过期时间已到，视为无效
		if time.Now().After(session.ExpiresAt) {
			if abortAIChatStreamAuthentication(c, "JWT session is expired") {
				return
			}
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}

		// 闲置超时处理
		idleTimeout := getIdleTimeoutMinutes()
		if idleTimeout > 0 && time.Since(session.UpdatedAt) > time.Duration(idleTimeout)*time.Minute {
			_ = model.RevokeSessionToken(token)
			invalidateJWTAuthCache(token)
			if abortAIChatStreamAuthentication(c, "JWT session is idle") {
				return
			}
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}

		// 校验用户是否仍然存在且可用
		var user model.User
		if err := model.DB.First(&user, claims.UserID).Error; err != nil || !user.IsActive() {
			if abortAIChatStreamAuthentication(c, "JWT user is unavailable") {
				return
			}
			if strings.Contains(c.GetHeader("Accept"), "text/html") {
				c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			util.Unauthorized(c, "请重新登录")
			c.Abort()
			return
		}

		// 计算角色列表（含数据库分配与基础角色），并存入上下文
		roles, roleErr := resolveRolesForAuthentication(&user)
		if roleErr != nil {
			if abortAIChatStreamAuthentication(c, "JWT roles are unavailable") {
				return
			}
			util.Unauthorized(c, "请重新登录")
			c.Abort()
			return
		}
		currentRole := strings.TrimSpace(claims.Role)
		if currentRole == "" || !containsRoleValue(roles, currentRole) {
			if len(roles) > 0 {
				currentRole = roles[0]
			} else {
				currentRole = model.RoleEmployee
			}
		}
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", currentRole)
		c.Set("roles", roles)
		storeJWTAuthCache(hashJWTToken(token), jwtAuthCacheEntry{
			userID:    claims.UserID,
			username:  claims.Username,
			role:      currentRole,
			roles:     roles,
			expiresAt: session.ExpiresAt,
			updatedAt: session.UpdatedAt,
		})
		_ = model.TouchSessionToken(token)
		c.Next()
	}
}

// OptionalJWT 可选JWT中间件：存在有效token则注入用户信息，缺失或无效时忽略
func OptionalJWT() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractToken(c)
		if token == "" {
			c.Next()
			return
		}

		claims, err := util.ParseToken(token)
		if err != nil {
			c.Next()
			return
		}

		session, err := model.GetActiveSessionToken(token)
		if err != nil || session.UserID != claims.UserID || time.Now().After(session.ExpiresAt) {
			c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
			c.Next()
			return
		}
		idleTimeout := getIdleTimeoutMinutes()
		if idleTimeout > 0 && time.Since(session.UpdatedAt) > time.Duration(idleTimeout)*time.Minute {
			_ = model.RevokeSessionToken(token)
			invalidateJWTAuthCache(token)
			c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
			c.Next()
			return
		}

		var user model.User
		if err := model.DB.First(&user, claims.UserID).Error; err != nil || !user.IsActive() {
			c.SetCookie("token", "", -1, "/", "", config.GetConfig().Server.Mode == "release", true)
			c.Next()
			return
		}

		roles := buildUserRoles(&user)
		currentRole := strings.TrimSpace(claims.Role)
		if currentRole == "" || !containsRoleValue(roles, currentRole) {
			if len(roles) > 0 {
				currentRole = roles[0]
			} else {
				currentRole = model.RoleEmployee
			}
		}

		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", currentRole)
		c.Set("roles", roles)
		_ = model.TouchSessionToken(token)
		c.Next()
	}
}

func containsRoleValue(roles []string, role string) bool {
	role = strings.TrimSpace(role)
	if role == "" {
		return false
	}
	for _, current := range roles {
		if strings.TrimSpace(current) == role {
			return true
		}
	}
	return false
}

var (
	idleTimeoutCache    int
	idleTimeoutCachedAt time.Time
)

func getIdleTimeoutMinutes() int {
	if time.Since(idleTimeoutCachedAt) < time.Minute {
		return idleTimeoutCache
	}
	val, err := model.GetSettingValue("permission.idle_timeout_minutes")
	if err != nil {
		return idleTimeoutCache
	}
	minutes, _ := strconv.Atoi(strings.TrimSpace(val))
	if minutes < 0 {
		minutes = 0
	}
	idleTimeoutCache = minutes
	idleTimeoutCachedAt = time.Now()
	return minutes
}

// RoleAuth 角色权限中间件
func RoleAuth(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		rolesVal, hasRoles := c.Get("roles")
		roleVal, hasRole := c.Get("role")
		if !hasRoles && !hasRole {
			util.Unauthorized(c, "请先登录")
			c.Abort()
			return
		}

		// 构造角色列表，优先使用上下文中的多角色信息
		var roles []string
		if list, ok := rolesVal.([]string); ok {
			roles = list
		}
		if len(roles) == 0 && hasRole {
			if r, ok := roleVal.(string); ok && r != "" {
				roles = []string{r}
			}
		}

		allowed := false
		for _, r := range allowedRoles {
			for _, userRole := range roles {
				if userRole == r {
					allowed = true
					break
				}
			}
			if allowed {
				break
			}
		}

		if !allowed {
			util.Forbidden(c, "无权限访问")
			c.Abort()
			return
		}

		c.Next()
	}
}

// GetCurrentUser 获取当前登录用户
func GetCurrentUser(c *gin.Context) (*model.User, error) {
	userID, exists := c.Get("user_id")
	if !exists {
		return nil, nil
	}

	var user model.User
	if err := model.DB.First(&user, userID).Error; err != nil {
		return nil, err
	}

	return &user, nil
}

// GetCurrentUserID 获取当前用户ID
func GetCurrentUserID(c *gin.Context) int64 {
	userID, exists := c.Get("user_id")
	if !exists {
		return 0
	}
	id, _ := userID.(int64)
	return id
}

// GetCurrentRole 获取当前用户角色
func GetCurrentRole(c *gin.Context) string {
	role, exists := c.Get("role")
	if !exists {
		return ""
	}
	roleName, _ := role.(string)
	return roleName
}

// GetCurrentRoles 获取当前用户的全部角色集合（可能包含多个）
func GetCurrentRoles(c *gin.Context) []string {
	if roles, ok := c.Get("roles"); ok {
		if list, ok := roles.([]string); ok {
			return list
		}
	}
	// 兜底返回单一角色
	r := GetCurrentRole(c)
	if r == "" {
		return nil
	}
	return []string{r}
}

// HasRole 判断当前用户是否拥有指定角色（支持多角色并集）
func HasRole(c *gin.Context, role string) bool {
	// 优先检查多角色列表
	if roles, ok := c.Get("roles"); ok {
		if list, ok := roles.([]string); ok {
			for _, r := range list {
				if r == role {
					return true
				}
			}
		}
	}
	// 兜底检查当前生效角色
	return GetCurrentRole(c) == role
}

func buildUserRoles(user *model.User) []string {
	roles, err := resolveRolesForAuthentication(user)
	if err != nil {
		return []string{model.RoleEmployee}
	}
	return roles
}

var errRoleResolutionFailed = errors.New("resolve user roles")

func resolveRolesForAuthentication(user *model.User) ([]string, error) {
	roles, err := model.ResolveUserRoles(user)
	if err != nil {
		return nil, errors.Join(errRoleResolutionFailed, err)
	}
	return roles, nil
}

func extractToken(c *gin.Context) string {
	var token string

	if cookie, err := c.Cookie("token"); err == nil && cookie != "" {
		token = cookie
	}

	if token == "" {
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && parts[0] == "Bearer" {
				token = parts[1]
			}
		}
	}

	return token
}
