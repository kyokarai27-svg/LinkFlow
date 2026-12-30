<template>
  <div v-loading="loading">
    <div class="card">
      <div class="card-head">
        <h3>{{ t('settings.networkTitle') }}</h3>
      </div>
      <div class="hint">{{ t('settings.networkHint') }}</div>

      <div class="modes-grid">
        <div
          v-for="m in modes"
          :key="m.value"
          class="mode-card"
          :class="[m.value, { active: form.mode === m.value }]"
          @click="onPickMode(m.value)"
        >
          <div class="mode-icon">
            <el-icon :size="20"><component :is="modeIcon(m.value)" /></el-icon>
          </div>
          <div class="mode-body">
            <div class="mode-name">{{ t(`settings.networkModes.${m.value}`) }}</div>
            <div class="mode-desc">{{ t(`settings.networkModes.${m.value}_desc`) }}</div>
          </div>
        </div>
      </div>

      <div class="status-line">
        <span class="label">{{ t('settings.currentMode') }}:</span>
        <el-tag size="small" type="success">{{ current || '-' }}</el-tag>
      </div>
    </div>

    <div class="card mt-20">
      <div class="card-head">
        <h3>{{ t('settings.diagTitle') }}</h3>
        <el-button size="small" :icon="Refresh" @click="reload">
          {{ t('common.refresh') }}
        </el-button>
      </div>
      <div class="hint">{{ t('settings.diagHint') }}</div>

      <div class="diag-row primary">
        <span class="d-label">{{ t('settings.resolvedIp') }}</span>
        <code class="d-value-big">{{ resolved || '-' }}</code>
      </div>

      <div class="diag-section">
        <div class="d-section-title">{{ t('settings.rawHeaders') }}</div>
        <div class="diag-row" :class="{ active: headers.cf_connecting_ip }">
          <span class="d-label">CF-Connecting-IP</span>
          <code class="d-value">{{ headers.cf_connecting_ip || t('settings.empty') }}</code>
          <span v-if="headers.cf_connecting_ip" class="d-tag cf">{{ t('settings.fromCloudflare') }}</span>
        </div>
        <div class="diag-row" :class="{ active: headers.true_client_ip }">
          <span class="d-label">True-Client-IP</span>
          <code class="d-value">{{ headers.true_client_ip || t('settings.empty') }}</code>
        </div>
        <div class="diag-row" :class="{ active: headers.x_real_ip }">
          <span class="d-label">X-Real-IP</span>
          <code class="d-value">{{ headers.x_real_ip || t('settings.empty') }}</code>
        </div>
        <div class="diag-row" :class="{ active: headers.x_forwarded_for }">
          <span class="d-label">X-Forwarded-For</span>
          <code class="d-value">{{ headers.x_forwarded_for || t('settings.empty') }}</code>
        </div>
        <div class="diag-row">
          <span class="d-label">RemoteAddr (TCP)</span>
          <code class="d-value">{{ headers.remote_addr || '-' }}</code>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Refresh, Cpu, Cloudy, Lightning, Connection, Link as LinkIcon } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import http from '@/admin/services/http'

const { t } = useI18n()

const loading = ref(false)
const current = ref('')
const resolved = ref('')
const headers = reactive<Record<string, string>>({
  cf_connecting_ip: '',
  true_client_ip: '',
  x_real_ip: '',
  x_forwarded_for: '',
  remote_addr: '',
})

const form = reactive({
  mode: 'auto',
})

interface ModeOpt {
  value: string
}
const modes: ModeOpt[] = [
  { value: 'auto' },
  { value: 'cloudflare' },
  { value: 'akamai' },
  { value: 'nginx' },
  { value: 'direct' },
]

function modeIcon(mode: string) {
  switch (mode) {
    case 'cloudflare': return Cloudy
    case 'akamai': return Lightning
    case 'nginx': return Connection
    case 'direct': return LinkIcon
    default: return Cpu
  }
}

async function reload() {
  loading.value = true
  try {
    const res: any = await http.get('/admin/system/network/config')
    if (res.data?.config) {
      form.mode = res.data.config.mode || 'auto'
    }
    current.value = res.data?.current || ''
    resolved.value = res.data?.resolved || ''
    Object.assign(headers, res.data?.headers || {})
  } catch (e) {
    console.error(e)
  } finally {
    loading.value = false
  }
}

async function onPickMode(mode: string) {
  if (form.mode === mode) return
  const prev = form.mode
  form.mode = mode
  try {
    await http.put('/admin/system/network/config', { mode })
    ElMessage.success(t('common.saveSuccess'))
    await reload()
  } catch (e) {
    console.error(e)
    form.mode = prev
  }
}

onMounted(reload)
</script>

<style scoped lang="scss">
.card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;

  h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.hint {
  margin-bottom: 14px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);
}

.modes-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 10px;
  margin-bottom: 14px;
}

.mode-card {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 12px 14px;
  border-radius: var(--nc-radius);
  border: 1.5px solid var(--el-border-color);
  background: var(--nc-bg-card);
  cursor: pointer;
  transition: all .15s;

  &:hover { border-color: var(--nc-primary); background: var(--nc-bg); }

  &.active {
    box-shadow: var(--nc-ring-indigo);
  }

  &.auto.active       { border-color: var(--nc-indigo); background: var(--nc-indigo-soft); }
  &.cloudflare.active { border-color: var(--nc-warning); background: var(--nc-warning-soft-2); }
  &.akamai.active     { border-color: var(--nc-danger); background: var(--nc-danger-soft); }
  &.nginx.active      { border-color: var(--nc-success); background: var(--nc-success-soft); }
  &.direct.active     { border-color: var(--nc-primary); background: var(--nc-primary-soft); }

  .mode-icon {
    flex-shrink: 0;
    width: 36px;
    height: 36px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--nc-radius-md);
    background: var(--nc-bg-subtle);
    color: var(--nc-text-secondary);
  }

  &.auto .mode-icon       { background: var(--nc-violet-soft); color: var(--nc-indigo); }
  &.cloudflare .mode-icon { background: var(--nc-warning-soft-2); color: var(--nc-warning); }
  &.akamai .mode-icon     { background: var(--nc-danger-soft-2); color: var(--nc-danger); }
  &.nginx .mode-icon      { background: var(--nc-success-soft-2); color: var(--nc-success); }
  &.direct .mode-icon     { background: var(--nc-primary-soft-2); color: var(--nc-primary); }

  .mode-name {
    font-size: 13px;
    font-weight: 600;
    color: var(--nc-text);
  }

  .mode-desc {
    margin-top: 4px;
    font-size: 11px;
    line-height: 1.6;
    color: var(--nc-text-secondary);
  }
}

.status-line {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: 12px;
  border-top: 1px dashed var(--el-border-color-lighter);
  font-size: 12px;

  .label { color: var(--nc-text-secondary); }
}

// === diagnostic section ===
.diag-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 0;
  font-size: 12px;
  border-bottom: 1px dashed var(--el-border-color-lighter);

  &:last-child { border-bottom: none; }

  &.active code {
    color: var(--nc-success-text);
    background: var(--nc-success-soft-2);
  }

  &.primary {
    padding: 14px 0;
    border-bottom: 2px solid var(--el-border-color-lighter);
  }

  .d-label {
    width: 160px;
    flex-shrink: 0;
    color: var(--nc-text-secondary);
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 11px;
  }

  .d-value {
    flex: 1;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 12px;
    color: var(--nc-text);
    background: var(--nc-bg);
    padding: 3px 8px;
    border-radius: var(--nc-radius-sm);
    word-break: break-all;
  }

  .d-value-big {
    flex: 1;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 16px;
    font-weight: 600;
    color: var(--nc-primary);
  }

  .d-tag {
    padding: 2px 8px;
    border-radius: var(--nc-radius-sm);
    font-size: 10px;
    font-weight: 600;
    background: var(--nc-warning-soft-2);
    color: var(--nc-warning-text);
    flex-shrink: 0;
  }
}

.diag-section {
  margin-top: 12px;
}

.d-section-title {
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.4px;
  color: var(--nc-text-secondary);
  margin-bottom: 8px;
}
</style>
