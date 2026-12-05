package middleware

import (
	"sync"
	"time"
)

// tokenBucket 令牌桶
type tokenBucket struct {
	tokens     float64
	maxTokens  float64
	lastRefill time.Time
}

// APIRateLimiter 基于 API Key 的令牌桶限流器
type APIRateLimiter struct {
	mu       sync.Mutex
	buckets  map[int64]*tokenBucket
	stopChan chan struct{}
}

// GlobalAPIRateLimiter 全局限流器实例
var GlobalAPIRateLimiter = NewAPIRateLimiter()

// NewAPIRateLimiter 创建限流器并启动清理协程
func NewAPIRateLimiter() *APIRateLimiter {
	limiter := &APIRateLimiter{
		buckets:  make(map[int64]*tokenBucket),
		stopChan: make(chan struct{}),
	}
	go limiter.cleanup()
	return limiter
}

// Allow 检查是否允许请求通过
func (l *APIRateLimiter) Allow(keyID int64, rateLimitPerMinute int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, exists := l.buckets[keyID]
	if !exists {
		now := time.Now()
		bucket = &tokenBucket{
			tokens:     float64(rateLimitPerMinute) - 1, // 首次请求消耗 1 个
			maxTokens:  float64(rateLimitPerMinute),
			lastRefill: now,
		}
		l.buckets[keyID] = bucket
		return true
	}

	now := time.Now()
	// 按经过时间补充令牌（每分钟补充 maxTokens 个）
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	if elapsed > 0 {
		refill := (elapsed / 60.0) * bucket.maxTokens
		bucket.tokens += refill
		if bucket.tokens > bucket.maxTokens {
			bucket.tokens = bucket.maxTokens
		}
		bucket.lastRefill = now
	}

	if bucket.tokens >= 1 {
		bucket.tokens--
		return true
	}
	return false
}

// cleanup 定期清理不活跃的令牌桶
func (l *APIRateLimiter) cleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.mu.Lock()
			threshold := time.Now().Add(-10 * time.Minute)
			for id, bucket := range l.buckets {
				if bucket.lastRefill.Before(threshold) {
					delete(l.buckets, id)
				}
			}
			l.mu.Unlock()
		case <-l.stopChan:
			return
		}
	}
}
