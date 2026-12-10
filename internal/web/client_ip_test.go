package web

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// tunnelProxies 模拟 cloudflared 跑在宿主机、经 docker 端口映射进入容器时看到的网关网段（测试夹具）。
var tunnelProxies = []netip.Prefix{netip.MustParsePrefix("10.89.0.0/24")}

const tunnelGateway = "10.89.0.1:41000"

func tunnelServer(t *testing.T, opt Options) *Server {
	t.Helper()
	return New(opt, wp3Store(t), nil, nil)
}

func TestClientAddrHeaderPrecedence(t *testing.T) {
	s := tunnelServer(t, Options{TrustProxy: true, TrustedProxies: tunnelProxies})
	cases := []struct {
		name    string
		remote  string
		headers map[string]string
		want    string
	}{
		{"cf wins over x-real-ip", tunnelGateway, map[string]string{"Cf-Connecting-IP": "198.51.100.10", "X-Real-IP": "198.51.100.20"}, "198.51.100.10"},
		{"x-real-ip when cf missing", tunnelGateway, map[string]string{"X-Real-IP": "198.51.100.20"}, "198.51.100.20"},
		{"invalid cf falls back to x-real-ip", tunnelGateway, map[string]string{"Cf-Connecting-IP": "198.51.100.10, 203.0.113.1", "X-Real-IP": "198.51.100.20"}, "198.51.100.20"},
		{"all invalid falls back to remote", tunnelGateway, map[string]string{"Cf-Connecting-IP": "not-an-ip", "X-Real-IP": "fe80::1%eth0"}, "10.89.0.1"},
		{"xff leftmost is never trusted", tunnelGateway, map[string]string{"X-Forwarded-For": "198.51.100.30, 10.89.0.5"}, "10.89.0.1"},
		{"ipv4-mapped ipv6 shares bucket", tunnelGateway, map[string]string{"Cf-Connecting-IP": "::ffff:198.51.100.40"}, "198.51.100.40"},
		{"ipv6 visitor", tunnelGateway, map[string]string{"Cf-Connecting-IP": "2001:db8::7"}, "2001:db8::7"},
		{"untrusted remote ignores headers", "203.0.113.30:7000", map[string]string{"Cf-Connecting-IP": "198.51.100.10", "X-Real-IP": "198.51.100.20"}, "203.0.113.30"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
			r.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			c := s.clientAddr(r)
			if c.ip != tc.want || c.loopback {
				t.Fatalf("clientAddr = %+v, want ip %s and not loopback", c, tc.want)
			}
		})
	}
}

// 可信来源（docker 网关）带 Cf-Connecting-IP 时按访客 IP 计数：访客 A 被锁，访客 B 不受影响。
func TestTrustedProxyCfConnectingIPHonored(t *testing.T) {
	h, _ := wp3PasswordServer(t, Options{TrustProxy: true, TrustedProxies: tunnelProxies})
	visitorA := map[string]string{"Cf-Connecting-IP": "198.51.100.1", "X-Forwarded-For": "198.51.100.1"}
	for i := range loginMaxFails {
		if w := wp3Request(h, http.MethodPost, "/api/auth/login", `{"password":"wrong-password"}`, tunnelGateway, visitorA); w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d", i, w.Code)
		}
	}
	if w := wp3Request(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, tunnelGateway, visitorA); w.Code != http.StatusTooManyRequests {
		t.Fatalf("visitor A should be locked: %d", w.Code)
	}
	visitorB := map[string]string{"Cf-Connecting-IP": "198.51.100.2", "X-Forwarded-For": "198.51.100.2"}
	if w := wp3Request(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, tunnelGateway, visitorB); w.Code != http.StatusOK {
		t.Fatalf("visitor B must not share visitor A's lock: %d %s", w.Code, w.Body)
	}
}

// 非可信来源伪造 Cf-Connecting-IP / X-Real-IP 无效：轮换头也会按真实来源被锁。
func TestSpoofedCfConnectingIPIgnored(t *testing.T) {
	cases := []struct {
		name string
		opt  Options
	}{
		{"trust-proxy off", Options{TrustedProxies: tunnelProxies}},
		{"untrusted proxy address", Options{TrustProxy: true, TrustedProxies: tunnelProxies}},
	}
	const remote = "203.0.113.31:7000"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := wp3PasswordServer(t, tc.opt)
			for i := range loginMaxFails {
				spoof := map[string]string{"Cf-Connecting-IP": "198.51.100." + string(rune('1'+i)), "X-Real-IP": "198.51.100.9" + string(rune('0'+i))}
				if w := wp3Request(h, http.MethodPost, "/api/auth/login", `{"password":"wrong-password"}`, remote, spoof); w.Code != http.StatusUnauthorized {
					t.Fatalf("attempt %d = %d", i, w.Code)
				}
			}
			w := wp3Request(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, remote, map[string]string{"Cf-Connecting-IP": "198.51.100.99"})
			if w.Code != http.StatusTooManyRequests {
				t.Fatalf("rotating Cf-Connecting-IP bypassed the limiter: %d", w.Code)
			}
		})
	}
}

// 回环豁免只看真实 RemoteAddr：带 Cf-Connecting-IP 的请求（无论是否可信代理）都不算回环直连。
func TestCfConnectingIPDoesNotGrantLoopbackExemption(t *testing.T) {
	for _, trust := range []bool{false, true} {
		s := tunnelServer(t, Options{TrustProxy: trust})
		for _, hdr := range []string{"127.0.0.1", "not-an-ip"} {
			r := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
			r.RemoteAddr = "127.0.0.1:4000"
			r.Header.Set("Cf-Connecting-IP", hdr)
			if c := s.clientAddr(r); c.loopback {
				t.Fatalf("trust=%v Cf-Connecting-IP=%q treated as direct loopback: %+v", trust, hdr, c)
			}
		}
		r := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
		r.RemoteAddr = "127.0.0.1:4000"
		if c := s.clientAddr(r); !c.loopback || c.ip != "127.0.0.1" {
			t.Fatalf("trust=%v plain loopback lost exemption: %+v", trust, c)
		}
	}

	h := New(Options{SetupAllowLoopback: true}, wp3Store(t), nil, nil).Handler()
	w := wp3Request(h, http.MethodPost, "/api/auth/setup", `{"password":"initial-fixture"}`, "127.0.0.1:4000", map[string]string{"Cf-Connecting-IP": "127.0.0.1"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("setup via tunnel on loopback must require token: %d %s", w.Code, w.Body)
	}
}

// X-Forwarded-Proto 只在可信代理来源下采信，Cookie 的 Secure 标记随之变化。
func TestSecureCookieRequiresTrustedProxySource(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		want   bool
	}{
		{"trusted gateway", tunnelGateway, true},
		{"untrusted remote", "203.0.113.40:5000", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := wp3PasswordServer(t, Options{TrustProxy: true, TrustedProxies: tunnelProxies})
			r := httptest.NewRequest(http.MethodPost, "http://localhost/api/auth/login", strings.NewReader(`{"password":"correct-horse"}`))
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Forwarded-Proto", "https")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("login: %d %s", w.Code, w.Body)
			}
			var secure *bool
			for _, c := range w.Result().Cookies() {
				if c.Name == sessionCookie {
					secure = &c.Secure
				}
			}
			if secure == nil || *secure != tc.want {
				t.Fatalf("secure = %v, want %v", secure, tc.want)
			}
		})
	}
}
