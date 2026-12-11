package web

import (
	"context"
	"net/http"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
)

// v4 P16：/api/pm 的统计缓存 30 秒；启用 Polymarket 后第一次请求即失效重算。
func TestPMStatsCacheTTLAndConfigKey(t *testing.T) {
	srv, _, st := newTestServerWithStore(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	clock := base
	srv.now = func() time.Time { return clock }
	save := func(id string) {
		t.Helper()
		ev := ds.PMEvent{ID: id, Slug: id, Title: id, Series: "btc-up-or-down-15m", Start: base.Add(-time.Hour), End: base.Add(-30 * time.Minute), Closed: true}
		if err := st.SavePMEvents(ctx, []ds.PMEvent{ev}, base); err != nil {
			t.Fatal(err)
		}
	}
	events := func() int {
		t.Helper()
		series, book, err := srv.pmCachedStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if book != nil {
			t.Fatalf("盘口没在采集时不该统计盘口：%+v", book)
		}
		n := 0
		for _, x := range series {
			n += x.Events
		}
		return n
	}

	save("e1")
	if got := events(); got != 1 {
		t.Fatalf("第一次统计 %d 个事件，想要 1", got)
	}
	save("e2")
	clock = base.Add(20 * time.Second)
	if got := events(); got != 1 {
		t.Fatalf("30 秒内应沿用缓存，得到 %d", got)
	}
	clock = base.Add(31 * time.Second)
	if got := events(); got != 2 {
		t.Fatalf("过期后应重算，得到 %d", got)
	}

	// 启用 Polymarket（配置状态变化）后不等过期，立即重算。
	save("e3")
	src, err := ds.BuildPrediction(pmBuiltinSource, ds.Env{HTTP: &http.Client{Timeout: time.Second}, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	srv.opt.PM = job.NewPMSyncer(st, src, []string{"btc-up-or-down-15m"}, 30, time.Hour)
	clock = base.Add(32 * time.Second)
	if got := events(); got != 3 {
		t.Fatalf("启用后应立即重算，得到 %d", got)
	}
}
