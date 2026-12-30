<template>
  <div class="link-cleanup-panel">
    <!-- 错误重试条(独立置于内容之外,绝不被隐藏) -->
    <el-alert
      v-if="loadError"
      :title="loadError"
      type="error"
      show-icon
      :closable="false"
      class="mb-12"
    >
      <template #default>
        <el-button size="small" type="danger" plain :loading="loading" @click="loadPreview">
          {{ t('common.refresh') }}
        </el-button>
      </template>
    </el-alert>

    <div v-loading="loading" class="panel-body">
      <!-- 短链基础概览 -->
      <div class="link-meta-bar">
        <div class="meta-item">
          <span class="meta-label">{{ t('links.shortCode') }}</span>
          <code class="code-pill">{{ preview.link.shortCode || '-' }}</code>
          <span v-if="preview.link.title" class="meta-title">{{ preview.link.title }}</span>
        </div>
        <div class="meta-stats">
          <span>
            {{ t('settings.cleanup.linkTotalClicks') }}:
            <b>{{ displayCount(preview.link.totalClicks) }}</b>
          </span>
          <span>
            {{ t('settings.cleanup.linkDetailLogs') }}:
            <b>{{ displayCount(preview.clickLogsTotal) }}</b>
          </span>
          <span>
            {{ t('settings.cleanup.linkConversions') }}:
            <b>{{ displayCount(preview.conversionsTotal) }}</b>
          </span>
        </div>
      </div>

      <div v-if="loaded && !loadError && preview.oldestClickAt" class="time-span">
        {{ t('settings.cleanup.linkTimeSpan', {
          oldest: formatDateTime(preview.oldestClickAt),
          newest: formatDateTime(preview.newestClickAt),
        }) }}
      </div>

      <!-- 清理时间范围选择(选中即实时展示清理量) -->
      <div class="section-label">{{ t('settings.cleanup.selectRange') }}</div>
      <div class="range-grid">
        <button
          v-for="opt in rangeOptions"
          :key="opt.value"
          type="button"
          class="range-pill"
          :class="{ active: retention === opt.value, danger: opt.value === 'all' }"
          :disabled="cleaning"
          @click="onSelectRetention(opt.value)"
        >
          <span class="pill-title">{{ opt.label }}</span>
          <span class="pill-count">
            {{ loaded && !loadError ? preview.buckets[opt.value].clickLogs.toLocaleString() : '—' }}
          </span>
        </button>
      </div>

      <!-- 预计清理明细预览 -->
      <div class="preview-box" :class="{ active: loaded && !loadError && willAffectCount > 0 }">
        <div class="preview-head">
          <span class="preview-title">{{ t('settings.cleanup.previewTitle') }}</span>
          <span v-if="loaded && !loadError" class="preview-cutoff">
            <template v-if="retention === 'all'">
              {{ t('settings.cleanup.previewCutoffAll') }}
            </template>
            <template v-else>
              {{ t('settings.cleanup.previewCutoffBefore', { time: formatDateTime(currentBucket.cutoff) }) }}
            </template>
          </span>
        </div>

        <div class="preview-grid">
          <div class="pv-item">
            <div class="pv-label">{{ t('settings.cleanup.previewWillCleanClicks') }}</div>
            <div class="pv-val" :class="{ warn: loaded && !loadError && currentBucket.clickLogs > 0 }">
              {{ displayCount(currentBucket.clickLogs) }}
            </div>
            <div v-if="loaded && !loadError" class="pv-sub">
              {{ t('settings.cleanup.previewRemain', { count: remainClicks.toLocaleString() }) }}
            </div>
          </div>

          <div class="pv-item">
            <div class="pv-label">{{ t('settings.cleanup.previewWillCleanConvs') }}</div>
            <div class="pv-val" :class="{ warn: loaded && !loadError && includeConversions && currentBucket.conversions > 0 }">
              <template v-if="!loaded || loadError">—</template>
              <template v-else-if="includeConversions">{{ currentBucket.conversions.toLocaleString() }}</template>
              <template v-else>0 <span class="pv-muted">({{ t('settings.cleanup.notSelected') }})</span></template>
            </div>
            <div v-if="loaded && !loadError" class="pv-sub">
              {{ t('settings.cleanup.previewBucketConvs', { count: currentBucket.conversions.toLocaleString() }) }}
            </div>
          </div>
        </div>
      </div>

      <!-- 附加清理选项 -->
      <div class="options-stack">
        <el-checkbox v-model="includeConversions" :disabled="cleaning">
          {{ t('settings.cleanup.optIncludeConversions') }}
          <span v-if="loaded && !loadError" class="opt-hint">
            ({{ t('settings.cleanup.optMatchCount', { count: currentBucket.conversions.toLocaleString() }) }})
          </span>
        </el-checkbox>

        <el-checkbox v-model="syncStats" :disabled="cleaning">
          {{ retention === 'all' ? t('settings.cleanup.optResetStatsAll') : t('settings.cleanup.optSyncStatsPartial') }}
        </el-checkbox>

        <el-checkbox v-model="clearCaches" :disabled="cleaning">
          {{ t('settings.cleanup.optClearCaches') }}
        </el-checkbox>
      </div>

      <!-- 操作区 -->
      <div class="action-bar">
        <el-button size="small" :icon="Refresh" :loading="loading" :disabled="cleaning" @click="loadPreview">
          {{ t('common.refresh') }}
        </el-button>
        <el-button
          size="small"
          type="danger"
          :icon="Delete"
          :loading="cleaning"
          :disabled="!canSubmit"
          @click="confirmClean"
        >
          {{ t('settings.cleanup.executeLinkCleanBtn') }}
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Refresh, Delete } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import http from '@/admin/services/http'

type LinkRetention = '1d' | '3d' | '7d' | '15d' | '30d' | '90d' | 'all'

interface BucketStat {
  cutoff: string
  clickLogs: number
  conversions: number
}

const props = defineProps<{
  linkId: string | number
}>()

const emit = defineEmits<{
  (e: 'cleaned'): void
}>()

const { t } = useI18n()

const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const cleaning = ref(false)

const retention = ref<LinkRetention>('3d')
const includeConversions = ref(false)
const syncStats = ref(false)
const clearCaches = ref(false)

let reqSeq = 0
let unmounted = false

function emptyBucket(): BucketStat {
  return { cutoff: '', clickLogs: 0, conversions: 0 }
}

const preview = reactive({
  link: {
    id: 0,
    shortCode: '',
    title: '',
    status: '',
    totalClicks: 0,
    uniqueVisitors: 0,
    conversions: 0,
  },
  buckets: {
    '1d': emptyBucket(),
    '3d': emptyBucket(),
    '7d': emptyBucket(),
    '15d': emptyBucket(),
    '30d': emptyBucket(),
    '90d': emptyBucket(),
    all: emptyBucket(),
  } as Record<LinkRetention, BucketStat>,
  clickLogsTotal: 0,
  conversionsTotal: 0,
  oldestClickAt: '',
  newestClickAt: '',
})

const rangeOptions = computed(() => [
  { value: '1d' as LinkRetention, label: t('settings.cleanup.range1d') },
  { value: '3d' as LinkRetention, label: t('settings.cleanup.range3d') },
  { value: '7d' as LinkRetention, label: t('settings.cleanup.range7d') },
  { value: '15d' as LinkRetention, label: t('settings.cleanup.range15d') },
  { value: '30d' as LinkRetention, label: t('settings.cleanup.range30d') },
  { value: '90d' as LinkRetention, label: t('settings.cleanup.range90d') },
  { value: 'all' as LinkRetention, label: t('settings.cleanup.rangeAll') },
])

const currentBucket = computed(() => preview.buckets[retention.value])
const remainClicks = computed(() => Math.max(0, preview.clickLogsTotal - currentBucket.value.clickLogs))

const willAffectCount = computed(() => {
  let n = currentBucket.value.clickLogs
  if (includeConversions.value) n += currentBucket.value.conversions
  return n
})

// 若选择了「清空全部并重置计数」或「清理缓存」,即使明细日志为 0 也允许执行以重置统计/缓存
const canSubmit = computed(() => {
  if (!loaded.value || loading.value || !!loadError.value || cleaning.value) return false
  if (willAffectCount.value > 0) return true
  if (clearCaches.value) return true
  if (syncStats.value && (preview.link.totalClicks > 0 || preview.link.uniqueVisitors > 0)) return true
  return false
})

function onSelectRetention(val: LinkRetention) {
  retention.value = val
  // 切换为「全部清空」时默认勾选同步清零统计与清理缓存;切回按天清理时恢复保守默认
  if (val === 'all') {
    syncStats.value = true
    clearCaches.value = true
  } else {
    syncStats.value = false
    clearCaches.value = false
  }
}

function displayCount(n: number): string {
  if (!loaded.value || loadError.value) return '—'
  return n.toLocaleString()
}

function mapBucket(raw: any): BucketStat {
  return {
    cutoff: raw?.cutoff || '',
    clickLogs: Number(raw?.click_logs ?? 0),
    conversions: Number(raw?.conversions ?? 0),
  }
}

async function loadPreview() {
  if (!props.linkId) return
  const seq = ++reqSeq
  loading.value = true
  loadError.value = ''
  try {
    const res: any = await http.get(`/admin/links/${props.linkId}/cleanup/preview`)
    if (unmounted || seq !== reqSeq) return
    const d = res.data || {}
    preview.link.id = Number(d.link?.id ?? 0)
    preview.link.shortCode = d.link?.short_code || ''
    preview.link.title = d.link?.title || ''
    preview.link.status = d.link?.status || ''
    preview.link.totalClicks = Number(d.link?.total_clicks ?? 0)
    preview.link.uniqueVisitors = Number(d.link?.unique_visitors ?? 0)
    preview.link.conversions = Number(d.link?.conversions ?? 0)

    const b = d.buckets || {}
    preview.buckets['1d'] = mapBucket(b['1d'])
    preview.buckets['3d'] = mapBucket(b['3d'])
    preview.buckets['7d'] = mapBucket(b['7d'])
    preview.buckets['15d'] = mapBucket(b['15d'])
    preview.buckets['30d'] = mapBucket(b['30d'])
    preview.buckets['90d'] = mapBucket(b['90d'])
    preview.buckets.all = mapBucket(b.all)

    preview.clickLogsTotal = Number(d.click_logs_total ?? 0)
    preview.conversionsTotal = Number(d.conversions_total ?? 0)
    preview.oldestClickAt = d.oldest_click_at || ''
    preview.newestClickAt = d.newest_click_at || ''
    loaded.value = true
  } catch (e: any) {
    if (unmounted || seq !== reqSeq) return
    loadError.value = e?.message || t('settings.cleanup.loadFailed')
  } finally {
    if (!unmounted && seq === reqSeq) {
      loading.value = false
    }
  }
}

function retentionLabel(r: LinkRetention): string {
  const found = rangeOptions.value.find((o) => o.value === r)
  return found ? found.label : r
}

async function confirmClean() {
  if (!canSubmit.value) return
  const targetRetention = retention.value
  const clicks = currentBucket.value.clickLogs
  const convs = includeConversions.value ? currentBucket.value.conversions : 0
  try {
    await ElMessageBox.confirm(
      t('settings.cleanup.linkCleanConfirm', {
        code: preview.link.shortCode,
        range: retentionLabel(targetRetention),
        clicks: clicks.toLocaleString(),
        conversions: convs.toLocaleString(),
      }),
      t('settings.cleanup.linkCleanupTitle'),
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

  cleaning.value = true
  try {
    const res: any = await http.post(`/admin/links/${props.linkId}/cleanup`, {
      retention: targetRetention,
      include_conversions: includeConversions.value,
      sync_stats: syncStats.value,
      clear_caches: clearCaches.value,
    })
    if (unmounted) return
    const d = res.data || {}
    ElMessage.success(t('settings.cleanup.linkCleanDone', {
      code: d.short_code || preview.link.shortCode,
      clicks: Number(d.deleted_click_logs ?? 0).toLocaleString(),
      conversions: Number(d.deleted_conversions ?? 0).toLocaleString(),
    }))
    emit('cleaned')
    await loadPreview()
  } catch (e) {
    console.error(e)
  } finally {
    if (!unmounted) cleaning.value = false
  }
}

function formatDateTime(iso: string): string {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

watch(
  () => props.linkId,
  (id) => {
    loaded.value = false
    loadError.value = ''
    retention.value = '3d'
    includeConversions.value = false
    syncStats.value = false
    clearCaches.value = false
    if (id) {
      loadPreview()
    }
  },
  { immediate: true },
)

onUnmounted(() => {
  unmounted = true
  reqSeq++
})
</script>

<style scoped lang="scss">
.mb-12 { margin-bottom: 12px; }

.link-meta-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 14px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);
}

.meta-item {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.meta-label {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.code-pill {
  font-family: 'SF Mono', Monaco, Consolas, monospace;
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text-strong);
  background: var(--nc-bg-muted);
  border: 1px solid var(--nc-border);
  padding: 2px 8px;
  border-radius: var(--nc-radius-sm);
}

.meta-title {
  font-size: 12px;
  color: var(--nc-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 240px;
}

.meta-stats {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--nc-text-secondary);

  b {
    color: var(--nc-text);
    font-weight: 600;
  }
}

.time-span {
  margin-top: 8px;
  font-size: 11px;
  color: var(--nc-text-muted);
}

.section-label {
  margin: 14px 0 8px;
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text);
}

.range-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(112px, 1fr));
  gap: 8px;
}

.range-pill {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  padding: 8px 10px;
  border-radius: var(--nc-radius-md);
  border: 1px solid var(--el-border-color);
  background: var(--nc-bg-card);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.15s, background 0.15s;

  &:hover:not(:disabled) {
    border-color: var(--nc-border-strong);
    background: var(--nc-bg-subtle);
  }

  &.active {
    border-color: var(--nc-accent);
    background: var(--nc-bg-muted);

    .pill-title,
    .pill-count {
      color: var(--nc-text-strong);
    }
  }

  &.danger.active {
    border-color: var(--nc-danger);
    background: var(--nc-danger-soft);

    .pill-title,
    .pill-count {
      color: var(--nc-danger);
    }
  }

  &:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .pill-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--nc-text);
  }

  .pill-count {
    font-size: 13px;
    font-weight: 700;
    color: var(--nc-text-secondary);
    font-family: 'SF Mono', Monaco, Consolas, monospace;
  }
}

.preview-box {
  margin-top: 14px;
  padding: 12px 14px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);

  &.active {
    background: var(--nc-warning-soft);
    border-color: var(--nc-warning-border);
  }
}

.preview-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}

.preview-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text);
}

.preview-cutoff {
  font-size: 11px;
  color: var(--nc-text-secondary);
  font-family: 'SF Mono', Monaco, Consolas, monospace;
}

.preview-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}

.pv-item {
  .pv-label {
    font-size: 11px;
    color: var(--nc-text-secondary);
  }

  .pv-val {
    margin-top: 4px;
    font-size: 20px;
    font-weight: 700;
    color: var(--nc-text);
    line-height: 1.2;

    &.warn {
      color: var(--nc-danger);
    }
  }

  .pv-muted {
    font-size: 11px;
    font-weight: 400;
    color: var(--nc-text-muted);
  }

  .pv-sub {
    margin-top: 3px;
    font-size: 11px;
    color: var(--nc-text-secondary);
  }
}

.options-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 14px;

  :deep(.el-checkbox) {
    height: auto;
    white-space: normal;
    align-items: flex-start;
  }

  .opt-hint {
    font-size: 11px;
    color: var(--nc-text-muted);
    margin-left: 4px;
  }
}

.action-bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px dashed var(--el-border-color-lighter);
}
</style>
