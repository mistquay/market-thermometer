package csindex

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	ds "market-thermometer/internal/datasource"
)

// sharedPerf 是进程内唯一的 index-perf 缓存：内置 csindex 指标源、外部 csindex 插件与估值雷达共用，
// 同一指数同一区间 5 分钟内只向中证官网请求一次（官网高频请求易触发 403）。
var sharedPerf PerfCache

// SharedPerfCache 返回进程内共用的 index-perf 缓存。
func SharedPerfCache() *PerfCache { return &sharedPerf }

// PerfCache 合并同区间的请求，只缓存有数据的成功响应。
type PerfCache struct {
	mu    sync.Mutex
	items map[string]perfCacheItem
	group singleflight.Group
}

type perfCacheItem struct {
	rows []Row
	at   time.Time
}

func (c *PerfCache) Fetch(ctx context.Context, code string, from, to time.Time, fetch func(context.Context) ([]Row, error)) ([]Row, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := code + "/" + from.Format(time.DateOnly) + "/" + to.Format(time.DateOnly)
	result := c.group.DoChan(key, func() (any, error) {
		c.mu.Lock()
		for k, item := range c.items {
			if time.Since(item.at) >= 5*time.Minute {
				delete(c.items, k)
			}
		}
		item, ok := c.items[key]
		c.mu.Unlock()
		if ok {
			return item.rows, nil
		}
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if err := ds.PaceCSIndex(fetchCtx); err != nil {
			return nil, err
		}
		rows, err := fetch(fetchCtx)
		if err == nil && len(rows) > 0 {
			c.mu.Lock()
			if c.items == nil {
				c.items = make(map[string]perfCacheItem)
			}
			c.items[key] = perfCacheItem{rows: rows, at: time.Now()}
			c.mu.Unlock()
		}
		return rows, err
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-result:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.([]Row), nil
	}
}
