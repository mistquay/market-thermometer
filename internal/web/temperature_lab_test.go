package web

import (
	"context"
	"testing"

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
