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
