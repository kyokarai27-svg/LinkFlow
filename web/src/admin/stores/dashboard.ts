import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'
import type { TrafficTrend, GeoDistribution, DeviceDistribution, SourceDistribution, DashboardStats } from '@/types'

const defaultStats: DashboardStats = {
  totalClicks: 0, uniqueVisitors: 0, activeLinks: 0, conversionRate: 0,
  todayConversions: 0,
  clicksTrend: 0, visitorsTrend: 0, linksTrend: 0, conversionTrend: 0,
}

function mapStats(d: any): DashboardStats {
  if (!d) return { ...defaultStats }
  return {
    totalClicks: d.total_clicks ?? 0,
    uniqueVisitors: d.unique_visitors ?? 0,
    activeLinks: d.active_links ?? 0,
    conversionRate: d.conversion_rate ?? 0,
    todayConversions: d.today_conversions ?? 0,
    clicksTrend: d.clicks_trend ?? 0,
    visitorsTrend: d.visitors_trend ?? 0,
    linksTrend: d.links_trend ?? 0,
    conversionTrend: d.conversion_trend ?? 0,
  }
}

function mapTrend(arr: any[]): TrafficTrend[] {
  return (arr || []).map(d => ({
    date: d.date,
    clicks: d.clicks ?? 0,
    uniqueVisitors: d.unique_visitors ?? d.visitors ?? 0,
  }))
}

export const useDashboardStore = defineStore('dashboard', () => {
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  const timeRange = ref<'7d' | '30d' | '90d'>('7d')

  const stats = ref<DashboardStats>({ ...defaultStats })
  const trafficTrend = ref<TrafficTrend[]>([])
  const geoDistribution = ref<GeoDistribution[]>([])
  const deviceDistribution = ref<DeviceDistribution[]>([])
  const sourceDistribution = ref<SourceDistribution[]>([])
  const topBrands = ref<{ name: string; count: number; percentage: number }[]>([])
  const topModels = ref<{ name: string; count: number; percentage: number }[]>([])
  const valueFunnel = ref<{
    range: string
    funnel: {
      total_clicks: number
      cloaked_clicks: number
      passed_clicks: number
      intercept_rate: number
      landing_views: number
      downloads: number
      install_success: number
      conversions: number
    }
    by_price_tier: Array<{
      tier: string
      clicks: number
      cloaked: number
      cloak_rate: number
      downloads: number
      install_success: number
      conversions: number
      conv_rate: number
    }>
  } | null>(null)

  let dashSeq = 0
  let trendSeq = 0

  async function loadDashboard() {
    const seq = ++dashSeq
    loading.value = true
    error.value = ''
    try {
      const results = await Promise.allSettled([
        http.get('/admin/dashboard/stats'),
        http.get('/admin/dashboard/trend', { params: { range: timeRange.value } }),
        http.get('/admin/dashboard/geo'),
        http.get('/admin/dashboard/device'),
        http.get('/admin/dashboard/source'),
        http.get('/admin/dashboard/device-breakdown'),
        http.get('/admin/dashboard/value-funnel', { params: { range: timeRange.value } }),
      ])
      if (seq !== dashSeq) return

      const failedMsgs: string[] = []
      const [statsRes, trendRes, geoRes, devRes, srcRes, bdRes, vfRes] = results

      if (statsRes.status === 'fulfilled') stats.value = mapStats((statsRes.value as any)?.data)
      else failedMsgs.push(statsRes.reason?.message || 'stats')

      if (trendRes.status === 'fulfilled') trafficTrend.value = mapTrend((trendRes.value as any)?.data)
      else failedMsgs.push(trendRes.reason?.message || 'trend')

      if (geoRes.status === 'fulfilled') geoDistribution.value = (geoRes.value as any)?.data || []
      else failedMsgs.push(geoRes.reason?.message || 'geo')

      if (devRes.status === 'fulfilled') deviceDistribution.value = (devRes.value as any)?.data || []
      else failedMsgs.push(devRes.reason?.message || 'device')

      if (srcRes.status === 'fulfilled') sourceDistribution.value = (srcRes.value as any)?.data || []
      else failedMsgs.push(srcRes.reason?.message || 'source')

      if (bdRes.status === 'fulfilled') {
        const bd = (bdRes.value as any)?.data || {}
        topBrands.value = bd.top_brands || []
        topModels.value = bd.top_models || []
      } else {
        failedMsgs.push(bdRes.reason?.message || 'device-breakdown')
      }

      if (vfRes.status === 'fulfilled') {
        valueFunnel.value = (vfRes.value as any)?.data || null
      } else {
        valueFunnel.value = null
        failedMsgs.push(vfRes.reason?.message || 'value-funnel')
      }

      if (failedMsgs.length > 0) {
        error.value = failedMsgs[0]
      }
      loaded.value = true
    } finally {
      if (seq === dashSeq) loading.value = false
    }
  }

  async function setTimeRange(range: '7d' | '30d' | '90d') {
    timeRange.value = range
    const seq = ++trendSeq
    try {
      const [trendRes, vfRes] = await Promise.allSettled([
        http.get('/admin/dashboard/trend', { params: { range } }),
        http.get('/admin/dashboard/value-funnel', { params: { range } }),
      ])
      if (seq !== trendSeq) return
      const errs: string[] = []
      if (trendRes.status === 'fulfilled') {
        trafficTrend.value = mapTrend((trendRes.value as any)?.data)
      } else {
        errs.push(trendRes.reason?.message || '加载趋势数据失败')
      }
      if (vfRes.status === 'fulfilled') {
        valueFunnel.value = (vfRes.value as any)?.data || null
      } else {
        // 切换时间窗拉取失败时清空旧周期 valueFunnel，防止新周期名配旧周期数据
        valueFunnel.value = null
        errs.push(vfRes.reason?.message || '加载价值漏斗失败')
      }
      error.value = errs[0] || ''
    } catch (e: any) {
      if (seq !== trendSeq) return
      valueFunnel.value = null
      error.value = e?.message || '加载趋势数据失败'
    }
  }

  return {
    loading, loaded, error, timeRange, stats,
    trafficTrend, geoDistribution, deviceDistribution, sourceDistribution,
    topBrands, topModels, valueFunnel,
    setTimeRange, loadDashboard,
  }
})
