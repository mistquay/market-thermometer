package job

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
)

// ---- P9-A3 回归测试：LiveQuoteHub 死锁/泄漏、同步周期竞态、盘口缓存与 TDX 缓存 ----

func TestLiveHubSubscribeDoesNotBlockOnManySnapshots(t *testing.T) {
	hub := NewLiveQuoteHub(nil, nil, func() bool { return false })
	defer hub.Close()
	_, unsubscribe := hub.Subscribe("custom")
	defer unsubscribe()
	// 同一主题积累 100 种最新快照，远超新客户端的基础缓冲（32+2）。
	for i := 0; i < 100; i++ {
		hub.Publish("custom", LiveEvent{Type: fmt.Sprintf("t%d", i), Data: i})
	}
	done := make(chan (<-chan LiveEvent), 1)
	go func() {
		ch, _ := hub.Subscribe("custom", "custom")
		done <- ch
	}()
	select {
	case ch := <-done:
		if got := len(ch); got != 100 {
			t.Fatalf("新订阅者应收到 100 条快照（重复主题去重），实际 %d", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe 持锁阻塞发送快照，发生死锁")
	}
	// 锁必须已释放：再次发布不会卡住。
	published := make(chan struct{})
	go func() {
		hub.Publish("custom", LiveEvent{Type: "after"})
		close(published)
	}()
	select {
	case <-published:
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe 之后 h.mu 未释放")
	}
}

func TestLiveHubUnsubscribeReleasesLiqStateAndCloseStopsNewsTimer(t *testing.T) {
	hub := NewLiveQuoteHub(nil, nil, func() bool { return false })
	_, unsubscribe := hub.Subscribe("crypto:liq:okx:BTC")
	hub.publishLiquidation("okx", "BTC", LiveEvent{Type: "crypto_liquidation", Data: CryptoLiquidation{Symbol: "BTC", Side: "long", Price: 1, Time: 1}})
	hub.mu.Lock()
	n := len(hub.liqStates)
	hub.mu.Unlock()
	if n != 1 {
		t.Fatalf("强平状态应已建立：%d", n)
	}
	unsubscribe()
	hub.mu.Lock()
	n = len(hub.liqStates)
	hub.mu.Unlock()
	if n != 0 {
		t.Fatalf("退订后强平状态应清理，剩余 %d", n)
	}
	hub.PublishNews(ds.NewsItem{ID: "n1", Title: "x"})
	hub.Close()
	hub.mu.Lock()
	timer := hub.newsTimer
	hub.mu.Unlock()
	if timer != nil {
		t.Fatal("Close 后 newsTimer 应停止并清空")
	}
	hub.PublishNews(ds.NewsItem{ID: "n2", Title: "y"})
	hub.mu.Lock()
	timer = hub.newsTimer
	hub.mu.Unlock()
	if timer != nil {
		t.Fatal("Close 后不应再启动 newsTimer")
	}
}

func TestPMSyncerReconfigureResetsTickerWithoutRace(t *testing.T) {
	p := NewPMSyncer(nil, nil, nil, 0, time.Hour)
	var rounds atomic.Int32
	p.now = func() time.Time { rounds.Add(1); return time.Now() }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() { p.Run(ctx) })
	wg.Go(func() { p.RunMetadata(ctx) })
	// 与运行循环并发修改周期（-race 检查 p.every 无锁读）。
	for i := 0; i < 5; i++ {
		p.Reconfigure(nil, []string{"s"}, 1, time.Duration(i+2)*time.Hour)
		_ = p.Status()
	}
	p.Reconfigure(nil, nil, 1, 20*time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for rounds.Load() < 8 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := rounds.Load(); got < 8 {
		t.Fatalf("周期改为 20ms 后应立即生效，实际仅同步 %d 轮", got)
	}
	cancel()
	wg.Wait()
}

func TestCryptoSyncerReconfigureResetsTicker(t *testing.T) {
	c := NewCryptoSyncer(nil, nil, nil, map[string]int{"1d": 1}, time.Hour)
	var rounds atomic.Int32
	c.now = func() time.Time { rounds.Add(1); return time.Now() }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() { c.Run(ctx) })
	time.Sleep(20 * time.Millisecond)
	c.Reconfigure(nil, nil, map[string]int{"1d": 1}, 20*time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for rounds.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := rounds.Load(); got < 4 {
		t.Fatalf("周期改为 20ms 后应立即生效，实际仅同步 %d 轮", got)
	}
	cancel()
	wg.Wait()
}

func TestPMWSSetTargetsDropsRemovedBooks(t *testing.T) {
	f := NewPMWSFeed("", "")
	f.SetTargets(nil, []string{"a", "b"})
	f.mu.Lock()
	f.books["a"] = ds.Book{Time: time.Now()}
	f.books["b"] = ds.Book{Time: time.Now()}
	f.mu.Unlock()
	f.SetTargets(nil, []string{"b", "c"})
	if _, ok := f.FreshBook("a", time.Now(), time.Minute); ok {
		t.Fatal("移出目标集合的代币盘口应被清理")
	}
	if _, ok := f.FreshBook("b", time.Now(), time.Minute); !ok {
		t.Fatal("仍在目标集合中的盘口不应被清理")
	}
	f.mu.RLock()
	n := len(f.books)
	f.mu.RUnlock()
	if n != 1 {
		t.Fatalf("books 应只剩 1 条，实际 %d", n)
	}
}

func TestTDXMonitorCallerCancelDoesNotPoisonCache(t *testing.T) {
	f := &fakeMonitor{flow: tdx.CapitalFlow{TodayMainNetIn: 9}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	m.CapitalFlow(context.Background(), "000001") // 记下 lastCall，后续调用需等待 gap
	m.gap = 300 * time.Millisecond

	ctxA, cancelA := context.WithCancel(context.Background())
	var a, b TDXCapitalFlowResult
	var aDone time.Duration
	var wg sync.WaitGroup
	start := time.Now()
	wg.Go(func() {
		a = m.CapitalFlow(ctxA, "600519")
		aDone = time.Since(start)
	})
	time.Sleep(20 * time.Millisecond)
	wg.Go(func() { b = m.CapitalFlow(context.Background(), "600519") })
	time.Sleep(30 * time.Millisecond)
	cancelA()
	wg.Wait()
	if a.Available || aDone > 250*time.Millisecond {
		t.Fatalf("被取消的请求应立即返回不可用：%+v，耗时 %v", a, aDone)
	}
	if !b.Available || b.Flow.TodayMainNetIn != 9 {
		t.Fatalf("并发调用方不应被首个请求的取消污染：%+v", b)
	}
	if r := m.CapitalFlow(context.Background(), "600519"); !r.Available || !r.Cached {
		t.Fatalf("缓存中应为成功结果：%+v", r)
	}
}

func TestTDXMonitorCacheIsBounded(t *testing.T) {
	f := &fakeMonitor{flow: tdx.CapitalFlow{TodayMainNetIn: 1}}
	now := time.Unix(1700000000, 0)
	m := newTestMonitor(t, f, true, &now)
	ctx := context.Background()
	for i := 0; i < tdxMonitorCacheMax+100; i++ {
		now = now.Add(time.Millisecond)
		m.CapitalFlow(ctx, fmt.Sprintf("%06d", i))
	}
	m.mu.Lock()
	n := len(m.cache)
	m.mu.Unlock()
	if n > tdxMonitorCacheMax {
		t.Fatalf("缓存条目 %d 超过上限 %d", n, tdxMonitorCacheMax)
	}
	now = now.Add(tdxMonitorOffTTL + time.Second)
	m.CapitalFlow(ctx, "999999")
	m.mu.Lock()
	n = len(m.cache)
	m.mu.Unlock()
	if n != 1 {
		t.Fatalf("过期条目应被淘汰，剩余 %d", n)
	}
}
