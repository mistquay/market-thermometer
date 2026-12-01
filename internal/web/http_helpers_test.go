package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONRejectsUnknownAndTrailingValues(t *testing.T) {
	for _, body := range []string{`{"value":1,"extra":true}`, `{"value":1}{"value":2}`} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var dst struct {
			Value int `json:"value"`
		}
		if decodeJSON(w, r, &dst, 1024) || w.Code != http.StatusBadRequest {
			t.Fatalf("accepted invalid JSON %q: %d", body, w.Code)
		}
	}
}
