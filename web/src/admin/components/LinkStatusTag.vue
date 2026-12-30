<template>
  <el-tag :type="tagType" size="small" round>{{ label }}</el-tag>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  status: 'active' | 'paused' | 'expired'
}>()

const { t } = useI18n()

const tagType = computed(() => {
  const map = { active: 'success', paused: 'warning', expired: 'info' } as const
  return map[props.status]
})

const label = computed(() => {
  const map = {
    active: t('links.active'),
    paused: t('links.paused'),
    expired: t('links.expired'),
  }
  return map[props.status]
})
</script>
