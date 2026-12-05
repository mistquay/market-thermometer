import { useCallback, useEffect, useState } from 'react'
import { ShieldAlert, ShieldCheck } from 'lucide-react'
import { api, ApiError, type SimRiskRules } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import { EMPTY_RISK_RULES, formatCodeList, parseCodeList, riskSummary } from './simRisk.mjs'

type Draft = { maxDailyBuy: string; maxPositionPct: string; maxDailyOrders: string; whitelist: string; blacklist: string; rejectST: boolean }

const toDraft = (r: SimRiskRules): Draft => ({
  maxDailyBuy: r.maxDailyBuy ? String(r.maxDailyBuy) : '',
  maxPositionPct: r.maxPositionPct ? String(r.maxPositionPct) : '',
  maxDailyOrders: r.maxDailyOrders ? String(r.maxDailyOrders) : '',
  whitelist: formatCodeList(r.whitelist),
  blacklist: formatCodeList(r.blacklist),
  rejectST: r.rejectST,
})

// 模拟盘全局核心风控：所有账户的手工下单、组合调仓与策略跟单都经后端 sim.Checkers 强制校验。
export default function SimRiskPanel() {
  const [rules, setRules] = useState<SimRiskRules | null>(null)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const confirm = useConfirm()
  const toast = useToast()

  const load = useCallback(() => api.simRisk().then((r) => { setRules(r); setError('') }, (e: Error) => setError(e.message)), [])
  useEffect(() => { load() }, [load])

  const toggleHalt = async () => {
    if (!rules) return
    const halting = !rules.halted
    const ok = await confirm({
      title: halting ? '开启全局熔断' : '解除全局熔断',
      message: halting
        ? '开启后所有模拟账户立即暂停买入与自动跟单（含策略提案确认），人工卖出降仓仍然允许。确定开启？'
        : '解除后恢复正常下单与自动跟单。确定解除？',
      confirmText: halting ? '开启熔断' : '解除熔断',
      danger: halting,
    })
    if (!ok) return
    setBusy(true)
    try {
      setRules(await api.simHalt(halting, halting ? '手动一键熔断' : ''))
      toast.success(halting ? '已开启全局熔断' : '已解除全局熔断')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  const save = async () => {
    if (!rules || !draft) return
    const white = parseCodeList(draft.whitelist)
    const black = parseCodeList(draft.blacklist)
    const bad = [...white.invalid, ...black.invalid]
    if (bad.length) { setError(`名单中不是 6 位代码：${bad.join('、')}`); return }
    const num = (s: string) => (s.trim() === '' ? 0 : Number(s))
    const next: SimRiskRules = { ...rules, maxDailyBuy: num(draft.maxDailyBuy), maxPositionPct: num(draft.maxPositionPct),
      maxDailyOrders: Math.trunc(num(draft.maxDailyOrders)), whitelist: white.codes, blacklist: black.codes, rejectST: draft.rejectST }
    if (![next.maxDailyBuy, next.maxPositionPct, next.maxDailyOrders].every((x) => Number.isFinite(x) && x >= 0) || next.maxPositionPct > 100) {
      setError('限额须为非负数，持仓占比须在 0–100 之间')
      return
    }
    setBusy(true)
    try {
      setRules(await api.saveSimRisk(next))
      setDraft(null)
      toast.success('风控规则已保存，对所有模拟账户立即生效')
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  const summary = riskSummary(rules ?? EMPTY_RISK_RULES)
  return (
    <section className={`panel space-y-2 p-3 ${rules?.halted ? 'border-[var(--bad)]' : ''}`} aria-label="模拟盘核心风控">
      <div className="flex flex-wrap items-center gap-2">
        {rules?.halted ? <ShieldAlert className="h-4 w-4 text-[var(--bad)]" /> : <ShieldCheck className="h-4 w-4 text-[var(--ok)]" />}
        <strong>核心风控</strong>
        <span className="muted small">全局生效，手工、调仓与策略跟单均强制校验，不可绕过</span>
        <span style={{ flex: 1 }} />
        {rules && !draft && <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => setDraft(toDraft(rules))}>编辑规则</button>}
        {rules && <button type="button" title="模拟盘全局熔断开关" disabled={busy} onClick={toggleHalt}
          className={rules.halted ? 'btn border-[var(--bad)] bg-[var(--bad)] text-white hover:opacity-90' : 'btn text-[var(--warn)]'}>
          <ShieldAlert className="h-3.5 w-3.5" />
          {rules.halted ? '全局熔断中 · 点击解除' : '一键熔断'}
        </button>}
      </div>
      {error && <div className="error" role="alert" onClick={() => setError('')}>{error}</div>}
      {rules?.halted && <div className="notice" role="status">
        已于 {rules.haltedAt || '—'} 开启全局熔断：拒绝一切买入委托与自动跟单，人工卖出（含人工确认的组合调仓卖出）仍可执行，便于止损降仓。被拦截的委托写入审计日志。
      </div>}
      {!draft && <div className="flex flex-wrap gap-1.5 small">
        {summary.length ? summary.map((s) => <span key={s} className="tag tag-muted">{s}</span>) : <span className="muted">未设置额外限额（仍执行资金、可卖数量、整手与单笔上限等基础检查）</span>}
      </div>}
      {draft && <div className="space-y-2">
        <div className="form-grid">
          <label className="field"><span>单日买入金额上限（元，0 不限）</span><input className="input mono" inputMode="decimal" value={draft.maxDailyBuy} onChange={(e) => setDraft({ ...draft, maxDailyBuy: e.target.value })} /></label>
          <label className="field"><span>单标的持仓占比上限（%，0 不限）</span><input className="input mono" inputMode="decimal" value={draft.maxPositionPct} onChange={(e) => setDraft({ ...draft, maxPositionPct: e.target.value })} /></label>
          <label className="field"><span>单日委托笔数上限（0 不限）</span><input className="input mono" inputMode="numeric" value={draft.maxDailyOrders} onChange={(e) => setDraft({ ...draft, maxDailyOrders: e.target.value })} /></label>
          <label className="field"><span>白名单（非空时只能买入名单内证券）</span><textarea className="input mono" rows={2} value={draft.whitelist} onChange={(e) => setDraft({ ...draft, whitelist: e.target.value })} placeholder="如 510300, 600519" /></label>
          <label className="field"><span>黑名单（禁止买入，卖出不受限）</span><textarea className="input mono" rows={2} value={draft.blacklist} onChange={(e) => setDraft({ ...draft, blacklist: e.target.value })} /></label>
          <label className="field flex-row items-center gap-2"><input type="checkbox" checked={draft.rejectST} onChange={(e) => setDraft({ ...draft, rejectST: e.target.checked })} /><span>禁止买入 ST / *ST / 退市整理股</span></label>
        </div>
        <div className="flex gap-2">
          <button type="button" className="btn btn-primary" disabled={busy} onClick={save}>保存规则</button>
          <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => setDraft(null)}>取消</button>
        </div>
      </div>}
    </section>
  )
}
