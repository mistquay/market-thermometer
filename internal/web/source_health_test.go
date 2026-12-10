package web

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestSourceHealthReadsPersistedRows(t *testing.T) {
	h, st := newTestServerStore(t)
	const persisted = "persisted-only.example.test"
	at := time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)
	if err := st.AccumulateSourceHealth(t.Context(), []ds.SourceHealth{{Host: persisted, Requests: 5, Successes: 4, Failures: 1, LastStatus: 200, LastMs: 42, LastAt: at}}); err != nil {
		t.Fatal(err)
	}
	// 只在内存里、尚未写库的请求不应出现在接口里，GET 也不应顺手写库。
	const memoryOnly = "memory-only.example.test"
	ds.RecordSourceHealth("https://"+memoryOnly+"/x", 200, time.Millisecond, false)
	w := do(h, http.MethodGet, "/api/data/source-health", "", testAdminCookies(t, h), "")
	if w.Code != http.StatusOK {
		t.Fatalf("source-health: %d %s", w.Code, w.Body)
	}
	var body struct {
		Scope string            `json:"scope"`
		Items []ds.SourceHealth `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Scope != "persisted" {
		t.Fatalf("scope = %q", body.Scope)
	}
	var found bool
	for _, item := range body.Items {
		if item.Host == memoryOnly {
			t.Fatalf("handler must not return or persist the in-memory snapshot: %+v", body.Items)
		}
		if item.Host == persisted {
			found = item.Requests == 5 && item.LastMs == 42 && item.LastAt.Equal(at)
		}
	}
	if !found {
		t.Fatalf("persisted row missing: %+v", body.Items)
	}
	rows, err := st.SourceHealth(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range rows {
		if item.Host == memoryOnly {
			t.Fatalf("GET must not write the in-memory snapshot: %+v", rows)
		}
	}
}

func TestSourceHealthEmptyReturnsArray(t *testing.T) {
	h, _ := newTestServerStore(t)
	w := do(h, http.MethodGet, "/api/data/source-health", "", testAdminCookies(t, h), "")
	if w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("source-health: %d %s", w.Code, w.Body)
	}
	var body map[string]json.RawMessage
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if string(body["items"]) != "[]" {
		t.Fatalf("items must be an empty array, got %s", body["items"])
	}
}
