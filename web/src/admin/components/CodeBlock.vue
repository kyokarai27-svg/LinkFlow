<template>
  <div class="code-block" :class="['lang-' + language]">
    <div class="code-top">
      <span class="lang-badge">{{ language }}</span>
      <div class="top-actions">
        <el-button size="small" text :icon="DocumentCopy" @click="copy">
          {{ copied ? t('common.copied') : t('common.copy') }}
        </el-button>
        <el-button size="small" text :icon="Download" @click="download">
          {{ t('common.download') }}
        </el-button>
      </div>
    </div>
    <pre class="code-body"><code>{{ code }}</code></pre>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { DocumentCopy, Download } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

const props = defineProps<{
  code: string
  language?: string
  filename?: string
}>()

const { t } = useI18n()
const copied = ref(false)

async function copy() {
  try {
    await navigator.clipboard.writeText(props.code)
    copied.value = true
    ElMessage.success(t('common.copied'))
    setTimeout(() => { copied.value = false }, 2000)
  } catch {
    ElMessage.error('Copy failed')
  }
}

function download() {
  const ext = extFromLang(props.language || 'txt')
  const name = props.filename || `snippet.${ext}`
  const blob = new Blob([props.code], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

function extFromLang(lang: string): string {
  switch (lang) {
    case 'html': return 'html'
    case 'javascript':
    case 'js': return 'js'
    case 'bash':
    case 'shell': return 'sh'
    case 'python': return 'py'
    case 'json': return 'json'
    default: return 'txt'
  }
}
</script>

<style scoped lang="scss">
.code-block {
  background: #0b0c0f;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: var(--nc-radius);
  overflow: hidden;
  box-shadow: var(--nc-shadow-md);
}

.code-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 14px;
  background: #14151a;
  border-bottom: 1px solid rgba(255, 255, 255, 0.07);

  .lang-badge {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 11px;
    font-weight: 600;
    color: #a1a1aa;
    text-transform: uppercase;
    letter-spacing: 0.06em;
  }

  .top-actions {
    display: flex;
    gap: 4px;

    :deep(.el-button) {
      color: #a1a1aa;
      font-size: 12px;

      &:hover {
        color: #fafafa;
        background: rgba(255, 255, 255, 0.08);
      }
    }
  }
}

.code-body {
  margin: 0;
  padding: 16px;
  max-height: 500px;
  overflow: auto;
  background: #0b0c0f;
  color: #e4e4e7;
  font-family: 'SF Mono', Monaco, Consolas, 'Liberation Mono', monospace;
  font-size: 12.5px;
  line-height: 1.65;

  code {
    background: transparent;
    color: inherit;
    font-family: inherit;
    white-space: pre;
  }
}

// lang tints
// 这三个是深色代码底上的语法色,刻意不走全局 token:
// 全局 token 是为浅底调的,搬到 #1e293b 深底上对比度会明显不够。
.lang-html .code-top .lang-badge { color: #f472b6; }
.lang-bash .code-top .lang-badge { color: #34d399; }
.lang-javascript .code-top .lang-badge,
.lang-js .code-top .lang-badge { color: #fbbf24; }
</style>
