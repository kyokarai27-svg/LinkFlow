<template>
  <div class="install-page">
    <div class="install-card">
      <div class="install-header">
        <img src="/logo-icon.png" alt="DemoSite" class="install-logo" />
        <div>
          <h1>DemoSite 安装向导</h1>
          <p>首次运行,配置数据库与管理员即可完成部署</p>
        </div>
      </div>

      <el-steps :active="step" finish-status="success" align-center class="install-steps">
        <el-step title="数据库" />
        <el-step title="管理员" />
        <el-step title="完成" />
      </el-steps>

      <!-- Step 0 · 数据库 -->
      <el-form v-show="step === 0" ref="dbFormRef" :model="db" :rules="dbRules" label-width="90px" class="install-form">
        <el-form-item label="主机" prop="host">
          <el-input v-model="db.host" />
        </el-form-item>
        <el-form-item label="端口" prop="port">
          <el-input v-model="db.port" />
        </el-form-item>
        <el-form-item label="用户名" prop="user">
          <el-input v-model="db.user" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input v-model="db.password" type="password" show-password placeholder="数据库密码" />
        </el-form-item>
        <el-form-item label="数据库名" prop="name">
          <el-input v-model="db.name" />
        </el-form-item>
        <el-form-item>
          <el-button :loading="testing" @click="testDb">测试连接</el-button>
          <el-tag v-if="dbTested" type="success" effect="light" class="tested-tag">连接正常</el-tag>
        </el-form-item>
        <div class="install-actions">
          <el-button type="primary" @click="nextFromDb">下一步</el-button>
        </div>
      </el-form>

      <!-- Step 1 · 管理员 -->
      <el-form v-show="step === 1" ref="adminFormRef" :model="admin" :rules="adminRules" label-width="90px" class="install-form">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="admin.username" placeholder="登录管理后台的账号" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input v-model="admin.password" type="password" show-password placeholder="至少 6 位" />
        </el-form-item>
        <el-form-item label="确认密码" prop="confirm">
          <el-input v-model="admin.confirm" type="password" show-password placeholder="再输入一次" />
        </el-form-item>
        <div class="install-actions">
          <el-button @click="step = 0">上一步</el-button>
          <el-button type="primary" @click="nextFromAdmin">下一步</el-button>
        </div>
      </el-form>

      <!-- Step 2 · 确认并安装 -->
      <div v-show="step === 2" class="install-form">
        <template v-if="!installing && !done">
          <el-descriptions :column="1" border class="install-summary">
            <el-descriptions-item label="数据库">{{ db.user }}@{{ db.host }}:{{ db.port }}/{{ db.name }}</el-descriptions-item>
            <el-descriptions-item label="管理员">{{ admin.username }}</el-descriptions-item>
          </el-descriptions>
          <el-alert
            title="点击「开始安装」将自动建表、创建管理员、写入配置,随后服务会自动重启。"
            type="info"
            :closable="false"
            class="install-tip"
          />
          <div class="install-actions">
            <el-button @click="step = 1">上一步</el-button>
            <el-button type="primary" @click="doInstall">开始安装</el-button>
          </div>
        </template>

        <div v-if="installing" class="install-progress">
          <el-icon class="is-loading progress-icon"><Loading /></el-icon>
          <p>{{ progressText }}</p>
        </div>

        <el-result v-if="done" icon="success" title="安装完成" sub-title="即将跳转到登录页">
          <template #extra>
            <el-button type="primary" @click="goLogin">立即登录</el-button>
          </template>
        </el-result>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance } from 'element-plus'
import { Loading } from '@element-plus/icons-vue'
import http from '@/admin/services/http'

const step = ref(0)
const testing = ref(false)
const dbTested = ref(false)
const installing = ref(false)
const done = ref(false)
const progressText = ref('正在安装,请稍候…')

const dbFormRef = ref<FormInstance>()
const adminFormRef = ref<FormInstance>()

const db = reactive({ host: '', port: '', user: '', password: '', name: '' })
const admin = reactive({ username: 'admin', password: '', confirm: '' })

const dbRules = {
  host: [{ required: true, message: '请输入主机', trigger: 'blur' }],
  port: [{ required: true, message: '请输入端口', trigger: 'blur' }],
  user: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  name: [{ required: true, message: '请输入数据库名', trigger: 'blur' }],
}
const adminRules = {
  username: [{ required: true, message: '请输入管理员用户名', trigger: 'blur' }],
  password: [{ required: true, min: 6, message: '密码至少 6 位', trigger: 'blur' }],
  confirm: [{ required: true, message: '请再次输入密码', trigger: 'blur' }],
}

function dbPayload() {
  return { host: db.host.trim(), port: db.port.trim(), user: db.user.trim(), password: db.password, name: db.name.trim() }
}

async function testDb() {
  await dbFormRef.value?.validate()
  testing.value = true
  try {
    await http.post('/install/test-db', dbPayload())
    dbTested.value = true
    ElMessage.success('数据库连接成功')
  } catch (err: any) {
    dbTested.value = false
    ElMessage.error(err?.message || '连接失败')
  } finally {
    testing.value = false
  }
}

async function nextFromDb() {
  await dbFormRef.value?.validate()
  step.value = 1
}

async function nextFromAdmin() {
  await adminFormRef.value?.validate()
  if (admin.password !== admin.confirm) {
    ElMessage.error('两次输入的密码不一致')
    return
  }
  step.value = 2
}

function sleep(ms: number) {
  return new Promise((r) => setTimeout(r, ms))
}

// 装完后端会自我重启,用原生 fetch 轮询(避开 http 拦截器的错误弹窗)
async function waitReady() {
  for (let i = 0; i < 40; i++) {
    await sleep(2000)
    try {
      const r = await fetch('/api/install/status', { cache: 'no-store' })
      if (r.ok) {
        const j = await r.json()
        if (j?.data?.installed) return true
      }
    } catch {
      /* 重启窗口内连接被拒,继续等 */
    }
  }
  return false
}

async function doInstall() {
  installing.value = true
  progressText.value = '正在建表、创建管理员、写入配置…'
  try {
    await http.post('/install', { db: dbPayload(), admin: { username: admin.username.trim(), password: admin.password } })
  } catch (err: any) {
    installing.value = false
    ElMessage.error(err?.message || '安装失败')
    return
  }
  progressText.value = '安装完成,正在重启服务…'
  await waitReady()
  installing.value = false
  done.value = true
  setTimeout(goLogin, 1500)
}

function goLogin() {
  // 整页跳转:强制重新拉取安装状态,避免路由守卫缓存命中旧状态
  window.location.href = '/#/login'
  window.location.reload()
}
</script>

<style scoped lang="scss">
.install-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--nc-bg);
  background-image:
    linear-gradient(var(--nc-border) 1px, transparent 1px),
    linear-gradient(90deg, var(--nc-border) 1px, transparent 1px);
  background-size: 40px 40px;
  padding: 24px;
}

.install-card {
  width: 500px;
  max-width: 100%;
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: 14px;
  padding: 36px 40px 38px;
  box-shadow: var(--nc-shadow-lg);
}

.install-header {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 28px;

  h1 {
    font-size: 20px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--nc-text-strong);
  }
  p {
    font-size: 13px;
    color: var(--nc-text-secondary);
    margin-top: 3px;
  }
}

.install-logo {
  width: 44px;
  height: 44px;
  border-radius: 11px;
  object-fit: contain;
  flex-shrink: 0;
}

.install-steps {
  margin-bottom: 28px;
}

.install-form {
  margin-top: 8px;
}

.install-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 8px;
}

.tested-tag {
  margin-left: 12px;
}

.install-summary {
  margin-bottom: 16px;
}

.install-tip {
  margin-bottom: 20px;
}

.install-progress {
  text-align: center;
  padding: 32px 0;
  color: var(--nc-text-secondary);

  .progress-icon {
    font-size: 40px;
    color: var(--el-color-primary);
  }
  p {
    margin-top: 16px;
    font-size: 14px;
  }
}
</style>
