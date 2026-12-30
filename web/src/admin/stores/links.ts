import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import type { Link, LinkTarget, CreateLinkPayload, UpdateLinkPayload, SplitMode } from '@/types'
import { ElMessage } from 'element-plus'

function mapTarget(d: any): LinkTarget {
  return {
    id: d.id != null ? String(d.id) : undefined,
    targetUrl: d.target_url ?? '',
    weight: Number(d.weight ?? 0),
    label: d.label ?? '',
    clicks: Number(d.clicks ?? 0),
    isActive: d.is_active ?? true,
  }
}

function mapLink(d: any): Link {
  const targets: LinkTarget[] = Array.isArray(d.targets) ? d.targets.map(mapTarget) : []
  return {
    id: String(d.id),
    shortCode: d.short_code ?? '',
    originalUrl: d.original_url ?? '',
    title: d.title ?? '',
    notes: d.notes ?? '',
    tags: d.tags || [],
    status: d.status ?? 'active',
    splitMode: (d.split_mode as SplitMode) || 'weighted',
    stickyEnabled: !!d.sticky_enabled,
    ipHighPrecision: d.ip_high_precision !== false,
    targets,
    cloakGroupId: d.cloak_group_id != null ? String(d.cloak_group_id) : null,
    pixelTaskId: d.pixel_task_id != null ? String(d.pixel_task_id) : null,
    totalClicks: d.total_clicks ?? 0,
    uniqueVisitors: d.unique_visitors ?? 0,
    conversions: d.conversions ?? 0,
    conversionRate: d.conversion_rate ?? 0,
    expiresAt: d.expires_at,
    createdAt: d.created_at ?? '',
    updatedAt: d.updated_at ?? '',
  }
}

function targetsToApi(targets: LinkTarget[]) {
  return targets.map((t) => ({
    id: t.id ? Number(t.id) : undefined,
    target_url: t.targetUrl,
    weight: t.weight || 0,
    label: t.label || '',
    is_active: t.isActive !== false,
  }))
}

export const useLinksStore = defineStore('links', () => {
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  const links = ref<Link[]>([])
  const total = ref(0)
  const searchKeyword = ref('')
  const statusFilter = ref<'all' | 'active' | 'paused' | 'expired'>('all')
  const tagFilter = ref<string>('')
  const cloakGroupFilter = ref<string>('')
  const currentPage = ref(1)
  const pageSize = ref(20)
  const selectedIds = ref<string[]>([])

  let loadSeq = 0

  const pagedLinks = computed(() => links.value)

  async function loadLinks(targetPage?: number, retried = false) {
    const seq = ++loadSeq
    const pageToFetch = targetPage ?? currentPage.value
    loading.value = true
    error.value = ''
    try {
      const res: any = await http.get('/admin/links', {
        params: {
          page: pageToFetch,
          page_size: pageSize.value,
          keyword: searchKeyword.value || undefined,
          status: statusFilter.value !== 'all' ? statusFilter.value : undefined,
          tag: tagFilter.value || undefined,
          cloak_group_id: cloakGroupFilter.value || undefined,
        },
      })
      if (seq !== loadSeq) return
      links.value = (res.data?.list || []).map(mapLink)
      total.value = res.data?.total || 0
      currentPage.value = pageToFetch
      loaded.value = true
      const fix = overflowPage(total.value, pageSize.value, currentPage.value)
      if (fix !== null && !retried) {
        return loadLinks(fix, true)
      }
    } catch (e: any) {
      if (seq !== loadSeq) return
      error.value = e?.message || '加载链接列表失败'
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  async function createLink(payload: CreateLinkPayload) {
    try {
      await http.post('/admin/links', {
        short_code: payload.shortCode,
        title: payload.title,
        notes: payload.notes,
        tags: payload.tags,
        expires_at: payload.expiresAt,
        split_mode: payload.splitMode,
        sticky_enabled: payload.stickyEnabled ?? false,
        ip_high_precision: payload.ipHighPrecision ?? true,
        targets: targetsToApi(payload.targets),
        cloak_group_id: payload.cloakGroupId ? Number(payload.cloakGroupId) : null,
        pixel_task_id: payload.pixelTaskId ? Number(payload.pixelTaskId) : null,
      })
      ElMessage.success('创建成功')
      loadLinks()
    } catch (e) { console.error(e) }
  }

  async function updateLink(id: string, payload: UpdateLinkPayload) {
    try {
      await http.put(`/admin/links/${id}`, {
        title: payload.title,
        notes: payload.notes,
        tags: payload.tags,
        expires_at: payload.expiresAt,
        split_mode: payload.splitMode,
        sticky_enabled: payload.stickyEnabled,
        ip_high_precision: payload.ipHighPrecision,
        targets: payload.targets ? targetsToApi(payload.targets) : undefined,
        cloak_group_id:
          payload.cloakGroupId != null ? Number(payload.cloakGroupId) : undefined,
        unbind_cloak: payload.unbindCloak || undefined,
        pixel_task_id:
          payload.pixelTaskId != null ? Number(payload.pixelTaskId) : undefined,
        unbind_pixel: payload.unbindPixel || undefined,
      })
      ElMessage.success('已保存')
      loadLinks()
    } catch (e) { console.error(e) }
  }

  async function deleteLink(id: string) {
    try {
      await http.delete(`/admin/links/${id}`)
      ElMessage.success('已删除')
      loadLinks()
    } catch (e) { console.error(e) }
  }

  async function toggleStatus(id: string) {
    try {
      await http.put(`/admin/links/${id}/status`)
      loadLinks()
    } catch (e) { console.error(e) }
  }

  async function bulkDelete() {
    try {
      for (const id of selectedIds.value) {
        await http.delete(`/admin/links/${id}`)
      }
    } finally {
      selectedIds.value = []
      await loadLinks()
    }
  }

  async function bulkSetStatus(status: 'active' | 'paused') {
    if (selectedIds.value.length === 0) return
    try {
      await http.post('/admin/links/bulk-status', {
        ids: selectedIds.value.map(Number),
        status,
      })
      ElMessage.success(status === 'active' ? '已批量启用' : '已批量暂停')
      selectedIds.value = []
      loadLinks()
    } catch (e) { console.error(e) }
  }

  async function bulkPause() {
    return bulkSetStatus('paused')
  }

  async function bulkEnable() {
    return bulkSetStatus('active')
  }

  return {
    loading, loaded, error, links, total,
    searchKeyword, statusFilter, tagFilter, cloakGroupFilter,
    currentPage, pageSize, selectedIds, pagedLinks,
    loadLinks, createLink, updateLink, deleteLink, toggleStatus,
    bulkDelete, bulkPause, bulkEnable, bulkSetStatus,
  }
})
