// 资讯页的帮助条目与“这页怎么用”。键与 data-ux-block 一致，见 ./registry.ts。
import type { HelpEntry, PageHelpEntry } from './registry'

const NEWS_SOURCE = '免费公开来源（东方财富、新浪 7×24、财联社、华尔街见闻、同花顺、交易所公告等），按来源每 1–2 分钟采集一轮；来源开关在系统设置的“数据与同步”。'

export const NEWS_HELP: Record<string, HelpEntry> = {
  'news-kpis': {
    title: '资讯概况',
    what: '页面顶部的几个数：24 小时资讯条数（同一事件已合并）、与我相关（含未读）、重要与紧急条数、本次已弹出的通知、最新一条的时间。',
    aim: 'time',
    helps: '先看“与我相关”有几条没读，有就先处理它们。',
    source: NEWS_SOURCE,
    track: '不涉及信号，没有战绩。',
    terms: ['mineRelated'],
  },
  'news-filters': {
    title: '资讯筛选',
    what: '左侧的搜索与筛选：分类（与我相关、宏观、公告、行业、海外、加密、市场）、来源、级别和只看未读。',
    aim: 'time',
    helps: '只看你关心的那一类，例如盘中只看“与我相关”和“公告”，不被海量快讯淹没。',
    source: NEWS_SOURCE,
    track: '不涉及信号，没有战绩。',
    terms: ['newsImportance', 'mineRelated'],
  },
  'news-list': {
    title: '资讯列表',
    what: '按时间排列的资讯，重复报道合并成一条；J / K 上下切换，M 标记已读。',
    aim: 'time',
    helps: '同一件事只看一次；涉及的股票会带上现价与涨跌，一眼看出市场有没有反应。',
    source: NEWS_SOURCE,
    track: '不涉及信号，没有战绩。',
  },
  'news-item': {
    title: '资讯条目',
    what: '一条资讯的标题、来源、时间、重要度，以及提到的股票。',
    aim: 'time',
    helps: '重要度和“与我相关”标记帮你判断要不要点开细看。',
    source: NEWS_SOURCE,
    track: '不涉及信号，没有战绩。',
    terms: ['newsImportance'],
  },
  'news-detail': {
    title: '资讯详情',
    what: '选中资讯的正文、关联证券的行情、同类事件之后的表现，以及操作按钮（记笔记、设告警、去看盘页、标为已读）。',
    aim: 'buy',
    helps: '读完马上能看相关股票的分时，判断消息是不是已经反映在价格里了。',
    source: NEWS_SOURCE,
    track: '同类资讯之后的表现在下方“同类事件之后发生了什么”。',
  },
  'news-actions': {
    title: '资讯操作',
    what: '详情里的按钮：记一条笔记、为关联股票设价格告警。',
    aim: 'time',
    helps: '看到值得跟踪的消息，一步记下来或设好告警，之后在笔记和告警里都能找到。',
    source: '操作写入本地数据库。',
    track: '不涉及信号，没有战绩。',
  },
  'news-note-form': {
    title: '写笔记',
    what: '在资讯旁边直接写一条研究笔记，自动关联这条资讯和涉及的股票。',
    aim: 'buy',
    helps: '把当时的判断写下来，日后复盘时能对照“当时怎么想的、后来怎么走的”。',
    source: '笔记存在本地数据库。',
    track: '不涉及信号，没有战绩。',
    trackPage: 'notes',
  },
  'news-track-record': {
    title: '同类事件之后发生了什么',
    what: '资讯详情里的战绩条：重要及紧急、关联个股的资讯发布后 5 个交易日，相关个股的平均表现；还可以只看这只股票。',
    aim: 'risk',
    helps: '先看同类消息过去之后股价通常怎么走，再决定要不要据此操作。样本不足时只显示已累计次数，别只凭一条资讯下单。',
    source: '资讯信号日志与之后的日线行情，每个交易日收盘后更新；回测与上线后真实跟踪分开统计。',
    track: '就在这里；全部信号的战绩在信号战绩页。',
    trackPage: 'signals',
    terms: ['excess', 'sampleSize', 'liveTrack'],
  },
  'important-news': {
    title: '重要资讯',
    what: '今天最重要的几条资讯（宏观、政策、你持仓的公告），按重要度排序。',
    aim: 'risk',
    helps: '没空看资讯页时，至少把这几条看完。',
    source: NEWS_SOURCE,
    track: '同类资讯之后的表现在资讯详情的“同类事件之后发生了什么”。',
    trackPage: 'news',
    terms: ['newsImportance', 'mineRelated'],
  },
}

export const NEWS_PAGES: Record<string, PageHelpEntry> = {
  news: {
    title: '资讯',
    summary: '集中看快讯、公告与宏观消息，和你的自选持仓相关的排在前面。',
    steps: [
      '左侧先选“与我相关”，把和自选、持仓有关的消息看完。',
      '用 J / K 在列表里上下切换，右侧看详情和涉及股票的行情。',
      '值得跟踪的消息记一条笔记或为关联股票设告警；读过的按 M 标为已读。',
      '详情下方看“同类事件之后发生了什么”，判断这类消息过去是否真的影响股价。',
      '觉得弹窗太多或太少，到系统设置的“通知”里调阈值与免打扰时段。',
    ],
    blocks: ['news-kpis', 'news-filters', 'news-list', 'news-detail', 'news-track-record'],
    shortcuts: [
      { keys: ['J'], desc: '下一条资讯' },
      { keys: ['K'], desc: '上一条资讯' },
      { keys: ['M'], desc: '把当前资讯标为已读 / 未读' },
      { keys: ['/'], desc: '聚焦资讯搜索框' },
    ],
  },
}
