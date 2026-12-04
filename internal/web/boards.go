package web

import (
	"net/http"
)

// T1：个股板块只读展示接口（数据来自 board/board_member，由 job.TDXBoardSyncer 每日同步）。
// GET /api/stocks/{code}/boards → {code, industry:{code,name}|null, concepts:[{code,name}], updatedAt}。
// 需登录；非 6 位数字代码 400；无数据 industry=null、concepts=[]、updatedAt=0。
// 主行业判定与归因一致（StockPrimaryIndustry：成分最少的行业板块，并列取代码最小）。

func (s *Server) stockBoards(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !reFundCode.MatchString(code) { // 通用 6 位数字代码校验
		writeErr(w, http.StatusBadRequest, "code 应为 6 位数字代码")
		return
	}
	ctx := r.Context()
	industry, hasIndustry, err := s.store.StockPrimaryIndustry(ctx, code)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	concepts, err := s.store.StockConcepts(ctx, code)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	var updatedAt int64
	var industryPayload any
	if hasIndustry {
		industryPayload = map[string]any{"code": industry.Code, "name": industry.Name}
		updatedAt = industry.UpdatedAt
	}
	conceptPayload := make([]map[string]any, 0, len(concepts))
	for _, b := range concepts {
		conceptPayload = append(conceptPayload, map[string]any{"code": b.Code, "name": b.Name})
		if b.UpdatedAt > updatedAt {
			updatedAt = b.UpdatedAt
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "industry": industryPayload, "concepts": conceptPayload, "updatedAt": updatedAt})
}
