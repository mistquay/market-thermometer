package web

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/netip"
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

// Blocked 返回该来源是否已被锁定，以及剩余锁定时间（只读，不计数）。
func (l *loginLimiter) Blocked(ip string, exemptGlobal bool, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	left := l.blockedLocked(ip, exemptGlobal, now)
	return left > 0, left
}

func (l *loginLimiter) blockedLocked(ip string, exemptGlobal bool, now time.Time) time.Duration {
	var left time.Duration
	if a := l.fails[ip]; a.count >= loginMaxFails {
		left = max(left, a.until.Sub(now))
	}
	if !exemptGlobal && l.global.count >= loginMaxGlobalFails {
		left = max(left, l.global.until.Sub(now))
	}
	return left
}

// Reserve 在校验口令之前原子地「检查是否锁定 + 预记一次失败」，杜绝并发请求同时越过检查；
// 口令正确后调用 Release 撤销这次预记。exemptGlobal 仅对真实回环直连（非代理转发）为 true。
func (l *loginLimiter) Reserve(ip string, exemptGlobal bool, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	if left := l.blockedLocked(ip, exemptGlobal, now); left > 0 {
		return false, left
	}
	l.fails[ip] = l.fails[ip].record(now)
	if !exemptGlobal {
		l.global = l.global.record(now)
	}
	return true, 0
}

// Release 在口令校验成功后撤销 Reserve 预记的失败：清空该来源计数，并把全局计数退回一次。
func (l *loginLimiter) Release(ip string, exemptGlobal bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, ip)
	if !exemptGlobal && l.global.count > 0 {
		l.global.count--
	}
}

func isLoopbackIP(raw string) bool {
	ip := net.ParseIP(strings.Trim(raw, "[]"))
	return ip != nil && ip.IsLoopback()
}

// DefaultTrustedProxies 是 -trusted-proxies 的默认值：只信任本机回环上的反向代理。
const DefaultTrustedProxies = "127.0.0.1/32,::1/128"

// ParseTrustedProxies 解析逗号分隔的 CIDR 或单个 IP 列表。
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("无效的可信代理网段 %q", item)
		}
		out = append(out, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
	}
	return out, nil
}

// clientAddr 是用于限速与初始化放行判断的来源地址。
type clientAddr struct {
	ip string
	// loopback 仅当真实 RemoteAddr 为回环、且请求未经任何代理转发头时为 true。
	loopback bool
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// forwarded 判断请求是否带有反向代理转发头（同机反代时 RemoteAddr 也是回环，不能据此放行）。
func forwarded(r *http.Request) bool {
	for _, h := range []string{"Cf-Connecting-IP", "X-Real-IP", "X-Forwarded-For", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return true
		}
	}
	return false
}

// clientIPHeaders 是可信代理来源下按顺序采信的访客 IP 头：Cloudflare Tunnel 发 Cf-Connecting-IP，
// Caddy/Nginx 按文档配置发 X-Real-IP。X-Forwarded-For 的最左值可由客户端任意追加，不采信。
var clientIPHeaders = []string{"Cf-Connecting-IP", "X-Real-IP"}

// headerIP 解析单个 IP 头，只接受一个合法 IP（IPv4 映射的 IPv6 归一成 IPv4，与直连来源同桶）。
func headerIP(r *http.Request, name string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(name)))
	if err != nil || addr.Zone() != "" {
		return "", false
	}
	return addr.Unmap().String(), true
}

func (s *Server) fromTrustedProxy(host string) bool {
	if !s.opt.TrustProxy {
		return false
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range s.trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// clientAddr 返回请求来源：只有开启 -trust-proxy 且 RemoteAddr 属于可信代理网段时，
// 才按 clientIPHeaders 的顺序采信第一个合法的访客 IP；都没有时退回 RemoteAddr。
// 经代理转发的请求一律不算回环（loopback 只看真实 RemoteAddr 且无转发头）。
func (s *Server) clientAddr(r *http.Request) clientAddr {
	host := remoteHost(r)
	if s.fromTrustedProxy(host) {
		for _, h := range clientIPHeaders {
			if ip, ok := headerIP(r, h); ok {
				return clientAddr{ip: ip}
			}
		}
	}
	return clientAddr{ip: host, loopback: isLoopbackIP(host) && !forwarded(r)}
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
// 只有请求确实来自可信代理（开启 TrustProxy 且 RemoteAddr 属于可信网段）时才采信。
func isHTTPS(r *http.Request, fromTrustedProxy bool) bool {
	if r.TLS != nil {
		return true
	}
	return fromTrustedProxy && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// requestIsHTTPS 按真实来源判断是否采信 X-Forwarded-Proto，用于会话 Cookie 的 Secure 标记。
func (s *Server) requestIsHTTPS(r *http.Request) bool {
	return isHTTPS(r, s.fromTrustedProxy(remoteHost(r)))
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: s.requestIsHTTPS(r), SameSite: http.SameSiteLaxMode,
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
