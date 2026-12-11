// v4 P15：Polymarket 可用性判定与“一键启用”（方案 2.3、7.8）。纯函数，便于 node --test（predictSetup.test.mjs）。
// 注意：本文件需能被 node --test 直接导入（只用可擦除的类型语法，不导入运行时模块）。
import type { PMSetupState, PMState } from './api/types'

/** 系统设置里“海外出站代理”那一行（pageHref('settings', …)，与 settingHref('httpProxy') 相同，单测核对）。 */
export const PROXY_SETTING_QUERY = { tab: 'network', item: 'httpProxy' }

/** 页面内说明“需要海外出站代理”时固定用这句话（境外接口，境内服务器通常连不上）。 */
export const PM_PROXY_HINT = 'Polymarket 是境外接口：服务器在境内时通常需要海外出站代理。'

/**
 * 未配置时页面显示什么：
 *   - enable：可一键启用（写入内置数据源与默认系列）；
 *   - fix-source：配置的数据源名找不到，一键改回内置数据源；
 *   - proxy：设为经代理访问但代理地址无效，去“网络”改代理；
 *   - pending：配置刚写入、还在重建，稍后自动再查；
 *   - unavailable：这个版本没有内置数据源（旧版后端），只能说明情况。
 */
export type PMSetupView =
  | { kind: 'enable' | 'fix-source'; title: string; detail: string; action: string }
  | { kind: 'proxy'; title: string; detail: string; settingKey: 'httpProxy' }
  | { kind: 'pending'; title: string; detail: string }
  | { kind: 'unavailable'; title: string; detail: string }

export function pmSetupView(state: PMSetupState): PMSetupView {
  if (state.available !== true) {
    return { kind: 'unavailable', title: 'Polymarket 数据源暂不可用', detail: '这个版本没有内置 Polymarket 数据源。升级到最新版本后，这里可以一键启用。' }
  }
  switch (state.reason) {
    case 'source':
      return {
        kind: 'fix-source', title: `找不到配置的数据源“${state.source ?? ''}”`,
        detail: '可能是插件已卸载或名称写错。改用内置的 Polymarket 公共行情（只读，不需要钱包或 API Key）即可恢复。', action: '改用内置数据源',
      }
    case 'proxy':
      return {
        kind: 'proxy', title: 'Polymarket 设为经海外出站代理访问，但代理地址不可用',
        detail: '去“网络”里检查或重新填写海外出站代理地址，可以先点“测速”确认能连通。', settingKey: 'httpProxy',
      }
    case 'pending':
      return { kind: 'pending', title: '正在启动 Polymarket 数据源', detail: '配置已写入，几秒后自动刷新。' }
    default:
      return {
        kind: 'enable', title: 'Polymarket 还没启用',
        detail: '启用后自动同步 BTC、ETH 短期涨跌盘的事件与价格，只读公共行情，不需要钱包或 API Key，不涉及真实下单。', action: '一键启用',
      }
  }
}

/** 一键启用写入的设置（PATCH /api/config 的 polymarket 子树）：内置数据源；配置里没有系列时补上默认系列。 */
export function pmEnableValue(state: PMSetupState, currentSeries: readonly string[] | null | undefined): { source: string; series?: string[] } {
  const source = state.builtin || 'polymarket'
  if (currentSeries && currentSeries.length > 0) return { source }
  return { source, series: [...(state.defaultSeries ?? [])] }
}

/** 撤销一键启用：只把数据源改回原值（系列保留，不影响下次启用）。 */
export function pmUndoValue(state: PMSetupState): { source: string } {
  return { source: state.source ?? '' }
}

/** 同步失败（连不上境外接口）时页面要说什么、给哪个动作。 */
export type PMSyncProblem =
  | { kind: 'proxy-on'; title: string; detail: string }
  | { kind: 'proxy-settings'; title: string; detail: string; settingKey: 'httpProxy' }

type ConfiguredPM = Extract<PMState, { configured: true }>

/**
 * 有同步失败且本地还没有任何事件时，按网络问题处理（境内服务器访问境外接口的常见情况）：
 *   - 代理已填、Polymarket 没走代理：给“经代理访问 Polymarket”（显式保存）；
 *   - 代理没填：去“网络”填海外出站代理；
 *   - 已经走代理仍失败：去“网络”检查代理（可测速）。
 * 本地已有事件时同步偶发失败不打断页面，只在同步卡片上标失败数。
 */
export function pmSyncProblem(state: ConfiguredPM, totalEvents: number): PMSyncProblem | null {
  if (state.status.running || state.status.errors <= 0 || totalEvents > 0) return null
  if (state.proxySet && !state.proxy) {
    return { kind: 'proxy-on', title: '连不上 Polymarket', detail: `${PM_PROXY_HINT}你已经填了海外出站代理，让 Polymarket 也经代理访问再试一次。` }
  }
  if (state.proxySet && state.proxy) {
    return { kind: 'proxy-settings', title: '经海外出站代理也连不上 Polymarket', detail: '检查代理是否可用（设置里可以测速），或换一个能访问境外网站的代理。', settingKey: 'httpProxy' }
  }
  return { kind: 'proxy-settings', title: '连不上 Polymarket', detail: `${PM_PROXY_HINT}先在设置的“网络”里填写海外出站代理，再回到这里。`, settingKey: 'httpProxy' }
}

/** 首次同步期间（或刚启用后）多久刷新一次本地事件：事件按页落库，边同步边显示。 */
export const PM_FIRST_SYNC_REFRESH_MS = 4000

/** 是否处在“首次同步”阶段：还没同步完过一轮、或正在同步且本地事件还很少，需要定时刷新列表。 */
export function pmFirstSyncing(state: PMState | null, totalEvents: number): boolean {
  if (!state?.configured || totalEvents >= 1000) return false
  return state.status.running || !state.status.lastRun
}
