package job

// 按需投研深度信源（P10-A3）：本地筹码 CYQ + 研报 / 一致预期、互动问答、龙虎榜、巨潮公告摘要、宏观利率快照。
// 模式：按需拉取 + 有界 TTL 内存缓存（失败短负缓存）+ singleflight（共享抓取脱离请求上下文，调用方取消不影响
// 其他等待者，也不把取消结果写入缓存）+ 每个子源独立超时与容错（某源失败只把该部分标为 available:false）。

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/cninfo"
	"market-thermometer/internal/datasource/research"
	"market-thermometer/internal/indicator"
	"market-thermometer/internal/store"
)

// ResearchSources 是联网信源集合（research.Client + cninfo.Client 的组合，测试可替换）。
type ResearchSources interface {
	Reports(ctx context.Context, code string, limit int) (research.ReportsResult, error)
	QA(ctx context.Context, code string, limit int) (research.QAResult, error)
	StockLHB(ctx context.Context, code string, days int) ([]research.LHBRecord, error)
	MarketLHBOn(ctx context.Context, date string) (research.MarketLHB, error)
	SocialFinancing(ctx context.Context) (research.SocialFinancing, error)
	PMI(ctx context.Context) (research.PMI, error)
	LPR(ctx context.Context, n int) ([]research.LPRPoint, error)
	TreasuryCurve(ctx context.Context) (research.YieldCurve, error)
	Announcements(ctx context.Context, code string, n int) ([]cninfo.Announcement, error)
}

// LiveResearchSources 组合生产信源。
type LiveResearchSources struct {
	*research.Client
	Cninfo *cninfo.Client
}

func (l LiveResearchSources) Announcements(ctx context.Context, code string, n int) ([]cninfo.Announcement, error) {
	return l.Cninfo.Announcements(ctx, code, n)
}

// 研究面板可请求的部分（白名单）。
const (
	PartCYQ           = "cyq"
	PartReports       = "reports"
	PartQA            = "qa"
	PartLHB           = "lhb"
	PartAnnouncements = "announcements"
)

// ResearchParts 是全部合法部分，按展示顺序。
var ResearchParts = []string{PartCYQ, PartReports, PartQA, PartLHB, PartAnnouncements}

// ParseResearchParts 校验 parts 参数；空串默认只返回本地 CYQ（零外部请求）。
func ParseResearchParts(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return []string{PartCYQ}, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		ok := false
		for _, allowed := range ResearchParts {
			if p == allowed {
				ok = true
			}
		}
		if !ok {
			return nil, fmt.Errorf("未知 part：%s", p)
		}
		seen[p] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return []string{PartCYQ}, nil
	}
	return out, nil
}

// PartResult 是某一部分的结果；Available=false 时 Error 给出原因，不影响其他部分。
type PartResult struct {
	Available bool      `json:"available"`
	Cached    bool      `json:"cached,omitempty"`
	Error     string    `json:"error,omitempty"`
	FetchedAt time.Time `json:"fetchedAt,omitempty"`
	Data      any       `json:"data,omitempty"`
}

type cacheEntry struct {
	data    any
	err     string
	at      time.Time
	expires time.Time
}

// ResearchData 是研究面板与宏观接口的后端服务。
type ResearchData struct {
	st      *store.Store
	src     ResearchSources
	now     func() time.Time
	partTTL time.Duration // 单个部分最长等待
	fetchTO time.Duration // 共享抓取自身超时
	maxKeys int

	group singleflight.Group
	mu    sync.Mutex
	cache map[string]cacheEntry
	order []string
}

func NewResearchData(st *store.Store, src ResearchSources) *ResearchData {
	return &ResearchData{st: st, src: src, now: time.Now, partTTL: 8 * time.Second, fetchTO: 30 * time.Second, maxKeys: 256, cache: map[string]cacheEntry{}}
}

const negativeTTL = 60 * time.Second

// cached 返回缓存命中，否则用 singleflight 发起一次共享抓取（脱离调用方上下文、自带超时）。
// 调用方最多等待 partTTL；超时后抓取仍在后台完成并写入缓存，供下次直接命中。
func (r *ResearchData) cached(ctx context.Context, key string, ttl time.Duration, fetch func(context.Context) (any, error)) PartResult {
	now := r.now()
	r.mu.Lock()
	if e, ok := r.cache[key]; ok && now.Before(e.expires) {
		r.mu.Unlock()
		if e.err != "" {
			return PartResult{Error: e.err, Cached: true, FetchedAt: e.at}
		}
		return PartResult{Available: true, Cached: true, FetchedAt: e.at, Data: e.data}
	}
	r.mu.Unlock()
	ch := r.group.DoChan(key, func() (any, error) {
		fctx, cancel := context.WithTimeout(context.Background(), r.fetchTO)
		defer cancel()
		data, err := fetch(fctx)
		at := r.now()
		e := cacheEntry{data: data, at: at, expires: at.Add(ttl)}
		if err != nil {
			e = cacheEntry{err: err.Error(), at: at, expires: at.Add(negativeTTL)}
		}
		r.store(key, e)
		return e, nil
	})
	wait, cancel := context.WithTimeout(ctx, r.partTTL)
	defer cancel()
	select {
	case res := <-ch:
		e := res.Val.(cacheEntry)
		if e.err != "" {
			return PartResult{Error: e.err, FetchedAt: e.at}
		}
		return PartResult{Available: true, FetchedAt: e.at, Data: e.data}
	case <-wait.Done():
		if ctx.Err() != nil {
			return PartResult{Error: "请求已取消"}
		}
		return PartResult{Error: "数据源响应较慢，已在后台继续拉取，请稍后刷新"}
	}
}

func (r *ResearchData) store(key string, e cacheEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.cache[key]; !ok {
		r.order = append(r.order, key)
	}
	r.cache[key] = e
	for len(r.order) > r.maxKeys { // 按插入顺序淘汰最旧条目
		old := r.order[0]
		r.order = r.order[1:]
		delete(r.cache, old)
	}
}

// StockExt 返回个股研究扩展：parts 并发获取，各自独立超时与容错。
func (r *ResearchData) StockExt(ctx context.Context, code string, parts []string) map[string]PartResult {
	out := make(map[string]PartResult, len(parts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, part := range parts {
		wg.Add(1)
		go func(part string) {
			defer wg.Done()
			res := r.stockPart(ctx, code, part)
			mu.Lock()
			out[part] = res
			mu.Unlock()
		}(part)
	}
	wg.Wait()
	return out
}

func (r *ResearchData) stockPart(ctx context.Context, code, part string) PartResult {
	switch part {
	case PartCYQ:
		res, err := r.CYQ(ctx, code)
		if err != nil {
			return PartResult{Error: err.Error()}
		}
		return PartResult{Available: true, FetchedAt: r.now(), Data: res}
	case PartReports:
		return r.cached(ctx, "reports:"+code, 6*time.Hour, func(c context.Context) (any, error) { return r.src.Reports(c, code, 20) })
	case PartQA:
		return r.cached(ctx, "qa:"+code, 30*time.Minute, func(c context.Context) (any, error) { return r.src.QA(c, code, 10) })
	case PartLHB:
		return r.cached(ctx, "lhb:"+code, 2*time.Hour, func(c context.Context) (any, error) {
			items, err := r.src.StockLHB(c, code, 90)
			if err != nil {
				return nil, err
			}
			return map[string]any{"days": 90, "items": items}, nil
		})
	case PartAnnouncements:
		return r.cached(ctx, "ann:"+code, 30*time.Minute, func(c context.Context) (any, error) { return r.src.Announcements(c, code, 10) })
	}
	return PartResult{Error: "未知 part"}
}

// CYQResponse 是本地筹码分布结果与输入说明。
type CYQResponse struct {
	indicator.CYQResult
	Window   int    `json:"window"`
	Turnover string `json:"turnoverSource"`
	Note     string `json:"note"`
}

const cyqWindow = 250

// CYQ 基于本地 stock_bar（前复权）+ stock_daily_ext（高低价、成交量、流通市值）纯本地计算筹码分布。
// 换手率 = 成交量 ÷ 流通股本，流通股本 = 流通市值 ÷ 当日不复权收盘；缺流通市值的日子沿用最近一次股本，
// 整段都缺（如场内基金）则不可用，不臆造换手。
func (r *ResearchData) CYQ(ctx context.Context, code string) (CYQResponse, error) {
	if ds.KindOf(code) != ds.KindStock {
		return CYQResponse{}, errors.New("筹码分布仅支持沪深 A 股个股")
	}
	bars, err := r.st.StockBars(ctx, code, "")
	if err != nil {
		return CYQResponse{}, err
	}
	var closes, mults []float64
	var dates []string
	for _, b := range bars {
		if b.Close > 0 && !math.IsNaN(b.Close) {
			dates, closes, mults = append(dates, b.Date), append(closes, b.Close), append(mults, b.Mult)
		}
	}
	if len(dates) < 20 {
		return CYQResponse{}, errors.New("本地日线不足 20 根，无法计算筹码分布")
	}
	adj := frontAdjustedSeries(closes, mults)
	exts, err := r.st.StockExt(ctx, code)
	if err != nil {
		return CYQResponse{}, err
	}
	extBy := make(map[string]ds.StockExt, len(exts))
	for _, e := range exts {
		extBy[e.Date] = e
	}
	start := max(0, len(dates)-cyqWindow)
	// 先找窗口内首个可用流通股本，用于回填窗口起点之前缺失的日子
	floatShares := 0.0
	for i := start; i < len(dates) && floatShares == 0; i++ {
		if e, ok := extBy[dates[i]]; ok && e.FloatMV != nil && *e.FloatMV > 0 {
			floatShares = *e.FloatMV / closes[i]
		}
	}
	if floatShares == 0 {
		for i := start - 1; i >= 0 && floatShares == 0; i-- {
			if e, ok := extBy[dates[i]]; ok && e.FloatMV != nil && *e.FloatMV > 0 {
				floatShares = *e.FloatMV / closes[i]
			}
		}
	}
	if floatShares <= 0 {
		return CYQResponse{}, errors.New("本地缺少流通市值，无法估算换手率（场内基金或数据不足）")
	}
	in := make([]indicator.CYQBar, 0, len(dates)-start)
	for i := start; i < len(dates); i++ {
		e, ok := extBy[dates[i]]
		if !ok || e.Volume <= 0 {
			continue // 无成交（停牌）或缺扩展字段的日子不参与换手衰减
		}
		if e.FloatMV != nil && *e.FloatMV > 0 {
			floatShares = *e.FloatMV / closes[i]
		}
		hi, lo := adjustedStockRange(e, closes[i], adj[i])
		in = append(in, indicator.CYQBar{Date: dates[i], High: hi, Low: lo, Close: adj[i], TurnoverPct: e.Volume / floatShares * 100})
	}
	if len(in) < 20 {
		return CYQResponse{}, errors.New("窗口内有成交量的日线不足 20 根，无法计算筹码分布")
	}
	res, err := indicator.CYQ(in, indicator.CYQOptions{Buckets: 60})
	if err != nil {
		return CYQResponse{}, err
	}
	return CYQResponse{CYQResult: res, Window: cyqWindow, Turnover: "成交量 ÷ 流通股本（流通市值 ÷ 收盘价，缺失沿用最近值）",
		Note: "本地推演（三角分布 + 换手衰减，前复权价），不是实测持仓；看形态与相对变化"}, nil
}

// Macro 返回宏观利率快照（社融 / PMI / LPR / 中债国债曲线），各子项独立缓存与容错。
func (r *ResearchData) Macro(ctx context.Context) map[string]PartResult {
	jobs := map[string]func(context.Context) (any, error){
		"socialFinancing": func(c context.Context) (any, error) { return r.src.SocialFinancing(c) },
		"pmi":             func(c context.Context) (any, error) { return r.src.PMI(c) },
		"lpr":             func(c context.Context) (any, error) { return r.src.LPR(c, 6) },
		"treasuryCurve":   func(c context.Context) (any, error) { return r.src.TreasuryCurve(c) },
	}
	out := make(map[string]PartResult, len(jobs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, fetch := range jobs {
		wg.Add(1)
		go func(name string, fetch func(context.Context) (any, error)) {
			defer wg.Done()
			res := r.cached(ctx, "macro:"+name, 12*time.Hour, fetch)
			mu.Lock()
			out[name] = res
			mu.Unlock()
		}(name, fetch)
	}
	wg.Wait()
	return out
}

// DragonTiger 返回 date（空为最新已定稿日）全市场龙虎榜；当日为空时回退一个交易日。
func (r *ResearchData) DragonTiger(ctx context.Context, date string) PartResult {
	if date == "" {
		date = ds.LatestFinalDate(r.now())
	}
	res := r.cached(ctx, "lhbmkt:"+date, 2*time.Hour, func(c context.Context) (any, error) { return r.src.MarketLHBOn(c, date) })
	if m, ok := res.Data.(research.MarketLHB); ok && res.Available && m.Total == 0 {
		if prev, err := r.st.PrevTradingDay(ctx, date); err == nil {
			back := r.cached(ctx, "lhbmkt:"+prev, 2*time.Hour, func(c context.Context) (any, error) { return r.src.MarketLHBOn(c, prev) })
			if back.Available {
				return back
			}
		}
	}
	return res
}
