package job

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"market-thermometer/internal/quote"
)

type fakeQuoteEngine struct {
	mu      sync.Mutex
	quotes  [][]quote.Key
	focus   [][]quote.Key
	publish quote.Publisher
}

func (f *fakeQuoteEngine) SetInterest(quotes, focus []quote.Key) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quotes = append(f.quotes, slices.Clone(quotes))
	f.focus = append(f.focus, slices.Clone(focus))
}
func (f *fakeQuoteEngine) SetPublisher(p quote.Publisher) { f.publish = p }
func (f *fakeQuoteEngine) Stats() quote.Stats {
	return quote.Stats{Samples: 4, Successes: 3, LastErr: "x", Source: "通达信批量报价"}
}

func (f *fakeQuoteEngine) last() (quotes, focus []quote.Key) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.quotes) == 0 {
		return nil, nil
	}
	return f.quotes[len(f.quotes)-1], f.focus[len(f.focus)-1]
}

// A 股主题委托给行情引擎：quote 主题进快照、bar/minute/tick 主题进焦点；引擎推送原样到订阅者；
// 退订后宽限期满才缩小关注范围；旧的批量轮询不再启动。
func TestLiveQuoteHubDelegatesToEngine(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return true })
	h.quoteIdleGrace = 30 * time.Millisecond
	var batchCalls atomic.Int32
	h.SetStockBatch(func(_ context.Context, _ []StockQuoteRequest) (map[string]any, error) {
		batchCalls.Add(1)
		return nil, nil
	})
	engine := &fakeQuoteEngine{}
	h.SetQuoteEngine(engine)
	t.Cleanup(h.Close)

	quotes, stopQuotes := h.Subscribe("quote:stock:000001", "quote:index:sh000001")
	bars, stopBars := h.Subscribe("bar:stock:600519:1m", "tick:stock:600519", "quote:stock:600519")
	q, f := engine.last()
	if len(q) != 3 || len(f) != 1 || f[0] != (quote.Key{Kind: "stock", Code: "600519"}) {
		t.Fatalf("interest: quotes %v focus %v", q, f)
	}
	engine.publish("bar:stock:600519:1m", quote.EventBar, quote.BarEvent{Code: "600519", Period: "1m"})
	engine.publish("quote:index:sh000001", quote.EventQuote, quote.Quote{Kind: "index", Code: "sh000001", Price: 3300})
	select {
	case ev := <-bars:
		if ev.Type != quote.EventBar {
			t.Fatalf("bar event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("bar event not delivered")
	}
	select {
	case ev := <-quotes:
		if ev.Type != quote.EventQuote {
			t.Fatalf("quote event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("quote event not delivered")
	}

	stopBars()
	if _, f := engine.last(); len(f) != 1 {
		t.Fatal("focus must be kept during grace period")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if q, f := engine.last(); len(f) == 0 && len(q) == 2 {
			break
		}
		if time.Now().After(deadline) {
			q, f := engine.last()
			t.Fatalf("interest not shrunk after grace: %v %v", q, f)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stopQuotes()
	if n := batchCalls.Load(); n != 0 {
		t.Fatalf("legacy batch poller must not run with engine: %d", n)
	}
	if !h.HasStockBatch() || h.QuoteSourceLabel() != "通达信批量报价" {
		t.Fatalf("label %q", h.QuoteSourceLabel())
	}
	if s := h.QuoteStats(); s.Samples != 4 || s.Successes != 3 {
		t.Fatalf("stats from engine: %+v", s)
	}
}
