package store

import (
	"context"
	"math"
	"testing"

	ds "market-thermometer/internal/datasource"
)

// 多因子截面在两种分析引擎下口径一致：估值取窗口内最新的非空值，20 日波动率为总体方差年化。
func TestMultiFactorCrossSectionLatestValuationAndVol20(t *testing.T) {
	st := openFactorStore(t)
	ctx := context.Background()
	upsertKinds(t, st, map[string]string{"600001": "stock"})
	bars := make([]factorBar, 100)
	for i := range bars {
		bars[i] = factorBar{close: 10 + 0.3*math.Sin(float64(i)) + float64(i)*0.01, mult: 1}
	}
	insertFactorBars(t, st, "600001", bars, 0)
	var ext []ds.StockExt
	for i := 85; i < 100; i++ {
		e := ds.StockExt{Date: intDate(factorDay(i)), Open: bars[i].close, High: bars[i].close, Low: bars[i].close, Amount: 1e6}
		if i%3 != 0 { // 最后一天（i=99）pe 为空，应取 i=98
			e.PETTM = new(float64(i))
		}
		if i == 90 { // pb 只有一天有值，应取 i=90
			e.PB = new(float64(i) / 10)
		}
		ext = append(ext, e)
	}
	if err := st.SaveStockExt(ctx, map[string][]ds.StockExt{"600001": ext}); err != nil {
		t.Fatal(err)
	}

	date := intDate(factorDay(99))
	got, err := st.MultiFactorSource(intDate(factorDay(0)), date).CrossSection(ctx, date)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("截面应只有 1 只股票：%+v", got)
	}
	s := got[0]
	if !s.Traded || s.Close != bars[99].close {
		t.Fatalf("traded=%v close=%v", s.Traded, s.Close)
	}
	if s.PE == nil || *s.PE != 98 {
		t.Fatalf("PE 应取最新非空值 98：%v", s.PE)
	}
	if s.PB == nil || *s.PB != 9 {
		t.Fatalf("PB 应取最新非空值 9：%v", s.PB)
	}
	var sum float64
	for i := 80; i < 100; i++ {
		r := bars[i].close/bars[i-1].close - 1
		sum += r
	}
	mean := sum / 20
	variance := 0.0
	for i := 80; i < 100; i++ {
		d := bars[i].close/bars[i-1].close - 1 - mean
		variance += d * d
	}
	want := math.Sqrt(variance/20*242) * 100
	if s.Vol20 == nil || math.Abs(*s.Vol20-want) > 1e-6*want {
		t.Fatalf("Vol20=%v want %v", s.Vol20, want)
	}
	if want20 := bars[99].close/bars[79].close - 1; s.Ret20 == nil || math.Abs(*s.Ret20-want20) > 1e-12 {
		t.Fatalf("Ret20=%v want %v", s.Ret20, want20)
	}
}
