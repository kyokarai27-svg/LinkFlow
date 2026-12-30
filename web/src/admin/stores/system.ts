import { defineStore } from 'pinia'
import { ref } from 'vue'
import http from '@/admin/services/http'

export const useSystemStore = defineStore('system', () => {
  const currentVersion = ref('')
  const latestVersion = ref('')
  const hasUpdate = ref(false)
  const forceUpdate = ref(false)
  const mandatoryVersions = ref<string[]>([])
  const publishedAt = ref('')
  const changelog = ref('')
  const checking = ref(false)
  const checked = ref(false)
  const updating = ref(false)
  const updateStep = ref(0)
  const updateState = ref<'' | 'updating' | 'done' | 'error'>('')
  const updateError = ref('')

  async function checkUpdate() {
    if (checking.value) return
    checking.value = true
    try {
      const res: any = await http.get('/admin/system/updates/check')
      const d = res?.data
      if (d) {
        currentVersion.value = d.current ?? ''
        latestVersion.value = d.latest ?? ''
        // dev 模式不提示更新
        if (d.current === 'dev') {
          hasUpdate.value = false
          forceUpdate.value = false
        } else {
          hasUpdate.value = d.has_update === true
          forceUpdate.value = d.force_update === true
        }
        mandatoryVersions.value = d.mandatory_versions ?? []
        publishedAt.value = d.published_at ?? ''
        changelog.value = d.changelog ?? ''
      }
      checked.value = true
    } catch (e) {
      console.error('[system] check update failed:', e)
    }
    checking.value = false
  }

  async function applyUpdate() {
    if (updating.value || !latestVersion.value) return
    updating.value = true
    updateState.value = 'updating'
    updateStep.value = 1
    updateError.value = ''

    try {
      await http.post('/admin/system/updates/apply', { version: latestVersion.value })
      updateStep.value = 2
    } catch (e: any) {
      updateState.value = 'error'
      updateError.value = e?.response?.data?.message || e?.message || '更新请求失败'
      updating.value = false
      return
    }

    const target = latestVersion.value
    const start = Date.now()
    const poll = async () => {
      if (Date.now() - start > 180000) {
        updateState.value = 'error'
        updateError.value = '更新超时，请检查服务器日志'
        updating.value = false
        return
      }
      try {
        const res: any = await http.get('/admin/system/version')
        if (res?.data?.version === target) {
          updateStep.value = 3
          updateState.value = 'done'
          setTimeout(() => window.location.reload(), 3000)
          return
        }
      } catch { /* service restarting */ }
      setTimeout(poll, 2000)
    }
    setTimeout(poll, 3000)
  }

  return {
    currentVersion, latestVersion, hasUpdate,
    forceUpdate, mandatoryVersions,
    publishedAt, changelog, checking, checked,
    updating, updateStep, updateState, updateError,
    checkUpdate, applyUpdate,
  }
})
