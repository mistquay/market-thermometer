package web

import (
	"encoding/json"
	"strings"
	"testing"

	"market-thermometer/internal/engine"
)

func TestBacktestSufficiencyNeedsAboutOneYear(t *testing.T) {
	if s := backtestSufficiency(0, 0); s.Sufficient || !strings.Contains(s.Reason, "尚未同步") {
		t.Fatalf("0 天：%+v", s)
	}
	if s := backtestSufficiency(120, 120); s.Sufficient || !strings.Contains(s.Reason, "只有 120 个交易日") {
		t.Fatalf("120 天：%+v", s)
	}
	if s := backtestSufficiency(backtestMinDays, 1); !s.Sufficient || s.Reason != "" {
		t.Fatalf("%d 天：%+v", backtestMinDays, s)
	}
	// 缺 PE：天数够，但估值档全部未知，估值相关策略全是 0。
	if s := backtestSufficiency(3000, 0); s.Sufficient || !strings.Contains(s.Reason, "市盈率") || strings.Contains(s.Reason, "%!") {
		t.Fatalf("缺估值档：%+v", s)
	}
}

func TestCountTieredOnlyCountsKnownTiersInRange(t *testing.T) {
	days := []engine.Day{{Date: "2020-01-02"}, {Date: "2020-01-03", Tier: engine.TierFair}, {Date: "2021-01-04", Tier: engine.TierCheap}}
	if n := countTiered(days, "2020-01-01", "2020-12-31"); n != 1 {
		t.Fatalf("countTiered = %d", n)
	}
	if n := countTiered(days[:1], "2020-01-01", "2020-12-31"); n != 0 {
		t.Fatalf("countTiered without tiers = %d", n)
	}
}

func TestRadarSufficiencyNeedsAtLeastOnePE(t *testing.T) {
	pe := 13.0
	if s := radarSufficiency([]radarRow{{Error: "无行情数据"}, {PE: &pe, Error: "x"}}); s.Sufficient {
		t.Fatalf("带 error 的行不算：%+v", s)
	}
	if s := radarSufficiency([]radarRow{{Error: "无行情数据"}, {PE: &pe}}); !s.Sufficient {
		t.Fatalf("一个指数有 PE 即可：%+v", s)
	}
}

// 空库时统计类接口返回 200 + sufficient:false + 白话原因，不返回全零结构。
func TestStatisticsEndpointsReportInsufficientOnEmptyStore(t *testing.T) {
	h := newTestServer(t)
	ck := do(h, "POST", "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	for _, tc := range []struct {
		method, path, body, reason string
	}{
		{"GET", "/api/screener/factor-research", "", "300 只股票"},
		{"GET", "/api/market/breadth-detail", "", "还没有全市场个股日线"},
		{"GET", "/api/sector-etfs", "", "只有 0 只"},
		{"POST", "/api/backtest", `{}`, "尚未同步"},
	} {
		w := do(h, tc.method, tc.path, tc.body, ck, "http://mt.local")
		var v struct {
			Sufficient *bool           `json:"sufficient"`
			Reason     string          `json:"reason"`
			Factors    json.RawMessage `json:"factors"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body)
		}
		if v.Sufficient == nil || *v.Sufficient || !strings.Contains(v.Reason, tc.reason) {
			t.Fatalf("%s: sufficient=%v reason=%q", tc.path, v.Sufficient, v.Reason)
		}
		if v.Factors != nil && string(v.Factors) != "[]" {
			t.Fatalf("%s: 样本不足时不应返回因子统计：%s", tc.path, v.Factors)
		}
	}
}
