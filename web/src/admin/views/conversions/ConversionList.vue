<template>
  <div class="page-container">
    <PageHero
      :title="t('conversions.title')"
      subtitle="实时追踪所有像素任务与安装器回传的转化明细、设备与来源归因"
      :icon="Histogram"
      accent="violet"
    >
      <template #actions>
        <el-button :icon="Refresh" :loading="loading" @click="reload">
          {{ t('common.refresh') }}
        </el-button>
      </template>
    </PageHero>

    <!-- Stats -->
    <div class="stats-grid">
      <StatCard
        :icon="DataLine"
        :label="t('conversions.stats.today')"
        :value="stats.today.count"
        icon-bg="rgba(99, 102, 241, 0.1)"
        icon-color="#6366f1"
      />
      <StatCard
        :icon="TrendCharts"
        :label="t('conversions.stats.last7')"
        :value="stats.last7.count"
        icon-bg="rgba(59, 130, 246, 0.1)"
        icon-color="#3b82f6"
      />
      <StatCard
        :icon="Histogram"
        :label="t('conversions.stats.last30')"
        :value="stats.last30.count"
        icon-bg="rgba(139, 92, 246, 0.1)"
        icon-color="#8b5cf6"
      />
    </div>

    <!-- Filters + Table -->
    <div class="card mt-20">
      <div class="filter-bar">
        <el-select
          v-model="filter.pixelTaskId"
          clearable
          :placeholder="t('conversions.filter.pixelTask')"
          style="width: 240px"
          @change="applyFilter"
        >
          <el-option
            v-for="p in pixelTasks"
            :key="p.id"
            :label="p.name"
            :value="p.id"
          >
            <span class="opt-row">
              <span class="opt-dot" :style="{ background: p.color }" />
              <span>{{ p.name }}</span>
            </span>
          </el-option>
        </el-select>
        <el-input
          v-model="filter.shortCode"
          :placeholder="t('conversions.filter.shortCode')"
          clearable
          style="width: 180px"
          @change="applyFilter"
        />
        <el-select
          v-model="filter.event"
          clearable
          :placeholder="t('conversions.filter.event')"
          style="width: 180px"
          @change="applyFilter"
        >
          <el-option :label="eventLabel('PageView')" value="PageView" />
          <el-option :label="eventLabel('Purchase')" value="Purchase" />
          <el-option :label="eventLabel('Lead')" value="Lead" />
          <el-option :label="eventLabel('AddToCart')" value="AddToCart" />
          <el-option :label="eventLabel('Registration')" value="Registration" />
        </el-select>
        <el-radio-group v-model="filter.range" size="small" @change="applyFilter">
          <el-radio-button value="7d">{{ t('pixels.range.7d') }}</el-radio-button>
          <el-radio-button value="30d">{{ t('pixels.range.30d') }}</el-radio-button>
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
        </el-radio-group>
        <el-button :icon="Refresh" size="small" @click="reload">
          {{ t('common.refresh') }}
        </el-button>
      </div>

      <el-table
        v-loading="loading"
        :data="store.conversions"
        size="small"
        stripe
        style="width: 100%; margin-top: 12px"
      >
        <el-table-column :label="t('pixels.col.time')" width="170">
          <template #default="{ row }">
            <span class="mono-sm">{{ formatDateTime(row.createdAt) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('conversions.col.pixelTask')" min-width="180">
          <template #default="{ row }">
            <a class="link" @click="$router.push(`/pixels/${row.pixelTaskId}`)">
              {{ row.pixelTaskName || '#' + row.pixelTaskId }}
            </a>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('pixels.col.event')" width="160">
          <template #default="{ row }">
            <el-tag size="small">{{ eventLabel(row.eventType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('pixels.col.source')" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.shortCode" size="small" type="primary">
              {{ row.shortCode }}
            </el-tag>
            <el-tag v-else size="small" type="info">direct</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('pixels.col.visitor')" min-width="220">
          <template #default="{ row }">
            <div class="visitor-cell">
              <span class="ip">{{ row.ip }}</span>
              <span v-if="row.country" class="geo">
                {{ row.country }}{{ row.city ? ' · ' + row.city : '' }}
              </span>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('pixels.col.device')" width="240">
          <template #default="{ row }">
            <span class="device-icons">
              <TechIcon type="device" :name="row.device" :size="13" />
              <TechIcon v-if="useful(row.os)" type="os" :name="row.os" :size="13" />
              <TechIcon v-if="useful(row.browser)" type="browser" :name="row.browser" :size="13" />
              <span class="device-text">{{ formatDevice(row) }}</span>
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('pixels.col.integration')" width="80">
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
              @click="confirmDelete(row)"
            />
          </template>
        </el-table-column>
      </el-table>

      <div v-if="store.conversionsTotal === 0 && !loading" class="empty-state">
        <el-icon :size="36"><Histogram /></el-icon>
        <div>{{ t('conversions.empty') }}</div>
      </div>

      <div v-if="store.conversionsTotal > PAGE_SIZE" class="pagination-bar">
        <el-pagination
          :current-page="page"
          :page-size="PAGE_SIZE"
          :total="store.conversionsTotal"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="onPageChange"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  DataLine, TrendCharts, Histogram, Refresh, Delete,
} from '@element-plus/icons-vue'
import { ElMessageBox } from 'element-plus'
import PageHero from '@/admin/components/PageHero.vue'
import StatCard from '@/admin/components/StatCard.vue'
import TechIcon from '@/admin/components/TechIcon.vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import { usePixelsStore } from '@/admin/stores/pixels'
import type { PixelTask } from '@/types'
import { useViewport } from '@/admin/composables/useViewport'

const { t, te } = useI18n()
const { isMobile } = useViewport()
const store = usePixelsStore()

const loading = ref(false)
const pixelTasks = ref<PixelTask[]>([])
const page = ref(1)

const filter = reactive({
  pixelTaskId: '',
  shortCode: '',
  event: '',
  range: 'all' as '7d' | '30d' | 'all',
})

const stats = reactive({
  today: { count: 0 },
  last7: { count: 0 },
  last30: { count: 0 },
})

onMounted(async () => {
  pixelTasks.value = await store.loadAllActive()
  await Promise.all([reload(), loadStats()])
})

// 改筛选条件必须回到第 1 页 —— 否则在第 N 页改条件会带着 page=N 请求,
// 结果集不足 N 页时表格直接空掉,看起来像"筛选没生效"
function applyFilter() {
  page.value = 1
  reload()
}

const PAGE_SIZE = 30

async function reload(retried = false) {
  loading.value = true
  await store.loadConversions({
    pixelTaskId: filter.pixelTaskId || undefined,
    shortCode: filter.shortCode || undefined,
    event: filter.event || undefined,
    range: filter.range === 'all' ? undefined : filter.range,
    page: page.value,
  })
  // 删完末页最后一条后 total 变小,页码要跟着回退,否则表格空白
  const fix = overflowPage(store.conversionsTotal, PAGE_SIZE, page.value)
  if (fix !== null && !retried) {
    page.value = fix
    return reload(true)
  }
  loading.value = false
}

async function loadStats() {
  try {
    const res: any = await http.get('/admin/conversions/stats')
    Object.assign(stats, {
      today: res.data?.today || { count: 0 },
      last7: res.data?.last7 || { count: 0 },
      last30: res.data?.last30 || { count: 0 },
    })
  } catch (e) {
    console.error(e)
  }
}

function onPageChange(p: number) {
  page.value = p
  reload()
}

async function confirmDelete(row: any) {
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
  reload()
  loadStats()
}

function eventLabel(ev: string): string {
  if (ev.startsWith('Custom.')) return `${t('pixels.eventName._custom')} · ${ev.slice(7)}`
  const key = `pixels.eventName.${ev}`
  return te(key) ? t(key) : ev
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
.stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 16px;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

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

.empty-dash {
  color: var(--nc-border-strong);
  font-size: 13px;
}

.link {
  color: var(--nc-primary);
  cursor: pointer;
  font-size: 13px;

  &:hover {
    text-decoration: underline;
  }
}

.empty-state {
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

.opt-row {
  display: flex;
  align-items: center;
  gap: 8px;

  .opt-dot {
    width: 8px;
    height: 8px;
    border-radius: var(--nc-radius-full);
  }
}
</style>
