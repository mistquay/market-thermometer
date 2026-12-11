import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { api } from '../../api'
import type { IndustryHeat } from '../../api/types'
import { useVisibilityPoll } from '../../hooks/useVisibilityPoll'
import { quoteHash } from '../../quoteTargets'
import { InsufficientState, LoadingState } from '../../ui/StateViews'
import { clockText, heatColor, heatConclusion, moneyText, pctText } from './todayModel'
import { squarify } from './squarify'

const GROUP_HEAD = 16

/** 热力格上的字色：涨跌越大底色越深，深底用浅字。 */
function heatInk(pct: number): string {
  return Math.abs(pct) >= 0.012 ? 'var(--accent-ink)' : 'var(--ink)'
}

/**
 * 行业热力（方案 7.1 第 2 行中、7.3）：按通达信行业分组，面积 = 成交额，颜色 = 涨跌（红涨绿跌，±3% 封顶）；
 * 行业块内再按个股成交额细分，悬停或聚焦看个股。可切“只看我的”。自写 squarify 布局，CSS 渲染，不用 ECharts。
 */
export function IndustryHeatPanel({ live, today, onFix }: { live: boolean; today: string; onFix: (domain: string) => void }) {
  const [mine, setMine] = useState(false)
  const [data, setData] = useState<IndustryHeat | null>(null)
  const [error, setError] = useState('')
  const box = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState({ w: 0, h: 0 })

  const load = useCallback(async () => {
    try {
      const next = await api.industryHeat(mine)
      setData(next)
      setError('')
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }, [mine])
  useEffect(() => { void load() }, [load])
  // 交易时段 60 秒一次（与全市场扫描同频）；还在扫描时 10 秒后再看一次。
  useVisibilityPoll(() => load(), data && !data.available && !data.fix ? 10_000 : live ? 60_000 : null, { key: mine ? 1 : 0 })

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const measure = () => setSize({ w: el.clientWidth, h: el.clientHeight })
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [data?.available])

  const groups = data?.available ? data.groups : []
  const concl = heatConclusion(groups)
  const tiles = squarify(groups.map((g) => ({ weight: g.amount, item: g })), size.w, size.h)
  return (
    <section className="panel" aria-label="行业热力" data-ux-block="industry-heat">
      <div className="panel-head border-b border-[var(--line)]">
        <h2 className="m-0 text-base font-semibold">行业热力</h2>
        <span className="muted text-xs">面积 = 成交额 · 颜色 = 涨跌{data?.asOf ? ` · ${clockText(data.asOf, today)}` : ''}</span>
        <div className="ml-auto seg" role="group" aria-label="热力范围">
          <button type="button" aria-pressed={!mine} onClick={() => setMine(false)}>全部行业</button>
          <button type="button" aria-pressed={mine} onClick={() => setMine(true)}>只看我的</button>
        </div>
      </div>
      {data?.available ? <>
        <p className="today-concl">
          {concl.lead ? <><b>领涨</b>：{concl.lead}</> : '今天没有上涨的行业'}
          {concl.lag ? <>；<b>走弱</b>：{concl.lag}</> : '；没有下跌的行业'}。
        </p>
        <div ref={box} className="heat-box" role="img" aria-label="行业热力图：悬停或用 Tab 键查看个股涨跌与成交额">
          {tiles.map((t) => {
            const g = t.item
            const inner = Math.max(0, t.h - GROUP_HEAD)
            const cells = squarify(g.stocks.map((s) => ({ weight: s.amount, item: s })), t.w, inner)
            return (
              <div key={g.code} className="heat-grp" style={{ left: t.x, top: t.y, width: t.w, height: t.h, background: heatColor(g.pct) }}
                title={`${g.name} ${pctText(g.pct)}${g.estimated ? '（按成分股估算）' : ''} · 成交额 ${moneyText(g.amount)} · ${g.count} 只`}>
                {cells.map((c) => {
                  const s = c.item
                  const big = c.w > 44 && c.h > 26
                  return (
                    <a key={s.code} className={`heat-cell ${s.mine ? 'mine' : ''}`} href={quoteHash({ kind: 'stock', code: s.code })}
                      style={{ left: c.x, top: GROUP_HEAD + c.y, width: c.w, height: c.h, background: heatColor(s.pct), color: heatInk(s.pct) }}
                      title={`${s.name || s.code} ${s.code} · ${pctText(s.pct)} · 成交额 ${moneyText(s.amount)} · ${g.name}`}
                      aria-label={`${s.name || s.code} ${s.code}，${pctText(s.pct)}，成交额 ${moneyText(s.amount)}`}>
                      {big && <><b>{s.name || s.code}</b><span className="mono">{pctText(s.pct, 1)}</span></>}
                    </a>
                  )
                })}
                <div className="heat-grp-h">{g.name} {pctText(g.pct, 1)}</div>
              </div>
            )
          })}
        </div>
        <div className="heat-legend" aria-hidden="true">
          −3%{[-0.03, -0.015, 0, 0.015, 0.03].map((p) => <i key={p} style={{ background: heatColor(p) }} />)}+3%
          <span className="ml-auto">★ 自选或持仓{data.boardsLive === false ? ' · 行业涨跌按成分股估算' : ''}</span>
        </div>
      </> : data ? <div className="p-3">
        <InsufficientState compact title={data.fix ? '行业热力暂时画不出' : '行业热力准备中'}
          missing={data.reason || '全市场行情还没扫完'}
          impact="看不到今天哪些行业领涨、哪些走弱"
          remedy={data.fix ? '同步通达信行业板块成分（约 3 分钟，后台进行）' : '全市场扫描每分钟一轮，扫完自动显示'}
          eta={data.fix ? '约 3 分钟' : '约 1 分钟'}
          action={data.fix ? { label: '同步行业板块', onClick: () => onFix('boards.industry') } : undefined} />
      </div> : error ? <p className="muted m-0 p-3 text-xs" role="alert">行业热力加载失败：{error}</p>
        : <LoadingState inline label="正在读取行业热力…" className="px-4 py-5" />}
    </section>
  )
}
