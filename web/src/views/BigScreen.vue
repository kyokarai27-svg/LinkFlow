<template>
  <div :class="['bs-root', screenTheme === 'light' ? 'is-light' : 'is-dark']">
    <div class="bs-grid-bg" aria-hidden="true" />

    <!-- 状态错误 / 404 / 过期 / 地区受限 -->
    <div v-if="fatalError" class="bs-center-box">
      <div class="bs-auth-card bs-state-card">
        <div class="bs-state-icon">!</div>
        <h2>{{ fatalError }}</h2>
        <p class="bs-muted">请确认分享链接有效、未暂停且当前地区允许访问。</p>
      </div>
    </div>

    <!-- 元信息加载门禁：防止密码大屏在 /meta 返回前闪烁主面板 -->
    <div v-else-if="!metaLoaded" class="bs-center-box">
      <div class="bs-auth-card bs-state-card">
        <div class="bs-loading-dot" />
        <h2 style="font-size: 16px">正在连接实时数据大屏...</h2>
        <p class="bs-muted">正在校验访问权限与配置信息</p>
      </div>
    </div>

    <!-- 密码解锁门禁 -->
    <div v-else-if="requiresPassword && !unlocked" class="bs-center-box">
      <div class="bs-auth-card bs-lock-card">
        <div class="bs-lock-badge">
          <el-icon :size="20"><Lock /></el-icon>
        </div>
        <h2>{{ meta?.name || '数据大屏' }}</h2>
        <p class="bs-muted">此数据大屏已开启密码保护，请输入访问密码查看实时数据</p>
        <div v-if="unlockError" class="bs-err-tip">{{ unlockError }}</div>
        <form class="bs-lock-form" @submit.prevent="submitUnlock">
          <el-input
            v-model="passwordInput"
            type="password"
            size="large"
            show-password
            placeholder="请输入访问密码"
            autocomplete="off"
          />
          <button type="submit" class="bs-unlock-btn" :disabled="unlocking">
            {{ unlocking ? '验证中...' : '进入数据大屏' }}
          </button>
        </form>
      </div>
    </div>

    <!-- 主大屏内容 -->
    <div v-else class="bs-shell">
      <header class="bs-topbar">
        <div class="bs-brand">
          <img v-if="appInfo?.icon_url" :src="appInfo.icon_url" class="bs-app-logo" alt="" />
          <img v-else src="/logo-icon.png" class="bs-app-logo" alt="DemoSite" />
          <div>
            <div class="bs-title-row">
              <h1>{{ data?.screen?.name || meta?.name || '实时运营数据大屏' }}</h1>
              <span v-if="isAppScope && appInfo" class="bs-scope-pill mono">
                APP · /d/{{ appInfo.slug }}
              </span>
              <span v-else class="bs-scope-pill mono">GLOBAL</span>
            </div>
            <div class="bs-brand-sub">
              <span class="bs-live-badge"><i />LIVE</span>
              <span class="bs-sep">·</span>
              <span v-if="data?.cn_block?.enabled" class="bs-cn-pill mono">
                CN SHIELD {{ ((data.cn_block.ipv4_cidrs || 0) + (data.cn_block.ipv6_cidrs || 0)).toLocaleString() }} CIDRs
              </span>
            </div>
          </div>
        </div>

        <div class="bs-controls">
          <div class="bs-clock mono tabular-nums">{{ clockText }}</div>
          <div class="bs-seg">
            <button
              v-for="r in ranges"
              :key="r.val"
              type="button"
              :class="['bs-seg-btn', { active: range === r.val }]"
              @click="changeRange(r.val)"
            >
              {{ r.label }}
            </button>
          </div>
          <button type="button" class="bs-btn" @click="toggleScreenTheme">
            {{ screenTheme === 'dark' ? '浅色' : '暗夜' }}
          </button>
          <button type="button" class="bs-btn mono tabular-nums" :disabled="loading" @click="loadData(false)">
            刷新 {{ countdown }}s
          </button>
          <button type="button" class="bs-btn" @click="toggleFullscreen">
            {{ isFullscreen ? '退出全屏' : '全屏' }}
          </button>
        </div>
      </header>

      <div v-if="loadError" class="bs-inline-err">
        <span>数据刷新失败：{{ loadError }}</span>
        <button type="button" class="bs-btn" @click="loadData(false)">重试</button>
      </div>

      <!-- 顶部 6 大核心指标：一体化无缝发丝线指标带（零彩虹渐变条） -->
      <section v-if="isAppScope" class="bs-kpi-strip">
        <div class="bs-kpi-cell">
          <div class="k-label">落地页总浏览</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.total_app_views) }}</div>
          <div class="k-sub tabular-nums">下载转化率 {{ Number(kpis.conversion_rate || 0).toFixed(2) }}%</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">安装包累计下载</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.total_app_downloads) }}</div>
          <div class="k-sub tabular-nums">今日直连 +{{ fmtNum(kpis.today_direct_events) }}</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">独立访客 IP</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.unique_install_ips) }}</div>
          <div class="k-sub tabular-nums">直连日志 {{ fmtNum(kpis.direct_install_events) }} 条</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">独立硬件指纹设备</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.unique_install_devices) }}</div>
          <div class="k-sub">Widevine / 硬件不可变摘要</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">安装器下载 / 实装成功</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.installer_downloads) }} / {{ fmtNum(kpis.installer_success_count) }}</div>
          <div class="k-sub tabular-nums">拉起正式版 {{ fmtNum(kpis.installer_launch_count) }}</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">平均安装耗时</div>
          <div class="k-val tabular-nums">{{ fmtDuration(kpis.avg_install_duration_ms) }}</div>
          <div class="k-sub tabular-nums">全链路均值 {{ fmtDuration(kpis.avg_total_funnel_ms) }}</div>
        </div>
      </section>

      <section v-else class="bs-kpi-strip">
        <div class="bs-kpi-cell">
          <div class="k-label">累计总点击</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.total_clicks) }}</div>
          <div class="k-sub tabular-nums">今日 +{{ fmtNum(kpis.today_clicks) }}</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">周期独立访客 (UV)</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.unique_visitors) }}</div>
          <div class="k-sub tabular-nums">活跃短链 {{ fmtNum(kpis.active_links) }} / {{ fmtNum(kpis.total_links) }}</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">累计转化事件</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.total_conversions) }}</div>
          <div class="k-sub tabular-nums">今日 +{{ fmtNum(kpis.today_conversions) }} · {{ (kpis.conversion_rate || 0).toFixed(2) }}%</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">安装包累计下载</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.total_app_downloads) }}</div>
          <div class="k-sub tabular-nums">直连 {{ fmtNum(kpis.direct_install_events) }} · IP {{ fmtNum(kpis.unique_install_ips) }}</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">独立安装设备指纹</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.unique_install_devices) }}</div>
          <div class="k-sub tabular-nums">落地页浏览 {{ fmtNum(kpis.total_app_views) }}</div>
        </div>
        <div class="bs-kpi-cell">
          <div class="k-label">安装器下载 / 实装成功</div>
          <div class="k-val tabular-nums">{{ fmtNum(kpis.installer_downloads) }} / {{ fmtNum(kpis.installer_success_count) }}</div>
          <div class="k-sub tabular-nums">均耗时 {{ fmtDuration(kpis.avg_install_duration_ms) }}</div>
        </div>
      </section>

      <!-- 双轨分布比例带：直连下载 vs 安卓安装器 -->
      <section class="bs-split-ribbon">
        <div class="bs-split-item">
          <span class="dot direct" />
          <span>直连 / 落地页（非安装器）</span>
          <strong class="tabular-nums">{{ fmtNum(modeSplit.direct) }}</strong>
          <span class="pct tabular-nums">({{ directPct }}%)</span>
        </div>
        <div class="bs-split-bar">
          <div class="seg direct" :style="{ width: directPct + '%' }" />
          <div class="seg installer" :style="{ width: installerPct + '%' }" />
        </div>
        <div class="bs-split-item">
          <span class="dot installer" />
          <span>安卓安装器（全量真机采集）</span>
          <strong class="tabular-nums">{{ fmtNum(modeSplit.installer) }}</strong>
          <span class="pct tabular-nums">({{ installerPct }}%)</span>
        </div>
      </section>

      <!-- 中部主图：趋势 + 国家/设备 -->
      <section class="bs-mid-grid">
        <div class="bs-panel bs-trend-panel">
          <div class="bs-panel-head">
            <strong>{{ isAppScope ? '直连下载 vs 安装器实装趋势' : '流量与转化实时趋势' }}</strong>
            <span class="bs-panel-tag mono">{{ range.toUpperCase() }}</span>
          </div>
          <div ref="trendChartEl" class="bs-chart-lg" />
        </div>

        <div class="bs-panel">
          <div class="bs-panel-head">
            <strong>海外国家 / 地区流量排行</strong>
            <span class="bs-panel-tag">Top 10</span>
          </div>
          <div v-if="countries.length > 0" class="bs-bars">
            <div v-for="c in countries.slice(0, 10)" :key="c.name" class="bs-bar-row">
              <div class="bs-bar-meta">
                <span class="mono">{{ c.name }}</span>
                <strong class="tabular-nums">{{ fmtNum(c.count) }}</strong>
              </div>
              <div class="bs-bar-track">
                <div class="bs-bar-fill" :style="{ width: barPct(c.count, maxCountry) }" />
              </div>
            </div>
          </div>
          <div v-else-if="showEmptyState" class="bs-empty">当前周期暂无海外地区访问记录</div>
          <div v-else-if="loading && !dataLoaded" class="bs-empty">数据加载中...</div>
        </div>

        <div class="bs-panel">
          <div class="bs-panel-head">
            <strong>设备与系统分布</strong>
            <span class="bs-panel-tag">OS / Brand</span>
          </div>
          <div ref="deviceChartEl" class="bs-chart-sm" />
          <div v-if="osDist.length > 0" class="bs-os-pills">
            <span v-for="o in osDist.slice(0, 6)" :key="o.name" class="bs-os-pill tabular-nums">
              {{ o.name }} <strong>{{ fmtNum(o.count) }}</strong>
            </span>
          </div>
          <div v-if="topBrands.length > 0" class="bs-os-pills" style="margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--bs-border)">
            <span v-for="b in topBrands.slice(0, 6)" :key="'b-' + b.name" class="bs-os-pill tabular-nums">
              {{ b.name }} <strong>{{ fmtNum(b.count) }}</strong>
            </span>
          </div>
          <div v-if="topModels.length > 0" class="bs-os-pills" style="margin-top: 6px">
            <span v-for="m in topModels.slice(0, 4)" :key="'m-' + m.name" class="bs-os-pill tabular-nums">
              {{ m.name }} <strong>{{ fmtNum(m.count) }}</strong>
            </span>
          </div>
        </div>
      </section>

      <!-- 底部三栏：安装器转化漏斗 + 热门应用/短链 + 实时脱敏事件流 -->
      <section class="bs-bot-grid">
        <div class="bs-panel">
          <div class="bs-panel-head">
            <strong>{{ isAppScope ? '全链路安装漏斗（直连 + 安装器）' : '安卓安装器全链路漏斗' }}</strong>
            <span class="bs-panel-tag">{{ installerFunnel.length }} 阶段</span>
          </div>
          <div class="bs-funnel">
            <div v-for="step in installerFunnel" :key="step.event" class="bs-funnel-row">
              <div class="bs-funnel-lbl">{{ step.label }}</div>
              <div class="bs-funnel-track">
                <div
                  :class="['bs-funnel-fill', step.mode === 'direct' ? 'direct' : '']"
                  :style="{ width: barPct(step.count, maxFunnel) }"
                />
              </div>
              <div class="bs-funnel-num tabular-nums">
                {{ fmtNum(step.count) }}
                <span class="bs-funnel-pct">{{ funnelStepPct(step.count) }}</span>
              </div>
            </div>
          </div>
        </div>

        <div class="bs-panel">
          <div class="bs-panel-head">
            <strong>{{ isAppScope ? '版本下载分布 & 推广短链' : '热门分发应用 & 短链排行' }}</strong>
            <div class="bs-mini-tabs">
              <button type="button" :class="{ active: rankTab === 'apps' }" @click="rankTab = 'apps'">
                {{ isAppScope ? '版本' : '应用' }}
              </button>
              <button type="button" :class="{ active: rankTab === 'links' }" @click="rankTab = 'links'">短链</button>
            </div>
          </div>
          <div v-if="rankTab === 'apps' && isAppScope" class="bs-rank-list">
            <div v-for="(v, i) in appVersions.slice(0, 6)" :key="v.id" class="bs-rank-item">
              <span class="bs-rank-no">{{ i + 1 }}</span>
              <div class="bs-rank-info">
                <div class="bs-rank-name mono">v{{ v.version }} <span v-if="v.version_code" class="bs-ver-code">#{{ v.version_code }}</span></div>
                <div class="bs-rank-sub">{{ v.platform }} · {{ v.arch }} · {{ v.channel }}</div>
              </div>
              <div class="bs-rank-val tabular-nums">
                <strong>{{ fmtNum(v.downloads) }}</strong>
                <span>下载</span>
              </div>
            </div>
            <div v-if="appVersions.length === 0 && showEmptyState" class="bs-empty">暂无安装包版本记录</div>
          </div>
          <div v-else-if="rankTab === 'apps'" class="bs-rank-list">
            <div v-for="(a, i) in topApps.slice(0, 6)" :key="a.id" class="bs-rank-item">
              <span class="bs-rank-no">{{ i + 1 }}</span>
              <div class="bs-rank-info">
                <div class="bs-rank-name">{{ a.name }}</div>
                <div class="bs-rank-sub mono">/d/{{ a.slug }}</div>
              </div>
              <div class="bs-rank-val tabular-nums">
                <strong>{{ fmtNum(a.total_downloads) }}</strong>
                <span>下载</span>
              </div>
            </div>
            <div v-if="topApps.length === 0 && showEmptyState" class="bs-empty">暂无应用分发数据</div>
          </div>
          <div v-else class="bs-rank-list">
            <div v-for="(l, i) in topLinks.slice(0, 6)" :key="l.id" class="bs-rank-item">
              <span class="bs-rank-no">{{ i + 1 }}</span>
              <div class="bs-rank-info">
                <div class="bs-rank-name">{{ l.title || l.short_code }}</div>
                <div class="bs-rank-sub mono">/{{ l.short_code }}</div>
              </div>
              <div class="bs-rank-val tabular-nums">
                <strong>{{ fmtNum(l.total_clicks) }}</strong>
                <span>点击</span>
              </div>
            </div>
            <div v-if="topLinks.length === 0 && showEmptyState" class="bs-empty">暂无短链点击数据</div>
          </div>
        </div>

        <div class="bs-panel">
          <div class="bs-panel-head">
            <strong>实时安装与事件流（脱敏展示）</strong>
            <span class="bs-panel-tag">LIVE</span>
          </div>
          <div v-if="combinedFeed.length > 0" class="bs-feed">
            <div v-for="ev in combinedFeed.slice(0, 10)" :key="ev._key" class="bs-feed-row">
              <span class="bs-ev-tag">{{ eventLabel(ev.event_type) }}</span>
              <span class="bs-feed-dev">{{ ev.device || '-' }}</span>
              <span class="bs-feed-ip mono">{{ ev.ip_display }}</span>
              <span class="bs-feed-time mono">{{ shortTime(ev.created_at) }}</span>
            </div>
          </div>
          <div v-else-if="showEmptyState" class="bs-empty">等待实时转化与安装事件...</div>
          <div v-else-if="loading && !dataLoaded" class="bs-empty">数据加载中...</div>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Lock } from '@element-plus/icons-vue'
import * as echarts from 'echarts'

const route = useRoute()
const token = computed(() => String(route.params.token || ''))

const ranges = [
  { val: '24h', label: '24H' },
  { val: '7d', label: '7D' },
  { val: '30d', label: '30D' },
]

const meta = ref<any>(null)
const metaLoaded = ref(false)
const data = ref<any>(null)
const dataLoaded = ref(false)
const loading = ref(false)
const fatalError = ref('')
const loadError = ref('')
const showEmptyState = computed(() => dataLoaded.value && !loading.value && !loadError.value)
const requiresPassword = ref(false)
const unlocked = ref(false)
const passwordInput = ref('')
const storedPassword = ref('')
const unlocking = ref(false)
const unlockError = ref('')
const range = ref('7d')
const rankTab = ref<'apps' | 'links'>('apps')
const isFullscreen = ref(false)
const clockText = ref('')
const countdown = ref(30)

const trendChartEl = ref<HTMLElement | null>(null)
const deviceChartEl = ref<HTMLElement | null>(null)
let trendChart: echarts.ECharts | null = null
let deviceChart: echarts.ECharts | null = null

let reqSeq = 0
let unmounted = false
let pollTimer: ReturnType<typeof setTimeout> | null = null
let clockTimer: ReturnType<typeof setInterval> | null = null

const isAppScope = computed(() => data.value?.scope === 'app' || meta.value?.scope === 'app')
const appInfo = computed(() => data.value?.app || meta.value?.app || null)
const kpis = computed(() => data.value?.kpis || {})
const modeSplit = computed(() => data.value?.install_mode_breakdown || { direct: 0, installer: 0 })
const directPct = computed(() => {
  const d = Number(modeSplit.value.direct || 0)
  const i = Number(modeSplit.value.installer || 0)
  const sum = d + i
  return sum > 0 ? Math.round((d / sum) * 100) : 50
})
const installerPct = computed(() => 100 - directPct.value)
const countries = computed<any[]>(() => data.value?.countries || [])
const osDist = computed<any[]>(() => data.value?.os_dist || [])
const topBrands = computed<any[]>(() => data.value?.top_brands || [])
const topModels = computed<any[]>(() => data.value?.top_models || [])
const topApps = computed<any[]>(() => data.value?.top_apps || [])
const appVersions = computed<any[]>(() => data.value?.app_versions || [])
const topLinks = computed<any[]>(() => data.value?.top_links || [])
const installerFunnel = computed<any[]>(() => data.value?.installer_funnel || [])

function funnelStepPct(val: number) {
  const maxV = maxFunnel.value
  if (!val || maxV <= 0) return '0%'
  return `${Math.round((val / maxV) * 100)}%`
}
const recentInstalls = computed<any[]>(() => data.value?.recent_installs || [])
const recentFeed = computed<any[]>(() => data.value?.recent_feed || [])
const combinedFeed = computed(() => {
  const fromInstalls = recentInstalls.value.map((r: any) => ({
    _key: `inst-${r.id}`,
    event_type: r.event_type,
    device: r.device || r.platform || '-',
    ip_display: r.ip || '-',
    created_at: r.created_at,
  }))
  const fromPixels = recentFeed.value.map((r: any) => ({
    _key: `px-${r.id}`,
    event_type: r.event_type,
    device: r.device || '-',
    ip_display: r.ip_masked || '-',
    created_at: r.created_at,
  }))
  return [...fromInstalls, ...fromPixels]
    .sort((a, b) => new Date(b.created_at || 0).getTime() - new Date(a.created_at || 0).getTime())
    .slice(0, 12)
})
const maxCountry = computed(() => Math.max(1, ...countries.value.map((c) => Number(c.count || 0))))
const maxFunnel = computed(() => Math.max(1, ...installerFunnel.value.map((s) => Number(s.count || 0))))

function fmtNum(v?: number) {
  return Number(v || 0).toLocaleString()
}

function fmtDuration(ms?: number) {
  const v = Number(ms || 0)
  if (v <= 0) return '-'
  if (v < 1000) return `${v}ms`
  return `${(v / 1000).toFixed(1)}s`
}

function barPct(val: number, max: number) {
  if (!val || max <= 0) return '0%'
  return `${Math.max(4, Math.min(100, Math.round((val / max) * 100)))}%`
}

function shortTime(iso?: string) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toTimeString().slice(0, 8)
}

function eventLabel(ev: string) {
  const m: Record<string, string> = {
    PageView: '页面浏览',
    LandingView: '落地页访问',
    Download: '点击下载',
    DirectDownload: '直连下载',
    IOSManifest: 'iOS OTA',
    InstallerDownload: '安装器下载',
    InstallerOpen: '打开安装器',
    InstallerUpdateFound: '检出更新',
    InstallerDownloadStart: '开始下载',
    InstallerDownloadComplete: '下载完成',
    InstallerInstallPrompt: '调起安装',
    InstallerInstallSuccess: '安装成功',
    InstallerLaunchOfficial: '拉起正式版',
    InstallerDeviceProfile: '设备档案',
    InstallerError: '安装异常',
  }
  return m[ev] || ev
}

function updateClock() {
  const now = new Date()
  clockText.value = now.toLocaleString('zh-CN', { hour12: false })
  if (unlocked.value && countdown.value > 0) {
    countdown.value--
  }
}

function clearPoll() {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
}

function scheduleNextPoll() {
  clearPoll()
  if (unmounted || !unlocked.value) return
  const sec = Math.max(5, Number(meta.value?.refresh_interval || 30))
  countdown.value = sec
  pollTimer = setTimeout(() => {
    if (!unmounted && unlocked.value) loadData(true)
  }, sec * 1000)
}

const screenTheme = ref<'dark' | 'light'>(
  localStorage.getItem('lf_screen_theme') === 'light' ? 'light' : 'dark',
)

function toggleScreenTheme() {
  screenTheme.value = screenTheme.value === 'dark' ? 'light' : 'dark'
  localStorage.setItem('lf_screen_theme', screenTheme.value)
  nextTick(() => renderCharts())
}

function renderCharts() {
  const isLight = screenTheme.value === 'light'
  const axisColor = isLight ? 'rgba(9,9,11,0.12)' : 'rgba(255,255,255,0.1)'
  const splitColor = isLight ? 'rgba(9,9,11,0.06)' : 'rgba(255,255,255,0.06)'
  const labelColor = isLight ? '#71717a' : '#71717a'
  const legendColor = isLight ? '#52525b' : '#a1a1aa'
  const tipBg = isLight ? '#ffffff' : '#18181b'
  const tipBorder = isLight ? 'rgba(9,9,11,0.12)' : 'rgba(255,255,255,0.12)'
  const tipText = isLight ? '#09090b' : '#fafafa'
  const primaryLine = isLight ? '#18181b' : '#fafafa'
  const primaryAreaTop = isLight ? 'rgba(24,24,27,0.10)' : 'rgba(250,250,250,0.12)'
  const primaryAreaBot = isLight ? 'rgba(24,24,27,0.00)' : 'rgba(250,250,250,0.00)'

  if (trendChartEl.value) {
    if (!trendChart) trendChart = echarts.init(trendChartEl.value)
    const rows = data.value?.trend || []
    trendChart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        backgroundColor: tipBg,
        borderColor: tipBorder,
        borderWidth: 1,
        textStyle: { color: tipText, fontSize: 12 },
      },
      legend: {
        top: 0,
        right: 4,
        icon: 'roundRect',
        itemWidth: 10,
        itemHeight: 3,
        textStyle: { color: legendColor, fontSize: 11.5 },
      },
      grid: { left: 42, right: 14, top: 34, bottom: 26 },
      xAxis: {
        type: 'category',
        data: rows.map((r: any) => r.label),
        axisLine: { lineStyle: { color: axisColor } },
        axisTick: { show: false },
        axisLabel: { color: labelColor, fontSize: 11 },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: splitColor } },
        axisLabel: { color: labelColor, fontSize: 11 },
      },
      series: isAppScope.value
        ? [
            {
              name: '直连 / 落地页',
              type: 'line',
              smooth: 0.28,
              symbol: 'none',
              lineStyle: { width: 2, color: '#3b82f6' },
              areaStyle: {
                color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                  { offset: 0, color: 'rgba(59,130,246,0.16)' },
                  { offset: 1, color: 'rgba(59,130,246,0.00)' },
                ]),
              },
              data: rows.map((r: any) => r.direct || 0),
            },
            {
              name: '安卓安装器',
              type: 'line',
              smooth: 0.28,
              symbol: 'none',
              lineStyle: { width: 2, color: '#10b981' },
              areaStyle: {
                color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                  { offset: 0, color: 'rgba(16,185,129,0.14)' },
                  { offset: 1, color: 'rgba(16,185,129,0.00)' },
                ]),
              },
              data: rows.map((r: any) => r.installer || 0),
            },
            {
              name: '实装成功',
              type: 'line',
              smooth: 0.28,
              symbol: 'none',
              lineStyle: { width: 1.75, color: primaryLine, type: 'dashed' },
              data: rows.map((r: any) => r.install_success || 0),
            },
          ]
        : [
            {
              name: '点击量',
              type: 'line',
              smooth: 0.28,
              symbol: 'none',
              lineStyle: { width: 2, color: primaryLine },
              areaStyle: {
                color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                  { offset: 0, color: primaryAreaTop },
                  { offset: 1, color: primaryAreaBot },
                ]),
              },
              data: rows.map((r: any) => r.clicks || 0),
            },
            {
              name: '转化事件',
              type: 'line',
              smooth: 0.28,
              symbol: 'none',
              lineStyle: { width: 2, color: '#3b82f6' },
              areaStyle: {
                color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                  { offset: 0, color: 'rgba(59,130,246,0.15)' },
                  { offset: 1, color: 'rgba(59,130,246,0.00)' },
                ]),
              },
              data: rows.map((r: any) => r.conversions || 0),
            },
          ],
    }, true)
  }

  if (deviceChartEl.value) {
    if (!deviceChart) deviceChart = echarts.init(deviceChartEl.value)
    const devs = data.value?.devices || []
    const pieColors = isLight
      ? ['#18181b', '#2563eb', '#059669', '#71717a', '#a1a1aa']
      : ['#fafafa', '#3b82f6', '#10b981', '#71717a', '#3f3f46']
    deviceChart.setOption({
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'item',
        backgroundColor: tipBg,
        borderColor: tipBorder,
        borderWidth: 1,
        textStyle: { color: tipText, fontSize: 12 },
      },
      color: pieColors,
      series: [
        {
          type: 'pie',
          radius: ['56%', '78%'],
          center: ['50%', '50%'],
          itemStyle: {
            borderColor: isLight ? '#ffffff' : '#111216',
            borderWidth: 2,
          },
          label: { color: legendColor, fontSize: 11 },
          data: devs.length > 0 ? devs.map((d: any) => ({ name: d.name, value: d.count })) : [{ name: '暂无数据', value: 1 }],
        },
      ],
    })
  }
}

async function loadMeta() {
  const seq = ++reqSeq
  fatalError.value = ''
  try {
    const resp = await fetch(`/api/screen/${encodeURIComponent(token.value)}/meta`, { cache: 'no-store' })
    const json = await resp.json().catch(() => ({}))
    if (unmounted || seq !== reqSeq) return
    if (!resp.ok || json.code !== 0) {
      fatalError.value = json.message || `HTTP ${resp.status}`
      return
    }
    meta.value = json.data
    requiresPassword.value = !!json.data.requires_password
    metaLoaded.value = true
    const saved = sessionStorage.getItem(`screen_pw_${token.value}`) || ''
    if (!requiresPassword.value) {
      unlocked.value = true
      await loadData(false)
    } else if (saved) {
      // 保留门禁锁态直至首次 /data 凭缓存密码校验通过，避免失效密码闪现主面板
      storedPassword.value = saved
      unlocking.value = true
      try {
        await loadData(false)
        if (!unmounted && !unlocked.value && loadError.value && !unlockError.value) {
          unlockError.value = loadError.value
        }
      } finally {
        if (!unmounted) unlocking.value = false
      }
    }
  } catch (e: any) {
    if (!unmounted && seq === reqSeq) {
      fatalError.value = e?.message || '无法连接大屏服务'
    }
  }
}

async function submitUnlock() {
  if (!passwordInput.value.trim()) {
    unlockError.value = '请输入访问密码'
    return
  }
  unlocking.value = true
  unlockError.value = ''
  try {
    const resp = await fetch(`/api/screen/${encodeURIComponent(token.value)}/unlock`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password: passwordInput.value.trim() }),
    })
    const json = await resp.json().catch(() => ({}))
    if (!resp.ok || json.code !== 0) {
      unlockError.value = json.message || '访问密码错误'
      return
    }
    storedPassword.value = passwordInput.value.trim()
    sessionStorage.setItem(`screen_pw_${token.value}`, storedPassword.value)
    unlocked.value = true
    await loadData(false)
  } catch (e: any) {
    unlockError.value = e?.message || '验证失败'
  } finally {
    unlocking.value = false
  }
}

async function loadData(isPoll: boolean) {
  const seq = ++reqSeq
  clearPoll()
  // 后台 30s 静默轮询不置 loading=true，避免翻转已有数据的空态导致周期性闪烁
  if (!isPoll) {
    loading.value = true
  }
  loadError.value = ''
  try {
    const headers: Record<string, string> = {}
    if (storedPassword.value) headers['X-Screen-Code'] = storedPassword.value
    const qs = new URLSearchParams({ range: range.value })
    if (isPoll) qs.set('poll', '1')
    const resp = await fetch(`/api/screen/${encodeURIComponent(token.value)}/data?${qs.toString()}`, {
      headers,
      cache: 'no-store',
    })
    const json = await resp.json().catch(() => ({}))
    if (unmounted || seq !== reqSeq) return
    if (resp.status === 403 && requiresPassword.value) {
      sessionStorage.removeItem(`screen_pw_${token.value}`)
      storedPassword.value = ''
      unlocked.value = false
      unlockError.value = json.message || '密码已失效，请重新输入'
      return
    }
    if (!resp.ok || json.code !== 0) {
      loadError.value = json.message || `HTTP ${resp.status}`
      return
    }
    data.value = json.data
    dataLoaded.value = true
    unlocked.value = true
    await nextTick()
    if (!unmounted && seq === reqSeq) renderCharts()
  } catch (e: any) {
    if (!unmounted && seq === reqSeq) {
      loadError.value = e?.message || '网络请求失败'
    }
  } finally {
    if (!unmounted && seq === reqSeq) {
      loading.value = false
      if (unlocked.value) scheduleNextPoll()
    }
  }
}

function changeRange(nextRange: string) {
  range.value = nextRange
  loadData(false)
}

function toggleFullscreen() {
  if (!document.fullscreenElement) {
    document.documentElement.requestFullscreen?.()
    isFullscreen.value = true
  } else {
    document.exitFullscreen?.()
    isFullscreen.value = false
  }
}

function onResize() {
  trendChart?.resize()
  deviceChart?.resize()
}

onMounted(() => {
  updateClock()
  clockTimer = setInterval(updateClock, 1000)
  window.addEventListener('resize', onResize)
  loadMeta()
})

onUnmounted(() => {
  unmounted = true
  reqSeq++
  clearPoll()
  if (clockTimer) clearInterval(clockTimer)
  window.removeEventListener('resize', onResize)
  trendChart?.dispose()
  deviceChart?.dispose()
})
</script>

<style scoped lang="scss">
/* ===== Bloomberg Terminal × Linear Carbon 精工数据大屏（彻底去除霓虹/光斑/彩虹条 AI 味）===== */
.bs-root {
  --bs-bg: #09090b;
  --bs-card: #111216;
  --bs-surface: #17181d;
  --bs-surface-2: #1f2027;
  --bs-border: rgba(255, 255, 255, 0.085);
  --bs-border-strong: rgba(255, 255, 255, 0.16);
  --bs-text-strong: #fafafa;
  --bs-text: #d4d4d8;
  --bs-muted: #71717a;
  --bs-subtle: #52525b;
  --bs-pill-active-bg: #fafafa;
  --bs-pill-active-fg: #09090b;
  --bs-bar-primary: #fafafa;
  --bs-bar-direct: #3b82f6;
  --bs-bar-installer: #10b981;
  --bs-track: rgba(255, 255, 255, 0.08);
  --bs-grid-line: rgba(255, 255, 255, 0.024);

  position: relative;
  min-height: 100vh;
  background: var(--bs-bg);
  color: var(--bs-text-strong);
  overflow-x: hidden;
  transition: background-color 0.18s ease, color 0.18s ease;

  &.is-light {
    --bs-bg: #f6f6f7;
    --bs-card: #ffffff;
    --bs-surface: #fafafa;
    --bs-surface-2: #f4f4f5;
    --bs-border: rgba(9, 9, 11, 0.085);
    --bs-border-strong: rgba(9, 9, 11, 0.16);
    --bs-text-strong: #09090b;
    --bs-text: #3f3f46;
    --bs-muted: #71717a;
    --bs-subtle: #a1a1aa;
    --bs-pill-active-bg: #18181b;
    --bs-pill-active-fg: #ffffff;
    --bs-bar-primary: #18181b;
    --bs-bar-direct: #2563eb;
    --bs-bar-installer: #059669;
    --bs-track: rgba(9, 9, 11, 0.08);
    --bs-grid-line: rgba(9, 9, 11, 0.03);
  }
}

.bs-grid-bg {
  position: fixed;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(var(--bs-grid-line) 1px, transparent 1px),
    linear-gradient(90deg, var(--bs-grid-line) 1px, transparent 1px);
  background-size: 48px 48px;
}

.bs-center-box {
  position: relative;
  z-index: 2;
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.bs-auth-card {
  width: 100%;
  max-width: 400px;
  padding: 32px 28px;
  border-radius: 14px;
  background: var(--bs-card);
  border: 1px solid var(--bs-border);
  box-shadow: 0 24px 60px -18px rgba(0, 0, 0, 0.45);
  text-align: center;

  h2 {
    margin: 14px 0 6px;
    font-size: 19px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--bs-text-strong);
  }
}

.bs-lock-badge,
.bs-state-icon {
  width: 44px;
  height: 44px;
  margin: 0 auto;
  border-radius: 11px;
  background: var(--bs-surface-2);
  border: 1px solid var(--bs-border-strong);
  color: var(--bs-text-strong);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  font-weight: 700;
}

.bs-loading-dot {
  width: 28px;
  height: 28px;
  margin: 0 auto;
  border-radius: 999px;
  border: 2px solid var(--bs-border-strong);
  border-top-color: var(--bs-text-strong);
  animation: bs-spin 0.8s linear infinite;
}

@keyframes bs-spin {
  to {
    transform: rotate(360deg);
  }
}

.bs-unlock-btn {
  width: 100%;
  height: 42px;
  margin-top: 12px;
  border: none;
  border-radius: 9px;
  background: var(--bs-pill-active-bg);
  color: var(--bs-pill-active-fg);
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;

  &:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }
}

.bs-muted {
  color: var(--bs-muted);
  font-size: 13px;
  line-height: 1.55;
  margin-bottom: 18px;
}

.bs-err-tip {
  margin-bottom: 12px;
  padding: 8px 10px;
  border-radius: 8px;
  background: rgba(220, 38, 38, 0.12);
  border: 1px solid rgba(220, 38, 38, 0.28);
  color: #f87171;
  font-size: 12.5px;
}

.bs-shell {
  position: relative;
  z-index: 2;
  max-width: 1760px;
  margin: 0 auto;
  padding: 20px 26px 30px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.bs-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 13px 18px;
  border-radius: 12px;
  background: var(--bs-card);
  border: 1px solid var(--bs-border);
}

.bs-brand {
  display: flex;
  align-items: center;
  gap: 12px;

  h1 {
    margin: 0;
    font-size: 17.5px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--bs-text-strong);
  }
}

.bs-app-logo {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  object-fit: cover;
  border: 1px solid var(--bs-border);
  flex-shrink: 0;
}

.bs-title-row {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
}

.bs-scope-pill {
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.04em;
  padding: 2px 7px;
  border-radius: 5px;
  color: var(--bs-text);
  background: var(--bs-surface-2);
  border: 1px solid var(--bs-border);
}

.bs-live-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #10b981;
  font-weight: 600;
  font-size: 10.5px;
  letter-spacing: 0.08em;

  i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: #10b981;
    display: inline-block;
  }
}

.bs-sep {
  color: var(--bs-subtle);
}

.bs-brand-sub {
  margin-top: 2px;
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 11.5px;
  color: var(--bs-muted);
  flex-wrap: wrap;
}

.bs-cn-pill {
  color: var(--bs-muted);
  font-size: 11px;
}

.bs-controls {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.bs-clock {
  font-size: 12px;
  color: var(--bs-text);
  padding: 5px 10px;
  border-radius: 7px;
  background: var(--bs-surface);
  border: 1px solid var(--bs-border);
}

.bs-seg {
  display: inline-flex;
  padding: 2px;
  border-radius: 8px;
  background: var(--bs-surface);
  border: 1px solid var(--bs-border);
}

.bs-seg-btn {
  border: none;
  background: transparent;
  color: var(--bs-muted);
  font-size: 12px;
  font-weight: 500;
  padding: 4px 10px;
  border-radius: 6px;
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease;

  &:hover {
    color: var(--bs-text-strong);
  }

  &.active {
    background: var(--bs-pill-active-bg);
    color: var(--bs-pill-active-fg);
    font-weight: 600;
  }
}

.bs-btn {
  border: 1px solid var(--bs-border);
  background: var(--bs-surface);
  color: var(--bs-text);
  font-size: 12px;
  font-weight: 500;
  padding: 5px 11px;
  border-radius: 7px;
  cursor: pointer;
  transition: border-color 0.14s ease, color 0.14s ease, background-color 0.14s ease;

  &:hover {
    border-color: var(--bs-border-strong);
    background: var(--bs-surface-2);
    color: var(--bs-text-strong);
  }
}

.bs-inline-err {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  border-radius: 10px;
  background: rgba(220, 38, 38, 0.12);
  border: 1px solid rgba(220, 38, 38, 0.3);
  color: #f87171;
  font-size: 13px;
}

/* 顶部一体化无缝发丝线 6 列 KPI 指标带（零彩虹条） */
.bs-kpi-strip {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  background: var(--bs-card);
  border: 1px solid var(--bs-border);
  border-radius: 12px;
  overflow: hidden;
}

@media (max-width: 1360px) {
  .bs-kpi-strip {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .bs-kpi-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

.bs-kpi-cell {
  padding: 16px 18px;
  border-right: 1px solid var(--bs-border);
  border-bottom: 1px solid var(--bs-border);
  margin-right: -1px;
  margin-bottom: -1px;

  .k-label {
    font-size: 12px;
    font-weight: 500;
    color: var(--bs-muted);
  }
  .k-val {
    margin-top: 8px;
    font-size: 26px;
    font-weight: 700;
    letter-spacing: -0.03em;
    color: var(--bs-text-strong);
    line-height: 1.15;
  }
  .k-sub {
    margin-top: 6px;
    font-size: 11.5px;
    color: var(--bs-muted);
  }
}

.bs-split-ribbon {
  display: grid;
  grid-template-columns: auto 1fr auto;
  align-items: center;
  gap: 14px;
  padding: 10px 16px;
  border-radius: 10px;
  background: var(--bs-card);
  border: 1px solid var(--bs-border);

  @media (max-width: 820px) {
    grid-template-columns: 1fr;
    gap: 8px;
  }
}

.bs-split-item {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12px;
  color: var(--bs-text);

  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    &.direct { background: var(--bs-bar-direct); }
    &.installer { background: var(--bs-bar-installer); }
  }

  strong { color: var(--bs-text-strong); font-weight: 600; }
  .pct { color: var(--bs-muted); font-size: 11.5px; }
}

.bs-split-bar {
  height: 6px;
  border-radius: 999px;
  overflow: hidden;
  display: flex;
  background: var(--bs-track);

  .seg {
    height: 100%;
    transition: width 0.35s ease;
    &.direct { background: var(--bs-bar-direct); }
    &.installer { background: var(--bs-bar-installer); }
  }
}

.bs-mid-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr) minmax(0, 0.9fr);
  gap: 14px;
}

.bs-bot-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

@media (max-width: 1180px) {
  .bs-mid-grid,
  .bs-bot-grid {
    grid-template-columns: 1fr;
  }
}

.bs-panel {
  padding: 16px 18px;
  border-radius: 12px;
  background: var(--bs-card);
  border: 1px solid var(--bs-border);
}

.bs-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-bottom: 11px;
  margin-bottom: 13px;
  border-bottom: 1px solid var(--bs-border);

  strong {
    font-size: 13.5px;
    font-weight: 600;
    letter-spacing: -0.01em;
    color: var(--bs-text-strong);
  }
}

.bs-panel-tag {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 10.5px;
  font-weight: 600;
  color: var(--bs-muted);
  background: var(--bs-surface);
  border: 1px solid var(--bs-border);
  padding: 2px 7px;
  border-radius: 5px;
}

.bs-chart-lg {
  width: 100%;
  height: 266px;
}

.bs-chart-sm {
  width: 100%;
  height: 202px;
}

.bs-os-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.bs-os-pill {
  font-size: 11px;
  color: var(--bs-text);
  background: var(--bs-surface);
  border: 1px solid var(--bs-border);
  padding: 3px 8px;
  border-radius: 6px;
}

.bs-bars {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.bs-bar-meta {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--bs-text);
  margin-bottom: 4px;

  strong {
    color: var(--bs-text-strong);
    font-weight: 600;
  }
}

.bs-bar-track {
  height: 5px;
  border-radius: 999px;
  background: var(--bs-track);
  overflow: hidden;
}

.bs-bar-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--bs-bar-primary);
}

.bs-funnel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.bs-funnel-row {
  display: grid;
  grid-template-columns: 104px 1fr 84px;
  align-items: center;
  gap: 10px;
  font-size: 12px;
}

.bs-funnel-lbl {
  color: var(--bs-text);
  white-space: nowrap;
}

.bs-funnel-track {
  height: 6px;
  border-radius: 999px;
  background: var(--bs-track);
  overflow: hidden;
}

.bs-funnel-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--bs-bar-installer);

  &.direct {
    background: var(--bs-bar-direct);
  }
}

.bs-funnel-num {
  text-align: right;
  font-weight: 600;
  color: var(--bs-text-strong);
}

.bs-funnel-pct {
  margin-left: 5px;
  font-size: 10.5px;
  color: var(--bs-muted);
  font-weight: 500;
}

.bs-ver-code {
  font-size: 11px;
  color: var(--bs-muted);
  font-weight: 500;
}

.bs-mini-tabs {
  display: inline-flex;
  padding: 2px;
  border-radius: 7px;
  background: var(--bs-surface);
  border: 1px solid var(--bs-border);
  gap: 2px;

  button {
    border: none;
    background: transparent;
    color: var(--bs-muted);
    font-size: 11px;
    font-weight: 500;
    padding: 2px 9px;
    border-radius: 5px;
    cursor: pointer;

    &.active {
      background: var(--bs-pill-active-bg);
      color: var(--bs-pill-active-fg);
      font-weight: 600;
    }
  }
}

.bs-rank-list {
  display: flex;
  flex-direction: column;
}

.bs-rank-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 2px;
  border-bottom: 1px solid var(--bs-border);

  &:last-child {
    border-bottom: none;
  }
}

.bs-rank-no {
  width: 22px;
  height: 22px;
  border-radius: 5px;
  background: var(--bs-surface-2);
  border: 1px solid var(--bs-border);
  color: var(--bs-text-strong);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.bs-rank-info {
  flex: 1;
  min-width: 0;
}

.bs-rank-name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--bs-text-strong);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bs-rank-sub {
  font-size: 11px;
  color: var(--bs-muted);
}

.bs-rank-val {
  text-align: right;
  font-size: 12.5px;
  color: var(--bs-text-strong);
  span {
    margin-left: 3px;
    font-size: 10.5px;
    color: var(--bs-muted);
  }
}

.bs-feed {
  display: flex;
  flex-direction: column;
  max-height: 270px;
  overflow-y: auto;
}

.bs-feed-row {
  display: grid;
  grid-template-columns: auto 1fr auto auto;
  align-items: center;
  gap: 8px;
  padding: 7px 2px;
  border-bottom: 1px solid var(--bs-border);
  font-size: 11.5px;

  &:last-child {
    border-bottom: none;
  }
}

.bs-ev-tag {
  padding: 2px 7px;
  border-radius: 5px;
  background: var(--bs-surface-2);
  border: 1px solid var(--bs-border);
  color: var(--bs-text-strong);
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
}

.bs-feed-dev {
  color: var(--bs-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bs-feed-ip,
.bs-feed-time {
  color: var(--bs-muted);
  font-size: 11px;
}

.bs-empty {
  text-align: center;
  padding: 36px 12px;
  color: var(--bs-muted);
  font-size: 12.5px;
}
</style>
