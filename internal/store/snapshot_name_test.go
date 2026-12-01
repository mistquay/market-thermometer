package store

import "testing"

func TestSnapshotNameRequiresSafeDirectorySegment(t *testing.T) {
	for _, name := range []string{".", "..", "...", "data.", "-data", "_data"} {
		if reSnapshotName.MatchString(name) {
			t.Errorf("accepted invalid snapshot name %q", name)
		}
	}
	if !reSnapshotName.MatchString("20261201-200000-market.v1") {
		t.Fatal("rejected a normal snapshot name")
	}
}
