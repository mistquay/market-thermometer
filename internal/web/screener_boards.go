package web

import (
	"context"
	"math"
	"net/http"
	"slices"
	"sort"
	"sync"

	"market-thermometer/internal/store"
)

// boardIndex 缓存「个股 → 通达信主行业」映射，板块表版本戳变化（重新同步）时重建。
type boardIndex struct {
	mu      sync.Mutex
	stamp   string
	primary map[string]store.Board
}

func (s *Server) primaryIndustries(ctx context.Context) (map[string]store.Board, error) {
	stamp, err := s.store.BoardStamp(ctx)
	if err != nil {
		return nil, err
	}
	b := &s.boardIndex
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.primary != nil && b.stamp == stamp {
		return b.primary, nil
	}
	primary, err := s.store.AllPrimaryIndustries(ctx)
	if err != nil {
		return nil, err
	}
	b.primary, b.stamp = primary, stamp
	return primary, nil
}

// industryStat 是一只股票的主行业与行业内估值分位（0–100）。
type industryStat struct {
	board        store.Board
	pePct, pbPct *float64
}

// minIndustrySample 是计算行业内分位所需的最少有效样本数。
const minIndustrySample = 5

// screenerIndustryStats 在全市场（仅股票、PE/PB > 0 为有效样本）上按主行业计算 PE、PB 分位，必须在任何筛选之前调用。
// 分位为中位秩：(比它低的数量 + (相同数量 − 1) / 2) / (样本数 − 1) × 100，越低越便宜；样本 <5 时为 nil。
func screenerIndustryStats(rows []store.ScreenerRow, primary map[string]store.Board) map[string]industryStat {
	out := map[string]industryStat{}
	type sample struct {
		code  string
		value float64
	}
	pe, pb := map[string][]sample{}, map[string][]sample{}
	for _, r := range rows {
		if r.Kind != "stock" {
			continue
		}
		b, ok := primary[r.Code]
		if !ok {
			continue
		}
		out[r.Code] = industryStat{board: b}
		if r.PETTM != nil && *r.PETTM > 0 {
			pe[b.Code] = append(pe[b.Code], sample{r.Code, *r.PETTM})
		}
		if r.PB != nil && *r.PB > 0 {
			pb[b.Code] = append(pb[b.Code], sample{r.Code, *r.PB})
		}
	}
	rank := func(groups map[string][]sample, set func(st *industryStat, v float64)) {
		for _, list := range groups {
			if len(list) < minIndustrySample {
				continue
			}
			values := make([]float64, len(list))
			for i, s := range list {
				values[i] = s.value
			}
			sort.Float64s(values)
			n := float64(len(values) - 1)
			for _, s := range list {
				lo, _ := slices.BinarySearch(values, s.value)
				hi := lo
				for hi < len(values) && values[hi] == s.value {
					hi++
				}
				pct := (float64(lo) + float64(hi-lo-1)/2) / n * 100
				st := out[s.code]
				set(&st, round2(pct))
				out[s.code] = st
			}
		}
	}
	rank(pe, func(st *industryStat, v float64) { st.pePct = &v })
	rank(pb, func(st *industryStat, v float64) { st.pbPct = &v })
	return out
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// boardsList 返回通达信行业 / 概念板块及成分股数量，供选股器筛选器使用。
func (s *Server) boardsList(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != store.BoardIndustry && kind != store.BoardConcept {
		writeErr(w, http.StatusBadRequest, "板块类别须为 industry 或 concept")
		return
	}
	items, err := s.store.BoardsWithCounts(r.Context(), kind)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
