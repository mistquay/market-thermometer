import { useCallback, useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { api, type FactorResearchResp } from '../../api'
import FactorResearchPanel from '../../FactorResearchPanel'
import { ErrorState, LoadingState } from '../../ui/StateViews'
import { pageHref } from '../../navigationModel'

/**
 * V16：研究区“因子研究”（#/research/factors）。进入即计算（服务端有缓存），结果面板复用选股页的 FactorResearchPanel，
 * 面板先给一句话结论与强弱图（V13），原表折叠为“明细”；样本不足时给出“缺什么 · 怎么补”。选股页的因子研究 tab 已移到这里。
 */
export default function FactorsPage() {
  const [research, setResearch] = useState<FactorResearchResp | null>(null)
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(() => {
    setBusy(true)
    setError('')
    api.factorResearch().then(setResearch, (e: unknown) => setError(e instanceof Error ? e.message : String(e))).finally(() => setBusy(false))
  }, [])

  useEffect(() => { load() }, [load])

  return (
    <div className="page" data-ux-block="factor-research">
      <div className="page-head">
        <div>
          <h1 className="m-0">因子研究</h1>
          <p className="sub mt-1">
            按月检验估值、动量、质量等选股因子能不能挑出跑赢的股票。Rank IC 是因子排名和下个月涨幅排名的相关程度：越大越管用，一般 0.03 以上才算有点用；IR 越高说明效果越稳定。
          </p>
        </div>
        <div className="actions">
          <a className="btn btn-ghost no-underline" href={pageHref('screener')}>用因子选股</a>
          <button type="button" className="btn" disabled={busy} onClick={load}>
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin motion-reduce:animate-none' : ''}`} aria-hidden />
            刷新结果
          </button>
        </div>
      </div>
      {error
        ? <ErrorState title="因子研究计算失败" error={error} onRetry={load} />
        : busy && !research
          ? <section className="panel"><LoadingState inline className="px-4 py-5" label="正在逐月统计全市场股票的因子表现，全市场数据多时首次计算可能要一两分钟；算完会缓存，再打开很快。" /></section>
          : research && <FactorResearchPanel research={research} />}
    </div>
  )
}
