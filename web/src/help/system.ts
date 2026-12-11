// 系统区（数据健康、插件、系统设置）的帮助条目与“这页怎么用”。键与 data-ux-block 一致，见 ./registry.ts。
import type { HelpEntry, PageHelpEntry } from './registry'

export const SYSTEM_HELP: Record<string, HelpEntry> = {
  'settings-group': {
    title: '设置分组',
    what: '系统设置左侧的九个分组：通用、通知、数据与同步、网络、AI、功能模块、存储与备份、账户与安全、操作记录。',
    aim: 'time',
    helps: '按要改的事情找分组，或直接用顶部搜索。开关与选项改了就生效、5 秒内可撤销；网络、AI 密钥和登录密码要点“保存”。',
    source: '设置存在本地数据库（界面偏好只存在本浏览器），修改都会写进操作记录。',
    track: '不涉及信号，没有战绩。',
  },
  'settings-search': {
    title: '搜索设置',
    what: '按名称、说明或常用叫法搜设置项，例如“免打扰”“资讯源”“密码”。',
    aim: 'time',
    helps: '不用记它在哪个分组：选中结果会跳到那一组并把那一行闪一下。命令面板（Ctrl+K）也能搜到设置项。',
    source: '搜索的是本页登记的设置项清单，不联网。',
    track: '不涉及信号，没有战绩。',
  },
  'audit-log': {
    title: '操作记录',
    what: '谁在什么时候改了什么：设置修改、数据修复、插件与令牌等关键操作，每条一句白话，原始内容在“详情”里。',
    aim: 'time',
    helps: '发现推送没了、资讯变少了，先来这里看最近改过什么，再到对应分组改回去。',
    source: '后端写入本地数据库的审计日志，最近 100 条，时间按北京时间。',
    track: '不涉及信号，没有战绩。',
  },
  'module-switches': {
    title: '功能模块',
    what: '每个功能模块一行开关：关掉后对应页面与后台任务都不再运行，界面更简洁。',
    aim: 'time',
    helps: '只留自己用得上的功能，减少干扰；需要时随时再打开，数据不会丢。',
    source: '模块开关存在本地数据库，切换立即生效。',
    track: '不涉及信号，没有战绩。',
  },
  'notify-settings': {
    title: '通知设置',
    what: '资讯弹窗的阈值（每个分类达到什么重要度才弹）、与我相关是否降一级、每分钟上限与免打扰时段，以及推送到机器人。',
    aim: 'time',
    helps: '把弹窗调到“重要的都不错过、不重要的不打扰”；夜里设免打扰。',
    source: '设置存在本地数据库，改了立即生效。',
    track: '提醒过的资讯在资讯页可回看。',
    trackPage: 'news',
    terms: ['newsImportance', 'mineRelated'],
  },
}

export const SYSTEM_PAGES: Record<string, PageHelpEntry> = {
  data: {
    title: '数据健康',
    summary: '每一类数据的最新日期、是否正常、同步任务进度，以及一键修复。',
    steps: [
      '先看有没有红色或黄色的项目：它们会影响哪些页面的结论。',
      '点“修复”按缺什么补什么，进度在任务列表里可见。',
      '首次部署时在这里完成初始化同步，之后系统会按时自动同步。',
    ],
    blocks: ['health-fix'],
  },
  plugins: {
    title: '插件',
    summary: '管理外部子进程插件：查看已安装插件的状态，安装、更新、启用或停用。',
    steps: ['查看已安装插件与运行状态。', '从插件源安装或更新插件；不用的可以停用。', '插件启动命令只能在配置文件里设置，网页上不能修改，避免被篡改。'],
    blocks: [],
  },
  settings: {
    title: '系统设置',
    summary: '左侧九个分组，顶部可以搜索；开关与选项改了就生效，提示里 5 秒内可以撤销。',
    steps: [
      '在左侧选分组，或在顶部搜索框直接搜设置项（例如“免打扰”）。',
      '开关和选项改了立即生效，右下角提示里 5 秒内点“撤销”可以改回去。',
      '网络、AI 密钥与登录密码改错会影响访问，所以这三处要点分组底部的“保存”，保存前再核对一遍。',
      '所有修改都会写进“操作记录”分组，用白话写清楚什么时候改了什么。',
    ],
    blocks: ['settings-search', 'settings-group', 'notify-settings', 'module-switches', 'audit-log'],
  },
}
