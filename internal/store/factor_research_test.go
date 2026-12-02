package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestFactorResearchQueryRunsOnEmptyDuckDB(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "factor.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FactorResearchMonthly(t.Context(), "2025-01-01", "2025-12-31"); err != nil {
		t.Fatalf("factor research query: %v", err)
	}
}

func TestFactorResearchDecayUsesRankICPerHorizon(t *testing.T) {
	items := []factorItem{
		{value: 1, returns: [12]sql.NullFloat64{{Float64: .1, Valid: true}, {Float64: .2, Valid: true}}},
		{value: 2, returns: [12]sql.NullFloat64{{Float64: .2, Valid: true}, {Float64: .1, Valid: true}}},
		{value: 3, returns: [12]sql.NullFloat64{{Float64: .3, Valid: true}, {Float64: .3, Valid: true}}},
	}
	if got := rankCorrelationAt(items, 0); got <= 0.9 {
		t.Fatalf("horizon 0 rank IC = %v", got)
	}
	if got := rankCorrelationAt(items, 1); got >= 0.9 {
		t.Fatalf("horizon 1 rank IC = %v, expected a different correlation", got)
	}
}

func TestFactorResearchTurnoverChangesTopQuintile(t *testing.T) {
	previous := map[string]bool{"A": true, "B": true}
	current := map[string]bool{"B": true, "C": true}
	if got := turnoverRate(previous, current); got != 0.5 {
		t.Fatalf("turnover = %v, want 0.5", got)
	}
}
