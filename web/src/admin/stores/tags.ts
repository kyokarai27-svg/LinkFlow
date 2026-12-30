import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import http from '@/admin/services/http'
import type { Tag, CreateTagPayload, UpdateTagPayload } from '@/types'
import { ElMessage } from 'element-plus'

function mapTag(d: any): Tag {
  return {
    id: String(d.id),
    name: d.name ?? '',
    color: d.color ?? '',
    description: d.description ?? '',
    linkCount: Number(d.link_count ?? 0),
    createdAt: d.created_at ?? '',
    updatedAt: d.updated_at ?? '',
  }
}

export const useTagsStore = defineStore('tags', () => {
  const tags = ref<Tag[]>([])
  const loading = ref(false)

  const names = computed(() => tags.value.map((t) => t.name))

  async function load() {
    loading.value = true
    try {
      const res: any = await http.get('/admin/tags')
      tags.value = (res.data?.list || []).map(mapTag)
    } catch (e) { console.error(e) }
    loading.value = false
  }

  async function create(payload: CreateTagPayload): Promise<Tag | null> {
    try {
      const res: any = await http.post('/admin/tags', payload)
      if (res.data) {
        const tag = mapTag(res.data)
        tags.value.push(tag)
        tags.value.sort((a, b) => a.name.localeCompare(b.name))
        return tag
      }
    } catch (e) { console.error(e) }
    return null
  }

  async function update(id: string, payload: UpdateTagPayload) {
    try {
      await http.put(`/admin/tags/${id}`, payload)
      ElMessage.success('已更新')
      await load()
    } catch (e) { console.error(e) }
  }

  async function remove(id: string) {
    try {
      await http.delete(`/admin/tags/${id}`)
      ElMessage.success('已删除')
      await load()
    } catch (e) { console.error(e) }
  }

  // 确保给定名称的标签已存在于后端(不存在则异步创建)
  async function ensure(name: string): Promise<Tag | null> {
    const exists = tags.value.find((t) => t.name === name)
    if (exists) return exists
    return create({ name })
  }

  return { tags, loading, names, load, create, update, remove, ensure }
})
