package web

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedSnapshotNamesLeaveExistingSnapshotIntact(t *testing.T) {
	h, st := newTestServerStore(t)
	ck := testAdminCookies(t, h)
	path, _ := st.Paths()
	good := filepath.Join(filepath.Dir(path), "snapshots", "20261201-230000")
	if err := os.MkdirAll(good, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(good, "manifest.json")
	if err := os.WriteFile(marker, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"%2E", "%2E%2E", "%2E%2E%2E"} {
		w := do(h, http.MethodDelete, "/api/storage/snapshots/"+name, "", ck, "")
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid snapshot name returned %d", w.Code)
		}
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("existing snapshot should be intact: %v", err)
	}
}
