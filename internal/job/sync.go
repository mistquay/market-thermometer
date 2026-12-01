// Package job 是后台任务层（回填、每日同步），Web 与 CLI 共用。
package job

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
)

// ErrBusy 表示已有任务在运行。
var ErrBusy = errors.New("已有任务在运行")

// incrementalOverlap：增量同步时向前多取的天数，用于覆盖数据源对近期数据的修订。
const incrementalOverlap = 10

// Status 是任务的实时状态，供 Web 轮询。
type Status struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	State      string    `json:"state"` // running | done | failed | partial
	Total      int       `json:"total"`
	Done       int       `json:"done"`
	Current    string    `json:"current"`
	Log        []string  `json:"log"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`
}

// Runner 串行执行后台任务：同一时刻只允许一个。
type Runner struct {
	store *store.Store
	hub   *ds.Hub
	mkt   market.Market
	start time.Time
	now   func() time.Time

	stocks              []ds.StockSource // 个股 / 场内基金日线数据源，按顺序回退；为空则不同步
	stockConc           int
	funds               []ds.StockSource // 场内基金日线数据源顺序；为空时同 stocks
	skipFunds           bool             // 不同步场内基金日线
	fallbacks           atomic.Int64     // 本次同步回退到次级数据源的次数
	fundNAV             []ds.FundSource  // 场外基金净值数据源
	peFallback          func(context.Context, time.Time, time.Time, time.Time) ([]ds.Point, error)
	indexFallback       func(context.Context, string, bool, time.Time, time.Time, time.Time) (string, []ds.IndexDailyBar, error)
	globalIndexFallback func(context.Context, ds.GlobalMarketDef, time.Time, time.Time) (string, []ds.IndexDailyBar, error)
	strategyIndexLoads  singleflight.Group

	mu                 sync.Mutex
	cur                *Status
	onStocksUpdated    []func()
	onDailySync        []func(string)
	strategyWatcher    *StrategyWatcher
	strategyIndexRetry map[string]time.Time
}

// OnDailySync registers a callback that queues work after daily sync and simulated matching finish.
func (r *Runner) OnDailySync(fn func(string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onDailySync = append(r.onDailySync, fn)
}

func (r *Runner) SetStrategyWatcher(w *StrategyWatcher) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.strategyWatcher = w
}

func (r *Runner) OnStocksUpdated(fn func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onStocksUpdated = append(r.onStocksUpdated, fn)
}

func (r *Runner) stocksUpdated() {
	r.mu.Lock()
	callbacks := append([]func(){}, r.onStocksUpdated...)
	r.mu.Unlock()
	for _, fn := range callbacks {
		fn()
	}
}

func NewRunner(st *store.Store, hub *ds.Hub, mkt market.Market, backfillStart time.Time) *Runner {
	r := &Runner{
		store: st, hub: hub, mkt: mkt, start: backfillStart, now: time.Now,
		peFallback: ds.FetchHS300PEFallback, indexFallback: ds.FetchIndexDailyFallback,
	}
	r.globalIndexFallback = r.fetchGlobalStrategyIndex
	return r
}

// SetHub 热更新指标路由中心。
func (r *Runner) SetHub(hub *ds.Hub) {
	if hub != nil {
		r.hub = hub
	}
}

// SetBackfillStart 热更新全量回填起始日期。
func (r *Runner) SetBackfillStart(t time.Time) {
	r.start = t
}

// SourceNames 返回已配置的个股日线源、场内基金日线源与场外基金净值源名称。
func (r *Runner) SourceNames() (stocks, funds, fundNAV []string) {
	for _, s := range r.stocks {
		stocks = append(stocks, s.Name())
	}
	for _, s := range r.chain(ds.KindFund) {
		if !r.skipFunds {
			funds = append(funds, s.Name())
		}
	}
	for _, s := range r.fundNAV {
		fundNAV = append(fundNAV, s.Name())
	}
	return
}

// Current 返回最近一个任务的状态快照（可能已结束）；从未运行过时返回 nil。
func (r *Runner) Current() *Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur == nil {
		return nil
	}
	c := *r.cur
	c.Log = append([]string(nil), r.cur.Log...)
	return &c
}

func (r *Runner) update(f func(s *Status)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur != nil {
		f(r.cur)
	}
}

func (r *Runner) logf(format string, args ...any) {
	line := r.now().In(ds.Shanghai).Format("15:04:05 ") + fmt.Sprintf(format, args...)
	r.update(func(s *Status) { s.Log = append(s.Log, line) })
}

// StartSync 在后台启动同步任务。full=true 时从 backfill_start 全量拉取，否则从库中最新日期往前 10 天增量拉取。
func (r *Runner) StartSync(full bool) (*Status, error) {
	id, err := r.begin(syncKind(full))
	if err != nil {
		return nil, err
	}
	go r.runSync(context.Background(), id, full, false)
	return r.Current(), nil
}

// StartSyncCore 极速同步核心市场指标并立刻打分（跳过全市场 7000+ 只个股扫描，通常 1~2 秒完成）。
func (r *Runner) StartSyncCore(full bool) (*Status, error) {
	kind := "sync-core"
	if full {
		kind = "backfill"
	}
	id, err := r.begin(kind)
	if err != nil {
		return nil, err
	}
	go r.runSync(context.Background(), id, full, true)
	return r.Current(), nil
}

// RunSync 同步执行（供 CLI 使用），返回最终状态。
func (r *Runner) RunSync(ctx context.Context, full bool) (*Status, error) {
	id, err := r.begin(syncKind(full))
	if err != nil {
		return nil, err
	}
	r.runSync(ctx, id, full, false)
	return r.Current(), nil
}

func syncKind(full bool) string {
	if full {
		return "backfill"
	}
	return "sync"
}

func (r *Runner) begin(kind string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur != nil && r.cur.State == "running" {
		return 0, ErrBusy
	}
	now := r.now()
	id, err := r.store.JobStart(context.Background(), kind, now)
	if err != nil {
		return 0, err
	}
	r.cur = &Status{ID: id, Kind: kind, State: "running", StartedAt: now}
	return id, nil
}

func (r *Runner) runSync(ctx context.Context, id int64, full, skipStocks bool) {
	var metrics []ds.Metric
	for _, m := range ds.Metrics() {
		if len(r.hub.Route(m.ID)) > 0 {
			metrics = append(metrics, m)
		}
	}
	r.update(func(s *Status) { s.Total = len(metrics) })

	to := r.now().In(ds.Shanghai)
	var failed []string
	var hs300From time.Time
	var hs300FromErr error
	if len(r.hub.Route(ds.CNHS300Close)) > 0 && len(r.hub.Route(ds.CNHS300PE)) > 0 {
		closeFrom, closeErr := r.metricFrom(ctx, ds.CNHS300Close, full)
		peFrom, peErr := r.metricFrom(ctx, ds.CNHS300PE, full)
		hs300From, hs300FromErr = closeFrom, errors.Join(closeErr, peErr)
		if peFrom.Before(closeFrom) {
			hs300From = peFrom
		}
	}
	for _, m := range metrics {
		r.update(func(s *Status) { s.Current = m.Name })
		from, err := hs300From, hs300FromErr
		if from.IsZero() || (m.ID != ds.CNHS300Close && m.ID != ds.CNHS300PE) {
			from, err = r.metricFrom(ctx, m.ID, full)
		}
		if err == nil {
			err = r.syncOne(ctx, m, from, to)
		}
		if err != nil {
			failed = append(failed, m.Name)
			r.logf("✗ %s：%v", m.Name, err)
		}
		r.update(func(s *Status) { s.Done++ })
		if ctx.Err() != nil {
			break
		}
	}

	state, detail := "done", fmt.Sprintf("%d 个指标同步完成", len(metrics))
	switch {
	case len(failed) == len(metrics) && len(metrics) > 0:
		state, detail = "failed", "全部失败："+strings.Join(failed, ", ")
	case len(failed) > 0:
		state, detail = "partial", "部分失败："+strings.Join(failed, ", ")
	}
	r.logf("%s", detail)

	// 第一阶段立刻打分：核心指标几秒拉完后首页立即更新到最新交易日，不再等待全市场个股同步。
	r.score(ctx, &state, &detail)

	// 个股日线与市场广度增量：极速核心模式跳过；完整模式 / 定时调度自动增量更新（已更新至当日的标的自动跳过）
	breadthUpdated := false
	if !skipStocks {
		if ctx.Err() == nil && r.hasLocalStocks(ctx) {
			var err error
			if len(r.stocks) > 0 {
				err = r.syncStocks(ctx)
			} else {
				r.logf("未配置个股数据源，跳过个股日线同步，广度只用本地已有数据")
			}
			if err == nil {
				err = r.computeDerived(ctx, true) // 近期日线可能被修正，从本地全量重算
			}
			if err != nil {
				r.logf("✗ 市场广度：%v", err)
				if state == "done" {
					state = "partial"
				}
				detail += "；市场广度失败"
			} else {
				breadthUpdated = true
			}
		} else if len(r.stocks) > 0 {
			r.logf("个股日线尚未回填，跳过市场广度（在数据页点击“回填市场广度”）")
		}
		// 证券名称（每周一次，供组合等页面展示；失败不影响同步结果）
		if ctx.Err() == nil {
			if err := r.refreshNames(ctx, false); err != nil {
				r.logf("✗ 证券名称：%v", err)
			}
		}
	}
	// 自选场外基金净值（极速核心同步模式跳过，避免每次点击同步都拉 2.8 万只基金清单）
	if !skipStocks && len(r.fundNAV) > 0 && ctx.Err() == nil {
		if err := r.syncFunds(ctx); err != nil {
			r.logf("✗ 基金净值：%v", err)
			if state == "done" {
				state = "partial"
			}
			detail += "；基金净值失败"
		}
	}
	if breadthUpdated {
		// 市场广度更新后重算第二阶段打分，补全当日广度维度
		r.score(ctx, &state, &detail)
	}
	if ctx.Err() == nil {
		r.settleSims(ctx) // 新数据到了：撮合模拟账户的待成交委托
		if state != "failed" {
			r.followSimAccounts(ctx, r.now())
		}
	}
	r.finish(id, state, detail)
	if ctx.Err() == nil && state != "failed" {
		r.mu.Lock()
		watcher := r.strategyWatcher
		daily := append([]func(string){}, r.onDailySync...)
		r.mu.Unlock()
		now := r.now()
		if watcher != nil {
			watcher.enqueue(now)
		}
		local := now.In(ds.Shanghai)
		if date := local.Format(time.DateOnly); local.Weekday() != time.Saturday && local.Weekday() != time.Sunday && date == ds.LatestFinalDate(now) {
			for _, fn := range daily {
				fn(date)
			}
		}
	}
}

// score：按生效参数全量重算得分（几百毫秒，幂等）。
func (r *Runner) score(ctx context.Context, state, detail *string) {
	if ctx.Err() != nil {
		return
	}
	r.update(func(s *Status) { s.Current = "score" })
	res, err := Score(ctx, r.store, r.hub, r.mkt, r.now())
	if err != nil {
		r.logf("✗ 打分失败：%v", err)
		if *state == "done" {
			*state = "partial"
		}
		*detail += "；打分失败"
		return
	}
	r.logf("✓ 打分完成：参数 %s，%d 个交易日，最新 %s", res.Version, res.Days, res.Last.Date)
}

func (r *Runner) finish(id int64, state, detail string) {
	finished := r.now()
	_ = r.store.JobFinish(context.Background(), id, state, detail, finished)
	r.update(func(s *Status) { s.State, s.Current, s.FinishedAt = state, "", finished })
}

func (r *Runner) metricFrom(ctx context.Context, metric ds.MetricID, full bool) (time.Time, error) {
	from := r.start
	if !full {
		last, err := r.store.LastDate(ctx, metric)
		if err != nil {
			return time.Time{}, err
		}
		if last != "" {
			t, err := time.Parse("2006-01-02", last)
			if err != nil {
				return time.Time{}, err
			}
			from = t.AddDate(0, 0, -incrementalOverlap)
		}
	}
	return from, nil
}

func (r *Runner) syncOne(ctx context.Context, m ds.Metric, from, to time.Time) error {
	src, pts, err := r.hub.Fetch(ctx, m.ID, from, to)
	needsFallback := err != nil || (len(pts) == 0 && (m.ID == ds.CNHS300PE || m.ID == ds.CNHS300TRClose))
	if needsFallback && ctx.Err() == nil {
		// 中证官网 / 东财 K 线触发 403 或限流冷却时，自动回退腾讯 / 通达信指数备用源
		if fbSrc, fbPts, fbErr := r.fallbackMetric(ctx, m.ID, from, to); fbErr == nil && len(fbPts) > 0 {
			src, pts, err = fbSrc, fbPts, nil
		} else if fbErr != nil && err != nil {
			err = errors.Join(err, fbErr)
		}
	}
	if err != nil {
		return err
	}
	n, err := r.store.UpsertPoints(ctx, m.ID, src, pts, r.now())
	if err != nil {
		return err
	}
	// 若走备用源补齐了收盘价/成交额，同时写入路由首选源条目以便按主源路由读取时也能拿到最新日期
	if route := r.hub.Route(m.ID); len(route) > 0 && route[0] != src && (src == "tencent" || src == "tdx") {
		_, _ = r.store.UpsertPoints(ctx, m.ID, route[0], pts, r.now())
	}
	rangeText := "无新数据"
	if n > 0 {
		rangeText = pts[0].Date + " ~ " + pts[n-1].Date
	}
	r.logf("✓ %s：来自 %s，%d 条（%s）", m.Name, src, n, rangeText)
	return nil
}

// fallbackMetric 为易触发 403/限流的核心指数指标提供腾讯 + 通达信多源自动兜底。
func (r *Runner) fallbackMetric(ctx context.Context, id ds.MetricID, from, to time.Time) (string, []ds.Point, error) {
	now := r.now()
	switch id {
	case ds.CNHS300PE:
		pts, err := r.peFallback(ctx, from, to, now)
		return ds.HS300PEFallbackSource, pts, err
	case ds.CNHS300TRClose:
		pts, err := r.estimateHS300TotalReturn(ctx, from, to)
		return ds.HS300TREstimatedSource, pts, err
	case ds.CNHS300Close:
		src, bars, err := r.indexFallback(ctx, "000300", false, from, to, now)
		if err != nil {
			return "", nil, err
		}
		pts := make([]ds.Point, 0, len(bars))
		for _, b := range bars {
			if b.Close > 0 {
				pts = append(pts, ds.Point{Date: b.Date, Value: b.Close})
			}
		}
		return src, pts, nil
	case ds.CNCSIAllAmount:
		src, bars, err := r.indexFallback(ctx, "000985", true, from, to, now)
		if err != nil {
			return "", nil, err
		}
		pts := make([]ds.Point, 0, len(bars))
		for _, b := range bars {
			if b.Amount > 0 {
				pts = append(pts, ds.Point{Date: b.Date, Value: b.Amount})
			}
		}
		return src, pts, nil
	default:
		return "", nil, errors.New("无备用源")
	}
}

// TestStockSource 直接从指定个股数据源取一只证券的日线（插件管理页的测试调用）。
func (r *Runner) TestStockSource(ctx context.Context, name, code, from string) ([]ds.StockBar, error) {
	for _, s := range append(append([]ds.StockSource{}, r.stocks...), r.funds...) {
		if s.Name() == name {
			return s.Bars(ctx, code, from, "")
		}
	}
	src, err := ds.BuildStock(name, ds.Env{HTTP: &http.Client{Timeout: 60 * time.Second}, Now: r.now})
	if err != nil {
		return nil, fmt.Errorf("个股数据源 %s 未就绪: %w", name, err)
	}
	return src.Bars(ctx, code, from, "")
}
