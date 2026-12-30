<template>
  <div class="page-container">
    <PageHero
      :title="t('dashboard.title')"
      subtitle="全站核心流量指标、访客趋势、终端分布与海外地区排行一览"
      :icon="DataAnalysis"
      accent="cobalt"
    >
      <template #actions>
        <el-button :icon="Monitor" @click="$router.push('/overview')">
          {{ t('nav.overviewScreen') }}
        </el-button>
        <el-button type="primary" :icon="Refresh" :loading="store.loading" @click="store.loadDashboard()">
          {{ t('common.refresh') }}
        </el-button>
      </template>
    </PageHero>

    <div v-if="store.error" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ store.error }}</span>
      <el-button size="small" type="danger" plain @click="store.loadDashboard()">
        {{ t('common.retry') }}
      </el-button>
    </div>

    <!-- Stats Row（无缝一体化指标带） -->
    <div class="metric-strip cols-5">
      <StatCard
        :icon="Mouse"
        :label="t('dashboard.totalClicks')"
        :value="store.stats.totalClicks"
        :trend="store.stats.clicksTrend"
        :loading="store.loading && !store.loaded"
        icon-bg="rgba(59, 130, 246, 0.12)"
        icon-color="#3b82f6"
      />
      <StatCard
        :icon="UserFilled"
        :label="t('dashboard.uniqueVisitors')"
        :value="store.stats.uniqueVisitors"
        :trend="store.stats.visitorsTrend"
        :loading="store.loading && !store.loaded"
        icon-bg="rgba(20, 184, 166, 0.12)"
        icon-color="#14b8a6"
      />
      <StatCard
        :icon="Link"
        :label="t('dashboard.activeLinks')"
        :value="store.stats.activeLinks"
        :trend="store.stats.linksTrend"
        :loading="store.loading && !store.loaded"
        icon-bg="rgba(139, 92, 246, 0.12)"
        icon-color="#8b5cf6"
      />
      <StatCard
        :icon="TrendCharts"
        :label="t('dashboard.conversionRate')"
        :value="store.stats.conversionRate"
        :trend="store.stats.conversionTrend"
        :loading="store.loading && !store.loaded"
        suffix="%"
        icon-bg="rgba(249, 115, 22, 0.12)"
        icon-color="#f97316"
      />
      <StatCard
        :icon="DataLine"
        :label="t('dashboard.todayEvents')"
        :value="store.stats.todayConversions"
        :loading="store.loading && !store.loaded"
        icon-bg="rgba(99, 102, 241, 0.12)"
        icon-color="#6366f1"
      />
    </div>

    <!-- Traffic Trend -->
    <ChartCard :title="t('dashboard.trafficTrend')" :height="320" :loading="store.loading && !store.loaded" class="mt-20">
      <template #header-extra>
        <el-radio-group v-model="store.timeRange" size="small" @change="onRangeChange">
          <el-radio-button value="7d">{{ t('dashboard.last7Days') }}</el-radio-button>
          <el-radio-button value="30d">{{ t('dashboard.last30Days') }}</el-radio-button>
          <el-radio-button value="90d">{{ t('analytics.last90Days') }}</el-radio-button>
        </el-radio-group>
      </template>
      <v-chart :option="trendChartOption" autoresize style="height: 100%" />
    </ChartCard>

    <!-- Device + Source Row -->
    <div class="grid-2 mt-20">
      <ChartCard :title="t('dashboard.deviceDistribution')" :height="280" :loading="store.loading && !store.loaded">
        <v-chart :option="deviceChartOption" autoresize style="height: 100%" />
      </ChartCard>
      <ChartCard :title="t('dashboard.trafficSources')" :height="280" :loading="store.loading && !store.loaded">
        <v-chart :option="sourceChartOption" autoresize style="height: 100%" />
      </ChartCard>
    </div>

    <!-- Device Brands & Models Breakdown -->
    <div class="grid-2 mt-20">
      <div class="card">
        <div class="card-head-row">
          <h3 class="card-title" style="margin-bottom: 0">设备品牌 Top 10</h3>
          <el-button link type="primary" size="small" @click="$router.push('/devices')">设备指纹库 →</el-button>
        </div>
        <el-table v-if="store.topBrands.length > 0" :data="store.topBrands" size="small" stripe style="width: 100%; margin-top: 12px">
          <el-table-column :label="t('dashboard.rank')" width="56" align="center">
            <template #default="{ $index }">
              <span class="rank-badge" :class="{ top: $index < 3 }">{{ $index + 1 }}</span>
            </template>
          </el-table-column>
          <el-table-column label="厂商" prop="name" min-width="110" />
          <el-table-column label="命中" prop="count" width="90" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ row.count.toLocaleString() }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('dashboard.percentage')" width="150">
            <template #default="{ row }">
              <div class="progress-cell">
                <el-progress :percentage="row.percentage" :show-text="false" :stroke-width="7" color="#2563eb" />
                <span class="progress-text tabular-nums">{{ row.percentage }}%</span>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <div v-else-if="store.loaded && !store.loading && !store.error" class="empty-inline-sm">暂无已识别设备品牌数据，可前往设备指纹库一键离线识别</div>
      </div>

      <div class="card">
        <div class="card-head-row">
          <h3 class="card-title" style="margin-bottom: 0">热门机型 Top 10</h3>
          <el-button link type="primary" size="small" @click="$router.push('/visitors')">查看访客 →</el-button>
        </div>
        <el-table v-if="store.topModels.length > 0" :data="store.topModels" size="small" stripe style="width: 100%; margin-top: 12px">
          <el-table-column :label="t('dashboard.rank')" width="56" align="center">
            <template #default="{ $index }">
              <span class="rank-badge" :class="{ top: $index < 3 }">{{ $index + 1 }}</span>
            </template>
          </el-table-column>
          <el-table-column label="机型" prop="name" min-width="130" show-overflow-tooltip />
          <el-table-column label="命中" prop="count" width="90" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ row.count.toLocaleString() }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('dashboard.percentage')" width="150">
            <template #default="{ row }">
              <div class="progress-cell">
                <el-progress :percentage="row.percentage" :show-text="false" :stroke-width="7" color="#10b981" />
                <span class="progress-text tabular-nums">{{ row.percentage }}%</span>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <div v-else-if="store.loaded && !store.loading && !store.error" class="empty-inline-sm">暂无已识别热门机型数据</div>
      </div>
    </div>

    <!-- End-to-End Funnel & Price Tier Value Comparison -->
    <div v-if="store.valueFunnel && !store.error" class="grid-2 mt-20">
      <div class="card">
        <div class="card-head-row">
          <h3 class="card-title" style="margin-bottom: 0">{{ t('dashboard.valueFunnelTitle') }}</h3>
          <el-button link type="primary" size="small" @click="$router.push('/cloak')">
            {{ t('dashboard.interceptRateLink', { rate: Number(store.valueFunnel.funnel.intercept_rate || 0).toFixed(2) }) }}
          </el-button>
        </div>
        <div class="vf-steps">
          <div v-for="step in pipelineSteps" :key="step.key" class="vf-row">
            <span class="vf-lbl">{{ step.label }}</span>
            <div class="vf-track">
              <div class="vf-fill" :class="step.tone" :style="{ width: step.pct + '%' }" />
            </div>
            <strong class="vf-val tabular-nums">{{ step.value.toLocaleString() }}</strong>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-head-row">
          <h3 class="card-title" style="margin-bottom: 0">{{ t('dashboard.priceTierValueTitle') }}</h3>
          <el-button link type="primary" size="small" @click="$router.push('/visitors')">{{ t('dashboard.visitorJourneyLink') }}</el-button>
        </div>
        <el-table :data="store.valueFunnel.by_price_tier" size="small" stripe style="width: 100%; margin-top: 12px">
          <el-table-column :label="t('dashboard.priceTierCol')" min-width="96">
            <template #default="{ row }">
              <el-button link type="primary" size="small" @click="$router.push({ path: '/visitors', query: { price_tier: row.tier, range: store.timeRange } })">
                {{ t(`devices.priceTiers.${row.tier}`) }}
              </el-button>
            </template>
          </el-table-column>
          <el-table-column :label="t('dashboard.clicksCol')" prop="clicks" width="70" align="right">
            <template #default="{ row }"><span class="tabular-nums">{{ row.clicks.toLocaleString() }}</span></template>
          </el-table-column>
          <el-table-column :label="t('dashboard.interceptPctCol')" width="68" align="right">
            <template #default="{ row }"><span class="tabular-nums">{{ row.cloak_rate }}%</span></template>
          </el-table-column>
          <el-table-column :label="t('dashboard.downloadsCol')" prop="downloads" width="68" align="right">
            <template #default="{ row }"><span class="tabular-nums">{{ Number(row.downloads || 0).toLocaleString() }}</span></template>
          </el-table-column>
          <el-table-column :label="t('dashboard.installSuccessCol')" prop="install_success" width="68" align="right">
            <template #default="{ row }"><span class="tabular-nums">{{ Number(row.install_success || 0).toLocaleString() }}</span></template>
          </el-table-column>
          <el-table-column :label="t('dashboard.conversionsCol')" prop="conversions" width="66" align="right">
            <template #default="{ row }"><span class="tabular-nums">{{ row.conversions.toLocaleString() }}</span></template>
          </el-table-column>
          <el-table-column :label="t('dashboard.convRateCol')" width="70" align="right">
            <template #default="{ row }"><strong class="tabular-nums">{{ row.conv_rate }}%</strong></template>
          </el-table-column>
        </el-table>
      </div>
    </div>

    <!-- Geo Distribution -->
    <div class="card mt-20">
      <h3 class="card-title">{{ t('dashboard.geoDistribution') }}</h3>
      <el-table :data="store.geoDistribution" v-loading="store.loading && !store.loaded" stripe style="width: 100%">
        <el-table-column :label="t('dashboard.rank')" width="70" align="center">
          <template #default="{ $index }">
            <span class="rank-badge" :class="{ top: $index < 3 }">{{ $index + 1 }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('dashboard.country')" min-width="180">
          <template #default="{ row }">
            <span>{{ row.flag }} {{ row.country }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('dashboard.clicks')" prop="clicks" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ row.clicks.toLocaleString() }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('dashboard.percentage')" width="250">
          <template #default="{ row }">
            <div class="progress-cell">
              <el-progress :percentage="row.percentage" :show-text="false" :stroke-width="8" color="#3b82f6" />
              <span class="progress-text tabular-nums">{{ row.percentage }}%</span>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Mouse, UserFilled, Link, TrendCharts, DataLine, Refresh, DataAnalysis, Monitor } from '@element-plus/icons-vue'
import PageHero from '@/admin/components/PageHero.vue'
import StatCard from '@/admin/components/StatCard.vue'
import ChartCard from '@/admin/components/ChartCard.vue'
import { useDashboardStore } from '@/admin/stores/dashboard'
import { CHART_COLORS, getBaseGrid, getBaseTooltip, getBaseAxis } from '@/admin/composables/useChartTheme'
import { useViewport } from '@/admin/composables/useViewport'

const { t } = useI18n()
const store = useDashboardStore()
const { isNarrow } = useViewport()

onMounted(() => { store.loadDashboard() })

function onRangeChange(val: any) {
  store.setTimeRange(val)
}

const pipelineSteps = computed(() => {
  const f = store.valueFunnel?.funnel
  if (!f) return []
  const maxVal = Math.max(1, f.total_clicks, f.landing_views, f.downloads, f.conversions)
  const pct = (v: number) => (v <= 0 ? 0 : Math.max(4, Math.min(100, Math.round((v / maxVal) * 100))))
  return [
    { key: 'clicks', label: t('dashboard.stepClicks'), value: f.total_clicks, pct: pct(f.total_clicks), tone: 'blue' },
    { key: 'passed', label: t('dashboard.stepPassed'), value: f.passed_clicks, pct: pct(f.passed_clicks), tone: 'indigo' },
    { key: 'landing', label: t('dashboard.stepLanding'), value: f.landing_views, pct: pct(f.landing_views), tone: 'cyan' },
    { key: 'downloads', label: t('dashboard.stepDownloads'), value: f.downloads, pct: pct(f.downloads), tone: 'violet' },
    { key: 'installed', label: t('dashboard.stepInstalled'), value: f.install_success, pct: pct(f.install_success), tone: 'emerald' },
    { key: 'convs', label: t('dashboard.stepConvs'), value: f.conversions, pct: pct(f.conversions), tone: 'amber' },
  ]
})

const donutLegend = computed(() =>
  isNarrow.value
    ? { bottom: 0, textStyle: { color: CHART_COLORS.textSecondary, fontSize: 12 } }
    : {
        orient: 'vertical' as const,
        right: '8%',
        top: 'middle',
        itemGap: 12,
        textStyle: { color: CHART_COLORS.textSecondary, fontSize: 12 },
      },
)

const donutCenter = computed(() => (isNarrow.value ? ['50%', '45%'] : ['36%', '50%']))

const trendChartOption = computed(() => ({
  tooltip: {
    ...getBaseTooltip(),
    trigger: 'axis',
  },
  legend: {
    data: [t('dashboard.totalClicks'), t('dashboard.uniqueVisitors')],
    right: 0,
    top: 0,
    textStyle: { color: CHART_COLORS.textSecondary, fontSize: 12 },
  },
  grid: { ...getBaseGrid(), top: '14%' },
  xAxis: {
    type: 'category',
    data: store.trafficTrend.map(d => d.date.slice(5)),
    boundaryGap: false,
    ...getBaseAxis(),
  },
  yAxis: {
    type: 'value',
    ...getBaseAxis(),
  },
  series: [
    {
      name: t('dashboard.totalClicks'),
      type: 'line',
      smooth: true,
      symbol: 'circle',
      symbolSize: 6,
      lineStyle: { width: 2.5, color: CHART_COLORS.primary },
      itemStyle: { color: CHART_COLORS.primary },
      areaStyle: {
        color: {
          type: 'linear',
          x: 0, y: 0, x2: 0, y2: 1,
          colorStops: [
            { offset: 0, color: 'rgba(59, 130, 246, 0.18)' },
            { offset: 1, color: 'rgba(59, 130, 246, 0.01)' },
          ],
        },
      },
      data: store.trafficTrend.map(d => d.clicks),
    },
    {
      name: t('dashboard.uniqueVisitors'),
      type: 'line',
      smooth: true,
      symbol: 'circle',
      symbolSize: 6,
      lineStyle: { width: 2, color: CHART_COLORS.teal, type: 'dashed' },
      itemStyle: { color: CHART_COLORS.teal },
      data: store.trafficTrend.map(d => d.uniqueVisitors),
    },
  ],
}))

const deviceChartOption = computed(() => {
  const deviceLabels: Record<string, string> = {
    desktop: t('dashboard.desktop'),
    mobile: t('dashboard.mobile'),
    tablet: t('dashboard.tablet'),
  }
  const colors = [CHART_COLORS.primary, CHART_COLORS.success, CHART_COLORS.warning]
  return {
    tooltip: { ...getBaseTooltip(), trigger: 'item', formatter: '{b}: {c} ({d}%)' },
    legend: donutLegend.value,
    series: [{
      type: 'pie',
      radius: ['50%', '72%'],
      center: donutCenter.value,
      avoidLabelOverlap: true,
      label: { show: false },
      emphasis: { label: { show: true, fontSize: 14, fontWeight: 600, color: CHART_COLORS.text } },
      data: store.deviceDistribution.map((d, i) => ({
        name: deviceLabels[d.device] || d.device,
        value: d.count,
        itemStyle: { color: colors[i % colors.length] },
      })),
    }],
  }
})

const sourceChartOption = computed(() => {
  const sourceLabels: Record<string, string> = {
    direct: t('dashboard.direct'),
    referral: t('dashboard.referral'),
    social: t('dashboard.social'),
    search: t('dashboard.search'),
  }
  const colors = [CHART_COLORS.primary, CHART_COLORS.purple, CHART_COLORS.pink, CHART_COLORS.teal]
  return {
    tooltip: { ...getBaseTooltip(), trigger: 'item', formatter: '{b}: {c} ({d}%)' },
    legend: donutLegend.value,
    series: [{
      type: 'pie',
      radius: ['50%', '72%'],
      center: donutCenter.value,
      roseType: 'radius',
      label: { show: false },
      emphasis: { label: { show: true, fontSize: 14, fontWeight: 600, color: CHART_COLORS.text } },
      data: store.sourceDistribution.map((d, i) => ({
        name: sourceLabels[d.source] || d.source,
        value: d.count,
        itemStyle: { color: colors[i % colors.length] },
      })),
    }],
  }
})
</script>

<style scoped lang="scss">
.stats-grid {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: var(--nc-space-4);
}

@media (max-width: 1280px) {
  .stats-grid {
    grid-template-columns: repeat(3, 1fr);
  }
}

@media (max-width: 900px) {
  .stats-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 640px) {
  .stats-grid {
    grid-template-columns: 1fr;
  }
}

.card-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--nc-text-strong);
  margin-bottom: 16px;
}

.card-head-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.empty-inline-sm {
  margin-top: 14px;
  padding: 24px 12px;
  text-align: center;
  font-size: 12.5px;
  color: var(--nc-text-muted);
  border: 1px dashed var(--nc-border);
  border-radius: 8px;
}

.vf-steps {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-top: 14px;
}
.vf-row {
  display: grid;
  grid-template-columns: 84px 1fr 72px;
  align-items: center;
  gap: 10px;
  font-size: 12.5px;
}
.vf-lbl { color: var(--nc-text-secondary); }
.vf-track {
  height: 8px;
  border-radius: 999px;
  background: var(--nc-bg);
  overflow: hidden;
}
.vf-fill {
  height: 100%;
  border-radius: 999px;
  &.blue { background: #3b82f6; }
  &.indigo { background: #6366f1; }
  &.cyan { background: #06b6d4; }
  &.violet { background: #8b5cf6; }
  &.emerald { background: #10b981; }
  &.amber { background: #f59e0b; }
}
.vf-val { text-align: right; color: var(--nc-text); }

.rank-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: var(--nc-radius-md);
  font-size: 12px;
  font-weight: 600;
  background: var(--nc-bg-subtle);
  color: var(--nc-text-secondary);

  &.top {
    background: linear-gradient(135deg, var(--nc-primary), var(--nc-primary-dark));
    color: var(--nc-text-on-accent);
  }
}

.progress-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  .el-progress { flex: 1; }
  .progress-text {
    width: 46px;
    text-align: right;
    font-size: 12px;
    color: var(--nc-text-secondary);
  }
}
</style>
