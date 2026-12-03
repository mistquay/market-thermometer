package web

import (
	"net/http"
	"slices"
	"strconv"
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
