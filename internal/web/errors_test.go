package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteErrKeepsOperatorMessageAndWriteInternalMasks(t *testing.T) {
	manual := httptest.NewRecorder()
	writeErr(manual, http.StatusServiceUnavailable, "模型体检正在计算，请稍后重试")
	if !strings.Contains(manual.Body.String(), "模型体检正在计算，请稍后重试") || strings.Contains(manual.Body.String(), "internal server error") {
		t.Fatalf("manual error was masked: %s", manual.Body)
	}

	internal := httptest.NewRecorder()
	writeInternal(internal, http.StatusInternalServerError, errors.New("sqlite secret path"))
	if !strings.Contains(internal.Body.String(), "internal server error") || strings.Contains(internal.Body.String(), "sqlite secret path") || internal.Header().Get("X-Request-ID") == "" {
		t.Fatalf("internal error was exposed: %s headers=%v", internal.Body, internal.Header())
	}
}
