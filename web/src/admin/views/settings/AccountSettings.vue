<template>
  <div>
    <div class="card">
      <div class="card-header-row">
        <h3>{{ t('settings.accountProfile') }}</h3>
      </div>

      <el-alert
        :title="t('settings.accountHint')"
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 16px"
      />

      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-width="120px"
        style="max-width: 560px"
        @submit.prevent
      >
        <el-form-item :label="t('settings.accountCurrentUsername')">
          <el-input :model-value="currentUsername" disabled />
        </el-form-item>

        <el-form-item :label="t('settings.accountNewUsername')" prop="username">
          <el-input
            v-model="form.username"
            :placeholder="t('settings.accountNewUsernamePlaceholder')"
            maxlength="50"
            show-word-limit
          />
        </el-form-item>

        <el-form-item :label="t('settings.accountEmail')" prop="email">
          <el-input
            v-model="form.email"
            :placeholder="t('settings.accountEmailPlaceholder')"
          />
        </el-form-item>

        <el-divider />

        <el-form-item :label="t('settings.accountCurrentPassword')" prop="currentPassword" required>
          <el-input
            v-model="form.currentPassword"
            type="password"
            show-password
            :placeholder="t('settings.accountCurrentPasswordPlaceholder')"
            autocomplete="current-password"
          />
        </el-form-item>

        <el-form-item :label="t('settings.accountNewPassword')" prop="newPassword">
          <el-input
            v-model="form.newPassword"
            type="password"
            show-password
            :placeholder="t('settings.accountNewPasswordPlaceholder')"
            autocomplete="new-password"
          />
        </el-form-item>

        <el-form-item :label="t('settings.accountConfirmPassword')" prop="confirmPassword">
          <el-input
            v-model="form.confirmPassword"
            type="password"
            show-password
            :placeholder="t('settings.accountConfirmPasswordPlaceholder')"
            autocomplete="new-password"
          />
        </el-form-item>

        <el-form-item>
          <el-button type="primary" :loading="saving" @click="handleSave">
            {{ t('common.save') }}
          </el-button>
        </el-form-item>
      </el-form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import http from '@/admin/services/http'

const { t } = useI18n()
const router = useRouter()

const formRef = ref<FormInstance>()
const saving = ref(false)
const currentUsername = ref('')

const form = reactive({
  username: '',
  email: '',
  currentPassword: '',
  newPassword: '',
  confirmPassword: '',
})

const rules: FormRules = {
  username: [
    { min: 3, max: 50, message: t('settings.accountUsernameLen'), trigger: 'blur' },
  ],
  newPassword: [
    { min: 6, message: t('settings.accountPasswordLen'), trigger: 'blur' },
  ],
  confirmPassword: [
    {
      validator: (_r, value, cb) => {
        if (form.newPassword && value !== form.newPassword) {
          cb(new Error(t('settings.accountPasswordMismatch')))
        } else {
          cb()
        }
      },
      trigger: 'blur',
    },
  ],
}

async function loadProfile() {
  try {
    const res: any = await http.get('/admin/auth/profile')
    currentUsername.value = res.data?.username || ''
    form.email = res.data?.email || ''
  } catch {
    /* silent */
  }
}

async function handleSave() {
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  if (!form.username && !form.newPassword && form.email === '' && form.email === undefined) {
    ElMessage.warning(t('settings.accountNothingChanged'))
    return
  }

  saving.value = true
  try {
    const res: any = await http.put('/admin/auth/profile', {
      current_password: form.currentPassword,
      username: form.username || undefined,
      new_password: form.newPassword || undefined,
      email: form.email,
    })
    const sessionInvalidated = !!res.data?.session_invalidated
    const passwordChanged = !!res.data?.password_changed
    if (sessionInvalidated) {
      await ElMessageBox.alert(
        passwordChanged
          ? t('settings.accountPasswordChangedDesc')
          : t('settings.accountUsernameChangedDesc'),
        passwordChanged
          ? t('settings.accountPasswordChanged')
          : t('settings.accountUsernameChanged'),
        { confirmButtonText: t('common.confirm'), type: 'success' },
      )
      localStorage.removeItem('token')
      router.push('/login')
      return
    }
    ElMessage.success(t('common.saveSuccess'))
    form.currentPassword = ''
    form.newPassword = ''
    form.confirmPassword = ''
    if (form.username) {
      currentUsername.value = form.username
      form.username = ''
    }
  } finally {
    saving.value = false
  }
}

onMounted(loadProfile)
</script>

<style scoped lang="scss">
.card-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;

  h3 {
    font-size: 15px;
    font-weight: 600;
  }
}
</style>
