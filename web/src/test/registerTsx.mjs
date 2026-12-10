// 在测试文件顶部 `import '../test/registerTsx.mjs'`，之后用动态 import 加载 .tsx：
//   const { EmptyState } = await import('./StateViews.tsx')
// 静态 import 会在钩子注册前完成解析，所以 .tsx 必须动态导入。
import { register } from 'node:module'

register('./tsxHooks.mjs', import.meta.url)
