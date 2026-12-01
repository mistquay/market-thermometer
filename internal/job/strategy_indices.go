package job

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// LoadStrategyIndex keeps the index close history in DuckDB and fills missing ranges on demand.
func (r *Runner) LoadStrategyIndex(ctx context.Context, code, from, to string, refresh bool) ([]ds.IndexDailyBar, error) {
	return r.loadStrategyIndex(ctx, code, from, to, refresh, true)
}

func (r *Runner) loadStrategyIndex(ctx context.Context, code, from, to string, refresh, shareFetch bool) ([]ds.IndexDailyBar, error) {
	def, ok := ds.LookupStrategyIndex(code)
	if !ok {
		return nil, fmt.Errorf("未知指数代码：%s", code)
	}
	now := r.now()
	end, _ := time.Parse(time.DateOnly, ds.LatestFinalDate(now))
	if def.Global != nil {
		end = now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	}
	if to != "" {
		wanted, err := time.Parse(time.DateOnly, to)
		if err != nil {
			return nil, fmt.Errorf("回测结束日期格式应为 YYYY-MM-DD")
		}
		if wanted.Before(end) {
			end = wanted
		}
	}
	for end.Weekday() == time.Saturday || end.Weekday() == time.Sunday {
		end = end.AddDate(0, 0, -1)
	}
	base := "2005-01-01"
	if from != "" {
		if _, err := time.Parse(time.DateOnly, from); err != nil {
			return nil, fmt.Errorf("回测起始日期格式应为 YYYY-MM-DD")
		}
		base = min(base, from)
	}
	read := func() ([]ds.IndexDailyBar, error) {
		rows, _, err := r.store.IndexBars(ctx, code, base, end.Format(time.DateOnly))
		if err != nil || code != "000300" || r.runtime(ctx).hub == nil {
			return rows, err
		}
		return withLegacyHS300Closes(ctx, r.store, r.runtime(ctx).hub.Route(ds.CNHS300Close), rows, base, end.Format(time.DateOnly))
	}
	rows, err := read()
	if err != nil || !refresh {
		return rows, err
	}
	start, _ := time.Parse(time.DateOnly, base)
	if len(rows) == 0 {
		if err := r.fillStrategyIndex(ctx, def, "tail", start, end, now, shareFetch); err != nil {
			return nil, err
		}
		return read()
	}
	missingHead := from != "" && from < rows[0].Date
	last, _ := time.Parse(time.DateOnly, rows[len(rows)-1].Date)
	if !missingHead && !last.Before(end) {
		return rows, nil
	}
	if missingHead {
		first, _ := time.Parse(time.DateOnly, rows[0].Date)
		_ = r.fillStrategyIndex(ctx, def, "head", start, first.AddDate(0, 0, -1), now, shareFetch)
	}
	if last.Before(end) {
		_ = r.fillStrategyIndex(ctx, def, "tail", last.AddDate(0, 0, 1), end, now, shareFetch)
	}
	return read()
}

func withLegacyHS300Closes(ctx context.Context, st *store.Store, route []string, rows []ds.IndexDailyBar, from, to string) ([]ds.IndexDailyBar, error) {
	coverage, err := st.Coverage(ctx)
	if err != nil {
		return nil, err
	}
	legacy, _, err := LoadMetricRange(ctx, st, ds.CNHS300Close, route, coverage, from, to)
	if err != nil {
		return nil, err
	}
	if len(legacy) == 0 {
		return rows, nil
	}
	byDate := make(map[string]ds.IndexDailyBar, len(legacy)+len(rows))
	for _, point := range legacy {
		if point.Value > 0 {
			byDate[point.Date] = ds.IndexDailyBar{Date: point.Date, Close: point.Value}
		}
	}
	for _, bar := range rows {
		byDate[bar.Date] = bar
	}
	merged := make([]ds.IndexDailyBar, 0, len(byDate))
	for _, bar := range byDate {
		merged = append(merged, bar)
	}
	slices.SortFunc(merged, func(a, b ds.IndexDailyBar) int { return strings.Compare(a.Date, b.Date) })
	return merged, nil
}

func (r *Runner) fillStrategyIndex(ctx context.Context, def ds.StrategyIndex, direction string, from, end, now time.Time, shareFetch bool) error {
	if from.After(end) {
		return nil
	}
	retryKey := def.Code + "/" + direction
	key := retryKey + "/" + from.Format(time.DateOnly) + "/" + end.Format(time.DateOnly)
	load := func(parent context.Context) error {
		r.mu.Lock()
		wait := now.Before(r.strategyIndexRetry[retryKey])
		r.mu.Unlock()
		if wait {
			return nil
		}
		fctx, cancel := context.WithTimeout(parent, 8*time.Second)
		defer cancel()
		var source string
		var bars []ds.IndexDailyBar
		var err error
		if def.Global != nil {
			source, bars, err = r.globalIndexFallback(fctx, *def.Global, from, end)
		} else {
			source, bars, err = r.indexFallback(fctx, def.Code, false, from, end, now)
		}
		if err == nil && len(bars) > 0 {
			return r.store.UpsertIndexBars(fctx, def.Code, source, bars, now)
		}
		if parent.Err() != nil {
			return parent.Err()
		}
		r.mu.Lock()
		if r.strategyIndexRetry == nil {
			r.strategyIndexRetry = make(map[string]time.Time)
		}
		r.strategyIndexRetry[retryKey] = now.Add(5 * time.Minute)
		r.mu.Unlock()
		return err
	}
	if !shareFetch {
		return load(ctx)
	}
	result := r.strategyIndexLoads.DoChan(key, func() (any, error) {
		return nil, load(context.WithoutCancel(ctx))
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case res := <-result:
		return res.Err
	}
}

func (r *Runner) fetchGlobalStrategyIndex(ctx context.Context, def ds.GlobalMarketDef, from, to time.Time) (string, []ds.IndexDailyBar, error) {
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	if cfg, _, _, ok, err := r.store.LoadAppConfig(ctx); err == nil && ok && cfg.HTTPProxy != "" {
		if proxy, err := url.Parse(cfg.HTTPProxy); err == nil {
			transport.Proxy = http.ProxyURL(proxy)
		}
	}
	return ds.FetchGlobalIndex(ctx, &http.Client{Transport: transport, Timeout: 8 * time.Second}, def, from, to)
}

func (r *Runner) applyStrategyBenchmark(ctx context.Context, points []backtest.CustomSeriesPoint, spec backtest.CustomSpec, refresh bool) error {
	if spec.Benchmark == "" || len(points) == 0 {
		return nil
	}
	if spec.Target.Kind == "index" && spec.Benchmark == spec.Target.Code {
		for i := range points {
			points[i].BenchmarkClose = points[i].Close
		}
		return nil
	}
	from, to := max(spec.From, points[0].Date), points[len(points)-1].Date
	if spec.To != "" {
		to = min(to, spec.To)
	}
	if to < from {
		return nil
	}
	bars, err := r.LoadStrategyIndex(ctx, spec.Benchmark, from, to, refresh)
	if err != nil {
		return fmt.Errorf("读取回测基准 %s：%w", spec.Benchmark, err)
	}
	if len(bars) < 2 || bars[0].Date > from || bars[len(bars)-1].Date < from {
		return fmt.Errorf("基准 %s 缺少回测区间内可用的日线，请同步后重试或缩短区间", spec.Benchmark)
	}
	var price float64
	for i, p := range points {
		for len(bars) > 0 && bars[0].Date <= p.Date {
			price, bars = bars[0].Close, bars[1:]
		}
		points[i].BenchmarkClose = price
	}
	return nil
}
