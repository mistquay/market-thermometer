package quote

import (
	"encoding/json"
	"reflect"
	"time"
)

// PushInterval 是每个 SSE 客户端的合并节流窗口（方案 8.2：250ms，避免盘中推送风暴）。
const PushInterval = 250 * time.Millisecond

// IsEngineEvent 判断是否行情引擎的事件（只有这些参与合并节流）。
func IsEngineEvent(event string) bool {
	return event == EventQuote || event == EventBar || event == EventMinute || event == EventTick
}

// Outgoing 是一条待写出的事件。
type Outgoing struct {
	Topic string
	Event string
	Data  any
}

// Coalescer 是单个 SSE 连接的合并节流器（不并发安全，由连接自己的写循环使用）。
// 按“主题 + 事件”节流：同一主题距上次写出满 250ms 的事件立即写出（不额外等待，快照到推送不加延迟）；
// 250ms 内再来的事件合并后在窗口结束时写出：快照与当前 K 取最新（换根事件保留上一根的最终值），
// 分时按分钟合并，逐笔追加。一个连接上每个主题每秒最多写 4 次，盘中不会形成推送风暴。
type Coalescer struct {
	Interval  time.Duration
	lastWrite map[string]time.Time
	pending   map[string]*pendingOut
	order     []string
}

type pendingOut struct {
	out Outgoing
	due time.Time
}

func (c *Coalescer) interval() time.Duration {
	if c.Interval <= 0 {
		return PushInterval
	}
	return c.Interval
}

// Add 加入一条事件（与同主题同类型的待写事件合并）。
func (c *Coalescer) Add(o Outgoing, now time.Time) {
	if c.pending == nil {
		c.pending, c.lastWrite = map[string]*pendingOut{}, map[string]time.Time{}
	}
	id := o.Topic + "\x00" + o.Event
	if p, ok := c.pending[id]; ok {
		p.out.Data = mergeEvent(p.out.Data, o.Data)
		return
	}
	due := now
	if last, ok := c.lastWrite[id]; ok && now.Sub(last) < c.interval() {
		due = last.Add(c.interval())
	}
	c.pending[id] = &pendingOut{out: o, due: due}
	c.order = append(c.order, id)
}

// Wait 返回距最早一条待写事件到期还要等多久；没有待写事件返回 -1。
func (c *Coalescer) Wait(now time.Time) time.Duration {
	wait := time.Duration(-1)
	for _, p := range c.pending {
		d := max(0, p.due.Sub(now))
		if wait < 0 || d < wait {
			wait = d
		}
	}
	return wait
}

// Drain 取出已到期的待写事件（按到达顺序）并记下写出时间。
func (c *Coalescer) Drain(now time.Time) []Outgoing {
	var out []Outgoing
	keep := c.order[:0]
	for _, id := range c.order {
		p := c.pending[id]
		if p.due.After(now) {
			keep = append(keep, id)
			continue
		}
		out = append(out, p.out)
		delete(c.pending, id)
		c.lastWrite[id] = now
	}
	c.order = keep
	if len(c.lastWrite) > 4096 { // 主题很多且长时间连接时清理早已不活跃的记录
		for id, at := range c.lastWrite {
			if now.Sub(at) > time.Minute {
				delete(c.lastWrite, id)
			}
		}
	}
	return out
}

func mergeEvent(prev, next any) any {
	switch n := next.(type) {
	case BarEvent:
		if p, ok := prev.(BarEvent); ok && n.Closed == nil && p.Closed != nil && p.Closed.T < n.Bar.T {
			n.Closed = p.Closed
		}
		return n
	case MinuteEvent:
		p, ok := prev.(MinuteEvent)
		if !ok || n.Full {
			return n
		}
		merged := p
		merged.Seq, merged.Synthetic, merged.PreClose = n.Seq, n.Synthetic, n.PreClose
		merged.Points = append([]MinutePoint(nil), p.Points...)
		for _, pt := range n.Points {
			replaced := false
			for i := range merged.Points {
				if merged.Points[i].I == pt.I {
					merged.Points[i], replaced = pt, true
					break
				}
			}
			if !replaced {
				merged.Points = append(merged.Points, pt)
			}
		}
		return merged
	case TickEvent:
		p, ok := prev.(TickEvent)
		if !ok {
			return n
		}
		merged := n
		merged.Gap = p.Gap || n.Gap
		merged.Ticks = append(append([]Tick(nil), p.Ticks...), n.Ticks...)
		return merged
	}
	return next
}

// EventDelta 是增量模式（/api/stream?delta=1）下快照事件的名称：只带变化的字段。
const EventDelta = "quote"

// DeltaState 记录一个连接每个主题上次写出的快照，用于只推变化的字段（不并发安全）。
type DeltaState struct {
	last map[string]map[string]any
}

// Encode 返回 topic 上这笔快照的增量：第一次（或上次之后重连）是全量并带 full:true；
// 之后只含变化的字段，另外总带 kind、code、seq、recvAt、feed，前端据此合并与显示延迟。
func (d *DeltaState) Encode(topic string, q Quote) map[string]any {
	if d.last == nil {
		d.last = map[string]map[string]any{}
	}
	cur := quoteMap(q)
	prev := d.last[topic]
	d.last[topic] = cur
	if prev == nil {
		out := make(map[string]any, len(cur)+1)
		for k, v := range cur {
			out[k] = v
		}
		out["full"] = true
		return out
	}
	out := map[string]any{}
	for k, v := range cur {
		if pv, ok := prev[k]; !ok || !reflect.DeepEqual(pv, v) {
			out[k] = v
		}
	}
	for _, k := range []string{"kind", "code", "seq", "recvAt", "feed"} {
		out[k] = cur[k]
	}
	return out
}

func quoteMap(q Quote) map[string]any {
	b, err := json.Marshal(q)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if _, ok := m["bids"]; !ok {
		m["bids"] = []any{}
	}
	if _, ok := m["asks"]; !ok {
		m["asks"] = []any{}
	}
	return m
}

// Forget 丢掉 topic 的上次快照：连接内退订后再订阅时，第一笔重新按全量（full:true）推送。
func (d *DeltaState) Forget(topic string) { delete(d.last, topic) }
