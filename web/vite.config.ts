import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [
    vue(),
    AutoImport({
      resolvers: [ElementPlusResolver()],
    }),
    Components({
      resolvers: [ElementPlusResolver()],
    }),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    port: 9100,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:9110',
        changeOrigin: true,
      },
      '/d': {
        target: 'http://127.0.0.1:9110',
        changeOrigin: true,
      },
      '/pixel.js': {
        target: 'http://127.0.0.1:9110',
        changeOrigin: true,
      },
      '/p': {
        target: 'http://127.0.0.1:9110',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    assetsDir: 'assets',
  },
  optimizeDeps: {
    // 让 Vite 启动时就扫描所有 vue/ts 文件(而不是等待懒加载),避免
    // 后续按需引入新的 element-plus 组件触发 re-optimize → 旧哈希失效 → 504
    entries: [
      './index.html',
      './src/**/*.vue',
      './src/**/*.ts',
    ],
    // 显式预 bundle 每一个项目用到的 element-plus 组件样式。
    // 治本:新增页面引入这里已有的组件不会再触发重新优化;
    // 若真的引入了列表外的新组件,把它追加进来即可。
    include: [
      'element-plus/es',
      'element-plus/es/components/alert/style/css',
      'element-plus/es/components/button/style/css',
      'element-plus/es/components/color-picker/style/css',
      'element-plus/es/components/date-picker/style/css',
      'element-plus/es/components/dialog/style/css',
      'element-plus/es/components/divider/style/css',
      'element-plus/es/components/drawer/style/css',
      'element-plus/es/components/dropdown/style/css',
      'element-plus/es/components/dropdown-item/style/css',
      'element-plus/es/components/dropdown-menu/style/css',
      'element-plus/es/components/form/style/css',
      'element-plus/es/components/form-item/style/css',
      'element-plus/es/components/icon/style/css',
      'element-plus/es/components/input/style/css',
      'element-plus/es/components/input-number/style/css',
      'element-plus/es/components/menu/style/css',
      'element-plus/es/components/menu-item/style/css',
      'element-plus/es/components/option/style/css',
      'element-plus/es/components/option-group/style/css',
      'element-plus/es/components/pagination/style/css',
      'element-plus/es/components/popconfirm/style/css',
      'element-plus/es/components/progress/style/css',
      'element-plus/es/components/radio/style/css',
      'element-plus/es/components/radio-button/style/css',
      'element-plus/es/components/radio-group/style/css',
      'element-plus/es/components/select/style/css',
      'element-plus/es/components/slider/style/css',
      'element-plus/es/components/switch/style/css',
      'element-plus/es/components/tab-pane/style/css',
      'element-plus/es/components/table/style/css',
      'element-plus/es/components/table-column/style/css',
      'element-plus/es/components/tabs/style/css',
      'element-plus/es/components/tag/style/css',
      'element-plus/es/components/tooltip/style/css',
      'element-plus/es/components/message/style/css',
      'element-plus/es/components/message-box/style/css',
      'element-plus/es/components/loading/style/css',
    ],
  },
})
