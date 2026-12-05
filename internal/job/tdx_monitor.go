package job

import (
	"context"
	"errors"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/store"
)

// T2：通达信资金流 / 盘中异动 / 涨跌排行的按需拉取 + 短缓存层。
// 只有有人请求接口时才向 TDX 发请求；同一参数组合在缓存有效期内只跑一次拉取（singleflight 防并发重复）。
// 缓存有效期：交易时段内 60 秒，非交易时段 30 分钟；失败结果缓存不超过 60 秒。
// 单连接串行、接口间隔 ≥350ms（call 统一闸门）。失败返回 available:false（HTTP 200），不阻塞页面。

const (
	tdxMonitorGap          = 350 * time.Millisecond // 接口间隔下限
	tdxMonitorSessionTTL   = 60 * time.Second       // 交易时段缓存
	tdxMonitorOffTTL       = 30 * time.Minute       // 非交易时段缓存
	tdxMonitorFailTTL      = 60 * time.Second       // 失败结果缓存上限
	tdxMonitorUnusualCount = 200                    // 异动每市场单次拉取条数
	tdxMonitorTopSize      = 100                    // 排行榜单榜条数
	tdxMonitorFetchTimeout = 15 * time.Second       // 单次拉取独立超时（不随首个请求方取消）
	tdxMonitorCacheMax     = 256                    // 缓存条目上限（资金流按个股分键，需防无界增长）
)

// monitorEntry 是一条缓存（成功带 data，失败带 reason）。
type monitorEntry struct {
	at     time.Time
	ok     bool
	reason string
	data   any
}

// TDXCapitalFlowResult / TDXUnusualResult / TDXTopBoardResult 是三个接口的结果。
// Available=false 时 Reason 说明原因；AsOf 为拉取时刻（Unix 毫秒）；Cached 表示是否来自缓存。
type TDXCapitalFlowResult struct {
	Available bool
	Reason    string
	AsOf      int64
	Cached    bool
	Code      string
	Flow      tdx.CapitalFlow
}

type TDXUnusualResult struct {
	Available bool
	Reason    string
	AsOf      int64
	Cached    bool
	Items     []tdx.Unusual
}

type TDXTopBoardResult struct {
	Available bool
	Reason    string
	AsOf      int64
	Cached    bool
	Type      string
	Items     []tdx.TopBoardItem
}

// TDXMonitor 按需拉取并缓存 TDX 监控数据。
type TDXMonitor struct {
	store     *store.Store
	newClient func() (tdx.MonitorClient, error)
	now       func() time.Time
	gap       time.Duration
	logf      func(string, ...any)
	session   func(context.Context) bool // 交易时段（含交易日判断），测试可注入

	fetchMu   sync.Mutex // 串行化所有协议调用并保证间隔
	clientVal tdx.MonitorClient
	lastCall  time.Time

	mu          sync.Mutex // 保护 cache 与 unusualTail
	cache       map[string]monitorEntry
	unusualTail map[uint8]unusualTailHint // RU2：市场+交易日 → 上次尾部偏移
	flight      singleflight.Group
}

func NewTDXMonitor(st *store.Store) *TDXMonitor {
	m := &TDXMonitor{
		store: st, newClient: tdx.NewMonitorClient,
		now: time.Now, gap: tdxMonitorGap, logf: log.Printf,
		cache:       map[string]monitorEntry{},
		unusualTail: map[uint8]unusualTailHint{},
	}
	m.session = m.defaultSession
	return m
}

// SetNewClient 替换客户端工厂（仅测试用，生产不调用；参照 TDXBoardSyncer.SetNewClient 先例）。
func (m *TDXMonitor) SetNewClient(fn func() (tdx.MonitorClient, error)) { m.newClient = fn }

// defaultSession 交易时段 = 交易日（trade_calendar）且处于 A 股盘中时段。
// 日历查询失败时退回工作日盘中时段判断（保守）。
func (m *TDXMonitor) defaultSession(ctx context.Context) bool {
	now := m.now()
	if !ds.InCNTradingSession(now) {
		return false
	}
	open, err := m.store.IsTradingDay(ctx, now.In(ds.Shanghai).Format("2006-01-02"))
	if err != nil {
		return true
	}
	return open
}

// InSession 报告当前是否处于 A 股交易时段（含交易日判断），供异动新闻源决定是否采集。
func (m *TDXMonitor) InSession(ctx context.Context) bool { return m.session(ctx) }

func (m *TDXMonitor) ttl(ok, session bool) time.Duration {
	if !ok {
		return tdxMonitorFailTTL
	}
	if session {
		return tdxMonitorSessionTTL
	}
	return tdxMonitorOffTTL
}

// load 读缓存，未命中或过期时经 singleflight 拉取一次并写缓存。返回条目与是否缓存命中。
// 拉取使用与调用方解耦的独立超时上下文（WithoutCancel + 15s），避免首个请求被浏览器取消时
// 把 context.Canceled 写进缓存污染其他并发请求；调用方自身取消时立即返回不可用（不写缓存）。
func (m *TDXMonitor) load(ctx context.Context, key string, fetch func(context.Context) (any, error)) (monitorEntry, bool) {
	session := m.session(ctx)
	m.mu.Lock()
	e, ok := m.cache[key]
	if ok && m.now().Sub(e.at) < m.ttl(e.ok, session) {
		m.mu.Unlock()
		return e, true
	}
	m.mu.Unlock()
	ch := m.flight.DoChan(key, func() (any, error) {
		// 并发请求可能已由其他协程刷新，进 flight 后再查一次缓存。
		m.mu.Lock()
		e, ok := m.cache[key]
		if ok && m.now().Sub(e.at) < m.ttl(e.ok, session) {
			m.mu.Unlock()
			return e, nil
		}
		m.mu.Unlock()
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tdxMonitorFetchTimeout)
		data, err := fetch(fetchCtx)
		cancel()
		ent := monitorEntry{at: m.now()}
		if err != nil {
			ent.ok = false
			ent.reason = err.Error()
		} else {
			ent.ok = true
			ent.data = data
		}
		m.mu.Lock()
		if err == nil || !errors.Is(err, context.Canceled) {
			m.cache[key] = ent
			m.pruneCacheLocked(ent.at)
		}
		m.mu.Unlock()
		return ent, nil
	})
	select {
	case res := <-ch:
		return res.Val.(monitorEntry), false
	case <-ctx.Done():
		return monitorEntry{at: m.now(), reason: ctx.Err().Error()}, false
	}
}

// pruneCacheLocked 淘汰超过最长有效期的条目，并在超出上限时按时间从旧到新淘汰（调用方持有 m.mu）。
func (m *TDXMonitor) pruneCacheLocked(now time.Time) {
	for key, e := range m.cache {
		if now.Sub(e.at) >= tdxMonitorOffTTL {
			delete(m.cache, key)
		}
	}
	if len(m.cache) <= tdxMonitorCacheMax {
		return
	}
	keys := make([]string, 0, len(m.cache))
	for key := range m.cache {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return m.cache[keys[i]].at.Before(m.cache[keys[j]].at) })
	for _, key := range keys[:len(keys)-tdxMonitorCacheMax] {
		delete(m.cache, key)
	}
}

// call 串行化一次协议调用：懒建客户端、保证距上次调用 ≥gap，再执行 fn。
func (m *TDXMonitor) call(ctx context.Context, fn func(tdx.MonitorClient) error) error {
	m.fetchMu.Lock()
	defer m.fetchMu.Unlock()
	if m.clientVal == nil {
		c, err := m.newClient()
		if err != nil {
			return err
		}
		m.clientVal = c
	}
	if m.gap > 0 && !m.lastCall.IsZero() {
		wait := m.gap - m.now().Sub(m.lastCall)
		if wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	m.lastCall = m.now()
	return fn(m.clientVal)
}

// CapitalFlow 个股当日资金流（MAC 主站）。
func (m *TDXMonitor) CapitalFlow(ctx context.Context, code string) TDXCapitalFlowResult {
	ent, cached := m.load(ctx, "flow:"+code, func(ctx context.Context) (any, error) {
		var flow tdx.CapitalFlow
		err := m.call(ctx, func(c tdx.MonitorClient) error {
			var e error
			flow, e = c.CapitalFlow(code)
			return e
		})
		return flow, err
	})
	res := TDXCapitalFlowResult{Available: ent.ok, Reason: ent.reason, AsOf: ent.at.UnixMilli(), Cached: cached, Code: code}
	if ent.ok {
		res.Flow = ent.data.(tdx.CapitalFlow)
	}
	return res
}

// Unusual 盘中异动：沪深两市场各取最新一批（协议正序、最新在尾部，见 latestUnusual），
// 合并后按时间倒序，截取 limit。任一市场失败则整体失败（available:false），不把半个市场当作完整结果。
func (m *TDXMonitor) Unusual(ctx context.Context, limit int) TDXUnusualResult {
	ent, cached := m.load(ctx, "unusual", func(ctx context.Context) (any, error) {
		var items []tdx.Unusual
		for _, market := range []uint8{tdx.MarketSZ, tdx.MarketSH} {
			page, err := m.latestUnusual(ctx, market, tdxMonitorUnusualCount)
			if err != nil {
				return nil, err
			}
			items = append(items, page...)
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Time > items[j].Time })
		return items, nil
	})
	res := TDXUnusualResult{Available: ent.ok, Reason: ent.reason, AsOf: ent.at.UnixMilli(), Cached: cached}
	if ent.ok {
		items := ent.data.([]tdx.Unusual)
		if limit > 0 && limit < len(items) {
			items = items[:limit]
		}
		res.Items = items
	}
	return res
}

// 异动协议按时间正序返回（index 0=开盘集合竞价），单次最多 600 条，最新异动在列表尾部。
const (
	unusualPageMax  = 600 // 服务端单次返回上限
	unusualProbeCap = 24  // 尾部定位探测次数上限（指数+二分+取尾，正常 ≤17）
)

var errUnusualProbeCap = errors.New("异动尾部定位探测超出上限")

// unusualTailHint 记忆某市场最近一次成功定位的尾部起始偏移（RU2）。
// 按「市场 + 交易日（Asia/Shanghai）」保存：盘中列表只增不减，下次从该偏移直接取尾；
// 跨日或偏移失效（取到空页）时回退完整指数+二分探测。
type unusualTailHint struct {
	day    string
	offset uint32
}

// latestUnusual 取某市场最新 want 条个股异动（RV1：过滤板块/指数代码）。首次（或跨日/偏移失效）用指数探测+二分收窄
// 定位列表尾部；同一交易日再次拉取从记忆的尾部偏移直接向后取页（通常 1 页）。
// 协议正序且单次上限 600，无法一次取全天（缓存有效期内只跑一次，singleflight 合并并发）。
// 任一探测失败返回错误（整体 available:false）。
func (m *TDXMonitor) latestUnusual(ctx context.Context, market uint8, want int) ([]tdx.Unusual, error) {
	probes := 0
	page := func(start, count uint32) ([]tdx.Unusual, error) {
		probes++
		if probes > unusualProbeCap {
			return nil, errUnusualProbeCap
		}
		var out []tdx.Unusual
		err := m.call(ctx, func(c tdx.MonitorClient) error {
			var e error
			out, e = c.Unusual(market, start, count)
			return e
		})
		return out, err
	}
	// 从 lo 向后逐页取到列表末尾（空页或不足一页即止）。
	fetchTail := func(lo uint32) ([]tdx.Unusual, error) {
		var tail []tdx.Unusual
		for start := lo; ; start += unusualPageMax {
			p, err := page(start, unusualPageMax)
			if err != nil {
				return nil, err
			}
			if len(p) == 0 {
				break
			}
			tail = append(tail, p...)
			if len(p) < unusualPageMax {
				break
			}
		}
		return tail, nil
	}
	day := m.now().In(ds.Shanghai).Format("2006-01-02")
	remember := func(lo uint32) {
		m.mu.Lock()
		m.unusualTail[market] = unusualTailHint{day: day, offset: lo}
		m.mu.Unlock()
	}
	// RV1：取尾之后先过滤板块/指数代码，再截取 want 条；尾部个股不足时向前多取一页补齐
	//（仍受 unusualProbeCap 约束）。REST 与新闻源 tdx_unusual 共用这一过滤。
	finish := func(lo uint32, tail []tdx.Unusual) ([]tdx.Unusual, error) {
		stocks := filterUnusualStocks(tail)
		if want > 0 && len(stocks) < want && lo > 0 {
			start := uint32(0)
			if lo > unusualPageMax {
				start = lo - unusualPageMax
			}
			p, err := page(start, lo-start)
			if err != nil {
				return nil, err
			}
			stocks = filterUnusualStocks(append(p, stocks...))
		}
		if want > 0 && len(stocks) > want {
			stocks = stocks[len(stocks)-want:]
		}
		return stocks, nil
	}
	// RU2：同一交易日从上次记忆的尾部偏移继续取尾，避免每次重新指数探测。
	m.mu.Lock()
	hint, hasHint := m.unusualTail[market]
	m.mu.Unlock()
	if hasHint && hint.day == day {
		tail, err := fetchTail(hint.offset)
		if err != nil {
			if errors.Is(err, errUnusualProbeCap) {
				// 偏移过旧导致页数超上限：丢弃记忆，下次重试走完整探测。
				m.mu.Lock()
				delete(m.unusualTail, market)
				m.mu.Unlock()
			}
			return nil, err
		}
		if len(tail) > 0 {
			remember(hint.offset)
			return finish(hint.offset, tail)
		}
		// 偏移失效（列表重置变短）：回退完整探测。
	}
	// 指数探测：找第一个空偏移 hi（lo 非空）。
	lo, hi := uint32(0), uint32(512)
	for {
		p, err := page(hi, 1)
		if err != nil {
			return nil, err
		}
		if len(p) == 0 {
			break
		}
		lo = hi
		hi *= 2
	}
	// 二分收窄到 hi-lo <= unusualPageMax，使 start=lo 的一页覆盖到列表末尾。
	for hi-lo > unusualPageMax && lo+1 < hi {
		mid := (lo + hi) / 2
		p, err := page(mid, 1)
		if err != nil {
			return nil, err
		}
		if len(p) == 0 {
			hi = mid
		} else {
			lo = mid
		}
	}
	tail, err := fetchTail(lo)
	if err != nil {
		return nil, err
	}
	remember(lo)
	return finish(lo, tail)
}

// unusualStockCode 报告 code 是否为 A 股个股代码（RV1）。
// 异动协议会混入通达信板块/指数代码（如 880099、881130、399001）：它们没有证券名称，
// 前端会链接到无效个股页。个股范围依据：沪市主板 60、科创板 68；深市主板 00、创业板 30；
// 北交所 4/8/92 开头（43/83/87/88/920），其中 880/881 为通达信板块指数、399 为深市指数系列，剔除。
// B 股（900/200）、ETF/LOF（5x/15x/16x）等不是个股，同样不保留。
func unusualStockCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	if strings.HasPrefix(code, "880") || strings.HasPrefix(code, "881") || strings.HasPrefix(code, "399") {
		return false
	}
	switch {
	case strings.HasPrefix(code, "60"), strings.HasPrefix(code, "68"),
		strings.HasPrefix(code, "00"), strings.HasPrefix(code, "30"),
		strings.HasPrefix(code, "4"), strings.HasPrefix(code, "8"), strings.HasPrefix(code, "92"):
		return true
	}
	return false
}

// filterUnusualStocks 原地过滤非个股条目（tail 为本轮新取切片，不对外共享，可复用底层数组）。
func filterUnusualStocks(items []tdx.Unusual) []tdx.Unusual {
	out := items[:0]
	for _, it := range items {
		if unusualStockCode(it.Code) {
			out = append(out, it)
		}
	}
	return out
}

// TopBoard 涨跌排行：一次调用取回全部榜单（缓存共享），按 type 取对应榜单并截取 limit。
func (m *TDXMonitor) TopBoard(ctx context.Context, typ string, limit int) TDXTopBoardResult {
	ent, cached := m.load(ctx, "top", func(ctx context.Context) (any, error) {
		var board tdx.TopBoard
		err := m.call(ctx, func(c tdx.MonitorClient) error {
			var e error
			board, e = c.TopBoard(tdxMonitorTopSize)
			return e
		})
		return board, err
	})
	res := TDXTopBoardResult{Available: ent.ok, Reason: ent.reason, AsOf: ent.at.UnixMilli(), Cached: cached, Type: typ}
	if ent.ok {
		items := topBoardItems(ent.data.(tdx.TopBoard), typ)
		if limit > 0 && limit < len(items) {
			items = items[:limit]
		}
		res.Items = items
	}
	return res
}

// ValidTopBoardType 报告 REST type 是否受支持（只接受实测有数据的榜单）。
func ValidTopBoardType(typ string) bool {
	switch typ {
	case "rise", "fall", "amplitude", "speed", "volumeRatio", "commissionRatio", "turnover":
		return true
	}
	return false
}

// topBoardItems 把 REST type 映射到榜单字段（接口名 ↔ type 映射）：
// rise→涨幅 Increase、fall→跌幅 Decrease、amplitude→振幅 Amplitude、speed→涨速 RiseSpeed、
// volumeRatio→量比 VolRatio、commissionRatio→正委比 PosCommissionRatio、turnover→换手 Turnover。
func topBoardItems(b tdx.TopBoard, typ string) []tdx.TopBoardItem {
	switch typ {
	case "rise":
		return b.Increase
	case "fall":
		return b.Decrease
	case "amplitude":
		return b.Amplitude
	case "speed":
		return b.RiseSpeed
	case "volumeRatio":
		return b.VolRatio
	case "commissionRatio":
		return b.PosCommissionRatio
	case "turnover":
		return b.Turnover
	}
	return nil
}

// Close 关闭底层连接（服务退出时调用）。
func (m *TDXMonitor) Close() {
	m.fetchMu.Lock()
	defer m.fetchMu.Unlock()
	if m.clientVal != nil {
		_ = m.clientVal.Close()
		m.clientVal = nil
	}
}
