package web

import (
	"context"

	"market-thermometer/internal/store"
)

// V1 证券名称约定：凡是返回证券的接口都带 name。名称缺失时 name 返回空串（前端显示“代码（名称同步中）”），
// 同时把代码交给 NameKeeper 后台补名；绝不用代码冒充名称。

// secNames 批量取证券名称，返回 "kind:code" → 名称；缺名称的场内证券触发后台补名。
func (s *Server) secNames(ctx context.Context, items []store.Security) map[string]string {
	names, err := s.store.SecurityNames(ctx, items)
	if names == nil {
		names = map[string]string{}
	}
	if err != nil {
		return names
	}
	var missing []string
	for _, it := range items {
		if it.Kind != store.SecOFund && names[it.Kind+":"+it.Code] == "" {
			missing = append(missing, it.Code)
		}
	}
	s.names.Request(missing...)
	return names
}

// secName 取单只证券的名称（缺失时触发后台补名并返回空串）。
func (s *Server) secName(ctx context.Context, kind, code string) string {
	return s.secNames(ctx, []store.Security{{Kind: kind, Code: code}})[kind+":"+code]
}
