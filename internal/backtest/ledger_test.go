package backtest

import (
	"encoding/json"
	"slices"
	"testing"

	"market-thermometer/internal/engine"
)

func TestPartialPositionDoesNotRebalanceWithoutSignal(t *testing.T) {
	pts := []CustomSeriesPoint{
		{Date: "2026-11-24", Close: 10, PE: 3},
		{Date: "2026-11-25", Close: 10, PE: 1},
		{Date: "2026-11-26", Close: 5, PE: 3},
		{Date: "2026-11-27", Close: 10, PE: 3},
	}
	spec := CustomSpec{From: pts[1].Date, PositionPct: .5, BuyRules: []CustomRule{{Type: "pe", Op: "lt", Value: 2}}}
	custom := RunCustom(pts, spec)
	target := RunTargetPositions(pts, []TargetPosition{{}, {Weight: .5}, {Weight: .5}, {Weight: .5}}, spec)
	days := []engine.Day{{Date: pts[1].Date, Close: 10}, {Date: pts[2].Date, Close: 5}, {Date: pts[3].Date, Close: 10}}
	core := strategies(days, nil, []float64{0, 0, 0}, 0, len(days), Config{Position: engine.PositionParams{BaseFair: .5}})[1]
	for name, equity := range map[string][]float64{"custom": custom.Equity, "plugin": target.Equity, "core": core.Equity} {
		if len(equity) != 3 || equity[1] != .75 || equity[2] != 1 {
			t.Errorf("%s equity=%v, want [1 .75 1]", name, equity)
		}
	}
	if custom.Position[1] != .3333 || len(custom.Marks) != 1 || len(target.Marks) != 1 || core.Switches != 0 {
		t.Fatalf("expected market weight to drift without an order: %v", custom.Position)
	}
}

func TestNextCloseExecutionUsesFollowingDayPrice(t *testing.T) {
	pts := []CustomSeriesPoint{
		{Date: "2026-11-24", Close: 9, PE: 3},
		{Date: "2026-11-25", Close: 10, PE: 1},
		{Date: "2026-11-26", Close: 20, PE: 3},
		{Date: "2026-11-27", Close: 40, PE: 3},
	}
	spec := CustomSpec{From: pts[0].Date, PositionPct: 1, BuyRules: []CustomRule{{Type: "pe", Op: "lt", Value: 2}}}
	if err := json.Unmarshal([]byte(`{"execLag":1}`), &spec); err != nil {
		t.Fatal(err)
	}
	custom := RunCustom(pts, spec)
	plug := RunTargetPositions(pts, []TargetPosition{{}, {Weight: 1}, {Weight: 1}, {Weight: 1}}, spec)
	for name, result := range map[string]CustomResult{"custom": custom, "plugin": plug} {
		if len(result.Marks) != 1 || result.Marks[0].Date != pts[2].Date || result.Marks[0].Price != 20 || result.Equity[3] != 2 {
			t.Errorf("%s fills at next close: marks=%+v equity=%v", name, result.Marks, result.Equity)
		}
	}
	var days []engine.Day
	for _, pt := range pts {
		days = append(days, engine.Day{Date: pt.Date, Close: pt.Close})
	}
	config := DefaultConfig()
	config.From = pts[0].Date
	if err := json.Unmarshal([]byte(`{"execLag":1}`), &config); err != nil {
		t.Fatal(err)
	}
	result := Run(days, []engine.Event{{Date: pts[1].Date, Idx: 1, Type: engine.EvBuyDip, Close: 10}}, config)
	strategy := result.Strategies[0]
	if !slices.Equal(strategy.Position, []float64{0, 0, 1, 1}) || strategy.TotalRet != 1 {
		t.Errorf("core fills at next close: position=%v equity=%v", strategy.Position, strategy.Equity)
	}
}

func TestFullAndEmptyPositionsKeepBoundaryReturns(t *testing.T) {
	prices := []float64{8.123, 4.543, 16.253}
	pts := []CustomSeriesPoint{{Date: "2026-11-25", Close: prices[0]}, {Date: "2026-11-26", Close: prices[1]}, {Date: "2026-11-27", Close: prices[2]}}
	for _, weight := range []float64{0, 1} {
		res := RunTargetPositions(pts, []TargetPosition{{Weight: weight}, {Weight: weight}, {Weight: weight}}, CustomSpec{})
		old := []float64{1}
		for i := 1; i < len(prices); i++ {
			old = append(old, old[i-1]*(1+weight*(prices[i]/prices[i-1]-1)))
		}
		if !slices.Equal(res.Equity, old) {
			t.Fatalf("weight %.0f: got %v, legacy %v", weight, res.Equity, old)
		}
	}
}
