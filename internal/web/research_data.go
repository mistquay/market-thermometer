package web

import (
	"net/http"
	"regexp"
	"time"

	"market-thermometer/internal/job"
)

var sixDigits = regexp.MustCompile(`^[0-9]{6}$`)

// stockResearchExt：GET /api/securities/{kind}/{code}/research-ext?parts=cyq,reports,qa,lhb,announcements（P10-A3，鉴权只读）。
// 默认只返回本地 CYQ（零外部请求）；各部分独立超时与容错，失败返回 available:false。
func (s *Server) stockResearchExt(w http.ResponseWriter, r *http.Request) {
	if s.opt.Research == nil {
		writeErr(w, http.StatusServiceUnavailable, "投研扩展数据未启用")
		return
	}
	kind, code := r.PathValue("kind"), r.PathValue("code")
	if kind != "stock" || !sixDigits.MatchString(code) {
		writeErr(w, http.StatusBadRequest, "仅支持 6 位 A 股个股代码")
		return
	}
	parts, err := job.ParseResearchParts(r.URL.Query().Get("parts"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "parts": s.opt.Research.StockExt(r.Context(), code, parts)})
}

// macroCN：GET /api/macro/cn（社融 / PMI / LPR / 中债国债曲线，日级缓存，各项独立 available）。
func (s *Server) macroCN(w http.ResponseWriter, r *http.Request) {
	if s.opt.Research == nil {
		writeErr(w, http.StatusServiceUnavailable, "宏观数据未启用")
		return
	}
	writeJSON(w, http.StatusOK, s.opt.Research.Macro(r.Context()))
}

// dragonTiger：GET /api/market/dragon-tiger?date=YYYY-MM-DD（全市场龙虎榜；空为最新已定稿日，当日为空回退一个交易日）。
func (s *Server) dragonTiger(w http.ResponseWriter, r *http.Request) {
	if s.opt.Research == nil {
		writeErr(w, http.StatusServiceUnavailable, "龙虎榜数据未启用")
		return
	}
	date := r.URL.Query().Get("date")
	if date != "" {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			writeErr(w, http.StatusBadRequest, "date 须为 YYYY-MM-DD")
			return
		}
	}
	writeJSON(w, http.StatusOK, s.opt.Research.DragonTiger(r.Context(), date))
}
