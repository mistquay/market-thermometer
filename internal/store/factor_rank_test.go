package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStockFactorRankDoesNotUseValuationPercentileFallback(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "factor-rank.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	value, err := st.StockFactorRank(t.Context(), "600000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if value != nil {
		t.Fatalf("missing factor rank must stay missing, got %v", *value)
	}
}
