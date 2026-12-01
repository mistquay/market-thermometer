package web

import (
	"testing"

	ds "market-thermometer/internal/datasource"
)

func TestAlignBenchmarkNormalizesAndRejectsGaps(t *testing.T) {
	dates := []string{"2026-01-02", "2026-01-05"}
	points := []ds.Point{{Date: dates[0], Value: 100}, {Date: dates[1], Value: 105}}
	got, name := alignBenchmark(dates, points)
	if name == "" || len(got) != 2 || got[0] != 1 || got[1] != 1.05 {
		t.Fatalf("aligned benchmark = %v, %q", got, name)
	}
	if got, name := alignBenchmark(dates, points[:1]); got != nil || name != "" {
		t.Fatalf("gapped benchmark should be rejected: %v, %q", got, name)
	}
}
