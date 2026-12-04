package job

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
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

// writeWSText 写一帧服务端文本消息（不掩码），支持 >125 字节载荷。
func writeWSText(rw *bufio.ReadWriter, payload []byte) {
	n := len(payload)
	switch {
	case n < 126:
		rw.Write([]byte{0x81, byte(n)})
	case n <= 65535:
		rw.Write([]byte{0x81, 126, byte(n >> 8), byte(n)})
	default:
		var hdr [10]byte
		hdr[0], hdr[1] = 0x81, 127
		binary.BigEndian.PutUint64(hdr[2:], uint64(n))
		rw.Write(hdr[:])
	}
	rw.Write(payload)
	_ = rw.Flush()
}

// spotFixtureServer 用给定载荷起一个 WS 服务端，返回 feed 的 dial 覆盖。
func spotFixtureServer(t *testing.T, payloads ...[]byte) (*httptest.Server, *PMWSFeed) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw, closeConn := hijackHandshake(t, w, r)
		defer closeConn()
		if rw == nil {
			return
		}
		for _, p := range payloads {
			writeWSText(rw, p)
		}
		// 保持连接打开直到客户端断开。
		io.Copy(io.Discard, rw)
	}))
	t.Cleanup(srv.Close)
	f := NewPMWSFeed("", "")
	f.dial = func(ctx context.Context, _, _ string) (*ws.Conn, error) {
		return ws.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "")
	}
	return srv, f
}

// RO0：真实 bookTicker 夹具里 B/A 是挂单量，大小写不敏感匹配会覆盖 b/a 买一卖一价。
// 断言 pm_spot 的 symbol 与中间价语义：mid=(b+a)/2，而不是 (B+A)/2。
func TestPMWSSpotBookTickerRealFixtureKeepsPriceSemantics(t *testing.T) {
	raw, err := os.ReadFile("testdata/binance_book_ticker.json")
	if err != nil {
		t.Fatal(err)
	}
	// 先打印旧结构体（只声明 s/b/a）的解码结果，确认错值来源。
	var old struct {
		Data struct {
			S string `json:"s"`
			B string `json:"b"`
			A string `json:"a"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatalf("旧结构体解码错误：%v", err)
	}
	t.Logf("旧结构体解码结果：s=%s b=%s a=%s（B/A 挂单量覆盖了 b/a 价格）", old.Data.S, old.Data.B, old.Data.A)
	_, f := spotFixtureServer(t, raw)
	f.SetTargets([]string{"BTCUSDT"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.runSpotLoop(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if price, ok := f.FreshSpot("BTCUSDT", time.Now(), 2*time.Second); ok {
			const want = (52867.36 + 52867.37) / 2
			if math.Abs(price-want) > 1e-9 {
				t.Fatalf("pm_spot 中间价=%v，want %v（买一卖一价均值，不是挂单量均值）", price, want)
			}
			if _, ok := f.FreshSpot("ETHUSDT", time.Now(), 2*time.Second); ok {
				t.Fatal("pm_spot 出现未订阅的 symbol")
			}
			cancel()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("未收到现货价")
}

// RO0：WS 中间价与最近一次 REST 价偏差超过 20% 时丢弃；无 REST 参考或偏差在阈值内正常接收。
func TestPMWSSpotGuardsAgainstRESTDeviation(t *testing.T) {
	deviant := []byte(`{"stream":"btcusdt@bookTicker","data":{"u":1,"s":"BTCUSDT","b":"100","B":"9","a":"102","A":"9"}}`)
	normal := []byte(`{"stream":"btcusdt@bookTicker","data":{"u":2,"s":"BTCUSDT","b":"52867.36","B":"1","a":"52867.37","A":"1"}}`)
	_, f := spotFixtureServer(t, deviant, normal)
	f.SetRESTSpot("BTCUSDT", 52867)
	f.SetTargets([]string{"BTCUSDT"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.runSpotLoop(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if price, ok := f.FreshSpot("BTCUSDT", time.Now(), 2*time.Second); ok {
			if price < 50000 {
				t.Fatalf("偏差超 20%% 的 WS 价未被丢弃：%v", price)
			}
			cancel()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("阈值内的 WS 价应被接收")
}
