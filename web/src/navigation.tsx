import type { ComponentType, ReactNode } from 'react'
import { CandlestickChart, Filter, FlaskConical, Gauge, Settings as SettingsIcon, TrendingUp, Wallet } from 'lucide-react'
type Page = { path: string; label: string; group: string; icon: ComponentType<{ className?: string }>; wide?: boolean; moduleKey?: string; keywords?: string; el: () => ReactNode }

export const WORKSPACE_NAV: Page[] = [
  { path: 'overview', label: '市场', group: '投研工作区', icon: Gauge, keywords: 'market overview history signals 市场 历史 信号', el: () => null },
  { path: 'quote', label: '看盘', group: '投研工作区', icon: CandlestickChart, keywords: 'quote kline funds 看盘 K线 基金', el: () => null },
  { path: 'screener', label: '选股', group: '投研工作区', icon: Filter, wide: true, keywords: 'screener 选股', el: () => null },
  { path: 'backtest', label: '策略工作台', group: '投研工作区', icon: FlaskConical, wide: true, keywords: 'backtest strategy 策略', el: () => null },
  { path: 'portfolio', label: '组合与模拟盘', group: '投研工作区', icon: Wallet, wide: true, keywords: 'portfolio sim 组合 模拟', el: () => null },
  { path: 'crypto', label: '全球市场', group: '投研工作区', icon: TrendingUp, wide: true, moduleKey: 'crypto', keywords: 'crypto polymarket 全球', el: () => null },
  { path: 'data', label: '系统', group: '投研工作区', icon: SettingsIcon, keywords: 'data quality plugins settings 系统', el: () => null },
]

export const HASH_ALIASES: Record<string, string> = { market: 'overview', watch: 'quote', strategy: 'backtest', global: 'crypto', system: 'data' }
