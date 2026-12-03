package job

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/okx"
	"market-thermometer/internal/ws"
)

type exchangeFeed struct {
	source string
	urls   []string
	args   any
	decode func([]byte) (string, LiveEvent)
}

// ConfigureCrypto 在交易对、已启用来源或代理变化时重订交易所公共行情。
func (h *LiveQuoteHub) ConfigureCrypto(venues, symbols []string, proxy string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil || (slices.Equal(venues, h.venues) && slices.Equal(symbols, h.symbols) && proxy == h.proxy) {
		return
	}
	if h.stopExchange != nil {
		h.stopExchange()
	}
	h.venues, h.symbols, h.proxy = slices.Clone(venues), slices.Clone(symbols), proxy
	for key, topic := range h.topics {
		if strings.HasPrefix(key, "crypto:") {
			clear(topic.latest)
		}
	}
	ctx, cancel := context.WithCancel(h.ctx)
	h.stopExchange = cancel
	if len(symbols) == 0 {
		return
	}
	for _, venue := range venues {
		for _, feed := range cryptoFeeds(venue, symbols) {
			h.wg.Go(func() { h.runExchange(ctx, feed, proxy) })
		}
	}
}

func cryptoFeeds(venue string, symbols []string) []exchangeFeed {
	switch venue {
	case "binance":
		var channels []string
		for _, symbol := range symbols {
			prefix := strings.ToLower(symbol)
			channels = append(channels, prefix+"@ticker", prefix+"@kline_1m")
		}
		return []exchangeFeed{{venue, []string{"wss://stream.binance.com:443/ws", "wss://data-stream.binance.vision:443/ws"}, map[string]any{"method": "SUBSCRIBE", "params": channels, "id": 1}, decodeBinanceLive}}
	case "okx":
		byInst := make(map[string]string, len(symbols))
		for _, symbol := range symbols {
			byInst[okx.InstID(symbol)] = symbol
		}
		var feeds []exchangeFeed
		for _, spec := range []struct{ channel, path string }{{"tickers", "public"}, {"candle1m", "business"}} {
			var channels []map[string]string
			for _, symbol := range symbols {
				channels = append(channels, map[string]string{"channel": spec.channel, "instId": okx.InstID(symbol)})
			}
			feeds = append(feeds, exchangeFeed{venue, []string{"wss://ws.okx.com:8443/ws/v5/" + spec.path}, map[string]any{"op": "subscribe", "args": channels}, func(raw []byte) (string, LiveEvent) {
				return decodeOKXLive(raw, byInst)
			}})
		}
		return feeds
	}
	return nil
}

func (h *LiveQuoteHub) runExchange(ctx context.Context, feed exchangeFeed, proxy string) {
	reconnectLive(ctx, time.Second, func() bool {
		return h.readExchange(ctx, feed, proxy)
	})
}

func reconnectLive(ctx context.Context, base time.Duration, read func() bool) {
	delay := base
	for ctx.Err() == nil {
		if read() {
			delay = base
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (h *LiveQuoteHub) readExchange(ctx context.Context, feed exchangeFeed, proxy string) bool {
	for _, url := range feed.urls {
		if h.venueGate.Blocked(url, time.Now()) {
			continue
		}
		received, blocked := h.dialExchange(ctx, feed, url, proxy)
		if blocked {
			continue
		}
		return received
	}
	// 全部候选短路：等到最早到期时刻再探测，不发请求也不空转重试。
	if until := h.venueGate.NextAllowed(feed.urls, time.Now()); !until.IsZero() {
		select {
		case <-ctx.Done():
		case <-time.After(time.Until(until)):
		}
	}
	return false
}

// dialExchange 连接单个候选地址；451/403 握手失败时短路该地址并报告 blocked，
// 由 readExchange 改用下一个候选；其余失败交给重连退避。
func (h *LiveQuoteHub) dialExchange(ctx context.Context, feed exchangeFeed, url, proxy string) (received bool, blocked bool) {
	started := time.Now()
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, err := ws.Dial(dialCtx, url, proxy)
	cancel()
	if err != nil {
		var he *ws.HandshakeError
		if errors.As(err, &he) {
			ds.RecordSourceHealth(url, he.Status, time.Since(started), true)
			if he.Status == http.StatusUnavailableForLegalReasons || he.Status == http.StatusForbidden {
				h.venueGate.Block(url, time.Now())
				return false, true
			}
		} else {
			ds.RecordSourceHealth(url, 0, time.Since(started), true)
		}
		return false, false
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	args, _ := json.Marshal(feed.args)
	if err := conn.WriteText(args); err != nil {
		return false, false
	}
	if feed.source == "okx" {
		pingCtx, stopPing := context.WithCancel(ctx)
		defer stopPing()
		go func() {
			timer := time.NewTicker(20 * time.Second)
			defer timer.Stop()
			for {
				select {
				case <-pingCtx.Done():
					return
				case <-timer.C:
					if conn.WriteText([]byte("ping")) != nil {
						_ = conn.Close()
						return
					}
				}
			}
		}()
	}
	received = false
	for ctx.Err() == nil {
		raw, err := conn.ReadMessage(35 * time.Second)
		if err != nil {
			return received, false
		}
		if symbol, event := feed.decode(raw); symbol != "" && ctx.Err() == nil {
			h.publish("crypto:"+symbol, nil, event, feed.source)
			received = true
		}
	}
	return received, false
}

func decodeBinanceLive(raw []byte) (string, LiveEvent) {
	var msg struct {
		Event  string `json:"e"`
		Symbol string `json:"s"`
		Price  string `json:"c"`
		Pct    string `json:"P"`
		Time   int64  `json:"E"`
		Kline  struct {
			T int64  `json:"t"`
			O string `json:"o"`
			H string `json:"h"`
			L string `json:"l"`
			C string `json:"c"`
			V string `json:"v"`
			Q string `json:"q"`
			X bool   `json:"x"`
		} `json:"k"`
	}
	if json.Unmarshal(raw, &msg) != nil {
		return "", LiveEvent{}
	}
	switch msg.Event {
	case "24hrTicker":
		if price := liveFloat(msg.Price); price > 0 {
			pct, err := strconv.ParseFloat(msg.Pct, 64)
			tick := CryptoTick{Symbol: msg.Symbol, Source: "binance", Price: price, Time: time.UnixMilli(msg.Time)}
			if err == nil {
				tick.Pct24h = &pct
			}
			return msg.Symbol, LiveEvent{"crypto_tick", tick}
		}
	case "kline":
		k := msg.Kline
		bar := ds.Kline{T: k.T, Open: liveFloat(k.O), High: liveFloat(k.H), Low: liveFloat(k.L), Close: liveFloat(k.C), Volume: liveFloat(k.V), Quote: liveFloat(k.Q)}
		if bar.T > 0 && bar.Close > 0 {
			return msg.Symbol, LiveEvent{"crypto_bar", CryptoBar{Symbol: msg.Symbol, Source: "binance", Bar: bar, Closed: k.X}}
		}
	}
	return "", LiveEvent{}
}

func decodeOKXLive(raw []byte, byInst map[string]string) (string, LiveEvent) {
	var msg struct {
		Arg struct {
			Channel string `json:"channel"`
			InstID  string `json:"instId"`
		} `json:"arg"`
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &msg) != nil || len(msg.Data) == 0 || byInst[msg.Arg.InstID] == "" {
		return "", LiveEvent{}
	}
	sym := byInst[msg.Arg.InstID]
	switch msg.Arg.Channel {
	case "tickers":
		var ticker struct{ Last, Open24h, Ts string }
		if json.Unmarshal(msg.Data[0], &ticker) == nil {
			price, open := liveFloat(ticker.Last), liveFloat(ticker.Open24h)
			if price > 0 {
				stamp, _ := strconv.ParseInt(ticker.Ts, 10, 64)
				tick := CryptoTick{Symbol: sym, Source: "okx", Price: price, Time: time.UnixMilli(stamp)}
				if open > 0 {
					tick.Pct24h = new((price/open - 1) * 100)
				}
				return sym, LiveEvent{"crypto_tick", tick}
			}
		}
	case "candle1m":
		var k []string
		if json.Unmarshal(msg.Data[0], &k) == nil && len(k) >= 9 {
			stamp, _ := strconv.ParseInt(k[0], 10, 64)
			bar := ds.Kline{T: stamp, Open: liveFloat(k[1]), High: liveFloat(k[2]), Low: liveFloat(k[3]), Close: liveFloat(k[4]), Volume: liveFloat(k[5]), Quote: liveFloat(k[7])}
			if bar.T > 0 && bar.Close > 0 {
				return sym, LiveEvent{"crypto_bar", CryptoBar{Symbol: sym, Source: "okx", Bar: bar, Closed: k[8] == "1"}}
			}
		}
	}
	return "", LiveEvent{}
}

func liveFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
