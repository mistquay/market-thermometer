package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"market-thermometer/internal/job"
	"market-thermometer/internal/screen"
	"market-thermometer/internal/store"
)

// screenerCache 的互斥锁只保护缓存字段读写；构建经 singleflight 合并，不再持锁扫库。
type screenerCache struct {
	mu      sync.Mutex
	asOf    string
	builtAt time.Time
	rows    []store.ScreenerRow
	gen     uint64 // 失效代际：构建途中发生失效时，旧构建结果不写回缓存
	flight  singleflight.Group
}

type screenerBuild struct {
	rows []store.ScreenerRow
	asOf string
}

func (s *Server) invalidateScreenerCache() {
	s.screenerCache.mu.Lock()
	s.screenerCache.gen++
	s.screenerCache.rows = nil
	s.screenerCache.asOf = ""
	s.screenerCache.builtAt = time.Time{}
	s.screenerCache.mu.Unlock()
	// 清理持久化快照需要投研写锁，放在缓存锁之外，避免长写期间拖住所有读请求。
	_ = s.store.ClearScreenerSnapshot(context.Background())
}

func (s *Server) syncFundamentals(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From string `json:"from"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "财报同步参数无效")
		return
	}
	if err := job.ResetFirstBackfillFailures(r.Context(), s.store, "fundamentals"); err != nil {
		writeErr(w, http.StatusInternalServerError, "首次回填重试状态清理失败")
		return
	}
	status, err := s.runner.StartFundamentalSync(strings.TrimSpace(req.From))
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusAccepted, status)
}

// screener 基于本地 stock_bar + stock_daily_ext 进行全市场筛选、排序与可选的历史截面后验回测。
func (s *Server) screener(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	weights, err := parseScreenerWeights(q.Get("factorWeights"))
	if err != nil {
		writeInternal(w, http.StatusBadRequest, err)
		return
	}
	refresh := q.Get("refresh") == "1"
	asOfReq := strings.TrimSpace(q.Get("asOf"))
	if asOfReq != "" {
		if _, err := time.Parse("2006-01-02", asOfReq); err != nil {
			writeErr(w, http.StatusBadRequest, "历史截面日期格式应为 YYYY-MM-DD")
			return
		}
	}

	var (
		rows      []store.ScreenerRow
		asOf      string
		elapsedMs int64
	)
	if asOfReq != "" {
		began := time.Now()
		rows, asOf, err = s.store.BuildScreenerSnapshotAt(ctx, asOfReq)
		elapsedMs = time.Since(began).Milliseconds()
	} else {
		rows, asOf, elapsedMs, err = s.loadScreener(ctx, refresh)
	}
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	watchedList, _ := s.store.StockWatched(ctx)
	wSet := map[string]bool{}
	for _, w := range watchedList {
		wSet[w.Kind+":"+w.Code] = true
	}

	// 筛选条件解析与过滤共用 store.ScreenerMatcher（多因子回测的逐期股票池过滤用同一实现）。
	filter := screen.FromQuery(q)
	if filter.Kind == "" {
		filter.Kind = "stock"
	}
	// 通达信主行业与行业内估值分位：先在全市场计算再筛选；板块成分只有当前快照，历史截面时在响应中披露。
	primary, boardErr := s.primaryIndustries(ctx)
	if boardErr != nil && (filter.Industry != "" || filter.Board != "") {
		writeInternal(w, http.StatusInternalServerError, boardErr)
		return
	}
	matcher, err := s.store.NewScreenerMatcher(ctx, filter, wSet)
	if err != nil {
		var notFound *store.BoardNotFoundError
		if errors.As(err, &notFound) {
			writeErr(w, http.StatusBadRequest, notFound.Error())
			return
		}
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	matched, industryStats := matcher.Apply(rows, primary)
	industryFilter, boardFilter := matcher.Industry, matcher.Board

	sortKey := q.Get("sort")
	if sortKey == "" {
		sortKey = "mv"
	}
	desc := q.Get("desc") != "0"
	var neutralFactors []string
	if weights != nil {
		neutralFactors = scoreScreenerRows(matched, weights)
		sortKey, desc = "compositeScore", true
	}
	valOf := func(r store.ScreenerRow) (float64, bool) {
		switch sortKey {
		case "compositeScore":
			if r.CompositeScore != nil {
				return *r.CompositeScore, true
			}
		case "roe":
			if r.ROE != nil {
				return *r.ROE, true
			}
		case "divYieldTtm":
			if r.DivYieldTTM != nil {
				return *r.DivYieldTTM, true
			}
		case "profitYoY":
			if r.ProfitYoY != nil {
				return *r.ProfitYoY, true
			}
		case "debtRatio":
			if r.DebtRatio != nil {
				return *r.DebtRatio, true
			}
		case "vol20":
			if r.Vol20 != nil {
				return *r.Vol20, true
			}
		case "pe":
			if r.PETTM != nil {
				return *r.PETTM, true
			}
		case "pb":
			if r.PB != nil {
				return *r.PB, true
			}
		case "pePct":
			if r.PEPct5Y != nil {
				return *r.PEPct5Y, true
			}
		case "pbPct":
			if r.PBPct5Y != nil {
				return *r.PBPct5Y, true
			}
		case "ret20":
			if r.Ret20 != nil {
				return *r.Ret20, true
			}
		case "ret60":
			if r.Ret60 != nil {
				return *r.Ret60, true
			}
		case "distMa200":
			if r.DistMA200 != nil {
				return *r.DistMA200, true
			}
		case "amount":
			if r.Amount != nil {
				return *r.Amount, true
			}
		case "industryPePct":
			if r.IndustryPEPct != nil {
				return *r.IndustryPEPct, true
			}
		case "industryPbPct":
			if r.IndustryPBPct != nil {
				return *r.IndustryPBPct, true
			}
		case "close":
			return r.Close, true
		default: // mv
			if r.TotalMV != nil {
				return *r.TotalMV, true
			}
		}
		return 0, false
	}
	sort.SliceStable(matched, func(i, j int) bool {
		vi, oki := valOf(matched[i])
		vj, okj := valOf(matched[j])
		if oki != okj {
			return oki // 有值的排前面
		}
		if !oki {
			return matched[i].Code < matched[j].Code
		}
		if vi == vj {
			return matched[i].Code < matched[j].Code
		}
		if desc {
			return vi > vj
		}
		return vi < vj
	})

	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	total := len(matched)
	if len(matched) > limit {
		matched = matched[:limit]
	}
	fillScreenerNames(ctx, s, matched)

	var backtest *store.ScreenerBacktestSummary
	if asOfReq != "" && len(matched) > 0 {
		btBegan := time.Now()
		if bt, err := s.store.FillScreenerForwardReturns(ctx, asOf, matched); err == nil {
			backtest = bt
		}
		elapsedMs += time.Since(btBegan).Milliseconds()
	}

	stockCount, reportCount := 0, 0
	for _, row := range rows {
		if row.Kind == "stock" {
			stockCount++
			if row.ROE != nil || row.ProfitYoY != nil || row.DebtRatio != nil {
				reportCount++
			}
		}
	}
	response := map[string]any{
		"asOf":                asOf,
		"universe":            len(rows),
		"total":               total,
		"watched":             len(watchedList),
		"elapsedMs":           elapsedMs,
		"items":               matched,
		"backtest":            backtest,
		"fundamentalCoverage": map[string]int{"covered": reportCount, "total": stockCount},
	}
	if weights != nil {
		response["factorWeights"] = weights
		response["neutralFactors"] = neutralFactors
	}
	response["industryCoverage"] = len(industryStats)
	if industryFilter != nil {
		response["industry"] = industryFilter
	}
	if boardFilter != nil {
		response["board"] = boardFilter
	}
	if asOfReq != "" && len(industryStats) > 0 {
		response["boardNote"] = "行业与板块成分为当前通达信快照，历史截面按当前成分归类（含后视信息）"
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) factorResearch(w http.ResponseWriter, r *http.Request) {
	from, to := strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to"))
	result, err := s.store.FactorResearchMonthly(r.Context(), from, to)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) screenerPresetsList(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ScreenerPresets(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) screenerPresetSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		FiltersJSON string `json:"filtersJson"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 32 {
		writeErr(w, http.StatusBadRequest, "方案名称须为 1–32 个字符")
		return
	}
	if strings.TrimSpace(req.FiltersJSON) == "" || len(req.FiltersJSON) > 8192 {
		writeErr(w, http.StatusBadRequest, "筛选条件数据非法")
		return
	}
	saved, err := s.store.SaveScreenerPreset(r.Context(), name, req.FiltersJSON, s.now())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) screenerPresetDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "无效的方案 ID")
		return
	}
	if err := s.store.DeleteScreenerPreset(r.Context(), id); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) sectorETFs(w http.ResponseWriter, r *http.Request) {
	began := time.Now()
	items, asOf, err := s.store.SectorETFRadar(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	sufficiency := store.SectorETFSufficiency(items)
	writeJSON(w, http.StatusOK, map[string]any{
		"asOf":       asOf,
		"items":      items,
		"elapsedMs":  time.Since(began).Milliseconds(),
		"sufficient": sufficiency.Sufficient,
		"reason":     sufficiency.Reason,
	})
}

func (s *Server) stockWatchList(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.StockWatched(r.Context())
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	for _, it := range list {
		if it.Name == "" && it.Kind != store.SecOFund {
			s.names.Request(it.Code)
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) stockWatchAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	if (req.Kind != "stock" && req.Kind != "fund" && req.Kind != "ofund") || len(req.Code) != 6 {
		writeErr(w, http.StatusBadRequest, "无效的证券类别或代码")
		return
	}
	if err := s.store.WatchStock(r.Context(), req.Kind, req.Code, s.now()); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	if req.Kind == "ofund" {
		_ = s.store.WatchFund(r.Context(), req.Code, s.now())
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) stockWatchDelete(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	code := r.PathValue("code")
	if err := s.store.UnwatchStock(r.Context(), kind, code); err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	if kind == "ofund" {
		_ = s.store.UnwatchFund(r.Context(), code)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// screenerBuildTimeout 是一次全市场选股快照构建的上限（冷启动扫描较慢）。
const screenerBuildTimeout = 5 * time.Minute

func (s *Server) loadScreener(ctx context.Context, refresh bool) ([]store.ScreenerRow, string, int64, error) {
	began := time.Now()
	c := &s.screenerCache
	c.mu.Lock()
	if !refresh && len(c.rows) > 0 && time.Since(c.builtAt) < 10*time.Minute {
		rows, asOf := c.rows, c.asOf
		c.mu.Unlock()
		return rows, asOf, time.Since(began).Milliseconds(), nil
	}
	gen := c.gen
	c.mu.Unlock()
	// refresh 请求不搭非 refresh 的在途构建；代际拼进 key，失效后的新请求不会复用旧构建。
	key := strconv.FormatUint(gen, 10)
	if refresh {
		key += "|refresh"
	}
	built, err := sharedLoad(ctx, &c.flight, key, screenerBuildTimeout, func(ctx context.Context) (screenerBuild, error) {
		rows, asOf, err := s.store.BuildScreenerSnapshot(ctx)
		if err != nil {
			return screenerBuild{}, err
		}
		c.mu.Lock()
		if c.gen == gen {
			c.rows, c.asOf, c.builtAt = rows, asOf, time.Now()
		}
		c.mu.Unlock()
		return screenerBuild{rows: rows, asOf: asOf}, nil
	})
	if err != nil {
		return nil, "", 0, err
	}
	return built.rows, built.asOf, time.Since(began).Milliseconds(), nil
}

// fillScreenerNames 给结果页里快照建好后才补到名称的行填上名称（快照会缓存，名称可能是旧的空值），
// 仍缺的交给后台补名。
func fillScreenerNames(ctx context.Context, s *Server, rows []store.ScreenerRow) {
	var items []store.Security
	for _, row := range rows {
		if row.Name == "" {
			items = append(items, store.Security{Kind: row.Kind, Code: row.Code})
		}
	}
	if len(items) == 0 {
		return
	}
	names := s.secNames(ctx, items)
	for i := range rows {
		if rows[i].Name == "" {
			rows[i].Name = names[rows[i].Kind+":"+rows[i].Code]
		}
	}
}
