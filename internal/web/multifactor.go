package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/store"
)

// 多因子截面回测（P9-C4）：回测、方案保存与模拟盘调仓提案（预览 → 确认，强制经过 sim.Checkers 与熔断）。

func (s *Server) multiFactorBacktest(w http.ResponseWriter, r *http.Request) {
	var spec backtest.MultiFactorSpec
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "多因子回测参数格式无效")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 170*time.Second)
	defer cancel()
	began := time.Now()
	result, err := s.runner.RunMultiFactorBacktest(ctx, spec)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			writeErr(w, http.StatusGatewayTimeout, "回测超时：请缩短区间或降低调仓频率")
			return
		}
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	sufficiency := multiFactorSufficiency(result)
	writeJSON(w, http.StatusOK, map[string]any{"result": result, "elapsedMs": time.Since(began).Milliseconds(),
		"sufficient": sufficiency.Sufficient, "reason": sufficiency.Reason})
}

func (s *Server) multiFactorStrategies(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.MultiFactorStrategies(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) saveMultiFactorStrategy(w http.ResponseWriter, r *http.Request) {
	var req store.MultiFactorStrategy
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "方案格式无效")
		return
	}
	if err := req.Spec.Validate(); err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.store.SaveMultiFactorStrategy(r.Context(), req, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "方案不存在")
		return
	}
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r.Context(), "multifactor.save", strconv.FormatInt(saved.ID, 10), map[string]any{"name": saved.Name})
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteMultiFactorStrategy(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "方案不存在")
		return
	}
	if err := s.store.DeleteMultiFactorStrategy(r.Context(), id); errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "方案不存在")
		return
	} else if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r.Context(), "multifactor.delete", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// simFromMultiFactor 用已保存的多因子方案生成当期目标持仓调仓提案；带 confirm 时核对后下单。
func (s *Server) simFromMultiFactor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "账户不存在")
		return
	}
	var req struct {
		StrategyID int64  `json:"strategyId"`
		Confirm    string `json:"confirm"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.StrategyID <= 0 {
		writeErr(w, http.StatusBadRequest, "请选择一个已保存的多因子方案")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 170*time.Second)
	defer cancel()
	item, err := s.store.MultiFactorStrategy(ctx, req.StrategyID)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "多因子方案不存在")
		return
	} else if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	now := s.now()
	if req.Confirm == "" {
		p, err := s.runner.PlanMultiFactor(ctx, id, item.Spec, now)
		if s.simErr(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plan": p.Plan, "date": p.Date, "picks": p.Picks, "universe": p.Universe,
			"confirm": p.Plan.Confirmation(id, p.Date), "names": pickNames(p.Picks)})
		return
	}
	ids, date, err := s.runner.ConfirmMultiFactor(ctx, id, item.Spec, req.Confirm, now)
	if s.simErr(w, err) {
		return
	}
	s.audit(ctx, "sim.order", strconv.FormatInt(id, 10), map[string]any{"source": "multifactor", "count": len(ids), "multifactorId": req.StrategyID, "signalDate": date})
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids, "date": date})
}

func pickNames(picks []backtest.MFPick) map[string]string {
	out := make(map[string]string, len(picks))
	for _, p := range picks {
		out[p.Code] = p.Name
	}
	return out
}
