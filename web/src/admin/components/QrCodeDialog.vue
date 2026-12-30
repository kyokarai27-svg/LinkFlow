<template>
  <el-dialog
    :model-value="modelValue"
    :title="title || t('common.qrCode')"
    width="380px"
    align-center
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="qr-box">
      <div class="qr-canvas-wrap" v-loading="generating">
        <img v-if="dataUrl" :src="dataUrl" :alt="url" class="qr-img" />
      </div>
      <div v-if="subtitle" class="qr-subtitle">{{ subtitle }}</div>
      <div class="qr-url-row">
        <code class="qr-url">{{ url }}</code>
        <CopyButton :text="url" />
      </div>
    </div>
    <template #footer>
      <el-button @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!dataUrl" @click="downloadPng">
        {{ t('common.downloadQr') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import QRCode from 'qrcode'
import CopyButton from './CopyButton.vue'

const props = defineProps<{
  modelValue: boolean
  url: string
  title?: string
  subtitle?: string
  filename?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

const { t } = useI18n()
const dataUrl = ref('')
const generating = ref(false)

async function renderQr() {
  if (!props.modelValue || !props.url) return
  generating.value = true
  try {
    dataUrl.value = await QRCode.toDataURL(props.url, {
      width: 260,
      margin: 2,
      errorCorrectionLevel: 'M',
      color: {
        dark: '#0f172a',
        light: '#ffffff',
      },
    })
  } finally {
    generating.value = false
  }
}

watch(() => [props.modelValue, props.url], renderQr, { immediate: true })

function downloadPng() {
  if (!dataUrl.value) return
  const a = document.createElement('a')
  a.href = dataUrl.value
  a.download = (props.filename || 'qrcode') + '.png'
  document.body.appendChild(a)
  a.click()
  a.remove()
}
</script>

<style scoped lang="scss">
.qr-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}

.qr-canvas-wrap {
  width: 232px;
  height: 232px;
  padding: 14px;
  background: #ffffff;
  border: 1px solid var(--nc-border);
  border-radius: 12px;
  box-shadow: var(--nc-shadow);
  display: flex;
  align-items: center;
  justify-content: center;
}

.qr-img {
  width: 100%;
  height: 100%;
  display: block;
}

.qr-subtitle {
  font-size: 13px;
  color: var(--nc-text-secondary);
  text-align: center;
}

.qr-url-row {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.qr-url {
  font-size: 12px;
  color: var(--nc-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
