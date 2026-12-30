<template>
  <div class="page-container">
    <PageHero
      :title="t('nav.settings')"
      subtitle="管理管理员账号安全、真实 IP 解析、GeoIP 引擎、AI 分类、对象存储与系统维护"
      :icon="Setting"
      accent="slate"
    />

    <div class="settings-shell">
      <nav class="settings-nav card" aria-label="Settings Navigation">
        <button
          v-for="item in navItems"
          :key="item.key"
          type="button"
          :class="['snav-item', { active: activeTab === item.key }]"
          @click="selectTab(item.key)"
        >
          <span class="snav-icon">
            <el-icon :size="17"><component :is="item.icon" /></el-icon>
          </span>
          <span class="snav-text">
            <span class="snav-label">
              {{ item.label }}
              <span v-if="item.key === 'update' && systemStore.hasUpdate" class="snav-dot" />
            </span>
            <span class="snav-desc">{{ item.desc }}</span>
          </span>
        </button>
      </nav>

      <section class="settings-body">
        <AccountSettings v-if="activeTab === 'account'" />
        <NetworkSettings v-else-if="activeTab === 'network'" />
        <GeoIPSettings v-else-if="activeTab === 'geoip'" />
        <AISettings v-else-if="activeTab === 'ai'" />
        <StorageSettings v-else-if="activeTab === 'storage'" />
        <CleanupSettings v-else-if="activeTab === 'cleanup'" />
        <UpdateSettings v-else-if="activeTab === 'update'" />
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Setting, User, Connection, Location, MagicStick, FolderOpened, Delete, RefreshRight,
} from '@element-plus/icons-vue'
import PageHero from '@/admin/components/PageHero.vue'
import AccountSettings from './AccountSettings.vue'
import NetworkSettings from './NetworkSettings.vue'
import GeoIPSettings from './GeoIPSettings.vue'
import AISettings from './AISettings.vue'
import StorageSettings from './StorageSettings.vue'
import CleanupSettings from './CleanupSettings.vue'
import UpdateSettings from './UpdateSettings.vue'
import { useSystemStore } from '@/admin/stores/system'

const VALID_TABS = new Set(['account', 'network', 'geoip', 'ai', 'storage', 'cleanup', 'update'])

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const systemStore = useSystemStore()

function resolveTab(raw: unknown): string {
  const s = typeof raw === 'string' ? raw : ''
  return VALID_TABS.has(s) ? s : 'account'
}

const activeTab = ref(resolveTab(route.query.tab))
watch(() => route.query.tab, (next) => {
  if (typeof next === 'string' && VALID_TABS.has(next)) {
    activeTab.value = next
  }
})

function selectTab(key: string) {
  activeTab.value = key
  if (route.query.tab !== key) {
    router.replace({ path: '/settings', query: { tab: key } })
  }
}

const navItems = computed(() => [
  { key: 'account', label: t('settings.tabAccount'), desc: '账号密码与会话安全', icon: User },
  { key: 'network', label: t('settings.tabNetwork'), desc: 'CDN 与真实 IP 提取', icon: Connection },
  { key: 'geoip', label: t('settings.tabGeoIP'), desc: 'IP 地理定位供应商链', icon: Location },
  { key: 'ai', label: t('settings.tabAI'), desc: '运营商/设备智能识别', icon: MagicStick },
  { key: 'storage', label: t('settings.tabStorage'), desc: 'S3 / R2 / OSS 安装包存储', icon: FolderOpened },
  { key: 'cleanup', label: t('settings.tabCleanup'), desc: '历史日志与孤儿包清理', icon: Delete },
  { key: 'update', label: t('settings.tabUpdate'), desc: '版本状态与一键升级', icon: RefreshRight },
])
</script>

<style scoped lang="scss">
.settings-shell {
  display: grid;
  grid-template-columns: 260px minmax(0, 1fr);
  gap: 20px;
  align-items: start;

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
}

.settings-nav {
  position: sticky;
  top: 16px;
  padding: 10px !important;
  display: flex;
  flex-direction: column;
  gap: 4px;

  @media (max-width: 960px) {
    position: static;
    flex-direction: row;
    overflow-x: auto;
    gap: 6px;
  }
}

.snav-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 12px;
  border-radius: 11px;
  border: 1px solid transparent;
  background: transparent;
  text-align: left;
  cursor: pointer;
  transition: all 0.16s ease;

  @media (max-width: 960px) {
    width: auto;
    flex-shrink: 0;
  }

  &:hover {
    background: var(--nc-bg-subtle);
  }

  &.active {
    background: var(--nc-bg-muted);
    border-color: var(--nc-border-strong);

    .snav-icon {
      background: var(--nc-accent);
      color: #fff;
      border-color: var(--nc-accent);
    }

    .snav-label {
      color: var(--nc-text-strong);
    }
  }
}

.snav-icon {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
  color: var(--nc-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  transition: all 0.16s ease;
}

.snav-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.snav-label {
  font-size: 13.5px;
  font-weight: 700;
  color: var(--nc-text-strong);
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.snav-desc {
  font-size: 11.5px;
  color: var(--nc-text-muted);
  margin-top: 2px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;

  @media (max-width: 960px) {
    display: none;
  }
}

.snav-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--nc-danger);
  box-shadow: 0 0 0 3px var(--nc-danger-soft);
}

.settings-body {
  min-width: 0;
}
</style>
