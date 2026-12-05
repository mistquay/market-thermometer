package web

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/store"
)

func TestScreenerIndustryStatsUseWholeMarketAndMinimumSample(t *testing.T) {
	primary := map[string]store.Board{}
	var rows []store.ScreenerRow
	for i, pe := range []float64{10, 20, 30, 40, 50, -5} { // 负 PE 不计入样本
		code := "60000" + string(rune('0'+i))
		primary[code] = store.Board{Code: "IND1", Name: "银行"}
		rows = append(rows, store.ScreenerRow{Code: code, Kind: "stock", PETTM: new(pe), PB: new(1.0)})
	}
	for i := range 3 { // 小行业：样本 3 < 5
		code := "00000" + string(rune('1'+i))
		primary[code] = store.Board{Code: "IND2", Name: "小行业"}
		rows = append(rows, store.ScreenerRow{Code: code, Kind: "stock", PETTM: new(10.0)})
	}
	rows = append(rows, store.ScreenerRow{Code: "510300", Kind: "fund", PETTM: new(1.0)})
	primary["510300"] = store.Board{Code: "IND1"}
	stats := screenerIndustryStats(rows, primary)
	for code, want := range map[string]float64{"600000": 0, "600001": 25, "600002": 50, "600004": 100} {
		if got := stats[code].pePct; got == nil || *got != want {
			t.Errorf("%s pePct=%v want %v", code, got, want)
		}
	}
	if stats["600005"].pePct != nil || stats["600005"].board.Name != "银行" {
		t.Errorf("negative PE should keep industry but have no percentile: %+v", stats["600005"])
	}
	if p := stats["600000"].pbPct; p == nil || *p != 50 { // 6 个相同 PB → 中位秩 50
		t.Errorf("tied pb pct=%v", p)
	}
	if stats["000001"].pePct != nil || stats["000001"].board.Code != "IND2" {
		t.Errorf("small industry should have null pct: %+v", stats["000001"])
	}
	if _, ok := stats["510300"]; ok {
		t.Error("funds must not join industry samples")
	}
}

func TestScreenerFiltersByIndustryAndConceptBoard(t *testing.T) {
	h, st := newTestServerStore(t)
	ctx := t.Context()
	now := time.Now()
	day := "2026-11-30"
	codes := []string{"600001", "600002", "600003", "600004", "600005", "000001"}
	for i, code := range codes {
		pe := float64(10 * (i + 1))
		if err := st.UpsertStockList(ctx, []ds.Stock{{Code: code, Kind: ds.KindStock}}, now); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveStockBars(ctx, "fixture", map[string][]ds.StockBar{code: {{Date: day, Close: 10, Mult: 1}}}); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveStockExt(ctx, map[string][]ds.StockExt{code: {{Date: day, PETTM: &pe}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.ReplaceBoardSync(ctx, store.BoardSyncResult{
		Boards: []store.Board{{Code: "880471", Name: "银行", Kind: store.BoardIndustry}, {Code: "880999", Name: "大行业", Kind: store.BoardIndustry},
			{Code: "880500", Name: "高股息", Kind: store.BoardConcept}},
		Members:      map[string][]string{"880471": codes[:5], "880999": codes, "880500": {"600002", "000001"}},
		SyncedBoards: []string{"880471", "880999", "880500"}, CompleteKinds: []string{store.BoardIndustry, store.BoardConcept}, UpdatedAt: now.UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	cookies := do(h, http.MethodPost, "/api/auth/login", `{"password":"correct-horse"}`, nil, "").Result().Cookies()
	get := func(query string) (int, struct {
		Total int
		Items []store.ScreenerRow
	}) {
		t.Helper()
		w := do(h, http.MethodGet, "/api/screener?"+query, "", cookies, "")
		var out struct {
			Total int
			Items []store.ScreenerRow
		}
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code, out
	}
	code, all := get("sort=pe&desc=0")
	if code != http.StatusOK || all.Total != 6 {
		t.Fatalf("all: %d %+v", code, all)
	}
	for _, row := range all.Items {
		switch row.Code {
		case "000001": // 只属于「大行业」，行业样本不足 5
			if row.Industry != "大行业" || row.IndustryPEPct != nil {
				t.Errorf("000001 industry=%q pct=%v", row.Industry, row.IndustryPEPct)
			}
		case "600001":
			if row.Industry != "银行" || row.IndustryPEPct == nil || *row.IndustryPEPct != 0 {
				t.Errorf("600001 industry=%q pct=%v", row.Industry, row.IndustryPEPct)
			}
		case "600005":
			if row.IndustryPEPct == nil || *row.IndustryPEPct != 100 {
				t.Errorf("600005 pct=%v", row.IndustryPEPct)
			}
		}
	}
	if code, res := get("industry=" + "%E9%93%B6%E8%A1%8C"); code != http.StatusOK || res.Total != 5 {
		t.Fatalf("industry by name: %d total=%d", code, res.Total)
	}
	if code, res := get("industry=880999"); code != http.StatusOK || res.Total != 1 || res.Items[0].Code != "000001" {
		t.Fatalf("industry by code: %d %+v", code, res)
	}
	if code, res := get("board=880500"); code != http.StatusOK || res.Total != 2 {
		t.Fatalf("concept board: %d total=%d", code, res.Total)
	}
	if code, res := get("industryPePctMax=30"); code != http.StatusOK || res.Total != 2 {
		t.Fatalf("industry pct filter: %d total=%d", code, res.Total)
	}
	if code, _ := get("board=不存在"); code != http.StatusBadRequest {
		t.Fatalf("unknown board status %d", code)
	}
	w := do(h, http.MethodGet, "/api/boards?kind=concept", "", cookies, "")
	var boards struct{ Items []store.BoardWithCount }
	if err := json.Unmarshal(w.Body.Bytes(), &boards); err != nil || len(boards.Items) != 1 || boards.Items[0].Members != 2 {
		t.Fatalf("boards list: %d %s", w.Code, w.Body)
	}
}
