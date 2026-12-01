package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-thermometer/internal/store"
)

func TestWorkspaceDownloadAndSelectiveImportEndpoints(t *testing.T) {
	h, st := newTestServerStore(t)
	cookies := testAdminCookies(t, h)
	const importPath = "/api/workspace/import"
	w := do(h, http.MethodGet, "/api/workspace/export", "", cookies, "")
	var backup store.WorkspaceBackup
	if err := json.Unmarshal(w.Body.Bytes(), &backup); err != nil || w.Code != http.StatusOK || backup.SchemaVersion != 1 || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %s %v", w.Code, w.Body, err)
	}
	const workspace = `{"schemaVersion":1,"watchlist":[{"kind":"stock","code":"600519"}],"notes":[{"title":"合成笔记","target":"general"}]}`
	const selection = `["notes"]`
	const origin = "http://localhost"
	w = do(h, http.MethodPost, importPath, `{"mode":"preview","selection":`+selection+`,"workspace":`+workspace+`}`, cookies, origin)
	var preview store.WorkspaceReport
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || w.Code != http.StatusOK || preview.Groups["notes"].Added != 1 || len(preview.Groups) != 1 {
		t.Fatalf("preview: %d %s %v", w.Code, w.Body, err)
	}
	w = do(h, http.MethodPost, importPath, `{"mode":"merge","selection":`+selection+`,"workspace":`+workspace+`,"confirm":"`+preview.Confirm+`"}`, cookies, origin)
	if w.Code != http.StatusOK {
		t.Fatalf("merge: %d %s", w.Code, w.Body)
	}
	if watches, err := st.StockWatched(t.Context()); err != nil || len(watches) != 0 {
		t.Fatalf("unselected watchlist restored: %v %v", watches, err)
	}
	if w := do(h, http.MethodPost, importPath, `{"mode":"preview","workspace":{"schemaVersion":1,"webhook":"private"}}`, cookies, origin); w.Code != http.StatusBadRequest {
		t.Fatalf("unexpected workspace field accepted: %d %s", w.Code, w.Body)
	}
}

func TestWorkspaceRejectsJSONAboveFiveMegabytes(t *testing.T) {
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	const path = "/api/workspace/import"
	payload := `{"mode":"preview","workspace":{"schemaVersion":1,"notes":[{"title":"large","content":"` + strings.Repeat("x", workspaceRequestLimit) + `"}]}}`
	for _, length := range []int64{int64(len(payload)), -1} {
		req := httptest.NewRequest(http.MethodPost, "http://localhost"+path, strings.NewReader(payload))
		req.ContentLength = length
		req.Header.Set("Origin", "http://localhost")
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "5 MB") {
			t.Fatalf("oversize body: %d %s", w.Code, w.Body)
		}
	}
}

func TestWorkspaceAcceptsValidPayloadAboveOneMegabyte(t *testing.T) {
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	notes := make([]store.WorkspaceNote, 80)
	for i := range notes {
		notes[i] = store.WorkspaceNote{Title: "note", Target: "general", Content: strings.Repeat("x", 16000)}
	}
	workspace, err := json.Marshal(store.WorkspaceBackup{SchemaVersion: 1, Notes: notes})
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"mode":"preview","selection":["notes"],"workspace":` + string(workspace) + `}`
	if w := do(h, http.MethodPost, "/api/workspace/import", payload, cookies, ""); w.Code != http.StatusOK {
		t.Fatalf("workspace preview %d bytes: %d %s", len(payload), w.Code, w.Body)
	}
}
