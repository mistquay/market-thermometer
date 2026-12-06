package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"market-thermometer/internal/ai"
	"market-thermometer/internal/config"
)

// P10-B1：AI 投研配置。密钥单独存库（config.AI.APIKey 不参与 JSON），任何响应只给 apiKeySet 与掩码；
// 整份 PUT /api/config 未携带新密钥（空串或掩码）时保留原密钥，显式 clearApiKey 才清空。

// currentConfig 读取库内配置（含密钥），无记录时回退启动配置或默认值。
func (s *Server) currentConfig(ctx context.Context) (*config.Config, error) {
	cfg, _, _, ok, err := s.store.LoadAppConfig(ctx)
	if err != nil {
		return nil, err
	}
	if ok {
		return cfg, nil
	}
	if s.opt.Config != nil {
		return s.opt.Config.Clone(), nil
	}
	return config.Default(), nil
}

// aiConfigResponse 是脱敏后的 AI 配置视图（config.AI 的 JSON 不含密钥）。
// 顶层平铺 apiKey（恒为空）、apiKeySet、apiKeyMask、source、effectiveConfigured 便于前端直接展示。
func (s *Server) aiConfigResponse(cfg *config.Config) map[string]any {
	status := s.ai.Status()
	return map[string]any{
		"config":              cfg.AI,
		"defaults":            config.DefaultAI(),
		"status":              status,
		"apiKey":              "",
		"apiKeySet":           status.APIKeySet,
		"apiKeyMask":          status.APIKeyMask,
		"source":              status.Source,
		"effectiveConfigured": status.EffectiveConfigured,
		"newsLlmTags":         cfg.News.LLMTags,
	}
}

func (s *Server) aiConfigGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.currentConfig(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.aiConfigResponse(cfg))
}

// aiSecretFields 是保存请求里的密钥字段（只进不出）。
type aiSecretFields struct {
	APIKey      string `json:"apiKey"`
	ClearAPIKey bool   `json:"clearApiKey"`
}

func (s *Server) aiConfigSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		config.AI
		aiSecretFields
		NewsLLMTags *bool `json:"newsLlmTags"`
	}
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	s.configSaveMu.Lock()
	defer s.configSaveMu.Unlock()
	cfg, err := s.currentConfig(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	prev := cfg.AI
	next := req.AI
	if err := next.Normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next.APIKey, err = ai.MergeKey(prev, next.BaseURL, req.aiSecretFields.APIKey, req.ClearAPIKey)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg.AI = next
	if req.NewsLLMTags != nil {
		cfg.News.LLMTags = *req.NewsLLMTags
	}
	if err := s.store.SaveAppConfigWithAIKey(r.Context(), cfg, "db", s.now()); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	s.ai.Apply(cfg.AI, cfg.HTTPProxy)
	var warnings []string
	if err := s.reloadRuntime(r.Context(), "ai.config"); err != nil {
		warnings = append(warnings, reloadFailedWarning)
	}
	s.audit(r.Context(), "ai.config", "app_config", aiAuditDetail(prev, next, cfg.News.LLMTags))
	out := s.aiConfigResponse(cfg)
	out["ok"], out["warnings"] = true, warnings
	writeJSON(w, http.StatusOK, out)
}

// aiAuditDetail 只记录非敏感字段与密钥是否变化，绝不写入密钥本身。
func aiAuditDetail(prev, next config.AI, llmTags bool) map[string]any {
	host := ""
	if u, err := url.Parse(next.BaseURL); err == nil {
		host = u.Host
	}
	return map[string]any{
		"enabled": next.Enabled, "provider": next.Provider, "host": host, "model": next.Model,
		"apiKeyChanged": prev.APIKey != next.APIKey, "apiKeySet": next.APIKey != "", "newsLlmTags": llmTags,
	}
}

// aiTestGate 限制连通性测试频率：同一时刻只跑一个，每分钟最多 6 次（防滥用与误触计费）。
type aiTestGate struct {
	mu       sync.Mutex
	running  bool
	attempts []time.Time
}

const (
	aiTestWindow = time.Minute
	aiTestMax    = 6
)

func (g *aiTestGate) acquire(now time.Time) (bool, time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	kept := g.attempts[:0]
	for _, at := range g.attempts {
		if now.Sub(at) < aiTestWindow {
			kept = append(kept, at)
		}
	}
	g.attempts = kept
	if g.running {
		return false, time.Second
	}
	if len(g.attempts) >= aiTestMax {
		return false, aiTestWindow - now.Sub(g.attempts[0])
	}
	g.running = true
	g.attempts = append(g.attempts, now)
	return true, 0
}

func (g *aiTestGate) release() {
	g.mu.Lock()
	g.running = false
	g.mu.Unlock()
}

func (s *Server) aiTest(w http.ResponseWriter, r *http.Request) {
	var req ai.ProbeRequest
	if !decodeJSON(w, r, &req, 8<<10) {
		return
	}
	settings, err := s.ai.ProbeSettings(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ok, wait := s.aiTestGate.acquire(s.now())
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, "测试过于频繁，请稍后再试")
		return
	}
	defer s.aiTestGate.release()
	result := s.ai.Probe(r.Context(), settings)
	if errors.Is(r.Context().Err(), context.Canceled) {
		return
	}
	host := ""
	if u, err := url.Parse(settings.BaseURL); err == nil {
		host = u.Host
	}
	s.audit(r.Context(), "ai.test", host, map[string]any{"model": settings.Model, "ok": result.OK, "latencyMs": result.LatencyMs})
	writeJSON(w, http.StatusOK, result)
}
