package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// WP-13：无状态 Handle 供 HTTP 端点复用——单请求单响应、通知无响应、batch 被拒、取消后不回复。
func TestStatelessHandle(t *testing.T) {
	h := NewHandler(testRegistry(), "mt", "test")
	ctx := context.Background()
	handle := func(raw string) *Response {
		t.Helper()
		req, errResp, ok := Parse([]byte(raw))
		if !ok {
			return errResp
		}
		return h.Handle(ctx, req)
	}

	initResp := handle(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	if initResp == nil || initResp.Error != nil || initResp.Result.(map[string]any)["protocolVersion"] != "2025-03-26" {
		t.Fatalf("initialize = %+v", initResp)
	}
	list := handle(`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	if list == nil || string(list.ID) != `"a"` || len(list.Result.(map[string]any)["tools"].([]map[string]any)) != 3 {
		t.Fatalf("tools/list = %+v", list)
	}
	call := handle(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo_code","arguments":{"code":"600519"}}}`)
	b, _ := json.Marshal(call)
	if call == nil || call.Error != nil || !strings.Contains(string(b), "600519") || !strings.Contains(string(b), `"isError":false`) {
		t.Fatalf("tools/call = %s", b)
	}
	if r := handle(`{"jsonrpc":"2.0","method":"notifications/initialized"}`); r != nil {
		t.Fatalf("notification must not be answered: %+v", r)
	}
	if r := handle(`[{"jsonrpc":"2.0","id":3,"method":"ping"}]`); r == nil || r.Error == nil || r.Error.Code != CodeInvalidRequest || string(r.ID) != "null" {
		t.Fatalf("batch = %+v", r)
	}
	if r := handle(`{bad`); r == nil || r.Error == nil || r.Error.Code != CodeParseError {
		t.Fatalf("parse error = %+v", r)
	}
	if r := handle(`{"jsonrpc":"2.0","id":4,"method":"resources/list"}`); r == nil || r.Error == nil || r.Error.Code != CodeMethodNotFound {
		t.Fatalf("unknown method = %+v", r)
	}

	if padded, _, _ := Parse([]byte(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":" slow_tool "}}`)); padded.ToolName() != " slow_tool " {
		t.Fatalf("ToolName must match the dispatched name exactly: %q", padded.ToolName())
	}
	req, _, ok := Parse([]byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"slow_tool","arguments":{}}}`))
	if !ok || req.ToolName() != "slow_tool" {
		t.Fatalf("ToolName = %q ok=%v", req.ToolName(), ok)
	}
	if (Request{Method: "tools/list"}).ToolName() != "" {
		t.Fatal("ToolName must be empty for non tools/call")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if r := h.Handle(cctx, req); r != nil {
		t.Fatalf("cancelled call must not be answered: %+v", r)
	}
}
