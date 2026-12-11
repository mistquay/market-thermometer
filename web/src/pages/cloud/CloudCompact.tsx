import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '../../api'
import type { MarketCloud } from '../../api/types'
import { useVisibilityPoll } from '../../hooks/useVisibilityPoll'
import { pageHref } from '../../navigationModel'
import { HelpTip } from '../../ui/HelpTip'
import { LoadingState } from '../../ui/StateViews'
import { CloudMap, compactHint } from './CloudMap'
import { cloudStatus, decodeCloud, refreshText, type CloudHit } from './cloudModel'
import './cloud.css'

// v4 P6：云图小图（方案 7.1 末段、P8 首页“行业热力”的替代品）。同一引擎的 compact 模式：只画一级 + 二级、
// 每个二级行业最多 12 只、悬停只出一行提示（不出完整浮窗），右上角“全屏云图 →”。点个股进看盘，点一级标题去云图页。
// 本包不改首页（P8 负责挂上去）：<CloudMapCompact /> 自己取数、自己轮询。

export function CloudMapCompact({ height = 280, className = '' }: { height?: number; className?: string }) {
  const [data, setData] = useState<MarketCloud | null>(null)
  const [failed, setFailed] = useState(false)
  const [hit, setHit] = useState<CloudHit | null>(null)
  const seq = useRef(0)
  const load = useCallback(async () => {
    const my = ++seq.current
    try {
      const next = await api.marketCloud('all', 'mv')
      if (my === seq.current) { setData(next); setFailed(false) }
    } catch {
      if (my === seq.current) setFailed(true)
    }
  }, [])
  useEffect(() => { void load() }, [load])
  useVisibilityPoll(() => load(), data?.phase === 'trading' ? 60_000 : data && !data.available && !data.asOf ? 10_000 : null)
  const decoded = useMemo(() => (data?.available ? decodeCloud(data) : null), [data])
  const status = cloudStatus(data)
  const onPick = (h: CloudHit) => {
    if (h.kind === 'stock') location.hash = `#/watch/stock/${encodeURIComponent(h.code)}`
    else location.hash = pageHref('cloud')
  }
  return (
    <section className={`panel cloud-compact ${className}`} aria-label="云图（小图）" data-ux-block="cloud-compact">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">行业云图</h2>
        <span className="muted text-xs">面积 = 总市值 · 颜色 = 涨跌{data?.asOf ? ` · ${refreshText(data)}` : ''}</span>
        <HelpTip helpKey="cloud-compact" label="行业云图" />
        <a className="ml-auto text-xs text-[var(--accent)]" href={pageHref('cloud')}>全屏云图 →</a>
      </div>
      <div className="cloud-compact-stage" style={{ height }}>
        {decoded ? (
          <CloudMap data={decoded} compact onHover={(h) => setHit(h)} onPick={onPick}
            label={`行业云图小图：${decoded.groups.length} 个一级行业。打开全屏云图看个股详情。`} />
        ) : failed ? (
          <p className="cloud-state">云图暂时取不到，<a href={pageHref('cloud')}>打开全屏云图</a>重试</p>
        ) : (
          <LoadingState rows={3} label={status.kind === 'ok' ? '正在加载云图…' : status.text} />
        )}
      </div>
      <div className="cloud-compact-hint" role="status">{decoded && hit ? compactHint(decoded, hit) : '悬停看名称与涨跌，点个股进看盘'}</div>
    </section>
  )
}

export default CloudMapCompact
