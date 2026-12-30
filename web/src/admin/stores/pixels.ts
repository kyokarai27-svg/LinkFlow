import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import type {
  PixelTask,
  PixelSnippets,
  CreatePixelTaskPayload,
  UpdatePixelTaskPayload,
  Conversion,
  EventBreakdown,
} from '@/types'
import { ElMessage } from 'element-plus'

function mapPixel(d: any): PixelTask {
  return {
    id: String(d.id),
    token: d.token ?? '',
    name: d.name ?? '',
    clientName: d.client_name ?? '',
    clientContact: d.client_contact ?? '',
    description: d.description ?? '',
    status: d.status ?? 'active',
    color: d.color ?? '#6366f1',
    currency: d.currency ?? 'USD',
    postbackUrl: d.postback_url ?? '',
    dedupEnabled: d.dedup_enabled !== false,
    totalConversions: Number(d.total_conversions ?? 0),
    lastConvertedAt: d.last_converted_at ?? null,
    archivedAt: d.archived_at ?? null,
    integrationUrl: d.integration_url ?? '',
    createdAt: d.created_at ?? '',
    updatedAt: d.updated_at ?? '',
  }
}

function mapEventBreakdown(d: any): EventBreakdown {
  return {
    eventType: d.event_type ?? '',
    count: Number(d.count ?? 0),
  }
}

function mapConversion(d: any): Conversion {
  return {
    id: String(d.id),
    pixelTaskId: String(d.pixel_task_id),
    pixelTaskName: d.pixel_task_name ?? undefined,
    eventType: d.event_type ?? '',
    currency: d.currency ?? '',
    transactionId: d.transaction_id ?? '',
    clickId: d.click_id ?? '',
    shortCode: d.short_code ?? '',
    linkId: d.link_id != null ? String(d.link_id) : null,
    ip: d.ip ?? '',
    country: d.country ?? '',
    region: d.region ?? '',
    city: d.city ?? '',
    isp: d.isp ?? '',
    asn: d.asn ?? '',
    ipType: d.ip_type ?? '',
    device: d.device ?? '',
    deviceBrand: d.device_brand ?? '',
    deviceModel: d.device_model ?? '',
    browser: d.browser ?? '',
    os: d.os ?? '',
    osVersion: d.os_version ?? '',
    userAgent: d.user_agent ?? '',
    referer: d.referer ?? '',
    pageUrl: d.page_url ?? '',
    pageTitle: d.page_title ?? '',
    timezone: d.timezone ?? '',
    source: d.source ?? '',
    createdAt: d.created_at ?? '',
  }
}

export const usePixelsStore = defineStore('pixels', () => {
  const loading = ref(false)
  const tasks = ref<PixelTask[]>([])
  const total = ref(0)
  const currentPage = ref(1)
  const pageSize = ref(20)
  const searchKeyword = ref('')
  const statusFilter = ref<'all' | 'active' | 'paused' | 'archived'>('all')

  const detail = ref<PixelTask | null>(null)
  const detailSnippets = ref<PixelSnippets | null>(null)
  const detailRecent = ref<Conversion[]>([])
  const detailLinkedLinks = ref<any[]>([])
  const detailByEvent = ref<EventBreakdown[]>([])

  const conversions = ref<Conversion[]>([])
  const conversionsTotal = ref(0)

  async function load(retried = false) {
    loading.value = true
    try {
      const res: any = await http.get('/admin/pixel-tasks', {
        params: {
          page: currentPage.value,
          page_size: pageSize.value,
          keyword: searchKeyword.value || undefined,
          status: statusFilter.value !== 'all' ? statusFilter.value : undefined,
        },
      })
      tasks.value = (res.data?.list || []).map(mapPixel)
      total.value = res.data?.total || 0
      const fix = overflowPage(total.value, pageSize.value, currentPage.value)
      if (fix !== null && !retried) {
        currentPage.value = fix
        return load(true)
      }
    } catch (e) { console.error(e) }
    loading.value = false
  }

  async function loadAllActive(): Promise<PixelTask[]> {
    try {
      const res: any = await http.get('/admin/pixel-tasks', {
        params: { page: 1, page_size: 500, status: 'active' },
      })
      return (res.data?.list || []).map(mapPixel)
    } catch (e) {
      console.error(e)
      return []
    }
  }

  async function loadDetail(id: string) {
    loading.value = true
    try {
      const res: any = await http.get(`/admin/pixel-tasks/${id}`)
      detail.value = res.data?.task ? mapPixel(res.data.task) : null
      detailSnippets.value = res.data?.snippets || null
      detailRecent.value = (res.data?.recent || []).map(mapConversion)
      detailLinkedLinks.value = res.data?.linked_links || []
      detailByEvent.value = (res.data?.by_event || []).map(mapEventBreakdown)
    } catch (e) { console.error(e) }
    loading.value = false
  }

  async function create(payload: CreatePixelTaskPayload): Promise<PixelTask | null> {
    try {
      const res: any = await http.post('/admin/pixel-tasks', {
        name: payload.name,
        client_name: payload.clientName,
        client_contact: payload.clientContact,
        description: payload.description,
        color: payload.color,
        currency: payload.currency,
        postback_url: payload.postbackUrl,
        dedup_enabled: payload.dedupEnabled,
      })
      ElMessage.success('已创建')
      await load()
      return res.data ? mapPixel(res.data) : null
    } catch (e) {
      console.error(e)
      return null
    }
  }

  async function update(id: string, payload: UpdatePixelTaskPayload) {
    try {
      await http.put(`/admin/pixel-tasks/${id}`, {
        name: payload.name,
        client_name: payload.clientName,
        client_contact: payload.clientContact,
        description: payload.description,
        color: payload.color,
        currency: payload.currency,
        postback_url: payload.postbackUrl,
        dedup_enabled: payload.dedupEnabled,
        status: payload.status,
      })
      ElMessage.success('已保存')
      await load()
    } catch (e) { console.error(e) }
  }

  async function archive(id: string) {
    try {
      await http.post(`/admin/pixel-tasks/${id}/archive`)
      ElMessage.success('已归档')
      await load()
    } catch (e) { console.error(e) }
  }

  async function remove(id: string) {
    try {
      await http.delete(`/admin/pixel-tasks/${id}`)
      ElMessage.success('已删除')
      await load()
    } catch (e) { console.error(e) }
  }

  async function regenerateToken(id: string): Promise<PixelTask | null> {
    try {
      const res: any = await http.post(`/admin/pixel-tasks/${id}/regenerate-token`)
      ElMessage.success('已重新生成 Token')
      return res.data ? mapPixel(res.data) : null
    } catch (e) {
      console.error(e)
      return null
    }
  }

  async function loadConversions(params: {
    pixelTaskId?: string
    shortCode?: string
    event?: string
    range?: string
    page?: number
  } = {}) {
    try {
      const res: any = await http.get('/admin/conversions', {
        params: {
          pixel_task_id: params.pixelTaskId,
          short_code: params.shortCode,
          event: params.event,
          range: params.range,
          page: params.page ?? 1,
          page_size: 30,
        },
      })
      conversions.value = (res.data?.list || []).map(mapConversion)
      conversionsTotal.value = res.data?.total || 0
    } catch (e) { console.error(e) }
  }

  async function deleteConversion(id: string) {
    try {
      await http.delete(`/admin/conversions/${id}`)
      ElMessage.success('已删除')
    } catch (e) { console.error(e) }
  }

  return {
    loading, tasks, total, currentPage, pageSize, searchKeyword, statusFilter,
    detail, detailSnippets, detailRecent, detailLinkedLinks, detailByEvent,
    conversions, conversionsTotal,
    load, loadAllActive, loadDetail,
    create, update, archive, remove, regenerateToken,
    loadConversions, deleteConversion,
  }
})
