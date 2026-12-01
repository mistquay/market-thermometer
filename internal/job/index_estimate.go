package job

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

// estimateHS300TotalReturn 用最近具有同日价格指数的真实全收益值作为基准。
func (r *Runner) estimateHS300TotalReturn(ctx context.Context, from, to time.Time) ([]ds.Point, error) {
	end := min(to.Format(time.DateOnly), ds.LatestFinalDate(r.now()))
	real, err := r.store.Series(ctx, ds.CNHS300TRClose, "csindex", "", end)
	if err != nil {
		return nil, err
	}
	if len(real) == 0 {
		return nil, fmt.Errorf("全收益指数缺少中证历史基准")
	}
	sources := []string{"tdx", "tencent", "eastmoney", "csindex"}
	for _, name := range slices.Backward(r.runtime(ctx).hub.Route(ds.CNHS300Close)) {
		sources = append(sources, name)
	}
	closes := map[string]float64{}
	for _, src := range sources {
		pts, err := r.store.Series(ctx, ds.CNHS300Close, src, "", end)
		if err != nil {
			return nil, err
		}
		for _, pt := range pts {
			if pt.Value > 0 {
				closes[pt.Date] = pt.Value
			}
		}
	}
	var baseDate string
	var ratio float64
	for _, pt := range slices.Backward(real) {
		if closes[pt.Date] > 0 && pt.Value > 0 {
			baseDate, ratio = pt.Date, pt.Value/closes[pt.Date]
			break
		}
	}
	if baseDate == "" {
		return nil, fmt.Errorf("全收益历史与价格指数缺少同日基准")
	}
	latestReal := real[len(real)-1].Date
	first := from.Format(time.DateOnly)
	var out []ds.Point
	for date, close := range closes {
		if date > latestReal && date >= first {
			out = append(out, ds.Point{Date: date, Value: close * ratio})
		}
	}
	slices.SortFunc(out, func(a, b ds.Point) int { return strings.Compare(a.Date, b.Date) })
	return out, nil
}
