package web

import (
	"context"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestIndexHistoryPersistsIncrementalTail(t *testing.T) {
	_, st := newTestServerStore(t)
	now := time.Date(2026, 11, 30, 18, 0, 0, 0, ds.Shanghai)
	from := now.AddDate(-1, 0, 0)
	if err := st.UpsertIndexBars(t.Context(), "000300", "tdx", []ds.IndexDailyBar{{Date: "2026-11-27", Close: 4063.06}}, now); err != nil {
		t.Fatal(err)
	}
	calls := 0
	fetch := func(_ context.Context, code string, amount bool, start, end, _ time.Time) (string, []ds.IndexDailyBar, error) {
		calls++
		if code != "000300" || amount || start.Format(time.DateOnly) != "2026-11-28" || end.Format(time.DateOnly) != "2026-11-30" {
			t.Fatalf("incremental request: %s %t %s %s", code, amount, start, end)
		}
		return "tencent", []ds.IndexDailyBar{{Date: "2026-11-30", Close: 4114.32}}, nil
	}
	for range 2 {
		// 每轮使用新的服务实例，只共享持久化存储。
		s := &Server{store: st}
		bars, src, err := s.loadIndexHistory(t.Context(), "000300", from, now, fetch)
		if err != nil || len(bars) != 2 || bars[1].Close != 4114.32 || src != "tencent" {
			t.Fatalf("index history: %v %s %v", bars, src, err)
		}
	}
	if calls != 1 {
		t.Fatalf("persistent tail fetches: %d", calls)
	}
}
