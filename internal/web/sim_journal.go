package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"market-thermometer/internal/job"
	"market-thermometer/internal/market"
)

func (s *Server) simJournalStats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		writeErr(w, http.StatusNotFound, "账户不存在")
		return
	}
	stats, err := job.LoadSimJournal(r.Context(), s.store, s.hub, market.CN, id, s.now())
	if !s.simErr(w, err) {
		writeJSON(w, http.StatusOK, stats)
	}
}

func (s *Server) updateSimOrderReview(w http.ResponseWriter, r *http.Request) {
	id, accountOK := pathID(r, "id")
	oid, orderOK := pathID(r, "oid")
	if !accountOK || !orderOK {
		writeErr(w, http.StatusNotFound, "已成交委托不存在")
		return
	}
	var req struct {
		Tags *[]string `json:"tags"`
		Note *string   `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.Tags == nil && req.Note == nil) {
		writeErr(w, http.StatusBadRequest, "请提供复盘标签或心得")
		return
	}
	var tags *string
	if req.Tags != nil {
		if len(*req.Tags) > 8 {
			writeErr(w, http.StatusBadRequest, "最多填写 8 个标签")
			return
		}
		unique := map[string]bool{}
		var cleaned []string
		for _, item := range *req.Tags {
			tag := strings.TrimSpace(item)
			if tag == "" || utf8.RuneCountInString(tag) > 24 || strings.ContainsAny(tag, ",，\r\n") {
				writeErr(w, http.StatusBadRequest, "每个标签须为 1–24 个字符，不能包含逗号或换行")
				return
			}
			if !unique[tag] {
				unique[tag] = true
				cleaned = append(cleaned, tag)
			}
		}
		tags = new(strings.Join(cleaned, ","))
	}
	if req.Note != nil {
		*req.Note = strings.TrimSpace(*req.Note)
		if utf8.RuneCountInString(*req.Note) > 2000 {
			writeErr(w, http.StatusBadRequest, "复盘心得最多 2,000 个字符")
			return
		}
	}
	err := s.store.UpdateSimOrderReview(r.Context(), id, oid, tags, req.Note)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, http.StatusNotFound, "已成交委托不存在")
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
