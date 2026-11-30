package web

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"market-thermometer/internal/datasource"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/market"
)

// jf 把 NaN 转成 JSON null（encoding/json 无法编码 NaN）。
func jf(x float64) any {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return math.Round(x*1e4) / 1e4
}

func dayJSON(d engine.Day) map[string]any {
	t := make([]any, 4)
	for k := range 4 {
		t[k] = jf(d.T[k])
	}
	return map[string]any{
		"date": d.Date, "close": jf(d.Close),
		"erp": jf(d.ERP), "v": jf(d.V), "tier": d.Tier,
		"heat": jf(d.Heat), "leverage": jf(d.Leverage), "breadth": jf(d.Breadth), "rsiD": jf(d.RSID), "rsiW": jf(d.RSIW), "rMix": jf(d.RMix),
		"t": t, "tBase": jf(d.TBase), "tPct": jf(d.TPct), "tS": jf(d.TS),
		"nLow": d.NLow, "nHigh": d.NHigh, "degraded": d.Degraded,
	}
}

// overview：最新一天的完整打分 + 前一天（算变化）+ 最近一年的 T_s / 收盘价。
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.ActiveParams(r.Context(), s.now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	days, err := s.store.Scores(r.Context(), market.CN.ID, p.Version(), "", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{
		"market": market.CN.Name, "index": market.CN.Index, "paramsVersion": p.Version(), "params": p,
	}
	if sets, err := s.store.ListParams(r.Context()); err == nil {
		for _, ps := range sets {
			if ps.Active {
				out["paramsName"] = ps.Name
				break
			}
		}
	}
	raw := map[string]any{}
	if pt, ok, err := s.store.LatestPoint(r.Context(), datasource.CNHS300PE); err == nil && ok {
		raw["pe"], raw["peDate"] = jf(pt.Value), pt.Date
	}
	if pt, ok, err := s.store.LatestPoint(r.Context(), datasource.CNBondY10); err == nil && ok {
		raw["bondY10"], raw["bondDate"] = jf(pt.Value), pt.Date
	}
	out["raw"] = raw
	if _, phase, err := s.store.LatestPhase(r.Context(), market.CN.ID, p.Version()); err == nil {
		out["phase"] = phase
	}
	if evs, err := s.store.Events(r.Context(), market.CN.ID, p.Version()); err == nil {
		// 最近的择时事件（不含估值档切换和降级记录），同时计算分层持仓的当前信号叠加项
		var recent []json.RawMessage
		overlay := 0.0
		lastSig := ""
		for _, rawEv := range evs {
			var e struct {
				Date    string
				Type    string
				Observe bool
			}
			if json.Unmarshal(rawEv, &e) == nil {
				switch {
				case e.Type == engine.EvBuyDip && !e.Observe:
					overlay, lastSig = p.Position.Step, e.Date+" 底部信号"
				case e.Type == engine.EvSellPeak:
					overlay, lastSig = -p.Position.Step, e.Date+" 顶部信号"
				}
			}
		}
		for i := len(evs) - 1; i >= 0 && len(recent) < 5; i-- {
			var e struct{ Type string }
			if json.Unmarshal(evs[i], &e) == nil && e.Type != engine.EvTierChange && e.Type != engine.EvDegraded {
				recent = append(recent, evs[i])
			}
		}
		out["recentEvents"] = recent
		if n := len(days); n > 0 {
			base := p.Position.Base(days[n-1].Tier)
			weight := math.Max(0, math.Min(1, base+overlay))
			out["position"] = map[string]any{
				"tier": days[n-1].Tier, "base": jf(base), "overlay": jf(overlay), "weight": jf(weight), "lastSignal": lastSig,
			}
		}
	}
	if n := len(days); n > 0 {
		out["last"] = dayJSON(days[n-1])
		if n > 1 {
			out["prev"] = dayJSON(days[n-2])
		}
		from := max(0, n-250)
		recent := make([]map[string]any, 0, n-from)
		for _, d := range days[from:] {
			recent = append(recent, map[string]any{"date": d.Date, "close": jf(d.Close), "tS": jf(d.TS), "v": jf(d.V)})
		}
		out["recent"] = recent
	}
	writeJSON(w, http.StatusOK, out)
}

// scores：按列返回历史得分，供历史页画图。
func (s *Server) scores(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.ActiveParams(r.Context(), s.now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	q := r.URL.Query()
	days, err := s.store.Scores(r.Context(), market.CN.ID, p.Version(), q.Get("from"), q.Get("to"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	n := len(days)
	cols := map[string][]any{}
	for _, k := range []string{"close", "v", "tS", "t1", "t2", "t3", "t4"} {
		cols[k] = make([]any, n)
	}
	dates := make([]string, n)
	tiers := make([]string, n)
	for i, d := range days {
		dates[i], tiers[i] = d.Date, d.Tier
		cols["close"][i], cols["v"][i], cols["tS"][i] = jf(d.Close), jf(d.V), jf(d.TS)
		cols["t1"][i], cols["t2"][i], cols["t3"][i], cols["t4"][i] = jf(d.T[0]), jf(d.T[1]), jf(d.T[2]), jf(d.T[3])
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"paramsVersion": p.Version(), "dates": dates, "tiers": tiers, "series": cols,
		"thresholds": map[string]float64{"cheap": p.CheapBelow, "expensive": p.ExpensiveAbove, "extreme": p.Extreme},
	})
}

type indexCacheEntry struct {
	bars   []datasource.IndexDailyBar
	source string
	at     time.Time
}

var indexHistCache = struct {
	mu   sync.Mutex
	data map[string]indexCacheEntry
}{data: map[string]indexCacheEntry{}}

// indicesHistory 返回主要代表性宽基指数的日线收盘价序列，供「历史走势」页与沪深300/温度计同屏叠加对比。
func (s *Server) indicesHistory(w http.ResponseWriter, r *http.Request) {
	rawCodes := strings.TrimSpace(r.URL.Query().Get("codes"))
	fromStr := strings.TrimSpace(r.URL.Query().Get("from"))
	fromTime := time.Date(2010, 1, 1, 0, 0, 0, 0, datasource.Shanghai)
	if fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			fromTime = t
		}
	}
	allowed := map[string]datasource.MajorIndexDef{}
	for _, m := range datasource.MajorIndices {
		allowed[m.Code] = m
	}
	var codes []string
	if rawCodes != "" {
		for part := range strings.SplitSeq(rawCodes, ",") {
			c := strings.TrimSpace(part)
			if _, ok := allowed[c]; ok {
				codes = append(codes, c)
			}
		}
	}
	now := s.now()
	series := map[string]map[string]float64{}
	sources := map[string]string{}
	for _, code := range codes {
		indexHistCache.mu.Lock()
		ent, ok := indexHistCache.data[code]
		indexHistCache.mu.Unlock()
		if !ok || time.Since(ent.at) > 30*time.Minute {
			fctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			src, bars, err := datasource.FetchIndexDailyFallback(fctx, code, false, time.Date(2005, 1, 1, 0, 0, 0, 0, datasource.Shanghai), now, now)
			cancel()
			if err == nil && len(bars) > 0 {
				ent = indexCacheEntry{bars: bars, source: src, at: time.Now()}
				indexHistCache.mu.Lock()
				indexHistCache.data[code] = ent
				indexHistCache.mu.Unlock()
			}
		}
		if len(ent.bars) > 0 {
			m := make(map[string]float64, len(ent.bars))
			minDate := fromTime.Format("2006-01-02")
			for _, b := range ent.bars {
				if b.Date >= minDate && b.Close > 0 {
					m[b.Date] = b.Close
				}
			}
			series[code] = m
			sources[code] = ent.source
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog": datasource.MajorIndices,
		"series":  series,
		"sources": sources,
	})
}
