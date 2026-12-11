package probe

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
)

func TestSummarize(t *testing.T) {
	if got := Summarize(nil); got.N != 0 {
		t.Fatalf("空样本应为零值，得到 %+v", got)
	}
	xs := make([]float64, 0, 100)
	for i := 100; i >= 1; i-- {
		xs = append(xs, float64(i))
	}
	s := Summarize(xs)
	if s.N != 100 || s.Min != 1 || s.Max != 100 || s.P50 != 50 || s.P95 != 95 || s.Mean != 50.5 {
		t.Fatalf("分布摘要不对：%+v", s)
	}
	if xs[0] != 100 {
		t.Fatal("Summarize 不应改动入参顺序")
	}
	if s := Summarize([]float64{7}); s.P50 != 7 || s.P95 != 7 {
		t.Fatalf("单样本 P50/P95 应等于该值：%+v", s)
	}
}

const tencentBody = "v_sh600519=\"1~贵州茅台~600519~1512.83~1525.52~1538.68~8543~3376~5165~1512.45~1~1512.43~1~1512.42~2~1512.21~2~1512.20~8~1513.70~5~1513.80~4~1513.93~4~1513.97~1~1515.95~1~~20261211094813~-12.69~-0.83~1538.68~1510.60~1512.83/8543/1300779953~8543~130078~0.07~23.02\";\n" +
	"v_sz000001=\"51~平安银行~000001~12.08~12.09~12.10~239342~106665~132677~12.07~1~12.06~1~12.05~1~12.04~1~12.03~1~12.08~1~12.09~1~12.10~1~12.11~1~12.12~1~~20261211094812~-0.01~-0.08~12.15~12.01~12.08/239342/288617504~239342~28862~0.12~5.1\";\n" +
	"v_sz399999=\"\";\n"

func TestParseTencentBatch(t *testing.T) {
	rows := ParseTencentBatch(tencentBody)
	if len(rows) != 2 {
		t.Fatalf("应解析出 2 行（空行跳过），得到 %d", len(rows))
	}
	// 回归：键里不能带等号（v_sh600519= → sh600519）
	if rows[0].Key != "sh600519" || rows[1].Key != "sz000001" {
		t.Fatalf("键解析不对：%q %q", rows[0].Key, rows[1].Key)
	}
	if rows[0].Price != 1512.83 || rows[0].Vol != 8543 || rows[0].Stamp != "20261211094813" {
		t.Fatalf("字段解析不对：%+v", rows[0])
	}
	st, ok := TencentStampTime(rows[0].Stamp)
	if !ok || st.UTC().Format(time.RFC3339) != "2026-12-11T01:48:13Z" {
		t.Fatalf("快照时间应按北京时间解析：%v %v", st, ok)
	}
}

func TestTDXServerTime(t *testing.T) {
	now := time.Date(2026, 12, 11, 1, 57, 20, 0, time.UTC) // 北京 09:57:20
	got, ok := TDXServerTime("09:42:01.542", now)
	if !ok || got.In(Shanghai).Format("2006-01-02 15:04:05.000") != "2026-12-11 09:42:01.542" {
		t.Fatalf("ServerTime 解析不对：%v %v", got, ok)
	}
	for _, bad := range []string{"", "00:00:00.000", "xx"} {
		if _, ok := TDXServerTime(bad, now); ok {
			t.Fatalf("%q 应视为无效", bad)
		}
	}
}

func TestTradingMinutesElapsed(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 11, h, m, 30, 0, Shanghai) }
	cases := []struct {
		h, m, want int
	}{{9, 0, 0}, {9, 30, 1}, {9, 55, 26}, {11, 29, 120}, {12, 0, 120}, {13, 0, 121}, {14, 59, 240}, {15, 30, 240}}
	for _, c := range cases {
		if got := TradingMinutesElapsed(at(c.h, c.m)); got != c.want {
			t.Errorf("%02d:%02d 应为 %d，得到 %d", c.h, c.m, c.want, got)
		}
	}
}

func TestNewTicks(t *testing.T) {
	tk := func(p float64) Tick { return Tick{Time: "09:56", Price: p, Vol: 1, Num: 1} }
	prev := []Tick{tk(1), tk(2), tk(3), tk(4)}
	if got := NewTicks(nil, prev); got != 4 {
		t.Fatalf("首次应全部算新增，得到 %d", got)
	}
	if got := NewTicks(prev, []Tick{tk(2), tk(3), tk(4), tk(5), tk(6)}); got != 2 {
		t.Fatalf("应新增 2 条，得到 %d", got)
	}
	if got := NewTicks(prev, prev); got != 0 {
		t.Fatalf("没有新增应为 0，得到 %d", got)
	}
	if got := NewTicks(prev, []Tick{tk(7), tk(8)}); got != -1 {
		t.Fatalf("对不齐（新增超过一页）应为 -1，得到 %d", got)
	}
}

func TestOrder(t *testing.T) {
	cases := map[string][]string{
		"asc":   {"09:15:00", "09:15:00", "09:16:01"},
		"desc":  {"10:00", "09:59", "09:59"},
		"mixed": {"09:15", "09:17", "09:16"},
		"flat":  {"09:15", "09:15"},
	}
	for want, in := range cases {
		if got := Order(in); got != want {
			t.Errorf("%v 应为 %s，得到 %s", in, want, got)
		}
	}
	if Order(nil) != "flat" {
		t.Error("空序列应为 flat")
	}
}

func TestRedact(t *testing.T) {
	err := errors.New("read tcp 203.0.113.7:54482->198.51.100.9:7709: i/o timeout")
	got := errText(err)
	if strings.Contains(got, "203.0.113") || strings.Contains(got, "198.51.100") || !strings.Contains(got, "i/o timeout") {
		t.Fatalf("错误信息里的地址应被隐去：%q", got)
	}
}

// fakeQuoter 是假的通达信行情主站：批量上限 80、排序行情列表单页上限 80、逐笔单次上限 500。
type fakeQuoter struct {
	mu     sync.Mutex
	vol    int
	calls  int
	listN  int
	failAt int // 第几次 Quotes 调用失败（0 表示不失败）
}

func (f *fakeQuoter) Quotes(markets []uint8, codes []string) ([]proto.SecurityQuote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.failAt > 0 && f.calls == f.failAt {
		return nil, errors.New("boom")
	}
	f.vol++
	n := min(len(codes), 80)
	out := make([]proto.SecurityQuote, n)
	for i := range n {
		out[i] = proto.SecurityQuote{Market: markets[i], Code: codes[i], Price: 10, Vol: f.vol, ServerTime: "09:42:01.542"}
	}
	return out, nil
}

func (f *fakeQuoter) Minute(uint8, string) ([]proto.MinuteTimeData, error) {
	return []proto.MinuteTimeData{{Price: 10, Avg: 10, Vol: 1}, {Price: 10.1, Avg: 10.05, Vol: 2}}, nil
}

func (f *fakeQuoter) Ticks(_ uint8, _ string, start, count uint16) ([]proto.TransactionData, error) {
	n := min(int(count), 500)
	out := make([]proto.TransactionData, n)
	for i := range n {
		minute := 55 - int(start)/20
		out[i] = proto.TransactionData{Time: fmt.Sprintf("09:%02d", minute), Price: float64(i), Vol: 1, Num: 1, Action: "BUY"}
	}
	return out, nil
}

func (f *fakeQuoter) List(start, count uint16) ([]proto.QuoteListItem, error) {
	total := f.listN
	n := min(int(count), 80, max(0, total-int(start)))
	out := make([]proto.QuoteListItem, n)
	for i := range n {
		idx := int(start) + i
		out[i] = proto.QuoteListItem{Market: uint8(idx % 3), Code: fmt.Sprintf("%06d", 600000+idx), Price: 11, PreClose: 10, Amount: float64(idx)}
	}
	return out, nil
}

func (f *fakeQuoter) Close() error { return nil }

type fakeMAC struct{}

func (fakeMAC) Monitor(market uint8, start, count uint16) ([]proto.MACMarketMonitorItem, error) {
	out := make([]proto.MACMarketMonitorItem, count)
	for i := range out {
		idx := int(start) + i
		out[i] = proto.MACMarketMonitorItem{Index: uint16(idx), Market: uint16(market), Code: "000017", Name: "深中华A",
			Time: fmt.Sprintf("09:%02d:%02d", 15+idx/60, idx%60), Desc: "封跌停板", Value: "5.03/256.00", UnusualType: 20}
	}
	return out, nil
}

func (fakeMAC) Boards(start, size uint16) ([]proto.MACBoardListItem, error) {
	return []proto.MACBoardListItem{{Code: "881194", Name: "厨卫电器", Price: 682.33, PreClose: 669.78}}, nil
}

func (fakeMAC) Members(string, uint32, uint8) ([]proto.MACBoardMemberQuoteItem, uint32, error) {
	return []proto.MACBoardMemberQuoteItem{{Symbol: "002508", Name: "老板电器", Close: 15.52, PreClose: 15}}, 1, nil
}

func (fakeMAC) Close() error { return nil }

// fakeClock 是假时钟：Sleep 直接推进时间，Now 每次调用前进 1 毫秒（模拟请求耗时）。
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Millisecond)
	return c.t
}

func (c *fakeClock) Sleep(_ context.Context, d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func testDeps(q *fakeQuoter, clock *fakeClock, tencent func(url string) string) Deps {
	return Deps{
		Hosts: []string{"h1", "h2"},
		DialTDX: func(host string) (Quoter, time.Duration, error) {
			if host == "h2" {
				return nil, 0, errors.New("dial tcp 10.0.0.2:7709: connect: connection refused")
			}
			return q, 5 * time.Millisecond, nil
		},
		DialMAC: func() (MAC, int, time.Duration, error) { return fakeMAC{}, 1, time.Millisecond, nil },
		Get: func(_ context.Context, url string) ([]byte, error) {
			return []byte(tencent(url)), nil
		},
		Now:   clock.Now,
		Sleep: clock.Sleep,
	}
}

// fakeTencent 对请求里的每个代码返回一行，快照时间按假时钟每 3 秒一档，成交量随时间增长。
func fakeTencent(clock *fakeClock) func(url string) string {
	return func(url string) string {
		keys := strings.Split(strings.TrimPrefix(url, "https://qt.gtimg.cn/q="), ",")
		clock.mu.Lock()
		now := clock.t.In(Shanghai)
		clock.mu.Unlock()
		slot := now.Truncate(3 * time.Second)
		var b strings.Builder
		for _, k := range keys {
			f := make([]string, 40)
			f[3], f[6], f[30] = "10.00", fmt.Sprint(slot.Unix()%100000), slot.Format("20060102150405")
			fmt.Fprintf(&b, "v_%s=\"%s\";\n", k, strings.Join(f, "~"))
		}
		return b.String()
	}
}

func TestRunWithFakes(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)}
	q := &fakeQuoter{listN: 300}
	cfg := DefaultConfig()
	cfg.Rounds, cfg.Reps, cfg.ListSweeps, cfg.TickPolls = 6, 6, 2, 3
	rep := Run(context.Background(), cfg, testDeps(q, clock, fakeTencent(clock)))

	if len(rep.Hosts) != 2 || rep.BestHost != 1 || rep.Hosts[1].Err == "" {
		t.Fatalf("主站比较不对：%+v best=%d", rep.Hosts, rep.BestHost)
	}
	if strings.Contains(rep.Hosts[1].Err, "10.0.0.2") {
		t.Fatalf("主站错误信息不应带地址：%q", rep.Hosts[1].Err)
	}
	// 排序行情列表：单页上限 80，300 条翻 4 页（最后一页短页结束）
	if rep.List == nil || rep.List.PageSize != 80 || len(rep.List.Sweeps) != 2 {
		t.Fatalf("排序行情列表不对：%+v", rep.List)
	}
	if rows := rep.List.Sweeps[0]["rows"]; rows != 300 {
		t.Fatalf("应翻到 300 条，得到 %v", rows)
	}
	// 批量报价：100 只时被截断到 80，梯度到此为止
	last := rep.TDXBatch[len(rep.TDXBatch)-1]
	if last.Size != 100 || last.Returned != 80 {
		t.Fatalf("批量上限应在 100 只时截断为 80：%+v", rep.TDXBatch)
	}
	// 腾讯批量：全部梯度都返回足量
	for _, b := range rep.HTTPBatch {
		if b.Returned != b.Size || b.Err != "" {
			t.Fatalf("腾讯批量 %d 只返回 %d：%s", b.Size, b.Returned, b.Err)
		}
	}
	if rep.Minute == nil || rep.Minute.Points != 2 || rep.Minute.ExpectedPoints < 31 {
		t.Fatalf("分时不对：%+v", rep.Minute)
	}
	if rep.Ticks == nil || rep.Ticks.OffsetCheck["start0Newest"] != true {
		t.Fatalf("逐笔偏移判断不对：%+v", rep.Ticks)
	}
	if mc := rep.Ticks.MaxCount; mc[len(mc)-1]["returned"] != 500 {
		t.Fatalf("逐笔单次上限应为 500：%+v", mc)
	}
	if rep.Monitor == nil || len(rep.Monitor.Markets) != 3 || rep.Monitor.Markets[0]["timeOrder"] != "asc" || rep.Monitor.Markets[0]["named"] != 100 {
		t.Fatalf("MAC 异动不对：%+v", rep.Monitor)
	}
	if rep.Boards == nil || rep.Boards.Boards != 1 || rep.Boards.MembersGot != 1 {
		t.Fatalf("MAC 板块不对：%+v", rep.Boards)
	}
	if len(rep.Freshness) != 2 {
		t.Fatalf("应有通达信与腾讯两组新鲜度结果：%+v", rep.Freshness)
	}
	for _, f := range rep.Freshness {
		if f.Polls != 6 {
			t.Fatalf("%s 应轮询 6 次，得到 %d", f.Source, f.Polls)
		}
	}
	if rep.Cross == nil {
		t.Fatal("应有跨源对齐结果")
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("不应有错误：%v", rep.Errors)
	}
}

func TestRunSkipsAndSurvivesFailures(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)}
	q := &fakeQuoter{listN: 100, failAt: 5}
	cfg := DefaultConfig()
	cfg.Rounds, cfg.Reps, cfg.ListSweeps, cfg.TickPolls = 3, 3, 1, 1
	cfg.Skip = map[string]bool{"mac": true, "tencent": true, "fresh": true}
	rep := Run(context.Background(), cfg, testDeps(q, clock, fakeTencent(clock)))
	if rep.Monitor != nil || len(rep.HTTPBatch) != 0 || len(rep.Freshness) != 0 {
		t.Fatal("跳过的项目不应执行")
	}
	failed := false
	for _, b := range rep.TDXBatch {
		if b.Err != "" {
			failed = true
		}
	}
	if !failed {
		t.Fatalf("第 5 次批量报价应失败并记录：%+v", rep.TDXBatch)
	}
	if rep.Minute == nil || rep.Minute.Points != 2 {
		t.Fatal("批量报价失败后应重连并继续后续项目")
	}
}

func TestRunNoHost(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)}
	deps := testDeps(&fakeQuoter{}, clock, fakeTencent(clock))
	deps.Hosts = []string{"h2"}
	cfg := DefaultConfig()
	cfg.Rounds, cfg.Reps = 2, 3
	cfg.Skip = map[string]bool{"mac": true}
	rep := Run(context.Background(), cfg, deps)
	if rep.List != nil || len(rep.TDXBatch) != 0 || len(rep.Errors) == 0 {
		t.Fatalf("没有可用主站时应跳过通达信各项并记错误：%+v", rep)
	}
	if len(rep.HTTPBatch) == 0 {
		t.Fatal("腾讯各项不依赖通达信，应照常执行")
	}
}

func TestCrossSource(t *testing.T) {
	base := time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)
	tdx, tc := newTrack("tdx"), newTrack("tencent")
	// 先各看一次（首个快照不计），再看到同一笔新快照：腾讯快照时间 base，腾讯 1.2 秒后看到，通达信 0.9 秒后看到
	tdx.observe("sh600519", snapKey{"", 1}, time.Time{}, false, base.Add(-5*time.Second))
	tc.observe("sh600519", snapKey{"a", 1}, base.Add(-6*time.Second), true, base.Add(-5*time.Second))
	tdx.observe("sh600519", snapKey{"", 2}, time.Time{}, false, base.Add(900*time.Millisecond))
	tc.observe("sh600519", snapKey{"b", 2}, base, true, base.Add(1200*time.Millisecond))
	tc.observe("sh600519", snapKey{"c", 3}, base.Add(3*time.Second), true, base.Add(4*time.Second))
	res := crossSource(tdx, tc)
	if res.Matched != 1 || res.UnmatchedTencent != 1 || res.TDXLeadMs.P50 != -300 || res.TDXAgeMs.P50 != 900 || res.TencentAgeMs.P50 != 1200 {
		t.Fatalf("跨源对齐不对：%+v", res)
	}
}
