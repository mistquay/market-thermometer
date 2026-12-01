package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"market-thermometer/internal/backtest"
)

func (s *Server) simFromStrategy(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "账户不存在")
		return
	}
	var req struct {
		StrategyID int64                `json:"strategyId"`
		Spec       *backtest.CustomSpec `json:"spec"`
		Confirm    string               `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.StrategyID > 0) == (req.Spec != nil) {
		writeErr(w, http.StatusBadRequest, "请选择一个已保存策略或回测策略")
		return
	}
	ctx := r.Context()
	if req.StrategyID > 0 {
		items, err := s.store.ListCustomStrategies(ctx)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, item := range items {
			if item.ID == req.StrategyID {
				req.Spec = &item.Spec
				break
			}
		}
		if req.Spec == nil {
			writeErr(w, http.StatusNotFound, "策略不存在")
			return
		}
	}
	now := s.now()
	if req.Confirm == "" {
		plan, date, err := s.runner.PlanFromStrategy(ctx, id, *req.Spec, now)
		if s.simErr(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "date": date, "confirm": plan.Confirmation(id, date)})
		return
	}
	ids, date, err := s.runner.ConfirmStrategyRebalance(ctx, id, *req.Spec, req.Confirm, now)
	if s.simErr(w, err) {
		return
	}
	s.audit(ctx, "sim.order", strconv.FormatInt(id, 10), map[string]any{"source": "strategy", "count": len(ids), "strategyId": req.StrategyID, "signalDate": date})
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids})
}
