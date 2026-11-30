package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/portfolio"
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
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"templates": builtinCustomTemplates,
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
		writeErr(w, http.StatusBadRequest, err.Error())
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
		writeErr(w, http.StatusInternalServerError, err.Error())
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
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r.Context(), "custom_strategy.delete", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) runCustomBacktest(w http.ResponseWriter, r *http.Request) {
	var spec backtest.CustomSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := backtest.ValidateCustomSpec(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if spec.Rotation != nil {
		s.writeRotationBacktest(w, r, *spec.Rotation)
		return
	}
	start := time.Now()

	// 加载生效参数的大盘温度/估值序列（供 index 目标或个股叠加大盘择时使用）
	thermoByDate := map[string][2]float64{}
	p, err := s.store.ActiveParams(r.Context(), s.now())
	if err == nil {
		if days, derr := s.store.Scores(r.Context(), market.CN.ID, p.Version(), "", ""); derr == nil {
			for _, d := range days {
				thermoByDate[d.Date] = [2]float64{d.TS, d.V}
			}
		}
	}

	var pts []backtest.CustomSeriesPoint
	kind := spec.Target.Kind
	if kind == "" || kind == "index" {
		spec.Target.Kind = "index"
		if spec.Target.Code == "" {
			spec.Target.Code = "000300"
		}
		if spec.Target.Name == "" {
			spec.Target.Name = "沪深300"
		}
		days, _, err := job.LoadDays(r.Context(), s.store, s.hub, market.CN, p)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		peMap := map[string]float64{}
		if pes, perr := s.store.Series(r.Context(), datasource.CNHS300PE, "csindex", "", ""); perr == nil {
			for _, pt := range pes {
				peMap[pt.Date] = pt.Value
			}
		}
		pts = make([]backtest.CustomSeriesPoint, 0, len(days))
		for _, d := range days {
			pe := math.NaN()
			if v, ok := peMap[d.Date]; ok {
				pe = v
			}
			pts = append(pts, backtest.CustomSeriesPoint{
				Date:     d.Date,
				Close:    d.Close,
				ThermoTS: d.TS,
				ThermoV:  d.V,
				PE:       pe,
				PB:       math.NaN(),
			})
		}
	} else if kind == store.SecStock || kind == store.SecFund {
		code := strings.TrimSpace(spec.Target.Code)
		if !reFundCode.MatchString(code) {
			writeErr(w, http.StatusBadRequest, "请输入 6 位股票或场内基金代码")
			return
		}
		bars, err := s.store.StockBars(r.Context(), code, "")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		// 若本地尚无该标的日线，按需实时拉取
		if len(bars) == 0 && s.runner != nil && s.runner.HasStockSource() {
			fctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			_, _ = s.runner.FetchStockRange(fctx, code, kind, "2010-01-01", "")
			cancel()
			bars, _ = s.store.StockBars(r.Context(), code, "")
		}
		if len(bars) == 0 {
			writeErr(w, http.StatusBadRequest, "未找到该标的的历史日线数据")
			return
		}
		if spec.Target.Name == "" {
			if names, nerr := s.store.SecurityNames(r.Context(), []store.Security{{Kind: kind, Code: code}}); nerr == nil {
				spec.Target.Name = names[kind+":"+code]
			}
		}
		dates, closes, mults := make([]string, len(bars)), make([]float64, len(bars)), make([]float64, len(bars))
		for i, b := range bars {
			dates[i], closes[i], mults[i] = b.Date, b.Close, b.Mult
		}
		hfq := portfolio.HFQ(dates, closes, mults)
		extMap := map[string]datasource.StockExt{}
		if exts, eerr := s.store.StockExt(r.Context(), code); eerr == nil {
			for _, e := range exts {
				extMap[e.Date] = e
			}
		}
		pts = make([]backtest.CustomSeriesPoint, 0, len(bars))
		for _, b := range bars {
			tsVal, vVal := math.NaN(), math.NaN()
			if tv, ok := thermoByDate[b.Date]; ok {
				tsVal, vVal = tv[0], tv[1]
			}
			pe, pb := math.NaN(), math.NaN()
			hi, lo, vol := hfq[b.Date], hfq[b.Date], 0.0
			if e, ok := extMap[b.Date]; ok {
				if e.PETTM != nil && *e.PETTM > 0 {
					pe = *e.PETTM
				}
				if e.PB != nil && *e.PB > 0 {
					pb = *e.PB
				}
				hi, lo = adjustedStockRange(e, b.Close, hfq[b.Date])
				vol = e.Volume
			}
			pts = append(pts, backtest.CustomSeriesPoint{
				Date:     b.Date,
				Close:    hfq[b.Date],
				High:     hi,
				Low:      lo,
				Volume:   vol,
				ThermoTS: tsVal,
				ThermoV:  vVal,
				PE:       pe,
				PB:       pb,
			})
		}
	} else {
		writeErr(w, http.StatusBadRequest, "不支持的标的类型："+kind)
		return
	}

	res := backtest.RunCustom(pts, spec)
	writeJSON(w, http.StatusOK, map[string]any{
		"result":    res,
		"elapsedMs": time.Since(start).Milliseconds(),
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

func (s *Server) writeRotationBacktest(w http.ResponseWriter, r *http.Request, spec backtest.RotationSpec) {
	res, err := s.runner.RunRotationBacktest(r.Context(), spec, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func adjustedStockRange(ext datasource.StockExt, close, adjustedClose float64) (float64, float64) {
	if close <= 0 {
		return adjustedClose, adjustedClose
	}
	open, low := ext.Open, ext.Low
	if open <= 0 || math.IsNaN(open) {
		open = close
	}
	if low <= 0 || math.IsNaN(low) {
		low = min(open, close)
	}
	high := ext.High
	if math.IsNaN(high) {
		high = 0
	}
	scale := adjustedClose / close
	return max(high, open, close) * scale, min(low, open, close) * scale
}
