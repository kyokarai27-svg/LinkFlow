<template>
  <div class="page-container">
    <PageHero
      :title="t('links.title')"
      subtitle="管理推广短链、多目标权重分流、斗篷规则与像素归因"
      :badge="`${store.total || store.pagedLinks.length} 条短链`"
      :icon="LinkIcon"
      accent="cyan"
    >
      <template #actions>
        <el-button plain :icon="PriceTag" @click="showTagManager = true">{{ t('links.manageTags') || '标签管理' }}</el-button>
        <el-button type="primary" :icon="Plus" @click="openCreate">
          {{ t('links.createLink') }}
        </el-button>
      </template>
    </PageHero>

    <!-- Summary KPI Strip（无缝一体化指标带） -->
    <div class="metric-strip cols-4 mb-16">
      <StatCard
        :icon="LinkIcon"
        label="短链总数"
        :value="store.total || store.pagedLinks.length"
        icon-bg="rgba(14, 165, 233, 0.12)"
        icon-color="#0ea5e9"
      />
      <StatCard
        :icon="VideoPlay"
        label="本页活跃短链"
        :value="activePageLinkCount"
        icon-bg="rgba(16, 185, 129, 0.12)"
        icon-color="#10b981"
      />
      <StatCard
        :icon="TrendCharts"
        label="本页累计点击"
        :value="pageTotalClicks"
        icon-bg="rgba(37, 99, 235, 0.12)"
        icon-color="#2563eb"
      />
      <StatCard
        :icon="DataLine"
        label="本页归因转化"
        :value="pageTotalConversions"
        icon-bg="rgba(124, 58, 237, 0.12)"
        icon-color="#7c3aed"
      />
    </div>

    <!-- Filters -->
    <div v-if="store.error" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ store.error }}</span>
      <el-button size="small" type="danger" plain @click="store.loadLinks()">{{ t('common.retry') }}</el-button>
    </div>

    <div class="card">
      <div class="filter-bar">
        <div class="filter-inputs">
          <el-input
            v-model="store.searchKeyword"
            :placeholder="t('links.searchPlaceholder')"
            :prefix-icon="Search"
            clearable
            style="width: 260px"
            @input="onSearch"
          />
          <el-select
            v-model="store.tagFilter"
            :placeholder="t('links.filterByTag')"
            clearable
            style="width: 148px"
            @change="onFilterChange"
          >
            <el-option v-for="tg in tagsStore.tags" :key="tg.id" :label="tg.name" :value="tg.name" />
          </el-select>
          <el-select
            v-model="store.cloakGroupFilter"
            :placeholder="t('links.filterByCloak')"
            clearable
            style="width: 160px"
            @change="onFilterChange"
          >
            <el-option :label="t('links.cloakUnbound')" value="none" />
            <el-option v-for="g in cloakStore.groups" :key="g.id" :label="g.name" :value="g.id" />
          </el-select>
        </div>
        <el-radio-group v-model="store.statusFilter" size="small" @change="onFilterChange">
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
          <el-radio-button value="active">{{ t('links.active') }}</el-radio-button>
          <el-radio-button value="paused">{{ t('links.paused') }}</el-radio-button>
          <el-radio-button value="expired">{{ t('links.expired') }}</el-radio-button>
        </el-radio-group>
      </div>

      <!-- Bulk Actions -->
      <div v-if="store.selectedIds.length > 0" class="bulk-bar">
        <span class="bulk-info">{{ t('links.selected') }} {{ store.selectedIds.length }} {{ t('links.items') }}</span>
        <el-button size="small" type="success" plain @click="store.bulkEnable">{{ t('links.bulkEnable') }}</el-button>
        <el-button size="small" type="warning" plain @click="store.bulkPause">{{ t('links.bulkPause') }}</el-button>
        <el-button size="small" type="danger" plain @click="confirmBulkDelete">{{ t('links.bulkDelete') }}</el-button>
      </div>

      <!-- Table -->
      <el-table
        :data="store.pagedLinks"
        stripe
        style="width: 100%; margin-top: 16px"
        @selection-change="onSelectionChange"
      >
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="targets-panel">
              <div v-if="row.notes" class="notes-block">
                <span class="notes-label">{{ t('links.notesLabel') }}:</span>
                <span class="notes-text">{{ row.notes }}</span>
              </div>
              <div class="targets-head">
                <span>{{ t('links.targets') }} ({{ row.targets.length }})</span>
                <el-tag size="small" :type="splitModeTag(row.splitMode)">
                  {{ t(`links.splitMode.${row.splitMode}`) }}
                </el-tag>
              </div>
              <el-table :data="row.targets" size="small" border>
                <el-table-column type="index" width="50" label="#" align="center" />
                <el-table-column :label="t('links.targetUrl')" min-width="340">
                  <template #default="{ row: t }">
                    <span class="url-mono">{{ t.targetUrl }}</span>
                  </template>
                </el-table-column>
                <el-table-column :label="t('links.label')" width="140">
                  <template #default="{ row: t }">
                    <span>{{ t.label || '-' }}</span>
                  </template>
                </el-table-column>
                <el-table-column
                  v-if="row.splitMode === 'weighted'"
                  :label="t('links.weight')"
                  width="100"
                  align="center"
                >
                  <template #default="{ row: t }">{{ t.weight }}%</template>
                </el-table-column>
                <el-table-column :label="t('links.clicks')" width="100" align="right" prop="clicks" />
              </el-table>
            </div>
          </template>
        </el-table-column>

        <el-table-column v-if="!isMobile" type="selection" width="40" />
        <!-- 窄屏合并列:短码 + 状态 + 短链接挤进一格,配合展开行看目标 -->
        <el-table-column v-if="isMobile" :label="t('links.shortCode')" min-width="150">
          <template #default="{ row }">
            <div class="code-cell-mobile">
              <div class="code-line">
                <code class="short-code">{{ row.shortCode }}</code>
                <LinkStatusTag :status="row.status" />
              </div>
              <div class="meta-line">
                <a
                  :href="buildShortUrl(row.shortCode)"
                  target="_blank"
                  rel="noopener"
                  class="short-link"
                >{{ shortHost }}/{{ row.shortCode }}</a>
                <span class="click-count">{{ row.totalClicks.toLocaleString() }}</span>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.shortCode')" width="140">
          <template #default="{ row }">
            <div class="code-cell">
              <code class="short-code">{{ row.shortCode }}</code>
              <CopyButton :text="row.shortCode" />
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.shortLink')" min-width="260">
          <template #default="{ row }">
            <div class="code-cell">
              <a
                :href="buildShortUrl(row.shortCode)"
                target="_blank"
                rel="noopener"
                class="short-link"
              >
                <span class="host">{{ shortHost }}/</span><span class="code">{{ row.shortCode }}</span>
              </a>
              <CopyButton :text="buildShortUrl(row.shortCode)" />
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.targetSummary')" min-width="260">
          <template #default="{ row }">
            <div class="target-summary">
              <span class="url-text">{{ row.originalUrl }}</span>
              <el-tag v-if="row.targets.length > 1" size="small" effect="plain" type="info">
                +{{ row.targets.length - 1 }} {{ t('links.more') }}
              </el-tag>
              <el-tag v-if="row.targets.length > 1" size="small" :type="splitModeTag(row.splitMode)">
                {{ t(`links.splitMode.${row.splitMode}`) }}
              </el-tag>
            </div>
          </template>
        </el-table-column>
        <!-- 点击量在窄屏并入短码单元格,独立成列会把总列宽顶到 378px、
             超出 332px 的表体,导致右固定的操作列压住它 -->
        <el-table-column
          v-if="!isMobile"
          :label="t('links.clickCount')"
          prop="totalClicks"
          width="100"
          align="right"
        >
          <template #default="{ row }">
            <span class="click-count">{{ row.totalClicks.toLocaleString() }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('common.status')" width="100" align="center">
          <template #default="{ row }">
            <LinkStatusTag :status="row.status" />
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.tags')" width="200">
          <template #default="{ row }">
            <span
              v-for="tag in row.tags"
              :key="tag"
              class="tag-chip-inline"
              :style="{ borderColor: tagColor(tag) || 'var(--nc-border)', color: tagColor(tag) || 'var(--nc-text-secondary)' }"
            >
              <span class="dot" :style="{ background: tagColor(tag) || '#94a3b8' }" />
              {{ tag }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.cloakGroup')" width="150">
          <template #default="{ row }">
            <span
              v-if="cloakGroupOf(row.cloakGroupId)"
              class="cloak-chip"
              :style="{
                borderColor: cloakGroupOf(row.cloakGroupId)?.color || 'var(--nc-border)',
                color: cloakGroupOf(row.cloakGroupId)?.color || 'var(--nc-text-secondary)',
              }"
            >
              <span class="dot" :style="{ background: cloakGroupOf(row.cloakGroupId)?.color || '#94a3b8' }" />
              {{ cloakGroupOf(row.cloakGroupId)?.name }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.pixelTask')" width="160">
          <template #default="{ row }">
            <span
              v-if="pixelTaskOf(row.pixelTaskId)"
              class="pixel-chip"
              :style="{
                borderColor: pixelTaskOf(row.pixelTaskId)?.color || 'var(--nc-border)',
                color: pixelTaskOf(row.pixelTaskId)?.color || 'var(--nc-text-secondary)',
              }"
            >
              <span class="dot" :style="{ background: pixelTaskOf(row.pixelTaskId)?.color || '#94a3b8' }" />
              {{ pixelTaskOf(row.pixelTaskId)?.name }}
              <span v-if="row.conversionRate > 0" class="rate-badge">
                {{ row.conversionRate.toFixed(1) }}%
              </span>
            </span>
            <span v-else class="chip-empty">-</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!isMobile" :label="t('links.createdAt')" width="110">
          <template #default="{ row }">
            <span class="date-text">{{ formatDate(row.createdAt) }}</span>
          </template>
        </el-table-column>
        <el-table-column
          :label="t('common.actions')"
          :width="isMobile ? 160 : 216"
          align="center"
          fixed="right"
        >
          <template #default="{ row }">
            <el-tooltip :content="t('common.qrCode')" placement="top">
              <el-button :icon="Grid" size="small" text @click="openQr(row)" />
            </el-tooltip>
            <el-button :icon="Edit" size="small" text @click="openEdit(row)" />
            <el-button
              :icon="row.status === 'active' ? VideoPause : VideoPlay"
              size="small"
              text
              @click="store.toggleStatus(row.id)"
            />
            <el-tooltip :content="t('settings.cleanup.linkCleanupTitle')" placement="top">
              <el-button :icon="Brush" size="small" text type="warning" @click="openCleanup(row)" />
            </el-tooltip>
            <el-button :icon="Delete" size="small" text type="danger" @click="confirmDelete(row)" />
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          :current-page="store.currentPage"
          :page-size="store.pageSize"
          :total="store.total"
          layout="total, prev, pager, next"
          background
          size="small"
          @current-change="(p: number) => store.loadLinks(p)"
        />
      </div>
    </div>

    <!-- Create / Edit Dialog -->
    <el-dialog
      v-model="showDialog"
      :title="isEdit ? t('links.editTitle') : t('links.createTitle')"
      width="720px"
      destroy-on-close
      @close="resetForm"
    >
      <el-form ref="formRef" :model="form" label-width="110px">
        <el-form-item v-if="!isEdit" :label="t('links.customCode')">
          <el-input v-model="form.shortCode" :placeholder="t('links.customCodePlaceholder')" clearable />
          <div class="hint-block">{{ t('links.customCodeHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('links.title')">
          <el-input v-model="form.title" :placeholder="t('links.titlePlaceholder')" clearable />
        </el-form-item>

        <el-form-item :label="t('links.notesLabel')">
          <el-input
            v-model="form.notes"
            type="textarea"
            :rows="3"
            maxlength="1000"
            show-word-limit
            :placeholder="t('links.notesPlaceholder')"
            resize="vertical"
          />
        </el-form-item>

        <el-form-item :label="t('links.targetsLabel')">
          <div class="targets-editor">
            <div
              v-for="(tg, i) in form.targets"
              :key="i"
              class="target-row"
              :class="{ 'target-disabled': tg.isActive === false }"
            >
              <span class="idx">#{{ i + 1 }}</span>
              <el-input v-model="tg.targetUrl" placeholder="https://example.com/offer" class="url-input" />
              <el-input v-model="tg.label" :placeholder="t('links.labelPlaceholder')" class="label-input" />
              <el-input-number
                v-if="form.splitMode === 'weighted' && form.targets.length > 1"
                v-model="tg.weight"
                :min="1"
                :max="100"
                size="small"
                controls-position="right"
                class="weight-input"
              />
              <span v-if="form.splitMode === 'weighted' && form.targets.length > 1" class="pct">%</span>
              <el-switch
                v-model="tg.isActive"
                size="small"
                :active-text="t('links.targetOn')"
                :inactive-text="t('links.targetOff')"
                inline-prompt
              />
              <el-button
                :icon="Delete"
                size="small"
                text
                type="danger"
                :disabled="form.targets.length <= 1"
                @click="removeTarget(i)"
              />
            </div>
            <el-button size="small" :icon="Plus" plain @click="addTarget">
              {{ t('links.addTarget') }}
            </el-button>

            <div v-if="form.splitMode === 'weighted' && form.targets.length > 1" class="weight-summary">
              <span :class="{ 'weight-ok': weightTotal === 100, 'weight-warn': weightTotal !== 100 }">
                {{ t('links.weightTotal') }}: {{ weightTotal }}%
                <template v-if="weightTotal !== 100">
                  · <a href="#" @click.prevent="normalizeWeights">{{ t('links.autoBalance') }}</a>
                </template>
              </span>
            </div>
          </div>
        </el-form-item>

        <el-form-item v-if="form.targets.length > 1" :label="t('links.splitModeLabel')">
          <el-radio-group v-model="form.splitMode">
            <el-radio-button value="weighted">{{ t('links.splitMode.weighted') }}</el-radio-button>
            <el-radio-button value="roundrobin">{{ t('links.splitMode.roundrobin') }}</el-radio-button>
            <el-radio-button value="random">{{ t('links.splitMode.random') }}</el-radio-button>
          </el-radio-group>
          <div class="hint-block">
            <div>
              <b>{{ t('links.splitMode.weighted') }}</b>
              &nbsp;—&nbsp;{{ t('links.splitMode.weightedHint') }}
            </div>
            <div>
              <b>{{ t('links.splitMode.roundrobin') }}</b>
              &nbsp;—&nbsp;{{ t('links.splitMode.roundrobinHint') }}
            </div>
            <div>
              <b>{{ t('links.splitMode.random') }}</b>
              &nbsp;—&nbsp;{{ t('links.splitMode.randomHint') }}
            </div>
          </div>
        </el-form-item>

        <el-form-item v-if="form.targets.length > 1" :label="t('links.stickyLabel')">
          <el-switch v-model="form.stickyEnabled" />
          <div class="hint-block">{{ t('links.stickyHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('links.ipPrecisionLabel')">
          <el-switch
            v-model="form.ipHighPrecision"
            :active-text="t('links.ipPrecisionHigh')"
            :inactive-text="t('links.ipPrecisionLow')"
            inline-prompt
          />
          <div class="hint-block">{{ t('links.ipPrecisionHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('links.tags')">
          <div class="tag-field">
            <el-select
              v-model="form.tags"
              multiple
              filterable
              allow-create
              default-first-option
              :placeholder="t('links.tagsPlaceholder')"
              style="flex: 1"
              @change="onTagsChange"
            >
              <el-option
                v-for="tag in tagsStore.tags"
                :key="tag.id"
                :label="tag.name"
                :value="tag.name"
              >
                <span class="opt-row">
                  <span class="opt-dot" :style="{ background: tag.color || '#94a3b8' }" />
                  <span>{{ tag.name }}</span>
                  <span v-if="tag.linkCount > 0" class="opt-count">{{ tag.linkCount }}</span>
                </span>
              </el-option>
            </el-select>
            <el-button :icon="PriceTag" size="default" @click="showTagManager = true">
              {{ t('tags.manage') }}
            </el-button>
          </div>
        </el-form-item>

        <el-form-item :label="t('links.cloakGroup')">
          <el-select
            v-model="form.cloakGroupId"
            clearable
            :placeholder="t('links.cloakGroupPlaceholder')"
            style="width: 100%"
          >
            <el-option
              v-for="g in cloakStore.groups"
              :key="g.id"
              :label="g.name"
              :value="g.id"
            >
              <span class="opt-row">
                <span class="opt-dot" :style="{ background: g.color || '#94a3b8' }" />
                <span>{{ g.name }}</span>
                <span class="opt-count">{{ g.ruleCount }} {{ t('cloak.rules') }}</span>
              </span>
            </el-option>
          </el-select>
          <div class="hint-block">{{ t('links.cloakGroupHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('links.pixelTask')">
          <el-select
            v-model="form.pixelTaskId"
            clearable
            :placeholder="t('links.pixelTaskPlaceholder')"
            style="width: 100%"
          >
            <el-option
              v-for="p in activePixels"
              :key="p.id"
              :label="p.name"
              :value="p.id"
            >
              <span class="opt-row">
                <span class="opt-dot" :style="{ background: p.color || '#94a3b8' }" />
                <span>{{ p.name }}</span>
                <span v-if="p.clientName" class="opt-count">{{ p.clientName }}</span>
              </span>
            </el-option>
          </el-select>
          <div class="hint-block">{{ t('links.pixelTaskHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('links.expiresAt')">
          <el-date-picker v-model="form.expiresAt" type="datetime" style="width: 100%" clearable />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="showDialog = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="handleSubmit">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- 单短链接数据清理弹窗 -->
    <el-dialog
      v-model="showCleanupDialog"
      :title="t('settings.cleanup.linkCleanupTitle')"
      :width="isMobile ? '94%' : '620px'"
      destroy-on-close
    >
      <LinkCleanupPanel
        v-if="cleanupLinkId"
        :link-id="cleanupLinkId"
        @cleaned="onLinkCleaned"
      />
    </el-dialog>

    <!-- 标签管理抽屉 -->
    <TagManagerDrawer v-model="showTagManager" />

    <!-- 二维码预览弹窗 -->
    <QrCodeDialog
      v-model="qrOpen"
      :url="qrUrl"
      :title="qrTitle"
      :subtitle="qrSubtitle"
      :filename="qrFilename"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Search, Delete, VideoPause, VideoPlay, Edit, PriceTag, Brush, Grid, Link as LinkIcon, TrendCharts, DataLine } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance } from 'element-plus'
import PageHero from '@/admin/components/PageHero.vue'
import StatCard from '@/admin/components/StatCard.vue'
import CopyButton from '@/admin/components/CopyButton.vue'
import LinkStatusTag from '@/admin/components/LinkStatusTag.vue'
import LinkCleanupPanel from '@/admin/components/LinkCleanupPanel.vue'
import QrCodeDialog from '@/admin/components/QrCodeDialog.vue'
import TagManagerDrawer from './TagManagerDrawer.vue'
import { useLinksStore } from '@/admin/stores/links'
import { useTagsStore } from '@/admin/stores/tags'
import { useCloakStore } from '@/admin/stores/cloak'
import { usePixelsStore } from '@/admin/stores/pixels'
import type { Link, LinkTarget, SplitMode, PixelTask } from '@/types'
import { useViewport } from '@/admin/composables/useViewport'

const { t } = useI18n()
const { isMobile } = useViewport()
const store = useLinksStore()
const tagsStore = useTagsStore()
const cloakStore = useCloakStore()
const pixelsStore = usePixelsStore()

const showTagManager = ref(false)
const activePixels = ref<PixelTask[]>([])
const showCleanupDialog = ref(false)
const cleanupLinkId = ref<string>('')
const qrOpen = ref(false)
const qrUrl = ref('')
const qrTitle = ref('')
const qrSubtitle = ref('')
const qrFilename = ref('')

const activePageLinkCount = computed(() => store.pagedLinks.filter((l: any) => l.status === 'active').length)
const pageTotalClicks = computed(() => store.pagedLinks.reduce((s: number, l: any) => s + Number(l.totalClicks || 0), 0))
const pageTotalConversions = computed(() => store.pagedLinks.reduce((s: number, l: any) => s + Number(l.conversions || 0), 0))

function openQr(row: Link) {
  qrTitle.value = row.title || row.shortCode
  qrSubtitle.value = row.originalUrl
  qrUrl.value = buildShortUrl(row.shortCode)
  qrFilename.value = `link-${row.shortCode}`
  qrOpen.value = true
}

function openCleanup(row: Link) {
  cleanupLinkId.value = row.id
  showCleanupDialog.value = true
}

function onLinkCleaned() {
  store.loadLinks()
}

onMounted(async () => {
  store.loadLinks()
  tagsStore.load()
  cloakStore.loadGroups()
  activePixels.value = await pixelsStore.loadAllActive()
})

let debounceTimer: ReturnType<typeof setTimeout>
function onSearch() {
  clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    store.loadLinks(1)
  }, 300)
}

function onFilterChange() {
  store.loadLinks(1)
}

const showDialog = ref(false)
const isEdit = ref(false)
const editingId = ref<string | null>(null)
const formRef = ref<FormInstance>()

function tagColor(name: string): string {
  const tag = tagsStore.tags.find((x) => x.name === name)
  return tag?.color || ''
}

function cloakGroupOf(id: string | null) {
  if (!id) return null
  return cloakStore.groups.find((g) => g.id === id) || null
}

function pixelTaskOf(id: string | null) {
  if (!id) return null
  return activePixels.value.find((p) => p.id === id) || null
}

interface FormState {
  shortCode: string
  title: string
  notes: string
  tags: string[]
  expiresAt: string | null
  splitMode: SplitMode
  stickyEnabled: boolean
  ipHighPrecision: boolean
  targets: LinkTarget[]
  cloakGroupId: string | null
  pixelTaskId: string | null
}

const form = reactive<FormState>({
  shortCode: '',
  title: '',
  notes: '',
  tags: [],
  expiresAt: null,
  splitMode: 'weighted',
  stickyEnabled: false,
  ipHighPrecision: true,
  targets: [{ targetUrl: '', weight: 100, label: '', isActive: true }],
  cloakGroupId: null,
  pixelTaskId: null,
})

const weightTotal = computed(() =>
  form.targets.reduce((sum, t) => sum + (Number(t.weight) || 0), 0),
)

function splitModeTag(mode: SplitMode) {
  if (mode === 'weighted') return 'primary'
  if (mode === 'roundrobin') return 'success'
  return 'warning'
}

// 开发环境用后端端口(9110)拼短链,生产环境用当前 origin
const shortHost = import.meta.env.DEV
  ? `${window.location.protocol}//${window.location.hostname}:9110`
  : window.location.origin

function buildShortUrl(code: string) {
  return `${shortHost}/${code}`
}

function addTarget() {
  const remaining = Math.max(100 - weightTotal.value, 10)
  form.targets.push({ targetUrl: '', weight: remaining, label: '', isActive: true })
  // 新增后若之前只有 1 条,自动进入加权模式,保持默认
  if (form.targets.length === 2) {
    normalizeWeights()
  }
}

async function removeTarget(i: number) {
  if (form.targets.length <= 1) return
  const tg = form.targets[i]
  const label = tg.label || tg.targetUrl || `#${i + 1}`
  try {
    await ElMessageBox.confirm(
      t('links.removeTargetConfirm', { label }),
      t('links.removeTargetTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
      },
    )
  } catch {
    return // 用户取消
  }
  form.targets.splice(i, 1)
  if (form.targets.length === 1) {
    form.targets[0].weight = 100
  }
}

function normalizeWeights() {
  const n = form.targets.length
  if (n === 0) return
  const per = Math.floor(100 / n)
  let remainder = 100 - per * n
  form.targets.forEach((t, i) => {
    t.weight = per + (i < remainder ? 1 : 0)
  })
}

function resetForm() {
  form.shortCode = ''
  form.title = ''
  form.notes = ''
  form.tags = []
  form.expiresAt = null
  form.splitMode = 'weighted'
  form.stickyEnabled = false
  form.ipHighPrecision = true
  form.targets = [{ targetUrl: '', weight: 100, label: '', isActive: true }]
  form.cloakGroupId = null
  form.pixelTaskId = null
  isEdit.value = false
  editingId.value = null
}

function openCreate() {
  resetForm()
  isEdit.value = false
  showDialog.value = true
}

function openEdit(row: Link) {
  resetForm()
  isEdit.value = true
  editingId.value = row.id
  form.title = row.title
  form.notes = row.notes || ''
  form.tags = [...row.tags]
  form.expiresAt = row.expiresAt
  form.splitMode = row.splitMode
  form.stickyEnabled = !!row.stickyEnabled
  form.ipHighPrecision = row.ipHighPrecision !== false
  form.targets = row.targets.length
    ? row.targets.map((t) => ({
        id: t.id,
        targetUrl: t.targetUrl,
        weight: t.weight,
        label: t.label || '',
        isActive: t.isActive !== false,
      }))
    : [{ targetUrl: row.originalUrl, weight: 100, label: '', isActive: true }]
  form.cloakGroupId = row.cloakGroupId
  form.pixelTaskId = row.pixelTaskId
  showDialog.value = true
}

function onSelectionChange(rows: any[]) {
  store.selectedIds = rows.map((r: any) => r.id)
}

async function confirmDelete(row: Link) {
  try {
    await ElMessageBox.confirm(
      t('links.deleteConfirmDetail', {
        code: row.shortCode,
        targets: row.targets.length,
        clicks: row.totalClicks,
      }),
      t('links.deleteConfirmTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }
  store.deleteLink(row.id)
}

async function confirmBulkDelete() {
  const n = store.selectedIds.length
  if (n === 0) return
  try {
    await ElMessageBox.confirm(
      t('links.bulkDeleteConfirmDetail', { n }),
      t('links.deleteConfirmTitle'),
      {
        type: 'warning',
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }
  store.bulkDelete()
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString('zh-CN')
}

async function onTagsChange(next: string[]) {
  // 用户输入了新标签(allow-create),异步写入后端标签表
  for (const name of next) {
    if (!tagsStore.tags.find((t) => t.name === name)) {
      await tagsStore.ensure(name)
    }
  }
}

async function handleSubmit() {
  // 校验
  const cleaned = form.targets
    .map((tg) => ({ ...tg, targetUrl: tg.targetUrl.trim() }))
    .filter((tg) => tg.targetUrl)
  if (cleaned.length === 0) {
    ElMessage.warning(t('links.targetsRequired'))
    return
  }
  for (const tg of cleaned) {
    if (!/^https?:\/\//i.test(tg.targetUrl)) {
      ElMessage.warning(t('links.urlInvalid'))
      return
    }
  }
  if (form.splitMode === 'weighted' && cleaned.length > 1 && weightTotal.value !== 100) {
    ElMessage.warning(t('links.weightMustSum100'))
    return
  }

  const basePayload = {
    shortCode: form.shortCode || undefined,
    title: form.title || undefined,
    notes: form.notes,
    tags: form.tags.length ? form.tags : undefined,
    expiresAt: form.expiresAt ? new Date(form.expiresAt).toISOString() : undefined,
    splitMode: (cleaned.length > 1 ? form.splitMode : 'weighted') as SplitMode,
    stickyEnabled: cleaned.length > 1 ? form.stickyEnabled : false,
    ipHighPrecision: form.ipHighPrecision,
    targets: cleaned,
  }

  if (isEdit.value && editingId.value) {
    // 编辑时支持解绑:从有值改成 null
    await store.updateLink(editingId.value, {
      ...basePayload,
      cloakGroupId: form.cloakGroupId || null,
      unbindCloak: !form.cloakGroupId,
      pixelTaskId: form.pixelTaskId || null,
      unbindPixel: !form.pixelTaskId,
    })
  } else {
    await store.createLink({
      ...basePayload,
      cloakGroupId: form.cloakGroupId || null,
      pixelTaskId: form.pixelTaskId || null,
    })
  }
  showDialog.value = false
}
</script>

<style scoped lang="scss">
.filter-bar {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
}

.bulk-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 12px;
  padding: 8px 12px;
  background: var(--nc-warning-soft);
  border-radius: var(--nc-radius-md);

  .bulk-info {
    font-size: 13px;
    color: var(--nc-warning-text);
    font-weight: 500;
  }
}

.code-cell {
  display: flex;
  align-items: center;
  gap: var(--nc-space-2);
  min-width: 0;
}

// 窄屏合并单元格:第一行短码+状态,第二行完整短链
// 12 列共 1728px 在 390px 屏上要横向滚 4 屏才看得全,
// 这里把最关键的三项叠进一格,配合展开行看目标链接。
.code-cell-mobile {
  display: flex;
  flex-direction: column;
  gap: var(--nc-space-1);
  min-width: 0;

  .code-line {
    display: flex;
    align-items: center;
    gap: var(--nc-space-2);
    min-width: 0;
  }

  .meta-line {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--nc-space-2);
    min-width: 0;
  }

  .short-link {
    font-size: 12px;
    color: var(--nc-text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  // 点击量靠右,不参与压缩
  .click-count {
    flex: 0 0 auto;
    font-size: 12px;
    font-weight: 600;
  }
}

.short-code {
  font-family: 'SF Mono', Monaco, Consolas, monospace;
  font-size: 13px;
  font-weight: 600;
  color: var(--nc-primary);
  background: var(--nc-primary-soft);
  padding: 2px 8px;
  border-radius: var(--nc-radius-sm);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 100%;
}

.short-link {
  display: inline-flex;
  align-items: baseline;
  font-family: 'SF Mono', Monaco, Consolas, monospace;
  font-size: 13px;
  text-decoration: none;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;

  .host {
    color: var(--nc-text-secondary);
  }

  .code {
    color: var(--nc-primary);
    font-weight: 600;
  }

  &:hover .code {
    text-decoration: underline;
  }
}

.target-summary {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.url-text {
  font-size: 13px;
  color: var(--nc-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  display: inline-block;
  max-width: 220px;
}

.click-count {
  font-weight: 600;
  color: var(--nc-text);
}

.tag-chip-inline {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin: 1px 4px 1px 0;
  padding: 2px 8px;
  font-size: 11px;
  line-height: 1.4;
  border-radius: var(--nc-radius);
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);

  .dot {
    width: 6px;
    height: 6px;
    border-radius: var(--nc-radius-full);
    flex-shrink: 0;
  }
}

.cloak-chip,
.pixel-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  font-size: 11px;
  font-weight: 500;
  line-height: 1.4;
  border-radius: var(--nc-radius);
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);

  .dot {
    width: 6px;
    height: 6px;
    border-radius: var(--nc-radius-full);
    flex-shrink: 0;
  }
}

.pixel-chip .rate-badge {
  margin-left: 4px;
  padding: 0 5px;
  border-radius: var(--nc-radius-md);
  background: rgba(16, 185, 129, 0.1);
  color: var(--nc-success-dark);
  font-size: 10px;
  font-weight: 600;
}

.chip-empty {
  color: var(--nc-text-muted);
  font-size: 12px;
}

.tag-field {
  display: flex;
  gap: 8px;
  width: 100%;
}

:deep(.opt-row) {
  display: flex;
  align-items: center;
  gap: 8px;

  .opt-dot {
    width: 8px;
    height: 8px;
    border-radius: var(--nc-radius-full);
  }

  .opt-count {
    margin-left: auto;
    font-size: 11px;
    color: var(--nc-text-secondary);
  }
}

.date-text {
  font-size: 13px;
  color: var(--nc-text-muted);
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

// === Expand row: targets detail ===
.targets-panel {
  padding: 12px 16px 16px 58px;
  background: var(--nc-bg);
  // 让备注和 targets 表格只占需要的宽度,不要横向铺满整行
  max-width: 900px;

  .notes-block {
    display: inline-block;
    max-width: 100%;
    margin-bottom: 10px;
    padding: 8px 12px;
    background: var(--nc-warning-soft);
    border-left: 3px solid var(--nc-warning);
    border-radius: var(--nc-radius-sm);
    font-size: 13px;
    line-height: 1.5;
    white-space: pre-wrap;
    word-break: break-word;

    .notes-label {
      font-weight: 600;
      color: var(--nc-warning-text);
      margin-right: 6px;
    }

    .notes-text {
      color: var(--nc-warning-text);
    }
  }

  .targets-head {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
    font-size: 13px;
    font-weight: 500;
    color: var(--nc-text);
  }

  .url-mono {
    font-family: 'SF Mono', Monaco, monospace;
    font-size: 12px;
    color: var(--nc-text);
  }
}

// === Dialog: targets editor ===
.targets-editor {
  width: 100%;
}

.target-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;

  &.target-disabled {
    opacity: 0.5;

    .url-input :deep(.el-input__inner),
    .label-input :deep(.el-input__inner) {
      text-decoration: line-through;
    }
  }

  .idx {
    width: 28px;
    font-size: 12px;
    color: var(--nc-text-secondary);
  }

  .url-input {
    flex: 1 1 auto;
  }

  .label-input {
    flex: 0 0 140px;
  }

  .weight-input {
    flex: 0 0 90px;
  }

  .pct {
    font-size: 12px;
    color: var(--nc-text-secondary);
  }
}

// 窄屏:一行放不下「序号 + URL + 备注 + 权重 + 开关 + 删除」。
// 不换行的话 URL 输入框会被压到 50 来 px,等于没法填。
@media (max-width: 640px) {
  .target-row {
    flex-wrap: wrap;
    // 每个目标之间拉开距离并加分隔线,换行后才分得清哪几行属于同一个目标
    padding-bottom: var(--nc-space-3);
    margin-bottom: var(--nc-space-3);
    border-bottom: 1px dashed var(--nc-border);

    .url-input {
      // 序号 28px + gap 8px 之外的整行宽度都给 URL
      flex: 1 1 calc(100% - 36px);
    }

    .label-input {
      flex: 1 1 100%;
    }

    .weight-input {
      flex: 0 0 90px;
    }
  }
}

.weight-summary {
  margin-top: 8px;
  font-size: 12px;

  .weight-ok {
    color: var(--nc-success);
  }

  .weight-warn {
    color: var(--nc-warning);
  }

  a {
    color: var(--nc-primary);
    margin-left: 4px;
  }
}

.hint-block {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);

  b {
    color: var(--nc-text);
    font-weight: 600;
  }
}
</style>
