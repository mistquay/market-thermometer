import { safeHref } from '../researchExtView'

// TradingView Lightweight Charts（Apache-2.0）的署名。库的说明：图上的 TradingView 标志可以关掉，
// 但须在页面上给出 NOTICE 里的署名与 https://www.tradingview.com/ 链接。看盘页关掉了会遮挡 K 线与分时的角标，
// 改在图表下方用一行小字署名。
export function ChartAttribution({ className = '' }: { className?: string }) {
  return (
    <div className={`px-3 pb-0.5 text-right text-[11px] leading-4 text-[var(--ink-3)] ${className}`.trim()}>
      图表引擎 <a href={safeHref('https://www.tradingview.com/')} target="_blank" rel="noopener noreferrer" className="text-inherit underline-offset-2 hover:underline">TradingView Lightweight Charts™</a> · Copyright (c) 2025 TradingView, Inc.
    </div>
  )
}
