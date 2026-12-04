package job

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
)

// X4/RQ1：OKX liquidation-orders 真实夹具解析——side 取 posSide，instId 在 data 内，未配置品种跳过。
// sz 为张数，qty=sz×ctVal（ETH 每张 0.1 ETH）；取不到 ctVal 时 qty/qtyUsd 为 nil。
func TestDecodeOKXLiquidation(t *testing.T) {
	raw, err := os.ReadFile("testdata/okx_liquidation.json")
	if err != nil {
		t.Fatal(err)
	}
	ethCtVal := func(instID string) (float64, bool) {
		if instID == "ETH-USDT-SWAP" {
			return 0.1, true
		}
		return 0, false
	}
	sym, ev := decodeOKXLive(raw, map[string]string{"ETH-USDT-SWAP": "ETHUSDT"}, ethCtVal)
	if sym != "ETHUSDT" || ev.Type != "crypto_liquidation" {
		t.Fatalf("sym=%s ev=%+v", sym, ev)
	}
	liq, ok := ev.Data.(CryptoLiquidation)
	if !ok || liq.Side != "short" || liq.Price != 1501.12 || liq.Time != 1796299893201 {
		t.Fatalf("liq=%+v", ev.Data)
	}
	if liq.Qty == nil || *liq.Qty != 6.82*0.1 {
		t.Fatalf("qty=%v want 0.682（张数×ctVal）", liq.Qty)
	}
	if liq.QtyUSD == nil || *liq.QtyUSD != 6.82*0.1*1501.12 {
		t.Fatalf("qtyUsd=%v", liq.QtyUSD)
	}
	// 取不到 ctVal：qty/qtyUsd 为 nil，不推送错误数值。
	_, evNull := decodeOKXLive(raw, map[string]string{"ETH-USDT-SWAP": "ETHUSDT"}, nil)
	if liqNull, ok := evNull.Data.(CryptoLiquidation); !ok || liqNull.Qty != nil || liqNull.QtyUSD != nil {
		t.Fatalf("缺 ctVal 应为 nil：%+v", evNull.Data)
	}
	if sym, _ := decodeOKXLive(raw, map[string]string{"BTC-USDT-SWAP": "BTCUSDT"}, ethCtVal); sym != "" {
		t.Fatalf("未配置品种应跳过 sym=%s", sym)
	}
}

// RQ1：BTC 每张 0.01 BTC——sz=0.17、ctVal=0.01、bkPx=51913.4 → qty=0.0017、qtyUsd≈88.25。
func TestDecodeOKXLiquidationCtValBTC(t *testing.T) {
	raw := []byte(`{"arg":{"channel":"liquidation-orders","instType":"SWAP"},"data":[{"instId":"BTC-USDT-SWAP","details":[{"bkPx":"51913.4","posSide":"long","side":"sell","sz":"0.17","ts":"1796357055900"}]}]}`)
	ctVal := func(string) (float64, bool) { return 0.01, true }
	sym, ev := decodeOKXLive(raw, map[string]string{"BTC-USDT-SWAP": "BTCUSDT"}, ctVal)
	liq, ok := ev.Data.(CryptoLiquidation)
	if sym != "BTCUSDT" || !ok || liq.Qty == nil || liq.QtyUSD == nil {
		t.Fatalf("sym=%s liq=%+v", sym, ev.Data)
	}
	if math.Abs(*liq.Qty-0.0017) > 1e-12 {
		t.Fatalf("qty=%v want 0.0017", *liq.Qty)
	}
	if math.Abs(*liq.QtyUSD-0.0017*51913.4) > 1e-6 {
		t.Fatalf("qtyUsd=%v want ≈88.25", *liq.QtyUSD)
	}
}

// RQ1：单向持仓 posSide=net 按订单 side 映射——sell→long、buy→short；long/short 直接用。
func TestOKXLiqSideNetMode(t *testing.T) {
	for _, tc := range []struct{ posSide, side, want string }{
		{"long", "sell", "long"},
		{"short", "buy", "short"},
		{"net", "sell", "long"},
		{"net", "buy", "short"},
		{"net", "", ""},
		{"", "sell", ""},
	} {
		if got := okxLiqSide(tc.posSide, tc.side); got != tc.want {
			t.Fatalf("okxLiqSide(%q,%q)=%q want %q", tc.posSide, tc.side, got, tc.want)
		}
	}
	// net+sell 经解码后 side=long。
	raw := []byte(`{"arg":{"channel":"liquidation-orders","instType":"SWAP"},"data":[{"instId":"BTC-USDT-SWAP","details":[{"bkPx":"100","posSide":"net","side":"sell","sz":"1","ts":"1796357055900"}]}]}`)
	_, ev := decodeOKXLive(raw, map[string]string{"BTC-USDT-SWAP": "BTCUSDT"}, nil)
	if liq, ok := ev.Data.(CryptoLiquidation); !ok || liq.Side != "long" {
		t.Fatalf("net+sell 应映射 long：%+v", ev.Data)
	}
}

// RQ2：事件时间早于当前 60 秒以上判为过期；60 秒以内（含边界）不过期。
func TestIsStaleLiquidation(t *testing.T) {
	now := time.UnixMilli(1796357055900)
	if !isStaleLiquidation(now.UnixMilli()-60_001, now) {
		t.Fatal("早于 60 秒以上应判过期")
	}
	if isStaleLiquidation(now.UnixMilli()-60_000, now) {
		t.Fatal("恰好 60 秒不应判过期")
	}
	if isStaleLiquidation(now.UnixMilli()-1_000, now) {
		t.Fatal("1 秒前不应判过期")
	}
	if isStaleLiquidation(now.UnixMilli()+5_000, now) {
		t.Fatal("未来时间不应判过期")
	}
}

// RQ2：端到端——早于当前 60 秒以上的旧强平经 WS 不推送，60 秒内的新强平正常推送。
func TestLiveExchangeDropsStaleLiquidation(t *testing.T) {
	now := time.Now().UnixMilli()
	msg := func(ts int64) []byte {
		return []byte(fmt.Sprintf(`{"e":"forceOrder","E":%d,"o":{"s":"BTCUSDT","S":"SELL","o":"LIMIT","f":"IOC","q":"0.014","p":"9910","ap":"9910","X":"FILLED","l":"0.014","z":"0.014","T":%d}}`, ts, ts))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw, closeConn := hijackHandshake(t, w, r)
		defer closeConn()
		if rw == nil || readClientFrame(rw) != nil {
			return
		}
		writeWSText(rw, msg(now-120_000)) // 旧强平（约 2 分钟前）
		writeWSText(rw, msg(now))         // 新强平
		io.Copy(io.Discard, rw)
	}))
	defer srv.Close()
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	defer h.Close()
	ch, stop := h.Subscribe("crypto:liq:binance:BTCUSDT")
	defer stop()
	feed := exchangeFeed{source: "binance", market: "perp", symbols: []string{"BTCUSDT"},
		urls: []string{"ws" + strings.TrimPrefix(srv.URL, "http")}, args: map[string]any{}, decode: decodeBinanceForceOrder, liq: true}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go h.runExchange(ctx, feed, "")
	select {
	case ev := <-ch:
		liq, ok := ev.Data.(CryptoLiquidation)
		if ev.Type != "crypto_liquidation" || !ok {
			t.Fatalf("首个事件应为新强平：%+v", ev)
		}
		if liq.Time != now {
			t.Fatalf("旧强平应被丢弃，收到 Time=%d want %d", liq.Time, now)
		}
	case <-ctx.Done():
		t.Fatal("未收到新强平")
	}
	select {
	case ev := <-ch:
		t.Fatalf("旧强平不应推送：%+v", ev)
	case <-time.After(200 * time.Millisecond):
	}
}

// X4：币安 forceOrder 解析——s/S 等大小写冲突键显式声明（symbol 不被 side 覆盖）；SELL→long、BUY→short。
// 文档版夹具（字段来自币安文档）；真实消息夹具见 TestDecodeBinanceForceOrderRealFixture。
func TestDecodeBinanceForceOrder(t *testing.T) {
	raw, err := os.ReadFile("testdata/binance_force_order.json")
	if err != nil {
		t.Fatal(err)
	}
	sym, ev := decodeBinanceForceOrder(raw)
	if sym != "BTCUSDT" || ev.Type != "crypto_liquidation" {
		t.Fatalf("s/S 冲突键应正确解析 sym=%s ev=%+v", sym, ev)
	}
	liq, ok := ev.Data.(CryptoLiquidation)
	if !ok || liq.Side != "long" || liq.Price != 9910 || liq.Qty == nil || *liq.Qty != 0.014 || liq.Time != 1568014460893 {
		t.Fatalf("liq=%+v", ev.Data)
	}
	if liq.QtyUSD == nil || *liq.QtyUSD != 0.014*9910 {
		t.Fatalf("qtyUsd=%v", liq.QtyUSD)
	}
	buy := strings.Replace(string(raw), `"S":"SELL"`, `"S":"BUY"`, 1)
	_, ev2 := decodeBinanceForceOrder([]byte(buy))
	if liq2, ok := ev2.Data.(CryptoLiquidation); !ok || liq2.Side != "short" {
		t.Fatalf("BUY 应映射 short：%+v", ev2.Data)
	}
}

// RQ5：币安 forceOrder 真实消息夹具（2026-12-04 抓自 wss://fstream.binance.com/market/ws/!forceOrder@arr，
// 比文档版多 ps/st 字段）。S=BUY→short、价取均价 ap=1590.50、量取原始 q=1.735。
func TestDecodeBinanceForceOrderRealFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/binance_force_order_real.json")
	if err != nil {
		t.Fatal(err)
	}
	sym, ev := decodeBinanceForceOrder(raw)
	if sym != "ETHUSDT" || ev.Type != "crypto_liquidation" {
		t.Fatalf("sym=%s ev=%+v", sym, ev)
	}
	liq, ok := ev.Data.(CryptoLiquidation)
	if !ok || liq.Side != "short" || liq.Price != 1590.50 || liq.Qty == nil || *liq.Qty != 1.735 || liq.Time != 1796357192097 {
		t.Fatalf("liq=%+v", ev.Data)
	}
	if liq.QtyUSD == nil || math.Abs(*liq.QtyUSD-1.735*1590.50) > 1e-9 {
		t.Fatalf("qtyUsd=%v", liq.QtyUSD)
	}
}

// X4：每主题每秒最多 20 条逐条，超出合并为一条汇总，计数与金额守恒、不丢条。
func TestLiquidationRateLimitSummary(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	t.Cleanup(h.Close)
	h.wg.Go(func() { h.flushLiqSummaries(h.ctx) })
	ch, stop := h.Subscribe("crypto:liq:okx:BTCUSDT")
	defer stop()
	const total = 25
	for i := range total {
		h.publishLiquidation("okx", "BTCUSDT", LiveEvent{"crypto_liquidation", CryptoLiquidation{Symbol: "BTCUSDT", Side: "long", Price: 100, Qty: new(1.0), QtyUSD: new(100.0), Time: int64(1000 + i)}})
	}
	individual := 0
	var summary *CryptoLiqSummary
	deadline := time.After(3 * time.Second)
	for summary == nil {
		select {
		case ev := <-ch:
			switch d := ev.Data.(type) {
			case CryptoLiquidation:
				individual++
			case CryptoLiqSummary:
				summary = &d
			}
		case <-deadline:
			t.Fatalf("等待汇总超时 individual=%d", individual)
		}
	}
	if individual != liqRateLimit {
		t.Fatalf("逐条应为 %d，实际 %d", liqRateLimit, individual)
	}
	excess := total - liqRateLimit
	if summary.Count != excess || summary.QtyUSD != float64(excess)*100 || individual+summary.Count != total {
		t.Fatalf("汇总计数守恒 summary=%+v individual=%d", summary, individual)
	}
	if summary.From != 1020 || summary.To != 1024 || summary.Venue != "okx" || summary.Symbol != "BTCUSDT" {
		t.Fatalf("汇总范围/归属 summary=%+v", summary)
	}
}

// RQ1：汇总只累加非空金额，null 金额计入 qtyUsdMissing，count 照常计数（计数守恒）。
func TestLiquidationSummarySkipsNullQtyUSD(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	t.Cleanup(h.Close)
	h.wg.Go(func() { h.flushLiqSummaries(h.ctx) })
	ch, stop := h.Subscribe("crypto:liq:okx:BTCUSDT")
	defer stop()
	const total = 25
	for i := range total {
		liq := CryptoLiquidation{Symbol: "BTCUSDT", Side: "long", Price: 100, Time: int64(1000 + i)}
		if i%2 == 0 { // 偶数条有金额，奇数条金额未知（nil）
			liq.Qty = new(1.0)
			liq.QtyUSD = new(100.0)
		}
		h.publishLiquidation("okx", "BTCUSDT", LiveEvent{"crypto_liquidation", liq})
	}
	var summary *CryptoLiqSummary
	deadline := time.After(3 * time.Second)
	for summary == nil {
		select {
		case ev := <-ch:
			if d, ok := ev.Data.(CryptoLiqSummary); ok {
				summary = &d
			}
		case <-deadline:
			t.Fatal("等待汇总超时")
		}
	}
	// 超出逐条上限的 5 条（i=20..24）：20、22、24 有金额（3×100），21、23 未知（2 条）。
	if summary.Count != 5 || summary.QtyUSD != 300 || summary.QtyUSDMissing != 2 {
		t.Fatalf("汇总应跳过 null 金额并计数 summary=%+v", summary)
	}
}

// X4：强平事件只进 crypto:liq:VENUE:SYM，不泄漏到永续规范主题或旧主题。
func TestLiquidationDoesNotLeakToOldTopics(t *testing.T) {
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	t.Cleanup(h.Close)
	perpCh, stopPerp := h.Subscribe("crypto:okx:perp:BTCUSDT")
	defer stopPerp()
	legacyCh, stopLegacy := h.Subscribe("crypto:BTCUSDT")
	defer stopLegacy()
	liqCh, stopLiq := h.Subscribe("crypto:liq:okx:BTCUSDT")
	defer stopLiq()
	h.publishLiquidation("okx", "BTCUSDT", LiveEvent{"crypto_liquidation", CryptoLiquidation{Symbol: "BTCUSDT", Side: "long", Price: 100, Qty: new(1.0), QtyUSD: new(100.0), Time: 1}})
	select {
	case ev := <-liqCh:
		if ev.Type != "crypto_liquidation" {
			t.Fatalf("liq 主题事件=%+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("liq 主题应收到强平")
	}
	for _, ch := range []<-chan LiveEvent{perpCh, legacyCh} {
		select {
		case ev := <-ch:
			t.Fatalf("强平不应进入旧主题：%+v", ev)
		case <-time.After(30 * time.Millisecond):
		}
	}
}

// X4：永续未启用时不构建任何强平/永续 feed（不连接）。
func TestPerpDisabledNoLiquidationFeeds(t *testing.T) {
	for _, f := range buildCryptoFeeds([]string{"okx", "binance"}, []string{"BTCUSDT"}, config.CryptoPerp{}, nil) {
		if f.liq || f.market == "perp" {
			t.Fatalf("永续未启用不应有强平/永续 feed：%+v", f)
		}
	}
}

// fakeCtValSource 是带 ContractValue 能力的假 OKX 永续源（RS4 测试用，不连网络）。
type fakeCtValSource struct {
	mu    sync.Mutex
	calls map[string]int
	fn    func(symbol string, call int) (float64, error)
}

func (f *fakeCtValSource) Name() string { return "okx" }
func (f *fakeCtValSource) Klines(context.Context, string, string, int64, int64) ([]ds.Kline, error) {
	return nil, nil
}
func (f *fakeCtValSource) Price(context.Context, string) (float64, error) {
	return 0, errors.New("unused")
}
func (f *fakeCtValSource) ContractValue(_ context.Context, symbol string) (float64, error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[symbol]++
	call := f.calls[symbol]
	f.mu.Unlock()
	return f.fn(symbol, call)
}
func (f *fakeCtValSource) callCount(symbol string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[symbol]
}

func newCtValHub(t *testing.T, src ds.KlineSource, retryEvery time.Duration) *LiveQuoteHub {
	t.Helper()
	c := NewCryptoSyncer(nil, nil, nil, nil, time.Minute)
	c.ReconfigurePerp(config.CryptoPerp{Enabled: true, Venues: []string{"okx"}, Symbols: []string{"BTCUSDT", "ETHUSDT"}}, []ds.KlineSource{src})
	h := NewLiveQuoteHub(c, nil, nil)
	h.ctValRetryEvery = retryEvery
	t.Cleanup(h.cancel)
	return h
}

// RS4：首次失败的品种按间隔重试直到成功；已成功的品种不再请求。
func TestFetchOKXCtValRetriesFailedUntilSuccess(t *testing.T) {
	f := &fakeCtValSource{fn: func(symbol string, call int) (float64, error) {
		if symbol == "BTCUSDT" && call == 1 {
			return 0, errors.New("偶发网络失败")
		}
		if symbol == "BTCUSDT" {
			return 0.01, nil
		}
		return 0.1, nil
	}}
	h := newCtValHub(t, f, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { h.fetchOKXCtVal(ctx, []string{"BTCUSDT", "ETHUSDT"}); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("ctVal 重试应最终成功并退出")
	}
	if v, ok := h.okxCtValOf("BTC-USDT-SWAP"); !ok || v != 0.01 {
		t.Fatalf("BTC ctVal=%v ok=%v，want 0.01", v, ok)
	}
	if v, ok := h.okxCtValOf("ETH-USDT-SWAP"); !ok || v != 0.1 {
		t.Fatalf("ETH ctVal=%v ok=%v，want 0.1", v, ok)
	}
	if got := f.callCount("BTCUSDT"); got != 2 {
		t.Fatalf("BTC 调用次数=%d，want 2（首次失败+重试成功）", got)
	}
	if got := f.callCount("ETHUSDT"); got != 1 {
		t.Fatalf("ETH 调用次数=%d，want 1（成功不重取）", got)
	}
}

// RS4：403/451 沿用 VenueGate 短路，短路期内不额外重试。
func TestFetchOKXCtValBlockedStopsRetry(t *testing.T) {
	f := &fakeCtValSource{fn: func(string, int) (float64, error) {
		return 0, fmt.Errorf("okx instruments: %w", &ds.HTTPError{Status: 403})
	}}
	h := newCtValHub(t, f, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { h.fetchOKXCtVal(ctx, []string{"BTCUSDT"}); close(done) }()
	time.Sleep(80 * time.Millisecond)
	if got := f.callCount("BTCUSDT"); got != 1 {
		t.Fatalf("403 短路期内调用次数=%d，want 1（不额外重试）", got)
	}
	if !h.venueGate.Blocked(okxCtValGateKey, time.Now()) {
		t.Fatal("403 应记入 VenueGate 短路")
	}
	if _, ok := h.okxCtValOf("BTC-USDT-SWAP"); ok {
		t.Fatal("取不到 ctVal 不应缓存")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("ctx 取消后重试循环应退出")
	}
}
