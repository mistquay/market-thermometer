package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/plugin"
	"market-thermometer/internal/plugin/ext"
	"market-thermometer/internal/store"
)

// builtinCustomTemplates 提供开箱即用的可视化策略积木示例，用户可一键载入并自由修改保存。
var builtinCustomTemplates = []struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Spec        backtest.CustomSpec `json:"spec"`
}{
	{
		ID:          "phased-dip",
		Name:        "越跌越买 · 分批建仓（推荐）",
		Description: "大盘温度 ≤ 30° 或距 60 日高点回撤 ≥ 12% 时每次分批建仓 30%（间隔 5 日、再跌 4% 补仓），温度 ≥ 75° 分批止盈 50%",
		Spec: backtest.CustomSpec{
			Target:   backtest.CustomTarget{Kind: "index", Code: "000300", Name: "沪深300"},
			BuyLogic: "or",
			BuyRules: []backtest.CustomRule{
				{Type: "thermo", Op: "lte", Value: 30},
				{Type: "drawdown", Op: "lte", Param1: 60, Value: 12},
			},
			SellLogic: "or",
			SellRules: []backtest.CustomRule{
				{Type: "thermo", Op: "gte", Value: 75},
				{Type: "bias", Op: "gte", Param1: 20, Value: 10},
			},
			PositionPct:  1.0,
			BuyStepPct:   0.3,
			SellStepPct:  0.5,
			CooldownDays: 5,
			AddDropPct:   4,
			TrailingPct:  12,
			From:         "2014-01-01",
			Split:        "2021-01-01",
			CostBps:      5,
		},
	},
	{
		ID:          "turtle-breakout",
		Name:        "海龟突破 + 移动止盈",
		Description: "收盘突破 20 日新高顺势进场，跌破 10 日新低或从高点回落 10% 移动止盈离场",
		Spec: backtest.CustomSpec{
			Target:       backtest.CustomTarget{Kind: "index", Code: "000300", Name: "沪深300"},
			BuyLogic:     "and",
			BuyRules:     []backtest.CustomRule{{Type: "breakout", Op: "gt", Param1: 20}},
			SellLogic:    "or",
			SellRules:    []backtest.CustomRule{{Type: "breakout", Op: "lt", Param1: 10}},
			PositionPct:  1.0,
			BuyStepPct:   0.5,
			CooldownDays: 3,
			TrailingPct:  10,
			From:         "2014-01-01",
			Split:        "2021-01-01",
			CostBps:      5,
		},
	},
	{
		ID:          "dual-ma",
		Name:        "经典双均线趋势跟踪",
		Description: "MA20 上穿 MA60 顺势买入，MA20 下穿 MA60 离场，配合 10% 移动止盈保护利润",
		Spec: backtest.CustomSpec{
			Target:      backtest.CustomTarget{Kind: "index", Code: "000300", Name: "沪深300"},
			BuyLogic:    "and",
			BuyRules:    []backtest.CustomRule{{Type: "ma_cross", Op: "cross_up", Param1: 20, Param2: 60}},
			SellLogic:   "or",
			SellRules:   []backtest.CustomRule{{Type: "ma_cross", Op: "cross_down", Param1: 20, Param2: 60}},
			PositionPct: 1.0,
			TrailingPct: 10,
			From:        "2014-01-01",
			Split:       "2021-01-01",
			CostBps:     5,
		},
	},
	{
		ID:          "rsi-dip",
		Name:        "RSI 超跌反弹波段",
		Description: "14 日 RSI 跌破 30 恐慌区买入，回升至 70 以上或触发 8% 止损离场",
		Spec: backtest.CustomSpec{
			Target:      backtest.CustomTarget{Kind: "index", Code: "000300", Name: "沪深300"},
			BuyLogic:    "and",
			BuyRules:    []backtest.CustomRule{{Type: "rsi", Op: "lt", Param1: 14, Value: 30}},
			SellLogic:   "or",
			SellRules:   []backtest.CustomRule{{Type: "rsi", Op: "gt", Param1: 14, Value: 70}},
			PositionPct: 1.0,
			StopLossPct: 8,
			From:        "2014-01-01",
			Split:       "2021-01-01",
			CostBps:     5,
		},
	},
	{
		ID:          "thermo-val",
		Name:        "大盘温度 + 估值双击择时",
		Description: "大盘温度 ≤ 25° 且估值分位 ≤ 35° 双低共振建仓，温度 ≥ 75° 或估值 ≥ 75° 止盈（可套用到任意宽基 ETF / 个股）",
		Spec: backtest.CustomSpec{
			Target:   backtest.CustomTarget{Kind: "index", Code: "000300", Name: "沪深300"},
			BuyLogic: "and",
			BuyRules: []backtest.CustomRule{
				{Type: "thermo", Op: "lte", Value: 25},
				{Type: "valuation", Op: "lte", Value: 35},
			},
			SellLogic: "or",
			SellRules: []backtest.CustomRule{
				{Type: "thermo", Op: "gte", Value: 75},
				{Type: "valuation", Op: "gte", Value: 75},
			},
			PositionPct: 1.0,
			From:        "2014-01-01",
			Split:       "2021-01-01",
			CostBps:     5,
		},
	},
	{
		ID:          "macd-boll",
		Name:        "MACD 金叉 + 站上 60 日均线",
		Description: "趋势过滤（站上 MA60）叠加 MACD 金叉共振进场，MACD 死叉或固定止损 7% 退出",
		Spec: backtest.CustomSpec{
			Target:   backtest.CustomTarget{Kind: "index", Code: "000300", Name: "沪深300"},
			BuyLogic: "and",
			BuyRules: []backtest.CustomRule{
				{Type: "price_ma", Op: "gt", Param1: 60},
				{Type: "macd", Op: "cross_up"},
			},
			SellLogic:   "or",
			SellRules:   []backtest.CustomRule{{Type: "macd", Op: "cross_down"}},
			PositionPct: 1.0,
			StopLossPct: 7,
			From:        "2014-01-01",
			Split:       "2021-01-01",
			CostBps:     5,
		},
	},
}

func (s *Server) listCustomStrategies(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListCustomStrategies(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	plugs := []map[string]string{}
	for _, m := range plugin.All() {
		if m.Kind == plugin.KindStrategy && !m.Builtin {
			if p := ext.Get(m.ID()); p != nil && !p.Status().Disabled {
				plugs = append(plugs, map[string]string{"name": m.Name, "label": m.Label})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"templates": builtinCustomTemplates,
		"plugins":   plugs,
		"indices":   ds.StrategyIndices(),
	})
}

func (s *Server) saveCustomStrategy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          int64               `json:"id"`
		Name        string              `json:"name"`
		Description string              `json:"description"`
		Spec        backtest.CustomSpec `json:"spec"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if pid := r.PathValue("id"); pid != "" {
		id, err := strconv.ParseInt(pid, 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, http.StatusBadRequest, "无效的策略 ID")
			return
		}
		req.ID = id
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 40 {
		writeErr(w, http.StatusBadRequest, "策略名称须为 1–40 个字符")
		return
	}
	if err := backtest.ValidateCustomSpec(&req.Spec); err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	id, err := s.store.SaveCustomStrategy(r.Context(), store.CustomStrategyItem{
		ID:          req.ID,
		Name:        req.Name,
		Description: strings.TrimSpace(req.Description),
		Spec:        req.Spec,
	}, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "策略不存在")
		return
	}
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r.Context(), "custom_strategy.save", strconv.FormatInt(id, 10), map[string]any{"name": req.Name})
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) deleteCustomStrategy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的策略 ID")
		return
	}
	if err := s.store.DeleteCustomStrategy(r.Context(), id); errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "策略不存在")
		return
	} else if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r.Context(), "custom_strategy.delete", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) setCustomStrategyWatch(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的策略 ID")
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "请指定监控状态")
		return
	}
	if *req.Enabled {
		items, err := s.store.ListCustomStrategies(r.Context())
		if err != nil {
			writeInternal(w, http.StatusInternalServerError, err)
			return
		}
		for _, item := range items {
			if item.ID == id && item.Spec.Rotation == nil && item.Spec.Target.IsCrypto() {
				writeInternal(w, http.StatusBadRequest, job.ErrCryptoNoWatch)
				return
			}
		}
	}
	if err := s.store.SetCustomStrategyWatch(r.Context(), id, *req.Enabled); errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "策略不存在")
		return
	} else if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r.Context(), "custom_strategy.watch", strconv.FormatInt(id, 10), map[string]any{"enabled": *req.Enabled})
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": *req.Enabled})
}

func (s *Server) runCustomBacktest(w http.ResponseWriter, r *http.Request) {
	var spec backtest.CustomSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := backtest.ValidateCustomSpec(&spec); err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	if spec.Rotation != nil {
		s.writeRotationBacktest(w, r, *spec.Rotation)
		return
	}
	start := time.Now()

	res, err := s.runner.RunCustomBacktest(r.Context(), spec, true)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	sufficiency := seriesSufficiency(res.Days, "标的")
	writeJSON(w, http.StatusOK, map[string]any{
		"result":     res,
		"elapsedMs":  time.Since(start).Milliseconds(),
		"sufficient": sufficiency.Sufficient,
		"reason":     sufficiency.Reason,
	})
}

func (s *Server) runRotationBacktest(w http.ResponseWriter, r *http.Request) {
	var spec backtest.RotationSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "轮动策略参数无效")
		return
	}
	s.writeRotationBacktest(w, r, spec)
}

func (s *Server) scanCustomBacktest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Spec backtest.CustomSpec `json:"spec"`
		Axes []backtest.ScanAxis `json:"axes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "参数扫描请求无效")
		return
	}
	res, err := s.runner.ScanCustomBacktest(r.Context(), req.Spec, req.Axes)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) runStrategyDiagnostics(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Spec   backtest.CustomSpec        `json:"spec"`
		Config backtest.DiagnosticsConfig `json:"config"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "策略诊断请求无效")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	res, err := s.runner.RunStrategyDiagnostics(ctx, req.Spec, req.Config)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) writeRotationBacktest(w http.ResponseWriter, r *http.Request, spec backtest.RotationSpec) {
	res, err := s.runner.RunRotationBacktest(r.Context(), spec, true)
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	// 嵌入式字段让 sufficient / reason 与结果字段平铺在同一层，前端结构不变。
	writeJSON(w, http.StatusOK, struct {
		backtest.RotationResult
		store.Sufficiency
	}{res, seriesSufficiency(len(res.Dates), "轮动池")})
}
