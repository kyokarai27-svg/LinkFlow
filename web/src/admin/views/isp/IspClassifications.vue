<template>
  <div class="page-container">
    <PageHero
      :title="t('isp.title')"
      subtitle="基于 ASN 与运营商特征的 AI 自动分类库，区分住宅、移动、机房与代理流量"
      :icon="Cloudy"
      accent="emerald"
    >
      <template #actions>
        <el-button type="primary" :loading="store.classifying" @click="store.catalogClassify()">
          离线规则一键识别
        </el-button>
        <el-button plain :loading="store.backfilling" @click="store.backfillLogs()">
          回填历史 IP 类型
        </el-button>
        <el-button :icon="Refresh" @click="refresh">{{ t('common.refresh') }}</el-button>
      </template>
    </PageHero>

    <div class="card hint-card">
      {{ t('isp.rootHint') }}
    </div>

    <!-- Stats overview -->
    <div class="stats-grid">
      <div
        v-for="cat in categories"
        :key="cat.key"
        class="stat-card"
        :class="[cat.key, { active: store.categoryFilter === cat.key }]"
        @click="filterBy(cat.key)"
      >
        <div class="stat-icon">
          <el-icon :size="20"><component :is="cat.icon" /></el-icon>
        </div>
        <div class="stat-body">
          <div class="stat-name">{{ t(`isp.categories.${cat.key}`) }}</div>
          <div class="stat-value">{{ store.stats.byCategory[cat.key] || 0 }}</div>
        </div>
      </div>
      <div
        class="stat-card pending"
        :class="{ active: store.categoryFilter === 'unknown' }"
        @click="filterBy('unknown')"
      >
        <div class="stat-icon"><el-icon :size="20"><Loading /></el-icon></div>
        <div class="stat-body">
          <div class="stat-name">{{ t('isp.pending') }}</div>
          <div class="stat-value">{{ store.stats.pending }}</div>
        </div>
      </div>
    </div>

    <!-- Filters + table -->
    <div class="card">
      <div class="filter-bar">
        <el-input
          v-model="store.keyword"
          :placeholder="t('isp.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          style="width: 280px"
          @input="onSearch"
        />
        <el-radio-group v-model="store.categoryFilter" size="small" @change="onCategoryChange">
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
          <el-radio-button v-for="cat in categories" :key="cat.key" :value="cat.key">
            {{ t(`isp.categories.${cat.key}`) }}
          </el-radio-button>
        </el-radio-group>
      </div>

      <el-table :data="store.list" v-loading="store.loading" stripe style="margin-top: 16px">
        <el-table-column prop="asn" label="ASN" width="120">
          <template #default="{ row }">
            <code class="asn-code">{{ row.asn }}</code>
          </template>
        </el-table-column>
        <el-table-column :label="t('isp.isp')" min-width="200">
          <template #default="{ row }">
            <div class="isp-cell">
              <div class="isp-name">{{ row.isp || row.org || '-' }}</div>
              <div v-if="row.org && row.org !== row.isp" class="isp-org">{{ row.org }}</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('isp.country')" width="80" align="center">
          <template #default="{ row }">
            <span v-if="row.country" class="country-flag">{{ flagEmoji(row.country) }} {{ row.country }}</span>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('isp.category')" width="160">
          <template #default="{ row }">
            <span class="cat-badge" :class="row.category || 'unknown'">
              {{ t(`isp.categories.${row.category || 'unknown'}`) }}
            </span>
            <el-tag v-if="row.manualOverride" size="small" type="warning" round style="margin-left: 4px">
              {{ t('isp.manual') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('isp.confidence')" width="110">
          <template #default="{ row }">
            <el-progress
              v-if="row.confidence > 0"
              :percentage="row.confidence"
              :stroke-width="6"
              :show-text="true"
              :color="confidenceColor(row.confidence)"
            />
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('isp.hitCount')" prop="hitCount" width="100" align="right">
          <template #default="{ row }">
            <span class="hit-count">{{ row.hitCount.toLocaleString() }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('isp.lastSeen')" width="160">
          <template #default="{ row }">
            <span class="muted">{{ formatDate(row.lastSeenAt) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="180" fixed="right" align="center">
          <template #default="{ row }">
            <el-button :icon="Edit" size="small" text @click="openDetail(row)" />
            <el-button :icon="RefreshRight" size="small" text @click="store.reclassify(row.id)" />
            <el-popconfirm :title="t('isp.deleteConfirm')" @confirm="store.remove(row.id)">
              <template #reference>
                <el-button :icon="Delete" size="small" text type="danger" />
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="store.currentPage"
          :page-size="store.pageSize"
          :total="store.total"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="() => store.loadList()"
        />
      </div>
    </div>

    <!-- Detail / edit drawer -->
    <el-drawer v-model="detailOpen" :title="t('isp.detail')" size="520px">
      <div v-if="current" class="detail-pane">
        <div class="detail-row">
          <span class="label">ASN</span>
          <code>{{ current.asn }}</code>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.isp') }}</span>
          <span>{{ current.isp || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.org') }}</span>
          <span>{{ current.org || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.country') }}</span>
          <span>{{ flagEmoji(current.country) }} {{ current.country || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.hitCount') }}</span>
          <span class="hit-count">{{ current.hitCount.toLocaleString() }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.firstSeen') }}</span>
          <span class="muted">{{ formatDate(current.firstSeenAt) }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.lastSeen') }}</span>
          <span class="muted">{{ formatDate(current.lastSeenAt) }}</span>
        </div>

        <el-divider>{{ t('isp.aiResult') }}</el-divider>

        <div class="detail-row">
          <span class="label">{{ t('isp.aiModel') }}</span>
          <span class="muted">{{ current.aiModel || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('isp.classifiedAt') }}</span>
          <span class="muted">{{ current.classifiedAt ? formatDate(current.classifiedAt) : t('isp.notClassified') }}</span>
        </div>
        <div v-if="current.aiReasoning" class="reasoning">
          <div class="label">{{ t('isp.reasoning') }}</div>
          <p>{{ current.aiReasoning }}</p>
        </div>

        <el-divider>{{ t('isp.manualEdit') }}</el-divider>

        <el-form label-width="100px">
          <el-form-item :label="t('isp.category')">
            <el-select v-model="editCategory" style="width: 100%">
              <el-option
                v-for="cat in categories"
                :key="cat.key"
                :value="cat.key"
                :label="t(`isp.categories.${cat.key}`)"
              />
              <el-option value="unknown" :label="t('isp.categories.unknown')" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" @click="saveEdit">{{ t('common.save') }}</el-button>
            <el-button @click="store.reclassify(current.id); detailOpen = false">
              {{ t('isp.reclassify') }}
            </el-button>
          </el-form-item>
        </el-form>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Search, Edit, Delete, Refresh, RefreshRight, Loading,
  HomeFilled, Cellphone, OfficeBuilding, Lock, Cloudy, Iphone,
} from '@element-plus/icons-vue'
import { useIspClassificationsStore } from '@/admin/stores/ispClassifications'
import PageHero from '@/admin/components/PageHero.vue'
import { flagEmoji } from '@/admin/composables/useCountries'
import type { IspClassification, IspCategory } from '@/types'
import { useViewport } from '@/admin/composables/useViewport'

const { t } = useI18n()
const route = useRoute()
const { isMobile } = useViewport()
const store = useIspClassificationsStore()

interface CategoryMeta {
  key: IspCategory
  icon: any
}

const categories: CategoryMeta[] = [
  { key: 'hosting', icon: Cloudy },
  { key: 'mobile', icon: Cellphone },
  { key: 'residential', icon: HomeFilled },
  { key: 'business', icon: OfficeBuilding },
  { key: 'vpn', icon: Lock },
  { key: 'proxy', icon: Iphone },
]

onMounted(() => {
  if (typeof route.query.keyword === 'string' && route.query.keyword.trim()) {
    store.categoryFilter = 'all'
    store.keyword = route.query.keyword.trim()
    store.currentPage = 1
  }
  store.loadList()
  store.loadStats()
})

let searchTimer: ReturnType<typeof setTimeout>
function onSearch() {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    store.currentPage = 1
    store.loadList()
  }, 300)
}

function onCategoryChange() {
  store.currentPage = 1
  store.loadList()
}

function filterBy(category: 'all' | IspCategory) {
  store.categoryFilter = category
  store.currentPage = 1
  store.loadList()
}

function refresh() {
  store.loadList()
  store.loadStats()
}

function confidenceColor(c: number): string {
  if (c >= 80) return '#10b981'
  if (c >= 50) return '#3b82f6'
  if (c > 0) return '#f59e0b'
  return '#94a3b8'
}

function formatDate(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

// === detail drawer ===
const detailOpen = ref(false)
const current = ref<IspClassification | null>(null)
const editCategory = ref<IspCategory>('unknown')

function openDetail(row: IspClassification) {
  current.value = row
  editCategory.value = row.category
  detailOpen.value = true
}

async function saveEdit() {
  if (!current.value) return
  await store.update(current.value.id, {
    category: editCategory.value,
    manual_override: true,
  })
  detailOpen.value = false
}
</script>

<style scoped lang="scss">
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.hint-card {
  padding: 10px 14px;
  background: var(--nc-primary-soft);
  border-left: 3px solid var(--nc-primary);
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);
  margin-bottom: 16px;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 10px;
  margin-bottom: 16px;
}

.stat-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--nc-radius);
  background: var(--nc-bg-card);
  border: 1px solid var(--el-border-color-lighter);
  cursor: pointer;
  transition: all .15s;

  &:hover {
    border-color: var(--nc-primary);
    box-shadow: var(--nc-shadow-md);
  }

  &.active {
    border-color: var(--nc-primary);
    box-shadow: var(--nc-ring);
  }

  .stat-icon {
    width: 36px;
    height: 36px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--nc-radius-md);
    color: var(--nc-text-on-accent);
    flex-shrink: 0;
  }

  &.hosting .stat-icon { background: var(--nc-primary); }
  &.mobile .stat-icon { background: var(--nc-success); }
  &.residential .stat-icon { background: var(--nc-violet); }
  &.business .stat-icon { background: var(--nc-indigo); }
  &.vpn .stat-icon { background: var(--nc-danger); }
  &.proxy .stat-icon { background: var(--nc-warning); }
  &.pending .stat-icon { background: var(--nc-text-muted); }

  .stat-name {
    font-size: 12px;
    color: var(--nc-text-secondary);
    margin-bottom: 2px;
  }

  .stat-value {
    font-size: 18px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
}

.asn-code {
  font-family: 'SF Mono', Monaco, monospace;
  font-size: 12px;
  color: var(--nc-primary);
  font-weight: 600;
}

.isp-cell {
  .isp-name {
    font-size: 13px;
    color: var(--nc-text);
    font-weight: 500;
  }

  .isp-org {
    font-size: 11px;
    color: var(--nc-text-secondary);
    margin-top: 2px;
  }
}

.country-flag {
  font-size: 13px;
}

.cat-badge {
  display: inline-block;
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 600;
  border-radius: var(--nc-radius-sm);
  background: var(--nc-bg-subtle);
  color: var(--nc-text-secondary);

  &.hosting { background: var(--nc-primary-soft-2); color: var(--nc-primary-text); }
  &.mobile { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
  &.residential { background: var(--nc-violet-soft); color: var(--nc-violet-text); }
  &.business { background: var(--nc-indigo-soft-2); color: var(--nc-indigo-text); }
  &.vpn { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
  &.proxy { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
  &.unknown { background: var(--nc-bg-subtle); color: var(--nc-text-secondary); }
}

.hit-count {
  font-weight: 600;
  color: var(--nc-text);
}

.muted {
  color: var(--nc-text-secondary);
  font-size: 12px;
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.detail-pane {
  padding: 0 2px;
}

.detail-row {
  display: flex;
  align-items: center;
  padding: 9px 0;
  font-size: 13px;
  border-bottom: 1px solid var(--nc-border);

  &:last-of-type {
    border-bottom: none;
  }

  .label {
    width: 100px;
    color: var(--nc-text-muted);
    font-size: 12px;
    font-weight: 500;
    flex-shrink: 0;
  }
}

.reasoning {
  margin: 12px 0;
  padding: 12px 14px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  border-left: 3px solid var(--nc-text-muted);
  border-radius: var(--nc-radius-md);

  .label {
    font-size: 12px;
    font-weight: 600;
    color: var(--nc-text-strong);
    margin-bottom: 6px;
  }

  p {
    margin: 0;
    font-size: 13px;
    line-height: 1.65;
    color: var(--nc-text-secondary);
  }
}
</style>
