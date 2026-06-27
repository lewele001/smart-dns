package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/dns-smart-router/internal/config"
	"github.com/prometheus/client_golang/prometheus"
)

// configMu 保护并发的配置写操作
var configMu sync.RWMutex

// --- 响应格式工具 ---

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": data})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": msg})
}

// --- Auth ---

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	token, err := s.auth.CreateSession(req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   int(sessionTTL.Seconds()),
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"message": "logged in"})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		s.auth.DeleteSession(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   sessionCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
}

// --- Stats ---

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	zones := s.cfg.Router.GetZones()
	stats := map[string]interface{}{
		"uptime_seconds": time.Since(s.startTime).Seconds(),
		"cache_size":     s.cfg.Cache.Size(),
		"cache_enabled":  s.cfg.AppConfig.Cache.Enabled,
		"cache_max_size": s.cfg.AppConfig.Cache.MaxSize,
		"rate_limit":     s.cfg.Limiter.GetStats(),
		"zones_count":    len(zones),
	}

	// 从 Prometheus 读取查询统计
	if mfs, err := prometheus.DefaultGatherer.Gather(); err == nil {
		for _, mf := range mfs {
			switch mf.GetName() {
			case "dns_queries_total":
				var total float64
				for _, m := range mf.GetMetric() {
					total += m.GetCounter().GetValue()
				}
				stats["queries_total"] = total
			case "dns_errors_total":
				var total float64
				for _, m := range mf.GetMetric() {
					total += m.GetCounter().GetValue()
				}
				stats["errors_total"] = total
			}
		}
	}

	writeJSON(w, http.StatusOK, stats)
}

// --- Zones ---

func (s *Server) handleZones(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listZones(w, r)
	case http.MethodPost:
		s.createZone(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

type zoneRequest struct {
	Domain      string                   `json:"domain"`
	Type        string                   `json:"type"`
	TTL         uint32                   `json:"ttl"`
	Records     []*config.RecordConfig   `json:"records"`
	HealthCheck *config.HealthCheckConfig `json:"health_check"`
}

func (s *Server) listZones(w http.ResponseWriter, r *http.Request) {
	zones := s.cfg.Router.GetZones()
	healthState := s.cfg.HealthChecker.GetStatus()

	result := make([]map[string]interface{}, 0, len(zones))
	for _, domain := range zones {
		stratType, records, ok := s.cfg.Router.GetZoneInfo(domain)
		if !ok {
			continue
		}

		// 合并健康状态
		if domainHealth, exists := healthState[domain]; exists {
			for i, rec := range records {
				if status, ok := domainHealth[rec.IP]; ok {
					records[i].Healthy = status.Healthy
				}
			}
		}

		result = append(result, map[string]interface{}{
			"domain":  strings.TrimSuffix(domain, "."),
			"type":    stratType,
			"records": records,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) createZone(w http.ResponseWriter, r *http.Request) {
	var req zoneRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.Domain == "" {
		writeError(w, http.StatusBadRequest, "domain is required")
		return
	}
	if len(req.Records) == 0 {
		writeError(w, http.StatusBadRequest, "at least one record is required")
		return
	}

	zoneCfg := &config.ZoneConfig{
		Type:        req.Type,
		TTL:         req.TTL,
		Records:     req.Records,
		HealthCheck: req.HealthCheck,
	}
	if zoneCfg.TTL == 0 {
		zoneCfg.TTL = 60
	}

	if err := s.cfg.Router.AddZone(req.Domain, zoneCfg); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add zone: "+err.Error())
		return
	}
	if err := s.cfg.HealthChecker.AddDomain(req.Domain, zoneCfg); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add health check: "+err.Error())
		return
	}

	configMu.Lock()
	s.cfg.AppConfig.Zones[req.Domain] = zoneCfg
	err := s.cfg.AppConfig.SaveConfig(s.cfg.ConfigPath)
	configMu.Unlock()

	if err != nil {
		writeError(w, http.StatusInternalServerError, "zone added but config save failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "zone created"})
}

func (s *Server) handleZone(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimPrefix(r.URL.Path, "/api/zones/")
	domain = strings.TrimSuffix(domain, "/")
	if domain == "" {
		writeError(w, http.StatusBadRequest, "domain is required")
		return
	}

	switch r.Method {
	case http.MethodGet:
		stratType, records, ok := s.cfg.Router.GetZoneInfo(domain)
		if !ok {
			writeError(w, http.StatusNotFound, "zone not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"domain":  domain,
			"type":    stratType,
			"records": records,
		})

	case http.MethodPut:
		var req zoneRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if len(req.Records) == 0 {
			writeError(w, http.StatusBadRequest, "at least one record is required")
			return
		}
		zoneCfg := &config.ZoneConfig{
			Type:        req.Type,
			TTL:         req.TTL,
			Records:     req.Records,
			HealthCheck: req.HealthCheck,
		}
		if zoneCfg.TTL == 0 {
			zoneCfg.TTL = 60
		}

		s.cfg.HealthChecker.RemoveDomain(domain)
		s.cfg.Router.RemoveZone(domain)

		if err := s.cfg.Router.AddZone(domain, zoneCfg); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update zone: "+err.Error())
			return
		}
		if err := s.cfg.HealthChecker.AddDomain(domain, zoneCfg); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to add health check: "+err.Error())
			return
		}

		configMu.Lock()
		s.cfg.AppConfig.Zones[domain] = zoneCfg
		err := s.cfg.AppConfig.SaveConfig(s.cfg.ConfigPath)
		configMu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "zone updated but config save failed: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "zone updated"})

	case http.MethodDelete:
		configMu.RLock()
		zoneCount := len(s.cfg.AppConfig.Zones)
		configMu.RUnlock()

		if zoneCount <= 1 {
			writeError(w, http.StatusBadRequest, "cannot delete the last zone")
			return
		}

		s.cfg.HealthChecker.RemoveDomain(domain)
		s.cfg.Router.RemoveZone(domain)

		configMu.Lock()
		delete(s.cfg.AppConfig.Zones, domain)
		err := s.cfg.AppConfig.SaveConfig(s.cfg.ConfigPath)
		configMu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "zone deleted but config save failed: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "zone deleted"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// --- Health ---

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.HealthChecker.GetStatus())
}

func (s *Server) handleHealthOverride(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// 路径格式: /api/health/{domain}/{ip}
	path := strings.TrimPrefix(r.URL.Path, "/api/health/")
	slashIdx := strings.Index(path, "/")
	if slashIdx < 0 {
		writeError(w, http.StatusBadRequest, "path must be /api/health/{domain}/{ip}")
		return
	}
	domain := path[:slashIdx]
	ip := path[slashIdx+1:]
	if domain == "" || ip == "" {
		writeError(w, http.StatusBadRequest, "domain and ip are required")
		return
	}

	var body struct {
		Healthy bool `json:"healthy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	s.cfg.HealthChecker.SetHealthOverride(domain, ip, body.Healthy)
	writeJSON(w, http.StatusOK, map[string]string{"message": "health override applied"})
}

// --- Settings ---

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		configMu.RLock()
		cfg := s.cfg.AppConfig
		result := map[string]interface{}{
			"dns":        cfg.DNS,
			"upstream":   cfg.Upstream,
			"cache":      cfg.Cache,
			"rate_limit": cfg.RateLimit,
			"logging":    cfg.Logging,
		}
		configMu.RUnlock()
		writeJSON(w, http.StatusOK, result)

	case http.MethodPut:
		var req struct {
			DNS       *config.DNSConfig       `json:"dns"`
			Upstream  *config.UpstreamConfig  `json:"upstream"`
			Cache     *config.CacheConfig     `json:"cache"`
			RateLimit *config.RateLimitConfig `json:"rate_limit"`
			Logging   *config.LoggingConfig   `json:"logging"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}

		configMu.Lock()
		if req.DNS != nil {
			s.cfg.AppConfig.DNS = *req.DNS
		}
		if req.Upstream != nil {
			s.cfg.AppConfig.Upstream = *req.Upstream
		}
		if req.Cache != nil {
			s.cfg.AppConfig.Cache = *req.Cache
		}
		if req.RateLimit != nil {
			s.cfg.AppConfig.RateLimit = *req.RateLimit
		}
		if req.Logging != nil {
			s.cfg.AppConfig.Logging = *req.Logging
		}
		err := s.cfg.AppConfig.SaveConfig(s.cfg.ConfigPath)
		configMu.Unlock()

		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save config: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "settings saved (DNS/log changes take effect on restart)"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// --- Cache ---

func (s *Server) handleCacheClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.cfg.Cache.Clear()
	writeJSON(w, http.StatusOK, map[string]string{"message": "cache cleared"})
}
