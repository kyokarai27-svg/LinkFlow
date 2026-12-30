<template>
  <div v-loading="loading">
    <div v-if="loadError" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ loadError }}</span>
      <el-button size="small" type="danger" plain @click="load">{{ t('common.retry') }}</el-button>
    </div>

    <div class="card">
      <div class="card-header-row">
        <div>
          <h3>{{ t('settings.storage.title') }}</h3>
          <p class="hint">{{ t('settings.storage.subtitle') }}</p>
        </div>
        <div class="header-actions">
          <el-tag :type="s3Ready ? 'success' : 'info'" effect="plain">
            {{ s3Ready ? t('settings.storage.s3Ready') : t('settings.storage.localMode') }}
          </el-tag>
          <el-button v-if="form.driver === 's3'" :loading="testing" @click="testConn">
            {{ t('settings.storage.testConn') }}
          </el-button>
          <el-button type="primary" :loading="saving" @click="save">
            {{ t('common.save') }}
          </el-button>
        </div>
      </div>

      <el-form label-width="160px" style="max-width: 760px; margin-top: 20px">
        <el-form-item :label="t('settings.storage.driver')">
          <el-radio-group v-model="form.driver">
            <el-radio-button value="local">{{ t('settings.storage.driverLocal') }}</el-radio-button>
            <el-radio-button value="s3">{{ t('settings.storage.driverS3') }}</el-radio-button>
          </el-radio-group>
          <div class="hint-block">{{ t('settings.storage.driverHint') }}</div>
        </el-form-item>

        <template v-if="form.driver === 's3'">
          <el-form-item :label="t('settings.storage.presets')">
            <div class="preset-btns">
              <el-button size="small" plain @click="applyPreset('r2')">Cloudflare R2</el-button>
              <el-button size="small" plain @click="applyPreset('oss')">阿里云 OSS</el-button>
              <el-button size="small" plain @click="applyPreset('s3')">AWS S3</el-button>
              <el-button size="small" plain @click="applyPreset('minio')">MinIO</el-button>
            </div>
          </el-form-item>

          <el-form-item :label="t('settings.storage.endpoint')" required>
            <el-input v-model="form.endpoint" placeholder="https://<account_id>.r2.cloudflarestorage.com" />
          </el-form-item>

          <el-form-item :label="t('settings.storage.region')">
            <el-input v-model="form.region" placeholder="auto / us-east-1 / oss-cn-hangzhou" />
          </el-form-item>

          <el-form-item :label="t('settings.storage.bucket')" required>
            <el-input v-model="form.bucket" placeholder="demosite-packages" />
          </el-form-item>

          <el-form-item :label="t('settings.storage.accessKey')" required>
            <el-input v-model="form.access_key" placeholder="AKIA..." />
          </el-form-item>

          <el-form-item :label="t('settings.storage.secretKey')" required>
            <el-input v-model="form.secret_key" show-password placeholder="Secret Access Key" />
          </el-form-item>

          <el-form-item :label="t('settings.storage.prefix')">
            <el-input v-model="form.prefix" placeholder="packages" />
          </el-form-item>

          <el-form-item :label="t('settings.storage.pathStyle')">
            <el-switch v-model="form.path_style" />
            <div class="hint-block">{{ t('settings.storage.pathStyleHint') }}</div>
          </el-form-item>

          <el-form-item :label="t('settings.storage.presignTTL')">
            <el-input-number v-model="form.presign_ttl_sec" :min="0" :max="86400" :step="60" />
            <span class="unit">{{ t('settings.seconds') }}</span>
            <div class="hint-block">{{ t('settings.storage.presignTTLHint') }}</div>
          </el-form-item>

          <el-form-item :label="t('settings.storage.publicBaseUrl')">
            <el-input v-model="form.public_base_url" placeholder="https://dl.example.com (可选)" clearable />
            <div class="hint-block">{{ t('settings.storage.publicBaseUrlHint') }}</div>
          </el-form-item>
        </template>
      </el-form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import http from '@/admin/services/http'

const { t } = useI18n()

const loading = ref(false)
const loadError = ref('')
const saving = ref(false)
const testing = ref(false)
const s3Ready = ref(false)
let loadSeq = 0
let unmounted = false

const form = reactive({
  driver: 'local',
  endpoint: '',
  region: 'auto',
  bucket: '',
  access_key: '',
  secret_key: '',
  prefix: 'packages',
  path_style: true,
  presign_ttl_sec: 300,
  public_base_url: '',
})

function applyPreset(kind: 'r2' | 'oss' | 's3' | 'minio') {
  if (kind === 'r2') {
    form.region = 'auto'
    form.path_style = true
    if (!form.endpoint) form.endpoint = 'https://<account_id>.r2.cloudflarestorage.com'
  } else if (kind === 'oss') {
    form.region = 'oss-cn-hangzhou'
    form.path_style = false
    if (!form.endpoint) form.endpoint = 'https://oss-cn-hangzhou.aliyuncs.com'
  } else if (kind === 's3') {
    form.region = 'us-east-1'
    form.path_style = false
    if (!form.endpoint) form.endpoint = 'https://s3.us-east-1.amazonaws.com'
  } else {
    form.region = 'us-east-1'
    form.path_style = true
    if (!form.endpoint) form.endpoint = 'http://127.0.0.1:9000'
  }
}

async function load() {
  const seq = ++loadSeq
  loading.value = true
  loadError.value = ''
  try {
    const res: any = await http.get('/admin/system/storage/config')
    if (unmounted || seq !== loadSeq) return
    const cfg = res.data?.config
    if (cfg) {
      form.driver = cfg.driver || 'local'
      form.endpoint = cfg.endpoint || ''
      form.region = cfg.region || 'auto'
      form.bucket = cfg.bucket || ''
      form.access_key = cfg.access_key || ''
      form.secret_key = cfg.secret_key || ''
      form.prefix = cfg.prefix || 'packages'
      form.path_style = cfg.path_style !== false
      form.presign_ttl_sec = cfg.presign_ttl_sec ?? 300
      form.public_base_url = cfg.public_base_url || ''
    }
    s3Ready.value = !!res.data?.s3_ready
  } catch (e: any) {
    if (unmounted || seq !== loadSeq) return
    loadError.value = e?.message || '加载失败'
  } finally {
    if (!unmounted && seq === loadSeq) loading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    const res: any = await http.put('/admin/system/storage/config', form)
    s3Ready.value = !!res.data?.s3_ready
    ElMessage.success(t('common.saveSuccess'))
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function testConn() {
  testing.value = true
  try {
    await http.post('/admin/system/storage/test', form)
    ElMessage.success(t('settings.storage.testSuccess'))
  } catch (e: any) {
    ElMessage.error(e?.message || '连接测试失败')
  } finally {
    testing.value = false
  }
}

onMounted(load)
onUnmounted(() => {
  unmounted = true
  loadSeq++
})
</script>

<style scoped lang="scss">
.card-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;

  h3 { font-size: 15px; font-weight: 600; color: var(--nc-text-strong); }
  .header-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
}

.preset-btns {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.hint { font-size: 12px; color: var(--nc-text-muted); margin-top: 2px; }
.hint-block { font-size: 12px; color: var(--nc-text-muted); line-height: 1.5; margin-top: 4px; width: 100%; }
.unit { margin-left: 8px; font-size: 12px; color: var(--nc-text-secondary); }
</style>
