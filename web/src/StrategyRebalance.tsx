import { useState } from 'react'
import { api, type SimAccount, type SimStrategyInput, type SimStrategyPreview } from './api'
import { useConfirm, useToast } from './ui/Feedback'
import { AIScreenButton } from './ui/AIWorkflowButtons'
import { ErrorState } from './ui/StateViews'

export default function StrategyRebalance({ input }: { input: SimStrategyInput }) {
  const [accounts, setAccounts] = useState<SimAccount[] | null>(null)
  const [account, setAccount] = useState(0)
  const [preview, setPreview] = useState<SimStrategyPreview | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const confirm = useConfirm()
  const toast = useToast()

  const choose = async () => {
    setBusy(true)
    setError('')
    try {
      const response = await api.simAccounts()
      setAccounts(response.accounts ?? [])
      setAccount(response.accounts?.[0]?.id ?? 0)
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const load = async () => {
    setBusy(true)
    setError('')
    setPreview(null)
    try { setPreview(await api.previewSimStrategy(account, input)) }
    catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const submit = async () => {
    if (!preview || !await confirm({ title: '提交模拟盘调仓委托', message: `向「${accounts?.find((item) => item.id === account)?.name}」提交 ${preview.plan.orders.length} 笔预览委托？`, confirmText: '提交模拟委托' })) return
    setBusy(true)
    setError('')
    try {
      const result = await api.confirmSimStrategy(account, input, preview.confirm)
      toast.success(`已提交 ${result.ids.length} 笔模拟委托`)
      setPreview(null)
      setAccounts(null)
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); setPreview(null) }
    finally { setBusy(false) }
  }
  return <div className="grid gap-2 text-xs">
    {!accounts && <button type="button" className="btn justify-self-start" disabled={busy} onClick={choose}>带入模拟盘调仓</button>}
    {accounts && <div className="grid gap-2">
      {accounts.length > 0 ? <div className="flex flex-wrap items-end gap-2">
        <label className="grid gap-1">模拟账户<select value={account} disabled={busy} onChange={(e) => { setAccount(+e.target.value); setPreview(null) }}>
          {accounts.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select></label>
        <button type="button" className="btn" disabled={busy || !account} onClick={load}>预览调仓</button>
      </div> : <a href="#/sim">先创建模拟账户</a>}
      {preview && <div className="grid gap-2">
        <span className="muted">目标日期 {preview.date}</span>
        {preview.plan.orders.length ? <>
          <div className="table-scroll"><table className="table static">
            <thead><tr><th>代码</th><th>方向</th><th>数量</th></tr></thead>
            <tbody>{preview.plan.orders.map((order) => <tr key={`${order.code}-${order.side}`}><td>{order.code}</td><td>{order.side === 'buy' ? '买入' : '卖出'}</td><td>{order.qty.toLocaleString()}</td></tr>)}</tbody>
          </table></div>
          <div className="flex flex-wrap gap-2"><AIScreenButton orders={preview.plan.orders} /><button type="button" className="btn btn-primary" disabled={busy} onClick={submit}>确认并提交模拟委托</button></div>
        </> : <span>当前持仓无需调整</span>}
      </div>}
    </div>}
    {error && <ErrorState error={error} />}
  </div>
}
