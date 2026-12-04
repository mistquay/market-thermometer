package job

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/okx"
	"market-thermometer/internal/ws"
)

type exchangeFeed struct {
	source  string
	market  string // spot / perp
	symbols []string
	urls    []string
	args    any
	decode  func([]byte) (string, LiveEvent)
}

// ConfigureCrypto 在交易对、已启用来源、永续配置、primary 或代理变化时重订交易所公共行情。
// 永续未启用时不建立任何永续连接。
func (h *LiveQuoteHub) ConfigureCrypto(venues, symbols []string, proxy string, perp config.CryptoPerp, primary string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil || (slices.Equal(venues, h.venues) && slices.Equal(symbols, h.symbols) && proxy == h.proxy &&
		perp.Enabled == h.perpEnabled && slices.Equal(perp.Venues, h.perpVenues) && slices.Equal(perp.Symbols, h.perpSymbols) && primary == h.primary) {
		return
	}
	if h.stopExchange != nil {
		h.stopExchange()
	}
	h.venues, h.symbols, h.proxy = slices.Clone(venues), slices.Clone(symbols), proxy
	h.perpEnabled, h.perpVenues, h.perpSymbols, h.primary = perp.Enabled, slices.Clone(perp.Venues), slices.Clone(perp.Symbols), primary
	for key, topic := range h.topics {
		if strings.HasPrefix(key, "crypto:") {
			clear(topic.latest)
		}
	}
	ctx, cancel := context.WithCancel(h.ctx)
	h.stopExchange = cancel
	if len(symbols) == 0 && !perp.Enabled {
		return
	}
	for _, feed := range buildCryptoFeeds(venues, symbols, perp) {
		h.wg.Go(func() { h.runExchange(ctx, feed, proxy) })
	}
}

// buildCryptoFeeds 汇总现货与永续订阅源；永续仅在启用时构建。
func buildCryptoFeeds(venues, symbols []string, perp config.CryptoPerp) []exchangeFeed {
	var feeds []exchangeFeed
	for _, venue := range venues {
		feeds = append(feeds, cryptoFeeds(venue, symbols)...)
	}
	if perp.Enabled {
		for _, venue := range perp.Venues {
			feeds = append(feeds, cryptoPerpFeeds(venue, perp.Symbols)...)
		}
	}
	return feeds
}

func cryptoFeeds(venue string, symbols []string) []exchangeFeed {
	switch venue {
	case "binance":
		var channels []string
		for _, symbol := range symbols {
			prefix := strings.ToLower(symbol)
			channels = append(channels, prefix+"@ticker", prefix+"@kline_1m")
		}
		return []exchangeFeed{{source: venue, market: "spot", symbols: symbols, urls: []string{"wss://stream.binance.com:443/ws", "wss://data-stream.binance.vision:443/ws"}, args: map[string]any{"method": "SUBSCRIBE", "params": channels, "id": 1}, decode: decodeBinanceLive}}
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
			feeds = append(feeds, exchangeFeed{source: venue, market: "spot", symbols: symbols, urls: []string{"wss://ws.okx.com:8443/ws/v5/" + spec.path}, args: map[string]any{"op": "subscribe", "args": channels}, decode: func(raw []byte) (string, LiveEvent) {
				return decodeOKXLive(raw, byInst)
			}})
		}
		return feeds
	}
	return nil
}

// cryptoPerpFeeds 永续实时订阅：OKX 用现有 WS 的 -SWAP tickers；币安用 fstream /market/ws/<sym>@ticker。
// fstream 无公共镜像，451/403 由 venueGate 短路并推送不可用事件，不换其他交易所价格。
func cryptoPerpFeeds(venue string, symbols []string) []exchangeFeed {
	if len(symbols) == 0 {
		return nil
	}
	switch venue {
	case "binance":
		var feeds []exchangeFeed
		for _, symbol := range symbols {
			stream := strings.ToLower(symbol) + "@ticker"
			feeds = append(feeds, exchangeFeed{source: venue, market: "perp", symbols: []string{symbol},
				urls:   []string{"wss://fstream.binance.com/market/ws/" + stream},
				args:   map[string]any{"method": "SUBSCRIBE", "params": []string{stream}, "id": 1},
				decode: decodeBinanceLive})
		}
		return feeds
	case "okx":
		byInst := make(map[string]string, len(symbols))
		var channels []map[string]string
		for _, symbol := range symbols {
			byInst[okx.PerpInstID(symbol)] = symbol
			channels = append(channels, map[string]string{"channel": "tickers", "instId": okx.PerpInstID(symbol)})
		}
		return []exchangeFeed{{source: venue, market: "perp", symbols: symbols,
			urls: []string{"wss://ws.okx.com:8443/ws/v5/public"},
			args: map[string]any{"op": "subscribe", "args": channels},
			decode: func(raw []byte) (string, LiveEvent) {
				return decodeOKXLive(raw, byInst)
			}}}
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
		if !received {
			h.publishUnavailable(feed.source, feed.market, feed.symbols, "连接失败或无数据")
		}
		return received
	}
	// 全部候选短路：等到最早到期时刻再探测，不发请求也不空转重试。
	if until := h.venueGate.NextAllowed(feed.urls, time.Now()); !until.IsZero() {
		h.publishUnavailable(feed.source, feed.market, feed.symbols, "451/403 短路")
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
	// RO2：连接正常但 watchdog 窗口内没有任何一条消息解析成功（订阅回执不算）时，
	// 推送一次 crypto_unavailable 并记入源健康，日志只打一次；不断开，继续等可解析消息。
	watchdog := h.parseWatchdog
	if watchdog <= 0 {
		watchdog = 30 * time.Second
	}
	connected := time.Now()
	warned := false
	for ctx.Err() == nil {
		raw, err := conn.ReadMessage(35 * time.Second)
		if err != nil {
			return received, false
		}
		if symbol, event := feed.decode(raw); symbol != "" && ctx.Err() == nil {
			h.publishCrypto(feed.source, feed.market, symbol, event)
			received = true
		}
		if !received && !warned && time.Since(connected) > watchdog {
			warned = true
			h.publishUnavailable(feed.source, feed.market, feed.symbols, "已连接但无可解析行情")
			ds.RecordSourceHealth(url, http.StatusOK, time.Since(connected), true)
			log.Printf("live: %s %s 已连接但 %s 内无可解析行情", feed.source, url, watchdog)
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
		// RO1：显式声明仅大小写不同的冲突键，避免 encoding/json 大小写不敏感匹配
		// 造成类型错误（C 数字撞 c 字符串）或覆盖（p 涨跌额撞 P 涨跌幅）。
		Change    string `json:"p"`
		CloseTime int64  `json:"C"`
		Kline     struct {
			T int64  `json:"t"`
			O string `json:"o"`
			H string `json:"h"`
			L string `json:"l"`
			C string `json:"c"`
			V string `json:"v"`
			Q string `json:"q"`
			X bool   `json:"x"`
			// RO1：T 收盘时间、L 最后成交 id（数字，撞 l）、V/Q 主动买入量（撞 v/q）。
			CloseT int64  `json:"T"`
			LastID int64  `json:"L"`
			TakerV string `json:"V"`
			TakerQ string `json:"Q"`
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

// annotateCryptoVenue 给实时事件标注交易所与市场（X3：事件必须带 venue/market）。
func annotateCryptoVenue(event LiveEvent, venue, market string) LiveEvent {
	switch data := event.Data.(type) {
	case CryptoTick:
		data.Venue, data.Market = venue, market
		event.Data = data
	case CryptoBar:
		data.Venue, data.Market = venue, market
		event.Data = data
	}
	return event
}
