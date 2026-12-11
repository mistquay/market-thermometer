package job

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/store"
)

// ---- v4 P4：行业三级同步 ----

func levelFake() *fakeMAC {
	return &fakeMAC{
		lists: map[uint16][]tdx.MACBoard{
			tdx.BoardTypeIndustry:   {{Code: "881386", Name: "全国性银行"}, {Code: "881394", Name: "证券"}},
			tdx.BoardTypeIndustryL1: {{Code: "881385", Name: "银行"}, {Code: "881393", Name: "非银金融"}},
			// 三级里 881394 与二级同码（不再细分的二级行业），只按二级保存。
			tdx.BoardTypeIndustryL3: {{Code: "881387", Name: "国有大型银行"}, {Code: "881394", Name: "证券"}},
			tdx.BoardTypeConcept:    {{Code: "885001", Name: "国企改革"}},
		},
		members: map[string][]tdx.MACMember{
			"881386": macMembers("601398", "600036"),
			"881394": macMembers("600030"),
			"881385": macMembers("601398", "600036"),
			"881393": macMembers("600030", "601318"),
			"881387": macMembers("601398"),
			"885001": macMembers("601398"),
		},
		failBoards: map[string]bool{},
	}
}

func TestTDXBoardSyncIndustryLevels(t *testing.T) {
	f := levelFake()
	s, st := newBoardSyncer(t, f, 3000)
	ctx := context.Background()
	stats, err := s.SyncOnce(ctx)
	if err != nil || !stats.Persisted {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
	if stats.L1Boards != 2 || stats.IndustryBoards != 2 || stats.L3Boards != 1 || stats.ConceptBoards != 1 {
		t.Fatalf("各级板块数=%+v，want 一级 2、二级 2、三级 1（去掉同码）、概念 1", stats)
	}
	boards, err := st.IndustryBoards(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]store.Board{}
	for _, b := range boards {
		got[b.Code] = b
	}
	if b := got["881394"]; b.Kind != store.BoardIndustry || b.Level != 2 || b.ParentCode != "881393" {
		t.Fatalf("同码板块应保留为二级并推出一级：%+v", b)
	}
	if b := got["881386"]; b.ParentCode != "881385" {
		t.Fatalf("二级 → 一级：%+v", b)
	}
	if b := got["881387"]; b.Kind != store.BoardIndustryL3 || b.Level != 3 || b.ParentCode != "881386" {
		t.Fatalf("三级 → 二级：%+v", b)
	}
	if b, _, _ := st.StockPrimaryIndustry(ctx, "601398"); b.Code != "881386" {
		t.Fatalf("主行业仍是二级：%+v", b)
	}

	// 第二轮：二级列表取不到 → 一级、三级本轮不动（旧数据保留），概念照常更新。
	f.listErr = map[uint16]error{tdx.BoardTypeIndustry: errors.New("超时")}
	f.lists[tdx.BoardTypeIndustryL3] = nil
	f.members["885001"] = macMembers("600036")
	stats, err = s.SyncOnce(ctx)
	if err != nil || !stats.Persisted {
		t.Fatalf("概念应落库：stats=%+v err=%v", stats, err)
	}
	if got := membersOf(t, st, "881387"); !slices.Equal(got, []string{"601398"}) {
		t.Fatalf("二级缺失时三级应保留：%v", got)
	}
	if got := membersOf(t, st, "885001"); !slices.Equal(got, []string{"600036"}) {
		t.Fatalf("概念应更新：%v", got)
	}
}

// flakyMAC 第一次取某些板块的成分时断连（模拟 MAC 主站约 90 次调用后断开），重建连接后正常。
type flakyMAC struct {
	*fakeMAC
	broken map[string]bool
}

func (f *flakyMAC) BoardMembersPage(code string, start uint32, size uint8) ([]tdx.MACMember, error) {
	if f.broken[code] {
		f.calls++
		return nil, errors.New("no available connection")
	}
	return f.fakeMAC.BoardMembersPage(code, start, size)
}

func TestTDXBoardSyncReconnectsOnMemberFailure(t *testing.T) {
	base := levelFake()
	broken := &flakyMAC{fakeMAC: base, broken: map[string]bool{"881386": true}}
	healthy := &flakyMAC{fakeMAC: base, broken: map[string]bool{}}
	s, st := newBoardSyncer(t, base, 3000)
	builds := 0
	s.newClient = func() (tdx.MACBoardClient, error) {
		builds++
		if builds == 1 {
			return broken, nil
		}
		return healthy, nil
	}
	stats, err := s.SyncOnce(context.Background())
	if err != nil || !stats.Persisted {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
	if stats.Reconnects != 1 || stats.FailedBoards != 0 || builds != 2 {
		t.Fatalf("断连后应重建连接并重试成功：stats=%+v builds=%d", stats, builds)
	}
	if got := membersOf(t, st, "881386"); !slices.Equal(got, []string{"600036", "601398"}) {
		t.Fatalf("重试后的成分：%v", got)
	}
}

// 升级后库里还没有一级行业：本进程第一次检查不等 24 小时就同步；试过一次后恢复每天一次。
func TestTDXBoardDueWhenLevelsMissing(t *testing.T) {
	f := levelFake()
	s, st := newBoardSyncer(t, f, 3000)
	ctx := context.Background()
	if err := st.SetSetting(ctx, SettingTDXBoardsSync, strconv.FormatInt(time.Now().UnixMilli(), 10)); err != nil {
		t.Fatal(err)
	}
	if !s.due(ctx) {
		t.Fatal("没有一级行业时应补同步")
	}
	f.lists[tdx.BoardTypeIndustryL1] = nil // 一级列表取不到
	if _, err := s.SyncOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if s.due(ctx) {
		t.Fatal("本进程试过一次后按每天一次")
	}
}

// 只取到一级、三级列表（二级与概念都失败）：整轮按失败处理，不落空结果、不更新同步时间。
func TestTDXBoardSyncOnlyOuterLevelsFails(t *testing.T) {
	f := levelFake()
	f.listErr = map[uint16]error{tdx.BoardTypeIndustry: errors.New("超时"), tdx.BoardTypeConcept: errors.New("超时")}
	s, st := newBoardSyncer(t, f, 3000)
	stats, err := s.SyncOnce(context.Background())
	if err == nil || stats.Persisted {
		t.Fatalf("应按失败处理：stats=%+v err=%v", stats, err)
	}
	if v, _ := st.Setting(context.Background(), SettingTDXBoardsSync); v != "" {
		t.Fatalf("失败轮不应写同步时间：%q", v)
	}
}
