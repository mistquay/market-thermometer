import { fmtNumber } from './fmt'
import { JOB_TEXT, jobETA, jobPhaseLabel } from './jobLabels'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { ArrowRight, Check, Database, Download, RefreshCw, Settings2, ShieldCheck } from 'lucide-react'
import { api, ApiError, type FreshnessReport, type JobStatus, type Metric, type Series, type SourceHealth } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import DataFreshness from './DataFreshness'

function previewPolyline(points: { value: number }[]) {
  if (points.length < 2) return ''
  const values = points.map((point) => point.value)
  const lo = Math.min(...values)
  const hi = Math.max(...values)
  const span = hi - lo || 1
  return values.map((value, index) => `${(index / (values.length - 1)) * 100},${100 - ((value - lo) / span) * 90 - 5}`).join(' ')
}

function HealthBadge({ m }: { m: Metric }) {
  if (m.derived) {
    return m.days > 0 ? <span className="tag tag-ok">自动更新正常</span> : <span className="tag tag-muted">待回填个股日线</span>
  }
  if ((m.route ?? []).length === 0) {
    return (
      <a href="#/plugins" onClick={(e) => e.stopPropagation()} className="tag tag-warn no-underline">
        去启用数据源插件 →
      </a>
    )
  }
  if (!m.days) return <span className="tag tag-muted">待首次同步</span>
  const behind = m.behindTradingDays ?? 0
  if (behind > 3) return <span className="tag tag-warn">落后 {behind} 个交易日</span>
  return <span className="tag tag-ok">最新</span>
}

const STATE_TEXT: Record<JobStatus['state'], string> = {
  running: '运行中',
  done: '已完成',
  partial: '部分完成',
  failed: '失败',
  canceled: '已取消',
}

export default function DataPage() {
  const [metrics, setMetrics] = useState<Metric[]>([])
  const [domains, setDomains] = useState<FreshnessReport['domains']>([])
  const [selected, setSelected] = useState<string>('')
  const [series, setSeries] = useState<Series | null>(null)
  const [job, setJob] = useState<JobStatus | null>(null)
  const [canceling, setCanceling] = useState(false)
  const [editingMetric, setEditingMetric] = useState<Metric | null>(null)
  const [primarySrc, setPrimarySrc] = useState('')
  const [backupSrc, setBackupSrc] = useState('')
  const [savingRoute, setSavingRoute] = useState(false)
  const [showProOps, setShowProOps] = useState(false)
  const [error, setError] = useState('')
  const [stocks, setStocks] = useState<Awaited<ReturnType<typeof api.stockStats>> | null>(null)
  const [sourceHealth, setSourceHealth] = useState<SourceHealth[]>([])
  const confirm = useConfirm()
  const toast = useToast()

  const loadStocks = useCallback(() => api.stockStats().then(setStocks, () => {}), [])

  const loadMetrics = useCallback(() => {
    api.metrics().then(
      (ms) => {
        setMetrics(ms)
        setSelected((cur) => cur || ms.find((m) => m.days > 0)?.id || ms[0]?.id || '')
      },
      (e) => setError(e.message),
    )
  }, [])

  useEffect(() => {
    loadMetrics()
    loadStocks()
    api.currentJob().then(setJob, () => {})
    api.sourceHealth().then((report) => setSourceHealth(report.items), () => {})
  }, [loadMetrics, loadStocks])

  useEffect(() => {
    if (!selected) return
    let stale = false
    api.series(selected).then(
      (s) => !stale && setSeries(s),
      (e) => setError(e.message),
    )
    return () => {
      stale = true
    }
  }, [selected])

  const running = job?.state === 'running'
  useEffect(() => {
    let active = true
    const t = setInterval(() => {
      api.currentJob().then(
        (j) => {
          if (!active) return
          setJob(j)
          if (running && j?.state !== 'running') {
            loadMetrics()
            loadStocks()
            setSelected((cur) => {
              if (cur) api.series(cur).then(setSeries, () => {})
              return cur
            })
          }
        },
        () => {},
      )
    }, running ? 1200 : 2500)
    return () => { active = false; clearInterval(t) }
  }, [running, loadMetrics, loadStocks])

  async function cancelCurrentJob(id: number) {
    setCanceling(true)
    setError('')
    try {
      await api.cancelJob(id)
      setJob(current => current?.id === id && current.state === 'running' ? { ...current, cancelRequested: true, cancelable: false } : current)
    } catch (e) { setError((e as Error).message) }
    finally { setCanceling(false) }
  }

  const openRouteEditor = (m: Metric, e: React.MouseEvent) => {
    e.stopPropagation()
    const avail = m.availableSources ?? []
    setPrimarySrc(m.route[0] ?? avail[0]?.name ?? '')
    setBackupSrc(m.route[1] ?? '')
    setEditingMetric(m)
  }

  const saveRoute = async () => {
    if (!editingMetric) return
    setSavingRoute(true)
    try {
      const nextRoute = [primarySrc, backupSrc].filter((x, idx, arr) => x && arr.indexOf(x) === idx)
      await api.saveMetricRoute(editingMetric.id, nextRoute)
      toast.success(`已更新「${editingMetric.name}」的数据来源`)
      setEditingMetric(null)
      loadMetrics()
      if (selected === editingMetric.id) {
        api.series(editingMetric.id).then(setSeries, () => {})
      }
    } catch (e) {
      toast.error(e instanceof ApiError ? e.message : String(e))
    } finally {
      setSavingRoute(false)
    }
  }

  async function startBreadth() {
    const ok = await confirm({
      title: '回填全市场日线与市场广度',
      message: '将从已启用的个股数据源插件拉取全部 A 股历史日线并计算每日站上 200 日均线的股票占比。期间可以离开本页面，确定开始？',
      confirmText: '开始回填',
    })
    if (!ok) return
    setError('')
    try {
      setJob(await api.startBreadth(true))
      toast.info('已启动市场广度回填任务')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  async function startExt() {
    const ok = await confirm({
      title: '回填个股 K 线与估值扩展字段',
      message: '将通过本地 StockDB 插件回填 2015 年以来 A 股的开高低收、成交量与 PE / PB 估值数据，供选股器与个股估值分位使用。确定开始？',
      confirmText: '开始回填',
    })
    if (!ok) return
    setError('')
    try {
      setJob(await api.startExtBackfill())
      toast.info('已启动扩展字段回填任务')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  async function startSync(full = false) {
    if (full) {
      const ok = await confirm({
        title: '全量重新回填历史数据',
        message: '将从回填起始日期重新拉取全部市场指标，确定继续？',
        confirmText: '开始全量回填',
      })
      if (!ok) return
    }
    setError('')
    try {
      setJob(await (full ? api.startSync(true) : api.startSyncFast()))
      toast.info(full ? '已启动全量回填任务' : '正在刷新首页与自选…')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  async function syncStocksIncremental() {
    setError('')
    try {
      setJob(await api.startBreadth(false))
      toast.info('已启动全市场个股日线与广度增量同步（当日已更新标的自动跳过）')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    }
  }

  const current = metrics.find((m) => m.id === selected)
  const healthy = domains.filter((domain) => domain.status === 'fresh').length

  const currentJobLabel = useMemo(() => {
    if (!job?.current) return ''
    if (job.current === 'score') return '正在重算市场温度与信号'
    if (job.current === 'stocks') return job.phase === 'watchlist' ? '正在更新自选、持仓与核心 ETF' : '正在同步全市场日线'
    return metrics.find((x) => x.id === job.current)?.name ?? job.current
  }, [job?.current, job?.phase, metrics])

  return (
    <div className="page">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="m-0">数据同步中心</h1>
            {domains.length > 0 && (
              <span className={`tag ${healthy === domains.length ? 'tag-ok' : 'tag-warn'}`}>
                {healthy} / {domains.length} 数据域就绪
              </span>
            )}
          </div>
          <p className="sub mt-1">
            极速刷新更新大盘温度、自选、模拟盘标的和核心 ETF。全市场日线与广度在后台增量同步，自动跳过已更新标的。
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="seg">
            <a href="#/data" className="on px-3 py-1.5 text-xs font-medium no-underline text-[var(--accent)]">数据同步</a>
            <a href="#/quality" className="px-3 py-1.5 text-xs no-underline text-[var(--ink-2)] hover:text-[var(--ink)]">健康诊断</a>
          </div>
          <button type="button" className="btn" onClick={() => setShowProOps((v) => !v)}>
            {showProOps ? '收起低频回填' : '更多回填工具'}
          </button>
          <button type="button" className="btn" disabled={running} onClick={syncStocksIncremental} title="增量更新全市场个股与 ETF 日线并重算 200 日均线广度（已更新至今日的自动跳过）">
            <Database className="h-3.5 w-3.5" />
            后台同步全市场个股
          </button>
          <button type="button" className="btn btn-primary" disabled={running} onClick={() => startSync()}>
            <RefreshCw className={`h-3.5 w-3.5 ${running ? 'animate-spin' : ''}`} />
            {running ? '正在同步…' : '刷新首页与自选（极速）'}
          </button>
        </div>
      </div>

      <DataFreshness revision={`${job?.id ?? 0}:${job?.state ?? ''}`} running={!!running} onJob={setJob} onDomains={setDomains}
        onCore={() => startSync()} onStocks={syncStocksIncremental} />

      <section className="panel overflow-hidden" aria-label="数据源健康">
        <div className="panel-head flex-wrap">
          <strong>数据源健康</strong>
          <span className="muted text-xs">仅统计当前进程通过统一 HTTP 客户端发出的真实请求</span>
          <button type="button" className="btn btn-ghost ml-auto text-xs" onClick={() => api.sourceHealth().then((report) => setSourceHealth(report.items), () => {})}>刷新</button>
        </div>
        {sourceHealth.length === 0 ? <div className="empty py-8">暂无请求样本</div> : <div className="table-scroll"><table className="table static"><thead><tr><th>主机</th><th className="num">请求</th><th className="num">成功率</th><th className="num">403 / 501</th><th>最近延迟</th><th>最近状态</th></tr></thead><tbody>{sourceHealth.map((item) => <tr key={item.host}><td className="mono text-xs">{item.host}</td><td className="num mono">{item.requests}</td><td className="num mono">{item.requests ? fmtNumber(item.successes / item.requests * 100, 1) : '—'}%</td><td className="num mono">{item.forbidden} / {item.notImplemented}</td><td className="num mono">{item.lastMs} ms</td><td><span className={`tag ${item.lastStatus >= 200 && item.lastStatus < 300 ? 'tag-ok' : 'tag-warn'}`}>{item.lastStatus || '网络错误'}</span></td></tr>)}</tbody></table></div>}
      </section>

      {showProOps && (
        <section className="panel flex flex-wrap items-center justify-between gap-3 bg-[var(--bg-subtle)] px-5 py-3.5">
          <div className="text-xs text-[var(--ink-2)]">
            <strong className="text-[var(--ink)]">低频初始化 / 修复操作：</strong>首次搭建或更换历史数据源时按需运行一次即可，日常无需重复点击。
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" className="btn text-xs" disabled={running} onClick={startBreadth}>
              <Database className="h-3.5 w-3.5" />
              回填全市场广度
            </button>
            <button type="button" className="btn text-xs" disabled={running} onClick={startExt}>
              <Download className="h-3.5 w-3.5" />
              回填个股 K 线与估值
            </button>
            <button type="button" className="btn text-xs" disabled={running} onClick={() => startSync(true)}>
              全量重拉历史指标
            </button>
          </div>
        </section>
      )}

      {error && (
        <div className="error" role="alert">
          {error}
        </div>
      )}

      {job && (
        <section className="panel job">
          <div className="job-head">
            <strong>
              {JOB_TEXT[job.kind] ?? job.kind} #{job.id}
            </strong>
            <span className={`tag tag-${job.state === 'done' ? 'ok' : job.state === 'running' ? 'muted' : job.state === 'partial' ? 'warn' : 'bad'}`}>
              {job.cancelRequested ? '正在取消' : STATE_TEXT[job.state]}
            </span>
            <span className="muted">
              {jobPhaseLabel(job)} · {job.done}/{job.total}
              {currentJobLabel && ` · ${currentJobLabel}`}
              {jobETA(job) && ` · 本阶段剩余 ${jobETA(job)}`}
            </span>
            {job.startedAt && <time className="muted small" dateTime={job.startedAt}>开始于 {new Date(job.startedAt).toLocaleTimeString('zh-CN')}</time>}
            {job.cancelable && job.state === 'running' && <button type="button" className="btn" disabled={canceling} onClick={() => void cancelCurrentJob(job.id)}>{canceling ? '正在取消…' : '取消任务'}</button>}
          </div>
          <div className="progress" role="progressbar" aria-valuemin={0} aria-valuemax={job.total} aria-valuenow={job.done}>
            <div style={{ width: `${job.total ? (job.done / job.total) * 100 : 0}%` }} />
          </div>
          {job.log && job.log.length > 0 && <pre className="log">{job.log.join('\n')}</pre>}
        </section>
      )}

      {stocks && (
        <section className="panel flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
          <div className="text-xs">
            <strong className="text-sm text-[var(--ink)]">全市场个股与 ETF 本地行情库（DuckDB）</strong>
            <span className="ml-2 text-[var(--ink-2)]">当前数据源：{stocks.source || '尚未启用个股插件'}</span>
          </div>
          {stocks.stats.withBars === 0 ? (
            <div className="flex items-center gap-2 text-xs text-[var(--ink-2)]">
              <span>尚未拉取全市场个股日线</span>
              <button type="button" className="btn btn-ghost h-7 px-2.5 text-xs text-[var(--accent)]" disabled={running} onClick={startBreadth}>
                立即回填 →
              </button>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-3 text-xs mono text-[var(--ink-2)]">
              <span>股票 {stocks.stats.withBars.toLocaleString('zh-CN')} 只（含退市 {stocks.stats.delisted.toLocaleString('zh-CN')} 只）</span>
              <span>·</span>
              <span>场内基金 {stocks.stats.funds.toLocaleString('zh-CN')} 只</span>
              <span>·</span>
              <span>覆盖 {stocks.stats.first} ~ {stocks.stats.last}</span>
              <a href="#/quality" className="inline-flex items-center gap-1 font-sans text-[var(--accent)] no-underline hover:underline">
                <ShieldCheck className="h-3.5 w-3.5" />
                数据体检
              </a>
            </div>
          )}
        </section>
      )}

      {/* 核心指标列表（隐藏一切内部英文代码标识，支持可视化修改数据来源） */}
      <section className="panel overflow-hidden">
        <div className="table-scroll">
          <table className="table">
            <thead>
              <tr>
                <th>市场指标</th>
                <th>数据来源</th>
                <th>合并覆盖时间段</th>
                <th className="num">已存天数</th>
                <th>健康状态</th>
                <th className="num">来源设置</th>
              </tr>
            </thead>
            <tbody>
              {metrics.map((m) => {
                const primary = m.sources.find((source) => source.source === m.route[0])
                const shortPrimary = !m.derived && !!m.route[0] && m.days > 0 && (primary?.days ?? 0) / m.days < 0.05
                const labels = m.routeLabels ?? m.route ?? []
                return (
                  <tr
                    key={m.id}
                    className={m.id === selected ? 'selected' : ''}
                    onClick={() => setSelected(m.id)}
                    tabIndex={0}
                    onKeyDown={(e) => e.key === 'Enter' && setSelected(m.id)}
                  >
                    <td>
                      <div className="font-medium text-[var(--ink)]">{m.name}</div>
                      {m.note && <div className="mt-0.5 text-xs text-[var(--ink-3)]">{m.note}</div>}
                    </td>
                    <td>
                      {m.derived ? (
                        <span className="chip chip-on" title="由本地个股日线自动计算生成，无需外部插件">
                          本地自动计算
                        </span>
                      ) : labels.length === 0 ? (
                        <span className="text-xs text-[var(--ink-3)]">暂无可用插件</span>
                      ) : (
                        <div className="flex flex-wrap items-center gap-1">
                          {labels.map((lbl, idx) => (
                            <span key={`${m.id}-${idx}`} className=" inline-flex items-center gap-1">
                              {idx > 0 && <ArrowRight className="h-3 w-3 text-[var(--ink-3)]" />}
                              <span className={`chip ${idx === 0 ? 'chip-on' : ''}`} title={idx === 0 ? '优先主数据源' : '自动回退备用源'}>
                                {lbl}
                              </span>
                            </span>
                          ))}
                        </div>
                      )}
                      {shortPrimary && <p className="m-0 mt-1 text-xs muted">主源覆盖过短，建议切换来源</p>}
                      {m.sources.length > 0 && <details className="mt-1 text-xs" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                        <summary className="cursor-pointer muted">来源覆盖明细</summary>
                        <ul className="m-0 list-none p-0">
                          {m.sources.map((source) => <li key={source.source} className="mt-1">
                            {source.label} · {source.first} ~ {source.last} · {source.days.toLocaleString('zh-CN')} 天
                            {source.priority ? ` · 优先级 ${source.priority}` : ' · 仅供估算展示'}
                          </li>)}
                        </ul>
                      </details>}
                    </td>
                    <td className="mono text-xs">{m.days ? `${m.first} ~ ${m.last}` : '—'}</td>
                    <td className="num mono">{m.days ? m.days.toLocaleString('zh-CN') : '—'}</td>
                    <td>
                      <HealthBadge m={m} />
                    </td>
                    <td className="num">
                      {!m.derived && (m.availableSources?.length ?? 0) > 0 ? (
                        <button
                          type="button"
                          className="btn btn-ghost h-7 px-2.5 text-xs"
                          onClick={(e) => openRouteEditor(m, e)}
                        >
                          <Settings2 className="h-3.5 w-3.5" />
                          切换来源
                        </button>
                      ) : (
                        <span className="text-xs text-[var(--ink-3)]">—</span>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </section>

      {current && (
        <section className="panel">
          <div className="chart-head">
            <strong>{current.name} · 历史数据预览</strong>
            <span className="muted">
              {series?.source
                ? `数据来源：${series.sourceLabel || series.source} · 共 ${series.points.length.toLocaleString('zh-CN')} 个交易日`
                : '暂无本地数据'}
            </span>
          </div>
          {series && series.points.length > 0 ? (
            <div className="px-5 py-4" aria-label={`${current.name}历史数据预览`}>
              <svg viewBox="0 0 100 100" className="h-48 w-full" preserveAspectRatio="none" role="img">
                <polyline points={previewPolyline(series.points)} fill="none" stroke="var(--accent)" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
              </svg>
            </div>
          ) : (
            <div className="empty">该指标尚未同步数据，点击右上角「一键同步最新数据」即可拉取。</div>
          )}
        </section>
      )}

      {/* 可视化切换指标数据来源弹窗 */}
      {editingMetric && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs"
          onClick={() => setEditingMetric(null)}
        >
          <div
            className="w-full max-w-md rounded-2xl border border-[var(--line-strong)] bg-[var(--panel)] p-5 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="m-0 text-base font-semibold text-[var(--ink)]">设置「{editingMetric.name}」的数据来源</h3>
            <p className="mt-1 mb-4 text-xs text-[var(--ink-2)]">
              同步时优先请求主数据源；若主源网络超时或限流，系统会自动无缝切换到备用数据源。
            </p>

            <div className="space-y-3">
              <label className="field">
                <span>优先主数据源</span>
                <select value={primarySrc} onChange={(e) => setPrimarySrc(e.target.value)}>
                  {(editingMetric.availableSources ?? []).map((opt) => (
                    <option key={opt.name} value={opt.name}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </label>

              <label className="field">
                <span>自动回退备用源（可选）</span>
                <select value={backupSrc} onChange={(e) => setBackupSrc(e.target.value)}>
                  <option value="">不设置备用源</option>
                  {(editingMetric.availableSources ?? [])
                    .filter((opt) => opt.name !== primarySrc)
                    .map((opt) => (
                      <option key={opt.name} value={opt.name}>
                        {opt.label}
                      </option>
                    ))}
                </select>
              </label>
            </div>

            <div className="mt-5 flex justify-end gap-2">
              <button type="button" className="btn" onClick={() => setEditingMetric(null)}>
                取消
              </button>
              <button type="button" className="btn btn-primary" disabled={savingRoute || !primarySrc} onClick={saveRoute}>
                <Check className="h-3.5 w-3.5" />
                {savingRoute ? '保存中…' : '保存并立即生效'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
