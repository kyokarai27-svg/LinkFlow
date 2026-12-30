import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import http from '@/admin/services/http'
import type {
  CloakGroup,
  CloakRule,
  CreateCloakGroupPayload,
  CloakPreset,
} from '@/types'
import { ElMessage } from 'element-plus'

export const CLOAK_PRESETS: CloakPreset[] = [
  {
    name: '反爬虫 → 安全页',
    description: '把 Googlebot/Bingbot 等爬虫送到一个无害的产品介绍页,真访客继续看真 offer',
    conditions: [
      { type: 'crawler', operator: 'include', values: ['googlebot', 'bingbot', 'facebookbot', 'twitterbot', 'other'] },
    ],
    action: 'show_safe',
    safePageUrl: 'https://example.com/about',
  },
  {
    name: '机房 IP → 拦截',
    description: '直接 403 拒绝 datacenter / VPN / 代理 IP,减少滥用和扫描',
    conditions: [
      { type: 'ip_type', operator: 'include', values: ['datacenter', 'vpn', 'proxy', 'hosting'] },
    ],
    action: 'block',
  },
  {
    name: '只放行移动端真实用户',
    description: '只有 device=mobile 的访客继续走分流;其它(桌面、平板、爬虫)被送到安全页',
    conditions: [
      { type: 'device', operator: 'exclude', values: ['mobile'] },
    ],
    action: 'show_safe',
    safePageUrl: 'https://example.com/desktop-only',
  },
  {
    name: '地区白名单 → 仅美国/加拿大',
    description: '不在 US/CA 的访客被重定向到对应地区的官网或安全页',
    conditions: [
      { type: 'country', operator: 'exclude', values: ['US', 'CA'] },
    ],
    action: 'redirect',
    offerPageUrl: 'https://example.com/global',
  },
  {
    name: '无广告点击参数 → 安全页',
    description: '缺少 gclid / fbclid / ttclid / utm_source 的自然/审稿流量自动进安全页',
    conditions: [
      { type: 'url_param', operator: 'missing', values: ['gclid', 'fbclid', 'ttclid', 'utm_source'] },
    ],
    action: 'show_safe',
    safePageUrl: 'https://example.com/about',
  },
  {
    name: '审稿大厂 ASN 精准过滤',
    description: '直接拦截 Google (AS15169) / Meta (AS32934) / AWS (AS16509) 审核网络',
    conditions: [
      { type: 'asn', operator: 'include', values: ['AS15169', 'AS32934', 'AS16509'] },
    ],
    action: 'show_safe',
    safePageUrl: 'https://example.com/about',
  },
  {
    name: '高价值旗舰机 → VIP 分流',
    description: '超旗舰 / 旗舰机型 ($700+) 精准分流到高客单落地页',
    conditions: [
      { type: 'device_price_tier', operator: 'exact', values: ['ultra', 'flagship'] },
    ],
    action: 'redirect',
    offerPageUrl: 'https://example.com/vip',
  },
]

function mapGroup(d: any): CloakGroup {
  return {
    id: String(d.id),
    name: d.name ?? '',
    description: d.description ?? '',
    color: d.color ?? '',
    isActive: !!d.is_active,
    isGlobal: !!d.is_global,
    priority: Number(d.priority ?? 100),
    ruleCount: Number(d.rule_count ?? 0),
    linkCount: Number(d.link_count ?? 0),
    rules: Array.isArray(d.rules) ? d.rules.map(mapRule) : undefined,
    createdAt: d.created_at ?? '',
    updatedAt: d.updated_at ?? '',
  }
}

function mapRule(r: any): CloakRule {
  return {
    id: String(r.id),
    groupId: String(r.group_id ?? ''),
    name: r.name ?? '',
    isActive: !!r.is_active,
    priority: Number(r.priority ?? 1),
    action: r.action,
    safePageUrl: r.safe_page_url ?? '',
    offerPageUrl: r.offer_page_url ?? '',
    description: r.description ?? '',
    matchCount: Number(r.match_count ?? 0),
    createdAt: r.created_at ?? '',
    conditions: (r.conditions || []).map((c: any) => ({
      id: String(c.id),
      type: c.type,
      operator: c.operator,
      values: c.values || [],
    })),
  }
}

function rulePayload(rule: Partial<CloakRule>) {
  return {
    name: rule.name,
    priority: rule.priority,
    action: rule.action,
    safe_page_url: rule.safePageUrl,
    offer_page_url: rule.offerPageUrl,
    description: rule.description,
    conditions: rule.conditions?.map((c) => ({
      type: c.type,
      operator: c.operator,
      values: c.values,
    })),
  }
}

export const useCloakStore = defineStore('cloak', () => {
  const groups = ref<CloakGroup[]>([])
  const currentGroupId = ref<string | null>(null)
  const currentRules = ref<CloakRule[]>([])
  const loading = ref(false)
  const searchKeyword = ref('')
  const analytics = ref<any>(null)
  const analyticsLoading = ref(false)
  const analyticsError = ref('')
  const analyticsRange = ref<'24h' | '7d' | '30d' | 'all'>('7d')
  let analyticsSeq = 0

  async function loadAnalytics(nextRange?: '24h' | '7d' | '30d' | 'all') {
    if (nextRange) analyticsRange.value = nextRange
    const seq = ++analyticsSeq
    analyticsLoading.value = true
    analyticsError.value = ''
    try {
      const res: any = await http.get('/admin/cloak/analytics', {
        params: { range: analyticsRange.value },
      })
      if (seq !== analyticsSeq) return
      analytics.value = res.data || null
    } catch (e: any) {
      if (seq !== analyticsSeq) return
      analyticsError.value = e?.message || '加载斗篷拦截统计失败'
    } finally {
      if (seq === analyticsSeq) analyticsLoading.value = false
    }
  }

  async function simulate(payload: Record<string, any>) {
    const res: any = await http.post('/admin/cloak/simulate', payload)
    return res.data
  }

  const currentGroup = computed(() =>
    groups.value.find((g) => g.id === currentGroupId.value) || null,
  )

  const filteredRules = computed(() => {
    if (!searchKeyword.value) return currentRules.value
    const kw = searchKeyword.value.toLowerCase()
    return currentRules.value.filter(
      (r) =>
        r.name.toLowerCase().includes(kw) ||
        r.description.toLowerCase().includes(kw),
    )
  })

  // === 分组 ===

  async function loadGroups() {
    loading.value = true
    try {
      const res: any = await http.get('/admin/cloak/groups')
      groups.value = (res.data?.list || []).map(mapGroup)
      // 默认选中第一个
      if (!currentGroupId.value && groups.value.length > 0) {
        await selectGroup(groups.value[0].id)
      }
    } catch (e) { console.error(e) }
    loading.value = false
  }

  async function selectGroup(id: string) {
    currentGroupId.value = id
    await loadRules(id)
  }

  async function createGroup(payload: CreateCloakGroupPayload): Promise<CloakGroup | null> {
    try {
      const res: any = await http.post('/admin/cloak/groups', {
        name: payload.name,
        description: payload.description || '',
        color: payload.color || '',
        is_global: payload.isGlobal || false,
        priority: payload.priority || 100,
      })
      if (res.data) {
        ElMessage.success('分组已创建')
        await Promise.all([loadGroups(), loadAnalytics()])
        const g = mapGroup(res.data)
        await selectGroup(g.id)
        return g
      }
    } catch (e) { console.error(e) }
    return null
  }

  async function updateGroup(id: string, updates: Partial<CloakGroup>) {
    try {
      await http.put(`/admin/cloak/groups/${id}`, {
        name: updates.name,
        description: updates.description,
        color: updates.color,
        is_active: updates.isActive,
        is_global: updates.isGlobal,
        priority: updates.priority,
      })
      ElMessage.success('已更新')
      await Promise.all([loadGroups(), loadAnalytics()])
    } catch (e) { console.error(e) }
  }

  async function deleteGroup(id: string) {
    try {
      await http.delete(`/admin/cloak/groups/${id}`)
      ElMessage.success('已删除')
      if (currentGroupId.value === id) {
        currentGroupId.value = null
        currentRules.value = []
      }
      await Promise.all([loadGroups(), loadAnalytics()])
    } catch (e) { console.error(e) }
  }

  async function toggleGroup(id: string) {
    try {
      await http.put(`/admin/cloak/groups/${id}/toggle`)
      await Promise.all([loadGroups(), loadAnalytics()])
    } catch (e) { console.error(e) }
  }

  // === 规则 ===

  async function loadRules(groupId: string) {
    try {
      const res: any = await http.get(`/admin/cloak/groups/${groupId}/rules`)
      currentRules.value = (res.data || []).map(mapRule)
    } catch (e) { console.error(e) }
  }

  async function createRule(groupId: string, rule: Partial<CloakRule>): Promise<boolean> {
    try {
      await http.post(`/admin/cloak/groups/${groupId}/rules`, rulePayload(rule))
      ElMessage.success('规则已创建')
      await Promise.all([loadRules(groupId), loadAnalytics()])
      return true
    } catch (e) {
      console.error(e)
      return false
    }
  }

  async function updateRule(id: string, rule: Partial<CloakRule>): Promise<boolean> {
    try {
      await http.put(`/admin/cloak/rules/${id}`, rulePayload(rule))
      ElMessage.success('已更新')
      await Promise.all([
        currentGroupId.value ? loadRules(currentGroupId.value) : Promise.resolve(),
        loadAnalytics(),
      ])
      return true
    } catch (e) {
      console.error(e)
      return false
    }
  }

  async function deleteRule(id: string) {
    try {
      await http.delete(`/admin/cloak/rules/${id}`)
      ElMessage.success('已删除')
      await Promise.all([
        currentGroupId.value ? loadRules(currentGroupId.value) : Promise.resolve(),
        loadAnalytics(),
      ])
    } catch (e) { console.error(e) }
  }

  async function toggleRule(id: string) {
    try {
      await http.put(`/admin/cloak/rules/${id}/toggle`)
      await Promise.all([
        currentGroupId.value ? loadRules(currentGroupId.value) : Promise.resolve(),
        loadAnalytics(),
      ])
    } catch (e) { console.error(e) }
  }

  return {
    groups, currentGroupId, currentGroup, currentRules, filteredRules,
    loading, searchKeyword,
    analytics, analyticsLoading, analyticsError, analyticsRange,
    loadGroups, selectGroup, createGroup, updateGroup, deleteGroup, toggleGroup,
    loadRules, createRule, updateRule, deleteRule, toggleRule,
    loadAnalytics, simulate,
  }
})
