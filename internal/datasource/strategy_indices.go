package datasource

import "strings"

type StrategyIndex struct {
	Code   string           `json:"code"`
	Name   string           `json:"name"`
	Global *GlobalMarketDef `json:"-"`
}

func StrategyIndices() []StrategyIndex {
	out := make([]StrategyIndex, 0, len(MajorIndices)+len(GlobalMarkets))
	for _, d := range MajorIndices {
		out = append(out, StrategyIndex{Code: d.Code, Name: d.Name})
	}
	for _, d := range GlobalMarkets {
		out = append(out, StrategyIndex{Code: "global:" + d.Code, Name: d.Name, Global: &d})
	}
	return out
}

func LookupStrategyIndex(code string) (StrategyIndex, bool) {
	if global, ok := strings.CutPrefix(code, "global:"); ok {
		for _, d := range GlobalMarkets {
			if d.Code == global {
				return StrategyIndex{Code: code, Name: d.Name, Global: &d}, true
			}
		}
		return StrategyIndex{}, false
	}
	for _, d := range MajorIndices {
		if d.Code == code {
			return StrategyIndex{Code: code, Name: d.Name}, true
		}
	}
	return StrategyIndex{}, false
}
