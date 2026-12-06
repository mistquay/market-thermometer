package news

import (
	"context"
	"net/http"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/cninfo"
)

// cninfoNoticeSource 把巨潮沪深北全市场最新公告接入新闻 / 公告链路（cninfo_notice，P10-A2，默认关闭，
// 作为 eastmoney_notice 的补充源）。接口规范见 internal/datasource/cninfo（参考 simonlin1212/a-stock-data，Apache-2.0）。
type cninfoNoticeSource struct {
	client   *cninfo.Client
	pageSize int
	interval time.Duration
	mu       sync.Mutex
	last     time.Time
}

const cninfoNoticeName = "cninfo_notice"

func newCninfoNotice(c *http.Client) *cninfoNoticeSource {
	return &cninfoNoticeSource{client: cninfo.New(c), pageSize: 30, interval: 120 * time.Second}
}

func (s *cninfoNoticeSource) Name() string { return cninfoNoticeName }

func (s *cninfoNoticeSource) Fetch(ctx context.Context, cursor string) ([]ds.NewsItem, string, error) {
	s.mu.Lock()
	wait := s.interval - time.Since(s.last)
	s.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, cursor, ctx.Err()
		case <-timer.C:
		}
	}
	anns, err := s.client.Latest(ctx, s.pageSize)
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	if err != nil {
		return nil, cursor, err
	}
	return announcementsToNews(anns, time.Now()), cursor, nil
}

func announcementsToNews(anns []cninfo.Announcement, now time.Time) []ds.NewsItem {
	items := make([]ds.NewsItem, 0, len(anns))
	for _, a := range anns {
		title := a.Title
		if a.Name != "" {
			title = a.Name + "：" + a.Title
		}
		link := a.PDFURL
		if link == "" {
			link = a.URL
		}
		item := ds.NewsItem{ID: cninfoNoticeName + ":" + a.ID, Source: cninfoNoticeName, Title: title, Content: a.Category,
			URL: safeURL(link), TS: a.Time, Market: "cn", FirstSeen: now.UnixMilli(), Codes: []string{a.Code},
			Tags: []string{"announcement", "category:" + a.Category}}
		if item.TS == 0 {
			item.TS = item.FirstSeen
		}
		items = append(items, item)
	}
	return items
}
