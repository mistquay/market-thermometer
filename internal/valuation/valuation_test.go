package valuation

import (
	"math"
	"testing"

	ds "market-thermometer/internal/datasource"
)

func f(v float64) *float64 { return &v }

func near(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-6*math.Max(1, math.Abs(want)) {
		if got == nil {
			t.Fatalf("%s = nil, want %v", name, want)
		}
		t.Fatalf("%s = %v, want %v", name, *got, want)
	}
}

func isNil(t *testing.T, name string, got *float64) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s = %v, want nil", name, *got)
	}
}

// 送转除权日起按比例放大股本，次日的“送配股上市”记录给出绝对值；除权当天市值不能“腰斩”。
func TestComputeSharesBonusExDate(t *testing.T) {
	shares := []ds.ShareChange{
		{Date: "2015-01-05", Total: 1000, Float: 800},
		{Date: "2015-07-17", Bonus: 1}, // 10 转 10
		{Date: "2015-07-20", Total: 2000, Float: 1600},
	}
	bars := []Bar{{20150716, 20}, {20150717, 10}, {20150720, 10.5}}
	rows := Compute(bars, shares, nil)
	near(t, "before", rows[0].TotalMV, 20000)
	near(t, "ex-date total", rows[1].TotalMV, 20000)
	near(t, "ex-date float", rows[1].FloatMV, 16000)
	near(t, "listed", rows[2].TotalMV, 21000)
}

// 股本记录早于除权日（登记在先）且已体现扩股时，除权日不再重复放大。
func TestComputeBonusAlreadyRegistered(t *testing.T) {
	shares := []ds.ShareChange{
		{Date: "2015-01-05", Total: 1000, Float: 1000},
		{Date: "2015-07-15", Total: 1500, Float: 1500},
		{Date: "2015-07-17", Bonus: 0.5},
	}
	rows := Compute([]Bar{{20150717, 10}}, shares, nil)
	near(t, "total", rows[0].TotalMV, 15000)
}

// 财报自公告日次日起可用；PE(TTM) = 最新累计 + 上年年报 − 上年同期；PB 用最近一期归母净资产。
func TestComputePointInTimeTTM(t *testing.T) {
	shares := []ds.ShareChange{{Date: "2020-01-01", Total: 100, Float: 100}}
	reports := []ds.FinReport{
		{Period: "2023-09-30", Published: "2023-10-28", NetProfitParent: f(30), EquityParent: f(500)},
		{Period: "2023-12-31", Published: "2024-03-30", NetProfitParent: f(40), EquityParent: f(520)},
		{Period: "2024-03-31", Published: "2024-04-25", NetProfitParent: f(12), EquityParent: f(530)},
		{Period: "2024-09-30", Published: "2024-10-30", NetProfitParent: f(36), EquityParent: f(560)},
	}
	bars := []Bar{
		{20240329, 10}, // 年报尚未公告：最新是 2023 三季报，缺 2022 数据，回看一年内也凑不出 TTM
		{20240330, 10}, // 公告当天仍不可用
		{20240401, 10}, // 年报可用：TTM = 40
		{20240426, 10}, // 一季报可用：TTM = 12 + 40 − Q1(2023)，没有 2023 一季报，退回年报 40
		{20241031, 10}, // 三季报可用：TTM = 36 + 40 − 30 = 46
	}
	rows := Compute(bars, shares, reports)
	isNil(t, "pe before annual", rows[0].PETTM)
	near(t, "pb before annual", rows[0].PB, 1000.0/500)
	isNil(t, "pe on publish day", rows[1].PETTM)
	near(t, "pe after annual", rows[2].PETTM, 1000.0/40)
	near(t, "pb after annual", rows[2].PB, 1000.0/520)
	near(t, "pe after q1 falls back to annual", rows[3].PETTM, 1000.0/40)
	near(t, "pb after q1", rows[3].PB, 1000.0/530)
	near(t, "pe after q3", rows[4].PETTM, 1000.0/46)
}

// 亏损（TTM ≤ 0）时 PE 为空并标记 Loss；净资产 ≤ 0 时 PB 为空。
func TestComputeLossAndNegativeEquity(t *testing.T) {
	shares := []ds.ShareChange{{Date: "2020-01-01", Total: 100, Float: 50}}
	reports := []ds.FinReport{{Period: "2023-12-31", Published: "2024-04-20", NetProfitParent: f(-5), EquityParent: f(-1)}}
	rows := Compute([]Bar{{20240422, 3}}, shares, reports)
	isNil(t, "pe", rows[0].PETTM)
	isNil(t, "pb", rows[0].PB)
	if !rows[0].Loss {
		t.Fatal("loss flag")
	}
	near(t, "mv", rows[0].TotalMV, 300)
	near(t, "float", rows[0].FloatMV, 150)
}

// 公告日缺失或异常时按法定披露截止日处理；没有股本记录时用财报期末总股本算总市值（流通市值为空）。
func TestComputeDeadlineAndShareFallback(t *testing.T) {
	if got := EffectiveDate("2023-12-31", ""); got != 20240430 {
		t.Fatalf("annual deadline: %d", got)
	}
	if got := EffectiveDate("2024-06-30", "2024-05-01"); got != 20240831 {
		t.Fatalf("published before period end: %d", got)
	}
	if got := EffectiveDate("2024-09-30", "2024-10-20"); got != 20241020 {
		t.Fatalf("published: %d", got)
	}
	reports := []ds.FinReport{{Period: "2023-12-31", NetProfitParent: f(10), EquityParent: f(100), TotalShares: f(50)}}
	rows := Compute([]Bar{{20240430, 2}, {20240506, 2}}, nil, reports)
	isNil(t, "mv before deadline", rows[0].TotalMV)
	near(t, "mv from report shares", rows[1].TotalMV, 100)
	isNil(t, "float without share records", rows[1].FloatMV)
	near(t, "pe", rows[1].PETTM, 10)
}
