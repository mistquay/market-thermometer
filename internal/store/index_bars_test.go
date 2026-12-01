package store

import (
	ds "market-thermometer/internal/datasource"
	"testing"
	"time"
)

func TestIndexBarsStoreOHLCAndPreserveItWithSameClose(t *testing.T) {
	s, ctx, now := openTemp(t), t.Context(), time.Now()
	const date = "2026-11-30"
	if err := s.UpsertIndexBars(ctx, "000300", "fixture", []ds.IndexDailyBar{{Date: date, Open: 98, Close: 100, High: 102, Low: 97}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertIndexBars(ctx, "000300", "close-only", []ds.IndexDailyBar{{Date: date, Close: 100}, {Date: "2026-12-01", Close: 103}}, now); err != nil {
		t.Fatal(err)
	}
	rows, _, err := s.IndexBars(ctx, "000300", date, "2026-12-01")
	if err != nil || len(rows) != 2 || !rows[0].HasRange() || rows[0].Open != 98 || rows[0].High != 102 || rows[0].Low != 97 || rows[1].HasRange() {
		t.Fatalf("index range round-trip: %+v, %v", rows, err)
	}
}
