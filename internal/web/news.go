package web

import (
	"net/http"
	"strconv"
	"strings"

	"market-thermometer/internal/store"
)

func (s *Server) news(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := store.NewsQuery{Limit: parseIntDefault(q.Get("limit"), 50), Since: parseInt(q.Get("since")), Before: parseInt(q.Get("before")), MinImportance: parseIntDefault(q.Get("minImportance"), 0), Market: q.Get("market")}
	if raw := q.Get("codes"); raw != "" {
		query.Codes = strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' })
	}
	items, err := s.store.News(r.Context(), query)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) securityNews(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "证券代码无效")
		return
	}
	items, err := s.store.SecurityNews(r.Context(), code, parseIntDefault(r.URL.Query().Get("limit"), 100))
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func parseInt(v string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64); return n }
func parseIntDefault(v string, d int) int {
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	if n <= 0 {
		return d
	}
	return n
}
