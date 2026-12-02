package web

import (
	"context"
	"net/http"

	ds "market-thermometer/internal/datasource"
)

func (s *Server) sourceHealth(w http.ResponseWriter, _ *http.Request) {
	items := ds.SourceHealthSnapshot()
	if err := s.store.SaveSourceHealth(context.Background(), items, s.now()); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	items, err := s.store.SourceHealth(context.Background())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scope": "process",
		"items": ds.SourceHealthSnapshot(),
	})
}
