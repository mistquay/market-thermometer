package web

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/store"
)

// 境内宽基指数只差几个时，数据状态要写明是哪几个、停在哪天，而不只是“7 / 8 个已更新”。
func TestIndexHealthNamesLaggingIndices(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := t.Context()
	now := time.Date(2026, 12, 11, 21, 0, 0, 0, ds.Shanghai)
	var lagName string
	for i, def := range ds.MajorIndices {
		date := "2026-12-11"
		if i == len(ds.MajorIndices)-1 {
			date, lagName = "2026-12-09", def.Name
		}
		if def.Code == "000300" {
			// 沪深300 没有 index_bar，只有核心指标收盘价：不能算成“没有日线”
			if _, err := st.UpsertPoints(ctx, ds.CNHS300Close, "tencent", []ds.Point{{Date: date, Value: 3989}}, now); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := st.UpsertIndexBars(ctx, def.Code, "test", []ds.IndexDailyBar{{Date: date, Close: 1000}}, now); err != nil {
			t.Fatal(err)
		}
	}
	d := (&Server{store: st}).indexHealth(ctx, now, false, "2026-12-11")
	if d.Status != job.HealthPartial || !strings.Contains(d.Detail, lagName+"（停在 2026-12-09）") || strings.Contains(d.Detail, "没有日线") || !strings.HasPrefix(d.Detail, fmt.Sprintf("%d / %d", len(ds.MajorIndices)-1, len(ds.MajorIndices))) {
		t.Fatalf("index health = %s %q", d.Status, d.Detail)
	}
}

func TestLaggingSummary(t *testing.T) {
	if got := laggingSummary([]string{"a", "b"}, 3); got != "a、b" {
		t.Fatalf("short = %q", got)
	}
	if got := laggingSummary([]string{"a", "b", "c", "d", "e"}, 3); got != "a、b、c 等 5 项" {
		t.Fatalf("long = %q", got)
	}
}
