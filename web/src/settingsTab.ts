// WP-5 U1：设置页 tab 与 hash（#/settings?tab=…）的双向映射，纯函数供 node --test 直接导入。

export type SettingsTab = 'notify' | 'system' | 'ai' | 'audit'

export const SETTINGS_TABS: readonly SettingsTab[] = ['notify', 'system', 'ai', 'audit']

export const AI_MODEL_SETTINGS_HREF = '#/settings?tab=ai'

export function isSettingsHash(hash: string): boolean {
  return /^#\/settings(?:[/?]|$)/.test(hash)
}

export function parseSettingsTab(hash: string): SettingsTab {
  const tab = new URLSearchParams(hash.split('?')[1] ?? '').get('tab')
  return (SETTINGS_TABS as readonly string[]).includes(tab ?? '') ? (tab as SettingsTab) : 'notify'
}

/** 把 tab 写回设置页 hash，保留其他查询参数；默认 tab（notify）不写 ?tab=。 */
export function settingsTabHash(hash: string, tab: SettingsTab): string {
  const [path, query = ''] = hash.split('?')
  const base = isSettingsHash(hash) ? path : '#/settings'
  const params = new URLSearchParams(isSettingsHash(hash) ? query : '')
  if (tab === 'notify') params.delete('tab')
  else params.set('tab', tab)
  const next = params.toString()
  return next ? `${base}?${next}` : base
}
