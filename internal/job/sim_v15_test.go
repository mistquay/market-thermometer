package job

import (
	"math"
	"strings"
	"testing"

	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

// 调仓预览的逐笔预检与真正提交走同一个 checkSimOrders：预检说会被拒的那笔，提交时也被拒；预检不写库、不留审计。
func TestPreviewSimOrderChecksMatchesPlace(t *testing.T) {
	r, now, _ := simFollowFixture(t)
	ctx := t.Context()
	hub := r.runtime(ctx).hub
	id, err := r.store.CreateSimAccount(ctx, store.SimAccount{Name: "preview", Cash: 100000, Start: "2026-11-30", Params: sim.DefaultParams()}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.store.SaveSimRiskRules(ctx, sim.RiskRules{MaxDailyBuy: 5000}); err != nil {
		t.Fatal(err)
	}
	orders := []sim.Order{{Code: "600000", Side: sim.Buy, Qty: 300}, {Code: "600000", Side: sim.Buy, Qty: 200}} // 3150 通过；累计 5250 超限
	checks, err := PreviewSimOrderChecks(ctx, r.store, hub, r.mkt, id, orders, "rebalance", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) != 2 || checks[0] != "" || !strings.Contains(checks[1], "单日上限") {
		t.Fatalf("checks = %q", checks)
	}
	if orders[0].Kind != "" || orders[0].Source != "" {
		t.Fatalf("preview must not mutate the caller's orders: %+v", orders[0])
	}
	if got, _ := r.store.SimOrders(ctx, id); len(got) != 0 {
		t.Fatalf("preview inserted orders: %+v", got)
	}
	if audits, _ := r.store.RecentAudits(ctx, "sim.risk.reject", 10); len(audits) != 0 {
		t.Fatalf("preview wrote risk audits: %+v", audits)
	}
	if _, err := PlaceSimOrders(ctx, r.store, hub, r.mkt, id, orders, "rebalance", now); err == nil || !strings.Contains(err.Error(), "第 2 笔") || strings.Contains(err.Error(), "第 1 笔") {
		t.Fatalf("place should reject exactly the order the preview flagged: %v", err)
	}
	if _, err := PlaceSimOrders(ctx, r.store, hub, r.mkt, id, orders[:1], "rebalance", now); err != nil {
		t.Fatalf("order the preview passed should be accepted: %v", err)
	}
}

func TestAdviceTargetsScalesHoldingsOrUsesProxy(t *testing.T) {
	empty := AdviceTargets(sim.State{Equity: 100000, Cash: 100000}, 0.8, "510300")
	if len(empty) != 1 || empty[0].Code != "510300" || empty[0].Weight != 0.8 {
		t.Fatalf("empty account targets = %+v", empty)
	}
	st := sim.State{Equity: 100000, Positions: []sim.Position{
		{Code: "600000", Kind: "stock", Value: 30000},
		{Code: "510300", Kind: "fund", Value: 10000},
		{Code: "000001", Kind: "stock", Value: 0}, // 没有估值的持仓不参与缩放
	}}
	got := AdviceTargets(st, 0.6, "159915")
	if len(got) != 2 || got[0].Code != "600000" || got[1].Code != "510300" {
		t.Fatalf("holding targets = %+v", got)
	}
	if math.Abs(got[0].Weight-0.45) > 1e-12 || math.Abs(got[1].Weight-0.15) > 1e-12 {
		t.Fatalf("holdings should keep their mix and sum to the advice: %+v", got)
	}
	if over := AdviceTargets(st, 1.7, "510300"); math.Abs(over[0].Weight+over[1].Weight-1) > 1e-12 {
		t.Fatalf("advice weight must be clamped to 100%%: %+v", over)
	}
}

func TestWatchCodesIncludeSimHoldings(t *testing.T) {
	r, now, _ := simFollowFixture(t)
	ctx := t.Context()
	id, err := r.store.CreateSimAccount(ctx, store.SimAccount{Name: "held", Cash: 100000, Start: "2026-11-30", Params: sim.DefaultParams()}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.InsertSimOrders(ctx, id, []sim.Order{
		{Code: "600000", Kind: "stock", Side: sim.Buy, Qty: 100, PlacedDate: "2026-11-30", Source: "manual", Status: sim.StatusPending},
		{Code: "510300", Kind: "fund", Side: sim.Buy, Qty: 100, PlacedDate: "2026-11-30", Source: "manual", Status: sim.StatusPending},
		{Code: "510300", Kind: "fund", Side: sim.Sell, Qty: 100, PlacedDate: "2026-11-30", Source: "manual", Status: sim.StatusPending},
	}, now); err != nil {
		t.Fatal(err)
	}
	orders, _ := r.store.SimOrders(ctx, id)
	// 510300 买入与卖出都已成交 → 已清仓；600000 买入已成交 → 持有。
	orders[0].Status, orders[1].Status, orders[2].Status = sim.StatusFilled, sim.StatusFilled, sim.StatusFilled
	if err := r.store.UpdateSimOrders(ctx, orders, now); err != nil {
		t.Fatal(err)
	}
	codes, err := WatchCodes(ctx, r.store)
	if err != nil {
		t.Fatal(err)
	}
	if codes["600000"] != store.SecStock {
		t.Fatalf("sim holding missing from watch codes: %v", codes)
	}
	if _, ok := codes["510300"]; ok {
		t.Fatalf("closed sim position should not be in scope: %v", codes)
	}
}
