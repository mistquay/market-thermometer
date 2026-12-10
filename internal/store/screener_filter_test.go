package store

import (
	"context"
	"maps"
	"slices"
	"testing"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/screen"
)

func TestScreenerIndustryStatsUseWholeMarketAndMinimumSample(t *testing.T) {
	primary := map[string]Board{}
	var rows []ScreenerRow
	for i, pe := range []float64{10, 20, 30, 40, 50, -5} { // 负 PE 不计入样本
		code := "60000" + string(rune('0'+i))
		primary[code] = Board{Code: "IND1", Name: "银行"}
		rows = append(rows, ScreenerRow{Code: code, Kind: "stock", PETTM: new(pe), PB: new(1.0)})
	}
	for i := range 3 { // 小行业：样本 3 < 5
		code := "00000" + string(rune('1'+i))
		primary[code] = Board{Code: "IND2", Name: "小行业"}
		rows = append(rows, ScreenerRow{Code: code, Kind: "stock", PETTM: new(10.0)})
	}
	rows = append(rows, ScreenerRow{Code: "510300", Kind: "fund", PETTM: new(1.0)})
	primary["510300"] = Board{Code: "IND1"}
	stats := ScreenerIndustryStats(rows, primary)
	for code, want := range map[string]float64{"600000": 0, "600001": 25, "600002": 50, "600004": 100} {
		if got := stats[code].PEPct; got == nil || *got != want {
			t.Errorf("%s pePct=%v want %v", code, got, want)
		}
	}
	if stats["600005"].PEPct != nil || stats["600005"].Board.Name != "银行" {
		t.Errorf("negative PE should keep industry but have no percentile: %+v", stats["600005"])
	}
	if p := stats["600000"].PBPct; p == nil || *p != 50 { // 6 个相同 PB → 中位秩 50
		t.Errorf("tied pb pct=%v", p)
	}
	if stats["000001"].PEPct != nil || stats["000001"].Board.Code != "IND2" {
		t.Errorf("small industry should have null pct: %+v", stats["000001"])
	}
	if _, ok := stats["510300"]; ok {
		t.Error("funds must not join industry samples")
	}
}

// ScreenerMatcher 是选股页与多因子回测共用的过滤实现：设置了的条件遇到缺失数据一律不通过。
func TestScreenerMatcherConditionsAndMissingData(t *testing.T) {
	st := openFactorStore(t)
	ctx := context.Background()
	above, below := true, false
	rows := []ScreenerRow{
		{Code: "600001", Kind: "stock", Name: "甲银行", PETTM: new(8.0), PB: new(0.8), PEPct5Y: new(10.0), TotalMV: new(800.0), Ret20: new(0.05), ROE: new(12.0), AboveMA200: &above, Amount: new(5000.0)},
		{Code: "600002", Kind: "stock", Name: "乙科技", PETTM: new(60.0), PB: new(6.0), PEPct5Y: new(90.0), TotalMV: new(80.0), Ret20: new(0.25), ROE: new(5.0), AboveMA200: &below, Amount: new(900.0)},
		{Code: "600003", Kind: "stock", Name: "丙数据缺失"},
		{Code: "510300", Kind: "fund", Name: "沪深300ETF", PETTM: new(8.0), TotalMV: new(800.0)},
	}
	codes := func(f screen.Filter, watched map[string]bool) []string {
		t.Helper()
		m, err := st.NewScreenerMatcher(ctx, f, watched)
		if err != nil {
			t.Fatal(err)
		}
		matched, _ := m.Apply(rows, nil)
		var out []string
		for _, r := range matched {
			out = append(out, r.Code)
		}
		return out
	}
	cases := []struct {
		name string
		f    screen.Filter
		want []string
	}{
		{"默认只看股票", screen.Filter{}, []string{"600001", "600002", "600003"}},
		{"全部类别", screen.Filter{Kind: "all"}, []string{"600001", "600002", "600003", "510300"}},
		{"PE 上限", screen.Filter{PEMax: new(20.0)}, []string{"600001"}},
		{"PE 下限", screen.Filter{PEMin: new(20.0)}, []string{"600002"}},
		{"PE 分位", screen.Filter{PEPctMax: new(50.0)}, []string{"600001"}},
		{"市值区间", screen.Filter{MVMin: new(50.0), MVMax: new(100.0)}, []string{"600002"}},
		{"前 20 日涨跌按百分数", screen.Filter{Ret20Min: new(10.0)}, []string{"600002"}},
		{"ROE", screen.Filter{ROEMin: new(10.0)}, []string{"600001"}},
		{"站上 MA200", screen.Filter{AboveMA200: "1"}, []string{"600001"}},
		{"位于 MA200 下方", screen.Filter{AboveMA200: "0"}, []string{"600002"}},
		{"成交额", screen.Filter{AmtMin: new(1000.0)}, []string{"600001"}},
		{"关键字", screen.Filter{Q: "科技"}, []string{"600002"}},
		{"关键字匹配代码", screen.Filter{Q: "600003"}, []string{"600003"}},
	}
	for _, c := range cases {
		if got := codes(c.f, nil); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	if got := codes(screen.Filter{Watched: true}, map[string]bool{"stock:600002": true}); !slices.Equal(got, []string{"600002"}) {
		t.Errorf("watched: %v", got)
	}
	if _, err := st.NewScreenerMatcher(ctx, screen.Filter{Board: "不存在"}, nil); err == nil {
		t.Error("unknown board must fail")
	} else if _, ok := err.(*BoardNotFoundError); !ok {
		t.Errorf("unknown board error type %T", err)
	}
}

// 多因子回测的逐期选股过滤只用决策日及以前的数据：决策日之后的估值、市值与价格变化不影响该日的筛选结果。
func TestMultiFactorScreenCodesUseOnlyDataUpToDecisionDate(t *testing.T) {
	st := openFactorStore(t)
	ctx := context.Background()
	upsertKinds(t, st, map[string]string{"600001": "stock", "600002": "stock"})
	const decision, total = 239, 250
	// A 一路上涨后在决策日之后暴跌，B 一路下跌后在决策日之后暴涨：决策日 A 站上 MA200、B 位于下方，之后反转。
	var barsA, barsB []factorBar
	for i := range total {
		a, b := 50+float64(i)*0.2, 100-float64(i)*0.2
		if i > decision {
			a, b = 10, 300
		}
		barsA, barsB = append(barsA, factorBar{close: a, mult: 1}), append(barsB, factorBar{close: b, mult: 1})
	}
	insertFactorBars(t, st, "600001", barsA[:decision+1], 0)
	insertFactorBars(t, st, "600002", barsB[:decision+1], 0)
	ext := func(code string, from, to int, pe, mv float64) {
		t.Helper()
		var list []ds.StockExt
		for i := from; i < to; i++ {
			list = append(list, ds.StockExt{Date: intDate(factorDay(i)), Amount: 1e8, PETTM: new(pe), PB: new(1.0), TotalMV: new(mv)})
		}
		if err := st.SaveStockExt(ctx, map[string][]ds.StockExt{code: list}); err != nil {
			t.Fatal(err)
		}
	}
	// 决策日及以前：A 便宜（PE 10）、市值 100 亿；B 贵（PE 30）、市值 20 亿。
	ext("600001", 0, decision+1, 10, 100e8)
	ext("600002", 0, decision+1, 30, 20e8)

	date := intDate(factorDay(decision))
	f := screen.Filter{PEMax: new(20.0), MVMin: new(50.0), AboveMA200: "1"}
	src := st.MultiFactorSource(intDate(factorDay(0)), intDate(factorDay(total-1)))
	before, err := src.ScreenCodes(ctx, date, f)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{"600001": true}; !maps.Equal(before, want) {
		t.Fatalf("决策日筛选：got %v want %v", before, want)
	}

	// 写入决策日之后的数据：估值、市值与价格全部反转。
	insertFactorBars(t, st, "600001", barsA[decision+1:], decision+1)
	insertFactorBars(t, st, "600002", barsB[decision+1:], decision+1)
	ext("600001", decision+1, total, 80, 10e8)
	ext("600002", decision+1, total, 5, 500e8)

	after, err := src.ScreenCodes(ctx, date, f)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(after, before) {
		t.Fatalf("决策日之后的数据影响了决策日筛选：before %v after %v", before, after)
	}
	// 对照：在最后一天筛选时确实看到了新数据。
	later, err := st.MultiFactorSource(intDate(factorDay(0)), intDate(factorDay(total-1))).ScreenCodes(ctx, intDate(factorDay(total-1)), f)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{"600002": true}; !maps.Equal(later, want) {
		t.Fatalf("最后一天筛选：got %v want %v", later, want)
	}
	if _, err := src.ScreenCodes(ctx, "", f); err == nil {
		t.Fatal("空决策日会落到最新快照，必须拒绝")
	}
}
