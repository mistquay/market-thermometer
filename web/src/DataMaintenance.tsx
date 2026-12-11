import { useEffect, useState } from 'react'
import { api, type FreshnessSettings } from './api'
import { ErrorState, LoadingState } from './ui/StateViews'

/** 数据维护开关（原数据同步页底部）：收盘预热、周末财报检查、首次回填、全市场同步模式。 */
export function DataMaintenance() {
  const [settings, setSettings] = useState<FreshnessSettings | null>(null)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let stale = false
    api.dataFreshness().then((report) => { if (!stale) setSettings(report.settings) }, (e) => { if (!stale) setError(e instanceof Error ? e.message : String(e)) })
    return () => { stale = true }
  }, [])

  const update = async (patch: Partial<FreshnessSettings>) => {
    setError('')
    setSaving(true)
    try {
      setSettings(await api.saveFreshnessSettings(patch))
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setSaving(false)
    }
  }

  if (!settings) return error ? <ErrorState error={error} className="m-0" /> : <LoadingState inline label="正在读取维护设置…" className="px-3 py-3" />
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-xs">
        <label className="flex items-center gap-2"><input type="checkbox" checked={settings.prewarmIndices} disabled={saving} onChange={(e) => void update({ prewarmIndices: e.target.checked })} />收盘预热指数和估值雷达</label>
        <label className="flex items-center gap-2"><input type="checkbox" checked={settings.weeklyFundamentals} disabled={saving} onChange={(e) => void update({ weeklyFundamentals: e.target.checked })} />周末检查财报及分红</label>
        <label className="flex items-center gap-2"><input type="checkbox" checked={settings.firstBackfill} disabled={saving} onChange={(e) => void update({ firstBackfill: e.target.checked })} />盘后自动首次回填缺失财报与海外指数</label>
        <label className="flex items-center gap-2">
          <span>全市场个股同步</span>
          <select value={settings.fullStocksMode} disabled={saving} onChange={(e) => void update({ fullStocksMode: e.target.value === 'manual' ? 'manual' : 'delayed' })}>
            <option value="delayed">盘后延迟 90 秒</option>
            <option value="manual">仅手动</option>
          </select>
        </label>
      </div>
      {error && <ErrorState error={error} className="m-0" />}
    </div>
  )
}
