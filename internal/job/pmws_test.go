package job

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"market-thermometer/internal/ws"
)

func TestPMWSBacksOffAfterHandshakeWithoutData(t *testing.T) {
	for _, feed := range []string{"spot", "book"} {
		t.Run(feed, func(t *testing.T) {
			t.Parallel()
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, rw, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				attempts.Add(1)
				hash := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
				fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(hash[:]))
				_ = rw.Flush()
			}))
			defer srv.Close()
			f := NewPMWSFeed("", "")
			f.dial = func(ctx context.Context, _, _ string) (*ws.Conn, error) {
				return ws.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "")
			}
			var run func(context.Context)
			if feed == "spot" {
				f.SetTargets([]string{"BTCUSDT"}, nil)
				run = f.runSpotLoop
			} else {
				f.SetTargets(nil, []string{"token"})
				run = f.runBookLoop
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			run(ctx)
			if n := attempts.Load(); n < 2 || n > 4 {
				t.Fatalf("got %d handshakes in five seconds, want 2–4", n)
			}
		})
	}
}

// X1b：现货 WS 主站 451 时切换公共镜像；pm_spot 的 symbol 与中间价语义不变。
func TestPMWSSpotFallsBackToMirrorOn451AndKeepsSemantics(t *testing.T) {
	payload := []byte(`{"stream":"btcusdt@bookTicker","data":{"s":"BTCUSDT","b":"100","a":"102"}}`)
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw, closeConn := hijackHandshake(t, w, r)
		defer closeConn()
		if rw == nil {
			return
		}
		rw.Write([]byte{0x81, byte(len(payload))})
		rw.Write(payload)
		_ = rw.Flush()
	}))
	defer mirror.Close()
	f := NewPMWSFeed("", "")
	f.dial = func(ctx context.Context, u, _ string) (*ws.Conn, error) {
		if strings.HasPrefix(u, "wss://stream.binance.com") {
			return nil, &ws.HandshakeError{Status: 451}
		}
		return ws.Dial(ctx, "ws"+strings.TrimPrefix(mirror.URL, "http"), "")
	}
	f.SetTargets([]string{"BTCUSDT"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.runSpotLoop(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if price, ok := f.FreshSpot("BTCUSDT", time.Now(), 2*time.Second); ok {
			if price != 101 {
				t.Fatalf("pm_spot 中间价语义改变：%v", price)
			}
			if _, ok := f.FreshSpot("ETHUSDT", time.Now(), 2*time.Second); ok {
				t.Fatal("pm_spot 出现未订阅的 symbol")
			}
			if !f.spotGate.Blocked("wss://stream.binance.com:9443", time.Now()) {
				t.Fatal("451 主站未短路")
			}
			cancel()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("镜像未收到现货价")
}

// X1b：全部候选短路时等待恢复，不发起拨号。
func TestPMWSSpotAllBlockedWaitsWithoutDial(t *testing.T) {
	var calls atomic.Int32
	f := NewPMWSFeed("", "")
	f.dial = func(_ context.Context, _, _ string) (*ws.Conn, error) {
		calls.Add(1)
		return nil, &ws.HandshakeError{Status: 451}
	}
	f.SetTargets([]string{"BTCUSDT"}, nil)
	for _, base := range pmSpotBases {
		f.spotGate.Block(base, time.Now())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	f.runSpotLoop(ctx)
	if calls.Load() != 0 || time.Since(start) < 100*time.Millisecond {
		t.Fatalf("calls=%d elapsed=%s", calls.Load(), time.Since(start))
	}
}
