// Package auth 提供内网面板的简单认证：密码登录 + 内存会话 Cookie。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"github.com/fanling1970/123panel/internal/config"
	"github.com/gin-gonic/gin"
)

const CookieName = "panel_session"

type Service struct {
	mu       sync.Mutex
	cfg      *config.Config
	sessions map[string]time.Time
	secret   []byte
}

func New(cfg *config.Config) (*Service, error) {
	s := &Service{cfg: cfg, sessions: map[string]time.Time{}}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	s.secret = b
	go s.gcLoop()
	return s, nil
}

func (s *Service) gcLoop() {
	for {
		time.Sleep(10 * time.Minute)
		now := time.Now()
		s.mu.Lock()
		for k, v := range s.sessions {
			if now.Sub(v) > 24*time.Hour {
				delete(s.sessions, k)
			}
		}
		s.mu.Unlock()
	}
}

// Login 校验密码，成功返回会话 token
func (s *Service) Login(password string) (string, bool) {
	// 常量时间比较，长度不同会返回 0（拒绝）
	if subtle.ConstantTimeCompare([]byte(password), []byte(s.cfg.Password)) != 1 {
		return "", false
	}
	token := newToken(s.secret)
	s.mu.Lock()
	s.sessions[token] = time.Now()
	s.mu.Unlock()
	return token, true
}

func (s *Service) Logout(token string) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

func (s *Service) valid(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[token]
	if !ok {
		return false
	}
	if time.Since(exp) > 24*time.Hour {
		delete(s.sessions, token)
		return false
	}
	return true
}

// Middleware 校验 Cookie 中的会话
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path == "/api/login" || path == "/api/logout" {
			c.Next()
			return
		}
		cookie, err := c.Cookie(CookieName)
		if err != nil || !s.valid(cookie) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
			return
		}
		c.Next()
	}
}

// SetCookie 写入会话 Cookie
func (s *Service) SetCookie(c *gin.Context, token string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CookieName, token, 86400, "/", "", false, true)
}

func newToken(secret []byte) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	mac := hmac.New(sha256.New, secret)
	mac.Write(b)
	return hex.EncodeToString(mac.Sum(nil))
}