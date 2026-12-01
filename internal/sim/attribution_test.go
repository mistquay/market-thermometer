package sim

import (
	"math"
	"testing"

	ds "market-thermometer/internal/datasource"
)

func TestHoldingAttributionReconcilesWithAccountEquity(t *testing.T) {
	dates := []string{"2026-01-05", "2026-01-06", "2026-01-07", "2026-01-08", "2026-01-09"}
	params := DefaultParams()
	params.StampDuty = .001
	in := Input{Start: dates[0], Cash: 20000, Calendar: dates, Params: params,
		Bars: map[string][]ds.StockBar{
			"600000": {{Date: dates[0], Close: 10, Mult: 1}, {Date: dates[1], Close: 5.5, Mult: 2}, {Date: dates[2], Close: 6, Mult: 1}, {Date: dates[4], Close: 6.5, Mult: 1}},
			"510300": {{Date: dates[1], Close: 2, Mult: 1}, {Date: dates[3], Close: 1.8, Mult: 1}},
		}, Orders: []Order{
			{ID: 1, Code: "600000", Kind: "stock", Side: Buy, Qty: 1000, Amount: 10000, Fee: 5, Status: StatusFilled, FillDate: dates[0], FillPrice: 10},
			{ID: 2, Code: "510300", Kind: "fund", Side: Buy, Qty: 500, Amount: 1000, Fee: 5, Status: StatusFilled, FillDate: dates[1], FillPrice: 2},
			{ID: 3, Code: "600000", Kind: "stock", Side: Sell, Qty: 1000, Amount: 6000, Fee: 11, Status: StatusFilled, FillDate: dates[2], FillPrice: 6},
			{ID: 4, Code: "510300", Kind: "fund", Side: Sell, Qty: 500, Amount: 900, Fee: 5, Status: StatusFilled, FillDate: dates[3], FillPrice: 1.8},
			{ID: 5, Code: "510310", Kind: "fund", Side: Buy, Qty: 500, Status: StatusCanceled},
		},
	}
	_, state := Replay(in)
	if len(state.Attribution) != 2 {
		t.Fatalf("attribution: %+v", state.Attribution)
	}
	fund, stock := state.Attribution[0], state.Attribution[1]
	if stock.Realized != 986.5 || stock.Unrealized != 1497.5 || stock.StampDuty != 6 || stock.Commission != 10 || *stock.WinRate != 1 || *stock.AvgHoldDays != 2 {
		t.Fatalf("stock attribution after share split and partial sale: %+v", stock)
	}
	if fund.Realized != -110 || fund.Unrealized != 0 || fund.StampDuty != 0 || fund.Commission != 10 || *fund.WinRate != 0 || *fund.AvgHoldDays != 2 {
		t.Fatalf("closed ETF attribution: %+v", fund)
	}
	if net := fund.Realized + stock.Realized + stock.Unrealized; math.Abs(net-(state.Equity-in.Cash)) > 1e-9 {
		t.Fatalf("per-holding contributions %.2f do not reconcile with account equity %.2f", net, state.Equity-in.Cash)
	}
	if math.Abs(*fund.Contribution+*stock.Contribution-1) > 1e-9 || fund.Commission+stock.Commission+stock.StampDuty != state.Fees {
		t.Fatalf("contribution and fee totals do not reconcile: %+v", state)
	}
}
