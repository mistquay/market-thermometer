package web

import "testing"

func TestEqualSectorWeightUsesFloatingPointDivision(t *testing.T) {
	if got := equalSectorWeight(3); got < 0.333 || got > 0.334 {
		t.Fatalf("weight = %v, want one third", got)
	}
}
