import { useEffect, useState } from 'react'
import { Layers } from 'lucide-react'
import { api, ApiError, type MultiFactorProposal, type MultiFactorStrategy } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import { multiFactorHref } from './multiFactor'
import { AIScreenButton } from './ui/AIWorkflowButtons'
import { SecName } from './ui/SecName'
import { ErrorState } from './ui/StateViews'

// 从已保存的多因子方案生成当期目标持仓的调仓提案：预览 → 确认下单；确认时后端重新计算并核对确认码，
// 委托一律经过核心风控 sim.Checkers（含全局熔断、单日限额、持仓占比、黑白名单与 ST）。
export default function SimMultiFactorPanel({ accountId, onPlaced }: { accountId: number; onPlaced: () => void }) {
  const [items, setItems] = useState<MultiFactorStrategy[]>([])
  const [sid, setSid] = useState(0)
  const [proposal, setProposal] = useState<MultiFactorProposal | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const confirm = useConfirm()
  const toast = useToast()
  useEffect(() => {
    api.multiFactorStrategies().then((r) => { setItems(r.items); setSid((cur) => cur || r.items[0]?.id || 0) }, () => setItems([]))
  }, [])

  const preview = async () => {
    if (!sid) return
    setBusy(true)
    setError('')
    setProposal(null)
    try {
      setProposal(await api.simFromMultiFactor(accountId, sid))
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  const place = async () => {
    if (!proposal) return
    const ok = await confirm({ title: '按多因子方案调仓', message: `按 ${proposal.date} 截面提交 ${proposal.plan.orders.length} 笔委托（下一交易日收盘撮合）？`, confirmText: '确认下单' })
    if (!ok) return
    setBusy(true)
    setError('')
    try {
      const r = await api.simFromMultiFactor(accountId, sid, proposal.confirm)
      toast.success(`已提交 ${r.ids?.length ?? 0} 笔委托`)
      setProposal(null)
      onPlaced()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="panel space-y-2 p-3" aria-label="多因子方案调仓提案">
      <div className="flex flex-wrap items-center gap-2">
        <Layers className="h-4 w-4 text-[var(--accent)]" />
        <strong>多因子方案调仓</strong>
        <span className="muted small">用最新已收盘截面选股，生成把账户调到目标持仓的委托</span>
      </div>
      {items.length === 0 ? (
        <p className="muted m-0 text-xs">还没有保存的多因子方案，<a href={multiFactorHref()}>去策略回测 → 多因子截面</a> 回测并保存。</p>
      ) : (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select aria-label="多因子方案" value={sid} onChange={(e) => { setSid(Number(e.target.value)); setProposal(null) }}>
            {items.map((item) => <option key={item.id} value={item.id}>{item.name}（持股 {item.spec.topN}）</option>)}
          </select>
          <button type="button" className="btn" disabled={busy || !sid} onClick={() => void preview()}>{busy && !proposal ? '计算中…' : '生成调仓提案'}</button>
        </div>
      )}
      {error && <ErrorState error={error} />}
      {proposal && (
        <div className="space-y-2 text-xs">
          <div className="muted">截面 {proposal.date} · 候选 {proposal.universe} 只 · 入选 {proposal.picks.length} 只：{proposal.picks.map((p) => `${p.code} ${p.name}`).join('、')}</div>
          {proposal.plan.orders.length === 0 ? <div className="muted">账户已与目标持仓一致，无需调仓。</div> : (
            <div className="table-scroll"><table className="table static"><thead><tr><th>方向</th><th>证券</th><th className="num">数量</th><th>说明</th></tr></thead><tbody>
              {proposal.plan.orders.map((o, i) => (
                <tr key={`${o.code}-${i}`}>
                  <td className={o.side === 'buy' ? 'up' : 'down'}>{o.side === 'buy' ? '买入' : '卖出'}</td>
                  <td><SecName code={o.code} name={proposal.names[o.code]} /></td>
                  <td className="num mono">{o.qty.toLocaleString('zh-CN')}</td>
                  <td className="muted">{o.note}</td>
                </tr>
              ))}
            </tbody></table></div>
          )}
          {proposal.plan.orders.length > 0 && <div className="flex flex-wrap gap-2"><AIScreenButton orders={proposal.plan.orders} /><button type="button" className="btn btn-primary" disabled={busy} onClick={() => void place()}>确认下单</button></div>}
        </div>
      )}
    </section>
  )
}
