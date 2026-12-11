package web

import (
	"context"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"market-thermometer/internal/store"
)

// v4 P1：GET /api/news/counts 每页要调两次、每次 130ms 以上（24 小时窗口内按资讯簇去重计数）。
// 结果按 since 缓存 10 秒；资讯入库（NewsHub 发布新增或升级的条目）与标记已读 / 未读时整体失效，
// 同一 since 的并发请求合并为一次查询。

const (
	newsCountsTTL        = 10 * time.Second
	newsCountsMaxEntries = 64 // since 来自各浏览器“上次打开铃铛”的时间，单用户场景下只有个位数
)

type newsCountsEntry struct {
	gen    uint64
	at     time.Time
	counts store.NewsCounts
}

type newsCountsCache struct {
	mu      sync.Mutex
	gen     uint64
	entries map[int64]newsCountsEntry
	group   singleflight.Group
}

// invalidate 让已缓存的计数全部作废；进行中的查询结果也不会再写回（按代数比较）。
func (c *newsCountsCache) invalidate() {
	c.mu.Lock()
	c.gen++
	c.entries = nil
	c.mu.Unlock()
}

// cachedNewsCounts 返回 since 对应的计数（since ≤ 0 视为 0）。
func (s *Server) cachedNewsCounts(ctx context.Context, since int64) (store.NewsCounts, error) {
	since = max(since, 0)
	c := &s.newsCountsCache
	now := s.now()
	c.mu.Lock()
	gen := c.gen
	if e, ok := c.entries[since]; ok && e.gen == gen && !now.Before(e.at) && now.Sub(e.at) < newsCountsTTL {
		c.mu.Unlock()
		return e.counts, nil
	}
	c.mu.Unlock()
	key := strconv.FormatUint(gen, 10) + ":" + strconv.FormatInt(since, 10)
	v, err, _ := c.group.Do(key, func() (any, error) {
		// 合并后的查询不随第一个请求取消而中断，否则同时等待的其他请求一起失败。
		qctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		counts, err := s.store.NewsCounts(qctx, now, since)
		if err != nil {
			return store.NewsCounts{}, err
		}
		c.mu.Lock()
		if c.gen == gen {
			if c.entries == nil || len(c.entries) >= newsCountsMaxEntries {
				c.entries = map[int64]newsCountsEntry{}
			}
			c.entries[since] = newsCountsEntry{gen: gen, at: now, counts: counts}
		}
		c.mu.Unlock()
		return counts, nil
	})
	if err != nil {
		return store.NewsCounts{}, err
	}
	return v.(store.NewsCounts), nil
}
