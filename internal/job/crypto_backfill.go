package job

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	ds "market-thermometer/internal/datasource"
)

// X3 单一交易所历史回填：用户显式操作，全局同一时刻只允许一个任务。
// 挂在服务生命周期 ctx 上（服务退出一起停止），不受 -schedule 影响；独立取消 ctx，取消后 1 秒内停止。
// 单次任务最多 50 页，每页一个 100 根窗口，页间间隔 ≥200ms；失败写入源健康（请求层统一记录），
// 遇到 451/403 立即结束任务不重试（币安源内部 VenueGate 已短路该地址，OKX 无镜像同样直接结束）。

const (
	backfillMaxPages = 50
	backfillPageBars = 100
)

// backfillMaxDays 是各周期单次回填天数上限。
var backfillMaxDays = map[string]int{"1m": 7, "5m": 30, "15m": 90, "1h": 365, "1d": 2000}

// BackfillRequest 是回填请求参数。
type BackfillRequest struct {
	Venue    string `json:"venue"`
	Market   string `json:"market"`
	Symbol   string `json:"symbol"`
	Interval string `json:"interval"`
	Days     int    `json:"days"`
}

// BackfillStatus 是回填任务状态：running/done/failed/cancelled；零值 State 为空表示从未运行（REST 输出 idle）。
type BackfillStatus struct {
	State      string `json:"state"`
	Venue      string `json:"venue,omitempty"`
	Market     string `json:"market,omitempty"`
	Symbol     string `json:"symbol,omitempty"`
	Interval   string `json:"interval,omitempty"`
	Days       int    `json:"days,omitempty"`
	Rows       int    `json:"rows"`
	Pages      int    `json:"pages"`
	Error      string `json:"error,omitempty"`
	StartedAt  int64  `json:"startedAt,omitempty"`
	FinishedAt int64  `json:"finishedAt,omitempty"`
}

// ErrBackfillBusy 表示已有回填任务在运行（REST 返回 409）。
var ErrBackfillBusy = errors.New("回填任务正在进行")

// AttachLifecycle 绑定服务生命周期 ctx：回填任务随服务退出停止，不受 -schedule 影响。
func (c *CryptoSyncer) AttachLifecycle(ctx context.Context) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.lifeCtx = ctx
	c.mu.Unlock()
}

// ValidateBackfill 校验回填参数（REST 400 口径）：venue/market/interval/days 上限、品种配置与源安装。
func (c *CryptoSyncer) ValidateBackfill(req BackfillRequest) error {
	if req.Venue != "okx" && req.Venue != "binance" {
		return errors.New("venue 须为 okx 或 binance")
	}
	if req.Market != "spot" && req.Market != "perp" {
		return errors.New("market 须为 spot 或 perp")
	}
	maxDays, ok := backfillMaxDays[req.Interval]
	if !ok {
		return fmt.Errorf("周期 %s 不支持回填", req.Interval)
	}
	if req.Days <= 0 || req.Days > maxDays {
		return fmt.Errorf("days 须在 1–%d（%s）", maxDays, req.Interval)
	}
	if req.Market == "perp" {
		p := c.PerpConfig()
		if !p.Enabled {
			return errors.New("crypto.perp 未启用")
		}
		if !slices.Contains(p.Symbols, req.Symbol) {
			return errors.New("永续品种未配置")
		}
		if !slices.Contains(p.Venues, req.Venue) {
			return errors.New("永续交易所未配置")
		}
	} else if !slices.Contains(c.Symbols(), req.Symbol) {
		return errors.New("品种未配置")
	}
	_, _, err := c.backfillSource(req)
	return err
}

// backfillSource 返回请求对应的现货源或永续源（只用指定 venue，不回退）。
func (c *CryptoSyncer) backfillSource(req BackfillRequest) (ds.KlineSource, ds.PerpSource, error) {
	c.mu.Lock()
	srcs := append([]ds.KlineSource(nil), c.sources...)
	perpSrcs := append([]ds.KlineSource(nil), c.perpSources...)
	c.mu.Unlock()
	if req.Market == "perp" {
		if ps := perpSourceOf(perpSrcs, req.Venue); ps != nil {
			return nil, ps, nil
		}
		return nil, nil, fmt.Errorf("交易所 %s 永续源未安装或未实现 PerpSource", req.Venue)
	}
	for _, s := range srcs {
		if s != nil && s.Name() == req.Venue {
			return s, nil, nil
		}
	}
	return nil, nil, fmt.Errorf("交易所 %s 现货源未安装", req.Venue)
}

// StartBackfill 启动后台回填任务；参数非法返回校验错误，已有任务在运行返回 ErrBackfillBusy。
func (c *CryptoSyncer) StartBackfill(req BackfillRequest) error {
	if err := c.ValidateBackfill(req); err != nil {
		return err
	}
	c.mu.Lock()
	life := c.lifeCtx
	c.mu.Unlock()
	if life == nil {
		life = context.Background()
	}
	c.backfillMu.Lock()
	defer c.backfillMu.Unlock()
	if c.backfillState.State == "running" {
		return ErrBackfillBusy
	}
	ctx, cancel := context.WithCancel(life)
	c.backfillCancel = cancel
	c.backfillState = BackfillStatus{State: "running", Venue: req.Venue, Market: req.Market, Symbol: req.Symbol,
		Interval: req.Interval, Days: req.Days, StartedAt: time.Now().UnixMilli()}
	c.backfillWG.Go(func() { c.runBackfill(ctx, req) })
	return nil
}

// WaitBackfill 阻塞到已启动的回填 goroutine 全部退出（调用方应先取消生命周期 ctx 或 CancelBackfill）。
// 服务退出与测试清理须按「取消 → WaitBackfill → 关闭存储」顺序，避免 Windows 下库文件仍被占用。
func (c *CryptoSyncer) WaitBackfill() {
	if c == nil {
		return
	}
	c.backfillWG.Wait()
}

// BackfillState 返回当前或最近一次回填任务状态。
func (c *CryptoSyncer) BackfillState() BackfillStatus {
	c.backfillMu.Lock()
	defer c.backfillMu.Unlock()
	return c.backfillState
}

// CancelBackfill 取消运行中的回填任务；没有运行中任务返回 false。
func (c *CryptoSyncer) CancelBackfill() bool {
	c.backfillMu.Lock()
	defer c.backfillMu.Unlock()
	if c.backfillState.State != "running" || c.backfillCancel == nil {
		return false
	}
	c.backfillCancel()
	return true
}

func (c *CryptoSyncer) runBackfill(ctx context.Context, req BackfillRequest) {
	rows, pages, err := c.backfillPages(ctx, req)
	c.backfillMu.Lock()
	defer c.backfillMu.Unlock()
	st := &c.backfillState
	st.Rows, st.Pages, st.FinishedAt = rows, pages, time.Now().UnixMilli()
	switch {
	case ctx.Err() != nil:
		st.State = "cancelled"
	case err != nil:
		st.State = "failed"
		st.Error = err.Error()
	default:
		st.State = "done"
	}
	c.backfillCancel = nil
}

// backfillPages 从已有最早一根（无数据则从当前时刻）向前分页回填到 days 上限；
// 每页一个 100 根窗口，最多 50 页，页间 ≥200ms；任何失败立即结束不重试。
func (c *CryptoSyncer) backfillPages(ctx context.Context, req BackfillRequest) (int, int, error) {
	ksSrc, psSrc, err := c.backfillSource(req)
	if err != nil {
		return 0, 0, err
	}
	d := ds.KlineIntervals[req.Interval]
	now := c.now().UnixMilli()
	target := now - int64(req.Days)*24*time.Hour.Milliseconds()
	target -= target % d.Milliseconds()
	to := now
	first, err := c.store.KlineFirstForVenue(ctx, req.Venue, req.Market, req.Symbol, req.Interval)
	if err != nil {
		return 0, 0, err
	}
	if first > 0 {
		to = first // 已有数据：从最早一根继续向前回填
	}
	rows, pages := 0, 0
	gap := c.backfillGap
	if gap <= 0 {
		gap = 200 * time.Millisecond
	}
	for pages < backfillMaxPages && to > target {
		if err := ctx.Err(); err != nil {
			return rows, pages, err
		}
		from := max(target, to-backfillPageBars*d.Milliseconds())
		var ks []ds.Kline
		if psSrc != nil {
			ks, err = psSrc.PerpKlines(ctx, req.Symbol, req.Interval, from, to)
		} else {
			ks, err = ksSrc.Klines(ctx, req.Symbol, req.Interval, from, to)
		}
		pages++
		if err != nil {
			return rows, pages, err
		}
		if len(ks) == 0 {
			break // 空页：交易所该窗口无更早数据，保守结束（可再次运行重试）
		}
		if err := c.store.SaveKlinesMarket(context.WithoutCancel(ctx), req.Venue, req.Market, req.Symbol, req.Interval, ks); err != nil {
			return rows, pages, err
		}
		rows += len(ks)
		// RO3：每写完一页即在锁内更新进度，运行中查询可见 rows/pages。
		c.backfillMu.Lock()
		c.backfillState.Rows, c.backfillState.Pages = rows, pages
		c.backfillMu.Unlock()
		to = ks[0].T
		if to <= target {
			break
		}
		select {
		case <-ctx.Done():
			return rows, pages, ctx.Err()
		case <-time.After(gap):
		}
	}
	return rows, pages, nil
}
