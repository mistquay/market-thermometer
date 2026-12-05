package portfolio

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestRebalanceAndDCA(t *testing.T) {
	cal := []string{
		"2025-01-02", "2025-01-15",
		"2025-02-03", "2025-02-20",
		"2025-03-03", "2025-03-25",
		"2025-04-01",
	}
	a1 := map[string]float64{
		"2025-01-02": 100, "2025-01-15": 120,
		"2025-02-03": 140, "2025-02-20": 130,
		"2025-03-03": 150, "2025-03-25": 160,
		"2025-04-01": 160,
	}
	a2 := map[string]float64{
		"2025-01-02": 100, "2025-01-15": 100,
		"2025-02-03": 100, "2025-02-20": 100,
		"2025-03-03": 100, "2025-03-25": 100,
		"2025-04-01": 100,
	}
	in := Input{
		Calendar:  cal,
		Bench:     a2,
		Rebalance: "monthly",
		DCA:       1000,
		Assets: []Asset{
			{Key: "stock:1", Label: "A", Weight: 0.5, Prices: a1},
			{Key: "stock:2", Label: "B", Weight: 0.5, Prices: a2},
		},
	}
	out := Analyze(in)
	if out.Rebalances != 3 {
		t.Fatalf("monthly rebalances=%d want 3", out.Rebalances)
	}
	if out.DCA == nil || out.DCA.Months != 4 || out.DCA.Invested != 4000 || out.DCA.FinalValue <= 4000 {
		t.Fatalf("dca %+v", out.DCA)
	}
	// 阈值再平衡（偏离 >= 5%）：a1 涨到 140 时权重 = 0.7 / 1.2 = 58.3% 触发再平衡
	in.Rebalance = "threshold"
	outT := Analyze(in)
	if outT.Rebalances < 1 {
		t.Fatalf("threshold rebalances=%d want >=1", outT.Rebalances)
	}
	if math.IsNaN(outT.Stats.TotalRet) {
		t.Fatal("nan totalRet")
	}
}

func TestRebalanceAttributionConservesTotalReturnWithCosts(t *testing.T) {
	cal := []string{}
	a, b, c := map[string]float64{}, map[string]float64{}, map[string]float64{}
	pa, pb, pc := 10.0, 20.0, 5.0
	for i := range 260 {
		d := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
		ds := d.Format("2006-01-02")
		cal = append(cal, ds)
		pa *= 1 + 0.01*math.Sin(float64(i)/7)
		pb *= 1 - 0.008*math.Cos(float64(i)/5)
		pc *= 1 + 0.003
		a[ds], b[ds], c[ds] = pa, pb, pc
	}
	for _, mode := range []string{"none", "monthly", "quarterly", "threshold"} {
		for _, cost := range []float64{0, 10, 30} {
			out := Analyze(Input{Calendar: cal, Bench: c, Rebalance: mode, CostBps: cost, Assets: []Asset{
				{Key: "stock:1", Label: "A", Weight: 0.5, Prices: a},
				{Key: "stock:2", Label: "B", Weight: 0.3, Prices: b},
				{Key: "fund:3", Label: "C", Weight: 0.2, Prices: c},
			}})
			sum := 0.0
			for _, s := range out.Assets {
				sum += s.Contribution
			}
			if diff := math.Abs(sum - out.TotalCost - out.Stats.TotalRet); diff >= 1e-9 {
				t.Errorf("%s cost=%v: contributions %.12f − cost %.12f ≠ total %.12f (diff %.3g)", mode, cost, sum, out.TotalCost, out.Stats.TotalRet, diff)
			}
			if mode == "none" && out.TotalCost != 0 {
				t.Errorf("buy and hold charged cost %v", out.TotalCost)
			}
			if mode != "none" && cost > 0 && !(out.TotalCost > 0) {
				t.Errorf("%s cost=%v: no rebalance cost charged", mode, cost)
			}
		}
	}
	// 成本越高净值越低
	lo := Analyze(Input{Calendar: cal, Bench: c, Rebalance: "monthly", Assets: []Asset{{Key: "a", Weight: 1, Prices: a}, {Key: "b", Weight: 1, Prices: b}}})
	hi := Analyze(Input{Calendar: cal, Bench: c, Rebalance: "monthly", CostBps: 50, Assets: []Asset{{Key: "a", Weight: 1, Prices: a}, {Key: "b", Weight: 1, Prices: b}}})
	if !(hi.Stats.TotalRet < lo.Stats.TotalRet) {
		t.Fatalf("cost did not reduce return: %v vs %v", hi.Stats.TotalRet, lo.Stats.TotalRet)
	}
}

func TestAnalyzeWarnsDelistedAndSuspendedAssets(t *testing.T) {
	cal := []string{}
	full, delisted, suspended := map[string]float64{}, map[string]float64{}, map[string]float64{}
	for i := range 80 {
		d := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("2006-01-02")
		cal = append(cal, d)
		full[d] = 10 + float64(i)*0.01
		if i < 40 {
			delisted[d] = 5
		}
		if i < 10 || i >= 35 {
			suspended[d] = 8
		}
	}
	out := Analyze(Input{Calendar: cal, Bench: full, Assets: []Asset{
		{Key: "stock:1", Label: "正常", Weight: 1, Prices: full},
		{Key: "stock:2", Label: "退市股", Weight: 1, Prices: delisted},
		{Key: "stock:3", Label: "停牌股", Weight: 1, Prices: suspended},
	}})
	if len(out.Warnings) != 2 || !strings.Contains(out.Warnings[0], "退市股") || !strings.Contains(out.Warnings[0], "止于") ||
		!strings.Contains(out.Warnings[1], "停牌股") || !strings.Contains(out.Warnings[1], "25 个交易日") {
		t.Fatalf("warnings: %q", out.Warnings)
	}
}
