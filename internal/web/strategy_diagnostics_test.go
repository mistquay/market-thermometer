package web

import (
	"encoding/json"
	"math"
	"net/http"
	"testing"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
)

func TestStrategyDiagnosticsEndpointRunsSingleAssetAndRotation(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, ds.Shanghai)
	prices := map[string][]ds.StockBar{}
	for i := range 160 {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		for j, code := range []string{"600000", "510300", "159915"} {
			prices[code] = append(prices[code], ds.StockBar{Date: date, Close: 100 + 10*math.Sin(float64(i)/5+float64(j)), Mult: 1})
		}
	}
	if err := st.SaveStockBars(t.Context(), "fixture", prices); err != nil {
		t.Fatal(err)
	}
	const path = "/api/backtest/custom/diagnostics"
	for _, body := range []string{
		`{"spec":{"target":{"kind":"stock","code":"600000"},"from":"2025-01-01","buyRules":[{"type":"roc","op":"gt","param1":2}],"sellRules":[{"type":"roc","op":"lt","param1":2}]},"config":{"axis":{"field":"stopLossPct","values":[5,10]},"trainMonths":2,"testMonths":1,"stepMonths":1,"runs":500}}`,
		`{"spec":{"rotation":{"universe":["510300","159915"],"lookback":10,"factor":"roc","frequency":"days","every":5,"top":1,"weighting":"equal","filter":"none","from":"2025-01-01"}},"config":{"axis":{"field":"lookback","values":[5,15]},"trainMonths":2,"testMonths":1,"stepMonths":1,"runs":500}}`,
	} {
		var out backtest.DiagnosticsResult
		w := do(h, http.MethodPost, path, body, cookies, "http://mt.local")
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK || len(out.Walk.Windows) < 3 || out.MonteCarlo == nil || out.MonteCarlo.Runs != 500 {
			t.Fatalf("diagnostics response: %d %s (%v)", w.Code, w.Body, err)
		}
		if out.Walk.Windows[0].TrainTo >= out.Walk.Windows[0].TestFrom {
			t.Fatalf("train/test overlap: %+v", out.Walk.Windows[0])
		}
	}
}
