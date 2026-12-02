package web

import (
	"encoding/csv"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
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
	codes := map[string]string{}
	if watched, watchErr := s.store.StockWatched(r.Context()); watchErr == nil {
		for _, item := range watched {
			if item.Kind == store.SecStock || item.Kind == store.SecFund {
				codes[item.Kind+":"+item.Code] = item.Kind
			}
		}
	}
	if portfolios, portfolioErr := s.store.Portfolios(r.Context()); portfolioErr == nil {
		for _, portfolio := range portfolios {
			for _, item := range portfolio.Items {
				if item.Kind == store.SecStock || item.Kind == store.SecFund {
					codes[item.Kind+":"+item.Code] = item.Kind
				}
			}
		}
	}
	fromDate, toDate := time.Unix(from, 0).UTC().Format(time.DateOnly), time.Unix(to, 0).UTC().Format(time.DateOnly)
	corporate, err := s.store.CorporateEvents(r.Context(), codes, fromDate, toDate)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	for _, event := range corporate {
		items = append(items, map[string]any{"id": event.ID, "kind": event.Kind, "code": event.Code, "type": event.Type, "title": event.Title, "date": event.Date, "source": event.Source})
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": fromDate, "to": toDate, "source": "local/csv", "fallback": "没有免费 A 股事件源时，请导入 CSV（kind,code,type,date,title）", "items": items})
}

func (s *Server) importCorporateEvents(w http.ResponseWriter, r *http.Request) {
	reader := csv.NewReader(io.LimitReader(r.Body, 1<<20))
	var events []store.CorporateEvent
	for row := 0; ; row++ {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(fields) < 5 {
			writeErr(w, http.StatusBadRequest, "事件 CSV 格式应为 kind,code,type,date,title")
			return
		}
		if row == 0 && strings.EqualFold(strings.TrimSpace(fields[0]), "kind") {
			continue
		}
		if _, err := time.Parse(time.DateOnly, strings.TrimSpace(fields[3])); err != nil {
			writeErr(w, http.StatusBadRequest, "事件日期应为 YYYY-MM-DD")
			return
		}
		events = append(events, store.CorporateEvent{Kind: strings.TrimSpace(fields[0]), Code: strings.TrimSpace(fields[1]), Type: strings.TrimSpace(fields[2]), Date: strings.TrimSpace(fields[3]), Title: strings.TrimSpace(fields[4]), Source: "csv"})
	}
	if err := s.store.ImportCorporateEvents(r.Context(), events, s.now()); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": len(events)})
}

func (s *Server) industryAttribution(w http.ResponseWriter, r *http.Request) {
	items, asOf, err := s.store.SectorETFRadar(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	portfolioID, _ := strconv.ParseInt(r.URL.Query().Get("portfolio"), 10, 64)
	var portfolio *store.Portfolio
	if portfolioID > 0 {
		loaded, loadErr := s.store.Portfolio(r.Context(), portfolioID)
		if loadErr == nil {
			portfolio = &loaded
		}
	}
	benchmark := 0.0
	if bars, _, indexErr := s.store.IndexBars(r.Context(), "000300", "", ""); indexErr == nil && len(bars) >= 2 {
		benchmark = bars[len(bars)-1].Close/bars[max(0, len(bars)-21)].Close - 1
	}
	byCode := make(map[string]store.SectorETFRow, len(items))
	for _, item := range items {
		byCode[item.Code] = item
	}
	weights := map[string]float64{}
	returns := map[string]float64{}
	if portfolio != nil {
		var total float64
		for _, item := range portfolio.Items {
			total += item.Weight
		}
		for _, holding := range portfolio.Items {
			weight := holding.Weight / max(total, 1.0)
			category, ret := "其他", benchmark
			if sector, ok := byCode[holding.Code]; ok {
				category = sector.Category
				if sector.Ret20D != nil {
					ret = *sector.Ret20D
				}
			}
			weights[category] += weight
			returns[category] += weight * ret
		}
	}
	if len(weights) == 0 {
		weight := equalSectorWeight(len(items))
		for _, item := range items {
			weights[item.Category] += weight
			if item.Ret20D != nil {
				returns[item.Category] += *item.Ret20D * weight
			}
		}
	}
	benchmarkWeights := map[string]float64{}
	benchmarkReturns := map[string]float64{}
	weight := equalSectorWeight(len(items))
	for _, item := range items {
		benchmarkWeights[item.Category] = weight
		if item.Ret20D != nil {
			benchmarkReturns[item.Category] = *item.Ret20D
		}
	}
	categories := make([]string, 0, len(weights))
	for category := range weights {
		categories = append(categories, category)
	}
	slices.Sort(categories)
	out := make([]map[string]any, 0, len(categories))
	for _, category := range categories {
		pw, bw, pr := weights[category], benchmarkWeights[category], returns[category]/max(weights[category], 1e-9)
		categoryBenchmark := benchmarkReturns[category]
		allocation := (pw - bw) * (categoryBenchmark - benchmark)
		selection := pw * (pr - categoryBenchmark)
		out = append(out, map[string]any{"category": category, "portfolioWeight": pw, "benchmarkWeight": bw, "portfolioReturn": pr, "benchmarkReturn": categoryBenchmark, "allocationEffect": allocation, "selectionEffect": selection, "activeContribution": allocation + selection})
	}
	writeJSON(w, http.StatusOK, map[string]any{"asOf": asOf, "benchmark": benchmark, "portfolio": portfolioID, "items": out})
}

func equalSectorWeight(count int) float64 {
	if count <= 0 {
		return 0
	}
	return 1 / float64(count)
}
