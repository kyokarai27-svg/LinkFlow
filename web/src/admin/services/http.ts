import axios, { type AxiosError, type AxiosResponse } from 'axios'
import { ElMessage } from 'element-plus'

const http = axios.create({
  baseURL: '/api',
  timeout: 20000,
})

http.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// 防止重复提示
let authRedirecting = false

// 5 秒内同消息去重,避免刷屏
const recentMessages = new Map<string, number>()
function showError(msg: string) {
  const now = Date.now()
  const last = recentMessages.get(msg) || 0
  if (now - last < 5000) return
  recentMessages.set(msg, now)
  ElMessage.error(msg)
}

function isLoginRequest(url?: string): boolean {
  return typeof url === 'string' && url.includes('/admin/auth/login')
}

function isPublicRoute(pathOnly: string): boolean {
  return (
    pathOnly === '/' ||
    pathOnly === '/login' ||
    pathOnly === '/home' ||
    pathOnly === '/website' ||
    pathOnly === '/install' ||
    pathOnly.startsWith('/screen/')
  )
}

function handleAuthError(): void {
  if (authRedirecting) return
  authRedirecting = true
  localStorage.removeItem('token')
  const rawHash = window.location.hash
  const fullPath = rawHash ? rawHash.replace(/^#/, '') || '/' : '/'
  const pathOnly = fullPath.split('?')[0] || '/'
  if (isPublicRoute(pathOnly)) {
    setTimeout(() => { authRedirecting = false }, 2000)
    return
  }
  if (fullPath.startsWith('/')) {
    window.location.hash = `#/login?redirect=${encodeURIComponent(fullPath)}`
  } else {
    window.location.hash = '#/login'
  }
  setTimeout(() => { authRedirecting = false }, 2000)
}

http.interceptors.response.use(
  // === 成功路径(HTTP 2xx)===
  (response: AxiosResponse) => {
    const { data } = response
    // 兼容旧式响应:body code !== 0 视为业务错误
    if (data && typeof data.code === 'number' && data.code !== 0) {
      if (data.code === 401 && !isLoginRequest(response.config?.url)) handleAuthError()
      else if (!isLoginRequest(response.config?.url)) showError(data.message || '请求失败')
      return Promise.reject(data)
    }
    return data
  },

  // === 错误路径(HTTP 4xx/5xx)===
  (error: AxiosError<any>) => {
    if (!error.response) {
      // 超时与网络中断区分提示：绝不清除本地 token
      if (!isLoginRequest(error.config?.url)) {
        const isTimeout = error.code === 'ECONNABORTED' || String(error.message || '').toLowerCase().includes('timeout')
        showError(isTimeout ? '请求超时，请稍后重试' : '服务连接中断或正在重启，登录状态已保留')
      }
      return Promise.reject(error)
    }
    const status = error.response.status
    const data: any = error.response.data || {}

    if (status === 401) {
      if (!isLoginRequest(error.config?.url)) {
        handleAuthError()
      }
      return Promise.reject(data)
    }

    if (status === 502 || status === 503 || status === 504) {
      // 后端重启/DB 瞬态抖动：绝不清除 token，仅温和提示
      if (!isLoginRequest(error.config?.url)) {
        showError(data?.message || '服务正在启动或短暂不可用，请稍后重试')
      }
      return Promise.reject(data)
    }

    // 通用错误提示
    if (!isLoginRequest(error.config?.url)) {
      const msg = data?.message || `请求失败 (HTTP ${status})`
      showError(msg)
    }
    return Promise.reject(data)
  },
)

export default http
