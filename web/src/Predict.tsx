import { useEffect, useState } from 'react'
import { AccountPage } from './PMSim'
import Home from './PredictHome'
import EventDetail from './PredictEventDetail'

const slugFromHash = () => decodeURIComponent(location.hash.replace(/^#\/?predict\/?/, '').split('/')[0] ?? '')

export default function Predict() {
  const [slug, setSlug] = useState(slugFromHash)
  useEffect(() => { const on = () => setSlug(slugFromHash()); window.addEventListener('hashchange', on); return () => window.removeEventListener('hashchange', on) }, [])
  const acct = /^#\/?predict\/acct\/(\d+)/.exec(location.hash)
  if (slug === 'acct' && acct) return <AccountPage id={Number(acct[1])} />
  return slug ? <EventDetail key={slug} slug={slug} /> : <Home />
}
