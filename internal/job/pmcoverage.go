package job

import (
	"context"
	"fmt"
	"sort"

	"market-thermometer/internal/store"
)

type PMSeriesCoverage struct {
	Series          string
	Markets         int
	WithBook        int
	Resolved        int
	MarketMillis    int64 // 已知市场的盘期并集
	BookMillis      int64 // 有双边盘口的盘期并集
	BookSnapshots   int64
	BookMaxGapMs    int64 // 已知盘期内的最大双边快照缺口
	Spot            store.PMTickHealth
	SpotWindowGapMs int64 // 含区间起止两端
}

// PMEvalCoverage 检查指定样本区间内的市场元数据、双边盘口和现货心跳。
func PMEvalCoverage(ctx context.Context, st *store.Store, series []string, fromMs, endMs int64) ([]PMSeriesCoverage, error) {
	if fromMs <= 0 || endMs <= fromMs {
		return nil, fmt.Errorf("须指定有效的覆盖核验区间")
	}
	out := make([]PMSeriesCoverage, 0, len(series))
	spots := make(map[string]store.PMTickHealth)
	for _, name := range series {
		events, err := st.PMEvents(ctx, store.PMEventQuery{Series: name, From: fromMs/1000 + 1, Asc: true, Limit: 100_000})
		if err != nil {
			return nil, err
		}
		report := PMSeriesCoverage{Series: name}
		var windows []store.PMBookWindow
		for _, event := range events {
			for _, market := range event.Markets {
				if market.Start.Unix() <= 0 || market.End.Unix() <= 0 {
					continue
				}
				start := max(fromMs, market.Start.UnixMilli())
				end := min(endMs, market.End.UnixMilli())
				if end <= start {
					continue
				}
				var token string
				if len(market.Tokens) > 0 {
					token = market.Tokens[0]
				}
				windows = append(windows, store.PMBookWindow{Token: token, From: start, End: end})
				if market.Closed && market.Winner >= 0 {
					report.Resolved++
				}
			}
		}
		sort.Slice(windows, func(i, j int) bool { return windows[i].From < windows[j].From })
		coverage, err := st.PMTwoSidedBookCoverage(ctx, windows)
		if err != nil {
			return nil, err
		}
		report.Markets = len(windows)
		report.MarketMillis = marketWindowMillis(windows)
		withBook := make([]store.PMBookWindow, 0, len(windows))
		for i, window := range windows {
			sample := coverage[i]
			report.BookSnapshots += sample.Snapshots
			report.BookMaxGapMs = max(report.BookMaxGapMs, sample.MaxGapMs)
			if sample.Snapshots > 0 {
				withBook = append(withBook, window)
			}
		}
		report.WithBook = len(withBook)
		report.BookMillis = marketWindowMillis(withBook)
		symbol := SpotSymbol(name)
		health, found := spots[symbol]
		if !found {
			health, err = st.PMTickHealthInWindow(ctx, symbol, fromMs, endMs)
			if err != nil {
				return nil, err
			}
			spots[symbol] = health
		}
		report.Spot = health
		report.SpotWindowGapMs = endMs - fromMs
		if health.Samples > 0 {
			report.SpotWindowGapMs = max(health.First-fromMs, health.MaxGapMs, endMs-health.Last)
		}
		out = append(out, report)
	}
	return out, nil
}

func marketWindowMillis(windows []store.PMBookWindow) int64 {
	var total, end int64
	for _, window := range windows {
		total += max(0, window.End-max(end, window.From))
		end = max(end, window.End)
	}
	return total
}
