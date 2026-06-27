package dns

import (
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/dns-smart-router/internal/admin"
	"github.com/dns-smart-router/internal/cache"
	"github.com/dns-smart-router/internal/config"
	"github.com/dns-smart-router/internal/health"
	"github.com/dns-smart-router/internal/metrics"
	"github.com/dns-smart-router/internal/ratelimit"
	"github.com/dns-smart-router/internal/routing"
	"github.com/miekg/dns"
)

// Server DNS服务器
type Server struct {
	cfg           *config.Config
	configPath    string
	udpServer     *dns.Server
	tcpServer     *dns.Server
	router        *routing.Router
	healthChecker *health.Checker
	metrics       *metrics.Collector
	cache         *cache.Cache
	rateLimiter   *ratelimit.Limiter
	adminServer   *admin.Server
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
}

// NewServer 创建DNS服务器
func NewServer(cfg *config.Config, configPath string) (*Server, error) {
	ctx, cancel := context.WithCancel(context.Background())

	// 创建路由器
	router, err := routing.NewRouter(cfg)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create router: %w", err)
	}

	// 创建健康检查器
	healthChecker := health.NewChecker(cfg, router)

	// 创建监控收集器
	collector := metrics.NewCollector()

	// 创建缓存
	dnsCache := cache.NewCache(cfg.Cache.MaxSize, cfg.Cache.Enabled)
	if cfg.Cache.Enabled {
		dnsCache.StartCleanup(1 * time.Minute)
	}

	s := &Server{
		cfg:           cfg,
		configPath:    configPath,
		router:        router,
		healthChecker: healthChecker,
		metrics:       collector,
		cache:         dnsCache,
		ctx:           ctx,
		cancel:        cancel,
	}

	// 创建速率限制器
	limiter := ratelimit.NewLimiter(cfg.RateLimit.Enabled, cfg.RateLimit.QueriesPerSec)
	s.rateLimiter = limiter

	// 创建DNS处理器
	handler := &Handler{
		router:      router,
		metrics:     collector,
		cache:       dnsCache,
		rateLimiter: limiter,
		cfg:         cfg,
	}

	// 创建管理后台服务器
	if cfg.Admin.Enabled {
		s.adminServer = admin.NewServer(admin.Config{
			ListenAddr:    cfg.Admin.Listen,
			Username:      cfg.Admin.Username,
			Password:      cfg.Admin.Password,
			Router:        router,
			HealthChecker: healthChecker,
			Cache:         dnsCache,
			Limiter:       limiter,
			AppConfig:     cfg,
			ConfigPath:    configPath,
		})
	}

	// 创建UDP服务器
	if cfg.DNS.UDPEnabled {
		s.udpServer = &dns.Server{
			Addr:         cfg.DNS.Listen,
			Net:          "udp",
			Handler:      handler,
			ReadTimeout:  cfg.DNS.Timeout,
			WriteTimeout: cfg.DNS.Timeout,
		}
	}

	// 创建TCP服务器
	if cfg.DNS.TCPEnabled {
		s.tcpServer = &dns.Server{
			Addr:         cfg.DNS.Listen,
			Net:          "tcp",
			Handler:      handler,
			ReadTimeout:  cfg.DNS.Timeout,
			WriteTimeout: cfg.DNS.Timeout,
		}
	}

	return s, nil
}

// Start 启动服务器
func (s *Server) Start() error {
	// 启动健康检查
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.healthChecker.Start(s.ctx)
	}()

	// 启动监控服务器
	if s.cfg.Metrics.Enabled {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if err := s.metrics.Serve(s.ctx, s.cfg.Metrics.Listen); err != nil {
				log.Printf("metrics server error: %v", err)
			}
		}()
	}

	// 启动管理后台
	if s.adminServer != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if err := s.adminServer.Start(s.ctx); err != nil {
				log.Printf("admin server error: %v", err)
			}
		}()
	}

	// 启动UDP服务器
	if s.udpServer != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			log.Printf("Starting DNS UDP server on %s", s.cfg.DNS.Listen)
			if err := s.udpServer.ListenAndServe(); err != nil {
				log.Printf("UDP server error: %v", err)
			}
		}()
	}

	// 启动TCP服务器
	if s.tcpServer != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			log.Printf("Starting DNS TCP server on %s", s.cfg.DNS.Listen)
			if err := s.tcpServer.ListenAndServe(); err != nil {
				log.Printf("TCP server error: %v", err)
			}
		}()
	}

	return nil
}

// Stop 停止服务器
func (s *Server) Stop() error {
	log.Println("Stopping DNS server...")

	// 取消上下文
	s.cancel()

	// 停止DNS服务器
	if s.udpServer != nil {
		if err := s.udpServer.Shutdown(); err != nil {
			log.Printf("Error stopping UDP server: %v", err)
		}
	}
	if s.tcpServer != nil {
		if err := s.tcpServer.Shutdown(); err != nil {
			log.Printf("Error stopping TCP server: %v", err)
		}
	}

	// 等待所有goroutine完成
	s.wg.Wait()

	log.Println("DNS server stopped")
	return nil
}

// Handler DNS查询处理器
type Handler struct {
	router      *routing.Router
	metrics     *metrics.Collector
	cache       *cache.Cache
	rateLimiter *ratelimit.Limiter
	cfg         *config.Config
}

// ServeDNS 处理DNS查询
func (h *Handler) ServeDNS(w dns.ResponseWriter, r *dns.Msg) {
	start := time.Now()

	// 获取客户端IP（提前获取用于速率限制）
	clientIP := getClientIP(w)

	// 速率限制检查
	if !h.rateLimiter.Allow(clientIP) {
		m := new(dns.Msg)
		m.SetReply(r)
		m.Rcode = dns.RcodeRefused
		w.WriteMsg(m)
		h.metrics.RecordError("rate_limited", "rate_limit_exceeded")
		log.Printf("Rate limit exceeded for client: %s", clientIP)
		return
	}

	// 创建响应消息
	m := new(dns.Msg)
	m.SetReply(r)
	m.Authoritative = true

	if len(r.Question) == 0 {
		m.Rcode = dns.RcodeFormatError
		w.WriteMsg(m)
		return
	}

	q := r.Question[0]
	qname := q.Name
	qtype := q.Qtype

	// 记录查询指标
	h.metrics.RecordQuery(qname, dns.TypeToString[qtype])

	// 只处理A记录查询
	if qtype != dns.TypeA {
		// 转发到上游DNS
		if len(h.cfg.Upstream.Servers) > 0 {
			h.forwardQuery(w, r)
			return
		}
		m.Rcode = dns.RcodeNotImplemented
		w.WriteMsg(m)
		return
	}

	// 检查缓存
	if cachedIP, cachedTTL, found := h.cache.Get(qname, clientIP); found {
		rr := &dns.A{
			Hdr: dns.RR_Header{
				Name:   qname,
				Rrtype: dns.TypeA,
				Class:  dns.ClassINET,
				Ttl:    cachedTTL,
			},
			A: net.ParseIP(cachedIP),
		}
		m.Answer = append(m.Answer, rr)
		w.WriteMsg(m)
		h.metrics.RecordDuration(qname, time.Since(start))
		return
	}

	// 查询路由
	ip, ttl, err := h.router.Route(qname, clientIP)
	if err != nil {
		log.Printf("Routing error for %s: %v", qname, err)
		// 转发到上游DNS
		if len(h.cfg.Upstream.Servers) > 0 {
			h.forwardQuery(w, r)
			return
		}
		m.Rcode = dns.RcodeNameError
		w.WriteMsg(m)
		h.metrics.RecordError(qname, "routing_error")
		return
	}

	// 构建DNS响应
	rr := &dns.A{
		Hdr: dns.RR_Header{
			Name:   qname,
			Rrtype: dns.TypeA,
			Class:  dns.ClassINET,
			Ttl:    ttl,
		},
		A: net.ParseIP(ip),
	}
	m.Answer = append(m.Answer, rr)

	// 缓存结果
	h.cache.Set(qname, clientIP, ip, ttl)

	// 发送响应
	if err := w.WriteMsg(m); err != nil {
		log.Printf("Failed to write response: %v", err)
		h.metrics.RecordError(qname, "write_error")
		return
	}

	// 记录响应时间
	duration := time.Since(start)
	h.metrics.RecordDuration(qname, duration)

	log.Printf("Query: %s from %s -> %s (TTL: %d, Duration: %v)",
		qname, clientIP, ip, ttl, duration)
}

// forwardQuery 转发查询到上游DNS
func (h *Handler) forwardQuery(w dns.ResponseWriter, r *dns.Msg) {
	c := new(dns.Client)
	c.Timeout = h.cfg.Upstream.Timeout

	for _, upstream := range h.cfg.Upstream.Servers {
		resp, _, err := c.Exchange(r, upstream)
		if err != nil {
			log.Printf("Failed to forward to %s: %v", upstream, err)
			continue
		}

		if err := w.WriteMsg(resp); err != nil {
			log.Printf("Failed to write forwarded response: %v", err)
		}
		return
	}

	// 所有上游都失败
	m := new(dns.Msg)
	m.SetReply(r)
	m.Rcode = dns.RcodeServerFailure
	w.WriteMsg(m)
}

// getClientIP 获取客户端IP
func getClientIP(w dns.ResponseWriter) string {
	addr := w.RemoteAddr()
	if addr == nil {
		return ""
	}

	switch a := addr.(type) {
	case *net.UDPAddr:
		return a.IP.String()
	case *net.TCPAddr:
		return a.IP.String()
	default:
		return addr.String()
	}
}
