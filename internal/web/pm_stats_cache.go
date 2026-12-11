package web

import (
	"context"
	"sync"
	"time"

	"market-thermometer/internal/store"
)

// v4 P16：/api/pm 的统计查询进程内缓存 30 秒。
//
// 外壳每打开一页都经 /api/bootstrap 读一次 /api/pm（导航按 Polymarket 是否配置决定显示哪些入口），
// 而统计要在分析库 pm_price 上做 DISTINCT token、在 tick 库上数盘口行数，主实例实测固定约 235ms，
// 超过 bootstrap 单项限时，于是每页都回落一个单独的 /api/pm 请求。这里只缓存两份统计（系列事件数、盘口行数），
// 配置状态、系列、关注列表与同步状态照常实时读；缓存键带上“是否已配置、盘口是否在采集、上一轮同步完成时间”，
// 启用或停用 Polymarket（含盘口采集）、每一轮同步结束后第一次请求即失效重算（刚一键启用时事件数会马上更新）。

const pmStatsTTL = 30 * time.Second

type pmStatsCache struct {
	mu     sync.Mutex
	key    string
	at     time.Time
	series []store.PMSeriesStats
	book   *store.PMBookStats
}

func (s *Server) pmStatsKey() string {
	key := "pm=0"
	if s.opt.PM.Configured() {
		key = "pm=1,sync=" + s.opt.PM.Status().LastRun.String()
	}
	if s.opt.PMBook.Configured() {
		key += ",book=1"
	}
	return key
}

// pmCachedStats 返回系列统计与（盘口在采集时的）盘口统计；同一配置状态下 30 秒内复用上一次结果。
func (s *Server) pmCachedStats(ctx context.Context) ([]store.PMSeriesStats, *store.PMBookStats, error) {
	c := &s.pmStats
	key := s.pmStatsKey()
	c.mu.Lock()
	defer c.mu.Unlock() // 同时到达的请求排队等第一个算完，避免并发重复扫库
	if c.key == key && !c.at.IsZero() && s.now().Sub(c.at) < pmStatsTTL {
		return c.series, c.book, nil
	}
	series, err := s.store.PMSeriesStatsAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	var book *store.PMBookStats
	if s.opt.PMBook.Configured() {
		bs, err := s.store.PMBookStatsAll(ctx)
		if err != nil {
			return nil, nil, err
		}
		book = &bs
	}
	c.key, c.at, c.series, c.book = key, s.now(), series, book
	return series, book, nil
}
