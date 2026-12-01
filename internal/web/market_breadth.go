package web

import (
	"context"
	"net/http"
	"sync"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

type marketBreadthCache struct {
	mu     sync.Mutex
	cutoff string
	result store.MarketBreadth
}

func (s *Server) invalidateMarketBreadth() {
	s.marketBreadth.mu.Lock()
	defer s.marketBreadth.mu.Unlock()
	s.marketBreadth.cutoff = ""
}

func (s *Server) marketBreadthDetail(w http.ResponseWriter, r *http.Request) {
	result, err := s.loadMarketBreadth(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "本地市场广度计算失败")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) loadMarketBreadth(ctx context.Context) (store.MarketBreadth, error) {
	cutoff := ds.LatestFinalDate(s.now())
	cache := &s.marketBreadth
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.cutoff == cutoff {
		return cache.result, nil
	}
	result, err := s.store.MarketBreadthDetail(ctx, cutoff)
	if err != nil {
		return store.MarketBreadth{}, err
	}
	cache.cutoff, cache.result = cutoff, result
	return result, nil
}
