import { createContext } from 'react'
import type { Overview } from './api'

export const OverviewDataContext = createContext<{
  data: Overview | undefined
  setData: (data: Overview) => void
}>({ data: undefined, setData: () => {} })
