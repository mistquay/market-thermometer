import { useCallback, useEffect, useRef } from 'react'
import { api } from '../api'
import type { AppConfig } from '../api/types'
import { useToast } from '../ui/Feedback'
import { changeMessage, mergePatchFor, UNDO_WINDOW_MS } from '../ui/controlsModel'

export type SettingChange = {
  /** 点分路径，按 /api/config 的 JSON 字段名，例如 news.llmTags、news.notify.perMinute。必须在服务端白名单内。 */
  path: string
  value: unknown
  /** 改之前的值：撤销时原样写回。 */
  previous: unknown
  /**
   * 列表类设置（例如资讯源）撤销时按“当时的最新值”算出要写回的值，而不是整份旧列表：
   * 5 秒内连关两个源再撤销第一个，只应恢复第一个。传了就优先于 previous。
   */
  undoValue?: () => unknown
  /** 设置项名称（提示里用），例如“资讯自动打标”。 */
  label: string
  /** 非布尔值的显示文字，例如“每分钟 4 条”。 */
  valueText?: string
}

const reason = (error: unknown) => (error instanceof Error ? error.message : String(error))

/**
 * 设置项即时生效（方案 7.10、决策 D5）：调 PATCH /api/config 只改这一项；成功后提示“已开启 · 撤销”（5 秒），
 * 撤销 = 再发一次 PATCH 写回旧值，失败会明确提示；保存失败返回 false，调用方据此把控件回滚到旧值。
 *
 *   const apply = useConfigPatch(setConfig)
 *   <Switch checked={on} onChange={async (next) => { setOn(next); if (!await apply({ path: 'news.llmTags', value: next, previous: on, label: '资讯自动打标' })) setOn(on) }} />
 *
 * onApplied 收到服务端返回的最新配置（已打掩码），保存与撤销后都会调用，页面用它刷新本地状态。
 */
export function useConfigPatch(onApplied?: (config: AppConfig) => void) {
  const toast = useToast()
  const appliedRef = useRef(onApplied)
  useEffect(() => { appliedRef.current = onApplied }, [onApplied])

  return useCallback(async (change: SettingChange): Promise<boolean> => {
    const undo = async () => {
      try {
        const resp = await api.patchAppConfig(mergePatchFor(change.path, change.undoValue ? change.undoValue() : change.previous))
        appliedRef.current?.(resp.config)
        toast.info(`已撤销：${change.label}`)
      } catch (error) {
        toast.error(`撤销没有成功（${reason(error)}），请手动改回“${change.label}”`)
      }
    }
    try {
      const resp = await api.patchAppConfig(mergePatchFor(change.path, change.value))
      appliedRef.current?.(resp.config)
      toast.success(changeMessage(change.label, change.value, change.valueText), { durationMs: UNDO_WINDOW_MS, action: { label: '撤销', onClick: () => { void undo() } } })
      if (resp.warnings?.length) toast.warn(resp.warnings[0])
      return true
    } catch (error) {
      toast.error(`没有保存：${reason(error)}`)
      return false
    }
  }, [toast])
}
