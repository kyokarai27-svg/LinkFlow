import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'
import { overflowPage } from '@/admin/services/paging'
import type { VisitorRow, VisitorOutcome, VisitorJourney } from '@/types'

function mapRow(d: any): VisitorRow {
  return {
    ip: d.ip ?? '',
    shortCode: d.short_code ?? '',
    linkId: String(d.link_id ?? ''),
    linkTitle: d.link_title ?? '',
    targetUrl: d.target_url ?? '',
    outcomeKind: (d.outcome_kind as VisitorOutcome) || 'normal',
    outcomeName: d.outcome_name ?? '',
    cloakRuleId: d.cloak_rule_id ? String(d.cloak_rule_id) : '',
    latestClickId: d.latest_click_id ?? '',
    visits: Number(d.visits ?? 0),
    conversionsCount: Number(d.conversions_count ?? 0),
    installEventsCount: Number(d.install_events_count ?? 0),
    firstSeen: d.first_seen ?? '',
    lastSeen: d.last_seen ?? '',
    country: d.country ?? '',
    device: d.device ?? '',
    browser: d.browser ?? '',
    os: d.os ?? '',
    referrer: d.referrer ?? '',
    region: d.region ?? '',
    city: d.city ?? '',
    isp: d.isp ?? '',
    ipType: d.ip_type ?? '',
    asn: d.asn ?? '',
    osVersion: d.os_version ?? '',
    deviceBrand: d.device_brand ?? '',
    deviceModel: d.device_model ?? '',
    devicePriceTier: d.device_price_tier ?? '',
    releaseYear: Number(d.device_release_year ?? d.release_year ?? 0),
    userAgent: d.user_agent ?? '',
    acceptLanguage: d.accept_language ?? '',
  }
}

export const useVisitorsStore = defineStore('visitors', () => {
  const list = ref<VisitorRow[]>([])
  const total = ref(0)
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  const failedPage = ref(1)
  const exporting = ref(false)
  const currentPage = ref(1)
  const pageSize = ref(30)
  const keyword = ref('')
  const country = ref('')
  const shortCode = ref('')
  const brand = ref('')
  const priceTier = ref('')
  const ipType = ref('')
  const asn = ref('')
  const converted = ref<'' | 'yes' | 'no'>('')
  const range = ref<'all' | '24h' | '7d' | '30d' | '90d'>('all')
  const outcome = ref<'all' | 'normal' | 'cloak'>('all')

  const journey = ref<VisitorJourney | null>(null)
  const journeyLoading = ref(false)
  const journeyError = ref('')

  let loadSeq = 0
  let journeySeq = 0

  function buildFilterParams() {
    return {
      keyword: keyword.value || undefined,
      country: country.value || undefined,
      short_code: shortCode.value || undefined,
      brand: brand.value || undefined,
      price_tier: priceTier.value || undefined,
      ip_type: ipType.value || undefined,
      asn: asn.value || undefined,
      converted: converted.value || undefined,
      range: range.value !== 'all' ? range.value : undefined,
      outcome: outcome.value !== 'all' ? outcome.value : undefined,
    }
  }

  function resetFilters() {
    keyword.value = ''
    country.value = ''
    shortCode.value = ''
    brand.value = ''
    priceTier.value = ''
    ipType.value = ''
    asn.value = ''
    converted.value = ''
    range.value = 'all'
    outcome.value = 'all'
  }

  async function load(targetPage?: number, retried = false) {
    const seq = ++loadSeq
    const pageToFetch = targetPage ?? currentPage.value
    loading.value = true
    error.value = ''
    try {
      const res: any = await http.get('/admin/analytics/visitors', {
        params: {
          page: pageToFetch,
          page_size: pageSize.value,
          ...buildFilterParams(),
        },
      })
      if (seq !== loadSeq) return
      list.value = (res.data?.list || []).map(mapRow)
      total.value = res.data?.total || 0
      loaded.value = true
      const fix = overflowPage(total.value, pageSize.value, pageToFetch)
      if (fix !== null && !retried) {
        return load(fix, true)
      }
      currentPage.value = pageToFetch
    } catch (e: any) {
      if (seq !== loadSeq) return
      error.value = e?.message || '加载访客日志失败'
      failedPage.value = pageToFetch
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  async function loadJourney(params: { ip?: string; clickId?: string; shortCode?: string }) {
    const seq = ++journeySeq
    journeyLoading.value = true
    journeyError.value = ''
    journey.value = null
    try {
      const res: any = await http.get('/admin/analytics/visitors/journey', {
        params: {
          ip: params.ip || undefined,
          click_id: params.clickId || undefined,
          short_code: params.shortCode || undefined,
        },
      })
      if (seq !== journeySeq) return
      journey.value = res.data || null
    } catch (e: any) {
      if (seq !== journeySeq) return
      journeyError.value = e?.message || '加载访客全链路旅程失败'
    } finally {
      if (seq === journeySeq) journeyLoading.value = false
    }
  }

  async function exportCsv() {
    exporting.value = true
    try {
      const qs = new URLSearchParams()
      const params = buildFilterParams()
      for (const [k, v] of Object.entries(params)) {
        if (v) qs.set(k, v)
      }
      const token = localStorage.getItem('token') || ''
      const resp = await fetch(`/api/admin/analytics/visitors/export?${qs.toString()}`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      })
      if (!resp.ok) {
        throw new Error(`HTTP ${resp.status}`)
      }
      const blob = await resp.blob()
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `visitors_${new Date().toISOString().slice(0, 10)}.csv`
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
    } finally {
      exporting.value = false
    }
  }

  return {
    list, total, loading, loaded, error, failedPage, exporting,
    currentPage, pageSize, keyword, country, shortCode, brand,
    priceTier, ipType, asn, converted, range, outcome,
    journey, journeyLoading, journeyError,
    load, loadJourney, resetFilters, exportCsv,
  }
})
