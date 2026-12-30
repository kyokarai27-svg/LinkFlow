<template>
  <div class="page-container">
    <PageHero
      :title="t('pixels.title')"
      subtitle="创建跨渠道转化像素，支持 JS SDK、1×1 图片像素、S2S 服务端回传与 Postback 通知"
      :badge="`${store.tasks.length} 个任务`"
      :icon="DataLine"
      accent="violet"
    >
      <template #actions>
        <el-button type="primary" :icon="Plus" @click="openCreate">
          {{ t('pixels.createTask') }}
        </el-button>
      </template>
    </PageHero>

    <!-- Intro banner -->
    <div class="intro-banner">
      <div class="intro-icon">
        <el-icon :size="22"><DataLine /></el-icon>
      </div>
      <div class="intro-body">
        <div class="intro-title">{{ t('pixels.introTitle') }}</div>
        <div class="intro-desc">{{ t('pixels.introDesc') }}</div>
      </div>
    </div>

    <!-- Filters -->
    <div class="card">
      <div class="filter-bar">
        <el-input
          v-model="store.searchKeyword"
          :placeholder="t('pixels.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          style="width: 320px"
          @input="onSearch"
        />
        <el-radio-group v-model="store.statusFilter" size="small" @change="onFilterChange">
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
          <el-radio-button value="active">{{ t('pixels.status.active') }}</el-radio-button>
          <el-radio-button value="paused">{{ t('pixels.status.paused') }}</el-radio-button>
          <el-radio-button value="archived">{{ t('pixels.status.archived') }}</el-radio-button>
        </el-radio-group>
      </div>

      <div v-loading="store.loading" class="pixel-grid">
        <div
          v-for="task in store.tasks"
          :key="task.id"
          class="pixel-card"
          :style="{ borderLeftColor: task.color }"
          @click="openDetail(task.id)"
        >
          <div class="card-top">
            <div class="name-block">
              <div class="name">{{ task.name }}</div>
              <div v-if="task.clientName" class="client">
                <el-icon :size="11"><User /></el-icon>
                {{ task.clientName }}
              </div>
            </div>
            <el-tag
              size="small"
              :type="statusTag(task.status)"
              effect="light"
            >
              {{ t(`pixels.status.${task.status}`) }}
            </el-tag>
          </div>

          <div class="token-row">
            <code class="token">{{ task.token }}</code>
            <CopyButton :text="task.token" @click.stop />
          </div>

          <div class="stats">
            <div class="stat">
              <div class="stat-value">{{ task.totalConversions.toLocaleString() }}</div>
              <div class="stat-label">{{ t('pixels.stats.events') }}</div>
            </div>
            <div class="stat">
              <div class="stat-value small">{{ lastAgo(task.lastConvertedAt) || '—' }}</div>
              <div class="stat-label">{{ t('pixels.stats.lastAt') }}</div>
            </div>
          </div>

          <div class="actions" @click.stop>
            <el-button size="small" text type="primary" @click="openDetail(task.id)">
              <el-icon><View /></el-icon>
              {{ t('pixels.openDetail') }}
            </el-button>
            <el-button size="small" text @click="openEdit(task)">
              <el-icon><Edit /></el-icon>
              {{ t('common.edit') }}
            </el-button>
            <el-button
              v-if="task.status !== 'archived'"
              size="small"
              text
              @click="confirmArchive(task)"
            >
              <el-icon><Box /></el-icon>
              {{ t('pixels.actions.archive') }}
            </el-button>
            <el-button size="small" text type="danger" @click="confirmDelete(task)">
              <el-icon><Delete /></el-icon>
              {{ t('common.delete') }}
            </el-button>
          </div>
        </div>

        <div v-if="!store.loading && store.tasks.length === 0" class="empty-state">
          <el-icon :size="48"><DataLine /></el-icon>
          <div class="empty-title">{{ t('pixels.empty.title') }}</div>
          <div class="empty-desc">{{ t('pixels.empty.desc') }}</div>
          <el-button type="primary" :icon="Plus" @click="openCreate">
            {{ t('pixels.createTask') }}
          </el-button>
        </div>
      </div>

      <div v-if="store.total > store.pageSize" class="pagination-bar">
        <el-pagination
          v-model:current-page="store.currentPage"
          :page-size="store.pageSize"
          :total="store.total"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="() => store.load()"
        />
      </div>
    </div>

    <!-- Create / Edit Dialog -->
    <el-dialog
      v-model="showDialog"
      :title="isEdit ? t('pixels.editTitle') : t('pixels.createTitle')"
      width="640px"
      destroy-on-close
      @close="resetForm"
    >
      <el-form :model="form" label-width="120px">
        <el-form-item :label="t('pixels.form.name')" required>
          <el-input
            v-model="form.name"
            :placeholder="t('pixels.form.namePlaceholder')"
            clearable
          />
          <div class="hint-block">{{ t('pixels.form.nameHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('pixels.form.clientName')">
          <el-input
            v-model="form.clientName"
            :placeholder="t('pixels.form.clientNamePlaceholder')"
            clearable
          />
        </el-form-item>

        <el-form-item :label="t('pixels.form.clientContact')">
          <el-input
            v-model="form.clientContact"
            :placeholder="t('pixels.form.clientContactPlaceholder')"
            clearable
          />
        </el-form-item>

        <el-form-item :label="t('pixels.form.description')">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="2"
            maxlength="500"
            show-word-limit
            :placeholder="t('pixels.form.descriptionPlaceholder')"
          />
        </el-form-item>

        <el-form-item :label="t('pixels.form.color')">
          <div class="color-picker-row">
            <div
              v-for="c in PRESET_COLORS"
              :key="c"
              class="color-chip"
              :class="{ active: form.color === c }"
              :style="{ background: c }"
              @click="form.color = c"
            />
          </div>
        </el-form-item>

        <!-- 事件与价值说明(非字段,仅解释) -->
        <el-form-item label-width="0">
          <div class="design-note">
            <el-icon :size="16"><InfoFilled /></el-icon>
            <div class="note-body">
              <div class="note-title">{{ t('pixels.form.noteTitle') }}</div>
              <div class="note-desc">{{ t('pixels.form.noteDesc') }}</div>
            </div>
          </div>
        </el-form-item>

        <el-divider content-position="left">
          <span class="divider-title">{{ t('pixels.form.advanced') }}</span>
        </el-divider>

        <el-form-item :label="t('pixels.form.dedup')">
          <el-switch v-model="form.dedupEnabled" />
          <div class="hint-block">{{ t('pixels.form.dedupHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('pixels.form.postbackUrl')">
          <el-input
            v-model="form.postbackUrl"
            :placeholder="t('pixels.form.postbackUrlPlaceholder')"
            clearable
          />
          <div class="hint-block">{{ t('pixels.form.postbackUrlHint') }}</div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="showDialog = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="handleSubmit">
          {{ isEdit ? t('common.save') : t('pixels.createAndShow') }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Plus, Search, Edit, Delete, User, View, Box, DataLine, InfoFilled,
} from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageHero from '@/admin/components/PageHero.vue'
import CopyButton from '@/admin/components/CopyButton.vue'
import { usePixelsStore } from '@/admin/stores/pixels'
import type { PixelTask } from '@/types'

const { t } = useI18n()
const router = useRouter()
const store = usePixelsStore()

const PRESET_COLORS = [
  '#6366f1', '#3b82f6', '#10b981', '#f59e0b',
  '#ef4444', '#ec4899', '#8b5cf6', '#06b6d4',
]

onMounted(() => store.load())

let debounceTimer: ReturnType<typeof setTimeout>
function onSearch() {
  clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    store.currentPage = 1
    store.load()
  }, 300)
}

function onFilterChange() {
  store.currentPage = 1
  store.load()
}

// === Dialog ===
const showDialog = ref(false)
const isEdit = ref(false)
const editingId = ref<string | null>(null)

const form = reactive({
  name: '',
  clientName: '',
  clientContact: '',
  description: '',
  color: '#6366f1',
  postbackUrl: '',
  dedupEnabled: true,
})

function resetForm() {
  form.name = ''
  form.clientName = ''
  form.clientContact = ''
  form.description = ''
  form.color = '#6366f1'
  form.postbackUrl = ''
  form.dedupEnabled = true
  isEdit.value = false
  editingId.value = null
}

function openCreate() {
  resetForm()
  isEdit.value = false
  showDialog.value = true
}

function openEdit(task: PixelTask) {
  resetForm()
  isEdit.value = true
  editingId.value = task.id
  form.name = task.name
  form.clientName = task.clientName
  form.clientContact = task.clientContact
  form.description = task.description
  form.color = task.color
  form.postbackUrl = task.postbackUrl
  form.dedupEnabled = task.dedupEnabled
  showDialog.value = true
}

async function handleSubmit() {
  if (!form.name.trim()) {
    ElMessage.warning(t('pixels.form.nameRequired'))
    return
  }
  if (isEdit.value && editingId.value) {
    await store.update(editingId.value, { ...form })
    showDialog.value = false
  } else {
    const created = await store.create({ ...form })
    showDialog.value = false
    if (created) {
      // 创建完立刻跳转到详情页,默认停在"集成代码" tab
      router.push(`/pixels/${created.id}?tab=code`)
    }
  }
}

function openDetail(id: string) {
  router.push(`/pixels/${id}`)
}

async function confirmArchive(task: PixelTask) {
  try {
    await ElMessageBox.confirm(
      t('pixels.confirmArchive', { name: task.name }),
      t('pixels.actions.archive'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  store.archive(task.id)
}

async function confirmDelete(task: PixelTask) {
  try {
    await ElMessageBox.confirm(
      t('pixels.confirmDelete', {
        name: task.name,
        count: task.totalConversions,
      }),
      t('common.delete'),
      {
        type: 'warning',
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }
  store.remove(task.id)
}

function statusTag(s: string) {
  if (s === 'active') return 'success'
  if (s === 'paused') return 'warning'
  return 'info'
}

function lastAgo(iso: string | null): string {
  if (!iso) return ''
  const diff = Date.now() - new Date(iso).getTime()
  if (diff < 0) return ''
  const sec = Math.floor(diff / 1000)
  if (sec < 60) return t('pixels.time.secAgo', { n: sec })
  const min = Math.floor(sec / 60)
  if (min < 60) return t('pixels.time.minAgo', { n: min })
  const hr = Math.floor(min / 60)
  if (hr < 24) return t('pixels.time.hrAgo', { n: hr })
  const day = Math.floor(hr / 24)
  return t('pixels.time.dayAgo', { n: day })
}
</script>

<style scoped lang="scss">
.intro-banner {
  display: flex;
  gap: 14px;
  padding: 14px 18px;
  margin-bottom: 16px;
  background: linear-gradient(135deg, var(--nc-indigo-soft) 0%, var(--nc-warning-soft-2) 100%);
  border-radius: var(--nc-radius);
  border: 1px solid var(--nc-indigo-soft-2);

  .intro-icon {
    flex-shrink: 0;
    width: 40px;
    height: 40px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--nc-radius);
    background: var(--nc-bg-card);
    color: var(--nc-indigo);
  }

  .intro-body {
    flex: 1;
  }

  .intro-title {
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text);
    margin-bottom: 4px;
  }

  .intro-desc {
    font-size: 12px;
    line-height: 1.7;
    color: var(--nc-text-secondary);
  }
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.pixel-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: 14px;
  min-height: 200px;
}

.pixel-card {
  position: relative;
  background: var(--nc-bg-card);
  border-radius: var(--nc-radius);
  border: 1px solid var(--nc-border);
  border-left: 4px solid var(--nc-indigo);
  padding: 16px;
  cursor: pointer;
  transition: all .15s;

  &:hover {
    box-shadow: var(--nc-shadow-md);
    transform: translateY(-2px);
  }

  .card-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    margin-bottom: 12px;
  }

  .name-block {
    flex: 1;
    min-width: 0;
  }

  .name {
    font-size: 15px;
    font-weight: 600;
    color: var(--nc-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .client {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-top: 4px;
    font-size: 12px;
    color: var(--nc-text-secondary);
  }

  .token-row {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 10px;
    margin-bottom: 12px;
    background: var(--nc-bg);
    border-radius: var(--nc-radius-md);
  }

  .token {
    flex: 1;
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    font-size: 11px;
    color: var(--nc-text-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
    padding: 12px 0;
    border-top: 1px dashed var(--nc-border);
    border-bottom: 1px dashed var(--nc-border);
    margin-bottom: 10px;
  }

  .stat {
    text-align: center;
  }

  .stat-value {
    font-size: 18px;
    font-weight: 700;
    color: var(--nc-text);
    line-height: 1.2;

    &.small {
      font-size: 13px;
      font-weight: 500;
      color: var(--nc-text-secondary);
    }

    .currency {
      font-size: 10px;
      color: var(--nc-text-muted);
      margin-left: 2px;
      font-weight: 500;
    }

    .empty-dash {
      color: var(--nc-border-strong);
      font-weight: 400;
    }
  }

  .stat-label {
    margin-top: 4px;
    font-size: 11px;
    color: var(--nc-text-muted);
  }

  .actions {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;

    .el-button {
      font-size: 12px;
      padding: 4px 8px;
    }
  }
}

.empty-state {
  grid-column: 1 / -1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 60px 20px;
  color: var(--nc-text-muted);

  .empty-title {
    margin-top: 12px;
    font-size: 14px;
    font-weight: 600;
    color: var(--nc-text-secondary);
  }

  .empty-desc {
    margin: 6px 0 16px;
    font-size: 12px;
    line-height: 1.7;
    max-width: 400px;
    text-align: center;
  }
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.divider-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text-secondary);
}

.hint-block {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-muted);
}

.money-row {
  display: flex;
  gap: 10px;
  width: 100%;
}

.color-picker-row {
  display: flex;
  gap: 8px;
}

.design-note {
  display: flex;
  gap: 10px;
  padding: 12px 14px;
  background: var(--nc-primary-soft);
  border: 1px solid var(--nc-primary-border);
  border-radius: var(--nc-radius-md);
  color: var(--nc-primary-text);

  .note-title {
    font-size: 13px;
    font-weight: 600;
    margin-bottom: 4px;
  }

  .note-desc {
    font-size: 12px;
    line-height: 1.7;
    color: var(--nc-primary-text);
  }
}

.color-chip {
  width: 28px;
  height: 28px;
  border-radius: var(--nc-radius-md);
  cursor: pointer;
  border: 2px solid transparent;
  transition: all .15s;

  &:hover {
    transform: scale(1.1);
  }

  &.active {
    border-color: var(--nc-surface-inverse);
    box-shadow: 0 0 0 2px var(--nc-bg-card) inset;
  }
}
</style>
