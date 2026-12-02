package job

import "testing"

func TestRegisterFactorRankSyncAddsOneCompletionCallback(t *testing.T) {
	clock := at("2026-12-02", "18:00")
	s, _ := newTestScheduler(t, &clock)
	before := len(s.runner.onStocksSyncComplete)
	RegisterFactorRankSync(s.runner, s.runner.store)
	if got := len(s.runner.onStocksSyncComplete); got != before+1 {
		t.Fatalf("completion callbacks = %d, want %d", got, before+1)
	}
}
