import { useCallback } from 'react'
import { useToast } from '../ui/Feedback'
import { applyInstant, type InstantChange } from './instantChange'

/** 不走 PATCH /api/config 的设置项即时生效 + 5 秒撤销（见 instantChange.ts）。返回是否写入成功，失败时调用方回滚控件。 */
export function useInstant() {
  const toast = useToast()
  return useCallback(<T,>(change: InstantChange<T>) => applyInstant(change, toast), [toast])
}
