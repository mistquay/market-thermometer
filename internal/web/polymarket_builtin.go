package web

// v4 P15：Polymarket 预测数据源的内置兜底（做法与 notify_builtin.go 相同）。
//
// a023295 把插件拆成插件市场子进程后，cmd/mt 不再 import internal/datasource/polymarket，
// 配置里写着 polymarket.source=polymarket 也找不到这个数据源（applyRuntimePM 没有候选），
// 插件市场又没有插件源时，Polymarket 页只能显示“去插件市场安装”的死路。这里把内置的只读
// Polymarket 公共行情源重新链接进来：配置写了 source 就能直接同步，source 为空时页面内“一键启用”。
//
// 优先顺序沿用插件市场已有的“内置优先”规则（internal/plugin/market：同名插件安装时报“与内置插件重名”，
// 已安装的同名插件挂载时跳过；internal/plugin/ext 同名注册也会被拒绝），见 polymarket_builtin_test.go。
import (
	"slices"

	"market-thermometer/internal/config"
	"market-thermometer/internal/datasource/polymarket"
	"market-thermometer/internal/plugin"
)

// pmBuiltinSource 是内置预测数据源的名称（一键启用写入 polymarket.source 的值）。
const pmBuiltinSource = polymarket.Name

// pmSourceAvailable 报告配置里的预测数据源名是否已登记（内置或已挂载的插件）。
func pmSourceAvailable(name string) bool {
	if name == "" {
		return false
	}
	_, ok := plugin.Get(plugin.KindPrediction, name)
	return ok
}

// pmSetupState 是 Polymarket 未配置时 GET /api/pm 返回的说明：缺什么、能不能一键启用。
//   - reason=off：polymarket.source 为空，可一键启用（写入内置数据源与默认系列）；
//   - reason=source：配置的数据源名不存在（例如写错或插件已卸载），一键启用会改回内置数据源；
//   - reason=proxy：数据源在，但设为经海外出站代理访问而代理地址无效，要先去“网络”改代理；
//   - reason=pending：配置刚写入、运行时还在重建，稍后再查。
func pmSetupState(cfg *config.Config) map[string]any {
	def := config.Default().Polymarket
	out := map[string]any{
		"configured":    false,
		"available":     pmSourceAvailable(pmBuiltinSource),
		"builtin":       pmBuiltinSource,
		"defaultSeries": slices.Clone(def.Series),
		"source":        "",
		"proxy":         false,
		"proxySet":      false,
		"reason":        "off",
	}
	if cfg == nil {
		return out
	}
	p := cfg.Polymarket
	out["source"], out["proxy"], out["proxySet"] = p.Source, p.Proxy, cfg.HTTPProxy != ""
	switch {
	case p.Source == "":
		out["reason"] = "off"
	case !pmSourceAvailable(p.Source):
		out["reason"] = "source"
	case p.Proxy:
		out["reason"] = "proxy"
	default:
		out["reason"] = "pending" // 配置刚写入、运行时还没重建完；页面稍后再查一次
	}
	return out
}
