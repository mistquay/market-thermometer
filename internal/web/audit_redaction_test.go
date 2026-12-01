package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestConfigAuditOmitsProxyCredentials(t *testing.T) {
	h := newTestServer(t)
	ck := testAdminCookies(t, h)
	const proxy = "http://fixture-user:fixture-pass@localhost:7890"
	if w := do(h, http.MethodPut, "/api/config", `{"httpProxy":"`+proxy+`"}`, ck, ""); w.Code != http.StatusOK {
		t.Fatalf("save config: %d", w.Code)
	}
	w := do(h, http.MethodGet, "/api/audit?action=config.save", "", ck, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "http://localhost:7890") || strings.Contains(w.Body.String(), "fixture-pass") || strings.Contains(w.Body.String(), "fixture-user") {
		t.Fatalf("audit contains unredacted proxy details or lacks address: %d", w.Code)
	}
}
