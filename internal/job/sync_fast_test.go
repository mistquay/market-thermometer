package job

import (
	"context"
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
