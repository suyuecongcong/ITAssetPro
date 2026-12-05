package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimiter 基于IP的速率限制器（仅计数失败请求）
type RateLimiter struct {
	mu      sync.Mutex
	clients map[string]*clientInfo
	rate    int           // 最大失败次数
	window  time.Duration // 时间窗口
}

type clientInfo struct {
	failCount int
	expiryAt  time.Time
}

// NewRateLimiter 创建速率限制器
func NewRateLimiter(rate int, window time.Duration) *RateLimiter {
	limiter := &RateLimiter{
		clients: make(map[string]*clientInfo),
		rate:    rate,
		window:  window,
	}
	go limiter.cleanup()
	return limiter
}

func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		rl.mu.Lock()
		now := time.Now()
		for ip, info := range rl.clients {
			if now.After(info.expiryAt) {
				delete(rl.clients, ip)
			}
		}
		rl.mu.Unlock()
	}
}

// RecordFailure 记录一次失败尝试
func (rl *RateLimiter) RecordFailure(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	info, exists := rl.clients[ip]
	if !exists || now.After(info.expiryAt) {
		rl.clients[ip] = &clientInfo{failCount: 1, expiryAt: now.Add(rl.window)}
		return
	}
	info.failCount++
}

// IsLimited 检查IP是否已被限制
func (rl *RateLimiter) IsLimited(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	info, exists := rl.clients[ip]
	if !exists || now.After(info.expiryAt) {
		return false
	}
	return info.failCount >= rl.rate
}

// LoginRateLimiter 全局登录失败速率限制器（5次失败/分钟）
var LoginRateLimiter = NewRateLimiter(5, time.Minute)

// LoginRateLimit 登录失败速率限制中间件
func LoginRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		if LoginRateLimiter.IsLimited(ip) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "登录失败次数过多，请1分钟后重试",
			})
			return
		}
		c.Next()
	}
}

// IPRateLimit 创建基于IP的通用速率限制中间件
// maxRequests: 时间窗口内最大请求数, window: 时间窗口
func IPRateLimit(maxRequests int, window time.Duration) gin.HandlerFunc {
	limiter := NewRateLimiter(maxRequests, window)
	return func(c *gin.Context) {
		ip := c.ClientIP()
		// 记录每次请求（不区分成功失败）
		limiter.mu.Lock()
		now := time.Now()
		info, exists := limiter.clients[ip]
		if !exists || now.After(info.expiryAt) {
			limiter.clients[ip] = &clientInfo{failCount: 1, expiryAt: now.Add(window)}
			limiter.mu.Unlock()
			c.Next()
			return
		}
		info.failCount++
		if info.failCount > maxRequests {
			limiter.mu.Unlock()
			if abortAIChatActionRateLimited(c, "IP request limit exceeded") {
				return
			}
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"code":    429,
				"message": "请求过于频繁，请稍后再试",
			})
			return
		}
		limiter.mu.Unlock()
		c.Next()
	}
}
