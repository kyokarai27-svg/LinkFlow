<template>
  <el-tooltip :content="copied ? t('common.copied') : t('common.copy')" placement="top">
    <el-button
      :icon="copied ? Check : DocumentCopy"
      size="small"
      text
      :class="['copy-icon-btn', { 'is-copied': copied }]"
      @click="handleCopy"
    />
  </el-tooltip>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, DocumentCopy } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

const props = defineProps<{
  text: string
}>()

const { t } = useI18n()
const copied = ref(false)

async function handleCopy() {
  try {
    await navigator.clipboard.writeText(props.text)
    copied.value = true
    ElMessage.success(t('common.copied'))
    setTimeout(() => { copied.value = false }, 2000)
  } catch {
    ElMessage.error('Copy failed')
  }
}
</script>

<style scoped lang="scss">
.copy-icon-btn {
  width: 26px;
  height: 26px;
  padding: 0;
  border-radius: 6px;
  color: var(--nc-text-muted);

  &:hover {
    color: var(--nc-text-strong);
    background: var(--nc-bg-muted);
  }

  &.is-copied {
    color: var(--nc-success);
  }
}
</style>
