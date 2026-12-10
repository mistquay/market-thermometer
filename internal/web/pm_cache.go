package web

import (
	"context"
	"sync"
	"time"

	"market-thermometer/internal/store"
)

const pmProposalCacheTTL = 2 * time.Second

// pmProposalCache 合并 SSE 客户端对提案列表的短时间重复查询；query 为 nil 时回退到 store.PMProposals。
type pmProposalCache struct {
	mu    sync.Mutex
	items []store.PMProposal
	at    time.Time
	query func(context.Context, int, time.Time) ([]store.PMProposal, error)
}

// currentPMProposals 将 SSE 客户端对同一份提案列表的读取合并到一个短缓存。
// 查询使用脱离客户端取消的上下文，避免某个断开的连接取消共享查询。
func (s *Server) currentPMProposals(ctx context.Context, now time.Time) ([]store.PMProposal, error) {
	s.pmProposalCache.mu.Lock()
	defer s.pmProposalCache.mu.Unlock()
	if now.Sub(s.pmProposalCache.at) < pmProposalCacheTTL {
		return append([]store.PMProposal(nil), s.pmProposalCache.items...), nil
	}
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	query := s.pmProposalCache.query
	if query == nil {
		query = s.store.PMProposals
	}
	items, err := query(queryCtx, 50, now)
	if err != nil {
		return nil, err
	}
	s.pmProposalCache.items = append(s.pmProposalCache.items[:0], items...)
	s.pmProposalCache.at = now
	return append([]store.PMProposal(nil), items...), nil
}
