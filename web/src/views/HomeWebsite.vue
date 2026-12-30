<template>
  <div class="lf-site">
    <!-- ==================== Sticky Precision Header ==================== -->
    <header :class="['site-nav', { 'is-scrolled': scrolled }]">
      <div class="nav-inner">
        <a href="#top" class="nav-brand" @click.prevent="scrollTo('top')">
          <img src="/logo-icon.png" alt="DemoSite" class="nav-logo" />
          <span class="nav-wordmark">
            <strong>Link</strong><span>Flow</span>
          </span>
        </a>

        <nav class="nav-links" aria-label="Primary">
          <a href="#architecture" @click.prevent="scrollTo('architecture')">{{ copy.nav.architecture }}</a>
          <a href="#distribution" @click.prevent="scrollTo('distribution')">{{ copy.nav.distribution }}</a>
          <a href="#global" @click.prevent="scrollTo('global')">{{ copy.nav.global }}</a>
          <a href="#deploy" @click.prevent="scrollTo('deploy')">{{ copy.nav.deploy }}</a>
        </nav>

        <div class="nav-actions">
          <button type="button" class="lang-switch" @click="toggleLang">
            {{ isZh ? 'EN' : '中文' }}
          </button>
          <button type="button" class="nav-cta" @click="goConsole">
            <span>{{ hasToken ? copy.nav.openConsole : copy.nav.signIn }}</span>
            <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.75" width="13" height="13">
              <path d="M3.5 8h9M8.5 4l4 4-4 4" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>
        </div>
      </div>
    </header>

    <!-- ==================== Section 1: Obsidian Architectural Hero ==================== -->
    <section id="top" class="hero-stage">
      <div class="hero-grid-bg" aria-hidden="true" />
      <div class="hero-fold-accent" aria-hidden="true" />

      <div class="container hero-layout">
        <div class="hero-copy">
          <div class="hero-eyebrow">
            <span class="pulse-dot" />
            <span class="mono">{{ copy.hero.eyebrow }}</span>
          </div>

          <h1 class="hero-title">
            <span class="line-primary">{{ copy.hero.titleLine1 }}</span>
            <span class="line-muted">{{ copy.hero.titleLine2 }}</span>
          </h1>

          <p class="hero-desc">{{ copy.hero.desc }}</p>

          <div class="hero-cta-row">
            <button type="button" class="btn-solid-light" @click="goConsole">
              <span>{{ hasToken ? copy.hero.primaryAuthed : copy.hero.primaryGuest }}</span>
              <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" width="14" height="14">
                <path d="M3.5 8h9M8.5 4l4 4-4 4" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </button>
            <button type="button" class="btn-outline-dark" @click="scrollTo('architecture')">
              {{ copy.hero.secondary }}
            </button>
          </div>
        </div>

        <!-- Interactive Console Preview Workbench -->
        <div class="hero-workbench">
          <div class="wb-chrome">
            <div class="wb-dots">
              <span /><span /><span />
            </div>
            <div class="wb-tabs" role="tablist">
              <button
                v-for="tab in previewTabs"
                :key="tab.key"
                type="button"
                role="tab"
                :aria-selected="activePreview === tab.key"
                :class="['wb-tab', { active: activePreview === tab.key }]"
                @click="activePreview = tab.key"
              >
                {{ tab.label }}
              </button>
            </div>
            <span class="wb-status mono">LIVE · TLS</span>
          </div>

          <!-- Preview Panel A: Smart Routing & Cloak -->
          <div v-if="activePreview === 'routing'" class="wb-body">
            <div class="wb-kpi-row">
              <div class="wb-kpi">
                <span class="k-label">{{ isZh ? '实时分流延迟' : 'Edge Decision' }}</span>
                <strong class="k-val mono tabular-nums">8.4<small>ms</small></strong>
              </div>
              <div class="wb-kpi">
                <span class="k-label">{{ isZh ? '活跃分流规则' : 'Active Routes' }}</span>
                <strong class="k-val mono tabular-nums">142</strong>
              </div>
              <div class="wb-kpi">
                <span class="k-label">{{ isZh ? '大陆 IP 拦截' : 'CN Shield' }}</span>
                <strong class="k-val mono text-blue">403</strong>
              </div>
            </div>

            <div class="wb-rule-stack">
              <div class="wb-rule-row">
                <span class="r-badge green">OFFER</span>
                <div class="r-main">
                  <div class="r-title mono">/go/sea-release · US / SG / JP</div>
                  <div class="r-sub">{{ isZh ? '住宅 ISP · 移动端 iOS / Android → 目标落地页' : 'Residential ISP · Mobile → Target Landing' }}</div>
                </div>
                <span class="r-metric mono tabular-nums">94.2%</span>
              </div>
              <div class="wb-rule-row">
                <span class="r-badge blue">INSTALL</span>
                <div class="r-main">
                  <div class="r-title mono">/d/pulse-app · 39 Locales Auto</div>
                  <div class="r-sub">{{ isZh ? '识别设备平台自动下发 APK 安装器或 iOS OTA' : 'Auto-detects platform for Android Stub or iOS OTA' }}</div>
                </div>
                <span class="r-metric mono tabular-nums">4,824</span>
              </div>
              <div class="wb-rule-row">
                <span class="r-badge red">SHIELD</span>
                <div class="r-main">
                  <div class="r-title mono">CN CIDR · DataCenter / Bot</div>
                  <div class="r-sub">{{ isZh ? '根级 CIDR 路由拦截 + 斗篷安全页分流' : 'Root CIDR block + Cloak safe-page routing' }}</div>
                </div>
                <span class="r-metric mono tabular-nums">BLOCKED</span>
              </div>
            </div>
          </div>

          <!-- Preview Panel B: Android Stub Installer & Cloud Policy -->
          <div v-else-if="activePreview === 'installer'" class="wb-body">
            <div class="wb-installer-grid">
              <div class="wb-policy-col">
                <div class="wb-col-title">{{ isZh ? '云端实时管控策略' : 'Cloud Live Policy' }}</div>
                <div v-for="item in policyPreview" :key="item.label" class="wb-toggle-row">
                  <span>{{ item.label }}</span>
                  <span :class="['wb-pill', item.on ? 'is-on' : '']">{{ item.on ? 'ON' : 'OFF' }}</span>
                </div>
              </div>
              <div class="wb-phone-card">
                <div class="phone-top">
                  <div class="phone-app-ic">P</div>
                  <div>
                    <div class="phone-title">{{ isZh ? '发现新版本' : 'Update Ready' }}</div>
                    <div class="phone-sub mono">v2.4.0 (#20400) · 28.4 MB</div>
                  </div>
                </div>
                <div class="phone-badges">
                  <span class="pb-red">{{ isZh ? '强制更新' : 'Mandatory' }}</span>
                  <span class="pb-green">✓ SHA-256</span>
                </div>
                <div class="phone-progress">
                  <div class="pp-bar"><span style="width: 78%" /></div>
                  <span class="mono">78%</span>
                </div>
                <div class="phone-cta">{{ isZh ? '下载并校验安装正式版' : 'Verify & Install Release' }}</div>
              </div>
            </div>
          </div>

          <!-- Preview Panel C: Real-Time Big Screen -->
          <div v-else class="wb-body">
            <div class="wb-kpi-row">
              <div class="wb-kpi">
                <span class="k-label">{{ isZh ? '24h 活跃点击' : '24h Traffic' }}</span>
                <strong class="k-val mono tabular-nums">128.4k</strong>
              </div>
              <div class="wb-kpi">
                <span class="k-label">{{ isZh ? '正式版完成安装' : 'Verified Installs' }}</span>
                <strong class="k-val mono tabular-nums text-emerald">34,912</strong>
              </div>
              <div class="wb-kpi">
                <span class="k-label">{{ isZh ? '转化完成率' : 'Install Rate' }}</span>
                <strong class="k-val mono tabular-nums">27.2%</strong>
              </div>
            </div>

            <div class="wb-spark-box">
              <div class="spark-head">
                <span>{{ isZh ? '全站 / 单应用双轨安装趋势' : 'Global & App-Level Dual-Track Funnel' }}</span>
                <span class="mono text-blue">DIRECT + INSTALLER</span>
              </div>
              <svg viewBox="0 0 420 92" class="spark-svg" preserveAspectRatio="none">
                <defs>
                  <linearGradient id="lf-spark-fill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stop-color="#3B82F6" stop-opacity="0.34" />
                    <stop offset="100%" stop-color="#3B82F6" stop-opacity="0" />
                  </linearGradient>
                </defs>
                <path
                  d="M0 78 L35 66 L70 70 L105 52 L140 58 L175 40 L210 44 L245 28 L280 34 L315 20 L350 24 L385 12 L420 16 L420 92 L0 92 Z"
                  fill="url(#lf-spark-fill)"
                />
                <path
                  d="M0 78 L35 66 L70 70 L105 52 L140 58 L175 40 L210 44 L245 28 L280 34 L315 20 L350 24 L385 12 L420 16"
                  fill="none"
                  stroke="#3B82F6"
                  stroke-width="2"
                />
                <path
                  d="M0 84 L35 76 L70 78 L105 68 L140 72 L175 58 L210 62 L245 48 L280 54 L315 40 L350 45 L385 33 L420 36"
                  fill="none"
                  stroke="#10B981"
                  stroke-width="1.6"
                  stroke-dasharray="4 3"
                />
              </svg>
            </div>
          </div>
        </div>
      </div>

      <!-- Bottom Precision Metric Strip -->
      <div class="container">
        <div class="hero-spec-strip">
          <div v-for="spec in copy.specs" :key="spec.num" class="spec-cell">
            <strong class="spec-num mono tabular-nums">{{ spec.num }}</strong>
            <span class="spec-label">{{ spec.label }}</span>
          </div>
        </div>
      </div>
    </section>

    <!-- ==================== Section 2: Swiss Bento Architecture (Alabaster) ==================== -->
    <section id="architecture" class="band-alabaster">
      <div class="container">
        <div class="section-intro">
          <span class="sec-kicker mono">01 / ARCHITECTURE</span>
          <h2>{{ copy.bento.heading }}</h2>
          <p>{{ copy.bento.sub }}</p>
        </div>

        <div class="bento-grid">
          <!-- Wide 7-col: App Distribution & Stub Installer -->
          <article id="distribution" class="bento-card span-7">
            <div class="bento-head">
              <span class="bento-index mono">01</span>
              <span class="bento-chip">{{ copy.bento.c1Tag }}</span>
            </div>
            <h3>{{ copy.bento.c1Title }}</h3>
            <p>{{ copy.bento.c1Desc }}</p>

            <div class="bento-matrix">
              <div class="bm-item">
                <span class="bm-k mono">APK / IPA / DMG</span>
                <span class="bm-v">{{ isZh ? '自动解析包名、版本号与图标，支持本地 / S3 / R2 / 外链镜像' : 'Auto-parses bundle ID, version & icon across Local, S3, R2 or CDN' }}</span>
              </div>
              <div class="bm-item">
                <span class="bm-k mono">V1 + V2 SIGNING</span>
                <span class="bm-v">{{ isZh ? '实时生成轻量安卓安装器，云端开关即时生效无需重新打包' : 'Real-time signed Android stub installer with live cloud policy toggles' }}</span>
              </div>
              <div class="bm-item">
                <span class="bm-k mono">DUAL-TRACK TELEMETRY</span>
                <span class="bm-v">{{ isZh ? '直链下载与安装器双轨全量采集，稳定硬件指纹 + 完整耗时漏斗' : 'Dual-track direct & installer telemetry with hardware fingerprint & funnel' }}</span>
              </div>
            </div>
          </article>

          <!-- 5-col: Cloaking & Traffic Intelligence -->
          <article class="bento-card span-5">
            <div class="bento-head">
              <span class="bento-index mono">02</span>
              <span class="bento-chip">{{ copy.bento.c2Tag }}</span>
            </div>
            <h3>{{ copy.bento.c2Title }}</h3>
            <p>{{ copy.bento.c2Desc }}</p>

            <div class="pipeline-visual">
              <div class="pipe-node">
                <span class="pn-step mono">IN</span>
                <span>{{ isZh ? 'GeoIP · ASN · 运营商 · 设备指纹' : 'GeoIP · ASN · Carrier · Fingerprint' }}</span>
              </div>
              <div class="pipe-connector" />
              <div class="pipe-node is-accent">
                <span class="pn-step mono">RULE</span>
                <span>{{ isZh ? '多条件组合斗篷策略 + 黑白名单' : 'Composite Cloak Policy + Allow/Blocklist' }}</span>
              </div>
              <div class="pipe-connector" />
              <div class="pipe-node">
                <span class="pn-step mono">OUT</span>
                <span>{{ isZh ? '正常放行 / 安全页 / 重定向 / 403 拦截' : 'Offer / Safe Page / Redirect / 403 Block' }}</span>
              </div>
            </div>
          </article>

          <!-- 5-col: Global & App-Level Live Screen -->
          <article class="bento-card span-5 is-dark-card">
            <div class="bento-head">
              <span class="bento-index mono">03</span>
              <span class="bento-chip dark">{{ copy.bento.c3Tag }}</span>
            </div>
            <h3>{{ copy.bento.c3Title }}</h3>
            <p>{{ copy.bento.c3Desc }}</p>

            <div class="screen-pills">
              <span>{{ isZh ? '全站实时总览' : 'Global Live Overview' }}</span>
              <span>{{ isZh ? '单应用数据严格隔离' : 'Strict App Isolation' }}</span>
              <span>{{ isZh ? '公开 / 密码独立链接' : 'Public / Password Links' }}</span>
              <span>{{ isZh ? '公网 PII 自动脱敏' : 'Automatic PII Masking' }}</span>
            </div>
          </article>

          <!-- 7-col: Built-in Pixel & Attribution -->
          <article class="bento-card span-7">
            <div class="bento-head">
              <span class="bento-index mono">04</span>
              <span class="bento-chip">{{ copy.bento.c4Tag }}</span>
            </div>
            <h3>{{ copy.bento.c4Title }}</h3>
            <p>{{ copy.bento.c4Desc }}</p>

            <div class="attr-strip">
              <div class="attr-col">
                <span class="mono attr-label">CLICK → LANDING</span>
                <strong>{{ isZh ? '自动继承追踪参数' : 'Auto UTM & Click ID' }}</strong>
              </div>
              <div class="attr-col">
                <span class="mono attr-label">INSTALLER → INSTALL</span>
                <strong>{{ isZh ? '六阶段转化事件上报' : '6-Stage Install Funnel' }}</strong>
              </div>
              <div class="attr-col">
                <span class="mono attr-label">EXPORT & AUDIT</span>
                <strong>{{ isZh ? '防注入 CSV 全量导出' : 'Safe CSV Full Export' }}</strong>
              </div>
            </div>
          </article>
        </div>
      </div>
    </section>

    <!-- ==================== Section 3: 39 Overseas Locales & Root CN Shield ==================== -->
    <section id="global" class="band-obsidian">
      <div class="container">
        <div class="global-grid">
          <div class="global-left">
            <span class="sec-kicker mono dark">02 / GLOBAL READY</span>
            <h2>{{ copy.global.heading }}</h2>
            <p>{{ copy.global.sub }}</p>

            <div class="region-tabs">
              <button
                v-for="reg in regions"
                :key="reg.key"
                type="button"
                :class="['reg-btn', { active: activeRegion === reg.key }]"
                @click="activeRegion = reg.key"
              >
                {{ isZh ? reg.zh : reg.en }}
              </button>
            </div>

            <div class="locale-pills">
              <div v-for="loc in activeLocales" :key="loc.code" class="locale-chip">
                <span class="lc-native">{{ loc.native }}</span>
                <span class="lc-code mono">{{ loc.code }}</span>
                <span v-if="loc.rtl" class="lc-rtl mono">RTL</span>
              </div>
            </div>
          </div>

          <div class="shield-panel">
            <div class="shield-top">
              <span class="shield-badge mono">ROOT GEO-ISOLATION</span>
              <span class="shield-code mono">HTTP 403</span>
            </div>
            <h3>{{ copy.global.shieldTitle }}</h3>
            <p>{{ copy.global.shieldDesc }}</p>

            <div class="shield-stats">
              <div>
                <strong class="mono tabular-nums">4,135</strong>
                <span>{{ isZh ? '合并 IPv4 网段' : 'Merged IPv4 CIDRs' }}</span>
              </div>
              <div>
                <strong class="mono tabular-nums">2,035</strong>
                <span>{{ isZh ? '合并 IPv6 网段' : 'Merged IPv6 CIDRs' }}</span>
              </div>
              <div>
                <strong class="mono tabular-nums">O(log N)</strong>
                <span>{{ isZh ? '内存二分零外部依赖' : 'In-Memory Zero Latency' }}</span>
              </div>
            </div>

            <div class="shield-routes mono">
              <span>/go/:code</span>
              <span>/d/:slug</span>
              <span>/api/v1/update</span>
              <span>/s/:token</span>
              <span>/p/collect</span>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- ==================== Section 4: Self-Hosted Deployment ==================== -->
    <section id="deploy" class="band-white">
      <div class="container">
        <div class="section-intro">
          <span class="sec-kicker mono">03 / SELF-HOSTED ARCHITECTURE</span>
          <h2>{{ copy.deploy.heading }}</h2>
          <p>{{ copy.deploy.sub }}</p>
        </div>

        <div class="steps-strip">
          <div v-for="step in copy.deploy.steps" :key="step.num" class="step-card">
            <span class="step-num mono">{{ step.num }}</span>
            <h3>{{ step.title }}</h3>
            <p>{{ step.desc }}</p>
          </div>
        </div>

        <div class="tech-ribbon mono">
          <span>Go + Gin + GORM</span>
          <span>MySQL / MariaDB</span>
          <span>Vue 3 + TypeScript</span>
          <span>S3 / Cloudflare R2 / OSS</span>
          <span>Persistent JWT Sessions</span>
          <span>Zero External Telemetry</span>
        </div>
      </div>
    </section>

    <!-- ==================== Section 5: Closing CTA & Footer ==================== -->
    <footer class="site-footer">
      <div class="container">
        <div class="closing-cta">
          <div class="cta-left">
            <h2>{{ copy.cta.heading }}</h2>
            <p>{{ copy.cta.sub }}</p>
          </div>
          <div class="cta-right">
            <button type="button" class="btn-solid-light" @click="goConsole">
              <span>{{ hasToken ? copy.nav.openConsole : copy.cta.btn }}</span>
              <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" width="14" height="14">
                <path d="M3.5 8h9M8.5 4l4 4-4 4" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </button>
          </div>
        </div>

        <div class="footer-bottom">
          <div class="fb-brand">
            <img src="/logo-icon.png" alt="DemoSite" class="fb-logo" />
            <span class="fb-name">DemoSite</span>
            <span class="fb-sep">·</span>
            <span class="fb-tag">{{ isZh ? '海外智能链接分流与多端应用分发平台' : 'Global Smart Routing & Multi-Platform App Distribution' }}</span>
          </div>
          <div class="fb-links">
            <a href="#architecture" @click.prevent="scrollTo('architecture')">{{ copy.nav.architecture }}</a>
            <a href="#distribution" @click.prevent="scrollTo('distribution')">{{ copy.nav.distribution }}</a>
            <a href="#global" @click.prevent="scrollTo('global')">{{ copy.nav.global }}</a>
            <a href="#/login" @click.prevent="goConsole">{{ hasToken ? copy.nav.openConsole : copy.nav.signIn }}</a>
          </div>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'

const router = useRouter()
const { locale } = useI18n()

const isZh = computed(() => locale.value === 'zh-CN')
const hasToken = computed(() => Boolean(localStorage.getItem('token')))
const scrolled = ref(false)
const activePreview = ref<'routing' | 'installer' | 'screen'>('routing')
const activeRegion = ref<'apac' | 'euam' | 'mena' | 'latam'>('apac')

function toggleLang() {
  const next = isZh.value ? 'en' : 'zh-CN'
  locale.value = next
  localStorage.setItem('locale', next)
}

function goConsole() {
  router.push(hasToken.value ? '/dashboard' : '/login')
}

function scrollTo(id: string) {
  const el = document.getElementById(id)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
}

const previewTabs = computed(() =>
  isZh.value
    ? [
        { key: 'routing' as const, label: '智能分流' },
        { key: 'installer' as const, label: '安卓安装器' },
        { key: 'screen' as const, label: '实时大屏' },
      ]
    : [
        { key: 'routing' as const, label: 'Smart Routing' },
        { key: 'installer' as const, label: 'Android Stub' },
        { key: 'screen' as const, label: 'Live Screen' },
      ],
)

const policyPreview = computed(() =>
  isZh.value
    ? [
        { label: '启动自动弹出更新弹窗', on: true },
        { label: '强制更新（不可跳过）', on: true },
        { label: 'SHA-256 完整性校验', on: true },
        { label: '稳定硬件指纹与安装耗时', on: true },
        { label: '39 国语言随系统自动切换', on: true },
      ]
    : [
        { label: 'Auto Update Prompt on Launch', on: true },
        { label: 'Mandatory Force Update', on: true },
        { label: 'SHA-256 Integrity Check', on: true },
        { label: 'Hardware Fingerprint & Timing', on: true },
        { label: '39-Locale Auto Language Match', on: true },
      ],
)

const regions = [
  { key: 'apac' as const, zh: '亚太地区', en: 'APAC' },
  { key: 'euam' as const, zh: '欧洲与北美', en: 'Europe & NA' },
  { key: 'mena' as const, zh: '中东 · RTL', en: 'MENA · RTL' },
  { key: 'latam' as const, zh: '拉丁美洲', en: 'LATAM' },
]

const localeMap: Record<'apac' | 'euam' | 'mena' | 'latam', Array<{ native: string; code: string; rtl?: boolean }>> = {
  apac: [
    { native: '繁體中文', code: 'zh-TW' },
    { native: '日本語', code: 'ja' },
    { native: '한국어', code: 'ko' },
    { native: 'ไทย', code: 'th' },
    { native: 'Tiếng Việt', code: 'vi' },
    { native: 'Bahasa Indonesia', code: 'id' },
    { native: 'Bahasa Melayu', code: 'ms' },
    { native: 'Filipino', code: 'fil' },
    { native: 'हिन्दी', code: 'hi' },
    { native: 'বাংলা', code: 'bn' },
    { native: 'မြန်မာ', code: 'my' },
    { native: 'ខ្មែរ', code: 'km' },
  ],
  euam: [
    { native: 'English', code: 'en' },
    { native: 'Deutsch', code: 'de' },
    { native: 'Français', code: 'fr' },
    { native: 'Italiano', code: 'it' },
    { native: 'Nederlands', code: 'nl' },
    { native: 'Polski', code: 'pl' },
    { native: 'Русский', code: 'ru' },
    { native: 'Українська', code: 'uk' },
    { native: 'Türkçe', code: 'tr' },
    { native: 'Svenska', code: 'sv' },
    { native: 'Čeština', code: 'cs' },
    { native: 'Ελληνικά', code: 'el' },
  ],
  mena: [
    { native: 'العربية', code: 'ar', rtl: true },
    { native: 'فارسی', code: 'fa', rtl: true },
    { native: 'עברית', code: 'he', rtl: true },
    { native: 'اردو', code: 'ur', rtl: true },
    { native: 'Türkçe', code: 'tr' },
    { native: 'English (MEA)', code: 'en' },
  ],
  latam: [
    { native: 'Español', code: 'es' },
    { native: 'Português (BR)', code: 'pt' },
    { native: 'Français', code: 'fr' },
    { native: 'English', code: 'en' },
  ],
}

const activeLocales = computed(() => localeMap[activeRegion.value])

const copy = computed(() =>
  isZh.value
    ? {
        nav: {
          architecture: '产品架构',
          distribution: '分发引擎',
          global: '全球覆盖',
          deploy: '私有部署',
          signIn: '登录控制台',
          openConsole: '进入控制台',
        },
        hero: {
          eyebrow: 'DEMOSITE · GLOBAL ROUTING & APP DISTRIBUTION',
          titleLine1: '掌控全球每一条链接',
          titleLine2: '与每一次安装转化。',
          desc: '面向海外业务团队打造的一体化智能分流与多端应用分发基础设施。融合毫秒级斗篷风控、39 国多语言下载页、云端管控安卓安装器与全站/应用级实时数据大屏。',
          primaryGuest: '登录管理控制台',
          primaryAuthed: '进入管理控制台',
          secondary: '探索系统架构',
        },
        specs: [
          { num: '39', label: '内置海外国家/地区语言（含 4 语种原生 RTL）' },
          { num: '< 12ms', label: '本地内存 CIDR + GeoIP 毫秒级分流判定' },
          { num: 'V1 + V2', label: '实时生成签名安卓安装器，云端策略即时生效' },
          { num: '100%', label: '自有服务器独立部署，数据与密钥完全自主掌控' },
        ],
        bento: {
          heading: '将分流、分发、安装器与归因，收拢进同一套工程底座。',
          sub: '告别多套后台来回跳转，所有应用资产、版本发布、像素转化与实时大屏均在统一工作台内闭环流转。',
          c1Tag: 'APP DISTRIBUTION',
          c1Title: '多平台安装包托管 & 云端管控安卓安装器',
          c1Desc: '上传正式版安装包即可自动识别元数据并生成 39 国多语言落地页；安卓端支持实时构建轻量安装器 APK，弹窗更新、强制升级、校验与采集开关均由云端实时下发。',
          c2Tag: 'TRAFFIC INTELLIGENCE',
          c2Title: '智能分流与斗篷风控引擎',
          c2Desc: '基于 GeoIP、ASN、运营商分类与 AI 设备指纹，精准区分真实自然流量与机房爬虫，灵活组合分流权重与黑白名单策略。',
          c3Tag: 'LIVE TELEMETRY',
          c3Title: '全站与应用级实时数据大屏',
          c3Desc: '支持一键生成公开或密码保护的独立实时大屏链接，既可全局监控，也可为单个应用输出严格隔离的专属投放战报。',
          c4Tag: 'NATIVE ATTRIBUTION',
          c4Title: '原生像素归因与全链路转化追踪',
          c4Desc: '无需外接第三方跳转，在应用工作台内一键绑定像素任务与追踪短链，精准串联点击、落地页、安装器启动到正式版安装完成的每一步。',
        },
        global: {
          heading: '生而面向海外市场，内置 39 国语言与根级地域隔离。',
          sub: '下载落地页与安卓安装器均支持随终端系统语言自动匹配，并提供原生阿拉伯语、波斯语、希伯来语、乌尔都语 RTL 镜像排版。',
          shieldTitle: '中国大陆 IP 根级路由拦截',
          shieldDesc: '从 HTTP 路由层内置完整合并 IPv4 / IPv6 网段表，短链跳转、下载落地页、OTA 更新接口、像素上报与公开大屏全出口统一返回 HTTP 403，无须依赖第三方 WAF。',
        },
        deploy: {
          heading: '极简私有化架构，5 分钟上线全栈分发节点。',
          sub: '单二进制 Go 后端搭配 MySQL 与可选 S3 / R2 / OSS 对象存储，内置持久会话密钥，重启服务管理员登录态无缝保持。',
          steps: [
            {
              num: '01',
              title: '单文件启动与向导初始化',
              desc: '上传单二进制或镜像运行，首次访问通过可视化安装向导完成数据库建表与管理员初始化。',
            },
            {
              num: '02',
              title: '接入域名、GeoIP 与对象存储',
              desc: '在系统设置内配置自有短链域名、S3 / R2 / OSS 存储桶及多源 GeoIP 解析，支持一键连通性测试。',
            },
            {
              num: '03',
              title: '发布应用、下发策略与实时监控',
              desc: '上传安装包并生成多语言落地页或安卓安装器，通过应用专属实时大屏掌控每一次海外安装转化。',
            },
          ],
        },
        cta: {
          heading: '准备好统一管理您的全球分发链路了吗？',
          sub: '立即进入 DemoSite 控制台，体验完整的多端分发工作台与实时数据大屏。',
          btn: '登录 DemoSite 控制台',
        },
      }
    : {
        nav: {
          architecture: 'Architecture',
          distribution: 'Distribution',
          global: 'Global',
          deploy: 'Self-Host',
          signIn: 'Sign In',
          openConsole: 'Open Console',
        },
        hero: {
          eyebrow: 'DEMOSITE · GLOBAL ROUTING & APP DISTRIBUTION',
          titleLine1: 'Command every link',
          titleLine2: 'and every global install.',
          desc: 'Unified smart routing and multi-platform app distribution built for international growth teams. Combining millisecond cloaking, 39-locale landing pages, cloud-controlled Android stub installers, and live analytics screens.',
          primaryGuest: 'Sign In to Console',
          primaryAuthed: 'Open Console',
          secondary: 'Explore Architecture',
        },
        specs: [
          { num: '39', label: 'Overseas Locales Built-In (with 4 Native RTL Languages)' },
          { num: '< 12ms', label: 'In-Memory CIDR & GeoIP Routing Decision Latency' },
          { num: 'V1 + V2', label: 'On-the-Fly Signed Android Stub with Live Cloud Policy' },
          { num: '100%', label: 'Self-Hosted Ownership — Full Data & Key Sovereignty' },
        ],
        bento: {
          heading: 'Routing, distribution, installer & attribution in one precision engine.',
          sub: 'Eliminate tool sprawl. Manage releases, short links, pixel attribution, and live big screens inside a single unified workspace.',
          c1Tag: 'APP DISTRIBUTION',
          c1Title: 'Multi-Platform Hosting & Cloud-Controlled Android Installer',
          c1Desc: 'Upload release binaries with automatic metadata extraction and 39-locale landing pages. Build signed Android stub APKs on demand with instant cloud toggles for force updates, SHA-256 verification, and telemetry.',
          c2Tag: 'TRAFFIC INTELLIGENCE',
          c2Title: 'Smart Routing & Cloaking Defense',
          c2Desc: 'Combine GeoIP, ASN, carrier classification, and AI device fingerprints to separate organic users from datacenter crawlers with composite rule pipelines.',
          c3Tag: 'LIVE TELEMETRY',
          c3Title: 'Global & App-Level Live Big Screens',
          c3Desc: 'Share real-time operations screens via public or password-protected links—scoped globally or strictly isolated to a single app with automatic PII masking.',
          c4Tag: 'NATIVE ATTRIBUTION',
          c4Title: 'Built-In Pixel Attribution & Funnel Tracking',
          c4Desc: 'Bind pixel tasks and campaign short links directly inside each app workspace to trace every click through landing, stub launch, and verified release installation.',
        },
        global: {
          heading: 'Engineered for global markets with 39 locales and root geo-isolation.',
          sub: 'Both download landing pages and Android stub installers adapt automatically to device language, including full RTL layout support for Arabic, Persian, Hebrew, and Urdu.',
          shieldTitle: 'Mainland China Root IP Isolation',
          shieldDesc: 'Built-in merged IPv4 & IPv6 CIDR tables enforced directly at the HTTP router across short links, download pages, OTA APIs, pixel endpoints, and shared screens with immediate HTTP 403.',
        },
        deploy: {
          heading: 'Clean self-hosted architecture, production-ready in 5 minutes.',
          sub: 'Single Go binary backed by MySQL and optional S3 / R2 / OSS object storage, featuring persistent JWT secrets that survive restarts without dropping sessions.',
          steps: [
            {
              num: '01',
              title: 'Single-Binary Launch & Setup',
              desc: 'Deploy a single binary or container and initialize schema and administrator credentials through the guided installer.',
            },
            {
              num: '02',
              title: 'Connect Domains, GeoIP & Storage',
              desc: 'Configure custom routing domains, S3 / R2 / OSS buckets, and multi-provider GeoIP lookups with one-click verification.',
            },
            {
              num: '03',
              title: 'Distribute & Monitor Live',
              desc: 'Publish multi-platform builds, toggle installer policies in real time, and track every global conversion on live big screens.',
            },
          ],
        },
        cta: {
          heading: 'Ready to unify your global routing & app distribution?',
          sub: 'Launch the DemoSite console to manage packages, smart links, and live big screens from one place.',
          btn: 'Sign In to DemoSite',
        },
      },
)

function onScroll() {
  scrolled.value = window.scrollY > 18
}

onMounted(() => {
  window.addEventListener('scroll', onScroll, { passive: true })
  onScroll()
})

onUnmounted(() => {
  window.removeEventListener('scroll', onScroll)
})
</script>

<style scoped lang="scss">
.lf-site {
  min-height: 100vh;
  background: #07080a;
  color: #f4f4f5;
  font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Display', 'PingFang SC', 'Segoe UI', Helvetica, Arial, sans-serif;
  -webkit-font-smoothing: antialiased;
}

.container {
  max-width: 1440px;
  width: 100%;
  margin: 0 auto;
  padding: 0 clamp(16px, 2vw, 28px);
}

.mono {
  font-family: 'SF Mono', SFMono-Regular, ui-monospace, Monaco, Menlo, Consolas, monospace;
}

/* ==================== Navigation ==================== */
.site-nav {
  position: sticky;
  top: 0;
  z-index: 50;
  height: 64px;
  background: rgba(7, 8, 10, 0.78);
  backdrop-filter: blur(14px);
  -webkit-backdrop-filter: blur(14px);
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);
  transition: background-color 0.18s ease, border-color 0.18s ease;

  &.is-scrolled {
    background: rgba(7, 8, 10, 0.92);
    border-bottom-color: rgba(255, 255, 255, 0.1);
  }
}

.nav-inner {
  max-width: 1440px;
  width: 100%;
  height: 100%;
  margin: 0 auto;
  padding: 0 clamp(16px, 2vw, 28px);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
}

.nav-brand {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  text-decoration: none;
  color: #ffffff;
}

.nav-logo {
  width: 28px;
  height: 28px;
  border-radius: 7px;
  display: block;
}

.nav-wordmark {
  font-size: 17px;
  letter-spacing: -0.03em;
  color: #ffffff;

  strong {
    font-weight: 700;
  }

  span {
    font-weight: 400;
    color: #a1a1aa;
  }
}

.nav-links {
  display: flex;
  align-items: center;
  gap: 28px;

  a {
    font-size: 13.5px;
    font-weight: 500;
    color: #a1a1aa;
    text-decoration: none;
    transition: color 0.14s ease;

    &:hover {
      color: #ffffff;
    }
  }

  @media (max-width: 820px) {
    display: none;
  }
}

.nav-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.lang-switch {
  height: 32px;
  padding: 0 11px;
  border-radius: 7px;
  border: 1px solid rgba(255, 255, 255, 0.12);
  background: rgba(255, 255, 255, 0.04);
  color: #d4d4d8;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease, border-color 0.14s ease;

  &:hover {
    background: rgba(255, 255, 255, 0.09);
    border-color: rgba(255, 255, 255, 0.2);
    color: #ffffff;
  }
}

.nav-cta {
  height: 34px;
  padding: 0 14px;
  border-radius: 8px;
  border: none;
  background: #fafafa;
  color: #09090b;
  font-size: 13px;
  font-weight: 600;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  transition: background-color 0.14s ease, transform 0.14s ease;

  &:hover {
    background: #ffffff;
    transform: translateY(-1px);
  }
}

/* ==================== Hero Stage ==================== */
.hero-stage {
  position: relative;
  overflow: hidden;
  padding: 52px 0 48px;
  background: #07080a;
  border-bottom: 1px solid rgba(255, 255, 255, 0.07);

  @media (max-width: 960px) {
    padding: 40px 0 36px;
  }
}

.hero-grid-bg {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.032) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.032) 1px, transparent 1px);
  background-size: 48px 48px;
  mask-image: radial-gradient(ellipse 85% 75% at 50% 30%, #000 40%, transparent 100%);
}

/* Subtle 45-degree geometric fold echo of L-Flow logo */
.hero-fold-accent {
  position: absolute;
  top: -120px;
  right: -120px;
  width: 520px;
  height: 520px;
  pointer-events: none;
  background: linear-gradient(135deg, rgba(59, 130, 246, 0.12) 0%, rgba(59, 130, 246, 0.02) 45%, transparent 65%);
  transform: rotate(15deg);
}

.hero-layout {
  position: relative;
  z-index: 2;
  display: grid;
  grid-template-columns: minmax(0, 1.02fr) minmax(0, 0.98fr);
  gap: 48px;
  align-items: center;

  @media (max-width: 980px) {
    grid-template-columns: 1fr;
    gap: 36px;
  }
}

.hero-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  padding: 6px 12px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.1);
  font-size: 11px;
  letter-spacing: 0.08em;
  color: #a1a1aa;
  margin-bottom: 24px;
}

.pulse-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #3b82f6;
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.22);
}

.hero-title {
  margin: 0;
  font-size: clamp(34px, 4.4vw, 54px);
  line-height: 1.1;
  font-weight: 700;
  letter-spacing: -0.035em;

  .line-primary {
    display: block;
    color: #fafafa;
  }

  .line-muted {
    display: block;
    color: #71717a;
    margin-top: 4px;
  }
}

.hero-desc {
  margin: 22px 0 30px;
  font-size: 15.5px;
  line-height: 1.72;
  color: #a1a1aa;
  max-width: 520px;
}

.hero-cta-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.btn-solid-light {
  height: 44px;
  padding: 0 22px;
  border-radius: 9px;
  border: none;
  background: #fafafa;
  color: #09090b;
  font-size: 14px;
  font-weight: 600;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  transition: background-color 0.14s ease, transform 0.14s ease;

  &:hover {
    background: #ffffff;
    transform: translateY(-1px);
  }
}

.btn-outline-dark {
  height: 44px;
  padding: 0 20px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.03);
  color: #e4e4e7;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.14s ease, border-color 0.14s ease;

  &:hover {
    background: rgba(255, 255, 255, 0.08);
    border-color: rgba(255, 255, 255, 0.28);
    color: #ffffff;
  }
}

/* Interactive Workbench Preview */
.hero-workbench {
  background: #101116;
  border: 1px solid rgba(255, 255, 255, 0.11);
  border-radius: 14px;
  box-shadow: 0 28px 70px -16px rgba(0, 0, 0, 0.72), 0 0 0 1px rgba(255, 255, 255, 0.04);
  overflow: hidden;
}

.wb-chrome {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 11px 14px;
  background: #15161c;
  border-bottom: 1px solid rgba(255, 255, 255, 0.07);
}

.wb-dots {
  display: flex;
  gap: 6px;

  span {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: rgba(255, 255, 255, 0.16);
  }
}

.wb-tabs {
  display: inline-flex;
  background: rgba(255, 255, 255, 0.04);
  border: 1px solid rgba(255, 255, 255, 0.07);
  border-radius: 7px;
  padding: 2px;
  gap: 2px;
}

.wb-tab {
  border: none;
  background: transparent;
  color: #a1a1aa;
  font-size: 11.5px;
  font-weight: 500;
  padding: 4px 10px;
  border-radius: 5px;
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease;

  &.active {
    background: #fafafa;
    color: #09090b;
    font-weight: 600;
  }
}

.wb-status {
  font-size: 10.5px;
  color: #10b981;
  letter-spacing: 0.05em;

  @media (max-width: 520px) {
    display: none;
  }
}

.wb-body {
  padding: 18px;
  min-height: 292px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 14px;
}

.wb-kpi-row {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 9px;
  background: rgba(255, 255, 255, 0.02);
  overflow: hidden;
}

.wb-kpi {
  padding: 12px 14px;
  border-right: 1px solid rgba(255, 255, 255, 0.07);

  &:last-child {
    border-right: none;
  }

  .k-label {
    display: block;
    font-size: 11px;
    color: #71717a;
    margin-bottom: 5px;
  }

  .k-val {
    font-size: 20px;
    font-weight: 700;
    color: #fafafa;

    small {
      font-size: 12px;
      color: #71717a;
      margin-left: 2px;
    }
  }
}

.text-blue { color: #60a5fa !important; }
.text-emerald { color: #34d399 !important; }

.wb-rule-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.wb-rule-row {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 11px 12px;
  border-radius: 9px;
  background: rgba(255, 255, 255, 0.025);
  border: 1px solid rgba(255, 255, 255, 0.07);
}

.r-badge {
  font-family: 'SF Mono', monospace;
  font-size: 10px;
  font-weight: 700;
  padding: 3px 7px;
  border-radius: 5px;
  flex-shrink: 0;

  &.green { background: rgba(16, 185, 129, 0.14); color: #34d399; }
  &.blue { background: rgba(59, 130, 246, 0.16); color: #60a5fa; }
  &.red { background: rgba(239, 68, 68, 0.14); color: #f87171; }
}

.r-main {
  flex: 1;
  min-width: 0;
}

.r-title {
  font-size: 12px;
  color: #f4f4f5;
  font-weight: 600;
}

.r-sub {
  font-size: 11.5px;
  color: #71717a;
  margin-top: 2px;
}

.r-metric {
  font-size: 11.5px;
  font-weight: 600;
  color: #d4d4d8;
  flex-shrink: 0;
}

/* Installer Preview Panel */
.wb-installer-grid {
  display: grid;
  grid-template-columns: 1.08fr 0.92fr;
  gap: 14px;
  align-items: stretch;

  @media (max-width: 560px) {
    grid-template-columns: 1fr;
  }
}

.wb-policy-col {
  background: rgba(255, 255, 255, 0.02);
  border: 1px solid rgba(255, 255, 255, 0.07);
  border-radius: 10px;
  padding: 13px;
  display: flex;
  flex-direction: column;
  gap: 9px;
}

.wb-col-title {
  font-size: 11.5px;
  font-weight: 600;
  color: #a1a1aa;
  margin-bottom: 2px;
}

.wb-toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: #e4e4e7;
  padding-bottom: 7px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.05);

  &:last-child {
    padding-bottom: 0;
    border-bottom: none;
  }
}

.wb-pill {
  font-family: 'SF Mono', monospace;
  font-size: 10px;
  font-weight: 700;
  padding: 2px 7px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.08);
  color: #71717a;

  &.is-on {
    background: rgba(59, 130, 246, 0.18);
    color: #60a5fa;
  }
}

.wb-phone-card {
  background: #fafafa;
  color: #09090b;
  border-radius: 11px;
  padding: 14px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 11px;
}

.phone-top {
  display: flex;
  align-items: center;
  gap: 10px;
}

.phone-app-ic {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  background: #18181b;
  color: #ffffff;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.phone-title {
  font-size: 13.5px;
  font-weight: 700;
  color: #09090b;
}

.phone-sub {
  font-size: 11px;
  color: #71717a;
}

.phone-badges {
  display: flex;
  gap: 6px;

  span {
    font-size: 10.5px;
    font-weight: 600;
    padding: 2px 7px;
    border-radius: 5px;
  }

  .pb-red { background: rgba(220, 38, 38, 0.1); color: #b91c1c; }
  .pb-green { background: rgba(5, 150, 105, 0.1); color: #047857; }
}

.phone-progress {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: #52525b;

  .pp-bar {
    flex: 1;
    height: 6px;
    border-radius: 999px;
    background: #e4e4e7;
    overflow: hidden;

    span {
      display: block;
      height: 100%;
      background: #18181b;
      border-radius: 999px;
    }
  }
}

.phone-cta {
  height: 34px;
  border-radius: 8px;
  background: #18181b;
  color: #ffffff;
  font-size: 12px;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
}

/* Spark Preview Panel */
.wb-spark-box {
  background: rgba(255, 255, 255, 0.02);
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 10px;
  padding: 14px;
}

.spark-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11.5px;
  color: #a1a1aa;
  margin-bottom: 10px;
}

.spark-svg {
  width: 100%;
  height: 108px;
  display: block;
}

/* Bottom Spec Strip */
.hero-spec-strip {
  position: relative;
  z-index: 2;
  margin-top: 56px;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.02);
  overflow: hidden;

  @media (max-width: 900px) {
    grid-template-columns: repeat(2, 1fr);
  }
  @media (max-width: 520px) {
    grid-template-columns: 1fr;
  }
}

.spec-cell {
  padding: 20px 22px;
  border-right: 1px solid rgba(255, 255, 255, 0.08);
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  margin-right: -1px;
  margin-bottom: -1px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.spec-num {
  font-size: 24px;
  font-weight: 700;
  color: #ffffff;
  letter-spacing: -0.02em;
}

.spec-label {
  font-size: 12.5px;
  line-height: 1.5;
  color: #71717a;
}

/* ==================== Section 2: Alabaster Swiss Bento ==================== */
.band-alabaster {
  background: #f6f6f7;
  color: #09090b;
  padding: 64px 0;
  border-bottom: 1px solid rgba(9, 9, 11, 0.08);
}

.section-intro {
  max-width: 680px;
  margin-bottom: 44px;

  h2 {
    margin: 10px 0 12px;
    font-size: clamp(26px, 3vw, 36px);
    font-weight: 700;
    letter-spacing: -0.03em;
    line-height: 1.18;
    color: #09090b;
  }

  p {
    margin: 0;
    font-size: 15px;
    line-height: 1.68;
    color: #52525b;
  }
}

.sec-kicker {
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.1em;
  color: #3b82f6;

  &.dark {
    color: #60a5fa;
  }
}

.bento-grid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 18px;
}

.bento-card {
  background: #ffffff;
  border: 1px solid rgba(9, 9, 11, 0.09);
  border-radius: 14px;
  padding: 28px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  box-shadow: 0 1px 2px rgba(9, 9, 11, 0.03);
  transition: border-color 0.16s ease, box-shadow 0.16s ease;

  &:hover {
    border-color: rgba(9, 9, 11, 0.18);
    box-shadow: 0 12px 30px -12px rgba(9, 9, 11, 0.1);
  }

  &.span-7 { grid-column: span 7; }
  &.span-5 { grid-column: span 5; }

  @media (max-width: 960px) {
    &.span-7,
    &.span-5 {
      grid-column: span 12;
    }
  }

  h3 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: #09090b;
  }

  p {
    margin: 0;
    font-size: 14px;
    line-height: 1.68;
    color: #52525b;
  }

  &.is-dark-card {
    background: #0b0c0f;
    border-color: rgba(255, 255, 255, 0.1);
    color: #fafafa;

    h3 { color: #ffffff; }
    p { color: #a1a1aa; }
  }
}

.bento-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.bento-index {
  font-size: 12px;
  font-weight: 600;
  color: #a1a1aa;
}

.bento-chip {
  font-family: 'SF Mono', monospace;
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  padding: 3px 8px;
  border-radius: 6px;
  background: #f4f4f5;
  color: #52525b;
  border: 1px solid rgba(9, 9, 11, 0.07);

  &.dark {
    background: rgba(255, 255, 255, 0.07);
    color: #d4d4d8;
    border-color: rgba(255, 255, 255, 0.1);
  }
}

.bento-matrix {
  margin-top: 6px;
  border: 1px solid rgba(9, 9, 11, 0.08);
  border-radius: 10px;
  overflow: hidden;
}

.bm-item {
  display: grid;
  grid-template-columns: 158px 1fr;
  gap: 12px;
  padding: 12px 14px;
  border-bottom: 1px solid rgba(9, 9, 11, 0.07);
  background: #fafafa;

  &:last-child {
    border-bottom: none;
  }

  @media (max-width: 600px) {
    grid-template-columns: 1fr;
    gap: 4px;
  }
}

.bm-k {
  font-size: 11px;
  font-weight: 700;
  color: #18181b;
}

.bm-v {
  font-size: 12.5px;
  color: #52525b;
  line-height: 1.5;
}

.pipeline-visual {
  margin-top: 6px;
  display: flex;
  flex-direction: column;
  align-items: stretch;
}

.pipe-node {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 11px 13px;
  border-radius: 9px;
  background: #fafafa;
  border: 1px solid rgba(9, 9, 11, 0.08);
  font-size: 12.5px;
  font-weight: 500;
  color: #27272a;

  &.is-accent {
    background: #18181b;
    border-color: #18181b;
    color: #fafafa;

    .pn-step {
      background: #3b82f6;
      color: #ffffff;
    }
  }
}

.pn-step {
  font-size: 10px;
  font-weight: 700;
  padding: 2px 6px;
  border-radius: 4px;
  background: #e4e4e7;
  color: #18181b;
}

.pipe-connector {
  width: 1px;
  height: 14px;
  background: rgba(9, 9, 11, 0.16);
  margin-left: 24px;
}

.screen-pills {
  margin-top: auto;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;

  span {
    font-size: 12px;
    padding: 6px 11px;
    border-radius: 7px;
    background: rgba(255, 255, 255, 0.06);
    border: 1px solid rgba(255, 255, 255, 0.1);
    color: #e4e4e7;
  }
}

.attr-strip {
  margin-top: auto;
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  border: 1px solid rgba(9, 9, 11, 0.08);
  border-radius: 10px;
  overflow: hidden;

  @media (max-width: 640px) {
    grid-template-columns: 1fr;
  }
}

.attr-col {
  padding: 14px 16px;
  background: #fafafa;
  border-right: 1px solid rgba(9, 9, 11, 0.07);
  display: flex;
  flex-direction: column;
  gap: 6px;

  &:last-child {
    border-right: none;
  }

  .attr-label {
    font-size: 10.5px;
    font-weight: 600;
    color: #71717a;
  }

  strong {
    font-size: 13.5px;
    font-weight: 600;
    color: #09090b;
  }
}

/* ==================== Section 3: Global 39 Locales & Shield ==================== */
.band-obsidian {
  background: #09090b;
  color: #f4f4f5;
  padding: 64px 0;
  border-bottom: 1px solid rgba(255, 255, 255, 0.07);
}

.global-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.12fr) minmax(0, 0.88fr);
  gap: 44px;
  align-items: start;

  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
}

.global-left {
  h2 {
    margin: 10px 0 14px;
    font-size: clamp(26px, 3vw, 35px);
    font-weight: 700;
    letter-spacing: -0.03em;
    line-height: 1.2;
    color: #fafafa;
  }

  p {
    margin: 0 0 24px;
    font-size: 14.5px;
    line-height: 1.7;
    color: #a1a1aa;
  }
}

.region-tabs {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 18px;
}

.reg-btn {
  height: 32px;
  padding: 0 13px;
  border-radius: 7px;
  border: 1px solid rgba(255, 255, 255, 0.12);
  background: rgba(255, 255, 255, 0.03);
  color: #a1a1aa;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.14s ease;

  &:hover {
    color: #ffffff;
    border-color: rgba(255, 255, 255, 0.24);
  }

  &.active {
    background: #fafafa;
    border-color: #fafafa;
    color: #09090b;
    font-weight: 600;
  }
}

.locale-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.locale-chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 7px 11px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.035);
  border: 1px solid rgba(255, 255, 255, 0.09);

  .lc-native {
    font-size: 13px;
    font-weight: 500;
    color: #f4f4f5;
  }

  .lc-code {
    font-size: 11px;
    color: #71717a;
  }

  .lc-rtl {
    font-size: 9.5px;
    font-weight: 700;
    padding: 1px 5px;
    border-radius: 4px;
    background: rgba(59, 130, 246, 0.18);
    color: #60a5fa;
  }
}

.shield-panel {
  background: #111217;
  border: 1px solid rgba(255, 255, 255, 0.11);
  border-radius: 14px;
  padding: 28px;
  display: flex;
  flex-direction: column;
  gap: 16px;

  h3 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    color: #ffffff;
    letter-spacing: -0.02em;
  }

  p {
    margin: 0;
    font-size: 13.5px;
    line-height: 1.7;
    color: #a1a1aa;
  }
}

.shield-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.shield-badge {
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.08em;
  color: #a1a1aa;
}

.shield-code {
  font-size: 11px;
  font-weight: 700;
  padding: 3px 8px;
  border-radius: 5px;
  background: rgba(239, 68, 68, 0.15);
  color: #f87171;
}

.shield-stats {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 10px;
  padding: 14px 0;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);

  strong {
    display: block;
    font-size: 19px;
    color: #ffffff;
  }

  span {
    display: block;
    font-size: 11.5px;
    color: #71717a;
    margin-top: 3px;
  }
}

.shield-routes {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;

  span {
    font-size: 11.5px;
    padding: 4px 9px;
    border-radius: 6px;
    background: rgba(255, 255, 255, 0.04);
    border: 1px solid rgba(255, 255, 255, 0.08);
    color: #d4d4d8;
  }
}

/* ==================== Section 4: Deployment ==================== */
.band-white {
  background: #ffffff;
  color: #09090b;
  padding: 64px 0;
  border-bottom: 1px solid rgba(9, 9, 11, 0.08);
}

.steps-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border: 1px solid rgba(9, 9, 11, 0.09);
  border-radius: 14px;
  overflow: hidden;

  @media (max-width: 820px) {
    grid-template-columns: 1fr;
  }
}

.step-card {
  padding: 28px;
  background: #ffffff;
  border-right: 1px solid rgba(9, 9, 11, 0.08);
  border-bottom: 1px solid rgba(9, 9, 11, 0.08);
  margin-right: -1px;
  margin-bottom: -1px;

  .step-num {
    display: inline-block;
    font-size: 12px;
    font-weight: 700;
    color: #3b82f6;
    margin-bottom: 14px;
  }

  h3 {
    margin: 0 0 10px;
    font-size: 17px;
    font-weight: 700;
    letter-spacing: -0.015em;
    color: #09090b;
  }

  p {
    margin: 0;
    font-size: 13.5px;
    line-height: 1.68;
    color: #52525b;
  }
}

.tech-ribbon {
  margin-top: 24px;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;

  span {
    font-size: 11.5px;
    padding: 6px 11px;
    border-radius: 7px;
    background: #f4f4f5;
    border: 1px solid rgba(9, 9, 11, 0.07);
    color: #3f3f46;
  }
}

/* ==================== Footer ==================== */
.site-footer {
  background: #07080a;
  color: #f4f4f5;
  padding: 56px 0 32px;
}

.closing-cta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 28px;
  flex-wrap: wrap;
  padding: 36px 40px;
  border-radius: 16px;
  background: #101116;
  border: 1px solid rgba(255, 255, 255, 0.1);
  margin-bottom: 48px;

  h2 {
    margin: 0 0 8px;
    font-size: clamp(22px, 2.5vw, 28px);
    font-weight: 700;
    letter-spacing: -0.025em;
    color: #ffffff;
  }

  p {
    margin: 0;
    font-size: 14px;
    color: #a1a1aa;
  }

  @media (max-width: 640px) {
    padding: 26px 22px;
  }
}

.footer-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding-top: 24px;
  border-top: 1px solid rgba(255, 255, 255, 0.07);
}

.fb-brand {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
  color: #71717a;
}

.fb-logo {
  width: 22px;
  height: 22px;
  border-radius: 5px;
}

.fb-name {
  font-weight: 700;
  color: #f4f4f5;
}

.fb-links {
  display: flex;
  align-items: center;
  gap: 20px;

  a {
    font-size: 13px;
    color: #a1a1aa;
    text-decoration: none;
    transition: color 0.14s ease;

    &:hover {
      color: #ffffff;
    }
  }
}
</style>
