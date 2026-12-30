<template>
  <el-container class="layout-container">
    <!-- 窄屏遮罩 -->
    <div v-if="navOpen" class="nav-backdrop" @click="navOpen = false" />

    <!-- 侧边导航（克制深石板架构侧栏，零多余光斑与霓虹） -->
    <el-aside
      :width="asideCollapsed ? '66px' : '226px'"
      :class="['layout-aside', { 'is-open': navOpen, 'is-collapsed': asideCollapsed }]"
    >
      <div class="logo" @click="router.push('/dashboard')">
        <img src="/logo-icon.png" alt="DemoSite" class="logo-img" />
        <img v-if="!asideCollapsed" src="/wordmark-demosite.svg" alt="DemoSite" class="logo-wordmark" />
      </div>

      <el-menu
        :default-active="activeMenu"
        :collapse="asideCollapsed"
        :collapse-transition="false"
        router
        class="side-menu"
      >
        <el-menu-item index="/dashboard">
          <el-icon><DataAnalysis /></el-icon>
          <template #title>{{ t('nav.dashboard') }}</template>
        </el-menu-item>
        <el-menu-item index="/overview">
          <el-icon><Monitor /></el-icon>
          <template #title>{{ t('nav.overviewScreen') }}</template>
        </el-menu-item>
        <el-menu-item index="/links">
          <el-icon><Link /></el-icon>
          <template #title>{{ t('nav.links') }}</template>
        </el-menu-item>
        <el-menu-item index="/packages">
          <el-icon><Box /></el-icon>
          <template #title>{{ t('nav.packages') }}</template>
        </el-menu-item>
        <el-menu-item index="/visitors">
          <el-icon><User /></el-icon>
          <template #title>{{ t('nav.visitors') }}</template>
        </el-menu-item>
        <el-menu-item index="/analytics">
          <el-icon><TrendCharts /></el-icon>
          <template #title>{{ t('nav.analytics') }}</template>
        </el-menu-item>

        <li v-if="!asideCollapsed" class="menu-divider"><span>{{ t('nav.groupTracking') }}</span></li>
        <li v-else class="menu-divider-line" />
        <el-menu-item index="/pixels">
          <el-icon><DataLine /></el-icon>
          <template #title>{{ t('nav.pixels') }}</template>
        </el-menu-item>
        <el-menu-item index="/conversions">
          <el-icon><Histogram /></el-icon>
          <template #title>{{ t('nav.conversions') }}</template>
        </el-menu-item>

        <li v-if="!asideCollapsed" class="menu-divider"><span>{{ t('nav.groupFilter') }}</span></li>
        <li v-else class="menu-divider-line" />
        <el-menu-item index="/cloak">
          <el-icon><Hide /></el-icon>
          <template #title>{{ t('nav.cloak') }}</template>
        </el-menu-item>
        <el-menu-item index="/blocklist">
          <el-icon><Lock /></el-icon>
          <template #title>{{ t('nav.blocklist') }}</template>
        </el-menu-item>

        <li v-if="!asideCollapsed" class="menu-divider"><span>{{ t('nav.groupIntel') }}</span></li>
        <li v-else class="menu-divider-line" />
        <el-menu-item index="/isp">
          <el-icon><Connection /></el-icon>
          <template #title>{{ t('nav.isp') }}</template>
        </el-menu-item>
        <el-menu-item index="/devices">
          <el-icon><Iphone /></el-icon>
          <template #title>{{ t('nav.devices') }}</template>
        </el-menu-item>

        <li v-if="!asideCollapsed" class="menu-divider"><span>{{ t('nav.groupSystem') }}</span></li>
        <li v-else class="menu-divider-line" />
        <el-menu-item index="/settings">
          <el-icon><Setting /></el-icon>
          <template #title>
            <span>{{ t('nav.settings') }}</span>
            <el-badge v-if="systemStore.hasUpdate" is-dot class="nav-update-dot" />
          </template>
        </el-menu-item>
      </el-menu>

      <div class="aside-footer">
        <button
          class="collapse-btn"
          type="button"
          :title="asideCollapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')"
          @click="toggleCollapse"
        >
          <el-icon :size="16"><Expand v-if="asideCollapsed" /><Fold v-else /></el-icon>
          <span v-if="!asideCollapsed">{{ t('nav.collapseSidebar') }}</span>
        </button>
      </div>
    </el-aside>

    <!-- 右侧主区:顶部上下文栏 + 滚动视口 -->
    <div class="layout-right">
      <header class="admin-topbar">
        <div class="topbar-left">
          <button
            class="mobile-nav-btn"
            type="button"
            :aria-expanded="navOpen"
            aria-label="打开导航"
            @click="navOpen = true"
          >
            <el-icon :size="20"><Fold /></el-icon>
          </button>
          <div class="topbar-crumb">
            <span class="crumb-brand">DemoSite</span>
            <span class="crumb-sep">/</span>
            <span class="crumb-current">{{ currentNavTitle }}</span>
          </div>
        </div>

        <div class="topbar-right">
          <el-tooltip
            v-if="systemStore.currentVersion"
            :content="systemStore.hasUpdate ? `v${systemStore.latestVersion} available` : `v${systemStore.currentVersion}`"
          >
            <button
              class="topbar-pill"
              type="button"
              @click="router.push({ path: '/settings', query: { tab: 'update' } })"
            >
              <span class="ver-dot" :class="{ hasUpdate: systemStore.hasUpdate }" />
              <span class="mono">v{{ systemStore.currentVersion }}</span>
            </button>
          </el-tooltip>

          <el-tooltip :content="isDark ? t('nav.themeLight') : t('nav.themeDark')">
            <button class="topbar-icon-btn" type="button" :aria-label="t('nav.toggleTheme')" @click="toggleTheme">
              <el-icon :size="17"><Sunny v-if="isDark" /><Moon v-else /></el-icon>
            </button>
          </el-tooltip>

          <button class="topbar-lang-btn" type="button" @click="toggleLang">
            {{ locale === 'zh-CN' ? 'EN' : '中' }}
          </button>

          <el-dropdown trigger="click" @command="handleCommand">
            <div class="topbar-user">
              <div class="user-avatar">A</div>
              <span class="user-name">Admin</span>
            </div>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="website">{{ locale === 'zh-CN' ? '访问官网' : 'Website' }}</el-dropdown-item>
                <el-dropdown-item command="settings">{{ t('nav.settings') }}</el-dropdown-item>
                <el-dropdown-item command="theme">
                  {{ isDark ? t('nav.themeLight') : t('nav.themeDark') }}
                </el-dropdown-item>
                <el-dropdown-item command="lang">
                  {{ locale === 'zh-CN' ? 'English' : '中文' }}
                </el-dropdown-item>
                <el-dropdown-item command="logout" divided>
                  {{ t('auth.logout') }}
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <el-main class="layout-main">
        <router-view />
      </el-main>
    </div>

    <!-- 强制更新遮罩 -->
    <teleport to="body">
      <div v-if="systemStore.forceUpdate" class="force-update-overlay">
        <div class="force-update-card">
          <template v-if="systemStore.updateState === ''">
            <div class="fu-icon">⚠️</div>
            <h2>{{ t('settings.update.forceTitle') }}</h2>
            <p class="fu-desc">{{ t('settings.update.forceDesc') }}</p>
            <div class="fu-versions">
              <span class="fu-ver">v{{ systemStore.currentVersion }}</span>
              <span class="fu-arrow">→</span>
              <span class="fu-ver new">v{{ systemStore.latestVersion }}</span>
            </div>
            <el-button type="primary" size="large" @click="systemStore.applyUpdate">
              {{ t('settings.update.updateNow') }}
            </el-button>
          </template>

          <template v-else-if="systemStore.updateState === 'updating'">
            <div class="fu-spinner" />
            <h2>{{ t('settings.update.updating') }}</h2>
            <p class="fu-desc">{{ t('settings.update.doNotClose') }}</p>
            <div class="fu-steps">
              <div :class="['fu-step', { done: systemStore.updateStep >= 1 }]">1. {{ t('settings.update.stepDownload') }}</div>
              <div :class="['fu-step', { done: systemStore.updateStep >= 2 }]">2. {{ t('settings.update.stepReplace') }}</div>
              <div :class="['fu-step', { done: systemStore.updateStep >= 3 }]">3. {{ t('settings.update.stepRestart') }}</div>
            </div>
          </template>

          <template v-else-if="systemStore.updateState === 'done'">
            <div class="fu-done-icon">✓</div>
            <h2>{{ t('settings.update.doneTitle') }}</h2>
            <p class="fu-desc">{{ t('settings.update.doneDesc') }}</p>
          </template>

          <template v-else-if="systemStore.updateState === 'error'">
            <div class="fu-error-icon">✗</div>
            <h2>{{ t('settings.update.errorTitle') }}</h2>
            <p class="fu-desc">{{ systemStore.updateError }}</p>
            <div class="fu-cmd">
              <p>{{ t('settings.update.sshFallback') }}</p>
              <div class="fu-code">
                <code>bash ./update.sh</code>
              </div>
            </div>
            <el-button @click="systemStore.applyUpdate">{{ t('settings.update.retry') }}</el-button>
          </template>
        </div>
      </div>
    </teleport>
  </el-container>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  DataAnalysis, Monitor, Link, Box, Hide, TrendCharts, Setting, User,
  Connection, Lock, Iphone, DataLine, Histogram, Fold, Expand,
  Sunny, Moon,
} from '@element-plus/icons-vue'
import { useSystemStore } from '@/admin/stores/system'
import { useTheme } from '@/admin/composables/useTheme'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const systemStore = useSystemStore()
const { isDark, toggleTheme } = useTheme()

const activeMenu = computed(() => {
  if (route.path.startsWith('/pixels')) return '/pixels'
  return route.path
})

const currentNavTitle = computed(() => {
  const map: Record<string, string> = {
    '/dashboard': t('nav.dashboard'),
    '/overview': t('nav.overviewScreen'),
    '/links': t('nav.links'),
    '/packages': t('nav.packages'),
    '/visitors': t('nav.visitors'),
    '/analytics': t('nav.analytics'),
    '/pixels': t('nav.pixels'),
    '/conversions': t('nav.conversions'),
    '/cloak': t('nav.cloak'),
    '/blocklist': t('nav.blocklist'),
    '/isp': t('nav.isp'),
    '/devices': t('nav.devices'),
    '/settings': t('nav.settings'),
  }
  return map[activeMenu.value] || t('nav.dashboard')
})

const navOpen = ref(false)
const asideCollapsed = ref(localStorage.getItem('demosite-aside-collapsed') === '1')

function toggleCollapse() {
  asideCollapsed.value = !asideCollapsed.value
  localStorage.setItem('demosite-aside-collapsed', asideCollapsed.value ? '1' : '0')
}

function toggleLang() {
  const newLang = locale.value === 'zh-CN' ? 'en' : 'zh-CN'
  locale.value = newLang
  localStorage.setItem('lang', newLang)
}

watch(() => route.path, () => { navOpen.value = false })

onMounted(() => { systemStore.checkUpdate() })

function handleCommand(command: string) {
  if (command === 'logout') {
    localStorage.removeItem('token')
    router.push('/login')
  } else if (command === 'lang') {
    toggleLang()
  } else if (command === 'theme') {
    toggleTheme()
  } else if (command === 'settings') {
    router.push('/settings')
  } else if (command === 'website') {
    router.push('/')
  }
}
</script>

<style scoped lang="scss">
.layout-container {
  height: 100vh;
  overflow: hidden;
  background: var(--nc-bg);
}

.layout-aside {
  background: #0b0c0f;
  border-right: 1px solid rgba(255, 255, 255, 0.07);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  transition: width 0.18s ease;
  flex-shrink: 0;
}

.logo {
  height: var(--nc-topbar-height);
  padding: 0 18px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  flex-shrink: 0;

  .is-collapsed & {
    justify-content: center;
    padding: 0;
  }
}

.logo-img {
  width: 28px;
  height: 28px;
  object-fit: contain;
  flex-shrink: 0;
  display: block;
}

.logo-wordmark {
  height: 19px;
  width: auto;
  display: block;
  filter: brightness(0) invert(1);
  opacity: 0.96;
}

.side-menu {
  --el-menu-text-color: rgba(255, 255, 255, 0.9);
  --el-menu-active-color: #ffffff;
  --el-menu-hover-bg-color: rgba(255, 255, 255, 0.08);
  flex: 1;
  border-right: none;
  background: transparent;
  padding: 10px 0;
  overflow-y: auto;
  overflow-x: hidden;

  :deep(.el-menu-item) {
    height: 36px;
    line-height: 36px;
    margin: 2px 10px;
    border-radius: 7px;
    font-size: 13px;
    font-weight: 500;
    color: rgba(255, 255, 255, 0.9);
    transition: background-color 0.12s ease, color 0.12s ease;

    .el-icon {
      color: rgba(255, 255, 255, 0.82);
      font-size: 15px;
      transition: color 0.12s ease;
    }

    &:hover {
      background: rgba(255, 255, 255, 0.09);
      color: #ffffff;

      .el-icon {
        color: #ffffff;
      }
    }

    &.is-active {
      position: relative;
      background: rgba(255, 255, 255, 0.15);
      color: #ffffff;
      font-weight: 600;

      .el-icon {
        color: #ffffff;
      }

      &::before {
        content: '';
        position: absolute;
        left: 0;
        top: 8px;
        bottom: 8px;
        width: 2px;
        border-radius: 0 2px 2px 0;
        background: #ffffff;
      }
    }
  }

  &.el-menu--collapse {
    width: 100%;
    :deep(.el-menu-item) {
      margin: 2px 10px;
      padding: 0 !important;
      justify-content: center;
    }
  }

  .menu-divider {
    list-style: none;
    padding: 16px 18px 5px;
    margin: 0;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.04em;
    color: rgba(255, 255, 255, 0.56);
    user-select: none;
  }

  .menu-divider-line {
    list-style: none;
    height: 1px;
    margin: 10px 14px;
    background: rgba(255, 255, 255, 0.12);
  }
}

.aside-footer {
  padding: 10px 12px;
  border-top: 1px solid rgba(255, 255, 255, 0.09);
  flex-shrink: 0;
}

.collapse-btn {
  width: 100%;
  height: 34px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: transparent;
  color: rgba(255, 255, 255, 0.88);
  border-radius: 7px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.14s ease;

  &:hover {
    color: #ffffff;
    background: rgba(255, 255, 255, 0.1);
    border-color: rgba(255, 255, 255, 0.28);
  }
}

.layout-right {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  height: 100vh;
  overflow: hidden;
}

.admin-topbar {
  height: var(--nc-topbar-height);
  padding: 0 24px;
  background: var(--nc-bg-card);
  border-bottom: 1px solid var(--nc-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-shrink: 0;
  z-index: 20;
}

.topbar-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.mobile-nav-btn {
  display: none;
  width: 34px;
  height: 34px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);
  color: var(--nc-text);
  border-radius: var(--nc-radius-md);
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.topbar-crumb {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;

  .crumb-brand {
    color: var(--nc-text-muted);
    font-weight: 500;
  }
  .crumb-sep {
    color: var(--nc-border-strong);
  }
  .crumb-current {
    color: var(--nc-text-strong);
    font-weight: 600;
  }
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.topbar-screen-btn {
  height: 32px;
  padding: 0 11px;
  border-radius: 7px;
  border: 1px solid var(--nc-border-strong);
  background: var(--nc-bg-card);
  color: var(--nc-text);
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.14s ease, border-color 0.14s ease, color 0.14s ease;

  &:hover {
    background: var(--nc-bg-subtle);
    border-color: #94a3b8;
    color: var(--nc-text-strong);
  }
}

.topbar-pill {
  height: 32px;
  padding: 0 10px;
  border-radius: var(--nc-radius-pill);
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);
  color: var(--nc-text-secondary);
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  cursor: pointer;
  transition: border-color 0.15s ease, color 0.15s ease;

  &:hover {
    border-color: var(--nc-primary);
    color: var(--nc-primary);
  }

  .ver-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--nc-success);
    &.hasUpdate {
      background: var(--nc-warning);
      box-shadow: 0 0 0 3px var(--nc-warning-soft);
    }
  }
}

.topbar-icon-btn,
.topbar-lang-btn {
  height: 34px;
  min-width: 34px;
  padding: 0 8px;
  border-radius: var(--nc-radius-md);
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
    background: var(--nc-primary-soft);
  }
}

.topbar-user {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 3px 10px 3px 4px;
  border-radius: var(--nc-radius-pill);
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);
  cursor: pointer;
  transition: border-color 0.15s ease;

  &:hover {
    border-color: var(--nc-border-strong);
  }

  .user-avatar {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: #18181b;
    color: #fafafa;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    font-weight: 600;
  }

  .user-name {
    font-size: 13px;
    font-weight: 500;
    color: var(--nc-text);
  }
}

.layout-main {
  flex: 1;
  padding: 0;
  overflow-y: auto;
  overflow-x: hidden;
  background: var(--nc-bg);
}

.nav-update-dot {
  margin-left: 6px;
  vertical-align: middle;
}

.nav-backdrop {
  display: none;
}

@media (max-width: 900px) {
  .mobile-nav-btn {
    display: inline-flex;
  }

  .admin-topbar {
    padding: 0 14px;
  }

  .crumb-brand,
  .crumb-sep,
  .topbar-pill,
  .topbar-user .user-name {
    display: none;
  }

  .layout-aside {
    position: fixed;
    top: 0;
    bottom: 0;
    left: 0;
    width: 240px !important;
    z-index: 1001;
    transform: translateX(-100%);
    transition: transform 0.22s ease;
    box-shadow: var(--nc-shadow-xl);

    &.is-open {
      transform: translateX(0);
    }
  }

  .aside-footer {
    display: none;
  }

  .nav-backdrop {
    display: block;
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.45);
    z-index: 1000;
    backdrop-filter: blur(2px);
  }
}

.force-update-overlay {
  position: fixed;
  inset: 0;
  z-index: 9999;
  background: rgba(15, 23, 42, 0.72);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.force-update-card {
  width: 100%;
  max-width: 440px;
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius-lg);
  padding: 36px 32px;
  text-align: center;
  box-shadow: var(--nc-shadow-xl);

  h2 { font-size: 20px; color: var(--nc-text-strong); margin: 12px 0 8px; }
  .fu-desc { font-size: 14px; color: var(--nc-text-secondary); margin-bottom: 20px; line-height: 1.6; }
  .fu-icon { font-size: 40px; }
  .fu-done-icon { font-size: 42px; color: var(--nc-success); font-weight: 700; }
  .fu-error-icon { font-size: 42px; color: var(--nc-danger); font-weight: 700; }
  .fu-versions { display: flex; align-items: center; justify-content: center; gap: 12px; margin-bottom: 24px; }
  .fu-ver { font-family: monospace; font-size: 14px; padding: 4px 10px; border-radius: 6px; background: var(--nc-bg-subtle); color: var(--nc-text-secondary); &.new { background: var(--nc-primary-soft); color: var(--nc-primary); font-weight: 600; } }
  .fu-arrow { color: var(--nc-text-muted); }
  .fu-spinner { width: 38px; height: 38px; border: 3px solid var(--nc-border); border-top-color: var(--nc-primary); border-radius: 50%; margin: 0 auto 8px; animation: spin 0.8s linear infinite; }
  .fu-steps { text-align: left; display: flex; flex-direction: column; gap: 8px; margin-top: 12px; }
  .fu-step { font-size: 13px; color: var(--nc-text-muted); &.done { color: var(--nc-success); font-weight: 500; } }
  .fu-cmd { text-align: left; margin-bottom: 16px; p { font-size: 12px; color: var(--nc-text-secondary); margin-bottom: 6px; } }
  .fu-code { background: var(--nc-surface-inverse-deep); color: var(--nc-text-inverse); padding: 10px 12px; border-radius: 8px; font-size: 12px; overflow-x: auto; }
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
</style>
