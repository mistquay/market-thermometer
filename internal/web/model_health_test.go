package web

import (
	"math"
	"strings"
	"testing"

	"market-thermometer/internal/backtest"
)

func TestHealthPeriodUsesLayeredStrategyAndSharpeDifference(t *testing.T) {
	layeredSharpe, valuationSharpe, thermoSharpe := 0.8, 0.5, 0.2
	row, ok := healthPeriod("3y", "最近 3 年", backtest.Result{
		From: "2024-01-01", To: "2026-12-01",
		Strategies: []backtest.Strategy{
			{Name: "thermometer", TotalRet: 0.1, MaxDD: -0.3, Sharpe: &thermoSharpe},
			{Name: "layered", TotalRet: 0.2, MaxDD: -0.2, Sharpe: &layeredSharpe},
			{Name: "valuation", TotalRet: 0.4, MaxDD: -0.1, Sharpe: &valuationSharpe},
		},
	})
	if !ok || row.Layered != 0.2 || row.ExcessValuation != -0.2 || row.MaxDDDiff != -0.1 || math.Abs(row.SharpeDiff-0.3) > 1e-9 {
		t.Fatalf("unexpected layered health row: %+v", row)
	}
	if row.Thermometer != 0.1 {
		t.Fatalf("thermometer should remain available as an additional column: %+v", row)
	}
}

func TestHealthHoldComparisonsUseLayeredStrategy(t *testing.T) {
	row, ok := healthPeriod("3y", "最近 3 年", backtest.Result{From: "2024-01-01", To: "2026-12-01", Strategies: []backtest.Strategy{
		{Name: "thermometer", TotalRet: .1}, {Name: "layered", TotalRet: .2}, {Name: "hold", TotalRet: .05}, {Name: "ma200", TotalRet: .03},
	}})
	if !ok || math.Abs(row.ExcessHold-.15) > 1e-9 || math.Abs(row.ExcessMA200-.17) > 1e-9 {
		t.Fatalf("hold comparisons should use layered return: %+v", row)
	}
}

func TestHealthStatusDoesNotMarkLargeFullSampleUnderperformanceGreen(t *testing.T) {
	periods := []modelHealthPeriod{
		{Key: "3y", ExcessValuation: 0},
		{Key: "5y", ExcessValuation: -0.03},
		{Key: "all", ExcessValuation: -0.25},
		{Key: "out", ExcessValuation: 0.02},
	}
	status, message := healthStatus(periods)
	if status == "green" || !strings.Contains(message, "5") {
		t.Fatalf("large full-sample underperformance should be visible: %s %s", status, message)
	}
}
