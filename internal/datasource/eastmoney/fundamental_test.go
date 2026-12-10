package eastmoney

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
)

func TestFundamentalPagesStopsAtEmptyPage(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("filter") != `(REPORTDATE='2026-09-30')(SECURITY_CODE in ("600000"))` {
			t.Errorf("unexpected filter: %s", r.URL.Query().Get("filter"))
		}
		if r.URL.Query().Get("pageNumber") != "1" {
			http.Error(w, "unexpected page", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"success":true,"result":{"pages":999,"data":[]}}`)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	source := &FundamentalSource{Client: srv.Client(), Endpoint: srv.URL, Codes: []string{"600000"}, Pacer: &ds.Pacer{Name: "test"}}
	rows, err := source.Quarter(ctx, "2026-09-30")
	if err != nil || len(rows) != 0 || calls.Load() != 1 {
		t.Fatalf("empty report: %v, %v, %d requests", rows, err, calls.Load())
	}
}
