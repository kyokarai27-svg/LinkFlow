import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import type { DeviceFingerprint, DeviceCategory, DeviceStats } from '@/types'
import { ElMessage } from 'element-plus'

function mapRecord(d: any): DeviceFingerprint {
  return {
    id: String(d.id),
    fingerprint: d.fingerprint ?? '',
    userAgent: d.user_agent ?? '',
    category: (d.category as DeviceCategory) || 'unknown',
    os: d.os ?? '',
    osVersion: d.os_version ?? '',
    brand: d.brand ?? '',
    model: d.model ?? '',
    deviceName: d.device_name ?? '',
    releaseYear: Number(d.release_year ?? 0),
    launchPrice: d.launch_price ?? '',
    priceTier: d.price_tier ?? '',
    confidence: Number(d.confidence ?? 0),
    aiModel: d.ai_model ?? '',
    aiReasoning: d.ai_reasoning ?? '',
    hitCount: Number(d.hit_count ?? 0),
    manualOverride: !!d.manual_override,
    firstSeenAt: d.first_seen_at ?? '',
    lastSeenAt: d.last_seen_at ?? '',
    classifiedAt: d.classified_at ?? null,
    createdAt: d.created_at ?? '',
    updatedAt: d.updated_at ?? '',
  }
}

export const useDeviceFingerprintsStore = defineStore('deviceFingerprints', () => {
  const list = ref<DeviceFingerprint[]>([])
  const total = ref(0)
  const stats = ref<DeviceStats>({
    total: 0,
    pending: 0,
    byCategory: {
      unknown: 0, phone: 0, desktop: 0, tablet: 0, tv: 0, wearable: 0, bot: 0,
    },
    byOS: {},
    topBrands: [],
    byPriceTier: {},
  })
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  const failedPage = ref(1)
  const statsError = ref('')
  const classifying = ref(false)
  const backfilling = ref(false)
  const currentPage = ref(1)
  const pageSize = ref(30)
  const categoryFilter = ref<'all' | DeviceCategory>('all')
  const osFilter = ref('')
  const brandFilter = ref('')
  const priceTierFilter = ref('')
  const sourceFilter = ref('')
  const trafficFilter = ref('')
  const sortBy = ref<'hits_desc' | 'latest' | 'year_desc' | 'price_desc'>('hits_desc')
  const keyword = ref('')

  // 给 cloak 下拉用的全量缓存
  const allForSelector = ref<DeviceFingerprint[]>([])
  const allLoaded = ref(false)

  let listSeq = 0
  let statsSeq = 0

  async function loadList(targetPage?: number, retried = false): Promise<boolean> {
    const reqPage = targetPage ?? currentPage.value
    const seq = ++listSeq
    loading.value = true
    error.value = ''
    try {
      const res: any = await http.get('/admin/devices/fingerprints', {
        params: {
          page: reqPage,
          page_size: pageSize.value,
          category: categoryFilter.value !== 'all' ? categoryFilter.value : undefined,
          os: osFilter.value || undefined,
          brand: brandFilter.value || undefined,
          price_tier: priceTierFilter.value || undefined,
          source: sourceFilter.value || undefined,
          traffic: trafficFilter.value || undefined,
          sort: sortBy.value !== 'hits_desc' ? sortBy.value : undefined,
          keyword: keyword.value || undefined,
        },
      })
      if (seq !== listSeq) return false
      list.value = (res.data?.list || []).map(mapRecord)
      total.value = res.data?.total || 0
      loaded.value = true
      const fix = overflowPage(total.value, pageSize.value, reqPage)
      if (fix !== null && !retried) {
        return loadList(fix, true)
      }
      // 仅在请求成功后提交页码，失败保留原页码与当前列表
      currentPage.value = reqPage
      return true
    } catch (e: any) {
      if (seq !== listSeq) return false
      console.error(e)
      error.value = e?.message || '加载设备指纹列表失败'
      failedPage.value = reqPage
      return false
    } finally {
      if (seq === listSeq) loading.value = false
    }
  }

  async function loadStats(): Promise<boolean> {
    const seq = ++statsSeq
    statsError.value = ''
    try {
      const res: any = await http.get('/admin/devices/fingerprints/stats')
      if (seq !== statsSeq) return false
      if (res.data) {
        stats.value = {
          total: res.data.total || 0,
          pending: res.data.pending || 0,
          byCategory: res.data.by_category || stats.value.byCategory,
          byOS: res.data.by_os || {},
          topBrands: res.data.top_brands || [],
          byPriceTier: res.data.by_price_tier || {},
        }
      }
      return true
    } catch (e: any) {
      if (seq !== statsSeq) return false
      console.error(e)
      statsError.value = e?.message || '加载统计数据失败'
      return false
    }
  }

  async function loadAllForSelector(force = false) {
    if (allLoaded.value && !force) return
    try {
      const res: any = await http.get('/admin/devices/fingerprints', {
        params: { page: 1, page_size: 500 },
      })
      allForSelector.value = (res.data?.list || []).map(mapRecord)
      allLoaded.value = true
    } catch (e) { console.error(e) }
  }

  async function update(id: string, payload: any): Promise<boolean> {
    try {
      await http.put(`/admin/devices/fingerprints/${id}`, payload)
      ElMessage.success('已更新')
      await Promise.all([loadList(), loadStats()])
      return true
    } catch (e) {
      console.error(e)
      return false
    }
  }

  async function reclassify(id: string): Promise<boolean> {
    try {
      await http.post(`/admin/devices/fingerprints/${id}/reclassify`)
      ElMessage.success('已重置为待分类,worker 将在下个周期重新评估')
      await Promise.all([loadList(), loadStats()])
      return true
    } catch (e) {
      console.error(e)
      return false
    }
  }

  async function remove(id: string): Promise<boolean> {
    try {
      await http.delete(`/admin/devices/fingerprints/${id}`)
      ElMessage.success('已删除')
      await Promise.all([loadList(), loadStats()])
      return true
    } catch (e) {
      console.error(e)
      return false
    }
  }

  async function catalogClassify() {
    classifying.value = true
    try {
      const res: any = await http.post('/admin/devices/fingerprints/catalog-classify', undefined, { timeout: 120000 })
      const d = res.data || {}
      ElMessage.success(`离线词典批量识别完成：扫描 ${Number(d.scanned || 0).toLocaleString()} 条，成功识别 ${Number(d.updated || 0).toLocaleString()} 条`)
      allLoaded.value = false
      await Promise.all([loadList(1), loadStats()])
    } catch (e) {
      console.error(e)
    } finally {
      classifying.value = false
    }
  }

  async function backfillLogs() {
    backfilling.value = true
    try {
      const res: any = await http.post('/admin/devices/fingerprints/backfill-logs', undefined, { timeout: 120000 })
      const d = res.data || {}
      ElMessage.success(`历史日志回填完成：点击日志 ${Number(d.click_logs_updated || 0).toLocaleString()} 条，安装日志 ${Number(d.install_logs_updated || 0).toLocaleString()} 条`)
    } catch (e) {
      console.error(e)
    } finally {
      backfilling.value = false
    }
  }

  function resetFilters() {
    categoryFilter.value = 'all'
    osFilter.value = ''
    brandFilter.value = ''
    priceTierFilter.value = ''
    sourceFilter.value = ''
    trafficFilter.value = ''
    sortBy.value = 'hits_desc'
    keyword.value = ''
  }

  return {
    list, total, stats, loading, loaded, error, failedPage, statsError, classifying, backfilling,
    currentPage, pageSize, categoryFilter, osFilter, brandFilter,
    priceTierFilter, sourceFilter, trafficFilter, sortBy, keyword,
    allForSelector, allLoaded,
    loadList, loadStats, loadAllForSelector, resetFilters,
    update, reclassify, remove, catalogClassify, backfillLogs,
  }
})
