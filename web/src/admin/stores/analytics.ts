import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import http from '@/admin/services/http'
import type { LinkRanking, TrafficTrend, GeoDistribution } from '@/types'

function mapRanking(d: any): LinkRanking {
  return {
    linkId: String(d.link_id ?? d.id),
    shortCode: d.short_code ?? '',
    originalUrl: d.original_url ?? '',
    title: d.title ?? '',
    clicks: d.clicks ?? d.total_clicks ?? 0,
    uniqueVisitors: d.unique_visitors ?? 0,
    conversionRate: d.conversion_rate ?? 0,
  }
}

function mapTrend(arr: any[]): TrafficTrend[] {
  return (arr || []).map(d => ({
    date: d.date ?? '',
    clicks: d.clicks ?? 0,
    uniqueVisitors: d.unique_visitors ?? d.visitors ?? 0,
  }))
}

export const useAnalyticsStore = defineStore('analytics', () => {
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  const detailLoading = ref(false)
  const timeRange = ref<'7d' | '30d' | '90d' | 'all'>('7d')
  const selectedLinkId = ref<string | null>(null)
  const rankings = ref<LinkRanking[]>([])
  const selectedLinkTrend = ref<TrafficTrend[]>([])
  const selectedLinkGeo = ref<GeoDistribution[]>([])

  let rankSeq = 0
  let detailSeq = 0

  const topLinks = computed(() => rankings.value.slice(0, 20))

  const selectedLinkInfo = computed(() => {
    if (!selectedLinkId.value) return null
    return rankings.value.find(r => String(r.linkId) === String(selectedLinkId.value)) || null
  })

  async function loadRankings() {
    const seq = ++rankSeq
    loading.value = true
    error.value = ''
    try {
      const res: any = await http.get('/admin/analytics/ranking', {
        params: { range: timeRange.value },
      })
      if (seq !== rankSeq) return
      rankings.value = (res.data || []).map(mapRanking)
      loaded.value = true
    } catch (e: any) {
      if (seq !== rankSeq) return
      error.value = e?.message || '加载流量排名失败'
    } finally {
      if (seq === rankSeq) loading.value = false
    }
  }

  async function loadSelectedDetail(linkId: string) {
    const seq = ++detailSeq
    detailLoading.value = true
    try {
      const rangeParam = timeRange.value === 'all' ? '90d' : timeRange.value
      const [trendRes, geoRes]: any = await Promise.all([
        http.get(`/admin/analytics/link/${linkId}`, { params: { range: rangeParam } }),
        http.get('/admin/dashboard/geo', { params: { link_id: linkId, range: timeRange.value } }),
      ])
      if (seq !== detailSeq) return
      selectedLinkTrend.value = mapTrend(trendRes.data)
      selectedLinkGeo.value = geoRes.data || []
    } catch {
      if (seq !== detailSeq) return
      selectedLinkTrend.value = []
      selectedLinkGeo.value = []
    } finally {
      if (seq === detailSeq) detailLoading.value = false
    }
  }

  function setTimeRange(range: '7d' | '30d' | '90d' | 'all') {
    timeRange.value = range
    loadRankings()
    if (selectedLinkId.value) {
      loadSelectedDetail(selectedLinkId.value)
    }
  }

  function selectLink(linkId: string | null) {
    selectedLinkId.value = linkId
    if (linkId) {
      loadSelectedDetail(linkId)
    } else {
      selectedLinkTrend.value = []
      selectedLinkGeo.value = []
    }
  }

  return {
    loading, loaded, error, detailLoading, timeRange, selectedLinkId,
    rankings, topLinks, selectedLinkTrend, selectedLinkGeo, selectedLinkInfo,
    setTimeRange, selectLink, loadRankings,
  }
})
