package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const bridgeFixtureToken = "mt_bridge_fixture"

// fakeRemoteMCP 模拟远端 /api/mcp：校验 Bearer、按 id 返回不同状态。
func fakeRemoteMCP(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/mcp" {
			http.Error(w, "bad route", http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+bridgeFixtureToken || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"error":"令牌无效"}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &msg)
		mu.Lock()
		seen = append(seen, msg.Method+"#"+string(msg.ID))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case len(msg.ID) == 0:
			w.WriteHeader(http.StatusAccepted)
		case string(msg.ID) == "7":
			w.Header().Set("Retry-After", "12")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":429,"error":"调用过于频繁"}`))
		case string(msg.ID) == "8":
			w.Header().Set("Location", "https://elsewhere.example/api/mcp")
			w.WriteHeader(http.StatusFound)
		case string(msg.ID) == "9":
			<-r.Context().Done() // 等待桥接端因 notifications/cancelled 断开
		case msg.Method == "initialize":
			// 多行缩进的 JSON 也必须被压成一行一帧。
			_, _ = w.Write([]byte("{\n  \"jsonrpc\": \"2.0\",\n  \"id\": " + string(msg.ID) + ",\n  \"result\": {\"protocolVersion\": \"2025-06-18\"}\n}\n"))
		default:
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(msg.ID) + `,"result":{"content":[{"type":"text","text":"ok"}],"isError":false}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

// 验收：-remote 模式不调用 setup()、不打开任何数据库文件——在只读的空临时目录里运行，结束后目录仍为空。
func TestRunMCPRemoteBridgesWithoutTouchingDisk(t *testing.T) {
	remote, seen := fakeRemoteMCP(t)
	dir := t.TempDir()
	t.Chdir(dir)
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	t.Setenv(mcpTokenEnv, bridgeFixtureToken)
	t.Setenv("MT_DB", filepath.Join(dir, "data", "mt.db"))

	in, inW := io.Pipe()
	var out safeBuffer
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	go func() { done <- runMCP(ctx, []string{"-remote", remote.URL + "/api/mcp"}, in, &out) }()
	send := func(s string) {
		t.Helper()
		if _, err := io.WriteString(inW, s+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_market_overview","arguments":{}}}`)
	send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"get_market_overview","arguments":{}}}`)
	send(`{"jsonrpc":"2.0","id":8,"method":"tools/list"}`)
	send(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"run_custom_backtest_preview","arguments":{}}}`)
	waitFor(t, func() bool { return strings.Contains(strings.Join(seen(), ","), "#9") })
	send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":9}}`)
	inW.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("bridge did not exit after EOF")
	}

	byID := map[string]map[string]any{}
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		var frame map[string]any
		if err := json.Unmarshal(sc.Bytes(), &frame); err != nil || frame["jsonrpc"] != "2.0" {
			t.Fatalf("stdout frame is not single-line JSON-RPC: %q", sc.Text())
		}
		id, _ := json.Marshal(frame["id"])
		byID[string(id)] = frame
	}
	if len(byID) != 4 {
		t.Fatalf("want 4 frames (1,2,7,8; none for notification or cancelled 9), got %d: %s", len(byID), out.String())
	}
	if byID["1"]["result"].(map[string]any)["protocolVersion"] != "2025-06-18" || byID["2"]["result"] == nil {
		t.Fatalf("proxied results wrong: %s", out.String())
	}
	if e := byID["7"]["error"].(map[string]any); !strings.Contains(e["message"].(string), "429") || !strings.Contains(e["message"].(string), "12") {
		t.Fatalf("429 must become a JSON-RPC error for the same id: %+v", e)
	}
	if e := byID["8"]["error"].(map[string]any); !strings.Contains(e["message"].(string), "重定向") {
		t.Fatalf("redirect must not be followed: %+v", e)
	}
	if strings.Contains(strings.Join(seen(), ","), "cancelled") {
		t.Fatalf("notifications/cancelled should be handled locally: %v", seen())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("remote mode must not create files in cwd: %v", names)
	}
}

func TestRunMCPRemoteWrongTokenReportsError(t *testing.T) {
	remote, _ := fakeRemoteMCP(t)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("\xef\xbb\xbfmt_wrong\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(mcpTokenEnv, bridgeFixtureToken) // -token-file 优先于环境变量
	var out safeBuffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n")
	if err := runMCP(t.Context(), []string{"-remote", remote.URL + "/api/mcp", "-token-file", tokenFile}, in, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":1`) || !strings.Contains(out.String(), "401") {
		t.Fatalf("401 must surface as JSON-RPC error: %s", out.String())
	}
}

func TestValidateRemoteMCPURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://mt.example.com/api/mcp":       true,
		"http://127.0.0.1:8080/api/mcp":        true,
		"http://[::1]:8080/api/mcp":            true,
		"http://localhost:8080/api/mcp":        true,
		"http://mt.example.com/api/mcp":        false,
		"http://127.0.0.1.nip.io/api/mcp":      false,
		"http://192.168.1.5:8080/api/mcp":      false,
		"ftp://mt.example.com/api/mcp":         false,
		"https://user:pw@mt.example.com/x":     false,
		"":                                     false,
		"mt.example.com/api/mcp":               false,
		"https:///api/mcp":                     false,
		"https://mt.example.com/api/mcp#frag":  true,
		"HTTPS://MT.EXAMPLE.COM/api/mcp?x=1":   true,
		"http://localhost.example.com/api/mcp": false,
	} {
		_, err := validateRemoteMCPURL(raw)
		if (err == nil) != ok {
			t.Errorf("validateRemoteMCPURL(%q) err=%v, want ok=%v", raw, err, ok)
		}
	}
}

func TestLoadMCPToken(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "token")
	if err := os.WriteFile(file, []byte("\xef\xbb\xbf  mt_from_file \r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(mcpTokenEnv, "mt_from_env")
	if tok, err := loadMCPToken(file); err != nil || tok != "mt_from_file" {
		t.Fatalf("file token = %q err=%v", tok, err)
	}
	if tok, err := loadMCPToken(""); err != nil || tok != "mt_from_env" {
		t.Fatalf("env token = %q err=%v", tok, err)
	}
	t.Setenv(mcpTokenEnv, "")
	if _, err := loadMCPToken(""); err == nil {
		t.Fatal("missing token must fail")
	}
	if _, err := loadMCPToken(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing file must fail")
	}
	bad := filepath.Join(dir, "bad")
	_ = os.WriteFile(bad, []byte("mt_a\nmt_b"), 0o600)
	if _, err := loadMCPToken(bad); err == nil {
		t.Fatal("multi-line token must fail")
	}
}

func TestRemoteMCPRequested(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"-remote", "https://x/api/mcp"}, true},
		{[]string{"--remote=https://x/api/mcp"}, true},
		{[]string{"-token-file", "t", "-remote", "https://x"}, true},
		{[]string{"-db", "data/mt.db"}, false},
		{[]string{"-db", "remote"}, false},
		{nil, false},
	} {
		if got := remoteMCPRequested(c.args); got != c.want {
			t.Errorf("remoteMCPRequested(%v) = %v", c.args, got)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type safeBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
