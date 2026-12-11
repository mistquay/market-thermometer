package web

import (
	"net/http"
	"strconv"
	"strings"
)

// v4 P6：云图浮窗的迷你日 K（方案 7.1）。
// 复用 /api/securities/stock/{code}/series 的取数与 OHLC 修正，但只读本地库（local=1：悬停时不联网补数），
// 只返回最近 n 根（默认 150，前 30 根用来让 MA30 热身，图上画 120 根），体积从整段历史的几百 KB 降到十几 KB。

const (
	cloudKlineDefault = 150
	cloudKlineMin     = 30
	cloudKlineMax     = 250
)

type cloudKlineSeries struct {
	Name         string     `json:"name"`
	Dates        []string   `json:"dates"`
	Close        []float64  `json:"close"`
	Open         []*float64 `json:"open"`
	High         []*float64 `json:"high"`
	Low          []*float64 `json:"low"`
	Volume       []*float64 `json:"volume"`
	NeedsRefresh bool       `json:"needsRefresh"`
}

// tailOf 取切片最后 n 个；切片比 dates 短（没有扩展数据）时返回 nil，前端按“只有收盘价”画。
func tailOf[T any](items []T, total, n int) []T {
	if len(items) != total {
		return nil
	}
	return items[total-n:]
}

// marketCloudKline GET /api/market/cloud/kline?code=600519&n=150
func (s *Server) marketCloudKline(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	code := strings.TrimSpace(q.Get("code"))
	if !reFundCode.MatchString(code) {
		writeErr(w, http.StatusBadRequest, "证券代码应为 6 位数字")
		return
	}
	n := cloudKlineDefault
	if v := strings.TrimSpace(q.Get("n")); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "n 应为 30–250 的整数")
			return
		}
		n = min(max(parsed, cloudKlineMin), cloudKlineMax)
	}
	var full cloudKlineSeries
	if err := s.innerGET(r.Context(), s.securitySeries, "/api/securities/stock/"+code+"/series?local=1", map[string]string{"kind": "stock", "code": code}, &full); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	total := len(full.Dates)
	if len(full.Close) != total {
		total = min(total, len(full.Close))
		full.Dates, full.Close = full.Dates[:total], full.Close[:total]
	}
	if full.Dates == nil || full.Close == nil {
		full.Dates, full.Close = []string{}, []float64{}
	}
	n = min(n, total)
	out := map[string]any{
		"code": code, "name": full.Name, "needsRefresh": full.NeedsRefresh, "source": "本地日线库（不复权）",
		"dates": full.Dates[total-n:], "close": full.Close[total-n:],
	}
	// 没有扩展数据（或长度对不齐）时不给这几列：writeJSON 会把 nil 切片写成 []，前端会误以为有开高低。
	for key, col := range map[string][]*float64{"open": full.Open, "high": full.High, "low": full.Low, "volume": full.Volume} {
		if t := tailOf(col, total, n); t != nil && total > 0 {
			out[key] = t
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=60")
	writeJSON(w, http.StatusOK, out)
}
