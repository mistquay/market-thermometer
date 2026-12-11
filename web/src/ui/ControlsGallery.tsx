import { useState } from 'react'
import { HELP, PAGE_HELP, GLOBAL_SHORTCUTS } from '../help/registry'
import { FilePicker } from './FilePicker'
import { HelpCard } from './HelpTip'
import { PageHelpContent, ShortcutList } from './PageHelp'
import { Panel } from './Panel'
import { Segmented } from './Segmented'
import { SettingGroup } from './SettingGroup'
import { SettingRow, SwitchRow } from './SettingRow'

/**
 * v4 P3 交互组件样例：设置页（P7）怎么拼这些组件的参考，也是组件截图与 SSR 冒烟测试的来源（controls.test.mjs）。
 * 不挂在任何路由上，不进入应用分块。帮助浮层与“这页怎么用”在这里静态展开展示。
 */
export function ControlsGallery({ withPopover = true }: { withPopover?: boolean }) {
  const [llmTags, setLlmTags] = useState(true)
  const [push, setPush] = useState(false)
  const [perMinute, setPerMinute] = useState<'1' | '3' | '5' | '10'>('3')
  const [primary, setPrimary] = useState<'auto' | 'okx' | 'binance'>('auto')
  const overview = PAGE_HELP.overview
  return (
    <div className="grid gap-6 p-4" data-gallery="controls">
      <SettingGroup title="通知" description="开关和选项改了立即生效，提示里可以撤销。">
        <SwitchRow title="资讯自动打标" description="用 AI 给新进来的资讯打分类与重要度；没配置模型时不生效。" checked={llmTags} onChange={setLlmTags} settingKey="news.llmTags" />
        <SwitchRow title="推送到机器人" description="达到阈值的资讯同时推送到已添加的机器人渠道。" badge="出厂默认：关" checked={push} onChange={setPush} settingKey="news.push.enabled" />
        <SettingRow title="每分钟最多弹几条" description="超出的合并成一条“另有 N 条”。" settingKey="news.notify.perMinute"
          control={<Segmented aria-label="每分钟最多弹几条" value={perMinute} onChange={setPerMinute}
            options={[{ value: '1', label: '1 条' }, { value: '3', label: '3 条' }, { value: '5', label: '5 条' }, { value: '10', label: '10 条' }]} />} />
        <SettingRow title="加密行情主交易所" description="两个交易所都能连时优先用哪个。" settingKey="crypto.primary"
          control={<Segmented aria-label="加密行情主交易所" size="sm" value={primary} onChange={setPrimary}
            options={[{ value: 'auto', label: '自动' }, { value: 'okx', label: 'OKX' }, { value: 'binance', label: '币安', disabled: true }]} />} />
      </SettingGroup>

      <SettingGroup title="网络" description="访问地址与端口、允许的主机名。" save={{ onSave() {}, reason: '改了监听地址或主机名要重启才生效，改错会打不开页面，所以需要点保存。', disabled: true }}>
        <SettingRow title="监听地址" description="例如 127.0.0.1:8080；对外开放前请先设置登录口令。" badge="需重启" htmlFor="gallery-listen"
          control={<input id="gallery-listen" className="input w-48" defaultValue="127.0.0.1:8080" />} />
      </SettingGroup>

      <SettingGroup title="导入与导出" description="把自选、笔记、组合与设置打包带到另一台机器。">
        <SettingRow title="导入工作区" description="选择之前导出的 .json 文件。" control={<FilePicker accept=".json" onFiles={() => {}} />} />
        <SettingRow title="已选文件" description="选好后显示文件名与大小。" control={<FilePicker accept=".json" onFiles={() => {}} files={[{ name: 'mt-workspace-20261211.json', size: 48_213 }]} />} />
      </SettingGroup>

      <SettingGroup title="危险操作" danger description="会删除数据，操作前会再确认一次。">
        <SettingRow title="清空高频盘口库" description="删除全部 Polymarket 盘口快照，行情与持仓不受影响。" control={<button type="button" className="btn border-[var(--bad)] text-[var(--bad)]">清空…</button>} />
      </SettingGroup>

      <div className="grid gap-4 lg:grid-cols-2">
        <div className="relative">
          <Panel title="仓位建议" data-ux-block="position" helpKey="position" bodyClassName="p-4 text-sm text-[var(--ink-2)]">面板标题旁的 ⓘ：点开看这块是什么、怎么帮你买卖、数据从哪来、战绩在哪看。</Panel>
          {withPopover && <div className="help-pop" style={{ position: 'relative', marginTop: 8, marginLeft: 'auto' }} role="note"><HelpCard entry={HELP.position} /></div>}
        </div>
        <section className="panel overflow-hidden" aria-label="这页怎么用（样例）">
          <div className="panel-head border-b border-[var(--line)]"><strong>{overview.title} · 这页怎么用</strong></div>
          <div className="max-h-[420px] overflow-auto px-4 py-3">
            <p className="m-0 mb-2 text-xs text-[var(--ink-2)]">{overview.summary}</p>
            <PageHelpContent page={overview} blocks={overview.blocks.slice(0, 2).map((key) => ({ key, entry: HELP[key] }))} />
          </div>
        </section>
      </div>

      <section className="panel max-w-[560px] overflow-hidden" aria-label="快捷键（样例）">
        <div className="panel-head border-b border-[var(--line)]"><strong>快捷键与帮助（按 ?）</strong></div>
        <div className="px-4 py-3"><ShortcutList items={[...GLOBAL_SHORTCUTS, ...(PAGE_HELP.news.shortcuts ?? [])]} /></div>
      </section>
    </div>
  )
}
