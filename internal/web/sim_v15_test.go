package web

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

// V15：账户视图带风控额度占用；调仓预览逐笔预检并给出提交来源；事件日历可只看指定持仓。
func TestSimAccountRiskUsageAndRebalanceChecks(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	ctx := t.Context()
	now := time.Now()
	if _, err := st.UpsertPoints(ctx, ds.CNHS300Close, "fixture", []ds.Point{{Date: "2026-11-26", Value: 4000}, {Date: "2026-11-27", Value: 4100}}, now); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveStockBars(ctx, "fixture", map[string][]ds.StockBar{"600000": {{Date: "2026-11-26", Close: 10, Mult: 1}, {Date: "2026-11-27", Close: 10, Mult: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSimRiskRules(ctx, sim.RiskRules{MaxDailyBuy: 5000, MaxPositionPct: 50, MaxDailyOrders: 10}); err != nil {
		t.Fatal(err)
	}
	account, err := st.CreateSimAccount(ctx, store.SimAccount{Name: "V15", Cash: 100000, Start: "2026-11-26", Params: sim.DefaultParams()}, now)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := st.SavePortfolio(ctx, store.Portfolio{Name: "单票", Items: []store.PortfolioItem{{Kind: store.SecStock, Code: "600000", Weight: 1}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/sim/accounts/%d", account)

	// 按组合满仓调仓：买 9900 股 ≈ 99000 元，超过单日买入上限 → 预览逐笔标出拒绝原因，来源为 rebalance。
	w := do(h, http.MethodPost, path+"/rebalance", fmt.Sprintf(`{"portfolioId":%d}`, pid), cookies, "http://mt.local")
	if w.Code != http.StatusOK {
		t.Fatalf("plan: %d %s", w.Code, w.Body)
	}
	var plan struct {
		Plan   struct{ Orders []sim.Order }
		Checks []string
		Source string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Plan.Orders) != 1 || len(plan.Checks) != 1 || !strings.Contains(plan.Checks[0], "单日上限") || plan.Source != "rebalance" {
		t.Fatalf("plan = %s", w.Body)
	}
	if orders, _ := st.SimOrders(ctx, account); len(orders) != 0 {
		t.Fatalf("plan preview must not place orders: %+v", orders)
	}

	w = do(h, http.MethodPost, path+"/orders", `{"source":"manual","orders":[{"code":"600000","side":"buy","qty":300}]}`, cookies, "http://mt.local")
	if w.Code != http.StatusOK {
		t.Fatalf("place: %d %s", w.Code, w.Body)
	}
	w = do(h, http.MethodGet, path, "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("account: %d %s", w.Code, w.Body)
	}
	var view struct {
		Account   store.SimAccount
		RiskUsage sim.RiskUsage `json:"riskUsage"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	u := view.RiskUsage
	if view.Account.ID != account || u.DailyBuy != 3000 || u.DailyOrders != 1 || u.MaxDailyBuy != 5000 || u.MaxDailyOrders != 10 || u.MaxPositionPct != 50 {
		t.Fatalf("risk usage = %+v (%s)", u, w.Body)
	}
	if len(u.Positions) != 1 || u.Positions[0].Code != "600000" || math.Abs(u.Positions[0].Pct-3) > 1e-9 {
		t.Fatalf("position usage = %+v", u.Positions)
	}
}

func TestCalendarEventsScopedToCodes(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	ctx := t.Context()
	now := time.Now()
	day := now.In(ds.Shanghai).AddDate(0, 0, 3).Format(time.DateOnly)
	if err := st.ImportCorporateEvents(ctx, []store.CorporateEvent{
		{Kind: store.SecStock, Code: "600000", Type: "earnings", Date: day, Title: "持仓事件", Source: "csv"},
		{Kind: store.SecStock, Code: "000001", Type: "earnings", Date: day, Title: "别的股票", Source: "csv"},
	}, now); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Items    []map[string]any
		SyncedAt string `json:"syncedAt"`
	}
	get := func(path string) {
		t.Helper()
		w := do(h, http.MethodGet, path, "", cookies, "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		out.Items, out.SyncedAt = nil, ""
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	get("/api/calendar/events?codes=600000")
	if len(out.Items) != 1 || out.Items[0]["code"] != "600000" || out.SyncedAt == "" {
		t.Fatalf("scoped calendar = %+v", out)
	}
	get("/api/calendar/events?codes=abc")
	if len(out.Items) != 0 {
		t.Fatalf("invalid codes must not widen to every event: %+v", out.Items)
	}
}
