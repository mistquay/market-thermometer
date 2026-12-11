package store

import (
	"context"
	"math"
	"slices"
	"testing"
)

// 三级行业样本：一级“银行”⊃ 二级“全国性银行”⊃ 三级“国有大型银行”。成分数一级最多、三级最少，
// 如果主行业不钉在二级，“成分最少”的规则会把工商银行判成三级“国有大型银行”。
func seedIndustryLevels(t *testing.T, st *Store, at int64) {
	t.Helper()
	res := BoardSyncResult{
		Boards: []Board{
			{Code: "881385", Name: "银行", Kind: BoardIndustryL1},
			{Code: "881318", Name: "电子", Kind: BoardIndustryL1},
			{Code: "881386", Name: "全国性银行", Kind: BoardIndustry},
			{Code: "881389", Name: "地方性银行", Kind: BoardIndustry},
			{Code: "881319", Name: "半导体", Kind: BoardIndustry},
			{Code: "881387", Name: "国有大型银行", Kind: BoardIndustryL3},
			{Code: "881388", Name: "股份制银行", Kind: BoardIndustryL3},
			{Code: "881321", Name: "半导体设备", Kind: BoardIndustryL3},
			{Code: "885001", Name: "国企改革", Kind: BoardConcept},
		},
		Members: map[string][]string{
			"881385": {"601398", "601939", "600036", "601166", "002142"},
			"881318": {"688981", "002371"},
			"881386": {"601398", "601939", "600036", "601166"},
			"881389": {"002142"},
			"881319": {"688981", "002371"},
			"881387": {"601398", "601939"},
			"881388": {"600036", "601166"},
			"881321": {"002371"},
			"885001": {"601398"},
		},
		CompleteKinds: []string{BoardIndustryL1, BoardIndustry, BoardIndustryL3, BoardConcept},
		UpdatedAt:     at,
	}
	for code := range res.Members {
		res.SyncedBoards = append(res.SyncedBoards, code)
	}
	if err := st.ReplaceBoardSync(context.Background(), res); err != nil {
		t.Fatal(err)
	}
}

// v4 P4 回归：一级、三级入库后主行业仍是二级（选股行业列、行内 PE 分位、归因、行业热力口径不变）。
func TestPrimaryIndustryPinnedToLevel2(t *testing.T) {
	st := openBoardsStore(t)
	ctx := context.Background()
	seedIndustryLevels(t, st, 100)

	b, ok, err := st.StockPrimaryIndustry(ctx, "601398")
	if err != nil || !ok || b.Code != "881386" || b.Name != "全国性银行" {
		t.Fatalf("工商银行主行业=%+v ok=%v err=%v，want 二级“全国性银行”", b, ok, err)
	}
	batch, err := st.StockPrimaryIndustries(ctx, []string{"601398", "002371", "002142"})
	if err != nil {
		t.Fatal(err)
	}
	if batch["601398"].Code != "881386" || batch["002371"].Code != "881319" || batch["002142"].Code != "881389" {
		t.Fatalf("批量主行业=%+v", batch)
	}
	all, err := st.AllPrimaryIndustries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 7 || all["601398"].Code != "881386" || all["688981"].Code != "881319" {
		t.Fatalf("全市场主行业=%+v", all)
	}
	// 按 kind=industry 读的列表（选股行业下拉、资讯行业分类）只有二级。
	inds, err := st.Boards(ctx, BoardIndustry)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, x := range inds {
		codes = append(codes, x.Code)
	}
	if !slices.Equal(codes, []string{"881319", "881386", "881389"}) {
		t.Fatalf("行业列表=%v，want 只有二级", codes)
	}
	if _, ok, _ := st.FindBoard(ctx, "国有大型银行", BoardIndustry); ok {
		t.Fatal("按行业筛选不应匹配三级行业")
	}
}

// v4 P4：迁移幂等，并把存量（只同步过类型 0 的）行业回填成 level=2。
func TestBoardsMigrationBackfillsLevel(t *testing.T) {
	st := openBoardsStore(t)
	ctx := context.Background()
	if _, err := st.db.Exec(`INSERT INTO board(code,name,kind,updated_at,level) VALUES ('881155','银行','industry',1,0),('885001','概念','concept',1,0)`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrateBoards(); err != nil {
		t.Fatalf("重复迁移：%v", err)
	}
	var lv2, lv0 int
	if err := st.db.QueryRowContext(ctx, `SELECT level FROM board WHERE code='881155'`).Scan(&lv2); err != nil {
		t.Fatal(err)
	}
	if err := st.db.QueryRowContext(ctx, `SELECT level FROM board WHERE code='885001'`).Scan(&lv0); err != nil {
		t.Fatal(err)
	}
	if lv2 != 2 || lv0 != 0 {
		t.Fatalf("回填层级：行业=%d 概念=%d", lv2, lv0)
	}
}

func TestDeriveParentsPure(t *testing.T) {
	parents := map[string][]string{
		"P1": {"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"},
		"P2": {"k", "l"},
	}
	children := map[string][]string{
		"full":  {"a", "b"},
		"tol":   {"a", "b", "c", "d", "e", "f", "g", "h", "i", "z"}, // 9/10 覆盖
		"fail":  {"a", "k", "x"},
		"empty": nil,
	}
	got := DeriveParents(children, parents)
	if got["full"].Parent != "P1" || got["full"].Cover != 1 {
		t.Fatalf("全包含：%+v", got["full"])
	}
	if got["tol"].Parent != "P1" || math.Abs(got["tol"].Cover-0.9) > 1e-9 {
		t.Fatalf("容差覆盖：%+v", got["tol"])
	}
	if got["fail"].Parent != "" || got["empty"].Parent != "" {
		t.Fatalf("推不出应为空：%+v %+v", got["fail"], got["empty"])
	}
}

// v4 P4：落库后按成分推导上一级；推不出时保留库里原有的上一级。
func TestDeriveIndustryParents(t *testing.T) {
	st := openBoardsStore(t)
	ctx := context.Background()
	seedIndustryLevels(t, st, 100)
	stats, err := st.DeriveIndustryParents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 2 || stats[0].Full != 3 || stats[1].Full != 3 || len(stats[0].Failed)+len(stats[1].Failed) != 0 {
		t.Fatalf("推导统计=%+v", stats)
	}
	boards, err := st.IndustryBoards(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"881386": "881385", "881389": "881385", "881319": "881318", "881387": "881386", "881388": "881386", "881321": "881319"}
	levels := map[string]int{}
	for _, b := range boards {
		levels[b.Code] = b.Level
		if p, ok := want[b.Code]; ok && b.ParentCode != p {
			t.Errorf("%s 上一级=%q，want %q", b.Code, b.ParentCode, p)
		}
	}
	if levels["881385"] != 1 || levels["881386"] != 2 || levels["881387"] != 3 || len(boards) != 8 {
		t.Fatalf("层级=%v", levels)
	}
	// 第二轮：二级“半导体”成分变成与一级完全不相交（推不出）→ 保留原来的上一级；同步写入的空 parent_code 不覆盖。
	if err := st.ReplaceBoardSync(ctx, BoardSyncResult{
		Boards:       []Board{{Code: "881319", Name: "半导体", Kind: BoardIndustry}},
		Members:      map[string][]string{"881319": {"300001", "300002"}},
		SyncedBoards: []string{"881319"}, UpdatedAt: 200,
	}); err != nil {
		t.Fatal(err)
	}
	stats, err = st.DeriveIndustryParents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats[0].Failed) != 1 || stats[0].KeptParent != 1 {
		t.Fatalf("推不出的统计=%+v", stats[0])
	}
	boards, _ = st.IndustryBoards(ctx)
	for _, b := range boards {
		if b.Code == "881319" && b.ParentCode != "881318" {
			t.Fatalf("推不出时应保留原上一级：%+v", b)
		}
	}
	if has, err := st.HasIndustryLevel(ctx, 1); err != nil || !has {
		t.Fatalf("HasIndustryLevel(1)=%v err=%v", has, err)
	}
}
