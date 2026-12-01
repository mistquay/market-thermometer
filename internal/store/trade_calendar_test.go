package store

import (
	"path/filepath"
	"testing"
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
