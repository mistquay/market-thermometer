package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSpaHandlerGzipsCompressibleAssets(t *testing.T) {
	js := []byte(strings.Repeat("export const a = 'market-thermometer';\n", 200))
	static := fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><div id=root></div>")},
		"assets/app-1.js":   {Data: js},
		"assets/tiny-2.js":  {Data: []byte("x=1")},
		"assets/font.woff2": {Data: bytes.Repeat([]byte{1, 2, 3}, 2000)},
	}
	h := spaHandler(static)
	get := func(p string, hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	w := get("/assets/app-1.js", map[string]string{"Accept-Encoding": "br, gzip;q=0.8"})
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("gzip response: %d %v", w.Code, w.Header())
	}
	if w.Body.Len() >= len(js) {
		t.Fatalf("compressed %d >= raw %d", w.Body.Len(), len(js))
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(zr); !bytes.Equal(got, js) {
		t.Fatal("decompressed body differs from the asset")
	}

	// 不接受 gzip、显式 q=0、带 Range、太小、不可压缩类型：原样返回
	for name, c := range map[string]struct {
		path string
		hdr  map[string]string
	}{
		"no accept": {"/assets/app-1.js", nil},
		"q=0":       {"/assets/app-1.js", map[string]string{"Accept-Encoding": "gzip;q=0"}},
		"range":     {"/assets/app-1.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"}},
		"tiny":      {"/assets/tiny-2.js", map[string]string{"Accept-Encoding": "gzip"}},
		"woff2":     {"/assets/font.woff2", map[string]string{"Accept-Encoding": "gzip"}},
	} {
		w := get(c.path, c.hdr)
		if w.Header().Get("Content-Encoding") != "" || (w.Code != http.StatusOK && w.Code != http.StatusPartialContent) {
			t.Errorf("%s: %d %v", name, w.Code, w.Header())
		}
	}
	// SPA 回退仍返回 index.html
	if w := get("/today", map[string]string{"Accept-Encoding": "gzip"}); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "root") {
		t.Fatalf("spa fallback: %d %q", w.Code, w.Body.String())
	}
}

func TestAcceptsGzip(t *testing.T) {
	for v, want := range map[string]bool{"gzip": true, "br, gzip": true, "GZIP;q=0.5": true, "gzip;q=0": false, "gzip; q=0.000": false, "br": false, "": false, "identity, gzip;q=1": true} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", v)
		if got := acceptsGzip(req); got != want {
			t.Errorf("%q = %v, want %v", v, got, want)
		}
	}
}
