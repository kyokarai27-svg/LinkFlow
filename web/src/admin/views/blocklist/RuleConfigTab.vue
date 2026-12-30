<template>
  <div v-loading="store.loading" class="rule-config">
    <!-- 总开关 -->
    <div class="card">
      <div class="card-head">
        <h3>{{ t('blocklist.masterSwitch') }}</h3>
        <el-switch v-model="store.config.enabled" @change="store.saveConfig()" />
      </div>
      <div class="hint">{{ t('blocklist.masterSwitchHint') }}</div>
    </div>

    <!-- 模式选择 -->
    <div class="card mt-20">
      <div class="card-head">
        <h3>{{ t('blocklist.modeTitle') }}</h3>
      </div>
      <div class="hint">{{ t('blocklist.modeHint') }}</div>

      <div class="modes-grid">
        <div
          v-for="m in modes"
          :key="m.key"
          class="mode-card"
          :class="[m.key, { active: store.config.mode === m.key }]"
          @click="onPickMode(m.key)"
        >
          <div class="mode-icon">
            <el-icon :size="20"><component :is="m.icon" /></el-icon>
          </div>
          <div class="mode-body">
            <div class="mode-name">{{ t(`blocklist.modes.${m.key}`) }}</div>
            <div class="mode-desc">{{ t(`blocklist.modes.${m.key}_desc`) }}</div>
          </div>
        </div>
      </div>
    </div>

    <!-- 检测器配置(自定义模式可编辑) -->
    <div class="card mt-20">
      <div class="card-head">
        <h3>{{ t('blocklist.detectorsTitle') }}</h3>
        <el-button
          type="primary"
          size="small"
          :disabled="store.config.mode !== 'custom'"
          @click="store.saveConfig()"
        >
          {{ t('common.save') }}
        </el-button>
      </div>
      <div v-if="store.config.mode !== 'custom'" class="readonly-banner">
        {{ t('blocklist.readonlyHint') }}
      </div>

      <div
        v-for="d in detectorList"
        :key="d.key"
        class="detector-row"
      >
        <div class="d-head">
          <el-switch
            v-model="(store.config.detectors as any)[d.key].enabled"
            :disabled="store.config.mode !== 'custom'"
          />
          <span class="d-name">{{ t(`blocklist.detectors.${d.key}.name`) }}</span>
          <span class="d-desc">{{ t(`blocklist.detectors.${d.key}.desc`) }}</span>
        </div>
        <div class="d-fields">
          <div class="field">
            <label>{{ t('blocklist.threshold') }}</label>
            <el-input-number
              v-model="(store.config.detectors as any)[d.key].threshold"
              :min="1"
              :disabled="store.config.mode !== 'custom'"
              size="small"
            />
          </div>
          <div class="field">
            <label>{{ t('blocklist.window') }}</label>
            <el-input-number
              v-model="(store.config.detectors as any)[d.key].window_seconds"
              :min="0"
              :step="60"
              :disabled="store.config.mode !== 'custom'"
              size="small"
            />
            <span class="unit">{{ formatDuration((store.config.detectors as any)[d.key].window_seconds) }}</span>
          </div>
          <div class="field">
            <label>{{ t('blocklist.banDuration') }}</label>
            <el-input-number
              v-model="(store.config.detectors as any)[d.key].ban_seconds"
              :min="0"
              :step="3600"
              :disabled="store.config.mode !== 'custom'"
              size="small"
            />
            <span class="unit">{{ banDurationText((store.config.detectors as any)[d.key].ban_seconds) }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Sunny, Sunset, Lightning, Edit } from '@element-plus/icons-vue'
import { useBlocklistStore } from '@/admin/stores/blocklist'
import type { BlocklistMode } from '@/types'

const { t } = useI18n()
const store = useBlocklistStore()

onMounted(() => store.loadConfig())

interface ModeMeta {
  key: BlocklistMode
  icon: any
}

const modes: ModeMeta[] = [
  { key: 'loose', icon: Sunny },
  { key: 'medium', icon: Sunset },
  { key: 'strict', icon: Lightning },
  { key: 'custom', icon: Edit },
]

const detectorList = [
  { key: 'rate_limit' },
  { key: 'scanner' },
  { key: 'spam_404' },
  { key: 'cloak_abuse' },
]

async function onPickMode(mode: BlocklistMode) {
  if (mode === 'custom') {
    store.config.mode = 'custom'
    return
  }
  await store.applyPreset(mode)
}

function formatDuration(seconds: number): string {
  if (!seconds || seconds <= 0) return t('blocklist.durationCumulative')
  if (seconds < 60) return `${seconds}${t('blocklist.s')}`
  if (seconds < 3600) return `${Math.round(seconds / 60)}${t('blocklist.m')}`
  if (seconds < 86400) return `${Math.round(seconds / 3600)}${t('blocklist.h')}`
  return `${Math.round(seconds / 86400)}${t('blocklist.d')}`
}

function banDurationText(seconds: number): string {
  if (!seconds || seconds <= 0) return t('blocklist.durationPermanent')
  return formatDuration(seconds)
}
</script>

<style scoped lang="scss">
.card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;

  h3 {
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text);
    margin: 0;
  }
}

.hint {
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);
  margin-bottom: 8px;
}

.modes-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: var(--nc-space-3);
  margin-top: var(--nc-space-3);
}

@media (max-width: 1100px) {
  .modes-grid { grid-template-columns: repeat(2, 1fr); }
}

@media (max-width: 560px) {
  .modes-grid { grid-template-columns: 1fr; }
}

.mode-card {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 14px 14px;
  border-radius: var(--nc-radius);
  border: 1.5px solid var(--el-border-color);
  background: var(--nc-bg-card);
  cursor: pointer;
  transition: all .15s;

  &:hover {
    border-color: var(--nc-primary);
    background: var(--nc-bg);
  }

  &.active {
    box-shadow: var(--nc-ring-indigo);
  }

  &.loose.active   { border-color: var(--nc-success); background: var(--nc-success-soft); }
  &.medium.active  { border-color: var(--nc-primary); background: var(--nc-primary-soft); }
  &.strict.active  { border-color: var(--nc-danger); background: var(--nc-danger-soft); }
  &.custom.active  { border-color: var(--nc-violet); background: var(--nc-violet-soft); }

  .mode-icon {
    flex-shrink: 0;
    width: 36px;
    height: 36px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--nc-radius-md);
    background: var(--nc-bg-subtle);
  }

  &.loose .mode-icon  { background: var(--nc-success-soft-2); color: var(--nc-success); }
  &.medium .mode-icon { background: var(--nc-primary-soft-2); color: var(--nc-primary); }
  &.strict .mode-icon { background: var(--nc-danger-soft-2); color: var(--nc-danger); }
  &.custom .mode-icon { background: var(--nc-violet-soft); color: var(--nc-violet); }

  .mode-body { flex: 1; }
  .mode-name {
    font-size: 14px;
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

.readonly-banner {
  padding: 8px 12px;
  margin-bottom: 16px;
  background: var(--nc-primary-soft);
  border-left: 3px solid var(--nc-primary);
  border-radius: var(--nc-radius-sm);
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.detector-row {
  padding: 14px 0;
  border-bottom: 1px dashed var(--el-border-color-lighter);

  &:last-child {
    border-bottom: none;
  }

  .d-head {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;

    .d-name {
      font-size: 13px;
      font-weight: 600;
      color: var(--nc-text);
    }

    .d-desc {
      font-size: 11px;
      color: var(--nc-text-secondary);
    }
  }

  .d-fields {
    display: flex;
    gap: 24px;
    flex-wrap: wrap;
    margin-left: 50px;
  }

  .field {
    display: flex;
    align-items: center;
    gap: 8px;

    label {
      font-size: 12px;
      color: var(--nc-text-secondary);
    }

    .unit {
      font-size: 11px;
      color: var(--nc-text-secondary);
    }
  }
}
</style>
