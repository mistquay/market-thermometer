// node --test 的模块钩子：让 *.test.mjs 能直接 import .tsx 组件做行为测试。
// - .tsx 用 Vite 自带的 Oxc 转译（JSX → react/jsx-runtime，擦除类型），不引入新的依赖；
// - 源码里的无扩展名相对导入（'../fmt'、'./stateViewsModel'）按 .ts → .tsx 补全，与 Vite / tsc 的解析一致。
// .ts 仍由 Node 原生类型剥离加载。由 ./registerTsx.mjs 通过 module.register 注册。
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

const RELATIVE = /^\.\.?\//
const HAS_EXTENSION = /\.[cm]?[jt]sx?$|\.json$/
const RETRY_CODES = new Set(['ERR_MODULE_NOT_FOUND', 'ERR_UNSUPPORTED_DIR_IMPORT'])

export async function resolve(specifier, context, nextResolve) {
  try {
    return await nextResolve(specifier, context)
  } catch (error) {
    if (!RETRY_CODES.has(error?.code) || !RELATIVE.test(specifier) || HAS_EXTENSION.test(specifier)) throw error
    for (const extension of ['.ts', '.tsx']) {
      try {
        return await nextResolve(specifier + extension, context)
      } catch {
        // 换下一个扩展名
      }
    }
    throw error
  }
}

let transform
export async function load(url, context, nextLoad) {
  if (!url.startsWith('file:') || !url.endsWith('.tsx')) return nextLoad(url, context)
  transform ??= (await import('vite')).transformWithOxc
  const filename = fileURLToPath(url)
  const { code } = await transform(await readFile(filename, 'utf8'), filename, { lang: 'tsx', jsx: { runtime: 'automatic' } })
  return { format: 'module', source: code, shortCircuit: true }
}
