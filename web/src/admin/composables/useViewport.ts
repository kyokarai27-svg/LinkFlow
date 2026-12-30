import { ref, computed, readonly } from 'vue'

// 全局共享一个 resize 监听。
// 每个组件各自 addEventListener('resize') 的话,页面上有几个图表就有几个监听器,
// 拖窗口时会重复触发同一批重算。这里做成模块级单例,组件只读状态。

const width = ref(typeof window !== 'undefined' ? window.innerWidth : 1440)

if (typeof window !== 'undefined') {
  let frame = 0
  window.addEventListener(
    'resize',
    () => {
      // rAF 节流:resize 事件在拖拽时每秒能触发上百次,
      // 不节流的话每次都会让所有图表重算 option
      if (frame) return
      frame = requestAnimationFrame(() => {
        width.value = window.innerWidth
        frame = 0
      })
    },
    { passive: true },
  )
}

/**
 * 视口断点。断点值与 global.scss 中的媒体查询保持一致:
 *   640  手机
 *   900  平板 / 侧栏收起阈值
 *   1280 小屏笔记本
 */
export function useViewport() {
  return {
    width: readonly(width),
    isMobile: computed(() => width.value <= 640),
    isNarrow: computed(() => width.value <= 900),
    isCompact: computed(() => width.value <= 1280),
  }
}
