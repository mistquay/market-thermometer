package job

import (
	"strings"
	"testing"

	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

func TestSimHaltRejectsAutoFollowAndBuysButAllowsManualSell(t *testing.T) {
	r, now, strategy := simFollowFixture(t)
	ctx := t.Context()
	if err := r.store.SaveSimRiskRules(ctx, sim.RiskRules{Halted: true, HaltReason: "回撤过大"}); err != nil {
		t.Fatal(err)
	}
	id := createFollowAccount(t, r, now, strategy, store.SimFollowAuto, 0)
	r.followSimAccounts(ctx, now)
	if orders, err := r.store.SimOrders(ctx, id); err != nil || len(orders) != 0 {
		t.Fatalf("halted account still followed: %v, %v", orders, err)
	}
	proposals, err := r.store.SimProposals(ctx, id)
	if err != nil || len(proposals) != 1 || proposals[0].Status != "rejected" || !strings.Contains(proposals[0].Reason, "全局熔断") {
		t.Fatalf("halt rejection not recorded on proposal: %+v, %v", proposals, err)
	}
	audits, err := r.store.RecentAudits(ctx, "sim.risk.reject", 10)
	if err != nil || len(audits) != 1 || audits[0].Detail["source"] != "strategy" {
		t.Fatalf("risk rejection not audited: %+v, %v", audits, err)
	}

	// 人工买入同样被拒；解除熔断后可以买入，再次熔断时人工卖出降仓仍允许。
	manual := []sim.Order{{Code: "600000", Side: sim.Buy, Qty: 100}}
	if _, err := PlaceSimOrders(ctx, r.store, r.runtime(ctx).hub, r.mkt, id, manual, "manual", now); err == nil || !strings.Contains(err.Error(), "全局熔断") {
		t.Fatalf("manual buy during halt: %v", err)
	}
	if err := r.store.SaveSimRiskRules(ctx, sim.RiskRules{}); err != nil {
		t.Fatal(err)
	}
	if _, err := PlaceSimOrders(ctx, r.store, r.runtime(ctx).hub, r.mkt, id, manual, "manual", now.AddDate(0, 0, -1)); err != nil {
		t.Fatalf("buy after halt lifted: %v", err)
	}
	if err := r.store.SaveSimRiskRules(ctx, sim.RiskRules{Halted: true}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadSim(ctx, r.store, r.runtime(ctx).hub, r.mkt, id, nil, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	sell := []sim.Order{{Code: "600000", Side: sim.Sell, Qty: 100}}
	if _, err := PlaceSimOrders(ctx, r.store, r.runtime(ctx).hub, r.mkt, id, sell, "manual", now.AddDate(0, 0, 1)); err != nil {
		t.Fatalf("manual sell during halt should be allowed: %v", err)
	}
	if _, err := PlaceSimOrders(ctx, r.store, r.runtime(ctx).hub, r.mkt, id, sell, "strategy", now.AddDate(0, 0, 1)); err == nil {
		t.Fatal("strategy sell during halt accepted")
	}
}

func TestSimRiskDailyLimitsUseStoredRules(t *testing.T) {
	r, now, _ := simFollowFixture(t)
	ctx := t.Context()
	id, err := r.store.CreateSimAccount(ctx, store.SimAccount{Name: "limits", Cash: 100000, Start: "2026-11-30", Params: sim.DefaultParams()}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.store.SaveSimRiskRules(ctx, sim.RiskRules{MaxDailyOrders: 2, MaxDailyBuy: 5000, Blacklist: []string{"600001"}}); err != nil {
		t.Fatal(err)
	}
	place := func(qty float64) error {
		_, err := PlaceSimOrders(ctx, r.store, r.runtime(ctx).hub, r.mkt, id, []sim.Order{{Code: "600000", Side: sim.Buy, Qty: qty}}, "manual", now)
		return err
	}
	if err := place(300); err != nil { // 300 × 10.5 = 3150
		t.Fatal(err)
	}
	if err := place(200); err == nil || !strings.Contains(err.Error(), "单日上限") { // 累计 5250 > 5000
		t.Fatalf("daily buy cap: %v", err)
	}
	if err := place(100); err != nil { // 累计 4200
		t.Fatal(err)
	}
	if err := place(100); err == nil || !strings.Contains(err.Error(), "单日上限 2 笔") {
		t.Fatalf("daily order cap: %v", err)
	}
}
