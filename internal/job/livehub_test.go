package job

import (
	"context"
	ds "market-thermometer/internal/datasource"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveQuoteHubSharesStockSamplingAndStopsOnUnsubscribe(t *testing.T) {
	var calls atomic.Int64
	h := NewLiveQuoteHub(nil, func(context.Context, string, string) (any, error) { return calls.Add(1), nil }, func() bool { return true })
	t.Cleanup(h.Close)
	h.stockEvery = 35 * time.Millisecond
	a, stopA := h.Subscribe("quote:stock:600519")
	b, stopB := h.Subscribe("quote:stock:600519")
	for want := int64(1); want <= 3; want++ {
		for _, events := range []<-chan LiveEvent{a, b} {
			select {
			case event := <-events:
				if event.Type != "stock_quote" || event.Data != want {
					t.Fatalf("expected tick %d published once: %+v", want, event)
				}
			case <-time.After(time.Second):
				t.Fatalf("missing tick %d", want)
			}
		}
	}
	stopA()
	select {
	case event := <-b:
		if event.Data != int64(4) {
			t.Fatalf("remaining subscriber: %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("remaining subscriber stopped receiving data")
	}
	stopB()
	h.wg.Wait()
	if got := calls.Load(); got != 4 {
		t.Fatalf("upstream called %d times for four shared events", got)
	}
}

func TestLiveQuoteHubNewsDoesNotDuplicateMixedSubscription(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return true })
	t.Cleanup(h.Close)
	events, stop := h.Subscribe("news", "news:important")
	defer stop()
	h.PublishNews(ds.NewsItem{ID: "n1", Title: "重要", Importance: 2})
	select {
	case event := <-events:
		if event.Type != "news" {
			t.Fatalf("event=%+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("missing news")
	}
	select {
	case event := <-events:
		t.Fatalf("duplicate news=%+v", event)
	case <-time.After(30 * time.Millisecond):
	}
}

func TestLiveQuoteHubSummarizesLargeNewsBurst(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return true })
	t.Cleanup(h.Close)
	events, stop := h.Subscribe("news")
	defer stop()
	for i := 0; i < 21; i++ {
		h.PublishNews(ds.NewsItem{ID: "n" + strconv.Itoa(i), Title: "快讯"})
	}
	select {
	case event := <-events:
		if event.Type != "news_summary" {
			t.Fatalf("event type=%q", event.Type)
		}
		data, ok := event.Data.(map[string]any)
		if !ok || data["topic"] != "news" || data["count"] != 21 || data["important"] != false {
			t.Fatalf("event=%+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("missing burst summary")
	}
	select {
	case event := <-events:
		t.Fatalf("unexpected individual burst event=%+v", event)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLiveQuoteHubNewsSummaryCountsImportantTopic(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return true })
	t.Cleanup(h.Close)
	allEvents, stopAll := h.Subscribe("news")
	importantEvents, stopImportant := h.Subscribe("news:important")
	defer stopAll()
	defer stopImportant()
	for i := 0; i < 21; i++ {
		importance := 0
		if i%4 == 0 {
			importance = 2
		}
		h.PublishNews(ds.NewsItem{ID: "summary-" + strconv.Itoa(i), Title: "快讯", Importance: importance, FirstSeen: int64(i + 1)})
	}
	for _, events := range []<-chan LiveEvent{allEvents, importantEvents} {
		select {
		case event := <-events:
			if event.Type != "news_summary" {
				t.Fatalf("event type=%q", event.Type)
			}
			data := event.Data.(map[string]any)
			if data["topic"] == "news" && (data["count"] != 21 || data["important"] != false || data["minFirstSeen"] != int64(1)) {
				t.Fatalf("news summary=%+v", data)
			}
			if data["topic"] == "news:important" && (data["count"] != 6 || data["important"] != true || data["minFirstSeen"] != int64(1)) {
				t.Fatalf("important summary=%+v", data)
			}
		case <-time.After(time.Second):
			t.Fatal("missing summary")
		}
	}
}

func TestLiveQuoteHubPublishesEveryNewsItemInBurst(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return true })
	t.Cleanup(h.Close)
	events, stop := h.Subscribe("news")
	defer stop()
	for i := 0; i < 20; i++ {
		h.PublishNews(ds.NewsItem{ID: "batch-" + strconv.Itoa(i), Title: "快讯"})
	}
	seen := map[string]bool{}
	deadline := time.After(time.Second)
	for len(seen) < 20 {
		select {
		case event := <-events:
			if event.Type != "news" {
				t.Fatalf("event type=%q", event.Type)
			}
			item, ok := event.Data.(NewsEvent)
			if !ok {
				t.Fatalf("event data=%T", event.Data)
			}
			seen[item.ID] = true
		case <-deadline:
			t.Fatalf("received %d/20 news items", len(seen))
		}
	}
}

func TestLiveQuoteHubStockInitialSnapshotOutsideSession(t *testing.T) {
	var calls atomic.Int64
	h := NewLiveQuoteHub(nil, func(context.Context, string, string) (any, error) { return calls.Add(1), nil }, func() bool { return false })
	t.Cleanup(h.Close)
	h.stockEvery = 10 * time.Millisecond
	a, stop := h.Subscribe("quote:fund:513180")
	defer stop()
	select {
	case <-a:
	case <-time.After(time.Second):
		t.Fatal("missing initial quote")
	}
	select {
	case <-a:
		t.Fatal("upstream sampled outside of trading session")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestLiveQuoteHubBatchesStockTopics(t *testing.T) {
	var batches atomic.Int64
	h := NewLiveQuoteHub(nil, nil, func() bool { return true })
	h.SetStockBatch(func(_ context.Context, requests []StockQuoteRequest) (map[string]any, error) {
		batches.Add(1)
		if len(requests) != 2 {
			t.Fatalf("batch size = %d, want 2", len(requests))
		}
		return map[string]any{"stock:600519": 1, "fund:513180": 2}, nil
	})
	h.stockEvery = 20 * time.Millisecond
	t.Cleanup(h.Close)
	a, stopA := h.Subscribe("quote:stock:600519")
	b, stopB := h.Subscribe("quote:fund:513180")
	defer stopA()
	defer stopB()
	for _, events := range []<-chan LiveEvent{a, b} {
		select {
		case <-events:
		case <-time.After(time.Second):
			t.Fatal("missing batched quote")
		}
	}
	if got := batches.Load(); got != 1 {
		t.Fatalf("batch requests = %d, want 1", got)
	}
}

func TestLiveExchangeReconnectsAndCancels(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	tries := 0
	reconnectLive(ctx, time.Millisecond, func() bool {
		tries++
		if tries == 4 {
			cancel()
		}
		return tries == 2
	})
	if tries != 4 {
		t.Fatalf("reconnect attempts: %d", tries)
	}
}

func TestDecodeLiveExchangeMessages(t *testing.T) {
	symbol, message := decodeBinanceLive([]byte(`{"e":"24hrTicker","E":1796043000000,"s":"BTCUSDT","c":"96250.1","P":"1.5"}`))
	tick, ok := message.Data.(CryptoTick)
	if !ok || symbol != "BTCUSDT" || tick.Price != 96250.1 || tick.Pct24h == nil || *tick.Pct24h != 1.5 {
		t.Fatalf("Binance ticker: %+v", message)
	}
	symbol, message = decodeOKXLive([]byte(`{"arg":{"channel":"candle1m","instId":"BTC-USDT"},"data":[["1796043000000","10","12","8","11","4","4","40","1"]]}`), map[string]string{"BTC-USDT": "BTCUSDT"})
	bar, ok := message.Data.(CryptoBar)
	if !ok || symbol != "BTCUSDT" || !bar.Closed || bar.Bar.Close != 11 || bar.Bar.Quote != 40 {
		t.Fatalf("OKX candle: %+v", message)
	}
}
