package job

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// hijackHandshake 完成 101 握手，返回裸连接供测试读写帧。
func hijackHandshake(t *testing.T, w http.ResponseWriter, r *http.Request) (*bufio.ReadWriter, func()) {
	t.Helper()
	conn, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		t.Error(err)
		return nil, func() {}
	}
	hash := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(hash[:]))
	_ = rw.Flush()
	return rw, func() { conn.Close() }
}

// readClientFrame 读完客户端一帧（掩码），避免服务端提前关连接。
func readClientFrame(rw *bufio.ReadWriter) error {
	header := make([]byte, 2)
	if _, err := io.ReadFull(rw, header); err != nil {
		return err
	}
	n := int(header[1] & 0x7f)
	if n == 126 {
		ext := make([]byte, 2)
		if _, err := io.ReadFull(rw, ext); err != nil {
			return err
		}
		n = int(ext[0])<<8 | int(ext[1])
	}
	discard := make([]byte, 4+n)
	_, err := io.ReadFull(rw, discard)
	return err
}

// X1：现货 WS 主站 451 握手失败时短路并切换镜像；短路期内跳过主站。
func TestLiveExchangeBinanceFallsBackToMirrorOn451(t *testing.T) {
	var primaryCalls, mirrorCalls atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		primaryCalls.Add(1)
		w.WriteHeader(http.StatusUnavailableForLegalReasons)
	}))
	defer primary.Close()
	payload := []byte(`{"e":"24hrTicker","E":1796043000000,"s":"BTCUSDT","c":"96250.1","P":"1.5"}`)
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorCalls.Add(1)
		rw, closeConn := hijackHandshake(t, w, r)
		defer closeConn()
		if rw == nil || readClientFrame(rw) != nil {
			return
		}
		rw.Write([]byte{0x81, byte(len(payload))})
		rw.Write(payload)
		_ = rw.Flush()
	}))
	defer mirror.Close()
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	feed := exchangeFeed{
		source: "binance",
		urls:   []string{"ws" + strings.TrimPrefix(primary.URL, "http"), "ws" + strings.TrimPrefix(mirror.URL, "http")},
		args:   map[string]any{"method": "SUBSCRIBE", "params": []string{"btcusdt@ticker"}, "id": 1},
		decode: decodeBinanceLive,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !h.readExchange(ctx, feed, "") || primaryCalls.Load() != 1 || mirrorCalls.Load() != 1 {
		t.Fatalf("failover: primary=%d mirror=%d", primaryCalls.Load(), mirrorCalls.Load())
	}
	if !h.venueGate.Blocked(feed.urls[0], time.Now()) {
		t.Fatal("451 主站未短路")
	}
	if !h.readExchange(ctx, feed, "") || primaryCalls.Load() != 1 || mirrorCalls.Load() != 2 {
		t.Fatalf("blocked primary must be skipped: primary=%d mirror=%d", primaryCalls.Load(), mirrorCalls.Load())
	}
}

// X1：全部候选短路时等待恢复而不是空转重试，且不发请求。
func TestLiveExchangeAllBlockedWaitsWithoutRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnavailableForLegalReasons)
	}))
	defer srv.Close()
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	feed := exchangeFeed{source: "binance", urls: []string{url}, args: map[string]any{}, decode: decodeBinanceLive}
	h.venueGate.Block(url, time.Now())
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	if h.readExchange(ctx, feed, "") {
		t.Fatal("全部短路时不应收到数据")
	}
	if calls.Load() != 0 {
		t.Fatalf("短路地址仍被请求 %d 次", calls.Load())
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Fatal("应等待到期/ctx 取消，而不是立即返回空转")
	}
}
