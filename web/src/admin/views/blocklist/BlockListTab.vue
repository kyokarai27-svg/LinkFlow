<template>
  <div v-loading="store.loading">
    <div class="card">
      <div class="filter-bar">
        <el-input
          v-model="store.blockKeyword"
          :placeholder="t('blocklist.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          style="width: 280px"
          @input="onSearch"
        />
        <el-select v-model="store.blockReason" size="default" style="width: 140px" @change="reload">
          <el-option value="all" :label="t('common.all')" />
          <el-option value="manual" :label="t('blocklist.reasons.manual')" />
          <el-option value="rate_limit" :label="t('blocklist.reasons.rate_limit')" />
          <el-option value="scanner" :label="t('blocklist.reasons.scanner')" />
          <el-option value="404_spam" :label="t('blocklist.reasons.404_spam')" />
          <el-option value="cloak_abuse" :label="t('blocklist.reasons.cloak_abuse')" />
        </el-select>
        <el-button type="primary" :icon="Plus" @click="addOpen = true">
          {{ t('blocklist.addBlock') }}
        </el-button>
        <el-button
          v-if="selectedIds.length > 0"
          type="danger"
          plain
          :icon="Delete"
          @click="onBulkDelete"
        >
          {{ t('blocklist.bulkDelete') }} ({{ selectedIds.length }})
        </el-button>
      </div>

      <el-table
        :data="store.blockList"
        stripe
        style="margin-top: 16px"
        @selection-change="onSelectionChange"
      >
        <el-table-column type="selection" width="40" />
        <el-table-column :label="t('blocklist.ip')" min-width="180">
          <template #default="{ row }">
            <code class="ip-code">{{ row.ip }}</code>
            <el-tag v-if="row.isCidr" size="small" type="info" round style="margin-left: 6px">
              CIDR
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('blocklist.reason')" width="130">
          <template #default="{ row }">
            <span class="reason-badge" :class="row.reason">
              {{ t(`blocklist.reasons.${row.reason}`) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('blocklist.source')" width="150" prop="source" />
        <el-table-column :label="t('blocklist.hits')" width="80" prop="hitCount" align="right" />
        <el-table-column v-if="!isMobile" :label="t('blocklist.expiresAt')" width="160">
          <template #default="{ row }">
            <span v-if="row.expiresAt" class="muted">{{ formatDate(row.expiresAt) }}</span>
            <el-tag v-else size="small" type="danger" round>{{ t('blocklist.permanent') }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('blocklist.notes')" min-width="200" prop="notes">
          <template #default="{ row }">
            <span class="notes">{{ row.notes || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="100" align="center" fixed="right">
          <template #default="{ row }">
            <el-popconfirm :title="t('blocklist.deleteConfirm')" @confirm="store.removeEntry(row.id, 'block')">
              <template #reference>
                <el-button :icon="Delete" size="small" text type="danger" />
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="store.blockPage"
          :page-size="store.pageSize"
          :total="store.blockTotal"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="() => store.loadBlockList()"
        />
      </div>
    </div>

    <!-- 添加对话框 -->
    <el-dialog v-model="addOpen" :title="t('blocklist.addBlock')" width="560px">
      <el-form label-width="100px">
        <el-form-item :label="t('blocklist.ipsLabel')">
          <el-input
            v-model="addForm.ipsRaw"
            type="textarea"
            :rows="6"
            :placeholder="t('blocklist.ipsPlaceholder')"
          />
          <div class="hint">{{ t('blocklist.ipsHint') }}</div>
        </el-form-item>
        <el-form-item :label="t('blocklist.reason')">
          <el-select v-model="addForm.reason" style="width: 100%">
            <el-option value="manual" :label="t('blocklist.reasons.manual')" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('blocklist.duration')">
          <el-select v-model="addForm.expires_in" style="width: 100%">
            <el-option :value="0" :label="t('blocklist.permanent')" />
            <el-option :value="3600" :label="'1 ' + t('blocklist.h')" />
            <el-option :value="86400" :label="'24 ' + t('blocklist.h')" />
            <el-option :value="604800" :label="'7 ' + t('blocklist.d')" />
            <el-option :value="2592000" :label="'30 ' + t('blocklist.d')" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('blocklist.notes')">
          <el-input v-model="addForm.notes" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addOpen = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="onAdd">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Search, Plus, Delete } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useBlocklistStore } from '@/admin/stores/blocklist'
import type { BlockReason } from '@/types'
import { useViewport } from '@/admin/composables/useViewport'

const { t } = useI18n()
const { isMobile } = useViewport()
const store = useBlocklistStore()

onMounted(() => store.loadBlockList())

const addOpen = ref(false)
const addForm = reactive({
  ipsRaw: '',
  reason: 'manual' as BlockReason,
  expires_in: 0,
  notes: '',
})

const selectedIds = ref<string[]>([])

function onSelectionChange(rows: any[]) {
  selectedIds.value = rows.map((r) => r.id)
}

let searchTimer: ReturnType<typeof setTimeout>
function onSearch() {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    store.blockPage = 1
    store.loadBlockList()
  }, 300)
}

function reload() {
  store.blockPage = 1
  store.loadBlockList()
}

async function onAdd() {
  const ips = addForm.ipsRaw
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean)
  if (ips.length === 0) {
    ElMessage.warning(t('blocklist.ipsRequired'))
    return
  }
  await store.addEntries({
    ips,
    reason: addForm.reason,
    expires_in: addForm.expires_in,
    notes: addForm.notes,
  })
  addOpen.value = false
  addForm.ipsRaw = ''
  addForm.notes = ''
  selectedIds.value = []
}

async function onBulkDelete() {
  await store.bulkDelete(selectedIds.value, 'block')
  selectedIds.value = []
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}
</script>

<style scoped lang="scss">
.filter-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.ip-code {
  font-family: 'SF Mono', Monaco, monospace;
  font-size: 13px;
  color: var(--nc-text);
  font-weight: 500;
}

.reason-badge {
  display: inline-block;
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 600;
  border-radius: var(--nc-radius-sm);
  background: var(--nc-bg-subtle);
  color: var(--nc-text-secondary);

  &.manual { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
  &.rate_limit { background: var(--nc-danger-soft); color: var(--nc-danger-text); }
  &.scanner { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
  &.\34 04_spam { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
  &.cloak_abuse { background: var(--nc-pink-soft); color: var(--nc-pink-text); }
}

.notes {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.muted {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.hint {
  margin-top: 4px;
  font-size: 11px;
  color: var(--nc-text-secondary);
}
</style>
