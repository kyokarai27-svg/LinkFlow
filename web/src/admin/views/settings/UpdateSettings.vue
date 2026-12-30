<template>
  <div class="update-settings">
    <div class="version-card" :class="{ 'has-update': store.hasUpdate }">
      <div class="ver-header">
        <div class="ver-icon">
          <el-icon :size="28"><Upload /></el-icon>
        </div>
        <div class="ver-info">
          <div class="ver-current">
            {{ t('settings.update.currentVersion') }}
            <span class="ver-num">v{{ store.currentVersion || '...' }}</span>
          </div>
          <div v-if="store.hasUpdate" class="ver-latest">
            {{ t('settings.update.latestVersion') }}
            <span class="ver-num new">v{{ store.latestVersion }}</span>
            <el-tag size="small" type="warning" effect="plain" class="ver-tag">
              {{ t('settings.update.newAvailable') }}
            </el-tag>
          </div>
          <div v-else-if="store.checked" class="ver-latest up-to-date">
            {{ t('settings.update.upToDate') }}
          </div>
        </div>
      </div>

      <div class="ver-actions">
        <el-button
          v-if="store.hasUpdate && !store.updating"
          type="primary"
          :icon="Upload"
          @click="store.applyUpdate"
        >
          {{ t('settings.update.updateNow') }}
        </el-button>
        <el-button
          :icon="Refresh"
          :loading="store.checking"
          @click="store.checkUpdate"
          :disabled="store.updating"
        >
          {{ t('settings.update.checkNow') }}
        </el-button>
      </div>
    </div>

    <!-- 更新进度 -->
    <div v-if="store.updateState === 'updating'" class="progress-card">
      <div class="up-spinner" />
      <div class="up-text">
        <h4>{{ t('settings.update.updating') }}</h4>
        <p>{{ t('settings.update.doNotClose') }}</p>
      </div>
      <div class="up-steps">
        <div :class="['up-step', { done: store.updateStep >= 1 }]">1. {{ t('settings.update.stepDownload') }}</div>
        <div :class="['up-step', { done: store.updateStep >= 2 }]">2. {{ t('settings.update.stepReplace') }}</div>
        <div :class="['up-step', { done: store.updateStep >= 3 }]">3. {{ t('settings.update.stepRestart') }}</div>
      </div>
    </div>

    <div v-if="store.updateState === 'done'" class="progress-card done">
      <div class="up-done-icon">✓</div>
      <h4>{{ t('settings.update.doneTitle') }}</h4>
      <p>{{ t('settings.update.doneDesc') }}</p>
    </div>

    <div v-if="store.updateState === 'error'" class="progress-card error">
      <div class="up-error-icon">✗</div>
      <h4>{{ t('settings.update.errorTitle') }}</h4>
      <p>{{ store.updateError }}</p>
      <div class="code-block" style="margin-top: 12px">
        <code>bash ./update.sh</code>
        <el-button text size="small" class="copy-btn" @click="copyCmd">
          <el-icon><CopyDocument /></el-icon>
        </el-button>
      </div>
    </div>

    <!-- 更新日志 -->
    <div v-if="store.hasUpdate && store.changelog && !store.updating" class="changelog-card">
      <h4>{{ t('settings.update.changelog') }}</h4>
      <div class="changelog-body" v-html="renderChangelog(store.changelog)" />
      <div v-if="store.publishedAt" class="changelog-date">
        {{ t('settings.update.publishedAt') }} {{ formatDate(store.publishedAt) }}
      </div>
    </div>

  </div>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Upload, Refresh, CopyDocument } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useSystemStore } from '@/admin/stores/system'

const { t } = useI18n()
const store = useSystemStore()

onMounted(() => {
  if (!store.checked) store.checkUpdate()
})

function renderChangelog(md: string): string {
  return md
    .replace(/^### (.+)$/gm, '<h5>$1</h5>')
    .replace(/^## (.+)$/gm, '<h4>$1</h4>')
    .replace(/^- (.+)$/gm, '<li>$1</li>')
    .replace(/(<li>.*<\/li>)/s, '<ul>$1</ul>')
    .replace(/\n/g, '<br>')
}

function formatDate(iso: string): string {
  if (!iso) return ''
  return new Date(iso).toLocaleDateString('zh-CN')
}

function copyCmd() {
  navigator.clipboard.writeText(
    'bash ./update.sh'
  )
  ElMessage.success(t('settings.update.copied'))
}
</script>

<style scoped lang="scss">
.update-settings {
  max-width: 680px;
}

.version-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 20px 24px;
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--nc-radius);
  margin-bottom: 20px;

  &.has-update {
    background: var(--nc-warning-soft);
    border-color: var(--nc-warning-border);
  }

  .ver-header {
    display: flex;
    align-items: center;
    gap: 16px;
  }

  .ver-icon {
    width: 48px;
    height: 48px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--nc-radius);
    background: rgba(59, 130, 246, 0.1);
    color: var(--nc-primary);
  }

  &.has-update .ver-icon {
    background: rgba(245, 158, 11, 0.1);
    color: var(--nc-warning);
  }

  .ver-current {
    font-size: 14px;
    color: var(--nc-text-secondary);
  }

  .ver-num {
    font-weight: 600;
    color: var(--nc-text);
    margin-left: 4px;

    &.new {
      color: var(--nc-warning);
    }
  }

  .ver-latest {
    margin-top: 4px;
    font-size: 13px;
    color: var(--nc-text-secondary);
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .up-to-date {
    margin-top: 4px;
    font-size: 13px;
    color: var(--nc-success);
    font-weight: 500;
  }
}

.progress-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 28px 24px;
  background: var(--nc-bg);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--nc-radius);
  margin-bottom: 16px;
  text-align: center;

  h4 { margin: 0 0 4px; font-size: 16px; color: var(--nc-text); }
  p { margin: 0; font-size: 13px; color: var(--nc-text-secondary); }

  &.done { background: var(--nc-success-soft); border-color: var(--nc-success-border); }
  &.error { background: var(--nc-danger-soft); border-color: var(--nc-danger-border); }
}

.up-spinner {
  width: 40px; height: 40px; margin-bottom: 12px;
  border: 3px solid var(--nc-border); border-top-color: var(--nc-primary);
  border-radius: var(--nc-radius-full);
  animation: up-spin 0.8s linear infinite;
}
@keyframes up-spin { to { transform: rotate(360deg); } }

.up-text {
  margin-bottom: 16px;
  h4 { margin: 0 0 4px; }
  p { margin: 0; font-size: 13px; color: var(--nc-text-secondary); }
}

.up-steps {
  display: flex; gap: 12px;
}
.up-step {
  padding: 6px 14px; border-radius: var(--nc-radius-md); font-size: 13px;
  color: var(--nc-text-muted); background: var(--nc-bg-card); border: 1px solid var(--nc-border);
  transition: all 0.3s;
}
.up-step.done {
  color: var(--nc-success); background: var(--nc-success-soft); border-color: var(--nc-success-border); font-weight: 600;
}

.up-done-icon, .up-error-icon {
  width: 44px; height: 44px; margin-bottom: 12px;
  display: flex; align-items: center; justify-content: center;
  border-radius: var(--nc-radius-full); font-size: 24px; font-weight: 700;
}
.up-done-icon { background: var(--nc-success-soft-2); color: var(--nc-success-dark); }
.up-error-icon { background: var(--nc-danger-soft-2); color: var(--nc-danger-dark); }

.changelog-card {
  padding: 16px 20px;
  background: var(--nc-bg-card);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--nc-radius);
  margin-bottom: 16px;

  h4 {
    margin: 0 0 12px;
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.changelog-body {
  font-size: 13px;
  line-height: 1.8;
  color: var(--nc-text-secondary);

  :deep(ul) {
    margin: 4px 0;
    padding-left: 18px;
  }

  :deep(li) {
    margin: 2px 0;
  }

  :deep(h4), :deep(h5) {
    margin: 8px 0 4px;
    font-size: 13px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.changelog-date {
  margin-top: 10px;
  font-size: 12px;
  color: var(--nc-text-muted);
}

.guide-content {
  p {
    margin: 0 0 10px;
    font-size: 13px;
    color: var(--nc-text-secondary);
  }
}

.code-block {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  background: var(--nc-surface-inverse);
  border-radius: var(--nc-radius-md);

  code {
    flex: 1;
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 12px;
    color: var(--nc-border);
    word-break: break-all;
  }

  .copy-btn {
    color: var(--nc-text-muted);
    &:hover { color: var(--nc-text-on-accent); }
  }
}

</style>
