package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
)

// V8 首页“今日”（方案第 7 节）：
//   - GET /api/home/market        市场一行带：6 个指数、沪深成交额（较上一交易日同时）、涨平跌家数、涨停跌停与炸板
//   - GET /api/market/industry-heat 行业热力（通达信行业 × 成分股成交额与涨跌）
//   - GET /api/home/my-day        我的今天（自选与持仓里今天有情况的股票，每只一行写清原因）
//   - GET /api/home/watchworthy   值得关注（自选之外、按同类信号历史战绩排序的候选）
//   - SSE home：指数报价（交易时段 3 秒）+ 每轮全市场扫描后的家数与成交额；myday：我的股票的报价（3 秒）与“原因有变化”通知。
// 数据不全时一律返回 sufficient=false 与白话原因，不用 0 冒充。

type homeState struct {
	market   *job.HomeMarket
	loopOnce sync.Once
	myday    mydayCache
	prevAmt  prevAmountCache
	brief    todayBriefSchedule
	// quotes 批量取腾讯报价；为 nil 时用 s.intraday（测试注入假实现，不联网）。
	quotes func(ctx context.Context, items []keyedQuote, now time.Time) (map[string]LiveQuote, error)
}

func (s *Server) fetchKeyed(ctx context.Context, items []keyedQuote, now time.Time) (map[string]LiveQuote, error) {
	if s.home.quotes != nil {
		return s.home.quotes(ctx, items, now)
	}
	if s.quoteEngine != nil {
		return s.engineKeyed(ctx, items, now)
	}
	return s.intraday.fetchTencentKeyed(ctx, items, now)
}

// initHome 把全市场扫描接到推送上（每轮扫描完向 home 主题推一次家数与成交额）。
func (s *Server) initHome() {
	s.home.market.OnSnapshot(func(snap *job.HomeMarketSnapshot) {
		if s.liveQuotes.HasSubscribers("home") {
			s.liveQuotes.Publish("home", job.LiveEvent{Type: "home_breadth", Data: s.homeBreadthView(snap)})
		}
		s.home.myday.invalidateQuotes()
	})
}

// RunHome 在启用定时任务时由 serve 启动：全市场扫描与首页推送循环随服务常驻。
func (s *Server) RunHome(ctx context.Context) {
	s.home.loopOnce.Do(func() { s.goBackground(s.homeLoop) })
	s.home.market.Run(ctx)
}

// startHome 懒启动扫描与推送（未启用定时任务时由首页的第一次请求或订阅触发）。
func (s *Server) startHome() {
	s.home.market.Start(s.goBackground)
	s.home.loopOnce.Do(func() { s.goBackground(s.homeLoop) })
}

// homeLoop 每 3 秒检查一次：有人订阅 home 时推指数报价，有人订阅 myday 时推我的股票报价；
// 非交易时段指数与报价每分钟最多刷新一次（盘前、盘后数字不会变）。
func (s *Server) homeLoop(ctx context.Context) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	var lastIdx, lastMine time.Time
	var lastSig string
	var lastSigAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := s.now()
		live := isCNTradingSession(now)
		every := time.Minute
		if live {
			every = 3 * time.Second
		}
		if s.liveQuotes.HasSubscribers("home") && now.Sub(lastIdx) >= every {
			lastIdx = now
			indices, at, errText := s.indexQuotes(ctx, every-time.Second)
			s.liveQuotes.Publish("home", job.LiveEvent{Type: "home_indices", Data: map[string]any{
				"indices": indices, "asOf": rfc3339OrEmpty(at), "error": errText,
			}})
		}
		// v4 P8：今日一句话按时段在后台预生成（配置了模型才调；每个时段点最多排队一次），用户打开首页时直接读缓存。
		s.pregenTodayBrief(now)
		if !s.liveQuotes.HasSubscribers("myday") {
			continue
		}
		if now.Sub(lastMine) >= every {
			lastMine = now
			if rows := s.mydayQuotes(ctx); rows != nil {
				s.liveQuotes.Publish("myday", job.LiveEvent{Type: "myday_quotes", Data: map[string]any{"items": rows, "asOf": now.Format(time.RFC3339)}})
			}
		}
		// 原因（异动、资讯、告警）有变化时通知前端重新取“我的今天”：盘中 20 秒查一次，盘外 2 分钟。
		sigEvery := 2 * time.Minute
		if live {
			sigEvery = 20 * time.Second
		}
		if now.Sub(lastSigAt) >= sigEvery {
			lastSigAt = now
			sig := s.mydaySignature(ctx)
			if lastSig != "" && sig != lastSig {
				s.home.myday.invalidate()
				s.liveQuotes.Publish("myday", job.LiveEvent{Type: "myday_changed", Data: map[string]any{"at": now.Format(time.RFC3339)}})
			}
			lastSig = sig
		}
	}
}

func rfc3339OrEmpty(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(ds.Shanghai).Format(time.RFC3339)
}

// homeBreadthView 是一轮全市场扫描的对外视图（家数、涨跌停、成交额与较上一交易日同时）。
func (s *Server) homeBreadthView(snap *job.HomeMarketSnapshot) map[string]any {
	b := snap.Breadth
	amount := map[string]any{"today": b.AmountSH + b.AmountSZ, "sh": b.AmountSH, "sz": b.AmountSZ, "bj": b.AmountBJ, "comparable": false}
	if same, total, day, ok := s.home.market.AmountCompare(snap.AsOf); day != "" {
		amount["prevDay"] = day
		amount["prevTotal"] = total
		if ok && same > 0 {
			amount["prevSame"] = same
			amount["comparable"] = true
		}
	} else if total, prevDay := s.prevDayAmount(snap.Day); total > 0 {
		// v4 P8：还没有上一交易日的分钟成交曲线（部署后第一天）时，用本地日线的上一交易日全天成交额兜底：
		// 盘中写“上一交易日全天 X”，收盘后再比“较上一交易日全天”；不拿半天的成交和全天比放量缩量。
		amount["prevDay"] = prevDay
		amount["prevTotal"] = total
		amount["prevSource"] = "daily"
	}
	if scanFinal(snap) {
		amount["final"] = true // 这一轮扫描在收盘之后：今天的成交额已是全天
	}
	return map[string]any{
		"breadth": b, "amount": amount, "asOf": rfc3339OrEmpty(snap.AsOf), "day": snap.Day, "pages": snap.Pages,
	}
}

// homeMarket GET /api/home/market
func (s *Server) homeMarket(w http.ResponseWriter, r *http.Request) {
	s.startHome()
	ctx := r.Context()
	now := s.now()
	local := now.In(ds.Shanghai)
	tradingDay := true
	if wd := local.Weekday(); wd == time.Saturday || wd == time.Sunday {
		tradingDay = false
	} else if open, err := s.store.IsTradingDay(ctx, local.Format(time.DateOnly)); err == nil {
		tradingDay = open
	}
	maxAge := time.Minute
	if isCNTradingSession(now) {
		maxAge = 3 * time.Second
	}
	indices, idxAt, idxErr := s.indexQuotes(ctx, maxAge)
	payload := map[string]any{
		"phase":   marketPhase(now, tradingDay),
		"indices": indices, "indicesAsOf": rfc3339OrEmpty(idxAt), "indicesError": idxErr,
	}
	st := s.home.market.Status()
	payload["scanning"] = st.Scanning
	if st.Snapshot == nil {
		s.home.market.Kick()
		payload["sufficient"] = false
		reason := "正在扫描全市场行情（约 1 分钟），扫完就显示涨跌家数和成交额"
		if st.NoTrades {
			reason = "今天还没有成交，集合竞价撮合（9:25）后显示涨跌家数和成交额"
		}
		if st.LastError != "" {
			reason = "全市场行情暂时取不到（通达信排序行情），稍后自动重试"
		}
		payload["reason"] = reason
		if st.LastError != "" {
			payload["detail"] = st.LastError
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}
	for k, v := range s.homeBreadthView(st.Snapshot) {
		payload[k] = v
	}
	payload["sufficient"] = true
	if st.NoTrades {
		payload["note"] = "今天还没开盘，下面是上一交易日收盘的数据"
	}
	if st.LastError != "" {
		payload["stale"] = true
		payload["staleReason"] = "最近一轮扫描失败，显示的是上一轮的数据"
		payload["detail"] = st.LastError
	}
	writeJSON(w, http.StatusOK, payload)
}

// scanFinal 报告这一轮扫描是否在收盘之后（今天的成交额已是全天）。
func scanFinal(snap *job.HomeMarketSnapshot) bool {
	local := snap.AsOf.In(ds.Shanghai)
	return local.Format(time.DateOnly) == snap.Day && local.Hour()*60+local.Minute() >= 15*60
}

// prevAmountCache 缓存“上一交易日全天成交额”（本地日线兜底），每个扫描日查一次库；查不到时 10 分钟后再试。
type prevAmountCache struct {
	mu      sync.Mutex
	day     string // 扫描日
	at      time.Time
	total   float64
	prevDay string
}

// prevDayAmount 返回扫描日（YYYY-MM-DD）之前最近一个交易日的沪深 A 股全天成交额与日期（本地 stock_daily_ext）。
func (s *Server) prevDayAmount(scanDay string) (float64, string) {
	before, err := strconv.Atoi(strings.ReplaceAll(scanDay, "-", ""))
	if err != nil || before <= 0 {
		return 0, ""
	}
	c := &s.home.prevAmt
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.day == scanDay && (c.total > 0 || s.now().Sub(c.at) < 10*time.Minute) {
		return c.total, c.prevDay
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c.day, c.at, c.total, c.prevDay = scanDay, s.now(), 0, ""
	// 周末、节假日扫到的是最近一个交易日的收盘：扫描日不是交易日时“上一交易日”就是数据本身那天，不给对比。
	if t, err := time.ParseInLocation(time.DateOnly, scanDay, ds.Shanghai); err != nil || t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return 0, ""
	}
	if open, err := s.store.IsTradingDay(ctx, scanDay); err == nil && !open {
		return 0, ""
	}
	total, day, err := s.store.PrevDayStockAmount(ctx, before)
	if err == nil && total > 0 && day > 0 {
		c.total, c.prevDay = total, formatDayInt(day)
	}
	return c.total, c.prevDay
}
