package web

import (
	"net/http"
	"slices"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// fundamentalRow 是看盘页“财务”页签的一期财报（百分数口径：12.3 表示 12.3%）。
type fundamentalRow struct {
	ReportDate  string   `json:"reportDate"`
	Published   string   `json:"published"`
	ROE         *float64 `json:"roe"`
	ProfitYoY   *float64 `json:"profitYoY"`
	RevenueYoY  *float64 `json:"revenueYoY"`
	DivYieldTTM *float64 `json:"divYieldTtm"`
	DebtRatio   *float64 `json:"debtRatio"`
}

type dividendRow struct {
	ExDate       string  `json:"exDate"`
	CashPerShare float64 `json:"cashPerShare"`
}

// 财务页签只看最近 8 期财报、最近 6 次分红。
const (
	fundamentalRowsMax = 8
	dividendRowsMax    = 6
)

// securityFundamentals：GET /api/securities/stock/{code}/fundamentals 个股最近几期财报与现金分红（V10 看盘页“财务”页签）。
// 只读本地库（东财财报同步写入，见 docs/valuation.md）；没有数据时返回空数组与说明，由页面给出“怎么补”。
func (s *Server) securityFundamentals(w http.ResponseWriter, r *http.Request) {
	kind, code := r.PathValue("kind"), r.PathValue("code")
	if kind != store.SecStock || !reFundCode.MatchString(code) {
		writeErr(w, http.StatusBadRequest, "只有 A 股个股有财报数据（6 位代码）")
		return
	}
	fins, err := s.store.FundamentalsForStock(r.Context(), code)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	divs, err := s.store.CashDividendsForStock(r.Context(), code)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "reports": latestFundamentals(fins), "dividends": latestDividends(divs)})
}

// latestFundamentals 按报告期从新到旧取最近几期（同一报告期以后披露的为准）。
func latestFundamentals(items []ds.Fundamental) []fundamentalRow {
	byPeriod := make(map[string]ds.Fundamental, len(items))
	for _, it := range items {
		if prev, ok := byPeriod[it.ReportDate]; !ok || it.Published >= prev.Published {
			byPeriod[it.ReportDate] = it
		}
	}
	periods := make([]string, 0, len(byPeriod))
	for p := range byPeriod {
		periods = append(periods, p)
	}
	slices.Sort(periods)
	slices.Reverse(periods)
	out := make([]fundamentalRow, 0, min(len(periods), fundamentalRowsMax))
	for _, p := range periods[:min(len(periods), fundamentalRowsMax)] {
		it := byPeriod[p]
		out = append(out, fundamentalRow{ReportDate: it.ReportDate, Published: it.Published, ROE: it.ROE, ProfitYoY: it.ProfitYoY,
			RevenueYoY: it.RevenueYoY, DivYieldTTM: it.DivYieldTTM, DebtRatio: it.DebtRatio})
	}
	return out
}

// latestDividends 按除权日从新到旧取最近几次。
func latestDividends(items []ds.CashDividend) []dividendRow {
	out := make([]dividendRow, 0, min(len(items), dividendRowsMax))
	for i := len(items) - 1; i >= 0 && len(out) < dividendRowsMax; i-- {
		out = append(out, dividendRow{ExDate: items[i].ExDate, CashPerShare: items[i].CashPerShare})
	}
	return out
}
