import { api } from '../api'
import { AI_CONFIG_QUERY_KEY, aiConfigState, type AIConfigState } from '../aiChat'
import { useQuery } from '../hooks/useQuery'

// v4 P13：AI 模型是否已配置（抽屉、AI 工作台、⌘K 共用一份缓存）。
// 只在这些面板打开时取数（不进外壳首屏）；每次打开都重新核对一次，先显示上次的结果。

export function useAIConfigState(enabled = true): AIConfigState {
  const query = useQuery(enabled ? AI_CONFIG_QUERY_KEY : null, () => api.aiConfig())
  return aiConfigState(query.data, query.error)
}
