import { useState } from 'react'
import { Power, SlidersHorizontal } from 'lucide-react'
import { api } from './api'
import { CryptoPerpPanel } from './CryptoPerpPanel'
import { panelVenue, perpEnableValue, perpInsightSubject, perpViewState } from './cryptoPerp'
import { useConfigPatch } from './hooks/useConfigPatch'
import { useVisibilityPoll } from './hooks/useVisibilityPoll'
import type { Market } from './marketPalette'
import { AIInsightCard } from './ui/AIInsight'
import { useToast } from './ui/Feedback'
import { HelpTip } from './ui/HelpTip'

// v4 P15：“永续与资金费率”页的主体（方案 7.8）：资金费率与多空比一句话解读 + 合约指标面板。
// 永续没开时不留空页：给“一键开启永续合约行情”（PATCH /api/config，即时生效、5 秒可撤销，随后立即同步一轮）。

/**
 * 请求同步一轮加密行情：正在同步时不重复请求（避免 409），返回 running，由调用方等这一轮结束再请求——
 * 正在跑的这一轮是开启永续之前拍下的配置，不含永续。
 */
export async function requestCryptoSync(): Promise<'started' | 'running'> {
  const st = await api.crypto()
  if (st.configured && st.status.running) return 'running'
  try { await api.syncCrypto() } catch { return 'running' } // 极少数情况下两次请求之间刚好开始了一轮
  return 'started'
}

export function CryptoPerpView({ symbol, perpEnabled, perpSymbols, perpVenues, pageVenue, market, onChanged, onOpenDrawer }: {
  symbol: string; perpEnabled: boolean; perpSymbols: string[]; perpVenues: string[]; pageVenue: string; market: Market
  onChanged: () => void; onOpenDrawer: () => void
}) {
  const state = perpViewState(symbol, perpEnabled, perpSymbols)
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const apply = useConfigPatch(() => onChanged())
  // 改了永续配置后要同步一轮；正在同步时等它结束再请求（每 5 秒看一次）。
  const [queued, setQueued] = useState(false)
  useVisibilityPoll(async () => {
    try { if (await requestCryptoSync() === 'started') { setQueued(false); onChanged() } } catch { /* 下次再试 */ }
  }, queued ? 5000 : null)

  const enable = async () => {
    setBusy(true)
    try {
      const cfg = (await api.appConfig()).config
      const raw = cfg.crypto?.perp
      if (await apply({ path: 'crypto.perp', value: perpEnableValue(raw), previous: { enabled: false }, undoValue: () => ({ enabled: false }), label: '加密永续合约行情' })) {
        if (await requestCryptoSync() === 'running') setQueued(true)
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
      onChanged()
    }
  }
  const addSymbol = async () => {
    setBusy(true)
    try {
      const next = [...perpSymbols, symbol]
      if (await apply({ path: 'crypto.perp.symbols', value: next, previous: perpSymbols, label: '永续监控品种', valueText: next.join('、') })) {
        if (await requestCryptoSync() === 'running') setQueued(true)
      }
    } finally {
      setBusy(false)
      onChanged()
    }
  }

  if (state !== 'ready') {
    return (
      <section className="panel flex flex-col items-center gap-3 px-6 py-10 text-center" data-ux-block="crypto-perp-setup" aria-label="开启永续合约行情">
        <div className="flex items-center gap-1.5 text-sm font-semibold text-[var(--ink)]">
          {state === 'off' ? '永续合约行情还没开启' : `${symbol} 还不在永续监控品种里`}
          <HelpTip helpKey="crypto-perp-setup" label="开启永续合约行情" />
        </div>
        <p className="m-0 max-w-lg text-xs leading-relaxed text-[var(--ink-2)]">
          {state === 'off'
            ? '开启后同步主流币种永续合约的资金费率、持仓量、多空账户比与基差（默认用 OKX，境内可直连），几分钟后这里就能看到“谁在付费、哪边更拥挤”。只做行情分析，不下单。'
            : '加进永续监控品种后，下一轮同步就有它的资金费率、持仓量与多空比。'}
        </p>
        <div className="flex flex-wrap items-center justify-center gap-2">
          <button type="button" className="btn btn-primary" disabled={busy || (state === 'symbol' && !symbol)} onClick={() => { void (state === 'off' ? enable() : addSymbol()) }}>
            <Power className="h-3.5 w-3.5" />
            {busy ? '正在开启…' : state === 'off' ? '开启永续合约行情' : `把 ${symbol} 加到永续品种`}
          </button>
          <button type="button" className="btn" onClick={onOpenDrawer}>
            <SlidersHorizontal className="h-3.5 w-3.5" />
            交易所与代理
          </button>
        </div>
      </section>
    )
  }

  const venue = panelVenue(pageVenue, perpVenues)
  return (
    <>
      {/* 引用悬停浮层是隐藏的绝对定位元素，靠右的引用会把窄屏页面撑出横向滚动；横向裁掉（ui/AIInsight 的问题已报给 P2）。 */}
      <div className="overflow-x-clip">
        <AIInsightCard kind="crypto_derivatives" subject={perpInsightSubject(symbol, venue)} title="资金费率与多空比说明了什么" />
      </div>
      <CryptoPerpPanel symbol={symbol} perpEnabled={perpEnabled} perpSymbols={perpSymbols} perpVenues={perpVenues} pageVenue={pageVenue} market={market} />
    </>
  )
}
