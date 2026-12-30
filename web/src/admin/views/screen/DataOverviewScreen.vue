<template>
  <div class="page-container">
    <PageHero
      :title="t('screen.title')"
      subtitle="全站与单应用实时运营指标、海外流量分布与公开/密码大屏管理"
      :icon="Monitor"
      accent="cobalt"
    >
      <template #badges>
        <el-tag v-if="overview?.cn_block?.enabled" type="info" effect="plain" size="small">
          已封锁 CN {{ ((overview.cn_block.ipv4_cidrs || 0) + (overview.cn_block.ipv6_cidrs || 0)).toLocaleString() }} 网段
        </el-tag>
      </template>
      <template #actions>
        <el-select
          v-model="selectedAppId"
          size="small"
          style="width: 172px"
          @change="loadOverview"
        >
          <el-option :value="0" label="全部应用（全站）" />
          <el-option
            v-for="a in appList"
            :key="a.id"
            :value="a.id"
            :label="`应用：${a.name}`"
          />
        </el-select>
        <el-radio-group v-model="range" size="small" @change="loadOverview">
          <el-radio-button value="24h">24H</el-radio-button>
          <el-radio-button value="7d">7天</el-radio-button>
          <el-radio-button value="30d">30天</el-radio-button>
        </el-radio-group>
        <el-button size="small" :icon="Refresh" :loading="loading" @click="loadAll">刷新</el-button>
        <el-button size="small" type="primary" :icon="Plus" @click="openCreateShare">
          {{ t('screen.createShare') }}
        </el-button>
      </template>
    </PageHero>

    <div v-if="error" class="error-retry-bar" role="alert">
      <span>{{ error }}</span>
      <el-button size="small" type="danger" plain @click="loadAll">重试</el-button>
    </div>

    <!-- 全量 KPI 一体化无缝指标带（2×4 精工网格） -->
    <div class="metric-strip cols-4 mb-16" v-loading="loading">
      <div class="ov-kpi">
        <div class="ok-k">累计总点击</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.total_clicks) }}</div>
        <div class="ok-s tabular-nums">今日 +{{ fmtNum(kpis.today_clicks) }}</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">周期独立访客</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.unique_visitors) }}</div>
        <div class="ok-s tabular-nums">活跃短链 {{ fmtNum(kpis.active_links) }} / {{ fmtNum(kpis.total_links) }}</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">累计转化事件</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.total_conversions) }}</div>
        <div class="ok-s tabular-nums">今日 +{{ fmtNum(kpis.today_conversions) }}</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">综合转化率</div>
        <div class="ok-v tabular-nums">{{ (kpis.conversion_rate || 0).toFixed(2) }}%</div>
        <div class="ok-s">转化 / 总点击</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">分发应用总数</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.total_apps) }}</div>
        <div class="ok-s">多平台安装包</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">落地页总访问</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.total_app_views) }}</div>
        <div class="ok-s">39 国海外落地页</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">安装包总下载</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.total_app_downloads) }}</div>
        <div class="ok-s tabular-nums">直连日志 {{ fmtNum(kpis.direct_install_events) }} · 独立 IP {{ fmtNum(kpis.unique_install_ips) }}</div>
      </div>
      <div class="ov-kpi">
        <div class="ok-k">安装器实装 / 独立设备</div>
        <div class="ok-v tabular-nums">{{ fmtNum(kpis.installer_success_count) }} / {{ fmtNum(kpis.unique_install_devices) }}</div>
        <div class="ok-s tabular-nums">安装器下载 {{ fmtNum(kpis.installer_downloads) }} · 均耗时 {{ fmtDuration(kpis.avg_install_duration_ms) }}</div>
      </div>
    </div>

    <!-- 中部可视化：趋势 + 国家 + 安装器漏斗 -->
    <div class="ov-charts-grid">
      <div class="card ov-trend-card">
        <div class="card-head">
          <strong>全站流量与转化趋势</strong>
          <span class="hint mono">{{ range.toUpperCase() }}</span>
        </div>
        <div ref="trendEl" class="chart-box-lg" />
      </div>

      <div class="card">
        <div class="card-head">
          <strong>海外国家 / 地区分布</strong>
          <span class="hint">已剔除 CN</span>
        </div>
        <div v-if="countries.length > 0" class="bar-list">
          <div v-for="c in countries.slice(0, 8)" :key="c.name" class="bar-item">
            <div class="bar-top">
              <span class="mono">{{ c.name }}</span>
              <strong class="tabular-nums">{{ fmtNum(c.count) }}</strong>
            </div>
            <div class="bar-track">
              <div class="bar-fill" :style="{ width: barPct(c.count, maxCountry) }" />
            </div>
          </div>
        </div>
        <div v-else-if="showOverviewEmpty" class="empty-inline">当前周期暂无海外地区数据</div>
      </div>
    </div>

    <!-- 设备厂商与热门机型分布（免 AI 离线识别 + Client Hints 实时聚合） -->
    <div v-if="topBrands.length > 0 || topModels.length > 0" class="ov-dual-grid">
      <div class="card">
        <div class="card-head">
          <strong>设备品牌分布（Top 10）</strong>
          <span class="hint">全链路终端识别</span>
        </div>
        <div v-if="topBrands.length > 0" class="bar-list">
          <div v-for="b in topBrands.slice(0, 8)" :key="b.name" class="bar-item">
            <div class="bar-top">
              <span>{{ b.name }}</span>
              <strong class="tabular-nums">{{ fmtNum(b.count) }}</strong>
            </div>
            <div class="bar-track">
              <div class="bar-fill" :style="{ width: barPct(b.count, maxBrand) }" />
            </div>
          </div>
        </div>
        <div v-else class="empty-inline">当前周期暂无已识别厂商记录</div>
      </div>

      <div class="card">
        <div class="card-head">
          <strong>热门终端机型（Top 10）</strong>
          <span class="hint">型号与系列</span>
        </div>
        <div v-if="topModels.length > 0" class="bar-list">
          <div v-for="m in topModels.slice(0, 8)" :key="m.name" class="bar-item">
            <div class="bar-top">
              <span class="ellipsis">{{ m.name }}</span>
              <strong class="tabular-nums">{{ fmtNum(m.count) }}</strong>
            </div>
            <div class="bar-track">
              <div class="bar-fill emerald" :style="{ width: barPct(m.count, maxModel) }" />
            </div>
          </div>
        </div>
        <div v-else class="empty-inline">当前周期暂无已识别机型记录</div>
      </div>
    </div>

    <!-- 底部三栏：安卓安装器漏斗 + 热门应用/短链 + 实时转化动态 -->
    <div class="ov-tri-grid">
      <div class="card">
        <div class="card-head">
          <strong>安卓安装器全链路转化漏斗</strong>
          <span class="hint">7 阶段</span>
        </div>
        <div class="funnel-list">
          <div v-for="step in installerFunnel" :key="step.event" class="funnel-row">
            <span class="f-lbl">{{ step.label }}</span>
            <div class="bar-track">
              <div class="bar-fill emerald" :style="{ width: barPct(step.count, maxFunnel) }" />
            </div>
            <strong class="f-val tabular-nums">{{ fmtNum(step.count) }}</strong>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <strong>热门应用与短链排行</strong>
          <el-radio-group v-model="rankMode" size="small">
            <el-radio-button value="apps">应用</el-radio-button>
            <el-radio-button value="links">短链</el-radio-button>
          </el-radio-group>
        </div>
        <template v-if="rankMode === 'apps'">
          <el-table v-if="topApps.length > 0" :data="topApps" size="small" stripe>
            <el-table-column label="应用" prop="name" min-width="120" show-overflow-tooltip />
            <el-table-column label="下载" prop="total_downloads" width="76" align="right" />
            <el-table-column label="安装器" prop="installer_downloads" width="76" align="right" />
          </el-table>
          <div v-else-if="showOverviewEmpty" class="empty-inline">暂无应用分发数据</div>
        </template>
        <template v-else>
          <el-table v-if="topLinks.length > 0" :data="topLinks" size="small" stripe>
            <el-table-column label="短链" min-width="120" show-overflow-tooltip>
              <template #default="{ row }">{{ row.title || row.short_code }}</template>
            </el-table-column>
            <el-table-column label="点击" prop="total_clicks" width="76" align="right" />
            <el-table-column label="转化" prop="conversions" width="76" align="right" />
          </el-table>
          <div v-else-if="showOverviewEmpty" class="empty-inline">暂无短链点击数据</div>
        </template>
      </div>

      <div class="card">
        <div class="card-head">
          <strong>最近转化与安装动态</strong>
          <span class="hint">实时</span>
        </div>
        <div v-if="recentFeed.length > 0" class="feed-list">
          <div v-for="ev in recentFeed.slice(0, 8)" :key="ev.id" class="feed-row">
            <el-tag size="small" effect="plain">{{ eventLabel(ev.event_type) }}</el-tag>
            <span class="feed-dev ellipsis">{{ ev.device || '-' }}</span>
            <span class="mono hint">{{ ev.ip_masked }}</span>
          </div>
        </div>
        <div v-else-if="showOverviewEmpty" class="empty-inline">暂无实时事件</div>
      </div>
    </div>

    <!-- 全站下载与安装明细流（双轨覆盖：非安装器直连下载 + 安卓安装器全量真机数据） -->
    <div class="card">
      <div class="card-head">
        <div>
          <strong>应用下载与安装明细总览（双轨实时采集）</strong>
          <div class="hint" style="margin-top: 2px">
            未使用安装器自动采集 IP / 归属地 / 运营商 / 系统 / 浏览器；使用安装器自动补齐稳定硬件指纹、内存存储、正式版安装时间与耗时。
          </div>
        </div>
        <div style="display: flex; gap: 8px; align-items: center">
          <el-tag size="small" type="info" effect="plain">直连事件 {{ fmtNum(kpis.direct_install_events) }}</el-tag>
          <el-tag size="small" type="success" effect="plain">安装器事件 {{ fmtNum(kpis.installer_detail_events) }}</el-tag>
        </div>
      </div>
      <el-table v-if="recentInstalls.length > 0" :data="recentInstalls" size="small" border stripe>
        <el-table-column label="应用 / 模式" min-width="155">
          <template #default="{ row }">
            <div style="font-weight: 600">{{ row.app_name || `#${row.app_id}` }}</div>
            <div style="display: flex; gap: 4px; align-items: center; margin-top: 2px">
              <el-tag size="small" :type="row.mode === 'installer' ? 'success' : 'info'" effect="plain">
                {{ row.mode === 'installer' ? '安装器' : '直连/落地页' }}
              </el-tag>
              <span class="hint-xs">{{ eventLabel(row.event_type) }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="IP 与归属地" min-width="170">
          <template #default="{ row }">
            <div class="mono" style="font-size: 12px">{{ row.ip || '-' }}</div>
            <div class="hint-xs ellipsis">{{ [row.country, row.city, row.isp].filter(Boolean).join(' · ') || '-' }}</div>
          </template>
        </el-table-column>
        <el-table-column label="设备与系统" min-width="155">
          <template #default="{ row }">
            <div class="ellipsis" style="font-size: 12px">{{ row.device || '-' }}</div>
            <div class="hint-xs">
              {{ row.platform || '-' }}
              <span v-if="row.network_type"> · {{ row.network_type }}</span>
              <span v-if="row.total_ram_mb"> · {{ (row.total_ram_mb / 1024).toFixed(0) }}G</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="硬件指纹 / 安装耗时" min-width="170">
          <template #default="{ row }">
            <div class="mono hint-xs">{{ row.device_fingerprint ? row.device_fingerprint.slice(0, 16) + '...' : '基础采集' }}</div>
            <div class="hint-xs">
              <span v-if="row.install_duration_ms > 0" style="color: #059669; font-weight: 600">安装 {{ fmtDuration(row.install_duration_ms) }}</span>
              <span v-else-if="row.version">v{{ row.version }}</span>
              <span v-else>-</span>
              <el-tag v-if="row.has_location" size="small" type="success" effect="plain" style="margin-left: 4px">GPS</el-tag>
              <el-tag v-if="row.has_phone" size="small" type="warning" effect="plain" style="margin-left: 4px">号码</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="时间" width="145">
          <template #default="{ row }">
            <span class="mono hint-xs">{{ fmtTime(row.created_at) }}</span>
          </template>
        </el-table-column>
      </el-table>
      <div v-else-if="showOverviewEmpty" class="empty-inline">暂无下载与安装明细，访客打开落地页、直接下载或运行安卓安装器后将在此实时呈现。</div>
    </div>

    <!-- 公开 / 密码数据大屏分享链接管理 -->
    <div class="card">
      <div class="card-head">
        <div>
          <strong>{{ t('screen.shareListTitle') }} ({{ shares.length }})</strong>
          <div class="hint" style="margin-top: 2px">{{ t('screen.shareListHint') }}</div>
        </div>
        <el-button size="small" type="primary" :icon="Plus" @click="openCreateShare">
          {{ t('screen.createShare') }}
        </el-button>
      </div>

      <div v-if="sharesError" class="error-retry-bar" role="alert" style="margin-bottom: 12px">
        <span>大屏分享列表加载失败：{{ sharesError }}</span>
        <el-button size="small" type="danger" plain :loading="sharesLoading" @click="loadShares">重试</el-button>
      </div>

      <el-table v-if="shares.length > 0" :data="shares" size="small" border stripe v-loading="sharesLoading">
        <el-table-column label="大屏名称" min-width="150">
          <template #default="{ row }">
            <div style="font-weight: 600">{{ row.name }}</div>
            <div class="mono hint-xs">{{ shareUrl(row.token) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="数据范围" width="145">
          <template #default="{ row }">
            <el-tag v-if="row.app_id" size="small" type="primary" effect="plain">
              应用 · {{ row.app_name || `#${row.app_id}` }}
            </el-tag>
            <el-tag v-else size="small" type="info" effect="plain">全站数据大屏</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="访问方式" width="135">
          <template #default="{ row }">
            <el-tag v-if="row.access_code" size="small" type="warning" effect="plain">
              密码访问 ({{ row.access_code }})
            </el-tag>
            <el-tag v-else size="small" type="success" effect="plain">公开链接</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="刷新周期" width="88" align="center">
          <template #default="{ row }">{{ row.refresh_interval }}s</template>
        </el-table-column>
        <el-table-column label="累计查看" width="88" align="right" prop="views" />
        <el-table-column label="状态" width="84" align="center">
          <template #default="{ row }">
            <el-switch :model-value="row.is_active" size="small" @change="toggleShareActive(row)" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="275" align="center" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="openScreenWindow(row.token)">打开大屏</el-button>
            <el-button size="small" link @click="copyShareLink(row)">复制链接</el-button>
            <el-button size="small" link @click="openQr(row)">二维码</el-button>
            <el-button size="small" link @click="openEditShare(row)">编辑</el-button>
            <el-popconfirm title="确定删除此数据大屏分享？" @confirm="deleteShare(row.id)">
              <template #reference>
                <el-button size="small" type="danger" link>删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>
      <div v-else-if="sharesLoaded && !sharesLoading && !sharesError" class="empty-inline">尚未创建公开大屏链接，点击右上角「新建大屏链接」即可生成公开或密码访问的全屏数据大屏。</div>
    </div>

    <!-- 新建 / 编辑大屏链接弹窗 -->
    <el-dialog v-model="shareDialogOpen" :title="editingShare ? '编辑数据大屏链接' : '新建数据大屏链接'" width="480px">
      <el-form :model="shareForm" label-width="105px">
        <el-form-item label="大屏范围">
          <el-select v-model="shareForm.app_id" style="width: 100%">
            <el-option :value="0" label="全站数据大屏（聚合全部应用与短链）" />
            <el-option
              v-for="a in appList"
              :key="a.id"
              :value="a.id"
              :label="`单应用专属大屏 · ${a.name} (/d/${a.slug})`"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="大屏名称" required>
          <el-input v-model="shareForm.name" placeholder="例如：海外投放实时大屏" />
        </el-form-item>
        <el-form-item label="访问方式">
          <el-radio-group v-model="shareForm.mode">
            <el-radio-button value="public">公开链接</el-radio-button>
            <el-radio-button value="password">密码访问</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="shareForm.mode === 'password'" label="访问密码" required>
          <el-input v-model="shareForm.access_code" placeholder="设置查看大屏所需密码" clearable />
        </el-form-item>
        <el-form-item label="自动刷新(秒)">
          <el-input-number v-model="shareForm.refresh_interval" :min="5" :max="300" :step="5" />
        </el-form-item>
        <el-form-item label="展示模块">
          <div class="module-checks">
            <el-checkbox v-model="shareForm.show_links">短链与流量</el-checkbox>
            <el-checkbox v-model="shareForm.show_packages">安装包与安装器</el-checkbox>
            <el-checkbox v-model="shareForm.show_pixels">像素转化与事件流</el-checkbox>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="shareDialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="savingShare" @click="submitShare">保存</el-button>
      </template>
    </el-dialog>

    <QrCodeDialog
      v-model="qrOpen"
      :url="qrUrl"
      :title="qrTitle"
      filename="data-screen-qr"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Refresh, Plus, Monitor } from '@element-plus/icons-vue'
import * as echarts from 'echarts'
import http from '@/admin/services/http'
import { useTheme } from '@/admin/composables/useTheme'
import PageHero from '@/admin/components/PageHero.vue'
import QrCodeDialog from '@/admin/components/QrCodeDialog.vue'

const { t } = useI18n()
const { isDark } = useTheme()

const range = ref('7d')
const selectedAppId = ref<number>(0)
const appList = ref<any[]>([])
const loading = ref(false)
const overviewLoaded = ref(false)
const error = ref('')
const overview = ref<any>(null)
const shares = ref<any[]>([])
const sharesLoading = ref(false)
const sharesLoaded = ref(false)
const sharesError = ref('')
const rankMode = ref<'apps' | 'links'>('apps')

const showOverviewEmpty = computed(() => overviewLoaded.value && !loading.value && !error.value)

const trendEl = ref<HTMLElement | null>(null)
let trendChart: echarts.ECharts | null = null
let seq = 0
let sharesSeq = 0
let unmounted = false

const shareDialogOpen = ref(false)
const editingShare = ref<any>(null)
const savingShare = ref(false)
const shareForm = reactive({
  app_id: 0,
  name: '海外实时运营大屏',
  mode: 'public' as 'public' | 'password',
  access_code: '',
  refresh_interval: 30,
  show_links: true,
  show_packages: true,
  show_pixels: true,
})

const qrOpen = ref(false)
const qrUrl = ref('')
const qrTitle = ref('')

const kpis = computed(() => overview.value?.kpis || {})
const countries = computed<any[]>(() => overview.value?.countries || [])
const topBrands = computed<any[]>(() => overview.value?.top_brands || [])
const topModels = computed<any[]>(() => overview.value?.top_models || [])
const topApps = computed<any[]>(() => overview.value?.top_apps || [])
const topLinks = computed<any[]>(() => overview.value?.top_links || [])
const installerFunnel = computed<any[]>(() => overview.value?.installer_funnel || [])
const recentInstalls = computed<any[]>(() => overview.value?.recent_installs || [])
const recentFeed = computed<any[]>(() => overview.value?.recent_feed || [])
const maxCountry = computed(() => Math.max(1, ...countries.value.map((c) => Number(c.count || 0))))
const maxBrand = computed(() => Math.max(1, ...topBrands.value.map((b) => Number(b.count || 0))))
const maxModel = computed(() => Math.max(1, ...topModels.value.map((m) => Number(m.count || 0))))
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

function fmtTime(iso?: string) {
  if (!iso) return '-'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
}

function barPct(val: number, max: number) {
  if (!val || max <= 0) return '0%'
  return `${Math.max(4, Math.min(100, Math.round((val / max) * 100)))}%`
}

function shareUrl(token: string) {
  return `${window.location.origin}/#/screen/${token}`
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

function renderTrend() {
  if (!trendEl.value) return
  if (!trendChart) trendChart = echarts.init(trendEl.value)
  const rows = overview.value?.trend || []
  const isAppScope = overview.value?.scope === 'app'
  const dark = isDark.value
  const primaryLine = dark ? '#f4f4f5' : '#18181b'
  const primaryArea = dark ? 'rgba(244, 244, 245, 0.12)' : 'rgba(24, 24, 27, 0.08)'
  const axisLineColor = dark ? 'rgba(255,255,255,0.14)' : 'rgba(9,9,11,0.1)'
  const splitLineColor = dark ? 'rgba(255,255,255,0.08)' : 'rgba(9,9,11,0.06)'
  const labelColor = dark ? '#a1a1aa' : '#71717a'
  const tooltipBg = dark ? '#27272a' : '#18181b'

  trendChart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: tooltipBg,
      borderColor: 'rgba(255,255,255,0.12)',
      textStyle: { color: '#fafafa', fontSize: 12 },
    },
    legend: {
      top: 0,
      right: 8,
      icon: 'roundRect',
      itemWidth: 10,
      itemHeight: 3,
      textStyle: { color: labelColor, fontSize: 11.5 },
    },
    grid: { left: 42, right: 16, top: 34, bottom: 24 },
    xAxis: {
      type: 'category',
      data: rows.map((r: any) => r.label),
      axisLine: { lineStyle: { color: axisLineColor } },
      axisTick: { show: false },
      axisLabel: { color: labelColor, fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: splitLineColor } },
      axisLabel: { color: labelColor, fontSize: 11 },
    },
    series: isAppScope
      ? [
          {
            name: '直连 / 落地页',
            type: 'line',
            smooth: 0.28,
            symbol: 'none',
            lineStyle: { width: 2, color: primaryLine },
            areaStyle: { color: primaryArea },
            data: rows.map((r: any) => r.direct || 0),
          },
          {
            name: '安卓安装器',
            type: 'line',
            smooth: 0.28,
            symbol: 'none',
            lineStyle: { width: 2, color: '#059669' },
            areaStyle: { color: 'rgba(5, 150, 105, 0.10)' },
            data: rows.map((r: any) => r.installer || 0),
          },
          {
            name: '实装成功',
            type: 'line',
            smooth: 0.28,
            symbol: 'none',
            lineStyle: { width: 1.8, color: '#2563eb', type: 'dashed' },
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
            areaStyle: { color: primaryArea },
            data: rows.map((r: any) => r.clicks || 0),
          },
          {
            name: '转化事件',
            type: 'line',
            smooth: 0.28,
            symbol: 'none',
            lineStyle: { width: 2, color: '#2563eb' },
            areaStyle: { color: 'rgba(37, 99, 235, 0.10)' },
            data: rows.map((r: any) => r.conversions || 0),
          },
        ],
  }, true)
}

watch(isDark, () => {
  if (!unmounted && overview.value) {
    nextTick(() => renderTrend())
  }
})

async function loadApps() {
  try {
    const res: any = await http.get('/admin/packages')
    if (!unmounted) appList.value = res.data?.list || []
  } catch {
    // ignore
  }
}

async function loadOverview() {
  const mySeq = ++seq
  loading.value = true
  error.value = ''
  try {
    const params: Record<string, any> = { range: range.value }
    if (selectedAppId.value > 0) params.app_id = selectedAppId.value
    const res: any = await http.get('/admin/screen/overview', { params })
    if (unmounted || mySeq !== seq) return
    overview.value = res.data
    overviewLoaded.value = true
    await nextTick()
    if (!unmounted && mySeq === seq) renderTrend()
  } catch (e: any) {
    if (!unmounted && mySeq === seq) error.value = e?.message || '加载大屏数据失败'
  } finally {
    if (!unmounted && mySeq === seq) loading.value = false
  }
}

async function loadShares() {
  const mySeq = ++sharesSeq
  sharesLoading.value = true
  sharesError.value = ''
  try {
    const res: any = await http.get('/admin/screen/shares')
    if (unmounted || mySeq !== sharesSeq) return
    shares.value = res.data || []
    sharesLoaded.value = true
  } catch (e: any) {
    if (unmounted || mySeq !== sharesSeq) return
    sharesError.value = e?.message || '加载失败'
  } finally {
    if (!unmounted && mySeq === sharesSeq) sharesLoading.value = false
  }
}

async function loadAll() {
  await Promise.all([loadApps(), loadOverview(), loadShares()])
}

function openCreateShare() {
  editingShare.value = null
  const pickedApp = appList.value.find((a) => a.id === selectedAppId.value)
  Object.assign(shareForm, {
    app_id: selectedAppId.value || 0,
    name: pickedApp ? `${pickedApp.name} · 实时数据大屏` : '海外实时运营大屏',
    mode: 'public',
    access_code: '',
    refresh_interval: 30,
    show_links: true,
    show_packages: true,
    show_pixels: true,
  })
  shareDialogOpen.value = true
}

function openEditShare(row: any) {
  editingShare.value = row
  Object.assign(shareForm, {
    app_id: row.app_id || 0,
    name: row.name,
    mode: row.access_code ? 'password' : 'public',
    access_code: row.access_code || '',
    refresh_interval: row.refresh_interval || 30,
    show_links: row.show_links !== false,
    show_packages: row.show_packages !== false,
    show_pixels: row.show_pixels !== false,
  })
  shareDialogOpen.value = true
}

async function submitShare() {
  if (!shareForm.name.trim()) {
    ElMessage.warning('请填写大屏名称')
    return
  }
  if (shareForm.mode === 'password' && !shareForm.access_code.trim()) {
    ElMessage.warning('请填写访问密码')
    return
  }
  savingShare.value = true
  try {
    const payload: Record<string, any> = {
      name: shareForm.name.trim(),
      access_code: shareForm.mode === 'password' ? shareForm.access_code.trim() : '',
      refresh_interval: shareForm.refresh_interval,
      show_links: shareForm.show_links,
      show_packages: shareForm.show_packages,
      show_pixels: shareForm.show_pixels,
    }
    if (shareForm.app_id > 0) {
      payload.app_id = shareForm.app_id
    } else if (editingShare.value) {
      payload.clear_app_id = true
    }
    if (editingShare.value) {
      await http.put(`/admin/screen/shares/${editingShare.value.id}`, payload)
    } else {
      await http.post('/admin/screen/shares', payload)
    }
    ElMessage.success('已保存大屏分享配置')
    shareDialogOpen.value = false
    await loadShares()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    savingShare.value = false
  }
}

async function toggleShareActive(row: any) {
  try {
    await http.put(`/admin/screen/shares/${row.id}`, { is_active: !row.is_active })
    await loadShares()
  } catch (e: any) {
    ElMessage.error(e?.message || '更新失败')
  }
}

async function deleteShare(id: number) {
  try {
    await http.delete(`/admin/screen/shares/${id}`)
    ElMessage.success('已删除')
    await loadShares()
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  }
}

function openScreenWindow(token: string) {
  window.open(shareUrl(token), '_blank', 'noopener')
}

async function copyShareLink(row: any) {
  const url = shareUrl(row.token)
  const text = row.access_code ? `${url}\n访问密码: ${row.access_code}` : url
  await navigator.clipboard?.writeText(text)
  ElMessage.success(row.access_code ? '已复制大屏链接与密码' : '已复制公开大屏链接')
}

function openQr(row: any) {
  qrUrl.value = shareUrl(row.token)
  qrTitle.value = row.name
  qrOpen.value = true
}

function onResize() {
  trendChart?.resize()
}

onMounted(() => {
  window.addEventListener('resize', onResize)
  loadAll()
})

onUnmounted(() => {
  unmounted = true
  seq++
  window.removeEventListener('resize', onResize)
  trendChart?.dispose()
})
</script>

<style scoped lang="scss">
.page-subtitle {
  margin-top: 4px;
  font-size: 13px;
  color: var(--nc-text-secondary);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.ov-kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

@media (max-width: 1100px) {
  .ov-kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

.ov-kpi {
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius);
  padding: 16px 18px;
  box-shadow: var(--nc-shadow);
  transition: border-color 0.15s ease;

  &:hover {
    border-color: var(--nc-border-strong);
  }

  .ok-k { font-size: 12.5px; font-weight: 500; color: var(--nc-text-secondary); }
  .ok-v { margin-top: 8px; font-size: 25px; font-weight: 700; color: var(--nc-text-strong); letter-spacing: -0.025em; }
  .ok-s { margin-top: 4px; font-size: 11.5px; color: var(--nc-text-muted); }
}

.ov-charts-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.7fr) minmax(0, 1fr);
  gap: 20px;
  margin-bottom: 20px;
}

.ov-dual-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px;
  margin-bottom: 20px;
}

.ov-tri-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 20px;
  margin-bottom: 20px;
}

@media (max-width: 1100px) {
  .ov-charts-grid,
  .ov-dual-grid,
  .ov-tri-grid {
    grid-template-columns: 1fr;
  }
}

.card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.chart-box-lg {
  width: 100%;
  height: 270px;
}

.bar-list,
.funnel-list,
.feed-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.bar-top {
  display: flex;
  justify-content: space-between;
  font-size: 12.5px;
  margin-bottom: 4px;
}

.bar-track {
  height: 6px;
  border-radius: 999px;
  background: var(--nc-bg-muted);
  overflow: hidden;
}

.bar-fill {
  height: 100%;
  border-radius: 999px;
  background: #18181b;

  &.emerald {
    background: #059669;
  }
}

.funnel-row {
  display: grid;
  grid-template-columns: 78px 1fr 48px;
  align-items: center;
  gap: 10px;
  font-size: 12.5px;

  .f-lbl { color: var(--nc-text-secondary); }
  .f-val { text-align: right; color: var(--nc-text-strong); }
}

.feed-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  padding: 5px 0;
  border-bottom: 1px dashed var(--nc-border);

  &:last-child { border-bottom: none; }
}

.feed-dev {
  flex: 1;
  color: var(--nc-text);
}

.ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hint { font-size: 12px; color: var(--nc-text-secondary); }
.hint-xs { font-size: 11px; color: var(--nc-text-muted); }
.empty-inline { text-align: center; padding: 28px 12px; color: var(--nc-text-muted); font-size: 13px; }
.module-checks { display: flex; flex-wrap: wrap; gap: 10px; }
</style>
