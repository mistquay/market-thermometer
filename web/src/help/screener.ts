// 选股页的帮助条目与“这页怎么用”。键与 data-ux-block 一致，见 ./registry.ts。
import type { HelpEntry, PageHelpEntry } from './registry'

export const SCREENER_HELP: Record<string, HelpEntry> = {
  preset: {
    title: '选股方案',
    what: '几套现成的筛选条件（例如低估值高股息、高 ROE 低负债），点一下就按这套条件筛出全市场的候选。每张卡片带回测与上线后的战绩。',
    aim: 'buy',
    helps: '不用自己从几十个指标里拼条件；先挑战绩靠谱的方案，再在候选里结合看盘判断。候选不等于买入建议。',
    source: '日线、估值与财报每日收盘后同步；方案在每个调仓日重算。回测近 3 年、每月换成前 10 只，上线后每天收盘记录前 10 只并跟踪。',
    track: '卡片上的战绩条；完整回测与上线后表现在信号战绩页。',
    trackPage: 'signals',
    terms: ['screenerPreset', 'peTTM', 'pb', 'roe', 'dividendYield', 'pct5y', 'excess', 'liveTrack'],
  },
}

export const SCREENER_PAGES: Record<string, PageHelpEntry> = {
  screener: {
    title: '选股',
    summary: '从全市场找候选：先用现成方案，再按需要加减条件，候选可以一键加自选或去看盘。',
    steps: [
      '在“选股方案”里点一张卡片，先看它的回测和上线后战绩是否靠谱。',
      '在结果表里按估值、ROE、股息率等排序，行业内比较用“行内分位”更公平。',
      '需要时再加自定义条件（市值、行业、5 年分位等）缩小范围。',
      '把感兴趣的候选加入自选，到看盘页结合分时、资讯再判断。',
    ],
    blocks: ['preset'],
  },
}
