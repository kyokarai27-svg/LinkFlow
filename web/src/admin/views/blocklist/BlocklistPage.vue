<template>
  <div class="page-container">
    <PageHero
      :title="t('blocklist.title')"
      subtitle="管理全局 IP 黑白名单与异常访问拦截策略（已内置中国大陆 IP 根级封锁）"
      :icon="Lock"
      accent="rose"
    >
      <template #badges>
        <el-tag :type="store.config.enabled ? 'success' : 'info'" size="small" effect="plain">
          {{ store.config.enabled ? t('blocklist.enabled') : t('blocklist.disabled') }}
        </el-tag>
        <el-tag type="danger" size="small" effect="plain">
          {{ t('blocklist.totalBlock') }}: {{ store.stats.blockCount }}
        </el-tag>
        <el-tag type="success" size="small" effect="plain">
          {{ t('blocklist.totalAllow') }}: {{ store.stats.allowCount }}
        </el-tag>
      </template>
    </PageHero>

    <div class="card bl-card">
      <el-tabs v-model="activeTab" class="bl-tabs">
        <el-tab-pane :label="t('blocklist.tabConfig')" name="config">
          <RuleConfigTab v-if="activeTab === 'config'" />
        </el-tab-pane>
        <el-tab-pane :label="t('blocklist.tabBlock')" name="block">
          <BlockListTab v-if="activeTab === 'block'" />
        </el-tab-pane>
        <el-tab-pane :label="t('blocklist.tabAllow')" name="allow">
          <AllowListTab v-if="activeTab === 'allow'" />
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Lock } from '@element-plus/icons-vue'
import { useBlocklistStore } from '@/admin/stores/blocklist'
import PageHero from '@/admin/components/PageHero.vue'
import RuleConfigTab from './RuleConfigTab.vue'
import BlockListTab from './BlockListTab.vue'
import AllowListTab from './AllowListTab.vue'

const { t } = useI18n()
const store = useBlocklistStore()
const activeTab = ref('config')

onMounted(() => store.loadConfig())
</script>

<style scoped lang="scss">
.bl-card {
  padding-top: 12px;
}

.bl-tabs {
  :deep(.el-tabs__header) {
    margin-bottom: 18px;
  }
}
</style>
