// 证券“名称 + 代码”的展示规则（方案 V1 / 产品原则 5：代码永远带名称）。
// 纯函数，无 DOM 依赖；node --test 行为测试见 secNameModel.test.mjs。

/** 名称缺失时的提示（后端已在后台补名）。 */
export const NAME_PENDING = '名称同步中'

/** 去掉首尾空白，并去掉汉字之间的空白（通达信清单把三字简称补齐成“五 粮 液”）；与代码相同的“名称”视为缺失（旧接口曾用代码冒充名称）。 */
export function cleanSecName(code: string, name: string | null | undefined): string {
  const n = (name ?? '').trim().replace(/(\p{Script=Han})\s+(?=\p{Script=Han})/gu, '$1')
  return n && n !== code.trim() ? n : ''
}

/** 纯文本形式：“贵州茅台 600519”；缺名时“600519（名称同步中）”。用于 title、toast、aria-label 等。 */
export function secLabel(code: string, name: string | null | undefined): string {
  const n = cleanSecName(code, name)
  return n ? `${n} ${code}` : `${code}（${NAME_PENDING}）`
}
