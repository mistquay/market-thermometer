package job

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/ws"
)

// PMWSFeed 维护两条后台 WebSocket 连接（币安现货 bookTicker + Polymarket CLOB market 频道），
// 断线自动指数退避重连；盘口采集器优先读这里的新鲜实时数据，过期或断线时无缝回退到 REST。
type PMWSFeed struct {
	proxySpot string
	proxyPM   string
	logf      func(string, ...any)
	dial      func(context.Context, string, string) (*ws.Conn, error)
	spotGate  ds.VenueGate

	mu        sync.RWMutex
	symbols   []string
	tokens    []string
	spotOK    bool
	bookOK    bool
	spots     map[string]wsSpot
	books     map[string]ds.Book
	restSpots map[string]float64 // RO0：最近一次 REST 现货价，WS 中间价偏差防护参考
	guardLog  map[string]time.Time
	resubSpot chan struct{}
	resubBook chan struct{}
}

type wsSpot struct {
	p  float64
	at time.Time
}

func NewPMWSFeed(proxySpot, proxyPM string) *PMWSFeed {
	return &PMWSFeed{
		proxySpot: proxySpot, proxyPM: proxyPM, logf: log.Printf, dial: ws.Dial,
		spots: map[string]wsSpot{}, books: map[string]ds.Book{},
		restSpots: map[string]float64{}, guardLog: map[string]time.Time{},
		resubSpot: make(chan struct{}, 1), resubBook: make(chan struct{}, 1),
	}
}

// SetTargets 更新需要订阅的现货品种与 Polymarket 代币列表；发生变化时通知后台重订。
func (f *PMWSFeed) SetTargets(symbols, tokens []string) {
	sort.Strings(symbols)
	sort.Strings(tokens)
	f.mu.Lock()
	spotChanged := !slicesEqual(f.symbols, symbols)
	bookChanged := !slicesEqual(f.tokens, tokens)
	if spotChanged {
		f.symbols = append([]string(nil), symbols...)
	}
	if bookChanged {
		f.tokens = append([]string(nil), tokens...)
		// 清理已移出目标集合的旧盘口，防止长跑（14 天采样窗口）内存只增不减
		for assetID := range f.books {
			if !sortedContains(f.tokens, assetID) {
				delete(f.books, assetID)
			}
		}
	}
	f.mu.Unlock()
	if spotChanged {
		select {
		case f.resubSpot <- struct{}{}:
		default:
		}
	}
	if bookChanged {
		select {
		case f.resubBook <- struct{}{}:
		default:
		}
	}
}

// sortedContains 判断已排序切片是否包含 v。
func sortedContains(sorted []string, v string) bool {
	i := sort.SearchStrings(sorted, v)
	return i < len(sorted) && sorted[i] == v
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// FreshSpot 返回不超过 maxAge 的实时现价。
func (f *PMWSFeed) FreshSpot(symbol string, now time.Time, maxAge time.Duration) (float64, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	s, ok := f.spots[symbol]
	if !ok || s.p <= 0 || now.Sub(s.at) > maxAge {
		return 0, false
	}
	return s.p, true
}

// SetRESTSpot 记录最近一次 REST 现货价（RO0）：供 WS 中间价偏差防护使用。
// 由采集器在 REST 取价成功后调用；没有参考价时防护不生效（保守放行）。
func (f *PMWSFeed) SetRESTSpot(symbol string, price float64) {
	if symbol == "" || price <= 0 || math.IsInf(price, 0) || math.IsNaN(price) {
		return
	}
	f.mu.Lock()
	f.restSpots[symbol] = price
	f.mu.Unlock()
}

// FreshBook 返回不超过 maxAge 的实时盘口快照。
func (f *PMWSFeed) FreshBook(token string, now time.Time, maxAge time.Duration) (ds.Book, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	b, ok := f.books[token]
	if !ok || b.Time.IsZero() || now.Sub(b.Time) > maxAge {
		return ds.Book{}, false
	}
	return b, true
}

func (f *PMWSFeed) Status() (spotOK, bookOK bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.spotOK, f.bookOK
}

// Run 启动现货与盘口两条 WebSocket 维护循环，直到 ctx 取消。
func (f *PMWSFeed) Run(ctx context.Context) {
	go f.runSpotLoop(ctx)
	go f.runBookLoop(ctx)
}

const pmWSBackoff = 2 * time.Second

func waitPMReconnect(ctx context.Context, backoff time.Duration) bool {
	delay := time.Duration(float64(backoff) * (0.8 + 0.4*rand.Float64()))
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// pmSpotBases 是 Polymarket 现货取价候选（保持币安现货口径）：主站优先，公共镜像兜底。
var pmSpotBases = []string{"wss://stream.binance.com:9443", "wss://data-stream.binance.vision:9443"}

func (f *PMWSFeed) runSpotLoop(ctx context.Context) {
	backoff := pmWSBackoff
	for {
		if ctx.Err() != nil {
			return
		}
		f.mu.RLock()
		syms := append([]string(nil), f.symbols...)
		f.mu.RUnlock()
		if len(syms) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-f.resubSpot:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		streams := make([]string, 0, len(syms))
		for _, s := range syms {
			streams = append(streams, strings.ToLower(s)+"@bookTicker")
		}
		path := "/stream?streams=" + strings.Join(streams, "/")
		connected := false
		for _, base := range pmSpotBases {
			if f.spotGate.Blocked(base, time.Now()) {
				continue
			}
			u := base + path
			started := time.Now()
			dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			conn, err := f.dial(dctx, u, f.proxySpot)
			cancel()
			if err != nil {
				var he *ws.HandshakeError
				if errors.As(err, &he) {
					ds.RecordSourceHealth(u, he.Status, time.Since(started), true)
					if he.Status == http.StatusUnavailableForLegalReasons || he.Status == http.StatusForbidden {
						f.spotGate.Block(base, time.Now())
						continue
					}
				}
				break
			}
			f.setSpotOK(true)
			if f.readSpotConn(ctx, conn) {
				backoff = pmWSBackoff
			}
			conn.Close()
			connected = true
			break
		}
		f.setSpotOK(false)
		if !connected {
			// 全部候选短路：等到最早到期时刻再探测，不发请求也不空转。
			if until := f.spotGate.NextAllowed(pmSpotBases, time.Now()); !until.IsZero() {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Until(until)):
				}
				continue
			}
		}
		if !waitPMReconnect(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (f *PMWSFeed) readSpotConn(ctx context.Context, conn *ws.Conn) bool {
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-f.resubSpot:
			conn.Close()
		case <-done:
		}
	}()
	received := false
	for {
		raw, err := conn.ReadMessage(30 * time.Second)
		if err != nil {
			return received
		}
		// RO0：显式声明大小写冲突键（B/A 是挂单量，期货 bookTicker 还有 e/E/T），
		// 避免 encoding/json 大小写不敏感匹配把挂单量覆盖进买一卖一价。
		var env struct {
			Data struct {
				U    int64  `json:"u"`
				S    string `json:"s"`
				B    string `json:"b"`
				BQty string `json:"B"`
				A    string `json:"a"`
				AQty string `json:"A"`
				Ev   string `json:"e"`
				ET   int64  `json:"E"`
				T    int64  `json:"T"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &env) != nil || env.Data.S == "" {
			continue
		}
		b, err1 := strconv.ParseFloat(env.Data.B, 64)
		a, err2 := strconv.ParseFloat(env.Data.A, 64)
		if err1 != nil || err2 != nil || !(b > 0 && a > 0) || math.IsInf(b, 0) || math.IsInf(a, 0) {
			continue
		}
		mid := (b + a) / 2
		f.mu.Lock()
		ref := f.restSpots[env.Data.S]
		deviant := ref > 0 && math.Abs(mid-ref)/ref > 0.2
		logNow := deviant && time.Since(f.guardLog[env.Data.S]) > 30*time.Second
		if logNow {
			f.guardLog[env.Data.S] = time.Now()
		}
		if !deviant {
			f.spots[env.Data.S] = wsSpot{p: mid, at: time.Now()}
		}
		f.mu.Unlock()
		if logNow {
			f.logf("pmws: %s WS 中间价 %.6g 与 REST 价 %.6g 偏差超过 20%%，丢弃该消息", env.Data.S, mid, ref)
		}
		if deviant {
			continue
		}
		received = true
	}
}

func (f *PMWSFeed) runBookLoop(ctx context.Context) {
	backoff := pmWSBackoff
	for {
		if ctx.Err() != nil {
			return
		}
		f.mu.RLock()
		toks := append([]string(nil), f.tokens...)
		f.mu.RUnlock()
		if len(toks) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-f.resubBook:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		conn, err := f.dial(dctx, "wss://ws-subscriptions-clob.polymarket.com/ws/market", f.proxyPM)
		cancel()
		if err == nil {
			sub, _ := json.Marshal(map[string]any{"assets_ids": toks, "type": "market"})
			if conn.WriteText(sub) == nil {
				f.setBookOK(true)
				if f.readBookConn(ctx, conn) {
					backoff = pmWSBackoff
				}
			}
			conn.Close()
		}
		f.setBookOK(false)
		if !waitPMReconnect(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (f *PMWSFeed) readBookConn(ctx context.Context, conn *ws.Conn) bool {
	done := make(chan struct{})
	defer close(done)
	go func() {
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				conn.Close()
				return
			case <-f.resubBook:
				conn.Close()
				return
			case <-ping.C:
				if conn.WriteText([]byte("PING")) != nil {
					conn.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()
	received := false
	for {
		raw, err := conn.ReadMessage(45 * time.Second)
		if err != nil {
			return received
		}
		s := strings.TrimSpace(string(raw))
		if s == "" || s == "PONG" {
			continue
		}
		// CLOB WS 可能发单条对象或数组
		var items []json.RawMessage
		if strings.HasPrefix(s, "[") {
			if json.Unmarshal(raw, &items) != nil {
				continue
			}
		} else {
			items = []json.RawMessage{raw}
		}
		now := time.Now()
		for _, it := range items {
			var ev struct {
				EventType string `json:"event_type"`
				AssetID   string `json:"asset_id"`
				Hash      string `json:"hash"`
				Bids      []struct {
					Price string `json:"price"`
					Size  string `json:"size"`
				} `json:"bids"`
				Asks []struct {
					Price string `json:"price"`
					Size  string `json:"size"`
				} `json:"asks"`
			}
			if json.Unmarshal(it, &ev) != nil || ev.EventType != "book" || ev.AssetID == "" || ev.Bids == nil || ev.Asks == nil {
				continue
			}
			b := ds.Book{Token: ev.AssetID, Time: now, Hash: ev.Hash}
			for _, l := range ev.Bids {
				p, e1 := strconv.ParseFloat(l.Price, 64)
				sz, e2 := strconv.ParseFloat(l.Size, 64)
				if e1 == nil && e2 == nil && p >= 0 && p <= 1 && sz > 0 && !math.IsInf(sz, 0) {
					b.Bids = append(b.Bids, ds.BookLevel{Price: p, Size: sz})
				}
			}
			for _, l := range ev.Asks {
				p, e1 := strconv.ParseFloat(l.Price, 64)
				sz, e2 := strconv.ParseFloat(l.Size, 64)
				if e1 == nil && e2 == nil && p >= 0 && p <= 1 && sz > 0 && !math.IsInf(sz, 0) {
					b.Asks = append(b.Asks, ds.BookLevel{Price: p, Size: sz})
				}
			}
			sort.Slice(b.Bids, func(i, j int) bool { return b.Bids[i].Price > b.Bids[j].Price })
			sort.Slice(b.Asks, func(i, j int) bool { return b.Asks[i].Price < b.Asks[j].Price })
			if b.Hash == "" {
				b.Hash = fmt.Sprintf("ws-%d-%d", len(b.Bids), len(b.Asks))
			}
			f.mu.Lock()
			if sortedContains(f.tokens, ev.AssetID) { // 迟到的已退订代币消息不再写入
				f.books[ev.AssetID] = b
			}
			f.mu.Unlock()
			received = true
		}
	}
}

func (f *PMWSFeed) setSpotOK(ok bool) {
	f.mu.Lock()
	f.spotOK = ok
	f.mu.Unlock()
}

func (f *PMWSFeed) setBookOK(ok bool) {
	f.mu.Lock()
	f.bookOK = ok
	f.mu.Unlock()
}
