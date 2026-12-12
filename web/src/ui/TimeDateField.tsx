import { useEffect, useState, type InputHTMLAttributes } from 'react'
import { normalizeHHMM, normalizeYMD } from './controlsModel'

type FieldProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'type'> & {
  value: string
  /** 失焦或回车时、写法合法且与当前值不同才调用；值已规整成标准格式（允许清空时可能是空串）。 */
  onCommit: (value: string) => void
  /** 允许清空（例如免打扰时段两项都清空表示不设置）。 */
  allowEmpty?: boolean
}

/**
 * v4 P18（复评 P2-12）：自绘的时间 / 日期框。普通文本框 + 规整函数，显示与保存都是 24 小时制 HH:MM、YYYY-MM-DD，
 * 不随浏览器语言变；写法不对时框标红、不保存，失焦后退回原值。
 */
function TextField({ value, onCommit, allowEmpty = false, normalize, placeholder, className, ...rest }: FieldProps & { normalize: (raw: string) => string | null }) {
  const [draft, setDraft] = useState(value)
  const [invalid, setInvalid] = useState(false)
  useEffect(() => { setDraft(value); setInvalid(false) }, [value])
  const commit = () => {
    const next = normalize(draft)
    if (next === null || (next === '' && !allowEmpty)) {
      setInvalid(true)
      return
    }
    setInvalid(false)
    setDraft(next)
    if (next !== value) onCommit(next)
  }
  return (
    <input {...rest} type="text" className={className} value={draft} placeholder={placeholder} autoComplete="off" spellCheck={false}
      aria-invalid={invalid || rest['aria-invalid'] ? true : undefined}
      onChange={(e) => { setDraft(e.target.value); setInvalid(false) }}
      onBlur={() => { commit(); if (normalize(draft) === null) { setDraft(value); setInvalid(false) } }}
      onKeyDown={(e) => { if (e.key === 'Enter') commit() }} />
  )
}

/** 24 小时制时间框（HH:MM）。 */
export function TimeField(props: FieldProps) {
  return <TextField inputMode="numeric" maxLength={5} placeholder="HH:MM" {...props} normalize={normalizeHHMM} style={{ width: '4.75rem', ...props.style }} />
}

/** 日期框（YYYY-MM-DD）。 */
export function DateField(props: FieldProps) {
  return <TextField inputMode="numeric" maxLength={10} placeholder="YYYY-MM-DD" {...props} normalize={normalizeYMD} style={{ width: '7.5rem', ...props.style }} />
}
