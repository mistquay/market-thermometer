package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeTools struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]error
}

func (f *fakeTools) Specs() []ToolSpec {
	return []ToolSpec{{Name: "echo", Description: "回显", Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)}}
}

func (f *fakeTools) Call(_ context.Context, name string, args json.RawMessage) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+":"+string(args))
	f.mu.Unlock()
	if err := f.fail[name]; err != nil {
		return "", err
	}
	if name != "echo" {
		return "", fmt.Errorf("未知工具 %s", name)
	}
	return `{"echo":` + string(args) + `}`, nil
}

// scriptedModel 按请求序号返回预置响应，并记录每次请求体。
type scriptedModel struct {
	mu       sync.Mutex
	requests []map[string]any
	respond  func(n int, body map[string]any, w http.ResponseWriter, r *http.Request)
}

func (m *scriptedModel) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.mu.Lock()
		m.requests = append(m.requests, body)
		n := len(m.requests)
		m.mu.Unlock()
		m.respond(n, body, w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (m *scriptedModel) request(i int) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.requests[i]
}

func jsonMessage(w http.ResponseWriter, content string, calls ...ToolCall) {
	msg := map[string]any{"role": "assistant", "content": content}
	if len(calls) > 0 {
		msg["tool_calls"] = calls
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}})
}

func echoCall(id, args string) ToolCall {
	return ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: "echo", Arguments: args}}
}

func agentRuntime(t *testing.T, url string, mutate func(*Settings)) *Runtime {
	t.Helper()
	setEnv(t, "", "", "")
	rt := NewRuntime()
	cfg := dbAI(url+"/v1", "agent-model", fixtureKey, true)
	rt.Apply(cfg, "")
	if mutate != nil {
		s, _ := rt.Resolve()
		mutate(&s)
		cfg.MaxToolSteps, cfg.TimeoutSec = s.MaxToolSteps, int(s.Timeout/time.Second)
		rt.Apply(cfg, "")
	}
	return rt
}

func collect(events *[]Event, mu *sync.Mutex) func(Event) {
	return func(e Event) {
		mu.Lock()
		*events = append(*events, e)
		mu.Unlock()
	}
}

func TestRunAgentMultiRoundToolCalls(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		switch n {
		case 1:
			jsonMessage(w, "", echoCall("c1", `{"text":"a"}`), echoCall("c2", `{"text":"b"}`))
		case 2:
			jsonMessage(w, "", echoCall("c3", `{"text":"c"}`))
		default:
			jsonMessage(w, "最终结论")
		}
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, nil)
	tools := &fakeTools{}
	var events []Event
	var mu sync.Mutex
	res, err := rt.RunAgent(t.Context(), AgentRequest{
		Messages: []Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "q"}},
		Tools:    tools, OnEvent: collect(&events, &mu), NoStream: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "最终结论" || res.Steps != 3 || res.Truncated || len(res.Trace) != 3 || len(tools.calls) != 3 {
		t.Fatalf("result = %+v calls=%v", res, tools.calls)
	}
	// 第二次请求必须带回 assistant(tool_calls) 与两条 role=tool 消息（tool_call_id 对应）。
	msgs := model.request(1)["messages"].([]any)
	if len(msgs) != 5 {
		t.Fatalf("second request messages = %d", len(msgs))
	}
	if m := msgs[2].(map[string]any); m["role"] != "assistant" || len(m["tool_calls"].([]any)) != 2 {
		t.Fatalf("assistant tool_calls missing: %+v", m)
	}
	if m := msgs[3].(map[string]any); m["role"] != "tool" || m["tool_call_id"] != "c1" || !strings.Contains(m["content"].(string), `"text":"a"`) {
		t.Fatalf("tool message = %+v", m)
	}
	if _, ok := model.request(0)["tools"]; !ok {
		t.Fatal("first request must declare tools")
	}
	var types []string
	for _, e := range events {
		types = append(types, e.Type)
	}
	want := "tool_start,tool_result,tool_start,tool_result,tool_start,tool_result,delta,done"
	if strings.Join(types, ",") != want {
		t.Fatalf("events = %v", types)
	}
	if len(res.Messages) != 6 || res.Messages[len(res.Messages)-1].Content != "最终结论" {
		t.Fatalf("transcript = %d", len(res.Messages))
	}
}

func sse(w http.ResponseWriter, chunks ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for _, c := range chunks {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", c)
		if flusher != nil {
			flusher.Flush()
		}
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

func TestRunAgentStreamsDeltasAndFragmentedToolCalls(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		if body["stream"] != true {
			t.Errorf("stream flag missing")
		}
		if n == 1 {
			sse(w,
				`{"choices":[{"delta":{"role":"assistant","content":"先查一下。"}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"s1","type":"function","function":{"name":"echo","arguments":"{\"te"}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"xt\":\"x\"}"}}]}}]}`,
			)
			return
		}
		sse(w, `{"choices":[{"delta":{"content":"结论"}}]}`, `{"choices":[{"delta":{"content":"：上涨"}}]}`, `{"choices":[]}`)
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, nil)
	tools := &fakeTools{}
	var events []Event
	var mu sync.Mutex
	res, err := rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}, Tools: tools, OnEvent: collect(&events, &mu)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "结论：上涨" || len(tools.calls) != 1 || tools.calls[0] != `echo:{"text":"x"}` {
		t.Fatalf("res=%q calls=%v", res.Text, tools.calls)
	}
	var deltas []string
	for _, e := range events {
		if e.Type == EventDelta {
			deltas = append(deltas, e.Text)
		}
	}
	if strings.Join(deltas, "|") != "先查一下。|结论|：上涨" {
		t.Fatalf("deltas = %v", deltas)
	}
	if res.Messages[0].Content != "先查一下。" || res.Messages[0].ToolCalls[0].ID != "s1" {
		t.Fatalf("assistant preamble not kept: %+v", res.Messages[0])
	}
}

func TestRunAgentFallsBackWhenServerIgnoresStream(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		jsonMessage(w, "非流式回答")
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, nil)
	var events []Event
	var mu sync.Mutex
	res, err := rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}, OnEvent: collect(&events, &mu)})
	if err != nil || res.Text != "非流式回答" || events[0].Type != EventDelta || events[len(events)-1].Type != EventDone {
		t.Fatalf("res=%+v err=%v events=%+v", res, err, events)
	}
	if _, ok := model.request(0)["tools"]; ok {
		t.Fatal("no tools should be sent when no executor is given")
	}
}

func TestRunAgentToolErrorsDegradeGracefully(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		if n == 1 {
			jsonMessage(w, "", echoCall("e1", `{"text":"a"}`), ToolCall{ID: "e2", Function: ToolFunction{Name: "drop_table", Arguments: `{}`}}, echoCall("e3", `{bad json`))
			return
		}
		jsonMessage(w, "部分数据不可用，降级回答")
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, nil)
	tools := &fakeTools{fail: map[string]error{"echo": errors.New("数据源暂不可用")}}
	res, err := rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}, Tools: tools, NoStream: true})
	if err != nil || res.Text != "部分数据不可用，降级回答" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(res.Trace) != 3 || res.Trace[0].OK || res.Trace[1].Error != "未知工具 drop_table" || res.Trace[2].Error != "工具参数不是合法 JSON" {
		t.Fatalf("trace = %+v", res.Trace)
	}
	if len(tools.calls) != 2 {
		t.Fatalf("invalid JSON must not reach the tool: %v", tools.calls)
	}
	msgs := model.request(1)["messages"].([]any)
	if c := msgs[2].(map[string]any)["content"].(string); !strings.Contains(c, "数据源暂不可用") {
		t.Fatalf("tool error not passed to model: %s", c)
	}
}

func TestRunAgentStopsAtMaxToolSteps(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		if _, withTools := body["tools"]; !withTools {
			jsonMessage(w, "收敛总结")
			return
		}
		jsonMessage(w, "", echoCall(fmt.Sprintf("loop%d", n), `{"text":"again"}`))
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, func(s *Settings) { s.MaxToolSteps = 2 })
	res, err := rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}, Tools: &fakeTools{}, NoStream: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || res.Text != "收敛总结" || res.Steps != 3 || len(model.requests) != 3 {
		t.Fatalf("res=%+v requests=%d", res, len(model.requests))
	}
	last := model.request(2)
	if _, ok := last["tools"]; ok {
		t.Fatal("final request must not carry tools")
	}
	msgs := last["messages"].([]any)
	if m := msgs[len(msgs)-1].(map[string]any); m["role"] != "user" || !strings.Contains(m["content"].(string), "上限") {
		t.Fatalf("nudge missing: %+v", m)
	}
}

func TestRunAgentHonoursCancellation(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, nil)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	began := time.Now()
	_, err := rt.RunAgent(ctx, AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}, Tools: &fakeTools{}})
	if !errors.Is(err, context.Canceled) || time.Since(began) > 5*time.Second {
		t.Fatalf("err=%v elapsed=%v", err, time.Since(began))
	}
}

func TestRunAgentIdleTimeoutAllowsSteadyStream(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		if n == 2 { // 第二次请求：开始后停滞
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n")
			flusher.Flush()
			<-r.Context().Done()
			return
		}
		for i := range 3 { // 总耗时超过单步超时，但每段间隔小于它
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"%d\"}}]}\n\n", i)
			flusher.Flush()
			time.Sleep(600 * time.Millisecond)
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, func(s *Settings) { s.Timeout = time.Second })
	res, err := rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}})
	if err != nil || res.Text != "012" {
		t.Fatalf("steady stream: res=%q err=%v", res.Text, err)
	}
	_, err = rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}})
	if err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("stalled stream err = %v", err)
	}
}

type fakeUsage struct {
	mu   sync.Mutex
	used map[string]int
}

func (u *fakeUsage) ConsumeAIUsage(_ context.Context, day, kind string, limit int) (int, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	key := day + "/" + kind
	if u.used[key] >= limit {
		return u.used[key], false, nil
	}
	u.used[key]++
	return u.used[key], true, nil
}

func TestRunAgentDailyLimit(t *testing.T) {
	model := &scriptedModel{respond: func(n int, body map[string]any, w http.ResponseWriter, r *http.Request) { jsonMessage(w, "ok") }}
	srv := model.server(t)
	rt := agentRuntime(t, srv.URL, nil)
	cfg := rt.Config()
	cfg.DailyLimit = 2
	rt.Apply(cfg, "")
	usage := &fakeUsage{used: map[string]int{}}
	rt.SetUsage(usage)
	rt.now = func() time.Time { return time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC) } // 北京时间 12-06 01:00
	for i := range 3 {
		_, err := rt.RunAgent(t.Context(), AgentRequest{Messages: []Message{{Role: "user", Content: "q"}}, NoStream: true})
		if i < 2 && err != nil {
			t.Fatal(err)
		}
		if i == 2 && (!errors.Is(err, ErrDailyLimit) || !strings.Contains(err.Error(), "每日配额")) {
			t.Fatalf("third call err = %v", err)
		}
	}
	if usage.used["2026-12-06/chat"] != 2 || len(model.requests) != 2 {
		t.Fatalf("usage=%v requests=%d", usage.used, len(model.requests))
	}
}

func TestRunAgentUnconfiguredEmitsError(t *testing.T) {
	setEnv(t, "", "", "")
	var events []Event
	var mu sync.Mutex
	_, err := NewRuntime().RunAgent(t.Context(), AgentRequest{OnEvent: collect(&events, &mu)})
	if !errors.Is(err, ErrNotConfigured) || len(events) != 1 || events[0].Type != EventError {
		t.Fatalf("err=%v events=%+v", err, events)
	}
}
