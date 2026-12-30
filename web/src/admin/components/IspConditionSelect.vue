<template>
  <div class="isp-cond" v-loading="store.loading && !store.allLoaded">
    <!-- 有数据 → 显示富选择器 -->
    <el-select
      v-if="store.allForSelector.length > 0"
      :model-value="modelValue"
      multiple
      filterable
      collapse-tags
      collapse-tags-tooltip
      :placeholder="t('cloak.ispPickValues')"
      :filter-method="filterMethod"
      style="width: 100%"
      size="small"
      @update:model-value="$emit('update:modelValue', $event)"
    >
      <el-option
        v-for="isp in displayedIsps"
        :key="isp.id"
        :value="isp.isp"
        :label="isp.isp"
      >
        <div class="opt-row">
          <span class="opt-name">{{ isp.isp }}</span>
          <span class="opt-asn">{{ isp.asn }}</span>
          <span class="opt-flag">{{ flagEmoji(isp.country) }}</span>
          <span class="opt-cat" :class="isp.category">
            {{ t(`isp.categories.${isp.category}`) }}
          </span>
          <span class="opt-hits">{{ isp.hitCount }}</span>
        </div>
      </el-option>
    </el-select>

    <!-- 无数据 → 空状态引导 -->
    <div v-else class="empty">
      <el-icon :size="14" class="empty-icon"><InfoFilled /></el-icon>
      <div class="empty-text">
        <div class="empty-title">{{ t('cloak.ispEmptyTitle') }}</div>
        <div class="empty-desc">
          {{ t('cloak.ispEmptyDesc') }}
          <router-link to="/isp" class="empty-link">{{ t('cloak.ispGoTo') }} →</router-link>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { InfoFilled } from '@element-plus/icons-vue'
import { useIspClassificationsStore } from '@/admin/stores/ispClassifications'
import { flagEmoji } from '@/admin/composables/useCountries'

defineProps<{ modelValue: string[] }>()
defineEmits<{ (e: 'update:modelValue', v: string[]): void }>()

const { t } = useI18n()
const store = useIspClassificationsStore()

const filterText = ref('')

onMounted(() => store.loadAllForSelector())

function filterMethod(query: string) {
  filterText.value = (query || '').trim().toLowerCase()
}

const displayedIsps = computed(() => {
  if (!filterText.value) return store.allForSelector
  return store.allForSelector.filter((isp) => {
    return (
      isp.isp.toLowerCase().includes(filterText.value) ||
      isp.org.toLowerCase().includes(filterText.value) ||
      isp.asn.toLowerCase().includes(filterText.value)
    )
  })
})
</script>

<style scoped lang="scss">
.isp-cond {
  width: 100%;
}

.opt-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;

  .opt-name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--nc-text);
    font-weight: 500;
  }

  .opt-asn {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 10px;
    color: var(--nc-text-secondary);
  }

  .opt-flag {
    font-size: 13px;
  }

  .opt-cat {
    padding: 1px 6px;
    border-radius: var(--nc-radius-sm);
    font-size: 10px;
    font-weight: 600;
    background: var(--nc-bg-subtle);
    color: var(--nc-text-secondary);

    &.hosting { background: var(--nc-primary-soft-2); color: var(--nc-primary-text); }
    &.mobile { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
    &.residential { background: var(--nc-violet-soft); color: var(--nc-violet-text); }
    &.business { background: var(--nc-indigo-soft-2); color: var(--nc-indigo-text); }
    &.vpn { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
    &.proxy { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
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

  .empty-icon {
    color: var(--nc-warning);
    margin-top: 2px;
    flex-shrink: 0;
  }

  .empty-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--nc-warning-text);
  }

  .empty-desc {
    margin-top: 2px;
    font-size: 11px;
    color: var(--nc-warning-text);
    line-height: 1.6;
  }

  .empty-link {
    color: var(--nc-primary);
    margin-left: 4px;
    text-decoration: none;
    font-weight: 500;

    &:hover {
      text-decoration: underline;
    }
  }
}
</style>
