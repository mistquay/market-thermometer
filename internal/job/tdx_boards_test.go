package job

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/store"
)

// fakeMAC 是脚本化的 MAC 板块客户端（不真连网络）：按 start/pageSize 切片返回，
// 记录调用次数；failBoards/listErr 注入失败。
type fakeMAC struct {
	mu         sync.Mutex
	lists      map[uint16][]tdx.MACBoard
	members    map[string][]tdx.MACMember
	failBoards map[string]bool
	listErr    map[uint16]error
	calls      int
}

func (f *fakeMAC) BoardListPage(typ uint16, start, pageSize uint16) ([]tdx.MACBoard, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if err := f.listErr[typ]; err != nil {
		return nil, err
	}
	list := f.lists[typ]
	if int(start) >= len(list) {
		return nil, nil
	}
	end := min(int(start)+int(pageSize), len(list))
	return slices.Clone(list[start:end]), nil
}

func (f *fakeMAC) BoardMembersPage(boardCode string, start uint32, pageSize uint8) ([]tdx.MACMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.failBoards[boardCode] {
		return nil, errors.New("板块断连")
	}
	list := f.members[boardCode]
	if int(start) >= len(list) {
		return nil, nil
	}
	end := min(int(start)+int(pageSize), len(list))
	return slices.Clone(list[start:end]), nil
}

func (f *fakeMAC) Close() error { return nil }

func (f *fakeMAC) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func newBoardSyncer(t *testing.T, f *fakeMAC, maxCalls int) (*TDXBoardSyncer, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "tdx-boards.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := NewTDXBoardSyncer(st)
	s.newClient = func() (tdx.MACBoardClient, error) { return f, nil }
	s.gap = 0 // 测试不等待 350ms 间隔
	s.maxCalls = maxCalls
	s.logf = func(string, ...any) {}
	return s, st
}

func membersOf(t *testing.T, st *store.Store, board string) []string {
	t.Helper()
	m, err := st.BoardMembers(context.Background(), board)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func macMembers(codes ...string) []tdx.MACMember {
	out := make([]tdx.MACMember, 0, len(codes))
	for _, c := range codes {
		out = append(out, tdx.MACMember{Code: c})
	}
	return out
}

// T1：多页成分与多页列表全部取回并落库。
func TestTDXBoardSyncMultiPage(t *testing.T) {
	// 行业列表 160 个（2 页），首个板块成分 170 只（3 页）。
	industry := make([]tdx.MACBoard, 0, 160)
	for i := range 160 {
		industry = append(industry, tdx.MACBoard{Code: "88" + strconv.Itoa(1000+i), Name: "行业"})
	}
	members := make([]tdx.MACMember, 0, 170)
	for i := range 170 {
		members = append(members, tdx.MACMember{Code: strconv.Itoa(600000 + i)})
	}
	f := &fakeMAC{
		lists:   map[uint16][]tdx.MACBoard{tdx.BoardTypeIndustry: industry, tdx.BoardTypeConcept: {{Code: "885001", Name: "概念"}}},
		members: map[string][]tdx.MACMember{industry[0].Code: members, "885001": macMembers("600000")},
	}
	// 其余板块成分给 1 只，避免空首页失败。
	for _, b := range industry[1:] {
		f.members[b.Code] = macMembers("600001")
	}
	s, st := newBoardSyncer(t, f, 3000)
	stats, err := s.SyncOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !stats.Persisted || stats.Truncated || stats.FailedBoards != 0 {
		t.Fatalf("stats=%+v，want 落库且无失败", stats)
	}
	if stats.IndustryBoards != 160 || stats.ConceptBoards != 1 {
		t.Fatalf("板块数=%+v", stats)
	}
	if got := membersOf(t, st, industry[0].Code); len(got) != 170 {
		t.Fatalf("多页成分=%d 行，want 170", len(got))
	}
	if stats.MemberRows != 170+159+1 {
		t.Fatalf("成员行数=%d，want %d", stats.MemberRows, 170+159+1)
	}
	// 列表 2+1 页 + 成分 3+159+1 页 = 166 次调用。
	if stats.Calls != 166 {
		t.Fatalf("调用次数=%d，want 166", stats.Calls)
	}
}

// T1：单板块失败只跳过该板块，旧成员保留；其余板块正常替换。
func TestTDXBoardSyncSkipsFailedBoard(t *testing.T) {
	f := &fakeMAC{
		lists: map[uint16][]tdx.MACBoard{
			tdx.BoardTypeIndustry: {{Code: "880001", Name: "银行"}, {Code: "880002", Name: "证券"}},
			tdx.BoardTypeConcept:  {},
		},
		members:    map[string][]tdx.MACMember{"880001": macMembers("600000"), "880002": macMembers("600001")},
		failBoards: map[string]bool{},
	}
	s, st := newBoardSyncer(t, f, 3000)
	// 概念列表空首页 → 该类失败保留旧数据；先种一轮旧数据。
	f.lists[tdx.BoardTypeConcept] = []tdx.MACBoard{{Code: "885001", Name: "概念"}}
	f.members["885001"] = macMembers("600000")
	if _, err := s.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	// 第二轮：880002 失败。
	f.failBoards["880002"] = true
	f.members["880001"] = macMembers("600000", "600009")
	stats, err := s.SyncOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if stats.FailedBoards != 1 || !stats.Persisted {
		t.Fatalf("stats=%+v，want 失败 1 且落库", stats)
	}
	if got := membersOf(t, st, "880002"); !slices.Equal(got, []string{"600001"}) {
		t.Fatalf("失败板块旧成员应保留：%v", got)
	}
	if got := membersOf(t, st, "880001"); !slices.Equal(got, []string{"600000", "600009"}) {
		t.Fatalf("成功板块应替换：%v", got)
	}
}

// T1：调用上限截断——停止本轮、不落库、旧数据完整保留。
func TestTDXBoardSyncCallCapTruncates(t *testing.T) {
	industry := make([]tdx.MACBoard, 0, 20)
	for i := range 20 {
		industry = append(industry, tdx.MACBoard{Code: "88" + strconv.Itoa(2000+i), Name: "行业"})
	}
	f := &fakeMAC{
		lists:   map[uint16][]tdx.MACBoard{tdx.BoardTypeIndustry: industry, tdx.BoardTypeConcept: {{Code: "885001", Name: "概念"}}},
		members: map[string][]tdx.MACMember{"885001": macMembers("600000")},
	}
	for _, b := range industry {
		f.members[b.Code] = macMembers("600001")
	}
	s, st := newBoardSyncer(t, f, 3000)
	if _, err := s.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	old := membersOf(t, st, industry[0].Code)
	// 第二轮上限 5 次：列表 2 次 + 成分 3 次即截断。
	s.maxCalls = 5
	stats, err := s.SyncOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !stats.Truncated || stats.Persisted {
		t.Fatalf("stats=%+v，want 截断且不落库", stats)
	}
	if stats.Calls > 5 {
		t.Fatalf("调用次数=%d，超过上限 5", stats.Calls)
	}
	if got := membersOf(t, st, industry[0].Code); !slices.Equal(got, old) {
		t.Fatalf("截断轮旧数据应保留：%v → %v", old, got)
	}
}

// T1：一类列表失败整类保留旧数据，另一类正常替换；两类都失败返回错误不动数据。
func TestTDXBoardSyncListFailureKeepsKind(t *testing.T) {
	f := &fakeMAC{
		lists: map[uint16][]tdx.MACBoard{
			tdx.BoardTypeIndustry: {{Code: "880001", Name: "银行"}},
			tdx.BoardTypeConcept:  {{Code: "885001", Name: "概念"}},
		},
		members: map[string][]tdx.MACMember{"880001": macMembers("600000"), "885001": macMembers("600000")},
	}
	s, st := newBoardSyncer(t, f, 3000)
	if _, err := s.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.listErr = map[uint16]error{tdx.BoardTypeConcept: errors.New("超时")}
	f.members["880001"] = macMembers("600009")
	stats, err := s.SyncOnce(context.Background())
	if err != nil || !stats.Persisted {
		t.Fatalf("行业应正常落库：stats=%+v err=%v", stats, err)
	}
	if got := membersOf(t, st, "885001"); !slices.Equal(got, []string{"600000"}) {
		t.Fatalf("概念列表失败应保留旧成员：%v", got)
	}
	if got := membersOf(t, st, "880001"); !slices.Equal(got, []string{"600009"}) {
		t.Fatalf("行业应替换：%v", got)
	}
	// 两类都失败。
	f.listErr[tdx.BoardTypeIndustry] = errors.New("超时")
	if _, err := s.SyncOnce(context.Background()); err == nil {
		t.Fatal("两类列表都失败应返回错误")
	}
	if got := membersOf(t, st, "880001"); !slices.Equal(got, []string{"600009"}) {
		t.Fatalf("双失败不应动数据：%v", got)
	}
}

// T1：MAC 连接失败不触碰已有数据；每天一次（24h 内重启不重复请求）。
func TestTDXBoardSyncConnectFailureAndDailyGate(t *testing.T) {
	f := &fakeMAC{
		lists: map[uint16][]tdx.MACBoard{
			tdx.BoardTypeIndustry: {{Code: "880001", Name: "银行"}},
			tdx.BoardTypeConcept:  {},
		},
		members: map[string][]tdx.MACMember{"880001": macMembers("600000")},
	}
	s, st := newBoardSyncer(t, f, 3000)
	s.newClient = func() (tdx.MACBoardClient, error) { return nil, errors.New("连接被拒") }
	if _, err := s.SyncOnce(context.Background()); err == nil {
		t.Fatal("连接失败应返回错误")
	}
	if boards, err := st.Boards(context.Background(), ""); err != nil || len(boards) != 0 {
		t.Fatalf("连接失败不应写数据：%v err=%v", boards, err)
	}
	// 连接失败写入源健康（host=tdx-mac）。
	found := false
	for _, h := range ds.SourceHealthSnapshot() {
		if h.Host == "tdx-mac" && h.Requests > 0 && h.Failures > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("MAC 失败应记入源健康 tdx-mac")
	}
	s.newClient = func() (tdx.MACBoardClient, error) { return f, nil }
	if !s.due(context.Background()) {
		t.Fatal("从未同步应 due")
	}
	if _, err := s.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.due(context.Background()) {
		t.Fatal("刚同步完 24h 内不应 due")
	}
	s.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if !s.due(context.Background()) {
		t.Fatal("超过 24h 应 due")
	}
	// ctx 已取消的 Run 不发请求。
	before := f.callCount()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.Run(ctx)
	if f.callCount() != before {
		t.Fatal("ctx 取消后 Run 不应请求")
	}
}

// T1：两类列表首轮都失败时重建连接重试一次（主站拨号成功不代表协议可用）。
func TestTDXBoardSyncReconnectsOnceOnListFailure(t *testing.T) {
	bad := &fakeMAC{listErr: map[uint16]error{tdx.BoardTypeIndustry: errors.New("EOF"), tdx.BoardTypeConcept: errors.New("EOF")}}
	good := &fakeMAC{
		lists: map[uint16][]tdx.MACBoard{
			tdx.BoardTypeIndustry: {{Code: "880001", Name: "银行"}},
			tdx.BoardTypeConcept:  {{Code: "885001", Name: "概念"}},
		},
		members: map[string][]tdx.MACMember{"880001": macMembers("600000"), "885001": macMembers("600000")},
	}
	s, st := newBoardSyncer(t, bad, 3000)
	builds := 0
	s.newClient = func() (tdx.MACBoardClient, error) {
		builds++
		if builds == 1 {
			return bad, nil
		}
		return good, nil
	}
	stats, err := s.SyncOnce(context.Background())
	if err != nil || !stats.Persisted {
		t.Fatalf("重建连接后应落库：stats=%+v err=%v", stats, err)
	}
	if builds != 2 {
		t.Fatalf("客户端构造次数=%d，want 2（失败重建一次）", builds)
	}
	if got := membersOf(t, st, "880001"); !slices.Equal(got, []string{"600000"}) {
		t.Fatalf("成员=%v", got)
	}
}

// T1：成分连续失败达到上限视为连接中断，中止本轮不落库，旧数据保留。
func TestTDXBoardSyncAbortsOnConsecutiveFailures(t *testing.T) {
	industry := make([]tdx.MACBoard, 0, 12)
	for i := range 12 {
		industry = append(industry, tdx.MACBoard{Code: "88" + strconv.Itoa(3000+i), Name: "行业"})
	}
	f := &fakeMAC{
		lists:   map[uint16][]tdx.MACBoard{tdx.BoardTypeIndustry: industry, tdx.BoardTypeConcept: {{Code: "885001", Name: "概念"}}},
		members: map[string][]tdx.MACMember{"885001": macMembers("600000")},
	}
	for _, b := range industry {
		f.members[b.Code] = macMembers("600001")
	}
	s, st := newBoardSyncer(t, f, 3000)
	if _, err := s.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	old := membersOf(t, st, industry[0].Code)
	// 全部行业板块失败。
	f.failBoards = map[string]bool{}
	for _, b := range industry {
		f.failBoards[b.Code] = true
	}
	stats, err := s.SyncOnce(context.Background())
	if err == nil {
		t.Fatal("连续失败中止应返回错误")
	}
	if stats.Persisted || stats.FailedBoards != tdxBoardMaxConsecutiveFails {
		t.Fatalf("stats=%+v，want 不落库且失败 %d 个后中止", stats, tdxBoardMaxConsecutiveFails)
	}
	if got := membersOf(t, st, industry[0].Code); !slices.Equal(got, old) {
		t.Fatalf("中止轮旧数据应保留：%v → %v", old, got)
	}
}
