import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import type {
  BlocklistEntry,
  BlocklistConfig,
  BlocklistStats,
  BlockReason,
} from '@/types'
import { ElMessage } from 'element-plus'

function mapEntry(d: any): BlocklistEntry {
  return {
    id: String(d.id),
    ip: d.ip ?? '',
    isCidr: !!d.is_cidr,
    reason: (d.reason as BlockReason) || 'manual',
    source: d.source ?? '',
    country: d.country ?? '',
    asn: d.asn ?? '',
    hitCount: Number(d.hit_count ?? 0),
    lastHitAt: d.last_hit_at ?? null,
    expiresAt: d.expires_at ?? null,
    notes: d.notes ?? '',
    createdBy: d.created_by ?? '',
    createdAt: d.created_at ?? '',
    updatedAt: d.updated_at ?? '',
  }
}

const defaultDetector = { enabled: true, threshold: 30, window_seconds: 60, ban_seconds: 3600 }
const defaultConfig: BlocklistConfig = {
  enabled: true,
  mode: 'medium',
  detectors: {
    rate_limit: { ...defaultDetector },
    scanner: { ...defaultDetector },
    spam_404: { ...defaultDetector },
    cloak_abuse: { ...defaultDetector },
  },
}

export const useBlocklistStore = defineStore('blocklist', () => {
  const blockList = ref<BlocklistEntry[]>([])
  const blockTotal = ref(0)
  const allowList = ref<BlocklistEntry[]>([])
  const allowTotal = ref(0)

  const loading = ref(false)
  const config = ref<BlocklistConfig>(JSON.parse(JSON.stringify(defaultConfig)))
  const presets = ref<Record<string, any>>({})
  const stats = ref<BlocklistStats>({
    total: 0,
    blockCount: 0,
    allowCount: 0,
    byReason: {},
  })

  // 黑名单分页/筛选
  const blockPage = ref(1)
  const blockReason = ref<'all' | BlockReason>('all')
  const blockKeyword = ref('')

  // 白名单分页
  const allowPage = ref(1)
  const allowKeyword = ref('')

  const pageSize = 30

  async function loadBlockList(retried = false) {
    loading.value = true
    try {
      const res: any = await http.get('/admin/blocklist', {
        params: {
          kind: 'block',
          page: blockPage.value,
          page_size: pageSize,
          reason: blockReason.value !== 'all' ? blockReason.value : undefined,
          keyword: blockKeyword.value || undefined,
        },
      })
      blockList.value = (res.data?.list || []).map(mapEntry)
      blockTotal.value = res.data?.total || 0
      const fix = overflowPage(blockTotal.value, pageSize, blockPage.value)
      if (fix !== null && !retried) {
        blockPage.value = fix
        return loadBlockList(true)
      }
    } catch (e) { console.error(e) }
    loading.value = false
  }

  async function loadAllowList(retried = false) {
    loading.value = true
    try {
      const res: any = await http.get('/admin/blocklist', {
        params: {
          kind: 'allow',
          page: allowPage.value,
          page_size: pageSize,
          keyword: allowKeyword.value || undefined,
        },
      })
      allowList.value = (res.data?.list || []).map(mapEntry)
      allowTotal.value = res.data?.total || 0
      const fix = overflowPage(allowTotal.value, pageSize, allowPage.value)
      if (fix !== null && !retried) {
        allowPage.value = fix
        return loadAllowList(true)
      }
    } catch (e) { console.error(e) }
    loading.value = false
  }

  async function loadConfig() {
    try {
      const res: any = await http.get('/admin/blocklist/config')
      if (res.data?.config) config.value = res.data.config
      if (res.data?.presets) presets.value = res.data.presets
      if (res.data?.stats) {
        stats.value = {
          total: res.data.stats.total || 0,
          blockCount: res.data.stats.block_count || 0,
          allowCount: res.data.stats.allow_count || 0,
          byReason: res.data.stats.by_reason || {},
        }
      }
    } catch (e) { console.error(e) }
  }

  async function saveConfig() {
    try {
      await http.put('/admin/blocklist/config', config.value)
      ElMessage.success('已保存')
      await loadConfig()
    } catch (e) { console.error(e) }
  }

  async function applyPreset(mode: 'loose' | 'medium' | 'strict') {
    config.value.mode = mode
    if (presets.value[mode]) {
      config.value.detectors = JSON.parse(JSON.stringify(presets.value[mode]))
    }
    await saveConfig()
  }

  async function addEntries(payload: {
    ips: string[]
    reason: BlockReason
    expires_in?: number
    notes?: string
  }) {
    try {
      const res: any = await http.post('/admin/blocklist', payload)
      const created = res.data?.created || 0
      const skipped = res.data?.skipped || 0
      ElMessage.success(`已添加 ${created} 条${skipped > 0 ? `,跳过 ${skipped} 条无效或重复` : ''}`)
      if (payload.reason === 'whitelist') await loadAllowList()
      else await loadBlockList()
      await loadConfig()
    } catch (e) { console.error(e) }
  }

  async function removeEntry(id: string, kind: 'block' | 'allow') {
    try {
      await http.delete(`/admin/blocklist/${id}`)
      ElMessage.success('已删除')
      if (kind === 'allow') await loadAllowList()
      else await loadBlockList()
      await loadConfig()
    } catch (e) { console.error(e) }
  }

  async function bulkDelete(ids: string[], kind: 'block' | 'allow') {
    try {
      await http.post('/admin/blocklist/bulk-delete', {
        ids: ids.map((i) => Number(i)),
      })
      ElMessage.success('已删除')
      if (kind === 'allow') await loadAllowList()
      else await loadBlockList()
      await loadConfig()
    } catch (e) { console.error(e) }
  }

  return {
    blockList, blockTotal, allowList, allowTotal,
    loading, config, presets, stats,
    blockPage, blockReason, blockKeyword,
    allowPage, allowKeyword, pageSize,
    loadBlockList, loadAllowList, loadConfig, saveConfig, applyPreset,
    addEntries, removeEntry, bulkDelete,
  }
})
