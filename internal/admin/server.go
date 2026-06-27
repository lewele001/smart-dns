package admin

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/dns-smart-router/internal/cache"
	"github.com/dns-smart-router/internal/config"
	"github.com/dns-smart-router/internal/health"
	"github.com/dns-smart-router/internal/ratelimit"
	"github.com/dns-smart-router/internal/routing"
)

//go:embed web
var webFiles embed.FS

// Config 依赖注入配置
type Config struct {
	ListenAddr    string
	Username      string
	Password      string
	Router        *routing.Router
	HealthChecker *health.Checker
	Cache         *cache.Cache
	Limiter       *ratelimit.Limiter
	AppConfig     *config.Config
	ConfigPath    string
}

// Server Web 管理后台服务器
type Server struct {
	cfg        Config
	auth       *AuthManager
	httpServer *http.Server
	mu         sync.RWMutex
	startTime  time.Time
}

// NewServer 创建管理后台服务器
func NewServer(cfg Config) *Server {
	s := &Server{
		cfg:       cfg,
		auth:      NewAuthManager(cfg.Username, cfg.Password),
		startTime: time.Now(),
	}

	mux := http.NewServeMux()
	s.registerRoutes(mux)

	s.httpServer = &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}
	return s
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	// 静态文件服务（嵌入的 web/ 目录）
	webFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Printf("failed to sub web fs: %v", err)
		return
	}
	mux.Handle("/static/", http.FileServer(http.FS(webFS)))

	// 页面路由：未认证访问直接跳转登录
	mux.HandleFunc("/login.html", s.serveFile(webFS, "login.html"))
	mux.HandleFunc("/", s.serveIndexOrLogin(webFS))
	mux.HandleFunc("/index.html", s.serveFileAuth(webFS, "index.html"))
	mux.HandleFunc("/zones.html", s.serveFileAuth(webFS, "zones.html"))
	mux.HandleFunc("/health.html", s.serveFileAuth(webFS, "health.html"))
	mux.HandleFunc("/settings.html", s.serveFileAuth(webFS, "settings.html"))

	// API（不需认证）
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/logout", s.handleLogout)

	// API（需要认证）
	mux.Handle("/api/stats", s.auth.Middleware(http.HandlerFunc(s.handleStats)))
	mux.Handle("/api/zones", s.auth.Middleware(http.HandlerFunc(s.handleZones)))
	mux.Handle("/api/zones/", s.auth.Middleware(http.HandlerFunc(s.handleZone)))
	mux.Handle("/api/health", s.auth.Middleware(http.HandlerFunc(s.handleHealth)))
	mux.Handle("/api/health/", s.auth.Middleware(http.HandlerFunc(s.handleHealthOverride)))
	mux.Handle("/api/settings", s.auth.Middleware(http.HandlerFunc(s.handleSettings)))
	mux.Handle("/api/cache/clear", s.auth.Middleware(http.HandlerFunc(s.handleCacheClear)))
}

// serveFile 直接提供文件（不做认证）
func (s *Server) serveFile(fsys fs.FS, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, fsys, name)
	}
}

// serveFileAuth 需要认证才能访问，否则重定向到登录页
func (s *Server) serveFileAuth(fsys fs.FS, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || !s.auth.ValidateSession(cookie.Value) {
			http.Redirect(w, r, "/login.html", http.StatusFound)
			return
		}
		http.ServeFileFS(w, r, fsys, name)
	}
}

// serveIndexOrLogin 根路径：已登录则重定向到 index.html，否则重定向到 login.html
func (s *Server) serveIndexOrLogin(fsys fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || !s.auth.ValidateSession(cookie.Value) {
			http.Redirect(w, r, "/login.html", http.StatusFound)
			return
		}
		http.Redirect(w, r, "/index.html", http.StatusFound)
	}
}

// Start 启动管理后台（阻塞直到 ctx 取消）
func (s *Server) Start(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		log.Printf("Admin server listening on %s", s.cfg.ListenAddr)
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.httpServer.Shutdown(shutdownCtx)
}
