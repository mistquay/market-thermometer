package backtest

import (
	"context"
	"fmt"
	"math"
	"sort"
)

func RunCustomDiagnostics(ctx context.Context, points []CustomSeriesPoint, spec CustomSpec, config DiagnosticsConfig) (DiagnosticsResult, error) {
	if err := ctx.Err(); err != nil {
		return DiagnosticsResult{}, err
	}
	if err := validateCustomScanAxis(spec, config.Axis); err != nil {
		return DiagnosticsResult{}, err
	}
	base := RunCustom(points, spec)
	return runDiagnostics(ctx, base.Dates, customTradeReturns(base), config, func(from, to string, value float64) (WalkEvaluation, error) {
		next := copyScanSpec(spec)
		next.From, next.To, next.Split = from, to, ""
		if err := applyScanValue(&next, config.Axis, value); err != nil {
			return WalkEvaluation{}, err
		}
		end := sort.Search(len(points), func(i int) bool { return points[i].Date > to })
		result := RunCustom(points[:end], next)
		return WalkEvaluation{Dates: result.Dates, Equity: result.Equity, Benchmark: result.BenchEquity, Trades: customTradeReturns(result)}, nil
	})
}

func RunRotationDiagnostics(ctx context.Context, universe map[string][]CustomSeriesPoint, spec RotationSpec, config DiagnosticsConfig) (DiagnosticsResult, error) {
	if err := ctx.Err(); err != nil {
		return DiagnosticsResult{}, err
	}
	if err := validateScanValues(config.Axis.Values); err != nil {
		return DiagnosticsResult{}, err
	}
	for _, value := range config.Axis.Values {
		next := spec
		if err := setRotationScan(&next, config.Axis, value); err != nil {
			return DiagnosticsResult{}, err
		}
	}
	base := RunRotation(spec, universe)
	return runDiagnostics(ctx, base.Dates, rotationTradeReturns(base), config, func(from, to string, value float64) (WalkEvaluation, error) {
		next := spec
		next.From, next.To, next.Split = from, to, ""
		if err := setRotationScan(&next, config.Axis, value); err != nil {
			return WalkEvaluation{}, err
		}
		result := RunRotation(next, universe)
		return WalkEvaluation{Dates: result.Dates, Equity: result.Equity, Benchmark: result.BenchEquity, Trades: rotationTradeReturns(result)}, nil
	})
}

func setRotationScan(spec *RotationSpec, axis ScanAxis, value float64) error {
	if value < 1 || value > 500 || math.Trunc(value) != value || axis.Side != "" || axis.Rule != 0 {
		return fmt.Errorf("轮动扫描参数须为合法整数")
	}
	switch axis.Field {
	case "lookback":
		spec.Lookback = int(value)
	case "top":
		spec.Top = int(value)
	case "every":
		if spec.Frequency != "days" {
			return fmt.Errorf("只有固定交易日调仓可扫描调仓间隔")
		}
		spec.Every = int(value)
	case "filterMA":
		if spec.Filter != "ma" {
			return fmt.Errorf("须启用站上均线过滤才能扫描避险均线")
		}
		spec.FilterMA = int(value)
	default:
		return fmt.Errorf("不支持的轮动扫描参数")
	}
	return ValidateRotationSpec(spec)
}

func runDiagnostics(ctx context.Context, dates []string, tradeReturns []float64, config DiagnosticsConfig, evaluate walkEvaluator) (DiagnosticsResult, error) {
	if config.TrainMonths == 0 {
		config.TrainMonths = 24
	}
	if config.TestMonths == 0 {
		config.TestMonths = 12
	}
	if config.StepMonths == 0 {
		config.StepMonths = config.TestMonths
	}
	if config.Runs == 0 {
		config.Runs = 1000
	}
	if config.Seed == 0 {
		config.Seed = 42
	}
	if config.Runs < 500 || config.Runs > 1000 {
		return DiagnosticsResult{}, fmt.Errorf("蒙特卡洛模拟次数须在 500–1000 之间")
	}
	walk, err := RunWalkForward(ctx, dates, config, evaluate)
	if err != nil {
		return DiagnosticsResult{}, err
	}
	out := DiagnosticsResult{Walk: walk, TradeCount: len(tradeReturns)}
	if len(tradeReturns) >= 2 {
		stress, err := RunMonteCarlo(ctx, tradeReturns, config.Runs, config.Seed)
		if err != nil {
			return DiagnosticsResult{}, err
		}
		out.MonteCarlo = &stress
	}
	return out, nil
}

func customTradeReturns(result CustomResult) []float64 {
	var out []float64
	for _, trade := range result.Trades {
		if trade.Open {
			continue
		}
		first := sort.SearchStrings(result.Dates, trade.BuyDate)
		last := sort.SearchStrings(result.Dates, trade.SellDate)
		base := equityBefore(result.Equity, first)
		if last < len(result.Dates) && base > 0 {
			out = append(out, result.Equity[last]/base-1)
		}
	}
	return out
}

func rotationTradeReturns(result RotationResult) []float64 {
	var out []float64
	for i := 1; i < len(result.RebalanceIndices); i++ {
		base := equityBefore(result.Equity, result.RebalanceIndices[i-1])
		if base > 0 {
			out = append(out, equityBefore(result.Equity, result.RebalanceIndices[i])/base-1)
		}
	}
	return out
}

func equityBefore(equity []float64, index int) float64 {
	if index > 0 {
		return equity[index-1]
	}
	return 1
}
