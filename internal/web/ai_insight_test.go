package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/ai/facts"
	"market-thermometer/internal/ai/insight"
	"market-thermometer/internal/config"
)

func decodeInsight(t *testing.T, h http.Handler, cookies []*http.Cookie, method, path, body string) insight.Insight {
	t.Helper()
	origin := ""
	if method != http.MethodGet {
		origin = "http://mt.local"
	}
	w := do(h, method, path, body, cookies, origin)
	if w.Code != http.StatusOK {
		t.Fatalf("%s %s: HTTP %d %s", method, path, w.Code, w.Body)
	}
	var in insight.Insight
	if err := json.Unmarshal(w.Body.Bytes(), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestMarketBriefRuleTemplate(t *testing.T) {
	p := facts.NewPack("market_brief", "cn")
	p.Note("今天还没开盘，以下是上一交易日收盘的数据")
	p.Add(briefUp, 1200, facts.UnitCount, "", "")
	p.Add(briefDown, 3900, facts.UnitCount, "", "")
	p.Add(briefLimitUp, 31, facts.UnitCount, "", "")
	p.Add(briefLimitDown, 12, facts.UnitCount, "", "")
	p.Add(briefAmount, 9.8761e11, facts.UnitYuan, "", "")
	p.Add(briefAmountChg, -12.3, facts.UnitPct, "", "")
	p.Add("上证指数"+briefIndexTag, -0.52, facts.UnitPct, "", "")
	p.Add("沪深300"+briefIndexTag, -0.8, facts.UnitPct, "", "")
	p.Add(briefUpInd, 5, facts.UnitCount, "", "")
	p.Add(briefDownInd, 25, facts.UnitCount, "", "")
	p.Add("电子"+briefGainerTag, 1.2, facts.UnitPct, "", "")
	p.Add("银行"+briefLoserTag, -2.1, facts.UnitPct, "", "")
	p.Note("数据健康提示：财报不完整，相关结论仅供参考")
	got := marketBriefRule(p)
	want := "结论：上一交易日上涨 1,200 家[F1]、下跌 3,900 家[F2]，普跌；沪深成交额 9876 亿元[F5]，较上一交易日同一时刻缩量 12.30%[F6]。\n" +
		"- 指数：上证指数 −0.52%[F7]，沪深300 −0.80%[F8]。\n" +
		"- 涨停 31 家[F3]，跌停 12 家[F4]。\n" +
		"- 行业：领涨 电子 +1.20%[F11]；领跌 银行 −2.10%[F12]；上涨行业 5 个[F9]、下跌 25 个[F10]。\n" +
		"- 部分数据不完整，结论仅供参考，详见“依据”。"
	if got != want {
		t.Fatalf("rule =\n%s\nwant\n%s", got, want)
	}
	if res := facts.Cite(got, p, facts.Options{}); res.Voided || len(res.Removed) != 0 || len(res.Cites) != 12 {
		t.Fatalf("rule fails checker: %+v", res)
	}
	q := facts.NewPack("market_brief", "cn")
	q.Add(briefUp, 2600, facts.UnitCount, "", "")
	q.Add(briefDown, 2400, facts.UnitCount, "", "")
	if got := marketBriefRule(q); got != "结论：上涨 2,600 家[F1]、下跌 2,400 家[F2]，涨多跌少。" {
		t.Fatalf("minimal rule = %q", got)
	}
}

// 没配模型：示范卡出规则摘要（扫描前说明原因、不拼 0），用量接口列出位置与上限，上限可调。
func TestMarketBriefInsightWithoutModel(t *testing.T) {
	h, cookies, st, srv := newChatServer(t, "", nil)
	fakeHomeCloud(srv)
	in := decodeInsight(t, h, cookies, http.MethodGet, "/api/ai/insight?kind=market_brief&subject=cn", "")
	if !in.Empty || in.Reason == "" || in.Headline != "" || in.Pending {
		t.Fatalf("before scan = %+v", in)
	}
	seedHomeCloud(t, srv, st)
	in = decodeInsight(t, h, cookies, http.MethodGet, "/api/ai/insight?kind=market_brief", "")
	if in.Empty || in.Mode != insight.ModeRule || in.Fallback != insight.FallbackNotConfigured || in.Pending || in.Configured ||
		!strings.Contains(in.Headline, "沪深成交额") || len(in.Cites) < 5 || len(in.Points) < 2 {
		t.Fatalf("rule insight = %+v", in)
	}
	byID := map[string]facts.Fact{}
	for _, f := range in.Facts {
		byID[f.ID] = f
	}
	for _, id := range in.Cites {
		if f, ok := byID[id]; !ok || f.Source == "" || f.AsOf == "" {
			t.Fatalf("cite %s has no fact with source/asOf: %+v", id, in.Facts)
		}
	}
	pack, err := srv.marketBriefPack(t.Context(), "cn")
	if err != nil {
		t.Fatal(err)
	}
	if res := facts.Cite(marketBriefRule(pack), pack, facts.Options{}); res.Voided || len(res.Removed) != 0 {
		t.Fatalf("rule on live pack fails checker: %+v", res)
	}
	for _, bad := range []string{"/api/ai/insight?kind=nope&subject=cn", "/api/ai/insight?kind=market_brief&subject=hk"} {
		if w := do(h, http.MethodGet, bad, "", cookies, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, w.Code)
		}
	}

	usage := getJSON(t, h, cookies, "/api/ai/usage").(map[string]any)
	kinds, _ := usage["kinds"].([]any)
	if usage["configured"] != false || len(kinds) == 0 {
		t.Fatalf("usage = %v", usage)
	}
	first := kinds[0].(map[string]any)
	if first["kind"] != "market_brief" || first["limit"] != float64(InsightLimitTodayBrief) || first["used"] != 0.0 {
		t.Fatalf("usage kind = %v", first)
	}
	put := func(body string, want int) {
		t.Helper()
		if w := do(h, http.MethodPut, "/api/ai/usage/limits", body, cookies, "http://mt.local"); w.Code != want {
			t.Fatalf("PUT %s: %d %s", body, w.Code, w.Body)
		}
	}
	put(`{"limits":{"market_brief":3}}`, http.StatusOK)
	put(`{"limits":{"nope":3}}`, http.StatusBadRequest)
	put(`{"limits":{"market_brief":-1}}`, http.StatusBadRequest)
	put(`{"limits":{}}`, http.StatusBadRequest)
	usage = getJSON(t, h, cookies, "/api/ai/usage").(map[string]any)
	if k := usage["kinds"].([]any)[0].(map[string]any); k["limit"] != 3.0 || k["defaultLimit"] != float64(InsightLimitTodayBrief) {
		t.Fatalf("limit not saved: %v", k)
	}
}

// 配了模型：第一次读返回规则版并在后台生成；生成后读到核对过的 AI 版（引用能在依据里找到原值）；
// “重新生成”计入额度并记审计；关闭 AI 后回到规则摘要。
func TestMarketBriefInsightWithModel(t *testing.T) {
	var model *chatModel
	model = &chatModel{respond: func(n int, w http.ResponseWriter, _ *http.Request) {
		msgs, _ := model.body(n - 1)["messages"].([]any)
		user, _ := msgs[len(msgs)-1].(map[string]any)["content"].(string)
		const marker = "事实包（JSON）：\n"
		var pack struct {
			Facts []struct {
				ID      string `json:"id"`
				Label   string `json:"label"`
				Display string `json:"display"`
			} `json:"facts"`
		}
		if i := strings.Index(user, marker); i >= 0 {
			_ = json.NewDecoder(strings.NewReader(user[i+len(marker):])).Decode(&pack)
		}
		find := func(label string) (string, string) {
			for _, f := range pack.Facts {
				if f.Label == label {
					return f.Display, f.ID
				}
			}
			return "?", "F99"
		}
		upD, upID := find(briefUp)
		amtD, amtID := find(briefAmount)
		reply := fmt.Sprintf("结论：上涨 %s[%s]，沪深成交额 %s[%s]。\n- 资金面平稳。\n- 建议买入 100 股。", upD, upID, amtD, amtID)
		writeJSON(w, http.StatusOK, map[string]any{"model": "chat-model", "choices": []any{map[string]any{"message": map[string]any{"content": reply}}},
			"usage": map[string]any{"prompt_tokens": 900, "completion_tokens": 60}})
	}}
	ts := model.start(t)
	h, cookies, st, srv := newChatServer(t, ts.URL, nil)
	fakeHomeCloud(srv)
	seedHomeCloud(t, srv, st)
	in := decodeInsight(t, h, cookies, http.MethodGet, "/api/ai/insight?kind=market_brief&subject=cn", "")
	if in.Mode != insight.ModeRule || !in.Pending || !in.Configured {
		t.Fatalf("first read = %+v", in)
	}
	deadline := time.Now().Add(10 * time.Second)
	for in.Mode != insight.ModeAI && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		in = decodeInsight(t, h, cookies, http.MethodGet, "/api/ai/insight?kind=market_brief&subject=cn", "")
	}
	if in.Mode != insight.ModeAI || in.Model != "chat-model" || in.TokensIn != 900 || in.Removed != 1 || strings.Contains(in.Text, "买入") ||
		!strings.HasPrefix(in.Headline, "上涨 ") || len(in.Cites) != 2 || len(in.Points) != 1 {
		t.Fatalf("ai insight = %+v", in)
	}
	byID := map[string]facts.Fact{}
	for _, f := range in.Facts {
		byID[f.ID] = f
	}
	for _, id := range in.Cites {
		if f, ok := byID[id]; !ok || !strings.Contains(in.Headline, f.Display()) {
			t.Fatalf("cite %s does not match original value: %+v / %s", id, f, in.Headline)
		}
	}
	if model.count() != 1 {
		t.Fatalf("background generation called model %d times", model.count())
	}
	system, _ := model.body(0)["messages"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(system, "脉图投研") || !strings.Contains(system, "[F3]") {
		t.Fatalf("system prompt = %s", system)
	}
	in = decodeInsight(t, h, cookies, http.MethodPost, "/api/ai/insight", `{"kind":"market_brief","subject":"cn","force":true}`)
	if in.Mode != insight.ModeAI || model.count() != 2 {
		t.Fatalf("regenerate = %+v (%d calls)", in, model.count())
	}
	if audits, err := st.RecentAudits(t.Context(), "ai.insight.regenerate", 5); err != nil || len(audits) != 1 {
		t.Fatalf("audit = %+v %v", audits, err)
	}
	usage := getJSON(t, h, cookies, "/api/ai/usage").(map[string]any)
	k := usage["kinds"].([]any)[0].(map[string]any)
	total := usage["monthTotal"].(map[string]any)
	if k["used"] != 2.0 || k["calls"] != 2.0 || total["tokensIn"] != 1800.0 || total["tokensOut"] != 120.0 || usage["model"] != "chat-model" {
		t.Fatalf("usage = %v", usage)
	}
	srv.ai.Apply(config.DefaultAI(), "")
	if in = decodeInsight(t, h, cookies, http.MethodGet, "/api/ai/insight?kind=market_brief&subject=cn", ""); in.Mode != insight.ModeRule || in.Fallback != insight.FallbackNotConfigured {
		t.Fatalf("after disabling AI = %+v", in)
	}
}
