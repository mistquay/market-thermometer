import { lazy, Suspense, useEffect, useState } from 'react'
import { PanelFallback } from './predictShared'
import { resolveHash } from './navigationModel'

// P9-B4：Predict 子页面按需懒加载，进入 Polymarket 首页时不再一并下载事件详情 / 模拟盘账户页。
const Home = lazy(() => import('./PredictHome'))
const EventDetail = lazy(() => import('./PredictEventDetail'))
const AccountPage = lazy(() => import('./PMSim').then((m) => ({ default: m.AccountPage })))

// V7：路由是 #/research/predict/<slug>（旧 #/predict/<slug> 仍可用），子路径由 resolveHash 统一解析。
const predictRest = () => { const r = resolveHash(location.hash); return r.page === 'predict' ? r.rest : [] }
const slugFromHash = () => predictRest()[0] ?? ''

export default function Predict() {
  const [slug, setSlug] = useState(slugFromHash)
  useEffect(() => { const on = () => setSlug(slugFromHash()); window.addEventListener('hashchange', on); return () => window.removeEventListener('hashchange', on) }, [])
  const rest = predictRest()
  const acctId = rest[0] === 'acct' && /^\d+$/.test(rest[1] ?? '') ? Number(rest[1]) : 0
  return (
    <Suspense fallback={<PanelFallback />}>
      {slug === 'acct' && acctId ? <AccountPage id={acctId} /> : slug ? <EventDetail key={slug} slug={slug} /> : <Home />}
    </Suspense>
  )
}
