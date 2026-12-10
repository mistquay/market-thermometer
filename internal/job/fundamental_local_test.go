package job

import (
	"context"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/market"
)

// dividendStocks 模拟 stockdb：个股源同时能读本地复权表中的现金分红。
type dividendStocks struct{ srcStocks }

func (*dividendStocks) LocalDividends(context.Context, []string, string, string) ([]ds.CashDividend, map[string]bool, error) {
	return nil, nil, nil
}

// 本地分红只从运行时启用的 stockdb 实例读取；未启用（或插件停用、被移出 stocks.sources）时不调用。
func TestLocalDividendSourceFollowsRuntimeStocks(t *testing.T) {
	r := NewRunner(nil, nil, market.CN, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	ctx := context.Background()
	if src := r.localDividendSource(ctx); src != nil {
		t.Fatalf("no stock sources: got %T", src)
	}
	r.SetStocks([]ds.StockSource{&srcStocks{name: "tdx"}}, 1)
	if src := r.localDividendSource(ctx); src != nil {
		t.Fatalf("stockdb disabled: got %T", src)
	}
	sdb := &dividendStocks{srcStocks{name: "stockdb"}}
	r.SetStocks([]ds.StockSource{&srcStocks{name: "tdx"}, sdb}, 1)
	if src := r.localDividendSource(ctx); src != sdb {
		t.Fatalf("stockdb enabled: got %v", src)
	}
}
