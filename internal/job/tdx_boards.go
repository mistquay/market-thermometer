package job

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	ds "market-thermometer/internal/datasource"
	"market-thermometer/internal/datasource/tdx"
	"market-thermometer/internal/store"
)

// T1：通达信 MAC 行业/概念板块同步。每天一次，跟随 -schedule（cmdServe 只在 schedule=true 时启动 Run）。
// 单连接串行调用，接口间隔 ≥350ms，单轮调用数上限 3000：超出停止本轮、不写库（旧数据保留），下轮再试。
// 单个板块失败只跳过该板块（旧成员保留）；板块列表失败整类保留旧数据；MAC 不可用不阻塞其他同步、
// 不清空已有数据，行业映射回退到现有来源（web.industryAttribution）。失败写入源健康（host=tdx-mac）。

const (
	tdxBoardGap                 = 350 * time.Millisecond // 接口间隔下限
	tdxBoardMaxCalls            = 3000                   // 单轮调用上限
	tdxBoardListPage            = 150                    // 板块列表单页（gotdx DefaultMACBoardPageSize）
	tdxBoardMemberPage          = 80                     // 成分股单页（gotdx DefaultMACBoardStockPage）
	tdxBoardHealthHost          = "tdx-mac"              // 源健康 host（TCP 协议，无 HTTP URL）
	tdxBoardEvery               = 24 * time.Hour         // 同步周期：每天一次
	tdxBoardMaxConsecutiveFails = 10                     // 成分连续失败达到该数视为连接中断，中止本轮
	tdxBoardCheckEvery          = time.Hour              // Run 检查周期（测试可注入更短值）
	tdxBoardBackoffBase         = time.Hour              // 失败退避起点：1h、2h、4h…
	tdxBoardBackoffMax          = 24 * time.Hour         // 失败退避上限
	// SettingTDXBoardsSync 记录最近一次成功落库的 Unix 毫秒，重启后不重复同步。
	SettingTDXBoardsSync = "tdx_boards.last_sync"
)

// TDXBoardStats 是一轮同步的统计（命令与日志用）。
type TDXBoardStats struct {
	IndustryBoards int
	ConceptBoards  int
	MemberRows     int
	Calls          int
	FailedBoards   int
	Truncated      bool // 调用上限截断：本轮不落库
	Persisted      bool
	DurationMS     int64
}

// TDXBoardSyncer 同步 MAC 行业/概念板块到 mt.db 的 board/board_member。
type TDXBoardSyncer struct {
	store      *store.Store
	newClient  func() (tdx.MACBoardClient, error)
	gap        time.Duration
	maxCalls   int
	every      time.Duration
	checkEvery time.Duration
	now        func() time.Time
	logf       func(string, ...any)

	mu         sync.Mutex
	running    bool
	last       TDXBoardStats
	failStreak int       // 连续失败轮数（仅内存，重启清零）
	nextRetry  time.Time // 失败退避的最早重试时刻；零值表示无退避
}

func NewTDXBoardSyncer(st *store.Store) *TDXBoardSyncer {
	return &TDXBoardSyncer{
		store: st, newClient: tdx.NewMACBoardClient,
		gap: tdxBoardGap, maxCalls: tdxBoardMaxCalls, every: tdxBoardEvery, checkEvery: tdxBoardCheckEvery,
		now: time.Now, logf: log.Printf,
	}
}

// LastStats 返回最近一轮统计。
func (s *TDXBoardSyncer) LastStats() TDXBoardStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// SetNewClient 替换客户端工厂（仅测试用，生产不调用；参照 store.HoldDuckWriteLock 测试缝先例）。
func (s *TDXBoardSyncer) SetNewClient(fn func() (tdx.MACBoardClient, error)) {
	s.newClient = fn
}

// Run 每天同步一次（挂服务生命周期 ctx，-schedule=false 时不会被启动）。
// 启动时距上次成功落库不足 24 小时则跳过，避免重启重复请求。
// RT2：同步失败（连接失败或未落库）后按 1h、2h、4h…最长 24h 指数退避，
// 退避状态仅放内存（重启后重新计）；成功落库后清零，恢复每天一次。
func (s *TDXBoardSyncer) Run(ctx context.Context) {
	t := time.NewTicker(s.checkEvery)
	defer t.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		s.runOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// runOnce 执行一次检查：due 且已到退避时刻才同步一轮，并按结果更新退避状态（RT2）。
// 抽成独立方法便于用假时钟确定性测试退避 progression 与成功清零。
func (s *TDXBoardSyncer) runOnce(ctx context.Context) {
	if !s.due(ctx) {
		return
	}
	s.mu.Lock()
	next := s.nextRetry
	s.mu.Unlock()
	if s.now().Before(next) {
		return
	}
	stats, err := s.SyncOnce(ctx)
	s.mu.Lock()
	if err != nil || !stats.Persisted {
		s.failStreak++
		delay := s.backoffDelay()
		s.nextRetry = s.now().Add(delay)
		s.mu.Unlock()
		s.logf("TDX 板块同步失败（保留旧数据，行业映射回退现有来源），%s 后重试：%v", delay, err)
	} else {
		s.failStreak = 0
		s.nextRetry = time.Time{}
		s.mu.Unlock()
	}
}

// backoffDelay 按连续失败轮数计算退避时长：1h、2h、4h…封顶 24h（调用方持有 s.mu）。
func (s *TDXBoardSyncer) backoffDelay() time.Duration {
	delay := tdxBoardBackoffBase
	for i := 1; i < s.failStreak && delay < tdxBoardBackoffMax; i++ {
		delay *= 2
	}
	if delay > tdxBoardBackoffMax {
		delay = tdxBoardBackoffMax
	}
	return delay
}

func (s *TDXBoardSyncer) due(ctx context.Context) bool {
	v, err := s.store.Setting(ctx, SettingTDXBoardsSync)
	if err != nil || v == "" {
		return true
	}
	ms, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return true
	}
	return s.now().Sub(time.UnixMilli(ms)) >= s.every
}

// SyncOnce 执行一轮同步（mt tdx boards-sync 一次性命令与每日任务共用）。
// 列表完整且未截断才落库；否则保留旧数据。MAC 连接失败直接返回错误，不触碰已有数据。
func (s *TDXBoardSyncer) SyncOnce(ctx context.Context) (TDXBoardStats, error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return TDXBoardStats{}, errBusySync
	}
	s.running = true
	s.mu.Unlock()
	started := s.now()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	stats := TDXBoardStats{}
	client, err := s.newClient()
	if err != nil {
		ds.RecordSourceHealth(tdxBoardHealthHost, 0, 0, true)
		return stats, fmt.Errorf("TDX MAC 连接失败：%w", err)
	}
	defer func() { _ = client.Close() }()

	calls := 0
	truncated := false
	// pace 在每次接口调用前保证间隔（首次不等待）；调用上限在此统一拦截。
	pace := func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if calls >= s.maxCalls {
			truncated = true
			return errors.New("调用上限")
		}
		if calls > 0 && s.gap > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.gap):
			}
		}
		calls++
		return nil
	}

	type kindSpec struct {
		kind string
		typ  uint16
	}
	kinds := []kindSpec{{store.BoardIndustry, tdx.BoardTypeIndustry}, {store.BoardConcept, tdx.BoardTypeConcept}}
	boardsByKind := map[string][]tdx.MACBoard{}
	completeKinds := []string{}
	fetchLists := func() {
		for _, spec := range kinds {
			if _, done := boardsByKind[spec.kind]; done {
				continue
			}
			list, err := s.fetchBoardList(ctx, client, spec.typ, pace)
			if err != nil {
				s.logf("TDX %s 板块列表获取失败（该类保留旧数据）：%v", spec.kind, err)
				continue
			}
			boardsByKind[spec.kind] = list
			completeKinds = append(completeKinds, spec.kind)
		}
	}
	fetchLists()
	// 两类列表都失败且未截断：重建连接重试一次（主站可能刚断连，拨号成功不代表协议可用）。
	if len(completeKinds) == 0 && !truncated && ctx.Err() == nil {
		s.logf("TDX 板块列表首轮全部失败，重建连接重试一次")
		_ = client.Close()
		if c2, err2 := s.newClient(); err2 == nil {
			client = c2
			fetchLists()
		}
	}
	stats.Calls = calls
	stats.Truncated = truncated
	if len(completeKinds) == 0 {
		stats.DurationMS = s.now().Sub(started).Milliseconds()
		s.mu.Lock()
		s.last = stats
		s.mu.Unlock()
		return stats, errors.New("行业与概念板块列表均获取失败")
	}

	members := map[string][]string{}
	synced := []string{}
	allBoards := []store.Board{}
	for _, spec := range kinds {
		for _, b := range boardsByKind[spec.kind] {
			allBoards = append(allBoards, store.Board{Code: b.Code, Name: b.Name, Kind: spec.kind})
		}
	}
	consecutiveFails := 0
	aborted := false
	for _, spec := range kinds {
		for _, b := range boardsByKind[spec.kind] {
			if truncated || aborted || ctx.Err() != nil {
				break
			}
			codes, err := s.fetchBoardMembers(ctx, client, b.Code, pace)
			if err != nil {
				stats.FailedBoards++
				consecutiveFails++
				s.logf("TDX 板块 %s（%s）成分获取失败，跳过并保留旧成员：%v", b.Code, b.Name, err)
				if consecutiveFails >= tdxBoardMaxConsecutiveFails {
					aborted = true
					s.logf("TDX 板块成分连续 %d 次失败，疑似连接中断，中止本轮（保留旧数据）", consecutiveFails)
					break
				}
				continue
			}
			consecutiveFails = 0
			members[b.Code] = codes
			synced = append(synced, b.Code)
			stats.MemberRows += len(codes)
		}
	}
	stats.Calls = calls
	stats.Truncated = truncated
	stats.IndustryBoards = len(boardsByKind[store.BoardIndustry])
	stats.ConceptBoards = len(boardsByKind[store.BoardConcept])

	// 截断、连续失败中止或 ctx 结束：本轮不完整，不落库，旧数据完整保留，下轮继续。
	if truncated || aborted || ctx.Err() != nil {
		stats.DurationMS = s.now().Sub(started).Milliseconds()
		s.mu.Lock()
		s.last = stats
		s.mu.Unlock()
		if truncated {
			s.logf("TDX 板块同步本轮截断（调用 %d 次，上限 %d），保留旧数据，下轮继续", calls, s.maxCalls)
		}
		if aborted {
			return stats, errors.New("板块成分连续失败过多，本轮中止")
		}
		return stats, nil
	}

	res := store.BoardSyncResult{
		Boards: allBoards, Members: members, SyncedBoards: synced,
		CompleteKinds: completeKinds, UpdatedAt: s.now().UnixMilli(),
	}
	if err := s.store.ReplaceBoardSync(ctx, res); err != nil {
		stats.DurationMS = s.now().Sub(started).Milliseconds()
		s.mu.Lock()
		s.last = stats
		s.mu.Unlock()
		return stats, fmt.Errorf("TDX 板块落库失败（旧数据保留）：%w", err)
	}
	if err := s.store.SetSetting(ctx, SettingTDXBoardsSync, strconv.FormatInt(res.UpdatedAt, 10)); err != nil {
		s.logf("TDX 板块同步时间标记写入失败：%v", err)
	}
	stats.Persisted = true
	stats.DurationMS = s.now().Sub(started).Milliseconds()
	s.mu.Lock()
	s.last = stats
	s.mu.Unlock()
	s.logf("TDX 板块同步完成：行业 %d、概念 %d、成员 %d 行、调用 %d 次、失败板块 %d、耗时 %dms",
		stats.IndustryBoards, stats.ConceptBoards, stats.MemberRows, stats.Calls, stats.FailedBoards, stats.DurationMS)
	return stats, nil
}

// fetchBoardList 分页拉取一类板块列表。首页为空按失败处理（返回空记源健康）；
// 后续空页或不足一页视为结束。任一页错误整类失败。
func (s *TDXBoardSyncer) fetchBoardList(ctx context.Context, client tdx.MACBoardClient, typ uint16, pace func() error) ([]tdx.MACBoard, error) {
	out := []tdx.MACBoard{}
	seen := map[string]bool{}
	for start := 0; ; start += tdxBoardListPage {
		if err := pace(); err != nil {
			return nil, err
		}
		t0 := time.Now()
		page, err := client.BoardListPage(typ, uint16(start), tdxBoardListPage)
		if err != nil {
			ds.RecordSourceHealth(tdxBoardHealthHost, 0, time.Since(t0), true)
			return nil, err
		}
		if len(page) == 0 {
			if start == 0 {
				ds.RecordSourceHealth(tdxBoardHealthHost, 200, time.Since(t0), true)
				return nil, errors.New("板块列表返回空")
			}
			ds.RecordSourceHealth(tdxBoardHealthHost, 200, time.Since(t0), false)
			break
		}
		ds.RecordSourceHealth(tdxBoardHealthHost, 200, time.Since(t0), false)
		for _, b := range page {
			if !seen[b.Code] {
				seen[b.Code] = true
				out = append(out, b)
			}
		}
		if len(page) < tdxBoardListPage {
			break
		}
	}
	return out, nil
}

// fetchBoardMembers 分页拉取一个板块的全部成分。首页为空按失败处理（跳过该板块）。
func (s *TDXBoardSyncer) fetchBoardMembers(ctx context.Context, client tdx.MACBoardClient, boardCode string, pace func() error) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for start := uint32(0); ; start += tdxBoardMemberPage {
		if err := pace(); err != nil {
			return nil, err
		}
		t0 := time.Now()
		page, err := client.BoardMembersPage(boardCode, start, tdxBoardMemberPage)
		if err != nil {
			ds.RecordSourceHealth(tdxBoardHealthHost, 0, time.Since(t0), true)
			return nil, err
		}
		if len(page) == 0 {
			if start == 0 {
				ds.RecordSourceHealth(tdxBoardHealthHost, 200, time.Since(t0), true)
				return nil, errors.New("板块成分返回空")
			}
			ds.RecordSourceHealth(tdxBoardHealthHost, 200, time.Since(t0), false)
			break
		}
		ds.RecordSourceHealth(tdxBoardHealthHost, 200, time.Since(t0), false)
		for _, m := range page {
			if !seen[m.Code] {
				seen[m.Code] = true
				out = append(out, m.Code)
			}
		}
		if len(page) < tdxBoardMemberPage {
			break
		}
	}
	return out, nil
}
