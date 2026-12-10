import { fmtNumber } from './fmt'
import type { FactorResearchResp } from './api'
import { FACTOR_RESEARCH_IMPACT, FULL_MARKET_BACKFILL } from './insufficientCopy'
import { InsufficientState } from './ui/StateViews'
import { isInsufficient, lacksData } from './ui/stateViewsModel'
import { useFullMarketBackfill } from './useFullMarketBackfill'

type Factor = FactorResearchResp['factors'][number]

/**
 * 因子研究是否给不出结论：以后端 sufficient:false 为准；
 * 兜底守卫——即使后端没给标志，月数、Rank IC、IR 全为 0 的结果也按数据不足处理，不渲染“0 墙”。
 */
export function factorResearchInsufficient(research: FactorResearchResp): boolean {
  if (isInsufficient(research)) return true
  return lacksData<Factor>(research.factors, [(f) => f.months, (f) => f.rankIc, (f) => f.ir])
}

/** 各因子依赖的数据：价值与 PB 要个股 PE/PB，质量、红利、成长要财报（红利缺财报时用现金分红兜底）。 */
const FACTOR_NEEDS: Record<string, string> = {
  value: '个股估值（PE/PB）', pb: '个股估值（PE/PB）', quality: '财报', dividend: '财报与现金分红', growth: '财报',
}

/**
 * 整体样本够、但个别因子一个月都算不出（月数 0，通常是没回填个股估值或财报）时，
 * 这些因子不再逐行显示 0.000，而是合并成一句“缺什么”。
 */
export function missingFactorSentence(factors: readonly Factor[]): string {
  const missing = factors.filter((f) => f.months === 0)
  if (missing.length === 0) return ''
  const needs = [...new Set(missing.map((f) => FACTOR_NEEDS[f.key] ?? '相关数据'))]
  return `${missing.map((f) => f.label).join('、')} 暂时算不出：缺${needs.join('、')}`
}

/** 月度因子研究结果；样本不足时写清缺什么 · 影响什么 · 怎么补 · 预计多久，并给一键回填。 */
export default function FactorResearchPanel({ research }: { research: FactorResearchResp }) {
  const backfill = useFullMarketBackfill()
  const insufficient = factorResearchInsufficient(research)
  const readyFactors = research.factors.filter((f) => f.months > 0)
  const missingSentence = missingFactorSentence(research.factors)
  return <section className="panel overflow-hidden" aria-label="因子研究">
    <div className="panel-head"><strong>月度因子研究</strong><span className="muted text-xs">{research.from} 至 {research.to}{!insufficient && ` · 样本 ${research.samples.toLocaleString()} 行`}</span></div>
    {insufficient ? <div className="grid gap-2 p-3">
      <InsufficientState
        title="样本不足，因子研究暂时给不出结论"
        missing={research.reason || `样本只有 ${research.samples.toLocaleString()} 行，各因子的统计全部为 0`}
        impact={FACTOR_RESEARCH_IMPACT}
        remedy={FULL_MARKET_BACKFILL.remedy}
        eta={FULL_MARKET_BACKFILL.eta}
        action={backfill.action}
        secondary={{ label: '查看同步进度', href: '#/data' }}
      />
      {backfill.notice && <p className="muted m-0 text-xs" role="status">{backfill.notice}</p>}
    </div> : <div className="table-scroll"><table className="table static"><thead><tr><th>因子</th><th className="num">月数</th><th className="num">Rank IC</th><th className="num">IR</th><th className="num">换手</th><th>五分位组合净值（累计）</th><th>1–12 月衰减</th><th className="num">样本数</th></tr></thead><tbody>{readyFactors.map((factor) => <tr key={factor.key}><th scope="row">{factor.label}</th><td className="num mono">{factor.months}</td><td className="num mono">{fmtNumber(factor.rankIc, 3)}</td><td className="num mono">{fmtNumber(factor.ir, 2)}</td><td className="num mono">{fmtNumber(factor.turnover, 2)}</td><td className="mono text-xs">{factor.quintiles.map((value, index) => <span key={index} className="mr-2">Q{index + 1} {fmtNumber(value * 100, 1)}%</span>)}</td><td className="mono text-xs">{factor.decay.map((value, index) => <span key={index} className="mr-1">{index + 1}M:{fmtNumber(value * 100, 1)}%</span>)}</td><td className="num mono">{factor.sampleCount.toLocaleString()}</td></tr>)}</tbody></table></div>}
    {!insufficient && missingSentence && <p className="muted m-0 flex flex-wrap items-center gap-x-2 border-t border-[var(--line)] px-4 py-2 text-xs">
      <span>{missingSentence}。在「数据同步」回填个股 K 线与估值、同步财报与分红后会补上。</span>
      <a className="text-[var(--accent)] hover:underline" href="#/data">去数据同步</a>
    </p>}
  </section>
}
