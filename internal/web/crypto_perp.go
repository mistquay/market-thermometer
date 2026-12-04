package web

import (
	"net/http"
	"slices"
	"strconv"

	"market-thermometer/internal/job"
)

// X2 永续只读 REST：资金费率与持仓量历史来自本地 DuckDB（同步任务写入），响应字段小驼峰。
// 永续 K 线复用 /api/crypto/klines?market=perp（默认仍为 spot）。

// cryptoPerpSymbol 校验永续品种：优先 crypto.perp.symbols；未配置永续时回退现货品种校验。
func (s *Server) cryptoPerpSymbol(w http.ResponseWriter, sym string) bool {
	if c := s.opt.Crypto; c != nil && slices.Contains(c.PerpSymbols(), sym) {
		return true
	}
	return s.cryptoSymbol(w, sym)
}

// cryptoPerpFunding GET /api/crypto/perp/{symbol}/funding?venue=&from=&to=
func (s *Server) cryptoPerpFunding(w http.ResponseWriter, r *http.Request) {
	sym := r.PathValue("symbol")
	if !s.cryptoPerpSymbol(w, sym) {
		return
	}
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	pts, err := s.store.FundingRates(r.Context(), q.Get("venue"), sym, from, to)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "funding": pts})
}

// cryptoPerpOI GET /api/crypto/perp/{symbol}/oi?venue=&period=&from=&to=
func (s *Server) cryptoPerpOI(w http.ResponseWriter, r *http.Request) {
	sym := r.PathValue("symbol")
	if !s.cryptoPerpSymbol(w, sym) {
		return
	}
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	pts, err := s.store.OpenInterests(r.Context(), q.Get("venue"), sym, q.Get("period"), from, to)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "oi": pts})
}

// cryptoPerpDerivatives GET /api/crypto/perp/{symbol}/derivatives?venue=okx|binance&days=7
// X4 合约指标聚合：资金费率（年化按实测结算间隔）、持仓量叠加永续收盘价、基差（不年化）、多空比与共振信号。
// 永续未启用、品种或 venue 未配置返回 400；没有数据返回空数组不报错。
func (s *Server) cryptoPerpDerivatives(w http.ResponseWriter, r *http.Request) {
	sym := r.PathValue("symbol")
	c := s.opt.Crypto
	if c == nil {
		writeErr(w, http.StatusBadRequest, "未配置加密行情")
		return
	}
	p := c.PerpConfig()
	if !p.Enabled {
		writeErr(w, http.StatusBadRequest, "crypto.perp 未启用")
		return
	}
	if !slices.Contains(p.Symbols, sym) {
		writeErr(w, http.StatusBadRequest, "永续品种未配置")
		return
	}
	q := r.URL.Query()
	venue := q.Get("venue")
	if venue != "okx" && venue != "binance" {
		writeErr(w, http.StatusBadRequest, "venue 须为 okx 或 binance")
		return
	}
	if !slices.Contains(p.Venues, venue) {
		writeErr(w, http.StatusBadRequest, "永续交易所未配置")
		return
	}
	days := 7
	if v := q.Get("days"); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil || d < 1 || d > 30 {
			writeErr(w, http.StatusBadRequest, "days 须在 1–30")
			return
		}
		days = d
	}
	d, err := job.LoadCryptoDerivatives(r.Context(), s.store, venue, sym, p.OIPeriod, days, s.now())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}
