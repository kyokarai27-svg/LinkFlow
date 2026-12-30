import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import type { IspClassification, IspCategory, IspStats } from '@/types'
import { ElMessage } from 'element-plus'

function mapRecord(d: any): IspClassification {
  return {
    id: String(d.id),
    asn: d.asn ?? '',
    isp: d.isp ?? '',
    org: d.org ?? '',
    country: d.country ?? '',
    category: (d.category as IspCategory) || 'unknown',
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

export const useIspClassificationsStore = defineStore('ispClassifications', () => {
  const list = ref<IspClassification[]>([])
  const total = ref(0)

  // 给 cloak 规则下拉用的轻量缓存:全量加载一次,供 IspConditionSelect 取用
  const allForSelector = ref<IspClassification[]>([])
  const allLoaded = ref(false)
  const stats = ref<IspStats>({
    total: 0,
    pending: 0,
    byCategory: {
      unknown: 0,
      hosting: 0,
      mobile: 0,
      residential: 0,
      business: 0,
      vpn: 0,
      proxy: 0,
    },
  })
  const loading = ref(false)
  const classifying = ref(false)
  const backfilling = ref(false)
  const currentPage = ref(1)
  const pageSize = ref(30)
  const categoryFilter = ref<'all' | IspCategory>('all')
  const keyword = ref('')

  async function loadList(retried = false) {
    loading.value = true
    try {
      const res: any = await http.get('/admin/isp/classifications', {
        params: {
          page: currentPage.value,
          page_size: pageSize.value,
          category: categoryFilter.value !== 'all' ? categoryFilter.value : undefined,
          keyword: keyword.value || undefined,
        },
      })
      list.value = (res.data?.list || []).map(mapRecord)
      total.value = res.data?.total || 0
      const fix = overflowPage(total.value, pageSize.value, currentPage.value)
      if (fix !== null && !retried) {
        currentPage.value = fix
        return loadList(true)
      }
    } catch (e) { console.error(e) }
    loading.value = false
  }

  // 给 cloak 下拉用:全量加载所有已分类 ISP(上限 500),只加载一次
  async function loadAllForSelector(force = false) {
    if (allLoaded.value && !force) return
    try {
      const res: any = await http.get('/admin/isp/classifications', {
        params: { page: 1, page_size: 500 },
      })
      allForSelector.value = (res.data?.list || []).map(mapRecord)
      allLoaded.value = true
    } catch (e) { console.error(e) }
  }

  async function loadStats() {
    try {
      const res: any = await http.get('/admin/isp/classifications/stats')
      if (res.data) {
        stats.value = {
          total: res.data.total || 0,
          pending: res.data.pending || 0,
          byCategory: res.data.by_category || stats.value.byCategory,
        }
      }
    } catch (e) { console.error(e) }
  }

  async function update(id: string, payload: { category?: IspCategory; manual_override?: boolean }) {
    try {
      await http.put(`/admin/isp/classifications/${id}`, payload)
      ElMessage.success('已更新')
      await loadList()
      await loadStats()
    } catch (e) { console.error(e) }
  }

  async function reclassify(id: string) {
    try {
      await http.post(`/admin/isp/classifications/${id}/reclassify`)
      ElMessage.success('已重置为待分类,worker 将在下个周期重新评估')
      await loadList()
      await loadStats()
    } catch (e) { console.error(e) }
  }

  async function remove(id: string) {
    try {
      await http.delete(`/admin/isp/classifications/${id}`)
      ElMessage.success('已删除')
      await loadList()
      await loadStats()
    } catch (e) { console.error(e) }
  }

  async function catalogClassify() {
    classifying.value = true
    try {
      const res: any = await http.post('/admin/isp/classifications/catalog-classify', undefined, { timeout: 120000 })
      const d = res.data || {}
      ElMessage.success(`离线规则批量识别完成：扫描 ${Number(d.scanned || 0).toLocaleString()} 条，成功识别 ${Number(d.updated || 0).toLocaleString()} 条`)
      allLoaded.value = false
      await Promise.all([loadList(), loadStats()])
    } catch (e) {
      console.error(e)
    } finally {
      classifying.value = false
    }
  }

  async function backfillLogs() {
    backfilling.value = true
    try {
      const res: any = await http.post('/admin/isp/classifications/backfill-logs', undefined, { timeout: 120000 })
      const d = res.data || {}
      ElMessage.success(`历史 IP 类型回填完成：点击日志 ${Number(d.click_logs_updated || 0).toLocaleString()} 条，安装日志 ${Number(d.install_logs_updated || 0).toLocaleString()} 条`)
    } catch (e) {
      console.error(e)
    } finally {
      backfilling.value = false
    }
  }

  return {
    list, total, stats, loading, classifying, backfilling,
    currentPage, pageSize, categoryFilter, keyword,
    allForSelector, allLoaded,
    loadList, loadStats, loadAllForSelector,
    update, reclassify, remove, catalogClassify, backfillLogs,
  }
})
