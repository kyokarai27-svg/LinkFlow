<template>
  <div class="page-container">
    <PageHero
      :title="t('analytics.title')"
      subtitle="按周期对比各短链转化效率、点击排行与单链深度地区趋势"
      :icon="TrendCharts"
      accent="cobalt"
    >
      <template #actions>
        <el-radio-group v-model="store.timeRange" size="small" @change="onRangeChange">
          <el-radio-button value="7d">{{ t('analytics.last7Days') }}</el-radio-button>
          <el-radio-button value="30d">{{ t('analytics.last30Days') }}</el-radio-button>
          <el-radio-button value="90d">{{ t('analytics.last90Days') }}</el-radio-button>
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
        </el-radio-group>
        <el-button size="small" :icon="Refresh" :loading="store.loading" @click="store.loadRankings()">
          {{ t('common.refresh') }}
        </el-button>
      </template>
    </PageHero>

    <div v-if="store.error" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ store.error }}</span>
      <el-button size="small" type="danger" plain @click="store.loadRankings()">
        {{ t('common.retry') }}
      </el-button>
    </div>

    <!-- Conversion Comparison Chart -->
    <ChartCard :title="t('analytics.conversionComparison')" :height="300" :loading="store.loading" class="mb-16">
      <v-chart :option="conversionChartOption" autoresize style="height: 100%" />
    </ChartCard>

    <!-- Click Ranking Table -->
    <div class="card">
      <h3 class="card-title">{{ t('analytics.clickRanking') }}</h3>
      <el-table
        :data="store.topLinks"
        v-loading="store.loading"
        stripe
        style="width: 100%"
        highlight-current-row
        @current-change="onRowClick"
      >
        <el-table-column :label="t('analytics.rank')" width="70" align="center">
          <template #default="{ $index }">
            <span class="rank-badge" :class="{ top: $index < 3 }">{{ $index + 1 }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('analytics.link')" min-width="280">
          <template #default="{ row }">
            <div class="link-cell">
              <code class="link-code">{{ row.shortCode }}</code>
              <span class="link-title">{{ row.title }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('analytics.clicks')" prop="clicks" width="120" align="right" sortable>
          <template #default="{ row }">
            <span class="metric-value tabular-nums">{{ row.clicks.toLocaleString() }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('analytics.visitors')" prop="uniqueVisitors" width="120" align="right" sortable>
          <template #default="{ row }">
            <span class="metric-sub tabular-nums">{{ row.uniqueVisitors.toLocaleString() }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('analytics.conversion')" prop="conversionRate" width="120" align="right" sortable>
          <template #default="{ row }">
            <span class="conversion-value tabular-nums" :class="getConversionClass(row.conversionRate)">
              {{ row.conversionRate.toFixed(1) }}%
            </span>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- Link Detail Panel -->
    <transition name="slide-up">
      <div v-if="store.selectedLinkInfo" class="card detail-panel mt-20" v-loading="store.detailLoading">
        <div class="detail-header">
          <div>
            <h3>{{ t('analytics.linkDetail') }}</h3>
            <span class="detail-code">
              <code>{{ store.selectedLinkInfo.shortCode }}</code> - {{ store.selectedLinkInfo.originalUrl }}
            </span>
          </div>
          <el-button size="small" text :icon="Close" @click="store.selectLink(null)" />
        </div>
        <ChartCard :title="t('analytics.clickTrend')" :height="250">
          <v-chart :option="detailTrendOption" autoresize style="height: 100%" />
        </ChartCard>

        <h3 class="card-title mt-20">{{ t('analytics.linkGeoDistribution') }}</h3>
        <el-table
          v-if="store.selectedLinkGeo.length"
          :data="store.selectedLinkGeo"
          stripe
          style="width: 100%"
        >
          <el-table-column :label="t('analytics.rank')" width="70" align="center">
            <template #default="{ $index }">
              <span class="rank-badge" :class="{ top: $index < 3 }">{{ $index + 1 }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('dashboard.country')" min-width="180" prop="country" />
          <el-table-column :label="t('analytics.clicks')" width="120" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ (row.clicks || 0).toLocaleString() }}</span>
            </template>
          </el-table-column>
          <el-table-column label="%" width="250">
            <template #default="{ row }">
              <div class="progress-cell">
                <el-progress :percentage="row.percentage || 0" :show-text="false" :stroke-width="8" color="#3b82f6" />
                <span class="progress-text tabular-nums">{{ row.percentage || 0 }}%</span>
              </div>
            </template>
          </el-table-column>
        </el-table>
        <div v-else-if="!store.detailLoading" class="geo-empty">{{ t('analytics.geoEmpty') }}</div>
      </div>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Close, Refresh, TrendCharts } from '@element-plus/icons-vue'
import PageHero from '@/admin/components/PageHero.vue'
import ChartCard from '@/admin/components/ChartCard.vue'
import { useAnalyticsStore } from '@/admin/stores/analytics'
import { CHART_COLORS, getBaseGrid, getBaseTooltip, getBaseAxis } from '@/admin/composables/useChartTheme'
import type { LinkRanking } from '@/types'

const { t } = useI18n()
const store = useAnalyticsStore()

onMounted(() => store.loadRankings())

function onRangeChange(val: any) {
  store.setTimeRange(val)
}

function onRowClick(row: LinkRanking | null) {
  store.selectLink(row?.linkId || null)
}

function getConversionClass(rate: number) {
  if (rate >= 5) return 'high'
  if (rate >= 3) return 'mid'
  return 'low'
}

const conversionChartOption = computed(() => {
  const top10 = store.topLinks.slice(0, 10).reverse()
  return {
    tooltip: { ...getBaseTooltip(), trigger: 'axis', formatter: '{b}: {c}%' },
    grid: { ...getBaseGrid(), left: '12%' },
    xAxis: {
      type: 'value',
      ...getBaseAxis(),
      axisLabel: { ...getBaseAxis().axisLabel, formatter: '{value}%' },
    },
    yAxis: {
      type: 'category',
      data: top10.map(l => l.shortCode),
      ...getBaseAxis(),
      axisLabel: {
        ...getBaseAxis().axisLabel,
        fontFamily: "'SF Mono', Monaco, monospace",
      },
    },
    series: [{
      type: 'bar',
      data: top10.map(l => ({
        value: l.conversionRate,
        itemStyle: {
          color: l.conversionRate >= 5 ? CHART_COLORS.success
            : l.conversionRate >= 3 ? CHART_COLORS.warning
            : CHART_COLORS.danger,
          borderRadius: [0, 4, 4, 0],
        },
      })),
      barWidth: 18,
      label: {
        show: true,
        position: 'right',
        formatter: '{c}%',
        fontSize: 12,
        color: CHART_COLORS.textSecondary,
      },
    }],
  }
})

const detailTrendOption = computed(() => {
  const data = store.selectedLinkTrend
  return {
    tooltip: { ...getBaseTooltip(), trigger: 'axis' },
    grid: getBaseGrid(),
    xAxis: {
      type: 'category',
      data: data.map(d => d.date.slice(5)),
      boundaryGap: false,
      ...getBaseAxis(),
    },
    yAxis: { type: 'value', ...getBaseAxis() },
    series: [
      {
        name: t('analytics.clicks'),
        type: 'line',
        smooth: true,
        symbol: 'circle',
        symbolSize: 5,
        lineStyle: { width: 2.5, color: CHART_COLORS.primary },
        itemStyle: { color: CHART_COLORS.primary },
        areaStyle: {
          color: {
            type: 'linear',
            x: 0, y: 0, x2: 0, y2: 1,
            colorStops: [
              { offset: 0, color: 'rgba(59, 130, 246, 0.16)' },
              { offset: 1, color: 'rgba(59, 130, 246, 0.01)' },
            ],
          },
        },
        data: data.map(d => d.clicks),
      },
      {
        name: t('analytics.visitors'),
        type: 'line',
        smooth: true,
        symbol: 'circle',
        symbolSize: 5,
        lineStyle: { width: 2, color: CHART_COLORS.teal, type: 'dashed' },
        itemStyle: { color: CHART_COLORS.teal },
        data: data.map(d => d.uniqueVisitors),
      },
    ],
  }
})
</script>

<style scoped lang="scss">
.header-controls {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.card-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--nc-text-strong);
  margin-bottom: 16px;
}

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

.link-cell {
  display: flex;
  align-items: center;
  gap: 10px;
}

.link-code {
  font-family: 'SF Mono', Monaco, monospace;
  font-size: 13px;
  font-weight: 600;
  color: var(--nc-primary);
  background: var(--nc-primary-soft);
  padding: 2px 8px;
  border-radius: var(--nc-radius-sm);
}

.link-title {
  color: var(--nc-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.metric-value { font-weight: 600; color: var(--nc-text-strong); }
.metric-sub { color: var(--nc-text-secondary); }
.conversion-value {
  font-weight: 600;
  &.high { color: var(--nc-success); }
  &.mid { color: var(--nc-warning); }
  &.low { color: var(--nc-danger); }
}

.detail-panel {
  .detail-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    margin-bottom: 16px;
    h3 { font-size: 16px; font-weight: 600; color: var(--nc-text-strong); margin-bottom: 4px; }
    .detail-code { font-size: 13px; color: var(--nc-text-secondary); word-break: break-all; }
  }
}

.progress-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  .el-progress { flex: 1; }
  .progress-text { width: 46px; text-align: right; font-size: 12px; color: var(--nc-text-secondary); }
}

.geo-empty {
  text-align: center;
  padding: 24px;
  color: var(--nc-text-muted);
  font-size: 13px;
}
</style>
