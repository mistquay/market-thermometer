package web

import (
	"math"
	"testing"

	"market-thermometer/internal/store"
)

func TestEqualSectorWeightUsesFloatingPointDivision(t *testing.T) {
	if got := equalSectorWeight(3); got < 0.333 || got > 0.334 {
		t.Fatalf("weight = %v, want one third", got)
	}
}

func TestBrinsonAttributionSatisfiesActiveReturnIdentity(t *testing.T) {
	retA, retB, retC := 0.10, 0.00, 0.20
	items := []store.SectorETFRow{
		{Code: "A", Category: "甲", Ret20D: &retA},
		{Code: "B", Category: "乙", Ret20D: &retB},
		{Code: "C", Category: "丙", Ret20D: &retC},
	}
	holdings := []store.PortfolioItem{
		{Kind: store.SecFund, Code: "A", Weight: 0.6},
		{Kind: store.SecFund, Code: "B", Weight: 0.3},
		{Kind: store.SecFund, Code: "C", Weight: 0.1},
	}
	rows, benchmark := computeBrinson(items, holdings, nil, nil, nil)
	var portfolioReturn, allocation, selection, interaction, benchmarkWeight float64
	for _, row := range rows {
		portfolioReturn += row.PortfolioWeight * row.PortfolioReturn
		benchmarkWeight += row.BenchmarkWeight
		allocation += row.AllocationEffect
		selection += row.SelectionEffect
		interaction += row.InteractionEffect
	}
	if math.Abs(benchmarkWeight-1) > 1e-12 {
		t.Fatalf("benchmark weights = %v, want 1", benchmarkWeight)
	}
	if math.Abs(allocation+selection+interaction-(portfolioReturn-benchmark)) > 1e-9 {
		t.Fatalf("Brinson identity failed: allocation=%v selection=%v interaction=%v portfolio=%v benchmark=%v", allocation, selection, interaction, portfolioReturn, benchmark)
	}
}

func TestBrinsonDoesNotCreateSelectionEffectForUnheldCategory(t *testing.T) {
	retA, retB := 0.10, 0.20
	rows, _ := computeBrinson([]store.SectorETFRow{
		{Code: "A", Category: "甲", Ret20D: &retA},
		{Code: "B", Category: "乙", Ret20D: &retB},
	}, []store.PortfolioItem{{Kind: store.SecFund, Code: "A", Weight: 1}}, nil, nil, nil)
	for _, row := range rows {
		if row.Category == "乙" && (row.SelectionEffect != 0 || row.InteractionEffect != 0) {
			t.Fatalf("unheld category has false active effects: %+v", row)
		}
	}
}

func TestBrinsonUsesTotalBenchmarkForCategoryWithoutReturn(t *testing.T) {
	retA := 0.10
	rows, benchmark := computeBrinson([]store.SectorETFRow{
		{Code: "A", Category: "甲", Ret20D: &retA},
		{Code: "B", Category: "乙"},
	}, []store.PortfolioItem{{Kind: store.SecFund, Code: "B", Weight: 1}}, nil, nil, nil)
	for _, row := range rows {
		if row.Category == "乙" && (row.BenchmarkWeight != 0.5 || row.BenchmarkReturn != benchmark) {
			t.Fatalf("missing category benchmark = %+v, total=%v", row, benchmark)
		}
	}
}

func TestBrinsonPartialNilReturnsUseAllETFCountWithinValidCategories(t *testing.T) {
	retA1, retA2, retB := 0.10, 0.20, 0.00
	rows, benchmark := computeBrinson([]store.SectorETFRow{
		{Code: "A1", Category: "甲", Ret20D: &retA1},
		{Code: "A2", Category: "甲"},
		{Code: "A3", Category: "甲", Ret20D: &retA2},
		{Code: "B1", Category: "乙", Ret20D: &retB},
	}, []store.PortfolioItem{
		{Kind: store.SecFund, Code: "A1", Weight: 0.5},
		{Kind: store.SecFund, Code: "B1", Weight: 0.5},
	}, nil, nil, nil)
	if math.Abs(benchmark-0.1125) > 1e-12 {
		t.Fatalf("partial-nil benchmark = %v, want 0.1125", benchmark)
	}
	var portfolioReturn, effects float64
	for _, row := range rows {
		portfolioReturn += row.PortfolioWeight * row.PortfolioReturn
		effects += row.AllocationEffect + row.SelectionEffect + row.InteractionEffect
	}
	if math.Abs(effects-(portfolioReturn-benchmark)) > 1e-9 {
		t.Fatalf("partial-nil Brinson identity failed: effects=%v portfolio=%v benchmark=%v", effects, portfolioReturn, benchmark)
	}
}

func TestBrinsonReturnsEmptyPortfolioRowsWhenWeightsAreZero(t *testing.T) {
	ret := 0.1
	rows, _ := computeBrinson([]store.SectorETFRow{{Code: "A", Category: "甲", Ret20D: &ret}}, []store.PortfolioItem{{Kind: store.SecFund, Code: "A", Weight: 0}}, nil, nil, nil)
	if len(rows) != 0 {
		t.Fatalf("zero-weight portfolio should have no attribution rows: %+v", rows)
	}
}

func TestPortfolioWeightWarningSkipsEmptyPortfolio(t *testing.T) {
	if got := portfolioWeightWarning(0, nil); got != "" {
		t.Fatalf("empty portfolio warning = %q, want empty", got)
	}
	if got := portfolioWeightWarning(0, []store.PortfolioItem{{Code: "A"}}); got == "" {
		t.Fatal("non-empty zero-weight portfolio should be warned")
	}
}

func TestCorporateEventCSVRejectsPrefixedSecurityCode(t *testing.T) {
	if _, err := parseCorporateEventCSVRow([]string{"stock", "sh600519", "earnings", "2026-12-15", "年报"}); err == nil {
		t.Fatal("prefixed security codes must be rejected")
	}
}

func TestCalendarDateUsesShanghaiDayBoundary(t *testing.T) {
	if got := calendarDate(1796054400); got != "2026-12-01" {
		t.Fatalf("calendar date = %s, want Shanghai date 2026-12-01", got)
	}
}

// T1：个股行业三级回退——TDX 主行业（tdx）→ 行业 ETF 雷达匹配（etf）→ 其他（none）。
func TestBrinsonTDXIndustryThreeLevelFallback(t *testing.T) {
	ret := 0.10
	items := []store.SectorETFRow{{Code: "512480", Category: "硬科技", Ret20D: &ret}}
	holdings := []store.PortfolioItem{
		{Kind: store.SecStock, Code: "600519", Weight: 0.5}, // TDX 主行业命中
		{Kind: store.SecStock, Code: "000001", Weight: 0.3}, // 无 TDX 映射 → 其他
		{Kind: store.SecFund, Code: "512480", Weight: 0.2},  // 原有 ETF 雷达匹配
	}
	tdx := map[string]string{"600519": "白酒"}
	rows, benchmark := computeBrinson(items, holdings, tdx, nil, nil)
	byCategory := map[string]brinsonRow{}
	for _, row := range rows {
		byCategory[row.Category] = row
	}
	if row, ok := byCategory["白酒"]; !ok || math.Abs(row.PortfolioWeight-0.5) > 1e-12 {
		t.Fatalf("TDX 主行业应独立成类且权重 0.5：%+v", byCategory)
	}
	if row, ok := byCategory["其他"]; !ok || math.Abs(row.PortfolioWeight-0.3) > 1e-12 {
		t.Fatalf("无映射个股应归其他且权重 0.3：%+v", byCategory)
	}
	if row, ok := byCategory["硬科技"]; !ok || math.Abs(row.PortfolioWeight-0.2) > 1e-12 {
		t.Fatalf("ETF 持仓应沿用原有分类：%+v", byCategory)
	}
	// 无个股收益与成分收益数据（nil map）时，TDX 行业收益退回整体基准。
	if row := byCategory["白酒"]; math.Abs(row.PortfolioReturn-benchmark) > 1e-12 {
		t.Fatalf("TDX 行业收益应按基准：%v vs %v", row.PortfolioReturn, benchmark)
	}
	// 来源标记：tdx / none / etf。
	byCode := map[string]store.SectorETFRow{"512480": items[0]}
	for _, tc := range []struct {
		holding store.PortfolioItem
		source  string
	}{
		{holdings[0], "tdx"},
		{holdings[1], "none"},
		{holdings[2], "etf"},
	} {
		if _, source, _ := resolveHoldingIndustry(tc.holding, tdx, byCode); source != tc.source {
			t.Fatalf("%s 来源=%s，want %s", tc.holding.Code, source, tc.source)
		}
	}
	// 无 TDX 数据（nil map）时行为与改造前一致：个股全部归其他。
	rowsOld, _ := computeBrinson(items, holdings, nil, nil, nil)
	for _, row := range rowsOld {
		if row.Category == "其他" && math.Abs(row.PortfolioWeight-0.8) > 1e-12 {
			t.Fatalf("无 TDX 时其他权重应为 0.8：%+v", row)
		}
	}
	// Brinson 恒等式在 TDX 分类下仍成立。
	var portfolioReturn, effects float64
	for _, row := range rows {
		portfolioReturn += row.PortfolioWeight * row.PortfolioReturn
		effects += row.AllocationEffect + row.SelectionEffect + row.InteractionEffect
	}
	if math.Abs(effects-(portfolioReturn-benchmark)) > 1e-9 {
		t.Fatalf("TDX 分类 Brinson 恒等式失败：effects=%v portfolio=%v benchmark=%v", effects, portfolioReturn, benchmark)
	}
}

// RT1：个股持仓收益用自身 20 日收益，TDX 行业类基准收益用成分等权收益，
// 各类别 activeContribution 之和等于组合收益减基准收益。
func TestBrinsonTDXStockUsesOwnReturnAndMemberBenchmark(t *testing.T) {
	ret := 0.10
	items := []store.SectorETFRow{{Code: "512480", Category: "硬科技", Ret20D: &ret}}
	holdings := []store.PortfolioItem{
		{Kind: store.SecStock, Code: "600519", Weight: 0.4},
		{Kind: store.SecStock, Code: "000001", Weight: 0.3}, // 无映射 → 其他
		{Kind: store.SecFund, Code: "512480", Weight: 0.3},
	}
	tdx := map[string]string{"600519": "酿酒"}
	stockRet := map[string]float64{"600519": 0.05, "000001": -0.02}
	boardRet := map[string]float64{"酿酒": 0.02}
	rows, benchmark := computeBrinson(items, holdings, tdx, stockRet, boardRet)
	byCategory := map[string]brinsonRow{}
	for _, row := range rows {
		byCategory[row.Category] = row
	}
	row := byCategory["酿酒"]
	if math.Abs(row.PortfolioReturn-0.05) > 1e-12 {
		t.Fatalf("个股组合收益应为自身 20 日收益 0.05：%+v", row)
	}
	if math.Abs(row.BenchmarkReturn-0.02) > 1e-12 || row.BenchmarkReturnSource != "tdx_members" {
		t.Fatalf("TDX 行业基准应为成分等权收益 0.02（tdx_members）：%+v", row)
	}
	if math.Abs(row.AllocationEffect-0.4*(0.02-0.10)) > 1e-12 {
		t.Fatalf("配置效应错误：%+v", row)
	}
	if row.SelectionEffect != 0 {
		t.Fatalf("基准权重 0 的类别不应有选择效应：%+v", row)
	}
	if math.Abs(row.InteractionEffect-0.4*(0.05-0.02)) > 1e-12 {
		t.Fatalf("交互效应错误：%+v", row)
	}
	if r := byCategory["其他"]; r.BenchmarkReturnSource != "benchmark" || math.Abs(r.PortfolioReturn-(-0.02)) > 1e-12 || math.Abs(r.BenchmarkReturn-benchmark) > 1e-12 {
		t.Fatalf("其他类应按个股自身收益、基准为整体基准：%+v", r)
	}
	if r := byCategory["硬科技"]; r.BenchmarkReturnSource != "etf" {
		t.Fatalf("ETF 类基准来源应为 etf：%+v", r)
	}
	var portfolioReturn, effects float64
	for _, r := range rows {
		portfolioReturn += r.PortfolioWeight * r.PortfolioReturn
		effects += r.ActiveContribution
	}
	if math.Abs(effects-(portfolioReturn-benchmark)) > 1e-9 {
		t.Fatalf("RT1 Brinson 恒等式失败：effects=%v portfolio=%v benchmark=%v", effects, portfolioReturn, benchmark)
	}
}

// RT1：TDX 行业无有效成分收益时 br 等于整体基准收益，不出现成对的假配置/交互效应；
// 个股缺自身收益时退回所属类别基准收益。
func TestBrinsonTDXIndustryWithoutMemberReturnUsesBenchmark(t *testing.T) {
	ret := 0.10
	items := []store.SectorETFRow{{Code: "512480", Category: "硬科技", Ret20D: &ret}}
	holdings := []store.PortfolioItem{{Kind: store.SecStock, Code: "600519", Weight: 1}}
	tdx := map[string]string{"600519": "酿酒"}
	// 个股与成分收益都缺：pr=br=整体基准，三种效应全 0。
	rows, benchmark := computeBrinson(items, holdings, tdx, nil, nil)
	for _, row := range rows {
		if row.Category != "酿酒" {
			continue
		}
		if math.Abs(row.BenchmarkReturn-benchmark) > 1e-12 || row.BenchmarkReturnSource != "benchmark" {
			t.Fatalf("无成分收益时 br 应为整体基准：%+v（benchmark=%v）", row, benchmark)
		}
		if row.AllocationEffect != 0 || row.SelectionEffect != 0 || row.InteractionEffect != 0 {
			t.Fatalf("无收益数据时不应出现成对假效应：%+v", row)
		}
	}
	// 个股缺自身收益、成分收益有效：退回成分等权基准。
	rows2, _ := computeBrinson(items, holdings, tdx, nil, map[string]float64{"酿酒": 0.02})
	for _, row := range rows2 {
		if row.Category == "酿酒" && (math.Abs(row.PortfolioReturn-0.02) > 1e-12 || math.Abs(row.BenchmarkReturn-0.02) > 1e-12 || row.InteractionEffect != 0) {
			t.Fatalf("缺个股收益应退回成分等权基准：%+v", row)
		}
	}
	// 个股有自身收益、成分收益无效：br=整体基准，配置效应 0，交互效应反映真实超额。
	rows3, benchmark3 := computeBrinson(items, holdings, tdx, map[string]float64{"600519": 0.05}, nil)
	for _, row := range rows3 {
		if row.Category != "酿酒" {
			continue
		}
		if math.Abs(row.BenchmarkReturn-benchmark3) > 1e-12 || row.AllocationEffect != 0 {
			t.Fatalf("成分收益无效时 br 应为整体基准且配置效应 0：%+v", row)
		}
		if math.Abs(row.InteractionEffect-(0.05-benchmark3)) > 1e-12 {
			t.Fatalf("交互效应应等于个股超额：%+v", row)
		}
	}
}
