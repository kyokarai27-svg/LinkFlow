<template>
  <div class="auth-shell">
    <!-- 左侧深石板产品舞台（桌面端，克制架构感，零炫彩光斑） -->
    <aside class="auth-stage" aria-hidden="false">
      <div class="stage-grid" aria-hidden="true" />

      <div class="stage-inner">
        <div class="stage-brand">
          <div class="brand-mark">
            <img src="/logo-icon.png" alt="DemoSite" class="brand-logo" />
          </div>
          <div class="brand-text">
            <span class="brand-name">DemoSite</span>
            <span class="brand-tag">{{ locale === 'zh-CN' ? '海外智能分发控制台' : 'Global Distribution Suite' }}</span>
          </div>
        </div>

        <div class="stage-hero">
          <div class="hero-eyebrow">
            <span class="eyebrow-dot" />
            {{ locale === 'zh-CN' ? '多端分发 · 实时大屏 · 持久会话' : 'Multi-Platform · Live Screen · Persistent Session' }}
          </div>
          <h2 class="hero-title">
            {{
              locale === 'zh-CN'
                ? '掌控全球每一条链接与每一次安装转化'
                : 'Command every link, package & install worldwide'
            }}
          </h2>
          <p class="hero-desc">
            {{
              locale === 'zh-CN'
                ? '集智能短链分流、多平台安装包托管、39 国海外落地页、安卓安装器云端管控与实时运营大屏于一体。'
                : 'Unified routing links, multi-platform app distribution, 39-locale landing pages, cloud-controlled Android installer, and real-time analytics.'
            }}
          </p>

          <ul class="feature-list">
            <li class="feature-item">
              <span class="f-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <circle cx="12" cy="12" r="10" />
                  <path d="M2 12h20" />
                  <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
                </svg>
              </span>
              <div>
                <strong>{{ locale === 'zh-CN' ? '39 国海外分发与地区根级隔离' : '39 Global Locales & Region Shield' }}</strong>
                <p>{{ locale === 'zh-CN' ? '智能识别终端平台与语言，支持 RTL 排版与断点续传' : 'Auto platform & language matching with RTL and resumable downloads' }}</p>
              </div>
            </li>
            <li class="feature-item">
              <span class="f-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="5" y="2" width="14" height="20" rx="2" ry="2" />
                  <line x1="12" y1="18" x2="12.01" y2="18" />
                </svg>
              </span>
              <div>
                <strong>{{ locale === 'zh-CN' ? '安卓安装器云端实时管控' : 'Cloud-Controlled Android Installer' }}</strong>
                <p>{{ locale === 'zh-CN' ? '强制更新、稳定硬件指纹与全链路安装耗时云端即时生效' : 'Real-time force update, stable hardware fingerprint & full funnel telemetry' }}</p>
              </div>
            </li>
            <li class="feature-item">
              <span class="f-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <polyline points="22 12 18 12 15 21 9 3 6 12 2 12" />
                </svg>
              </span>
              <div>
                <strong>{{ locale === 'zh-CN' ? '全站与应用级实时数据大屏' : 'Global & App-Level Live Big Screen' }}</strong>
                <p>{{ locale === 'zh-CN' ? '支持公开链接或密码保护，直连与安装器双轨全量洞察' : 'Public or password-protected screens with dual-track install insights' }}</p>
              </div>
            </li>
          </ul>
        </div>

        <div class="stage-footer">
          <button type="button" class="health-pill" @click="checkBackendHealth">
            <span :class="['health-dot', serviceHealth]" />
            <span>
              {{
                serviceHealth === 'online'
                  ? locale === 'zh-CN'
                    ? '后端服务运行正常'
                    : 'Backend Service Online'
                  : serviceHealth === 'checking'
                    ? locale === 'zh-CN'
                      ? '正在检测服务状态...'
                      : 'Checking service...'
                    : locale === 'zh-CN'
                      ? '后端暂不可达（点击重试）'
                      : 'Backend unreachable (retry)'
              }}
            </span>
          </button>
          <span class="stage-meta mono">TLS / JWT Persistent Auth</span>
        </div>
      </div>
    </aside>

    <!-- 右侧极简高对比登录面板 -->
    <main class="auth-panel">
      <div class="panel-topbar">
        <div class="mobile-brand">
          <img src="/logo-icon.png" alt="DemoSite" class="mobile-logo" />
          <span>DemoSite</span>
        </div>
        <div class="panel-tools">
          <button class="tool-btn" type="button" @click="router.push('/')">
            {{ locale === 'zh-CN' ? '产品官网' : 'Website' }}
          </button>
          <button
            class="tool-btn"
            type="button"
            :title="isDark ? t('nav.themeLight') : t('nav.themeDark')"
            @click="toggleTheme"
          >
            <el-icon :size="15"><Sunny v-if="isDark" /><Moon v-else /></el-icon>
          </button>
          <button class="tool-btn" type="button" @click="toggleLang">
            {{ locale === 'zh-CN' ? 'EN' : '中文' }}
          </button>
        </div>
      </div>

      <div class="panel-body">
        <div class="auth-card">
          <div class="card-head">
            <h1>{{ locale === 'zh-CN' ? '欢迎回来' : 'Welcome back' }}</h1>
            <p>
              {{
                locale === 'zh-CN'
                  ? '登录 DemoSite 管理控制台，继续管理分发与实时数据'
                  : 'Sign in to your DemoSite console to manage links, packages and live analytics'
              }}
            </p>
          </div>

          <transition name="fade-slide">
            <div v-if="errorMsg" class="auth-alert" role="alert">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" width="16" height="16">
                <circle cx="12" cy="12" r="10" />
                <line x1="12" y1="8" x2="12" y2="12" />
                <line x1="12" y1="16" x2="12.01" y2="16" />
              </svg>
              <span>{{ errorMsg }}</span>
            </div>
          </transition>

          <el-form
            ref="formRef"
            :model="form"
            :rules="rules"
            label-position="top"
            hide-required-asterisk
            class="auth-form"
            @submit.prevent="handleLogin"
          >
            <el-form-item :label="t('auth.username')" prop="username">
              <el-input
                v-model.trim="form.username"
                :placeholder="locale === 'zh-CN' ? '请输入管理员账号' : 'Enter admin username'"
                :prefix-icon="User"
                size="large"
                clearable
                autocomplete="username"
                @input="errorMsg = ''"
              />
            </el-form-item>

            <el-form-item :label="t('auth.password')" prop="password">
              <el-input
                v-model="form.password"
                type="password"
                :placeholder="locale === 'zh-CN' ? '请输入登录密码' : 'Enter your password'"
                :prefix-icon="Lock"
                size="large"
                show-password
                autocomplete="current-password"
                @input="errorMsg = ''"
                @keyup="onPasswordKeyEvent"
              />
              <div v-if="capsLockOn" class="caps-hint">
                {{ locale === 'zh-CN' ? '注意：当前已开启大写锁定 (Caps Lock)' : 'Caps Lock is on' }}
              </div>
            </el-form-item>

            <div class="auth-options">
              <el-checkbox v-model="form.remember">
                {{ locale === 'zh-CN' ? '保持登录状态（30 天，重启服务不掉线）' : 'Keep me signed in (30 days)' }}
              </el-checkbox>
            </div>

            <el-button
              type="primary"
              size="large"
              class="submit-btn"
              :loading="loading"
              native-type="submit"
            >
              <span>{{ loading ? (locale === 'zh-CN' ? '正在验证身份...' : 'Signing in...') : t('auth.login') }}</span>
            </el-button>
          </el-form>

          <div class="card-foot">
            <span class="session-note">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" width="14" height="14">
                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
              </svg>
              {{
                locale === 'zh-CN'
                  ? '令牌持久化校验 · 后端重启后自动保持在线'
                  : 'Persistent token verification · Survives backend restarts'
              }}
            </span>
          </div>
        </div>
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { User, Lock, Sunny, Moon } from '@element-plus/icons-vue'
import type { FormInstance } from 'element-plus'
import http from '@/admin/services/http'
import { useTheme } from '@/admin/composables/useTheme'

const { t, locale } = useI18n()
const router = useRouter()
const route = useRoute()
const { isDark, toggleTheme } = useTheme()

const formRef = ref<FormInstance>()
const loading = ref(false)
const errorMsg = ref('')
const capsLockOn = ref(false)
const serviceHealth = ref<'checking' | 'online' | 'offline'>('checking')
let unmounted = false
let healthSeq = 0

const form = reactive({
  username: localStorage.getItem('lf_last_username') || '',
  password: '',
  remember: true,
})

const rules = {
  username: [
    {
      required: true,
      message: () => (locale.value === 'zh-CN' ? '请输入用户名' : 'Username is required'),
      trigger: 'blur',
    },
  ],
  password: [
    {
      required: true,
      message: () => (locale.value === 'zh-CN' ? '请输入密码' : 'Password is required'),
      trigger: 'blur',
    },
  ],
}

function toggleLang() {
  const next = locale.value === 'zh-CN' ? 'en' : 'zh-CN'
  locale.value = next
  localStorage.setItem('lang', next)
}

function onPasswordKeyEvent(ev: KeyboardEvent) {
  if (typeof ev.getModifierState === 'function') {
    capsLockOn.value = ev.getModifierState('CapsLock')
  }
}

async function checkBackendHealth() {
  const seq = ++healthSeq
  serviceHealth.value = 'checking'
  try {
    const resp = await fetch('/api/install/status', { cache: 'no-store' })
    if (unmounted || seq !== healthSeq) return
    serviceHealth.value = resp.ok ? 'online' : 'offline'
  } catch {
    if (!unmounted && seq === healthSeq) {
      serviceHealth.value = 'offline'
    }
  }
}

function resolveSafeRedirect(): string {
  const raw = typeof route.query.redirect === 'string' ? route.query.redirect.trim() : ''
  const pathOnly = raw.split('?')[0]
  if (raw && raw.startsWith('/') && !raw.startsWith('//') && pathOnly !== '/' && pathOnly !== '/login') {
    return raw
  }
  return '/dashboard'
}

async function handleLogin() {
  errorMsg.value = ''
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  loading.value = true
  try {
    const res: any = await http.post('/admin/auth/login', {
      username: form.username,
      password: form.password,
      remember: form.remember,
    })
    if (unmounted) return
    localStorage.setItem('token', res.data.token)
    localStorage.setItem('lf_last_username', form.username)
    await router.replace(resolveSafeRedirect())
  } catch (err: any) {
    if (unmounted) return
    if (!err?.message && !err?.code) {
      errorMsg.value =
        locale.value === 'zh-CN'
          ? '无法连接后端服务，请确认后端已启动后重试'
          : 'Unable to reach backend service, please retry'
      serviceHealth.value = 'offline'
    } else {
      errorMsg.value = err?.message || (locale.value === 'zh-CN' ? '用户名或密码错误' : 'Invalid credentials')
    }
  } finally {
    if (!unmounted) loading.value = false
  }
}

onMounted(() => {
  checkBackendHealth()
})

onUnmounted(() => {
  unmounted = true
  healthSeq++
})
</script>

<style scoped lang="scss">
.auth-shell {
  min-height: 100vh;
  display: grid;
  grid-template-columns: minmax(0, 1.12fr) minmax(0, 0.88fr);
  background: var(--nc-bg);

  @media (max-width: 980px) {
    grid-template-columns: 1fr;
  }
}

/* ==================== Left Architectural Showcase ==================== */
.auth-stage {
  position: relative;
  overflow: hidden;
  background: #0b0c0f;
  color: #f4f4f5;
  display: flex;
  flex-direction: column;
  padding: 44px 56px;

  @media (max-width: 980px) {
    display: none;
  }
}

.stage-grid {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.03) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.03) 1px, transparent 1px);
  background-size: 40px 40px;
}

.stage-inner {
  position: relative;
  z-index: 2;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  height: 100%;
  max-width: 560px;
}

.stage-brand {
  display: flex;
  align-items: center;
  gap: 13px;
}

.brand-mark {
  width: 42px;
  height: 42px;
  border-radius: 11px;
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  box-shadow: 0 10px 26px rgba(0, 0, 0, 0.35);
}

.brand-logo {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: contain;
}

.brand-text {
  display: flex;
  flex-direction: column;
}

.brand-name {
  font-size: 19px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: #ffffff;
}

.brand-tag {
  font-size: 11.5px;
  color: #94a3b8;
  margin-top: 1px;
}

.stage-hero {
  margin: auto 0;
  padding: 36px 0;
}

.hero-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 10px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  color: #cbd5e1;
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(255, 255, 255, 0.1);
  margin-bottom: 20px;
}

.eyebrow-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #3b82f6;
}

.hero-title {
  margin: 0;
  font-size: clamp(28px, 2.8vw, 36px);
  font-weight: 800;
  line-height: 1.24;
  letter-spacing: -0.025em;
  color: #ffffff;
}

.hero-desc {
  margin: 16px 0 30px;
  font-size: 14.5px;
  line-height: 1.7;
  color: #94a3b8;
}

.feature-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.feature-item {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 14px 16px;
  border-radius: 14px;
  background: rgba(15, 23, 42, 0.56);
  border: 1px solid rgba(148, 163, 184, 0.14);
  backdrop-filter: blur(10px);
  transition: border-color 0.2s ease, transform 0.2s ease;

  &:hover {
    border-color: rgba(96, 165, 250, 0.34);
    transform: translateX(3px);
  }

  strong {
    display: block;
    font-size: 13.5px;
    font-weight: 700;
    color: #f1f5f9;
  }

  p {
    margin: 3px 0 0;
    font-size: 12.5px;
    color: #94a3b8;
    line-height: 1.5;
  }
}

.f-icon {
  width: 32px;
  height: 32px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(255, 255, 255, 0.1);
  color: #cbd5e1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;

  svg {
    width: 16px;
    height: 16px;
  }
}

.stage-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 16px;
  border-top: 1px solid rgba(148, 163, 184, 0.14);
}

.health-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 12px;
  border-radius: 999px;
  border: 1px solid rgba(148, 163, 184, 0.2);
  background: rgba(15, 23, 42, 0.65);
  color: #cbd5e1;
  font-size: 12px;
  cursor: pointer;
  transition: border-color 0.15s ease;

  &:hover {
    border-color: rgba(148, 163, 184, 0.45);
  }
}

.health-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;

  &.online {
    background: #10b981;
    box-shadow: 0 0 10px #10b981;
  }

  &.checking {
    background: #f59e0b;
  }

  &.offline {
    background: #ef4444;
    box-shadow: 0 0 10px #ef4444;
  }
}

.stage-meta {
  font-size: 11.5px;
  color: #64748b;
}

/* ==================== Right Sign-In Panel ==================== */
.auth-panel {
  position: relative;
  display: flex;
  flex-direction: column;
  padding: 24px 32px 32px;
  background: var(--nc-bg);

  @media (max-width: 640px) {
    padding: 18px 18px 24px;
  }
}

.panel-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 36px;
}

.mobile-brand {
  display: none;
  align-items: center;
  gap: 9px;
  font-size: 17px;
  font-weight: 800;
  color: var(--nc-text-strong);

  @media (max-width: 980px) {
    display: inline-flex;
  }
}

.mobile-logo {
  width: 28px;
  height: 28px;
  object-fit: contain;
}

.panel-tools {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.tool-btn {
  height: 34px;
  min-width: 34px;
  padding: 0 11px;
  border-radius: 10px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);
  color: var(--nc-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s ease;

  &:hover {
    color: var(--nc-primary);
    border-color: var(--nc-primary-border);
  }
}

.panel-body {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px 0;
}

.auth-card {
  width: 100%;
  max-width: 416px;
  padding: 36px 34px 28px;
  border-radius: 20px;
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  box-shadow: 0 24px 60px -18px rgba(15, 23, 42, 0.14);

  @media (max-width: 640px) {
    padding: 26px 22px 22px;
    border-radius: 16px;
  }
}

.card-head {
  margin-bottom: 24px;

  h1 {
    margin: 0;
    font-size: 24px;
    font-weight: 800;
    letter-spacing: -0.025em;
    color: var(--nc-text-strong);
  }

  p {
    margin: 7px 0 0;
    font-size: 13.5px;
    line-height: 1.55;
    color: var(--nc-text-secondary);
  }
}

.auth-alert {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 12px;
  margin-bottom: 18px;
  border-radius: 10px;
  background: rgba(239, 68, 68, 0.09);
  border: 1px solid rgba(239, 68, 68, 0.28);
  color: #dc2626;
  font-size: 13px;
  font-weight: 500;

  svg {
    flex-shrink: 0;
  }
}

.auth-form {
  :deep(.el-form-item__label) {
    font-size: 12.5px;
    font-weight: 600;
    color: var(--nc-text-strong);
    padding-bottom: 5px;
  }

  :deep(.el-input__wrapper) {
    border-radius: 11px;
    padding: 4px 12px;
    box-shadow: 0 0 0 1px var(--nc-border) inset;
    transition: box-shadow 0.15s ease;

    &.is-focus {
      box-shadow: 0 0 0 1.5px var(--nc-primary) inset, 0 0 0 4px rgba(37, 99, 235, 0.12);
    }
  }
}

.caps-hint {
  margin-top: 5px;
  font-size: 11.5px;
  color: #d97706;
}

.auth-options {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 2px 0 18px;

  :deep(.el-checkbox__label) {
    font-size: 12.5px;
    color: var(--nc-text-secondary);
  }
}

.submit-btn {
  width: 100%;
  height: 44px;
  border-radius: 8px;
  border: none;
  font-size: 14.5px;
  font-weight: 600;
  background: #18181b;
  box-shadow: 0 1px 2px rgba(9, 9, 11, 0.14);
  transition: background-color 0.14s ease;

  &:hover {
    background: #27272a;
  }
}

.card-foot {
  margin-top: 22px;
  padding-top: 16px;
  border-top: 1px solid var(--nc-border);
  display: flex;
  justify-content: center;
}

.session-note {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--nc-text-muted);
}

.fade-slide-enter-active,
.fade-slide-leave-active {
  transition: all 0.2s ease;
}

.fade-slide-enter-from,
.fade-slide-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
</style>
