import { readFile } from 'node:fs/promises'
import { readdir } from 'node:fs/promises'
import { join } from 'node:path'
import { createRequire } from 'node:module'
import { execFileSync } from 'node:child_process'
import { rm } from 'node:fs/promises'
import { ESLint } from 'eslint'
const require = createRequire(import.meta.url)

const root = new URL('..', import.meta.url).pathname.replace(/^\//, '')
const outDir = join(root, '.lint-dist')
await rm(outDir, { recursive: true, force: true })
try {
  execFileSync(process.execPath, [join(root, 'node_modules/typescript/bin/tsc'), '--noEmit', 'false', '--outDir', outDir, '--declaration', 'false', '--sourceMap', 'false', '--incremental', 'false'], { cwd: root, stdio: 'inherit' })
  const eslint = new ESLint({ cwd: root })
  const results = await eslint.lintFiles([join(outDir, 'src/**/*.js')])
  const formatter = await eslint.loadFormatter('stylish')
  const text = formatter.format(results)
  if (text) process.stdout.write(text)
  process.exitCode = results.reduce((count, result) => count + result.errorCount, 0) > 0 ? 1 : 0
} finally {
  await rm(outDir, { recursive: true, force: true })
}
