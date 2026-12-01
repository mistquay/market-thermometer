import { fmtNumber } from './fmt'
import { useCallback, useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { api, type FreshnessKey, type FreshnessReport, type FreshnessSettings, type JobStatus } from './api'
import { useToast } from './ui/Feedback'

const state: Record<FreshnessReport['domains'][number]['status'], { label: string; tone: string }> = {
  missing: { label: '待回填', tone: 'muted' }, lagging: { label: '数据滞后', tone: 'warn' }, partial: { label: '部分就绪', tone: 'warn' },
  fresh: { label: '已就绪', tone: 'ok' }, disabled: { label: '未启用', tone: 'muted' },
}
const number = (value: number) => value.toLocaleString('zh-CN')

export default function DataFreshness({ revision, running, onJob, onCore, onStocks, onDomains }: {
  revision: string; running: boolean; onJob: (job: JobStatus) => void; onCore: () => Promise<void>; onStocks: () => Promise<void>
  onDomains: (domains: FreshnessReport['domains']) => void
}) {
  const [data, setData] = useState<FreshnessReport>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [action, setAction] = useState<FreshnessKey | 'settings' | ''>('')
  const [watchCrypto, setWatchCrypto] = useState(false)
  const toast = useToast()
  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const report = await api.dataFreshness()
      setData(report)
      onDomains(report.domains)
    }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setLoading(false) }
  }, [onDomains])
  useEffect(() => { void refresh() }, [revision, refresh])
  useEffect(() => {
    if (!watchCrypto) return
    let stopped = false
    const timer = window.setInterval(() => {
      api.crypto().then((status) => {
        if (stopped || (status.configured && status.status.running)) return
        setWatchCrypto(false)
        void refresh()
      }, () => { if (!stopped) setWatchCrypto(false) })
    }, 2500)
    return () => { stopped = true; window.clearInterval(timer) }
  }, [watchCrypto, refresh])

  const repair = async (key: FreshnessKey) => {
    setError('')
    setAction(key)
    try {
      switch (key) {
        case 'core': await onCore(); break
        case 'stocks': await onStocks(); break
        case 'fundamentals': onJob(await api.syncFundamentals()); break
        case 'cn-indices': case 'global-indices': onJob(await api.startIndexWarmup(key)); break
        case 'crypto': await api.syncCrypto(); setWatchCrypto(true); toast.info('已启动加密行情同步'); break
      }
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setAction('') }
  }
  const updateSettings = async (patch: Partial<FreshnessSettings>) => {
    setError('')
    setAction('settings')
    try {
      const settings = await api.saveFreshnessSettings(patch)
      setData((current) => current ? { ...current, settings } : current)
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setAction('') }
  }

  return <section className="panel overflow-hidden" aria-label="数据健康总览">
    <div className="panel-head flex-wrap border-b border-[var(--line)]">
      <h2 className="m-0 text-sm font-semibold">数据健康总览</h2>
      <button type="button" className="btn btn-ghost ml-auto" disabled={loading} onClick={refresh}><RefreshCw className="h-3.5 w-3.5" aria-hidden />刷新状态</button>
    </div>
    {error && <p className="error m-3" role="alert">{error}</p>}
    {!data && loading && <p className="muted mx-4 text-sm" role="status">正在核对本地数据…</p>}
    {data && <>
      <div className="grid gap-px bg-[var(--line)] sm:grid-cols-2 xl:grid-cols-3">
        {data.domains.map((domain) => {
          const info = state[domain.status]
          const coverage = domain.total ? fmtNumber(100 * domain.covered / domain.total,0) : null
          return <article key={domain.key} className="grid content-start gap-2 bg-[var(--panel)] p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="m-0 text-sm font-semibold">{domain.name}</h3>
              <span className={`tag tag-${info.tone}`}>{info.label}</span>
            </div>
            <dl className="m-0 grid grid-cols-2 gap-2 text-xs">
              <div><dt className="muted">最新数据</dt><dd className="m-0 mono">{domain.latest || '—'}</dd></div>
              <div><dt className="muted">已有覆盖</dt><dd className="m-0 mono">{coverage === null ? '—' : `${coverage}% · ${number(domain.covered)} / ${number(domain.total)}`}</dd></div>
            </dl>
            {domain.total > 0 && <p className="muted m-0 text-xs">就绪 {number(domain.current)} / {number(domain.total)}{domain.expected ? ` · 检查日期 ${domain.expected}` : ''}</p>}
            {domain.detail && <p className="muted m-0 text-xs">{domain.detail}</p>}
            <div className="mt-1">
              {domain.status === 'disabled' ? <a className="btn btn-ghost" href="#/plugins">配置数据源</a> : <button type="button" className="btn" aria-label={`补齐${domain.name}`}
                disabled={running || !!action || (domain.key === 'crypto' && watchCrypto)} onClick={() => void repair(domain.key)}>
                {domain.key === 'crypto' && watchCrypto ? '同步中…' : '补齐数据'}
              </button>}
            </div>
          </article>
        })}
      </div>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-[var(--line)] px-4 py-3 text-xs">
        <label className="flex items-center gap-2"><input type="checkbox" checked={data.settings.prewarmIndices} disabled={!!action} onChange={(e) => void updateSettings({ prewarmIndices: e.target.checked })} />收盘预热指数和估值雷达</label>
        <label className="flex items-center gap-2"><input type="checkbox" checked={data.settings.weeklyFundamentals} disabled={!!action} onChange={(e) => void updateSettings({ weeklyFundamentals: e.target.checked })} />周末检查财报及分红</label>
        <label className="flex items-center gap-2"><input type="checkbox" checked={data.settings.firstBackfill} disabled={!!action} onChange={(e) => void updateSettings({ firstBackfill: e.target.checked })} />盘后自动首次回填缺失财报与海外指数</label>
        <label className="flex items-center gap-2">
          <span>全市场个股同步</span>
          <select value={data.settings.fullStocksMode} disabled={!!action} onChange={(e) => void updateSettings({ fullStocksMode: e.target.value === 'manual' ? 'manual' : 'delayed' })}>
            <option value="delayed">盘后延迟 90 秒</option>
            <option value="manual">仅手动</option>
          </select>
        </label>
      </div>
    </>}
  </section>
}
