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
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-test" {
			t.Errorf("model request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		writeJSON(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": `{"buyLogic":"and","sellLogic":"or","buyRules":[{"type":"roe","op":"gte","value":12}],"sellRules":[],"stopLossPct":8}`}}}})
	}))
	defer upstream.Close()
	t.Setenv("MT_RESEARCH_AI_BASE_URL", upstream.URL+"/v1")
	t.Setenv("MT_RESEARCH_AI_MODEL", "mock")
	t.Setenv("MT_RESEARCH_AI_API_KEY", "local-test")
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	w := do(h, "POST", "/api/ai/strategy-draft", `{"text":"基本面策略","model":true}`, cookies, "http://mt.local")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"type":"roe"`) {
		t.Fatalf("model draft: %d %s", w.Code, w.Body)
	}
}
