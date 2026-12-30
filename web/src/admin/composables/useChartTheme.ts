// ECharts 主题:颜色一律从 global.scss 的 CSS token 读,并支持浅色/暗色主题切换时实时失效重算。
import { ref } from 'vue'

/** 解析结果缓存:切换主题时由 invalidateChartThemeCache 清空 */
const cache = new Map<string, string>()

/** 响应式主题版本号:ECharts computed 内读取它即可在主题切换时自动重绘 */
export const chartThemeVersion = ref(0)

export function invalidateChartThemeCache() {
  cache.clear()
  chartThemeVersion.value++
}

function token(name: string, fallback: string): string {
  // 触发响应式依赖,让引用 CHART_COLORS 的 computed 在主题切换后自动重新求值
  void chartThemeVersion.value
  const hit = cache.get(name)
  if (hit) return hit
  if (typeof document === 'undefined') return fallback
  const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  const val = v || fallback
  cache.set(name, val)
  return val
}

export const CHART_COLORS = {
  get primary() { return token('--nc-primary', '#3b82f6') },
  get primaryDark() { return token('--nc-primary-dark', '#2563eb') },
  get success() { return token('--nc-success', '#10b981') },
  get warning() { return token('--nc-warning', '#f59e0b') },
  get danger() { return token('--nc-danger', '#ef4444') },
  get purple() { return token('--nc-violet', '#8b5cf6') },
  get pink() { return token('--nc-pink', '#ec4899') },
  get teal() { return token('--nc-teal', '#14b8a6') },
  get text() { return token('--nc-text', '#1e293b') },
  get textSecondary() { return token('--nc-text-secondary', '#64748b') },
  get textMuted() { return token('--nc-text-muted', '#94a3b8') },
  get border() { return token('--nc-border', '#e2e8f0') },
  get bg() { return token('--nc-bg', '#f8fafc') },
  get surface() { return token('--nc-bg-card', '#ffffff') },
}

export function getChartPalette(): string[] {
  return [
    CHART_COLORS.primary,
    CHART_COLORS.success,
    CHART_COLORS.warning,
    CHART_COLORS.danger,
    CHART_COLORS.purple,
    CHART_COLORS.pink,
    CHART_COLORS.teal,
    CHART_COLORS.primaryDark,
  ]
}

export const CHART_PALETTE: string[] = new Proxy([] as string[], {
  get(_t, prop) {
    const p = getChartPalette()
    const v = (p as unknown as Record<string | symbol, unknown>)[prop]
    return typeof v === 'function' ? (v as (...a: unknown[]) => unknown).bind(p) : v
  },
})

export function getBaseGrid() {
  return {
    left: '3%',
    right: '4%',
    bottom: '3%',
    top: '12%',
    containLabel: true,
  }
}

export function getBaseTooltip() {
  return {
    trigger: 'axis' as const,
    backgroundColor: 'rgba(11, 18, 34, 0.94)',
    borderColor: 'rgba(96, 165, 250, 0.28)',
    borderWidth: 1,
    padding: [10, 14],
    textStyle: {
      color: '#f8fafc',
      fontSize: 12.5,
    },
    extraCssText: 'border-radius: 10px; box-shadow: 0 12px 30px rgba(15, 23, 42, 0.32); backdrop-filter: blur(8px);',
    axisPointer: {
      type: 'shadow' as const,
      shadowStyle: {
        color: 'rgba(37, 99, 235, 0.08)',
      },
    },
  }
}

export function getBaseAxis() {
  return {
    axisLine: { lineStyle: { color: CHART_COLORS.border } },
    axisTick: { show: false },
    axisLabel: { color: CHART_COLORS.textSecondary, fontSize: 12 },
    splitLine: { lineStyle: { color: CHART_COLORS.border, type: 'dashed' as const } },
  }
}
