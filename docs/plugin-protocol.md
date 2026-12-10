# 统一外部进程插件协议（v2）与插件源规范（Registry v1）

> 2026-11-27 更新。所有数据源、消息通知渠道均与主程序完全解耦，作为独立子进程通过 **标准输入输出（stdio）按行分隔的 JSON-RPC 2.0** 与宿主通信。
> 官方独立插件仓库位于同级目录 `../market-thermometer-plugins`，同时提供零依赖 **Go SDK**（`sdk/go/mtplugin`）与 **Python SDK**（`sdk/python/mtplugin.py`），第三方也可使用任意语言编译为可执行文件挂载。

## 1. 插件市场源规范（`registry.json` Schema v1）

官方与第三方插件仓库只需在根目录提供 `registry.json`，即可在 Web「插件与模块 → 插件源管理」中通过 Git 仓库地址、HTTPS URL 或本地目录直接添加、拉取、安装、更新与卸载：

```json
{
  "schema": 1,
  "id": "official",
  "name": "市场温度计官方插件源",
  "description": "官方数据源与消息通知插件集合",
  "updatedAt": "2026-11-27T00:00:00Z",
  "plugins": [
    {
      "id": "metric_source/csindex",
      "name": "csindex",
      "kind": "metric_source",
      "version": "1.0.0",
      "label": "中证指数官网",
      "category": "cn_market",
      "runtime": "go",
      "recommended": true,
      "path": "plugins/csindex",
      "description": "提供沪深300收盘价、市盈率与中证全指成交额",
      "downloads": {
        "windows/amd64": { "url": "https://.../csindex-win-amd64.zip", "sha256": "..." }
      }
    }
  ]
}
```

- 若提供当前平台的 `downloads` 预编译压缩包，宿主会校验 `sha256` 后解压至 `data/plugins/`；
- 若未提供预编译包且 `runtime: "go"`，宿主自动在沙箱目录执行 `CGO_ENABLED=0 go build` 生成原生可执行文件；`runtime: "python"` 则通过 `python -I main.py` 隔离启动。
- Web 接口不接受任意自定义 shell 命令，所有插件入口严格限制在受控插件包目录内。

## 2. 插件清单 `plugin.json`

```json
{
  "name": "csindex",
  "kind": "metric_source",
  "version": "1.0.0",
  "label": "中证指数官网",
  "author": "official",
  "category": "cn_market",
  "uiModule": "",
  "runtime": "go",
  "entry": "",
  "recommended": true,
  "description": "沪深300收盘价、PE(TTM)与中证全指成交额",
  "metrics": [{"id": "cn.hs300.close", "name": "沪深300收盘价", "unit": "点", "market": "CN", "lagDays": 0}],
  "capabilities": ["radar.perf"],
  "config": []
}
```

- `uiModule`（可选）：如 `"crypto"` 或 `"predict"`，安装并启用该插件后会自动点亮左侧栏对应可选功能模块。
- 带 `secret: true` 的配置字段在 Web 与日志中自动打码。

## 3. 全品类插件 RPC 方法表（Protocol v2）

宿主按需启动子进程。`stock_source` 和 `crypto_source` 默认最多两个并发子进程，其余类型默认一个。每个进程仍按顺序读取请求，各自接收 `initialize`、配置和 `shutdown`。本地挂载的插件可通过 `pool_size: 1` 保持单进程运行。

| 插件类型 (`kind`) | RPC 方法 | 参数 | 返回 |
|---|---|---|---|
| 通用生命周期 | `initialize` | `{protocol: 2, config: {...}}` | `{}` |
| 通用生命周期 | `shutdown` | `{}` | `{}` |
| `metric_source` | `metric.fetch` | `{metric, from, to}` | `{points: [{date, value}]}` |
| `stock_source` | `stocks.list` | `{}` | `{stocks: [{code, kind, delisted}]}` |
| `stock_source` | `stocks.bars` | `{code, from, to}` | `{bars: [{date, close, mult}]}` |
| `stock_source` | `stocks.barsBatch`（可选） | `{requests: [{code, from}], to}` | `{items: {"600000": {bars, ext?, name?}, "000001": {error}}}` |
| `stock_source` | `stocks.ext`（可选） | `{code, from}` | `{rows: [{date, open, high, low, close, volume, amount, turnover, peTtm, pb, totalMv}]}` |
| `stock_source` | `stocks.names`（可选） | `{}` | `{names: [{code, kind, name}]}` |
| `fund_source` | `funds.list` | `{}` | `{funds: [{code, name, type}]}` |
| `fund_source` | `funds.nav` | `{code, from}` | `{navs: [{date, nav, accNav}]}` |
| `crypto_source` | `crypto.klines` | `{symbol, interval, fromMs, toMs}` | `{klines: [{t, o, h, l, c, v, q}]}` |
| `crypto_source` | `crypto.price` | `{symbol}` | `{price}` |
| `news_source` | `news.fetch` | `{cursor?}` | `{items: [{id, source, ts, title, content, url, codes, tags, importance, market}], nextCursor?}` |
| `prediction_source` | `pm.events` / `pm.events_after` | `{query, cursor?}` | `{events: [...], nextCursor?}` |
| `prediction_source` | `pm.search` | `{query, limit}` | `{events: [...]}` |
| `prediction_source` | `pm.prices` | `{token, from, to, fidelity}` | `{points: [{t, p}]}` |
| `prediction_source` | `pm.book` | `{token}` | `{book: {token, time, bids, asks}}` |
| `prediction_source` | `pm.trades`（可选） | `{user, conditionId, limit}` | `{trades: [...]}` |
| `notifier` | `notify.send` | `{config, title, lines, markdown, text}` | `{}` |
| `broker` | `broker.account` / `place` / `cancel` / `orders` | 见交易风控规范 | 订单与持仓快照 |
| `strategy` | `strategy.run` | `{bars: [{date, close, high, low, volume}], settings: {window: 20}}` | `{positions: [{date, weight, reason}]}` |

`stocks.barsBatch` 可在清单的 `capabilities` 中声明为 `barsBatch`。TDX 的单批上限为 50 只，查询区间最多回看 90 个自然日，宿主的全市场增量同步按 30–40 只分批。响应中的空 `bars` 表示请求成功但暂无数据，省略代码或返回 `error` 则由宿主逐只重试。旧 TDX 返回 `-32601` 时，宿主记住该能力缺失，后续直接走单标的接口。

个股插件若在 `stocks.bars` / `stocks.barsBatch` 的 `ext` 中提供 `peTtm`、`pb`，应在清单 `capabilities` 中声明 `valuation`。「回填 K 线与估值指标」只选择声明了该能力的数据源（内置 stockdb 已声明；tdx 只有开高低收，不参与回填），并且只有带 PE 或 PB 的扩展行才算已覆盖。

外部策略须按输入顺序返回每个交易日一条目标仓位。`weight` 的范围为 0–1。第 `t` 日的仓位只能引用截至该日的行情，宿主用它计算下一交易日的收益，并生成模拟盘调仓预览。

本地示例位于 `examples/plugins/py_strategy/`。用本机插件配置将该目录设为 `dir`，将 `command` 设为 `[python, -I, main.py]`，并重启服务。启用后可在「策略回测 → 自定义可视化策略 → 策略执行方式」选择 Python 均线策略。通过插件管理页修改 `window`。示例使用 Python 标准库，使用 pandas 或 NumPy 的第三方实现可沿用同一协议。
