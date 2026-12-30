<template>
  <div v-loading="store.loading" class="page-container">
    <PageHero
      :title="task?.name || t('pixels.title')"
      :subtitle="task ? `Token: ${task.token}` : ''"
      :icon="Histogram"
      accent="violet"
    >
      <template #badges>
        <el-tag v-if="task" size="small" :type="statusTag(task.status)" effect="light">
          {{ t(`pixels.status.${task.status}`) }}
        </el-tag>
      </template>
      <template #actions>
        <el-button :icon="ArrowLeft" plain @click="goBack">
          {{ t('common.back') }}
        </el-button>
      </template>
    </PageHero>

    <el-tabs v-model="activeTab" class="detail-tabs">
      <!-- === Overview === -->
      <el-tab-pane :label="t('pixels.tabs.overview')" name="overview">
        <div v-if="task" class="overview">
          <div class="stat-row">
            <div class="stat-card">
              <div class="stat-label">{{ t('pixels.stats.events') }}</div>
              <div class="stat-value">{{ task.totalConversions.toLocaleString() }}</div>
            </div>
            <div class="stat-card">
              <div class="stat-label">{{ t('pixels.stats.lastAt') }}</div>
              <div class="stat-value-sm">
                {{ task.lastConvertedAt ? formatDateTime(task.lastConvertedAt) : '—' }}
              </div>
            </div>
            <div class="stat-card">
              <div class="stat-label">{{ t('pixels.stats.linkedLinks') }}</div>
              <div class="stat-value">{{ store.detailLinkedLinks.length }}</div>
            </div>
          </div>

          <!-- 事件类型分布:Meta Pixel 风格的 Event Breakdown -->
          <div v-if="store.detailByEvent.length > 0" class="card">
            <div class="card-head">
              <h3>{{ t('pixels.eventBreakdown.title') }}</h3>
              <span class="head-hint">{{ t('pixels.eventBreakdown.hint') }}</span>
            </div>
            <div class="event-breakdown">
              <div
                v-for="ev in store.detailByEvent"
                :key="ev.eventType"
                class="event-row"
              >
                <div class="ev-left">
                  <el-tag size="small" :type="eventTagType(ev.eventType)">{{ eventLabel(ev.eventType) }}</el-tag>
                  <span class="ev-count">{{ ev.count.toLocaleString() }}</span>
                  <span class="ev-pct">({{ eventPct(ev.count) }}%)</span>
                </div>
                <div class="ev-right" />
                <div class="ev-bar">
                  <div
                    class="ev-bar-fill"
                    :style="{ width: eventPct(ev.count) + '%', background: task.color }"
                  />
                </div>
              </div>
            </div>
          </div>

          <div class="card">
            <div class="card-head">
              <h3>{{ t('pixels.info.title') }}</h3>
            </div>
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">Token</span>
                <div class="token-wrap">
                  <code>{{ task.token }}</code>
                  <CopyButton :text="task.token" />
                </div>
              </div>
              <div v-if="task.clientName" class="info-item">
                <span class="info-label">{{ t('pixels.form.clientName') }}</span>
                <span class="info-value">{{ task.clientName }}</span>
              </div>
              <div v-if="task.clientContact" class="info-item">
                <span class="info-label">{{ t('pixels.form.clientContact') }}</span>
                <span class="info-value">{{ task.clientContact }}</span>
              </div>
              <div class="info-item">
                <span class="info-label">{{ t('pixels.form.dedup') }}</span>
                <el-tag size="small" :type="task.dedupEnabled ? 'success' : 'info'">
                  {{ task.dedupEnabled ? t('common.enabled') : t('common.disabled') }}
                </el-tag>
              </div>
              <div v-if="task.description" class="info-item full">
                <span class="info-label">{{ t('pixels.form.description') }}</span>
                <span class="info-value">{{ task.description }}</span>
              </div>
            </div>
          </div>

          <div v-if="store.detailLinkedLinks.length > 0" class="card">
            <div class="card-head">
              <h3>{{ t('pixels.linkedLinks') }}</h3>
              <span class="head-hint">{{ t('pixels.linkedLinksHint') }}</span>
            </div>
            <el-table :data="store.detailLinkedLinks" size="small">
              <el-table-column prop="short_code" label="Short Code" width="120">
                <template #default="{ row }">
                  <code class="mono">{{ row.short_code }}</code>
                </template>
              </el-table-column>
              <el-table-column prop="title" :label="t('links.title')" min-width="200" />
              <el-table-column :label="t('links.clickCount')" width="100" align="right">
                <template #default="{ row }">
                  {{ row.total_clicks?.toLocaleString() || 0 }}
                </template>
              </el-table-column>
              <el-table-column :label="t('pixels.stats.conversions')" width="100" align="right">
                <template #default="{ row }">
                  {{ row.conversions?.toLocaleString() || 0 }}
                </template>
              </el-table-column>
              <el-table-column :label="t('pixels.conversionRate')" width="120" align="right">
                <template #default="{ row }">
                  <el-tag
                    size="small"
                    :type="row.conversion_rate > 5 ? 'success' : row.conversion_rate > 1 ? 'warning' : 'info'"
                  >
                    {{ row.conversion_rate?.toFixed(2) || 0 }}%
                  </el-tag>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </div>
      </el-tab-pane>

      <!-- === Integration code === -->
      <el-tab-pane :label="t('pixels.tabs.code')" name="code">
        <div v-if="store.detailSnippets && task" class="code-section">
          <div class="code-banner">
            <el-icon :size="18"><InfoFilled /></el-icon>
            <span>{{ t('pixels.codeIntro') }}</span>
          </div>

          <el-tabs v-model="codeTab" type="border-card" class="code-sub-tabs">
            <!-- JS SDK -->
            <el-tab-pane name="js">
              <template #label>
                <span class="code-tab-label">
                  <el-icon><Star /></el-icon>
                  {{ t('pixels.code.js') }}
                  <el-tag size="small" type="success">{{ t('pixels.recommended') }}</el-tag>
                </span>
              </template>
              <div class="code-desc">{{ t('pixels.code.jsDesc') }}</div>
              <CodeBlock :code="store.detailSnippets.js" language="html" />
            </el-tab-pane>

            <!-- Image pixel -->
            <el-tab-pane name="image">
              <template #label>
                <span class="code-tab-label">
                  <el-icon><Picture /></el-icon>
                  {{ t('pixels.code.image') }}
                </span>
              </template>
              <div class="code-desc">{{ t('pixels.code.imageDesc') }}</div>
              <CodeBlock :code="store.detailSnippets.image" language="html" />
            </el-tab-pane>

            <!-- S2S -->
            <el-tab-pane name="s2s">
              <template #label>
                <span class="code-tab-label">
                  <el-icon><Connection /></el-icon>
                  {{ t('pixels.code.s2s') }}
                </span>
              </template>
              <div class="code-desc">{{ t('pixels.code.s2sDesc') }}</div>
              <CodeBlock :code="store.detailSnippets.s2s" language="bash" />
            </el-tab-pane>
          </el-tabs>
        </div>
      </el-tab-pane>

      <!-- === Conversions === -->
      <el-tab-pane :label="t('pixels.tabs.conversions')" name="conversions">
        <div class="card">
          <div class="filter-bar">
            <el-radio-group v-model="convRange" size="small">
              <el-radio-button value="7d">{{ t('pixels.range.7d') }}</el-radio-button>
              <el-radio-button value="30d">{{ t('pixels.range.30d') }}</el-radio-button>
              <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
            </el-radio-group>
            <el-button size="small" :icon="Refresh" @click="loadConvs">
              {{ t('common.refresh') }}
            </el-button>
          </div>

          <el-table :data="store.conversions" size="small" stripe style="margin-top: 12px">
            <el-table-column :label="t('pixels.col.time')" width="170">
              <template #default="{ row }">
                <span class="mono-sm">{{ formatDateTime(row.createdAt) }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="eventType" :label="t('pixels.col.event')" width="160">
              <template #default="{ row }">
                <el-tag size="small">{{ eventLabel(row.eventType) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('pixels.col.source')" width="90">
              <template #default="{ row }">
                <el-tag v-if="row.shortCode" size="small" type="primary">
                  {{ row.shortCode }}
                </el-tag>
                <el-tag v-else size="small" type="info">direct</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('pixels.col.visitor')" min-width="220">
              <template #default="{ row }">
                <div class="visitor-cell">
                  <span class="ip">{{ row.ip }}</span>
                  <span v-if="row.country" class="geo">{{ row.country }} · {{ row.city || '-' }}</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column :label="t('pixels.col.device')" width="240">
              <template #default="{ row }">
                <span class="device-icons">
                  <TechIcon type="device" :name="row.device" :size="13" />
                  <TechIcon v-if="useful(row.os)" type="os" :name="row.os" :size="13" />
                  <TechIcon v-if="useful(row.browser)" type="browser" :name="row.browser" :size="13" />
                  <span class="device-text">{{ formatDevice(row) }}</span>
                </span>
              </template>
            </el-table-column>
            <el-table-column :label="t('pixels.col.integration')" width="80">
              <template #default="{ row }">
                <el-tag size="small" effect="plain">{{ row.source || 'js' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('common.actions')" width="80" align="center" fixed="right">
              <template #default="{ row }">
                <el-button
                  size="small"
                  text
                  type="danger"
                  :icon="Delete"
                  @click="confirmDeleteConv(row)"
                />
              </template>
            </el-table-column>
          </el-table>

          <div v-if="store.conversionsTotal === 0" class="empty-conv">
            <el-icon :size="36"><Histogram /></el-icon>
            <div>{{ t('pixels.emptyConversions') }}</div>
          </div>

          <div v-if="store.conversionsTotal > 30" class="pagination-bar">
            <el-pagination
              :current-page="convPage"
              :page-size="30"
              :total="store.conversionsTotal"
              layout="total, prev, pager, next"
              background
              size="small"
              @current-change="onConvPageChange"
            />
          </div>
        </div>
      </el-tab-pane>

      <!-- === Settings === -->
      <el-tab-pane :label="t('pixels.tabs.settings')" name="settings">
        <div v-if="task" class="card">
          <div class="settings-section">
            <h4>{{ t('pixels.settings.token') }}</h4>
            <p class="section-desc">{{ t('pixels.settings.tokenDesc') }}</p>
            <div class="danger-box">
              <el-icon :size="16"><WarningFilled /></el-icon>
              <div class="danger-body">
                <div class="danger-title">{{ t('pixels.settings.regenTitle') }}</div>
                <div class="danger-desc">{{ t('pixels.settings.regenDesc') }}</div>
              </div>
              <el-button
                type="warning"
                plain
                :loading="regenerating"
                :disabled="regenerating"
                @click="confirmRegenerate"
              >
                {{ t('pixels.settings.regenBtn') }}
              </el-button>
            </div>
          </div>

          <div class="settings-section">
            <h4>{{ t('pixels.settings.status') }}</h4>
            <p class="section-desc">{{ t('pixels.settings.statusDesc') }}</p>
            <el-radio-group v-model="statusForm" @change="onStatusChange">
              <el-radio value="active">{{ t('pixels.status.active') }}</el-radio>
              <el-radio value="paused">{{ t('pixels.status.paused') }}</el-radio>
              <el-radio value="archived">{{ t('pixels.status.archived') }}</el-radio>
            </el-radio-group>
          </div>

          <div class="settings-section danger-section">
            <h4>{{ t('pixels.settings.danger') }}</h4>
            <div class="danger-box danger-red">
              <el-icon :size="16"><Delete /></el-icon>
              <div class="danger-body">
                <div class="danger-title">{{ t('pixels.settings.deleteTitle') }}</div>
                <div class="danger-desc">{{ t('pixels.settings.deleteDesc') }}</div>
              </div>
              <el-button type="danger" plain @click="confirmDelete">
                {{ t('common.delete') }}
              </el-button>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowLeft, Refresh, InfoFilled, Star, Picture, Connection,
  Histogram, WarningFilled, Delete,
} from '@element-plus/icons-vue'
import { ElMessageBox } from 'element-plus'
import PageHero from '@/admin/components/PageHero.vue'
import CopyButton from '@/admin/components/CopyButton.vue'
import CodeBlock from '@/admin/components/CodeBlock.vue'
import TechIcon from '@/admin/components/TechIcon.vue'
import { usePixelsStore } from '@/admin/stores/pixels'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const store = usePixelsStore()

const taskId = computed(() => String(route.params.id))
const task = computed(() => store.detail)

const activeTab = ref((route.query.tab as string) || 'overview')
const codeTab = ref('js')

const convRange = ref<'7d' | '30d' | 'all'>('all')
const convPage = ref(1)

const statusForm = ref('active')
const regenerating = ref(false)

onMounted(async () => {
  await store.loadDetail(taskId.value)
  if (task.value) {
    statusForm.value = task.value.status
  }
  if (activeTab.value === 'conversions') {
    loadConvs()
  }
})

watch(activeTab, (tab) => {
  if (tab === 'conversions') {
    loadConvs()
  }
})

watch(convRange, () => {
  convPage.value = 1
  loadConvs()
})

async function loadConvs() {
  await store.loadConversions({
    pixelTaskId: taskId.value,
    range: convRange.value === 'all' ? undefined : convRange.value,
    page: convPage.value,
  })
}

function onConvPageChange(p: number) {
  convPage.value = p
  loadConvs()
}

async function onStatusChange(s: string) {
  await store.update(taskId.value, { status: s as any })
  await store.loadDetail(taskId.value)
}

async function confirmRegenerate() {
  if (regenerating.value) return
  try {
    await ElMessageBox.confirm(
      t('pixels.settings.regenConfirm'),
      t('pixels.settings.regenTitle'),
      { type: 'warning', confirmButtonClass: 'el-button--warning' },
    )
  } catch {
    return
  }
  regenerating.value = true
  try {
    await store.regenerateToken(taskId.value)
    await store.loadDetail(taskId.value)
  } finally {
    regenerating.value = false
  }
}

async function confirmDelete() {
  try {
    await ElMessageBox.confirm(
      t('pixels.confirmDelete', {
        name: task.value?.name || '',
        count: task.value?.totalConversions || 0,
      }),
      t('pixels.settings.deleteTitle'),
      { type: 'warning', confirmButtonClass: 'el-button--danger' },
    )
  } catch {
    return
  }
  await store.remove(taskId.value)
  router.push('/pixels')
}

async function confirmDeleteConv(row: any) {
  try {
    await ElMessageBox.confirm(
      t('pixels.confirmDeleteConv'),
      t('common.delete'),
      { type: 'warning', confirmButtonClass: 'el-button--danger' },
    )
  } catch {
    return
  }
  await store.deleteConversion(row.id)
  loadConvs()
  await store.loadDetail(taskId.value)
}

function goBack() {
  router.push('/pixels')
}

function statusTag(s: string) {
  if (s === 'active') return 'success'
  if (s === 'paused') return 'warning'
  return 'info'
}

const STANDARD_EVENT_COLORS: Record<string, string> = {
  PageView: '',
  Lead: 'warning',
  Purchase: 'success',
  AddToCart: 'info',
  InitiateCheckout: 'info',
  Registration: 'warning',
  Subscribe: 'success',
}

function eventTagType(ev: string): any {
  return STANDARD_EVENT_COLORS[ev] ?? 'info'
}

function eventLabel(ev: string): string {
  if (ev.startsWith('Custom.')) return `${t('pixels.eventName._custom')} · ${ev.slice(7)}`
  const key = `pixels.eventName.${ev}`
  return te(key) ? t(key) : ev
}

function eventPct(count: number): string {
  const total = store.detailByEvent.reduce((a, b) => a + b.count, 0)
  if (total === 0) return '0'
  return ((count / total) * 100).toFixed(1)
}

function useful(v: string) { return v && v !== 'Other' && v !== 'unknown' }

function formatDevice(row: any): string {
  const parts: string[] = []
  if (useful(row.deviceBrand)) {
    const b = String(row.deviceBrand).trim()
    const m = useful(row.deviceModel) ? String(row.deviceModel).trim() : ''
    if (m && (m.toLowerCase().startsWith(b.toLowerCase() + ' ') || m.toLowerCase() === b.toLowerCase())) {
      parts.push(m)
    } else {
      parts.push(b)
      if (m) parts.push(m)
    }
  } else if (useful(row.deviceModel)) {
    parts.push(row.deviceModel)
  } else if (useful(row.device)) {
    parts.push(row.device)
  }
  if (useful(row.os)) {
    parts.push(row.os + (useful(row.osVersion) ? ' ' + row.osVersion : ''))
  }
  if (useful(row.browser) && !useful(row.deviceBrand)) {
    parts.push(row.browser)
  }
  return parts.length > 0 ? parts.join(' · ') : '-'
}

function formatDateTime(iso: string) {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
</script>

<style scoped lang="scss">
.page-header {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 16px;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.title-group {
  display: flex;
  align-items: center;
  gap: 10px;

  h2 {
    margin: 0;
    font-size: 18px;
    font-weight: 600;
  }
}

.title-dot {
  width: 10px;
  height: 10px;
  border-radius: var(--nc-radius-full);
}

.detail-tabs {
  :deep(.el-tabs__header) {
    margin-bottom: 18px;
  }
}

// === Overview ===
.stat-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
  margin-bottom: 16px;
}

.stat-card {
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius);
  padding: 14px 16px;

  .stat-label {
    font-size: 12px;
    color: var(--nc-text-muted);
  }

  .stat-value {
    margin-top: 6px;
    font-size: 24px;
    font-weight: 700;
    color: var(--nc-text);
    line-height: 1.2;

    .currency {
      font-size: 12px;
      color: var(--nc-text-muted);
      margin-left: 4px;
      font-weight: 500;
    }
  }

  .stat-value-sm {
    margin-top: 8px;
    font-size: 13px;
    color: var(--nc-text-secondary);
    font-weight: 500;
  }

  .empty-dash {
    color: var(--nc-border-strong);
    font-weight: 400;
  }
}

// === Event breakdown ===
.event-breakdown {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.event-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  background: var(--nc-bg);
  border-radius: var(--nc-radius-md);
  overflow: hidden;

  .ev-left {
    display: flex;
    align-items: center;
    gap: 10px;
    z-index: 1;
  }

  .ev-count {
    font-size: 16px;
    font-weight: 700;
    color: var(--nc-text);
  }

  .ev-pct {
    font-size: 12px;
    color: var(--nc-text-muted);
  }

  .ev-right {
    display: flex;
    align-items: baseline;
    gap: 4px;
    z-index: 1;
  }

  .ev-value {
    font-size: 15px;
    font-weight: 600;
    color: var(--nc-success);
  }

  .ev-currency {
    font-size: 11px;
    color: var(--nc-text-muted);
    font-weight: 500;
  }

  .ev-value-empty {
    font-size: 13px;
    color: var(--nc-border-strong);
  }

  .ev-bar {
    position: absolute;
    left: 0;
    bottom: 0;
    width: 100%;
    height: 3px;
    background: transparent;
    pointer-events: none;
  }

  .ev-bar-fill {
    height: 100%;
    opacity: 0.25;
    transition: width .3s;
  }
}

.info-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 12px 20px;
}

.info-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 0;
  border-bottom: 1px dashed var(--nc-border);
  font-size: 13px;

  &.full {
    grid-column: 1 / -1;
    align-items: flex-start;
  }

  .info-label {
    min-width: 80px;
    color: var(--nc-text-muted);
    font-size: 12px;
  }

  .info-value {
    color: var(--nc-text);
  }
}

.token-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  background: var(--nc-bg);
  padding: 4px 10px;
  border-radius: var(--nc-radius-md);
  font-family: 'SF Mono', Monaco, monospace;
  font-size: 11px;
}

.card-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-bottom: 12px;

  h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
  }

  .head-hint {
    font-size: 12px;
    color: var(--nc-text-muted);
  }
}

// === Code tab ===
.code-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 16px;
  margin-bottom: 14px;
  background: var(--nc-primary-soft);
  border-radius: var(--nc-radius-md);
  color: var(--nc-primary-text);
  font-size: 13px;
}

.code-sub-tabs {
  :deep(.el-tabs__content) {
    padding: 18px 18px 14px;
  }
}

.code-tab-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.code-desc {
  margin-bottom: 12px;
  font-size: 12px;
  color: var(--nc-text-secondary);
  line-height: 1.7;
}

// === Conversions ===
.filter-bar {
  display: flex;
  align-items: center;
  gap: 12px;
}

.mono,
.mono-sm {
  font-family: 'SF Mono', Monaco, monospace;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.visitor-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;

  .ip {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 12px;
    color: var(--nc-text);
  }

  .geo {
    font-size: 11px;
    color: var(--nc-text-muted);
  }
}

.device-icons {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.device-text {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.money {
  font-weight: 600;
  color: var(--nc-success);
}

.empty-conv {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 60px;
  color: var(--nc-text-muted);
  font-size: 13px;
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}

// === Settings ===
.settings-section {
  padding: 16px 0;
  border-bottom: 1px solid var(--nc-bg-subtle);

  &:last-child {
    border-bottom: none;
  }

  h4 {
    margin: 0 0 6px;
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text);
  }

  .section-desc {
    margin: 0 0 12px;
    font-size: 12px;
    color: var(--nc-text-muted);
    line-height: 1.7;
  }
}

.danger-box {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  background: var(--nc-warning-soft);
  border: 1px solid var(--nc-warning-border);
  border-radius: var(--nc-radius-md);

  .danger-body {
    flex: 1;
  }

  .danger-title {
    font-size: 13px;
    font-weight: 600;
    color: var(--nc-warning-text);
  }

  .danger-desc {
    margin-top: 4px;
    font-size: 12px;
    color: var(--nc-warning-text);
  }

  // 红色变体:显式 class,避免 :has() 旧 Safari 不支持
  &.danger-red {
    background: var(--nc-danger-soft);
    border-color: var(--nc-danger-border);

    .danger-title {
      color: var(--nc-danger-text);
    }

    .danger-desc {
      color: var(--nc-danger-dark);
    }
  }
}
</style>
