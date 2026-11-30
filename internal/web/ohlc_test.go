package web

import (
	"testing"

	ds "market-thermometer/internal/datasource"
)

func TestAdjustedStockRangeClampsBadOHLC(t *testing.T) {
	for _, tc := range []struct {
		ext    ds.StockExt
		hi, lo float64
	}{
		{ds.StockExt{Open: 110, High: 99, Low: 105}, 220, 200},
		{ds.StockExt{Open: 90, High: 99, Low: 96}, 200, 180},
		{ds.StockExt{Open: 90, High: 99}, 200, 180},
	} {
		hi, lo := adjustedStockRange(tc.ext, 100, 200)
		if hi != tc.hi || lo != tc.lo {
			t.Errorf("range %v = %g/%g, want %g/%g", tc.ext, hi, lo, tc.hi, tc.lo)
		}
	}
}

func TestIntradayPoolRejectsBorrowAfterClose(t *testing.T) {
	p := newTDXIntradayPool()
	p.close()
	p.close()
	if client, err := p.borrow(); client != nil || err == nil {
		t.Fatalf("closed pool accepted borrow: %v %v", client, err)
	}
}
