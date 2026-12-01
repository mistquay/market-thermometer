package web

import (
	"context"
	"time"

	"market-thermometer/internal/store"
)

const pmProposalCacheTTL = 2 * time.Second

// currentPMProposals 将 SSE 客户端对同一份提案列表的读取合并到一个短缓存。
// 查询使用脱离客户端取消的上下文，避免某个断开的连接取消共享查询。
func (s *Server) currentPMProposals(ctx context.Context, now time.Time) ([]store.PMProposal, error) {
	s.pmProposalMu.Lock()
	defer s.pmProposalMu.Unlock()
	if now.Sub(s.pmProposalCacheAt) < pmProposalCacheTTL {
		return append([]store.PMProposal(nil), s.pmProposalCache...), nil
	}
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	query := s.pmProposalQuery
	if query == nil {
		query = s.store.PMProposals
	}
	items, err := query(queryCtx, 50, now)
	if err != nil {
		return nil, err
	}
	s.pmProposalCache = append(s.pmProposalCache[:0], items...)
	s.pmProposalCacheAt = now
	return append([]store.PMProposal(nil), items...), nil
}
