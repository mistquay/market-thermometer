// Package screen 定义选股器筛选条件（选股页查询参数、多因子回测 spec.screen 与 MCP 工具共用）。
// 这里只放条件本身与解析 / 校验；按条件过滤 store.ScreenerRow 的实现在 store.ScreenerMatcher，
// 选股页与多因子回测共用同一份过滤逻辑。
package screen

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Filter 是选股器筛选条件；JSON 键名与选股页查询参数一致，数值为 nil 表示不限。
type Filter struct {
	Kind             string   `json:"kind,omitempty"` // stock | fund | all（多因子回测只覆盖股票）
	Q                string   `json:"q,omitempty"`    // 代码 / 名称关键字
	PEMin            *float64 `json:"peMin,omitempty"`
	PEMax            *float64 `json:"peMax,omitempty"`
	PBMin            *float64 `json:"pbMin,omitempty"`
	PBMax            *float64 `json:"pbMax,omitempty"`
	PEPctMax         *float64 `json:"pePctMax,omitempty"` // 近 5 年 PE 分位上限（0–100）
	PBPctMax         *float64 `json:"pbPctMax,omitempty"`
	MVMin            *float64 `json:"mvMin,omitempty"` // 总市值（亿元）
	MVMax            *float64 `json:"mvMax,omitempty"`
	AmtMin           *float64 `json:"amtMin,omitempty"`   // 当日成交额下限（万元）
	Ret20Min         *float64 `json:"ret20Min,omitempty"` // 前 20 日涨跌（%）
	Ret20Max         *float64 `json:"ret20Max,omitempty"`
	ROEMin           *float64 `json:"roeMin,omitempty"`
	DivYieldMin      *float64 `json:"divYieldMin,omitempty"`
	ProfitYoYMin     *float64 `json:"profitYoYMin,omitempty"`
	DebtRatioMax     *float64 `json:"debtRatioMax,omitempty"`
	Vol20Max         *float64 `json:"vol20Max,omitempty"`
	AboveMA200       string   `json:"aboveMa200,omitempty"` // "" | "1" 站上 | "0" 位于下方
	Watched          bool     `json:"watched,omitempty"`    // 仅看自选
	Industry         string   `json:"industry,omitempty"`   // 通达信行业代码或名称
	Board            string   `json:"board,omitempty"`      // 通达信行业 / 概念板块代码或名称
	IndustryPEPctMax *float64 `json:"industryPePctMax,omitempty"`
}

// FromQuery 按选股页查询参数解析条件；无法解析的数值视为不限（与选股页既有行为一致）。
func FromQuery(q url.Values) Filter {
	f := Filter{
		Kind:       q.Get("kind"),
		Q:          strings.TrimSpace(q.Get("q")),
		AboveMA200: q.Get("aboveMa200"),
		Watched:    q.Get("watched") == "1",
		Industry:   strings.TrimSpace(q.Get("industry")),
		Board:      strings.TrimSpace(q.Get("board")),
	}
	for key, dst := range f.numbers() {
		*dst = optFloat(q.Get(key))
	}
	return f
}

// numbers 返回各数值条件的查询键与字段地址。
func (f *Filter) numbers() map[string]**float64 {
	return map[string]**float64{
		"peMin": &f.PEMin, "peMax": &f.PEMax, "pbMin": &f.PBMin, "pbMax": &f.PBMax,
		"pePctMax": &f.PEPctMax, "pbPctMax": &f.PBPctMax, "mvMin": &f.MVMin, "mvMax": &f.MVMax,
		"amtMin": &f.AmtMin, "ret20Min": &f.Ret20Min, "ret20Max": &f.Ret20Max,
		"roeMin": &f.ROEMin, "divYieldMin": &f.DivYieldMin, "profitYoYMin": &f.ProfitYoYMin,
		"debtRatioMax": &f.DebtRatioMax, "vol20Max": &f.Vol20Max, "industryPePctMax": &f.IndustryPEPctMax,
	}
}

func optFloat(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

// Active 报告是否设置了任何筛选条件（证券类别本身不算条件）。
func (f *Filter) Active() bool {
	if f == nil {
		return false
	}
	if f.Q != "" || f.AboveMA200 != "" || f.Watched || f.Industry != "" || f.Board != "" {
		return true
	}
	for _, p := range f.numbers() {
		if *p != nil {
			return true
		}
	}
	return false
}

// UsesCurrentState 报告条件是否依赖只有当前值的数据（行业 / 板块成分、自选清单、名称关键字），
// 历史截面上按当前值筛选，存在后视偏差。
func (f *Filter) UsesCurrentState() bool {
	return f != nil && (f.Q != "" || f.Watched || f.Industry != "" || f.Board != "" || f.IndustryPEPctMax != nil)
}

// Validate 校验取值范围并去掉首尾空白（严格校验，供回测与 MCP 使用；选股页查询参数走宽松的 FromQuery）。
func (f *Filter) Validate() error {
	f.Q, f.Industry, f.Board = strings.TrimSpace(f.Q), strings.TrimSpace(f.Industry), strings.TrimSpace(f.Board)
	switch f.Kind {
	case "", "stock", "fund", "all":
	default:
		return errors.New("筛选条件 kind 须为 stock / fund / all")
	}
	switch f.AboveMA200 {
	case "", "1", "0":
	default:
		return errors.New("筛选条件 aboveMa200 须为 \"1\"（站上）或 \"0\"（位于下方）")
	}
	if utf8.RuneCountInString(f.Q) > 40 || utf8.RuneCountInString(f.Industry) > 64 || utf8.RuneCountInString(f.Board) > 64 {
		return errors.New("筛选条件中的关键字或板块名称过长")
	}
	for key, p := range f.numbers() {
		if *p != nil && (math.IsNaN(**p) || math.IsInf(**p, 0)) {
			return errors.New("筛选条件 " + key + " 须为有限数值")
		}
	}
	return nil
}
