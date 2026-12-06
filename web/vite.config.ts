import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

/**
 * 分包策略：只做「路由级懒加载」，不手动拆 vendor。
 *
 * 实测（`vite build`，gzip 前）：
 *   - 单入口 + 无懒加载（基线）：index.js 355.91 kB / gzip 120.25 kB
 *   - 手动拆 react+motion：首屏 380.83 kB（54.64 + 164.80 + 161.37）——反而更大，
 *     因为拆出去的 vendor chunk 依然要在首屏加载，只是多了一层模块包装
 *   - 只做路由懒加载：index.js 324.37 kB / gzip 111.61 kB，且阅读页/卡片库/
 *     知乎主页/海报按需加载
 *
 * 结论：这个应用的第三方依赖（react + motion）本来就是首屏必需的，
 * 手动拆 vendor 只会增加首屏体积；真正能减的是「非首屏页面」。
 * 页面级懒加载在 App.tsx 用 React.lazy 完成，这里保持默认分包即可。
 */
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: { '/api': { target: 'http://127.0.0.1:8787', changeOrigin: false } },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
  },
})
