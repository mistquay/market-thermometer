package job

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/market"
	"market-thermometer/internal/store"
	"market-thermometer/internal/strategy"
)

// ScoreResult 是一次重算的摘要。
type ScoreResult struct {
	Version string
	Days    int
	Last    engine.Day
	Sources map[market.Role]string
	Events  int
	State   engine.State
}

// LoadDays 读取该市场各角色的原始数据，按参数 p 计算全部交易日得分（只读，不写库）。
func LoadDays(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, p engine.Params) ([]engine.Day, map[market.Role]string, error) {
	res, sources, err := Run(ctx, st, hub, mkt, p)
	return res.Days, sources, err
}

// Run 读取该市场各角色的原始数据，用当前策略插件计算得分、状态与事件（只读，不写库）。
func Run(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, p engine.Params) (strategy.Result, map[market.Role]string, error) {
	strat, err := strategy.Get(strategy.Default)
	if err != nil {
		return strategy.Result{}, nil, err
	}
	cov, err := st.Coverage(ctx)
	if err != nil {
		return strategy.Result{}, nil, err
	}
	sources := map[market.Role]string{}
	raw := map[market.Role][]ds.Point{}
	hub = hub.Snapshot()
	for role, metric := range mkt.Roles {
		var route []string
		if hub != nil {
			route = hub.Route(metric)
		}
		pts, src, err := loadMetricSeries(ctx, st, metric, route, cov)
		if err != nil {
			return strategy.Result{}, nil, err
		}
		if len(pts) == 0 {
			if role == market.RoleClose {
				return strategy.Result{}, nil, fmt.Errorf("尚未同步核心指数历史收盘价，请先在「数据同步」页执行同步")
			}
			continue // 缺维度由引擎按降级处理
		}
		raw[role] = pts
		sources[role] = src
	}
	if _, ok := raw[market.RoleBreadth]; !ok {
		p.Weights[2] = 0 // 完全没有广度数据（未配置个股数据源）：视为不启用，而不是每天都降级
	}
	inputs := engine.Align(raw, p.MaxFillDays)
	if mkt.Roles[market.RolePE] == ds.CNHS300PE {
		fallback, err := readHS300PEFallback(ctx, st, inputs.Dates)
		if err != nil {
			return strategy.Result{}, nil, err
		}
		estimates := hs300PEEstimates(raw[market.RolePE], fallback, inputs.Dates)
		if len(fallback) > 0 {
			inputs.PEDegraded = make([]bool, len(inputs.Dates))
			latest := len(inputs.Dates) - 1
			official := raw[market.RolePE]
			lastFallback := fallback[len(fallback)-1]
			if lastFallback.Date == inputs.Dates[latest] && (len(official) == 0 || official[len(official)-1].Date < lastFallback.Date) {
				inputs.PEDegraded[latest] = true
			}
			for i, date := range inputs.Dates {
				if estimate, ok := estimates[date]; ok {
					inputs.Series[market.RolePE][i] = estimate
					inputs.PEDegraded[i] = true
					if i+1 < len(inputs.Dates) {
						inputs.PEDegraded[i+1] = true // 估值模型使用 T-1 PE。
					}
				}
			}
		}
	}
	return strat.Run(inputs, p), sources, nil
}

// loadMetricSeries 合并已落盘的全部来源，并返回最高优先级的实际来源。
func loadMetricSeries(ctx context.Context, st *store.Store, metric ds.MetricID, route []string, cov []store.Coverage) ([]ds.Point, string, error) {
	return LoadMetricRange(ctx, st, metric, route, cov, "", "")
}

// LoadMetricRange 读取指定日期范围内按来源优先级合并的本地日线。
func LoadMetricRange(ctx context.Context, st *store.Store, metric ds.MetricID, route []string, cov []store.Coverage, from, to string) ([]ds.Point, string, error) {
	available := make(map[string]bool)
	for _, c := range cov {
		if metric == ds.CNHS300PE && c.Source == ds.HS300PEFallbackSource {
			continue
		}
		if c.Metric == metric && (from == "" || c.Last >= from) && (to == "" || c.First <= to) {
			available[c.Source] = true
		}
	}
	var order []string
	for _, priorities := range [][]string{route, {"csindex", "eastmoney", "tencent", "tdx", ds.HS300PEFallbackSource, ds.HS300TREstimatedSource}} {
		for _, source := range priorities {
			if available[source] {
				order = append(order, source)
				delete(available, source)
			}
		}
	}
	var remaining []string
	for source := range available {
		remaining = append(remaining, source)
	}
	slices.Sort(remaining)
	order = append(order, remaining...)
	if len(order) == 0 {
		return nil, "", nil
	}
	if len(order) == 1 {
		pts, err := st.Series(ctx, metric, order[0], from, to)
		return pts, order[0], err
	}

	byDate := make(map[string]float64)
	var primary string
	for _, source := range slices.Backward(order) {
		pts, err := st.Series(ctx, metric, source, from, to)
		if err != nil {
			return nil, "", err
		}
		if len(pts) > 0 {
			primary = source
		}
		for _, pt := range pts {
			byDate[pt.Date] = pt.Value
		}
	}
	merged := make([]ds.Point, 0, len(byDate))
	for date, value := range byDate {
		merged = append(merged, ds.Point{Date: date, Value: value})
	}
	slices.SortFunc(merged, func(a, b ds.Point) int { return strings.Compare(a.Date, b.Date) })
	return merged, primary, nil
}

var scoreMu sync.Mutex

// Score 按生效参数重算该市场全部得分、状态机与事件并写库（全量重算，幂等）。
func Score(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, now time.Time) (*ScoreResult, error) {
	scoreMu.Lock()
	defer scoreMu.Unlock()
	p, err := st.ActiveParams(ctx, now)
	if err != nil {
		return nil, err
	}
	out, sources, err := Run(ctx, st, hub, mkt, p)
	if err != nil {
		return nil, err
	}
	days, states, events := out.Days, out.States, out.Events
	res := &ScoreResult{Version: p.Version(), Sources: sources}
	if err := st.ReplaceScoreBundle(ctx, mkt.ID, res.Version, days, states, events); err != nil {
		return nil, err
	}
	res.Days, res.Events = len(days), len(events)
	if n := len(days); n > 0 {
		res.Last, res.State = days[n-1], states[n-1]
	}
	return res, nil
}
