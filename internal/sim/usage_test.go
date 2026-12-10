package sim

import (
	"math"
	"strings"
	"testing"
)

// 进度条的数字必须就是风控拦截用的数字：按进度条显示的剩余额度下单恰好通过，多一手就被拒。
func TestRiskUsageMatchesChecker(t *testing.T) {
	const today = "2026-01-06"
	prices := map[string]float64{"600000": 10, "600001": 10, "000002": 10, "510300": 4}
	st := State{Cash: 80000, Equity: 100000, Positions: []Position{{Code: "600000", Kind: "stock", Qty: 1000, Price: 10, Value: 10000}}}
	history := []Order{
		{Code: "600001", Kind: "stock", Side: Buy, Qty: 400, PlacedDate: today, Status: StatusPending},                   // 计入买入 4000、笔数、600001 占比
		{Code: "000002", Kind: "stock", Side: Buy, Qty: 100, PlacedDate: today, Status: StatusFilled, Amount: 1005},      // 已成交按成交金额
		{Code: "000002", Kind: "stock", Side: Buy, Qty: 900, PlacedDate: today, Status: StatusCanceled},                  // 已撤：只计笔数
		{Code: "600000", Kind: "stock", Side: Buy, Qty: 5000, PlacedDate: "2026-01-05", Status: StatusFilled, Amount: 1}, // 前一日：不计
	}
	rules := RiskRules{MaxDailyBuy: 20000, MaxDailyOrders: 5, MaxPositionPct: 20}
	u := NewRiskUsage(rules, st, history, today, prices)
	if u.DailyBuy != 5005 || u.DailyOrders != 3 || u.MaxDailyBuy != 20000 || u.MaxDailyOrders != 5 || u.MaxPositionPct != 20 || u.Date != today {
		t.Fatalf("usage = %+v", u)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if len(u.Positions) != 2 || u.Positions[0].Code != "600000" || !near(u.Positions[0].Pct, 10) || u.Positions[1].Code != "600001" || !near(u.Positions[1].Pct, 4) {
		t.Fatalf("positions = %+v", u.Positions)
	}

	p := noSlip()
	check := func(o Order, rules RiskRules) error {
		o.Kind, o.Source = "stock", "manual"
		in := NewCheckInput(o, st, []Order{history[0]}, nil, prices, p)
		in.Risk = NewRiskContext(rules, o, st, history, nil, today, prices, nil)
		return CheckAll(in, p)
	}
	// 单标的：600000 已占 10%，上限 20% → 还能买 10000 元 = 1000 股。
	qty := math.Round((u.MaxPositionPct-u.Positions[0].Pct)/100*u.Equity/prices["600000"]/100) * 100
	if qty != 1000 {
		t.Fatalf("remaining room = %v shares", qty)
	}
	if err := check(Order{Code: "600000", Side: Buy, Qty: qty}, rules); err != nil {
		t.Fatalf("buy exactly the remaining position room should pass: %v", err)
	}
	if err := check(Order{Code: "600000", Side: Buy, Qty: qty + 100}, rules); err == nil || !strings.Contains(err.Error(), "单标的上限") {
		t.Fatalf("one lot over the position room: %v", err)
	}
	// 单日买入：已用 5005 → 还能买 14995 元；取整手 1400 股 = 14000 通过，1500 股 = 15000 超限。
	buyRules := RiskRules{MaxDailyBuy: u.MaxDailyBuy}
	if err := check(Order{Code: "600001", Side: Buy, Qty: 1400}, buyRules); err != nil {
		t.Fatalf("buy within the remaining daily quota should pass: %v", err)
	}
	if err := check(Order{Code: "600001", Side: Buy, Qty: 1500}, buyRules); err == nil || !strings.Contains(err.Error(), "单日上限") {
		t.Fatalf("buy over the remaining daily quota: %v", err)
	}
	// 单日笔数：已用 3 笔，上限 4 时还能下 1 笔，上限 3 时一笔都不行。
	if err := check(Order{Code: "600000", Side: Sell, Qty: 100}, RiskRules{MaxDailyOrders: u.DailyOrders + 1}); err != nil {
		t.Fatalf("last order within the daily count should pass: %v", err)
	}
	if err := check(Order{Code: "600000", Side: Sell, Qty: 100}, RiskRules{MaxDailyOrders: u.DailyOrders}); err == nil || !strings.Contains(err.Error(), "单日上限") {
		t.Fatalf("order over the daily count: %v", err)
	}
}

func TestRiskUsageUnlimitedAndEmpty(t *testing.T) {
	u := NewRiskUsage(RiskRules{Halted: true, HaltReason: "测试"}, State{}, nil, "2026-01-06", nil)
	if !u.Halted || u.HaltReason != "测试" || u.MaxDailyBuy != 0 || u.MaxDailyOrders != 0 || u.MaxPositionPct != 0 || u.Positions == nil || len(u.Positions) != 0 {
		t.Fatalf("empty usage = %+v", u)
	}
}
