package web

import (
	"net/http"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/job"
)

func (s *Server) styleCompass(w http.ResponseWriter, r *http.Request) {
	groups, err := job.LoadStyleCompass(r.Context(), s.store, s.hub.Route(ds.CNHS300Close), s.now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "本地风格比价读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}
