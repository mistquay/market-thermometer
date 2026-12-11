import { useEffect, useRef, useState } from 'react'
import { Save } from 'lucide-react'
import { api, type AppConfigSaveResp } from '../../api'
import { useNews } from '../../newsStore'
import { CATEGORY_HINT, CATEGORY_LABEL, NOTIFY_ROWS, THRESHOLD_OPTIONS, readNewsNotify, withNewsNotify, type NewsNotifyConfig } from '../../notifyRules'
import { useToast } from '../../ui/Feedback'
import { ErrorState } from '../../ui/StateViews'

/**
 * V11 通知设置（方案 9.2）：分类 × 级别阈值矩阵、与我相关降一级、每分钟上限、免打扰时段。
 * 网页右下角通知与机器人推送（钉钉、飞书等）共用这一套阈值。保存时以最新的整份配置为底，只替换 news.notify。
 */
export function NotifySettings({ onSaved }: { onSaved?: (r: AppConfigSaveResp) => void }) {
  const { notify, setNotify } = useNews()
  const [draft, setDraftState] = useState<NewsNotifyConfig>(notify)
  // 用户动过草稿后，晚到的服务端配置不能覆盖正在编辑的内容。
  const touched = useRef(false)
  const setDraft = (next: NewsNotifyConfig | ((current: NewsNotifyConfig) => NewsNotifyConfig)) => { touched.current = true; setDraftState(next) }
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const toast = useToast()
  // 打开时以服务端为准（别的标签页可能改过）。
  useEffect(() => {
    let alive = true
    api.appConfig().then(r => { if (alive && !touched.current) setDraftState(readNewsNotify(r.config)) }, () => { /* 读不到时用当前值 */ })
    return () => { alive = false }
  }, [])

  const setThreshold = (key: keyof NewsNotifyConfig['thresholds'], value: number) => setDraft(current => ({ ...current, thresholds: { ...current.thresholds, [key]: value } }))
  const quietInvalid = Boolean(draft.quietStart) !== Boolean(draft.quietEnd)
  const save = async () => {
    setBusy(true)
    setError('')
    try {
      const latest = await api.appConfig()
      const r = await api.saveAppConfig(withNewsNotify(latest.config, draft))
      const saved = readNewsNotify(r.config)
      touched.current = false
      setDraftState(saved)
      setNotify(saved)
      toast.success('通知设置已保存，立即生效')
      onSaved?.(r)
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally { setBusy(false) }
  }

  return (
    <div className="grid gap-3 text-xs" data-ux-block="notify-settings">
      <table className="table w-full text-left">
        <thead>
          <tr><th>分类</th><th>弹出阈值</th><th>说明</th></tr>
        </thead>
        <tbody>
          {NOTIFY_ROWS.map(key => (
            <tr key={key} className="cursor-default">
              <th scope="row" className="font-semibold">{CATEGORY_LABEL[key]}</th>
              <td>
                <select className="input h-7" value={draft.thresholds[key]} aria-label={`${CATEGORY_LABEL[key]}的弹出阈值`} onChange={event => setThreshold(key, Number(event.target.value))}>
                  {THRESHOLD_OPTIONS.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
                </select>
              </td>
              <td className="text-[var(--ink-2)]">{CATEGORY_HINT[key]}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={draft.mineBoost} onChange={event => setDraft({ ...draft, mineBoost: event.target.checked })} />
        与我相关（自选、持仓）的资讯阈值自动降一级（例如行业“仅紧急”时，与我相关的重要资讯也会弹）
      </label>
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <label className="flex items-center gap-2">
          每分钟最多弹出
          <select className="input h-7" value={draft.perMinute} onChange={event => setDraft({ ...draft, perMinute: Number(event.target.value) })}>
            {[1, 2, 3, 4, 5, 6, 8, 10].map(n => <option key={n} value={n}>{n}</option>)}
          </select>
          条，超出合并成一条
        </label>
        <label className="flex items-center gap-2">
          免打扰
          <input type="time" className="input h-7" value={draft.quietStart} onChange={event => setDraft({ ...draft, quietStart: event.target.value })} aria-label="免打扰开始时间" />
          至
          <input type="time" className="input h-7" value={draft.quietEnd} onChange={event => setDraft({ ...draft, quietEnd: event.target.value })} aria-label="免打扰结束时间" />
        </label>
      </div>
      <p className="muted m-0 leading-relaxed">
        级别：紧急 = 可能当天大幅影响价格（如降准、停牌、重大事故），弹出后常驻直到关掉；重要 = 值得当天看（如回购、业绩预告），弹出 8 秒；一般 = 只进资讯页和铃铛。
        同一事件只弹一次，后续来源只更新“N 个来源”；同一分类 60 秒内最多弹 1 条。免打扰按北京时间，两项都填才生效；页面在后台时不弹，回到前台后汇总成一条。
        机器人推送（钉钉、飞书等）沿用同一套阈值和免打扰时段，开关在“系统设置 · 通知”。
      </p>
      {quietInvalid && <p className="m-0 text-[var(--warn)]">免打扰需要同时填写开始和结束时间。</p>}
      {error && <ErrorState error={error} className="m-0" />}
      <div className="flex items-center gap-3">
        <button type="button" className="btn btn-primary h-7.5 px-3 text-xs" disabled={busy || quietInvalid} onClick={() => { void save() }}>
          <Save className="h-3 w-3" aria-hidden />{busy ? '保存中…' : '保存通知设置'}
        </button>
        <span className="muted">保存后立即生效，无需重启。</span>
      </div>
    </div>
  )
}
