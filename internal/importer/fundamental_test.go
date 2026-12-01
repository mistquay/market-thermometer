package importer

import (
	"strings"
	"testing"
)

func TestFundamentalCSVRetainsMissingFieldsAndRejectsFuturePublicationOrder(t *testing.T) {
	const header = "code,report_date,published_at,roe,net_profit_yoy,rev_yoy,div_yield_ttm,debt_ratio\n"
	rows, err := ParseFundamentals(strings.NewReader(header + "600000,2026-09-30,2026-10-20,12,,,0,\n"))
	if err != nil || len(rows) != 1 || rows[0].ROE == nil || *rows[0].ROE != 12 || rows[0].ProfitYoY != nil || rows[0].DivYieldTTM == nil || *rows[0].DivYieldTTM != 0 {
		t.Fatalf("parsed rows: %+v, %v", rows, err)
	}
	if _, err := ParseFundamentals(strings.NewReader(header + "600000,2026-09-30,2026-09-29,12,,,,\n")); err == nil {
		t.Fatal("accepted disclosure preceding the report date")
	}
}
