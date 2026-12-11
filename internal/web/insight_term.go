package web

import (
	"context"
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"market-thermometer/internal/ai/facts"
	"market-thermometer/internal/ai/insight"
	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

// v4 P13：术语“用当前这只举个例子”（方案 8.4 术语就地解释，kind=term_example）。
//
// subject = "<术语键>:<6 位代码>"，术语键与前端 glossary.ts 的键一致，只收下面登记过、能拿到个股数据的术语。
// 事实包只用服务端自己读到的数据（实时报价 + 选股快照的估值行），不接受前端传来的数字；规则版直接复述这些数字。

// InsightLimitTermExample 是“用当前这只举个例子”的默认每日模型调用上限（按需触发，约 1k 输入）。
const InsightLimitTermExample = 30

// 事实标签（规则模板按标签取数）。
const (
	termExName       = "证券"
	termExPrice      = "最新价"
	termExPreClose   = "昨收"
	termExChange     = "今日涨跌幅"
	termExAmount     = "今日成交额"
	termExPE         = "PE(TTM)"
	termExPEPct      = "PE 近 5 年分位"
	termExPEInd      = "PE 行业内分位"
	termExPB         = "PB"
	termExPBPct      = "PB 近 5 年分位"
	termExPBInd      = "PB 行业内分位"
	termExDiv        = "股息率(TTM)"
	termExROE        = "ROE"
	termExTotalMV    = "总市值"
	termExIndustry   = "所属行业"
	termExDistMA200  = "收盘价相对 200 日均线"
	termExScreenDate = "估值数据日期"
)

// termExampleTerms 是支持举例的术语及其要放进事实包的数据（键与前端 glossary.ts 一致）。
var termExampleTerms = map[string]struct {
	Label  string
	Fields []string
}{
	"peTTM":         {"市盈率 PE(TTM)", []string{termExPE, termExPEPct, termExPEInd}},
	"pb":            {"市净率 PB", []string{termExPB, termExPBPct, termExPBInd}},
	"valuationPct":  {"估值分位", []string{termExPE, termExPEPct, termExPB, termExPBPct}},
	"pct5y":         {"5 年分位", []string{termExPE, termExPEPct, termExPB, termExPBPct}},
	"dividendYield": {"股息率", []string{termExDiv, termExPrice}},
	"roe":           {"净资产收益率 ROE", []string{termExROE, termExPB}},
	"totalMv":       {"总市值", []string{termExTotalMV, termExPrice}},
	"prevClose":     {"昨收", []string{termExPreClose, termExPrice, termExChange}},
	"turnoverValue": {"成交额", []string{termExAmount}},
	"movingAverage": {"均线", []string{termExDistMA200, termExPrice}},
	"industry":      {"行业分类", []string{termExIndustry, termExPEInd, termExPBInd}},
}

var termExampleSubject = regexp.MustCompile(`^([A-Za-z0-9]{1,24}):(\d{6})$`)

// parseTermExampleSubject 校验并规范化 subject（术语键:代码）。
func parseTermExampleSubject(v string) (term, code string, err error) {
	m := termExampleSubject.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return "", "", errors.New("举例对象须写成 术语键:6 位代码")
	}
	if _, ok := termExampleTerms[m[1]]; !ok {
		return "", "", errors.New("这个术语暂不支持用个股举例")
	}
	if ds.KindOf(m[2]) == "" {
		return "", "", errors.New("只支持 A 股与场内基金代码")
	}
	return m[1], m[2], nil
}

func init() {
	registerInsightKind(func(s *Server) insight.Kind {
		return insight.Kind{
			Name: "term_example", Label: "术语举例", DailyLimit: InsightLimitTermExample, Refresh: 30 * time.Minute, MaxTokens: 300,
			Instruction: "用事实包里这只证券的数字，给普通投资者举例解释术语（术语名见事实包说明）：先一句话说它现在是多少、处在什么位置，再写 1–2 条要点说明这个数字怎么看；不评价该不该买卖，不给目标价。",
			Subject: func(v string) (string, error) {
				term, code, err := parseTermExampleSubject(v)
				if err != nil {
					return "", err
				}
				return term + ":" + code, nil
			},
			Build: s.termExamplePack,
			Rule:  termExampleRule,
		}
	})
}

// termExamplePack 组“用当前这只举个例子”的事实包：只读实时报价与选股快照（与 AI 工具 get_stock_profile 同源）。
func (s *Server) termExamplePack(ctx context.Context, subject string) (*facts.Pack, error) {
	term, code, err := parseTermExampleSubject(subject)
	if err != nil {
		return nil, err
	}
	spec := termExampleTerms[term]
	p := facts.NewPack("term_example", subject)
	p.Note("要解释的术语：" + spec.Label)
	want := map[string]bool{}
	for _, f := range spec.Fields {
		want[f] = true
	}

	kind := ds.KindOf(code)
	var quote *LiveQuote
	if want[termExPrice] || want[termExPreClose] || want[termExChange] || want[termExAmount] {
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if q, err := s.loadSecurityQuote(qctx, kind, code); err == nil && q.Price > 0 {
			quote = &q
		}
		cancel()
	}
	var row *store.ScreenerRow
	var screenAsOf string
	var screen struct {
		AsOf  string              `json:"asOf"`
		Items []store.ScreenerRow `json:"items"`
	}
	if err := s.innerGET(ctx, s.screener, "/api/screener?kind=all&limit=10&q="+url.QueryEscape(code), nil, &screen); err == nil {
		for i := range screen.Items {
			if screen.Items[i].Code == code {
				row = &screen.Items[i]
				screenAsOf = screen.AsOf
				break
			}
		}
	}
	if quote == nil && row == nil {
		p.Empty, p.Reason = true, "本地还没有 "+code+" 的行情与估值数据，先在数据健康页补齐后再举例"
		return p, nil
	}
	name := code
	if row != nil && row.Name != "" {
		name = row.Name
	} else if quote != nil && quote.Name != "" {
		name = quote.Name
	}
	termExampleFill(p, name, code, quote, row, screenAsOf, want)
	return p, nil
}

// termExampleFill 把报价与估值行按需要的字段写进事实包（纯函数，单测覆盖单位换算）。
func termExampleFill(p *facts.Pack, name, code string, quote *LiveQuote, row *store.ScreenerRow, screenAsOf string, want map[string]bool) {
	p.AddText(termExName, name+"（"+code+"）", "", "")
	if quote != nil {
		asOf := quote.Time
		if asOf == "" {
			asOf = quote.Date
		}
		src := "实时行情"
		if quote.Source != "" {
			src += "（" + quote.Source + "）"
		}
		if want[termExPrice] {
			p.Add(termExPrice, quote.Price, facts.UnitYuan, asOf, src)
		}
		if want[termExPreClose] && quote.PreClose > 0 {
			p.Add(termExPreClose, quote.PreClose, facts.UnitYuan, asOf, src)
		}
		if want[termExChange] && quote.PreClose > 0 {
			p.Add(termExChange, pct2(quote.ChangePct), facts.UnitPct, asOf, src)
		}
		if want[termExAmount] && quote.Amount > 0 {
			p.Add(termExAmount, quote.Amount, facts.UnitYuan, asOf, src)
		}
	} else if want[termExPrice] && row != nil && row.Close > 0 {
		p.Add(termExPrice, row.Close, facts.UnitYuan, row.Date, "本地日线收盘价")
	}
	if row == nil {
		if want[termExPE] || want[termExPB] || want[termExDiv] || want[termExROE] || want[termExTotalMV] || want[termExIndustry] || want[termExDistMA200] {
			p.Note("选股快照里还没有这只的估值数据（新股或数据未同步），估值相关的数字暂缺")
		}
		return
	}
	asOf := screenAsOf
	if asOf == "" {
		asOf = row.Date
	}
	const src = "选股快照（本地日线与财报计算）"
	add := func(field string, v *float64, scale float64, unit string) {
		if want[field] && v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) {
			p.Add(field, math.Round(*v*scale*100)/100, unit, asOf, src)
		}
	}
	add(termExPE, row.PETTM, 1, facts.UnitMultiple)
	add(termExPEPct, row.PEPct5Y, 1, facts.UnitPct)
	add(termExPEInd, row.IndustryPEPct, 1, facts.UnitPct)
	add(termExPB, row.PB, 1, facts.UnitMultiple)
	add(termExPBPct, row.PBPct5Y, 1, facts.UnitPct)
	add(termExPBInd, row.IndustryPBPct, 1, facts.UnitPct)
	add(termExDiv, row.DivYieldTTM, 1, facts.UnitPct)
	add(termExROE, row.ROE, 1, facts.UnitPct)
	add(termExTotalMV, row.TotalMV, 1, facts.UnitYiYuan)
	add(termExDistMA200, row.DistMA200, 100, facts.UnitPct)
	if want[termExIndustry] && row.Industry != "" {
		p.AddText(termExIndustry, row.Industry, asOf, "通达信行业分类")
	}
	if want[termExAmount] && quote == nil && row.Amount != nil && *row.Amount > 0 {
		p.Add(termExAmount, *row.Amount*1e4, facts.UnitYuan, row.Date, src)
	}
	if (want[termExPE] || want[termExPEPct]) && row.PETTM == nil {
		p.Note("这只暂无 PE(TTM)：亏损或财报未披露时市盈率没有意义")
	}
}

// termExampleRule 是“用当前这只举个例子”的规则模板（纯函数，单测覆盖）。
func termExampleRule(p *facts.Pack) string {
	find := func(label string) (facts.Fact, bool) {
		for _, f := range p.Facts {
			if f.Label == label {
				return f, true
			}
		}
		return facts.Fact{}, false
	}
	cite := func(f facts.Fact) string { return "[" + f.ID + "]" }
	num := func(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }
	pctl := func(f facts.Fact) string { return num(f.Value) + "%" + cite(f) }
	// 分位的白话：越低越便宜。
	cheap := func(v float64) string {
		switch {
		case v <= 20:
			return "比过去大多数时候都便宜"
		case v <= 40:
			return "偏便宜"
		case v < 60:
			return "处在中间"
		case v < 80:
			return "偏贵"
		default:
			return "比过去大多数时候都贵"
		}
	}
	name := "这只"
	if f, ok := find(termExName); ok && f.Text != "" {
		name = f.Text
	}
	term := ""
	for _, n := range p.Notes {
		if t, ok := strings.CutPrefix(n, "要解释的术语："); ok {
			term = t
		}
	}
	subjectTerm := ""
	if k, _, ok := strings.Cut(p.Subject, ":"); ok {
		subjectTerm = k
	}

	head := "结论：以 " + name + " 为例，"
	var lines []string
	missing := "暂无数据，换一只有估值数据的股票再看。"
	switch subjectTerm {
	case "peTTM":
		if pe, ok := find(termExPE); ok {
			head += "PE(TTM) 是 " + num(pe.Value) + " 倍" + cite(pe) + "，按现在的利润大约 " + num(pe.Value) + " 年回本。"
			if pct, ok := find(termExPEPct); ok {
				lines = append(lines, "- 和它自己过去 5 年比，分位 "+pctl(pct)+"，"+cheap(pct.Value)+"。")
			}
			if ind, ok := find(termExPEInd); ok {
				lines = append(lines, "- 在同行业里排在 "+pctl(ind)+" 的位置（越低越便宜）。")
			}
		} else {
			head += "PE(TTM) " + missing
		}
	case "pb":
		if pb, ok := find(termExPB); ok {
			head += "PB 是 " + num(pb.Value) + " 倍" + cite(pb) + "，即股价是每股净资产的 " + num(pb.Value) + " 倍。"
			if pb.Value < 1 {
				lines = append(lines, "- 低于 1 倍：股价低于账面净资产。")
			}
			if pct, ok := find(termExPBPct); ok {
				lines = append(lines, "- 和它自己过去 5 年比，分位 "+pctl(pct)+"，"+cheap(pct.Value)+"。")
			}
			if ind, ok := find(termExPBInd); ok {
				lines = append(lines, "- 在同行业里排在 "+pctl(ind)+" 的位置。")
			}
		} else {
			head += "PB " + missing
		}
	case "valuationPct", "pct5y":
		pe, okPE := find(termExPEPct)
		pb, okPB := find(termExPBPct)
		switch {
		case okPE:
			head += "PE 的近 5 年分位是 " + pctl(pe) + "，" + cheap(pe.Value) + "。"
			if v, ok := find(termExPE); ok {
				lines = append(lines, "- 当前 PE(TTM) "+num(v.Value)+" 倍"+cite(v)+"。")
			}
			if okPB {
				lines = append(lines, "- PB 的近 5 年分位是 "+pctl(pb)+"，"+cheap(pb.Value)+"。")
			}
		case okPB:
			head += "PB 的近 5 年分位是 " + pctl(pb) + "，" + cheap(pb.Value) + "。"
		default:
			head += "估值分位 " + missing
		}
	case "dividendYield":
		if d, ok := find(termExDiv); ok {
			head += "股息率是 " + num(d.Value) + "%" + cite(d) + "：按现价买入持有一年，过去一年的分红大约相当于 " + num(d.Value) + "% 的现金回报。"
			if price, ok := find(termExPrice); ok {
				lines = append(lines, "- 现价 "+num(price.Value)+" 元"+cite(price)+"；股价涨了，同样的分红对应的股息率就会变低。")
			}
		} else {
			head += "股息率 " + missing
		}
	case "roe":
		if r, ok := find(termExROE); ok {
			head += "ROE 是 " + num(r.Value) + "%" + cite(r) + "，即股东每投入 100 元一年赚约 " + num(r.Value) + " 元。"
			if r.Value >= 15 {
				lines = append(lines, "- 长期 15% 以上通常算好生意。")
			} else {
				lines = append(lines, "- 低于 15%，赚钱能力一般或偏弱（行业不同标准不同）。")
			}
		} else {
			head += "ROE " + missing
		}
	case "totalMv":
		if mv, ok := find(termExTotalMV); ok {
			head += "总市值是 " + num(mv.Value) + " 亿元" + cite(mv) + "。"
			if price, ok := find(termExPrice); ok {
				lines = append(lines, "- 总市值 = 股价 × 总股本，现价 "+num(price.Value)+" 元"+cite(price)+"。")
			}
		} else {
			head += "总市值 " + missing
		}
	case "prevClose":
		if pc, ok := find(termExPreClose); ok {
			head += "昨收是 " + num(pc.Value) + " 元" + cite(pc) + "。"
			if price, ok := find(termExPrice); ok {
				line := "- 现价 " + num(price.Value) + " 元" + cite(price)
				if chg, ok := find(termExChange); ok {
					line += "，和昨收比 " + facts.Pct(chg.Value) + cite(chg)
				}
				lines = append(lines, line+"：今天的涨跌幅都是和昨收比。")
			}
		} else {
			head += "昨收 " + missing
		}
	case "turnoverValue":
		if a, ok := find(termExAmount); ok {
			head += "今天成交额 " + facts.Money(a.Value) + cite(a) + "。"
			lines = append(lines, "- 和它自己平时比放量还是缩量，比绝对数字更有用。")
		} else {
			head += "成交额 " + missing
		}
	case "movingAverage":
		if d, ok := find(termExDistMA200); ok {
			where := "上方"
			if d.Value < 0 {
				where = "下方"
			}
			head += "收盘价在 200 日均线" + where + " " + strings.TrimLeft(facts.Pct(d.Value), "+−") + cite(d) + "。"
			lines = append(lines, "- 站在长期均线上方通常表示长期趋势偏强，下方偏弱。")
		} else {
			head += "均线位置 " + missing
		}
	case "industry":
		if ind, ok := find(termExIndustry); ok {
			head += "属于“" + ind.Text + "”" + cite(ind) + "。"
			if pe, ok := find(termExPEInd); ok {
				lines = append(lines, "- PE 在同行业里排在 "+pctl(pe)+" 的位置。")
			}
			if pb, ok := find(termExPBInd); ok {
				lines = append(lines, "- PB 在同行业里排在 "+pctl(pb)+" 的位置。")
			}
		} else {
			head += "行业分类 " + missing
		}
	default:
		if term == "" {
			term = "这个术语"
		}
		head += term + " " + missing
	}
	for _, n := range p.Notes {
		if strings.HasPrefix(n, "这只暂无") || strings.HasPrefix(n, "选股快照里还没有") {
			lines = append(lines, "- "+n+"。")
		}
	}
	return strings.Join(append([]string{head}, lines...), "\n")
}
