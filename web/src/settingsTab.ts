// WP-5 U1：设置页 tab 与 hash（#/system/settings?tab=…，旧 #/settings?tab=… 仍可用）的双向映射，纯函数供 node --test 直接导入。
// V16：按“通知 / 数据与网络 / AI / 账户”四组（方案第 5 节）；旧 tab 名作为别名保留，书签与站内旧链接照常可用。
import { pageHref, resolveHash } from './navigationModel.ts'

export type SettingsTab = 'notify' | 'data' | 'ai' | 'account'

export const SETTINGS_TABS: readonly SettingsTab[] = ['notify', 'data', 'ai', 'account']

export const SETTINGS_TAB_LABEL: Record<SettingsTab, string> = {
  notify: '通知',
  data: '数据与网络',
  ai: 'AI',
  account: '账户',
}

/**
 * 旧 tab 名 → 新分组。旧“网络代理、密码与存储”（system）里的代理、存储与加密永续都在“数据与网络”，
 * 登录密码移到“账户”；旧“操作日志”（audit）在“账户”。
 */
export const LEGACY_SETTINGS_TABS: Record<string, SettingsTab> = {
  system: 'data',
  audit: 'account',
  modules: 'account',
}

export const AI_MODEL_SETTINGS_HREF = '#/system/settings?tab=ai'
/** 功能模块开关（原「插件与模块」页的模块 tab）。 */
export const MODULE_SETTINGS_HREF = '#/system/settings?tab=account'

export function isSettingsHash(hash: string): boolean {
  return resolveHash(hash).page === 'settings'
}

export function parseSettingsTab(hash: string): SettingsTab {
  const tab = new URLSearchParams(hash.split('?')[1] ?? '').get('tab') ?? ''
  if ((SETTINGS_TABS as readonly string[]).includes(tab)) return tab as SettingsTab
  return LEGACY_SETTINGS_TABS[tab] ?? 'notify'
}

/** 把 tab 写回设置页 hash，保留其他查询参数；默认 tab（notify）不写 ?tab=。 */
export function settingsTabHash(hash: string, tab: SettingsTab): string {
  const params = new URLSearchParams(isSettingsHash(hash) ? resolveHash(hash).query : '')
  if (tab === 'notify') params.delete('tab')
  else params.set('tab', tab)
  return pageHref('settings', params.toString())
}
