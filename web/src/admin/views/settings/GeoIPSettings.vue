<template>
  <div v-loading="loading">
    <div v-if="loadError" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ loadError }}</span>
      <el-button size="small" type="danger" plain @click="load">{{ t('common.retry') }}</el-button>
    </div>

    <!-- 三级缓存实时状态摘要 -->
    <div class="cache-grid mb-16">
      <div class="cache-stat-card">
        <div class="cs-label">{{ t('settings.geoipCacheL1') }}</div>
        <div class="cs-val tabular-nums">
          {{ (cacheStats.l1_entries ?? 0).toLocaleString() }}
          <span class="cs-sub">/ {{ (cacheStats.l1_max_size ?? form.l1_size).toLocaleString() }}</span>
        </div>
        <div class="cs-meta">TTL {{ Math.round(form.l1_ttl / 3600) }}h</div>
      </div>

      <div class="cache-stat-card">
        <div class="cs-label">{{ t('settings.geoipCacheL2') }}</div>
        <div class="cs-val">
          <el-tag :type="cacheStats.l2_redis ? 'success' : 'info'" size="small" effect="plain">
            {{ cacheStats.l2_redis ? t('common.enabled') : t('common.disabled') }}
          </el-tag>
        </div>
        <div class="cs-meta">TTL {{ Math.round(form.l2_ttl / 86400) }}d</div>
      </div>

      <div class="cache-stat-card">
        <div class="cs-label">{{ t('settings.geoipCacheL3') }}</div>
        <div class="cs-val tabular-nums">
          {{ (cacheStats.l3_entries ?? 0).toLocaleString() }}
        </div>
        <div class="cs-meta">MySQL ip_geo_cache</div>
      </div>

      <div class="cache-stat-card">
        <div class="cs-label">{{ t('settings.geoipCircuitSummary') }}</div>
        <div class="cs-val tabular-nums">
          <span :class="openCircuitCount > 0 ? 'text-danger' : 'text-success'">
            {{ openCircuitCount > 0 ? `${openCircuitCount} ${t('settings.geoipCircuitOpen')}` : t('settings.geoipCircuitHealthy') }}
          </span>
        </div>
        <div class="cs-meta">
          <el-button
            v-if="openCircuitCount > 0"
            size="small"
            type="warning"
            link
            :loading="resetting === '__all__'"
            @click="resetCircuit('')"
          >
            {{ t('settings.geoipResetAllCircuits') }}
          </el-button>
          <span v-else>{{ activeProviders.length }} active</span>
        </div>
      </div>
    </div>

    <!-- 启用开关 + 策略 + 全局参数 -->
    <div class="card">
      <div class="card-header-row">
        <h3>{{ t('settings.geoipGeneral') }}</h3>
        <div class="header-actions">
          <el-button :icon="Refresh" @click="load">{{ t('common.refresh') }}</el-button>
          <el-button type="primary" :loading="saving" @click="save">
            {{ t('common.save') }}
          </el-button>
        </div>
      </div>

      <el-form label-width="160px" style="max-width: 740px; margin-top: 16px">
        <el-form-item :label="t('settings.geoipEnabled')">
          <el-switch v-model="form.enabled" />
          <div class="hint-block">{{ t('settings.geoipEnabledHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.geoipStrategy')">
          <el-radio-group v-model="form.strategy">
            <el-radio-button value="roundrobin">{{ t('settings.geoipStrategyRR') }}</el-radio-button>
            <el-radio-button value="priority">{{ t('settings.geoipStrategyPriority') }}</el-radio-button>
          </el-radio-group>
          <div class="hint-block">
            <div>
              <b>{{ t('settings.geoipStrategyRR') }}</b>
              &nbsp;—&nbsp;{{ t('settings.geoipStrategyRRHint') }}
            </div>
            <div style="margin-top: 2px">
              <b>{{ t('settings.geoipStrategyPriority') }}</b>
              &nbsp;—&nbsp;{{ t('settings.geoipStrategyPriorityHint') }}
            </div>
          </div>
        </el-form-item>

        <el-form-item :label="t('settings.geoipL1Size')">
          <el-input-number v-model="form.l1_size" :min="1000" :max="500000" :step="10000" />
          <span class="unit">{{ t('settings.geoipEntriesUnit') }}</span>
        </el-form-item>

        <el-form-item :label="t('settings.geoipL1TTL')">
          <el-input-number v-model="form.l1_ttl" :min="60" :max="604800" :step="3600" />
          <span class="unit">{{ t('settings.seconds') }} (≈ {{ Math.round(form.l1_ttl / 3600) }}h)</span>
          <div class="hint-block">{{ t('settings.geoipL1TTLHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.geoipL2TTL')">
          <el-input-number v-model="form.l2_ttl" :min="3600" :max="2592000" :step="86400" />
          <span class="unit">{{ t('settings.seconds') }} (≈ {{ Math.round(form.l2_ttl / 86400) }} {{ t('settings.days') }})</span>
          <div class="hint-block">{{ t('settings.geoipL2TTLHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.geoipTimeout')">
          <el-input-number v-model="form.timeout" :min="500" :max="10000" :step="100" />
          <span class="unit">ms</span>
          <div class="hint-block">{{ t('settings.geoipTimeoutHint') }}</div>
        </el-form-item>
      </el-form>
    </div>

    <!-- Provider 列表(含熔断状态、冷却倒计时、优先级排序、一键复位) -->
    <div class="card mt-20">
      <div class="card-header-row">
        <div>
          <h3>{{ t('settings.geoipProviders') }}</h3>
          <span class="hint">{{ t('settings.geoipProvidersHint') }}</span>
        </div>
        <el-button
          v-if="openCircuitCount > 0"
          size="small"
          type="warning"
          plain
          :loading="resetting === '__all__'"
          @click="resetCircuit('')"
        >
          {{ t('settings.geoipResetAllCircuits') }}
        </el-button>
      </div>

      <el-table :data="orderedProviders" row-key="key" style="margin-top: 12px">
        <el-table-column :label="t('settings.geoipOrder')" width="96" align="center">
          <template #default="{ row }">
            <div v-if="isEnabled(row.key)" class="order-btns">
              <el-button
                size="small"
                text
                :icon="ArrowUp"
                :disabled="providerIndex(row.key) <= 0"
                @click="moveProvider(row.key, -1)"
              />
              <el-button
                size="small"
                text
                :icon="ArrowDown"
                :disabled="providerIndex(row.key) >= form.providers.length - 1"
                @click="moveProvider(row.key, 1)"
              />
            </div>
            <span v-else class="hint">-</span>
          </template>
        </el-table-column>

        <el-table-column prop="name" :label="t('settings.geoipProviderName')" width="160">
          <template #default="{ row }">
            <a :href="row.site" target="_blank" rel="noopener" class="link">{{ row.name }}</a>
          </template>
        </el-table-column>

        <el-table-column prop="quota" :label="t('settings.geoipQuota')" width="140" />

        <el-table-column :label="t('settings.geoipKeyInput')" min-width="220">
          <template #default="{ row }">
            <el-input
              v-if="row.key_name"
              v-model="form.keys[row.key_name]"
              :placeholder="row.needs_key ? t('settings.geoipKeyRequired') : t('settings.geoipKeyOptional')"
              show-password
              size="small"
            />
            <span v-else class="hint">{{ t('settings.geoipNoKeyNeeded') }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('settings.geoipEnabledCol')" width="84" align="center">
          <template #default="{ row }">
            <el-switch :model-value="isEnabled(row.key)" @update:model-value="toggleProvider(row.key, Boolean($event))" />
          </template>
        </el-table-column>

        <el-table-column :label="t('settings.geoipCircuitCol')" min-width="200">
          <template #default="{ row }">
            <template v-if="circuits[row.key]">
              <div class="circuit-cell">
                <el-tooltip
                  v-if="circuits[row.key].open"
                  :content="circuits[row.key].last_error || circuits[row.key].reason"
                  placement="top"
                >
                  <el-tag type="danger" size="small">
                    {{ t('settings.geoipCircuitOpen') }} ({{ formatCooldown(circuits[row.key].remaining_seconds) }})
                  </el-tag>
                </el-tooltip>
                <el-tag v-else type="success" size="small" effect="plain">
                  {{ t('settings.geoipCircuitNormal') }}
                </el-tag>
                <span v-if="circuits[row.key].total_fails > 0" class="fail-count tabular-nums">
                  ×{{ circuits[row.key].total_fails }}
                </span>
                <el-button
                  v-if="circuits[row.key].open"
                  size="small"
                  type="warning"
                  link
                  :loading="resetting === row.key"
                  @click="resetCircuit(row.key)"
                >
                  {{ t('settings.geoipResetCircuit') }}
                </el-button>
              </div>
            </template>
            <span v-else class="hint">-</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('settings.geoipQuotaUsed')" width="120" align="center">
          <template #default="{ row }">
            <template v-if="quota[row.key]">
              <span v-if="quota[row.key].limit > 0" class="tabular-nums">
                {{ quota[row.key].used }} / {{ quota[row.key].limit }}
              </span>
              <span v-else class="hint">∞</span>
            </template>
            <span v-else class="hint">-</span>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- 测试查询 -->
    <div class="card mt-20">
      <div class="card-header-row">
        <h3>{{ t('settings.geoipTest') }}</h3>
      </div>
      <div class="test-bar">
        <el-input
          v-model="testIp"
          :placeholder="t('settings.geoipTestPlaceholder')"
          style="max-width: 300px"
          @keyup.enter="test"
        />
        <el-button type="primary" :loading="testing" @click="test">
          {{ t('settings.geoipTestBtn') }}
        </el-button>
      </div>
      <el-alert
        v-if="testResult"
        :title="`${testResult.provider || '-'}  →  ${testResult.country || '?'} ${testResult.city || ''}`"
        type="success"
        :closable="false"
        show-icon
        style="margin-top: 12px"
      >
        <pre class="test-json">{{ JSON.stringify(testResult, null, 2) }}</pre>
      </el-alert>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, onMounted, onUnmounted, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Refresh, ArrowUp, ArrowDown } from '@element-plus/icons-vue'
import http from '@/admin/services/http'

const { t } = useI18n()

interface ProviderMeta {
  key: string
  name: string
  quota: string
  needs_key: boolean
  key_name?: string
  site: string
}

interface QuotaInfo {
  used: number
  limit: number
}

interface CircuitInfo {
  open: boolean
  remaining_seconds: number
  consecutive_fails: number
  total_fails: number
  reason?: string
  last_error?: string
}

const loading = ref(false)
const loadError = ref('')
const saving = ref(false)
const testing = ref(false)
const resetting = ref('')
let loadSeq = 0
let unmounted = false

const form = reactive({
  enabled: true,
  strategy: 'roundrobin',
  providers: [] as string[],
  l1_ttl: 86400,
  l1_size: 100000,
  l2_ttl: 1296000,
  timeout: 3000,
  keys: {} as Record<string, string>,
})

const availableProviders = ref<ProviderMeta[]>([])
const activeProviders = ref<string[]>([])
const quota = ref<Record<string, QuotaInfo>>({})
const circuits = ref<Record<string, CircuitInfo>>({})
const cacheStats = ref<Record<string, any>>({})
const testIp = ref('8.8.8.8')
const testResult = ref<any>(null)

const enabledSet = computed(() => new Set(form.providers))

const orderedProviders = computed(() => {
  const orderMap = new Map<string, number>()
  form.providers.forEach((k, i) => orderMap.set(k, i))
  return [...availableProviders.value].sort((a, b) => {
    const ai = orderMap.has(a.key) ? orderMap.get(a.key)! : 9999
    const bi = orderMap.has(b.key) ? orderMap.get(b.key)! : 9999
    return ai - bi
  })
})

const openCircuitCount = computed(() =>
  Object.values(circuits.value).filter((c) => c.open).length,
)

function isEnabled(key: string) {
  return enabledSet.value.has(key)
}

function providerIndex(key: string) {
  return form.providers.indexOf(key)
}

function moveProvider(key: string, delta: number) {
  const idx = form.providers.indexOf(key)
  const target = idx + delta
  if (idx < 0 || target < 0 || target >= form.providers.length) return
  const next = [...form.providers]
  const [item] = next.splice(idx, 1)
  next.splice(target, 0, item)
  form.providers = next
}

function toggleProvider(key: string, on: boolean) {
  if (on) {
    if (!form.providers.includes(key)) form.providers.push(key)
  } else {
    form.providers = form.providers.filter((p) => p !== key)
  }
}

function formatCooldown(sec: number) {
  if (!sec || sec <= 0) return '0s'
  const m = Math.floor(sec / 60)
  const s = sec % 60
  return m > 0 ? `${m}m${s}s` : `${s}s`
}

async function load() {
  const seq = ++loadSeq
  loading.value = true
  loadError.value = ''
  try {
    const res: any = await http.get('/admin/system/geoip/config')
    if (unmounted || seq !== loadSeq) return
    const cfg = res.data?.config
    if (cfg) {
      form.enabled = cfg.enabled
      form.strategy = cfg.strategy || 'roundrobin'
      form.providers = cfg.providers || []
      form.l1_ttl = cfg.l1_ttl || 86400
      form.l1_size = cfg.l1_size || 100000
      form.l2_ttl = cfg.l2_ttl || 1296000
      form.timeout = cfg.timeout || 3000
      form.keys = cfg.keys || {}
    }
    availableProviders.value = res.data?.available_providers || []
    activeProviders.value = res.data?.active_providers || []
    for (const p of availableProviders.value) {
      if (p.key_name && !(p.key_name in form.keys)) {
        form.keys[p.key_name] = ''
      }
    }
    quota.value = res.data?.quota || {}
    circuits.value = res.data?.circuits || {}
    cacheStats.value = res.data?.cache || {}
  } catch (err: any) {
    if (unmounted || seq !== loadSeq) return
    loadError.value = err?.message || '加载失败'
  } finally {
    if (!unmounted && seq === loadSeq) loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    await http.put('/admin/system/geoip/config', form)
    ElMessage.success(t('common.saveSuccess'))
    await load()
  } catch (err: any) {
    ElMessage.error(err?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function resetCircuit(provider: string) {
  resetting.value = provider || '__all__'
  try {
    const res: any = await http.post('/admin/system/geoip/circuit/reset', { provider })
    circuits.value = res.data?.circuits || {}
    ElMessage.success(t('settings.geoipCircuitResetDone'))
  } catch (err: any) {
    ElMessage.error(err?.message || '复位失败')
  } finally {
    resetting.value = ''
  }
}

async function test() {
  if (!testIp.value) return
  testing.value = true
  testResult.value = null
  try {
    const res: any = await http.post(`/admin/system/geoip/config/test?ip=${encodeURIComponent(testIp.value)}`)
    testResult.value = res.data
    await load()
  } catch (err: any) {
    ElMessage.error(err?.message || '查询失败')
  } finally {
    testing.value = false
  }
}

onMounted(load)
onUnmounted(() => {
  unmounted = true
  loadSeq++
})
</script>

<style scoped lang="scss">
.cache-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 12px;
}

@media (max-width: 1024px) {
  .cache-grid { grid-template-columns: repeat(2, 1fr); }
}

@media (max-width: 640px) {
  .cache-grid { grid-template-columns: 1fr; }
}

.cache-stat-card {
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius);
  padding: 14px 16px;
  box-shadow: var(--nc-shadow);

  .cs-label { font-size: 12px; color: var(--nc-text-secondary); margin-bottom: 6px; }
  .cs-val { font-size: 20px; font-weight: 700; color: var(--nc-text-strong); line-height: 1.3; }
  .cs-sub { font-size: 12px; font-weight: 400; color: var(--nc-text-muted); }
  .cs-meta { font-size: 12px; color: var(--nc-text-muted); margin-top: 4px; }
}

.text-danger { color: var(--nc-danger); }
.text-success { color: var(--nc-success); }

.card-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;

  h3 { font-size: 15px; font-weight: 600; color: var(--nc-text-strong); }
  .header-actions { display: flex; gap: 8px; }
}

.hint { font-size: 12px; color: var(--nc-text-muted); }
.hint-block { font-size: 12px; color: var(--nc-text-muted); line-height: 1.5; margin-top: 4px; width: 100%; }
.unit { margin-left: 8px; font-size: 12px; color: var(--nc-text-secondary); }
.link { color: var(--nc-primary); font-weight: 500; }

.order-btns {
  display: inline-flex;
  align-items: center;
  gap: 0;
}

.circuit-cell {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.fail-count {
  font-size: 12px;
  color: var(--nc-text-muted);
}

.test-bar {
  display: flex;
  gap: 10px;
  margin-top: 12px;
  flex-wrap: wrap;
}

.test-json {
  margin-top: 8px;
  font-size: 12px;
  line-height: 1.5;
  overflow-x: auto;
}
</style>
