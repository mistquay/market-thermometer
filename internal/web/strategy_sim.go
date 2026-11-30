package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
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
	if req.Confirm != "" {
		s.simOrderMu.Lock()
		defer s.simOrderMu.Unlock()
	}
	now := s.now()
	plan, date, err := s.runner.PlanFromStrategy(ctx, id, *req.Spec, now)
	if s.simErr(w, err) {
		return
	}
	token := simStrategyToken(id, date, plan)
	if req.Confirm == "" {
		writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "date": date, "confirm": token})
		return
	}
	if token != req.Confirm {
		writeErr(w, http.StatusConflict, "策略目标或模拟账户状态已变化，请重新预览")
		return
	}
	ids, err := job.PlaceSimOrders(ctx, s.store, s.hub, market.CN, id, plan.Orders, "strategy", now)
	if s.simErr(w, err) {
		return
	}
	s.audit(ctx, "sim.order", strconv.FormatInt(id, 10), map[string]any{"source": "strategy", "count": len(ids), "strategyId": req.StrategyID, "signalDate": date})
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids})
}

func simStrategyToken(id int64, date string, plan *job.RebalancePlan) string {
	encoded, _ := json.Marshal(plan)
	data := []byte(strconv.FormatInt(id, 10) + "/" + date + "/")
	digest := sha256.Sum256(append(data, encoded...))
	return hex.EncodeToString(digest[:])
}
