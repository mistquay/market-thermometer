package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"market-thermometer/internal/ai/tools"
	"market-thermometer/internal/store"
)

// WP-13 远程只读 MCP 测试夹具：真实 Server + 临时库 + 可控的假工具注册表与时钟。
type mcpFixture struct {
	t       *testing.T
	srv     *Server
	h       http.Handler
	st      *store.Store
	cookies []*http.Cookie

	clockMu sync.Mutex
	clock   time.Time

	release chan struct{} // 关闭后阻塞类工具返回
	started chan string   // 阻塞类工具开始执行时写入工具名
}

func newMCPFixture(t *testing.T) *mcpFixture {
	t.Helper()
	st := wp3Store(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	srv := New(Options{PasswordHash: string(hash)}, st, nil, nil)
	f := &mcpFixture{t: t, srv: srv, st: st, clock: time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC),
		release: make(chan struct{}), started: make(chan string, 8)}
	t.Cleanup(func() {
		select {
		case <-f.release:
		default:
			close(f.release)
		}
	})
	srv.now = func() time.Time {
		f.clockMu.Lock()
		defer f.clockMu.Unlock()
		return f.clock
	}
	blocking := func(name string) func(ctx context.Context, _ json.RawMessage) (any, error) {
		return func(ctx context.Context, _ json.RawMessage) (any, error) {
			f.started <- name
			select {
			case <-f.release:
				return map[string]any{"done": name}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	obj := json.RawMessage(`{"type":"object"}`)
	reg := tools.NewRegistry(
		tools.Tool{Name: "fast_tool", Description: "立即返回", Parameters: obj, Execute: func(context.Context, json.RawMessage) (any, error) {
			return map[string]any{"ok": true}, nil
		}},
		tools.Tool{Name: "block_tool", Description: "阻塞", Parameters: obj, Execute: blocking("block_tool")},
		tools.Tool{Name: "run_custom_backtest_preview", Description: "重型", Parameters: obj, Execute: blocking("run_custom_backtest_preview")},
		tools.Tool{Name: "run_multifactor_preview", Description: "重型", Parameters: obj, Execute: blocking("run_multifactor_preview")},
	)
	srv.aiToolsOnce.Do(func() { srv.aiTools = reg })
	f.h = srv.Handler()
	f.cookies = testAdminCookies(t, f.h)
	return f
}

func (f *mcpFixture) advance(d time.Duration) {
	f.clockMu.Lock()
	f.clock = f.clock.Add(d)
	f.clockMu.Unlock()
}

func (f *mcpFixture) issue(name string) string {
	f.t.Helper()
	w := do(f.h, http.MethodPost, "/api/mcp/tokens", `{"name":"`+name+`","expiresDays":30,"password":"correct-horse"}`, f.cookies, "http://mt.local")
	if w.Code != http.StatusOK {
		f.t.Fatalf("issue token: %d %s", w.Code, w.Body)
	}
	var out struct {
		Token string         `json:"token"`
		Info  store.APIToken `json:"info"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || !strings.HasPrefix(out.Token, mcpTokenPrefix) || out.Info.ID == 0 {
		f.t.Fatalf("issue response: %s (%v)", w.Body, err)
	}
	return out.Token
}

func mcpPost(h http.Handler, body, token string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "http://localhost/api/mcp", strings.NewReader(body))
	r.RemoteAddr = "198.51.100.7:4321"
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func toolCall(id int, name, args string) string {
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func TestMCPRemoteRejectsMissingOrCookieAuth(t *testing.T) {
	f := newMCPFixture(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	w := mcpPost(f.h, body, "", nil)
	if w.Code != http.StatusUnauthorized || !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("no token = %d %s", w.Code, w.Body)
	}
	// 只有会话 Cookie（无 Bearer）也必须 401：/api/mcp 忽略 Cookie。
	r := httptest.NewRequest(http.MethodPost, "http://localhost/api/mcp", strings.NewReader(body))
	for _, c := range f.cookies {
		r.AddCookie(c)
	}
	cw := httptest.NewRecorder()
	f.h.ServeHTTP(cw, r)
	if cw.Code != http.StatusUnauthorized {
		t.Fatalf("cookie only = %d %s", cw.Code, cw.Body)
	}
	if w := mcpPost(f.h, body, "mt_not-a-real-token", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("unknown token = %d", w.Code)
	}
	if w := mcpPost(f.h, body, "", map[string]string{"Authorization": "Basic Zm9vOmJhcg=="}); w.Code != http.StatusUnauthorized {
		t.Fatalf("basic auth = %d", w.Code)
	}
	if w := do(f.h, http.MethodGet, "/api/mcp", "", nil, ""); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("GET /api/mcp = %d headers=%v", w.Code, w.Header())
	}
}

func TestMCPRemoteTokenIssueRequiresPasswordAndShowsOnce(t *testing.T) {
	f := newMCPFixture(t)
	for body, want := range map[string]int{
		`{"name":"laptop","password":""}`:              http.StatusBadRequest,
		`{"name":"laptop","password":"wrong-pass"}`:    http.StatusForbidden,
		`{"name":"","password":"correct-horse"}`:       http.StatusBadRequest,
		`{"name":"x","expiresDays":-1,"password":"x"}`: http.StatusBadRequest,
	} {
		if w := do(f.h, http.MethodPost, "/api/mcp/tokens", body, f.cookies, "http://mt.local"); w.Code != want {
			t.Fatalf("issue %s = %d %s, want %d", body, w.Code, w.Body, want)
		}
	}
	if w := do(f.h, http.MethodPost, "/api/mcp/tokens", `{"name":"laptop","password":"correct-horse"}`, nil, "http://mt.local"); w.Code != http.StatusUnauthorized {
		t.Fatalf("issue without session = %d", w.Code)
	}
	token := f.issue("laptop")
	list := do(f.h, http.MethodGet, "/api/mcp/tokens", "", f.cookies, "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), token) || !strings.Contains(list.Body.String(), `"laptop"`) || !strings.Contains(list.Body.String(), store.ScopeMCPRead) {
		t.Fatalf("list must not echo the token: %d %s", list.Code, list.Body)
	}
	audits, err := f.st.RecentAudits(t.Context(), "mcp.token.issue", 10)
	if err != nil || len(audits) != 1 {
		t.Fatalf("issue audit = %+v err=%v", audits, err)
	}
	if b, _ := json.Marshal(audits); strings.Contains(string(b), token) || strings.Contains(string(b), token[len(mcpTokenPrefix):]) {
		t.Fatalf("audit leaks token: %s", b)
	}
}

func TestMCPRemoteProtocolAndAudit(t *testing.T) {
	f := newMCPFixture(t)
	token := f.issue("laptop")
	w := mcpPost(f.h, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, token, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"protocolVersion":"2025-06-18"`) || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("initialize = %d %s", w.Code, w.Body)
	}
	if w := mcpPost(f.h, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, token, nil); w.Code != http.StatusAccepted || w.Body.Len() != 0 {
		t.Fatalf("notification = %d %q", w.Code, w.Body)
	}
	if w := mcpPost(f.h, `[{"jsonrpc":"2.0","id":2,"method":"ping"}]`, token, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("batch = %d %s", w.Code, w.Body)
	}
	if w := mcpPost(f.h, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, token, map[string]string{"MCP-Protocol-Version": "1999-01-01"}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad protocol header = %d", w.Code)
	}
	w = mcpPost(f.h, toolCall(4, "fast_tool", `{"password":"SECRET-ARG-VALUE"}`), token, map[string]string{"MCP-Protocol-Version": "2025-06-18"})
	// 无论工具成败都要写审计，且审计里不含任何参数值。
	if w.Code != http.StatusOK {
		t.Fatalf("tools/call = %d %s", w.Code, w.Body)
	}
	w = mcpPost(f.h, toolCall(5, "fast_tool", `{}`), token, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"isError":false`) {
		t.Fatalf("tools/call ok = %d %s", w.Code, w.Body)
	}
	audits, err := f.st.RecentAudits(t.Context(), "mcp.call", 10)
	if err != nil || len(audits) != 2 {
		t.Fatalf("mcp.call audits = %+v err=%v", audits, err)
	}
	b, _ := json.Marshal(audits)
	if strings.Contains(string(b), "SECRET-ARG-VALUE") || strings.Contains(string(b), token) {
		t.Fatalf("audit leaks arguments or token: %s", b)
	}
	if audits[0].Actor != "mcp" || audits[0].Target != "fast_tool" || audits[0].Detail["tokenName"] != "laptop" || audits[0].Detail["outcome"] != "ok" {
		t.Fatalf("audit entry = %+v", audits[0])
	}
	list := do(f.h, http.MethodGet, "/api/mcp/tokens", "", f.cookies, "")
	if !strings.Contains(list.Body.String(), `"lastUsedAt":"2026-12-09T08:00:00Z"`) {
		t.Fatalf("last_used_at not recorded: %s", list.Body)
	}
}

func TestMCPRemoteRejectsCrossSiteOrigin(t *testing.T) {
	f := newMCPFixture(t)
	token := f.issue("laptop")
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, headers := range []map[string]string{
		{"Origin": "https://evil.example"},
		{"Origin": "http://localhost.evil.example"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		if w := mcpPost(f.h, body, token, headers); w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("cross-site %v = %d %s", headers, w.Code, w.Body)
		}
	}
	if w := mcpPost(f.h, body, token, map[string]string{"Origin": "http://localhost"}); w.Code != http.StatusOK {
		t.Fatalf("same-origin = %d %s", w.Code, w.Body)
	}
}

func TestMCPRemoteRevokedExpiredAndScope(t *testing.T) {
	f := newMCPFixture(t)
	token := f.issue("laptop")
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	if w := mcpPost(f.h, body, token, nil); w.Code != http.StatusOK {
		t.Fatalf("before revoke = %d %s", w.Code, w.Body)
	}
	list, _ := f.st.ListAPITokens(t.Context())
	if w := do(f.h, http.MethodDelete, "/api/mcp/tokens/"+strconv.FormatInt(list[0].ID, 10), "", f.cookies, "http://mt.local"); w.Code != http.StatusOK {
		t.Fatalf("revoke = %d %s", w.Code, w.Body)
	}
	if w := mcpPost(f.h, body, token, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("after revoke = %d %s", w.Code, w.Body)
	}
	if w := do(f.h, http.MethodDelete, "/api/mcp/tokens/99999", "", f.cookies, "http://mt.local"); w.Code != http.StatusNotFound {
		t.Fatalf("revoke missing = %d", w.Code)
	}
	if a, _ := f.st.RecentAudits(t.Context(), "mcp.token.revoke", 10); len(a) != 1 {
		t.Fatalf("revoke audit = %+v", a)
	}

	now := f.srv.now()
	if _, err := f.st.CreateAPIToken(t.Context(), "old", "mt_expired_fixture", store.ScopeMCPRead, now.Add(-48*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if w := mcpPost(f.h, body, "mt_expired_fixture", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("expired = %d", w.Code)
	}
	if _, err := f.st.CreateAPIToken(t.Context(), "other", "mt_scope_fixture", "other:read", now, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if w := mcpPost(f.h, body, "mt_scope_fixture", nil); w.Code != http.StatusForbidden {
		t.Fatalf("wrong scope = %d", w.Code)
	}
}

func TestMCPRemoteRateLimit(t *testing.T) {
	f := newMCPFixture(t)
	token := f.issue("laptop")
	other := f.issue("desktop")
	for i := range mcpCallsPerMinute {
		if w := mcpPost(f.h, toolCall(i+1, "fast_tool", `{}`), token, nil); w.Code != http.StatusOK {
			t.Fatalf("call %d = %d %s", i+1, w.Code, w.Body)
		}
	}
	// tools/list 等非工具调用不计入每分钟次数。
	if w := mcpPost(f.h, `{"jsonrpc":"2.0","id":99,"method":"tools/list"}`, token, nil); w.Code != http.StatusOK {
		t.Fatalf("tools/list under rate limit = %d", w.Code)
	}
	w := mcpPost(f.h, toolCall(100, "fast_tool", `{}`), token, nil)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("over limit = %d %s", w.Code, w.Body)
	}
	// 限流按令牌隔离。
	if w := mcpPost(f.h, toolCall(101, "fast_tool", `{}`), other, nil); w.Code != http.StatusOK {
		t.Fatalf("other token = %d", w.Code)
	}
	f.advance(mcpRateWindow + time.Second)
	if w := mcpPost(f.h, toolCall(102, "fast_tool", `{}`), token, nil); w.Code != http.StatusOK {
		t.Fatalf("after window = %d %s", w.Code, w.Body)
	}
}

func TestMCPRemoteConcurrencyAndHeavySemaphore(t *testing.T) {
	f := newMCPFixture(t)
	token := f.issue("laptop")
	other := f.issue("desktop")
	orig := mcpHeavyWait
	mcpHeavyWait = 100 * time.Millisecond
	t.Cleanup(func() { mcpHeavyWait = orig })

	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 2)
	for i, name := range []string{"block_tool", "run_custom_backtest_preview"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = mcpPost(f.h, toolCall(i+1, name, `{}`), token, nil)
		}()
	}
	for range 2 {
		select {
		case <-f.started:
		case <-time.After(10 * time.Second):
			t.Fatal("blocking tools did not start")
		}
	}
	// 同一令牌已有 2 个进行中的请求：第 3 个直接 429。
	if w := mcpPost(f.h, `{"jsonrpc":"2.0","id":9,"method":"ping"}`, token, nil); w.Code != http.StatusTooManyRequests {
		t.Fatalf("third concurrent = %d %s", w.Code, w.Body)
	}
	// 另一个令牌调用重型工具：全局信号量被占用，排队超时返回 isError 结果。
	w := mcpPost(f.h, toolCall(10, "run_multifactor_preview", `{}`), other, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"isError":true`) || !strings.Contains(w.Body.String(), "回测试算正在进行") {
		t.Fatalf("heavy semaphore = %d %s", w.Code, w.Body)
	}
	close(f.release)
	wg.Wait()
	for i, r := range results {
		if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"isError":false`) {
			t.Fatalf("blocked call %d = %d %s", i, r.Code, r.Body)
		}
	}
	// 名额释放后恢复。
	if w := mcpPost(f.h, `{"jsonrpc":"2.0","id":11,"method":"ping"}`, token, nil); w.Code != http.StatusOK {
		t.Fatalf("after release = %d", w.Code)
	}
}
