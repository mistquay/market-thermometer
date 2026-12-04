package job

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"market-thermometer/internal/datasource/tdx"
)

// fakeMonitor 是脚本化的 TDX 监控客户端（不真连网络），记录调用次数并可注入失败/阻塞。
type fakeMonitor struct {
	mu           sync.Mutex
	flow         tdx.CapitalFlow
	flowErr      error
	unusual      map[uint8][]tdx.Unusual
	unusualErr   error
	top          tdx.TopBoard
	topErr       error
	flowCalls    int
	unusualCalls int
	topCalls     int
	block        chan struct{}
}

func (f *fakeMonitor) CapitalFlow(code string) (tdx.CapitalFlow, error) {
	f.mu.Lock()
	f.flowCalls++
	block := f.block
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flow, f.flowErr
}

func (f *fakeMonitor) Unusual(market uint8, start, count uint32) ([]tdx.Unusual, error) {
	f.mu.Lock()
	f.unusualCalls++
	block := f.block
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unusualErr != nil {
		return nil, f.unusualErr
	}
	list := f.unusual[market]
	if int(start) >= len(list) {
		return nil, nil
	}
	end := min(int(start)+int(count), len(list))
	return list[start:end], nil
}

func (f *fakeMonitor) TopBoard(size uint8) (tdx.TopBoard, error) {
	f.mu.Lock()
	f.topCalls++
	block := f.block
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.top, f.topErr
}

func (f *fakeMonitor) Close() error { return nil }

func (f *fakeMonitor) counts() (flow, unusual, top int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flowCalls, f.unusualCalls, f.topCalls
}

// newTestMonitor 构造注入假客户端、假时钟、固定交易时段、零间隔的监控器（store 为 nil，session 已注入）。
func newTestMonitor(t *testing.T, f *fakeMonitor, session bool, now *time.Time) *TDXMonitor {
	t.Helper()
	m := NewTDXMonitor(nil)
	m.newClient = func() (tdx.MonitorClient, error) { return f, nil }
	m.gap = 0
	m.now = func() time.Time { return *now }
	m.session = func(context.Context) bool { return session }
	m.logf = func(string, ...any) {}
	return m
}

func TestTDXMonitorCapitalFlowCacheHit(t *testing.T) {
	f := &fakeMonitor{flow: tdx.CapitalFlow{TodayMainNetIn: 123}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	r1 := m.CapitalFlow(ctx, "600519")
	if !r1.Available || r1.Cached || r1.Flow.TodayMainNetIn != 123 {
		t.Fatalf("首次应拉取成功：%+v", r1)
	}
	r2 := m.CapitalFlow(ctx, "600519")
	if !r2.Available || !r2.Cached {
		t.Fatalf("第二次应缓存命中：%+v", r2)
	}
	if flow, _, _ := f.counts(); flow != 1 {
		t.Fatalf("缓存命中不应再请求：flowCalls=%d", flow)
	}
}

func TestTDXMonitorCacheTTLSessionVsOff(t *testing.T) {
	ctx := context.Background()
	// 交易时段：60 秒缓存。
	f := &fakeMonitor{flow: tdx.CapitalFlow{TodayMainNetIn: 1}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	m.CapitalFlow(ctx, "600519")
	now = now.Add(30 * time.Second)
	if r := m.CapitalFlow(ctx, "600519"); !r.Cached {
		t.Fatal("交易时段 30 秒内应缓存命中")
	}
	now = now.Add(31 * time.Second) // 累计 61 秒
	if r := m.CapitalFlow(ctx, "600519"); r.Cached {
		t.Fatal("交易时段超过 60 秒应重新拉取")
	}
	if flow, _, _ := f.counts(); flow != 2 {
		t.Fatalf("交易时段应请求 2 次：flowCalls=%d", flow)
	}
	// 非交易时段：30 分钟缓存。
	f2 := &fakeMonitor{flow: tdx.CapitalFlow{TodayMainNetIn: 1}}
	now2 := time.Unix(1700000000, 0)
	m2 := newTestMonitor(t, f2, false, &now2)
	m2.CapitalFlow(ctx, "600519")
	now2 = now2.Add(10 * time.Minute)
	if r := m2.CapitalFlow(ctx, "600519"); !r.Cached {
		t.Fatal("非交易时段 10 分钟内应缓存命中")
	}
	now2 = now2.Add(21 * time.Minute) // 累计 31 分钟
	if r := m2.CapitalFlow(ctx, "600519"); r.Cached {
		t.Fatal("非交易时段超过 30 分钟应重新拉取")
	}
	if flow, _, _ := f2.counts(); flow != 2 {
		t.Fatalf("非交易时段应请求 2 次：flowCalls=%d", flow)
	}
}

func TestTDXMonitorConcurrentSingleFlight(t *testing.T) {
	f := &fakeMonitor{flow: tdx.CapitalFlow{TodayMainNetIn: 7}, block: make(chan struct{})}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make([]TDXCapitalFlowResult, 10)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = m.CapitalFlow(ctx, "600519")
		}(i)
	}
	// 让全部 goroutine 进入 flight 后再放行底层调用。
	time.Sleep(50 * time.Millisecond)
	close(f.block)
	wg.Wait()
	if flow, _, _ := f.counts(); flow != 1 {
		t.Fatalf("并发同参只应请求一次：flowCalls=%d", flow)
	}
	for _, r := range results {
		if !r.Available || r.Flow.TodayMainNetIn != 7 {
			t.Fatalf("并发结果应一致成功：%+v", r)
		}
	}
}

func TestTDXMonitorFailureRetryAfter60s(t *testing.T) {
	f := &fakeMonitor{flowErr: errors.New("连接被拒")}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	r1 := m.CapitalFlow(ctx, "600519")
	if r1.Available || r1.Reason == "" {
		t.Fatalf("失败应 available:false 带 reason：%+v", r1)
	}
	// 60 秒内失败结果缓存命中，不再请求。
	now = now.Add(30 * time.Second)
	r2 := m.CapitalFlow(ctx, "600519")
	if r2.Available || !r2.Cached {
		t.Fatalf("失败 60 秒内应缓存命中：%+v", r2)
	}
	if flow, _, _ := f.counts(); flow != 1 {
		t.Fatalf("失败缓存期内不应再请求：flowCalls=%d", flow)
	}
	// 超过 60 秒重试，此时恢复成功。
	f.mu.Lock()
	f.flowErr = nil
	f.flow = tdx.CapitalFlow{TodayMainNetIn: 9}
	f.mu.Unlock()
	now = now.Add(31 * time.Second) // 累计 61 秒
	r3 := m.CapitalFlow(ctx, "600519")
	if !r3.Available || r3.Cached || r3.Flow.TodayMainNetIn != 9 {
		t.Fatalf("60 秒后应重试成功：%+v", r3)
	}
	if flow, _, _ := f.counts(); flow != 2 {
		t.Fatalf("应请求 2 次（首次失败 + 60 秒后重试）：flowCalls=%d", flow)
	}
}

func TestTDXMonitorFailureTTLOffSession(t *testing.T) {
	// 非交易时段失败也只缓存 60 秒（不超过 60 秒）。
	f := &fakeMonitor{flowErr: errors.New("超时")}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, false, &now)
	ctx := context.Background()
	m.CapitalFlow(ctx, "600519")
	now = now.Add(61 * time.Second)
	m.CapitalFlow(ctx, "600519")
	if flow, _, _ := f.counts(); flow != 2 {
		t.Fatalf("非交易时段失败 60 秒后应重试：flowCalls=%d", flow)
	}
}

func TestTDXMonitorUnusualMergeSortLimit(t *testing.T) {
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{
		tdx.MarketSZ: {{Code: "000001", Time: "09:30:00", Desc: "封涨停板"}, {Code: "000002", Time: "10:00:00", Desc: "逼近涨停"}},
		tdx.MarketSH: {{Code: "600519", Time: "09:45:00", Desc: "大单买入"}, {Code: "600000", Time: "10:30:00", Desc: "封涨停板"}},
	}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	r := m.Unusual(ctx, 3)
	if !r.Available || len(r.Items) != 3 {
		t.Fatalf("应合并截取 3 条：%+v", r)
	}
	// 时间倒序：10:30、10:00、09:45。
	if r.Items[0].Time != "10:30:00" || r.Items[1].Time != "10:00:00" || r.Items[2].Time != "09:45:00" {
		t.Fatalf("应按时间倒序：%+v", r.Items)
	}
	if _, unusual, _ := f.counts(); unusual != 4 {
		t.Fatalf("沪深尾部定位共 4 次探测：unusualCalls=%d", unusual)
	}
	// 缓存命中（共享同一 unusual 缓存），limit 不同不再请求。
	r2 := m.Unusual(ctx, 2)
	if !r2.Cached || len(r2.Items) != 2 {
		t.Fatalf("limit 不同应共享缓存：%+v", r2)
	}
	if _, unusual, _ := f.counts(); unusual != 4 {
		t.Fatalf("缓存命中不应再请求：unusualCalls=%d", unusual)
	}
}

// 协议正序、最新在尾部：大列表应取尾部最新若干条，而非开盘批次。
func TestTDXMonitorUnusualFetchesLatestTail(t *testing.T) {
	items := make([]tdx.Unusual, 5000)
	base := time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC)
	for i := range items {
		items[i] = tdx.Unusual{Code: "000001", Time: base.Add(time.Duration(i) * time.Second).Format("15:04:05"), Desc: "异动", Type: 20}
	}
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{tdx.MarketSZ: items}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	r := m.Unusual(context.Background(), 5)
	if !r.Available || len(r.Items) != 5 {
		t.Fatalf("应取最新 5 条：%+v", r)
	}
	wantLast := base.Add(4999 * time.Second).Format("15:04:05")
	if r.Items[0].Time != wantLast {
		t.Fatalf("应取尾部最新 %s，实得 %s", wantLast, r.Items[0].Time)
	}
	if r.Items[0].Time < r.Items[4].Time {
		t.Fatalf("应时间倒序：%+v", r.Items)
	}
}

func TestTDXMonitorUnusualMarketFailureFailsWhole(t *testing.T) {
	f := &fakeMonitor{unusualErr: errors.New("深市断连")}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	r := m.Unusual(context.Background(), 50)
	if r.Available || r.Reason == "" {
		t.Fatalf("任一市场失败应整体 available:false：%+v", r)
	}
}

func TestTDXMonitorTopBoardTypeMappingAndSharedCache(t *testing.T) {
	f := &fakeMonitor{top: tdx.TopBoard{
		Increase:           []tdx.TopBoardItem{{Code: "600519", Value: 10}},
		Decrease:           []tdx.TopBoardItem{{Code: "000001", Value: -10}},
		Amplitude:          []tdx.TopBoardItem{{Code: "300750", Value: 15}},
		RiseSpeed:          []tdx.TopBoardItem{{Code: "600000", Value: 5}},
		VolRatio:           []tdx.TopBoardItem{{Code: "000002", Value: 3}},
		PosCommissionRatio: []tdx.TopBoardItem{{Code: "600036", Value: 80}},
		Turnover:           []tdx.TopBoardItem{{Code: "300059", Value: 20}},
	}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	cases := map[string]string{"rise": "600519", "fall": "000001", "amplitude": "300750", "speed": "600000", "volumeRatio": "000002", "commissionRatio": "600036", "turnover": "300059"}
	for typ, wantCode := range cases {
		r := m.TopBoard(ctx, typ, 20)
		if !r.Available || len(r.Items) != 1 || r.Items[0].Code != wantCode {
			t.Fatalf("type=%s 映射错误：%+v", typ, r)
		}
	}
	if _, _, top := f.counts(); top != 1 {
		t.Fatalf("各 type 共享一次榜单拉取：topCalls=%d", top)
	}
	if !ValidTopBoardType("rise") || ValidTopBoardType("bogus") {
		t.Fatal("type 校验错误")
	}
}

// RU2：同一交易日缓存过期后的再次请求应从记忆的尾部偏移继续取尾，只探测少量偏移。
func TestTDXMonitorUnusualTailHintSameDay(t *testing.T) {
	items := make([]tdx.Unusual, 5000)
	base := time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC)
	for i := range items {
		items[i] = tdx.Unusual{Code: "000001", Time: base.Add(time.Duration(i) * time.Second).Format("15:04:05"), Desc: "异动", Type: 20}
	}
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{tdx.MarketSZ: items}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	if r := m.Unusual(ctx, 5); !r.Available {
		t.Fatalf("首次应成功：%+v", r)
	}
	_, first, _ := f.counts()
	if first < 8 {
		t.Fatalf("首次应完整指数+二分探测（≥8 次）：%d", first)
	}
	// 同一交易日盘中追加 100 条，缓存过期（61 秒）后再次请求。
	f.mu.Lock()
	for i := range 100 {
		items = append(items, tdx.Unusual{Code: "000002", Time: base.Add(time.Duration(5000+i) * time.Second).Format("15:04:05"), Desc: "异动", Type: 20})
	}
	f.unusual[tdx.MarketSZ] = items
	f.mu.Unlock()
	now = now.Add(61 * time.Second)
	r2 := m.Unusual(ctx, 5)
	if !r2.Available || r2.Cached {
		t.Fatalf("缓存过期应重新拉取成功：%+v", r2)
	}
	wantLast := base.Add(5099 * time.Second).Format("15:04:05")
	if r2.Items[0].Time != wantLast {
		t.Fatalf("应取追加后的最新 %s，实得 %s", wantLast, r2.Items[0].Time)
	}
	_, second, _ := f.counts()
	if delta := second - first; delta > 4 {
		t.Fatalf("同一天第二次只应少量探测（≤4 次），实得 %d", delta)
	}
}

// RU2：跨日必须重置尾部偏移记忆，重新完整探测（即使旧偏移在新列表里仍非空）。
func TestTDXMonitorUnusualTailHintCrossDayReset(t *testing.T) {
	base := time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC)
	mk := func(n int, b time.Time) []tdx.Unusual {
		out := make([]tdx.Unusual, n)
		for i := range out {
			out[i] = tdx.Unusual{Code: "000001", Time: b.Add(time.Duration(i) * time.Second).Format("15:04:05"), Desc: "异动", Type: 20}
		}
		return out
	}
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{tdx.MarketSZ: mk(5000, base)}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.Unusual(ctx, 5)
	now = now.Add(61 * time.Second)
	m.Unusual(ctx, 5)
	_, second, _ := f.counts()
	// 跨日：新一天列表更长（旧偏移仍非空），必须按「市场+交易日」重置后完整探测。
	base2 := base.Add(24 * time.Hour)
	f.mu.Lock()
	f.unusual[tdx.MarketSZ] = mk(6000, base2)
	f.mu.Unlock()
	now = now.Add(24 * time.Hour)
	r3 := m.Unusual(ctx, 5)
	if !r3.Available {
		t.Fatalf("跨日应成功：%+v", r3)
	}
	wantLast := base2.Add(5999 * time.Second).Format("15:04:05")
	if r3.Items[0].Time != wantLast {
		t.Fatalf("跨日应取新列表最新 %s，实得 %s", wantLast, r3.Items[0].Time)
	}
	_, third, _ := f.counts()
	if delta := third - second; delta < 8 {
		t.Fatalf("跨日应重新完整探测（≥8 次），实得 %d", delta)
	}
}

// RU2：同日偏移失效（服务端列表重置变短）时回退完整探测，仍取到最新尾部。
func TestTDXMonitorUnusualTailHintInvalidOffsetFallsBack(t *testing.T) {
	base := time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC)
	mk := func(n int) []tdx.Unusual {
		out := make([]tdx.Unusual, n)
		for i := range out {
			out[i] = tdx.Unusual{Code: "000001", Time: base.Add(time.Duration(i) * time.Second).Format("15:04:05"), Desc: "异动", Type: 20}
		}
		return out
	}
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{tdx.MarketSZ: mk(5000)}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.Unusual(ctx, 5)
	f.mu.Lock()
	f.unusual[tdx.MarketSZ] = mk(100)
	f.mu.Unlock()
	now = now.Add(61 * time.Second)
	r := m.Unusual(ctx, 5)
	if !r.Available {
		t.Fatalf("偏移失效应回退完整探测成功：%+v", r)
	}
	wantLast := base.Add(99 * time.Second).Format("15:04:05")
	if r.Items[0].Time != wantLast {
		t.Fatalf("应取重置后列表最新 %s，实得 %s", wantLast, r.Items[0].Time)
	}
}

// RV1：异动协议混入板块/指数代码，只保留 A 股个股代码（沪 60/68、深 00/30、北 4/8/92，剔除 880/881/399）。
func TestUnusualStockCodeFilter(t *testing.T) {
	keep := []string{"600519", "000001", "300750", "688709", "920001", "430047", "830799", "873169", "601398", "002594"}
	for _, code := range keep {
		if !unusualStockCode(code) {
			t.Fatalf("个股代码应保留：%s", code)
		}
	}
	drop := []string{"880099", "881130", "399001", "399006", "900901", "200002", "510300", "159915", "60051", "6005190", "60O519", ""}
	for _, code := range drop {
		if unusualStockCode(code) {
			t.Fatalf("板块/指数/非个股代码应过滤：%s", code)
		}
	}
}

// RV1：取尾之后、截取之前过滤板块/指数代码（REST 与新闻源共用同一过滤）。
func TestTDXMonitorUnusualFiltersBoardCodes(t *testing.T) {
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{
		tdx.MarketSZ: {
			{Code: "000001", Time: "09:30:00", Desc: "封涨停板", Type: 20},
			{Code: "880099", Time: "10:00:00", Desc: "板块异动", Type: 20},
			{Code: "399001", Time: "10:01:00", Desc: "指数异动", Type: 20},
			{Code: "000002", Time: "10:02:00", Desc: "逼近涨停", Type: 20},
			{Code: "881130", Time: "10:03:00", Desc: "板块异动", Type: 20},
		},
		tdx.MarketSH: {
			{Code: "600519", Time: "09:45:00", Desc: "大单买入", Type: 20},
			{Code: "688709", Time: "10:04:00", Desc: "封涨停板", Type: 20},
		},
	}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	r := m.Unusual(context.Background(), 10)
	if !r.Available || len(r.Items) != 4 {
		t.Fatalf("过滤后应剩 4 条个股：%+v", r)
	}
	wantCodes := []string{"688709", "000002", "600519", "000001"} // 时间倒序
	for i, it := range r.Items {
		if it.Code != wantCodes[i] {
			t.Fatalf("第 %d 条应为 %s，实得 %s", i, wantCodes[i], it.Code)
		}
	}
}

// RV1：尾部整页都是板块代码导致个股不足 want 条时，向前多取一页补齐（仍受探测上限约束）。
func TestTDXMonitorUnusualBackfillPageWhenTailFiltered(t *testing.T) {
	items := make([]tdx.Unusual, 1200)
	base := time.Date(2026, 12, 4, 9, 15, 0, 0, time.UTC)
	for i := range items {
		code := "000001"
		if i >= 600 {
			code = "880099" // 后 600 条全是板块指数
		}
		items[i] = tdx.Unusual{Code: code, Time: base.Add(time.Duration(i) * time.Second).Format("15:04:05"), Desc: "异动", Type: 20}
	}
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{tdx.MarketSZ: items}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	r := m.Unusual(context.Background(), 50)
	if !r.Available || len(r.Items) != 50 {
		t.Fatalf("向前补页后应取满 50 条个股：%+v", r)
	}
	wantLast := base.Add(599 * time.Second).Format("15:04:05") // 最后一条个股（index 599）
	if r.Items[0].Time != wantLast {
		t.Fatalf("最新个股应为 %s，实得 %s", wantLast, r.Items[0].Time)
	}
	for _, it := range r.Items {
		if it.Code != "000001" {
			t.Fatalf("不应混入板块代码：%+v", it)
		}
	}
	// 深市 3 次指数探测 + 1 次二分 + 1 次取尾 + 1 次向前补页 = 6；沪市空列表 2 次。
	if _, unusual, _ := f.counts(); unusual != 8 {
		t.Fatalf("应含一次向前补页探测：unusualCalls=%d", unusual)
	}
}
