import { useState } from 'react'
import { api } from '../../api'
import type { NewsAIResp, NewsItemWithAI, NewsTodayTop } from '../../api/types'
import { useVisibilityPoll } from '../../hooks/useVisibilityPoll'
import { importanceLabel } from '../../notifyRules'
import { pageHref } from '../../navigationModel'
import { HelpTip } from '../../ui/HelpTip'
import { SecName } from '../../ui/SecName'
import { hashHref } from '../../ui/stateViewsModel'
import { isDirectional, todayTopLine, trackShort } from './newsAIModel'

/**
 * v4 P10“今天与你有关的 3 件事”：规则排序（重要度 → 未读 → 有方向判断 → 时间）取前 3 条与自选、持仓有关的资讯，
 * 每条一句话（有 AI 摘要用摘要，没有用标题）。排序不调用模型；方向旁紧跟战绩或“尚无战绩”，不配色。
 */
export function TodayTopStrip({ ai, onOpen }: { ai: NewsAIResp | null; onOpen: (item: NewsItemWithAI) => void }) {
  const [data, setData] = useState<NewsTodayTop | null>(null)
  const [failed, setFailed] = useState(false)
  useVisibilityPoll(async ctx => {
    try {
      const next = await api.newsTodayTop()
      if (ctx.active()) { setData(next); setFailed(false) }
    } catch {
      if (ctx.active()) setFailed(true)
    }
  }, 120_000, { immediate: true })

  const status = ai ?? data?.ai ?? null
  return (
    <section className="panel news-top" data-ux-block="news-today-top" data-help-key="news-today-top" aria-label="今天与你有关的 3 件事">
      <header className="news-top-head">
        <strong>今天与你有关的 3 件事</strong>
        <span className="muted text-[11px]">{data ? `按重要度、没读过的优先 · 今天与你有关的共 ${data.total} 件` : '自选和持仓相关的资讯，按重要度挑 3 件'}</span>
        <HelpTip helpKey="news-today-top" label="今天与你有关的 3 件事" className="ml-auto" />
      </header>
      {!data ? (
        <p className="muted m-0 px-3 pb-2.5 text-xs">{failed ? '暂时读不到，稍后自动重试。' : '正在挑选…'}</p>
      ) : data.watching === 0 ? (
        <p className="muted m-0 px-3 pb-2.5 text-xs">还没有自选和持仓，这里没法挑出“与你有关”的资讯。<a href={hashHref(pageHref('quote'))}>去自选与看盘添加自选 →</a></p>
      ) : data.items.length === 0 ? (
        <p className="muted m-0 px-3 pb-2.5 text-xs">今天还没有和你的自选、持仓有关的资讯。有新消息会出现在这里，也会出现在左侧“与我相关”。</p>
      ) : (
        <ol className="news-top-list">
          {data.items.map(item => {
            const line = todayTopLine(item, status)
            const codes = item.codes.filter(code => /^\d{6}$/.test(code)).slice(0, 2)
            const dir = line.mode === 'ai' && item.ai && isDirectional(item.ai.direction) ? item.ai.direction : ''
            return (
              <li key={item.id}>
                <button type="button" className="news-top-main" onClick={() => onOpen(item)}>
                  {item.importance > 0 && <span className={`tag mr-1.5 ${item.importance >= 3 ? 'tag-bad' : 'tag-warn'}`}>{importanceLabel(item.importance)}</span>}
                  <span className={item.read ? 'text-[var(--ink-2)]' : 'font-medium'}>{line.text}</span>
                </button>
                <span className="news-top-meta">
                  {codes.map(code => <SecName key={code} code={code} name={item.names?.[code]} />)}
                  {dir && <span className="tag tag-muted" title={ai?.track.basis}>AI 判断：{dir} · {trackShort(ai?.track)}</span>}
                  <span className="muted">{line.mode === 'ai' ? 'AI 摘要' : '规则摘要'}</span>
                </span>
              </li>
            )
          })}
        </ol>
      )}
      {status && !status.enabled && data && data.items.length > 0 && (
        <p className="muted m-0 border-t border-[var(--line)] px-3 py-1.5 text-[11px]">{status.reason}</p>
      )}
    </section>
  )
}
