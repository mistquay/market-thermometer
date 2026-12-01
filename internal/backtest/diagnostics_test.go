package backtest

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

func TestWalkForwardSelectsOnTrainOnlyAndStitchesTests(t *testing.T) {
	dates := make([]string, 100)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range dates {
		dates[i] = start.AddDate(0, 0, i).Format(time.DateOnly)
	}
	config := DiagnosticsConfig{TrainMonths: 1, TestMonths: 1, StepMonths: 1, Axis: ScanAxis{Values: []float64{1, 2}}}
	type evaluation struct {
		from, to string
		value    float64
	}
	var calls []evaluation
	result, err := RunWalkForward(t.Context(), dates, config, func(from, to string, value float64) (WalkEvaluation, error) {
		calls = append(calls, evaluation{from, to, value})
		ret := value * .1
		if len(calls)%3 == 0 {
			ret = -.1 // The winner from training deliberately loses in every test window.
		}
		return WalkEvaluation{Dates: []string{from, to}, Equity: []float64{1, 1 + ret}, Benchmark: []float64{1, 1.01}, Trades: []float64{-.05, .1}}, nil
	})
	if err != nil || len(result.Windows) != 3 || len(calls) != 9 {
		t.Fatalf("walk windows: %v, evaluations %v, err %v", result.Windows, calls, err)
	}
	for i, w := range result.Windows {
		if w.TrainTo >= w.TestFrom || w.Selected != 2 || math.Abs(w.Excess+.11) > 1e-12 || *w.WinRate != .5 {
			t.Fatalf("train/test leakage or wrong selected candidate: %+v", w)
		}
		group := calls[3*i : 3*i+3]
		if group[0].to != w.TrainTo || group[1].to != w.TrainTo || group[2] != (evaluation{w.TestFrom, w.TestTo, 2}) {
			t.Fatalf("unexpected evaluation order: %+v", group)
		}
	}
	if result.Dates[0] != "2026-02-01" || !slices.IsSorted(result.Dates) || len(result.Dates) != 6 || math.Abs(result.Equity[5]-.729) > 1e-12 {
		t.Fatalf("out-of-sample stitch: %v, %v", result.Dates, result.Equity)
	}
	if _, err := RunWalkForward(t.Context(), dates, config, func(from, to string, _ float64) (WalkEvaluation, error) {
		return WalkEvaluation{Dates: []string{from, "2026-08-01"}, Equity: []float64{1, 2}, Benchmark: []float64{1, 2}}, nil
	}); err == nil {
		t.Fatal("accepted future data returned by evaluator")
	}
}

func TestMonteCarloRepeatableAndCancellable(t *testing.T) {
	trades := make([]float64, 300)
	for i := range trades {
		trades[i] = float64(i%7-3) * .018
	}
	start := time.Now()
	first, err := RunMonteCarlo(t.Context(), trades, 1000, 123)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("1000 x 300 trade draws: %s", elapsed)
	if elapsed > 200*time.Millisecond {
		t.Fatalf("bootstrap exceeded 200ms: %s", elapsed)
	}
	second, err := RunMonteCarlo(t.Context(), trades, 1000, 123)
	if err != nil || first != second || !(first.P5 <= first.P25 && first.P25 <= first.P50 && first.P50 <= first.P75 && first.P75 <= first.P95) || first.DrawdownP95 < 0 || first.DrawdownP95 > 1 || first.LossRate < 0 || first.LossRate > 1 {
		t.Fatalf("invalid stress quantiles: %+v, %+v, %v", first, second, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RunMonteCarlo(ctx, trades, 1000, 123); !errors.Is(err, context.Canceled) {
		t.Fatalf("bootstrap did not observe cancellation: %v", err)
	}
	if _, err := RunWalkForward(ctx, []string{"2026-01-01", "2026-01-02", "2026-02-01", "2026-02-02"}, DiagnosticsConfig{
		TrainMonths: 1, TestMonths: 1, StepMonths: 1, Axis: ScanAxis{Values: []float64{1, 2}},
	}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("walk did not observe cancellation: %v", err)
	}
}

func TestCustomAndRotationDiagnosticsUseCompletedNetTrades(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	var points, other []CustomSeriesPoint
	for i := range 220 {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		points = append(points, CustomSeriesPoint{Date: date, Close: 100 + math.Sin(float64(i)/5)*10})
		other = append(other, CustomSeriesPoint{Date: date, Close: 100 + math.Cos(float64(i)/5)*10})
	}
	config := DiagnosticsConfig{TrainMonths: 2, TestMonths: 1, StepMonths: 1, Runs: 500, Seed: 42, Axis: ScanAxis{Field: "stopLossPct", Values: []float64{5, 10}}}
	spec := CustomSpec{From: points[0].Date, CostBps: 5, PositionPct: .6, StopLossPct: 8,
		BuyRules: []CustomRule{{Type: "roc", Op: "gt", Param1: 2}}, SellRules: []CustomRule{{Type: "roc", Op: "lt", Param1: 2}}}
	if err := ValidateCustomSpec(&spec); err != nil {
		t.Fatal(err)
	}
	result, err := RunCustomDiagnostics(t.Context(), points, spec, config)
	if err != nil || result.MonteCarlo == nil || result.TradeCount < 4 || len(result.Walk.Windows) < 4 {
		t.Fatalf("custom diagnostics: %d trades, %d windows, %v", result.TradeCount, len(result.Walk.Windows), err)
	}
	rotation := RotationSpec{Universe: []string{"510300", "159915"}, Lookback: 12, Factor: "roc", Frequency: "days", Every: 5,
		Top: 1, Weighting: "equal", Filter: "none", CostBps: 5, From: points[0].Date}
	universe := map[string][]CustomSeriesPoint{"510300": points, "159915": other}
	config.Axis = ScanAxis{Field: "lookback", Values: []float64{3, 5, 8}}
	result, err = RunRotationDiagnostics(t.Context(), universe, rotation, config)
	base := rotationTradeReturns(RunRotation(rotation, universe))
	want, bootstrapErr := RunMonteCarlo(t.Context(), base, config.Runs, config.Seed)
	if err != nil || bootstrapErr != nil || result.MonteCarlo == nil || *result.MonteCarlo != want || len(result.Walk.Windows) < 4 {
		t.Fatalf("rotation diagnostics: %d trades, %d windows, %v %v", result.TradeCount, len(result.Walk.Windows), err, bootstrapErr)
	}
}
