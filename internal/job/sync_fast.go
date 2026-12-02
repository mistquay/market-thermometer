package job

import (
	"context"
	"maps"
	"slices"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

const fastSyncKind = "sync-fast"

// StartSyncFast 在后台更新首页指标、自选、模拟盘标的及核心 ETF。
func (r *Runner) StartSyncFast() (*Status, error) {
	ctx, id, err := r.begin(context.Background(), fastSyncKind)
	if err != nil {
		return nil, err
	}
	initial := r.Current()
	go r.runSyncFast(ctx, id)
	return initial, nil
}

// RunSyncFast 供每日调度使用，等待极速同步完成。
func (r *Runner) RunSyncFast(ctx context.Context) (*Status, error) {
	ctx, id, err := r.begin(ctx, fastSyncKind)
	if err != nil {
		return nil, err
	}
	return r.runSyncFast(ctx, id), nil
}

func (r *Runner) runSyncFast(ctx context.Context, id int64) *Status {
	coreCtx, cancelCore := context.WithTimeout(ctx, 4500*time.Millisecond)
	state, detail := r.syncCoreMetrics(coreCtx, false, true)
	cancelCore()
	r.score(ctx, &state, &detail)
	if ctx.Err() == nil {
		r.update(func(s *Status) { s.Phase, s.Current, s.Done, s.Total = "watchlist", "", 0, 0 })
		watchCtx, cancelWatch := context.WithTimeout(ctx, 3*time.Second)
		err := r.syncWatchlist(watchCtx, ctx)
		cancelWatch()
		if err != nil {
			r.logf("✗ 自选、持仓及核心 ETF：%v", err)
			if state == "done" {
				state = "partial"
			}
			detail += "；部分重点标的未更新"
		}
		if ctx.Err() == nil && dailySyncDate(r.now()) == "" {
			r.mu.Lock()
			callbacks := slices.Clone(r.onFastSync)
			r.mu.Unlock()
			for _, fn := range callbacks {
				fn()
			}
		}
	}
	return r.finishDailySync(ctx, id, state, detail, false)
}

// 证券名称和场外基金净值沿用原来的每日维护，避免占用首页同步窗口。
func (r *Runner) runDailyMaintenance(ctx context.Context) error {
	ctx = r.withRuntime(ctx)
	cfg := r.runtime(ctx)
	if cfg.hub == nil {
		return nil
	}
	hasNames, hasFunds := len(cfg.hub.NameSources()) > 0, len(cfg.fundNAV) > 0
	if !hasNames && !hasFunds {
		return nil
	}
	ctx, id, err := r.begin(ctx, "daily-maintenance")
	if err != nil {
		return err
	}
	state, detail := "done", "证券名称与基金净值维护完成"
	if hasNames {
		if err := r.refreshNames(ctx, false); err != nil {
			r.logf("✗ 证券名称：%v", err)
			state, detail = "partial", "证券名称未能更新"
		}
	}
	if hasFunds && ctx.Err() == nil {
		if err := r.syncFunds(ctx); err != nil {
			r.logf("✗ 基金净值：%v", err)
			state, detail = "partial", "部分数据未能更新"
		}
	}
	if r.finish(id, state, detail).State == "canceled" {
		return ErrJobCanceled
	}
	return nil
}

func (r *Runner) syncWatchlist(ctx, saveCtx context.Context) error {
	cfg := r.runtime(ctx)
	if !cfg.hasStocks() {
		return nil
	}
	targets, err := r.priorityStockTargets(ctx)
	if err != nil {
		return err
	}
	local, err := r.store.StockList(ctx)
	if err != nil {
		return err
	}
	byCode := make(map[string]store.StockInfo, len(local))
	for _, item := range local {
		byCode[item.Code] = item
	}
	latest := ds.LatestFinalDate(r.now())
	start := min(cfg.start.Format(time.DateOnly), stockFetchFrom)
	var tasks []stockBarTask
	var newCodes []string
	for _, code := range slices.Sorted(maps.Keys(targets)) {
		kind := targets[code]
		if len(cfg.chain(kind)) == 0 || (kind == ds.KindFund && cfg.skipFunds) {
			continue
		}
		info, exists := byCode[code]
		if info.Delisted || info.LastDate >= latest {
			continue
		}
		from := start
		if info.LastDate != "" {
			previous, err := time.Parse(time.DateOnly, info.LastDate)
			if err != nil {
				return err
			}
			from = max(start, previous.AddDate(0, 0, -stockRevisitDays).Format(time.DateOnly))
		}
		if !exists {
			newCodes = append(newCodes, code)
		}
		tasks = append(tasks, stockBarTask{code, kind, from})
	}
	if len(newCodes) > 0 {
		if err := r.store.EnsureStocks(ctx, newCodes, r.now()); err != nil {
			return err
		}
	}
	changed := false
	err = r.syncStockTasks(ctx, saveCtx, tasks, &changed, true)
	if changed {
		r.stocksUpdated()
	}
	return err
}

func (r *Runner) priorityStockTargets(ctx context.Context) (map[string]string, error) {
	targets := make(map[string]string)
	for _, etf := range store.CoreThemeETFs() {
		targets[etf.Code] = ds.KindFund
	}
	watched, err := r.store.StockWatched(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range watched {
		if item.Kind == ds.KindStock || item.Kind == ds.KindFund {
			targets[item.Code] = item.Kind
		}
	}
	accounts, err := r.store.SimAccounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		orders, err := r.store.SimOrders(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		var filled []sim.Order
		for _, order := range orders {
			switch order.Status {
			case sim.StatusPending:
				targets[order.Code] = order.Kind
			case sim.StatusFilled:
				filled = append(filled, order)
			}
		}
		if len(filled) == 0 {
			continue
		}
		// 持仓数量经过除权调整，沿用模拟盘的只读回放口径。
		in, _, _, _, err := simInputs(ctx, r.store, r.runtime(ctx).hub, r.mkt, account, filled, nil, r.now())
		if err != nil {
			return nil, err
		}
		_, state := sim.Replay(in)
		for _, position := range state.Positions {
			targets[position.Code] = position.Kind
		}
	}
	return targets, nil
}
