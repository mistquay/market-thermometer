import { useEffect, useRef, useState } from 'react'
import { api, type AppConfig } from '../api'
import { DataMaintenance } from '../DataMaintenance'
import { useConfigPatch } from '../hooks/useConfigPatch'
import { SettingGroup } from '../ui/SettingGroup'
import { SettingRow, SwitchRow } from '../ui/SettingRow'
import { LoadingState } from '../ui/StateViews'
import { CryptoSettings } from './CryptoSettings'
import { errorText } from './instantChange'
import { effectiveNewsSources, NEWS_SOURCE_CHOICES, newsSourceLabel, toggleNewsSource } from './newsSources'
import { settingText } from './settingsIndex'
import { useInstant } from './useInstant'

const HHMM = /^([01]\d|2[0-3]):[0-5]\d$/

/** 数据与同步：每日同步时间、资讯源、历史回填起点、数据维护、加密行情。全部即时生效，提示里可撤销。 */
export function DataSyncGroup({ config, onConfig, onAudit }: { config: AppConfig | null; onConfig: (c: AppConfig) => void; onAudit: () => void }) {
  const [schedule, setSchedule] = useState<{ start: string; deadline: string } | null>(null)
  const [scheduleDraft, setScheduleDraft] = useState({ start: '', deadline: '' })
  const [scheduleError, setScheduleError] = useState('')
  const [busy, setBusy] = useState('')
  const [backfill, setBackfill] = useState(config?.backfillStart ?? '')
  const instant = useInstant()
  // 撤销回调在 5 秒后执行，要读那时的资讯源列表。
  const latestSources = useRef<string[] | null>(config?.news.sources ?? null)
  const patch = useConfigPatch((latest) => { onConfig(latest); onAudit() })

  useEffect(() => {
    api.notify().then((s) => {
      const v = { start: s.scheduleStart || '17:30', deadline: s.scheduleDeadline || '22:00' }
      setSchedule(v)
      setScheduleDraft(v)
    }, (e) => setScheduleError(errorText(e)))
  }, [])
  useEffect(() => { setBackfill(config?.backfillStart ?? ''); latestSources.current = config?.news.sources ?? null }, [config])

  const commitSchedule = async (next: { start: string; deadline: string }) => {
    setScheduleDraft(next)
    if (!schedule || (next.start === schedule.start && next.deadline === schedule.deadline)) return
    if (!HHMM.test(next.start) || !HHMM.test(next.deadline)) return setScheduleError('时间格式应为 时:分，例如 17:30')
    if (next.deadline <= next.start) return setScheduleError('最晚重试时间要晚于开始时间')
    setScheduleError('')
    const previous = schedule
    setBusy('schedule')
    const ok = await instant({
      label: '每日自动同步时间', value: next, previous, valueText: `${next.start} 开始、最晚 ${next.deadline}`,
      message: `每日自动同步时间已改为 ${next.start} 开始、最晚 ${next.deadline}`,
      apply: async (v) => {
        const s = await api.saveNotifySettings({ scheduleStart: v.start, scheduleDeadline: v.deadline })
        const saved = { start: s.scheduleStart, deadline: s.scheduleDeadline }
        setSchedule(saved)
        setScheduleDraft(saved)
        onAudit()
      },
    })
    setBusy('')
    if (!ok) setScheduleDraft(previous)
  }

  const sources = config?.news.sources ?? null
  const enabled = new Set(effectiveNewsSources(sources))
  const toggleSource = (key: string, on: boolean) => {
    const label = newsSourceLabel(key)
    setBusy(`src.${key}`)
    void patch({
      path: 'news.sources', value: toggleNewsSource(sources, key, on), previous: effectiveNewsSources(sources),
      // 撤销只恢复这一个源：5 秒内又改了别的源时，按当时的最新列表计算。
      undoValue: () => toggleNewsSource(latestSources.current, key, !on),
      label: `资讯源「${label}」`, valueText: on ? '打开' : '关闭',
    }).finally(() => setBusy(''))
  }

  const commitBackfill = () => {
    const previous = config?.backfillStart ?? ''
    if (!config || backfill === previous) return
    if (!/^\d{4}-\d{2}-\d{2}$/.test(backfill)) { setBackfill(previous); return }
    setBusy('backfill')
    void patch({ path: 'backfillStart', value: backfill, previous, label: '历史数据回填起点', valueText: backfill }).then((ok) => { if (!ok) setBackfill(previous) }).finally(() => setBusy(''))
  }

  const sched = settingText('sync.schedule')
  const src = settingText('news.sources')
  const back = settingText('backfillStart')

  return (
    <>
      <SettingGroup title="自动同步" description="交易日收盘后自动拉取行情、计算温度；改了立即生效，提示里 5 秒内可以撤销。">
        <SettingRow settingKey="sync.schedule" title={sched.title} description={scheduleError || sched.desc}
          control={<span className="setting-inline">
            <label className="sr-only" htmlFor="sync-start">开始时间</label>
            <input id="sync-start" type="time" className="setting-input" value={scheduleDraft.start} disabled={!schedule || busy === 'schedule'} aria-invalid={scheduleError ? true : undefined}
              onChange={(e) => setScheduleDraft({ ...scheduleDraft, start: e.target.value })} onBlur={() => { void commitSchedule(scheduleDraft) }} />
            <span className="text-xs text-[var(--ink-2)]">开始，最晚</span>
            <label className="sr-only" htmlFor="sync-deadline">最晚重试时间</label>
            <input id="sync-deadline" type="time" className="setting-input" value={scheduleDraft.deadline} disabled={!schedule || busy === 'schedule'} aria-invalid={scheduleError ? true : undefined}
              onChange={(e) => setScheduleDraft({ ...scheduleDraft, deadline: e.target.value })} onBlur={() => { void commitSchedule(scheduleDraft) }} />
          </span>} />
        <SettingRow settingKey="backfillStart" title={back.title} description={back.desc} htmlFor="backfill-start"
          control={<input id="backfill-start" type="date" className="setting-input" value={backfill} disabled={!config || busy === 'backfill'}
            onChange={(e) => setBackfill(e.target.value)} onBlur={commitBackfill} onKeyDown={(e) => { if (e.key === 'Enter') commitBackfill() }} />} />
      </SettingGroup>

      <SettingGroup title="资讯采集" description="打开的来源参与快讯与公告采集；关掉一个源立即生效，提示里 5 秒内可以撤销。">
        <SettingRow settingKey="news.sources" title={src.title} description={config ? `${src.desc}现在打开 ${enabled.size} 个。` : src.desc}>
          {/* 配置读回来之前不画开关：否则会先显示默认集合，看起来像“关掉的源又开了”。 */}
          {!config ? <LoadingState inline label="正在读取资讯源" /> : <div className="setting-sublist">
            {NEWS_SOURCE_CHOICES.map((s) => (
              <SwitchRow key={s.key} settingKey={`news.sources.${s.key}`} title={s.label} description={s.desc}
                badge={s.defaultOn ? undefined : <span className="setting-factory">出厂默认：关</span>}
                checked={enabled.has(s.key)} busy={busy === `src.${s.key}`} onChange={(on) => toggleSource(s.key, on)} />
            ))}
          </div>}
        </SettingRow>
      </SettingGroup>

      <SettingGroup title="数据维护" description="收盘后的预热、周末补财报与全市场同步方式。">
        <DataMaintenance onChanged={onAudit} />
      </SettingGroup>

      <CryptoSettings config={config} onConfig={(c) => { onConfig(c); onAudit() }} />
    </>
  )
}

