package job

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
)

type LiveEvent struct {
	Type string
	Data any
}

type CryptoTick struct {
	Symbol string    `json:"symbol"`
	Price  float64   `json:"price"`
	Pct24h *float64  `json:"pct24h,omitempty"`
	Time   time.Time `json:"time"`
	Source string    `json:"source"`
}

type CryptoBar struct {
	Symbol string   `json:"symbol"`
	Source string   `json:"source"`
	Closed bool     `json:"closed"`
	Bar    ds.Kline `json:"bar"`
}

type liveSnapshot struct {
	event  LiveEvent
	at     time.Time
	source string
}

type liveTopic struct {
	clients map[chan LiveEvent]struct{}
	cancel  context.CancelFunc
	latest  map[string]liveSnapshot
}

// LiveQuoteHub 在同标的 SSE 客户端间共享一个上游采样任务。
type LiveQuoteHub struct {
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	mu         sync.Mutex
	topics     map[string]*liveTopic
	crypto     *CryptoSyncer
	stock      func(context.Context, string, string) (any, error)
	trading    func() bool
	stockEvery time.Duration

	venues       []string
	symbols      []string
	proxy        string
	stopExchange context.CancelFunc
}

func NewLiveQuoteHub(crypto *CryptoSyncer, stock func(context.Context, string, string) (any, error), trading func() bool) *LiveQuoteHub {
	ctx, cancel := context.WithCancel(context.Background())
	return &LiveQuoteHub{ctx: ctx, cancel: cancel, topics: map[string]*liveTopic{}, crypto: crypto, stock: stock, trading: trading, stockEvery: 3 * time.Second}
}

// Subscribe 返回独立的事件通道和对应的退订函数。
func (h *LiveQuoteHub) Subscribe(topics ...string) (<-chan LiveEvent, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	client := make(chan LiveEvent, 32+2*len(topics))
	if h.ctx.Err() != nil {
		close(client)
		return client, func() {}
	}
	for _, topic := range topics {
		t := h.topics[topic]
		if t == nil {
			ctx, cancel := context.WithCancel(h.ctx)
			t = &liveTopic{clients: map[chan LiveEvent]struct{}{}, cancel: cancel, latest: map[string]liveSnapshot{}}
			h.topics[topic] = t
			h.wg.Go(func() { h.pollTopic(ctx, topic, t) })
		}
		t.clients[client] = struct{}{}
		for _, last := range t.latest {
			client <- last.event
		}
	}
	return client, sync.OnceFunc(func() { h.unsubscribe(topics, client) })
}

func (h *LiveQuoteHub) unsubscribe(topics []string, client chan LiveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil {
		return
	}
	for _, topic := range topics {
		t := h.topics[topic]
		if t == nil {
			continue
		}
		delete(t.clients, client)
		if len(t.clients) == 0 {
			t.cancel()
			delete(h.topics, topic)
		}
	}
	close(client)
}

func (h *LiveQuoteHub) Close() {
	h.mu.Lock()
	h.cancel()
	clients := map[chan LiveEvent]bool{}
	for topic, t := range h.topics {
		for client := range t.clients {
			clients[client] = true
		}
		delete(h.topics, topic)
	}
	for client := range clients {
		close(client)
	}
	h.mu.Unlock()
	h.wg.Wait()
}

func (h *LiveQuoteHub) pollTopic(ctx context.Context, key string, topic *liveTopic) {
	if symbol, ok := strings.CutPrefix(key, "crypto:"); ok {
		h.pollCrypto(ctx, key, topic, symbol)
		return
	}
	parts := strings.Split(key, ":")
	if len(parts) != 3 || parts[0] != "quote" || h.stock == nil {
		return
	}
	timer := time.NewTicker(h.stockEvery)
	defer timer.Stop()
	for first := true; ctx.Err() == nil; first = false {
		if first || h.trading() {
			request, cancel := context.WithTimeout(ctx, 6*time.Second)
			quote, err := h.stock(request, parts[1], parts[2])
			cancel()
			if err == nil {
				h.publish(key, topic, LiveEvent{"stock_quote", quote}, "")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func (h *LiveQuoteHub) pollCrypto(ctx context.Context, key string, topic *liveTopic, symbol string) {
	if h.crypto == nil {
		return
	}
	timer := time.NewTicker(10 * time.Second)
	defer timer.Stop()
	for ctx.Err() == nil {
		h.mu.Lock()
		last := topic.latest["crypto_tick"]
		h.mu.Unlock()
		if time.Since(last.at) > 10*time.Second {
			request, cancel := context.WithTimeout(ctx, 6*time.Second)
			price, source, err := h.crypto.Price(request, symbol)
			cancel()
			if err == nil && price > 0 {
				h.publish(key, topic, LiveEvent{"crypto_tick", CryptoTick{Symbol: symbol, Price: price, Time: time.Now(), Source: source}}, "")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func (h *LiveQuoteHub) publish(key string, forTopic *liveTopic, event LiveEvent, source string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t := h.topics[key]
	if t == nil || (forTopic != nil && t != forTopic) {
		return
	}
	now := time.Now()
	last := t.latest[event.Type]
	previousPriority := slices.Index(h.venues, last.source)
	priority := slices.Index(h.venues, source)
	if previousPriority >= 0 && (priority < 0 || priority > previousPriority) && now.Sub(last.at) < 10*time.Second {
		return
	}
	if key != "alerts" {
		t.latest[event.Type] = liveSnapshot{event: event, at: now, source: source}
	}
	for client := range t.clients {
		select {
		case client <- event:
		default:
		}
	}
}
