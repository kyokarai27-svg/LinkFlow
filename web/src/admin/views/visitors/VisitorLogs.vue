<template>
  <div class="page-container">
    <PageHero
      :title="t('visitors.title')"
      subtitle="按 IP 与短码聚合的完整访客画像、归属地运营商、设备识别与斗篷命中详情"
      :badge="`${(store.total || 0).toLocaleString()} 条记录`"
      :icon="UserIcon"
      accent="slate"
    >
      <template #actions>
        <el-button :icon="Download" plain :loading="store.exporting" @click="onExportCsv">
          {{ t('visitors.exportCsv') }}
        </el-button>
        <el-button :icon="Delete" plain @click="$router.push({ path: '/settings', query: { tab: 'cleanup' } })">
          {{ t('visitors.cleanupBtn') }}
        </el-button>
        <el-button :icon="Refresh" :loading="store.loading" @click="store.load()">{{ t('common.refresh') }}</el-button>
      </template>
    </PageHero>

    <div class="metric-strip cols-4 mb-16">
      <StatCard
        :icon="UserIcon"
        label="筛选命中日志"
        :value="store.total || 0"
        icon-bg="rgba(37, 99, 235, 0.12)"
        icon-color="#2563eb"
      />
      <StatCard
        :icon="LinkIcon"
        label="本页独立 IP"
        :value="pageUniqueIps"
        icon-bg="rgba(14, 165, 233, 0.12)"
        icon-color="#0ea5e9"
      />
      <StatCard
        :icon="CircleCheck"
        label="本页正常放行"
        :value="pageNormalCount"
        icon-bg="rgba(16, 185, 129, 0.12)"
        icon-color="#10b981"
      />
      <StatCard
        :icon="Umbrella"
        label="本页斗篷拦截"
        :value="pageCloakCount"
        icon-bg="rgba(244, 63, 94, 0.12)"
        icon-color="#f43f5e"
      />
    </div>

    <div v-if="store.error" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ store.error }}</span>
      <el-button size="small" type="danger" plain @click="store.load(store.failedPage)">{{ t('common.retry') }}</el-button>
    </div>

    <div class="card hint-card">
      {{ t('visitors.rootHint') }}
    </div>

    <div class="card">
      <div class="filter-bar">
        <div class="filter-inputs">
          <el-input
            v-model="store.keyword"
            :placeholder="t('visitors.searchAllPlaceholder')"
            :prefix-icon="Search"
            clearable
            style="width: 260px"
            @input="onSearch"
          />
          <el-input
            v-model="store.shortCode"
            :placeholder="t('visitors.filterShortCode')"
            clearable
            style="width: 130px"
            @input="onSearch"
          />
          <el-input
            v-model="store.country"
            :placeholder="t('visitors.filterCountry')"
            clearable
            style="width: 115px"
            @input="onSearch"
          />
          <el-input
            v-model="store.brand"
            :placeholder="t('visitors.filterBrand')"
            clearable
            style="width: 120px"
            @input="onSearch"
          />
          <el-select v-model="store.priceTier" :placeholder="t('visitors.filterPriceTier')" clearable style="width: 125px" @change="onFilterChange">
            <el-option value="ultra" :label="t('cloak.values.device_price_tier.ultra')" />
            <el-option value="flagship" :label="t('cloak.values.device_price_tier.flagship')" />
            <el-option value="upper_mid" :label="t('cloak.values.device_price_tier.upper_mid')" />
            <el-option value="mid" :label="t('cloak.values.device_price_tier.mid')" />
            <el-option value="entry" :label="t('cloak.values.device_price_tier.entry')" />
          </el-select>
          <el-select v-model="store.ipType" :placeholder="t('visitors.filterIpType')" clearable style="width: 125px" @change="onFilterChange">
            <el-option value="residential" :label="t('cloak.ipTypes.residential')" />
            <el-option value="mobile" :label="t('cloak.ipTypes.mobile')" />
            <el-option value="hosting" :label="t('cloak.ipTypes.hosting')" />
            <el-option value="business" :label="t('cloak.ipTypes.business')" />
            <el-option value="vpn" :label="t('cloak.ipTypes.vpn')" />
            <el-option value="proxy" :label="t('cloak.ipTypes.proxy')" />
          </el-select>
          <el-input
            v-model="store.asn"
            :placeholder="t('visitors.filterAsn')"
            clearable
            style="width: 130px"
            @input="onSearch"
          />
          <el-select v-model="store.converted" :placeholder="t('visitors.filterConverted')" clearable style="width: 115px" @change="onFilterChange">
            <el-option value="yes" :label="t('visitors.convertedYes')" />
            <el-option value="no" :label="t('visitors.convertedNo')" />
          </el-select>
          <el-select v-model="store.range" size="default" style="width: 115px" @change="onFilterChange">
            <el-option value="all" :label="t('common.all')" />
            <el-option value="24h" :label="t('visitors.range24h')" />
            <el-option value="7d" :label="t('analytics.last7Days')" />
            <el-option value="30d" :label="t('analytics.last30Days')" />
            <el-option value="90d" :label="t('analytics.last90Days')" />
          </el-select>
          <el-button v-if="hasFilters" size="small" link type="primary" @click="onResetFilters">{{ t('visitors.clearFilters') }}</el-button>
        </div>
        <el-radio-group v-model="store.outcome" size="small" @change="onFilterChange">
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
          <el-radio-button value="normal">{{ t('visitors.outcomes.normal') }}</el-radio-button>
          <el-radio-button value="cloak">{{ t('visitors.outcomes.cloak') }}</el-radio-button>
        </el-radio-group>
      </div>

      <el-table
        :data="store.list"
        v-loading="store.loading"
        stripe
        style="margin-top: 16px"
      >
        <!-- 访客 IP + 地理 + ISP 富列 -->
        <el-table-column :label="t('visitors.visitor')" min-width="380">
          <template #default="{ row }">
            <div class="visitor-cell">
              <div class="ip-line">
                <span v-if="row.country" class="flag">{{ flagEmoji(row.country) }}</span>
                <code class="ip">{{ row.ip }}</code>
                <el-tag
                  v-if="row.ipType"
                  class="ip-type-tag"
                  size="small"
                  :type="ipTypeTag(row.ipType)"
                  effect="plain"
                >
                  {{ ipTypeLabel(row.ipType) }}
                </el-tag>
              </div>
              <div v-if="row.city || row.region || row.isp" class="geo-line">
                <span v-if="row.city">{{ row.city }}</span>
                <span v-if="row.region && row.region !== row.city">·{{ row.region }}</span>
                <span v-if="row.isp" class="isp">· {{ row.isp }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <!-- 设备 / 系统 / 浏览器 -->
        <el-table-column v-if="!isMobile" :label="t('visitors.device')" min-width="230">
          <template #default="{ row }">
            <div class="device-cell">
              <div class="d-line">
                <TechIcon type="device" :name="row.device" :size="14" />
                <span>{{ deviceLabel(row.device) }}</span>
                <template v-if="row.os">
                  <span class="os-sep">·</span>
                  <TechIcon type="os" :name="row.os" :size="13" />
                  <span class="os">{{ row.os }}<span v-if="row.osVersion">{{ ' ' + row.osVersion }}</span></span>
                </template>
              </div>
              <div v-if="row.browser || formatDeviceModel(row) || row.devicePriceTier" class="d-meta">
                <span v-if="formatDeviceModel(row)" class="device-model">{{ formatDeviceModel(row) }}</span>
                <span v-if="row.devicePriceTier" class="tier-pill" :class="row.devicePriceTier">
                  {{ priceTierLabel(row.devicePriceTier) }}
                </span>
                <template v-if="row.browser">
                  <TechIcon type="browser" :name="row.browser" :size="12" />
                  <span class="browser">{{ row.browser }}</span>
                </template>
              </div>
            </div>
          </template>
        </el-table-column>

        <!-- 短链接 + 处理结果 + 目标 -->
        <el-table-column v-if="!isMobile" :label="t('visitors.shortLink')" min-width="280">
          <template #default="{ row }">
            <div class="link-cell">
              <div class="code-line">
                <code class="code">{{ row.shortCode }}</code>
                <span class="outcome" :class="row.outcomeKind || 'normal'">
                  <el-icon :size="11"><component :is="outcomeIcon(row.outcomeKind || 'normal')" /></el-icon>
                  {{ t(`visitors.outcomes.${row.outcomeKind || 'normal'}`) }}
                </span>
                <span v-if="row.outcomeName" class="rule-name">({{ row.outcomeName }})</span>
                <el-tag v-if="row.conversionsCount > 0" size="small" type="success" effect="plain">
                  {{ t('visitors.badgeConv', { n: row.conversionsCount }) }}
                </el-tag>
                <el-tag v-if="row.installEventsCount > 0" size="small" type="primary" effect="plain">
                  {{ t('visitors.badgeInstall', { n: row.installEventsCount }) }}
                </el-tag>
              </div>
              <div v-if="row.targetUrl" class="target">
                → <span class="target-url">{{ row.targetUrl }}</span>
              </div>
              <div v-else-if="row.outcomeKind === 'cloak_block'" class="target blocked">
                403 Access Denied
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('visitors.visits')" prop="visits" width="90" align="right">
          <template #default="{ row }">
            <span class="visits">{{ row.visits.toLocaleString() }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!isMobile" :label="t('visitors.lastSeen')" width="170">
          <template #default="{ row }">
            <div class="time-cell">
              <div>{{ formatDate(row.lastSeen) }}</div>
              <div v-if="row.firstSeen !== row.lastSeen" class="first-seen">
                {{ t('visitors.firstAt') }} {{ formatDate(row.firstSeen) }}
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('common.actions')" width="110" align="center" fixed="right">
          <template #default="{ row }">
            <el-button
              :icon="View"
              size="small"
              text
              type="primary"
              @click="openDetail(row)"
            >
              {{ t('visitors.journeyDetailBtn') }}
            </el-button>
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
          @current-change="(p: number) => store.load(p)"
        />
      </div>
    </div>

    <!-- 详情抽屉:展示完整访问信息 -->
    <el-drawer
      v-model="detailOpen"
      :title="t('visitors.detail')"
      size="600px"
      direction="rtl"
    >
      <div v-if="current" class="detail-pane">
        <!-- 摘要 -->
        <div class="dt-section">
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.visits') }}</span>
            <span class="dt-value visits-big">{{ current.visits.toLocaleString() }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.firstAt') }}</span>
            <span class="dt-value muted">{{ formatDate(current.firstSeen) }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.lastSeen') }}</span>
            <span class="dt-value muted">{{ formatDate(current.lastSeen) }}</span>
          </div>
        </div>

        <!-- 请求头 -->
        <div class="dt-section-title">{{ t('visitors.headers') }}</div>
        <div class="dt-section">
          <div class="dt-row">
            <span class="dt-label">IP</span>
            <code class="dt-mono">{{ current.ip }}</code>
            <CopyButton :text="current.ip" />
          </div>
          <div class="dt-row vstack">
            <span class="dt-label">User-Agent</span>
            <pre class="dt-pre">{{ current.userAgent || t('visitors.empty') }}</pre>
            <CopyButton v-if="current.userAgent" :text="current.userAgent" />
          </div>
          <div class="dt-row vstack">
            <span class="dt-label">Accept-Language</span>
            <pre class="dt-pre">{{ current.acceptLanguage || t('visitors.empty') }}</pre>
          </div>
          <div class="dt-row vstack">
            <span class="dt-label">Referer</span>
            <pre class="dt-pre">{{ current.referrer || t('visitors.directVisit') }}</pre>
          </div>
        </div>

        <!-- 地理 -->
        <div class="dt-section-title">{{ t('visitors.geo') }}</div>
        <div class="dt-section">
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.country') }}</span>
            <span class="dt-value">{{ flagEmoji(current.country) }} {{ current.country || '-' }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.region') }}</span>
            <span class="dt-value">{{ current.region || '-' }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.city') }}</span>
            <span class="dt-value">{{ current.city || '-' }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.isp') }}</span>
            <span class="dt-value">{{ current.isp || '-' }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">ASN</span>
            <code class="dt-mono">{{ current.asn || '-' }}</code>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.ipType') }}</span>
            <el-tag v-if="current.ipType" size="small" :type="ipTypeTag(current.ipType)" effect="plain">
              {{ ipTypeLabel(current.ipType) }}
            </el-tag>
            <span v-else class="muted">-</span>
          </div>
        </div>

        <!-- 设备 -->
        <div class="dt-section-title">{{ t('visitors.deviceInfo') }}</div>
        <div class="dt-section">
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.device') }}</span>
            <span class="dt-value">{{ deviceLabel(current.device) }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.brand') }}</span>
            <span class="dt-value">{{ current.deviceBrand || '-' }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.model') }}</span>
            <span class="dt-value">{{ current.deviceModel || '-' }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.os') }}</span>
            <span class="dt-value">{{ current.os || '-' }}<span v-if="current.osVersion" class="muted">{{ ' ' + current.osVersion }}</span></span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.browser') }}</span>
            <span class="dt-value">{{ current.browser || '-' }}</span>
          </div>
        </div>

        <!-- 跳转结果 -->
        <div class="dt-section-title">{{ t('visitors.routing') }}</div>
        <div class="dt-section">
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.shortCode') }}</span>
            <code class="dt-mono code-primary">{{ current.shortCode }}</code>
          </div>
          <div class="dt-row" v-if="current.linkTitle">
            <span class="dt-label">{{ t('visitors.linkTitle') }}</span>
            <span class="dt-value">{{ current.linkTitle }}</span>
          </div>
          <div class="dt-row">
            <span class="dt-label">{{ t('visitors.outcome') }}</span>
            <span class="outcome" :class="current.outcomeKind || 'normal'">
              {{ t(`visitors.outcomes.${current.outcomeKind || 'normal'}`) }}
            </span>
            <span v-if="current.outcomeName" class="muted">({{ current.outcomeName }})</span>
          </div>
          <div class="dt-row vstack" v-if="current.targetUrl">
            <span class="dt-label">{{ t('visitors.targetUrl') }}</span>
            <pre class="dt-pre">{{ current.targetUrl }}</pre>
            <CopyButton :text="current.targetUrl" />
          </div>
          <div class="dt-row" style="margin-top: 6px; gap: 8px; flex-wrap: wrap">
            <el-button v-if="current.asn" size="small" plain @click="$router.push({ path: '/isp', query: { keyword: current.asn } })">
              {{ t('visitors.viewIspBtn', { asn: current.asn }) }}
            </el-button>
            <el-button v-if="current.deviceBrand" size="small" plain @click="$router.push({ path: '/devices', query: { brand: current.deviceBrand } })">
              {{ t('visitors.viewDevicesBtn', { brand: current.deviceBrand }) }}
            </el-button>
            <el-button v-if="current.cloakRuleId" size="small" plain @click="$router.push({ path: '/cloak' })">
              {{ t('visitors.viewCloakBtn') }}
            </el-button>
          </div>
        </div>

        <!-- 全链路访客归因时间轴（点击 -> 斗篷 -> 落地页/下载 -> 安装器 -> 像素转化） -->
        <div class="dt-section-title">{{ t('visitors.journeyTitle') }}</div>
        <div class="dt-section" v-loading="store.journeyLoading">
          <div v-if="store.journeyError" class="error-retry-bar" role="alert">
            <span>{{ store.journeyError }}</span>
            <el-button size="small" type="danger" plain @click="reloadJourney">{{ t('common.retry') }}</el-button>
          </div>
          <template v-else-if="store.journey">
            <div class="journey-summary">
              <span>{{ t('visitors.journeyClicks') }} <strong>{{ store.journey.summary.clicks }}</strong></span>
              <span>{{ t('visitors.journeyCloak') }} <strong>{{ store.journey.summary.cloak_hits }}</strong></span>
              <span>{{ t('visitors.journeyLanding') }} <strong>{{ store.journey.summary.landing_views }}</strong></span>
              <span>{{ t('visitors.journeyDownloads') }} <strong>{{ store.journey.summary.downloads }}</strong></span>
              <span>{{ t('visitors.journeyInstalled') }} <strong>{{ store.journey.summary.install_success }}</strong></span>
              <span>{{ t('visitors.journeyConvs') }} <strong>{{ store.journey.summary.conversions }}</strong></span>
            </div>
            <el-alert
              v-if="store.journey.truncated"
              type="info"
              :closable="false"
              show-icon
              style="margin-bottom: 10px"
              :title="t('visitors.journeyTruncated')"
            />
            <div v-if="store.journey.events.length > 0" class="journey-timeline">
              <div v-for="(ev, idx) in store.journey.events" :key="idx" class="jt-item" :class="ev.stage">
                <span class="jt-dot" />
                <div class="jt-body">
                  <div class="jt-head">
                    <strong>{{ ev.title }}</strong>
                    <span class="jt-time mono">{{ formatDate(ev.created_at) }}</span>
                  </div>
                  <div v-if="ev.detail" class="jt-detail">{{ ev.detail }}</div>
                  <div class="jt-meta mono">
                    <span v-if="ev.click_id">cid={{ ev.click_id }}</span>
                    <span v-if="ev.device_model">{{ ev.device_model }}</span>
                  </div>
                </div>
              </div>
            </div>
            <div v-else class="muted" style="font-size: 12px">{{ t('visitors.journeyEmpty') }}</div>
          </template>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  Search, Refresh, View, Delete, Download, User as UserIcon,
  Umbrella, CircleCheck, Promotion, CircleClose, Link as LinkIcon,
} from '@element-plus/icons-vue'
import { useVisitorsStore } from '@/admin/stores/visitors'
import { flagEmoji } from '@/admin/composables/useCountries'
import PageHero from '@/admin/components/PageHero.vue'
import StatCard from '@/admin/components/StatCard.vue'
import CopyButton from '@/admin/components/CopyButton.vue'
import TechIcon from '@/admin/components/TechIcon.vue'
import type { VisitorOutcome, VisitorRow } from '@/types'
import { useViewport } from '@/admin/composables/useViewport'

const { t, te } = useI18n()
const route = useRoute()
const { isMobile } = useViewport()
const store = useVisitorsStore()

const pageUniqueIps = computed(() => new Set(store.list.map((r) => r.ip).filter(Boolean)).size)
const pageNormalCount = computed(() => store.list.filter((r) => !r.outcomeKind || r.outcomeKind === 'normal').length)
const pageCloakCount = computed(() => store.list.filter((r) => r.outcomeKind && r.outcomeKind !== 'normal').length)
const hasFilters = computed(() => Boolean(
  store.keyword || store.shortCode || store.country || store.brand ||
  store.priceTier || store.ipType || store.asn || store.converted ||
  store.range !== 'all' || store.outcome !== 'all',
))

onMounted(() => {
  const q = route.query
  if (Object.keys(q).length > 0) {
    store.resetFilters()
    if (typeof q.short_code === 'string') store.shortCode = q.short_code
    if (typeof q.country === 'string') store.country = q.country
    if (typeof q.brand === 'string') store.brand = q.brand
    if (typeof q.price_tier === 'string') store.priceTier = q.price_tier
    if (typeof q.ip_type === 'string') store.ipType = q.ip_type
    if (typeof q.asn === 'string') store.asn = q.asn
    if (q.converted === 'yes' || q.converted === 'no') store.converted = q.converted
    if (q.outcome === 'all' || q.outcome === 'normal' || q.outcome === 'cloak') store.outcome = q.outcome
    if (q.range === 'all' || q.range === '24h' || q.range === '7d' || q.range === '30d' || q.range === '90d') {
      store.range = q.range
    }
  }
  store.load(1)
})

let timer: ReturnType<typeof setTimeout> | undefined
onUnmounted(() => { if (timer) clearTimeout(timer) })
function onSearch() {
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => {
    store.load(1)
  }, 300)
}

function onFilterChange() {
  store.load(1)
}

function onResetFilters() {
  store.resetFilters()
  store.load(1)
}

function priceTierLabel(tier: string): string {
  const key = `devices.priceTiers.${tier}`
  return te(key) ? t(key) : tier
}

async function onExportCsv() {
  try {
    await store.exportCsv()
  } catch (e: any) {
    ElMessage.error(e?.message || t('visitors.exportFailed'))
  }
}

function ipTypeTag(raw: string): 'success' | 'warning' | 'danger' | 'info' {
  switch ((raw || '').toLowerCase()) {
    case 'residential': return 'success'
    case 'mobile': return 'success'
    case 'business':
    case 'education': return 'info'
    case 'hosting':
    case 'datacenter': return 'warning'
    case 'vpn':
    case 'proxy':
    case 'tor': return 'danger'
    default: return 'info'
  }
}

function ipTypeLabel(raw?: string): string {
  const key = (raw || '').trim().toLowerCase()
  if (!key) return '-'
  const i18nKey = `cloak.ipTypes.${key}`
  return te(i18nKey) ? t(i18nKey) : raw || '-'
}

function formatDeviceModel(row: VisitorRow): string {
  const brand = (row.deviceBrand || '').trim()
  const model = (row.deviceModel || '').trim()
  if (brand && model) {
    if (model.toLowerCase().startsWith(brand.toLowerCase() + ' ') || model.toLowerCase() === brand.toLowerCase()) {
      return model
    }
    return `${brand} ${model}`
  }
  return model || brand
}

function deviceLabel(device: string): string {
  if (!device) return '-'
  return t(`visitors.device_kind.${device}`, device)
}

function outcomeIcon(kind: VisitorOutcome) {
  switch (kind) {
    case 'cloak_safe': return Umbrella
    case 'cloak_offer': return CircleCheck
    case 'cloak_redirect': return Promotion
    case 'cloak_block': return CircleClose
    default: return LinkIcon
  }
}

function formatDate(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

// === detail drawer ===
const detailOpen = ref(false)
const current = ref<VisitorRow | null>(null)

function openDetail(row: VisitorRow) {
  current.value = row
  detailOpen.value = true
  store.loadJourney({
    ip: row.ip,
    clickId: row.latestClickId || undefined,
    shortCode: row.shortCode || undefined,
  })
}

function reloadJourney() {
  if (!current.value) return
  store.loadJourney({
    ip: current.value.ip,
    clickId: current.value.latestClickId || undefined,
    shortCode: current.value.shortCode || undefined,
  })
}
</script>

<style scoped lang="scss">
.tier-pill {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);
  &.ultra { color: #b45309; background: rgba(245, 158, 11, 0.14); border-color: rgba(245, 158, 11, 0.35); }
  &.flagship { color: #1d4ed8; background: rgba(37, 99, 235, 0.12); border-color: rgba(37, 99, 235, 0.3); }
  &.upper_mid { color: #047857; background: rgba(16, 185, 129, 0.12); border-color: rgba(16, 185, 129, 0.3); }
  &.mid { color: #4338ca; background: rgba(99, 102, 241, 0.12); border-color: rgba(99, 102, 241, 0.3); }
}
.journey-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding-bottom: 10px;
  margin-bottom: 10px;
  border-bottom: 1px solid var(--el-border-color-lighter);
  font-size: 12px;
  color: var(--nc-text-secondary);
  strong { color: var(--nc-text); margin-left: 3px; }
}
.journey-timeline {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.jt-item {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  .jt-dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    margin-top: 5px;
    flex-shrink: 0;
    background: #3b82f6;
  }
  &.cloak .jt-dot { background: #f43f5e; }
  &.install .jt-dot { background: #8b5cf6; }
  &.conversion .jt-dot { background: #10b981; }
  .jt-body { flex: 1; min-width: 0; }
  .jt-head { display: flex; justify-content: space-between; gap: 8px; font-size: 12.5px; }
  .jt-time { font-size: 11px; color: var(--nc-text-muted); flex-shrink: 0; }
  .jt-detail { font-size: 11.5px; color: var(--nc-text-secondary); margin-top: 2px; word-break: break-all; }
  .jt-meta { display: flex; gap: 8px; flex-wrap: wrap; font-size: 11px; color: var(--nc-text-muted); margin-top: 2px; }
}
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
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

.filter-bar {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
}

// === Visitor cell ===
.visitor-cell {
  .ip-line {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    column-gap: 8px;
    row-gap: 4px;
    font-size: 13px;

    .flag { font-size: 16px; flex-shrink: 0; }

    .ip {
      font-family: 'SF Mono', Monaco, monospace;
      font-size: 12.5px;
      font-weight: 600;
      color: var(--nc-text);
      word-break: break-all;
    }

    .ip-type-tag {
      flex-shrink: 0;
    }
  }

  .geo-line {
    margin-top: 3px;
    font-size: 11px;
    color: var(--nc-text-secondary);

    .isp { margin-left: 4px; }
  }
}

// === Device cell ===
.device-cell {
  .d-line {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    color: var(--nc-text);
    font-weight: 500;

    .d-icon { color: var(--nc-text-secondary); }

    .os {
      font-weight: 400;
      color: var(--nc-text-secondary);
    }
  }

  .d-meta {
    margin-top: 3px;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    font-size: 11.5px;
    color: var(--nc-text-secondary);

    .device-model {
      color: var(--nc-text);
      font-weight: 500;
    }
  }
}

// === Link cell ===
.link-cell {
  .code-line {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;

    .code {
      font-family: 'SF Mono', Monaco, monospace;
      font-weight: 600;
      color: var(--nc-primary);
    }

    .rule-name {
      font-size: 11px;
      color: var(--nc-text-secondary);
    }
  }

  .target {
    margin-top: 3px;
    font-size: 11px;
    color: var(--nc-text-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 380px;

    .target-url {
      color: var(--nc-text);
    }

    &.blocked {
      color: var(--nc-danger-dark);
      font-weight: 600;
    }
  }
}

.outcome {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 6px;
  border-radius: var(--nc-radius-sm);
  font-size: 10px;
  font-weight: 600;

  &.normal { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
  &.cloak_safe { background: var(--nc-violet-soft); color: var(--nc-violet-text); }
  &.cloak_offer { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
  &.cloak_redirect { background: var(--nc-primary-soft-2); color: var(--nc-primary-text); }
  &.cloak_block { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
}

.visits {
  font-weight: 600;
  color: var(--nc-text);
}

.time-cell {
  font-size: 12px;
  color: var(--nc-text);

  .first-seen {
    margin-top: 2px;
    font-size: 11px;
    color: var(--nc-text-secondary);
  }
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

// === Detail drawer ===
.detail-pane {
  padding: 0 2px;
}

.dt-section-title {
  margin: 20px 0 10px;
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  color: var(--nc-text-muted);
  border-top: 1px solid var(--nc-border);
  padding-top: 16px;

  &:first-child {
    margin-top: 0;
    border-top: none;
    padding-top: 0;
  }
}

.dt-section {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.dt-row {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  padding: 8px 0;
  border-bottom: 1px solid var(--nc-border);

  &:last-child {
    border-bottom: none;
  }

  &.vstack {
    flex-direction: column;
    align-items: flex-start;
    gap: 5px;
  }

  .dt-label {
    width: 110px;
    flex-shrink: 0;
    font-size: 12px;
    font-weight: 500;
    color: var(--nc-text-muted);
  }

  .dt-value {
    color: var(--nc-text-strong);
    flex: 1;
    min-width: 0;
    word-break: break-all;
  }

  .dt-mono {
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    font-size: 12px;
    color: var(--nc-text-strong);
    background: var(--nc-bg-subtle);
    border: 1px solid var(--nc-border);
    padding: 2px 7px;
    border-radius: var(--nc-radius-sm);

    &.code-primary {
      color: var(--nc-primary);
      font-weight: 600;
    }
  }

  .dt-pre {
    width: 100%;
    margin: 0;
    padding: 8px 10px;
    background: var(--nc-bg);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: var(--nc-radius-md);
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    font-size: 11px;
    line-height: 1.6;
    color: var(--nc-text);
    white-space: pre-wrap;
    word-break: break-all;
    max-height: 160px;
    overflow-y: auto;
  }

  .visits-big {
    font-size: 18px;
    font-weight: 700;
    color: var(--nc-primary);
  }
}
</style>
