<template>
  <el-drawer
    :model-value="modelValue"
    :title="t('tags.title')"
    direction="rtl"
    size="520px"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div v-loading="store.loading" class="tag-manager">
      <!-- 新建 -->
      <div class="create-row">
        <el-input
          v-model="newName"
          :placeholder="t('tags.namePlaceholder')"
          clearable
          @keyup.enter="handleCreate"
        />
        <el-color-picker v-model="newColor" size="small" />
        <el-button type="primary" :icon="Plus" @click="handleCreate">
          {{ t('tags.create') }}
        </el-button>
      </div>

      <div v-if="store.tags.length === 0" class="empty">
        {{ t('tags.empty') }}
      </div>

      <div v-else class="tag-list">
        <div v-for="tag in store.tags" :key="tag.id" class="tag-row">
          <template v-if="editingId === tag.id">
            <el-input
              v-model="editName"
              size="small"
              class="edit-input"
              @keyup.enter="handleSaveEdit(tag)"
            />
            <el-color-picker v-model="editColor" size="small" />
            <el-button size="small" type="primary" @click="handleSaveEdit(tag)">
              {{ t('common.save') }}
            </el-button>
            <el-button size="small" @click="cancelEdit">
              {{ t('common.cancel') }}
            </el-button>
          </template>

          <template v-else>
            <div class="tag-chip">
              <span
                class="dot"
                :style="{ background: tag.color || '#94a3b8' }"
              />
              <span class="name">{{ tag.name }}</span>
            </div>
            <span class="count">{{ tag.linkCount }} {{ t('tags.linkCount') }}</span>
            <el-button
              :icon="Edit"
              size="small"
              text
              @click="startEdit(tag)"
            />
            <el-popconfirm
              :title="t('tags.deleteConfirm', { name: tag.name })"
              @confirm="store.remove(tag.id)"
            >
              <template #reference>
                <el-button :icon="Delete" size="small" text type="danger" />
              </template>
            </el-popconfirm>
          </template>
        </div>
      </div>

      <div class="footnote">
        {{ t('tags.footnote') }}
      </div>
    </div>
  </el-drawer>
</template>

<script setup lang="ts">
import { ref, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Edit, Delete } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useTagsStore } from '@/admin/stores/tags'
import type { Tag } from '@/types'

const props = defineProps<{ modelValue: boolean }>()
defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const { t } = useI18n()
const store = useTagsStore()

const newName = ref('')
const newColor = ref('#18181b')

const editingId = ref<string | null>(null)
const editName = ref('')
const editColor = ref('')

onMounted(() => store.load())
watch(
  () => props.modelValue,
  (v) => {
    if (v) store.load()
  },
)

async function handleCreate() {
  const name = newName.value.trim()
  if (!name) {
    ElMessage.warning(t('tags.nameRequired'))
    return
  }
  const tag = await store.create({ name, color: newColor.value })
  if (tag) {
    newName.value = ''
    newColor.value = '#18181b'
  }
}

function startEdit(tag: Tag) {
  editingId.value = tag.id
  editName.value = tag.name
  editColor.value = tag.color || '#3b82f6'
}

function cancelEdit() {
  editingId.value = null
  editName.value = ''
  editColor.value = ''
}

async function handleSaveEdit(tag: Tag) {
  const name = editName.value.trim()
  if (!name) {
    ElMessage.warning(t('tags.nameRequired'))
    return
  }
  await store.update(tag.id, { name, color: editColor.value })
  cancelEdit()
}
</script>

<style scoped lang="scss">
.tag-manager {
  padding: 0 4px;
}

.create-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 20px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--el-border-color-light);
}

.empty {
  padding: 40px 0;
  text-align: center;
  font-size: 13px;
  color: var(--nc-text-secondary);
}

.tag-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tag-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  transition: border-color 0.14s ease, background-color 0.14s ease;

  &:hover {
    background: var(--nc-bg-subtle);
    border-color: var(--nc-border-strong);
  }

  .edit-input {
    flex: 1;
  }
}

.tag-chip {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;

  .dot {
    width: 10px;
    height: 10px;
    border-radius: var(--nc-radius-full);
  }

  .name {
    font-size: 13px;
    font-weight: 500;
    color: var(--nc-text);
  }
}

.count {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.footnote {
  margin-top: 20px;
  padding: 11px 14px;
  font-size: 12px;
  line-height: 1.65;
  color: var(--nc-text-secondary);
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  border-left: 3px solid var(--nc-text-muted);
  border-radius: var(--nc-radius-md);
}
</style>
