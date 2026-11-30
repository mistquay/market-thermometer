package web

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/plugin/ext"
	"market-thermometer/internal/store"
)

type radarDef struct {
	Code  string
	Name  string
	Style string
	IsTR  bool
}

var radarIndices = []radarDef{
	{Code: "000300", Name: "沪深300", Style: "大盘核心"},
	{Code: "H00300", Name: "沪深300全收益", Style: "含分红再投", IsTR: true},
	{Code: "000905", Name: "中证500", Style: "中盘成长"},
	{Code: "000852", Name: "中证1000", Style: "小盘弹性"},
	{Code: "000922", Name: "中证红利", Style: "高股息防御"},
	{Code: "000688", Name: "科创50", Style: "硬科技成长"},
}

type csIndexPerfRow struct {
	Date         string   `json:"date"`
	Close        *float64 `json:"close"`
	PE           *float64 `json:"peg"`
	TradingValue *float64 `json:"tradingValue"`
}

const csIndexPerfURL = "https://www.csindex.com.cn/csindex-home/perf/index-perf?indexCode=%s&startDate=%s&endDate=%s"

func fetchRadarPerf(ctx context.Context, st *store.Store, client *http.Client, code string, from, to time.Time) ([]csIndexPerfRow, error) {
	_ = ds.PaceCSIndex(ctx)
	reqTo := to.AddDate(0, 0, 1) // 中证官网 endDate 存在当日边界截断，多查 1 天再按 LatestFinalDate 过滤
	maxDate := min(to.Format("2006-01-02"), ds.LatestFinalDate(time.Now()))
	// 优先走外部 csindex 插件进程（遵循插件代理与重试策略）
	if p := ext.Get("metric_source/csindex"); p != nil && !p.Status().Disabled {
		pctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		var out struct {
			Rows []struct {
				Date  string   `json:"date"`
				Close *float64 `json:"close"`
				PE    *float64 `json:"pe"`
			} `json:"rows"`
		}
		perr := p.Call(pctx, "radar.perf", map[string]string{
			"code": code,
			"from": from.Format("2006-01-02"),
			"to":   reqTo.Format("2006-01-02"),
		}, &out)
		cancel()
		if perr == nil && len(out.Rows) > 0 {
			rows := make([]csIndexPerfRow, 0, len(out.Rows))
			for _, r := range out.Rows {
				if r.Date <= maxDate {
					rows = append(rows, csIndexPerfRow{Date: r.Date, Close: r.Close, PE: r.PE})
				}
			}
			if len(rows) > 0 {
				return rows, nil
			}
		}
	} else {
		u := fmt.Sprintf(csIndexPerfURL, code, from.Format("20060102"), reqTo.Format("20060102"))
		pctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		body, err := ds.GetBody(pctx, client, u, nil)
		cancel()
		if err == nil {
			var resp struct {
				Code string `json:"code"`
				Msg  string `json:"msg"`
				Data []struct {
					TradeDate string `json:"tradeDate"`
					csIndexPerfRow
				} `json:"data"`
			}
			if json.Unmarshal(body, &resp) == nil && resp.Code == "200" {
				out := make([]csIndexPerfRow, 0, len(resp.Data))
				for _, x := range resp.Data {
					t, err := time.Parse("20060102", x.TradeDate)
					if err != nil {
						continue
					}
					if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
						continue
					}
					row := x.csIndexPerfRow
					row.Date = t.Format("2006-01-02")
					if row.Date <= maxDate {
						out = append(out, row)
					}
				}
				if len(out) > 0 {
					return out, nil
				}
			}
		}
	}

	// 网络离线或中证官网超时时，沪深300及全收益自动降级读取本地 DuckDB 已入库历史序列
	if st != nil && (code == "000300" || code == "H00300") {
		fromStr, toStr := from.Format("2006-01-02"), to.Format("2006-01-02")
		metricClose := ds.CNHS300Close
		if code == "H00300" {
			metricClose = ds.CNHS300TRClose
		}
		var closes []ds.Point
		for _, src := range []string{"csindex", "eastmoney"} {
			if pts, err := st.Series(ctx, metricClose, src, fromStr, toStr); err == nil && len(pts) > len(closes) {
				closes = pts
			}
		}
		if len(closes) > 0 {
			peMap := make(map[string]float64)
			if code == "000300" {
				if pes, err := st.Series(ctx, ds.CNHS300PE, "csindex", fromStr, toStr); err == nil {
					for _, p := range pes {
						peMap[p.Date] = p.Value
					}
				}
			}
			rows := make([]csIndexPerfRow, len(closes))
			for i, pt := range closes {
				c := pt.Value
				r := csIndexPerfRow{Date: pt.Date, Close: &c}
				if pe, ok := peMap[pt.Date]; ok && pe > 0 {
					peCopy := pe
					r.PE = &peCopy
				}
				rows[i] = r
			}
			return rows, nil
		}
	}
	return nil, fmt.Errorf("中证指数官网暂不可达（%s）", code)
}

type radarRow struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Style     string   `json:"style"`
	IsTR      bool     `json:"isTR,omitempty"`
	Date      string   `json:"date"`
	Close     float64  `json:"close"`
	PE        *float64 `json:"pe"`
	ERP       *float64 `json:"erp"`       // 1/PE - 10Y国债，百分点形式如 5.8
	PEPct5Y   *float64 `json:"pePct5Y"`   // 近 5 年 PE 分位（0–100）
	PEPct10Y  *float64 `json:"pePct10Y"`  // 近 10 年 PE 分位（0–100）
	Ret20D    *float64 `json:"ret20d"`    // 近 20 交易日涨跌幅（小数）
	Ret60D    *float64 `json:"ret60d"`    // 近 60 交易日涨跌幅
	Ret250D   *float64 `json:"ret250d"`   // 近 250 交易日涨跌幅
	MA200Dist *float64 `json:"ma200Dist"` // (Close/MA200 - 1)
	Tier      string   `json:"tier"`      // cheap / fair / expensive
	Error     string   `json:"error,omitempty"`
}

type radarResp struct {
	AsOf      time.Time  `json:"asOf"`
	BondY10   *float64   `json:"bondY10"`
	BondDate  string     `json:"bondDate,omitempty"`
	TRSpread1 *float64   `json:"trSpread1y,omitempty"`
	TRSpread5 *float64   `json:"trSpread5y,omitempty"`
	Items     []radarRow `json:"items"`
}

var (
	radarMu    sync.Mutex
	radarCache *radarResp
)

func (s *Server) radar(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("refresh") == "1"
	radarMu.Lock()
	if !force && radarCache != nil && time.Since(radarCache.AsOf) < time.Hour {
		c := *radarCache
		radarMu.Unlock()
		writeJSON(w, http.StatusOK, c)
		return
	}
	radarMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var bondY10 *float64
	var bondDate string
	if pt, ok, err := s.store.LatestPoint(ctx, ds.CNBondY10); err == nil && ok {
		v := pt.Value
		bondY10, bondDate = &v, pt.Date
	}

	to := s.now()
	from := to.AddDate(-10, 0, 0)
	client := &http.Client{Timeout: 15 * time.Second}

	items := make([]radarRow, len(radarIndices))
	rowsMap := make([][]csIndexPerfRow, len(radarIndices))
	var wg sync.WaitGroup
	for i, def := range radarIndices {
		wg.Add(1)
		go func(idx int, d radarDef) {
			defer wg.Done()
			rows, err := fetchRadarPerf(ctx, s.store, client, d.Code, from, to)
			if err != nil {
				items[idx] = radarRow{Code: d.Code, Name: d.Name, Style: d.Style, IsTR: d.IsTR, Error: err.Error()}
				return
			}
			rowsMap[idx] = rows
			items[idx] = summarizeRadar(d, rows, bondY10)
		}(i, def)
	}
	wg.Wait()

	resp := radarResp{AsOf: s.now(), BondY10: bondY10, BondDate: bondDate, Items: items}
	if len(rowsMap[0]) > 250 && len(rowsMap[1]) > 250 {
		if sp := trSpread(rowsMap[0], rowsMap[1], 250, 1); sp != nil {
			resp.TRSpread1 = sp
		}
		if sp := trSpread(rowsMap[0], rowsMap[1], 1250, 5); sp != nil {
			resp.TRSpread5 = sp
		}
	}

	radarMu.Lock()
	radarCache = &resp
	radarMu.Unlock()
	writeJSON(w, http.StatusOK, resp)
}

func summarizeRadar(d radarDef, rows []csIndexPerfRow, bondY10 *float64) radarRow {
	out := radarRow{Code: d.Code, Name: d.Name, Style: d.Style, IsTR: d.IsTR}
	var closes []float64
	var pes []float64
	var lastDate string
	var lastPE float64
	for _, r := range rows {
		if r.Close != nil && *r.Close > 0 {
			closes = append(closes, *r.Close)
			lastDate = r.Date
		}
		if r.PE != nil && *r.PE > 0 {
			pes = append(pes, *r.PE)
			lastPE = *r.PE
		}
	}
	if len(closes) == 0 {
		out.Error = "无行情数据"
		return out
	}
	n := len(closes)
	last := closes[n-1]
	out.Date, out.Close = lastDate, last

	retOf := func(back int) *float64 {
		if n <= back {
			return nil
		}
		v := last/closes[n-1-back] - 1
		return &v
	}
	out.Ret20D = retOf(20)
	out.Ret60D = retOf(60)
	out.Ret250D = retOf(250)
	if n >= 200 {
		sum := 0.0
		for _, c := range closes[n-200:] {
			sum += c
		}
		ma := sum / 200
		if ma > 0 {
			v := last/ma - 1
			out.MA200Dist = &v
		}
	}
	if lastPE > 0 {
		pe := lastPE
		out.PE = &pe
		if bondY10 != nil {
			erp := 100.0/pe - *bondY10
			out.ERP = &erp
		}
		if len(pes) >= 60 {
			p10 := pctRank(pes, lastPE)
			out.PEPct10Y = &p10
			if p10 <= 25 {
				out.Tier = "cheap"
			} else if p10 >= 75 {
				out.Tier = "expensive"
			} else {
				out.Tier = "fair"
			}
		}
		if len(pes) >= 250 {
			win := pes
			if len(win) > 1250 {
				win = win[len(win)-1250:]
			}
			p5 := pctRank(win, lastPE)
			out.PEPct5Y = &p5
		}
	}
	return out
}

func pctRank(xs []float64, cur float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	le := 0
	for _, x := range xs {
		if x <= cur {
			le++
		}
	}
	return math.Round(float64(le)/float64(len(xs))*1000) / 10
}

func trSpread(px, tr []csIndexPerfRow, days int, years float64) *float64 {
	var pClose, tClose []float64
	for _, r := range px {
		if r.Close != nil && *r.Close > 0 {
			pClose = append(pClose, *r.Close)
		}
	}
	for _, r := range tr {
		if r.Close != nil && *r.Close > 0 {
			tClose = append(tClose, *r.Close)
		}
	}
	if len(pClose) <= days || len(tClose) <= days {
		return nil
	}
	pr := pClose[len(pClose)-1] / pClose[len(pClose)-1-days]
	trr := tClose[len(tClose)-1] / tClose[len(tClose)-1-days]
	if pr <= 0 || trr <= 0 {
		return nil
	}
	sp := math.Pow(trr, 1/years) - math.Pow(pr, 1/years)
	return &sp
}
