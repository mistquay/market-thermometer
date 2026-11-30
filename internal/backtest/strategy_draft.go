package backtest

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type StrategyDraft struct {
	BuyLogic      string       `json:"buyLogic"`
	BuyRules      []CustomRule `json:"buyRules"`
	SellLogic     string       `json:"sellLogic"`
	SellRules     []CustomRule `json:"sellRules"`
	StopLossPct   float64      `json:"stopLossPct"`
	TakeProfitPct float64      `json:"takeProfitPct"`
	TrailingPct   float64      `json:"trailingPct"`
}

var (
	draftParts     = regexp.MustCompile(`[，,；;。\n]+`)
	draftMA        = regexp.MustCompile(`(?i)(?:MA|均线)(\d{1,3})\s*(上穿|下穿|金叉|死叉)\s*(?:MA|均线)(\d{1,3})`)
	draftPriceMA   = regexp.MustCompile(`(?i)(?:价格|收盘价|收盘)?\s*(站上|跌破|上穿|下穿)\s*(?:MA|均线)(\d{1,3})`)
	draftThreshold = regexp.MustCompile(`(?i)(大盘温度|温度|估值分位|RSI\s*\d*|PE(?:\(TTM\))?|PB|ROE|股息率|净利润同比|资产负债率|负债率)\s*(不高于|不低于|大于等于|小于等于|大于|小于|高于|低于|达到|超过|>=|<=|≥|≤|>|<)\s*(-?\d+(?:\.\d+)?)`)
	draftRisk      = regexp.MustCompile(`(移动止盈|固定止盈|固定止损|止盈|止损)\s*(?:为|设为|=)?\s*(\d+(?:\.\d+)?)\s*%`)
	draftNoise     = regexp.MustCompile(`(?:买入|加仓|卖出|减仓|清仓|同时|并且|或者|满足|各条件|当前|当|若|则|就|时|且|和|并|或|[\s%°，。！？：:、])`)
)

func ParseStrategyDraft(text string) (StrategyDraft, error) {
	out := StrategyDraft{BuyLogic: "and", SellLogic: "or", BuyRules: []CustomRule{}, SellRules: []CustomRule{}}
	for _, raw := range draftParts.Split(strings.TrimSpace(text), -1) {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		for _, match := range draftRisk.FindAllStringSubmatch(part, -1) {
			value, _ := strconv.ParseFloat(match[2], 64)
			switch match[1] {
			case "移动止盈":
				out.TrailingPct = value
			case "止盈", "固定止盈":
				out.TakeProfitPct = value
			case "止损", "固定止损":
				out.StopLossPct = value
			}
		}
		part = strings.TrimSpace(draftRisk.ReplaceAllString(part, ""))
		if part == "" {
			continue
		}
		buy := strings.Contains(part, "买入") || strings.Contains(part, "加仓")
		sell := strings.Contains(part, "卖出") || strings.Contains(part, "减仓") || strings.Contains(part, "清仓")
		if buy == sell {
			return out, fmt.Errorf("请为这段条件指定买入或卖出：%s", part)
		}
		rules := draftRules(part)
		remaining := draftMA.ReplaceAllString(part, "")
		remaining = draftPriceMA.ReplaceAllString(remaining, "")
		remaining = draftThreshold.ReplaceAllString(remaining, "")
		if len(rules) == 0 || draftNoise.ReplaceAllString(remaining, "") != "" {
			return out, fmt.Errorf("无法完整识别条件：%s", part)
		}
		if buy {
			out.BuyRules = append(out.BuyRules, rules...)
			if strings.Contains(part, "或") {
				out.BuyLogic = "or"
			}
		} else {
			out.SellRules = append(out.SellRules, rules...)
			if strings.Contains(part, "且") {
				out.SellLogic = "and"
			}
		}
	}
	return out, ValidateStrategyDraft(out)
}

func draftRules(part string) []CustomRule {
	var out []CustomRule
	remaining := draftMA.ReplaceAllStringFunc(part, func(value string) string {
		match := draftMA.FindStringSubmatch(value)
		fast, _ := strconv.Atoi(match[1])
		slow, _ := strconv.Atoi(match[3])
		op := "cross_up"
		if match[2] == "下穿" || match[2] == "死叉" {
			op = "cross_down"
		}
		out = append(out, CustomRule{Type: "ma_cross", Op: op, Param1: fast, Param2: slow})
		return ""
	})
	for _, match := range draftPriceMA.FindAllStringSubmatch(remaining, -1) {
		period, _ := strconv.Atoi(match[2])
		op := map[string]string{"站上": "gt", "跌破": "lt", "上穿": "cross_up", "下穿": "cross_down"}[match[1]]
		out = append(out, CustomRule{Type: "price_ma", Op: op, Param1: period})
	}
	for _, match := range draftThreshold.FindAllStringSubmatch(remaining, -1) {
		value, _ := strconv.ParseFloat(match[3], 64)
		key := strings.ToUpper(strings.TrimSpace(match[1]))
		op := map[string]string{"≥": "gte", ">=": "gte", "不低于": "gte", "大于等于": "gte", "达到": "gte", "≤": "lte", "<=": "lte", "不高于": "lte", "小于等于": "lte", ">": "gt", "大于": "gt", "高于": "gt", "超过": "gt", "<": "lt", "小于": "lt", "低于": "lt"}[match[2]]
		rule := CustomRule{Op: op, Value: value}
		if strings.HasPrefix(key, "RSI") {
			rule.Type = "rsi"
			period, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(key, "RSI")))
			rule.Param1 = period
			if period == 0 {
				rule.Param1 = 14
			}
		} else {
			rule.Type = map[string]string{"温度": "thermo", "大盘温度": "thermo", "估值分位": "valuation", "PE": "pe", "PE(TTM)": "pe", "PB": "pb", "ROE": "roe", "股息率": "div_yield", "净利润同比": "profit_yoy", "资产负债率": "debt_ratio", "负债率": "debt_ratio"}[key]
		}
		out = append(out, rule)
	}
	return out
}

func ValidateStrategyDraft(d StrategyDraft) error {
	if len(d.BuyRules) < 1 || len(d.BuyRules) > 12 || len(d.SellRules) > 12 || (len(d.SellRules) == 0 && d.StopLossPct == 0 && d.TakeProfitPct == 0 && d.TrailingPct == 0) {
		return fmt.Errorf("草稿需要买入规则及卖出规则或止盈止损")
	}
	if !slices.Contains([]string{"and", "or"}, d.BuyLogic) || !slices.Contains([]string{"and", "or"}, d.SellLogic) {
		return fmt.Errorf("草稿逻辑须为 and 或 or")
	}
	for _, risk := range []float64{d.StopLossPct, d.TakeProfitPct, d.TrailingPct} {
		if !finiteDraftValue(risk) || risk < 0 || risk > 300 {
			return fmt.Errorf("止盈止损百分比超出范围")
		}
	}
	for _, set := range [][]CustomRule{d.BuyRules, d.SellRules} {
		for _, r := range set {
			if !slices.Contains([]string{"ma_cross", "price_ma", "rsi", "macd", "boll", "roc", "bias", "kdj", "drawdown", "breakout", "vol_ratio", "atr_pct", "thermo", "valuation", "pe", "pb", "roe", "div_yield", "profit_yoy", "debt_ratio"}, r.Type) ||
				!slices.Contains([]string{"gt", "gte", "lt", "lte", "cross_up", "cross_down"}, r.Op) || !finiteDraftValue(r.Value) || r.Param1 < 0 || r.Param1 > 500 || r.Param2 < 0 || r.Param2 > 500 {
				return fmt.Errorf("草稿包含不支持的指标、比较符或周期")
			}
		}
	}
	return nil
}

func finiteDraftValue(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
