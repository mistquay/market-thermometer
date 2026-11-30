package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
)

func (s *Server) globalMarketHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := s.now().UTC()
	from := time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC)
	if raw := q.Get("from"); raw != "" {
		var err error
		from, err = time.Parse(time.DateOnly, raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "起始日期格式应为 YYYY-MM-DD")
			return
		}
	}
	end := now.Truncate(24*time.Hour).AddDate(0, 0, -1)
	for end.Weekday() == time.Saturday || end.Weekday() == time.Sunday {
		end = end.AddDate(0, 0, -1)
	}
	known := map[string]ds.GlobalMarketDef{}
	for _, def := range ds.GlobalMarkets {
		known[def.Code] = def
	}
	var requested []ds.GlobalMarketDef
	seen := map[string]bool{}
	for _, code := range strings.Split(q.Get("codes"), ",") {
		if code == "" || seen[code] {
			continue
		}
		def, ok := known[code]
		if !ok {
			writeErr(w, http.StatusBadRequest, "未知的跨市场指标")
			return
		}
		seen[code] = true
		requested = append(requested, def)
	}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	if cfg, _, _, ok, err := s.store.LoadAppConfig(r.Context()); err == nil && ok && cfg.HTTPProxy != "" {
		if proxy, err := url.Parse(cfg.HTTPProxy); err == nil {
			transport.Proxy = http.ProxyURL(proxy)
		}
	}
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second}
	series := map[string]map[string]float64{}
	sources := map[string]string{}
	failures := map[string]string{}
	for _, def := range requested {
		bars, source, err := s.globalBars(r.Context(), client, def, from, end, now)
		if err != nil {
			failures[def.Code] = "上游行情暂不可用"
		}
		if len(bars) > 0 {
			points := make(map[string]float64, len(bars))
			for _, bar := range bars {
				points[bar.Date] = bar.Close
			}
			series[def.Code], sources[def.Code] = points, source
		}
	}
	if seen["US10Y"] {
		for _, src := range append(s.hub.Route(ds.CNBondY10), "eastmoney") {
			points, err := s.store.Series(r.Context(), ds.CNBondY10, src, from.Format(time.DateOnly), end.Format(time.DateOnly))
			if err != nil || len(points) == 0 {
				continue
			}
			series["CN10Y"] = map[string]float64{}
			for _, pt := range points {
				series["CN10Y"][pt.Date] = pt.Value
			}
			sources["CN10Y"] = src
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"catalog": ds.GlobalMarkets, "series": series, "sources": sources, "errors": failures})
}

func (s *Server) globalBars(ctx context.Context, client *http.Client, def ds.GlobalMarketDef, from, end, now time.Time) ([]ds.IndexDailyBar, string, error) {
	s.indexHistoryMu.Lock()
	defer s.indexHistoryMu.Unlock()
	base := time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC)
	key := "global:" + def.Code
	lastDate := end.Format(time.DateOnly)
	bars, source, err := s.store.IndexBars(ctx, key, base.Format(time.DateOnly), lastDate)
	if err != nil {
		return nil, "", err
	}
	start := base
	if len(bars) > 0 {
		last, _ := time.Parse(time.DateOnly, bars[len(bars)-1].Date)
		start = last.AddDate(0, 0, 1)
	}
	var fetchErr error
	if !start.After(end) && !now.Before(s.indexRetryAt[key]) {
		fctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		src, newBars, err := ds.FetchGlobalIndex(fctx, client, def, start, end)
		cancel()
		if err == nil && len(newBars) > 0 {
			if err := s.store.UpsertIndexBars(ctx, key, src, newBars, now); err != nil {
				return bars, source, err
			}
			return s.store.IndexBars(ctx, key, from.Format(time.DateOnly), lastDate)
		}
		fetchErr = err
		if s.indexRetryAt == nil {
			s.indexRetryAt = map[string]time.Time{}
		}
		s.indexRetryAt[key] = now.Add(30 * time.Minute)
	}
	for i, bar := range bars {
		if bar.Date >= from.Format(time.DateOnly) {
			return bars[i:], source, fetchErr
		}
	}
	return nil, "", fetchErr
}
