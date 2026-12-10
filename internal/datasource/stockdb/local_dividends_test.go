package stockdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

// LocalDividends 必须走配置的 options.url，而不是写死的 127.0.0.1:7899。
func TestLocalDividendsUsesConfiguredURL(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.RawQuery)
		mu.Unlock()
		switch {
		case r.URL.Query().Get("cmd") == "len":
			_, _ = w.Write([]byte(`1`))
		case strings.Contains(r.URL.RawQuery, "k1=key:600000"):
			_, _ = w.Write([]byte(`[["复权:600000:20250716",{"div":0.41,"mult":1.03}],["复权:600000:20240105",{"div":0.2,"mult":1.01}]]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	src, err := ds.BuildStock(Name, ds.Env{HTTP: srv.Client(), Now: time.Now, Options: map[string]any{"url": srv.URL + "/"}})
	if err != nil {
		t.Fatal(err)
	}
	sdb, ok := src.(*Source)
	if !ok {
		t.Fatalf("BuildStock returned %T", src)
	}
	divs, covered, err := sdb.LocalDividends(context.Background(), []string{"600000", "510300"}, "2025-01-01", "2025-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(divs) != 1 || divs[0].Code != "600000" || divs[0].ExDate != "2025-07-16" || divs[0].CashPerShare != 0.41 {
		t.Fatalf("dividends = %+v", divs)
	}
	if !covered["600000"] || covered["510300"] {
		t.Fatalf("covered = %v", covered)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 2 || !strings.HasPrefix(queries[0], "json=1&cmd=len") {
		t.Fatalf("queries = %v, want probe + one per-stock read on the configured server", queries)
	}
}

func TestLocalDividendsFailsFastWhenServiceDown(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	s := &Source{base: base}
	if _, _, err := s.LocalDividends(context.Background(), []string{"600000"}, "2025-01-01", "2025-12-31"); err == nil {
		t.Fatal("expected an error when the configured stockdb is not running")
	}
}
