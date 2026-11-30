package web

import (
	"context"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
)

type screenerStockSource struct{}

func (screenerStockSource) Name() string { return "screener-test" }

func (screenerStockSource) ListStocks(context.Context) ([]ds.Stock, error) {
	return nil, ds.ErrNotSupported
}

func (screenerStockSource) Bars(context.Context, string, string, string) ([]ds.StockBar, error) {
	return []ds.StockBar{{Date: "2026-11-30", Close: 100, Mult: 1}}, nil
}

func TestStockRefreshInvalidatesScreenerCache(t *testing.T) {
	_, st := newTestServerStore(t)
	runner := job.NewRunner(st, nil, market.CN, time.Now())
	runner.SetStocks([]ds.StockSource{screenerStockSource{}}, 1)
	s := New(Options{}, st, nil, runner)
	defer s.CloseLiveQuotes()
	s.screenerCache.rows = []store.ScreenerRow{{}}
	s.screenerCache.builtAt = time.Now()
	s.screenerCache.asOf = "2026-11-27"
	if _, err := runner.FetchStockRange(t.Context(), "600519", ds.KindStock, "2026-11-01", "2026-11-30"); err != nil {
		t.Fatal(err)
	}
	if len(s.screenerCache.rows) != 0 || !s.screenerCache.builtAt.IsZero() || s.screenerCache.asOf != "" {
		t.Fatal("screener cache retained the previous snapshot after a stock refresh")
	}
}
