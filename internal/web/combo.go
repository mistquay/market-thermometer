package web

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/job"
	"market-thermometer/internal/store"
)

func (s *Server) runComboBacktest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Members   []job.ComboSelection `json:"members"`
		Weights   []float64            `json:"weights"`
		Rebalance string               `json:"rebalance"`
		Period    backtest.ComboPeriod `json:"period"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "母组合回测请求无效")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	result, err := s.runner.RunComboBacktest(ctx, req.Members, req.Weights, req.Rebalance, req.Period)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		backtest.ComboResult
		store.Sufficiency
	}{result, seriesSufficiency(len(result.Dates), "母组合")})
}
