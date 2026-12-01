package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

func TestComboBacktestMixesThreeLocalStrategyTypes(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	start := time.Date(2025, 12, 27, 0, 0, 0, 0, time.UTC)
	ctx, now := t.Context(), time.Now()
	var close []ds.Point
	bars := map[string][]ds.StockBar{}
	for i := range 50 {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		close = append(close, ds.Point{Date: date, Value: 3000 + float64(10*i+(i%3)*11)})
		for k, code := range []string{"600519", "510300", "159915"} {
			bars[code] = append(bars[code], ds.StockBar{Date: date, Close: 100 + float64(i+(i%4)*k), Mult: 1})
		}
	}
	if _, err := st.UpsertPoints(ctx, ds.CNHS300Close, "csindex", close, now); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveStockBars(ctx, "test", bars); err != nil {
		t.Fatal(err)
	}
	var spec backtest.CustomSpec
	if err := json.Unmarshal([]byte(testStrategySpec), &spec); err != nil {
		t.Fatal(err)
	}
	custom, err := st.SaveCustomStrategy(ctx, store.CustomStrategyItem{Name: "自定义", Spec: spec}, now)
	if err != nil {
		t.Fatal(err)
	}
	rotation, err := st.SaveCustomStrategy(ctx, store.CustomStrategyItem{Name: "轮动", Spec: backtest.CustomSpec{Rotation: &backtest.RotationSpec{
		Universe: []string{"510300", "159915"}, From: "2026-01-05", Lookback: 3, Factor: "roc", Frequency: "weekly", Top: 1, Weighting: "equal", Filter: "none",
	}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	req := fmt.Sprintf(`{"members":[{"thermo":"hold"},{"strategyId":%d},{"strategyId":%d}],"weights":[2,1,1],"rebalance":"fixed","period":{"split":"2026-01-20"}}`, custom, rotation)
	const path = "/api/backtest/combo"
	if w := do(h, "POST", path, req, nil, "http://mt.local"); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized response = %d", w.Code)
	}
	w := do(h, "POST", path, req, cookies, "http://mt.local")
	var result backtest.ComboResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || len(result.Members) != 3 || len(result.Dates) < 10 ||
		result.Dates[0] != "2026-01-05" || result.InSample == nil || result.OutSample == nil || result.InitialWeights[0] != .5 {
		t.Fatalf("status=%d body=%s err=%v", w.Code, w.Body, err)
	}
}
