package job

import (
	"context"
	"errors"
	"log"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/store"
)

// T2：通达信资金流 / 涨跌排行的按需拉取 + 短缓存层；盘中异动由后台采集器维护（V2，见 tdx_unusual.go）。
// 资金流与排行只有有人请求接口时才向 TDX 发请求；同一参数组合在缓存有效期内只跑一次拉取（singleflight 防并发重复）。
// 缓存有效期：交易时段内 60 秒，非交易时段 30 分钟；失败结果缓存不超过 60 秒。
// 单连接串行、接口间隔 ≥350ms（call 统一闸门）。失败返回 available:false（HTTP 200），不阻塞页面。

const (
	tdxMonitorGap          = 350 * time.Millisecond // 接口间隔下限
	tdxMonitorSessionTTL   = 60 * time.Second       // 交易时段缓存
	tdxMonitorOffTTL       = 30 * time.Minute       // 非交易时段缓存
	tdxMonitorFailTTL      = 60 * time.Second       // 失败结果缓存上限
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

// TDXCapitalFlowResult / TDXTopBoardResult 是按需接口的结果（异动见 TDXUnusualResult）。
// Available=false 时 Reason 说明原因；AsOf 为拉取时刻（Unix 毫秒）；Cached 表示是否来自缓存。
type TDXCapitalFlowResult struct {
	Available bool
	Reason    string
	AsOf      int64
	Cached    bool
	Code      string
	Flow      tdx.CapitalFlow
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

	mu     sync.Mutex // 保护 cache
	cache  map[string]monitorEntry
	flight singleflight.Group

	// V2 盘中异动采集器（tdx_unusual.go）。
	collectMu  sync.Mutex // 串行化采集轮次，保护各市场采集状态
	unusualMu  sync.Mutex // 保护 ustate
	ustate     unusualState
	loopMu     sync.Mutex
	loopCancel context.CancelFunc
	warmCh     chan struct{} // 首轮采集结束后关闭
	warmOnce   sync.Once
	autoStart  bool          // 首次读取时懒启动采集（测试关闭，由用例直接驱动 unusualStep）
	warmWait   time.Duration // 尚无数据时读取方最多等待多久

	hookMu      sync.RWMutex
	unusualHook func(ctx context.Context, day string, items []UnusualItem) // V6：每轮采集后交给信号战绩记录
}

func NewTDXMonitor(st *store.Store) *TDXMonitor {
	m := &TDXMonitor{
		store: st, newClient: tdx.NewMonitorClient,
		now: time.Now, gap: tdxMonitorGap, logf: log.Printf,
		cache:  map[string]monitorEntry{},
		warmCh: make(chan struct{}), autoStart: true, warmWait: unusualWarmWait,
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
	return m.callWith(ctx, true, fn)
}

// callWith 同 call；paced=false 时不等接口间隔（只用于异动冷启动探测）。
func (m *TDXMonitor) callWith(ctx context.Context, paced bool, fn func(tdx.MonitorClient) error) error {
	m.fetchMu.Lock()
	defer m.fetchMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.clientVal == nil {
		c, err := m.newClient()
		if err != nil {
			return err
		}
		m.clientVal = c
	}
	if paced && m.gap > 0 && !m.lastCall.IsZero() {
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

// Close 停止异动采集并关闭底层连接（服务退出时调用）。
func (m *TDXMonitor) Close() {
	m.stopUnusualCollector()
	m.fetchMu.Lock()
	defer m.fetchMu.Unlock()
	if m.clientVal != nil {
		_ = m.clientVal.Close()
		m.clientVal = nil
	}
}
