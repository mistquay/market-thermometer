package probe

import (
	"context"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bensema/gotdx/proto"
)

// Sec 是一个待测证券：通达信市场编号（深 0、沪 1、北 2）与六位代码。
type Sec struct {
	Market uint8  `json:"market"`
	Code   string `json:"code"`
}

// TencentKey 返回腾讯报价用的带市场前缀代码（sz/sh/bj）。
func (s Sec) TencentKey() string {
	switch s.Market {
	case 1:
		return "sh" + s.Code
	case 2:
		return "bj" + s.Code
	}
	return "sz" + s.Code
}

// Mixed 是批量报价里固定带上的指数与场内基金（V9b 要把自选与首页指数合并成一次批量请求）。
var Mixed = []Sec{
	{1, "000001"}, {0, "399001"}, {0, "399006"}, {1, "000300"}, {1, "000688"}, {2, "899050"},
	{1, "510300"}, {0, "159915"},
}

// Config 是一次实测的参数。所有间隔都是下限：通达信两次调用之间至少 TDXGap，腾讯至少 HTTPGap。
type Config struct {
	Focus      Sec           // 焦点个股（分时、逐笔、单只报价）
	Fresh      []Sec         // 新鲜度轮询的标的（同一批请求）
	Rounds     int           // 新鲜度轮询次数
	Interval   time.Duration // 新鲜度轮询间隔
	Reps       int           // 单项耗时样本数
	TDXGap     time.Duration
	HTTPGap    time.Duration
	TDXSizes   []int // 通达信批量报价的批量梯度（遇到失败或截断即停）
	HTTPSizes  []int // 腾讯批量报价的批量梯度
	ListPages  []int // 排序行情列表单页条数梯度
	ListSweeps int   // 全市场翻页次数（不高频：两次之间隔 ListGap）
	ListGap    time.Duration
	TickPolls  int           // 逐笔增量轮询次数
	TickEvery  time.Duration // 逐笔增量轮询间隔
	MaxHosts   int           // 最多比较几台通达信主站
	Skip       map[string]bool
}

// DefaultConfig 是默认参数：一轮约 4–5 分钟，对通达信每秒不超过约 2.5 次调用、对腾讯每秒不超过 1 次。
func DefaultConfig() Config {
	return Config{
		Focus:      Sec{1, "600519"},
		Fresh:      []Sec{{1, "600519"}, {0, "000001"}, {0, "300750"}, {1, "688981"}, {1, "000001"}, {1, "510300"}},
		Rounds:     60,
		Interval:   time.Second,
		Reps:       30,
		TDXGap:     400 * time.Millisecond,
		HTTPGap:    time.Second,
		TDXSizes:   []int{1, 10, 50, 80, 100, 150, 200, 300, 500},
		HTTPSizes:  []int{1, 10, 50, 80, 100, 150, 200},
		ListPages:  []int{80, 100, 200, 500, 1000, 2000},
		ListSweeps: 3,
		ListGap:    10 * time.Second,
		TickPolls:  10,
		TickEvery:  3 * time.Second,
		MaxHosts:   8,
	}
}

// Deps 是外部依赖（真实网络或测试替身）。
type Deps struct {
	Hosts   []string
	DialTDX func(host string) (Quoter, time.Duration, error)
	DialMAC func() (MAC, int, time.Duration, error)
	Get     HTTPGet
	Now     func() time.Time
	Sleep   func(context.Context, time.Duration)
	Log     io.Writer
}

// Report 是实测结果。主站只以序号标注（不记录地址）。
type Report struct {
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	Note       string `json:"note"`

	Hosts      []HostResult  `json:"hosts,omitempty"`
	BestHost   int           `json:"bestHost,omitempty"`
	TDXBatch   []BatchResult `json:"tdxBatch,omitempty"`
	HTTPBatch  []BatchResult `json:"tencentBatch,omitempty"`
	Freshness  []FreshResult `json:"freshness,omitempty"`
	Cross      *CrossResult  `json:"crossSource,omitempty"`
	Minute     *MinuteResult `json:"minute,omitempty"`
	Ticks      *TickResult   `json:"ticks,omitempty"`
	List       *ListResult   `json:"quotesList,omitempty"`
	Monitor    *MonitorRes   `json:"macMonitor,omitempty"`
	Boards     *BoardResult  `json:"macBoards,omitempty"`
	Errors     []string      `json:"errors,omitempty"`
	universe   []Sec
	quoterHost string
}

// HostResult 是一台通达信主站的连接与单只报价耗时。
type HostResult struct {
	Label     string  `json:"label"`
	ConnectMs float64 `json:"connectMs"`
	Quote     Summary `json:"quoteMs"`
	Err       string  `json:"err,omitempty"`
}

// BatchResult 是某个批量大小下的耗时与返回条数。
type BatchResult struct {
	Size     int     `json:"size"`
	Returned int     `json:"returnedMin"` // 多次请求里返回条数的最小值
	Latency  Summary `json:"latencyMs"`
	Bytes    int     `json:"bytes,omitempty"`
	Err      string  `json:"err,omitempty"`
}

// FreshResult 是某个源对一批标的按固定间隔轮询时快照的变化节奏与“快照时间 → 收到”的延迟。
type FreshResult struct {
	Source     string           `json:"source"`
	Polls      int              `json:"polls"`
	Latency    Summary          `json:"latencyMs"`
	ChangeGap  Summary          `json:"changeGapMs"`              // 同一标的相邻两次新快照的到达间隔
	FirstAge   Summary          `json:"firstSeenAgeMs"`           // 新快照第一次被看到时：本机时间 − 快照时间
	StampStep  Summary          `json:"stampStepMs"`              // 同一标的相邻两次新快照的快照时间差
	PerCode    map[string]int   `json:"snapshotsByCode"`          // 每只标的看到的不同快照数
	ServerLag  Summary          `json:"serverTimeLagMs,omitzero"` // 仅通达信：本机时间 − 报价 ServerTime（实测不是墙钟时间，见报告）
	Samples    []map[string]any `json:"samples,omitempty"`
	Errs       int              `json:"errors"`
	NoStampHit int              `json:"noStamp"` // 快照时间无效的次数
}

// CrossResult 用同一标的、同一累计成交量对齐两个源的同一笔快照：比较谁先看到，
// 并用腾讯的快照时间（交易所时间，精确到秒）推算通达信“快照 → 收到”的延迟。
type CrossResult struct {
	Matched          int     `json:"matched"`
	TDXLeadMs        Summary `json:"tdxMinusTencentFirstSeenMs"` // 负数表示通达信先看到
	TDXAgeMs         Summary `json:"tdxFirstSeenAgeMs"`          // 通达信首见时间 − 腾讯快照时间
	TencentAgeMs     Summary `json:"tencentFirstSeenAgeMs"`      // 腾讯首见时间 − 腾讯快照时间（同一批对齐样本）
	UnmatchedTDX     int     `json:"unmatchedTdx"`
	UnmatchedTencent int     `json:"unmatchedTencent"`
}

// MinuteResult 是 GetMinuteTimeData 的实测。
type MinuteResult struct {
	Latency        Summary          `json:"latencyMs"`
	Points         int              `json:"points"`
	ExpectedPoints int              `json:"expectedPoints"` // 到此刻已开始的交易分钟数
	LastPoints     []map[string]any `json:"lastPoints"`
	QuotePrice     float64          `json:"quotePrice"`
	Err            string           `json:"err,omitempty"`
}

// TickResult 是 GetTransactionData 的实测。
type TickResult struct {
	Latency     Summary          `json:"latencyMs"`
	MaxCount    []map[string]any `json:"maxCount"`    // 各请求条数下实际返回条数
	OffsetCheck map[string]any   `json:"offsetCheck"` // start=0 与 start=N 两页的时间范围
	Increments  []map[string]any `json:"increments"`  // 按间隔轮询 start=0 时每次新增条数
	Sample      []Tick           `json:"sample"`
	Err         string           `json:"err,omitempty"`
}

// ListResult 是 GetQuotesList 的实测。
type ListResult struct {
	PageSizes []map[string]any `json:"pageSizes"`
	PageSize  int              `json:"pageSize"`
	Sweeps    []map[string]any `json:"sweeps"`
	PageMs    Summary          `json:"pageMs"`
	Sample    []map[string]any `json:"sample"`
	Err       string           `json:"err,omitempty"`
}

// MonitorRes 是 GetMACMarketMonitor 的实测。
type MonitorRes struct {
	Host     int              `json:"host"`
	ConnMs   float64          `json:"connectMs"`
	Latency  Summary          `json:"latencyMs"`
	Markets  []map[string]any `json:"markets"`
	Paging   map[string]any   `json:"paging,omitempty"`
	ByType   map[string]any   `json:"samplesByType"`
	TypeHist map[string]int   `json:"typeCount"`
	Err      string           `json:"err,omitempty"`
}

// BoardResult 是 MAC 行业板块行情与板块成分报价的实测（V8 行业热力）。
type BoardResult struct {
	ListLatency    Summary          `json:"listMs"`
	Boards         int              `json:"boards"`
	Sample         []map[string]any `json:"sample"`
	MembersLatency Summary          `json:"membersMs"`
	MembersTotal   uint32           `json:"membersTotal"`
	MembersGot     int              `json:"membersGot"`
	MemberSample   []map[string]any `json:"memberSample"`
	Err            string           `json:"err,omitempty"`
}

type runner struct {
	cfg  Config
	deps Deps
	rep  *Report
	ctx  context.Context
	q    Quoter
}

func (r *runner) logf(format string, args ...any) {
	if r.deps.Log != nil {
		fmt.Fprintf(r.deps.Log, "%s %s\n", r.deps.Now().In(Shanghai).Format("15:04:05"), fmt.Sprintf(format, args...))
	}
}

func (r *runner) fail(section string, err error) string {
	msg := section + "：" + errText(err)
	r.rep.Errors = append(r.rep.Errors, msg)
	r.logf("失败 %s", msg)
	return errText(err)
}

func (r *runner) skip(name string) bool { return r.cfg.Skip[name] || r.ctx.Err() != nil }

// Run 执行一次实测。各段相互独立，某段失败只记错误不影响后续段。
func Run(ctx context.Context, cfg Config, deps Deps) *Report {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Sleep == nil {
		deps.Sleep = func(ctx context.Context, d time.Duration) {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
			case <-t.C:
			}
		}
	}
	r := &runner{cfg: cfg, deps: deps, ctx: ctx, rep: &Report{
		StartedAt: deps.Now().In(Shanghai).Format(time.RFC3339),
		Note:      "只读实测：不打开数据库、不写库；主站只以序号标注",
	}}
	defer func() {
		if r.q != nil {
			_ = r.q.Close()
		}
		r.rep.FinishedAt = deps.Now().In(Shanghai).Format(time.RFC3339)
	}()
	r.hosts()
	if r.q == nil {
		r.fail("通达信", fmt.Errorf("没有可用的行情主站，跳过通达信各项"))
	} else {
		if !r.skip("list") {
			r.list()
		}
		if !r.skip("batch") {
			r.tdxBatch()
		}
		if !r.skip("minute") {
			r.minute()
		}
		if !r.skip("ticks") {
			r.ticks()
		}
	}
	if !r.skip("tencent") {
		r.httpBatch()
	}
	if !r.skip("fresh") {
		r.freshness()
	}
	if !r.skip("mac") {
		r.mac()
	}
	return r.rep
}

// timed 执行 fn 并返回耗时；调用前按 gap 等待，保证两次请求之间的间隔下限。
func (r *runner) timed(gap time.Duration, fn func() error) (time.Duration, error) {
	r.deps.Sleep(r.ctx, gap)
	t0 := r.deps.Now()
	err := fn()
	return r.deps.Now().Sub(t0), err
}

// hosts 逐台连接通达信主站，各测 3 次单只报价，挑单只报价中位数最小的一台留作后续各项。
func (r *runner) hosts() {
	hosts := r.deps.Hosts
	if r.cfg.MaxHosts > 0 && len(hosts) > r.cfg.MaxHosts {
		hosts = hosts[:r.cfg.MaxHosts]
	}
	best := math.Inf(1)
	var bestQ Quoter
	for i, h := range hosts {
		if r.ctx.Err() != nil {
			break
		}
		res := HostResult{Label: fmt.Sprintf("主站#%d", i+1)}
		q, conn, err := r.deps.DialTDX(h)
		res.ConnectMs = ms(conn)
		if err != nil {
			res.Err = errText(err)
			r.rep.Hosts = append(r.rep.Hosts, res)
			continue
		}
		var lat []float64
		for range 3 {
			d, err := r.timed(r.cfg.TDXGap, func() error {
				_, err := q.Quotes([]uint8{r.cfg.Focus.Market}, []string{r.cfg.Focus.Code})
				return err
			})
			if err != nil {
				res.Err = errText(err)
				break
			}
			lat = append(lat, ms(d))
		}
		res.Quote = Summarize(lat)
		r.rep.Hosts = append(r.rep.Hosts, res)
		r.logf("%s 连接 %.0fms 单只报价中位数 %.0fms %s", res.Label, res.ConnectMs, res.Quote.P50, res.Err)
		if res.Err == "" && res.Quote.N > 0 && res.Quote.P50 < best {
			if bestQ != nil {
				_ = bestQ.Close()
			}
			best, bestQ, r.rep.BestHost, r.rep.quoterHost = res.Quote.P50, q, i+1, h
			continue
		}
		_ = q.Close()
	}
	r.q = bestQ
}

// reconnect 在出错后换一条新连接（同一台主站）。
func (r *runner) reconnect() bool {
	if r.q != nil {
		_ = r.q.Close()
		r.q = nil
	}
	q, _, err := r.deps.DialTDX(r.rep.quoterHost)
	if err != nil {
		r.fail("重连主站", err)
		return false
	}
	r.q = q
	return true
}

// list 实测排序行情列表：单页上限、全市场翻页次数与总耗时；顺带取得批量报价要用的证券池。
func (r *runner) list() {
	res := &ListResult{}
	r.rep.List = res
	for _, size := range r.cfg.ListPages {
		var got []proto.QuoteListItem
		d, err := r.timed(r.cfg.TDXGap, func() (err error) {
			got, err = r.q.List(0, uint16(size))
			return err
		})
		row := map[string]any{"request": size, "ms": ms(d), "returned": len(got)}
		if err != nil {
			row["err"] = errText(err)
			res.PageSizes = append(res.PageSizes, row)
			if !r.reconnect() {
				res.Err = errText(err)
				return
			}
			break
		}
		res.PageSizes = append(res.PageSizes, row)
		if len(got) > res.PageSize {
			res.PageSize = len(got)
		}
		if len(got) < size {
			break // 已到服务端单页上限
		}
	}
	if res.PageSize == 0 {
		res.Err = r.fail("排序行情列表", fmt.Errorf("单页一条都没有取到"))
		return
	}
	var pageMs []float64
	for sweep := range max(1, r.cfg.ListSweeps) {
		if sweep > 0 {
			r.deps.Sleep(r.ctx, r.cfg.ListGap)
		}
		if r.ctx.Err() != nil {
			return
		}
		t0 := r.deps.Now()
		seen := map[string]bool{}
		rows, dup, pages, bj, up, down, flat, zt, dt := 0, 0, 0, 0, 0, 0, 0, 0, 0
		var amount float64
		var all []proto.QuoteListItem
		var sweepErr error
		for start := 0; pages < 100; pages++ {
			var got []proto.QuoteListItem
			d, err := r.timed(r.cfg.TDXGap, func() (err error) {
				got, err = r.q.List(uint16(start), uint16(res.PageSize))
				return err
			})
			if err != nil {
				sweepErr = err
				break
			}
			pageMs = append(pageMs, ms(d))
			if len(got) == 0 {
				pages++
				break
			}
			for _, it := range got {
				k := fmt.Sprintf("%d:%s", it.Market, it.Code)
				if seen[k] {
					dup++
					continue
				}
				seen[k] = true
				rows++
				all = append(all, it)
				if it.Market == 2 {
					bj++
				}
				amount += it.Amount
				switch {
				case it.Price <= 0 || it.PreClose <= 0:
				case it.Price > it.PreClose:
					up++
				case it.Price < it.PreClose:
					down++
				default:
					flat++
				}
				if it.PreClose > 0 && it.Price > 0 {
					chg := it.Price/it.PreClose - 1
					lim := limitPct(it.Code)
					if chg >= lim-0.002 {
						zt++
					} else if chg <= -lim+0.002 {
						dt++
					}
				}
			}
			start += len(got)
			if len(got) < res.PageSize {
				pages++
				break
			}
		}
		row := map[string]any{
			"pages": pages, "rows": rows, "duplicates": dup, "bj": bj, "totalMs": ms(r.deps.Now().Sub(t0)),
			"up": up, "down": down, "flat": flat, "limitUpApprox": zt, "limitDownApprox": dt, "amountYi": round1(amount / 1e8),
		}
		if sweepErr != nil {
			row["err"] = errText(sweepErr)
			r.fail("排序行情列表翻页", sweepErr)
			if !r.reconnect() {
				return
			}
		}
		res.Sweeps = append(res.Sweeps, row)
		r.logf("排序行情列表第 %d 轮：%d 页 %d 条 用时 %.0fms", sweep+1, pages, rows, row["totalMs"])
		if sweep == 0 {
			r.rep.universe = pickUniverse(all)
			for i, it := range all {
				if i >= 3 {
					break
				}
				res.Sample = append(res.Sample, map[string]any{
					"market": it.Market, "code": it.Code, "price": it.Price, "preClose": it.PreClose, "vol": it.Vol,
					"amount": it.Amount, "serverTime": it.ServerTime, "riseSpeed": it.RiseSpeed, "turnover": it.Turnover,
					"inVol": it.InVol, "outVol": it.OutVol, "bid1": levelPrice(it.BidLevels), "ask1": levelPrice(it.AskLevels),
				})
			}
		}
	}
	res.PageMs = Summarize(pageMs)
}

func levelPrice(ls []proto.Level) float64 {
	if len(ls) == 0 {
		return 0
	}
	return ls[0].Price
}

// limitPct 粗略涨跌停幅度（不识别 ST 与新股，只用于实测时的量级核对）。
func limitPct(code string) float64 {
	switch {
	case strings.HasPrefix(code, "30"), strings.HasPrefix(code, "688"), strings.HasPrefix(code, "689"):
		return 0.20
	case strings.HasPrefix(code, "92"), strings.HasPrefix(code, "8"), strings.HasPrefix(code, "4"):
		return 0.30
	}
	return 0.10
}

// pickUniverse 从排序行情列表中按成交额取活跃个股，供批量报价梯度使用（指数与基金另外拼在前面）。
func pickUniverse(all []proto.QuoteListItem) []Sec {
	s := append([]proto.QuoteListItem(nil), all...)
	sort.SliceStable(s, func(i, j int) bool { return s[i].Amount > s[j].Amount })
	out := make([]Sec, 0, 600)
	for _, it := range s {
		if len(out) >= 600 {
			break
		}
		out = append(out, Sec{Market: it.Market, Code: it.Code})
	}
	return out
}

// batchSet 返回 n 只：先拼指数与基金，再从证券池补个股（证券池为空时用焦点与新鲜度标的凑）。
func (r *runner) batchSet(n int) []Sec {
	pool := append(append([]Sec(nil), Mixed...), r.rep.universe...)
	if len(r.rep.universe) == 0 {
		pool = append(pool, r.cfg.Fresh...)
	}
	seen := map[Sec]bool{}
	out := make([]Sec, 0, n)
	for _, s := range pool {
		if len(out) >= n {
			break
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// tdxBatch 实测通达信批量报价各批量大小的耗时与返回条数，遇到失败或截断即停。
func (r *runner) tdxBatch() {
	for _, size := range r.cfg.TDXSizes {
		set := r.batchSet(size)
		if len(set) < size {
			break
		}
		markets := make([]uint8, len(set))
		codes := make([]string, len(set))
		for i, s := range set {
			markets[i], codes[i] = s.Market, s.Code
		}
		res := BatchResult{Size: size, Returned: math.MaxInt}
		var lat []float64
		reps := max(3, r.cfg.Reps/3)
		for range reps {
			var got []proto.SecurityQuote
			d, err := r.timed(r.cfg.TDXGap, func() (err error) {
				got, err = r.q.Quotes(markets, codes)
				return err
			})
			if err != nil {
				res.Err = errText(err)
				r.reconnect()
				break
			}
			lat = append(lat, ms(d))
			res.Returned = min(res.Returned, len(got))
		}
		if res.Returned == math.MaxInt {
			res.Returned = 0
		}
		res.Latency = Summarize(lat)
		r.rep.TDXBatch = append(r.rep.TDXBatch, res)
		r.logf("通达信批量 %d 只：返回 %d 中位数 %.0fms P95 %.0fms %s", size, res.Returned, res.Latency.P50, res.Latency.P95, res.Err)
		if res.Err != "" || res.Returned < size || r.q == nil {
			break
		}
	}
}

// httpBatch 实测腾讯批量报价各批量大小的耗时与返回条数。
func (r *runner) httpBatch() {
	for _, size := range r.cfg.HTTPSizes {
		set := r.batchSet(size)
		if len(set) < size {
			break
		}
		keys := make([]string, len(set))
		for i, s := range set {
			keys[i] = s.TencentKey()
		}
		url := "https://qt.gtimg.cn/q=" + strings.Join(keys, ",")
		res := BatchResult{Size: size, Returned: math.MaxInt}
		var lat []float64
		for range max(3, r.cfg.Reps/6) {
			var body []byte
			d, err := r.timed(r.cfg.HTTPGap, func() (err error) {
				body, err = r.deps.Get(r.ctx, url)
				return err
			})
			if err != nil {
				res.Err = errText(err)
				break
			}
			lat = append(lat, ms(d))
			res.Returned = min(res.Returned, len(ParseTencentBatch(string(body))))
			res.Bytes = len(body)
		}
		if res.Returned == math.MaxInt {
			res.Returned = 0
		}
		res.Latency = Summarize(lat)
		r.rep.HTTPBatch = append(r.rep.HTTPBatch, res)
		r.logf("腾讯批量 %d 只：返回 %d 中位数 %.0fms P95 %.0fms %s", size, res.Returned, res.Latency.P50, res.Latency.P95, res.Err)
		if res.Err != "" {
			break
		}
	}
}

// snapKey 用快照时间与成交量区分不同快照。
type snapKey struct {
	stamp string
	vol   float64
}

type freshTrack struct {
	last      map[string]snapKey
	lastSeen  map[string]time.Time
	lastStamp map[string]time.Time
	res       FreshResult
	lat       []float64
	gaps      []float64
	ages      []float64
	steps     []float64
	lags      []float64
	firstVol  map[string]map[float64]time.Time // 标的 → 累计成交量 → 首见时间
	stampVol  map[string]map[float64]time.Time // 标的 → 累计成交量 → 快照时间（仅腾讯）
}

func newTrack(source string) *freshTrack {
	return &freshTrack{last: map[string]snapKey{}, lastSeen: map[string]time.Time{}, lastStamp: map[string]time.Time{},
		firstVol: map[string]map[float64]time.Time{}, stampVol: map[string]map[float64]time.Time{},
		res: FreshResult{Source: source, PerCode: map[string]int{}}}
}

// observe 记录一次观测：只在快照变化时计入变化间隔、首见延迟与快照时间步长。
func (t *freshTrack) observe(code string, key snapKey, stamp time.Time, stampOK bool, now time.Time) {
	if !stampOK && key.stamp != "" {
		t.res.NoStampHit++
	}
	if prev, ok := t.last[code]; ok && prev == key {
		return
	}
	_, seenBefore := t.last[code]
	t.last[code] = key
	t.res.PerCode[code]++
	if seenBefore {
		if t.firstVol[code] == nil {
			t.firstVol[code], t.stampVol[code] = map[float64]time.Time{}, map[float64]time.Time{}
		}
		if _, ok := t.firstVol[code][key.vol]; !ok {
			t.firstVol[code][key.vol] = now
			if stampOK {
				t.stampVol[code][key.vol] = stamp
			}
		}
	}
	if seenBefore {
		t.gaps = append(t.gaps, ms(now.Sub(t.lastSeen[code])))
		if stampOK && !t.lastStamp[code].IsZero() {
			t.steps = append(t.steps, ms(stamp.Sub(t.lastStamp[code])))
		}
		// 第一次看到的快照可能早已生成（轮询开始前），不计首见延迟
		if stampOK {
			t.ages = append(t.ages, ms(now.Sub(stamp)))
		}
	}
	t.lastSeen[code] = now
	if stampOK {
		t.lastStamp[code] = stamp
	}
}

func (t *freshTrack) done() FreshResult {
	t.res.Latency = Summarize(t.lat)
	t.res.ChangeGap = Summarize(t.gaps)
	t.res.FirstAge = Summarize(t.ages)
	t.res.StampStep = Summarize(t.steps)
	t.res.ServerLag = Summarize(t.lags)
	return t.res
}

// freshness 同时用通达信（独立连接）与腾讯按固定间隔轮询同一批标的，看快照多久变一次、多旧。
func (r *runner) freshness() {
	set := r.cfg.Fresh
	var wg sync.WaitGroup
	var tdx, tc *freshTrack
	if r.rep.quoterHost != "" {
		q, _, err := r.deps.DialTDX(r.rep.quoterHost)
		if err != nil {
			r.fail("新鲜度（通达信连接）", err)
		} else {
			tdx = newTrack("tdx")
			wg.Go(func() {
				defer q.Close()
				markets := make([]uint8, len(set))
				codes := make([]string, len(set))
				for i, s := range set {
					markets[i], codes[i] = s.Market, s.Code
				}
				r.poll(tdx, func() error {
					got, err := q.Quotes(markets, codes)
					now := r.deps.Now()
					for _, it := range got {
						code := Sec{it.Market, it.Code}.TencentKey()
						if st, ok := TDXServerTime(it.ServerTime, now); ok {
							tdx.lags = append(tdx.lags, ms(now.Sub(st)))
						}
						// ServerTime 不是墙钟时间（实测落后本机十几分钟且步长与真实间隔不符），只用成交量区分快照
						tdx.observe(code, snapKey{"", float64(it.Vol)}, time.Time{}, false, now)
						if len(tdx.res.Samples) < 12 && code == r.cfg.Focus.TencentKey() {
							tdx.res.Samples = append(tdx.res.Samples, map[string]any{"recv": now.In(Shanghai).Format("15:04:05.000"),
								"serverTime": it.ServerTime, "price": it.Price, "vol": it.Vol, "curVol": it.CurVol, "bid1": it.Bid1, "ask1": it.Ask1})
						}
					}
					return err
				})
			})
		}
	}
	if r.deps.Get != nil && !r.cfg.Skip["tencent"] {
		tc = newTrack("tencent")
		keys := make([]string, len(set))
		for i, s := range set {
			keys[i] = s.TencentKey()
		}
		url := "https://qt.gtimg.cn/q=" + strings.Join(keys, ",")
		focus := r.cfg.Focus.TencentKey()
		wg.Go(func() {
			r.poll(tc, func() error {
				body, err := r.deps.Get(r.ctx, url)
				now := r.deps.Now()
				for _, row := range ParseTencentBatch(string(body)) {
					st, ok := TencentStampTime(row.Stamp)
					tc.observe(row.Key, snapKey{row.Stamp, row.Vol}, st, ok, now)
					if len(tc.res.Samples) < 12 && row.Key == focus {
						tc.res.Samples = append(tc.res.Samples, map[string]any{"recv": now.In(Shanghai).Format("15:04:05.000"),
							"stamp": row.Stamp, "price": row.Price, "vol": row.Vol})
					}
				}
				return err
			})
		})
	}
	wg.Wait()
	if tdx != nil && tc != nil {
		r.rep.Cross = crossSource(tdx, tc)
	}
	for _, t := range []*freshTrack{tdx, tc} {
		if t != nil {
			res := t.done()
			r.rep.Freshness = append(r.rep.Freshness, res)
			r.logf("新鲜度 %s：轮询 %d 次 变化间隔中位数 %.0fms 首见延迟中位数 %.0fms P95 %.0fms", res.Source, res.Polls, res.ChangeGap.P50, res.FirstAge.P50, res.FirstAge.P95)
		}
	}
}

// poll 按 Interval 定时（不累积漂移）调用 fn，共 Rounds 次。
func (r *runner) poll(t *freshTrack, fn func() error) {
	start := r.deps.Now()
	for i := range r.cfg.Rounds {
		if r.ctx.Err() != nil {
			return
		}
		if wait := start.Add(time.Duration(i) * r.cfg.Interval).Sub(r.deps.Now()); wait > 0 {
			r.deps.Sleep(r.ctx, wait)
		}
		t0 := r.deps.Now()
		err := fn()
		t.res.Polls++
		if err != nil {
			t.res.Errs++
			continue
		}
		t.lat = append(t.lat, ms(r.deps.Now().Sub(t0)))
	}
}

// minute 实测当日分时：耗时、点数与已开始的交易分钟数对照、末尾几个点。
func (r *runner) minute() {
	res := &MinuteResult{}
	r.rep.Minute = res
	f := r.cfg.Focus
	var lat []float64
	var last []proto.MinuteTimeData
	for range r.cfg.Reps {
		var got []proto.MinuteTimeData
		d, err := r.timed(r.cfg.TDXGap, func() (err error) {
			got, err = r.q.Minute(f.Market, f.Code)
			return err
		})
		if err != nil {
			res.Err = r.fail("分时", err)
			r.reconnect()
			break
		}
		lat = append(lat, ms(d))
		last = got
	}
	res.Latency = Summarize(lat)
	res.Points = len(last)
	res.ExpectedPoints = TradingMinutesElapsed(r.deps.Now())
	for i := max(0, len(last)-3); i < len(last); i++ {
		res.LastPoints = append(res.LastPoints, map[string]any{"index": i, "price": last[i].Price, "avg": last[i].Avg, "vol": last[i].Vol})
	}
	if r.q != nil {
		if q, err := r.q.Quotes([]uint8{f.Market}, []string{f.Code}); err == nil && len(q) > 0 {
			res.QuotePrice = q[0].Price
		}
	}
	r.logf("分时：%d 点（应有 %d） 中位数 %.0fms P95 %.0fms", res.Points, res.ExpectedPoints, res.Latency.P50, res.Latency.P95)
}

func toTicks(in []proto.TransactionData) []Tick {
	out := make([]Tick, len(in))
	for i, x := range in {
		out[i] = Tick{Time: x.Time, Price: x.Price, Vol: x.Vol, Num: x.Num, Action: x.Action}
	}
	return out
}

// ticks 实测逐笔：单次上限、偏移语义（start=0 是最新一页还是最早一页）、按间隔增量轮询的新增条数与耗时。
func (r *runner) ticks() {
	res := &TickResult{}
	r.rep.Ticks = res
	f := r.cfg.Focus
	get := func(start, count uint16) ([]proto.TransactionData, time.Duration, error) {
		var got []proto.TransactionData
		d, err := r.timed(r.cfg.TDXGap, func() (err error) {
			got, err = r.q.Ticks(f.Market, f.Code, start, count)
			return err
		})
		return got, d, err
	}
	for _, n := range []uint16{100, 500, 1000, 2000, 5000} {
		got, d, err := get(0, n)
		row := map[string]any{"request": n, "returned": len(got), "ms": ms(d)}
		if err != nil {
			row["err"] = errText(err)
			res.MaxCount = append(res.MaxCount, row)
			if !r.reconnect() {
				res.Err = errText(err)
				return
			}
			break
		}
		res.MaxCount = append(res.MaxCount, row)
		if len(got) < int(n) {
			break
		}
	}
	p0, _, err0 := get(0, 20)
	p1, _, err1 := get(20, 20)
	if err0 == nil && err1 == nil && len(p0) > 0 && len(p1) > 0 {
		res.OffsetCheck = map[string]any{
			"start0":       []string{p0[0].Time, p0[len(p0)-1].Time},
			"start20":      []string{p1[0].Time, p1[len(p1)-1].Time},
			"start0Order":  Order(tickTimes(p0)),
			"start0Newest": p0[len(p0)-1].Time >= p1[len(p1)-1].Time,
		}
		res.Sample = toTicks(p0[max(0, len(p0)-8):])
	} else if err0 != nil || err1 != nil {
		res.Err = r.fail("逐笔偏移", fmt.Errorf("%v %v", err0, err1))
		r.reconnect()
	}
	var lat []float64
	var prev []Tick
	start := r.deps.Now()
	for i := range r.cfg.TickPolls {
		if wait := start.Add(time.Duration(i) * r.cfg.TickEvery).Sub(r.deps.Now()); wait > 0 {
			r.deps.Sleep(r.ctx, wait)
		}
		if r.ctx.Err() != nil || r.q == nil {
			break
		}
		got, d, err := get(0, 100)
		if err != nil {
			r.fail("逐笔增量", err)
			r.reconnect()
			continue
		}
		lat = append(lat, ms(d))
		cur := toTicks(got)
		row := map[string]any{"at": r.deps.Now().In(Shanghai).Format("15:04:05"), "returned": len(cur), "new": NewTicks(prev, cur)}
		if len(cur) > 0 {
			row["last"] = cur[len(cur)-1]
		}
		res.Increments = append(res.Increments, row)
		prev = cur
	}
	for len(lat) < r.cfg.Reps && r.ctx.Err() == nil && r.q != nil {
		_, d, err := get(0, 100)
		if err != nil {
			break
		}
		lat = append(lat, ms(d))
	}
	res.Latency = Summarize(lat)
	r.logf("逐笔：中位数 %.0fms P95 %.0fms 偏移 %v", res.Latency.P50, res.Latency.P95, res.OffsetCheck)
}

func tickTimes(in []proto.TransactionData) []string {
	out := make([]string, len(in))
	for i, x := range in {
		out[i] = x.Time
	}
	return out
}

// mac 实测 MAC 异动监控（各市场编号的返回顺序、是否带名称、类型分布与耗时）与行业板块行情。
func (r *runner) mac() {
	if r.deps.DialMAC == nil {
		return
	}
	m, host, conn, err := r.deps.DialMAC()
	mon := &MonitorRes{Host: host, ConnMs: ms(conn), ByType: map[string]any{}, TypeHist: map[string]int{}}
	r.rep.Monitor = mon
	if err != nil {
		mon.Err = r.fail("MAC 连接", err)
		return
	}
	defer m.Close()
	var lat []float64
	for _, market := range []uint8{0, 1, 2} {
		var got []proto.MACMarketMonitorItem
		d, err := r.timed(r.cfg.TDXGap, func() (err error) {
			got, err = m.Monitor(market, 0, 100)
			return err
		})
		row := map[string]any{"market": market, "ms": ms(d), "returned": len(got)}
		if err != nil {
			row["err"] = errText(err)
			mon.Markets = append(mon.Markets, row)
			continue
		}
		lat = append(lat, ms(d))
		times := make([]string, len(got))
		idx := make([]string, len(got))
		named := 0
		mkts := map[uint16]int{}
		for i, it := range got {
			times[i] = it.Time
			idx[i] = fmt.Sprintf("%06d", it.Index)
			if strings.TrimSpace(it.Name) != "" {
				named++
			}
			mkts[it.Market]++
			t := fmt.Sprintf("%d", it.UnusualType)
			mon.TypeHist[t]++
			if _, ok := mon.ByType[t]; !ok {
				mon.ByType[t] = map[string]any{"market": it.Market, "code": it.Code, "name": it.Name, "time": it.Time,
					"desc": it.Desc, "value": it.Value, "v1": it.V1, "v2": it.V2, "v3": it.V3, "v4": it.V4, "index": it.Index}
			}
		}
		row["timeOrder"] = Order(times)
		row["indexOrder"] = Order(idx)
		row["named"] = named
		row["itemMarkets"] = mkts
		if len(got) > 0 {
			row["first"] = map[string]any{"time": got[0].Time, "index": got[0].Index, "code": got[0].Code}
			row["last"] = map[string]any{"time": got[len(got)-1].Time, "index": got[len(got)-1].Index, "code": got[len(got)-1].Code}
		}
		mon.Markets = append(mon.Markets, row)
		r.logf("MAC 异动 市场 %d：%d 条 时间顺序 %s 带名称 %d", market, len(got), row["timeOrder"], named)
	}
	// 翻页：start=100 那一页与第一页的时间关系，判断偏移从最早还是最新数起
	if p2, err := m.Monitor(0, 100, 100); err == nil && len(p2) > 0 {
		mon.Paging = map[string]any{"start100First": p2[0].Time, "start100Last": p2[len(p2)-1].Time, "returned": len(p2)}
	}
	for len(lat) < r.cfg.Reps/2 && r.ctx.Err() == nil {
		d, err := r.timed(r.cfg.TDXGap, func() error {
			_, err := m.Monitor(0, 0, 100)
			return err
		})
		if err != nil {
			break
		}
		lat = append(lat, ms(d))
	}
	mon.Latency = Summarize(lat)

	b := &BoardResult{}
	r.rep.Boards = b
	var blat []float64
	var boards []proto.MACBoardListItem
	for range 5 {
		var got []proto.MACBoardListItem
		d, err := r.timed(r.cfg.TDXGap, func() (err error) {
			got, err = m.Boards(0, 200)
			return err
		})
		if err != nil {
			b.Err = r.fail("MAC 行业板块", err)
			return
		}
		blat = append(blat, ms(d))
		boards = got
	}
	b.ListLatency = Summarize(blat)
	b.Boards = len(boards)
	for i, it := range boards {
		if i >= 3 {
			break
		}
		b.Sample = append(b.Sample, map[string]any{"code": it.Code, "name": it.Name, "price": it.Price, "preClose": it.PreClose,
			"riseSpeed": it.RiseSpeed, "leader": it.SymbolCode, "leaderName": it.SymbolName, "leaderPrice": it.SymbolPrice, "leaderPreClose": it.SymbolPreClose})
	}
	if len(boards) == 0 {
		return
	}
	var mlat []float64
	for range 5 {
		var got []proto.MACBoardMemberQuoteItem
		var total uint32
		d, err := r.timed(r.cfg.TDXGap, func() (err error) {
			got, total, err = m.Members(boards[0].Code, 0, 80)
			return err
		})
		if err != nil {
			r.fail("MAC 板块成分报价", err)
			break
		}
		mlat = append(mlat, ms(d))
		b.MembersTotal, b.MembersGot = total, len(got)
		if b.MemberSample == nil {
			for i, it := range got {
				if i >= 3 {
					break
				}
				b.MemberSample = append(b.MemberSample, map[string]any{"code": it.Symbol, "name": it.Name, "close": it.Close,
					"preClose": it.PreClose, "amount": it.Amount, "vol": it.Vol})
			}
		}
	}
	b.MembersLatency = Summarize(mlat)
	r.logf("MAC 行业板块：%d 个 中位数 %.0fms；成分报价 %d/%d 中位数 %.0fms", b.Boards, b.ListLatency.P50, b.MembersGot, b.MembersTotal, b.MembersLatency.P50)
}

// crossSource 按（标的、累计成交量）对齐两个源各自第一次看到的同一笔快照。
// 两个源的成交量单位须一致（个股都是手；科创板腾讯为股、通达信为手，对不上的样本计入未匹配）。
func crossSource(tdx, tc *freshTrack) *CrossResult {
	res := &CrossResult{}
	var lead, tdxAge, tcAge []float64
	for code, vols := range tdx.firstVol {
		for vol, seen := range vols {
			tcSeen, ok := tc.firstVol[code][vol]
			if !ok {
				res.UnmatchedTDX++
				continue
			}
			res.Matched++
			lead = append(lead, ms(seen.Sub(tcSeen)))
			if st, ok := tc.stampVol[code][vol]; ok {
				tdxAge = append(tdxAge, ms(seen.Sub(st)))
				tcAge = append(tcAge, ms(tcSeen.Sub(st)))
			}
		}
	}
	for code, vols := range tc.firstVol {
		for vol := range vols {
			if _, ok := tdx.firstVol[code][vol]; !ok {
				res.UnmatchedTencent++
			}
		}
	}
	res.TDXLeadMs, res.TDXAgeMs, res.TencentAgeMs = Summarize(lead), Summarize(tdxAge), Summarize(tcAge)
	return res
}
