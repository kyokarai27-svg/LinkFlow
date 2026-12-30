<template>
  <div class="city-picker">
    <!-- 步骤 1: 国家 -->
    <el-select
      v-model="contextCountry"
      filterable
      :placeholder="t('cloak.regionPickCountryFirst')"
      style="width: 160px"
      size="small"
      @change="onCountryChange"
    >
      <el-option
        v-for="c in allCountries"
        :key="c.code"
        :value="c.code"
        :label="`${c.flag} ${c.name}`"
      >
        <span class="opt-row">
          <span class="flag">{{ c.flag }}</span>
          <span>{{ c.name }}</span>
          <span class="iso">{{ c.code }}</span>
        </span>
      </el-option>
    </el-select>

    <!-- 步骤 2: 州/省(可选;若为空允许直接选城市)-->
    <el-select
      v-model="contextState"
      filterable
      clearable
      :placeholder="statePlaceholder"
      :disabled="!contextCountry || stateOptions.length === 0"
      style="width: 160px"
      size="small"
    >
      <el-option
        v-for="s in stateOptions"
        :key="s.code"
        :value="s.code"
        :label="provinceLabel(s.name)"
      >
        <span class="opt-row">
          <span>{{ provinceLabel(s.name) }}</span>
          <span class="iso">{{ s.code }}</span>
        </span>
      </el-option>
    </el-select>

    <!-- 步骤 3: 城市(多选)+ 兜底允许手动输入 -->
    <div class="city-values">
      <el-select
        :model-value="modelValue"
        multiple
        filterable
        allow-create
        default-first-option
        collapse-tags
        collapse-tags-tooltip
        :placeholder="cityPlaceholder"
        :disabled="!contextCountry"
        style="width: 100%"
        size="small"
        @update:model-value="$emit('update:modelValue', $event)"
      >
        <el-option
          v-for="c in cityOptions"
          :key="c.name"
          :value="c.name"
          :label="cityLabel(c.name)"
        />
      </el-select>
      <div v-if="contextCountry && cityOptions.length === 0" class="city-empty-hint">
        {{ t('cloak.cityEmpty') }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAllCountries, type CountryItem } from '@/admin/composables/useCountries'
import {
  getRegionsOfCountry,
  getCitiesOfState,
  getCitiesOfCountry,
  type RegionItem,
  type CityItem,
} from '@/admin/composables/useRegions'
import { cnProvinceName, cnCityName } from '@/admin/composables/cnLocalNames'

defineProps<{ modelValue: string[] }>()
defineEmits<{ (e: 'update:modelValue', v: string[]): void }>()

const { t, locale } = useI18n()

const allCountries = ref<CountryItem[]>([])
const contextCountry = ref('')
const contextState = ref('')

onMounted(() => {
  allCountries.value = getAllCountries(locale.value)
  contextCountry.value = 'US'
})

// 地区/城市数据改为异步加载(见 useRegions),computed → ref + watch
const stateOptions = ref<RegionItem[]>([])
const cityOptions = ref<CityItem[]>([])
const listLoading = ref(false)

// seq 防竞态:国家/州切得快时,先发的请求可能后返回,
// 不校验序号就会用旧选择的数据覆盖新选择的。
let seq = 0

watch(
  [contextCountry, contextState],
  async ([country, state]) => {
    const mine = ++seq
    if (!country) {
      stateOptions.value = []
      cityOptions.value = []
      return
    }
    listLoading.value = true
    try {
      const states = await getRegionsOfCountry(country)
      if (mine !== seq) return
      stateOptions.value = states

      // 城市源:选了州 → 该州城市;该国压根没有州划分 → 直接列全国城市
      let cities: CityItem[] = []
      if (state) {
        cities = await getCitiesOfState(country, state)
      } else if (states.length === 0) {
        cities = await getCitiesOfCountry(country)
      }
      if (mine === seq) cityOptions.value = cities
    } finally {
      if (mine === seq) listLoading.value = false
    }
  },
  { immediate: true },
)

const statePlaceholder = computed(() => {
  if (!contextCountry.value) return t('cloak.regionPickCountryFirst')
  if (listLoading.value) return t('common.loading')
  if (stateOptions.value.length === 0) return t('cloak.cityNoState')
  return t('cloak.cityPickState')
})

const cityPlaceholder = computed(() => {
  if (!contextCountry.value) return t('cloak.regionPickCountryFirst')
  if (listLoading.value) return t('common.loading')
  if (stateOptions.value.length > 0 && !contextState.value) return t('cloak.cityPickStateFirst')
  if (cityOptions.value.length === 0) return t('cloak.cityTypeFreeform')
  return t('cloak.cityPickValues')
})

function onCountryChange() {
  contextState.value = ''
}

// 中文 locale + 中国时把英文地名替换成中文(value 不变)
function provinceLabel(name: string): string {
  if (locale.value.startsWith('zh') && contextCountry.value === 'CN') {
    const cn = cnProvinceName(name)
    if (cn) return `${cn} (${name})`
  }
  return name
}

function cityLabel(name: string): string {
  if (locale.value.startsWith('zh') && contextCountry.value === 'CN') {
    const cn = cnCityName(name)
    if (cn) return `${cn} (${name})`
  }
  return name
}
</script>

<style scoped lang="scss">
.city-picker {
  display: flex;
  gap: 8px;
  width: 100%;
  align-items: flex-start;
  flex-wrap: wrap;
}

.city-values {
  flex: 1 1 220px;
  min-width: 200px;
}

.city-empty-hint {
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--nc-warning-dark);
}

.opt-row {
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
}
</style>
