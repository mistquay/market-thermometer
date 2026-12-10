package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

func TestScreenerRankWeightsAndMissingInputs(t *testing.T) {
	weights, err := parseScreenerWeights(`{"value":60,"quality":20}`)
	if err != nil || weights["value"] != .75 || weights["quality"] != .25 {
		t.Fatalf("weights: %v (%v)", weights, err)
	}
	rows := []store.ScreenerRow{
		{PETTM: new(10.0), PB: new(.7), ROE: new(20.0), DebtRatio: new(20.0)},
		{PETTM: new(20.0), ROE: new(10.0), DebtRatio: new(40.0)},
		{PETTM: new(-10.0)},
	}
	scoreScreenerRows(rows, weights)
	for i, want := range []float64{81.25, 18.75, 50} {
		if rows[i].CompositeScore == nil || *rows[i].CompositeScore != want || rows[i].FactorScores["momentum"] != 50 {
			t.Fatalf("row %d score = %+v, want %v", i, rows[i], want)
		}
	}
	for _, input := range []string{`{"value":0}`, `{"quality":-1}`, `{"quality":101}`, `{"unknown":1}`, `{"value":"x"}`, `null`} {
		if _, err := parseScreenerWeights(input); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}

func TestScreenerRankSortsAllCandidatesBeforeApplyingTheLimit(t *testing.T) {
	h, st := newTestServerStore(t)
	ctx := t.Context()
	now := time.Now()
	day := "2026-11-30"
	for _, input := range []struct {
		code string
		pe   float64
	}{{"600001", 20}, {"600002", 10}, {"600003", 10}} {
		if err := st.UpsertStockList(ctx, []ds.Stock{{Code: input.code, Kind: ds.KindStock}}, now); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveStockBars(ctx, "fixture", map[string][]ds.StockBar{input.code: {{Date: day, Close: 10, Mult: 1}}}); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveStockExt(ctx, map[string][]ds.StockExt{input.code: {{Date: day, PETTM: &input.pe}}}); err != nil {
			t.Fatal(err)
		}
	}
	cookies := do(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	w := do(h, http.MethodGet, "/api/screener?limit=2&desc=0&sort=close&factorWeights="+url.QueryEscape(`{"value":100}`), "", cookies, "")
	var result struct {
		Total int
		Items []store.ScreenerRow
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK || result.Total != 3 || len(result.Items) != 2 {
		t.Fatalf("rank response: %d %s (%v)", w.Code, w.Body, err)
	}
	if !slices.Equal([]string{result.Items[0].Code, result.Items[1].Code}, []string{"600002", "600003"}) {
		t.Fatalf("expected lower PE followed by code order: %s", w.Body)
	}
	// V13：估值与股息率覆盖随结果返回；测试环境没有估值数据源。
	var coverage struct {
		ValuationCoverage struct{ Covered, Total int }
		DividendCoverage  struct{ Covered, Total int }
		ValuationSource   *bool
	}
	if err := json.Unmarshal(w.Body.Bytes(), &coverage); err != nil || coverage.ValuationCoverage.Covered != 3 || coverage.ValuationCoverage.Total != 3 ||
		coverage.DividendCoverage.Covered != 0 || coverage.DividendCoverage.Total != 3 || coverage.ValuationSource == nil || *coverage.ValuationSource {
		t.Fatalf("coverage: %+v (%v) %s", coverage, err, w.Body)
	}
	w = do(h, http.MethodGet, "/api/screener?factorWeights="+url.QueryEscape(`{"value":0}`), "", cookies, "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("zero-weight status: %d", w.Code)
	}
}

func TestBulkWatchValidatesAllItemsAndIsIdempotent(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := do(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	post := func(body string) (int, string) {
		w := do(h, http.MethodPost, "/api/stocks/watch/bulk", body, cookies, "http://mt.local")
		return w.Code, w.Body.String()
	}
	if status, _ := post(`[{"kind":"stock","code":"600001"},{"kind":"stock","code":"err"}]`); status != http.StatusBadRequest {
		t.Fatalf("invalid item status: %d", status)
	}
	if items, err := st.StockWatched(t.Context()); err != nil || len(items) != 0 {
		t.Fatalf("invalid batch partially wrote watches: %v (%v)", items, err)
	}
	const valid = `[{"kind":"stock","code":"600001"},{"kind":"fund","code":"510300"}]`
	if status, body := post(valid); status != http.StatusOK || body != "{\"added\":2}\n" {
		t.Fatalf("add watches: %d %s", status, body)
	}
	if status, body := post(valid); status != http.StatusOK || body != "{\"added\":0}\n" {
		t.Fatalf("repeat watches: %d %s", status, body)
	}
}
