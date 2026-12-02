package web

import (
	"context"
	"testing"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/engine"
)

func TestTemperatureLabGridBoundAndPendingParams(t *testing.T) {
	base := engine.DefaultParams()
	g := normalizeTemperatureGrid(temperatureLabGrid{BaseCheap: []float64{.2, .4}, BaseFair: []float64{.5}, BaseExpensive: []float64{.1}, Step: []float64{.1}, CheapBelow: []float64{20, 30}, ExpensiveAbove: []float64{70}, EMASpan: []int{1}, Smoothing: []string{"ema"}}, base)
	if got := gridSize(g); got != 4 {
		t.Fatalf("grid size = %d, want 4", got)
	}
	seen := 0
	forEachTemperatureParams(g, base, func(p engine.Params) bool {
		seen++
		if p.Position.BaseCheap != .2 && p.Position.BaseCheap != .4 {
			t.Fatalf("unexpected candidate: %+v", p.Position)
		}
		return true
	})
	if seen != 4 {
		t.Fatalf("visited %d candidates, want 4", seen)
	}
	if err := context.Cause(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTemperatureLabBuildsContinuousOutOfSampleCurve(t *testing.T) {
	var curve temperatureLabCurve
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-01", "2024-01-02"}, Benchmark: []float64{1, 1.1}}, backtest.Strategy{Equity: []float64{1, 1.2}})
	appendTemperatureCurve(&curve, backtest.Result{Dates: []string{"2024-01-02", "2024-01-03"}, Benchmark: []float64{1, 0.9}}, backtest.Strategy{Equity: []float64{1, 0.8}})
	if len(curve.Dates) != 3 || curve.Dates[2] != "2024-01-03" || curve.Equity[2] != 0.96 {
		t.Fatalf("curve=%+v", curve)
	}
}
