package web

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBacktestSufficiencyNeedsAboutOneYear(t *testing.T) {
	if s := backtestSufficiency(0); s.Sufficient || !strings.Contains(s.Reason, "尚未同步") {
		t.Fatalf("0 天：%+v", s)
	}
	if s := backtestSufficiency(120); s.Sufficient || !strings.Contains(s.Reason, "只有 120 个交易日") {
		t.Fatalf("120 天：%+v", s)
	}
	if s := backtestSufficiency(backtestMinDays); !s.Sufficient || s.Reason != "" {
		t.Fatalf("%d 天：%+v", backtestMinDays, s)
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
