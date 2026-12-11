package quote

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"
)

// Config 是行情引擎的频率与上限。所有频率可配置并有上下限（上游限速与封禁风险，见方案 V9b 风险）。
type Config struct {
	FocusEvery     time.Duration // 焦点个股快照，默认 1.5 秒（1–10 秒）
	ListEvery      time.Duration // 自选与指数批量快照，默认 3 秒（2–30 秒）
	SlowEvery      time.Duration // 主备都失败后的重试间隔，默认 10 秒
	TickEvery      time.Duration // 焦点个股逐笔增量，默认 3 秒（2–30 秒）
	CalibrateEvery time.Duration // 分时校准，默认 60 秒（30–300 秒）
	MaxFocus       int           // 同时服务的焦点证券上限，默认 4（1–8）
	MaxList        int           // 列表快照证券上限，默认 240（每 80 只一批）
	KeepAlive      time.Duration // 行情没变时最长多久补推一次（只更新收到时间），默认 10 秒
}

// DefaultConfig 是 V9a 实测给出的默认频率。
func DefaultConfig() Config {
	return Config{FocusEvery: 1500 * time.Millisecond, ListEvery: 3 * time.Second, SlowEvery: 10 * time.Second,
		TickEvery: 3 * time.Second, CalibrateEvery: time.Minute, MaxFocus: 4, MaxList: 240, KeepAlive: 10 * time.Second}
}

func clampDur(v, def, lo, hi time.Duration) time.Duration {
	if v <= 0 {
		return def
	}
	return min(max(v, lo), hi)
}

// Normalized 把零值换成默认值，并把越界值夹到上下限。
func (c Config) Normalized() Config {
	d := DefaultConfig()
	c.FocusEvery = clampDur(c.FocusEvery, d.FocusEvery, time.Second, 10*time.Second)
	c.ListEvery = clampDur(c.ListEvery, d.ListEvery, 2*time.Second, 30*time.Second)
	c.SlowEvery = clampDur(c.SlowEvery, d.SlowEvery, 5*time.Second, time.Minute)
	c.TickEvery = clampDur(c.TickEvery, d.TickEvery, 2*time.Second, 30*time.Second)
	c.CalibrateEvery = clampDur(c.CalibrateEvery, d.CalibrateEvery, 30*time.Second, 5*time.Minute)
	c.KeepAlive = clampDur(c.KeepAlive, d.KeepAlive, 3*time.Second, time.Minute)
	if c.MaxFocus <= 0 {
		c.MaxFocus = d.MaxFocus
	}
	c.MaxFocus = min(c.MaxFocus, 8)
	if c.MaxList <= 0 {
		c.MaxList = d.MaxList
	}
	c.MaxList = min(c.MaxList, 400)
	return c
}

// firstFrameRetry：非交易时段首帧失败按 1、3、10 秒退避重试，之后每 10 秒一次（方案 2.5）。
var firstFrameRetry = []time.Duration{time.Second, 3 * time.Second, 10 * time.Second}

// Publisher 把一条事件推给某个主题的订阅者（由 job.LiveQuoteHub 提供）。
type Publisher func(topic, event string, data any)

// NameResolver 批量查证券名称（个股与基金；指数用内置名称）。
type NameResolver func(ctx context.Context, keys []Key) map[Key]string

// Options 是引擎的依赖。
type Options struct {
	Config  Config
	Sources []Source     // 按偏好排序：默认通达信、腾讯
	Detail  DetailSource // 分时、逐笔、分钟 K；为空时不做校准与逐笔
	Names   NameResolver
	// Trading 判断此刻是否交易时段（可注入节假日判断）；为空用 InSession。
	Trading func(time.Time) bool
	Now     func() time.Time
}

type retryState struct {
	attempt int
	next    time.Time
}

// Engine 是行情引擎。
type Engine struct {
	cfg     Config
	sel     *selector
	sources []Source
	detail  DetailSource
	names   NameResolver
	trading func(time.Time) bool
	now     func() time.Time

	mu        sync.Mutex
	publish   Publisher
	want      map[Key]bool // 需要快照的证券
	focus     []Key        // 焦点证券（按开始时间排序）
	focusAt   map[Key]time.Time
	last      map[Key]Quote
	lastPub   map[Key]time.Time
	seq       uint64
	firstOK   map[Key]bool // 非交易时段已取到首帧
	retry     map[Key]*retryState
	series    map[Key]*series
	detailTry map[Key]*retryState
	nameCache map[Key]string
	nameMiss  map[Key]time.Time // 查不到名称的时间：1 分钟后再查（名称表由后台补名，稍后才有）
	resolving bool
	feeds     map[Lane]string
	stats     statsRing
	pushLat   latencyRing

	wake   [3]chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New 创建引擎；需调用 Start 才开始轮询。
func New(opt Options) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		cfg: opt.Config.Normalized(), sel: newSelector(opt.Sources), sources: opt.Sources, detail: opt.Detail, names: opt.Names,
		trading: opt.Trading, now: opt.Now,
		want: map[Key]bool{}, focusAt: map[Key]time.Time{}, last: map[Key]Quote{}, lastPub: map[Key]time.Time{},
		firstOK: map[Key]bool{}, retry: map[Key]*retryState{}, series: map[Key]*series{}, detailTry: map[Key]*retryState{},
		nameCache: map[Key]string{}, nameMiss: map[Key]time.Time{}, feeds: map[Lane]string{},
		wake: [3]chan struct{}{make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)},
		ctx:  ctx, cancel: cancel,
	}
	if e.trading == nil {
		e.trading = InSession
	}
	if e.now == nil {
		e.now = time.Now
	}
	return e
}

// SetPublisher 设置推送出口。
func (e *Engine) SetPublisher(p Publisher) {
	e.mu.Lock()
	e.publish = p
	e.mu.Unlock()
}

// Config 返回生效的配置。
func (e *Engine) Config() Config { return e.cfg }

// Start 启动三条轮询：焦点快照、列表快照、焦点明细（分时校准与逐笔）。
func (e *Engine) Start() {
	e.wg.Go(func() { e.loop(0, e.stepFocus) })
	e.wg.Go(func() { e.loop(1, e.stepList) })
	if e.detail != nil {
		e.wg.Go(func() { e.loop(2, e.stepDetail) })
	}
}

// Close 停止轮询并断开上游连接。
func (e *Engine) Close() {
	e.cancel()
	e.wg.Wait()
	for _, s := range e.sources {
		s.Close()
	}
}

func (e *Engine) loop(wake int, step func(context.Context) time.Duration) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-timer.C:
		case <-e.wake[wake]:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		d := step(e.ctx)
		timer.Reset(d)
	}
}

func (e *Engine) poke() {
	for _, ch := range e.wake {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// SetInterest 设置需要快照的证券与焦点证券（焦点自动包含在快照内）。由推送中心按订阅主题计算后调用；
// 不阻塞、不回调推送中心。
func (e *Engine) SetInterest(quotes, focus []Key) {
	e.mu.Lock()
	now := e.now()
	want := make(map[Key]bool, len(quotes)+len(focus))
	for _, k := range quotes {
		want[k] = true
	}
	added := false
	focusSet := map[Key]bool{}
	for _, k := range focus {
		want[k] = true
		focusSet[k] = true
		if _, ok := e.focusAt[k]; !ok {
			e.focusAt[k] = now
			added = true
		}
	}
	for k := range e.focusAt {
		if !focusSet[k] {
			delete(e.focusAt, k)
			delete(e.series, k)
			delete(e.detailTry, k)
		}
	}
	for k := range want {
		if !e.want[k] {
			added = true
		}
	}
	for k := range e.want {
		if !want[k] {
			delete(e.last, k)
			delete(e.lastPub, k)
			delete(e.firstOK, k)
			delete(e.retry, k)
		}
	}
	e.want = want
	e.focus = e.focus[:0]
	for k := range e.focusAt {
		e.focus = append(e.focus, k)
	}
	sort.Slice(e.focus, func(i, j int) bool {
		a, b := e.focusAt[e.focus[i]], e.focusAt[e.focus[j]]
		if !a.Equal(b) {
			return a.Before(b)
		}
		return e.focus[i].String() < e.focus[j].String()
	})
	if len(e.focus) > e.cfg.MaxFocus {
		e.focus = e.focus[:e.cfg.MaxFocus]
	}
	for _, k := range e.focus {
		if e.series[k] == nil {
			e.series[k] = newSeries(k, tradingDate(now))
		}
	}
	needNames, resolver := e.missingNamesLocked(), e.names
	e.mu.Unlock()
	if len(needNames) > 0 {
		e.resolveNames(resolver, needNames)
	}
	if added {
		e.poke()
	}
}

func (e *Engine) missingNamesLocked() []Key {
	var out []Key
	for k := range e.want {
		if name, ok := e.nameCache[k]; ok && (name != "" || e.now().Sub(e.nameMiss[k]) < nameRetry) {
			continue
		}
		if k.Kind == KindIndex {
			e.nameCache[k] = indexNames[k.Code]
			continue
		}
		out = append(out, k)
	}
	if e.resolving {
		return nil // 查询结束后会再检查一次缺名称的证券
	}
	if len(out) > 0 && e.names != nil {
		e.resolving = true
		return out
	}
	return nil
}

func (e *Engine) resolveNames(resolve NameResolver, keys []Key) {
	e.wg.Go(func() {
		ctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
		names := resolve(ctx, keys)
		cancel()
		e.mu.Lock()
		for _, k := range keys {
			e.nameCache[k] = names[k] // 查不到也先缓存空串，1 分钟后再查
			if names[k] == "" {
				e.nameMiss[k] = e.now()
			} else {
				delete(e.nameMiss, k)
			}
		}
		e.resolving = false
		more, resolver := e.missingNamesLocked(), e.names
		e.mu.Unlock()
		if len(more) > 0 && e.ctx.Err() == nil {
			e.resolveNames(resolver, more) // 查询期间又订阅了新的证券
		}
	})
}

// nameRetry 是查不到名称时的重查间隔。
const nameRetry = time.Minute

// indexNames 是首页与看盘常用指数的名称。
var indexNames = map[string]string{
	"sh000001": "上证指数", "sz399001": "深证成指", "sz399006": "创业板指", "sh000300": "沪深300", "sh000016": "上证50",
	"sh000905": "中证500", "sh000852": "中证1000", "sh000688": "科创50", "bj899050": "北证50", "sz399005": "中小100",
}

// focusKeys 返回此刻的焦点证券（≤MaxFocus）与列表证券。
func (e *Engine) snapshotInterest() (focus, list []Key) {
	e.mu.Lock()
	defer e.mu.Unlock()
	focus = slices.Clone(e.focus)
	inFocus := map[Key]bool{}
	for _, k := range focus {
		inFocus[k] = true
	}
	for k := range e.want {
		if !inFocus[k] {
			list = append(list, k)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].String() < list[j].String() })
	if len(list) > e.cfg.MaxList {
		list = list[:e.cfg.MaxList]
	}
	return focus, list
}

func (e *Engine) stepFocus(ctx context.Context) time.Duration {
	focus, _ := e.snapshotInterest()
	return e.pollKeys(ctx, LaneFocus, focus, e.cfg.FocusEvery)
}

func (e *Engine) stepList(ctx context.Context) time.Duration {
	e.mu.Lock()
	need, resolver := e.missingNamesLocked(), e.names
	e.mu.Unlock()
	if len(need) > 0 {
		e.resolveNames(resolver, need)
	}
	_, list := e.snapshotInterest()
	return e.pollKeys(ctx, LaneList, list, e.cfg.ListEvery)
}

// idleWait 是没有订阅时的空转间隔（有新订阅会立即唤醒）。
const idleWait = 5 * time.Second

// pollKeys 取一轮快照并返回下次等待时间：主源正常按 every；用备源时 3 秒；主备都失败 10 秒。
// 非交易时段只为还没有首帧的证券取一次，失败按 1/3/10 秒退避。
func (e *Engine) pollKeys(ctx context.Context, lane Lane, keys []Key, every time.Duration) time.Duration {
	if len(keys) == 0 {
		return idleWait
	}
	now := e.now()
	trading := e.trading(now)
	if !trading {
		keys = e.dueFirstFrames(keys, now)
		if len(keys) == 0 {
			return e.nextRetryWait(now)
		}
	}
	var race <-chan map[Key]Quote
	if trading && lane == LaneFocus {
		race = e.startRace(ctx, keys)
	}
	quotes, feed := e.fetch(ctx, lane, keys, !trading)
	if ctx.Err() != nil {
		return every
	}
	e.ingest(lane, keys, quotes, feed, trading, true)
	if race != nil {
		e.ingestAhead(lane, keys, <-race, feed)
	}
	if !trading {
		return e.nextRetryWait(e.now())
	}
	switch feed {
	case "live":
		return every
	case "backup":
		return max(every, e.cfg.ListEvery)
	}
	return e.cfg.SlowEvery
}

func (e *Engine) dueFirstFrames(keys []Key, now time.Time) []Key {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Key
	for _, k := range keys {
		if e.firstOK[k] {
			continue
		}
		if r := e.retry[k]; r != nil && now.Before(r.next) {
			continue
		}
		out = append(out, k)
	}
	return out
}

func (e *Engine) nextRetryWait(now time.Time) time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	wait := time.Duration(-1)
	for k := range e.want {
		if e.firstOK[k] {
			continue
		}
		r := e.retry[k]
		if r == nil {
			return 50 * time.Millisecond
		}
		if d := max(0, r.next.Sub(now)); wait < 0 || d < wait {
			wait = d
		}
	}
	if wait < 0 {
		return idleWait // 都已取到首帧：空转等新订阅
	}
	return max(wait, 50*time.Millisecond)
}

// fetch 按选源顺序取快照：前一个源缺的代码交给下一个源补。preferStamped 时带交易所时间的源（腾讯）排前，
// 非交易时段的首帧需要真实快照时间（“已收盘 15:00:03”）。
func (e *Engine) fetch(ctx context.Context, lane Lane, keys []Key, preferStamped bool) (map[Key]Quote, string) {
	order := e.sel.order(e.now())
	if preferStamped {
		sort.SliceStable(order, func(i, j int) bool { return order[i].Stamped() && !order[j].Stamped() })
	}
	result := make(map[Key]Quote, len(keys))
	remaining := keys
	usedBackup := false
	for _, src := range order {
		if len(remaining) == 0 {
			break
		}
		for start := 0; start < len(remaining); start += src.MaxBatch() {
			chunk := remaining[start:min(start+src.MaxBatch(), len(remaining))]
			reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			started := time.Now()
			got, err := src.Quotes(reqCtx, lane, chunk)
			latency := time.Since(started)
			cancel()
			if ctx.Err() != nil {
				return result, "slow"
			}
			if err == nil && len(got) < (len(chunk)+1)/2 {
				err = errPartial // 返回不到一半：多半是截断或连接异常，记为失败（缺的交给下一个源）
			}
			e.sel.record(src.Name(), e.now(), latency, err)
			for k, q := range got {
				if _, dup := result[k]; !dup {
					result[k] = q
					if src.Name() != e.sel.preferred() {
						usedBackup = true
					}
				}
			}
		}
		next := remaining[:0:0]
		for _, k := range remaining {
			if _, ok := result[k]; !ok {
				next = append(next, k)
			}
		}
		remaining = next
	}
	feed := "live"
	switch {
	case len(result) == 0:
		feed = "slow"
	case usedBackup && !preferStamped:
		feed = "backup"
	}
	return result, feed
}

// ingest 记录、去重并推送一轮快照，同时驱动焦点证券的分时与 K 线合成。
func (e *Engine) ingest(lane Lane, keys []Key, quotes map[Key]Quote, feed string, trading, record bool) {
	now := e.now()
	recv := now.UnixMilli()
	if record {
		var err error
		if len(quotes) == 0 {
			err = errEmpty
		}
		e.stats.record(now, err, e.sourceLabel(quotes))
	}

	type pending struct {
		topic, event string
		data         any
	}
	var out []pending
	e.mu.Lock()
	publish := e.publish
	e.feeds[lane] = feed
	for _, k := range keys {
		q, ok := quotes[k]
		if !trading {
			if ok {
				e.firstOK[k] = true
				delete(e.retry, k)
			} else if e.want[k] {
				r := e.retry[k]
				if r == nil {
					r = &retryState{}
					e.retry[k] = r
				}
				r.next = now.Add(firstFrameRetry[min(r.attempt, len(firstFrameRetry)-1)])
				r.attempt++
			}
		}
		if !ok || !e.want[k] {
			continue
		}
		q.Kind, q.Code = k.Kind, k.Code
		if name := e.nameCache[k]; name != "" {
			q.Name = name
		}
		q.Trading = trading
		q.RecvAt = recv
		q.Feed = feed
		if !trading {
			q.Feed = "closed"
		}
		prev, had := e.last[k]
		if had && sameContent(prev, q) && now.Sub(e.lastPub[k]) < e.cfg.KeepAlive {
			continue
		}
		e.seq++
		q.Seq = e.seq
		e.last[k] = q
		e.lastPub[k] = now
		out = append(out, pending{QuoteTopic(k), EventQuote, q})
		if had && sameContent(prev, q) {
			continue // 只是保活：不重复驱动合成
		}
		s := e.series[k]
		if s == nil || !trading {
			continue
		}
		// 合成统一用服务端收到的时间：通达信没有快照时间，两个源混用时也保证时间单调，不把新快照归到上一分钟。
		at := now
		if d := tradingDate(at); d != s.date {
			s = newSeries(k, d)
			e.series[k] = s
		}
		res := s.apply(q, at)
		if len(res.points) > 0 {
			out = append(out, pending{MinuteTopic(k), EventMinute, s.minuteEvent(false, res.points)})
		}
		for _, ev := range res.bars {
			out = append(out, pending{BarTopic(k, ev.Period), EventBar, ev})
		}
	}
	e.mu.Unlock()
	if publish == nil {
		return
	}
	for _, p := range out {
		publish(p.topic, p.event, p.data)
	}
}

func (e *Engine) sourceByName(name string) Source {
	for _, s := range e.sources {
		if s.Name() == name {
			return s
		}
	}
	return nil
}

func (e *Engine) sourceLabel(quotes map[Key]Quote) string {
	for _, q := range quotes {
		if s := e.sourceByName(q.Source); s != nil {
			return s.Label()
		}
	}
	return ""
}

// Latest 返回某只证券最近一笔快照（REST 兜底优先用它，避免再打上游）。
func (e *Engine) Latest(k Key) (Quote, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	q, ok := e.last[k]
	return q, ok
}

// SetNames 设置名称查询（由 Web 服务装配时注入：查证券名称表并后台补名）。
func (e *Engine) SetNames(names NameResolver) {
	e.mu.Lock()
	e.names = names
	e.mu.Unlock()
}

// startRace 给焦点个股同时问一次备源（与主源并发），返回结果通道；不适用时返回 nil。
// V9b 实测：通达信中位数更早，但约三分之一的快照腾讯先到、最多早近 2 秒；焦点个股只有几只，多一次腾讯请求约 60 毫秒。
// 只比较个股与场内基金：指数在两个源的成交量口径不同。
func (e *Engine) startRace(ctx context.Context, keys []Key) <-chan map[Key]Quote {
	order := e.sel.order(e.now())
	if len(order) < 2 || order[0].Name() != e.sel.preferred() || !e.sel.usable(order[1].Name(), e.now()) {
		return nil
	}
	backup := order[1]
	var race []Key
	for _, k := range keys {
		if k.Kind != KindIndex {
			race = append(race, k)
		}
	}
	if len(race) == 0 {
		return nil
	}
	race = race[:min(len(race), backup.MaxBatch())]
	ch := make(chan map[Key]Quote, 1)
	go func() {
		reqCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		started := time.Now()
		got, err := backup.Quotes(reqCtx, LaneFocus, race)
		cancel()
		e.sel.record(backup.Name(), e.now(), time.Since(started), err)
		ch <- got
	}()
	return ch
}

// ingestAhead 推送备源里比已推送快照更靠前的（累计成交量领先超过 1 手：两个源常差 1 手，取整口径不同）。
func (e *Engine) ingestAhead(lane Lane, keys []Key, got map[Key]Quote, feed string) {
	if len(got) == 0 || feed == "slow" {
		return
	}
	ahead := map[Key]Quote{}
	var aheadKeys []Key
	e.mu.Lock()
	for _, k := range keys {
		q, ok := got[k]
		if !ok {
			continue
		}
		if last, had := e.last[k]; !had || q.Volume > last.Volume+100 {
			ahead[k] = q
			aheadKeys = append(aheadKeys, k)
		}
	}
	e.mu.Unlock()
	if len(ahead) > 0 {
		e.ingest(lane, aheadKeys, ahead, feed, true, false)
	}
}
