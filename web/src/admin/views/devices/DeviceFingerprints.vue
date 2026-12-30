<template>
  <div class="page-container">
    <PageHero
      :title="t('devices.title')"
      :subtitle="t('devices.subtitle')"
      :icon="Iphone"
      accent="emerald"
    >
      <template #actions>
        <el-button type="primary" :loading="store.classifying" @click="store.catalogClassify()">
          {{ t('devices.catalogClassifyBtn') }}
        </el-button>
        <el-button plain :loading="store.backfilling" @click="store.backfillLogs()">
          {{ t('devices.backfillLogsBtn') }}
        </el-button>
        <el-button :icon="Refresh" @click="refresh">{{ t('common.refresh') }}</el-button>
      </template>
    </PageHero>

    <div class="card hint-card">
      {{ t('devices.rootHint') }}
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
          <div class="stat-name">{{ t(`devices.categories.${cat.key}`) }}</div>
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
          <div class="stat-name">{{ t('devices.pending') }}</div>
          <div class="stat-value">{{ store.stats.pending }}</div>
        </div>
      </div>
    </div>

    <!-- OS distribution + top brands -->
    <div v-if="hasStats" class="dist-row">
      <div class="card dist-card">
        <h4>{{ t('devices.osDist') }}</h4>
        <div class="dist-list">
          <div
            v-for="(cnt, os) in store.stats.byOS"
            :key="os"
            class="dist-item clickable"
            :class="{ active: store.osFilter === String(os) }"
            @click="toggleOsFilter(String(os))"
          >
            <span class="d-name"><TechIcon type="os" :name="String(os)" :size="14" /> {{ os }}</span>
            <span class="d-count">{{ cnt.toLocaleString() }}</span>
          </div>
        </div>
      </div>
      <div class="card dist-card">
        <h4>{{ t('devices.topBrands') }}</h4>
        <div class="dist-list">
          <div
            v-for="b in store.stats.topBrands.slice(0, 12)"
            :key="b.brand"
            class="dist-item clickable"
            :class="{ active: store.brandFilter === b.brand }"
            @click="toggleBrandFilter(b.brand)"
          >
            <span class="d-name">{{ b.brand }}</span>
            <span class="d-count">{{ b.count.toLocaleString() }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- 新机发布售价档位分布条（一键按消费能力分层筛选） -->
    <div v-if="hasPriceStats" class="card price-tier-bar">
      <div class="pt-head">
        <h4>{{ t('devices.priceTierTitle') }}</h4>
        <span class="pt-sub">{{ t('devices.priceTierSub') }}</span>
      </div>
      <div class="pt-grid">
        <button
          v-for="tier in priceTiers"
          :key="tier.key"
          type="button"
          class="pt-card"
          :class="[tier.key, { active: store.priceTierFilter === tier.key }]"
          @click="togglePriceTierFilter(tier.key)"
        >
          <div class="pt-top">
            <span class="pt-badge" :class="tier.key">{{ priceTierLabel(tier.key) }}</span>
            <span class="pt-range">{{ tier.range }}</span>
          </div>
          <div class="pt-metrics">
            <strong>{{ (store.stats.byPriceTier?.[tier.key]?.count || 0).toLocaleString() }} {{ t('devices.priceTierModelsUnit') }}</strong>
            <span>{{ (store.stats.byPriceTier?.[tier.key]?.hits || 0).toLocaleString() }} {{ t('devices.priceTierHitsUnit') }}</span>
          </div>
        </button>
      </div>
    </div>

    <!-- Filters + table -->
    <div class="card">
      <div class="filter-panel">
        <div class="filter-row">
          <el-input
            v-model="store.keyword"
            :placeholder="t('devices.filterSearchPlaceholder')"
            :prefix-icon="Search"
            clearable
            style="width: 250px"
            @input="onSearch"
          />
          <el-select
            v-model="store.brandFilter"
            :placeholder="t('devices.filterBrandPlaceholder')"
            filterable
            allow-create
            clearable
            style="width: 150px"
            @change="onFilterChange"
          >
            <el-option
              v-for="b in store.stats.topBrands"
              :key="b.brand"
              :value="b.brand"
              :label="`${b.brand} (${b.count})`"
            />
          </el-select>
          <el-select
            v-model="store.osFilter"
            :placeholder="t('devices.filterOsPlaceholder')"
            clearable
            style="width: 135px"
            @change="onFilterChange"
          >
            <el-option
              v-for="(cnt, osName) in store.stats.byOS"
              :key="String(osName)"
              :value="String(osName)"
              :label="`${osName} (${cnt})`"
            />
          </el-select>
          <el-select
            v-model="store.priceTierFilter"
            :placeholder="t('devices.filterPriceTierPlaceholder')"
            clearable
            style="width: 145px"
            @change="onFilterChange"
          >
            <el-option
              v-for="tier in priceTiers"
              :key="tier.key"
              :value="tier.key"
              :label="`${priceTierLabel(tier.key)} · ${tier.range}`"
            />
          </el-select>
          <el-select
            v-model="store.sourceFilter"
            :placeholder="t('devices.filterSourcePlaceholder')"
            clearable
            style="width: 130px"
            @change="onFilterChange"
          >
            <el-option value="catalog" :label="t('devices.sources.catalog')" />
            <el-option value="excel" :label="t('devices.sources.excel')" />
            <el-option value="manual" :label="t('devices.sources.manual')" />
            <el-option value="ai" :label="t('devices.sources.ai')" />
            <el-option value="unclassified" :label="t('devices.sources.unclassified')" />
          </el-select>
          <el-select
            v-model="store.trafficFilter"
            :placeholder="t('devices.filterTrafficPlaceholder')"
            clearable
            style="width: 130px"
            @change="onFilterChange"
          >
            <el-option value="real" :label="t('devices.traffics.real')" />
            <el-option value="hot" :label="t('devices.traffics.hot')" />
            <el-option value="preset" :label="t('devices.traffics.preset')" />
          </el-select>
          <el-select
            v-model="store.sortBy"
            style="width: 155px"
            @change="onFilterChange"
          >
            <el-option value="hits_desc" :label="t('devices.sorts.hits_desc')" />
            <el-option value="latest" :label="t('devices.sorts.latest')" />
            <el-option value="price_desc" :label="t('devices.sorts.price_desc')" />
            <el-option value="year_desc" :label="t('devices.sorts.year_desc')" />
          </el-select>
        </div>

        <div class="filter-row filter-row-sub">
          <el-radio-group v-model="store.categoryFilter" size="small" @change="onCategoryChange">
            <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
            <el-radio-button v-for="cat in categories" :key="cat.key" :value="cat.key">
              {{ t(`devices.categories.${cat.key}`) }}
            </el-radio-button>
          </el-radio-group>

          <div class="filter-summary">
            <span class="fs-total">{{ t('devices.totalCountPrefix') }} <strong>{{ store.total.toLocaleString() }}</strong> {{ t('devices.totalCountSuffix') }}</span>
            <el-button v-if="hasActiveFilters" size="small" link type="primary" @click="onResetFilters">
              {{ t('devices.clearFilters') }} ({{ activeFilterCount }})
            </el-button>
          </div>
        </div>
      </div>

      <div v-if="store.error" class="error-retry-bar" role="alert" style="margin-top: 12px">
        <span>{{ t('common.loadFailed') }}: {{ store.error }}</span>
        <el-button size="small" type="danger" plain :loading="store.loading" @click="store.loadList(store.failedPage)">
          {{ t('common.retry') }}
        </el-button>
      </div>

      <el-table :data="store.list" v-loading="store.loading" stripe style="margin-top: 14px">
        <template #empty>
          <div v-if="store.loaded && !store.loading && !store.error" class="empty-table-hint">
            {{ t('devices.emptyList') }}
          </div>
          <div v-else />
        </template>
        <el-table-column :label="t('devices.productNameCol')" min-width="215">
          <template #default="{ row }">
            <div class="device-cell">
              <div class="d-name">
                {{ row.deviceName || row.brand || t('devices.unknown') }}
                <span v-if="row.releaseYear > 0" class="release-year">{{ row.releaseYear }}</span>
                <span v-if="sourceLabel(row)" class="src-badge" :class="sourceKind(row)">{{ sourceLabel(row) }}</span>
              </div>
              <div class="d-fp">{{ row.fingerprint }}</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('devices.brand')" width="115">
          <template #default="{ row }">
            <button
              v-if="row.brand"
              type="button"
              class="brand-pill"
              @click="toggleBrandFilter(row.brand)"
            >
              {{ row.brand }}
            </button>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('devices.hardwareModelCol')" min-width="135">
          <template #default="{ row }">
            <code v-if="row.model" class="model-code">{{ row.model }}</code>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('devices.launchPriceCol')" width="158">
          <template #default="{ row }">
            <div v-if="row.launchPrice" class="price-cell">
              <span v-if="row.priceTier" class="pt-badge sm" :class="row.priceTier">{{ priceTierLabel(row.priceTier) }}</span>
              <span class="price-val">{{ row.launchPrice }}</span>
            </div>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('devices.category')" width="92">
          <template #default="{ row }">
            <span class="cat-badge" :class="row.category || 'unknown'">
              {{ t(`devices.categories.${row.category || 'unknown'}`) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('devices.os')" width="160">
          <template #default="{ row }">
            <span v-if="row.os" class="icon-cell">
              <TechIcon type="os" :name="row.os" :size="14" />
              <span class="os-name">{{ row.os }}</span>
              <span v-if="row.osVersion" class="os-ver">{{ row.osVersion }}</span>
            </span>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('devices.browser')" width="140">
          <template #default="{ row }">
            <span v-if="parseBrowser(row.userAgent)" class="icon-cell">
              <TechIcon type="browser" :name="parseBrowser(row.userAgent)" :size="14" />
              <span>{{ parseBrowser(row.userAgent) }}</span>
            </span>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('devices.confidence')" width="120">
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
        <el-table-column v-if="!isMobile" :label="t('devices.hitCount')" prop="hitCount" width="100" align="right">
          <template #default="{ row }">
            <span class="hit-count">{{ row.hitCount.toLocaleString() }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('devices.lastSeen')" width="160">
          <template #default="{ row }">
            <span class="muted">{{ formatDate(row.lastSeenAt) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="150" fixed="right" align="center">
          <template #default="{ row }">
            <el-button :icon="Edit" size="small" text @click="openDetail(row)" />
            <el-button :icon="RefreshRight" size="small" text @click="store.reclassify(row.id)" />
            <el-popconfirm :title="t('devices.deleteConfirm')" @confirm="store.remove(row.id)">
              <template #reference>
                <el-button :icon="Delete" size="small" text type="danger" />
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          :current-page="store.currentPage"
          :page-size="store.pageSize"
          :total="store.total"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="onPageChange"
        />
      </div>
    </div>

    <!-- Detail / edit drawer -->
    <el-drawer v-model="detailOpen" :title="t('devices.detail')" size="540px">
      <div v-if="current" class="detail-pane">
        <div class="detail-row">
          <span class="label">{{ t('devices.fingerprint') }}</span>
          <code class="fp">{{ current.fingerprint }}</code>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.userAgent') }}</span>
          <pre class="ua">{{ current.userAgent }}</pre>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.deviceName') }}</span>
          <span>{{ current.deviceName || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.brand') }}</span>
          <span>{{ current.brand || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.model') }}</span>
          <span>{{ current.model || '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.os') }}</span>
          <span>{{ current.os || '-' }} <span class="muted">{{ current.osVersion }}</span></span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.releaseYear') }}</span>
          <span>{{ current.releaseYear > 0 ? current.releaseYear : '-' }}</span>
        </div>
        <div class="detail-row">
          <span class="label">发布售价区间</span>
          <span v-if="current.launchPrice" class="price-cell">
            <span v-if="current.priceTier" class="pt-badge sm" :class="current.priceTier">{{ priceTierLabel(current.priceTier) }}</span>
            <span class="price-val">{{ current.launchPrice }}</span>
          </span>
          <span v-else class="muted">-</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.hitCount') }}</span>
          <span class="hit-count">{{ current.hitCount.toLocaleString() }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.firstSeen') }}</span>
          <span class="muted">{{ formatDate(current.firstSeenAt) }}</span>
        </div>
        <div class="detail-row">
          <span class="label">{{ t('devices.lastSeen') }}</span>
          <span class="muted">{{ formatDate(current.lastSeenAt) }}</span>
        </div>

        <el-divider>{{ t('devices.aiResult') }}</el-divider>

        <div class="detail-row">
          <span class="label">{{ t('devices.aiModel') }}</span>
          <span class="muted">{{ current.aiModel || '-' }}</span>
        </div>
        <div v-if="current.aiReasoning" class="reasoning">
          <div class="label">{{ t('devices.reasoning') }}</div>
          <p>{{ current.aiReasoning }}</p>
        </div>

        <el-divider>{{ t('devices.manualEdit') }}</el-divider>

        <el-form label-width="100px">
          <el-form-item :label="t('devices.category')">
            <el-select v-model="editForm.category" style="width: 100%">
              <el-option
                v-for="cat in categories"
                :key="cat.key"
                :value="cat.key"
                :label="t(`devices.categories.${cat.key}`)"
              />
              <el-option value="unknown" :label="t('devices.categories.unknown')" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('devices.brand')">
            <el-input v-model="editForm.brand" placeholder="例如 vivo / Samsung / Apple" />
          </el-form-item>
          <el-form-item :label="t('devices.model')">
            <el-input v-model="editForm.model" placeholder="例如 V2437 / SM-S918B" />
          </el-form-item>
          <el-form-item :label="t('devices.deviceName')">
            <el-input v-model="editForm.device_name" />
          </el-form-item>
          <el-form-item :label="t('devices.os')">
            <el-input v-model="editForm.os" />
          </el-form-item>
          <el-form-item :label="t('devices.osVersion')">
            <el-input v-model="editForm.os_version" />
          </el-form-item>
          <el-form-item :label="t('devices.releaseYear')">
            <el-input-number v-model="editForm.release_year" :min="0" :max="2100" />
          </el-form-item>
          <el-form-item :label="t('devices.launchPriceCol')">
            <el-input v-model="editForm.launch_price" :placeholder="t('devices.launchPricePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('devices.priceTierLabel')">
            <el-select v-model="editForm.price_tier" clearable style="width: 100%">
              <el-option v-for="tier in priceTiers" :key="tier.key" :value="tier.key" :label="`${priceTierLabel(tier.key)} (${tier.range})`" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :loading="savingEdit" @click="saveEdit">{{ t('common.save') }}</el-button>
            <el-button :loading="reclassifying" @click="onReclassifyInDrawer">
              {{ t('devices.reclassify') }}
            </el-button>
          </el-form-item>
        </el-form>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Search, Edit, Delete, Refresh, RefreshRight, Loading,
  Iphone, Monitor, Memo, VideoCamera, Aim, Cpu,
} from '@element-plus/icons-vue'
import PageHero from '@/admin/components/PageHero.vue'
import TechIcon from '@/admin/components/TechIcon.vue'
import { useDeviceFingerprintsStore } from '@/admin/stores/deviceFingerprints'
import type { DeviceFingerprint, DeviceCategory } from '@/types'
import { useViewport } from '@/admin/composables/useViewport'

const { t, te } = useI18n()
const route = useRoute()
const { isMobile } = useViewport()
const store = useDeviceFingerprintsStore()

interface CategoryMeta {
  key: DeviceCategory
  icon: any
}

const categories: CategoryMeta[] = [
  { key: 'phone', icon: Iphone },
  { key: 'desktop', icon: Monitor },
  { key: 'tablet', icon: Memo },
  { key: 'tv', icon: VideoCamera },
  { key: 'wearable', icon: Aim },
  { key: 'bot', icon: Cpu },
]

const priceTiers = [
  { key: 'ultra', range: '$1,000+' },
  { key: 'flagship', range: '$700–$999' },
  { key: 'upper_mid', range: '$400–$699' },
  { key: 'mid', range: '$200–$399' },
  { key: 'entry', range: '<$200' },
]

const hasStats = computed(() => Object.keys(store.stats.byOS).length > 0)
const hasPriceStats = computed(() => {
  const tiers = store.stats.byPriceTier || {}
  return Object.values(tiers).some((v) => (v?.count || 0) > 0)
})
const activeFilterCount = computed(() => {
  let n = 0
  if (store.keyword) n++
  if (store.categoryFilter !== 'all') n++
  if (store.brandFilter) n++
  if (store.osFilter) n++
  if (store.priceTierFilter) n++
  if (store.sourceFilter) n++
  if (store.trafficFilter) n++
  if (store.sortBy !== 'hits_desc') n++
  return n
})
const hasActiveFilters = computed(() => activeFilterCount.value > 0)

onMounted(() => {
  const q = route.query
  if (
    (typeof q.brand === 'string' && q.brand.trim()) ||
    (typeof q.keyword === 'string' && q.keyword.trim()) ||
    (typeof q.price_tier === 'string' && q.price_tier.trim())
  ) {
    store.resetFilters()
    if (typeof q.brand === 'string' && q.brand.trim()) store.brandFilter = q.brand.trim()
    if (typeof q.keyword === 'string' && q.keyword.trim()) store.keyword = q.keyword.trim()
    if (typeof q.price_tier === 'string' && q.price_tier.trim()) store.priceTierFilter = q.price_tier.trim()
  }
  store.loadList(1)
  store.loadStats()
})

let searchTimer: ReturnType<typeof setTimeout> | undefined
onUnmounted(() => {
  if (searchTimer) clearTimeout(searchTimer)
})

function onSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    store.loadList(1)
  }, 300)
}

function onPageChange(page: number) {
  store.loadList(page)
}

function onCategoryChange() {
  store.loadList(1)
}

function onFilterChange() {
  store.loadList(1)
}

function onResetFilters() {
  store.resetFilters()
  store.loadList(1)
}

function togglePriceTierFilter(tier: string) {
  store.priceTierFilter = store.priceTierFilter === tier ? '' : tier
  store.loadList(1)
}

function priceTierLabel(tier: string): string {
  const key = `devices.priceTiers.${tier}`
  return te(key) ? t(key) : tier
}

function filterBy(category: 'all' | DeviceCategory) {
  store.categoryFilter = category
  store.loadList(1)
}

function toggleBrandFilter(brand: string) {
  store.brandFilter = store.brandFilter === brand ? '' : brand
  store.loadList(1)
}

function toggleOsFilter(os: string) {
  store.osFilter = store.osFilter === os ? '' : os
  store.loadList(1)
}

function sourceKind(row: DeviceFingerprint): string {
  if (row.manualOverride) return 'manual'
  if (row.aiModel === 'excel-catalog') return 'excel'
  if (row.aiModel === 'builtin-catalog') return 'catalog'
  if (row.aiModel) return 'ai'
  return ''
}

function sourceLabel(row: DeviceFingerprint): string {
  if (row.manualOverride) return t('devices.sources.badgeManual')
  if (row.aiModel === 'excel-catalog') return t('devices.sources.badgeExcel')
  if (row.aiModel === 'builtin-catalog') return t('devices.sources.badgeCatalog')
  if (row.aiModel) return t('devices.sources.badgeAi')
  return ''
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

function parseBrowser(ua: string): string {
  if (!ua) return ''
  const low = ua.toLowerCase()
  if (low.includes('micromessenger')) return 'WeChat'
  if (low.includes(' qq/') || low.includes('qqbrowser')) return 'QQ'
  if (low.includes('ucbrowser') || low.includes('ucweb')) return 'UC'
  if (low.includes('baiduboxapp') || low.includes('baidubrowser')) return 'Baidu'
  if (low.includes('samsungbrowser')) return 'Samsung Internet'
  if (low.includes('brave')) return 'Brave'
  if (low.includes('vivaldi')) return 'Vivaldi'
  if (low.includes('yabrowser')) return 'Yandex'
  if (low.includes('arc/')) return 'Arc'
  if (low.includes('duckduckgo')) return 'DuckDuckGo'
  if (low.includes('whale')) return 'Whale'
  if (low.includes('crios')) return 'Chrome'
  if (low.includes('fxios')) return 'Firefox'
  if (low.includes('edg/') || low.includes('edga/') || low.includes('edgios/')) return 'Edge'
  if (low.includes('opr/') || low.includes('opera')) return 'Opera'
  if (low.includes('chrome') && !low.includes('chromium')) return 'Chrome'
  if (low.includes('chromium')) return 'Chromium'
  if (low.includes('firefox')) return 'Firefox'
  if (low.includes('safari')) return 'Safari'
  return ''
}

// detail drawer
const detailOpen = ref(false)
const savingEdit = ref(false)
const reclassifying = ref(false)
const current = ref<DeviceFingerprint | null>(null)
const editForm = reactive({
  category: 'unknown' as DeviceCategory,
  brand: '',
  model: '',
  device_name: '',
  os: '',
  os_version: '',
  release_year: 0,
  launch_price: '',
  price_tier: '',
})

function openDetail(row: DeviceFingerprint) {
  current.value = row
  editForm.category = row.category
  editForm.brand = row.brand
  editForm.model = row.model
  editForm.device_name = row.deviceName
  editForm.os = row.os
  editForm.os_version = row.osVersion
  editForm.release_year = row.releaseYear
  editForm.launch_price = row.launchPrice || ''
  editForm.price_tier = row.priceTier || ''
  detailOpen.value = true
}

async function saveEdit() {
  if (!current.value) return
  savingEdit.value = true
  try {
    const ok = await store.update(current.value.id, {
      ...editForm,
      manual_override: true,
    })
    if (ok) {
      detailOpen.value = false
    }
  } finally {
    savingEdit.value = false
  }
}

async function onReclassifyInDrawer() {
  if (!current.value) return
  reclassifying.value = true
  try {
    const ok = await store.reclassify(current.value.id)
    if (ok) {
      detailOpen.value = false
    }
  } finally {
    reclassifying.value = false
  }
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
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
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

  &:hover { border-color: var(--nc-primary); }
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
  }
  &.phone .stat-icon    { background: var(--nc-success); }
  &.desktop .stat-icon  { background: var(--nc-primary); }
  &.tablet .stat-icon   { background: var(--nc-violet); }
  &.tv .stat-icon       { background: var(--nc-warning); }
  &.wearable .stat-icon { background: var(--nc-pink); }
  &.bot .stat-icon      { background: var(--nc-danger); }
  &.pending .stat-icon  { background: var(--nc-text-muted); }

  .stat-name { font-size: 12px; color: var(--nc-text-secondary); }
  .stat-value { font-size: 18px; font-weight: 600; color: var(--nc-text); }
}

.dist-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--nc-space-4);
  margin-bottom: var(--nc-space-4);
}

@media (max-width: 900px) {
  .dist-row { grid-template-columns: 1fr; }
}

.dist-card {
  h4 { margin: 0 0 10px; font-size: 13px; font-weight: 600; color: var(--nc-text); }
}

.dist-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
  gap: 6px;
}

.dist-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 8px;
  background: var(--nc-bg);
  border: 1px solid transparent;
  border-radius: var(--nc-radius-sm);
  font-size: 12px;

  &.clickable {
    cursor: pointer;
    transition: border-color .14s, background-color .14s;
    &:hover { border-color: var(--nc-primary); }
    &.active {
      border-color: var(--nc-primary);
      background: var(--nc-primary-soft);
    }
  }

  .d-name { color: var(--nc-text); font-weight: 500; }
  .d-count { color: var(--nc-text-secondary); }
}

.brand-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 9px;
  border-radius: 6px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
  color: var(--nc-text-strong);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: border-color .14s, color .14s;

  &:hover {
    border-color: var(--nc-primary);
    color: var(--nc-primary);
  }
}

.model-code {
  display: inline-block;
  font-family: 'SF Mono', Monaco, Consolas, monospace;
  font-size: 12px;
  color: var(--nc-text);
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  border-radius: 5px;
  padding: 2px 7px;
  word-break: break-all;
}

.src-badge {
  display: inline-block;
  margin-left: 6px;
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 600;
  vertical-align: middle;

  &.catalog { background: rgba(16, 185, 129, 0.12); color: #059669; }
  &.excel   { background: rgba(37, 99, 235, 0.12); color: #2563eb; }
  &.manual  { background: rgba(245, 158, 11, 0.14); color: #d97706; }
  &.ai      { background: rgba(139, 92, 246, 0.12); color: #7c3aed; }
}

.price-tier-bar {
  margin-bottom: var(--nc-space-4);

  .pt-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 10px;
    h4 { margin: 0; font-size: 13px; font-weight: 600; color: var(--nc-text); }
    .pt-sub { font-size: 11.5px; color: var(--nc-text-muted); }
  }

  .pt-grid {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 10px;

    @media (max-width: 1000px) {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }

  .pt-card {
    text-align: left;
    padding: 10px 12px;
    border-radius: 8px;
    border: 1px solid var(--nc-border);
    background: var(--nc-bg);
    cursor: pointer;
    transition: border-color .14s, background-color .14s;

    &:hover { border-color: var(--nc-primary); }
    &.active {
      border-color: var(--nc-primary);
      background: var(--nc-primary-soft);
    }

    .pt-top {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 6px;
      margin-bottom: 6px;
    }

    .pt-range {
      font-family: 'SF Mono', Monaco, Consolas, monospace;
      font-size: 11px;
      color: var(--nc-text-secondary);
    }

    .pt-metrics {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 6px;
      strong { font-size: 14px; font-weight: 700; color: var(--nc-text-strong); }
      span { font-size: 11px; color: var(--nc-text-muted); }
    }
  }
}

.pt-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 10.5px;
  font-weight: 600;
  white-space: nowrap;

  &.sm { font-size: 10px; padding: 1px 5px; }
  &.ultra     { background: rgba(124, 58, 237, 0.14); color: #7c3aed; }
  &.flagship  { background: rgba(37, 99, 235, 0.14); color: #2563eb; }
  &.upper_mid { background: rgba(14, 165, 233, 0.14); color: #0284c7; }
  &.mid       { background: rgba(16, 185, 129, 0.14); color: #059669; }
  &.entry     { background: rgba(113, 113, 122, 0.14); color: #52525b; }
}

.price-cell {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;

  .price-val {
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.filter-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.filter-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.filter-row-sub {
  justify-content: space-between;
  padding-top: 8px;
  border-top: 1px dashed var(--nc-border);
}

.filter-summary {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  color: var(--nc-text-secondary);
  strong { color: var(--nc-text-strong); }
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
}

.device-cell {
  .d-name {
    font-size: 13px;
    color: var(--nc-text);
    font-weight: 500;

    .release-year {
      margin-left: 6px;
      font-size: 11px;
      color: var(--nc-text-secondary);
      font-weight: 400;
    }
  }
  .d-fp {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 11px;
    color: var(--nc-text-secondary);
    margin-top: 2px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 320px;
  }
}

.cat-badge {
  display: inline-block;
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 600;
  border-radius: var(--nc-radius-sm);
  background: var(--nc-bg-subtle);
  color: var(--nc-text-secondary);

  &.phone { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
  &.desktop { background: var(--nc-primary-soft-2); color: var(--nc-primary-text); }
  &.tablet { background: var(--nc-violet-soft); color: var(--nc-violet-text); }
  &.tv { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
  &.wearable { background: var(--nc-pink-soft); color: var(--nc-pink-text); }
  &.bot { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
  &.unknown { background: var(--nc-bg-subtle); color: var(--nc-text-secondary); }
}

.icon-cell {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.os-name { font-size: 13px; font-weight: 500; color: var(--nc-text); }
.os-ver {
  margin-left: 4px;
  font-size: 11px;
  color: var(--nc-text-secondary);
}

.hit-count { font-weight: 600; color: var(--nc-text); }

.muted { color: var(--nc-text-secondary); font-size: 12px; }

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
  align-items: flex-start;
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
    padding-top: 1px;
  }

  .fp {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 12px;
    color: var(--nc-text-strong);
    background: var(--nc-bg-subtle);
    border: 1px solid var(--nc-border);
    padding: 2px 7px;
    border-radius: 5px;
  }

  .ua {
    margin: 0;
    flex: 1;
    padding: 9px 11px;
    background: var(--nc-bg-subtle);
    border: 1px solid var(--nc-border);
    border-radius: var(--nc-radius-md);
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 11.5px;
    line-height: 1.55;
    color: var(--nc-text);
    white-space: pre-wrap;
    word-break: break-all;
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
