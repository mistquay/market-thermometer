package job

import (
	"context"
	"errors"
	"slices"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
)

// recordingCoreSource 记录每个指标的请求起点，并按请求区间返回工作日数据。
type recordingCoreSource struct {
	name string
	mu   sync.Mutex
	from map[ds.MetricID]time.Time
}

func (s *recordingCoreSource) Name() string { return s.name }

func (s *recordingCoreSource) Provides() []ds.MetricID {
	return []ds.MetricID{ds.CNHS300Close, ds.CNHS300PE}
}

func (s *recordingCoreSource) Fetch(_ context.Context, id ds.MetricID, from, to time.Time) ([]ds.Point, error) {
	s.mu.Lock()
	s.from[id] = from
	s.mu.Unlock()
	var pts []ds.Point
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			pts = append(pts, ds.Point{Date: day.Format(time.DateOnly), Value: 10})
		}
	}
	return pts, nil
}

func newFastSyncRunner(t *testing.T, now time.Time, start time.Time) (*Runner, *store.Store, *recordingCoreSource) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "fast.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	src := &recordingCoreSource{name: "test-fast-core-" + strings.ReplaceAll(t.Name(), "/", "-"), from: map[ds.MetricID]time.Time{}}
	ds.Register(src.name, func(ds.Env) (ds.Source, error) { return src, nil })
	t.Cleanup(func() { ds.Unregister(src.name) })
	hub, err := ds.NewHub(ds.Env{}, []string{src.name}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(st, hub, market.CN, start)
	r.now = func() time.Time { return now }
	return r, st, src
}

func jobLogContains(st *Status, text string) bool {
	for _, line := range st.Log {
		if strings.Contains(line, text) {
			return true
		}
	}
	return false
}

// V3：空库时极速同步自动升级为完整同步（从 backfill_start 拉起、不设 4.5 秒预算）。
func TestFastSyncUpgradesWhenCoreHistoryMissing(t *testing.T) {
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, ds.Shanghai)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	r, st, src := newFastSyncRunner(t, now, start)
	status, err := r.RunSyncFast(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if status.State != "done" || !jobLogContains(status, "自动升级为完整同步") {
		t.Fatalf("status: %+v", status)
	}
	if !src.from[ds.CNHS300PE].Equal(start) || !src.from[ds.CNHS300Close].Equal(start) {
		t.Fatalf("must fetch full history: %+v", src.from)
	}
	inputs, err := CheckCoreInputs(t.Context(), st, r.runtime(t.Context()).hub, market.CN, now, false)
	if err != nil || !CoreHistoryReady(inputs) {
		t.Fatalf("core history after upgrade: %+v %v", inputs, err)
	}

	// 历史已就绪后再跑极速同步：不再升级，只做增量。
	second, err := r.RunSyncFast(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if jobLogContains(second, "自动升级为完整同步") || !src.from[ds.CNHS300PE].After(now.AddDate(0, 0, -30)) {
		t.Fatalf("second fast sync must stay incremental: %+v %+v", second, src.from)
	}
}

// laggingAmountSource 的全市场成交额只到 12-08（主源成功但落后两天）。
type laggingAmountSource struct{ name string }

func (s laggingAmountSource) Name() string            { return s.name }
func (s laggingAmountSource) Provides() []ds.MetricID { return []ds.MetricID{ds.CNCSIAllAmount} }
func (s laggingAmountSource) Fetch(context.Context, ds.MetricID, time.Time, time.Time) ([]ds.Point, error) {
	return []ds.Point{{Date: "2026-12-07", Value: 1.1e12}, {Date: "2026-12-08", Value: 1.2e12}}, nil
}

// V3：主源成功但落后于应有交易日时，用备用源补齐尾部，温度不因成交额晚到而空白。
func TestSyncFillsLaggingTailFromFallback(t *testing.T) {
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, ds.Shanghai)
	st, err := store.Open(filepath.Join(t.TempDir(), "tail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src := laggingAmountSource{name: "test-lagging-amount"}
	ds.Register(src.name, func(ds.Env) (ds.Source, error) { return src, nil })
	t.Cleanup(func() { ds.Unregister(src.name) })
	hub, err := ds.NewHub(ds.Env{}, []string{src.name}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(st, hub, market.CN, now.AddDate(-1, 0, 0))
	r.now = func() time.Time { return now }
	var asked time.Time
	r.indexFallback = func(_ context.Context, code string, amount bool, from, _ time.Time, _ time.Time) (string, []ds.IndexDailyBar, error) {
		if code != "000985" || !amount {
			t.Errorf("fallback request: %s %v", code, amount)
		}
		asked = from
		return "tencent", []ds.IndexDailyBar{{Date: "2026-12-09", Amount: 1.3e12}, {Date: "2026-12-10", Amount: 1.4e12}}, nil
	}
	var metric ds.Metric
	for _, m := range ds.Metrics() {
		if m.ID == ds.CNCSIAllAmount {
			metric = m
		}
	}
	if err := r.syncOne(t.Context(), metric, now.AddDate(0, 0, -10), now, 0); err != nil {
		t.Fatal(err)
	}
	if asked.Format(time.DateOnly) != "2026-12-09" {
		t.Fatalf("fallback must start after the primary's last day: %v", asked)
	}
	if last, err := st.LastDate(t.Context(), ds.CNCSIAllAmount); err != nil || last != "2026-12-10" {
		t.Fatalf("tail not filled: %s %v", last, err)
	}
	if rows, err := st.Series(t.Context(), ds.CNCSIAllAmount, "tencent", "", ""); err != nil || len(rows) != 2 {
		t.Fatalf("fallback rows are stored under their own source: %v %v", rows, err)
	}
}

// partialSource 模拟长历史拉到一半被封：带回已拿到的部分。
type partialSource struct{ name string }

func (s partialSource) Name() string            { return s.name }
func (s partialSource) Provides() []ds.MetricID { return []ds.MetricID{ds.CNHS300PE} }
func (s partialSource) Fetch(context.Context, ds.MetricID, time.Time, time.Time) ([]ds.Point, error) {
	return nil, &ds.PartialFetchError{Source: s.name, Points: []ds.Point{{Date: "2005-01-04", Value: 15}, {Date: "2005-01-05", Value: 15.2}}, Err: &ds.HTTPError{Status: 403}}
}

// V3：主源中途被封时先保存已拿到的部分历史，下次从断点续拉。
func TestSyncSavesPartialHistory(t *testing.T) {
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, ds.Shanghai)
	st, err := store.Open(filepath.Join(t.TempDir(), "partial.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src := partialSource{name: "test-partial-pe"}
	ds.Register(src.name, func(ds.Env) (ds.Source, error) { return src, nil })
	t.Cleanup(func() { ds.Unregister(src.name) })
	hub, err := ds.NewHub(ds.Env{}, []string{src.name}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(st, hub, market.CN, time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC))
	r.now = func() time.Time { return now }
	r.peFallback = func(context.Context, time.Time, time.Time, time.Time) ([]ds.Point, error) {
		return nil, errors.New("push2 502")
	}
	var metric ds.Metric
	for _, m := range ds.Metrics() {
		if m.ID == ds.CNHS300PE {
			metric = m
		}
	}
	if err := r.syncOne(t.Context(), metric, time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC), now, 0); err == nil {
		t.Fatal("the metric is still incomplete, syncOne must report the failure")
	}
	if rows, err := st.Series(t.Context(), ds.CNHS300PE, src.name, "", ""); err != nil || len(rows) != 2 {
		t.Fatalf("partial history must be saved: %v %v", rows, err)
	}
}

// 中证全指成交额：中证官网、东财、通达信 000985 都拿不到时，本地还没有成交额才用国证A指代用；
// 已有其他来源的成交额时不拼接代用值。
func TestAmountFallbackUsesGuozhengAOnlyWithoutOtherHistory(t *testing.T) {
	now := time.Date(2026, 12, 11, 21, 0, 0, 0, ds.Shanghai)
	r, st, _ := newFastSyncRunner(t, now, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	var asked []string
	r.indexFallback = func(_ context.Context, code string, amount bool, _, _ time.Time, _ time.Time) (string, []ds.IndexDailyBar, error) {
		asked = append(asked, code)
		if code == ds.CSIAllAmountProxyCode && amount {
			return "tdx", []ds.IndexDailyBar{{Date: "2026-12-10", Close: 5800, Amount: 1.6e12}, {Date: "2026-12-11", Close: 5853, Amount: 1.67e12}}, nil
		}
		return "", nil, errors.New("无可用成交额备用源: []")
	}
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, ds.Shanghai), now
	src, pts, err := r.fallbackMetric(t.Context(), ds.CNCSIAllAmount, from, to)
	if err != nil || src != ds.CSIAllAmountProxySource || len(pts) != 2 || pts[1].Value != 1.67e12 {
		t.Fatalf("proxy fallback: src=%q pts=%v err=%v asked=%v", src, pts, err, asked)
	}
	if _, err := st.UpsertPoints(t.Context(), ds.CNCSIAllAmount, "csindex", []ds.Point{{Date: "2026-12-09", Value: 1.5e12}}, now); err != nil {
		t.Fatal(err)
	}
	asked = nil
	if src, _, err := r.fallbackMetric(t.Context(), ds.CNCSIAllAmount, from, to); err == nil || src != "" || slices.Contains(asked, ds.CSIAllAmountProxyCode) {
		t.Fatalf("with csindex history the proxy must not be spliced in: src=%q err=%v asked=%v", src, err, asked)
	}
}
