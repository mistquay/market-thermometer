package web

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"market-thermometer/internal/config"
)

const (
	sessionCookie = "mt_session"
	sessionTTL    = 7 * 24 * time.Hour

	loginMaxFails       = 5
	loginMaxGlobalFails = 30
	loginWindow         = time.Minute
)

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

type failedAttempts struct {
	count int
	until time.Time
}

// loginLimiter 限制来源和全局的失败次数，按窗口清理过期来源。
type loginLimiter struct {
	mu        sync.Mutex
	fails     map[string]failedAttempts
	global    failedAttempts
	nextSweep time.Time
}

func newLoginLimiter() *loginLimiter { return &loginLimiter{fails: map[string]failedAttempts{}} }

func (l *loginLimiter) sweep(now time.Time) {
	if now.Before(l.nextSweep) {
		return
	}
	for ip, attempts := range l.fails {
		if !now.Before(attempts.until) {
			delete(l.fails, ip)
		}
	}
	l.nextSweep = now.Add(loginWindow)
}

func (a failedAttempts) record(now time.Time) failedAttempts {
	if !now.Before(a.until) {
		a = failedAttempts{until: now.Add(loginWindow)}
	}
	a.count++
	return a
}

// Blocked 返回该 IP 是否已被锁定，以及剩余锁定时间。
func (l *loginLimiter) Blocked(ip string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	var left time.Duration
	if a := l.fails[ip]; a.count >= loginMaxFails {
		left = max(left, a.until.Sub(now))
	}
	if !isLoopbackIP(ip) && l.global.count >= loginMaxGlobalFails {
		left = max(left, l.global.until.Sub(now))
	}
	return left > 0, left
}

func (l *loginLimiter) Fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	l.fails[ip] = l.fails[ip].record(now)
	if !isLoopbackIP(ip) {
		l.global = l.global.record(now)
	}
}

func isLoopbackIP(raw string) bool {
	return net.ParseIP(strings.Trim(raw, "[]")) != nil && net.ParseIP(strings.Trim(raw, "[]")).IsLoopback()
}

func (l *loginLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, ip)
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if ip := net.ParseIP(r.Header.Get("X-Real-IP")); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// sameOrigin：带 Origin 头的写请求必须与 Host 一致，防 CSRF（配合 SameSite=Lax）。
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // 非浏览器客户端（curl 等）不带 Origin，仍受会话 Cookie 约束
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}

// isHTTPS 判断请求是否经 HTTPS 到达。X-Forwarded-Proto 可由客户端任意伪造，
// 只有显式开启 TrustProxy（部署在反向代理之后）时才采信。
func isHTTPS(r *http.Request, trustProxy bool) bool {
	if r.TLS != nil {
		return true
	}
	return trustProxy && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: isHTTPS(r, s.opt.TrustProxy), SameSite: http.SameSiteLaxMode,
	})
}

func requestHost(addr string) string {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	return config.NormalizeHost(addr)
}

func allowedHosts(cfg *config.Config) map[string]bool {
	hosts := map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	if cfg == nil {
		return hosts
	}
	listen := requestHost(cfg.Listen)
	if listen != "" && !net.ParseIP(listen).IsUnspecified() {
		hosts[listen] = true
	}
	for _, name := range cfg.AllowedHosts {
		if host := config.NormalizeHost(name); host != "" {
			hosts[host] = true
		}
	}
	return hosts
}

func hostAllowed(host string, allow map[string]bool) bool {
	host = config.NormalizeHost(host)
	if allow[host] {
		return true
	}
	// IP literals are safe to accept even when the service listens on all
	// interfaces. A rebinding page can only supply a DNS name as Host.
	return net.ParseIP(host) != nil
}

func publicListen(addr string) bool {
	host := requestHost(addr)
	return !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback()
}
