package job

import (
	"context"
	"math"
	"slices"
	"sort"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

const peEstimateTradingDays = 5

// hs300PEEstimates 用同日重叠样本的中位比值统一口径，只填中证历史末尾。
func hs300PEEstimates(official, fallback []ds.Point, dates []string) map[string]float64 {
	if len(official) == 0 || len(fallback) == 0 || len(dates) == 0 {
		return nil
	}
	byDate := make(map[string]float64, len(official))
	for _, point := range official {
		if point.Value > 0 && !math.IsInf(point.Value, 0) {
			byDate[point.Date] = point.Value
		}
	}
	last := official[len(official)-1].Date
	start := sort.Search(len(dates), func(i int) bool { return dates[i] > last })
	if start == len(dates) {
		return nil
	}
	lastTime, err := time.Parse(time.DateOnly, last)
	if err != nil {
		return nil
	}
	from := lastTime.AddDate(0, 0, -60).Format(time.DateOnly)
	var ratios []float64
	raw := make(map[string]float64, len(fallback))
	for _, point := range slices.Backward(fallback) {
		if !(point.Value > 0) || math.IsInf(point.Value, 0) {
			continue
		}
		if point.Date > last {
			raw[point.Date] = point.Value
			continue
		}
		if n := byDate[point.Date]; len(ratios) < 20 && point.Date >= from && n > 0 {
			ratios = append(ratios, n/point.Value)
		}
	}
	if len(ratios) == 0 {
		return nil
	}
	slices.Sort(ratios)
	ratio := (ratios[len(ratios)/2] + ratios[(len(ratios)-1)/2]) / 2
	out := map[string]float64{}
	for _, date := range dates[start:min(start+peEstimateTradingDays, len(dates))] {
		if pt, ok := raw[date]; ok {
			out[date] = pt * ratio
		}
	}
	return out
}

func readHS300PEFallback(ctx context.Context, st *store.Store, dates []string) ([]ds.Point, error) {
	if len(dates) == 0 {
		return nil, nil
	}
	return st.Series(ctx, ds.CNHS300PE, ds.HS300PEFallbackSource, "", dates[len(dates)-1])
}
