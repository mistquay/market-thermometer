package web

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/job"
)

// V3：估值档未知时首页不给仓位（不再按“合理”档显示 50%），并说明缺什么、怎么补。
func TestOverviewWithholdsPositionWhenValuationUnknown(t *testing.T) {
	h, st := newTestServerStore(t)
	ctx := context.Background()
	p, _ := st.ActiveParams(ctx, time.Now())
	nan := math.NaN()
	// 只有收盘价：没有 PE，估值档为空。
	if _, err := st.UpsertPoints(ctx, ds.CNHS300Close, "tencent", []ds.Point{{Date: "2026-12-09", Value: 4000}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceScores(ctx, "CN", p.Version(), []engine.Day{
		{Date: "2026-12-09", Close: 4000, ERP: nan, V: nan, T: [4]float64{nan, nan, nan, nan}, TBase: nan, TPct: nan, TS: nan,
			Heat: nan, Leverage: nan, RSID: nan, RSIW: nan, RMix: nan},
	}); err != nil {
		t.Fatal(err)
	}
	// 最近一次同步沪深300 PE 被中证官网拒绝：卡片要写明原因。
	if err := st.SaveJSON(ctx, "health.err."+job.CoreHealthDomainKey(ds.CNHS300PE), map[string]any{"raw": "csindex perf 000300: http 403", "at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	ck := do(h, "POST", "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	w := do(h, "GET", "/api/overview", "", ck, "")
	var body struct {
		Position        *map[string]any `json:"position"`
		PositionBlocked *struct {
			Cause   string   `json:"cause"`
			Reason  string   `json:"reason"`
			Missing []string `json:"missing"`
			Fix     struct {
				Action string `json:"action"`
			} `json:"fix"`
		} `json:"positionBlocked"`
		Inputs []struct {
			Role   string `json:"role"`
			Label  string `json:"label"`
			Status string `json:"status"`
		} `json:"inputs"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatalf("overview: %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `"position":null`) || body.Position != nil {
		t.Fatalf("position must be null when valuation tier is unknown: %s", w.Body)
	}
	if body.PositionBlocked == nil || !strings.Contains(body.PositionBlocked.Reason, "沪深300 市盈率") || body.PositionBlocked.Fix.Action != "sync-core" || body.PositionBlocked.Cause == "" {
		t.Fatalf("positionBlocked: %+v", body.PositionBlocked)
	}
	if !strings.Contains(w.Body.String(), `"temperatureBlocked":{`) {
		t.Fatalf("temperature is NaN, the overview must say why: %s", w.Body)
	}
	statuses := map[string]string{}
	for _, in := range body.Inputs {
		statuses[in.Role] = in.Status
	}
	// 测试 Hub 没有配置数据源，PE 显示为“未配置”；两种状态对仓位都意味着估值不可用。
	if (statuses["pe_ttm"] != "missing" && statuses["pe_ttm"] != "disabled") || statuses["index_close"] != "short" {
		t.Fatalf("inputs: %+v", body.Inputs)
	}

	// 估值档已知时照常给出仓位，且不带 positionBlocked。
	if err := st.ReplaceScores(ctx, "CN", p.Version(), []engine.Day{
		{Date: "2026-12-09", Close: 4000, ERP: 0.05, V: 20, Tier: engine.TierCheap, T: [4]float64{40, 13, nan, 4}, TBase: 19, TPct: 5, TS: 30,
			Heat: 1.8, Leverage: 7, RSID: 30, RSIW: 35, RMix: 33},
	}); err != nil {
		t.Fatal(err)
	}
	w = do(h, "GET", "/api/overview", "", ck, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"position":{`) || strings.Contains(w.Body.String(), "positionBlocked") || strings.Contains(w.Body.String(), "temperatureBlocked") {
		t.Fatalf("overview with tier: %d %s", w.Code, w.Body)
	}
}
