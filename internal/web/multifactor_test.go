package web

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/store"
)

// 多因子回测与选股器综合打分同口径：同样的截面、同样的权重得到同样的综合得分。
func TestMultiFactorScoresMatchScreenerComposite(t *testing.T) {
	pe := []float64{8, 12, -3, 20, 15}
	roe := []float64{15, 8, 20, 5, 12}
	ret := []float64{.1, -.05, .2, 0, .05}
	var rows []store.ScreenerRow
	var stocks []backtest.MFStock
	for i := range pe {
		rows = append(rows, store.ScreenerRow{PETTM: new(pe[i]), ROE: new(roe[i]), Ret20: new(ret[i]), Ret60: new(ret[i] * 2), Vol20: new(20 + float64(i))})
		stocks = append(stocks, backtest.MFStock{PE: new(pe[i]), ROE: new(roe[i]), Ret20: new(ret[i]), Ret60: new(ret[i] * 2), Vol20: new(20 + float64(i))})
	}
	weights := map[string]float64{"value": .4, "quality": .3, "momentum": .2, "lowVol": .1}
	scoreScreenerRows(rows, weights)
	scores, _, _ := backtest.ScoreMultiFactor(stocks, weights)
	for i := range rows {
		if math.Abs(*rows[i].CompositeScore-scores[i]) > 1e-3 {
			t.Fatalf("row %d: screener %.4f vs multifactor %.4f", i, *rows[i].CompositeScore, scores[i])
		}
	}
}

func TestMultiFactorStrategyCRUDAndValidation(t *testing.T) {
	h, _ := newTestServerStore(t)
	cookies := do(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	if w := do(h, http.MethodPost, "/api/multifactor/strategies", `{"name":"x","spec":{"from":"2024-01-01","weights":{"magic":1}}}`, cookies, "http://mt.local"); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid spec status %d", w.Code)
	}
	w := do(h, http.MethodPost, "/api/multifactor/strategies", `{"name":"红利低波","spec":{"from":"2024-01-01","weights":{"dividend":60,"lowVol":40},"topN":20}}`, cookies, "http://mt.local")
	var saved store.MultiFactorStrategy
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || w.Code != http.StatusOK || saved.ID == 0 || saved.Spec.Weights["dividend"] != .6 || saved.Spec.Rebalance != "monthly" {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	w = do(h, http.MethodGet, "/api/multifactor/strategies", "", cookies, "")
	var list struct{ Items []store.MultiFactorStrategy }
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("list: %s", w.Body)
	}
	if w := do(h, http.MethodPost, "/api/sim/accounts/1/from-multifactor", `{"strategyId":99}`, cookies, "http://mt.local"); w.Code != http.StatusNotFound {
		t.Fatalf("missing strategy status %d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodDelete, "/api/multifactor/strategies/1", "", cookies, "http://mt.local"); w.Code != http.StatusOK {
		t.Fatalf("delete %d", w.Code)
	}
}

func TestCryptoStrategyWatchIsRejected(t *testing.T) {
	h, st := newTestServerStore(t)
	id, err := st.SaveCustomStrategy(t.Context(), store.CustomStrategyItem{Name: "BTC", Spec: backtest.CustomSpec{Target: backtest.CustomTarget{Kind: "crypto", Code: "BTCUSDT"}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cookies := do(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	w := do(h, http.MethodPatch, "/api/custom-strategies/"+strconv.FormatInt(id, 10)+"/watch", `{"enabled":true}`, cookies, "http://mt.local")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "收盘巡检") {
		t.Fatalf("crypto watch: %d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodPatch, "/api/custom-strategies/"+strconv.FormatInt(id, 10)+"/watch", `{"enabled":false}`, cookies, "http://mt.local"); w.Code != http.StatusOK {
		t.Fatalf("disable watch: %d", w.Code)
	}
}
