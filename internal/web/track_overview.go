package web

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"

	"market-thermometer/internal/backtest"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
	"market-thermometer/internal/screen"
	"market-thermometer/internal/store"
)

// V14 信号战绩总览：“策略与战绩”页第一屏，每类信号一行（样本数、命中率、平均超额、最大回撤），
// 回测与上线分开给，并按“值得信 / 待观察 / 不建议参考”分档。
//
// 分档口径（trackTier）：
//   - 不建议参考：任何一份充足的证据跑输——回测超额 < 0，或上线样本 ≥ TrackMinSamples 且平均超额（无超额时用平均收益）< 0；
//   - 值得信：上线样本充足且跑赢，回测（如有）也跑赢；
//   - 待观察：其余情况（回测跑赢但上线样本不足、两边都没有足够样本）。
// 只有回测、没有上线样本的信号不会被评为“值得信”：回测是过去，上线战绩才说明它现在还管用。

const (
	tierTrust = "trust"
	tierWatch = "watch"
	tierAvoid = "avoid"
)

// trackOverviewStats 是一边（回测或上线）的四项统计。nil 表示这一项不适用或算不出，Note 用白话说明。
type trackOverviewStats struct {
	Samples   int      `json:"samples"`
	SampleOf  string   `json:"sampleOf"` // 样本的单位：“次信号”“个交易日”“次调仓”
	HitRate   *float64 `json:"hitRate"`
	Excess    *float64 `json:"excess"`
	ExcessOf  string   `json:"excessOf"` // 超额的口径：“年化，对只看估值”“20 日，对任意一天买入”
	MaxDD     *float64 `json:"maxDD"`
	MaxDDOf   string   `json:"maxDDOf"` // 回撤的口径：“策略净值”“信号后 60 日最大不利波动（中位数）”
	From      string   `json:"from,omitempty"`
	To        string   `json:"to,omitempty"`
	Note      string   `json:"note,omitempty"`
	Available bool     `json:"available"`
}

type trackOverviewRow struct {
	Kind       string             `json:"kind"`
	Subject    string             `json:"subject"`
	Label      string             `json:"label"`
	Desc       string             `json:"desc"`
	Group      string             `json:"group"` // market | screener | event
	Backtest   trackOverviewStats `json:"backtest"`
	Live       trackOverviewStats `json:"live"`
	LiveCount  int                `json:"liveCount"` // 已累计次数（含未到期）
	Since      string             `json:"since,omitempty"`
	Sufficient bool               `json:"sufficient"`
	Verdict    string             `json:"verdict"`
	Tier       string             `json:"tier"`
	TierReason string             `json:"tierReason"`
}

type trackOverviewResponse struct {
	Horizon    int                `json:"horizon"`
	MinSamples int                `json:"minSamples"`
	Rows       []trackOverviewRow `json:"rows"`
	Counts     map[string]int     `json:"counts"`
}

// trackTier 按方案第 10 节给信号分档。btExcess 为 nil 表示没有回测；live 只在 sufficient 时有比率。
func trackTier(btExcess *float64, live job.TrackLive, sufficient bool) (string, string) {
	liveEdge := live.AvgExcess
	if liveEdge == nil {
		liveEdge = live.AvgRet
	}
	if btExcess != nil && *btExcess < 0 {
		return tierAvoid, "回测跑输基线"
	}
	if sufficient && liveEdge != nil && *liveEdge < 0 {
		return tierAvoid, "上线以来平均跑输"
	}
	if sufficient && liveEdge != nil {
		if btExcess != nil {
			return tierTrust, "回测和上线都跑赢"
		}
		return tierTrust, "上线样本充足且跑赢"
	}
	if btExcess != nil {
		return tierWatch, "回测跑赢，上线样本还不够"
	}
	return tierWatch, "还没有足够样本"
}

var trackOverviewEvents = []struct{ kind, label, desc string }{
	{store.SignalUnusual, "自选异动", "自选和持仓出现盘中异动时记一笔，看之后涨跌"},
	{store.SignalAlert, "价格告警", "你设的价格或条件告警触发时记一笔"},
	{store.SignalNews, "重要资讯", "重要度 ≥2 且关联到证券的资讯簇"},
	// v4 P10：资讯 AI 的利好 / 利空判断（决策 D4）；个股按所属行业等权成分算超额，行业按沪深300 算超额。
	{store.SignalNewsAI, "资讯 AI 方向判断", "AI 判断资讯对个股或行业是利好还是利空，看之后相对行业（或沪深300）的超额"},
}

// trackOverview GET /api/track-record/overview?horizon=
func (s *Server) trackOverview(w http.ResponseWriter, r *http.Request) {
	horizon := 20
	if raw := r.URL.Query().Get("horizon"); raw != "" {
		h, err := strconv.Atoi(raw)
		if err != nil || !job.ValidTrackHorizon(h) {
			writeErr(w, http.StatusBadRequest, "horizon 须为 1 / 5 / 20 / 60")
			return
		}
		horizon = h
	}
	resp, err := s.buildTrackOverview(r.Context(), horizon)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// buildTrackOverview 汇总信号战绩总览（只读）；v4 P12 的“AI 解读这张表”事实包也用它。
func (s *Server) buildTrackOverview(ctx context.Context, horizon int) (trackOverviewResponse, error) {
	p, err := s.store.ActiveParams(ctx, s.now())
	if err != nil {
		return trackOverviewResponse{}, err
	}
	version := p.Version()
	res, reason := s.thermometerBacktest(ctx)
	var rows []trackOverviewRow

	// 仓位建议与择时信号：同一次温度计回测。
	posDesc := "首页的建议仓位：估值档定底仓，温度计信号加减仓"
	if p.Position.Rule == engine.PositionRuleValuation {
		posDesc = "首页的建议仓位：只看估值，便宜满仓、昂贵空仓、合理维持"
	}
	posRow := trackOverviewRow{Kind: store.SignalPosition, Subject: market.CN.ID, Label: "仓位建议", Group: "market", Desc: posDesc}
	posRow.Backtest = positionOverviewStats(res, reason, horizon)
	timRow := trackOverviewRow{Kind: store.SignalTiming, Subject: market.CN.ID, Label: "择时信号", Group: "market",
		Desc: "温度计的底部 / 顶部信号（设计上每年 1–3 次）"}
	timRow.Backtest = timingOverviewStats(res, reason, horizon)
	for _, row := range []*trackOverviewRow{&posRow, &timRow} {
		if err := s.fillTrackLive(ctx, row, version, horizon); err != nil {
			return trackOverviewResponse{}, err
		}
		rows = append(rows, *row)
	}

	// 选股方案：每个支持回测的内置方案一行。
	for _, preset := range screen.Presets {
		if preset.Factor == "" {
			continue
		}
		row := trackOverviewRow{Kind: store.SignalScreener, Subject: preset.ID, Label: preset.Label, Group: "screener",
			Desc: "每天收盘后按这个方案选出的前几只"}
		row.Backtest = s.presetOverviewStats(ctx, preset)
		if err := s.fillTrackLive(ctx, &row, "", horizon); err != nil {
			return trackOverviewResponse{}, err
		}
		rows = append(rows, row)
	}

	// 没有历史回放的事件类信号：只看上线战绩。
	for _, ev := range trackOverviewEvents {
		row := trackOverviewRow{Kind: ev.kind, Label: ev.label, Desc: ev.desc, Group: "event",
			Backtest: trackOverviewStats{Note: "没有历史回放，战绩从上线开始累计"}}
		if err := s.fillTrackLive(ctx, &row, "", horizon); err != nil {
			return trackOverviewResponse{}, err
		}
		rows = append(rows, row)
	}

	counts := map[string]int{tierTrust: 0, tierWatch: 0, tierAvoid: 0}
	for _, row := range rows {
		counts[row.Tier]++
	}
	return trackOverviewResponse{Horizon: horizon, MinSamples: job.TrackMinSamples, Rows: rows, Counts: counts}, nil
}

// fillTrackLive 补上线战绩、verdict 与分档。
func (s *Server) fillTrackLive(ctx context.Context, row *trackOverviewRow, version string, horizon int) error {
	live, sufficient, err := job.LiveTrackRecord(ctx, s.store, row.Kind, row.Subject, version, horizon)
	if err != nil {
		return err
	}
	row.LiveCount, row.Since, row.Sufficient = live.Count, live.Since, sufficient
	row.Live = liveOverviewStats(live, sufficient, horizon)
	var btExcess *float64
	var bt *trackBacktest
	if row.Backtest.Available && row.Backtest.Excess != nil {
		btExcess = row.Backtest.Excess
		bt = &trackBacktest{Excess: *btExcess}
	}
	row.Verdict = trackVerdict(bt, live, sufficient)
	row.Tier, row.TierReason = trackTier(btExcess, live, sufficient)
	return nil
}

func liveOverviewStats(live job.TrackLive, sufficient bool, horizon int) trackOverviewStats {
	out := trackOverviewStats{Samples: live.N, SampleOf: "次已到期", MaxDDOf: "持有期内最大回撤（平均）", Available: sufficient}
	if live.Count == 0 {
		out.Note = "收盘后开始自动记录"
		return out
	}
	if !sufficient {
		out.Note = "样本不足（已累计 " + strconv.Itoa(live.Count) + " 次，满 " + strconv.Itoa(job.TrackMinSamples) + " 次到期后给出比率）"
		return out
	}
	out.HitRate, out.MaxDD = live.HitRate, live.MaxDD
	if live.AvgExcess != nil {
		out.Excess, out.ExcessOf = live.AvgExcess, strconv.Itoa(horizon)+" 日平均超额"
	} else if live.AvgRet != nil {
		out.Excess, out.ExcessOf = live.AvgRet, strconv.Itoa(horizon)+" 日平均收益"
	}
	return out
}

// positionOverviewStats：回测样本为逐日仓位；命中 = 建议仓位高于 / 低于 50% 时，之后 horizon 日沪深300 同向（与上线口径一致）。
func positionOverviewStats(res backtest.Result, reason string, horizon int) trackOverviewStats {
	if reason != "" {
		return trackOverviewStats{Note: reason}
	}
	bt, why := positionBacktest(res)
	if bt == nil {
		return trackOverviewStats{Note: why}
	}
	out := trackOverviewStats{Available: true, From: bt.From, To: bt.To, SampleOf: "个交易日",
		Excess: floatOrNil(bt.Excess), ExcessOf: "年化，对" + bt.Baseline.Label,
		MaxDD: floatOrNil(bt.Strategy.MaxDD), MaxDDOf: "策略净值最大回撤"}
	for _, st := range res.Strategies {
		if st.Name == bt.Strategy.Name {
			out.Samples, out.HitRate = positionHitRate(st.Position, res.Close, horizon)
		}
	}
	return out
}

// positionHitRate 统计建议仓位偏多（>50%）或偏空（<50%）的交易日里，之后 horizon 日指数同向的比例。
func positionHitRate(weights, closes []float64, horizon int) (int, *float64) {
	n, hit := 0, 0
	for i := 0; i+horizon < len(closes) && i < len(weights); i++ {
		w := weights[i]
		if math.Abs(w-0.5) < 1e-9 || closes[i] <= 0 {
			continue
		}
		ret := closes[i+horizon]/closes[i] - 1
		n++
		if (w > 0.5 && ret > 0) || (w < 0.5 && ret < 0) {
			hit++
		}
	}
	if n == 0 {
		return 0, nil
	}
	return n, floatOrNil(float64(hit) / float64(n))
}

// timingOverviewStats：回测样本为正式择时信号；回撤用信号后最大不利波动（看多为最大跌幅，看空为最大涨幅取负）的中位数。
func timingOverviewStats(res backtest.Result, reason string, horizon int) trackOverviewStats {
	if reason != "" {
		return trackOverviewStats{Note: reason}
	}
	bt, why := timingBacktest(res, horizon)
	if bt == nil {
		return trackOverviewStats{Note: why}
	}
	out := trackOverviewStats{Available: true, From: bt.From, To: bt.To, Samples: bt.Signals, SampleOf: "次信号",
		HitRate: bt.HitRate, Excess: floatOrNil(bt.Excess), ExcessOf: strconv.Itoa(horizon) + " 日，对任意一天买入",
		MaxDDOf: "信号后 " + strconv.Itoa(res.Config.MAEWindow) + " 日最大不利波动（中位数）"}
	out.MaxDD = timingAdverseMedian(res.Signals)
	return out
}

func timingAdverseMedian(signals []backtest.Signal) *float64 {
	var xs []float64
	for _, sig := range signals {
		if sig.Source != "thermometer" || sig.MAE == nil {
			continue
		}
		v := *sig.MAE
		if sig.Side < 0 {
			v = -v // 看空信号的不利波动是上涨
		}
		xs = append(xs, math.Min(0, v))
	}
	if len(xs) == 0 {
		return nil
	}
	return floatOrNil(median(xs))
}

func median(xs []float64) float64 {
	ys := append([]float64(nil), xs...)
	sort.Float64s(ys)
	n := len(ys)
	if n%2 == 1 {
		return ys[n/2]
	}
	return (ys[n/2-1] + ys[n/2]) / 2
}

func (s *Server) presetOverviewStats(ctx context.Context, preset screen.Preset) trackOverviewStats {
	cached, err := job.CachedPresetBacktest(ctx, s.store, preset.ID)
	if err != nil {
		cached = nil
	}
	// 与 /api/track-record 同一判断：没算过、失败、从头到尾空仓的结果都不当战绩。
	if ok, reason := cached.Usable(); !ok {
		return trackOverviewStats{Note: reason}
	}
	return trackOverviewStats{Available: true, From: cached.From, To: cached.To, Samples: cached.Rebalances, SampleOf: "次调仓",
		Excess: floatOrNil(cached.ExcessCAGR), ExcessOf: "年化，对沪深300", MaxDD: floatOrNil(cached.MaxDD), MaxDDOf: "组合净值最大回撤"}
}

func floatOrNil(x float64) *float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return &x
}
