package store

import (
	"testing"

	ds "market-thermometer/internal/datasource"
)

func TestScreenerSnapshotInvalidatesAfterStockBarsWrite(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	rows := []ScreenerRow{{Code: "600000", Date: "2026-12-01", Close: 10}}
	if err := s.SaveStockBars(ctx, "fixture", map[string][]ds.StockBar{"600000": {{Date: "2026-12-01", Close: 10, Mult: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveScreenerSnapshot(ctx, "2026-12-01", rows); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := s.LoadScreenerSnapshot(ctx); err != nil || !ok {
		t.Fatalf("fresh snapshot not loaded: %v %v", ok, err)
	}
	if err := s.SaveStockBars(ctx, "fixture", map[string][]ds.StockBar{"600000": {{Date: "2026-12-02", Close: 11, Mult: 1}}}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := s.LoadScreenerSnapshot(ctx); err != nil || ok {
		t.Fatalf("stale snapshot loaded after new bars: %v %v", ok, err)
	}
}
