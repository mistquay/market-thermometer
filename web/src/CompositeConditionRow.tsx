import type { CompositeCondition, CompositeMetric } from './api'
import { metricMeta, metricOptions, normalizeCondition, OP_LABELS } from './compositeConditions.mjs'

const inputClass = 'rounded-md border border-[var(--line-strong)] bg-[var(--bg-subtle)] px-2.5 py-1.5 text-sm text-[var(--ink)]'
const compositeKinds = { stock: 'A 股', fund: '场内 ETF', crypto: '加密交易对', index: '指数' } as const

// 复合告警的一行条件：类别 / 代码 / 指标 / 比较符 / 阈值（新闻条件为重要度档位 + 回看窗口）。
export default function CompositeConditionRow({ condition, onChange, onRemove, canRemove }: { condition: CompositeCondition; onChange: (next: CompositeCondition) => void; onRemove: () => void; canRemove: boolean }) {
  const meta = metricMeta(condition.metric)
  const set = (patch: Partial<CompositeCondition>) => onChange(normalizeCondition({ ...condition, ...patch }))
  return (
    <div className="grid min-w-0 gap-2 rounded border border-[var(--line)] p-2 sm:grid-cols-[minmax(0,7fr)_minmax(0,7fr)_minmax(0,9fr)_minmax(0,5fr)_minmax(0,6fr)_auto] [&_input]:min-w-0 [&_select]:min-w-0">
      <select className={inputClass} aria-label="标的类别" value={condition.kind} onChange={(e) => set({ kind: e.target.value as CompositeCondition['kind'] })}>
        {Object.entries(compositeKinds).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
      <input className={inputClass} placeholder="代码" value={condition.code} onChange={(e) => onChange({ ...condition, code: e.target.value })} />
      <select className={inputClass} aria-label="指标" value={condition.metric} onChange={(e) => set({ metric: e.target.value as CompositeMetric })}>
        {metricOptions(condition).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
      <select className={inputClass} aria-label="比较符" value={condition.op} onChange={(e) => set({ op: e.target.value as CompositeCondition['op'] })}>
        {meta.ops.map((op) => <option key={op} value={op}>{OP_LABELS[op]}</option>)}
      </select>
      {meta.thresholds ? (
        <select className={inputClass} aria-label="阈值" value={condition.threshold} onChange={(e) => set({ threshold: Number(e.target.value) })}>
          {meta.thresholds.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      ) : (
        <input className={inputClass} aria-label="阈值" type="number" step="any" value={condition.threshold} onChange={(e) => onChange({ ...condition, threshold: Number(e.target.value) })} />
      )}
      <button type="button" className="btn btn-ghost" disabled={!canRemove} onClick={onRemove}>删除</button>
      {meta.window && (
        <label className="flex items-center gap-2 text-xs text-[var(--ink-2)] sm:col-span-6">
          回看窗口
          <input className={`${inputClass} w-20`} type="number" min={1} max={168} value={condition.windowHours ?? 24}
            onChange={(e) => onChange({ ...condition, windowHours: Math.min(168, Math.max(1, Math.trunc(e.target.valueAsNumber || 24))) })} />
          小时 · 只查本地新闻库，收盘同步后评估；无关联新闻按重要度 0 处理
        </label>
      )}
      {meta.venue && (
        <label className="flex items-center gap-2 text-xs text-[var(--ink-2)] sm:col-span-6">
          永续交易所
          <select className={inputClass} aria-label="永续交易所" value={condition.venue ?? ''} onChange={(e) => onChange({ ...condition, venue: e.target.value || undefined })}>
            <option value="">默认（永续配置中的第一个）</option>
            <option value="okx">OKX</option>
            <option value="binance">币安</option>
          </select>
          代码用统一写法（如 BTCUSDT）
        </label>
      )}
      {meta.note && <p className="muted m-0 text-xs sm:col-span-6">{meta.note}</p>}
    </div>
  )
}
