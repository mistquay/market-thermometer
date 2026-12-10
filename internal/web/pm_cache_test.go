package web

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"market-thermometer/internal/store"
)

func TestCurrentPMProposalsSharesShortLivedQuery(t *testing.T) {
	var calls atomic.Int32
	s := &Server{}
	s.pmProposalCache.query = func(context.Context, int, time.Time) ([]store.PMProposal, error) {
		calls.Add(1)
		return []store.PMProposal{{ID: 7}}, nil
	}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	first, err := s.currentPMProposals(context.Background(), now)
	if err != nil || len(first) != 1 || first[0].ID != 7 {
		t.Fatalf("first proposal query: %+v, %v", first, err)
	}
	second, err := s.currentPMProposals(context.Background(), now.Add(time.Second))
	if err != nil || len(second) != 1 || calls.Load() != 1 {
		t.Fatalf("shared proposal query: %+v, %v, calls=%d", second, err, calls.Load())
	}
	first[0].ID = 99
	if second[0].ID != 7 {
		t.Fatal("cached proposal results must be copied per caller")
	}
}
