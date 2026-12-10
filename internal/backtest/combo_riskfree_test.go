package backtest

import (
	"math"
	"testing"
	"time"

	"market-thermometer/internal/perf"
)

// 母组合重算子策略夏普时沿用子策略自己的无风险利率（这里是 8% 的“十年国债”），夏普差按同一口径比较。
func TestComboMemberSharpeUsesMemberRiskFree(t *testing.T) {
	var dates []string
	for d := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC); len(dates) < 80; d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			dates = append(dates, d.Format(time.DateOnly))
		}
	}
	a, b := make([]float64, len(dates)), make([]float64, len(dates))
	a[0], b[0] = 1, 1
	for i := 1; i < len(dates); i++ {
		a[i] = a[i-1] * (1 + .0012 + .0006*float64(i%2*2-1)) // 稳定上涨，夏普最高
		b[i] = b[i-1] * (1 + .0002 + .01*float64(i%3-1))
	}
	yields := make([]perf.BondYield, len(dates))
	for i, d := range dates {
		yields[i] = perf.BondYield{Date: d, Rate: .08}
	}
	members := []ComboMember{
		{Name: "A", Dates: dates, Equity: a, BondYields: yields},
		{Name: "B", Dates: dates, Equity: b},
	}
	res, err := RunStrategyCombo(members, []float64{1, 1}, "fixed_monthly")
	if err != nil {
		t.Fatal(err)
	}
	if res.Comparison.SharpeMember != "A" || res.Comparison.SharpeDelta == nil || res.Summary.Sharpe == nil {
		t.Fatalf("comparison: %+v summary sharpe %v", res.Comparison, res.Summary.Sharpe)
	}
	bond := perf.Config{Dates: res.Dates, BondYields: yields}
	memberSharpe := perf.Analyze(a, nil, bond).Sharpe
	comboSharpe := perf.Analyze(res.Equity, nil, bond).Sharpe
	want := *comboSharpe - *memberSharpe
	if math.Abs(*res.Comparison.SharpeDelta-want) > 1e-9 {
		t.Fatalf("sharpe delta = %v, want %v (member's own 8%% risk-free)", *res.Comparison.SharpeDelta, want)
	}
	fixed := *res.Summary.Sharpe - *perf.Analyze(a, nil, perf.Config{}).Sharpe
	if math.Abs(*res.Comparison.SharpeDelta-fixed) < 1e-6 {
		t.Fatalf("sharpe delta %v still uses the fixed 2%% rate", fixed)
	}
	// 没有利率设置的子策略仍按固定 2%，与单独回测一致
	plain, err := RunStrategyCombo([]ComboMember{{Name: "A", Dates: dates, Equity: a}, {Name: "B", Dates: dates, Equity: b}}, []float64{1, 1}, "fixed_monthly")
	if err != nil || plain.Comparison.SharpeDelta == nil || math.Abs(*plain.Comparison.SharpeDelta-fixed) > 1e-9 {
		t.Fatalf("fixed-rate members: %+v err=%v", plain.Comparison, err)
	}
}
