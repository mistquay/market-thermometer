import { parsePrefill } from './multiFactor'

// 多策略组合在研究区（#/research/combo），不再是回测工作台。
export type Workbench = 'thermo' | 'custom' | 'rotation' | 'multifactor'

/** v4 P12：自定义回测的预填标的（P13 命令面板“回测这只”生成 ?target=stock:600519）。 */
export type BacktestTarget = { kind: 'stock' | 'fund'; code: string }

/** 解析 ?target=<kind>:<6 位代码>；kind 只认 stock / fund，其余或格式不对返回 undefined。 */
export function parseBacktestTarget(raw: string | null | undefined): BacktestTarget | undefined {
  const m = /^(stock|fund):(\d{6})$/.exec((raw ?? '').trim())
  return m ? { kind: m[1] as BacktestTarget['kind'], code: m[2] } : undefined
}

/** 从 hash 的查询串（? 后面的部分）解析回测页的进入参数；带合法 target 而没写 workbench 时进自定义回测。 */
export function parseBacktestQuery(search: string) {
  const query = new URLSearchParams(search)
  const tab = query.get('workbench')
  const target = parseBacktestTarget(query.get('target'))
  const workbench: Workbench = tab === 'custom' || tab === 'rotation' || tab === 'multifactor' ? tab : !tab && target ? 'custom' : 'thermo'
  const id = Number(query.get('strategy'))
  const strategyId = Number.isSafeInteger(id) && id > 0 ? id : undefined
  const pool = workbench === 'rotation' ? [...new Set((query.get('universe') ?? '').split(',').filter(code => /^\d{6}$/.test(code)))].slice(0, 12) : []
  const mf = workbench === 'multifactor' ? parsePrefill(query.get('mf')) : undefined
  return { workbench, strategyId, pool: pool.length > 1 ? pool : undefined, mf, target: workbench === 'custom' ? target : undefined }
}

export function readBacktestRoute() {
  return parseBacktestQuery(location.hash.split('?')[1] ?? '')
}
