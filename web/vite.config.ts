import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { routePreloadPlugin } from './src/routePreload.ts'

// 构建产物输出到 Go 的 embed 目录；开发时把 /api 代理到本地 Go 服务。
export default defineConfig({
  // v4 P1：构建时按一级页生成首屏预加载表注入 index.html（只加预加载提示，不改分块切分）。
  plugins: [react(), tailwindcss(), routePreloadPlugin()],
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    // ECharts 按需注册后仍需单一分块约 655 kB。历史内部切分会破坏构造顺序，禁止 code splitting。
    chunkSizeWarningLimit: 700,
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
        headers: { origin: 'http://127.0.0.1:8080' },
      },
    },
  },
})
