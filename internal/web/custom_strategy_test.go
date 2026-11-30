package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
)

func testAdminCookies(t *testing.T, handler http.Handler) []*http.Cookie {
	t.Helper()
	w := do(handler, "POST", "/api/auth/login", `{"password":"correct-horse"}`, nil, "http://mt.local")
	if w.Code != http.StatusOK || len(w.Result().Cookies()) == 0 {
		t.Fatalf("test login: %d %s", w.Code, w.Body)
	}
	return w.Result().Cookies()
}

const testStrategySpec = `{"target":{"kind":"stock","code":"600519"},"from":"2026-01-01","split":"2026-01-12","buyRules":[{"type":"roc","op":"gt","param1":1,"value":0}],"sellRules":[{"type":"roc","op":"lt","param1":1,"value":-10}],"buyStepPct":0.3}`

func TestCustomStrategyRoutes(t *testing.T) {
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	request := func(method, path, body string, want int) string {
		t.Helper()
		w := do(h, method, path, body, cookies, "http://mt.local")
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const route = "/api/custom-strategies"
	payload := `{"name":"回测策略","spec":` + testStrategySpec + `}`
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(request("POST", route, payload, 200)), &created); err != nil || created.ID <= 0 {
		t.Fatalf("create result: %+v (%v)", created, err)
	}
	if got := request("GET", route, "", 200); !strings.Contains(got, "回测策略") {
		t.Fatalf("saved strategy missing: %s", got)
	}
	path := fmt.Sprintf("%s/%d", route, created.ID)
	request("PUT", path, strings.Replace(payload, "回测策略", "更新后的策略", 1), 200)
	if got := request("GET", route, "", 200); !strings.Contains(got, "更新后的策略") {
		t.Fatalf("updated strategy missing: %s", got)
	}
	request("DELETE", path, "", 200)
	request("DELETE", path, "", 404)
	request("PUT", route+"/invalid", payload, 400)
	request("POST", route, `{"name":"无条件"}`, 400)
}

func TestCustomBacktestAndParameterDeleteRoutes(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	post := func(body string) int {
		return do(h, "POST", "/api/backtest/custom", body, cookies, "http://mt.local").Code
	}
	if post(`{}`) != 400 || post(strings.Replace(testStrategySpec, "600519", "", 1)) != 400 || post(testStrategySpec) != 400 {
		t.Fatal("expected invalid spec, empty target, and missing history to return 400")
	}
	var bars []ds.StockBar
	for i := range 25 {
		bars = append(bars, ds.StockBar{Date: time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Close: 100 + float64(i), Mult: 1})
	}
	if err := st.SaveStockBars(t.Context(), "mock", map[string][]ds.StockBar{"600519": bars}); err != nil {
		t.Fatal(err)
	}
	w := do(h, "POST", "/api/backtest/custom", testStrategySpec, cookies, "http://mt.local")
	var response struct {
		Result backtest.CustomResult `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != 200 {
		t.Fatalf("backtest: %d %s (%v)", w.Code, w.Body, err)
	}
	result := response.Result
	if result.InSample == nil || result.OutSample == nil || result.InSample.Days+result.OutSample.Days != result.Days || len(result.Marks) < 3 || len(result.Yearly) != 1 {
		t.Fatalf("backtest lacks sample split or phased entries: %+v", result)
	}
	scanReq := `{"spec":` + testStrategySpec + `,"axes":[{"field":"param1","side":"buy","rule":0,"values":[1,5]},{"field":"stopLossPct","values":[5,10,20]}]}`
	w = do(h, "POST", "/api/backtest/custom/scan", scanReq, cookies, "http://mt.local")
	var scan backtest.ScanResult
	if err := json.Unmarshal(w.Body.Bytes(), &scan); err != nil || w.Code != 200 || len(scan.Cells) != 3 || len(scan.Cells[0]) != 2 {
		t.Fatalf("parameter scan: %d %s (%v)", w.Code, w.Body, err)
	}
	now := time.Now()
	active, err := st.ActiveParams(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	if w := do(h, "DELETE", "/api/params/"+active.Version(), "", cookies, "http://mt.local"); w.Code != http.StatusBadRequest {
		t.Fatalf("active params deletion: %d %s", w.Code, w.Body)
	}
	active.SkipTPct = !active.SkipTPct
	if err := st.SaveParams(t.Context(), "临时参数", active, false, now); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "DELETE", "/api/params/"+active.Version(), "", cookies, "http://mt.local"); w.Code != http.StatusOK {
		t.Fatalf("inactive params deletion: %d %s", w.Code, w.Body)
	}
}
