<template>
  <div v-loading="store.loading">
    <div class="card">
      <div class="hint-banner">
        <el-icon><InfoFilled /></el-icon>
        {{ t('blocklist.allowListHint') }}
      </div>

      <div class="filter-bar">
        <el-input
          v-model="store.allowKeyword"
          :placeholder="t('blocklist.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          style="width: 280px"
          @input="onSearch"
        />
        <el-button type="primary" :icon="Plus" @click="addOpen = true">
          {{ t('blocklist.addAllow') }}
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
        :data="store.allowList"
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
        <el-table-column :label="t('blocklist.notes')" min-width="240" prop="notes">
          <template #default="{ row }">
            <span class="notes">{{ row.notes || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('blocklist.createdBy')" width="130" prop="createdBy" />
        <el-table-column :label="t('blocklist.createdAt')" width="160">
          <template #default="{ row }">
            <span class="muted">{{ formatDate(row.createdAt) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="100" align="center" fixed="right">
          <template #default="{ row }">
            <el-popconfirm :title="t('blocklist.deleteConfirm')" @confirm="store.removeEntry(row.id, 'allow')">
              <template #reference>
                <el-button :icon="Delete" size="small" text type="danger" />
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="store.allowPage"
          :page-size="store.pageSize"
          :total="store.allowTotal"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="() => store.loadAllowList()"
        />
      </div>
    </div>

    <el-dialog v-model="addOpen" :title="t('blocklist.addAllow')" width="560px">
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
        <el-form-item :label="t('blocklist.notes')">
          <el-input
            v-model="addForm.notes"
            type="textarea"
            :rows="2"
            :placeholder="t('blocklist.notesPlaceholder')"
          />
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
import { Search, Plus, Delete, InfoFilled } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useBlocklistStore } from '@/admin/stores/blocklist'

const { t } = useI18n()
const store = useBlocklistStore()

onMounted(() => store.loadAllowList())

const addOpen = ref(false)
const addForm = reactive({
  ipsRaw: '',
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
    store.allowPage = 1
    store.loadAllowList()
  }, 300)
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
    reason: 'whitelist',
    expires_in: 0,
    notes: addForm.notes,
  })
  addOpen.value = false
  addForm.ipsRaw = ''
  addForm.notes = ''
}

async function onBulkDelete() {
  await store.bulkDelete(selectedIds.value, 'allow')
  selectedIds.value = []
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}
</script>

<style scoped lang="scss">
.hint-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  margin-bottom: 16px;
  background: var(--nc-success-soft);
  border-left: 3px solid var(--nc-success);
  border-radius: var(--nc-radius-sm);
  font-size: 12px;
  color: var(--nc-success-text);
}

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
