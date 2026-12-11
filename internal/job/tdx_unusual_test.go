package job

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
)

// V2：盘中异动后台采集器（假客户端 + 假时钟，用例直接驱动 unusualStep，不起后台协程）。

// 2026-12-10 是周四；store 为 nil 时交易日按工作日判断。
var unusualTradingNow = time.Date(2026, 12, 10, 10, 0, 0, 0, ds.Shanghai)

// mkUnusual 生成 n 条正序异动（时间从 base 起每条 +1 秒），代码为 code。
func mkUnusual(n int, base time.Time, code string) []tdx.Unusual {
	out := make([]tdx.Unusual, n)
	for i := range out {
		out[i] = tdx.Unusual{Code: code, Time: base.Add(time.Duration(i) * time.Second).Format("15:04:05"), Desc: "急速拉升", Value: "1.58%", Type: 0x1d}
	}
	return out
}

func unusualBase(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 9, 15, 0, 0, ds.Shanghai)
}

func setUnusual(f *fakeMonitor, market uint8, items []tdx.Unusual) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unusual == nil {
		f.unusual = map[uint8][]tdx.Unusual{}
	}
	f.unusual[market] = items
}

func unusualCalls(f *fakeMonitor) int {
	_, n, _ := f.counts()
	return n
}

// 冷启动按页定位尾部：全天 8–9k 条（测试机 12-10 实测深 8143、沪 8946）不超过 8 次调用；边界长度正确。
func TestUnusualLocateTailProbeBudget(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	cases := []struct {
		n, wantTail, maxCalls int
	}{
		{8143, 13, 8},
		{8946, 14, 8},
		{100, 0, 2},
		{0, -1, 2},
		{600, 0, 2},
		{1200, 1, 3},
		{30000, 49, 12},
	}
	for _, c := range cases {
		f := &fakeMonitor{}
		setUnusual(f, tdx.MarketSZ, mkUnusual(c.n, base, "000001"))
		now := unusualTradingNow
		m := newTestMonitor(t, f, true, &now)
		st := newUnusualMarket()
		if err := m.locateUnusualTail(context.Background(), tdx.MarketSZ, st); err != nil {
			t.Fatalf("n=%d 定位失败：%v", c.n, err)
		}
		if !st.located || st.tail != c.wantTail {
			t.Fatalf("n=%d 尾页应为 %d，实得 located=%v tail=%d", c.n, c.wantTail, st.located, st.tail)
		}
		if calls := unusualCalls(f); calls > c.maxCalls {
			t.Fatalf("n=%d 探测调用应 ≤%d 次，实得 %d", c.n, c.maxCalls, calls)
		}
		if c.wantTail >= 0 && len(st.pages[c.wantTail]) == 0 {
			t.Fatalf("n=%d 尾页数据应已取回", c.n)
		}
	}
}

// 冷启动探测不等接口间隔（间隔只用于取尾与回补）：间隔设为 1 小时也应立即完成。
func TestUnusualLocateTailNotPaced(t *testing.T) {
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(8143, unusualBase(unusualTradingNow), "000001"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	m.gap = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := m.locateUnusualTail(ctx, tdx.MarketSZ, newUnusualMarket()); err != nil {
		t.Fatalf("冷启动探测不应等待接口间隔：%v", err)
	}
}

// 定位失败后保留断点：下次从上次探测到的位置继续，而不是从头再来。
func TestUnusualLocateTailResumesAfterFailure(t *testing.T) {
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(8143, unusualBase(unusualTradingNow), "000001"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	st := newUnusualMarket()
	failAfter := 3
	m.newClient = func() (tdx.MonitorClient, error) { return &failingAfter{fakeMonitor: f, left: &failAfter}, nil }
	if err := m.locateUnusualTail(context.Background(), tdx.MarketSZ, st); err == nil {
		t.Fatal("第 4 次调用失败时应返回错误")
	}
	if st.located || st.probeLo < 0 {
		t.Fatalf("失败时应记住已探到的满页：%+v", st)
	}
	before := unusualCalls(f)
	failAfter = 1 << 30
	if err := m.locateUnusualTail(context.Background(), tdx.MarketSZ, st); err != nil || st.tail != 13 {
		t.Fatalf("续探应成功定位到 13：tail=%d err=%v", st.tail, err)
	}
	if delta := unusualCalls(f) - before; delta > 5 {
		t.Fatalf("续探不应从头开始（≤5 次），实得 %d", delta)
	}
}

// failingAfter 在放行 left 次调用后返回错误（只拦截 Unusual）。
type failingAfter struct {
	*fakeMonitor
	left *int
}

func (f *failingAfter) Unusual(market uint8, start, count uint32) ([]tdx.Unusual, error) {
	if *f.left <= 0 {
		return nil, errors.New("i/o timeout")
	}
	*f.left--
	return f.fakeMonitor.Unusual(market, start, count)
}

// 首轮：定位尾部后带间隔向前回补，缓冲装下全天；读取按时间倒序。
func TestUnusualCollectWholeDay(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(8143, base, "000001"))
	setUnusual(f, tdx.MarketSH, mkUnusual(8946, base.Add(time.Second/2), "600000"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	if wait := m.unusualStep(ctx); wait != unusualCollectEvery {
		t.Fatalf("交易时段应每 20 秒采集，实得 %v", wait)
	}
	r := m.Unusual(ctx, 5, nil, false)
	if !r.Available || r.Warming || r.Stale || r.Day != "2026-12-10" {
		t.Fatalf("首轮后应有数据：%+v", r)
	}
	if r.Total != 8143+8946 {
		t.Fatalf("应回补全天两市 %d 条，实得 %d", 8143+8946, r.Total)
	}
	if len(r.Items) != 5 || r.Items[0].Code != "600000" || r.Items[0].Time != base.Add(8945*time.Second).Format("15:04:05") {
		t.Fatalf("应按时间倒序返回最新：%+v", r.Items)
	}
	if r.Items[0].Text == "" || r.Items[0].Dir != 1 {
		t.Fatalf("应带白话描述与方向：%+v", r.Items[0])
	}
	if r.AsOf != now.UnixMilli() {
		t.Fatalf("asOf 应为采集时刻：%d", r.AsOf)
	}
}

// 增量：同一交易日只重取尾页（每市场 1 次），新条目进入缓冲。
func TestUnusualIncrementalTail(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	f := &fakeMonitor{}
	sz := mkUnusual(8143, base, "000001")
	setUnusual(f, tdx.MarketSZ, sz)
	setUnusual(f, tdx.MarketSH, mkUnusual(300, base, "600000"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	before := unusualCalls(f)
	more := append(append([]tdx.Unusual(nil), sz...), mkUnusual(100, base.Add(3*time.Hour), "000002")...)
	setUnusual(f, tdx.MarketSZ, more)
	now = now.Add(20 * time.Second)
	m.unusualStep(ctx)
	if delta := unusualCalls(f) - before; delta != 2 {
		t.Fatalf("增量每市场只应重取尾页 1 次，实得 %d", delta)
	}
	r := m.Unusual(ctx, 1, nil, false)
	if r.Total != 8243+300 || r.Items[0].Code != "000002" {
		t.Fatalf("增量条目应进入缓冲：total=%d %+v", r.Total, r.Items)
	}
}

// 尾页恰好满页时继续向后取下一页。
func TestUnusualIncrementalFullTailContinues(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	f := &fakeMonitor{}
	sz := mkUnusual(1200, base, "000001")
	setUnusual(f, tdx.MarketSZ, sz)
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	setUnusual(f, tdx.MarketSZ, append(append([]tdx.Unusual(nil), sz...), mkUnusual(50, base.Add(3*time.Hour), "000002")...))
	now = now.Add(20 * time.Second)
	m.unusualStep(ctx)
	if r := m.Unusual(ctx, 1, nil, false); r.Total != 1250 || r.Items[0].Code != "000002" {
		t.Fatalf("满页尾部之后的新页应被取到：total=%d", r.Total)
	}
}

// 跨日：交易日变化时清空缓冲并重新定位。
func TestUnusualCrossDayReset(t *testing.T) {
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(5000, unusualBase(unusualTradingNow), "000001"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	next := unusualTradingNow.AddDate(0, 0, 1) // 周五
	setUnusual(f, tdx.MarketSZ, mkUnusual(700, unusualBase(next), "000002"))
	now = next
	m.unusualStep(ctx)
	r := m.Unusual(ctx, 0, nil, false)
	if r.Day != "2026-12-11" || r.Total != 700 {
		t.Fatalf("跨日应清空并只含新一天：day=%s total=%d", r.Day, r.Total)
	}
	for _, it := range r.Items {
		if it.Code != "000002" {
			t.Fatalf("跨日后不应残留旧条目：%+v", it)
		}
	}
}

// mkPairs 生成 n 条正序异动，每两条同一秒（第 1、2 条一秒，第 3、4 条一秒……，第 599/600 条跨页边界），代码各不相同。
func mkPairs(n int, base time.Time) []tdx.Unusual {
	out := make([]tdx.Unusual, n)
	for i := range out {
		out[i] = tdx.Unusual{Code: fmt.Sprintf("60%04d", i%10000), Time: base.Add(time.Duration((i+1)/2) * time.Second).Format("15:04:05"), Desc: "急速拉升", Value: "1.58%", Type: 0x1d}
	}
	return out
}

// swapPairs 模拟另一台主站：内容相同，同一秒内两条的先后对调。
func swapPairs(in []tdx.Unusual) []tdx.Unusual {
	out := append([]tdx.Unusual(nil), in...)
	for i := 1; i+1 < len(out); i += 2 {
		out[i], out[i+1] = out[i+1], out[i]
	}
	return out
}

// 换主站（2026-12-11 盘中实测：gotdx 每分钟按测速换主站，同一秒内顺序不同）：按内容合并，
// 不丢、不重复，也不整市场重新定位和回补。
func TestUnusualHostSwitchReorderMerges(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSH, mkPairs(1300, base))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	setUnusual(f, tdx.MarketSH, swapPairs(mkPairs(1350, base)))
	before := unusualCalls(f)
	now = now.Add(20 * time.Second)
	m.unusualStep(ctx)
	if delta := unusualCalls(f) - before; delta > 3 {
		t.Fatalf("换主站只应重取尾页与前一页（沪 2 + 深 1），实得 %d 次", delta)
	}
	r := m.Unusual(ctx, 0, nil, false)
	if r.Total != 1350 || r.Stale {
		t.Fatalf("合并后应恰好 1350 条且不标 stale：total=%d stale=%v", r.Total, r.Stale)
	}
	seen := map[string]bool{}
	for _, it := range r.Items {
		key := it.Code + it.Time
		if seen[key] {
			t.Fatalf("不应重复：%+v", it)
		}
		seen[key] = true
	}
	for _, it := range mkPairs(1350, base) {
		if !seen[it.Code+it.Time] {
			t.Fatalf("不应丢条目：%+v", it)
		}
	}
	// 再换回原主站继续追加，仍然不丢不重。
	setUnusual(f, tdx.MarketSH, mkPairs(1400, base))
	now = now.Add(20 * time.Second)
	m.unusualStep(ctx)
	if r := m.Unusual(ctx, 0, nil, false); r.Total != 1400 {
		t.Fatalf("换回后应恰好 1400 条：%d", r.Total)
	}
}

// 当前主站暂时比已采的短（落后）：保留已采内容；连续 3 轮尾页为空才视为列表被重置、重新定位。
func TestUnusualShorterListKeepsThenResets(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(1300, base, "000001"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	setUnusual(f, tdx.MarketSZ, mkUnusual(1150, base, "000001"))
	for round := 1; round <= 2; round++ {
		now = now.Add(20 * time.Second)
		m.unusualStep(ctx)
		if r := m.Unusual(ctx, 0, nil, false); r.Total != 1300 || r.Stale {
			t.Fatalf("第 %d 轮落后时应保留已采的 1300 条：total=%d stale=%v", round, r.Total, r.Stale)
		}
	}
	now = now.Add(20 * time.Second)
	m.unusualStep(ctx)
	if r := m.Unusual(ctx, 0, nil, false); r.Total != 1150 {
		t.Fatalf("连续 3 轮变短应视为重置并重新定位：total=%d", r.Total)
	}
}

// 采集失败：继续返回旧数据并标记 stale，asOf 不前移；有过数据后不会变成不可用。
func TestUnusualFailureKeepsOldData(t *testing.T) {
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(800, unusualBase(unusualTradingNow), "000001"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	asOf := m.Unusual(ctx, 1, nil, false).AsOf
	f.mu.Lock()
	f.unusualErr = errors.New("read tcp: i/o timeout")
	f.mu.Unlock()
	for range 5 {
		now = now.Add(20 * time.Second)
		m.unusualStep(ctx)
	}
	r := m.Unusual(ctx, 10, nil, false)
	if !r.Available || r.Warming || !r.Stale || r.Reason == "" || len(r.Items) != 10 || r.AsOf != asOf {
		t.Fatalf("失败时应返回旧数据并标 stale：%+v", r)
	}
	f.mu.Lock()
	f.unusualErr = nil
	f.mu.Unlock()
	now = now.Add(20 * time.Second)
	m.unusualStep(ctx)
	if r := m.Unusual(ctx, 1, nil, false); r.Stale || r.Reason != "" || r.AsOf != now.UnixMilli() {
		t.Fatalf("恢复后应清除 stale：%+v", r)
	}
}

// 冷启动：还没数据时返回 warming（含已用秒数）；从未成功且连续失败超过 1 分钟才报不可用。
func TestUnusualWarmingThenUnavailable(t *testing.T) {
	f := &fakeMonitor{unusualErr: errors.New("read tcp: i/o timeout")}
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	if r := m.Unusual(ctx, 10, nil, false); !r.Available || !r.Warming {
		t.Fatalf("尚未采集时应 warming：%+v", r)
	}
	m.unusualStep(ctx)
	now = now.Add(30 * time.Second)
	if r := m.Unusual(ctx, 10, nil, false); !r.Available || !r.Warming || r.ElapsedSec != 30 || r.Reason == "" {
		t.Fatalf("失败 30 秒内仍应 warming 并带原因：%+v", r)
	}
	now = now.Add(31 * time.Second)
	if r := m.Unusual(ctx, 10, nil, false); r.Available || r.Warming {
		t.Fatalf("从未成功且失败超过 1 分钟应不可用：%+v", r)
	}
}

// 采集窗口外：缓冲为空时采一次（收盘后、周末也能看到最近一个交易日），之后不再发请求。
func TestUnusualOffWindowCollectsOnceThenIdle(t *testing.T) {
	cases := []struct {
		now     time.Time
		wantDay string
	}{
		{time.Date(2026, 12, 10, 16, 0, 0, 0, ds.Shanghai), "2026-12-10"}, // 收盘后
		{time.Date(2026, 12, 12, 10, 0, 0, 0, ds.Shanghai), "2026-12-11"}, // 周六
		{time.Date(2026, 12, 14, 8, 0, 0, 0, ds.Shanghai), "2026-12-11"},  // 周一开盘前
	}
	for _, c := range cases {
		f := &fakeMonitor{}
		setUnusual(f, tdx.MarketSZ, mkUnusual(1300, unusualBase(c.now), "000001"))
		now := c.now
		m := newTestMonitor(t, f, false, &now)
		ctx := context.Background()
		if wait := m.unusualStep(ctx); wait != unusualIdleEvery {
			t.Fatalf("%v 窗口外应按 1 分钟检查：%v", c.now, wait)
		}
		r := m.Unusual(ctx, 1, nil, false)
		if !r.Available || r.Day != c.wantDay || r.Total != 1300 {
			t.Fatalf("%v 窗口外首次应采一次：%+v", c.now, r)
		}
		before := unusualCalls(f)
		for range 3 {
			now = now.Add(time.Minute)
			m.unusualStep(ctx)
		}
		if calls := unusualCalls(f); calls != before {
			t.Fatalf("%v 采完后窗口外不应再发请求：%d → %d", c.now, before, calls)
		}
	}
}

// 收盘后补采一轮：窗口内最后一次采集之后，窗口外第一次检查再完整采一次，然后停止。
func TestUnusualFinalRoundAfterClose(t *testing.T) {
	f := &fakeMonitor{}
	base := unusualBase(unusualTradingNow)
	sz := mkUnusual(900, base, "000001")
	setUnusual(f, tdx.MarketSZ, sz)
	now := time.Date(2026, 12, 10, 15, 30, 0, 0, ds.Shanghai)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	setUnusual(f, tdx.MarketSZ, append(append([]tdx.Unusual(nil), sz...), mkUnusual(10, base.Add(6*time.Hour), "000002")...))
	now = time.Date(2026, 12, 10, 15, 40, 0, 0, ds.Shanghai)
	m.unusualStep(ctx)
	if r := m.Unusual(ctx, 1, nil, false); r.Total != 910 || r.Items[0].Code != "000002" {
		t.Fatalf("收盘后应补采最后一轮：total=%d", r.Total)
	}
	before := unusualCalls(f)
	now = now.Add(time.Minute)
	m.unusualStep(ctx)
	if unusualCalls(f) != before {
		t.Fatal("补采后不应再请求")
	}
}

// 自选与持仓优先：相关的排在前面且最多占一半；mineOnly 只返回相关的。
func TestUnusualPreferMine(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	items := mkUnusual(40, base, "000001")
	for i := 0; i < 40; i += 4 {
		items[i].Code = "600519" // 10 条相关，时间较早
	}
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, items)
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	mine := map[string]bool{"600519": true}
	r := m.Unusual(ctx, 10, mine, false)
	if len(r.Items) != 10 {
		t.Fatalf("应返回 10 条：%d", len(r.Items))
	}
	for i, it := range r.Items {
		wantMine := i < 5
		if (it.Code == "600519") != wantMine {
			t.Fatalf("前 5 条应为相关、其余为全市场最新：第 %d 条 %+v", i, it)
		}
	}
	if r.Items[0].Time <= r.Items[1].Time {
		t.Fatalf("相关条目内部应时间倒序：%+v", r.Items[:2])
	}
	only := m.Unusual(ctx, 50, mine, true)
	if len(only.Items) != 10 {
		t.Fatalf("mineOnly 应返回全部 10 条相关：%d", len(only.Items))
	}
	for _, it := range only.Items {
		if it.Code != "600519" {
			t.Fatalf("mineOnly 不应混入无关条目：%+v", it)
		}
	}
	if none := m.Unusual(ctx, 10, nil, true); len(none.Items) != 0 {
		t.Fatalf("没有自选时 mineOnly 应为空：%+v", none.Items)
	}
}

// RV1：板块/指数代码不进入缓冲视图。
func TestUnusualFiltersBoardCodes(t *testing.T) {
	f := &fakeMonitor{unusual: map[uint8][]tdx.Unusual{
		tdx.MarketSZ: {
			{Code: "000001", Time: "09:30:00", Desc: "封涨停板", Type: 20},
			{Code: "880099", Time: "10:00:00", Desc: "板块异动", Type: 20},
			{Code: "399001", Time: "10:01:00", Desc: "指数异动", Type: 20},
			{Code: "000002", Time: "10:02:00", Desc: "逼近涨停", Type: 20},
		},
		tdx.MarketSH: {
			{Code: "600519", Time: "09:45:00", Desc: "大单买入", Type: 20},
			{Code: "688709", Time: "10:04:00", Desc: "封涨停板", Type: 20},
		},
	}}
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	m.unusualStep(context.Background())
	r := m.Unusual(context.Background(), 10, nil, false)
	want := []string{"688709", "000002", "600519", "000001"}
	if len(r.Items) != len(want) {
		t.Fatalf("过滤后应剩 4 条个股：%+v", r.Items)
	}
	for i, it := range r.Items {
		if it.Code != want[i] {
			t.Fatalf("第 %d 条应为 %s，实得 %s", i, want[i], it.Code)
		}
	}
}

// 懒启动：首次读取启动后台采集，并在 1.5 秒内等到首轮数据。
func TestUnusualLazyStartWaitsForWarm(t *testing.T) {
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(700, unusualBase(unusualTradingNow), "000001"))
	m := NewTDXMonitor(nil)
	m.newClient = func() (tdx.MonitorClient, error) { return f, nil }
	m.gap = 0
	m.now = func() time.Time { return unusualTradingNow }
	m.logf = func(string, ...any) {}
	defer m.Close()
	start := time.Now()
	r := m.Unusual(context.Background(), 5, nil, false)
	if !r.Available || r.Warming || len(r.Items) != 5 {
		t.Fatalf("首次读取应等到首轮数据：%+v", r)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("首次读取应在 2 秒内返回：%v", time.Since(start))
	}
}

// flakyMonitor 让接下来的 fail 次 Unusual 调用失败，之后恢复。
type flakyMonitor struct {
	*fakeMonitor
	fail *int
}

func (f *flakyMonitor) Unusual(market uint8, start, count uint32) ([]tdx.Unusual, error) {
	if *f.fail > 0 {
		*f.fail--
		return nil, errors.New("read tcp: i/o timeout")
	}
	return f.fakeMonitor.Unusual(market, start, count)
}

// 2026-12-11 下午实测：一次请求失败要等下一个 20 秒周期，asOf 年龄涨到 47 秒。
// 本轮内立即重试一次：偶发失败不标 stale、asOf 照常前移。
func TestUnusualTransientFailureRetriedInRound(t *testing.T) {
	base := unusualBase(unusualTradingNow)
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(800, base, "000001"))
	setUnusual(f, tdx.MarketSH, mkUnusual(700, base, "600000"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	fail := 0
	m.newClient = func() (tdx.MonitorClient, error) { return &flakyMonitor{fakeMonitor: f, fail: &fail}, nil }
	ctx := context.Background()
	m.unusualStep(ctx)
	fail = 1 // 下一轮深市第一次请求失败
	now = now.Add(20 * time.Second)
	if wait := m.unusualStep(ctx); wait != unusualCollectEvery {
		t.Fatalf("重试成功后仍按 20 秒采集：%v", wait)
	}
	r := m.Unusual(ctx, 1, nil, false)
	if r.Stale || r.Reason != "" || r.AsOf != now.UnixMilli() {
		t.Fatalf("偶发失败应在本轮重试成功：%+v", r)
	}
}

// 本轮重试仍失败：标 stale，下一轮 5 秒后再试（而不是 20 秒）。
func TestUnusualPersistentFailureRetriesSooner(t *testing.T) {
	f := &fakeMonitor{}
	setUnusual(f, tdx.MarketSZ, mkUnusual(800, unusualBase(unusualTradingNow), "000001"))
	now := unusualTradingNow
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	m.unusualStep(ctx)
	f.mu.Lock()
	f.unusualErr = errors.New("read tcp: i/o timeout")
	f.mu.Unlock()
	now = now.Add(20 * time.Second)
	if wait := m.unusualStep(ctx); wait != unusualRetryEvery {
		t.Fatalf("整轮失败后应 5 秒后重试：%v", wait)
	}
	if r := m.Unusual(ctx, 1, nil, false); !r.Stale {
		t.Fatalf("整轮失败应标 stale：%+v", r)
	}
	f.mu.Lock()
	f.unusualErr = nil
	f.mu.Unlock()
	now = now.Add(unusualRetryEvery)
	if wait := m.unusualStep(ctx); wait != unusualCollectEvery {
		t.Fatalf("恢复后回到 20 秒：%v", wait)
	}
}
