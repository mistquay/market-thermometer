package screen

import "net/url"

// Preset 是内置选股方案（与选股页 web/src/Screener.tsx 的 PRESETS 同 id、同条件）。
// 信号战绩按 id 记录每天收盘后的前 N 只，并用多因子截面回测估算历史表现。
type Preset struct {
	ID    string
	Label string
	Query url.Values // 在选股页默认条件（kind=stock、mvMin=50、sort=mv、desc=1）上覆盖
	// Factor 是排序键在多因子截面回测里的近似因子；空表示不支持回测（例如 ETF）。
	Factor string
}

// presetDefaults 与 web/src/screenerFilters.ts 的 SCREENER_INIT 一致（只列非空项）。
var presetDefaults = url.Values{"kind": {"stock"}, "mvMin": {"50"}, "sort": {"mv"}, "desc": {"1"}}

func q(pairs ...string) url.Values {
	out := url.Values{}
	for k, v := range presetDefaults {
		out[k] = append([]string(nil), v...)
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		out.Set(pairs[i], pairs[i+1])
	}
	return out
}

// Presets 是全部内置选股方案。
var Presets = []Preset{
	{ID: "dividend-low-vol", Label: "高股息红利低波", Factor: "dividend",
		Query: q("divYieldMin", "3", "vol20Max", "25", "sort", "divYieldTtm", "desc", "1")},
	{ID: "garp", Label: "GARP 成长价值", Factor: "growth",
		Query: q("roeMin", "10", "profitYoYMin", "10", "peMin", "0", "peMax", "25", "debtRatioMax", "65", "sort", "profitYoY", "desc", "1")},
	{ID: "big-value", Label: "大盘低估值 (市值≥200亿 · PE≤15)", Factor: "value",
		Query: q("kind", "stock", "mvMin", "200", "peMin", "0", "peMax", "15", "sort", "pe", "desc", "0")},
	{ID: "low-pct", Label: "历史低位估值 (5Y PE分位≤20%)", Factor: "value",
		Query: q("kind", "stock", "mvMin", "100", "peMin", "0", "pePctMax", "20", "sort", "pePct", "desc", "0")},
	{ID: "ma200-up", Label: "站上 MA200 强势 (市值≥100亿)", Factor: "momentum",
		Query: q("kind", "stock", "mvMin", "100", "aboveMa200", "1", "sort", "ret20", "desc", "1")},
	{ID: "deep-pb", Label: "深度破净 (PB≤0.8 · PE>0)", Factor: "pb",
		Query: q("kind", "stock", "mvMin", "50", "peMin", "0", "pbMin", "0", "pbMax", "0.8", "sort", "pb", "desc", "0")},
	{ID: "etf-mom", Label: "场内 ETF 动量榜",
		Query: func() url.Values { v := q("kind", "fund", "sort", "ret20", "desc", "1"); v.Del("mvMin"); return v }()},
}

// FindPreset 按 id 查找内置方案。
func FindPreset(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// Filter 返回方案的筛选条件。
func (p Preset) Filter() Filter { return FromQuery(p.Query) }

// Sort 返回排序键与是否降序。
func (p Preset) Sort() (key string, desc bool) {
	return p.Query.Get("sort"), p.Query.Get("desc") != "0"
}
