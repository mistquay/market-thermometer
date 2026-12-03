package web

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	ds "market-thermometer/internal/datasource"
)

// ---- 加密货币：本地 K 线、实时价、手动同步 ----

func (s *Server) cryptoState(w http.ResponseWriter, r *http.Request) {
	c := s.opt.Crypto
	if !c.Configured() {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false})
		return
	}
	cov, err := s.store.KlineCoverages(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": true, "symbols": c.Symbols(), "intervals": c.Intervals(),
		"status": c.Status(), "coverage": cov})
}

// cryptoSymbol 校验品种必须是配置里的。
func (s *Server) cryptoSymbol(w http.ResponseWriter, sym string) bool {
	if !s.opt.Crypto.Configured() {
		writeErr(w, http.StatusBadRequest, "未配置加密行情")
		return false
	}
	if !slices.Contains(s.opt.Crypto.Symbols(), sym) {
		writeErr(w, http.StatusBadRequest, "未配置的品种")
		return false
	}
	return true
}

// cryptoMinTsMs 是加密货币按需回溯的最早下限（2017-01-01 UTC），防止无限向过去空翻。
const cryptoMinTsMs int64 = 1483228800000

// cryptoKlines 返回 to（UTC 毫秒，不含；0 为最新）之前最多 limit 根，more 表示更早还有。
// - to == 0：若本地无数据或最新 K 线滞后超过 1 个周期，实时从交易所补齐最新 K 线并入库 DuckDB；
// - to > 0：优先读本地 DuckDB；本地见底时自动从交易所继续向前拉取更早历史并缓存入库，支持无限左拖加载。
func (s *Server) cryptoKlines(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sym, iv := q.Get("symbol"), q.Get("interval")
	market := q.Get("market")
	if market == "" {
		market = "spot"
	}
	if market != "spot" && market != "perp" {
		writeErr(w, http.StatusBadRequest, "market 须为 spot 或 perp")
		return
	}
	if market == "perp" {
		if !s.cryptoPerpSymbol(w, sym) {
			return
		}
	} else if !s.cryptoSymbol(w, sym) {
		return
	}
	klinesBefore := func(to int64, limit int) ([]ds.Kline, string, error) {
		return s.store.KlinesBeforeMarketWithSource(r.Context(), market, sym, iv, to, limit)
	}
	fetchRange := func(ctx context.Context, from, to int64) (int, string, error) {
		if market == "perp" {
			return s.opt.Crypto.FetchPerpRange(ctx, sym, iv, from, to)
		}
		return s.opt.Crypto.FetchRange(ctx, sym, iv, from, to)
	}
	ivDur, ok := ds.KlineIntervals[iv]
	if !ok {
		writeErr(w, http.StatusBadRequest, "不支持的周期")
		return
	}
	ivMs := ivDur.Milliseconds()
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 5000 {
		limit = 600
	}

	if to == 0 {
		// 首次加载或实时尾根同步：只要已过上一根收盘边界超过 2 秒，立即向交易所拉取最新已收盘 K 线并落盘
		nowMs := s.now().UnixMilli()
		last, _ := s.store.KlineLastMarket(r.Context(), market, sym, iv)
		if last == 0 || nowMs-last >= 2*ivMs || (q.Get("live") == "1" && nowMs-last >= ivMs+1500) {
			fetchFrom := nowMs - int64(min(limit, 500))*ivMs
			if last > 0 {
				fetchFrom = last - 2*ivMs
			}
			fctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			_, _, _ = fetchRange(fctx, fetchFrom, nowMs)
			cancel()
		}
		ks, source, err := s.store.KlinesBeforeWithSource(r.Context(), sym, iv, 0, limit+1)
		ks, source, err := klinesBefore(0, limit+1)
		if err != nil {
			writeInternal(w, http.StatusInternalServerError, err)
			return
		}
		more := len(ks) > limit
		if more {
			ks = ks[1:]
		} else if len(ks) > 0 && ks[0].T > cryptoMinTsMs {
			// 即使本地库存不足 limit 根，交易所仍可能有更早历史，允许前端继续左拖按需拉取
			more = true
		}
		writeJSON(w, http.StatusOK, map[string]any{"klines": ks, "more": more, "source": source})
		return
	}

	ks, source, err := klinesBefore(to, limit+1)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	if len(ks) > limit {
		writeJSON(w, http.StatusOK, map[string]any{"klines": ks[1:], "more": true, "source": source})
		return
	}

	// 本地 DuckDB 已触底：实时向交易所拉取更早一批（最多 500 根）并落盘缓存
	fetchTo := to
	if len(ks) > 0 {
		fetchTo = ks[0].T
	}
	more := false
	if fetchTo > cryptoMinTsMs {
		chunkBars := int64(min(limit, 500))
		fetchFrom := max(cryptoMinTsMs, fetchTo-chunkBars*ivMs)
		fctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		n, _, _ := fetchRange(fctx, fetchFrom, fetchTo)
		cancel()
		if n > 0 {
			if refreshed, refreshedSource, rerr := klinesBefore(to, limit+1); rerr == nil {
				ks, source = refreshed, refreshedSource
			}
			if len(ks) > limit {
				ks = ks[1:]
				more = true
			} else if len(ks) > 0 && ks[0].T > cryptoMinTsMs {
				more = true
			}
		} else if fetchTo > cryptoMinTsMs {
			// 上游无数据或偶发超时/限流时，保留“可能还有更早数据”，下次请求继续重试。
			more = fetchTo > cryptoMinTsMs
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"klines": ks, "more": more, "source": source})
}

func (s *Server) cryptoPrice(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if !s.cryptoSymbol(w, sym) {
		return
	}
	p, src, err := s.opt.Crypto.Price(r.Context(), sym)
	if err != nil {
		writeInternal(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "price": p, "source": src, "time": s.now()})
}

func (s *Server) startCryptoSync(w http.ResponseWriter, r *http.Request) {
	c := s.opt.Crypto
	if !c.Configured() {
		writeErr(w, http.StatusBadRequest, "未配置加密行情")
		return
	}
	if c.Status().Running {
		writeErr(w, http.StatusConflict, "加密行情同步正在进行")
		return
	}
	go c.SyncOnce(context.Background()) // 与请求无关，不能用 r.Context()
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}
