package store

import "testing"

func TestDuckMemoryLimitFromCgroup(t *testing.T) {
	for raw, want := range map[string]int64{"max\n": 0, "": 0, "4294967296\n": 4 << 30, "9223372036854771712": 0, "abc": 0} {
		if got := parseCgroupMemoryLimit(raw); got != want {
			t.Fatalf("%q → %d, want %d", raw, got, want)
		}
	}
	if got := memoryLimitFor(4 << 30); got != "1843MB" {
		t.Fatalf("4GB container: %s", got)
	}
	if got := memoryLimitFor(128 << 20); got != "256MB" {
		t.Fatalf("floor: %s", got)
	}
	t.Setenv("MT_DUCKDB_MEMORY_LIMIT", "2GB")
	if got := duckMemoryLimit(); got != "2GB" {
		t.Fatalf("env override: %s", got)
	}
}
