package web

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func gunzip(t *testing.T, body []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("not gzip: %v", err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func serveGzip(h http.Handler, acceptGzip bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/x", nil)
	if acceptGzip {
		r.Header.Set("Accept-Encoding", "gzip")
	}
	w := httptest.NewRecorder()
	gzipAPI(h).ServeHTTP(w, r)
	return w
}

func TestGzipAPICompressesLargeJSON(t *testing.T) {
	payload := map[string]string{"data": strings.Repeat("沪深300 估值分位 ", 400)}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, payload) })

	w := serveGzip(h, true)
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") || w.Header().Get("Content-Length") != "" {
		t.Fatalf("large JSON should be gzipped: %d %v", w.Code, w.Header())
	}
	var got map[string]string
	if err := json.Unmarshal(gunzip(t, w.Body.Bytes()), &got); err != nil || got["data"] != payload["data"] {
		t.Fatalf("decoded body differs: %v", err)
	}

	if w := serveGzip(h, false); w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Body.String(), "估值分位") {
		t.Fatalf("client without gzip must get plain JSON: %v", w.Header())
	}
}

func TestGzipAPIKeepsSmallAndErrorBodiesPlain(t *testing.T) {
	small := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) })
	if w := serveGzip(small, true); w.Header().Get("Content-Encoding") != "" || strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
		t.Fatalf("small JSON: %v %q", w.Header(), w.Body.String())
	}
	notFound := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "not found") })
	if w := serveGzip(notFound, true); w.Code != http.StatusNotFound || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("error body: %d %v", w.Code, w.Header())
	}
	empty := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if w := serveGzip(empty, true); w.Code != http.StatusNoContent || w.Header().Get("Content-Encoding") != "" || w.Body.Len() != 0 {
		t.Fatalf("204: %d %v", w.Code, w.Header())
	}
	nothing := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	if w := serveGzip(nothing, true); w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("handler that writes nothing: %d", w.Code)
	}
}

func TestGzipAPISkipsSSEAndEncodedOrBinaryBodies(t *testing.T) {
	big := []byte(strings.Repeat("data: tick\n\n", 400))
	// SSE：Flusher 断言必须成立、首个事件必须在处理器返回前送出（不被缓冲），且不压缩。
	var rec *httptest.ResponseRecorder
	flushedEarly := false
	sse := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("gzip writer must implement http.Flusher for SSE")
			return
		}
		if _, ok := w.(interface{ Unwrap() http.ResponseWriter }); !ok {
			t.Error("gzip writer must expose Unwrap for http.ResponseController write deadlines")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(": connected\n\n"))
		flusher.Flush()
		flushedEarly = rec.Flushed && strings.Contains(rec.Body.String(), ": connected")
		_, _ = w.Write(big)
	})
	r := httptest.NewRequest(http.MethodGet, "/api/stream", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	gzipAPI(sse).ServeHTTP(rec, r)
	if !flushedEarly || rec.Header().Get("Content-Encoding") != "" || !bytes.HasSuffix(rec.Body.Bytes(), big) {
		t.Fatalf("SSE must pass through unbuffered: flushedEarly=%v %v", flushedEarly, rec.Header())
	}

	encoded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "br")
		_, _ = w.Write(big)
	})
	if w := serveGzip(encoded, true); w.Header().Get("Content-Encoding") != "br" || !bytes.Equal(w.Body.Bytes(), big) {
		t.Fatalf("already encoded body must pass through: %v", w.Header())
	}
	binary := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(big)
	})
	if w := serveGzip(binary, true); w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("binary download must pass through: %v", w.Header())
	}
}

func TestAPIRoutesServeGzipThroughServerHandler(t *testing.T) {
	h := newTestServer(t)
	cookies := testAdminCookies(t, h)
	r := httptest.NewRequest(http.MethodGet, "http://localhost/api/metrics", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("metrics over gzip: %d %v", w.Code, w.Header())
	}
	if !strings.Contains(string(gunzip(t, w.Body.Bytes())), "cn.hs300.close") {
		t.Fatal("decompressed metrics missing content")
	}
}

func TestSpaIndexRevalidatesWithETagAndMissingAssetsAre404(t *testing.T) {
	static := fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html><div id=root></div>")},
		"assets/app-1.js": {Data: []byte("export {}")},
	}
	h := spaHandler(static)
	get := func(p, inm string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, p, nil)
		if inm != "" {
			r.Header.Set("If-None-Match", inm)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := get("/", "")
	etag := w.Header().Get("ETag")
	if w.Code != http.StatusOK || etag == "" || w.Header().Get("Cache-Control") != spaIndexCacheControl ||
		!strings.Contains(w.Header().Get("Cloudflare-CDN-Cache-Control"), "stale-while-revalidate=60") {
		t.Fatalf("index headers: %d %v", w.Code, w.Header())
	}
	if w := get("/", etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("matching ETag must give 304: %d", w.Code)
	}
	if w := get("/", `"other", `+strings.TrimPrefix(etag, "W/")); w.Code != http.StatusNotModified {
		t.Fatalf("weak comparison in a list must match: %d", w.Code)
	}
	if w := get("/", `"other"`); w.Code != http.StatusOK {
		t.Fatalf("stale ETag must get the page: %d", w.Code)
	}
	// 部署后旧页面请求旧分块：必须是 404，不能回落为 HTML（否则浏览器把 HTML 当模块执行，白屏）。
	if w := get("/assets/app-old.js", ""); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "root") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing chunk: %d %q", w.Code, w.Body.String())
	}
	if w := get("/assets/app-1.js", ""); w.Code != http.StatusOK {
		t.Fatalf("existing chunk: %d", w.Code)
	}
}
