import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { CircleHelp, ListChecks } from 'lucide-react'
import { hasUnreadWhatsNew } from '../help/whatsNew'
import { isHelpHotkey } from '../ui/controlsModel'
import { onboardingPlacement, onboardingProgress } from './onboardingModel'
import { LEGACY_GUIDE_EVENT, OPEN_HELP_EVENT, OPEN_ONBOARDING_EVENT, updateOnboarding, useOnboarding, useOnboardingTracker } from './useOnboarding'
import './onboarding.css'

// v4 P14：顶栏的“上手 n/m”与 ?（帮助与新功能，有没看过的新功能时带小点）。清单面板与帮助弹窗按需加载。
const OnboardingPanel = lazy(() => import('./OnboardingPanel'))
const HelpCenter = lazy(() => import('./HelpCenter'))

export type OpenOnboardingDetail = { paste?: boolean }

function isEditable(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return target.isContentEditable || target.closest('input, textarea, select, [contenteditable="true"], [role="textbox"], [role="combobox"]') !== null
}

export function OnboardingTopbar({ path }: { path: string }) {
  const { data: state } = useOnboarding(true)
  const placement = onboardingPlacement(state)
  const progress = onboardingProgress(state)
  const [panel, setPanel] = useState<OpenOnboardingDetail | null>(null)
  const [helpOpen, setHelpOpen] = useState(false)
  const chipRef = useRef<HTMLButtonElement>(null)
  const dismissed = state?.dismissed === true
  const dismissedRef = useRef(dismissed)
  useEffect(() => { dismissedRef.current = dismissed }, [dismissed])

  useOnboardingTracker(path, state !== undefined)

  const openPanel = useCallback((detail: OpenOnboardingDetail = {}) => {
    // 从 ? 帮助、⌘K 或设置页重新打开已隐藏的清单：恢复显示（首页上手条一并展开）。
    if (dismissedRef.current) void updateOnboarding({ dismissed: false }).catch(() => undefined)
    setHelpOpen(false)
    setPanel(detail)
  }, [])

  useEffect(() => {
    const onOpen = (event: Event) => openPanel((event as CustomEvent<OpenOnboardingDetail | undefined>).detail ?? {})
    const onHelp = () => { setPanel(null); setHelpOpen(true) }
    // 在页面空白处按 ?：输入框里、组合键、已有弹窗时不响应（与 P3 的快捷键面板同一判断）。
    const onKey = (event: KeyboardEvent) => {
      const hit = isHelpHotkey({
        key: event.key, ctrlKey: event.ctrlKey, metaKey: event.metaKey, altKey: event.altKey, isComposing: event.isComposing, defaultPrevented: event.defaultPrevented,
        editable: isEditable(event.target) || isEditable(document.activeElement),
        dialogOpen: document.querySelector('dialog[open], [role="dialog"], [role="alertdialog"], [aria-modal="true"]') !== null,
      })
      if (!hit) return
      event.preventDefault()
      onHelp()
    }
    window.addEventListener(OPEN_ONBOARDING_EVENT, onOpen)
    window.addEventListener(LEGACY_GUIDE_EVENT, onOpen)
    window.addEventListener(OPEN_HELP_EVENT, onHelp)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener(OPEN_ONBOARDING_EVENT, onOpen)
      window.removeEventListener(LEGACY_GUIDE_EVENT, onOpen)
      window.removeEventListener(OPEN_HELP_EVENT, onHelp)
      window.removeEventListener('keydown', onKey)
    }
  }, [openPanel])

  const unread = state ? hasUnreadWhatsNew(state.whatsNewSeen) : false
  const closePanel = useCallback(() => setPanel(null), [])
  const closeHelp = useCallback(() => setHelpOpen(false), [])

  return (
    <>
      {placement !== 'hidden' && (
        <button ref={chipRef} type="button" className="topbar-btn onb-chip" data-ux-block="onboarding-chip"
          aria-label={`上手清单：已完成 ${progress.done}/${progress.total}`} aria-expanded={panel !== null}
          title="上手清单：每天看哪里、每个功能怎么帮你买卖" onClick={() => (panel ? setPanel(null) : openPanel())}>
          <ListChecks className="h-3.5 w-3.5" aria-hidden />
          <span className="hidden min-[1440px]:inline">上手</span>
          <span className="onb-chip-count">{progress.done}/{progress.total}</span>
        </button>
      )}
      <button type="button" className="topbar-btn w-8 justify-center px-0" data-ux-block="help-center"
        aria-label={unread ? '帮助与新功能（有没看过的新功能）' : '帮助与新功能'} title="帮助、快捷键与新功能（?）"
        onClick={() => { setPanel(null); setHelpOpen(true) }}>
        <CircleHelp className="h-4 w-4" aria-hidden />
        {unread && <span className="onb-dot" aria-hidden />}
      </button>
      {panel && state && (
        <Suspense fallback={null}>
          <OnboardingPanel state={state} openPaste={panel.paste === true} anchor={chipRef} onClose={closePanel} />
        </Suspense>
      )}
      {helpOpen && (
        <Suspense fallback={null}>
          <HelpCenter page={path} state={state} onClose={closeHelp} onOpenChecklist={() => openPanel()} />
        </Suspense>
      )}
    </>
  )
}
