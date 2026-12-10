import { readFile } from 'node:fs/promises'
import { readdir } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createRequire } from 'node:module'
import { execFileSync } from 'node:child_process'
import { rm } from 'node:fs/promises'
import { ESLint } from 'eslint'
const require = createRequire(import.meta.url)

// fileURLToPath 在 Windows（D:\…）与 POSIX（/home/…）上都返回可用的绝对路径。
const root = fileURLToPath(new URL('..', import.meta.url))
const outDir = join(root, '.lint-dist')
await rm(outDir, { recursive: true, force: true })
try {
  execFileSync(process.execPath, [join(root, 'node_modules/typescript/bin/tsc'), '--noEmit', 'false', '--outDir', outDir, '--declaration', 'false', '--sourceMap', 'false', '--incremental', 'false'], { cwd: root, stdio: 'inherit' })
  const eslint = new ESLint({ cwd: root })
  const results = await eslint.lintFiles([join(outDir, 'src/**/*.js')])
  const formatter = await eslint.loadFormatter('stylish')
  const text = formatter.format(results)
  if (text) process.stdout.write(text)
  // AGENTS.md 要求 0 error / 0 warning：warning 同样让 lint 失败。
  const problems = results.reduce((count, result) => count + result.errorCount + result.warningCount, 0)
  process.exitCode = problems > 0 ? 1 : 0
} finally {
  await rm(outDir, { recursive: true, force: true })
}
