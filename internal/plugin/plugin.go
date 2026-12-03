// Package plugin 是插件清单与统一目录：每个插件声明名称、类型、版本、分类、UI模块挂载、能力与配置字段，
// Web 的插件中心按此渲染卡片、表单与商店详情。
package plugin

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"sort"
	"strings"
	"sync"
)

type Kind string

const (
	KindMetric     Kind = "metric_source"     // 指标数据源
	KindStock      Kind = "stock_source"      // 个股 / 场内基金日线源
	KindFund       Kind = "fund_source"       // 场外基金净值源
	KindNotifier   Kind = "notifier"          // 消息推送渠道
	KindDerived    Kind = "derived"           // 本地派生指标
	KindStrategy   Kind = "strategy"          // 策略模型
	KindBroker     Kind = "broker"            // 交易通道
	KindCrypto     Kind = "crypto_source"     // 加密货币行情源
	KindPrediction Kind = "prediction_source" // 预测市场源
	KindNews       Kind = "news_source"       // 实时新闻源
)

var KindLabel = map[Kind]string{
	KindMetric: "指标数据源", KindStock: "个股与ETF行情", KindFund: "公募基金净值", KindNotifier: "消息通知渠道",
	KindDerived: "派生指标计算", KindStrategy: "量化策略模型", KindBroker: "实盘交易通道",
	KindCrypto: "加密货币行情", KindPrediction: "预测市场行情", KindNews: "实时新闻源",
}

type Field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Help     string `json:"help,omitempty"`
	Type     string `json:"type,omitempty"` // "" 文本 | number | bool
	Secret   bool   `json:"secret,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type MetricDef struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Unit    string `json:"unit,omitempty"`
	Market  string `json:"market,omitempty"`
	LagDays int    `json:"lagDays,omitempty"`
	Note    string `json:"note,omitempty"`
}

type Manifest struct {
	Name         string      `json:"name"`
	Kind         Kind        `json:"kind"`
	Version      string      `json:"version"`
	Label        string      `json:"label"`
	Author       string      `json:"author,omitempty"`
	Category     string      `json:"category,omitempty"`    // a_share | notify | global | custom
	UIModule     string      `json:"uiModule,omitempty"`    // 启用后自动点亮的侧栏模块，如 crypto / predict
	Icon         string      `json:"icon,omitempty"`        // 图标标识
	Tags         []string    `json:"tags,omitempty"`        // 标签
	Recommended  bool        `json:"recommended,omitempty"` // 官方推荐核心包
	Runtime      string      `json:"runtime,omitempty"`     // go | binary | python
	Entry        string      `json:"entry,omitempty"`       // 脚本入口如 main.py
	Description  string      `json:"description,omitempty"`
	Metrics      []MetricDef `json:"metrics,omitempty"`
	Capabilities []string    `json:"capabilities,omitempty"`
	Config       []Field     `json:"config,omitempty"`
	Env          []string    `json:"env,omitempty"` // 允许从宿主继承的环境变量名
	Builtin      bool        `json:"builtin"`
}

func (m Manifest) ID() string { return string(m.Kind) + "/" + m.Name }

func (m Manifest) Validate() error {
	var errs []error
	if !validName(m.Name) {
		errs = append(errs, fmt.Errorf("name %q 须为 1–40 个小写字母、数字、- 或 _", m.Name))
	}
	if _, ok := KindLabel[m.Kind]; !ok {
		errs = append(errs, fmt.Errorf("未知的插件类型 %q", m.Kind))
	}
	if m.Version == "" {
		errs = append(errs, errors.New("缺少 version"))
	}
	keys := map[string]bool{}
	for _, f := range m.Config {
		if f.Key == "" || keys[f.Key] {
			errs = append(errs, fmt.Errorf("配置字段 key %q 为空或重复", f.Key))
		}
		keys[f.Key] = true
	}
	for _, d := range m.Metrics {
		if d.ID == "" || strings.ContainsAny(d.ID, " /\\") {
			errs = append(errs, fmt.Errorf("指标 id %q 不合法", d.ID))
		}
	}
	for _, name := range m.Env {
		if name == "" || strings.ContainsAny(name, "=\x00") || strings.TrimSpace(name) != name {
			errs = append(errs, fmt.Errorf("环境变量名 %q 不合法", name))
		} else if strings.HasPrefix(strings.ToUpper(name), "MT_") {
			errs = append(errs, fmt.Errorf("环境变量名 %q 属于宿主 MT_ 命名空间，不能由插件清单申请", name))
		}
	}
	return errors.Join(errs...)
}

func validName(s string) bool {
	if len(s) == 0 || len(s) > 40 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

var (
	mu      sync.RWMutex
	catalog = map[string]Manifest{}
)

func Register(m Manifest) error {
	if m.Label == "" {
		m.Label = m.Name
	}
	if err := m.Validate(); err != nil {
		return fmt.Errorf("插件 %s：%w", m.Name, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := catalog[m.ID()]; dup {
		return fmt.Errorf("插件 %s 重复登记", m.ID())
	}
	catalog[m.ID()] = m
	return nil
}

// Upsert 动态登记或更新插件清单（供插件市场安装/升级使用）。
func Upsert(m Manifest) error {
	if m.Label == "" {
		m.Label = m.Name
	}
	if err := m.Validate(); err != nil {
		return fmt.Errorf("插件 %s：%w", m.Name, err)
	}
	mu.Lock()
	defer mu.Unlock()
	catalog[m.ID()] = m
	return nil
}

// Unregister 从目录中移除插件清单。
func Unregister(id string) {
	mu.Lock()
	defer mu.Unlock()
	delete(catalog, id)
}

func MustRegister(m Manifest) {
	m.Builtin = true
	if m.Version == "" {
		m.Version = "builtin"
	}
	if err := Register(m); err != nil {
		panic(err)
	}
}

func All() []Manifest {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Manifest, 0, len(catalog))
	for _, m := range catalog {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}

func Get(kind Kind, name string) (Manifest, bool) {
	mu.RLock()
	defer mu.RUnlock()
	m, ok := catalog[string(kind)+"/"+name]
	return m, ok
}

func ValidateConfig(fields []Field, cfg map[string]string) error {
	for _, f := range fields {
		if f.Required && strings.TrimSpace(cfg[f.Key]) == "" {
			return fmt.Errorf("缺少必填项：%s", f.Label)
		}
	}
	return nil
}

const MaskPrefix = "••••"

func Mask(fields []Field, cfg map[string]string) map[string]string {
	out := make(map[string]string, len(cfg))
	maps.Copy(out, cfg)
	for _, f := range fields {
		if v := cfg[f.Key]; f.Secret && v != "" {
			tail := ""
			if r := []rune(v); len(r) > 8 {
				tail = string(r[len(r)-4:])
			}
			out[f.Key] = MaskPrefix + tail
		}
	}
	return out
}

func Merge(fields []Field, old, submitted map[string]string) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
		v := strings.TrimSpace(submitted[f.Key])
		if f.Secret && (v == "" || strings.HasPrefix(v, MaskPrefix)) {
			v = old[f.Key]
		}
		if v != "" {
			out[f.Key] = v
		}
	}
	return out
}

func Scrub(fields []Field, cfg map[string]string, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, f := range fields {
		if v := cfg[f.Key]; f.Secret && len(v) >= 4 {
			msg = strings.ReplaceAll(msg, v, "***")
			msg = strings.ReplaceAll(msg, url.QueryEscape(v), "***")
			if u, perr := url.Parse(v); perr == nil && u.RawQuery != "" {
				msg = strings.ReplaceAll(msg, u.RawQuery, "***")
			}
		}
	}
	return errors.New(msg)
}
