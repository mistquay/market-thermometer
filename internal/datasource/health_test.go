package datasource

import (
	"context"
	"errors"
	"testing"
	"time"
)

func resetSourceHealthForTest(t *testing.T) {
	t.Helper()
	sourceHealth.Lock()
	sourceHealth.items = map[string]SourceHealth{}
	sourceHealth.pending = map[string]SourceHealth{}
	sourceHealth.Unlock()
}

func TestSourceHealthTracksCurrentProcessRequests(t *testing.T) {
	resetSourceHealthForTest(t)
	RecordSourceHealth("https://example.test/data", 200, 12*time.Millisecond, false)
	RecordSourceHealth("https://example.test/data", 403, 20*time.Millisecond, true)
	items := SourceHealthSnapshot()
	if len(items) == 0 || items[0].Host != "example.test" || items[0].Requests < 2 || items[0].Successes < 1 || items[0].Forbidden < 1 {
		t.Fatalf("unexpected source health: %+v", items)
	}
}

func TestDrainSourceHealthReturnsDeltasOnce(t *testing.T) {
	resetSourceHealthForTest(t)
	RecordSourceHealth("https://a.example/x", 200, time.Millisecond, false)
	RecordSourceHealth("https://a.example/y", 501, time.Millisecond, true)
	first := DrainSourceHealth()
	if len(first) != 1 || first[0].Requests != 2 || first[0].Successes != 1 || first[0].NotImpl != 1 || first[0].LastStatus != 501 {
		t.Fatalf("first drain: %+v", first)
	}
	if again := DrainSourceHealth(); len(again) != 0 {
		t.Fatalf("second drain must be empty: %+v", again)
	}
	// 进程内快照不受 Drain 影响。
	if snap := SourceHealthSnapshot(); len(snap) != 1 || snap[0].Requests != 2 {
		t.Fatalf("snapshot after drain: %+v", snap)
	}
	RecordSourceHealth("https://a.example/z", 200, time.Millisecond, false)
	if next := DrainSourceHealth(); len(next) != 1 || next[0].Requests != 1 || next[0].LastStatus != 200 {
		t.Fatalf("next drain must contain only the new request: %+v", next)
	}
}

func TestRestoreSourceHealthMergesWithNewerDeltas(t *testing.T) {
	resetSourceHealthForTest(t)
	RecordSourceHealth("https://b.example/x", 403, time.Millisecond, true)
	failed := DrainSourceHealth()
	RecordSourceHealth("https://b.example/x", 200, time.Millisecond, false)
	RestoreSourceHealth(failed)
	got := DrainSourceHealth()
	if len(got) != 1 || got[0].Requests != 2 || got[0].Failures != 1 || got[0].Successes != 1 || got[0].Forbidden != 1 {
		t.Fatalf("restored deltas: %+v", got)
	}
	if got[0].LastStatus != 200 {
		t.Fatalf("restoring older deltas must keep the newer last status: %+v", got[0])
	}
}

func TestRecordTCPHealthSkipsCancellation(t *testing.T) {
	resetSourceHealthForTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	RecordTCPHealth(ctx, TDXHealthHost, time.Now(), context.Canceled)
	if snap := SourceHealthSnapshot(); len(snap) != 0 {
		t.Fatalf("cancelled call must not be recorded: %+v", snap)
	}
	RecordTCPHealth(context.Background(), TDXHealthHost, time.Now(), errors.New("dial tcp: refused"))
	RecordTCPHealth(context.Background(), TDXHealthHost, time.Now(), nil)
	snap := SourceHealthSnapshot()
	if len(snap) != 1 || snap[0].Host != "tdx" || snap[0].Requests != 2 || snap[0].Failures != 1 || snap[0].LastStatus != 200 {
		t.Fatalf("tdx health: %+v", snap)
	}
}

func TestRecordSourceEmptyTurnsSuccessIntoFailure(t *testing.T) {
	resetSourceHealthForTest(t)
	RecordSourceHealth("https://q.example/q=sh600519", 200, time.Millisecond, false)
	RecordSourceEmpty("https://q.example/q=sh600519")
	snap := SourceHealthSnapshot()
	if len(snap) != 1 || snap[0].Requests != 1 || snap[0].Successes != 0 || snap[0].Failures != 1 || snap[0].LastStatus != 200 {
		t.Fatalf("snapshot after empty result: %+v", snap)
	}
	if d := DrainSourceHealth(); len(d) != 1 || d[0].Requests != 1 || d[0].Successes != 0 || d[0].Failures != 1 {
		t.Fatalf("pending delta after empty result: %+v", d)
	}
}
