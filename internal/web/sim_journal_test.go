package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

func TestSimReviewAuthorizesFilledOrderInAccount(t *testing.T) {
	h, st := newTestServerStore(t)
	ctx, now := context.Background(), time.Now()
	newAccount := func() int64 {
		id, err := st.CreateSimAccount(ctx, store.SimAccount{Name: "复盘", Cash: 10000, Start: "2026-01-01", Params: sim.DefaultParams()}, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id, other := newAccount(), newAccount()
	ids, err := st.InsertSimOrders(ctx, id, []sim.Order{{Code: "510300"}, {Code: "510300"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSimOrders(ctx, []sim.Order{{ID: ids[0], Status: sim.StatusFilled}}, now); err != nil {
		t.Fatal(err)
	}
	path := func(account, order int64) string {
		return fmt.Sprintf("/api/sim/accounts/%d/orders/%d/review", account, order)
	}
	login := do(h, "POST", "/api/auth/login", `{"password":"correct-horse"}`, nil, "http://mt.local")
	for _, tc := range []struct {
		path, body string
		cookies    []*http.Cookie
		want       int
	}{
		{path(id, ids[0]), `{"note":"test"}`, nil, 401},
		{path(other, ids[0]), `{"note":"test"}`, login.Result().Cookies(), 404},
		{path(id, ids[1]), `{"note":"test"}`, login.Result().Cookies(), 404},
		{path(id, ids[0]), `{"tags":["` + strings.Repeat("长", 25) + `"]}`, login.Result().Cookies(), 400},
		{path(id, ids[0]), `{"tags":["1","2","3","4","5","6","7","8","9"]}`, login.Result().Cookies(), 400},
		{path(id, ids[0]), `{"note":"` + strings.Repeat("长", 2001) + `"}`, login.Result().Cookies(), 400},
		{path(id, ids[0]), `{"tags":[" 信号 ","信号"]}`, login.Result().Cookies(), 204},
		{path(id, ids[0]), `{"note":"  分批止盈 "}`, login.Result().Cookies(), 204},
	} {
		if got := do(h, "PATCH", tc.path, tc.body, tc.cookies, "http://mt.local"); got.Code != tc.want {
			t.Fatalf("%s got %d want %d: %s", tc.path, got.Code, tc.want, got.Body)
		}
	}
	orders, err := st.SimOrders(ctx, id)
	if err != nil || len(orders) != 2 || orders[0].ReviewTags != "信号" || orders[0].ReviewNote != "分批止盈" || orders[1].ReviewNote != "" {
		t.Fatalf("orders: %+v err: %v", orders, err)
	}
}
