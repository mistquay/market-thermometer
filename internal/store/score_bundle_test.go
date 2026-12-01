package store

import (
	"strings"
	"testing"

	"market-thermometer/internal/engine"
)

func TestScoreBundleRollsBackWhenEventWriteFails(t *testing.T) {
	s, ctx := openTemp(t), t.Context()
	const market, version, date = "CN", "v1", "2026-12-01"
	if err := s.ReplaceScores(ctx, market, version, []engine.Day{{Date: date, Close: 12}}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateStates(ctx, market, version, []string{date}, []string{"old"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceEvents(ctx, market, version, []engine.Event{{Date: date, Type: "old-event"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER reject_score_event BEFORE INSERT ON signal_event
		BEGIN SELECT RAISE(ABORT, 'fixture write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceScoreBundle(ctx, market, version, []engine.Day{{Date: date, Close: 25}},
		[]engine.State{{Phase: "new"}}, []engine.Event{{Date: date, Type: "new-event"}}); err == nil {
		t.Fatal("event write should fail")
	}
	days, err := s.Scores(ctx, market, version, "", "")
	if err != nil || len(days) != 1 || days[0].Close != 12 {
		t.Fatalf("scores changed despite failed bundle: %+v %v", days, err)
	}
	if _, state, err := s.LatestPhase(ctx, market, version); err != nil || state != "old" {
		t.Fatalf("state changed despite failed bundle: %s %v", state, err)
	}
	events, err := s.Events(ctx, market, version)
	if err != nil || len(events) != 1 || !strings.Contains(string(events[0]), "old-event") {
		t.Fatalf("events changed despite failed bundle: %s %v", events, err)
	}
}
