package engine

import "math"

// 仓位建议规则。首页仓位、模拟盘“按建议调仓”、信号战绩与回测都从这里取，保证显示的战绩就是实际给出的规则。
const (
	PositionRuleLayered   = ""          // 分层持仓：估值档定底仓，温度计底部 / 顶部信号加减仓
	PositionRuleValuation = "valuation" // 只看估值：便宜满仓、昂贵空仓、合理维持上一档
)

// PositionRuleLabel 是规则的白话名称。
func PositionRuleLabel(rule string) string {
	if rule == PositionRuleValuation {
		return "只看估值"
	}
	return "估值底仓 + 温度加减仓"
}

// timingOverlay 返回事件触发后的加减仓方向：底部信号（非观察）+1，顶部信号 −1，其余 0。
func timingOverlay(e Event) (int, bool) {
	switch {
	case e.Type == EvBuyDip && !e.Observe:
		return 1, true
	case e.Type == EvSellPeak:
		return -1, true
	}
	return 0, false
}

// LayeredWeights 是分层持仓逐日的目标仓位（与 days 对齐）。events 须带 Idx（RunSignals 的输出）。
func LayeredWeights(days []Day, events []Event, pp PositionParams) []float64 {
	out := make([]float64, len(days))
	evAt := map[int][]Event{}
	for _, e := range events {
		evAt[e.Idx] = append(evAt[e.Idx], e)
	}
	overlay := 0.0
	for i := range days {
		for _, e := range evAt[i] {
			if side, ok := timingOverlay(e); ok {
				overlay = float64(side) * pp.Step
			}
		}
		out[i] = math.Max(0, math.Min(1, pp.Base(days[i].Tier)+overlay))
	}
	return out
}

// ValuationWeights 是只看估值逐日的目标仓位：进入便宜档满仓，进入昂贵档空仓，其余日子维持上一档（起始空仓）。
func ValuationWeights(days []Day) []float64 {
	out := make([]float64, len(days))
	held := false
	for i, d := range days {
		switch d.Tier {
		case TierCheap:
			held = true
		case TierExpensive:
			held = false
		}
		if held {
			out[i] = 1
		}
	}
	return out
}

// PositionWeights 按规则返回逐日目标仓位。
func PositionWeights(days []Day, events []Event, pp PositionParams) []float64 {
	if pp.Rule == PositionRuleValuation {
		return ValuationWeights(days)
	}
	return LayeredWeights(days, events, pp)
}

// Advice 是最新一天的仓位建议。
type Advice struct {
	Rule       string
	Tier       string
	Base       float64 // 分层持仓：估值档底仓；只看估值：等于 Weight
	Overlay    float64 // 分层持仓：温度计加减仓；只看估值：0
	Weight     float64
	LastSignal string // 最近一次改变仓位的事件（“2024-09-24 底部信号”“2024-01-22 进入便宜档”）
}

// CurrentAdvice 按最新一天的估值档与全部择时事件给出仓位建议；估值档未知时不给（不用“合理”档冒充）。
// events 只需按时间顺序，不依赖 Idx（库里读出的事件没有 Idx）。
func CurrentAdvice(days []Day, events []Event, pp PositionParams) (Advice, bool) {
	n := len(days)
	if n == 0 || days[n-1].Tier == "" {
		return Advice{}, false
	}
	last := days[n-1]
	if pp.Rule == PositionRuleValuation {
		held, since := false, ""
		for _, d := range days {
			switch {
			case d.Tier == TierCheap && !held:
				held, since = true, d.Date+" 进入便宜档"
			case d.Tier == TierExpensive && (held || since == ""):
				held, since = false, d.Date+" 进入昂贵档"
			}
		}
		w := 0.0
		if held {
			w = 1
		}
		return Advice{Rule: pp.Rule, Tier: last.Tier, Base: w, Weight: w, LastSignal: since}, true
	}
	overlay, lastSig := 0.0, ""
	for _, e := range events {
		if side, ok := timingOverlay(e); ok {
			overlay = float64(side) * pp.Step
			if side > 0 {
				lastSig = e.Date + " 底部信号"
			} else {
				lastSig = e.Date + " 顶部信号"
			}
		}
	}
	base := pp.Base(last.Tier)
	return Advice{Rule: pp.Rule, Tier: last.Tier, Base: base, Overlay: overlay, Weight: math.Max(0, math.Min(1, base+overlay)), LastSignal: lastSig}, true
}
