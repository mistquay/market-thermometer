package datasource

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"
)

// Hub 持有已启用的插件实例，并按路由为每个指标选择数据源（支持运行时热重载）。
type Hub struct {
	mu      sync.RWMutex
	sources map[string]Source
	order   []string
	routes  map[MetricID][]string
}

// NewHub 构造已启用的插件。enabled 为空时启用全部已注册插件。
// routes 为空的指标，默认路由为"所有声明提供它的插件，按启用顺序"。
func NewHub(env Env, enabled []string, routes map[string][]string, options map[string]map[string]any) (*Hub, error) {
	h := &Hub{}
	if err := h.Reload(env, enabled, routes, options); err != nil {
		return nil, err
	}
	return h, nil
}

// Reload 在不替换 Hub 指针的前提下原子热更新全部已启用指标数据源与路由。
func (h *Hub) Reload(env Env, enabled []string, routes map[string][]string, options map[string]map[string]any) error {
	if len(enabled) == 0 {
		enabled = Registered()
	}
	sources := map[string]Source{}
	var order []string
	seen := map[string]bool{}
	for _, name := range enabled {
		if seen[name] {
			continue
		}
		seen[name] = true
		e := env
		e.Options = options[name]
		src, err := build(name, e)
		if err != nil {
			return err
		}
		sources[name] = src
		order = append(order, name)
	}
	builtRoutes := map[MetricID][]string{}
	for m, names := range routes {
		kept := []string{}
		for _, n := range names {
			if _, ok := sources[n]; !ok {
				log.Printf("数据源路由 %s 引用了未启用或不存在的插件 %q，已忽略", m, n)
				continue
			}
			kept = append(kept, n)
		}
		builtRoutes[MetricID(m)] = kept
	}
	h.mu.Lock()
	h.sources = sources
	h.order = order
	h.routes = builtRoutes
	h.mu.Unlock()
	return nil
}

// Snapshot 固定本次任务的数据源实例和优先级。Reload 只替换这些集合，不修改已有集合。
func (h *Hub) Snapshot() *Hub {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return &Hub{sources: h.sources, order: h.order, routes: h.routes}
}

// Sources 返回已启用的插件名。
func (h *Hub) Sources() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]string(nil), h.order...)
}

// AvailableProviders 返回当前所有已启用插件中能够提供指定指标的插件名列表。
func (h *Hub) AvailableProviders(m MetricID) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := []string{}
	for _, name := range h.order {
		if slices.Contains(h.sources[name].Provides(), m) {
			out = append(out, name)
		}
	}
	return out
}

// Route 返回指标的数据源优先级列表。
func (h *Hub) Route(m MetricID) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.route(m))
}

func (h *Hub) route(m MetricID) []string {
	if r, ok := h.routes[m]; ok {
		return r
	}
	var out []string
	for _, name := range h.order {
		if slices.Contains(h.sources[name].Provides(), m) {
			out = append(out, name)
		}
	}
	return out
}

// Fetch 依路由顺序尝试各数据源，返回第一个非空的成功结果及其来源名。
func (h *Hub) Fetch(ctx context.Context, m MetricID, from, to time.Time) (string, []Point, error) {
	h.mu.RLock()
	route := h.route(m)
	if len(route) == 0 {
		h.mu.RUnlock()
		return "", nil, fmt.Errorf("no source provides %s", m)
	}
	srcs := make([]Source, 0, len(route))
	for _, name := range route {
		if s, ok := h.sources[name]; ok {
			srcs = append(srcs, s)
		}
	}
	h.mu.RUnlock()

	var errs []error
	for _, src := range srcs {
		pts, err := src.Fetch(ctx, m, from, to)
		if err == nil && len(pts) > 0 {
			return src.Name(), pts, nil
		}
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		if err == nil {
			err = errors.New("empty result")
		}
		errs = append(errs, fmt.Errorf("%s: %w", src.Name(), err))
	}
	return "", nil, errors.Join(errs...)
}

// Provides 返回某个已启用插件提供的指标；未启用时返回 nil。
func (h *Hub) Provides(name string) []MetricID {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if s, ok := h.sources[name]; ok {
		return s.Provides()
	}
	return nil
}

// FetchFrom 直接从指定插件取数（不走路由回退），用于插件管理页的测试调用。
func (h *Hub) FetchFrom(ctx context.Context, name string, m MetricID, from, to time.Time) ([]Point, error) {
	h.mu.RLock()
	s, ok := h.sources[name]
	h.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("插件 %s 未启用", name)
	}
	return s.Fetch(ctx, m, from, to)
}
