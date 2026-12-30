<template>
  <div v-loading="loading">
    <div class="card">
      <div class="card-header-row">
        <h3>{{ t('settings.aiGeneral') }}</h3>
        <div class="header-actions">
          <el-button :loading="testing" @click="test">
            {{ t('settings.aiTestBtn') }}
          </el-button>
          <el-button type="primary" :loading="saving" @click="save">
            {{ t('common.save') }}
          </el-button>
        </div>
      </div>

      <el-alert
        v-if="form.preset === 'custom'"
        type="warning"
        :closable="false"
        show-icon
        style="margin-top: 8px; margin-bottom: 8px"
      >
        <template #title>{{ t('settings.aiCustomAlertTitle') }}</template>
        <div style="font-size: 12px; line-height: 1.7">
          {{ t('settings.aiCustomAlertDesc') }}
        </div>
      </el-alert>

      <el-form label-width="140px" style="max-width: 760px; margin-top: 16px">
        <el-form-item :label="t('settings.aiEnabled')">
          <el-switch v-model="form.enabled" />
          <div class="hint-block">{{ t('settings.aiEnabledHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.aiPreset')">
          <el-select v-model="form.preset" style="width: 240px" @change="onPresetChange">
            <el-option
              v-for="p in presets"
              :key="p.key"
              :label="p.name"
              :value="p.key"
            />
          </el-select>
          <a
            v-if="selectedPreset?.doc_url"
            :href="selectedPreset.doc_url"
            target="_blank"
            rel="noopener"
            class="doc-link"
          >
            {{ t('settings.aiGetKey') }}
          </a>
          <div class="hint-block">{{ t('settings.aiPresetHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.aiBaseURL')">
          <el-input v-model="form.base_url" placeholder="https://api.deepseek.com/v1" />
          <div class="hint-block">
            {{ t('settings.aiBaseURLHint') }}<br />
            <span class="mono">{{ t('settings.aiBaseURLExample') }}:
              <code>{{ form.base_url || 'https://api.deepseek.com/v1' }}/chat/completions</code>
            </span>
          </div>
        </el-form-item>

        <el-form-item :label="t('settings.aiAPIKey')">
          <el-input v-model="form.api_key" show-password placeholder="sk-..." />
          <div class="hint-block">{{ t('settings.aiAPIKeyHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.aiModel')">
          <el-input v-model="form.model" placeholder="deepseek-chat" />
          <div class="hint-block">{{ t('settings.aiModelHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.aiTemperature')">
          <el-slider v-model="form.temperature" :min="0" :max="2" :step="0.1" style="max-width: 300px" />
          <div class="hint-block">{{ t('settings.aiTemperatureHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.aiMaxTokens')">
          <el-input-number v-model="form.max_tokens" :min="100" :max="8000" :step="100" />
          <div class="hint-block">{{ t('settings.aiMaxTokensHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('settings.aiTimeout')">
          <el-input-number v-model="form.timeout" :min="5" :max="120" :step="5" />
          <span class="unit">{{ t('settings.seconds') }}</span>
          <div class="hint-block">{{ t('settings.aiTimeoutHint') }}</div>
        </el-form-item>
      </el-form>
    </div>

    <!-- API 兼容性与请求格式说明 -->
    <div class="card mt-20">
      <div class="card-header-row">
        <h3>{{ t('settings.aiCompatTitle') }}</h3>
      </div>

      <el-alert
        :title="t('settings.aiCompatAlertTitle')"
        type="info"
        :closable="false"
        show-icon
      >
        <div style="font-size: 12px; line-height: 1.7; margin-top: 4px">
          {{ t('settings.aiCompatAlertDesc') }}
        </div>
      </el-alert>

      <h4 class="section-h">{{ t('settings.aiCompatServices') }}</h4>
      <div class="compat-grid">
        <div v-for="svc in compatServices" :key="svc.name" class="compat-item">
          <span class="tick">✓</span>
          <span class="svc-name">{{ svc.name }}</span>
          <span v-if="svc.note" class="svc-note">{{ svc.note }}</span>
        </div>
      </div>

      <h4 class="section-h">{{ t('settings.aiRequestFormat') }}</h4>
      <pre class="code-block">POST {base_url}/chat/completions
Content-Type: application/json
Authorization: Bearer {api_key}

{
  "model": "{model}",
  "messages": [
    { "role": "system", "content": "系统指令..." },
    { "role": "user",   "content": "用户问题..." }
  ],
  "temperature": 0.2,
  "max_tokens": 2000,
  "stream": false
}</pre>

      <h4 class="section-h">{{ t('settings.aiResponseFormat') }}</h4>
      <pre class="code-block">{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "model": "{model}",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "助手回复..."
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 12,
    "completion_tokens": 34,
    "total_tokens": 46
  }
}</pre>

      <h4 class="section-h">{{ t('settings.aiCurlExample') }}</h4>
      <pre class="code-block">curl -X POST "{{ form.base_url || 'https://api.deepseek.com/v1' }}/chat/completions" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -d '{
    "model": "{{ form.model || 'deepseek-chat' }}",
    "messages": [{"role":"user","content":"ping"}],
    "max_tokens": 20
  }'</pre>

      <div class="footnote">
        {{ t('settings.aiCompatFootnote') }}
      </div>
    </div>

    <div class="card mt-20">
      <div class="card-header-row">
        <h3>{{ t('settings.aiStatus') }}</h3>
      </div>
      <el-alert
        v-if="configured && form.enabled"
        :title="t('settings.aiStatusOk')"
        type="success"
        :closable="false"
        show-icon
      >
        <p>{{ t('settings.aiStatusOkDesc') }}</p>
      </el-alert>
      <el-alert
        v-else
        :title="t('settings.aiStatusUnconfigured')"
        type="info"
        :closable="false"
        show-icon
      >
        <p>{{ t('settings.aiStatusUnconfiguredDesc') }}</p>
      </el-alert>

      <el-alert
        v-if="testReply"
        :title="t('settings.aiTestSuccess')"
        type="success"
        :closable="false"
        show-icon
        style="margin-top: 12px"
      >
        <pre class="reply">{{ testReply }}</pre>
      </el-alert>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import http from '@/admin/services/http'

const { t } = useI18n()

interface Preset {
  key: string
  name: string
  base_url: string
  model: string
  doc_url?: string
}

const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const configured = ref(false)
const testReply = ref('')

const form = reactive({
  enabled: false,
  preset: 'deepseek',
  base_url: 'https://api.deepseek.com/v1',
  api_key: '',
  model: 'deepseek-chat',
  temperature: 0.2,
  max_tokens: 2000,
  timeout: 30,
})

const presets = ref<Preset[]>([])

const compatServices = [
  { name: 'OpenAI' },
  { name: 'DeepSeek', note: 'deepseek-chat / reasoner' },
  { name: 'Moonshot Kimi', note: 'moonshot-v1-8k / 32k / 128k' },
  { name: '通义千问 Qwen', note: 'DashScope 兼容模式' },
  { name: '智谱 GLM', note: 'glm-4 / glm-4-flash' },
  { name: 'Ollama', note: '本地模型 /v1 接口' },
  { name: 'vLLM / SGLang / LM Studio', note: 'OSS 推理引擎' },
  { name: 'OneAPI / New API / LiteLLM', note: '中转代理' },
  { name: 'Groq', note: 'groq.com' },
  { name: 'Together AI', note: 'together.xyz' },
  { name: 'OpenRouter', note: 'openrouter.ai' },
  { name: '硅基流动 SiliconFlow' },
]

const selectedPreset = computed(() => presets.value.find((p) => p.key === form.preset))

function onPresetChange(key: string) {
  const p = presets.value.find((x) => x.key === key)
  if (p && key !== 'custom') {
    form.base_url = p.base_url
    form.model = p.model
  }
}

async function load() {
  loading.value = true
  try {
    const res: any = await http.get('/admin/system/ai/config')
    const cfg = res.data?.config
    if (cfg) Object.assign(form, cfg)
    presets.value = res.data?.presets || []
    configured.value = res.data?.configured || false
  } catch (err: any) {
    ElMessage.error(err?.message || '加载失败')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!form.base_url.trim() || !form.model.trim()) {
    ElMessage.warning(t('settings.aiRequiredFields'))
    return
  }
  saving.value = true
  try {
    await http.put('/admin/system/ai/config', form)
    ElMessage.success(t('common.saveSuccess'))
    await load()
  } catch (err: any) {
    ElMessage.error(err?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function test() {
  testing.value = true
  testReply.value = ''
  try {
    const res: any = await http.post('/admin/system/ai/config/test', form)
    if (res.data?.ok) {
      testReply.value = res.data.reply || '(empty)'
      ElMessage.success(t('settings.aiTestSuccess'))
    }
  } catch (err: any) {
    ElMessage.error(err?.message || '测试失败')
  } finally {
    testing.value = false
  }
}

onMounted(load)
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
    color: var(--nc-text);
  }
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.hint {
  margin-left: 12px;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.hint-block {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);

  code {
    padding: 1px 6px;
    font-family: 'SF Mono', Monaco, Consolas, monospace;
    font-size: 11px;
    background: var(--nc-bg-subtle);
    border-radius: var(--nc-radius-sm);
    color: var(--nc-text);
  }

  .mono {
    font-size: 11px;
  }
}

.unit {
  margin-left: 8px;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.doc-link {
  margin-left: 12px;
  font-size: 12px;
  color: var(--nc-primary);
}

.reply {
  margin: 6px 0 0;
  padding: 10px 12px;
  font-size: 13px;
  background: var(--nc-bg);
  border-radius: var(--nc-radius-md);
}

.section-h {
  margin: 20px 0 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--nc-text);
}

.compat-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: var(--nc-space-2) var(--nc-space-5);
  margin-top: var(--nc-space-1);
}

@media (max-width: 700px) {
  .compat-grid { grid-template-columns: 1fr; }
}

.compat-item {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--nc-text);

  .tick {
    color: var(--nc-success);
    font-weight: 700;
  }

  .svc-name {
    font-weight: 500;
  }

  .svc-note {
    font-size: 11px;
    color: var(--nc-text-secondary);
  }
}

.code-block {
  margin: 0;
  padding: 12px 14px;
  font-family: 'SF Mono', Monaco, Consolas, 'Liberation Mono', monospace;
  font-size: 12px;
  line-height: 1.7;
  background: var(--nc-bg);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius-md);
  overflow-x: auto;
  white-space: pre;
  color: var(--nc-text);
}

.footnote {
  margin-top: 16px;
  padding: 10px 12px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);
  background: var(--nc-warning-soft);
  border-left: 3px solid var(--nc-warning);
  border-radius: var(--nc-radius-sm);
}
</style>
