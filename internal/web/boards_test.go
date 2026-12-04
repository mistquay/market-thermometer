package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"market-thermometer/internal/store"
)

// T1：GET /api/stocks/{code}/boards 只读板块接口。
// 需登录；非 6 位数字代码 400；无数据 industry=null、concepts=[]、updatedAt=0。

func TestStockBoardsRequiresAuth(t *testing.T) {
	h, _ := newTDXTestServer(t, &fakeTDXClient{})
	if w := do(h, "GET", "/api/stocks/600519/boards", "", nil, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应 401：%d", w.Code)
	}
}

func TestStockBoardsBadCode(t *testing.T) {
	h, _ := newTDXTestServer(t, &fakeTDXClient{})
	cookies := testAdminCookies(t, h)
	for _, code := range []string{"abc", "12345", "1234567", "abcdef"} {
		if w := do(h, "GET", "/api/stocks/"+code+"/boards", "", cookies, ""); w.Code != http.StatusBadRequest {
			t.Fatalf("code=%s 应 400：%d", code, w.Code)
		}
	}
}

type boardsResp struct {
	Code     string `json:"code"`
	Industry *struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"industry"`
	Concepts []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"concepts"`
	UpdatedAt int64 `json:"updatedAt"`
}

func TestStockBoardsEmpty(t *testing.T) {
	h, _ := newTDXTestServer(t, &fakeTDXClient{})
	cookies := testAdminCookies(t, h)
	w := do(h, "GET", "/api/stocks/600519/boards", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("无数据应 200：%d %s", w.Code, w.Body)
	}
	var resp boardsResp
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Code != "600519" || resp.Industry != nil || resp.Concepts == nil || len(resp.Concepts) != 0 || resp.UpdatedAt != 0 {
		t.Fatalf("无数据应 industry=null concepts=[] updatedAt=0：%+v", resp)
	}
}

func TestStockBoardsWithData(t *testing.T) {
	h, st := newTDXTestServer(t, &fakeTDXClient{})
	const ts = int64(1700000000000)
	// 两个行业板块：主行业取成分最少者（881131 仅 1 只）；概念按代码升序。
	err := st.ReplaceBoardSync(t.Context(), store.BoardSyncResult{
		Boards: []store.Board{
			{Code: "881130", Name: "酿酒", Kind: store.BoardIndustry},
			{Code: "881131", Name: "白酒Ⅱ", Kind: store.BoardIndustry},
			{Code: "885502", Name: "乡村振兴", Kind: store.BoardConcept},
			{Code: "885501", Name: "白酒概念", Kind: store.BoardConcept},
		},
		Members: map[string][]string{
			"881130": {"600519", "600000"},
			"881131": {"600519"},
			"885501": {"600519"},
			"885502": {"600519"},
		},
		SyncedBoards:  []string{"881130", "881131", "885501", "885502"},
		CompleteKinds: []string{store.BoardIndustry, store.BoardConcept},
		UpdatedAt:     ts,
	})
	if err != nil {
		t.Fatal(err)
	}
	cookies := testAdminCookies(t, h)
	w := do(h, "GET", "/api/stocks/600519/boards", "", cookies, "")
	if w.Code != http.StatusOK {
		t.Fatalf("应 200：%d %s", w.Code, w.Body)
	}
	var resp boardsResp
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Industry == nil || resp.Industry.Code != "881131" || resp.Industry.Name != "白酒Ⅱ" {
		t.Fatalf("主行业应取成分最少的 881131：%+v", resp.Industry)
	}
	if len(resp.Concepts) != 2 || resp.Concepts[0].Code != "885501" || resp.Concepts[0].Name != "白酒概念" || resp.Concepts[1].Code != "885502" {
		t.Fatalf("概念应按代码升序且只含概念板块：%+v", resp.Concepts)
	}
	if resp.UpdatedAt != ts {
		t.Fatalf("updatedAt 应为板块同步时间：%d", resp.UpdatedAt)
	}
	// 未映射个股：industry=null、concepts=[]。
	w2 := do(h, "GET", "/api/stocks/000001/boards", "", cookies, "")
	var resp2 boardsResp
	json.Unmarshal(w2.Body.Bytes(), &resp2)
	if resp2.Industry != nil || len(resp2.Concepts) != 0 {
		t.Fatalf("未映射个股应空：%+v", resp2)
	}
}
