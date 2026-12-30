import { ref, computed } from 'vue'
import { invalidateChartThemeCache } from './useChartTheme'

export type ThemeMode = 'light' | 'dark'

const STORAGE_KEY = 'demosite-theme'

function readInitialTheme(): ThemeMode {
  if (typeof window === 'undefined') return 'light'
  const saved = localStorage.getItem(STORAGE_KEY)
  if (saved === 'light' || saved === 'dark') return saved
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

const mode = ref<ThemeMode>(readInitialTheme())
const themeVersion = ref(0)

function applyThemeToDOM(next: ThemeMode) {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  root.classList.toggle('dark', next === 'dark')
  root.setAttribute('data-theme', next)
  invalidateChartThemeCache()
  themeVersion.value++
}

// 启动时立即同步一次 DOM,避免首次渲染闪烁
applyThemeToDOM(mode.value)

export function useTheme() {
  const isDark = computed(() => mode.value === 'dark')

  function setTheme(next: ThemeMode) {
    if (mode.value === next) return
    mode.value = next
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(STORAGE_KEY, next)
    }
    applyThemeToDOM(next)
  }

  function toggleTheme() {
    setTheme(mode.value === 'dark' ? 'light' : 'dark')
  }

  return {
    theme: mode,
    isDark,
    themeVersion,
    setTheme,
    toggleTheme,
  }
}
