<template>
  <div class="os-cond" v-loading="store.loading && !store.allLoaded">
    <el-select
      :model-value="modelValue"
      multiple
      filterable
      allow-create
      default-first-option
      collapse-tags
      collapse-tags-tooltip
      :placeholder="t('cloak.osVersionPlaceholder')"
      style="width: 100%"
      size="small"
      @update:model-value="$emit('update:modelValue', $event)"
    >
      <el-option-group
        v-for="grp in grouped"
        :key="grp.os"
        :label="grp.os"
      >
        <el-option
          v-for="ver in grp.versions"
          :key="grp.os + ver"
          :value="`${grp.os} ${ver}`"
          :label="`${grp.os} ${ver}`"
        />
      </el-option-group>
    </el-select>
    <div v-if="grouped.length === 0" class="hint">{{ t('cloak.osVersionEmpty') }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDeviceFingerprintsStore } from '@/admin/stores/deviceFingerprints'

defineProps<{ modelValue: string[] }>()
defineEmits<{ (e: 'update:modelValue', v: string[]): void }>()

const { t } = useI18n()
const store = useDeviceFingerprintsStore()

onMounted(() => store.loadAllForSelector())

// 按 OS 分组的版本列表
const grouped = computed(() => {
  const map = new Map<string, Set<string>>()
  for (const d of store.allForSelector) {
    if (!d.os || !d.osVersion) continue
    if (!map.has(d.os)) map.set(d.os, new Set())
    map.get(d.os)!.add(d.osVersion)
  }
  const out = Array.from(map.entries()).map(([os, set]) => ({
    os,
    versions: Array.from(set).sort((a, b) => {
      // 数字版本降序
      const na = parseFloat(a)
      const nb = parseFloat(b)
      if (!isNaN(na) && !isNaN(nb)) return nb - na
      return a.localeCompare(b)
    }),
  }))
  return out.sort((a, b) => a.os.localeCompare(b.os))
})
</script>

<style scoped lang="scss">
.os-cond { width: 100%; }

.hint {
  margin-top: 4px;
  font-size: 11px;
  color: var(--nc-text-secondary);
}
</style>
