package web

import (
	"net/http"

	ds "market-thermometer/internal/datasource"
)

// sourceHealth 返回库内累计的数据源健康统计（L7）：由后台任务每分钟把进程内增量写入 source_health，
// 这里只读库，不再在 GET 里写库；scope=persisted 表示跨重启累计（最多滞后一个写库周期）。
func (s *Server) sourceHealth(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.SourceHealth(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	if items == nil {
		items = []ds.SourceHealth{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"scope": "persisted",
		"items": items,
	})
}
