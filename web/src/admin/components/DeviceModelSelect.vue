<template>
  <div class="dev-cond" v-loading="store.loading && !store.allLoaded">
    <el-select
      v-if="options.length > 0"
      :model-value="modelValue"
      multiple
      filterable
      collapse-tags
      collapse-tags-tooltip
      :placeholder="t('cloak.deviceModelPlaceholder')"
      style="width: 100%"
      size="small"
      @update:model-value="$emit('update:modelValue', $event)"
    >
      <el-option
        v-for="d in options"
        :key="d.id"
        :value="d.deviceName"
        :label="d.deviceName"
      >
        <div class="opt-row">
          <span class="opt-name">{{ d.deviceName }}</span>
          <span v-if="d.releaseYear > 0" class="opt-year">{{ d.releaseYear }}</span>
          <span class="opt-cat" :class="d.category">{{ t(`devices.categories.${d.category}`) }}</span>
          <span class="opt-hits">{{ d.hitCount }}</span>
        </div>
      </el-option>
    </el-select>

    <div v-else class="empty">
      <el-icon :size="14" class="empty-icon"><InfoFilled /></el-icon>
      <div class="empty-text">
        <div class="empty-title">{{ t('cloak.deviceEmptyTitle') }}</div>
        <div class="empty-desc">
          {{ t('cloak.deviceEmptyDesc') }}
          <router-link to="/devices" class="empty-link">{{ t('cloak.deviceGoTo') }} →</router-link>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { InfoFilled } from '@element-plus/icons-vue'
import { useDeviceFingerprintsStore } from '@/admin/stores/deviceFingerprints'

defineProps<{ modelValue: string[] }>()
defineEmits<{ (e: 'update:modelValue', v: string[]): void }>()

const { t } = useI18n()
const store = useDeviceFingerprintsStore()

onMounted(() => store.loadAllForSelector())

// 只显示已识别且 device_name 非空的设备
const options = computed(() => {
  return store.allForSelector.filter(
    (d) => d.deviceName && d.category !== 'unknown',
  )
})
</script>

<style scoped lang="scss">
.dev-cond { width: 100%; }

.opt-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;

  .opt-name {
    flex: 1;
    font-weight: 500;
    color: var(--nc-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .opt-year {
    font-size: 10px;
    color: var(--nc-text-secondary);
  }

  .opt-cat {
    padding: 1px 6px;
    border-radius: var(--nc-radius-sm);
    font-size: 10px;
    font-weight: 600;
    background: var(--nc-bg-subtle);
    color: var(--nc-text-secondary);

    &.phone { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
    &.desktop { background: var(--nc-primary-soft-2); color: var(--nc-primary-text); }
    &.tablet { background: var(--nc-violet-soft); color: var(--nc-violet-text); }
    &.tv { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
    &.wearable { background: var(--nc-pink-soft); color: var(--nc-pink-text); }
    &.bot { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
  }

  .opt-hits {
    font-size: 10px;
    color: var(--nc-text-secondary);
    min-width: 30px;
    text-align: right;
  }
}

.empty {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 12px;
  background: var(--nc-warning-soft);
  border: 1px dashed var(--nc-warning);
  border-radius: var(--nc-radius-md);

  .empty-icon { color: var(--nc-warning); margin-top: 2px; }
  .empty-title { font-size: 12px; font-weight: 600; color: var(--nc-warning-text); }
  .empty-desc { margin-top: 2px; font-size: 11px; color: var(--nc-warning-text); }
  .empty-link {
    color: var(--nc-primary);
    margin-left: 4px;
    text-decoration: none;
    font-weight: 500;
    &:hover { text-decoration: underline; }
  }
}
</style>
