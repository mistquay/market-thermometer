package web

import (
	"net/http"
	"testing"
)

func TestIntradayAndIndexRouteValidation(t *testing.T) {
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	for _, path := range []string{
		"/api/securities/ofund/110022/quote", "/api/securities/stock/60051x/quote",
		"/api/securities/stock/600519/intraday?interval=1w", "/api/securities/ofund/110022/intraday",
		"/api/indices/history?codes=abc", "/api/indices/history?from=2026-13-01",
	} {
		if w := do(h, "GET", path, "", cookies, ""); w.Code != http.StatusBadRequest {
			t.Errorf("GET %s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := do(h, "GET", "/api/indices/history", "", cookies, ""); w.Code != http.StatusOK {
		t.Fatalf("index catalog: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/securities/stock/600519/quote", "", nil, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("quote authentication: %d %s", w.Code, w.Body)
	}
}
