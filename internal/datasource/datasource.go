// Package datasource 是数据插件层：引擎只消费"标准指标"，数据从哪个插件来由配置路由决定。
package datasource

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"
)

type MetricID string

type Point struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

type Source interface {
	Name() string
	Provides() []MetricID
	Fetch(ctx context.Context, m MetricID, from, to time.Time) ([]Point, error)
}

// NewsItem 是外部新闻源统一输出的纯文本条目。时间戳统一为 UTC 毫秒。
type NewsItem struct {
	ID            string   `json:"id"`
	Source        string   `json:"source"`
	TS            int64    `json:"ts"`
	Title         string   `json:"title"`
	Content       string   `json:"content"`
	URL           string   `json:"url"`
	Codes         []string `json:"codes"`
	Tags          []string `json:"tags"`
	Importance    int      `json:"importance"`
	ClusterID     string   `json:"clusterId"`
	Market        string   `json:"market"`
	FirstSeen     int64    `json:"firstSeen"`
	Sources       []string `json:"sources"`
	Category      string   `json:"category"` // V11 规则分类（store.ClassifyNews），入库时计算
	LLMSentiment  string   `json:"llmSentiment,omitempty"`
	LLMsectors    []string `json:"llmSectors,omitempty"`
	LLMConfidence float64  `json:"llmConfidence,omitempty"`
}

// NewsSource 是可插拔新闻源协议。cursor 由源自行解释并返回下一页游标。
type NewsSource interface {
	Name() string
	Fetch(ctx context.Context, cursor string) ([]NewsItem, string, error)
}

type Env struct {
	HTTP    *http.Client
	Now     func() time.Time
	Options map[string]any
}

type Factory func(env Env) (Source, error)

var (
	regMu    sync.RWMutex
	registry = map[string]Factory{}
	regOrder []string
)

// Register 由插件在初始化时调用。
func Register(name string, f Factory) {
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := registry[name]; dup {
		panic("datasource: duplicate plugin " + name)
	}
	registry[name] = f
	regOrder = append(regOrder, name)
}

// Upsert 动态登记或替换指标数据源插件（供插件市场热安装/热更新使用）。
func Upsert(name string, f Factory) {
	regMu.Lock()
	defer regMu.Unlock()
	if _, exists := registry[name]; !exists {
		regOrder = append(regOrder, name)
	}
	registry[name] = f
}

// Unregister 动态卸载指标数据源插件。
func Unregister(name string) {
	regMu.Lock()
	defer regMu.Unlock()
	delete(registry, name)
	regOrder = slices.DeleteFunc(regOrder, func(s string) bool { return s == name })
}

func Registered() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	return append([]string(nil), regOrder...)
}

// BuildSource 构造一个已注册的指标数据源实例。
func BuildSource(name string, env Env) (Source, error) {
	return build(name, env)
}

func build(name string, env Env) (Source, error) {
	regMu.RLock()
	f, ok := registry[name]
	regMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("未安装或未启用指标数据源插件 %q", name)
	}
	return f(env)
}

// Metric 是标准指标目录中的一项。
type Metric struct {
	ID         MetricID `json:"id"`
	Market     string   `json:"market"`
	Name       string   `json:"name"`
	Unit       string   `json:"unit"`
	LagDays    int      `json:"lagDays"`
	Note       string   `json:"note,omitempty"`
	Derived    bool     `json:"derived,omitempty"`    // 是否由本地其他数据自动派生计算
	Deprecated bool     `json:"deprecated,omitempty"` // 已弃用指标不在页面和常规同步中展示
}

var (
	catMu   sync.RWMutex
	catalog = map[MetricID]Metric{}
)

func Define(m Metric) {
	catMu.Lock()
	defer catMu.Unlock()
	catalog[m.ID] = m
}

func Lookup(id MetricID) (Metric, bool) {
	catMu.RLock()
	defer catMu.RUnlock()
	m, ok := catalog[id]
	return m, ok
}

// Metrics 返回全部有效（非弃用）指标定义，按 ID 排序。
func Metrics() []Metric {
	catMu.RLock()
	defer catMu.RUnlock()
	out := make([]Metric, 0, len(catalog))
	for _, m := range catalog {
		if m.Deprecated {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
