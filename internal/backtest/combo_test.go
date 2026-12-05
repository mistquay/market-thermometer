package backtest

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestStrategyComboDatesWeightsAndRebalance(t *testing.T) {
	members := []ComboMember{
		{Name: "A", Dates: []string{"2025-01-29", "2025-01-30", "2025-02-03", "2025-02-04", "2025-04-01"}, Equity: []float64{80, 100, 200, 400, 400}},
		{Name: "B", Dates: []string{"2025-01-28", "2025-01-30", "2025-02-03", "2025-02-04", "2025-04-01", "2025-04-02"}, Equity: []float64{60, 50, 50, 50, 50, 50}},
	}
	period := ComboPeriod{Split: "2025-02-04"}
	monthly, err := RunStrategyComboPeriod(members, []float64{3, 1}, "fixed_monthly", period)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(monthly.Dates, []string{"2025-01-30", "2025-02-03", "2025-02-04", "2025-04-01"}) ||
		!slices.Equal(monthly.Equity, []float64{1, 1.75, 3.0625, 3.0625}) || !slices.Equal(monthly.InitialWeights, []float64{.75, .25}) || monthly.Rebalances != 2 {
		t.Fatalf("monthly: %+v", monthly)
	}
	if monthly.InSample == nil || monthly.InSample.To != "2025-02-03" || monthly.OutSample == nil || monthly.OutSample.From != "2025-02-04" ||
		*monthly.Correlation[0][0] != 1 || *monthly.Correlation[1][1] != 1 || monthly.Correlation[1][0] != nil || monthly.Correlation[0][1] != nil {
		t.Fatalf("samples/correlation: %+v", monthly)
	}
	quarterly, err := RunStrategyCombo(members, []float64{3, 1}, "fixed_quarterly")
	if err != nil || quarterly.Rebalances != 1 || math.Abs(quarterly.Equity[3]-3.25) > 1e-12 {
		t.Fatalf("quarterly: %+v err=%v", quarterly, err)
	}
	if _, err := RunStrategyCombo(members, []float64{0, 0}, "fixed"); err == nil {
		t.Fatal("zero weights accepted")
	}
	if _, err := RunStrategyComboPeriod(members, nil, "fixed", ComboPeriod{From: "2025-04-01"}); err == nil {
		t.Fatal("one common date accepted")
	}
}

func TestStrategyComboInverseVolUsesOnlyObservedReturns(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	members := []ComboMember{{Name: "高波动"}, {Name: "低波动"}}
	high, low := 1.0, 1.0
	for i := range 32 {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		sign := float64(2*(i%2) - 1)
		high *= 1 + sign*.08
		low *= 1 - sign*.01
		members[0].Dates = append(members[0].Dates, date)
		members[1].Dates = append(members[1].Dates, date)
		members[0].Equity = append(members[0].Equity, high)
		members[1].Equity = append(members[1].Equity, low)
	}
	end, err := RunStrategyCombo(members, nil, "inverse_vol")
	if err != nil || end.Rebalances != 1 || math.Abs(end.FinalWeights[0]-1.0/9) > 1e-10 || math.Abs(*end.Correlation[0][1]+1) > 1e-10 || *end.Correlation[0][1] != *end.Correlation[1][0] {
		t.Fatalf("inverse vol: %+v err=%v", end, err)
	}
	for i := range members {
		members[i].Dates = append(members[i].Dates, "2026-02-02")
		members[i].Equity = append(members[i].Equity, members[i].Equity[31]*float64(i+1))
	}
	later, err := RunStrategyCombo(members, nil, "inverse_vol")
	if err != nil || !slices.Equal(later.Equity[:32], end.Equity) || math.Abs(later.Equity[32]/end.Equity[31]-(1+end.FinalWeights[1])) > 1e-10 {
		t.Fatalf("later result: %+v err=%v", later, err)
	}
}

func TestStrategyComboContributionsConserveReturnAfterCosts(t *testing.T) {
	var dates []string
	a, b, c := []float64{1}, []float64{1}, []float64{1}
	day := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := range 300 {
		dates = append(dates, day.AddDate(0, 0, i).Format(time.DateOnly))
		if i > 0 {
			a = append(a, a[i-1]*(1+0.012*math.Sin(float64(i)/6)))
			b = append(b, b[i-1]*(1-0.009*math.Cos(float64(i)/4)))
			c = append(c, c[i-1]*1.0004)
		}
	}
	members := []ComboMember{{Name: "A", Dates: dates, Equity: a}, {Name: "B", Dates: dates, Equity: b}, {Name: "C", Dates: dates, Equity: c}}
	var free ComboResult
	for _, mode := range []string{"fixed_monthly", "fixed_quarterly", "inverse_vol_monthly"} {
		for _, cost := range []float64{0, 10, 40} {
			res, err := RunStrategyComboPeriod(members, []float64{2, 1, 1}, mode, ComboPeriod{CostBps: cost})
			if err != nil {
				t.Fatal(err)
			}
			sum := 0.0
			for _, x := range res.Contributions {
				sum += x
			}
			if diff := math.Abs(sum - res.TotalCost - res.Summary.TotalRet); diff >= 1e-9 {
				t.Errorf("%s cost=%v: sum %.12f − cost %.12f ≠ total %.12f", mode, cost, sum, res.TotalCost, res.Summary.TotalRet)
			}
			if cost == 0 && mode == "fixed_monthly" {
				free = res
			}
			if cost > 0 && !(res.TotalCost > 0) {
				t.Errorf("%s cost=%v: no cost charged", mode, cost)
			}
			if cost > 0 && mode == "fixed_monthly" && !(res.Summary.TotalRet < free.Summary.TotalRet) {
				t.Errorf("cost did not lower return")
			}
		}
	}
	if _, err := RunStrategyComboPeriod(members, nil, "fixed", ComboPeriod{CostBps: 300}); err == nil {
		t.Fatal("cost above 200bps accepted")
	}
}
