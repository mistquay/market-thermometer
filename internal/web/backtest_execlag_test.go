package web

import (
	"encoding/json"
	"testing"
)

// config 里没给 execLag 时沿用默认的下一交易日收盘成交（1）；显式传 0 仍然允许；越界拒绝。
func TestBacktestRequestExecLagDefaultsToNextClose(t *testing.T) {
	h, _ := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"no config", `{}`, 1},
		{"config without execLag", `{"config":{"from":"2019-06-01","split":"2020-01-01"}}`, 1},
		{"explicit 0", `{"config":{"from":"2019-06-01","split":"2020-01-01","execLag":0}}`, 0},
		{"explicit 1", `{"config":{"from":"2019-06-01","split":"2020-01-01","execLag":1}}`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := do(h, "POST", "/api/backtest/ablation", tc.body, cookies, "http://mt.local")
			var out struct {
				ExecLag *int `json:"execLag"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || out.ExecLag == nil || *out.ExecLag != tc.want {
				t.Fatalf("status=%d body=%s err=%v, want execLag %d", w.Code, w.Body, err, tc.want)
			}
		})
	}
	if w := do(h, "POST", "/api/backtest/ablation", `{"config":{"from":"2019-06-01","execLag":2}}`, cookies, "http://mt.local"); w.Code != 400 {
		t.Fatalf("execLag 2 should be rejected: %d %s", w.Code, w.Body)
	}
}
