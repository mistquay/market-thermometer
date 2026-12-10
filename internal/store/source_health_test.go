package store

import (
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestAccumulateSourceHealthAddsAcrossProcesses(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	t0 := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)
	if err := s.AccumulateSourceHealth(ctx, []ds.SourceHealth{{Host: "push2.eastmoney.com", Requests: 10, Successes: 9, Failures: 1, Forbidden: 1, LastStatus: 200, LastMs: 80, LastAt: t0}}); err != nil {
		t.Fatal(err)
	}
	// 进程重启后从 0 开始计数：新增量必须累加到库里的历史上，而不是覆盖。
	if err := s.AccumulateSourceHealth(ctx, []ds.SourceHealth{{Host: "push2.eastmoney.com", Requests: 2, Failures: 2, LastStatus: 403, LastMs: 30, LastAt: t0.Add(time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	// 另一个进程晚到的、时间更早的增量：计数照加，最近状态不回退。
	if err := s.AccumulateSourceHealth(ctx, []ds.SourceHealth{{Host: "push2.eastmoney.com", Requests: 1, Successes: 1, LastStatus: 200, LastMs: 5, LastAt: t0.Add(-time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	items, err := s.SourceHealth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items: %+v", items)
	}
	got := items[0]
	if got.Requests != 13 || got.Successes != 10 || got.Failures != 3 || got.Forbidden != 1 {
		t.Fatalf("counters must accumulate: %+v", got)
	}
	if got.LastStatus != 403 || got.LastMs != 30 || !got.LastAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("last status must come from the newest delta: %+v", got)
	}
}

func TestAccumulateSourceHealthEmptyIsNoop(t *testing.T) {
	s := openTestStore(t)
	if err := s.AccumulateSourceHealth(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	items, err := s.SourceHealth(t.Context())
	if err != nil || len(items) != 0 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}
