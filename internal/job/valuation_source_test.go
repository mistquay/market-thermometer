package job

import (
	"context"
	"errors"
	"testing"

	ds "market-thermometer/internal/datasource"
)

// fakeValuationSource 声明能提供估值；pingErr 非空时表示服务不可达。
type fakeValuationSource struct {
	name    string
	pingErr error
	pings   int
}

func (f *fakeValuationSource) Name() string                                   { return f.name }
func (f *fakeValuationSource) ListStocks(context.Context) ([]ds.Stock, error) { return nil, nil }
func (f *fakeValuationSource) Bars(context.Context, string, string, string) ([]ds.StockBar, error) {
	return nil, nil
}
func (f *fakeValuationSource) TakeExt() map[string][]ds.StockExt { return nil }
func (f *fakeValuationSource) ProvidesValuation() bool           { return true }

type pingingValuationSource struct{ *fakeValuationSource }

func (p pingingValuationSource) Ping(context.Context) error {
	p.pings++
	return p.pingErr
}

// V13：估值数据源要“声明能提供估值”且“探测可达”才算可用；探测结果缓存，不在每次选股请求时重复探测。
func TestHasValuationSourceRequiresReachableSource(t *testing.T) {
	st := openNamesStore(t)
	if newNamesRunner(t, st, nil, shAt("2026-12-10", "18:00")).HasValuationSource(t.Context()) {
		t.Fatal("没有个股数据源时不应报告可用")
	}
	plain := &fakeValuationSource{name: "plain-valuation"}
	if !newNamesRunner(t, st, plain, shAt("2026-12-10", "18:00")).HasValuationSource(t.Context()) {
		t.Fatal("不支持探测的估值数据源按可用处理")
	}
	down := pingingValuationSource{&fakeValuationSource{name: "down-valuation", pingErr: errors.New("connection refused")}}
	r := newNamesRunner(t, st, down, shAt("2026-12-10", "18:00"))
	if r.HasValuationSource(t.Context()) || r.HasValuationSource(t.Context()) {
		t.Fatal("服务不可达时不应报告可用")
	}
	if down.pings != 1 {
		t.Fatalf("探测结果应缓存，实际探测 %d 次", down.pings)
	}
	up := pingingValuationSource{&fakeValuationSource{name: "up-valuation"}}
	if !newNamesRunner(t, st, up, shAt("2026-12-10", "18:00")).HasValuationSource(t.Context()) {
		t.Fatal("可达的估值数据源应报告可用")
	}
}
