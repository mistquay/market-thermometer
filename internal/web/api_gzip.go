package web

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
)

// v4 P1：API 响应 gzip。源站原先只压缩静态分块，scores（约 357KB）、series、screener、news 等 JSON
// 经隧道回源时原样传输。这里在客户端接受 gzip 且响应体 ≥ 1KB 时压缩；
// SSE（text/event-stream：/api/stream、AI 流式对话）、已带 Content-Encoding 的响应与二进制下载原样透传。
// 是否压缩在第一次写出时按响应头决定，与路径无关，新加的流式接口只要声明 text/event-stream 就不会被缓冲。

const apiGzipMinSize = 1024

var apiGzipWriters = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
	return zw
}}

// gzipAPI 包装 API 处理器；HEAD、带 Range 或不接受 gzip 的请求直接放行。
func gzipAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead || r.Header.Get("Range") != "" || !acceptsGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		gw := &gzipResponseWriter{rw: w}
		defer gw.finish()
		next.ServeHTTP(gw, r)
	})
}

const (
	gzipUndecided = iota
	gzipPlain
	gzipOn
)

// gzipResponseWriter 先缓冲不足 1KB 的响应体：够 1KB 就开始压缩，处理器结束时仍不足 1KB 则原样写出。
// 实现 Flush 与 Unwrap：SSE 处理器的 http.Flusher 断言与 http.ResponseController 写超时都能透传到底层连接。
type gzipResponseWriter struct {
	rw     http.ResponseWriter
	status int
	mode   int
	buf    []byte
	zw     *gzip.Writer
}

func (g *gzipResponseWriter) Header() http.Header         { return g.rw.Header() }
func (g *gzipResponseWriter) Unwrap() http.ResponseWriter { return g.rw }

func (g *gzipResponseWriter) WriteHeader(code int) {
	if code < http.StatusOK { // 1xx 信息性响应可以有多个，直接透传
		g.rw.WriteHeader(code)
		return
	}
	if g.status != 0 {
		return
	}
	g.status = code
	if !gzipEligible(code, g.rw.Header()) {
		g.startPlain()
	}
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if g.status == 0 {
		g.WriteHeader(http.StatusOK)
	}
	switch g.mode {
	case gzipPlain:
		return g.rw.Write(p)
	case gzipOn:
		return g.zw.Write(p)
	}
	g.buf = append(g.buf, p...)
	if len(g.buf) >= apiGzipMinSize {
		if err := g.startGzip(); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Flush：还在缓冲时按“小响应”原样写出（主动 Flush 的处理器要的是尽快送达，不是压缩）。
func (g *gzipResponseWriter) Flush() {
	if g.mode == gzipUndecided {
		if g.status == 0 {
			g.status = http.StatusOK
		}
		g.startPlain()
	}
	if g.mode == gzipOn {
		_ = g.zw.Flush()
	}
	if f, ok := g.rw.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) startPlain() {
	g.mode = gzipPlain
	g.rw.WriteHeader(g.status)
	if len(g.buf) > 0 {
		_, _ = g.rw.Write(g.buf)
		g.buf = nil
	}
}

func (g *gzipResponseWriter) startGzip() error {
	g.mode = gzipOn
	h := g.rw.Header()
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	g.rw.WriteHeader(g.status)
	g.zw = apiGzipWriters.Get().(*gzip.Writer)
	g.zw.Reset(g.rw)
	_, err := g.zw.Write(g.buf)
	g.buf = nil
	return err
}

// finish 在处理器返回后收尾：未写任何内容时交给 net/http 默认处理；不足 1KB 原样写出；压缩中则写完 gzip 尾部。
func (g *gzipResponseWriter) finish() {
	switch g.mode {
	case gzipUndecided:
		if g.status == 0 && len(g.buf) == 0 {
			return
		}
		if g.status == 0 {
			g.status = http.StatusOK
		}
		g.startPlain()
	case gzipOn:
		_ = g.zw.Close()
		g.zw.Reset(io.Discard)
		apiGzipWriters.Put(g.zw)
		g.zw = nil
	}
}

// gzipEligible：只压缩带正文的成功或错误响应中的 JSON 与文本；事件流、已编码内容与二进制一律透传。
func gzipEligible(status int, h http.Header) bool {
	if status == http.StatusNoContent || status == http.StatusNotModified {
		return false
	}
	if h.Get("Content-Encoding") != "" {
		return false
	}
	ct := h.Get("Content-Type")
	if ct == "" {
		return false
	}
	media, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	switch {
	case media == "text/event-stream":
		return false
	case strings.HasPrefix(media, "text/"):
		return true
	case media == "application/json", strings.HasSuffix(media, "+json"), media == "application/javascript", media == "application/xml":
		return true
	}
	return false
}
