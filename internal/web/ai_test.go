package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-thermometer/internal/backtest"
)

func TestOfflineResearchBriefAndStrategyDraft(t *testing.T) {
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	w := do(h, "POST", "/api/ai/research-brief", `{"model":false}`, cookies, "http://mt.local")
	var brief struct {
		Sections []briefSection `json:"sections"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &brief); err != nil || w.Code != 200 || len(brief.Sections) != 4 {
		t.Fatalf("research brief: %d %s %v", w.Code, w.Body, err)
	}
	w = do(h, "POST", "/api/ai/strategy-draft", `{"text":"MA20 上穿 MA60 买入，RSI14 高于 70 卖出，止损 8%"}`, cookies, "http://mt.local")
	var draft backtest.StrategyDraft
	if err := json.Unmarshal(w.Body.Bytes(), &draft); err != nil || w.Code != 200 || len(draft.BuyRules) != 1 || len(draft.SellRules) != 1 || draft.BuyRules[0].Param2 != 60 || draft.StopLossPct != 8 {
		t.Fatalf("strategy draft: %d %s %v", w.Code, w.Body, err)
	}
	if w := do(h, "POST", "/api/ai/strategy-draft", `{"text":"ROE大于10且神秘指标上涨买入，止损8%"}`, cookies, "http://mt.local"); w.Code != 400 {
		t.Fatalf("unknown clause accepted: %d %s", w.Code, w.Body)
	}
}

func TestOptionalResearchModelDraft(t *testing.T) {
	const valid = `{"buyLogic":"and","sellLogic":"or","buyRules":[{"type":"roe","op":"gte","value":12}],"sellRules":[],"stopLossPct":8}`
	results := map[string]string{
		"普通 JSON":    valid,
		"大写围栏":       "```JSON\r\n" + valid + "\r\n```",
		"普通围栏":       "```\n" + valid + "\n```",
		"附加字段":       strings.TrimSuffix(valid, "}") + `,"comment":"{附加说明}"}`,
		"前后有说明":      "以下是策略草稿。\n```json\n" + valid + "\n```\n请核对规则。",
		"非法 JSON":    `{"buyRules":[{]}`,
		"数组":         "[" + valid + "]",
		"两个 JSON 对象": valid + "\n" + valid,
		"未知规则":       strings.Replace(valid, `"roe"`, `"unknown"`, 1),
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-test" {
			t.Errorf("model request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		var req struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 2 {
			http.Error(w, "invalid model request", http.StatusBadRequest)
			return
		}
		writeJSON(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": results[req.Messages[1].Content]}}}})
	}))
	defer upstream.Close()
	t.Setenv("MT_RESEARCH_AI_BASE_URL", upstream.URL+"/v1")
	t.Setenv("MT_RESEARCH_AI_MODEL", "mock")
	t.Setenv("MT_RESEARCH_AI_API_KEY", "local-test")
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	for _, tc := range []struct {
		name   string
		status int
		match  string
	}{
		{"普通 JSON", 200, `"type":"roe"`},
		{"大写围栏", 200, `"type":"roe"`},
		{"普通围栏", 200, `"type":"roe"`},
		{"附加字段", 200, `"type":"roe"`},
		{"前后有说明", 200, `"type":"roe"`},
		{"非法 JSON", 400, "模型未返回有效的策略 JSON 结构"},
		{"数组", 400, "模型未返回有效的策略 JSON 结构"},
		{"两个 JSON 对象", 400, "模型未返回有效的策略 JSON 结构"},
		{"未知规则", 400, "草稿包含不支持的指标、比较符或周期"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{"text": tc.name, "model": true})
			w := do(h, "POST", "/api/ai/strategy-draft", string(body), cookies, "http://mt.local")
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.match) {
				t.Fatalf("model draft: %d %s", w.Code, w.Body)
			}
		})
	}
}
