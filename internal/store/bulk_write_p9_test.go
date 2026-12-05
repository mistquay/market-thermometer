package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

// ---- P9-A4：批量写入耗时与正确性 ----

const bulkRows = 7200

func TestBulkWritesLargeBatches(t *testing.T) {
	st := openFactorStore(t)
	ctx := context.Background()
	timings := map[string]time.Duration{}
	measure := func(name string, n int, fn func() error) {
		t.Helper()
		began := time.Now()
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		timings[name] = time.Since(began)
		t.Logf("%-22s %d 行 %v", name, n, timings[name])
	}

	rows := make([]ScreenerRow, bulkRows)
	ranks := make(map[string]float64, bulkRows)
	funds := make([]ds.Fundamental, 0, bulkRows)
	divs := make([]ds.CashDividend, 0, bulkRows)
	for i := range rows {
		code := fmt.Sprintf("%06d", i)
		v := float64(i)
		rows[i] = ScreenerRow{Code: code, Kind: "stock", Name: "n" + code, Date: "2026-12-01", Close: v, PETTM: &v}
		ranks[code] = float64(i % 100)
		funds = append(funds, ds.Fundamental{Code: code, ReportDate: "2026-09-30", Published: "2026-10-30", ROE: &v})
		divs = append(divs, ds.CashDividend{Code: code, ExDate: "2026-06-30", ReportDate: "2025-12-31", CashPerShare: 0.1})
	}
	// 同批重复主键：保留最后一条（DuckDB 多行 VALUES 在同一语句内重复主键会报错）。
	dupROE := 99.0
	funds = append(funds, ds.Fundamental{Code: "000001", ReportDate: "2026-09-30", Published: "2026-10-31", ROE: &dupROE})
	rows = append(rows, ScreenerRow{Code: "000002", Kind: "stock", Name: "dup", Close: 42})

	measure("saveScreenerSnapshot", bulkRows, func() error { return st.SaveScreenerSnapshot(ctx, "2026-12-01", rows) })
	// 后续财报/分红写入会刷新选股数据版本使快照失效，因此紧随写入后校验。
	loaded, _, ok, err := st.LoadScreenerSnapshot(ctx)
	if err != nil || !ok || len(loaded) != bulkRows {
		t.Fatalf("screener snapshot: ok=%v len=%d err=%v", ok, len(loaded), err)
	}
	if loaded[2].Code != "000002" || loaded[2].Close != 42 {
		t.Fatalf("同批重复代码应保留最后一条: %+v", loaded[2])
	}
	measure("SaveFactorRanks", bulkRows, func() error { return st.SaveFactorRanks(ctx, "2026-12-01", ranks) })
	measure("SaveFundamentals", bulkRows, func() error { return st.SaveFundamentals(ctx, funds, time.Now()) })
	measure("SaveCashDividends", bulkRows, func() error { return st.SaveCashDividends(ctx, divs) })

	boards := BoardSyncResult{UpdatedAt: 1764547200000, Members: map[string][]string{}, CompleteKinds: []string{"industry"}}
	for b := 0; b < 100; b++ {
		code := fmt.Sprintf("88%04d", b)
		boards.Boards = append(boards.Boards, Board{Code: code, Name: "b" + code, Kind: "industry"})
		boards.SyncedBoards = append(boards.SyncedBoards, code)
		for m := 0; m < 520; m++ {
			boards.Members[code] = append(boards.Members[code], fmt.Sprintf("%06d", (b*37+m)%bulkRows))
		}
	}
	measure("ReplaceBoardSync", 100*520, func() error { return st.ReplaceBoardSync(ctx, boards) })

	var n int
	if err := st.duck.QueryRow(`SELECT COUNT(*) FROM factor_rank_daily WHERE as_of='2026-12-01'`).Scan(&n); err != nil || n != bulkRows {
		t.Fatalf("factor ranks = %d, %v", n, err)
	}
	if err := st.duck.QueryRow(`SELECT COUNT(*) FROM stock_fundamental`).Scan(&n); err != nil || n != bulkRows {
		t.Fatalf("fundamentals = %d, %v", n, err)
	}
	var roe float64
	var published string
	if err := st.duck.QueryRow(`SELECT roe, published_at FROM stock_fundamental WHERE code='000001'`).Scan(&roe, &published); err != nil || roe != 99 || published != "2026-10-31" {
		t.Fatalf("同批重复财报应保留最后一条: roe=%v published=%s err=%v", roe, published, err)
	}
	if err := st.duck.QueryRow(`SELECT COUNT(*) FROM stock_cash_dividend`).Scan(&n); err != nil || n != bulkRows {
		t.Fatalf("dividends = %d, %v", n, err)
	}
	members, err := st.BoardMembers(ctx, "880000")
	if err != nil || len(members) != 520 {
		t.Fatalf("board members = %d, %v", len(members), err)
	}
	if raceDetector {
		return // -race 插桩下耗时不具参考意义，只校验正确性
	}
	for name, d := range timings {
		if d > 5*time.Second {
			t.Errorf("%s 批量写入耗时 %v，超过 5s（持写锁过久）", name, d)
		}
	}
}

// 同一批内「未确认 → 确认 → 未确认」不应重复计数，也不应让未确认行覆盖确认行。
func TestCashDividendsSameBatchConfirmedWins(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	approx := ds.CashDividend{Code: "600519", ExDate: "2026-10-28", CashPerShare: 4}
	confirmed := approx
	confirmed.ReportDate = "2025-12-31"
	other := ds.CashDividend{Code: "600519", ExDate: "2026-06-01", CashPerShare: 1}
	if err := s.SaveCashDividends(ctx, []ds.CashDividend{approx, confirmed, approx, other}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCashDividends(ctx, []ds.CashDividend{approx}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.duck.Query(`SELECT ex_date, report_date FROM stock_cash_dividend ORDER BY ex_date, report_date`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var ex, report string
		if err := rows.Scan(&ex, &report); err != nil {
			t.Fatal(err)
		}
		got = append(got, ex+"|"+report)
	}
	want := []string{"2026-06-01|", "2026-10-28|2025-12-31"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("dividend rows = %v, want %v", got, want)
	}
}
