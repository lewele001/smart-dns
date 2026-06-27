package ratelimit

import (
	"sync"
	"time"
)

// Limiter 速率限制器（令牌桶算法）
type Limiter struct {
	enabled     bool
	limitPerSec int
	buckets     map[string]*bucket
	mu          sync.RWMutex
	cleanupDone chan struct{}
}

// bucket 令牌桶
type bucket struct {
	tokens     int
	lastRefill time.Time
	mu         sync.Mutex
}

// NewLimiter 创建速率限制器
func NewLimiter(enabled bool, limitPerSec int) *Limiter {
	l := &Limiter{
		enabled:     enabled,
		limitPerSec: limitPerSec,
		buckets:     make(map[string]*bucket),
		cleanupDone: make(chan struct{}),
	}

	if enabled {
		go l.cleanupLoop()
	}

	return l
}

// Allow 检查是否允许请求
func (l *Limiter) Allow(clientIP string) bool {
	if !l.enabled {
		return true
	}

	l.mu.Lock()
	b, ok := l.buckets[clientIP]
	if !ok {
		b = &bucket{
			tokens:     l.limitPerSec,
			lastRefill: time.Now(),
		}
		l.buckets[clientIP] = b
	}
	l.mu.Unlock()

	b.mu.Lock()
	defer b.mu.Unlock()

	// 补充令牌
	now := time.Now()
	elapsed := now.Sub(b.lastRefill)
	tokensToAdd := int(elapsed.Seconds() * float64(l.limitPerSec))

	if tokensToAdd > 0 {
		b.tokens += tokensToAdd
		if b.tokens > l.limitPerSec {
			b.tokens = l.limitPerSec
		}
		b.lastRefill = now
	}

	// 消耗令牌
	if b.tokens > 0 {
		b.tokens--
		return true
	}

	return false
}

// cleanupLoop 定期清理过期的bucket
func (l *Limiter) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.cleanup()
		case <-l.cleanupDone:
			return
		}
	}
}

// cleanup 清理1小时未使用的bucket
func (l *Limiter) cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	threshold := 1 * time.Hour

	for ip, b := range l.buckets {
		b.mu.Lock()
		if now.Sub(b.lastRefill) > threshold {
			delete(l.buckets, ip)
		}
		b.mu.Unlock()
	}
}

// Stop 停止速率限制器
func (l *Limiter) Stop() {
	if l.enabled {
		close(l.cleanupDone)
	}
}

// GetStats 获取统计信息
func (l *Limiter) GetStats() map[string]interface{} {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return map[string]interface{}{
		"enabled":       l.enabled,
		"limit_per_sec": l.limitPerSec,
		"tracked_ips":   len(l.buckets),
	}
}
