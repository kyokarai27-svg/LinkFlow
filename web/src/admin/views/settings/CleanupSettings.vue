<template>
  <div class="cleanup-page">
    <!-- 加载失败重试条(独立置于内容之外,绝不被隐藏) -->
    <el-alert
      v-if="loadError"
      :title="loadError"
      type="error"
      show-icon
      :closable="false"
      class="mb-16"
    >
      <template #default>
        <el-button size="small" type="danger" plain :loading="loading" @click="loadStats">
          {{ t('common.refresh') }}
        </el-button>
      </template>
    </el-alert>

    <!-- 卡片 1: 清理已不存在短链接的残留数据 -->
    <div class="card" v-loading="loading">
      <div class="card-head">
        <div>
          <h3>{{ t('settings.cleanup.orphansTitle') }}</h3>
          <div class="hint">{{ t('settings.cleanup.orphansHint') }}</div>
        </div>
        <div class="head-actions">
          <el-button size="small" :icon="Refresh" :loading="loading" :disabled="busy" @click="loadStats">
            {{ t('common.refresh') }}
          </el-button>
          <el-button
            size="small"
            type="danger"
            :icon="Delete"
            :loading="cleaningOrphans"
            :disabled="!canCleanOrphans"
            @click="confirmCleanOrphans"
          >
            {{ t('settings.cleanup.cleanOrphansBtn') }}
          </el-button>
        </div>
      </div>

      <el-alert
        v-if="loaded && stats.redisError"
        :title="t('settings.cleanup.redisWarn', { err: stats.redisError })"
        type="warning"
        show-icon
        :closable="false"
        class="mb-12"
      />

      <div class="metrics-grid">
        <div class="metric-box" :class="{ warn: loaded && stats.orphans.clickLogs > 0 }">
          <div class="m-label">{{ t('settings.cleanup.orphanClicks') }}</div>
          <div class="m-value">{{ displayCount(stats.orphans.clickLogs) }}</div>
        </div>
        <div class="metric-box" :class="{ warn: loaded && stats.orphans.routingRules > 0 }">
          <div class="m-label">{{ t('settings.cleanup.orphanRules') }}</div>
          <div class="m-value">{{ displayCount(stats.orphans.routingRules) }}</div>
        </div>
        <div class="metric-box" :class="{ warn: loaded && stats.orphans.conversions > 0 }">
          <div class="m-label">{{ t('settings.cleanup.orphanConversions') }}</div>
          <div class="m-value">{{ displayCount(stats.orphans.conversions) }}</div>
        </div>
        <div class="metric-box" :class="{ warn: loaded && stats.orphans.redisKeys > 0 }">
          <div class="m-label">{{ t('settings.cleanup.orphanRedis') }}</div>
          <div class="m-value">
            <template v-if="!loaded || loadError">—</template>
            <template v-else-if="!stats.redisEnabled">{{ t('settings.cleanup.redisDisabled') }}</template>
            <template v-else-if="stats.redisError">{{ t('settings.cleanup.scanFailed') }}</template>
            <template v-else>{{ stats.orphans.redisKeys.toLocaleString() }}</template>
          </div>
        </div>
      </div>

      <div v-if="loaded && !loading && !loadError && stats.orphans.total === 0 && !stats.redisError" class="status-ok">
        <el-icon><CircleCheck /></el-icon>
        <span>{{ t('settings.cleanup.noOrphans') }}</span>
      </div>
    </div>

    <!-- 卡片 2: 按指定短链接清理数据 -->
    <div class="card mt-20">
      <div class="card-head">
        <div>
          <h3>{{ t('settings.cleanup.linkCleanupTitle') }}</h3>
          <div class="hint">{{ t('settings.cleanup.linkCleanupHint') }}</div>
        </div>
      </div>

      <div class="link-picker-row">
        <el-select
          v-model="selectedLinkId"
          filterable
          clearable
          :loading="loadingLinks"
          :placeholder="t('settings.cleanup.selectLinkPlaceholder')"
          class="link-select"
        >
          <el-option
            v-for="lk in linkOptions"
            :key="lk.id"
            :label="`${lk.shortCode}${lk.title ? ' · ' + lk.title : ''}`"
            :value="lk.id"
          >
            <div class="link-opt-row">
              <code class="opt-code">{{ lk.shortCode }}</code>
              <span class="opt-title">{{ lk.title || '-' }}</span>
              <span class="opt-clicks">{{ lk.totalClicks.toLocaleString() }}</span>
            </div>
          </el-option>
        </el-select>
        <el-button size="small" :icon="Refresh" :loading="loadingLinks" @click="loadLinkOptions">
          {{ t('common.refresh') }}
        </el-button>
      </div>

      <div v-if="selectedLinkId" class="mt-16">
        <LinkCleanupPanel :link-id="selectedLinkId" @cleaned="onSingleLinkCleaned" />
      </div>
    </div>

    <!-- 卡片 3: 清理网站访客日志 (click_logs) -->
    <div class="card mt-20" v-loading="loading">
      <div class="card-head">
        <div>
          <h3>{{ t('settings.cleanup.siteLogsTitle') }}</h3>
          <div class="hint">{{ t('settings.cleanup.siteLogsHint') }}</div>
        </div>
      </div>

      <div class="log-summary">
        <div class="summary-item">
          <span class="s-label">{{ t('settings.cleanup.totalLogs') }}</span>
          <span class="s-value">{{ displayCount(stats.clickLogs.total) }}</span>
        </div>
        <div class="summary-item">
          <span class="s-label">{{ t('settings.cleanup.oldestLog') }}</span>
          <span class="s-value-sm">
            {{ loaded && !loadError ? (stats.clickLogs.oldestAt ? formatDateTime(stats.clickLogs.oldestAt) : t('settings.cleanup.noLogs')) : '—' }}
          </span>
        </div>
      </div>

      <div class="retention-bar">
        <el-radio-group v-model="retention" size="small" :disabled="busy">
          <el-radio-button value="90d">
            {{ t('settings.cleanup.range90d') }}
            <span v-if="loaded && !loadError" class="badge-num">({{ stats.clickLogs.olderThan90d.toLocaleString() }})</span>
          </el-radio-button>
          <el-radio-button value="30d">
            {{ t('settings.cleanup.range30d') }}
            <span v-if="loaded && !loadError" class="badge-num">({{ stats.clickLogs.olderThan30d.toLocaleString() }})</span>
          </el-radio-button>
          <el-radio-button value="7d">
            {{ t('settings.cleanup.range7d') }}
            <span v-if="loaded && !loadError" class="badge-num">({{ stats.clickLogs.olderThan7d.toLocaleString() }})</span>
          </el-radio-button>
          <el-radio-button value="all">
            {{ t('settings.cleanup.rangeAll') }}
            <span v-if="loaded && !loadError" class="badge-num">({{ stats.clickLogs.total.toLocaleString() }})</span>
          </el-radio-button>
        </el-radio-group>

        <el-button
          type="danger"
          plain
          size="small"
          :icon="Delete"
          :loading="cleaningLogs"
          :disabled="!canCleanLogs"
          @click="confirmCleanLogs"
        >
          {{ t('settings.cleanup.cleanLogsBtn') }}
        </el-button>
      </div>
    </div>

    <!-- 卡片 3: 清理服务运行日志 (demosite.log) -->
    <div class="card mt-20" v-loading="loading">
      <div class="card-head">
        <div>
          <h3>{{ t('settings.cleanup.serverLogTitle') }}</h3>
          <div class="hint">{{ t('settings.cleanup.serverLogHint') }}</div>
        </div>
        <div class="head-actions">
          <el-button
            size="small"
            type="warning"
            plain
            :icon="Delete"
            :loading="cleaningServerLog"
            :disabled="!canCleanServerLog"
            @click="confirmCleanServerLog"
          >
            {{ t('settings.cleanup.cleanServerLogBtn') }}
          </el-button>
        </div>
      </div>

      <div class="server-log-meta">
        <div class="summary-item">
          <span class="s-label">{{ t('settings.cleanup.serverLogFile') }}</span>
          <code class="mono">demosite.log</code>
          <el-tag
            v-if="loaded && !loadError"
            size="small"
            :type="stats.serverLog.exists ? 'info' : 'info'"
            effect="plain"
          >
            {{ stats.serverLog.exists ? formatBytes(stats.serverLog.sizeBytes) : t('settings.cleanup.serverLogMissing') }}
          </el-tag>
        </div>
        <div v-if="loaded && !loadError && stats.serverLog.exists && stats.serverLog.updatedAt" class="summary-item">
          <span class="s-label">{{ t('settings.cleanup.serverLogUpdated') }}</span>
          <span class="s-value-sm">{{ formatDateTime(stats.serverLog.updatedAt) }}</span>
        </div>
      </div>
    </div>

    <!-- 卡片 4: 安装包本地存储清理 -->
    <div class="card mt-20" v-loading="loadingPkg">
      <div class="card-head">
        <div>
          <h3>{{ t('packages.cleanupCardTitle') }}</h3>
          <div class="hint">{{ t('packages.cleanupCardHint') }}</div>
        </div>
        <div class="head-actions">
          <el-button size="small" :icon="Refresh" :loading="loadingPkg" :disabled="cleaningPkg" @click="loadPkgStats">
            {{ t('common.refresh') }}
          </el-button>
          <el-button
            size="small"
            type="warning"
            plain
            :icon="Delete"
            :loading="cleaningPkg"
            :disabled="!pkgLoaded || loadingPkg || !!pkgLoadError || pkgStats.orphanFiles === 0 || cleaningPkg"
            @click="confirmCleanPkg('orphans')"
          >
            {{ t('packages.cleanOrphansOnly') }}
          </el-button>
          <el-button
            size="small"
            type="danger"
            plain
            :icon="Delete"
            :loading="cleaningPkg"
            :disabled="!pkgLoaded || loadingPkg || !!pkgLoadError || (pkgStats.orphanFiles + pkgStats.inactiveAssets) === 0 || cleaningPkg"
            @click="confirmCleanPkg('all_unused')"
          >
            {{ t('packages.cleanAllUnused') }}
          </el-button>
        </div>
      </div>

      <el-alert
        v-if="pkgLoadError"
        :title="pkgLoadError"
        type="error"
        show-icon
        :closable="false"
        class="mb-12"
      >
        <template #default>
          <el-button size="small" type="danger" plain :loading="loadingPkg" @click="loadPkgStats">
            {{ t('common.retry') }}
          </el-button>
        </template>
      </el-alert>

      <div class="metrics-grid">
        <div class="metric-box">
          <div class="m-label">{{ t('packages.cleanupLocalFiles') }}</div>
          <div class="m-value tabular-nums">{{ pkgLoaded && !pkgLoadError ? pkgStats.totalLocalFiles.toLocaleString() : '—' }}</div>
          <div class="hint">{{ pkgLoaded && !pkgLoadError ? formatBytes(pkgStats.totalLocalBytes) : '' }}</div>
        </div>
        <div class="metric-box" :class="{ warn: pkgLoaded && !pkgLoadError && pkgStats.orphanFiles > 0 }">
          <div class="m-label">{{ t('packages.cleanupOrphanFiles') }}</div>
          <div class="m-value tabular-nums">{{ pkgLoaded && !pkgLoadError ? pkgStats.orphanFiles.toLocaleString() : '—' }}</div>
          <div class="hint">{{ pkgLoaded && !pkgLoadError ? formatBytes(pkgStats.orphanBytes) : '' }}</div>
        </div>
        <div class="metric-box" :class="{ warn: pkgLoaded && !pkgLoadError && pkgStats.inactiveAssets > 0 }">
          <div class="m-label">{{ t('packages.cleanupInactiveFiles') }}</div>
          <div class="m-value tabular-nums">{{ pkgLoaded && !pkgLoadError ? pkgStats.inactiveAssets.toLocaleString() : '—' }}</div>
          <div class="hint">{{ pkgLoaded && !pkgLoadError ? formatBytes(pkgStats.inactiveBytes) : '' }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Refresh, Delete, CircleCheck } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import http from '@/admin/services/http'
import LinkCleanupPanel from '@/admin/components/LinkCleanupPanel.vue'

type Retention = '90d' | '30d' | '7d' | 'all'

interface LinkOption {
  id: string
  shortCode: string
  title: string
  totalClicks: number
}

const { t } = useI18n()

const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const cleaningOrphans = ref(false)
const cleaningLogs = ref(false)
const cleaningServerLog = ref(false)
const retention = ref<Retention>('30d')
const selectedLinkId = ref<string>('')
const loadingLinks = ref(false)
const linkOptions = ref<LinkOption[]>([])
const loadingPkg = ref(false)
const pkgLoaded = ref(false)
const pkgLoadError = ref('')
const cleaningPkg = ref(false)
const pkgStats = reactive({
  totalLocalFiles: 0,
  totalLocalBytes: 0,
  orphanFiles: 0,
  orphanBytes: 0,
  inactiveAssets: 0,
  inactiveBytes: 0,
})

let loadSeq = 0
let linkOptSeq = 0
let pkgSeq = 0
let unmounted = false

const stats = reactive({
  orphans: {
    clickLogs: 0,
    routingRules: 0,
    conversions: 0,
    redisKeys: 0,
    total: 0,
  },
  clickLogs: {
    total: 0,
    olderThan7d: 0,
    olderThan30d: 0,
    olderThan90d: 0,
    oldestAt: '' as string,
  },
  serverLog: {
    exists: false,
    sizeBytes: 0,
    updatedAt: '' as string,
  },
  redisEnabled: false,
  redisError: '',
})

const busy = computed(() => cleaningOrphans.value || cleaningLogs.value || cleaningServerLog.value)

const selectedLogCount = computed(() => {
  switch (retention.value) {
    case '90d': return stats.clickLogs.olderThan90d
    case '30d': return stats.clickLogs.olderThan30d
    case '7d': return stats.clickLogs.olderThan7d
    case 'all': return stats.clickLogs.total
  }
})

// 肯定许可按钮:加载中/未加载/出错/操作在途/确认数量为 0 时全部禁用
const canCleanOrphans = computed(() =>
  loaded.value && !loading.value && !loadError.value && !busy.value && stats.orphans.total > 0,
)
const canCleanLogs = computed(() =>
  loaded.value && !loading.value && !loadError.value && !busy.value && selectedLogCount.value > 0,
)
const canCleanServerLog = computed(() =>
  loaded.value && !loading.value && !loadError.value && !busy.value &&
  stats.serverLog.exists && stats.serverLog.sizeBytes > 0,
)

function displayCount(n: number): string {
  if (!loaded.value || loadError.value) return '—'
  return n.toLocaleString()
}

async function loadStats() {
  const seq = ++loadSeq
  loading.value = true
  loadError.value = ''
  try {
    const res: any = await http.get('/admin/system/cleanup/stats')
    if (unmounted || seq !== loadSeq) return
    const d = res.data || {}
    stats.orphans.clickLogs = Number(d.orphans?.click_logs ?? 0)
    stats.orphans.routingRules = Number(d.orphans?.routing_rules ?? 0)
    stats.orphans.conversions = Number(d.orphans?.conversions ?? 0)
    stats.orphans.redisKeys = Number(d.orphans?.redis_keys ?? 0)
    stats.orphans.total = Number(d.orphans?.total ?? 0)

    stats.clickLogs.total = Number(d.click_logs?.total ?? 0)
    stats.clickLogs.olderThan7d = Number(d.click_logs?.older_than_7d ?? 0)
    stats.clickLogs.olderThan30d = Number(d.click_logs?.older_than_30d ?? 0)
    stats.clickLogs.olderThan90d = Number(d.click_logs?.older_than_90d ?? 0)
    stats.clickLogs.oldestAt = d.click_logs?.oldest_at || ''

    stats.serverLog.exists = !!d.server_log?.exists
    stats.serverLog.sizeBytes = Number(d.server_log?.size_bytes ?? 0)
    stats.serverLog.updatedAt = d.server_log?.updated_at || ''

    stats.redisEnabled = !!d.redis_enabled
    stats.redisError = d.redis_error || ''
    loaded.value = true
  } catch (e: any) {
    if (unmounted || seq !== loadSeq) return
    loadError.value = e?.message || t('settings.cleanup.loadFailed')
  } finally {
    if (!unmounted && seq === loadSeq) {
      loading.value = false
    }
  }
}

async function confirmCleanOrphans() {
  if (!canCleanOrphans.value) return
  try {
    await ElMessageBox.confirm(
      t('settings.cleanup.orphansConfirm', {
        clicks: stats.orphans.clickLogs.toLocaleString(),
        rules: stats.orphans.routingRules.toLocaleString(),
        conversions: stats.orphans.conversions.toLocaleString(),
        redis: stats.orphans.redisKeys.toLocaleString(),
      }),
      t('settings.cleanup.orphansTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }

  cleaningOrphans.value = true
  try {
    const res: any = await http.post('/admin/system/cleanup/orphans', undefined, { timeout: 60000 })
    if (unmounted) return
    const d = res.data || {}
    ElMessage.success(t('settings.cleanup.orphansDone', {
      clicks: Number(d.deleted_click_logs ?? 0).toLocaleString(),
      rules: Number(d.deleted_routing_rules ?? 0).toLocaleString(),
      conversions: Number(d.deleted_conversions ?? 0).toLocaleString(),
      redis: Number(d.deleted_redis_keys ?? 0).toLocaleString(),
    }))
    if (d.redis_error) {
      ElMessage.warning(t('settings.cleanup.redisWarn', { err: d.redis_error }))
    }
    await loadStats()
  } catch (e) {
    console.error(e)
  } finally {
    if (!unmounted) cleaningOrphans.value = false
  }
}

function retentionLabel(r: Retention): string {
  switch (r) {
    case '90d': return t('settings.cleanup.range90d')
    case '30d': return t('settings.cleanup.range30d')
    case '7d': return t('settings.cleanup.range7d')
    case 'all': return t('settings.cleanup.rangeAll')
  }
}

async function confirmCleanLogs() {
  if (!canCleanLogs.value) return
  const targetRetention = retention.value
  const count = selectedLogCount.value
  try {
    await ElMessageBox.confirm(
      t('settings.cleanup.logsConfirm', {
        range: retentionLabel(targetRetention),
        count: count.toLocaleString(),
      }),
      t('settings.cleanup.siteLogsTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }

  cleaningLogs.value = true
  try {
    const res: any = await http.post('/admin/system/cleanup/logs', { retention: targetRetention }, { timeout: 60000 })
    if (unmounted) return
    const deleted = Number(res.data?.deleted_click_logs ?? 0)
    ElMessage.success(t('settings.cleanup.logsDone', { count: deleted.toLocaleString() }))
    await loadStats()
  } catch (e) {
    console.error(e)
  } finally {
    if (!unmounted) cleaningLogs.value = false
  }
}

async function confirmCleanServerLog() {
  if (!canCleanServerLog.value) return
  try {
    await ElMessageBox.confirm(
      t('settings.cleanup.serverLogConfirm', { size: formatBytes(stats.serverLog.sizeBytes) }),
      t('settings.cleanup.serverLogTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        confirmButtonClass: 'el-button--warning',
      },
    )
  } catch {
    return
  }

  cleaningServerLog.value = true
  try {
    const res: any = await http.post('/admin/system/cleanup/server-log', undefined, { timeout: 60000 })
    if (unmounted) return
    const freed = Number(res.data?.freed_bytes ?? 0)
    ElMessage.success(t('settings.cleanup.serverLogDone', { size: formatBytes(freed) }))
    await loadStats()
  } catch (e) {
    console.error(e)
  } finally {
    if (!unmounted) cleaningServerLog.value = false
  }
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let val = bytes
  let idx = 0
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  return `${val >= 100 || idx === 0 ? val.toFixed(0) : val.toFixed(2)} ${units[idx]}`
}

function formatDateTime(iso: string): string {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

async function loadLinkOptions() {
  const seq = ++linkOptSeq
  loadingLinks.value = true
  try {
    const res: any = await http.get('/admin/links', {
      params: { page: 1, page_size: 200 },
    })
    if (unmounted || seq !== linkOptSeq) return
    linkOptions.value = (res.data?.list || []).map((d: any) => ({
      id: String(d.id),
      shortCode: d.short_code || '',
      title: d.title || '',
      totalClicks: Number(d.total_clicks ?? 0),
    }))
  } catch (e) {
    console.error(e)
  } finally {
    if (!unmounted && seq === linkOptSeq) {
      loadingLinks.value = false
    }
  }
}

function onSingleLinkCleaned() {
  loadStats()
  loadLinkOptions()
}

async function loadPkgStats() {
  const seq = ++pkgSeq
  loadingPkg.value = true
  pkgLoadError.value = ''
  try {
    const res: any = await http.get('/admin/system/cleanup/packages/stats')
    if (unmounted || seq !== pkgSeq) return
    const d = res.data || {}
    pkgStats.totalLocalFiles = Number(d.total_local_files ?? 0)
    pkgStats.totalLocalBytes = Number(d.total_local_bytes ?? 0)
    pkgStats.orphanFiles = Number(d.orphan_files ?? 0)
    pkgStats.orphanBytes = Number(d.orphan_bytes ?? 0)
    pkgStats.inactiveAssets = Number(d.inactive_assets ?? 0)
    pkgStats.inactiveBytes = Number(d.inactive_bytes ?? 0)
    pkgLoaded.value = true
  } catch (e: any) {
    if (unmounted || seq !== pkgSeq) return
    pkgLoadError.value = e?.message || '加载安装包存储统计失败'
  } finally {
    if (!unmounted && seq === pkgSeq) loadingPkg.value = false
  }
}

async function confirmCleanPkg(mode: 'orphans' | 'all_unused') {
  try {
    await ElMessageBox.confirm(t('packages.cleanPkgConfirm'), t('packages.cleanupCardTitle'), {
      type: 'warning',
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
    })
  } catch {
    return
  }
  cleaningPkg.value = true
  try {
    const res: any = await http.post('/admin/system/cleanup/packages', { mode }, { timeout: 60000 })
    const d = res.data || {}
    ElMessage.success(t('packages.cleanPkgDone', {
      bytes: formatBytes(Number(d.freed_bytes ?? 0)),
      orphans: Number(d.deleted_orphans ?? 0),
      inactive: Number(d.deleted_inactive ?? 0),
    }))
    await loadPkgStats()
  } catch (e: any) {
    ElMessage.error(e?.message || '清理失败')
  } finally {
    cleaningPkg.value = false
  }
}

onMounted(() => {
  loadStats()
  loadLinkOptions()
  loadPkgStats()
})

onUnmounted(() => {
  unmounted = true
  loadSeq++
  linkOptSeq++
  pkgSeq++
})
</script>

<style scoped lang="scss">
.cleanup-page {
  max-width: 920px;
}

.mb-12 { margin-bottom: 12px; }
.mb-16 { margin-bottom: 16px; }
.mt-16 { margin-top: 16px; }
.mt-20 { margin-top: 20px; }

.link-picker-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.link-select {
  flex: 1;
  min-width: 240px;
  max-width: 520px;
}

.link-opt-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;

  .opt-code {
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    font-size: 12px;
    font-weight: 600;
    color: var(--nc-primary);
    flex-shrink: 0;
  }

  .opt-title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12px;
    color: var(--nc-text-secondary);
  }

  .opt-clicks {
    font-size: 11px;
    color: var(--nc-text-muted);
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    flex-shrink: 0;
  }
}

.card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 14px;

  h3 {
    margin: 0 0 6px;
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.hint {
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);
}

.metrics-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 12px;
}

.metric-box {
  padding: 12px 14px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);

  &.warn {
    background: var(--nc-warning-soft);
    border-color: var(--nc-warning-border);

    .m-value {
      color: var(--nc-warning);
    }
  }

  .m-label {
    font-size: 12px;
    color: var(--nc-text-secondary);
  }

  .m-value {
    margin-top: 6px;
    font-size: 20px;
    font-weight: 700;
    color: var(--nc-text);
    line-height: 1.2;
  }
}

.status-ok {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-top: 12px;
  font-size: 12px;
  color: var(--nc-success);
}

.log-summary,
.server-log-meta {
  display: flex;
  align-items: center;
  gap: 24px;
  flex-wrap: wrap;
  padding: 10px 14px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);
}

.summary-item {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;

  .s-label {
    color: var(--nc-text-secondary);
  }

  .s-value {
    font-size: 16px;
    font-weight: 700;
    color: var(--nc-text);
  }

  .s-value-sm {
    font-size: 12px;
    font-weight: 500;
    color: var(--nc-text);
  }
}

.retention-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 14px;
}

.badge-num {
  margin-left: 4px;
  opacity: 0.78;
  font-size: 11px;
}

.mono {
  font-family: 'SF Mono', Monaco, Consolas, monospace;
  font-size: 12px;
  color: var(--nc-text);
  background: var(--nc-bg-subtle);
  padding: 2px 6px;
  border-radius: var(--nc-radius-sm);
}
</style>
