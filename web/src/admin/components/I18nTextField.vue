<template>
  <div class="i18n-field">
    <el-input
      :model-value="modelValue"
      :type="textarea ? 'textarea' : 'text'"
      :rows="textarea ? rows : undefined"
      :placeholder="placeholder"
      @update:model-value="emit('update:modelValue', String($event))"
    />

    <div class="i18n-bar">
      <button type="button" class="i18n-toggle" @click="expanded = !expanded">
        <span>{{ expanded ? '收起多语言文案' : '多语言文案配置' }}</span>
        <span v-if="entryCount > 0" class="i18n-count tabular-nums">{{ entryCount }}</span>
      </button>
      <span v-if="entryCount > 0 && !expanded" class="i18n-preview-codes mono">
        {{ Object.keys(entries).slice(0, 6).join(' · ') }}{{ entryCount > 6 ? ' …' : '' }}
      </span>
    </div>

    <div v-if="expanded" class="i18n-panel">
      <div v-if="quickPresets.length > 0" class="i18n-quick-row">
        <span class="i18n-quick-label">常用语种：</span>
        <button
          v-for="q in quickPresets"
          :key="q.code"
          type="button"
          class="i18n-quick-chip"
          @click="addLocaleByCode(q.code)"
        >
          + {{ q.short }}
        </button>
      </div>

      <div class="i18n-add-row">
        <el-select
          v-model="pickLang"
          size="small"
          filterable
          placeholder="更多语种（默认回落上方主文案）"
          style="flex: 1"
        >
          <el-option
            v-for="opt in availableLangs"
            :key="opt.code"
            :value="opt.code"
            :label="opt.label"
          />
        </el-select>
        <el-button size="small" :disabled="!pickLang" @click="addLocale">添加</el-button>
      </div>

      <div v-if="entryCount === 0" class="i18n-empty">
        未配置特定语种覆盖时，落地页与更新弹窗会自动使用上方默认文案。
      </div>

      <div v-else class="i18n-list">
        <div v-for="(val, code) in entries" :key="code" class="i18n-row">
          <div class="i18n-row-head">
            <span class="i18n-lang-tag">
              <strong class="mono">{{ code }}</strong>
              <span>{{ langLabel(String(code)) }}</span>
              <em v-if="isRtl(String(code))" class="i18n-rtl-pill mono">RTL</em>
            </span>
            <button type="button" class="i18n-rm" @click="removeLocale(String(code))">移除</button>
          </div>
          <el-input
            :model-value="val"
            :type="textarea ? 'textarea' : 'text'"
            :rows="textarea ? Math.max(2, rows - 1) : undefined"
            size="small"
            :dir="isRtl(String(code)) ? 'rtl' : 'ltr'"
            :placeholder="`输入 ${langLabel(String(code))} 文案`"
            @update:model-value="updateLocale(String(code), String($event))"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  SUPPORTED_LOCALE_OPTIONS,
  RTL_LOCALE_CODES,
  normalizeLocaleCode,
} from '@/admin/constants/locales'

const props = withDefaults(
  defineProps<{
    modelValue: string
    i18nJson?: string
    textarea?: boolean
    rows?: number
    placeholder?: string
  }>(),
  {
    i18nJson: '',
    textarea: false,
    rows: 3,
    placeholder: '',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'update:i18nJson', v: string): void
}>()

const LOCALE_OPTIONS = SUPPORTED_LOCALE_OPTIONS

function parseMap(raw?: string): Record<string, string> {
  if (!raw || !raw.trim()) return {}
  try {
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      const out: Record<string, string> = {}
      for (const [k, v] of Object.entries(parsed)) {
        if (typeof v === 'string') {
          const normKey = normalizeLocaleCode(k)
          if (normKey && (!(normKey in out) || k === normKey)) {
            out[normKey] = v
          }
        }
      }
      return out
    }
  } catch {
    // ignore malformed json
  }
  return {}
}

const entries = ref<Record<string, string>>(parseMap(props.i18nJson))
const expanded = ref(false)
const pickLang = ref('')

watch(
  () => props.i18nJson,
  (next) => {
    const parsed = parseMap(next)
    if (JSON.stringify(parsed) !== JSON.stringify(entries.value)) {
      entries.value = parsed
    }
  },
)

const RTL_CODES = RTL_LOCALE_CODES
const QUICK_PRESET_LIST = [
  { code: 'en', short: 'English' },
  { code: 'zh-TW', short: '繁體中文' },
  { code: 'ja', short: '日本語' },
  { code: 'ko', short: '한국어' },
  { code: 'es', short: 'Español' },
  { code: 'ar', short: 'العربية' },
]

const entryCount = computed(() => Object.keys(entries.value).length)

const quickPresets = computed(() =>
  QUICK_PRESET_LIST.filter((q) => !(q.code in entries.value)),
)

const availableLangs = computed(() =>
  LOCALE_OPTIONS.filter((o) => !(o.code in entries.value)),
)

function isRtl(code: string) {
  return RTL_CODES.has(code)
}

function langLabel(code: string) {
  return LOCALE_OPTIONS.find((o) => o.code === code)?.label || code
}

function emitSerialized() {
  const cleaned: Record<string, string> = {}
  for (const [k, v] of Object.entries(entries.value)) {
    if (v.trim()) cleaned[k] = v
  }
  emit('update:i18nJson', Object.keys(cleaned).length > 0 ? JSON.stringify(cleaned) : '')
}

function addLocaleByCode(code: string) {
  if (!code || code in entries.value) return
  entries.value = { ...entries.value, [code]: '' }
}

function addLocale() {
  if (!pickLang.value) return
  addLocaleByCode(pickLang.value)
  pickLang.value = ''
}

function updateLocale(code: string, val: string) {
  entries.value = { ...entries.value, [code]: val }
  emitSerialized()
}

function removeLocale(code: string) {
  const next = { ...entries.value }
  delete next[code]
  entries.value = next
  emitSerialized()
}
</script>

<style scoped lang="scss">
.i18n-field {
  width: 100%;
}

.i18n-bar {
  margin-top: 6px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.i18n-toggle {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
  color: var(--nc-text-secondary);
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 0.14s ease, color 0.14s ease;

  &:hover {
    border-color: var(--nc-border-strong);
    color: var(--nc-text-strong);
  }
}

.i18n-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--nc-accent);
  color: var(--nc-bg-card);
  font-size: 10px;
  font-weight: 600;
}

.i18n-preview-codes {
  font-size: 11px;
  color: var(--nc-text-muted);
}

.i18n-panel {
  margin-top: 8px;
  padding: 10px 12px;
  border-radius: 9px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
}

.i18n-add-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.i18n-quick-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  margin-bottom: 8px;
}

.i18n-quick-label {
  font-size: 11px;
  color: var(--nc-text-muted);
}

.i18n-quick-chip {
  height: 22px;
  padding: 0 7px;
  border-radius: 5px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);
  color: var(--nc-text-secondary);
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 0.12s ease, color 0.12s ease;

  &:hover {
    border-color: var(--nc-border-strong);
    color: var(--nc-text-strong);
  }
}

.i18n-rtl-pill {
  font-style: normal;
  font-size: 9.5px;
  font-weight: 700;
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--nc-primary-soft);
  color: var(--nc-primary-text);
}

.i18n-empty {
  margin-top: 8px;
  font-size: 11.5px;
  color: var(--nc-text-muted);
}

.i18n-list {
  margin-top: 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.i18n-row {
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
}

.i18n-row-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.i18n-lang-tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--nc-text-secondary);

  strong {
    color: var(--nc-text-strong);
    font-size: 11px;
    padding: 1px 5px;
    border-radius: 4px;
    background: var(--nc-bg-muted);
  }
}

.i18n-rm {
  border: none;
  background: transparent;
  color: var(--nc-text-muted);
  font-size: 11.5px;
  cursor: pointer;

  &:hover {
    color: var(--nc-danger);
  }
}
</style>
