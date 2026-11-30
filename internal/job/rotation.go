package job

import (
	"context"
	"fmt"
	"slices"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/portfolio"
	"market-thermometer/internal/store"
)

// RunRotationBacktest 读取本地复权日线，缺少历史时按需通过已配置的数据源加载。
func (r *Runner) RunRotationBacktest(ctx context.Context, spec backtest.RotationSpec, refresh bool) (backtest.RotationResult, error) {
	if err := backtest.ValidateRotationSpec(&spec); err != nil {
		return backtest.RotationResult{}, err
	}
	codes := slices.Clone(spec.Universe)
	if spec.SafeAsset != "" {
		codes = append(codes, spec.SafeAsset)
	}
	end := ds.LatestFinalDate(r.now())
	universe := make(map[string][]backtest.CustomSeriesPoint, len(codes))
	for _, code := range codes {
		var err error
		if slices.ContainsFunc(ds.MajorIndices, func(m ds.MajorIndexDef) bool { return m.Code == code }) {
			var bars []ds.IndexDailyBar
			bars, _, err = r.store.IndexBars(ctx, code, "2005-01-01", end)
			if err == nil && refresh && len(bars) == 0 {
				fctx, cancel := context.WithTimeout(ctx, 8*time.Second)
				source, fetched, fetchErr := r.indexFallback(fctx, code, false, time.Date(2005, 1, 1, 0, 0, 0, 0, ds.Shanghai), r.now(), r.now())
				cancel()
				if fetchErr == nil {
					bars = fetched
					err = r.store.UpsertIndexBars(ctx, code, source, bars, r.now())
				}
			}
			for _, b := range bars {
				universe[code] = append(universe[code], backtest.CustomSeriesPoint{Date: b.Date, Close: b.Close})
			}
		} else if ds.KindOf(code) == ds.KindFund {
			var bars []ds.StockBar
			bars, err = r.store.StockBars(ctx, code, "")
			if err == nil && refresh && len(bars) == 0 && r.HasStockSource() {
				fctx, cancel := context.WithTimeout(ctx, 6*time.Second)
				_, _ = r.FetchStockRange(fctx, code, store.SecFund, "2010-01-01", end)
				cancel()
				bars, err = r.store.StockBars(ctx, code, "")
			}
			dates, close, mult := make([]string, len(bars)), make([]float64, len(bars)), make([]float64, len(bars))
			for i, b := range bars {
				dates[i], close[i], mult[i] = b.Date, b.Close, b.Mult
			}
			adjusted := portfolio.HFQ(dates, close, mult)
			for _, date := range dates {
				if date <= end {
					universe[code] = append(universe[code], backtest.CustomSeriesPoint{Date: date, Close: adjusted[date]})
				}
			}
		} else {
			return backtest.RotationResult{}, fmt.Errorf("轮动标的 %s 须为场内 ETF 或支持的宽基指数", code)
		}
		if err != nil {
			return backtest.RotationResult{}, err
		}
		if len(universe[code]) == 0 {
			return backtest.RotationResult{}, fmt.Errorf("%s 缺少日线，请先同步该标的", code)
		}
	}
	result := backtest.RunRotation(spec, universe)
	if len(result.Dates) < 2 {
		return result, fmt.Errorf("回测区间内有效行情不足两日")
	}
	return result, nil
}
