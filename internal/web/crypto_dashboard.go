package web

import (
	"net/http"
	"slices"
	"time"

	"market-thermometer/internal/job"
)

type cryptoTickerPoint struct {
	Time  int64   `json:"t"`
	Price float64 `json:"price"`
}

type cryptoTickerSnapshot struct {
	Symbol string              `json:"symbol"`
	Points []cryptoTickerPoint `json:"points"`
	Tick   *job.CryptoTick     `json:"tick"`
}

func (s *Server) cryptoTickers(w http.ResponseWriter, r *http.Request) {
	symbols := s.opt.Crypto.Symbols()
	items := make([]cryptoTickerSnapshot, 0, len(symbols))
	now := s.now()
	hour := time.Hour.Milliseconds()
	for _, symbol := range symbols {
		bars, err := s.store.KlinesBefore(r.Context(), symbol, "1h", now.UnixMilli()-hour+1, 26)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "本地行情读取失败")
			return
		}
		item := cryptoTickerSnapshot{Symbol: symbol, Points: []cryptoTickerPoint{}}
		if len(bars) > 0 {
			last := bars[len(bars)-1]
			item.Tick = &job.CryptoTick{Symbol: symbol, Price: last.Close, Source: "本地", Time: time.UnixMilli(last.T + hour)}
			cutoff := last.T - 24*hour
			for _, bar := range bars {
				if bar.Close <= 0 {
					continue
				}
				if bar.T == cutoff {
					item.Tick.Pct24h = new(100 * (last.Close/bar.Close - 1))
				}
				if bar.T+hour >= now.UnixMilli()-24*hour {
					item.Points = append(item.Points, cryptoTickerPoint{Time: bar.T + hour, Price: bar.Close})
				}
			}
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) cryptoResonance(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if !s.cryptoSymbol(w, symbol) {
		return
	}
	resonance, err := job.LoadCryptoResonance(r.Context(), s.store, symbol, s.now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "本地周期指标计算失败")
		return
	}
	// X4：永续启用且该品种已配置时附合约共振信号（derivatives），否则为 null；不改动旧字段。
	if c := s.opt.Crypto; c != nil {
		p := c.PerpConfig()
		if p.Enabled && slices.Contains(p.Symbols, symbol) {
			if signals, serr := job.LoadCryptoDerivativesSignals(r.Context(), s.store, p.Venues, symbol, p.OIPeriod, 7, s.now()); serr == nil {
				resonance.Derivatives = &job.CryptoDerivativesSummary{Signals: signals}
			}
		}
	}
	writeJSON(w, http.StatusOK, resonance)
}
