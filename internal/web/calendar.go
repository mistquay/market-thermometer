package web

import (
	"net/http"
	"strconv"
	"time"

	"market-thermometer/internal/store"
)

func (s *Server) eventCalendar(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	to, _ := strconv.ParseInt(r.URL.Query().Get("to"), 10, 64)
	if from == 0 {
		from = s.now().AddDate(0, 0, -30).Unix()
	}
	if to == 0 {
		to = s.now().AddDate(0, 0, 90).Unix()
	}
	events, err := s.store.PMEvents(r.Context(), store.PMEventQuery{From: from, To: to, Asc: true, Limit: 500})
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	items := make([]map[string]any, 0, len(events))
	for _, event := range events {
		items = append(items, map[string]any{"id": event.ID, "title": event.Title, "series": event.Series, "slug": event.Slug, "start": event.Start.Format(time.RFC3339), "end": event.End.Format(time.RFC3339), "closed": event.Closed, "volume": event.Volume, "liquidity": event.Liquidity})
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": time.Unix(from, 0).UTC().Format(time.DateOnly), "to": time.Unix(to, 0).UTC().Format(time.DateOnly), "items": items})
}

func (s *Server) industryAttribution(w http.ResponseWriter, r *http.Request) {
	items, asOf, err := s.store.SectorETFRadar(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	// 行业分类使用本地维护的 ETF 分类。归因返回各行业相对组合平均动量的主动贡献，缺少组合权重时以等权展示。
	var total float64
	var n int
	for _, item := range items {
		if item.Ret20D != nil {
			total += *item.Ret20D
			n++
		}
	}
	benchmark := 0.0
	if n > 0 {
		benchmark = total / float64(n)
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		active := 0.0
		if item.Ret20D != nil {
			active = *item.Ret20D - benchmark
		}
		out = append(out, map[string]any{"code": item.Code, "name": item.Name, "category": item.Category, "weight": 1 / max(1, len(items)), "return": item.Ret20D, "benchmark": benchmark, "activeContribution": active})
	}
	writeJSON(w, http.StatusOK, map[string]any{"asOf": asOf, "benchmark": benchmark, "items": out})
}
