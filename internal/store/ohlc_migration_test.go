package store

import (
	"path/filepath"
	"testing"

	ds "market-thermometer/internal/datasource"
)

func TestStockDailyExtOHLCMigrationOnOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ohlc.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	const code = "600519"
	if err := s.SaveStockBars(t.Context(), "mock", map[string][]ds.StockBar{code: {
		{Date: "2026-11-26", Close: 100, Mult: 1}, {Date: "2026-11-27", Close: 100, Mult: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStockExt(t.Context(), map[string][]ds.StockExt{code: {
		{Date: "2026-11-26", Open: 110, High: 95, Low: 105},
		{Date: "2026-11-27", Open: 90, High: 95, Low: 96},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.duck.Exec(`DELETE FROM analytical_migration WHERE name='stock_daily_ext_ohlc_v1'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.StockExt(t.Context(), code)
	if err != nil || len(rows) != 2 || rows[0].High != 110 || rows[0].Low != 100 || rows[1].High != 100 || rows[1].Low != 90 {
		t.Fatalf("sanitized rows: %v (%v)", rows, err)
	}
	if err := s.sanitizeStockDailyExt(); err != nil {
		t.Fatal(err)
	}
}

func TestStockExtClampsOnWrite(t *testing.T) {
	s, ctx := openTemp(t), t.Context()
	const code, date = "600519", "2026-12-01"
	if err := s.SaveStockBars(ctx, "fixture", map[string][]ds.StockBar{code: {{Date: date, Close: 12, Mult: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveStockExt(ctx, map[string][]ds.StockExt{code: {{Date: date, Open: 10, High: 11, Low: 11}}}); err != nil {
		t.Fatal(err)
	}
	var high, low float64
	if err := s.duck.QueryRowContext(ctx, `SELECT high,low FROM stock_daily_ext WHERE code=?`, code).Scan(&high, &low); err != nil || high != 12 || low != 10 {
		t.Fatalf("written OHLC high=%v low=%v: %v", high, low, err)
	}
}
