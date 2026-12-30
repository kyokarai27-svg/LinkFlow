<template>
  <div class="region-picker">
    <!-- 步骤 1: 选国家(单选,作为筛选上下文) -->
    <el-select
      v-model="contextCountry"
      filterable
      :placeholder="t('cloak.regionPickCountryFirst')"
      style="width: 200px"
      size="small"
    >
      <el-option
        v-for="c in allCountries"
        :key="c.code"
        :value="c.code"
        :label="`${c.flag} ${c.name}`"
      >
        <span class="country-row">
          <span class="flag">{{ c.flag }}</span>
          <span>{{ c.name }}</span>
          <span class="iso">{{ c.code }}</span>
        </span>
      </el-option>
    </el-select>

    <!-- 步骤 2: 选该国家下的地区(多选)+ 允许手动输入兜底 -->
    <div class="region-values">
      <el-select
        :model-value="modelValue"
        multiple
        filterable
        allow-create
        default-first-option
        collapse-tags
        collapse-tags-tooltip
        :placeholder="placeholderText"
        :disabled="!contextCountry"
        style="width: 100%"
        size="small"
        @update:model-value="$emit('update:modelValue', $event)"
      >
        <el-option
          v-for="r in regionOptions"
          :key="r.code"
          :value="r.name"
          :label="regionLabel(r.name)"
        >
          <span class="region-row">
            <span class="name">{{ regionLabel(r.name) }}</span>
            <span class="iso">{{ r.code }}</span>
          </span>
        </el-option>
      </el-select>
      <div v-if="contextCountry && regionOptions.length === 0" class="region-empty-hint">
        {{ t('cloak.regionEmpty') }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAllCountries, type CountryItem } from '@/admin/composables/useCountries'
import { getRegionsOfCountry, type RegionItem } from '@/admin/composables/useRegions'
import { cnProvinceName } from '@/admin/composables/cnLocalNames'

defineProps<{ modelValue: string[] }>()
defineEmits<{ (e: 'update:modelValue', v: string[]): void }>()

const { t, locale } = useI18n()

const allCountries = ref<CountryItem[]>([])
const contextCountry = ref('')

onMounted(() => {
  allCountries.value = getAllCountries(locale.value)
  // 默认选第一个常用国家方便快速使用
  contextCountry.value = 'US'
})

// 地区数据改为异步加载(见 useRegions:8.6MB 的城市库按需拉取),
// 所以这里从 computed 换成 ref + watch。
const regionOptions = ref<RegionItem[]>([])
const regionsLoading = ref(false)

// seq 防竞态:快速切换国家时,先发的请求可能后返回,
// 不加序号校验就会用旧国家的数据覆盖新国家的。
let seq = 0
watch(
  contextCountry,
  async (code) => {
    const mine = ++seq
    if (!code) {
      regionOptions.value = []
      return
    }
    regionsLoading.value = true
    try {
      const list = await getRegionsOfCountry(code)
      if (mine === seq) regionOptions.value = list
    } finally {
      if (mine === seq) regionsLoading.value = false
    }
  },
  { immediate: true },
)

const placeholderText = computed(() => {
  if (!contextCountry.value) return t('cloak.regionPickCountryFirst')
  if (regionsLoading.value) return t('common.loading')
  if (regionOptions.value.length === 0) return t('cloak.regionTypeFreeform')
  return t('cloak.regionPickValues')
})

// 中文 locale + 中国国家时把英文省名替换成中文(value 不变)
function regionLabel(name: string): string {
  if (locale.value.startsWith('zh') && contextCountry.value === 'CN') {
    const cn = cnProvinceName(name)
    if (cn) return `${cn} (${name})`
  }
  return name
}
</script>

<style scoped lang="scss">
.region-picker {
  display: flex;
  gap: 8px;
  width: 100%;
  align-items: flex-start;
}

.region-values {
  flex: 1;
  min-width: 0;
}

.region-empty-hint {
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--nc-warning-dark);
}

.country-row,
.region-row {
  display: flex;
  align-items: center;
  gap: 8px;

  .flag {
    font-size: 16px;
  }

  .iso {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 11px;
    color: var(--nc-text-secondary);
    margin-left: auto;
  }

  .name {
    flex: 1;
    font-size: 13px;
  }
}
</style>
