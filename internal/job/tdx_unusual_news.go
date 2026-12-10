package job

import (
	"context"
	"errors"
	"strconv"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// T2：TDX 盘中异动作为快讯新闻源（source=tdx_unusual、importance=1、kind=flash）。
// 默认关闭（config.News.Sources 默认不含 tdx_unusual，旧配置缺键也视为关闭），用户可在新闻源配置里打开。
// 只在交易时段采集（非交易时段 Fetch 不发任何请求）；新闻关闭时 NewsHub 不绑定本源。
// 去重：同一股票 + 同一类型 + 同一分钟只入一条，ID 由这三者构成（稳定可重复，跨重启去重）。
// 不参与突发推送：importance=1 低于阈值，NewsHub.prepare 固定 1 并独立成簇（不计分加成、不跨源聚类）。

const tdxUnusualNewsLimit = 200

// TDXUnusualNewsSource 把 TDX 盘中异动转成快讯条目。
type TDXUnusualNewsSource struct {
	monitor *TDXMonitor
	store   *store.Store
	now     func() time.Time
}

func NewTDXUnusualNewsSource(st *store.Store, monitor *TDXMonitor) *TDXUnusualNewsSource {
	return &TDXUnusualNewsSource{monitor: monitor, store: st, now: time.Now}
}

func (s *TDXUnusualNewsSource) Name() string { return "tdx_unusual" }

func (s *TDXUnusualNewsSource) Fetch(ctx context.Context, cursor string) ([]ds.NewsItem, string, error) {
	// 非交易时段不发任何请求（monitor 缓存共享 REST 的按需拉取）。
	if s.monitor == nil || !s.monitor.InSession(ctx) {
		return nil, cursor, nil
	}
	res := s.monitor.Unusual(ctx, tdxUnusualNewsLimit, nil, false)
	if !res.Available {
		return nil, cursor, errors.New(res.Reason)
	}
	if res.Warming {
		return nil, cursor, nil // 后台采集器还在定位今日列表，下轮再取
	}
	codes := make([]string, 0, len(res.Items))
	for _, it := range res.Items {
		codes = append(codes, it.Code)
	}
	names := map[string]string{}
	if s.store != nil {
		items := make([]store.Security, 0, len(codes))
		for _, c := range codes {
			items = append(items, store.Security{Kind: store.SecStock, Code: c})
		}
		if m, err := s.store.SecurityNames(ctx, items); err == nil {
			for _, c := range codes {
				if n := m[store.SecStock+":"+c]; n != "" {
					names[c] = n
				}
			}
		}
	}
	now := s.now()
	day := now.In(ds.Shanghai).Format("2006-01-02")
	seen := map[string]bool{}
	out := make([]ds.NewsItem, 0, len(res.Items))
	for _, it := range res.Items {
		minute := it.Time
		if len(minute) >= 5 {
			minute = minute[:5]
		}
		// 稳定 ID：股票 + 类型 + 分钟（同股同类型同分钟只入一条）。
		id := "tdx_unusual:" + it.Code + ":" + strconv.Itoa(int(it.Type)) + ":" + minute
		if seen[id] {
			continue
		}
		seen[id] = true
		name := names[it.Code]
		if name == "" {
			name = it.Code
		}
		ts := now.UnixMilli()
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", day+" "+it.Time, ds.Shanghai); err == nil {
			ts = t.UnixMilli()
		}
		out = append(out, ds.NewsItem{
			ID:         id,
			Source:     "tdx_unusual",
			TS:         ts,
			Title:      name + " " + minute + " " + it.Text,
			Content:    it.Text,
			Codes:      []string{it.Code},
			Importance: 1,
			Market:     "cn",
		})
	}
	return out, cursor, nil
}
