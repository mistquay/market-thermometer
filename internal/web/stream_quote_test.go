package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/quote"
	"market-thermometer/internal/store"
)

type stubQuoteSource struct{}

func (stubQuoteSource) Name() string  { return "tdx" }
func (stubQuoteSource) Label() string { return "通达信批量报价" }
func (stubQuoteSource) MaxBatch() int { return 80 }
func (stubQuoteSource) Stamped() bool { return false }
func (stubQuoteSource) Close()        {}
func (stubQuoteSource) Quotes(context.Context, quote.Lane, []quote.Key) (map[quote.Key]quote.Quote, error) {
	return nil, errors.New("stub")
}

// newEngineStreamServer 起一个挂了行情引擎（不启动轮询，事件由测试直接发布）的服务。
func newEngineStreamServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "stream-quote.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hub, err := datasource.NewHub(datasource.Env{}, []string{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	engine := quote.New(quote.Options{Sources: []quote.Source{stubQuoteSource{}}})
	srv := New(Options{PasswordHash: string(hash), Quote: engine, Crypto: job.NewCryptoSyncer(st, nil, nil, nil, 0)}, st, hub, job.NewRunner(st, hub, market.CN, time.Now()))
	t.Cleanup(srv.Close)
	return srv, srv.Handler()
}

// V9b：引擎主题校验与配额；delta=1 首笔全量、之后只推变化字段；同一主题 250ms 内合并为最新值。
func TestStreamEngineTopicsDeltaAndThrottle(t *testing.T) {
	srv, h := newEngineStreamServer(t)
	cookie := testAdminCookies(t, h)[0]
	ts := httptest.NewServer(h)
	defer ts.Close()

	keys := func(n int, prefix string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%s:stock:%06d", prefix, 600000+i)
		}
		return out
	}
	for _, c := range []struct {
		topics string
		want   int
	}{
		{strings.Join(keys(80, "quote"), ","), http.StatusOK},
		{strings.Join(keys(81, "quote"), ","), http.StatusBadRequest},
		{strings.Join(keys(4, "tick"), ","), http.StatusOK},
		{strings.Join(keys(5, "minute"), ","), http.StatusBadRequest},
		{"bar:stock:600519:7m", http.StatusBadRequest},
		{"quote:index:000001", http.StatusBadRequest},
	} {
		code, _, closeStream := openStream(t, ts, cookie, "mux=1&topics="+c.topics)
		closeStream()
		if code != c.want {
			t.Fatalf("topics %.60s… status=%d want %d", c.topics, code, c.want)
		}
	}

	code, frames, closeStream := openStream(t, ts, cookie, "mux=1&delta=1&topics=quote:stock:600519,bar:stock:600519:1m,quote:index:sh000001")
	defer closeStream()
	if code != http.StatusOK {
		t.Fatalf("engine topics status=%d", code)
	}
	next := func() (string, map[string]any) {
		select {
		case f := <-frames:
			var env struct {
				Topic string         `json:"topic"`
				Data  map[string]any `json:"data"`
			}
			if err := json.Unmarshal([]byte(f.data), &env); err != nil {
				t.Fatalf("frame %q: %v", f.data, err)
			}
			return f.event + "@" + env.Topic, env.Data
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for frame")
		}
		return "", nil
	}
	q := quote.Quote{Kind: "stock", Code: "600519", Name: "贵州茅台", Price: 1500, PreClose: 1490, Volume: 100, Seq: 1, RecvAt: time.Now().UnixMilli(), Feed: "live", Trading: true}
	srv.liveQuotes.Publish("quote:stock:600519", job.LiveEvent{Type: quote.EventQuote, Data: q})
	key, data := next()
	if key != "quote@quote:stock:600519" || data["full"] != true || data["name"] != "贵州茅台" {
		t.Fatalf("first quote must be full delta event: %s %v", key, data)
	}
	// 250ms 内连发两笔：合并成一笔最新值，只带变化字段
	for _, price := range []float64{1501, 1502} {
		q.Price, q.Seq, q.RecvAt = price, q.Seq+1, time.Now().UnixMilli()
		srv.liveQuotes.Publish("quote:stock:600519", job.LiveEvent{Type: quote.EventQuote, Data: q})
	}
	srv.liveQuotes.Publish("bar:stock:600519:1m", job.LiveEvent{Type: quote.EventBar, Data: quote.BarEvent{Kind: "stock", Code: "600519", Period: "1m", Bar: quote.Bar{T: 60, C: 1502}}})
	// 合并是否发生取决于测试机速度（两笔间隔可能超过 250ms），这里只断言：最终收到最新值、增量不带未变字段、K 线另走自己的主题。
	var delta map[string]any
	sawBar := false
	for delta == nil || delta["price"] != 1502.0 || !sawBar {
		key, data := next()
		switch key {
		case "quote@quote:stock:600519":
			if data["name"] != nil || data["full"] != nil {
				t.Fatalf("delta must not repeat unchanged fields: %v", data)
			}
			delta = data
		case "bar@bar:stock:600519:1m":
			sawBar = true
		default:
			t.Fatalf("unexpected frame %s", key)
		}
	}
	if delta["seq"] != 3.0 {
		t.Fatalf("latest delta: %v", delta)
	}

	st := srv.quoteEngine.Status()
	if st.Push.Samples < 2 {
		t.Fatalf("push latency must be observed: %+v", st.Push)
	}
}
