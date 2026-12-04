package job

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"market-thermometer/internal/config"
	ds "market-thermometer/internal/datasource"
)

// backfillSpotSource 是记录窗口的现货桩源。
type backfillSpotSource struct {
	name    string
	mu      sync.Mutex
	windows [][2]int64
	klines  func(ctx context.Context, from, to int64) ([]ds.Kline, error)
}

func (f *backfillSpotSource) Name() string { return f.name }
func (f *backfillSpotSource) Klines(ctx context.Context, _, _ string, from, to int64) ([]ds.Kline, error) {
	f.mu.Lock()
	f.windows = append(f.windows, [2]int64{from, to})
	f.mu.Unlock()
	if f.klines != nil {
		return f.klines(ctx, from, to)
	}
	return nil, nil
}
func (f *backfillSpotSource) Price(context.Context, string) (float64, error) {
	return 0, errors.New("unused")
}

// fastBackfillGap 调小页间间隔（RO4：实例字段注入，不改包级变量，避免与回填 goroutine 数据竞争）。
func fastBackfillGap(c *CryptoSyncer) { c.backfillGap = time.Millisecond }

// stopBackfillCleanup 测试结束前取消任务并等待回填 goroutine 退出（RO4：Fatal 后不留后台 goroutine）。
func stopBackfillCleanup(t *testing.T, c *CryptoSyncer) {
	t.Helper()
	t.Cleanup(func() {
		c.CancelBackfill()
		deadline := time.Now().Add(15 * time.Second)
		for c.BackfillState().State == "running" && time.Now().Before(deadline) {
			time.Sleep(2 * time.Millisecond)
		}
	})
}

func waitBackfill(t *testing.T, c *CryptoSyncer, want string) BackfillStatus {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second) // RO4：race 模式下 50 页也要够用
	for {
		st := c.BackfillState()
		if st.State == want {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("backfill state=%+v want %s", st, want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// X3：回填参数校验——venue/market/interval/days 上限、品种与源配置。
func TestBackfillValidation(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	c, _ := newPerpSyncer(t, now, []ds.KlineSource{&backfillSpotSource{name: "okx"}}, config.CryptoPerp{}, nil)
	base := BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 1}
	bad := []BackfillRequest{
		{Venue: "bybit", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 1},
		{Venue: "okx", Market: "swap", Symbol: "BTCUSDT", Interval: "1h", Days: 1},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "4h", Days: 1},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1m", Days: 8},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "5m", Days: 31},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "15m", Days: 91},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 366},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1d", Days: 2001},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 0},
		{Venue: "okx", Market: "spot", Symbol: "ETHUSDT", Interval: "1h", Days: 1},
		{Venue: "okx", Market: "perp", Symbol: "BTCUSDT", Interval: "1h", Days: 1},
		{Venue: "binance", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 1},
	}
	for _, req := range bad {
		if err := c.ValidateBackfill(req); err == nil {
			t.Fatalf("应拒绝 %+v", req)
		}
	}
	for _, req := range []BackfillRequest{
		base,
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1m", Days: 7},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "5m", Days: 30},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "15m", Days: 90},
		{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1d", Days: 2000},
	} {
		if err := c.ValidateBackfill(req); err != nil {
			t.Fatalf("应接受 %+v：%v", req, err)
		}
	}
}

// X3：回填到 days 目标即停；写入带指定 venue。
func TestBackfillSpotPagesToTarget(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	const hour = int64(3600_000)
	src := &backfillSpotSource{name: "okx", klines: func(_ context.Context, from, to int64) ([]ds.Kline, error) {
		var out []ds.Kline
		for ts := from; ts < to; ts += hour {
			out = append(out, ds.Kline{T: ts, Close: 1})
		}
		return out, nil
	}}
	c, st := newPerpSyncer(t, now, []ds.KlineSource{src}, config.CryptoPerp{}, nil)
	fastBackfillGap(c)
	stopBackfillCleanup(t, c)
	c.AttachLifecycle(t.Context())
	if err := c.StartBackfill(BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 1}); err != nil {
		t.Fatal(err)
	}
	state := waitBackfill(t, c, "done")
	if state.Rows != 24 || state.Pages != 1 {
		t.Fatalf("state=%+v", state)
	}
	ks, err := st.CryptoBars(context.Background(), "okx", "spot", "BTCUSDT", "1h", 0, 0)
	if err != nil || len(ks) != 24 {
		t.Fatalf("bars=%d err=%v", len(ks), err)
	}
}

// X3：单次任务最多 50 页。
func TestBackfillPageCap(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	const hour = int64(3600_000)
	src := &backfillSpotSource{name: "okx", klines: func(_ context.Context, from, to int64) ([]ds.Kline, error) {
		var out []ds.Kline
		for ts := from; ts < to; ts += hour {
			out = append(out, ds.Kline{T: ts, Close: 1})
		}
		return out, nil
	}}
	c, _ := newPerpSyncer(t, now, []ds.KlineSource{src}, config.CryptoPerp{}, nil)
	fastBackfillGap(c)
	stopBackfillCleanup(t, c)
	c.AttachLifecycle(t.Context())
	if err := c.StartBackfill(BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 365}); err != nil {
		t.Fatal(err)
	}
	state := waitBackfill(t, c, "done")
	if state.Pages != backfillMaxPages || state.Rows != backfillMaxPages*backfillPageBars {
		t.Fatalf("state=%+v", state)
	}
}

// X3：已有数据时从最早一根继续向前回填。
func TestBackfillContinuesFromFirst(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	const hour = int64(3600_000)
	src := &backfillSpotSource{name: "okx", klines: func(_ context.Context, from, _ int64) ([]ds.Kline, error) {
		return []ds.Kline{{T: from, Close: 1}}, nil
	}}
	c, st := newPerpSyncer(t, now, []ds.KlineSource{src}, config.CryptoPerp{}, nil)
	fastBackfillGap(c)
	stopBackfillCleanup(t, c)
	if err := st.SaveKlinesMarket(context.Background(), "okx", "spot", "BTCUSDT", "1h", []ds.Kline{{T: now.UnixMilli() - 10*hour, Close: 2}}); err != nil {
		t.Fatal(err)
	}
	c.AttachLifecycle(t.Context())
	if err := c.StartBackfill(BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 1}); err != nil {
		t.Fatal(err)
	}
	waitBackfill(t, c, "done")
	src.mu.Lock()
	defer src.mu.Unlock()
	if len(src.windows) != 1 || src.windows[0][1] != now.UnixMilli()-10*hour {
		t.Fatalf("windows=%+v", src.windows)
	}
}

// X3：451 立即结束任务，不重试。
func TestBackfill451StopsImmediately(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	src := &backfillSpotSource{name: "okx", klines: func(context.Context, int64, int64) ([]ds.Kline, error) {
		return nil, &ds.HTTPError{Status: 451}
	}}
	c, _ := newPerpSyncer(t, now, []ds.KlineSource{src}, config.CryptoPerp{}, nil)
	fastBackfillGap(c)
	stopBackfillCleanup(t, c)
	c.AttachLifecycle(t.Context())
	if err := c.StartBackfill(BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 30}); err != nil {
		t.Fatal(err)
	}
	state := waitBackfill(t, c, "failed")
	if state.Pages != 1 || state.Error == "" {
		t.Fatalf("state=%+v", state)
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if len(src.windows) != 1 {
		t.Fatalf("451 后不应重试：windows=%+v", src.windows)
	}
}

// X3：全局唯一（忙时 ErrBackfillBusy）；取消 1 秒内停止；服务生命周期退出同样停止。
func TestBackfillBusyCancelAndLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	src := &backfillSpotSource{name: "okx", klines: func(ctx context.Context, _, _ int64) ([]ds.Kline, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	c, _ := newPerpSyncer(t, now, []ds.KlineSource{src}, config.CryptoPerp{}, nil)
	stopBackfillCleanup(t, c)
	life, cancelLife := context.WithCancel(context.Background())
	defer cancelLife()
	c.AttachLifecycle(life)
	req := BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 30}
	if err := c.StartBackfill(req); err != nil {
		t.Fatal(err)
	}
	if err := c.StartBackfill(req); !errors.Is(err, ErrBackfillBusy) {
		t.Fatalf("忙时应返回 ErrBackfillBusy：%v", err)
	}
	if !c.CancelBackfill() {
		t.Fatal("应可取消运行中任务")
	}
	start := time.Now()
	waitBackfill(t, c, "cancelled")
	if time.Since(start) > time.Second {
		t.Fatalf("取消后超过 1 秒才停止：%v", time.Since(start))
	}
	if c.CancelBackfill() {
		t.Fatal("无运行中任务不应取消成功")
	}
	// 生命周期退出：新任务随 life ctx 结束。
	if err := c.StartBackfill(req); err != nil {
		t.Fatal(err)
	}
	cancelLife()
	waitBackfill(t, c, "cancelled")
}

// X3：永续回填写入 market='perp'，现货不受影响；永续未启用拒绝。
func TestBackfillPerp(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	psrc := &fakePerpSource{name: "okx", klines: func(from, _ int64) ([]ds.Kline, error) {
		return []ds.Kline{{T: from, Close: 1}}, nil
	}}
	c, st := newPerpSyncer(t, now, nil, enabledPerp(), []ds.KlineSource{psrc})
	fastBackfillGap(c)
	stopBackfillCleanup(t, c)
	c.AttachLifecycle(t.Context())
	if err := c.StartBackfill(BackfillRequest{Venue: "okx", Market: "perp", Symbol: "BTCUSDT", Interval: "1h", Days: 1}); err != nil {
		t.Fatal(err)
	}
	state := waitBackfill(t, c, "done")
	if state.Rows != 1 {
		t.Fatalf("state=%+v", state)
	}
	ks, err := st.CryptoBars(context.Background(), "okx", "perp", "BTCUSDT", "1h", 0, 0)
	if err != nil || len(ks) != 1 {
		t.Fatalf("perp bars=%d err=%v", len(ks), err)
	}
	if spot, err := st.CryptoBars(context.Background(), "okx", "spot", "BTCUSDT", "1h", 0, 0); err != nil || len(spot) != 0 {
		t.Fatalf("现货不应受影响：%d err=%v", len(spot), err)
	}
}

// RO3：运行中每写完一页即更新 rows/pages，前端可显示进度（修复前运行中一直 0/0）。
func TestBackfillProgressWhileRunning(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	const hour = int64(3600_000)
	release := make(chan struct{})
	var calls atomic.Int32
	src := &backfillSpotSource{name: "okx", klines: func(ctx context.Context, from, to int64) ([]ds.Kline, error) {
		if calls.Add(1) == 2 {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		var out []ds.Kline
		for ts := from; ts < to; ts += hour {
			out = append(out, ds.Kline{T: ts, Close: 1})
		}
		return out, nil
	}}
	c, _ := newPerpSyncer(t, now, []ds.KlineSource{src}, config.CryptoPerp{}, nil)
	fastBackfillGap(c)
	stopBackfillCleanup(t, c)
	c.AttachLifecycle(t.Context())
	if err := c.StartBackfill(BackfillRequest{Venue: "okx", Market: "spot", Symbol: "BTCUSDT", Interval: "1h", Days: 30}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		st := c.BackfillState()
		if st.State == "running" && st.Pages >= 1 && st.Rows >= backfillPageBars {
			break
		}
		if st.State != "running" {
			t.Fatalf("第二页阻塞期间任务不应结束：%+v", st)
		}
		if time.Now().After(deadline) {
			t.Fatalf("运行中进度一直为 0：%+v", st)
		}
		time.Sleep(2 * time.Millisecond)
	}
	close(release)
	state := waitBackfill(t, c, "done")
	if state.Pages < 2 || state.Rows < 2*backfillPageBars {
		t.Fatalf("state=%+v", state)
	}
}
