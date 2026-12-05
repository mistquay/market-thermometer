package job

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// P9-B1：StreamHub 切页重建连接时行情主题会短暂清零；宽限期内重新订阅复用原轮询器，不触发上游立即全量重拉。
func TestLiveQuoteHubQuotePollerSurvivesBriefResubscribe(t *testing.T) {
	var batches atomic.Int64
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	h.SetStockBatch(func(_ context.Context, requests []StockQuoteRequest) (map[string]any, error) {
		batches.Add(1)
		out := map[string]any{}
		for _, r := range requests {
			out[r.Kind+":"+r.Code] = r.Code
		}
		return out, nil
	})
	h.stockEvery = time.Hour // 只观察首帧拉取
	h.quoteIdleGrace = 200 * time.Millisecond
	t.Cleanup(h.Close)

	a, stopA := h.Subscribe("quote:stock:600519")
	select {
	case <-a:
	case <-time.After(time.Second):
		t.Fatal("missing initial snapshot")
	}
	if got := batches.Load(); got != 1 {
		t.Fatalf("initial batches=%d", got)
	}
	stopA()
	b, stopB := h.Subscribe("quote:stock:600519")
	defer stopB()
	select {
	case event := <-b:
		t.Fatalf("resubscribe within grace must not refetch upstream: %+v", event)
	case <-time.After(400 * time.Millisecond):
	}
	if got := batches.Load(); got != 1 {
		t.Fatalf("batches after quick resubscribe=%d, want 1", got)
	}
	h.mu.Lock()
	running := h.quoteCancel != nil && h.quoteIdleTimer == nil
	h.mu.Unlock()
	if !running {
		t.Fatal("poller should keep running without a pending idle stop")
	}
}

func TestLiveQuoteHubQuotePollerStopsAfterGrace(t *testing.T) {
	h := NewLiveQuoteHub(nil, func(context.Context, string, string) (any, error) { return 1, nil }, func() bool { return true })
	h.stockEvery = 5 * time.Millisecond
	h.quoteIdleGrace = 20 * time.Millisecond
	t.Cleanup(h.Close)
	_, stop := h.Subscribe("quote:stock:600519")
	stop()
	done := make(chan struct{})
	go func() { h.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("quote poller kept running after the idle grace")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.quoteCancel != nil || h.quoteIdleTimer != nil {
		t.Fatalf("poller state not cleared: cancel=%v timer=%v", h.quoteCancel != nil, h.quoteIdleTimer != nil)
	}
}

// 非交易时段轮询器已在运行时，新加入的主题仍会补一次首帧快照（只拉新主题）。
func TestLiveQuoteHubFreshTopicSnapshotOutsideSession(t *testing.T) {
	var mu sync.Mutex
	var seen [][]StockQuoteRequest
	h := NewLiveQuoteHub(nil, nil, func() bool { return false })
	h.SetStockBatch(func(_ context.Context, requests []StockQuoteRequest) (map[string]any, error) {
		mu.Lock()
		seen = append(seen, append([]StockQuoteRequest(nil), requests...))
		mu.Unlock()
		out := map[string]any{}
		for _, r := range requests {
			out[r.Kind+":"+r.Code] = r.Code
		}
		return out, nil
	})
	h.stockEvery = 20 * time.Millisecond
	t.Cleanup(h.Close)
	a, stopA := h.Subscribe("quote:stock:600519")
	defer stopA()
	<-a
	b, stopB := h.Subscribe("quote:fund:513180")
	defer stopB()
	select {
	case event := <-b:
		if event.Data != "513180" {
			t.Fatalf("unexpected snapshot %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("new topic never received a snapshot outside the session")
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || len(seen[1]) != 1 || seen[1][0].Code != "513180" {
		t.Fatalf("outside session only fresh topics are fetched once: %+v", seen)
	}
}
