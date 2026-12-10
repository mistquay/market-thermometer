package job

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/engine"
	"market-thermometer/internal/market"
	"market-thermometer/internal/perf"
	"market-thermometer/internal/sim"
	"market-thermometer/internal/store"
)

// SimStats 是模拟账户的绩效统计指标。
type SimStats struct {
	TotalRet     float64  `json:"totalRet"`
	CAGR         *float64 `json:"cagr"`
	Vol          *float64 `json:"vol"`
	MaxDD        float64  `json:"maxDD"`
	Sharpe       *float64 `json:"sharpe"`
	BenchRet     *float64 `json:"benchRet"`
	ExcessRet    *float64 `json:"excessRet"`
	FilledOrders int      `json:"filledOrders"`
	TradingDays  int      `json:"tradingDays"`
	perf.Ratios
}

// SimView 是一个模拟账户回放后的完整视图。
type SimView struct {
	Account store.SimAccount  `json:"account"`
	State   sim.State         `json:"state"`
	Stats   SimStats          `json:"stats"`
	Orders  []sim.Order       `json:"orders"`
	Bench   []float64         `json:"bench"` // 与 State.Curve 对齐的沪深300 收盘价
	Names   map[string]string `json:"names"`
	Cutoff  string            `json:"cutoff"` // 撮合只用到这一天（不含）之前的日线
}

// simInputs 读取回放所需的本地数据：交易日历与基准（沪深300）、委托涉及证券的日线。
func simInputs(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, acc store.SimAccount, orders []sim.Order, extra []string, now time.Time) (sim.Input, map[string]float64, map[string]float64, string, error) {
	bench, err := loadMetric(ctx, st, hub, mkt.Roles[market.RoleClose])
	if err != nil {
		return sim.Input{}, nil, nil, "", err
	}
	// 只撮合到今天之前：数据源当天的收盘价可能是临时值（stockdb 24:00 校对），成交价一旦记录就不再改写
	cutoff := now.In(ds.Shanghai).Format("2006-01-02")
	final := ds.LatestFinalDate(now)
	in := sim.Input{Start: acc.Start, Cash: acc.Cash, Params: acc.Params, Orders: orders, Bars: map[string][]ds.StockBar{}}
	benchAt := map[string]float64{}
	for _, p := range bench {
		if p.Date < cutoff {
			in.Calendar = append(in.Calendar, p.Date)
			benchAt[p.Date] = p.Value
		}
	}
	prices := map[string]float64{}
	codes := append([]string(nil), extra...)
	for _, o := range orders {
		codes = append(codes, o.Code)
	}
	for _, c := range codes {
		if _, ok := in.Bars[c]; ok {
			continue
		}
		bars, err := st.StockBars(ctx, c, "")
		if err != nil {
			return sim.Input{}, nil, nil, "", err
		}
		in.Bars[c] = bars
		for i := len(bars) - 1; i >= 0; i-- {
			if bars[i].Date <= final {
				prices[c] = bars[i].Close
				break
			}
		}
	}
	if in.Params.CheckPriceLimit {
		var items []store.Security
		for code := range in.Bars {
			if simSecurityKind(code) == ds.KindStock {
				items = append(items, store.Security{Kind: store.SecStock, Code: code})
			}
		}
		names, err := st.SecurityNames(ctx, items)
		if err != nil {
			return sim.Input{}, nil, nil, "", err
		}
		in.Names = make(map[string]string, len(items))
		for _, item := range items {
			in.Names[item.Code] = names[item.Kind+":"+item.Code]
		}
	}
	return in, prices, benchAt, cutoff, nil
}

func simSecurityKind(code string) string {
	if ds.IsBeijingShare(code) {
		return ds.KindStock
	}
	return ds.KindOf(code)
}

func LoadSimJournal(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, now time.Time) (sim.JournalStats, error) {
	acc, err := st.SimAccount(ctx, id)
	if err != nil {
		return sim.JournalStats{}, err
	}
	orders, err := st.SimOrders(ctx, id)
	if err != nil {
		return sim.JournalStats{}, err
	}
	orders = slices.DeleteFunc(orders, func(o sim.Order) bool { return o.Status != sim.StatusFilled })
	if len(orders) == 0 {
		return sim.TradeJournal(sim.Input{}), nil
	}
	in, _, _, _, err := simInputs(ctx, st, hub, mkt, acc, orders, nil, now)
	if err != nil {
		return sim.JournalStats{}, err
	}
	return sim.TradeJournal(in), nil
}

// LoadSim 回放账户，保存新产生的撮合结果，返回视图。extra 为额外需要最新价的证券（下单、调仓时用）。
func LoadSim(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, extra []string, now time.Time) (*SimView, map[string]float64, error) {
	return loadSim(ctx, st, hub, mkt, id, extra, now, true)
}

// PreviewSim 与 LoadSim 相同地在内存中回放账户，但不保存撮合结果（供 AI 只读工具使用，绝不写库）。
func PreviewSim(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, now time.Time) (*SimView, error) {
	v, _, err := loadSim(ctx, st, hub, mkt, id, nil, now, false)
	return v, err
}

func loadSim(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, extra []string, now time.Time, persist bool) (*SimView, map[string]float64, error) {
	acc, err := st.SimAccount(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	orders, err := st.SimOrders(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	in, prices, benchAt, cutoff, err := simInputs(ctx, st, hub, mkt, acc, orders, extra, now)
	if err != nil {
		return nil, nil, err
	}
	updated, state := sim.Replay(in)
	var changed []sim.Order
	for i, o := range updated {
		if orders[i].Status == sim.StatusPending && o.Status != sim.StatusPending {
			changed = append(changed, o)
		}
	}
	if persist {
		if err := st.UpdateSimOrders(ctx, changed, now); err != nil {
			return nil, nil, err
		}
	}
	if updated == nil {
		updated = []sim.Order{} // JSON 输出 [] 而不是 null
	}
	v := &SimView{Account: acc, State: state, Orders: updated, Cutoff: cutoff, Bench: []float64{}}
	for _, p := range state.Curve {
		v.Bench = append(v.Bench, benchAt[p.Date])
	}
	v.Stats = computeSimStats(acc.Cash, state.Equity, state.Curve, v.Bench, updated)
	var items []store.Security
	seen := map[string]bool{}
	for _, o := range updated {
		if !seen[o.Code] {
			seen[o.Code] = true
			items = append(items, store.Security{Kind: o.Kind, Code: o.Code})
		}
	}
	names, err := st.SecurityNames(ctx, items)
	if err != nil {
		return nil, nil, err
	}
	v.Names = map[string]string{}
	for k, n := range names {
		_, code, _ := strings.Cut(k, ":")
		v.Names[code] = n
	}
	return v, prices, nil
}

// settleSims 回放全部模拟账户，保存撮合结果（每日同步后调用）。
func (r *Runner) settleSims(ctx context.Context) {
	accs, err := r.store.SimAccounts(ctx)
	if err != nil || len(accs) == 0 {
		return
	}
	for _, a := range accs {
		unlock := r.store.LockSimOrders()
		if _, _, err := LoadSim(ctx, r.store, r.runtime(ctx).hub, r.mkt, a.ID, nil, r.now()); err != nil {
			r.logf("✗ 模拟账户 %s 撮合：%v", a.Name, err)
		}
		unlock()
	}
	r.logf("✓ 模拟账户撮合：%d 个账户", len(accs))
}

// PlaceSimOrders 校验并提交一批委托：任何一笔未通过风控检查则整批不提交，返回全部错误。
func PlaceSimOrders(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, orders []sim.Order, source string, now time.Time) ([]int64, error) {
	unlock := st.LockSimOrders()
	defer unlock()
	return placeSimOrders(ctx, st, hub, mkt, id, orders, source, now, 0, "")
}

func placeSimOrders(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, orders []sim.Order, source string, now time.Time, proposalID int64, strategyVersion string) ([]int64, error) {
	if err := validateSimOrders(ctx, st, hub, mkt, id, orders, source, now); err != nil {
		if errors.Is(err, ErrSimRiskRejected) {
			// 风控拦截一律留痕（含熔断期间被拒的跟单与买入），写失败不影响拒绝结果。
			_ = st.AddAudit(context.WithoutCancel(ctx), "risk", "sim.risk.reject", strconv.FormatInt(id, 10),
				map[string]any{"source": source, "count": len(orders), "proposalId": proposalID, "reason": truncateText(err.Error(), 500)}, now)
		}
		return nil, err
	}
	if proposalID > 0 {
		return st.SubmitSimProposal(ctx, id, proposalID, strategyVersion, orders, now)
	}
	return st.InsertSimOrders(ctx, id, orders, now)
}

var ErrSimRiskRejected = errors.New("模拟委托未通过风控")

// checkSimOrders 规整委托字段（就地修改 orders）并逐笔执行 sim.Checkers，返回与 orders 对齐的拒绝原因（通过为 nil）。
// 第二个返回值是无法开始检查的错误（数量不合法、代码无效、读库失败）。
func checkSimOrders(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, orders []sim.Order, source string, now time.Time) ([]error, error) {
	if len(orders) == 0 || len(orders) > 100 {
		return nil, errors.New("一次须提交 1–100 笔委托")
	}
	var codes []string
	for i := range orders {
		o := &orders[i]
		o.Code = strings.TrimSpace(o.Code)
		o.Kind = simSecurityKind(o.Code)
		if o.Kind == "" {
			return nil, fmt.Errorf("%q 不是沪深京 A 股或场内基金代码（场外基金不支持模拟交易）", o.Code)
		}
		o.Source, o.PlacedDate, o.Status = source, now.In(ds.Shanghai).Format("2006-01-02"), sim.StatusPending
		o.Qty = math.Round(o.Qty*10000) / 10000
		codes = append(codes, o.Code)
	}
	v, prices, err := LoadSim(ctx, st, hub, mkt, id, codes, now)
	if err != nil {
		return nil, err
	}
	var pending []sim.Order
	for _, o := range v.Orders {
		if o.Status == sim.StatusPending {
			pending = append(pending, o)
		}
	}
	rules, err := st.SimRiskRules(ctx)
	if err != nil {
		return nil, err
	}
	names, err := simRiskNames(ctx, st, orders, rules)
	if err != nil {
		return nil, err
	}
	today := now.In(ds.Shanghai).Format("2006-01-02")
	errs := make([]error, len(orders))
	var accepted []sim.Order
	for i, o := range orders {
		in := sim.NewCheckInput(o, v.State, pending, accepted, prices, v.Account.Params)
		in.Risk = sim.NewRiskContext(rules, o, v.State, v.Orders, accepted, today, prices, names)
		if err := sim.CheckAll(in, v.Account.Params); err != nil {
			errs[i] = err
			continue
		}
		accepted = append(accepted, o)
	}
	return errs, nil
}

// validateSimOrders 校验一批委托：任何一笔未通过 sim.Checkers 就返回包含全部拒绝原因的错误（整批不提交）。
func validateSimOrders(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, orders []sim.Order, source string, now time.Time) error {
	errs, err := checkSimOrders(ctx, st, hub, mkt, id, orders, source, now)
	if err != nil {
		return err
	}
	var rejected []error
	for i, e := range errs {
		if e != nil {
			o := orders[i]
			rejected = append(rejected, fmt.Errorf("第 %d 笔（%s %s %.0f）：%w", i+1, sideText(o.Side), o.Code, o.Qty, e))
		}
	}
	if len(rejected) > 0 {
		return fmt.Errorf("%w：%w", ErrSimRiskRejected, errors.Join(rejected...))
	}
	return nil
}

// PreviewSimOrderChecks 预检一批委托能否通过风控：与 PlaceSimOrders 用同一个 checkSimOrders（同一套 sim.Checkers、
// 同一时点的价格与当日统计），但不提交、不写审计。返回与 orders 对齐的拒绝原因，通过为空串。
// 只用于调仓预览逐笔提示；真正提交时 PlaceSimOrders 会重新完整校验，预检结果不能替代它。
func PreviewSimOrderChecks(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, orders []sim.Order, source string, now time.Time) ([]string, error) {
	unlock := st.LockSimOrders()
	defer unlock()
	errs, err := checkSimOrders(ctx, st, hub, mkt, id, slices.Clone(orders), source, now)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(errs))
	for i, e := range errs {
		if e != nil {
			out[i] = e.Error()
		}
	}
	return out, nil
}

// AdviceTargets 把“按建议仓位调仓”换成调仓目标：有持仓时按现有持仓的市值比例整体缩放到建议总仓位，
// 不替用户换股（sim.Rebalance 会卖掉目标里没有的持仓，所以不能只给一只代理 ETF）；空仓时由代理 ETF 承接建议仓位。
func AdviceTargets(st sim.State, weight float64, proxy string) []sim.Target {
	weight = math.Max(0, math.Min(1, weight))
	total := 0.0
	for _, ps := range st.Positions {
		if ps.Value > 0 {
			total += ps.Value
		}
	}
	if total <= 0 {
		return []sim.Target{{Code: proxy, Weight: weight}}
	}
	out := make([]sim.Target, 0, len(st.Positions))
	for _, ps := range st.Positions {
		if ps.Value > 0 {
			out = append(out, sim.Target{Code: ps.Code, Kind: ps.Kind, Weight: ps.Value / total * weight})
		}
	}
	return out
}

// simRiskNames 在开启 ST 限制时读取买入证券的本地简称。
func simRiskNames(ctx context.Context, st *store.Store, orders []sim.Order, rules sim.RiskRules) (map[string]string, error) {
	out := map[string]string{}
	if !rules.RejectST {
		return out, nil
	}
	var items []store.Security
	for _, o := range orders {
		if o.Side == sim.Buy && o.Kind == ds.KindStock {
			items = append(items, store.Security{Kind: store.SecStock, Code: o.Code})
		}
	}
	if len(items) == 0 {
		return out, nil
	}
	names, err := st.SecurityNames(ctx, items)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		out[it.Code] = names[it.Kind+":"+it.Code]
	}
	return out, nil
}

func truncateText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func sideText(s string) string {
	if s == sim.Buy {
		return "买入"
	}
	return "卖出"
}

// RebalancePlan 是调仓预览：目标与生成的委托（未提交）。
type RebalancePlan struct {
	Targets []sim.Target `json:"targets"`
	Orders  []sim.Order  `json:"orders"`
	Note    string       `json:"note"`
}

func (p *RebalancePlan) Confirmation(id int64, date string) string {
	encoded, _ := json.Marshal(p)
	prefix := []byte(strconv.FormatInt(id, 10) + "/" + date + "/")
	digest := sha256.Sum256(append(prefix, encoded...))
	return hex.EncodeToString(digest[:])
}

// PlanRebalance 按目标权重生成调仓委托预览。
func PlanRebalance(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, id int64, targets []sim.Target, note string, now time.Time) (*RebalancePlan, error) {
	var codes []string
	for i := range targets {
		targets[i].Kind = simSecurityKind(targets[i].Code)
		if targets[i].Kind == "" {
			return nil, fmt.Errorf("%s 不是沪深京 A 股或场内基金（场外基金不支持模拟交易）", targets[i].Code)
		}
		codes = append(codes, targets[i].Code)
	}
	v, prices, err := LoadSim(ctx, st, hub, mkt, id, codes, now)
	if err != nil {
		return nil, err
	}
	// 待成交委托会让预览失真：要求先等它们成交或撤单
	for _, o := range v.Orders {
		if o.Status == sim.StatusPending {
			return nil, errors.New("还有待成交的委托，等它们成交或撤单后再调仓")
		}
	}
	orders, err := sim.Rebalance(v.State, targets, prices, v.Account.Params)
	if err != nil {
		return nil, err
	}
	return &RebalancePlan{Targets: targets, Orders: orders, Note: note}, nil
}

// PortfolioTargets 把组合的权重归一化为调仓目标（场外基金不支持）。
func PortfolioTargets(p store.Portfolio) ([]sim.Target, error) {
	total := 0.0
	for _, it := range p.Items {
		if it.Kind == store.SecOFund {
			return nil, fmt.Errorf("组合中的场外基金 %s 不能用于模拟交易", it.Code)
		}
		total += it.Weight
	}
	if total <= 0 {
		return nil, errors.New("组合没有持仓")
	}
	out := make([]sim.Target, 0, len(p.Items))
	for _, it := range p.Items {
		out = append(out, sim.Target{Code: it.Code, Weight: it.Weight / total})
	}
	return out, nil
}

// StrategyPosition 是温度计策略在最新交易日的分层仓位：估值档底仓 ± 最近一次信号的加减仓（与回测“估值底仓 + 温度计加减仓”同口径）。
type StrategyPosition struct {
	Date       string  `json:"date"`
	Tier       string  `json:"tier"`
	Base       float64 `json:"base"`
	Overlay    float64 `json:"overlay"`
	Weight     float64 `json:"weight"`
	LastSignal string  `json:"lastSignal,omitempty"`
}

// ErrValuationUnknown 表示最新交易日的估值档未知（通常是缺沪深300 PE 或国债收益率），不能给出仓位建议。
var ErrValuationUnknown = errors.New("估值档未知（缺沪深300 市盈率或国债收益率历史），暂不能给出仓位建议，请先补齐核心指标")

// ThermometerPosition 按生效参数计算最新的分层仓位。
func ThermometerPosition(ctx context.Context, st *store.Store, hub *ds.Hub, mkt market.Market, now time.Time) (StrategyPosition, error) {
	p, err := st.ActiveParams(ctx, now)
	if err != nil {
		return StrategyPosition{}, err
	}
	res, _, err := Run(ctx, st, hub, mkt, p)
	if err != nil {
		return StrategyPosition{}, err
	}
	if len(res.Days) == 0 {
		return StrategyPosition{}, errors.New("还没有得分数据")
	}
	sp := StrategyPosition{}
	for _, e := range res.Events {
		switch {
		case e.Type == engine.EvBuyDip && !e.Observe:
			sp.Overlay, sp.LastSignal = p.Position.Step, e.Date+" 底部信号"
		case e.Type == engine.EvSellPeak:
			sp.Overlay, sp.LastSignal = -p.Position.Step, e.Date+" 顶部信号"
		}
	}
	last := res.Days[len(res.Days)-1]
	if last.Tier == "" {
		// 估值档未知时不按“合理”档的底仓驱动调仓（Base 的回测语义保持不变，只在出建议时拦住）。
		return StrategyPosition{}, ErrValuationUnknown
	}
	sp.Date, sp.Tier = last.Date, last.Tier
	sp.Base = p.Position.Base(last.Tier)
	sp.Weight = math.Max(0, math.Min(1, sp.Base+sp.Overlay))
	return sp, nil
}

func computeSimStats(initCash, equity float64, curve []sim.Point, bench []float64, orders []sim.Order) SimStats {
	st := SimStats{TradingDays: len(curve)}
	if initCash > 0 {
		st.TotalRet = equity/initCash - 1
	}
	traded := map[string]float64{}
	for _, o := range orders {
		if o.Status == sim.StatusFilled {
			st.FilledOrders++
			traded[o.FillDate] += o.Amount
		}
	}
	if len(curve) < 2 {
		return st
	}
	nav, turnover := make([]float64, len(curve)), make([]float64, len(curve))
	for i, point := range curve {
		previous := initCash
		if i > 0 {
			previous = curve[i-1].Equity
		}
		nav[i], turnover[i] = point.Equity, perf.TradeFraction(traded[point.Date], previous)
	}
	result := perf.Analyze(nav, bench, perf.Config{Turnover: turnover})
	st.MaxDD, st.Ratios = result.MaxDD, result.Ratios
	if len(nav) >= 6 && initCash > 0 && equity > 0 {
		st.CAGR = new(perf.Annualized(initCash, equity, len(nav)-1, perf.CNPeriods))
		if result.Vol > 0 {
			st.Vol, st.Sharpe = &result.Vol, result.Sharpe
		}
	}

	if len(bench) == len(curve) && bench[0] > 0 && bench[len(bench)-1] > 0 {
		br := bench[len(bench)-1]/bench[0] - 1
		ex := st.TotalRet - br
		st.BenchRet = &br
		st.ExcessRet = &ex
	}
	return st
}
