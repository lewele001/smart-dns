package admin

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookieName = "admin_session"
	sessionTTL        = 24 * time.Hour
)

type sessionEntry struct {
	expiry time.Time
}

// AuthManager 管理登录 session
type AuthManager struct {
	username string
	password string
	sessions sync.Map // token string -> sessionEntry
}

func NewAuthManager(username, password string) *AuthManager {
	am := &AuthManager{username: username, password: password}
	go am.cleanupLoop()
	return am
}

// CreateSession 验证凭据，返回新 session token
func (am *AuthManager) CreateSession(username, password string) (string, error) {
	if username != am.username || password != am.password {
		return "", fmt.Errorf("invalid credentials")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}
	token := hex.EncodeToString(b)
	am.sessions.Store(token, sessionEntry{expiry: time.Now().Add(sessionTTL)})
	return token, nil
}

// ValidateSession 检查 token 是否有效且未过期
func (am *AuthManager) ValidateSession(token string) bool {
	v, ok := am.sessions.Load(token)
	if !ok {
		return false
	}
	entry := v.(sessionEntry)
	if time.Now().After(entry.expiry) {
		am.sessions.Delete(token)
		return false
	}
	return true
}

// DeleteSession 删除 session（注销）
func (am *AuthManager) DeleteSession(token string) {
	am.sessions.Delete(token)
}

// Middleware 认证中间件，未登录返回 401
func (am *AuthManager) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || !am.ValidateSession(cookie.Value) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// cleanupLoop 每小时清理过期 session
func (am *AuthManager) cleanupLoop() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		am.sessions.Range(func(k, v interface{}) bool {
			if now.After(v.(sessionEntry).expiry) {
				am.sessions.Delete(k)
			}
			return true
		})
	}
}
