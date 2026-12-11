import { useEffect, useState } from 'react'
import type * as Registry from '../help/registry'

// 帮助注册表约 30KB 文字，按需加载：面板标题的 ⓘ 只在第一次点开时才下载注册表分块，
// 不把全部帮助内容塞进 Panel 所在的首屏分块（v4 方案第 10 节性能目标）。
export type HelpRegistry = typeof Registry

let pending: Promise<HelpRegistry> | null = null

export function loadHelpRegistry(): Promise<HelpRegistry> {
  pending ??= import('../help/registry').catch((error: unknown) => {
    pending = null // 发版后旧分块失效等情况：允许下次重试
    throw error
  })
  return pending
}

/** enabled 为 true 时加载注册表；返回 [注册表, 加载失败]。 */
export function useHelpRegistry(enabled: boolean): [HelpRegistry | null, boolean] {
  const [registry, setRegistry] = useState<HelpRegistry | null>(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (!enabled || registry) return
    let live = true
    loadHelpRegistry().then(
      (mod) => { if (live) { setRegistry(mod); setFailed(false) } },
      () => { if (live) setFailed(true) },
    )
    return () => { live = false }
  }, [enabled, registry])
  return [registry, failed]
}
