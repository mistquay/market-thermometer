package datasource

import (
	"sync"
	"time"
)

// VenueBlockCooldown 是候选地址收到 451/403 后的短路时长。
const VenueBlockCooldown = 30 * time.Minute

// VenueGate 记录交易所候选地址的 451/403 短路：短路期内不再请求该地址，
// 到期后自动重新可用（恢复探测）。并发安全，零值可用。
type VenueGate struct {
	mu      sync.Mutex
	blocked map[string]time.Time
}

// Blocked 报告 addr 是否仍在短路期内。
func (g *VenueGate) Blocked(addr string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return now.Before(g.blocked[addr])
}

// Block 把 addr 短路 VenueBlockCooldown。
func (g *VenueGate) Block(addr string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.blocked == nil {
		g.blocked = map[string]time.Time{}
	}
	g.blocked[addr] = now.Add(VenueBlockCooldown)
}

// NextAllowed 返回 addrs 中短路的最早到期时刻；没有仍在短路的地址时返回零值。
// 调用方据此等待恢复，而不是空转重试。
func (g *VenueGate) NextAllowed(addrs []string, now time.Time) time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	var earliest time.Time
	for _, addr := range addrs {
		until := g.blocked[addr]
		if now.Before(until) && (earliest.IsZero() || until.Before(earliest)) {
			earliest = until
		}
	}
	return earliest
}
