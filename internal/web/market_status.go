package web

import (
	"net/http"
	"time"

	ds "market-thermometer/internal/datasource"
)

// marketStatusView 是顶栏“市场状态”（V7，方案 6.2）：交易中 时:分:秒 / 午间休市 / 已收盘 / 休市。
// 时间以服务端为准（前端按 now 与本机时钟的差值走秒），交易日看本地交易日历（含内置节假日）。
type marketStatusView struct {
	Now        string `json:"now"`        // RFC3339，北京时间
	Date       string `json:"date"`       // YYYY-MM-DD，北京时间
	TradingDay bool   `json:"tradingDay"` // 今天是否交易日
	Phase      string `json:"phase"`      // holiday|pre|auction|preopen|open|lunch|closing|closed
	Label      string `json:"label"`      // 白话：盘前 / 集合竞价 / 交易中 / 午间休市 / 已收盘 / 休市
	Live       bool   `json:"live"`       // 连续竞价或收盘集合竞价中（行情在动）
	NextChange string `json:"nextChange"` // 下一次状态切换的时刻（RFC3339）；前端到点重新拉取
}

type marketPhaseSpan struct {
	from, to int // 当天分钟数，左闭右开
	phase    string
	label    string
	live     bool
}

// A 股交易日时段（沪深一致，收盘前 14:57–15:00 为收盘集合竞价）。
var marketPhaseSpans = []marketPhaseSpan{
	{0, 9*60 + 15, "pre", "盘前", false},
	{9*60 + 15, 9*60 + 25, "auction", "集合竞价", false},
	{9*60 + 25, 9*60 + 30, "preopen", "即将开盘", false},
	{9*60 + 30, 11*60 + 30, "open", "交易中", true},
	{11*60 + 30, 13 * 60, "lunch", "午间休市", false},
	{13 * 60, 14*60 + 57, "open", "交易中", true},
	{14*60 + 57, 15 * 60, "closing", "收盘竞价", true},
	{15 * 60, 24 * 60, "closed", "已收盘", false},
}

// marketPhase 按北京时间与是否交易日给出当前状态；非交易日一律“休市”，下一次切换为次日零点。
func marketPhase(now time.Time, tradingDay bool) marketStatusView {
	local := now.In(ds.Shanghai)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, ds.Shanghai)
	view := marketStatusView{Now: local.Format(time.RFC3339), Date: local.Format(time.DateOnly), TradingDay: tradingDay}
	if !tradingDay {
		view.Phase, view.Label = "holiday", "休市"
		view.NextChange = midnight.AddDate(0, 0, 1).Format(time.RFC3339)
		return view
	}
	minute := local.Hour()*60 + local.Minute()
	for _, span := range marketPhaseSpans {
		if minute >= span.from && minute < span.to {
			view.Phase, view.Label, view.Live = span.phase, span.label, span.live
			next := midnight.Add(time.Duration(span.to) * time.Minute)
			if span.to >= 24*60 {
				next = midnight.AddDate(0, 0, 1)
			}
			view.NextChange = next.Format(time.RFC3339)
			break
		}
	}
	return view
}

func (s *Server) marketStatus(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	local := now.In(ds.Shanghai)
	tradingDay := false
	if wd := local.Weekday(); wd != time.Saturday && wd != time.Sunday {
		open, err := s.store.IsTradingDay(r.Context(), local.Format(time.DateOnly))
		// 日历读失败时按工作日处理：顶栏状态只是提示，不能因为它让整页报错。
		tradingDay = open || err != nil
	}
	writeJSON(w, http.StatusOK, marketPhase(now, tradingDay))
}
