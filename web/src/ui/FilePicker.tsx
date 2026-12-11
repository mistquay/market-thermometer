import { useId, useRef, useState, type DragEvent } from 'react'
import { Upload } from 'lucide-react'
import { fileSummary, rejectReason } from './controlsModel'
import { cx } from './stateViewsModel'

export type FilePickerProps = {
  /** 选好（且通过类型、大小校验）的文件。 */
  onFiles: (files: File[]) => void
  /** 同 <input accept>，例如 ".json" 或 ".csv,text/csv"。 */
  accept?: string
  multiple?: boolean
  disabled?: boolean
  /** 单个文件大小上限（字节）。 */
  maxBytes?: number
  /** 按钮文字，默认“选择文件”。 */
  label?: string
  /** 未选文件时的占位文字，默认“未选择文件”。 */
  placeholder?: string
  /** 被拒时的原因（类型不对、太大），不传时显示在组件旁。 */
  onReject?: (reason: string) => void
  /** 受控显示已选文件（例如导入完成后清空传 null）；不传时组件自己记住最近选的文件。 */
  files?: { name: string; size: number }[] | null
  id?: string
  className?: string
  'aria-describedby'?: string
}

/**
 * 中文文件选择（替代浏览器原生 “Choose File / No file chosen”）：按钮 + 文件名与大小，支持拖放。
 * 原生 <input type=file> 视觉隐藏但保留（表单与读屏可用），按钮负责打开它。
 */
export function FilePicker({ onFiles, accept, multiple, disabled, maxBytes, label = '选择文件', placeholder = '未选择文件', onReject, files, id, className, ...rest }: FilePickerProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const base = useId()
  const inputId = id ?? `${base}-input`
  const statusId = `${base}-status`
  const [picked, setPicked] = useState<{ name: string; size: number }[] | null>(null)
  const [problem, setProblem] = useState('')
  const [dragging, setDragging] = useState(false)
  const shown = files !== undefined ? files : picked

  const take = (list: FileList | null) => {
    const all = Array.from(list ?? [])
    if (all.length === 0) return
    const chosen = multiple ? all : all.slice(0, 1)
    const reason = chosen.map((f) => rejectReason(f, accept, maxBytes)).find(Boolean) ?? ''
    if (reason) {
      setProblem(onReject ? '' : reason)
      onReject?.(reason)
      return
    }
    setProblem('')
    setPicked(chosen.map((f) => ({ name: f.name, size: f.size })))
    onFiles(chosen)
  }
  const onDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragging(false)
    if (!disabled) take(event.dataTransfer.files)
  }

  return (
    <div className={cx('mt-file', dragging && 'dragging', className)}
      onDragOver={(event) => { if (!disabled) { event.preventDefault(); setDragging(true) } }}
      onDragLeave={() => setDragging(false)} onDrop={onDrop}>
      <input ref={inputRef} id={inputId} type="file" className="sr-only" tabIndex={-1} accept={accept} multiple={multiple} disabled={disabled}
        aria-hidden="true" onChange={(event) => { take(event.currentTarget.files); event.currentTarget.value = '' }} />
      <button type="button" className="btn" disabled={disabled} aria-describedby={[statusId, rest['aria-describedby']].filter(Boolean).join(' ')}
        onClick={() => inputRef.current?.click()}>
        <Upload size={14} aria-hidden="true" />{label}
      </button>
      <span id={statusId} className="mt-file-name" title={shown?.length ? fileSummary(shown) : undefined} role="status">{fileSummary(shown, placeholder)}</span>
      {problem && <span className="text-xs text-[var(--bad)]" role="alert">{problem}</span>}
    </div>
  )
}
