package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"market-thermometer/internal/job"
	"market-thermometer/internal/quote"
	"market-thermometer/internal/store"
)

// P9-B1：SSE 连接与主题配额。前端 StreamHub 把全站订阅合并为单条连接，
// 固定全局主题（news / news:important / alerts / pm）不计入动态行情配额。
const (
	maxStreamsPerSession = 8  // 单会话并发 SSE 上限（容纳切页重建时旧连接尚未被服务端感知断开的短暂重叠）
	maxStreamsTotal      = 64 // 全局并发 SSE 上限，防止重连风暴拖垮鉴权与上游
	maxQuoteTopics       = 16 // A 股/场内基金行情主题上限（任意代码，每个都会触发上游轮询；旧逐只轮询链路）
	maxEngineQuoteKeys   = 80 // V9b 行情引擎：单连接快照证券上限（一次批量请求 80 只）
	maxEngineFocusKeys   = 4  // V9b 行情引擎：单连接焦点证券上限（bar / minute / tick 主题，1.5 秒快照 + 逐笔）
	maxDynamicTopics     = 64 // 行情 + 加密动态主题总上限（加密主题已受配置白名单约束）
	pmTickInterval       = 2500 * time.Millisecond
)

// streamLimiter 记录各会话与全局的并发 SSE 连接数；只做内存计数，不访问数据库。
type streamLimiter struct {
	mu           sync.Mutex
	perSession   map[string]int
	total        int
	sessionLimit int // 0 表示使用默认值（测试可覆盖）
	totalLimit   int
}

func (l *streamLimiter) acquire(key string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sessionLimit, totalLimit := l.sessionLimit, l.totalLimit
	if sessionLimit <= 0 {
		sessionLimit = maxStreamsPerSession
	}
	if totalLimit <= 0 {
		totalLimit = maxStreamsTotal
	}
	if l.perSession == nil {
		l.perSession = map[string]int{}
	}
	if l.total >= totalLimit || l.perSession[key] >= sessionLimit {
		return nil, false
	}
	l.total++
	l.perSession[key]++
	return sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.total--
		if l.perSession[key]--; l.perSession[key] <= 0 {
			delete(l.perSession, key)
		}
	}), true
}

func (l *streamLimiter) counts(key string) (session, total int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.perSession[key], l.total
}

// isFixedStreamTopic 判断全局固定主题（不计入动态行情配额，也不按标的白名单校验）。
func isFixedStreamTopic(topic string) bool {
	return topic == "news" || topic == "news:important" || topic == "alerts" || topic == "pm" || topic == "home" || topic == "myday"
}

// stream 提供认证后的 SSE 实时事件流。
//   - 无 topics：每 2.5s 推送任务状态与 PM 汇总（旧版兼容）；
//   - topics=pm（无 mux）：旧版 PM tick 流；
//   - 其他（含 mux=1 多路复用）：streamLive，可在单连接内混合 news/alerts/pm 与行情主题。
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	session, _ := r.Cookie(sessionCookie)
	slotKey := ""
	if session != nil {
		slotKey = session.Value
	}
	release, ok := s.streamSlots.acquire(slotKey)
	if !ok {
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusTooManyRequests, "实时推送连接数已达上限，请关闭多余标签页后重试")
		return
	}
	defer release()
	query := r.URL.Query()
	topics := query.Get("topics")
	mux := query.Get("mux") == "1"
	if topics != "" && (topics != "pm" || mux) {
		s.streamLive(w, r, topics, mux)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	controller := http.NewResponseController(w)
	send := func() bool {
		b, err := json.Marshal(normalizeListJSON(s.pmTickPayload(r.Context(), topics == "")))
		if err != nil {
			return false
		}
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: tick\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !send() {
		return
	}
	t := time.NewTicker(pmTickInterval)
	defer t.Stop()
	sessionCheck := time.NewTicker(s.sessionCheckInterval)
	defer sessionCheck.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sessionCheck.C:
			if !s.streamSessionValid(r.Context(), session) {
				return
			}
		case <-t.C:
			if !send() {
				return
			}
		}
	}
}

// pmTickPayload 构造 PM 汇总 tick（影子信号、盘口、同步状态、待批提案与正套利计数）。
func (s *Server) pmTickPayload(ctx context.Context, includeJob bool) map[string]any {
	payload := map[string]any{"at": s.now().UTC().Format(time.RFC3339)}
	if includeJob && s.runner != nil {
		payload["job"] = s.runner.Current()
	}
	if s.opt.PM.Configured() {
		payload["pmSync"] = s.opt.PM.Status()
	}
	if s.opt.PMShadow != nil {
		payload["pmShadow"] = s.opt.PMShadow.Status()
	}
	if s.opt.PMBook != nil {
		payload["pmBook"] = s.opt.PMBook.Status()
	}
	if s.opt.PMArb != nil {
		if snap, hist := s.opt.PMArb.Last(); snap != nil {
			payload["arbPositive"] = snap.PositiveCount
			payload["arbHistory"] = len(hist)
		}
	}
	if props, err := s.currentPMProposals(ctx, s.now()); err == nil {
		pending := 0
		for _, pr := range props {
			if pr.Status == "pending" {
				pending++
			}
		}
		payload["pendingProposals"] = pending
	}
	return payload
}

// streamEnvelope 是 mux=1 模式下的事件包装：携带来源主题，前端据此把同名事件
// （如多个交易所 / 别名主题共用的 crypto_tick）精确路由给对应订阅者。
type streamEnvelope struct {
	Topic string `json:"topic"`
	Data  any    `json:"data"`
}

type taggedLiveEvent struct {
	topic string
	event job.LiveEvent
}

// validStreamTopic 校验单个动态主题；固定主题由调用方先行放行。
func (s *Server) validStreamTopic(topic string, cryptoConfigured bool, symbols []string) (isQuote bool, ok bool) {
	parts := strings.Split(topic, ":")
	if s.quoteEngine != nil {
		// V9b：quote:{stock|fund|index}:{code}、bar:…:{period}、minute:…、tick:… 由行情引擎供数。
		if _, engine := quote.ParseTopic(topic); engine {
			return true, true
		}
		if len(parts) > 0 && (parts[0] == quote.TopicQuote || parts[0] == quote.TopicBar || parts[0] == quote.TopicMinute || parts[0] == quote.TopicTick) {
			return false, false
		}
	}
	if len(parts) == 2 && parts[0] == "crypto" {
		return false, cryptoConfigured && slices.Contains(symbols, parts[1])
	}
	// X3 新主题 crypto:VENUE:MARKET:SYM；旧 crypto:SYM 仍兼容（首选交易所现货）。
	if len(parts) == 4 && parts[0] == "crypto" && (parts[1] == "auto" || parts[1] == "okx" || parts[1] == "binance") {
		switch parts[2] {
		case "spot":
			return false, cryptoConfigured && slices.Contains(symbols, parts[3])
		case "perp":
			return false, slices.Contains(s.opt.Crypto.PerpSymbols(), parts[3]) || (cryptoConfigured && slices.Contains(symbols, parts[3]))
		}
		return false, false
	}
	// X4 强平主题 crypto:liq:VENUE:SYM（永续启用且品种已配置）。
	if len(parts) == 4 && parts[0] == "crypto" && parts[1] == "liq" && (parts[2] == "okx" || parts[2] == "binance") {
		return false, s.opt.Crypto.PerpConfig().Enabled && slices.Contains(s.opt.Crypto.PerpSymbols(), parts[3])
	}
	if len(parts) == 3 && parts[0] == "quote" && (parts[1] == store.SecStock || parts[1] == store.SecFund) && reFundCode.MatchString(parts[2]) {
		return true, true
	}
	return false, false
}

func (s *Server) streamLive(w http.ResponseWriter, r *http.Request, raw string, mux bool) {
	topics := slices.DeleteFunc(strings.Split(raw, ","), func(topic string) bool { return topic == "" })
	slices.Sort(topics)
	topics = slices.Compact(topics)
	if len(topics) == 0 {
		writeErr(w, http.StatusBadRequest, "无效的行情主题")
		return
	}
	symbols := s.opt.Crypto.Symbols()
	cryptoConfigured := s.opt.Crypto.Configured()
	quoteCount, dynamicCount, withPM := 0, 0, false
	quoteKeys, focusKeys := map[quote.Key]bool{}, map[quote.Key]bool{}
	hubTopics := make([]string, 0, len(topics))
	for _, topic := range topics {
		if isFixedStreamTopic(topic) {
			if topic == "pm" {
				withPM = true
			} else {
				hubTopics = append(hubTopics, topic)
			}
			if topic == "home" || topic == "myday" {
				s.startHome() // V8：首页推送只在有人订阅时轮询上游
			}
			continue
		}
		isQuote, ok := s.validStreamTopic(topic, cryptoConfigured, symbols)
		if !ok {
			writeErr(w, http.StatusBadRequest, "无效的行情主题")
			return
		}
		dynamicCount++
		if isQuote {
			quoteCount++
			if t, engine := quote.ParseTopic(topic); engine {
				quoteKeys[t.Key] = true
				if t.Focus() {
					focusKeys[t.Key] = true
				}
			}
		}
		hubTopics = append(hubTopics, topic)
	}
	if s.quoteEngine != nil {
		if len(quoteKeys) > maxEngineQuoteKeys {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("最多同时订阅 %d 只证券的行情", maxEngineQuoteKeys))
			return
		}
		if len(focusKeys) > maxEngineFocusKeys {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("最多同时看 %d 只证券的分时、K 线与逐笔", maxEngineFocusKeys))
			return
		}
	} else if quoteCount > maxQuoteTopics {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("最多订阅 %d 个 A 股行情主题", maxQuoteTopics))
		return
	}
	// 行情引擎的主题已按证券数限额（一只焦点证券最多 9 个主题）；其余动态主题（加密）仍受总数限制。
	limited := dynamicCount
	if s.quoteEngine != nil {
		limited -= quoteCount
	}
	if limited > maxDynamicTopics {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("最多订阅 %d 个动态行情主题", maxDynamicTopics))
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	// 多路复用模式按主题分别订阅后汇入一个通道并保留来源主题；旧模式保持单次订阅语义（同一事件只推一次）。
	ctx, cancel := context.WithCancel(r.Context())
	var (
		wg       sync.WaitGroup
		unsubs   []func()
		closed   = make(chan struct{})
		closeOne = sync.OnceFunc(func() { close(closed) })
		merged   = make(chan taggedLiveEvent, 64)
	)
	defer func() {
		cancel()
		for _, unsubscribe := range unsubs {
			unsubscribe()
		}
		wg.Wait()
	}()
	forward := func(topic string, events <-chan job.LiveEvent) {
		for {
			select {
			case <-ctx.Done():
				return
			case event, open := <-events:
				if !open {
					closeOne()
					return
				}
				select {
				case merged <- taggedLiveEvent{topic: topic, event: event}:
				case <-ctx.Done():
					return
				}
			}
		}
	}
	if len(hubTopics) > 0 {
		groups := [][]string{hubTopics}
		if mux {
			groups = groups[:0]
			for _, topic := range hubTopics {
				groups = append(groups, []string{topic})
			}
		}
		for _, group := range groups {
			events, unsubscribe := s.liveQuotes.Subscribe(group...)
			unsubs = append(unsubs, unsubscribe)
			tag := ""
			if mux {
				tag = group[0]
			}
			wg.Go(func() { forward(tag, events) })
		}
	}

	controller := http.NewResponseController(w)
	send := func(event string) bool {
		_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprint(w, event); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	sendEvent := func(topic, eventType string, data any) bool {
		var payload any = normalizeListJSON(data)
		if mux {
			payload = streamEnvelope{Topic: topic, Data: payload}
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return true // 单条事件编码失败不断开连接
		}
		return send(fmt.Sprintf("event: %s\ndata: %s\n\n", eventType, b))
	}
	if !send(": connected\n\n") {
		return
	}
	var pmTick <-chan time.Time
	if withPM {
		if !sendEvent("pm", "tick", s.pmTickPayload(r.Context(), false)) {
			return
		}
		ticker := time.NewTicker(pmTickInterval)
		defer ticker.Stop()
		pmTick = ticker.C
	}
	// V9b：行情引擎事件按连接做 250ms 合并节流（前沿触发：距上次写出满 250ms 立即写），
	// delta=1 时快照只推变化的字段（事件名 quote）。只在 mux 模式下合并（旧模式没有来源主题，不能区分标的）。
	delta := mux && r.URL.Query().Get("delta") == "1"
	var (
		coalescer  quote.Coalescer
		deltaState quote.DeltaState
		flushC     <-chan time.Time
		flushTimer *time.Timer
	)
	defer func() {
		if flushTimer != nil {
			flushTimer.Stop()
		}
	}()
	flush := func() bool {
		for _, o := range coalescer.Drain(time.Now()) {
			event, data := o.Event, o.Data
			q, isQuote := data.(quote.Quote)
			if isQuote && delta {
				event, data = quote.EventDelta, deltaState.Encode(o.Topic, q)
			}
			if !sendEvent(o.Topic, event, data) {
				return false
			}
			if isQuote && s.quoteEngine != nil {
				s.quoteEngine.ObservePush(q.RecvAt, time.Now())
			}
		}
		return true
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	sessionCheck := time.NewTicker(s.sessionCheckInterval)
	defer sessionCheck.Stop()
	session, _ := r.Cookie(sessionCookie)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-closed:
			return
		case <-sessionCheck.C:
			if !s.streamSessionValid(r.Context(), session) {
				return
			}
		case <-heartbeat.C:
			if !send(": heartbeat\n\n") {
				return
			}
		case <-pmTick:
			if !sendEvent("pm", "tick", s.pmTickPayload(r.Context(), false)) {
				return
			}
		case <-flushC:
			if !flush() {
				return
			}
		case tagged := <-merged:
			if !mux || !quote.IsEngineEvent(tagged.event.Type) {
				if !sendEvent(tagged.topic, tagged.event.Type, tagged.event.Data) {
					return
				}
				continue
			}
			coalescer.Add(quote.Outgoing{Topic: tagged.topic, Event: tagged.event.Type, Data: tagged.event.Data}, time.Now())
			if !flush() {
				return
			}
		}
		// 还有在节流窗口内等待的事件：按最早到期的那条重设定时器（Go 1.23 起 Reset 不会收到旧的到期信号）。
		if wait := coalescer.Wait(time.Now()); wait >= 0 {
			if flushTimer == nil {
				flushTimer = time.NewTimer(wait)
			} else {
				flushTimer.Reset(wait)
			}
			flushC = flushTimer.C
		} else {
			flushC = nil
		}
	}
}

func (s *Server) streamSessionValid(ctx context.Context, session *http.Cookie) bool {
	if session == nil || session.Value == "" {
		return false
	}
	valid, err := s.store.ValidSession(ctx, session.Value, s.now())
	return err == nil && valid
}

// pmEventMarkers 返回某个 Polymarket 事件的策略影子信号与模拟盘成交标记，用于叠加在价格走势图上。
func (s *Server) pmEventMarkers(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if !rePMSlug.MatchString(slug) {
		writeErr(w, http.StatusBadRequest, "事件 slug 无效")
		return
	}
	sigs, err := s.store.PMSignalsBySlug(r.Context(), slug)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	orders, err := s.store.PMOrdersBySlug(r.Context(), slug)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signals": sigs, "orders": orders})
}

// securityFills 返回某只 A 股 / 场内基金跨模拟账户的已成交记录，用于行情页买卖点复盘叠加。
func (s *Server) securityFills(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if len(code) != 6 {
		writeErr(w, http.StatusBadRequest, "证券代码无效")
		return
	}
	fills, err := s.store.SimFillsByCode(r.Context(), code)
	if err != nil {
		writeInternal(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, fills)
}
