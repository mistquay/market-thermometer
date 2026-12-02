package store

import (
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "calendar.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestIsTradingDayUsesBuiltInClosureAndPersistsResult(t *testing.T) {
	s := openTestStore(t)
	if open, err := s.IsTradingDay(t.Context(), "2026-10-01"); err != nil || open {
		t.Fatalf("holiday should be closed: %v, %v", open, err)
	}
	if open, err := s.IsTradingDay(t.Context(), "2026-10-08"); err != nil || !open {
		t.Fatalf("weekday should be open: %v, %v", open, err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM trade_calendar WHERE trade_date IN ('2026-10-01','2026-10-08')`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("calendar rows not persisted: %d, %v", count, err)
	}
}

func TestTradingDaysBetweenReadsWithoutPersistingMissingDates(t *testing.T) {
	s := openTestStore(t)
	days, err := s.TradingDaysBetween(t.Context(), "2025-12-29", "2026-01-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 0 {
		t.Fatalf("unexpected persisted trading days: %v", days)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM trade_calendar`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("read populated %d calendar rows", count)
	}
}

func TestCorporateEventCSVRoundTrip(t *testing.T) {
	s := openTestStore(t)
	events := []CorporateEvent{{Kind: SecStock, Code: "600519", Type: "earnings", Date: "2026-12-15", Title: "年报披露", Source: "csv"}}
	if err := s.ImportCorporateEvents(t.Context(), events, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := s.CorporateEvents(t.Context(), map[string]string{"stock:600519": SecStock}, "2026-12-01", "2026-12-31")
	if err != nil || len(got) != 1 || got[0].Title != "年报披露" {
		t.Fatalf("events=%+v err=%v", got, err)
	}
}

func TestCorporateEventImportCountReportsRowsWritten(t *testing.T) {
	s := openTestStore(t)
	count, err := s.ImportCorporateEventsCount(t.Context(), []CorporateEvent{
		{Kind: SecStock, Code: "600519", Type: "earnings", Date: "2026-12-15", Title: "年报披露", Source: "csv"},
		{Kind: "bad", Code: "sh600519", Type: "earnings", Date: "2026-12-15", Title: "无效", Source: "csv"},
	}, time.Now())
	if err != nil || count != 1 {
		t.Fatalf("imported=%d err=%v, want one written row", count, err)
	}
}
