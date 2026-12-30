<template>
  <el-select
    :model-value="modelValue"
    multiple
    filterable
    collapse-tags
    collapse-tags-tooltip
    :placeholder="placeholder || t('cloak.countryPlaceholder')"
    :filter-method="filterMethod"
    style="width: 100%"
    size="small"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <el-option
      v-for="c in displayedCountries"
      :key="c.code"
      :value="c.code"
      :label="`${c.flag} ${c.name} (${c.code})`"
    >
      <span class="country-row">
        <span class="flag">{{ c.flag }}</span>
        <span class="name">{{ c.name }}</span>
        <span class="iso">{{ c.code }}</span>
      </span>
    </el-option>
  </el-select>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAllCountries, type CountryItem } from '@/admin/composables/useCountries'

const props = defineProps<{
  modelValue: string[]
  placeholder?: string
}>()
defineEmits<{ (e: 'update:modelValue', v: string[]): void }>()

const { t, locale } = useI18n()

const allCountries = ref<CountryItem[]>([])
const filterText = ref('')

onMounted(() => {
  allCountries.value = getAllCountries(locale.value)
})

// 输入时按 ISO code / 英文名 / 中文名同时模糊匹配
function filterMethod(query: string) {
  filterText.value = (query || '').trim().toLowerCase()
}

const displayedCountries = computed(() => {
  // 始终把已选项放在最前,避免 collapse 后用户看不到自己刚选的
  const selectedSet = new Set(props.modelValue)
  const matched = filterText.value
    ? allCountries.value.filter((c) => {
        return (
          c.code.toLowerCase().includes(filterText.value) ||
          c.name.toLowerCase().includes(filterText.value)
        )
      })
    : allCountries.value
  // 已选的合并进结果(可能不在过滤范围内)
  const selectedItems = allCountries.value.filter((c) => selectedSet.has(c.code))
  const merged: CountryItem[] = []
  const seen = new Set<string>()
  for (const c of [...selectedItems, ...matched]) {
    if (!seen.has(c.code)) {
      seen.add(c.code)
      merged.push(c)
    }
  }
  return merged
})
</script>

<style scoped lang="scss">
.country-row {
  display: flex;
  align-items: center;
  gap: 8px;

  .flag {
    font-size: 16px;
    flex-shrink: 0;
  }

  .name {
    flex: 1;
    font-size: 13px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .iso {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 11px;
    color: var(--nc-text-secondary);
  }
}
</style>
