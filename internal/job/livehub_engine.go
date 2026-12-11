package job

import (
	"time"

	"market-thermometer/internal/quote"
)

// QuoteEngine 是 A 股行情引擎（internal/quote）在推送中心一侧用到的方法。
// 设置后，quote / bar / minute / tick 主题全部由引擎供数，旧的 3 秒批量轮询不再启动；加密部分不受影响。
type QuoteEngine interface {
	SetInterest(quotes, focus []quote.Key)
	SetPublisher(p quote.Publisher)
	Stats() quote.Stats
	Latest(k quote.Key) (quote.Quote, bool)
	CurrentBar(k quote.Key, period string) (quote.BarEvent, bool)
}

// SetQuoteEngine 把 A 股行情委托给行情引擎（V9b）。须在任何订阅之前调用。
func (h *LiveQuoteHub) SetQuoteEngine(e QuoteEngine) {
	h.mu.Lock()
	h.engine = e
	h.mu.Unlock()
	if e != nil {
		e.SetPublisher(func(topic, event string, data any) { h.publish(topic, nil, LiveEvent{Type: event, Data: data}, "") })
	}
}

// HasQuoteEngine 表示 A 股行情由行情引擎供数。
func (h *LiveQuoteHub) HasQuoteEngine() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.engine != nil
}

// seedEngineTopicLocked 新建引擎主题时用引擎里已有的最新快照 / 当前 K 补首帧：主题在没有订阅者时会被删掉，
// 而引擎可能仍在服务这只证券（宽限期内或被其他主题持有），行情没变时不会重推，新订阅者就收不到首帧。
func (h *LiveQuoteHub) seedEngineTopicLocked(topic string, t *liveTopic) {
	parsed, ok := quote.ParseTopic(topic)
	if !ok || h.engine == nil {
		return
	}
	switch parsed.Name {
	case quote.TopicQuote:
		if q, ok := h.engine.Latest(parsed.Key); ok {
			t.latest[quote.EventQuote] = liveSnapshot{event: LiveEvent{Type: quote.EventQuote, Data: q}, at: time.Now()}
		}
	case quote.TopicBar:
		if b, ok := h.engine.CurrentBar(parsed.Key, parsed.Period); ok {
			t.latest[quote.EventBar] = liveSnapshot{event: LiveEvent{Type: quote.EventBar, Data: b}, at: time.Now()}
		}
	}
}

// isEngineTopic 判断是否由行情引擎供数的主题（quote / bar / minute / tick）。
func isEngineTopic(topic string) bool {
	_, ok := quote.ParseTopic(topic)
	return ok
}

// syncEngineLocked 按当前订阅主题计算需要快照与焦点服务的证券，交给引擎（不阻塞、不回调推送中心）。
func (h *LiveQuoteHub) syncEngineLocked() {
	if h.engine == nil {
		return
	}
	var quotes, focus []quote.Key
	seenQuote, seenFocus := map[quote.Key]bool{}, map[quote.Key]bool{}
	for key := range h.topics {
		t, ok := quote.ParseTopic(key)
		if !ok {
			continue
		}
		if t.Focus() {
			if !seenFocus[t.Key] {
				seenFocus[t.Key] = true
				focus = append(focus, t.Key)
			}
		} else if !seenQuote[t.Key] {
			seenQuote[t.Key] = true
			quotes = append(quotes, t.Key)
		}
	}
	h.engine.SetInterest(quotes, focus)
}

// scheduleEngineSyncLocked 在行情主题减少后延迟通知引擎：前端切页会先关旧连接再开新连接，
// 宽限期内重新订阅时引擎保留焦点状态（分时、逐笔缓冲），不必重新加载。
func (h *LiveQuoteHub) scheduleEngineSyncLocked() {
	if h.engineSyncTimer != nil {
		return
	}
	grace := h.quoteIdleGrace
	if grace <= 0 {
		grace = 5 * time.Second
	}
	var timer *time.Timer
	timer = time.AfterFunc(grace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.engineSyncTimer != timer || h.ctx.Err() != nil {
			return
		}
		h.engineSyncTimer = nil
		h.syncEngineLocked()
	})
	h.engineSyncTimer = timer
}

func engineStats(s quote.Stats) QuoteStats {
	return QuoteStats{Samples: s.Samples, Successes: s.Successes, LastMs: s.LastMs, LastAt: s.LastAt, LastErr: s.LastErr, LastErrAt: s.LastErrAt}
}

// QuoteSourceLabel 返回实时行情实际使用的源（数据健康中心展示）。
func (h *LiveQuoteHub) QuoteSourceLabel() string {
	h.mu.Lock()
	e, batch := h.engine, h.stockBatch
	h.mu.Unlock()
	switch {
	case e != nil:
		if src := e.Stats().Source; src != "" {
			return src
		}
		return "行情引擎（通达信主、腾讯备）"
	case batch != nil:
		return "腾讯批量报价"
	}
	return "逐只报价"
}
