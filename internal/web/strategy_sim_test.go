package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

func TestStrategySimPreviewThenConfirmedOrders(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	now := time.Now()
	var bars []ds.StockBar
	var benchmark []ds.Point
	for i := range 20 {
		date := time.Date(2026, 1, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		bars = append(bars, ds.StockBar{Date: date, Close: 10 + float64(i)/10, Mult: 1})
		benchmark = append(benchmark, ds.Point{Date: date, Value: 4000 + float64(i)})
	}
	if err := st.SaveStockBars(t.Context(), "mock", map[string][]ds.StockBar{"600519": bars}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPoints(t.Context(), ds.CNHS300Close, "csindex", benchmark, now); err != nil {
		t.Fatal(err)
	}
	id, err := st.CreateSimAccount(t.Context(), store.SimAccount{Name: "策略模拟盘", Cash: 100000, Start: "2026-01-01", Params: sim.DefaultParams()}, now)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/sim/accounts/%d/from-strategy", id)
	body := `{"spec":` + testStrategySpec
	request := func(payload string) (int, []byte) {
		r := do(h, "POST", path, payload, cookies, "http://mt.local")
		return r.Code, r.Body.Bytes()
	}
	code, raw := request(body + `}`)
	var preview struct {
		Plan    job.RebalancePlan `json:"plan"`
		Confirm string            `json:"confirm"`
	}
	if err := json.Unmarshal(raw, &preview); err != nil || code != http.StatusOK || len(preview.Plan.Orders) != 1 || preview.Confirm == "" || int64(preview.Plan.Orders[0].Qty)%100 != 0 {
		t.Fatalf("preview: %d %s (%v)", code, raw, err)
	}
	if orders, _ := st.SimOrders(t.Context(), id); len(orders) != 0 {
		t.Fatalf("preview placed orders: %+v", orders)
	}
	if code, _ := request(body + `,"confirm":"wrong"}`); code != http.StatusConflict {
		t.Fatalf("stale preview returned %d", code)
	}
	confirmation := body + `,"confirm":"` + preview.Confirm + `"}`
	if code, raw := request(confirmation); code != http.StatusOK {
		t.Fatalf("confirmed strategy order: %d %s", code, raw)
	}
	if code, _ := request(confirmation); code == http.StatusOK {
		t.Fatal("duplicate confirmation succeeded")
	}
	orders, err := st.SimOrders(t.Context(), id)
	if err != nil || len(orders) != 1 || orders[0].Source != "strategy" || orders[0].Status != sim.StatusPending {
		t.Fatalf("stored orders: %+v (%v)", orders, err)
	}

	params := sim.DefaultParams()
	params.MaxOrderAmount = 1000
	limitedID, err := st.CreateSimAccount(t.Context(), store.SimAccount{Name: "限额策略模拟盘", Cash: 100000, Start: "2026-01-01", Params: params}, now)
	if err != nil {
		t.Fatal(err)
	}
	limitedPath := fmt.Sprintf("/api/sim/accounts/%d/from-strategy", limitedID)
	denied := do(h, http.MethodPost, limitedPath, body+`}`, cookies, "http://mt.local")
	if denied.Code != http.StatusBadRequest || !strings.Contains(denied.Body.String(), "超过上限 1000 元") {
		t.Fatalf("risk-limited strategy preview: %d %s", denied.Code, denied.Body)
	}
	orders, err = st.SimOrders(t.Context(), limitedID)
	if err != nil || len(orders) != 0 {
		t.Fatalf("orders after risk rejection: %+v (%v)", orders, err)
	}
}
