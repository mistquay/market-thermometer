package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/job"
	"market-thermometer/internal/screen"
	"market-thermometer/internal/store"
)

func TestTrackTier(t *testing.T) {
	lagging, beating := f64(-0.025), f64(0.01)
	liveUp := job.TrackLive{N: 40, AvgExcess: f64(0.004)}
	liveDown := job.TrackLive{N: 40, AvgExcess: f64(-0.004)}
	liveRetOnly := job.TrackLive{N: 40, AvgRet: f64(0.02)}
	cases := []struct {
		name       string
		bt         *float64
		live       job.TrackLive
		sufficient bool
		want       string
	}{
		{"backtest lags, no live", lagging, job.TrackLive{}, false, tierAvoid},
		{"backtest lags even if live beats", lagging, liveUp, true, tierAvoid},
		{"backtest beats, live insufficient", beating, job.TrackLive{Count: 5}, false, tierWatch},
		{"backtest beats, live beats", beating, liveUp, true, tierTrust},
		{"backtest beats, live lags", beating, liveDown, true, tierAvoid},
		{"no backtest, no samples", nil, job.TrackLive{}, false, tierWatch},
		{"no backtest, live beats", nil, liveUp, true, tierTrust},
		{"no backtest, live return only", nil, liveRetOnly, true, tierTrust},
		{"no backtest, live lags", nil, liveDown, true, tierAvoid},
	}
	for _, c := range cases {
		got, reason := trackTier(c.bt, c.live, c.sufficient)
		if got != c.want || reason == "" {
			t.Errorf("%s: tier=%s reason=%q, want %s", c.name, got, reason, c.want)
		}
	}
}

func TestPositionHitRate(t *testing.T) {
	closes := []float64{10, 11, 12, 11, 10, 9}
	// 偏多（0.8）后 1 日涨 → 命中（前两天）；偏空（0.2）后 1 日跌 → 命中；0.5 不计；
	// 第 5 天偏多但之后跌 → 不中；最后一天没有前瞻收益不计。共 4 次，命中 3 次。
	weights := []float64{0.8, 0.8, 0.2, 0.5, 0.8, 0.8}
	n, rate := positionHitRate(weights, closes, 1)
	if n != 4 || rate == nil || !near(*rate, 0.75) {
		t.Fatalf("n=%d rate=%v", n, rate)
	}
	if n, rate := positionHitRate([]float64{0.5, 0.5}, []float64{1, 2}, 1); n != 0 || rate != nil {
		t.Fatalf("neutral only: n=%d rate=%v", n, rate)
	}
}

func TestTimingAdverseMedian(t *testing.T) {
	signals := []backtest.Signal{
		{Source: "thermometer", Side: 1, MAE: f64(-0.10)},
		{Source: "thermometer", Side: -1, MAE: f64(0.04)}, // 看空信号后最多涨了 4%：不利 −4%
		{Source: "thermometer", Side: 1, MAE: f64(-0.02)},
		{Source: "valuation", Side: 1, MAE: f64(-0.50)}, // 其他来源不计
	}
	got := timingAdverseMedian(signals)
	if got == nil || !near(*got, -0.04) {
		t.Fatalf("median = %v", got)
	}
	if timingAdverseMedian(nil) != nil {
		t.Fatal("no signals should be nil")
	}
}

func TestTrackOverviewEndpoint(t *testing.T) {
	h, _ := newTestServerStore(t)
	ck := testAdminCookies(t, h)
	if w := do(h, http.MethodGet, "/api/track-record/overview?horizon=7", "", ck, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("bad horizon: %d", w.Code)
	}
	w := do(h, http.MethodGet, "/api/track-record/overview", "", ck, "")
	var resp trackOverviewResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); w.Code != http.StatusOK || err != nil {
		t.Fatalf("overview: %d %s (%v)", w.Code, w.Body, err)
	}
	if resp.Horizon != 20 || resp.MinSamples != job.TrackMinSamples || len(resp.Rows) < 5 {
		t.Fatalf("overview = %+v", resp)
	}
	kinds := map[string]bool{}
	total := 0
	for _, row := range resp.Rows {
		kinds[row.Kind] = true
		// 空库：没有回测也没有上线记录，一律“待观察”，并用白话说明原因，不给比率
		if row.Tier != tierWatch || row.TierReason == "" || row.Backtest.Available || row.Backtest.Note == "" || row.Live.Note == "" {
			t.Fatalf("empty row = %+v", row)
		}
		if row.Live.HitRate != nil || row.Live.Excess != nil || row.Backtest.Excess != nil {
			t.Fatalf("empty row must not carry ratios: %+v", row)
		}
	}
	for _, kind := range append(store.SignalKinds, store.SignalNewsAI) {
		if !kinds[kind] {
			t.Fatalf("missing kind %s", kind)
		}
	}
	for _, n := range resp.Counts {
		total += n
	}
	if total != len(resp.Rows) || resp.Counts[tierWatch] != len(resp.Rows) {
		t.Fatalf("counts = %v rows = %d", resp.Counts, len(resp.Rows))
	}
}

// V13：从头到尾空仓的方案回测（全市场日线、估值还没补齐时常见）在总览和战绩条里都不当战绩，并说明原因。
func TestPresetBacktestWithoutPicksIsNotATrackRecord(t *testing.T) {
	h, st := newTestServerStore(t)
	ck := testAdminCookies(t, h)
	empty, _ := json.Marshal(job.PresetBacktest{Preset: "big-value", Factor: "value", From: "2023-12-11", To: "2026-12-10",
		BenchCAGR: 0.055, ExcessCAGR: -0.055, Rebalances: 36, Universe: 5000, Version: job.PresetBacktestVersion, ComputedAt: "2026-12-10T10:00:00Z"})
	if err := st.SetSetting(t.Context(), "track.backtest.screener.big-value", string(empty)); err != nil {
		t.Fatal(err)
	}
	w := do(h, http.MethodGet, "/api/track-record/overview", "", ck, "")
	var overview trackOverviewResponse
	if err := json.Unmarshal(w.Body.Bytes(), &overview); w.Code != http.StatusOK || err != nil {
		t.Fatalf("overview: %d %s (%v)", w.Code, w.Body, err)
	}
	found := false
	for _, row := range overview.Rows {
		if row.Kind == store.SignalScreener && row.Subject == "big-value" {
			found = true
			if row.Backtest.Available || row.Backtest.Excess != nil || !strings.Contains(row.Backtest.Note, "一只股票也没选出") {
				t.Fatalf("empty-pick row = %+v", row.Backtest)
			}
		}
	}
	if !found {
		t.Fatal("overview missing big-value")
	}
	w = do(h, http.MethodGet, "/api/track-record?kind=screener&subject=big-value", "", ck, "")
	var rec trackRecordResponse
	if err := json.Unmarshal(w.Body.Bytes(), &rec); w.Code != http.StatusOK || err != nil || rec.Backtest != nil ||
		rec.Verdict != verdictInsufficient || !strings.Contains(rec.Reason, "一只股票也没选出") {
		t.Fatalf("track record: %d %s (%v)", w.Code, w.Body, err)
	}
}

// 有足够样本的方案回测：战绩条带上调仓次数、选出股票的次数和原样方案（前端据此在多因子回测页复算）。
func TestPresetBacktestCarriesReplayableSpec(t *testing.T) {
	h, st := newTestServerStore(t)
	ck := testAdminCookies(t, h)
	p, _ := screen.FindPreset("big-value")
	spec, _ := job.PresetBacktestSpec(p, "2023-12-11", "2026-12-10")
	ok, _ := json.Marshal(job.PresetBacktest{Preset: p.ID, Factor: p.Factor, From: "2023-12-12", To: "2026-12-10", CAGR: 0.08,
		BenchCAGR: 0.055, ExcessCAGR: 0.025, MaxDD: -0.21, Rebalances: 37, Picked: 35, Eligible: 35, Universe: 5000, Spec: &spec,
		Version: job.PresetBacktestVersion, ComputedAt: "2026-12-10T10:00:00Z"})
	if err := st.SetSetting(t.Context(), "track.backtest.screener.big-value", string(ok)); err != nil {
		t.Fatal(err)
	}
	w := do(h, http.MethodGet, "/api/track-record?kind=screener&subject=big-value", "", ck, "")
	var rec trackRecordResponse
	if err := json.Unmarshal(w.Body.Bytes(), &rec); w.Code != http.StatusOK || err != nil || rec.Backtest == nil {
		t.Fatalf("track record: %d %s (%v)", w.Code, w.Body, err)
	}
	bt := rec.Backtest
	if bt.Periods != 37 || bt.Picked != 35 || bt.Spec == nil || bt.Spec.From != "2023-12-11" || bt.Spec.Weights["value"] != 100 ||
		bt.Spec.Screen == nil || bt.Spec.Screen.PEMax == nil || *bt.Spec.Screen.PEMax != 15 {
		t.Fatalf("backtest = %+v spec = %+v", bt, bt.Spec)
	}
}
