package web

import (
	"net/http"
	"strings"
	"testing"

	"market-thermometer/internal/ai/facts"
	"market-thermometer/internal/ai/insight"
	"market-thermometer/internal/backtest"
)

// stratSampleTrack：仓位建议回测跑输、一个选股方案回测跑赢但上线样本不够、资讯上线后跑输，其余样本不足。
func stratSampleTrack() trackOverviewResponse {
	row := func(label, tier, reason string) trackOverviewRow {
		return trackOverviewRow{Label: label, Tier: tier, TierReason: reason}
	}
	pos := row("仓位建议", tierAvoid, "回测跑输基线")
	pos.Backtest = trackOverviewStats{Available: true, Excess: f64(-0.026), ExcessOf: "年化，对买入持有", From: "2014-01-02", To: "2026-12-10"}
	pos.LiveCount = 18
	timing := row("择时信号", tierWatch, "还没有足够样本")
	low := row("估值在自己 5 年低位", tierWatch, "回测跑赢，上线样本还不够")
	low.Backtest = trackOverviewStats{Available: true, Excess: f64(0.031), ExcessOf: "年化，对沪深300"}
	low.LiveCount = 6
	big := row("大盘价值", tierAvoid, "回测跑输基线")
	big.Backtest = trackOverviewStats{Available: true, Excess: f64(-0.012), ExcessOf: "年化，对沪深300"}
	news := row("重要资讯", tierAvoid, "上线以来平均跑输")
	news.Sufficient, news.LiveCount = true, 240
	news.Live = trackOverviewStats{Available: true, Excess: f64(-0.004), ExcessOf: "20 日平均超额"}
	alert := row("价格告警", tierWatch, "还没有足够样本")
	rows := []trackOverviewRow{pos, timing, low, big, news, alert}
	counts := map[string]int{tierTrust: 0, tierWatch: 3, tierAvoid: 3}
	return trackOverviewResponse{Horizon: 20, MinSamples: 30, Rows: rows, Counts: counts}
}

// 规则版自己的数字必须能通过引用核对器（与 AI 版同一把尺子）。
func stratAssertCitesClean(t *testing.T, text string, p *facts.Pack) {
	t.Helper()
	res := facts.Cite(text, p, facts.Options{})
	if res.Voided || len(res.Removed) > 0 {
		t.Fatalf("rule text fails citation check: %+v\n%s", res.Removed, text)
	}
}

func TestTrackOverviewRuleTemplate(t *testing.T) {
	p := trackOverviewFacts(stratSampleTrack(), "2026-12-11")
	text := trackOverviewRule(p)
	for _, want := range []string{
		"结论：6 类信号[F1]里值得信 0 类[F2]、待观察 3 类[F3]、不建议参考 3 类[F4]。",
		"- 唯一跑赢基线的是「估值在自己 5 年低位」（回测超额 +3.1 个百分点[",
		"上线样本还不够）。",
		"- 跑输基线的：「仓位建议」（回测超额 −2.6 个百分点[",
		"「大盘价值」（回测超额 −1.2 个百分点[",
		"「重要资讯」（上线后超额 −0.4 个百分点[",
		"满 30 次[F6]到期才给上线比率，目前够数的有 1 类[F5]",
		"还在累计的里面最多的是「仓位建议」，已累计 18 次[",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rule text missing %q:\n%s", want, text)
		}
	}
	// 跑输按差得最多的排在前面。
	if strings.Index(text, "「仓位建议」（回测超额") > strings.Index(text, "「大盘价值」（回测超额") {
		t.Fatalf("lagging rows not sorted by gap:\n%s", text)
	}
	stratAssertCitesClean(t, text, p)
}

func TestTrackOverviewRuleNothingBeatsBaseline(t *testing.T) {
	data := stratSampleTrack()
	data.Rows[2].Backtest = trackOverviewStats{Note: "还没算过"}
	text := trackOverviewRule(trackOverviewFacts(data, "2026-12-11"))
	if !strings.Contains(text, "- 目前没有一类信号在回测或上线后跑赢基线") {
		t.Fatalf("rule text = %s", text)
	}
	// 回测跑赢但上线后跑输的信号不能说成“跑赢基线”。
	data.Rows[4].Backtest = trackOverviewStats{Available: true, Excess: f64(0.02), ExcessOf: "年化"}
	text = trackOverviewRule(trackOverviewFacts(data, "2026-12-11"))
	if strings.Contains(text, "跑赢基线的是「重要资讯」") || !strings.Contains(text, "「重要资讯」（上线后超额 −0.4 个百分点") {
		t.Fatalf("mixed row = %s", text)
	}
}

func TestTrackOverviewFactsEmpty(t *testing.T) {
	p := trackOverviewFacts(trackOverviewResponse{Horizon: 20}, "2026-12-11")
	if !p.Empty || p.Reason == "" {
		t.Fatalf("empty pack = %+v", p)
	}
}

// stratSampleThermo：三年、三个策略；分层持仓先半仓、再满仓、最后两成仓。
func stratSampleThermo() backtest.Result {
	var dates []string
	for _, y := range []string{"2021", "2022", "2023"} {
		for i := 0; i < 240; i++ {
			dates = append(dates, y+"-"+stratDayPad(1+i/20)+"-"+stratDayPad(1+i%20))
		}
	}
	n := len(dates)
	posL := make([]float64, n)
	posV := make([]float64, n)
	ones := make([]float64, n)
	for i := range n {
		switch {
		case i < 200:
			posL[i] = 0.5
		case i < 300:
			posL[i] = 1
		default:
			posL[i] = 0.2
		}
		posV[i], ones[i] = 0.6, 1
	}
	hold := make([]float64, n)
	layered := make([]float64, n)
	valuation := make([]float64, n)
	hold[0], layered[0], valuation[0] = 1, 1, 1
	for i := 1; i < n; i++ {
		r := 0.001 // 2021 年涨
		if i >= 240 && i < 480 {
			r = -0.0012 // 2022 年跌
		} else if i >= 480 {
			r = 0.0006
		}
		lagged := posL[max(0, i-2)] // 下一交易日收盘成交：第 i 天的涨跌由第 i−2 天收盘后的目标仓位承担
		hold[i] = hold[i-1] * (1 + r)
		layered[i] = layered[i-1] * (1 + lagged*r)
		valuation[i] = valuation[i-1] * (1 + 0.6*r)
	}
	mk := func(name, label string, eq, pos []float64, cagr, maxDD float64) backtest.Strategy {
		return backtest.Strategy{Name: name, Label: label, Equity: eq, Position: pos, CAGR: cagr, MaxDD: maxDD, TotalRet: eq[n-1] - 1, Exposure: 0.42}
	}
	return backtest.Result{
		Config: backtest.Config{ExecLag: 1}, From: dates[0], To: dates[n-1], Days: n, Dates: dates,
		Strategies: []backtest.Strategy{
			mk("layered", "估值底仓 + 温度计加减仓", layered, posL, 0.036, -0.238),
			mk("valuation", "估值档持仓（便宜买、昂贵卖）", valuation, posV, 0.062, -0.18),
			mk("hold", "买入持有", hold, ones, 0.05, -0.30),
		},
	}
}

func TestBacktestBreakdownsUseHoldAsBenchmark(t *testing.T) {
	res := stratSampleThermo()
	br := backtestBreakdowns(res)
	b := br["layered"]
	if b.BenchName != btDefaultBenchName || len(b.Years) != 3 || b.Years[0].Bench == nil || b.Rebalances != 3 {
		t.Fatalf("layered breakdown = %+v", b)
	}
	if hold := br["hold"]; hold.Rebalances != 1 || hold.Worst != nil {
		t.Fatalf("hold breakdown = %+v", hold)
	}
	res.Benchmark, res.BenchmarkName = res.Strategies[2].Equity, "沪深300全收益指数"
	if b := backtestBreakdowns(res)["layered"]; b.BenchName != "沪深300全收益指数" {
		t.Fatalf("total-return benchmark not used: %+v", b.BenchName)
	}
}

func TestBacktestExplainRuleTemplate(t *testing.T) {
	res := stratSampleThermo()
	p := backtestExplainFacts(res, backtestBreakdowns(res), "layered")
	if p.Empty {
		t.Fatalf("pack empty: %s", p.Reason)
	}
	text := backtestExplainRule(p)
	for _, want := range []string{
		"结论：「分层持仓」 2021 年至 2023 年，年化 +3.60%[",
		"比「纯估值档」少 2.6 个百分点[",
		"最大回撤 −23.80%[",
		"- 按年看：最好的是 2021 年",
		"最差的是 2022 年",
		"- 贡献最大的调仓：",
		"- 拖累最大的一次：",
		"- 平均仓位 42%[",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rule text missing %q:\n%s", want, text)
		}
	}
	stratAssertCitesClean(t, text, p)

	// 买入持有没有对照、只建仓一次。
	hold := backtestExplainRule(backtestExplainFacts(res, backtestBreakdowns(res), "hold"))
	if strings.Contains(hold, "比「") || !strings.Contains(hold, "结论：「买入持有」") {
		t.Fatalf("hold rule = %s", hold)
	}
	if p := backtestExplainFacts(res, backtestBreakdowns(res), "ma200"); !p.Empty {
		t.Fatal("strategy missing from result must give an empty pack")
	}
}

func TestStrategyInsightEndpoints(t *testing.T) {
	h, _ := newTestServerStore(t)
	ck := testAdminCookies(t, h)
	// 空库：战绩表有行（全部待观察），没配模型时直接给规则摘要。
	in := decodeInsight(t, h, ck, http.MethodGet, "/api/ai/insight?kind=track_overview&subject=20", "")
	if in.Empty || in.Mode != insight.ModeRule || in.Fallback != insight.FallbackNotConfigured || !strings.Contains(in.Headline, "类信号") {
		t.Fatalf("track insight = %+v", in)
	}
	if len(in.Facts) == 0 || len(in.Cites) == 0 {
		t.Fatalf("track insight should carry cited facts: %+v", in)
	}
	// 空库：温度计回测没有数据，如实说明，不拼规则句。
	in = decodeInsight(t, h, ck, http.MethodGet, "/api/ai/insight?kind=backtest_explain&subject=layered", "")
	if !in.Empty || in.Reason == "" {
		t.Fatalf("backtest insight on empty store = %+v", in)
	}
	for _, bad := range []string{"/api/ai/insight?kind=track_overview&subject=7", "/api/ai/insight?kind=backtest_explain&subject=nope"} {
		if w := do(h, http.MethodGet, bad, "", ck, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: HTTP %d", bad, w.Code)
		}
	}
}

func stratDayPad(n int) string {
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
