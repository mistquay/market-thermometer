package web

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// 前端静态文件的 gzip：Go 服务原先一律原样返回，EChart 等大分块要传 3–4 倍的字节。
// 经 Cloudflare 时，边缘节点缓存未命中（每次部署后分块名都变）要回源整块传输；直连或反向代理不压缩时每次都传原样。
// 构建产物是只读的嵌入文件，按文件压缩一次后缓存在内存（全部分块压缩后约 1–2 MiB）。

// gzipMinSize 以下的文件压缩收益抵不过开销，原样返回。
const gzipMinSize = 1024

// 只列 Go 内置 MIME 表里有的扩展名（镜像里没有 /etc/mime.types），保证压缩后仍带正确的 Content-Type。
var gzipExt = map[string]bool{".js": true, ".mjs": true, ".css": true, ".html": true, ".svg": true, ".json": true}

type staticGzip struct {
	fs    fs.FS
	mu    sync.Mutex
	cache map[string][]byte // 路径 → 压缩后字节；nil 表示不值得压缩
}

func newStaticGzip(static fs.FS) *staticGzip {
	return &staticGzip{fs: static, cache: map[string][]byte{}}
}

// acceptsGzip 判断客户端是否接受 gzip（忽略 q=0 的显式拒绝）。
func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if v, ok := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q="); ok {
			q, err := strconv.ParseFloat(v, 64)
			return err == nil && q > 0
		}
		return true
	}
	return false
}

// compressed 返回 p 的 gzip 字节；不适合压缩（类型、太小、压缩后不更小）或读取失败时返回 nil。
func (g *staticGzip) compressed(p string) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	if data, ok := g.cache[p]; ok {
		return data
	}
	var out []byte
	if raw, err := fs.ReadFile(g.fs, p); err == nil && len(raw) >= gzipMinSize {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if _, err := zw.Write(raw); err == nil && zw.Close() == nil && buf.Len() < len(raw) {
			out = buf.Bytes()
		}
	}
	g.cache[p] = out
	return out
}

// serve 在可以时用 gzip 返回 p（已确认是存在的普通文件）；返回 false 表示交给原样返回的路径。
// 带 Range 的请求不压缩（gzip 后的字节区间与原文件对不上）。
func (g *staticGzip) serve(w http.ResponseWriter, r *http.Request, p string) bool {
	if !gzipExt[path.Ext(p)] {
		return false
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if r.Header.Get("Range") != "" || !acceptsGzip(r) {
		return false
	}
	data := g.compressed(p)
	if data == nil {
		return false
	}
	h := w.Header()
	if ct := mime.TypeByExtension(path.Ext(p)); ct != "" {
		h.Set("Content-Type", ct)
	}
	h.Set("Content-Encoding", "gzip")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}
