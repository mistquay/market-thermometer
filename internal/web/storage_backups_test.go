package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorageCleanupBackupsWhitelist(t *testing.T) {
	h, st := newTestServerStore(t)
	dir := filepath.Dir(st.EngineStats().MetaPath)
	for _, name := range []string{"mt-tick.db.migrated.bak", "mt-tick.db.migrated.bak-wal", "archive.bak"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test backup"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.migrated.bak"), 0o700); err != nil {
		t.Fatal(err)
	}
	cookies := testAdminCookies(t, h)
	w := do(h, "GET", "/api/storage", "", cookies, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "mt-tick.db.migrated.bak-wal") || strings.Contains(w.Body.String(), "directory.migrated.bak") {
		t.Fatalf("listed backups: %d %s", w.Code, w.Body)
	}
	const route = "/api/storage/cleanup-backups"
	if w := do(h, "POST", route, `{"names":["mt-tick.db.migrated.bak","../outside.migrated.bak"]}`, cookies, "http://mt.local"); w.Code != http.StatusBadRequest {
		t.Fatalf("unexpected traversal status: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "mt-tick.db.migrated.bak")); err != nil {
		t.Fatal("invalid list must be rejected before any deletion")
	}
	if w := do(h, "POST", route, `{"names":["mt-tick.db.migrated.bak","mt-tick.db.migrated.bak-wal"]}`, cookies, "http://mt.local"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"bytes":22`) {
		t.Fatalf("cleanup: %d %s", w.Code, w.Body)
	}
	for _, name := range []string{"archive.bak", "directory.migrated.bak", "t.db"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "mt-tick.db.migrated.bak-wal")); !os.IsNotExist(err) {
		t.Fatalf("backup wasn't deleted: %v", err)
	}
}
