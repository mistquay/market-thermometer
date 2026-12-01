package web

import (
	"context"
	"math"
	"net/http"
	"slices"
	"sort"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/indicator"
	"market-thermometer/internal/job"
)

type erpHistoryResponse struct {
	Code        string              `json:"code"`
	Name        string              `json:"name"`
	Dates       []string            `json:"dates"`
	ERP         []*float64          `json:"erp"`
	PE          []*float64          `json:"pe"`
	BondY10     []*float64          `json:"bondY10"`
	Close       []*float64          `json:"close"`
	LatestDate  string              `json:"latestDate"`
	Latest      *float64            `json:"latest"`
	Mean        *float64            `json:"mean"`
	Plus1Std    *float64            `json:"plus1Std"`
	Plus2Std    *float64            `json:"plus2Std"`
	Minus1Std   *float64            `json:"minus1Std"`
	Minus2Std   *float64            `json:"minus2Std"`
	Percentiles map[string]*float64 `json:"percentiles"`
}

func (s *Server) erpHistory(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		code = "000300"
	}
	i := slices.IndexFunc(radarIndices, func(def radarDef) bool { return !def.IsTR && def.Code == code })
	if i < 0 {
		writeErr(w, http.StatusBadRequest, "该指数没有可查询的股债利差历史")
		return
	}
	resp, err := s.loadERPHistory(r.Context(), radarIndices[i])
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取本地股债利差历史失败")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) loadERPHistory(ctx context.Context, def radarDef) (erpHistoryResponse, error) {
	from := ""
	if def.Code == "000300" {
		from = "2011-01-01"
	}
	to := ds.LatestFinalDate(s.now())
	coverage, err := s.store.Coverage(ctx)
	if err != nil {
		return erpHistoryResponse{}, err
	}
	read := func(metric ds.MetricID) ([]ds.Point, error) {
		pts, _, err := job.LoadMetricRange(ctx, s.store, metric, s.hub.Route(metric), coverage, from, to)
		return pts, err
	}
	closeByDate := map[string]float64{}
	bars, _, err := s.store.IndexBars(ctx, def.Code, from, to)
	if err != nil {
		return erpHistoryResponse{}, err
	}
	for _, bar := range bars {
		closeByDate[bar.Date] = bar.Close
	}
	pes := map[string]float64{}
	type field struct {
		metric ds.MetricID
		dest   map[string]float64
	}
	fields := []field{
		{radarMetric(def.Code, "close"), closeByDate}, {radarMetric(def.Code, "pe"), pes},
	}
	if def.Code == "000300" {
		fields = append(fields, field{ds.CNHS300Close, closeByDate}, field{ds.CNHS300PE, pes})
	}
	for _, field := range fields {
		points, err := read(field.metric)
		if err != nil {
			return erpHistoryResponse{}, err
		}
		for _, p := range points {
			field.dest[p.Date] = p.Value
		}
	}
	points, err := read(ds.CNBondY10)
	if err != nil {
		return erpHistoryResponse{}, err
	}
	bonds := make(map[string]float64, len(points))
	for _, p := range points {
		bonds[p.Date] = p.Value
	}
	return summarizeERP(def, closeByDate, pes, bonds), nil
}

func summarizeERP(def radarDef, closes, pes, bonds map[string]float64) erpHistoryResponse {
	out := erpHistoryResponse{Code: def.Code, Name: def.Name, Dates: []string{}, ERP: []*float64{}, PE: []*float64{}, BondY10: []*float64{}, Close: []*float64{},
		Percentiles: map[string]*float64{"3y": nil, "5y": nil, "10y": nil, "all": nil}}
	var dates []string
	for date, v := range closes {
		if v > 0 && !math.IsInf(v, 0) {
			dates = append(dates, date)
		}
	}
	sort.Strings(dates)
	var bondDates []string
	for date, v := range bonds {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			bondDates = append(bondDates, date)
		}
	}
	sort.Strings(bondDates)
	const maxBondFillDays = 5
	const maxBondCalDays = 14 * 24 * time.Hour
	bondIdx := -1
	lastBondBar := -1
	var validDates []string
	var values []float64
	var mean, sumSquares float64
	for i, date := range dates {
		for bondIdx+1 < len(bondDates) && bondDates[bondIdx+1] <= date {
			bondIdx++
			lastBondBar = i
		}
		pe := pes[date]
		validPE := pe > 0 && !math.IsInf(pe, 0)
		if len(out.Dates) == 0 && !validPE {
			continue
		}
		var bond float64
		validBond := false
		if bondIdx >= 0 && i-lastBondBar <= maxBondFillDays {
			bd := bondDates[bondIdx]
			if bd == date {
				bond, validBond = bonds[bd], true
			} else if d1, err1 := time.Parse(time.DateOnly, bd); err1 == nil {
				if d2, err2 := time.Parse(time.DateOnly, date); err2 == nil && d2.Sub(d1) <= maxBondCalDays {
					bond, validBond = bonds[bd], true
				}
			}
		}
		var peValue, bondValue, erpValue *float64
		if validPE {
			peValue = &pe
		}
		if validBond {
			bondValue = &bond
		}
		if validPE && validBond {
			spread := 100/pe - bond
			if !math.IsInf(spread, 0) {
				erpValue = &spread
				validDates = append(validDates, date)
				values = append(values, spread)
				delta := spread - mean
				mean += delta / float64(len(values))
				sumSquares += delta * (spread - mean)
				out.LatestDate, out.Latest = date, erpValue
			}
		}
		close := closes[date]
		out.Dates = append(out.Dates, date)
		out.Close = append(out.Close, &close)
		out.PE = append(out.PE, peValue)
		out.BondY10 = append(out.BondY10, bondValue)
		out.ERP = append(out.ERP, erpValue)
	}
	if len(values) == 0 {
		return out
	}
	std := math.Sqrt(sumSquares / float64(len(values)))
	plus1, plus2, minus1, minus2 := mean+std, mean+2*std, mean-std, mean-2*std
	out.Mean, out.Plus1Std, out.Plus2Std, out.Minus1Std, out.Minus2Std = &mean, &plus1, &plus2, &minus1, &minus2
	latest, _ := time.Parse(time.DateOnly, out.LatestDate)
	for key, years := range map[string]int{"3y": 3, "5y": 5, "10y": 10, "all": 0} {
		first := 0
		if years > 0 {
			first = sort.SearchStrings(validDates, latest.AddDate(-years, 0, 0).Format(time.DateOnly))
		}
		pct := indicator.Pct(values[first:], *out.Latest)
		out.Percentiles[key] = &pct
	}
	return out
}
