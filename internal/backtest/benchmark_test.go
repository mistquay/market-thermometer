package backtest

import (
	"fmt"
	"math"
	"testing"
)

func BenchmarkRunCustom(b *testing.B) {
	points := makeSyntheticSeries(5000)
	spec := CustomSpec{
		Target: CustomTarget{Kind: "index", Code: "000300"}, From: points[200].Date, Split: points[3500].Date,
		BuyLogic: "and", BuyRules: []CustomRule{{Type: "ma_cross", Op: "cross_up", Param1: 10, Param2: 40}, {Type: "rsi", Op: "lt", Param1: 14, Value: 80}},
		SellLogic: "or", SellRules: []CustomRule{{Type: "ma_cross", Op: "cross_down", Param1: 10, Param2: 40}},
		PositionPct: 0.85, BuyStepPct: 0.25, SellStepPct: 0.5, TrailingPct: 10, CostBps: 5,
	}
	if err := ValidateCustomSpec(&spec); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		result := RunCustom(points, spec)
		if result.Days != 4800 || len(result.Trades) == 0 {
			b.Fatalf("invalid fixture: days=%d trades=%d", result.Days, len(result.Trades))
		}
	}
}

func BenchmarkRunRotation(b *testing.B) {
	codes := []string{"510300", "510500", "159915", "588000", "515080", "512480", "518880", "159928"}
	series := make(map[string][]CustomSeriesPoint, len(codes)+1)
	base := makeSyntheticSeries(2500)
	for i, code := range append(append([]string(nil), codes...), "511010") {
		points := make([]CustomSeriesPoint, len(base))
		for j, p := range base {
			points[j] = CustomSeriesPoint{Date: p.Date, Close: p.Close * (1 + 0.06*math.Sin(float64(j)/float64(13+i*2)+float64(i)))}
		}
		series[code] = points
	}
	spec := RotationSpec{Universe: codes, SafeAsset: "511010", From: base[160].Date, Split: base[1700].Date, Lookback: 40,
		Factor: "sharpe", Frequency: "weekly", Top: 3, Weighting: "inverse_vol", Filter: "ma", FilterMA: 120, CostBps: 5}
	b.ReportAllocs()
	for b.Loop() {
		result := RunRotation(spec, series)
		if len(result.Dates) != 2340 || result.Rebalances == 0 {
			b.Fatalf("invalid fixture: days=%d rebalances=%d", len(result.Dates), result.Rebalances)
		}
	}
}

func BenchmarkRunStrategyCombo(b *testing.B) {
	base := makeSyntheticSeries(3500)
	members := make([]ComboMember, 6)
	for i := range members {
		member := &members[i]
		member.Name = fmt.Sprintf("策略 %d", i+1)
		for j := i * 20; j < len(base); j++ {
			if j%141 == i {
				continue
			}
			member.Dates = append(member.Dates, base[j].Date)
			member.Equity = append(member.Equity, math.Exp(float64(j)*0.00013+0.07*math.Sin(float64(j)/float64(17+i*3))))
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		result, err := RunStrategyCombo(members, nil, "inverse_vol")
		if err != nil || len(result.Dates) < 3000 || len(result.Correlation) != 6 {
			b.Fatalf("invalid fixture: days=%d correlation=%d err=%v", len(result.Dates), len(result.Correlation), err)
		}
	}
}
