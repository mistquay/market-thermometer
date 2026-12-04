package job

import (
	"os"
	"strings"
	"testing"
	"time"

	"market-thermometer/internal/config"
)

// X4：OKX liquidation-orders 真实夹具解析——side 取 posSide，instId 在 data 内，未配置品种跳过。
func TestDecodeOKXLiquidation(t *testing.T) {
	raw, err := os.ReadFile("testdata/okx_liquidation.json")
	if err != nil {
		t.Fatal(err)
	}
	sym, ev := decodeOKXLive(raw, map[string]string{"ETH-USDT-SWAP": "ETHUSDT"})
	if sym != "ETHUSDT" || ev.Type != "crypto_liquidation" {
		t.Fatalf("sym=%s ev=%+v", sym, ev)
	}
	liq, ok := ev.Data.(CryptoLiquidation)
	if !ok || liq.Side != "short" || liq.Price != 1501.12 || liq.Qty != 6.82 || liq.Time != 1796299893201 {
		t.Fatalf("liq=%+v", ev.Data)
	}
	if liq.QtyUSD != 6.82*1501.12 {
		t.Fatalf("qtyUsd=%v", liq.QtyUSD)
	}
	if sym, _ := decodeOKXLive(raw, map[string]string{"BTC-USDT-SWAP": "BTCUSDT"}); sym != "" {
		t.Fatalf("未配置品种应跳过 sym=%s", sym)
	}
}

// X4：币安 forceOrder 解析——s/S 等大小写冲突键显式声明（symbol 不被 side 覆盖）；SELL→long、BUY→short。
// 夹具字段来自币安文档（2026-12-04 订阅 8 秒未抓到真实强平消息，见 docs/crypto-venues.md）。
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
	if !ok || liq.Side != "long" || liq.Price != 9910 || liq.Qty != 0.014 || liq.Time != 1568014460893 {
		t.Fatalf("liq=%+v", ev.Data)
	}
	if liq.QtyUSD != 0.014*9910 {
		t.Fatalf("qtyUsd=%v", liq.QtyUSD)
	}
	buy := strings.Replace(string(raw), `"S":"SELL"`, `"S":"BUY"`, 1)
	_, ev2 := decodeBinanceForceOrder([]byte(buy))
	if liq2, ok := ev2.Data.(CryptoLiquidation); !ok || liq2.Side != "short" {
		t.Fatalf("BUY 应映射 short：%+v", ev2.Data)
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
		h.publishLiquidation("okx", "BTCUSDT", LiveEvent{"crypto_liquidation", CryptoLiquidation{Symbol: "BTCUSDT", Side: "long", Price: 100, Qty: 1, QtyUSD: 100, Time: int64(1000 + i)}})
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
	h.publishLiquidation("okx", "BTCUSDT", LiveEvent{"crypto_liquidation", CryptoLiquidation{Symbol: "BTCUSDT", Side: "long", Price: 100, Qty: 1, QtyUSD: 100, Time: 1}})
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
	for _, f := range buildCryptoFeeds([]string{"okx", "binance"}, []string{"BTCUSDT"}, config.CryptoPerp{}) {
		if f.liq || f.market == "perp" {
			t.Fatalf("永续未启用不应有强平/永续 feed：%+v", f)
		}
	}
}
