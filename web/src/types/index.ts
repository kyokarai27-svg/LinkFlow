// === Link Domain ===
export type SplitMode = 'weighted' | 'roundrobin' | 'random'

export interface LinkTarget {
  id?: string
  targetUrl: string
  weight: number
  label?: string
  clicks?: number
  isActive?: boolean
}

export interface Link {
  id: string
  shortCode: string
  originalUrl: string
  title: string
  notes: string
  tags: string[]
  status: 'active' | 'paused' | 'expired'
  splitMode: SplitMode
  stickyEnabled: boolean
  ipHighPrecision: boolean
  targets: LinkTarget[]
  cloakGroupId: string | null
  pixelTaskId: string | null
  totalClicks: number
  uniqueVisitors: number
  conversions: number
  conversionRate: number
  expiresAt: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateLinkPayload {
  shortCode?: string
  title?: string
  notes?: string
  tags?: string[]
  expiresAt?: string | null
  splitMode: SplitMode
  stickyEnabled?: boolean
  ipHighPrecision?: boolean
  targets: LinkTarget[]
  cloakGroupId?: string | null
  pixelTaskId?: string | null
}

export interface UpdateLinkPayload {
  title?: string
  notes?: string
  tags?: string[]
  expiresAt?: string | null
  splitMode?: SplitMode
  stickyEnabled?: boolean
  ipHighPrecision?: boolean
  targets?: LinkTarget[]
  cloakGroupId?: string | null
  unbindCloak?: boolean
  pixelTaskId?: string | null
  unbindPixel?: boolean
}

// === Pixel Task Domain ===
export type PixelTaskStatus = 'active' | 'paused' | 'archived'

export interface PixelTask {
  id: string
  token: string
  name: string
  clientName: string
  clientContact: string
  description: string
  status: PixelTaskStatus
  color: string
  currency: string
  postbackUrl: string
  dedupEnabled: boolean
  totalConversions: number
  lastConvertedAt: string | null
  archivedAt: string | null
  integrationUrl: string
  createdAt: string
  updatedAt: string
}

export interface EventBreakdown {
  eventType: string
  count: number
}

export interface PixelSnippets {
  image: string
  js: string
  s2s: string
}

export interface CreatePixelTaskPayload {
  name: string
  clientName?: string
  clientContact?: string
  description?: string
  color?: string
  currency?: string
  postbackUrl?: string
  dedupEnabled?: boolean
}

export interface UpdatePixelTaskPayload {
  name?: string
  clientName?: string
  clientContact?: string
  description?: string
  color?: string
  currency?: string
  postbackUrl?: string
  dedupEnabled?: boolean
  status?: PixelTaskStatus
}

export interface Conversion {
  id: string
  pixelTaskId: string
  pixelTaskName?: string
  eventType: string
  currency: string
  transactionId: string
  clickId: string
  shortCode: string
  linkId: string | null
  ip: string
  country: string
  region: string
  city: string
  isp: string
  asn: string
  ipType: string
  device: string
  deviceBrand: string
  deviceModel: string
  browser: string
  os: string
  osVersion: string
  userAgent: string
  referer: string
  pageUrl: string
  pageTitle: string
  timezone: string
  source: 'image' | 'js' | 's2s' | ''
  createdAt: string
}

// === Tag Domain ===
export interface Tag {
  id: string
  name: string
  color: string
  description: string
  linkCount: number
  createdAt: string
  updatedAt: string
}

export interface CreateTagPayload {
  name: string
  color?: string
  description?: string
}

export interface UpdateTagPayload {
  name?: string
  color?: string
  description?: string
}

// === ISP Classification Domain ===
export type IspCategory =
  | 'unknown'
  | 'hosting'
  | 'mobile'
  | 'residential'
  | 'business'
  | 'vpn'
  | 'proxy'

export interface IspClassification {
  id: string
  asn: string
  isp: string
  org: string
  country: string
  category: IspCategory
  confidence: number
  aiModel: string
  aiReasoning: string
  hitCount: number
  manualOverride: boolean
  firstSeenAt: string
  lastSeenAt: string
  classifiedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface IspStats {
  total: number
  pending: number
  byCategory: Record<IspCategory, number>
}

// === Device Fingerprint Domain ===
export type DeviceCategory =
  | 'unknown'
  | 'phone'
  | 'desktop'
  | 'tablet'
  | 'tv'
  | 'wearable'
  | 'bot'

export interface DeviceFingerprint {
  id: string
  fingerprint: string
  userAgent: string
  category: DeviceCategory
  os: string
  osVersion: string
  brand: string
  model: string
  deviceName: string
  releaseYear: number
  launchPrice: string
  priceTier: string
  confidence: number
  aiModel: string
  aiReasoning: string
  hitCount: number
  manualOverride: boolean
  firstSeenAt: string
  lastSeenAt: string
  classifiedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface DeviceStats {
  total: number
  pending: number
  byCategory: Record<DeviceCategory, number>
  byOS: Record<string, number>
  topBrands: Array<{ brand: string; count: number }>
  byPriceTier?: Record<string, { count: number; hits: number }>
}

// === Visitor Logs Domain ===
export type VisitorOutcome =
  | 'normal'
  | 'cloak_safe'
  | 'cloak_offer'
  | 'cloak_redirect'
  | 'cloak_block'

export interface VisitorRow {
  ip: string
  shortCode: string
  linkId: string
  linkTitle: string
  targetUrl: string
  outcomeKind: VisitorOutcome
  outcomeName: string
  cloakRuleId: string
  latestClickId: string
  visits: number
  conversionsCount: number
  installEventsCount: number
  firstSeen: string
  lastSeen: string
  country: string
  device: string
  browser: string
  os: string
  referrer: string
  region: string
  city: string
  isp: string
  ipType: string
  asn: string
  osVersion: string
  deviceBrand: string
  deviceModel: string
  devicePriceTier: string
  releaseYear: number
  userAgent: string
  acceptLanguage: string
}

export interface VisitorJourneyEvent {
  stage: 'click' | 'cloak' | 'install' | 'conversion'
  event_type: string
  title: string
  detail: string
  short_code?: string
  app_name?: string
  pixel_name?: string
  click_id?: string
  ip: string
  country?: string
  device_model?: string
  device_price_tier?: string
  created_at: string
}

export interface VisitorJourney {
  ip: string
  click_id: string
  profile: Record<string, any>
  summary: {
    clicks: number
    cloak_hits: number
    landing_views: number
    downloads: number
    install_success: number
    conversions: number
    total_events: number
    first_seen: string | null
    last_seen: string | null
  }
  events: VisitorJourneyEvent[]
  truncated?: boolean
}

// === IP Blocklist Domain ===
export type BlockReason =
  | 'manual'
  | 'rate_limit'
  | 'scanner'
  | '404_spam'
  | 'cloak_abuse'
  | 'whitelist'

export type BlocklistMode = 'loose' | 'medium' | 'strict' | 'custom'

export interface BlocklistEntry {
  id: string
  ip: string
  isCidr: boolean
  reason: BlockReason
  source: string
  country: string
  asn: string
  hitCount: number
  lastHitAt: string | null
  expiresAt: string | null
  notes: string
  createdBy: string
  createdAt: string
  updatedAt: string
}

export interface DetectorRule {
  enabled: boolean
  threshold: number
  window_seconds: number
  ban_seconds: number
}

export interface BlocklistConfig {
  enabled: boolean
  mode: BlocklistMode
  detectors: {
    rate_limit: DetectorRule
    scanner: DetectorRule
    spam_404: DetectorRule
    cloak_abuse: DetectorRule
  }
}

export interface BlocklistStats {
  total: number
  blockCount: number
  allowCount: number
  byReason: Record<string, number>
}

// === Analytics Domain ===
export interface TrafficTrend {
  date: string
  clicks: number
  uniqueVisitors: number
}

export interface GeoDistribution {
  country: string
  flag: string
  clicks: number
  percentage: number
}

export interface DeviceDistribution {
  device: 'desktop' | 'mobile' | 'tablet'
  count: number
  percentage: number
}

export interface SourceDistribution {
  source: 'direct' | 'referral' | 'social' | 'search'
  count: number
  percentage: number
}

export interface DashboardStats {
  totalClicks: number
  uniqueVisitors: number
  activeLinks: number
  conversionRate: number
  todayConversions: number
  clicksTrend: number
  visitorsTrend: number
  linksTrend: number
  conversionTrend: number
}

export interface LinkRanking {
  linkId: string
  shortCode: string
  originalUrl: string
  title: string
  clicks: number
  uniqueVisitors: number
  conversionRate: number
}

// === Cloak Domain ===
export type CloakConditionType =
  | 'country'
  | 'region'
  | 'city'
  | 'isp'
  | 'asn'
  | 'ip_type'
  | 'ip_cidr'
  | 'browser'
  | 'device'
  | 'device_model'
  | 'device_brand'
  | 'device_price_tier'
  | 'crawler'
  | 'os'
  | 'os_version'
  | 'language'
  | 'referer'
  | 'url_param'
  | 'schedule_hour'
  | 'user_agent'

export type CloakOperator =
  | 'include'
  | 'exclude'
  | 'exact'
  | 'regex'
  | 'cidr'
  | 'exists'
  | 'missing'

export type CloakAction = 'show_safe' | 'show_offer' | 'redirect' | 'block'

export interface CloakCondition {
  id: string
  type: CloakConditionType
  operator: CloakOperator
  values: string[]
}

export interface CloakRule {
  id: string
  groupId: string
  name: string
  isActive: boolean
  priority: number
  conditions: CloakCondition[]
  action: CloakAction
  safePageUrl: string
  offerPageUrl: string
  description: string
  matchCount: number
  createdAt: string
}

export interface CloakGroup {
  id: string
  name: string
  description: string
  color: string
  isActive: boolean
  isGlobal: boolean
  priority: number
  ruleCount: number
  linkCount: number
  rules?: CloakRule[]
  createdAt: string
  updatedAt: string
}

export interface CreateCloakGroupPayload {
  name: string
  description?: string
  color?: string
  isGlobal?: boolean
  priority?: number
}

export interface CloakPreset {
  name: string
  description: string
  conditions: Omit<CloakCondition, 'id'>[]
  action?: CloakAction
  safePageUrl?: string
  offerPageUrl?: string
}

// === Package Distribution Domain ===
export type PackagePlatform = 'android' | 'ios' | 'windows' | 'macos' | 'linux' | 'other'
export type PackageArch = 'universal' | 'arm64' | 'x64' | 'x86'
export type PackageChannel = 'stable' | 'beta' | 'canary'

export interface AppPackageAsset {
  id: number
  app_id: number
  platform: PackagePlatform
  arch: PackageArch
  channel: PackageChannel
  version: string
  version_code: number
  min_supported_code: number
  changelog: string
  changelog_i18n?: string
  storage_type: 'local' | 's3' | 'external'
  file_name: string
  external_url: string
  file_size: number
  sha256: string
  mime_type: string
  rollout_weight: number
  is_active: boolean
  is_forced: boolean
  downloads: number
  created_at: string
  updated_at: string
}

export interface AppDistribution {
  id: number
  name: string
  slug: string
  bundle_id: string
  summary: string
  summary_i18n?: string
  description: string
  description_i18n?: string
  icon_url: string
  download_mode: 'page' | 'direct'
  landing_template?: 'minimal' | 'obsidian' | 'editorial' | 'store' | string
  status: 'active' | 'paused'
  access_code: string
  max_downloads: number
  expires_at: string | null
  cloak_group_id: number | null
  pixel_task_id: number | null
  total_views: number
  total_downloads: number
  total_local_bytes: number
  installer_enabled?: boolean
  installer_app_name?: string
  installer_package?: string
  installer_target_pkg?: string
  installer_update_url?: string
  installer_dialog_title?: string
  installer_dialog_title_i18n?: string
  installer_dialog_desc?: string
  installer_dialog_desc_i18n?: string
  installer_dialog_template?: 'minimal' | 'obsidian' | 'editorial' | 'store' | string
  installer_auto_popup?: boolean
  installer_force_update?: boolean
  installer_auto_launch?: boolean
  installer_allow_lang_switch?: boolean
  installer_default_lang?: string
  installer_verify_sha256?: boolean
  installer_telemetry_enabled?: boolean
  installer_collect_fingerprint?: boolean
  installer_collect_location?: boolean
  installer_location_mode?: 'fine' | 'coarse'
  installer_collect_phone?: boolean
  installer_channel?: PackageChannel
  installer_file_name?: string
  installer_file_size?: number
  installer_sha256?: string
  installer_icon_data?: string
  installer_downloads?: number
  installer_built_at?: string | null
  assets: AppPackageAsset[]
  created_at: string
  updated_at: string
}
