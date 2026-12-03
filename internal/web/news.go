package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"market-thermometer/internal/store"
)

func (s *Server) news(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := store.NewsQuery{Limit: parseIntDefault(q.Get("limit"), 50), Since: parseInt(q.Get("since")), MinImportance: parseIntDefault(q.Get("minImportance"), 0), Market: q.Get("market"), Kind: q.Get("kind"), Collapse: q.Get("collapse"), Watched: q.Get("watched") == "1"}
	if after := strings.TrimSpace(q.Get("after")); after != "" {
		parts := strings.SplitN(after, ",", 2)
		query.After = parseInt(parts[0])
		if len(parts) == 2 {
			query.AfterID = newsCursorID(parts[1])
		}
	}
	if before := strings.TrimSpace(q.Get("before")); before != "" {
		parts := strings.SplitN(before, ",", 2)
		query.Before = parseInt(parts[0])
		if len(parts) == 2 {
			query.BeforeID = newsCursorID(parts[1])
		}
	}
	if raw := q.Get("codes"); raw != "" {
		query.Codes = strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' })
		if len(query.Codes) > 50 {
			query.Codes = query.Codes[:50]
		}
	}
	items, err := s.store.News(r.Context(), query)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) securityNews(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	code := r.PathValue("code")
	if (kind != store.SecStock && kind != store.SecFund) || len(code) != 6 || !reFundCode.MatchString(code) {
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

// newsCursorID 兼容已发布旧前端的双重编码：URL.Query 已解码一次，
// id 仍含 % 时再解一次（wallstreetcn%3A… → wallstreetcn:…），避免 SQL 字节比较下游标永不前进。
func newsCursorID(raw string) string {
	if strings.Contains(raw, "%") {
		if decoded, err := url.QueryUnescape(raw); err == nil {
			return decoded
		}
	}
	return raw
}
