import { lazy, Suspense, useEffect, useState } from 'react'
import { PanelFallback } from './predictShared'

// P9-B4：Predict 子页面按需懒加载，进入 Polymarket 首页时不再一并下载事件详情 / 模拟盘账户页。
const Home = lazy(() => import('./PredictHome'))
const EventDetail = lazy(() => import('./PredictEventDetail'))
const AccountPage = lazy(() => import('./PMSim').then((m) => ({ default: m.AccountPage })))

const slugFromHash = () => decodeURIComponent(location.hash.replace(/^#\/?predict\/?/, '').split('/')[0] ?? '')

export default function Predict() {
  const [slug, setSlug] = useState(slugFromHash)
  useEffect(() => { const on = () => setSlug(slugFromHash()); window.addEventListener('hashchange', on); return () => window.removeEventListener('hashchange', on) }, [])
  const acct = /^#\/?predict\/acct\/(\d+)/.exec(location.hash)
  return (
    <Suspense fallback={<PanelFallback />}>
      {slug === 'acct' && acct ? <AccountPage id={Number(acct[1])} /> : slug ? <EventDetail key={slug} slug={slug} /> : <Home />}
    </Suspense>
  )
}
