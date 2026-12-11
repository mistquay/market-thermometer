package web

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"market-thermometer/internal/ai/facts"
	"market-thermometer/internal/ai/insight"
	"market-thermometer/internal/backtest"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
)

// v4 P12：策略与战绩的 AI 解读位置（方案 7.6、8.4）。
//   - track_overview（subject=看几个交易日：5 / 20 / 60）：“AI 解读这张表”，规则版按分档统计、跑赢 / 跑输基线、
//     上线样本情况写三四句话；分档本身来自 trackTier 规则，AI 只解释、不改分档。
//   - backtest_explain（subject=温度计回测里的策略名）：回测结论卡下的“为什么赚 / 亏”，事实包是线上生效参数、
//     回测页默认设置下的回测（与信号战绩同一份），加按年收益与贡献最大的 3 次调仓（backtest.Decompose）。
// 两个位置共用“回测 / 战绩解释”的每日上限（InsightLimitBacktestNote，各自计数）。

const (
	trackTierSep   = "｜"
	trackCountAll  = "信号类数"
	trackSuffTypes = "上线样本已够的信号类数"
	trackMinLabel  = "上线战绩起算样本"
	trackBtExcess  = "回测超额"
	trackLvExcess  = "上线后超额"
	trackLiveCount = "上线已累计"
	trackTierText  = "分档"
)

var trackTierCountLabel = map[string]string{tierTrust: "值得信的信号类数", tierWatch: "待观察的信号类数", tierAvoid: "不建议参考的信号类数"}

var trackTierName = map[string]string{tierTrust: "值得信", tierWatch: "待观察", tierAvoid: "不建议参考"}

func init() {
	registerInsightKind(func(s *Server) insight.Kind {
		return insight.Kind{
			Name: "track_overview", Label: "信号战绩解读", DailyLimit: InsightLimitBacktestNote, Refresh: 0,
			Instruction: "解读这张信号战绩表：先说各档各有几类，再点名哪类信号跑赢了基线、哪类跑输、上线样本够不够；" +
				"分档是固定规则给的，只解释不改动；不要评价现在该不该买卖。",
			Subject: trackOverviewSubject,
			Build:   s.trackOverviewPack,
			Rule:    trackOverviewRule,
		}
	})
	registerInsightKind(func(s *Server) insight.Kind {
		return insight.Kind{
			Name: "backtest_explain", Label: "回测收益解释", DailyLimit: InsightLimitBacktestNote, Refresh: 0, MaxTokens: 700,
			Instruction: "解释这次回测为什么赚或亏：结合按年收益和贡献最大的几次调仓，说清收益主要来自哪几年、哪几次调仓，" +
				"和对照比差在哪里；只解释历史结果，不评价现在该不该买卖，不改回测结论。",
			Subject: backtestExplainSubject,
			Build:   s.backtestExplainPack,
			Rule:    backtestExplainRule,
		}
	})
}

func trackOverviewSubject(v string) (string, error) {
	if v == "" {
		return "20", nil
	}
	h, err := strconv.Atoi(v)
	if err != nil || !job.ValidTrackHorizon(h) {
		return "", errors.New("信号战绩解读的 subject 须为 1 / 5 / 20 / 60（看几个交易日后的表现）")
	}
	return strconv.Itoa(h), nil
}

// trackOverviewPack 组“AI 解读这张表”的事实包：分档计数、各信号的回测 / 上线超额、上线已累计次数与分档原因。只读。
func (s *Server) trackOverviewPack(ctx context.Context, subject string) (*facts.Pack, error) {
	horizon, _ := strconv.Atoi(subject)
	data, err := s.buildTrackOverview(ctx, horizon)
	if err != nil {
		return nil, err
	}
	return trackOverviewFacts(data, s.now().In(ds.Shanghai).Format(time.DateOnly)), nil
}

// trackOverviewFacts 把总览转成事实包（纯函数，单测覆盖）。
func trackOverviewFacts(data trackOverviewResponse, asOf string) *facts.Pack {
	p := facts.NewPack("track_overview", strconv.Itoa(data.Horizon))
	p.AsOf = asOf
	const src = "信号战绩总览（按固定分档规则）"
	if len(data.Rows) == 0 {
		p.Empty, p.Reason = true, "还没有可统计的信号"
		return p
	}
	p.Add(trackCountAll, float64(len(data.Rows)), "类", asOf, src)
	for _, tier := range []string{tierTrust, tierWatch, tierAvoid} {
		p.Add(trackTierCountLabel[tier], float64(data.Counts[tier]), "类", asOf, src)
	}
	sufficient := 0
	for _, row := range data.Rows {
		if row.Sufficient {
			sufficient++
		}
	}
	p.Add(trackSuffTypes, float64(sufficient), "类", asOf, src)
	p.Add(trackMinLabel, float64(data.MinSamples), facts.UnitTimes, asOf, "满这么多次到期才给上线比率")
	p.Note("看信号发出后 " + strconv.Itoa(data.Horizon) + " 个交易日的表现；回测是过去的成绩，上线是开始记录以来的真实跟踪")
	for _, row := range data.Rows {
		name := "「" + row.Label + "」"
		p.AddText(name+trackTierSep+trackTierText, trackTierName[row.Tier]+"："+row.TierReason, asOf, src)
		if bt := row.Backtest; bt.Available && bt.Excess != nil {
			span := ""
			if bt.From != "" && bt.To != "" {
				span = "，" + bt.From + " 至 " + bt.To
			}
			p.Add(name+trackTierSep+trackBtExcess+"（"+bt.ExcessOf+"）", pct2(*bt.Excess), facts.UnitPP, asOf, "回测"+span)
		}
		if lv := row.Live; lv.Available && lv.Excess != nil {
			p.Add(name+trackTierSep+trackLvExcess+"（"+lv.ExcessOf+"）", pct2(*lv.Excess), facts.UnitPP, asOf, "上线以来真实跟踪")
		}
		if row.LiveCount > 0 {
			p.Add(name+trackTierSep+trackLiveCount, float64(row.LiveCount), facts.UnitTimes, asOf, "信号日志（含未到期）")
		}
	}
	return p
}

type trackFactRow struct {
	name                  string
	tier, reason          string
	bt, live, count       *facts.Fact
	btOf, liveOf          string
	beatsBase, lagsBase   bool
	worstEdge             float64
	sufficientLiveSamples bool
}

// trackRows 从事实包里按“名称｜字段”还原每一行（规则模板只读事实包，不读接口）。
func trackRows(p *facts.Pack) ([]*trackFactRow, map[string]facts.Fact) {
	var order []*trackFactRow
	byName := map[string]*trackFactRow{}
	plain := map[string]facts.Fact{}
	for i := range p.Facts {
		f := p.Facts[i]
		name, field, ok := strings.Cut(f.Label, trackTierSep)
		if !ok {
			plain[f.Label] = f
			continue
		}
		row := byName[name]
		if row == nil {
			row = &trackFactRow{name: name}
			byName[name] = row
			order = append(order, row)
		}
		switch {
		case field == trackTierText:
			tier, reason, _ := strings.Cut(f.Text, "：")
			row.tier, row.reason = tier, reason
		case strings.HasPrefix(field, trackBtExcess):
			row.bt, row.btOf = &f, strings.TrimSuffix(strings.TrimPrefix(field, trackBtExcess+"（"), "）")
		case strings.HasPrefix(field, trackLvExcess):
			row.live, row.liveOf = &f, strings.TrimSuffix(strings.TrimPrefix(field, trackLvExcess+"（"), "）")
		case field == trackLiveCount:
			row.count = &f
		}
	}
	for _, row := range order {
		row.worstEdge = 0
		if row.bt != nil {
			row.beatsBase = row.beatsBase || row.bt.Value > 0
			row.lagsBase = row.lagsBase || row.bt.Value < 0
			row.worstEdge = min(row.worstEdge, row.bt.Value)
		}
		if row.live != nil {
			row.sufficientLiveSamples = true
			row.beatsBase = row.beatsBase || row.live.Value > 0
			row.lagsBase = row.lagsBase || row.live.Value < 0
			row.worstEdge = min(row.worstEdge, row.live.Value)
		}
	}
	return order, plain
}

func stratCite(f facts.Fact) string { return "[" + f.ID + "]" }

func stratPP(v float64) string { return facts.Signed(v, 1) + " 个百分点" }

// trackOverviewRule 是“AI 解读这张表”的规则模板（纯函数，单测覆盖）。
func trackOverviewRule(p *facts.Pack) string {
	rows, plain := trackRows(p)
	all, ok := plain[trackCountAll]
	if !ok {
		return "结论：还没有可统计的信号。"
	}
	var head strings.Builder
	head.WriteString("结论：" + facts.Count(all.Value) + " 类信号" + stratCite(all) + "里")
	var parts []string
	for _, tier := range []string{tierTrust, tierWatch, tierAvoid} {
		if f, ok := plain[trackTierCountLabel[tier]]; ok {
			parts = append(parts, trackTierName[tier]+" "+facts.Count(f.Value)+" 类"+stratCite(f))
		}
	}
	head.WriteString(strings.Join(parts, "、") + "。")
	lines := []string{head.String()}

	// 跑赢基线：回测或上线（样本够时）超额为正。
	var beat []string
	for _, row := range rows {
		if !row.beatsBase || row.lagsBase {
			continue
		}
		var why []string
		if row.bt != nil && row.bt.Value > 0 {
			why = append(why, "回测超额 "+stratPP(row.bt.Value)+stratCite(*row.bt))
		}
		if row.live != nil && row.live.Value > 0 {
			why = append(why, "上线后超额 "+stratPP(row.live.Value)+stratCite(*row.live))
		}
		if row.live == nil {
			why = append(why, "上线样本还不够")
		}
		beat = append(beat, row.name+"（"+strings.Join(why, "，")+"）")
	}
	switch len(beat) {
	case 0:
		lines = append(lines, "- 目前没有一类信号在回测或上线后跑赢基线，照着做不一定比简单办法强。")
	case 1:
		lines = append(lines, "- 唯一跑赢基线的是"+beat[0]+"。")
	default:
		if len(beat) > 4 {
			beat = append(beat[:4], "等 "+strconv.Itoa(len(beat))+" 类")
		}
		lines = append(lines, "- 跑赢基线的："+strings.Join(beat, "、")+"。")
	}

	// 跑输基线：按差得最多的排，最多点名 3 类。
	var lag []*trackFactRow
	for _, row := range rows {
		if row.lagsBase {
			lag = append(lag, row)
		}
	}
	sort.SliceStable(lag, func(i, j int) bool { return lag[i].worstEdge < lag[j].worstEdge })
	if len(lag) > 0 {
		var names []string
		for _, row := range lag[:min(3, len(lag))] {
			f := row.bt
			label := "回测超额 "
			if f == nil || (row.live != nil && row.live.Value < f.Value) {
				f, label = row.live, "上线后超额 "
			}
			names = append(names, row.name+"（"+label+stratPP(f.Value)+stratCite(*f)+"）")
		}
		line := "- 跑输基线的：" + strings.Join(names, "、")
		if len(lag) > 3 {
			line += "等"
		}
		lines = append(lines, line+"，分档里标为“不建议参考”。")
	}

	// 上线样本。
	if suff, ok := plain[trackSuffTypes]; ok {
		minN, okMin := plain[trackMinLabel]
		line := "- 上线样本："
		if okMin {
			line += "满 " + facts.Count(minN.Value) + " 次" + stratCite(minN) + "到期才给上线比率，"
		}
		if suff.Value == 0 {
			line += "目前还没有一类够数" + stratCite(suff)
		} else {
			line += "目前够数的有 " + facts.Count(suff.Value) + " 类" + stratCite(suff)
		}
		var most *trackFactRow
		for _, row := range rows {
			if row.count != nil && !row.sufficientLiveSamples && (most == nil || row.count.Value > most.count.Value) {
				most = row
			}
		}
		if most != nil {
			line += "；还在累计的里面最多的是" + most.name + "，已累计 " + facts.Count(most.count.Value) + " 次" + stratCite(*most.count)
		}
		lines = append(lines, line+"。")
	}
	lines = append(lines, "- 用法：值得信的多参考；待观察的先看着、别重仓依赖；不建议参考的照着做大概率不如简单办法。")
	return strings.Join(lines, "\n")
}

// ---- 回测收益解释 ----

var backtestExplainStrategies = map[string]bool{"thermometer": true, "layered": true, "valuation": true, "ma200": true, "hold": true}

func backtestExplainSubject(v string) (string, error) {
	if v == "" {
		return "layered", nil
	}
	if !backtestExplainStrategies[v] {
		return "", errors.New("回测收益解释的 subject 须为温度计回测里的策略名（thermometer / layered / valuation / ma200 / hold）")
	}
	return v, nil
}

// backtestBaseline 与前端 thermoBaseline 一致：只看估值对照买入持有，买入持有没有对照，其余对照只看估值。
func backtestBaseline(name string) string {
	switch name {
	case "hold":
		return ""
	case "valuation":
		return "hold"
	default:
		return "valuation"
	}
}

var backtestShortName = map[string]string{"thermometer": "纯温度计", "layered": "分层持仓", "valuation": "纯估值档", "ma200": "200日均线", "hold": "买入持有"}

const btDefaultBenchName = "沪深300价格指数"

// backtestBreakdowns 给温度计回测的每个策略算收益拆解（/api/backtest 返回，回测页结论卡下展示）。
// 基准优先用接口对齐的基准序列（全收益指数），否则用“买入持有”的净值（沪深300 价格指数）。
func backtestBreakdowns(res backtest.Result) map[string]backtest.Breakdown {
	bench, name := btBenchSeries(res)
	out := make(map[string]backtest.Breakdown, len(res.Strategies))
	for _, st := range res.Strategies {
		lag := res.Config.ExecLag
		if st.Name == "hold" {
			lag = 0
		}
		b := backtest.Decompose(res.Dates, st.Equity, st.Position, bench, lag)
		b.BenchName = name
		out[st.Name] = b
	}
	return out
}

func btBenchSeries(res backtest.Result) ([]float64, string) {
	if len(res.Benchmark) == len(res.Dates) && len(res.Dates) > 0 {
		name := res.BenchmarkName
		if name == "" {
			name = btDefaultBenchName
		}
		return res.Benchmark, name
	}
	for _, st := range res.Strategies {
		if st.Name == "hold" {
			return st.Equity, btDefaultBenchName
		}
	}
	return nil, ""
}

const (
	btCAGR      = "年化收益"
	btTotal     = "累计收益"
	btMaxDD     = "最大回撤"
	btExposure  = "平均仓位"
	btSwitches  = "目标仓位变动次数"
	btBaseCAGR  = "对照年化收益"
	btBaseDiff  = "比对照年化多（负数为少）"
	btBeatYears = "跑赢基准的年数"
	btLagYears  = "跑输基准的年数"
	btYearSep   = "｜"
	btYearRet   = "策略收益"
	btYearBench = "基准收益"
	btRebPrefix = "调仓"
	btWorst     = "拖累最大的调仓"
	btPosFrom   = "调整前仓位"
	btPosTo     = "调整后仓位"
	btSegRet    = "之后策略收益"
	btSegBench  = "同期基准"
)

// backtestExplainPack 组“回测收益解释”的事实包：线上生效参数、回测页默认设置下的温度计回测（与信号战绩同一份）。只读。
func (s *Server) backtestExplainPack(ctx context.Context, subject string) (*facts.Pack, error) {
	res, reason := s.thermometerBacktest(ctx)
	p := facts.NewPack("backtest_explain", subject)
	if reason != "" {
		p.Empty, p.Reason = true, reason
		return p, nil
	}
	if res.Days < backtestMinDays {
		p.Empty, p.Reason = true, "回测区间不足一年，收益拆解没有意义；先在「数据同步」补齐核心指数与市场指标"
		return p, nil
	}
	return backtestExplainFacts(res, backtestBreakdowns(res), subject), nil
}

// backtestExplainFacts 把回测结果与拆解转成事实包（纯函数，单测覆盖）。
func backtestExplainFacts(res backtest.Result, br map[string]backtest.Breakdown, name string) *facts.Pack {
	p := facts.NewPack("backtest_explain", name)
	p.AsOf = res.To
	find := func(n string) *backtest.Strategy {
		for i := range res.Strategies {
			if res.Strategies[i].Name == n {
				return &res.Strategies[i]
			}
		}
		return nil
	}
	st := find(name)
	if st == nil {
		p.Empty, p.Reason = true, "这次回测里没有这个策略"
		return p
	}
	short := "「" + backtestShortName[name] + "」"
	src := "温度计回测（线上生效参数，" + res.From + " 至 " + res.To + "）"
	p.AddText("策略", short+st.Label, res.To, src)
	p.AddText("回测区间", res.From+" 至 "+res.To, res.To, src)
	p.Add(btCAGR, pct2(st.CAGR), facts.UnitPct, res.To, src)
	p.Add(btTotal, pct2(st.TotalRet), facts.UnitPct, res.To, src)
	p.Add(btMaxDD, pct2(st.MaxDD), facts.UnitPct, res.To, src)
	p.Add(btExposure, pct2(st.Exposure), facts.UnitPct, res.To, src)
	b := br[name]
	p.Add(btSwitches, float64(b.Rebalances), facts.UnitTimes, res.To, src+"，目标仓位相对上次调仓变动 ≥5 个百分点才算，含首日建仓；与对比表的“调仓次数”（开平仓）口径不同")
	if baseName := backtestBaseline(name); baseName != "" {
		if base := find(baseName); base != nil {
			p.AddText("对照", "「"+backtestShortName[baseName]+"」"+base.Label, res.To, src)
			p.Add(btBaseCAGR, pct2(base.CAGR), facts.UnitPct, res.To, src)
			p.Add(btBaseDiff, pct2(st.CAGR-base.CAGR), facts.UnitPP, res.To, src)
		}
	}
	benchName := b.BenchName
	if benchName == "" {
		benchName = btDefaultBenchName
	}
	beat, lag := 0, 0
	for _, y := range b.Years {
		if y.Bench == nil {
			continue
		}
		if y.Ret > *y.Bench {
			beat++
		} else if y.Ret < *y.Bench {
			lag++
		}
	}
	if beat+lag > 0 {
		p.Add(btBeatYears, float64(beat), "年", res.To, "按自然年对比"+benchName)
		p.Add(btLagYears, float64(lag), "年", res.To, "按自然年对比"+benchName)
	}
	for _, y := range b.Years {
		label := y.Year + " 年"
		if y.Partial {
			label += "（不满一年）"
		}
		p.Add(label+btYearSep+btYearRet, pct2(y.Ret), facts.UnitPct, res.To, src)
		if y.Bench != nil {
			p.Add(label+btYearSep+btYearBench, pct2(*y.Bench), facts.UnitPct, res.To, benchName)
		}
	}
	addReb := func(prefix string, r backtest.Rebalance) {
		head := prefix + "（" + r.Date + " 至 " + r.Until + "）" + btYearSep
		p.Add(head+btPosFrom, pct2(r.From), facts.UnitPct, r.Date, src)
		p.Add(head+btPosTo, pct2(r.To), facts.UnitPct, r.Date, src)
		p.Add(head+btSegRet, pct2(r.Ret), facts.UnitPct, r.Until, src)
		if r.Bench != nil {
			p.Add(head+btSegBench, pct2(*r.Bench), facts.UnitPct, r.Until, benchName)
		}
	}
	for i, r := range b.Top {
		addReb(btRebPrefix+strconv.Itoa(i+1), r)
	}
	if b.Worst != nil {
		addReb(btWorst, *b.Worst)
	}
	p.Note("口径：线上生效参数、回测页默认设置（交易费率 5 个基点、下一交易日收盘成交、空仓不计息、基准为" + benchName + "）；调仓指目标仓位相对上次调仓变动 ≥5 个百分点，“之后策略收益”是到下一次调仓为止这段持有期的净值涨跌")
	return p
}

type btSeg struct {
	label                string
	from, to, ret, bench *facts.Fact
	date, until          string
}

// backtestExplainRule 是“回测收益解释”的规则模板（纯函数，单测覆盖）：结论 + 按年 + 贡献最大的调仓 + 拖累最大的一次。
func backtestExplainRule(p *facts.Pack) string {
	plain := map[string]facts.Fact{}
	type yearRow struct {
		year       string
		partial    bool
		ret, bench *facts.Fact
	}
	var years []*yearRow
	yearIdx := map[string]*yearRow{}
	var segs []*btSeg
	segIdx := map[string]*btSeg{}
	for i := range p.Facts {
		f := p.Facts[i]
		head, field, ok := strings.Cut(f.Label, btYearSep)
		if !ok {
			plain[f.Label] = f
			continue
		}
		if strings.HasPrefix(head, btRebPrefix) || strings.HasPrefix(head, btWorst) {
			seg := segIdx[head]
			if seg == nil {
				seg = &btSeg{label: head}
				if l, rest, ok := strings.Cut(head, "（"); ok {
					seg.label = l
					seg.date, seg.until, _ = strings.Cut(strings.TrimSuffix(rest, "）"), " 至 ")
				}
				segIdx[head] = seg
				segs = append(segs, seg)
			}
			switch field {
			case btPosFrom:
				seg.from = &f
			case btPosTo:
				seg.to = &f
			case btSegRet:
				seg.ret = &f
			case btSegBench:
				seg.bench = &f
			}
			continue
		}
		y := yearIdx[head]
		if y == nil {
			y = &yearRow{year: strings.TrimSuffix(strings.TrimSuffix(head, "（不满一年）"), " 年"), partial: strings.HasSuffix(head, "（不满一年）")}
			yearIdx[head] = y
			years = append(years, y)
		}
		switch field {
		case btYearRet:
			y.ret = &f
		case btYearBench:
			y.bench = &f
		}
	}
	strat, ok := plain["策略"]
	cagr, okC := plain[btCAGR]
	if !ok || !okC {
		return "结论：这次回测还没有可解释的结果。"
	}
	name := strat.Text
	if i := strings.Index(name, "」"); i >= 0 {
		name = name[:i+len("」")]
	}
	var head strings.Builder
	head.WriteString("结论：" + name)
	if span, ok := plain["回测区间"]; ok {
		from, to, _ := strings.Cut(span.Text, " 至 ")
		if len(from) >= 4 && len(to) >= 4 {
			head.WriteString(" " + from[:4] + " 年至 " + to[:4] + " 年，")
		}
	}
	head.WriteString("年化 " + facts.Pct(cagr.Value) + stratCite(cagr))
	if diff, ok := plain[btBaseDiff]; ok {
		base := "对照"
		if b, ok := plain["对照"]; ok {
			if i := strings.Index(b.Text, "」"); i >= 0 {
				base = b.Text[:i+len("」")]
			}
		}
		switch {
		case diff.Value >= 0.05:
			head.WriteString("，比" + base + "多 " + facts.Signed(diff.Value, 1)[1:] + " 个百分点" + stratCite(diff))
		case diff.Value <= -0.05:
			head.WriteString("，比" + base + "少 " + facts.Signed(diff.Value, 1)[len("−"):] + " 个百分点" + stratCite(diff))
		default:
			head.WriteString("，和" + base + "差不多" + stratCite(diff))
		}
	}
	if dd, ok := plain[btMaxDD]; ok {
		head.WriteString("，最大回撤 " + facts.Pct(dd.Value) + stratCite(dd))
	}
	head.WriteString("。")
	lines := []string{head.String()}

	// 按年：最好与最差的一年（只比整年），以及跑赢 / 跑输基准的年数。
	var best, worst *yearRow
	for _, y := range years {
		if y.ret == nil || y.partial {
			continue
		}
		if best == nil || y.ret.Value > best.ret.Value {
			best = y
		}
		if worst == nil || y.ret.Value < worst.ret.Value {
			worst = y
		}
	}
	if best != nil {
		yearText := func(y *yearRow) string {
			s := y.year + " 年 " + facts.Pct(y.ret.Value) + stratCite(*y.ret)
			if y.bench != nil {
				s += "（基准 " + facts.Pct(y.bench.Value) + stratCite(*y.bench) + "）"
			}
			return s
		}
		line := "- 按年看：最好的是 " + yearText(best)
		if worst != nil && worst != best {
			line += "，最差的是 " + yearText(worst)
		}
		beat, ok1 := plain[btBeatYears]
		lag, ok2 := plain[btLagYears]
		if ok1 && ok2 {
			line += "；跑赢基准 " + facts.Count(beat.Value) + " 年" + stratCite(beat) + "、跑输 " + facts.Count(lag.Value) + " 年" + stratCite(lag)
		}
		lines = append(lines, line+"。")
	}

	segText := func(s *btSeg) string {
		out := s.date + " "
		if s.from != nil && s.to != nil {
			out += "仓位 " + facts.Count(s.from.Value) + "%" + stratCite(*s.from) + " → " + facts.Count(s.to.Value) + "%" + stratCite(*s.to) + "，"
		}
		out += "持有到 " + s.until + " 策略 " + facts.Pct(s.ret.Value) + stratCite(*s.ret)
		if s.bench != nil {
			out += "（同期基准 " + facts.Pct(s.bench.Value) + stratCite(*s.bench) + "）"
		}
		return out
	}
	var top []string
	var drag *btSeg
	for _, s := range segs {
		if s.ret == nil {
			continue
		}
		if s.label == btWorst {
			drag = s
			continue
		}
		top = append(top, segText(s))
	}
	if len(top) > 0 {
		lines = append(lines, "- 贡献最大的调仓："+strings.Join(top, "；")+"。")
	} else if sw, ok := plain[btSwitches]; ok && sw.Value <= 1 {
		lines = append(lines, "- 整段只建仓一次、没有再调仓"+stratCite(sw)+"，收益完全跟着指数走。")
	}
	if drag != nil {
		lines = append(lines, "- 拖累最大的一次："+segText(drag)+"。")
	}
	if exp, ok := plain[btExposure]; ok {
		line := "- 平均仓位 " + facts.Count(exp.Value) + "%" + stratCite(exp)
		if sw, ok := plain[btSwitches]; ok {
			line += "，目标仓位变动 " + facts.Count(sw.Value) + " 次" + stratCite(sw)
		}
		lines = append(lines, line+"。")
	}
	return strings.Join(lines, "\n")
}
