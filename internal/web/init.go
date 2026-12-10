package web

import (
	"net/http"

	"market-thermometer/internal/job"
)

// initStatus 返回首次初始化的阶段进度（V3）。未接入初始化器时只报告核心历史是否需要初始化。
func (s *Server) initStatus(w http.ResponseWriter, r *http.Request) {
	if s.opt.Init == nil {
		writeJSON(w, http.StatusOK, job.InitStatus{State: job.InitIdle, Phases: []job.InitPhase{}})
		return
	}
	writeJSON(w, http.StatusOK, s.opt.Init.Status(r.Context()))
}

// initAction：start 开始（或重新检查并补齐），pause 暂停，resume 继续。
func (s *Server) initAction(w http.ResponseWriter, r *http.Request) {
	if s.opt.Init == nil {
		writeErr(w, http.StatusServiceUnavailable, "初始化任务未启用")
		return
	}
	var st job.InitStatus
	switch action := r.PathValue("action"); action {
	case "start":
		st = s.opt.Init.Start(r.Context(), "手动开始")
	case "pause":
		st = s.opt.Init.Pause(r.Context())
	case "resume":
		st = s.opt.Init.Resume(r.Context())
	default:
		writeErr(w, http.StatusNotFound, "未知操作")
		return
	}
	s.audit(r.Context(), "init."+r.PathValue("action"), st.State, nil)
	writeJSON(w, http.StatusOK, st)
}
