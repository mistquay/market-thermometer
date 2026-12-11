import { parsePrefill } from './multiFactor'

// 多策略组合在研究区（#/research/combo），不再是回测工作台。
export type Workbench = 'thermo' | 'custom' | 'rotation' | 'multifactor'

export function readBacktestRoute() {
  const query = new URLSearchParams(location.hash.split('?')[1])
  const tab = query.get('workbench')
  const workbench: Workbench = tab === 'custom' || tab === 'rotation' || tab === 'multifactor' ? tab : 'thermo'
  const id = Number(query.get('strategy'))
  const strategyId = Number.isSafeInteger(id) && id > 0 ? id : undefined
  const pool = workbench === 'rotation' ? [...new Set((query.get('universe') ?? '').split(',').filter(code => /^\d{6}$/.test(code)))].slice(0, 12) : []
  const mf = workbench === 'multifactor' ? parsePrefill(query.get('mf')) : undefined
  return { workbench, strategyId, pool: pool.length > 1 ? pool : undefined, mf }
}
