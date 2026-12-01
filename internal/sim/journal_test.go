package sim

import (
	"fmt"
	"testing"
	"time"
)

func TestTradeJournalUsesSettledFillsAndHoldBoundaries(t *testing.T) {
	var calendar []string
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 65 {
		calendar = append(calendar, start.AddDate(0, 0, i).Format(time.DateOnly))
	}
	var orders []Order
	for i, hold := range []int{5, 6, 20, 21, 60, 61} {
		code := fmt.Sprint(i)
		orders = append(orders, Order{ID: int64(2*i + 1), Code: code, Side: Buy, Status: StatusFilled, FillDate: calendar[0], Qty: 10, Amount: 100, Fee: 5, ReviewTags: "信号"})
		amount := 130.0
		if i == 1 {
			amount = 90
		}
		orders = append(orders, Order{ID: int64(2*i + 2), Code: code, Side: Sell, Status: StatusFilled, FillDate: calendar[hold], Qty: 10, Amount: amount, Fee: 5, ReviewTags: "信号"})
	}
	orders = append(orders, Order{ID: 13, Code: "pending", Side: Buy, Status: StatusPending, ReviewTags: "忽略"})
	stats := TradeJournal(Input{Start: calendar[0], Cash: 10000, Calendar: calendar, Orders: orders})
	for i, want := range []int{1, 2, 2, 1} {
		if stats.Holds[i].Sales != want {
			t.Fatalf("bucket %d: %+v", i, stats.Holds[i])
		}
	}
	if stats.Holds[1].PnL != 0 || *stats.Holds[1].WinRate != 0.5 {
		t.Fatalf("mixed wins and losses: %+v", stats.Holds[1])
	}
	if len(stats.Tags) != 1 || stats.Tags[0].Fills != 12 || stats.Tags[0].Sales != 6 || stats.Tags[0].PnL != 80 || *stats.Tags[0].WinRate != 5.0/6 {
		t.Fatalf("tags: %+v", stats.Tags)
	}
	if len(stats.Months) != 2 || stats.Months[0].Label != "2026-01" || stats.Months[0].PnL != 40 || stats.Months[1].Label != "2026-03" || stats.Months[1].PnL != 40 {
		t.Fatalf("months: %+v", stats.Months)
	}
}
