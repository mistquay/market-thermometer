package web

import (
	"errors"
	"net/http"

	"market-thermometer/internal/job"
)

// X3 单一交易所历史回填 REST：POST 启动（全局唯一，忙时 409）、GET 状态、DELETE 取消。
// 鉴权与 CSRF 与其他 /api POST 一致（s.auth + guard sameOrigin）。

func (s *Server) cryptoBackfillStart(w http.ResponseWriter, r *http.Request) {
	var req job.BackfillRequest
	if !decodeJSON(w, r, &req, 4<<10) {
		return
	}
	if err := s.opt.Crypto.ValidateBackfill(req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.opt.Crypto.StartBackfill(req); err != nil {
		if errors.Is(err, job.ErrBackfillBusy) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.opt.Crypto.BackfillState())
}

func (s *Server) cryptoBackfillStatus(w http.ResponseWriter, r *http.Request) {
	st := s.opt.Crypto.BackfillState()
	if st.State == "" {
		st.State = "idle"
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) cryptoBackfillCancel(w http.ResponseWriter, r *http.Request) {
	if !s.opt.Crypto.CancelBackfill() {
		writeErr(w, http.StatusConflict, "没有正在进行的回填任务")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
