package backtest

import (
	"math"
	"sort"
)

type TargetPosition struct {
	Date   string  `json:"date"`
	Weight float64 `json:"weight"`
	Reason string  `json:"reason"`
}

// RunTargetPositions 将插件输出的收盘后目标仓位用于下一交易日的收益计算。
func RunTargetPositions(points []CustomSeriesPoint, target []TargetPosition, spec CustomSpec) CustomResult {
	result := CustomResult{Spec: spec}
	previousWeight, previousClose, equity, bench := 0.0, 0.0, 1.0, 1.0
	benchmarkBase := 0.0
	for i, point := range points {
		if point.Date < spec.From || (spec.To != "" && point.Date > spec.To) || point.Close <= 0 {
			continue
		}
		if previousClose > 0 {
			change := point.Close/previousClose - 1
			equity *= 1 + change*previousWeight
			bench *= 1 + change
		}
		if spec.Benchmark != "" && point.BenchmarkClose > 0 {
			if benchmarkBase == 0 {
				benchmarkBase = point.BenchmarkClose
			}
			bench = point.BenchmarkClose / benchmarkBase
		}
		choice := target[i]
		if delta := choice.Weight - previousWeight; math.Abs(delta) > 1e-6 {
			side := "buy"
			if delta < 0 {
				side = "sell"
			}
			equity *= 1 - math.Abs(delta)*spec.CostBps/1e4
			result.Marks = append(result.Marks, CustomSignalMark{Date: point.Date, Side: side, Price: point.Close, Reason: choice.Reason})
		}
		previousWeight, previousClose = choice.Weight, point.Close
		result.Dates = append(result.Dates, point.Date)
		result.Close = append(result.Close, point.Close)
		result.Position = append(result.Position, choice.Weight)
		result.Equity = append(result.Equity, equity)
		result.BenchEquity = append(result.BenchEquity, bench)
	}
	n := len(result.Dates)
	if n == 0 {
		return result
	}
	result.From, result.To, result.Days = result.Dates[0], result.Dates[n-1], n
	metrics := func(period string, from, to int) CustomMetrics {
		return calcCustomMetrics(period, result.Dates, result.Equity, result.BenchEquity, result.Position, nil, from, to)
	}
	result.Summary = metrics("all", 0, n)
	if split := sort.SearchStrings(result.Dates, spec.Split); split > 1 && split < n-1 {
		result.InSample = new(metrics("in", 0, split))
		result.OutSample = new(metrics("out", split, n))
	}
	result.Yearly = yearlyStats(result.Dates, result.Equity, result.BenchEquity)
	return result
}
