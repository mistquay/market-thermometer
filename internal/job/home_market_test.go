package job

import (
	"context"
	"errors"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
)

type fakeScanClient struct {
	pages  [][]tdx.ListQuote
	boards []tdx.BoardQuote
	calls  []uint16
	failAt int // 第几次 ListPage 调用失败（从 1 起；0 表示不失败）
	closed int
}

func (f *fakeScanClient) ListPage(start, count uint16) ([]tdx.ListQuote, error) {
	f.calls = append(f.calls, start)
	if f.failAt > 0 && len(f.calls) == f.failAt {
		return nil, errors.New("i/o timeout")
	}
	i := int(start) / int(count)
	if i >= len(f.pages) {
		return nil, nil
	}
	return f.pages[i], nil
}

func (f *fakeScanClient) IndustryBoards() ([]tdx.BoardQuote, error) { return f.boards, nil }
func (f *fakeScanClient) Close() error                              { f.closed++; return nil }

func fullPage(market uint8, startCode int) []tdx.ListQuote {
	out := make([]tdx.ListQuote, tdx.ScanPageSize)
	for i := range out {
		code := 600000 + startCode + i
		out[i] = tdx.ListQuote{Market: market, Code: itoa6(code), Price: 10.1, PreClose: 10, High: 10.2, Amount: 1e6}
	}
	return out
}

func itoa6(n int) string {
	b := []byte("000000")
	for i := 5; i >= 0; i-- {
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b)
}

func TestSummarizeMarketLimitsAndBreadth(t *testing.T) {
	items := []tdx.ListQuote{
		{Market: tdx.MarketSH, Code: "600000", Price: 11.00, PreClose: 10.00, High: 11.00, Amount: 1e8}, // 主板涨停
		{Market: tdx.MarketSH, Code: "600001", Price: 10.50, PreClose: 10.00, High: 11.00, Amount: 1e8}, // 炸板
		{Market: tdx.MarketSZ, Code: "000001", Price: 9.00, PreClose: 10.00, High: 10.00, Amount: 2e8},  // 主板跌停
		{Market: tdx.MarketSZ, Code: "300001", Price: 12.00, PreClose: 10.00, High: 12.00, Amount: 1e8}, // 创业板 20% 涨停
		{Market: tdx.MarketSZ, Code: "300002", Price: 11.00, PreClose: 10.00, High: 11.00, Amount: 1e8}, // 创业板涨 10% 不是涨停
		{Market: tdx.MarketSZ, Code: "000002", Price: 10.50, PreClose: 10.00, High: 10.50, Amount: 1e8}, // ST 5% 涨停
		{Market: tdx.MarketBJ, Code: "920001", Price: 13.00, PreClose: 10.00, High: 13.00, Amount: 5e7}, // 北交所 30% 涨停
		{Market: tdx.MarketSH, Code: "600002", Price: 10.00, PreClose: 10.00, High: 10.00, Amount: 1e7}, // 平盘
		{Market: tdx.MarketSH, Code: "600003", Price: 0, PreClose: 10.00, Amount: 0},                    // 停牌
		{Market: tdx.MarketSH, Code: "600004", Price: 10, PreClose: 0, Amount: 1},                       // 无昨收（新股首日前）不计
		{Market: tdx.MarketSH, Code: "600000", Price: 11.00, PreClose: 10.00, Amount: 1e8},              // 重复，不计
	}
	stocks, b := SummarizeMarket(items, map[string]string{"000002": "*ST 测试"})
	if b.Total != 9 || len(stocks) != 9 {
		t.Fatalf("total=%d stocks=%d", b.Total, len(stocks))
	}
	if b.LimitUp != 4 || b.LimitDown != 1 || b.Broken != 1 {
		t.Fatalf("涨停 %d 跌停 %d 炸板 %d", b.LimitUp, b.LimitDown, b.Broken)
	}
	if b.Up != 6 || b.Down != 1 || b.Flat != 1 || b.Halted != 1 {
		t.Fatalf("up %d down %d flat %d halted %d", b.Up, b.Down, b.Flat, b.Halted)
	}
	if b.AmountSH != 2.1e8 || b.AmountSZ != 5e8 || b.AmountBJ != 5e7 {
		t.Fatalf("成交额 sh %v sz %v bj %v", b.AmountSH, b.AmountSZ, b.AmountBJ)
	}
	if pct, ok := stocks["300001"].Pct(); !ok || pct < 0.199 || pct > 0.201 {
		t.Fatalf("pct %v %v", pct, ok)
	}
}

func TestHomeMarketScanPagesUntilShortPage(t *testing.T) {
	short := fullPage(tdx.MarketSZ, 1000)[:5]
	f := &fakeScanClient{pages: [][]tdx.ListQuote{fullPage(tdx.MarketSH, 0), fullPage(tdx.MarketSH, 100), short},
		boards: []tdx.BoardQuote{{Code: "881001", Name: "银行", Price: 1010, PreClose: 1000}}}
	h := NewHomeMarket(nil)
	h.gap = 0
	h.logf = func(string, ...any) {}
	h.SetNewClient(func() tdx.MarketScanClient { return f })
	var published int
	h.OnSnapshot(func(*HomeMarketSnapshot) { published++ })
	h.ScanNow(context.Background())
	st := h.Status()
	if st.Snapshot == nil || st.LastError != "" {
		t.Fatalf("status %+v", st)
	}
	if st.Snapshot.Pages != 3 || len(f.calls) != 3 || f.calls[2] != 160 {
		t.Fatalf("pages %d calls %v", st.Snapshot.Pages, f.calls)
	}
	if st.Snapshot.Breadth.Total != 165 || len(st.Snapshot.Boards) != 1 || published != 1 {
		t.Fatalf("total %d boards %d published %d", st.Snapshot.Breadth.Total, len(st.Snapshot.Boards), published)
	}
	// 下一轮第 2 页失败：保留上一轮快照、记录原因、断开连接下次重连。
	f2 := &fakeScanClient{pages: f.pages, failAt: 2}
	h.closeClient()
	h.SetNewClient(func() tdx.MarketScanClient { return f2 })
	h.ScanNow(context.Background())
	st2 := h.Status()
	if st2.Snapshot != st.Snapshot || st2.LastError == "" || f2.closed == 0 || published != 1 {
		t.Fatalf("失败轮应保留旧快照：%+v closed=%d", st2, f2.closed)
	}
}

func TestHomeMarketDue(t *testing.T) {
	h := NewHomeMarket(nil)
	at := func(s string) time.Time {
		t.Helper()
		v, err := time.ParseInLocation("2006-01-02 15:04", s, ds.Shanghai)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ctx := context.Background()
	h.now = func() time.Time { return at("2026-12-11 20:00") } // 周五晚上
	if !h.due(ctx) {
		t.Fatal("还没有快照时应补扫一轮")
	}
	h.snap = &HomeMarketSnapshot{AsOf: at("2026-12-11 15:06")}
	if h.due(ctx) {
		t.Fatal("收盘后已定格，不再扫")
	}
	h.snap = &HomeMarketSnapshot{AsOf: at("2026-12-11 14:59")}
	if !h.due(ctx) {
		t.Fatal("收盘后还没定格，应补一轮")
	}
	h.now = func() time.Time { return at("2026-12-11 10:30") }
	if !h.due(ctx) {
		t.Fatal("交易时段每轮都扫")
	}
	h.now = func() time.Time { return at("2026-12-12 10:30") } // 周六
	h.snap = &HomeMarketSnapshot{AsOf: at("2026-12-11 15:06")}
	if h.due(ctx) {
		t.Fatal("周末有快照时不扫")
	}
}

func TestAmountCurveCompare(t *testing.T) {
	h := NewHomeMarket(nil)
	day1 := func(hm string) time.Time {
		v, _ := time.ParseInLocation("2006-01-02 15:04", "2026-12-10 "+hm, ds.Shanghai)
		return v
	}
	day2 := func(hm string) time.Time {
		v, _ := time.ParseInLocation("2006-01-02 15:04", "2026-12-11 "+hm, ds.Shanghai)
		return v
	}
	for _, p := range []struct {
		at     time.Time
		amount float64
	}{{day1("09:31"), 1e10}, {day1("10:00"), 3e11}, {day1("15:01"), 9e11}} {
		h.recordCurveLocked(&HomeMarketSnapshot{AsOf: p.at, Breadth: HomeBreadth{AmountSH: p.amount / 2, AmountSZ: p.amount / 2}})
	}
	// 盘前的点（上一交易日收盘数据）不记。
	if persist := h.recordCurveLocked(&HomeMarketSnapshot{AsOf: day2("09:20"), Breadth: HomeBreadth{AmountSH: 1}}); persist || h.curves.Today.Day != "2026-12-10" {
		t.Fatalf("盘前不应换日：%+v", h.curves.Today)
	}
	h.recordCurveLocked(&HomeMarketSnapshot{AsOf: day2("10:02"), Breadth: HomeBreadth{AmountSH: 2e11}})
	if h.curves.Prev.Day != "2026-12-10" || h.curves.Today.Day != "2026-12-11" {
		t.Fatalf("换日：prev %s today %s", h.curves.Prev.Day, h.curves.Today.Day)
	}
	same, total, day, ok := h.AmountCompare(day2("10:02"))
	if !ok || same != 3e11 || total != 9e11 || day != "2026-12-10" {
		t.Fatalf("同时对比：%v %v %v %v", same, total, day, ok)
	}
	// 上一交易日那段时间没有扫描（相隔超过 10 分钟）就不比。
	if _, _, _, ok := h.AmountCompare(day2("14:00")); ok {
		t.Fatal("14:00 离上一交易日最近的点（10:00）太远，不应给出同时对比")
	}
}

// 开盘前（集合竞价没撮合之前）全市场都没有成交：这一轮不替换快照，不用一屏 0 冒充今天。
func TestHomeMarketScanBeforeOpenKeepsPreviousSnapshot(t *testing.T) {
	noTrades := []tdx.ListQuote{
		{Market: tdx.MarketSH, Code: "600000", Price: 10, PreClose: 10, Amount: 0},
		{Market: tdx.MarketSZ, Code: "000001", Price: 0, PreClose: 12, Amount: 0},
	}
	h := NewHomeMarket(nil)
	h.gap = 0
	h.logf = func(string, ...any) {}
	h.SetNewClient(func() tdx.MarketScanClient { return &fakeScanClient{pages: [][]tdx.ListQuote{noTrades}} })
	h.ScanNow(context.Background())
	if st := h.Status(); st.Snapshot != nil || !st.NoTrades || st.LastError != "" {
		t.Fatalf("没有成交时不应生成快照：%+v", st)
	}
	prev := &HomeMarketSnapshot{Day: "2026-12-10"}
	h.snap = prev
	h.ScanNow(context.Background())
	if st := h.Status(); st.Snapshot != prev || !st.NoTrades {
		t.Fatalf("开盘前保留上一交易日收盘的快照：%+v", st)
	}
	h.closeClient()
	h.SetNewClient(func() tdx.MarketScanClient {
		return &fakeScanClient{pages: [][]tdx.ListQuote{{{Market: tdx.MarketSH, Code: "600000", Price: 10.1, PreClose: 10, Amount: 1e6}}}}
	})
	h.ScanNow(context.Background())
	if st := h.Status(); st.Snapshot == prev || st.NoTrades || st.Snapshot.Breadth.Up != 1 {
		t.Fatalf("有成交后换成新快照：%+v", st)
	}
}
