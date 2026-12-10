package sim

import "sort"

// RiskUsage 是一个账户当日风控额度的占用情况，供界面画进度条。
// 数字全部由 NewRiskContext 算出，与 RiskChecker 拦截委托时用的是同一套口径：
// 当日买入只计待成交与已成交的买单，当日笔数计入当日提交的全部委托（含已撤、已拒），
// 单标的占比 = （现有持仓 + 待成交买入）按最新收盘价估算的市值 ÷ 账户总资产。
type RiskUsage struct {
	Date           string          `json:"date"` // 统计日（北京时间）
	Halted         bool            `json:"halted"`
	HaltReason     string          `json:"haltReason,omitempty"`
	DailyBuy       float64         `json:"dailyBuy"`
	MaxDailyBuy    float64         `json:"maxDailyBuy"` // 0 表示不限
	DailyOrders    int             `json:"dailyOrders"`
	MaxDailyOrders int             `json:"maxDailyOrders"` // 0 表示不限
	MaxPositionPct float64         `json:"maxPositionPct"` // 0 表示不限
	Equity         float64         `json:"equity"`
	Positions      []PositionUsage `json:"positions"` // 按占比从高到低
}

// PositionUsage 是单只证券对“单标的占比上限”的占用。
type PositionUsage struct {
	Code  string  `json:"code"`
	Kind  string  `json:"kind"`
	Value float64 `json:"value"` // 持仓 + 待成交买入按最新收盘价估算的市值
	Pct   float64 `json:"pct"`   // 占账户总资产的百分比（0–100）
}

// NewRiskUsage 计算账户当日的风控额度占用。history 为账户全部委托（回放后的状态），today 为统计日，prices 为最新收盘价。
func NewRiskUsage(rules RiskRules, st State, history []Order, today string, prices map[string]float64) RiskUsage {
	u := RiskUsage{Date: today, Halted: rules.Halted, HaltReason: rules.HaltReason, MaxDailyBuy: rules.MaxDailyBuy,
		MaxDailyOrders: rules.MaxDailyOrders, MaxPositionPct: rules.MaxPositionPct, Equity: st.Equity, Positions: []PositionUsage{}}
	day := NewRiskContext(rules, Order{}, st, history, nil, today, prices, nil)
	u.DailyBuy, u.DailyOrders = day.DailyBuy, day.DailyOrders

	kinds := map[string]string{}
	var codes []string
	add := func(code, kind string) {
		if _, ok := kinds[code]; !ok {
			codes = append(codes, code)
		}
		if kinds[code] == "" {
			kinds[code] = kind
		}
	}
	for _, ps := range st.Positions {
		add(ps.Code, ps.Kind)
	}
	for _, o := range history {
		if o.Side == Buy && o.Status == StatusPending {
			add(o.Code, o.Kind)
		}
	}
	for _, code := range codes {
		rc := NewRiskContext(rules, Order{Code: code, Side: Buy}, st, history, nil, today, prices, nil)
		pu := PositionUsage{Code: code, Kind: kinds[code], Value: rc.HeldValue}
		if st.Equity > 0 {
			pu.Pct = rc.HeldValue / st.Equity * 100
		}
		u.Positions = append(u.Positions, pu)
	}
	sort.SliceStable(u.Positions, func(i, j int) bool {
		if u.Positions[i].Pct != u.Positions[j].Pct {
			return u.Positions[i].Pct > u.Positions[j].Pct
		}
		return u.Positions[i].Code < u.Positions[j].Code
	})
	return u
}
