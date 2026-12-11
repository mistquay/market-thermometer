package job

import (
	"context"
	"math"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/store"
)

// ---- v4 P4：迷你分时缓冲 ----

func TestMinuteSlot(t *testing.T) {
	cases := map[int]int{9*60 + 29: -1, 9*60 + 30: 0, 10*60 + 30: 60, 11*60 + 29: 119, 11*60 + 30: 119, 11*60 + 31: -1,
		12*60 + 59: -1, 13 * 60: 120, 14*60 + 59: 239, 15 * 60: 239, 15*60 + 1: -1}
	for m, want := range cases {
		if got := MinuteSlot(m); got != want {
			t.Errorf("MinuteSlot(%02d:%02d)=%d want %d", m/60, m%60, got, want)
		}
	}
}

func shanghaiAt(day string, hh, mm int) time.Time {
	d, _ := time.ParseInLocation(time.DateOnly, day, ds.Shanghai)
	return d.Add(time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute)
}

func TestMinuteBookRecordAndDayReset(t *testing.T) {
	b := NewMinuteBook()
	stocks := map[string]HomeStock{
		"600000": {Price: 10.1, PreClose: 10, Amount: 1e6},
		"600001": {Price: 0, PreClose: 5, Amount: 0}, // 停牌：不记
	}
	if b.Record("2026-12-11", shanghaiAt("2026-12-11", 9, 20), stocks) {
		t.Fatal("集合竞价时段不记")
	}
	b.Record("2026-12-11", shanghaiAt("2026-12-11", 9, 30), stocks)
	stocks["600000"] = HomeStock{Price: 10.3, PreClose: 10, Amount: 2e6}
	b.Record("2026-12-11", shanghaiAt("2026-12-11", 9, 32), stocks) // 9:31 没扫到
	day, s := b.Series("600000")
	if day != "2026-12-11" || len(s) != 3 || math.Abs(float64(s[0])-10.1) > 1e-5 || !math.IsNaN(float64(s[1])) || math.Abs(float64(s[2])-10.3) > 1e-5 {
		t.Fatalf("分时=%v", s)
	}
	if _, s := b.Series("600001"); s != nil {
		t.Fatalf("停牌股不应有分时：%v", s)
	}
	if b.Record("2026-12-11", shanghaiAt("2026-12-11", 15, 5), stocks) {
		t.Fatal("收盘定格不记")
	}
	// 换交易日整体清空。
	b.Record("2026-12-14", shanghaiAt("2026-12-14", 13, 0), map[string]HomeStock{"600002": {Price: 3, PreClose: 3, Amount: 1}})
	if _, s := b.Series("600000"); s != nil {
		t.Fatalf("跨日应清空：%v", s)
	}
	if day, s := b.Series("600002"); day != "2026-12-14" || len(s) != 121 {
		t.Fatalf("新交易日第 121 格：day=%s len=%d", day, len(s))
	}
}

// ---- v4 P4：扫描带一级行业行情、盘中市值、振幅与分时 ----

type fakeScanL1 struct {
	fakeScanClient
	l1 []tdx.BoardQuote
}

func (f *fakeScanL1) IndustryL1Boards() ([]tdx.BoardQuote, error) { return f.l1, nil }

func TestHomeMarketScanCloudFields(t *testing.T) {
	f := &fakeScanL1{
		fakeScanClient: fakeScanClient{pages: [][]tdx.ListQuote{{
			{Market: tdx.MarketSH, Code: "600519", Price: 1530, PreClose: 1500, High: 1540, Low: 1495, Amount: 50e8},
		}}},
		l1: []tdx.BoardQuote{{Code: "881129", Name: "食品饮料", Price: 1010, PreClose: 1000}},
	}
	h := NewHomeMarket(nil) // 没有库：交易日按工作日判断，市值换算另有单测
	h.gap = 0
	h.logf = func(string, ...any) {}
	h.now = func() time.Time { return shanghaiAt("2026-12-11", 10, 0) } // 周五 10:00
	h.SetNewClient(func() tdx.MarketScanClient { return f })
	h.ScanNow(context.Background())
	snap := h.Status().Snapshot
	if snap == nil || len(snap.BoardsL1) != 1 || snap.BoardsL1[0].Code != "881129" {
		t.Fatalf("快照应带一级行业行情：%+v", snap)
	}
	if amp, ok := snap.Stocks["600519"].Amp(); !ok || math.Abs(amp-45.0/1500) > 1e-12 {
		t.Fatalf("振幅=%v ok=%v", amp, ok)
	}
	if _, s := h.Minutes().Series("600519"); len(s) != 31 || math.Abs(float64(s[30])-1530) > 1e-3 {
		t.Fatalf("10:00 记在第 31 格：%v", s)
	}
}

func TestApplyIntradayCaps(t *testing.T) {
	stocks := map[string]HomeStock{
		"600519": {Price: 1550, PreClose: 1520, Amount: 1},
		"000001": {Price: 0, PreClose: 12, Amount: 0},
		"300001": {Price: 5, PreClose: 5, Amount: 1},
	}
	ApplyIntradayCaps(stocks, map[string]store.MarketCapBase{
		"600519": {Day: 20261210, TotalMV: 1.52e12, FloatMV: 1.5e12, Close: 1520},
		"000001": {Day: 20261210, TotalMV: 2.4e11, FloatMV: 2.4e11, Close: 12},
	})
	if s := stocks["600519"]; math.Abs(s.TotalMV-1.55e12) > 1 || math.Abs(s.FloatMV-1.5e12*1550/1520) > 1 {
		t.Fatalf("按现价换算：%+v", s)
	}
	if s := stocks["000001"]; s.TotalMV != 2.4e11 {
		t.Fatalf("停牌按昨收：%+v", s)
	}
	if s := stocks["300001"]; s.TotalMV != 0 {
		t.Fatalf("没有估值不给市值：%+v", s)
	}
}
