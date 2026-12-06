package indicator

import (
	"fmt"
	"math"
	"testing"
)

func cyqNear(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// 期望值由 SKILL §4.6 参考实现的逐行 Python 转写独立计算（data/scratch 中的 cyq_ref.py，不入库）。
func TestCYQMatchesReference(t *testing.T) {
	var bars []CYQBar
	for i := 0; i < 60; i++ {
		c := 10 + 3*math.Sin(float64(i)/7) + float64(i)*0.05
		bars = append(bars, CYQBar{Date: fmt.Sprintf("2026-%02d-%02d", 1+i/28, 1+i%28), High: c * 1.03, Low: c * 0.97, Close: c, TurnoverPct: 1.5 + float64(i%5)*0.7})
	}
	// 打乱顺序：实现必须自行按日期升序
	bars[0], bars[59] = bars[59], bars[0]
	r, err := CYQ(bars, CYQOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0.846106858, 12.177797702, 8.745145675, 15.765589327, 9.576124784, 15.479107671, 9.992819510}
	got := []float64{r.ProfitRatio, r.AvgCost, r.Cost90Low, r.Cost90High, r.Cost70Low, r.Cost70High, r.PeakPrice}
	for i := range want {
		if !cyqNear(got[i], want[i], 1e-6) {
			t.Fatalf("idx %d got %.9f want %.9f (all=%v)", i, got[i], want[i], got)
		}
	}
	// 硬约束
	if r.ProfitRatio < 0 || r.ProfitRatio > 1 || r.Cost90Low > r.Cost70Low || r.Cost90High < r.Cost70High || r.Concentration90 <= r.Concentration70 {
		t.Fatalf("hard constraints violated: %+v", r)
	}
	if r.Days != 60 || r.AsOf != bars[0].Date || len(r.Buckets) == 0 || len(r.Buckets) > 60 {
		t.Fatalf("meta %+v", r)
	}
	s := 0.0
	for _, b := range r.Buckets {
		s += b.Weight
	}
	if !cyqNear(s, 1, 1e-9) {
		t.Fatalf("buckets sum %v", s)
	}
}

// 首日播种：两个 1% 换手日（价 10 和 100），约 99% 筹码仍在 10 附近（不能算成 50/50）。
func TestCYQSeedsFirstDay(t *testing.T) {
	r, err := CYQ([]CYQBar{
		{Date: "2026-01-01", High: 10, Low: 10, Close: 10, TurnoverPct: 1},
		{Date: "2026-01-02", High: 100, Low: 100, Close: 100, TurnoverPct: 1},
	}, CYQOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ProfitRatio < 0.999 || r.AvgCost > 11.5 || r.PeakPrice > 12 {
		t.Fatalf("seed: %+v", r)
	}
}

// 一字板、振幅窄于网格步长、换手率夹到 [0,1]。
func TestCYQEdgeCases(t *testing.T) {
	// 第二日 200% 换手被夹到 100%：全部筹码换成第二日（窄幅，落在网格步长之间）
	r, err := CYQ([]CYQBar{
		{Date: "2026-01-01", High: 20, Low: 10, Close: 15, TurnoverPct: 1},
		{Date: "2026-01-02", High: 12.0001, Low: 12, Close: 12, TurnoverPct: 200},
	}, CYQOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !cyqNear(r.AvgCost, 12, 0.05) || !cyqNear(r.PeakPrice, 12, 0.05) || r.ProfitRatio < 0.99 {
		t.Fatalf("clamp/narrow: %+v", r)
	}
	// 负换手夹到 0：分布保持首日
	r2, err := CYQ([]CYQBar{
		{Date: "2026-01-01", High: 11, Low: 9, Close: 10, TurnoverPct: 5},
		{Date: "2026-01-02", High: 31, Low: 29, Close: 30, TurnoverPct: -50},
	}, CYQOptions{})
	if err != nil || !cyqNear(r2.AvgCost, 10, 0.05) {
		t.Fatalf("negative turnover: %+v %v", r2, err)
	}
	if _, err := CYQ([]CYQBar{{Date: "x", High: 0, Low: 0, Close: 0}}, CYQOptions{}); err == nil {
		t.Fatal("无有效行应报错")
	}
	if _, err := CYQ([]CYQBar{{Date: "x", High: 1, Low: 1, Close: 1, TurnoverPct: math.NaN()}}, CYQOptions{}); err == nil {
		t.Fatal("换手缺失应跳过并报错")
	}
	// 一字板单日
	r3, err := CYQ([]CYQBar{{Date: "a", High: 5, Low: 5, Close: 5, TurnoverPct: 3}}, CYQOptions{})
	if err != nil || !cyqNear(r3.PeakPrice, 5, 0.01) || r3.ProfitRatio < 0.99 {
		t.Fatalf("limit board: %+v %v", r3, err)
	}
}
