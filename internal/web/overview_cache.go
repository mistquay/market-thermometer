package web

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// v4 P18（复评 P2-4）：GET /api/overview（首页仓位卡、研究页走势）按数据版本缓存。
//
// 它读的是日线级的数据：指标原始值、打分与择时事件、参数集（store.DataGeneration 在这些表每次写入后都会变），
// 加上配置（数据源路由、个股数据源，改配置都走非 GET 的 API 请求，apiWrites 计数），以及“截至现在应有的最近交易日”
// （datasource.LatestFinalDate，随时间跨过收盘后的切换点而变）。三者都没变时直接回放上一次的响应字节，
// 任何一项变了就重算（另有 dataVersionMaxAge 的上限）。温度或仓位被挡住（缺数据、在重试）时不缓存：原因与重试时间来自数据源健康状态。
// 盘中实时数据（指数报价、全市场扫描）不在这个接口里，实时性不受影响。

// dataVersionMaxAge：按数据版本缓存的结果最多用这么久。版本覆盖了本进程里的全部写入；万一有本进程以外的写入
// （例如另一个进程对同一数据目录跑同步），最多晚这么久看到。
const dataVersionMaxAge = time.Minute

type overviewEntry struct {
	body []byte
	at   time.Time
}

type overviewCache struct {
	mu      sync.Mutex
	entries map[string]overviewEntry // 缓存键（版本 + recent 参数）→ 响应体
}

func (c *overviewCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.at) >= dataVersionMaxAge {
		return nil, false
	}
	return e.body, true
}

// put 只保留同一版本的条目（recent=60 与默认各一份）；版本变了旧的全部丢掉。
func (c *overviewCache) put(version, key string, body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) >= 4 {
		c.entries = map[string]overviewEntry{}
	}
	for k := range c.entries {
		if !strings.HasPrefix(k, version+"#") {
			delete(c.entries, k)
		}
	}
	c.entries[key] = overviewEntry{body: body, at: time.Now()}
}

// overviewVersion 是 overview 的数据版本：参数集版本、库写入版本、配置写入次数、应有的最近交易日、个股数据源。
func (s *Server) overviewVersion(paramsVersion, finalDate string) string {
	return fmt.Sprintf("%s|%d|%d|%s|%t", paramsVersion, s.store.DataGeneration(), s.apiWrites.Load(), finalDate, s.runner.HasStockSource())
}

// countAPIWrites 记下每一个非 GET 的 API 请求（改配置、改参数、加自选等）：按数据版本缓存的接口据此失效。
// 在请求处理完之后计数，处理过程中并发的读请求不会把写之前的结果当成新版本缓存下来。
func (s *Server) countAPIWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || apiWriteIgnored(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		defer s.apiWrites.Add(1)
		next.ServeHTTP(w, r)
	})
}

// writeJSONBytes 写已经序列化好的 JSON（与 writeJSON 的输出逐字节一致：normalizeListJSON 之后编码、末尾换行）。
func writeJSONBytes(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// apiWriteIgnored：不改数据与配置的 POST（推送改订阅、登录退出、标记已读、AI 对话与解读），不算写入。
// 换页时推送会改订阅，若也算写入，按数据版本缓存的接口每换一页就失效一次。
func apiWriteIgnored(path string) bool {
	for _, prefix := range []string{"/api/stream/", "/api/auth/", "/api/news/read", "/api/ai/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// briefPositionCache：今日一句话里“仓位”这一段（briefPositionInput），按与 overview 相同的数据版本缓存。
type briefPositionCache struct {
	mu      sync.Mutex
	version string
	value   *briefPosition
	ok      bool
	at      time.Time
}

func (c *briefPositionCache) get(version string) (*briefPosition, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ok || c.version != version || time.Since(c.at) >= dataVersionMaxAge {
		return nil, false
	}
	return c.value, true
}

func (c *briefPositionCache) put(version string, v *briefPosition) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version, c.value, c.ok, c.at = version, v, true, time.Now()
}
