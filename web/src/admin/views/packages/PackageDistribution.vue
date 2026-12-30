<template>
  <div class="page-container">
    <PageHero
      :title="t('packages.title')"
      :subtitle="t('packages.subtitle')"
      :badge="`${apps.length} 个应用`"
      :icon="Box"
      accent="cyan"
    >
      <template #actions>
        <el-button :icon="Refresh" :loading="loading" @click="loadApps">{{ t('common.refresh') }}</el-button>
        <el-button type="primary" :icon="Plus" @click="openCreateApp">{{ t('packages.createApp') }}</el-button>
      </template>
    </PageHero>

    <div v-if="error" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ error }}</span>
      <el-button size="small" type="danger" plain @click="loadApps">{{ t('common.retry') }}</el-button>
    </div>

    <!-- Summary Stats（无缝一体化指标带） -->
    <div class="metric-strip cols-4 mb-16">
      <StatCard
        :icon="Box"
        :label="t('packages.totalApps')"
        :value="apps.length"
        icon-bg="rgba(59, 130, 246, 0.12)"
        icon-color="#3b82f6"
      />
      <StatCard
        :icon="View"
        :label="t('packages.totalViews')"
        :value="totalViews"
        icon-bg="rgba(20, 184, 166, 0.12)"
        icon-color="#14b8a6"
      />
      <StatCard
        :icon="Download"
        :label="t('packages.totalDownloads')"
        :value="totalDownloads"
        icon-bg="rgba(16, 185, 129, 0.12)"
        icon-color="#10b981"
      />
      <div class="storage-card">
        <div class="storage-label">{{ t('packages.storageUsed') }}</div>
        <div class="storage-val tabular-nums">{{ formatBytes(totalLocalBytes) }}</div>
        <div class="storage-meta">{{ totalAssets }} {{ t('packages.assetsCount') }}</div>
      </div>
    </div>

    <!-- App List -->
    <div class="card">
      <div class="filter-bar">
        <el-input
          v-model="keyword"
          :placeholder="t('packages.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          style="width: 280px"
          @input="onSearch"
        />
        <el-radio-group v-model="statusFilter" size="small" @change="loadApps">
          <el-radio-button value="all">{{ t('common.all') }}</el-radio-button>
          <el-radio-button value="active">{{ t('links.active') }}</el-radio-button>
          <el-radio-button value="paused">{{ t('links.paused') }}</el-radio-button>
        </el-radio-group>
      </div>

      <el-table :data="apps" v-loading="loading" row-key="id" stripe style="margin-top: 16px">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="assets-panel">
              <div class="assets-panel-head">
                <div class="assets-title">
                  <strong>{{ t('packages.assetsList') }} ({{ row.assets.length }})</strong>
                  <span v-if="row.bundle_id" class="mono bundle-pill">{{ row.bundle_id }}</span>
                </div>
                <div class="assets-actions">
                  <el-button size="small" type="primary" :icon="Upload" @click="openAssetDialog(row, s3Ready ? 's3' : 'local')">
                    {{ t('packages.publishRelease') }}
                  </el-button>
                  <el-button size="small" plain :icon="LinkIcon" @click="openAssetDialog(row, 'external')">
                    {{ t('packages.addExternal') }}
                  </el-button>
                  <el-button size="small" plain @click="openWorkspace(row, 'releases')">
                    {{ t('packages.openWorkspace') }}
                  </el-button>
                </div>
              </div>

              <el-table v-if="row.assets.length > 0" :data="row.assets" size="small" border>
                <el-table-column :label="t('packages.platform')" width="110">
                  <template #default="{ row: a }">
                    <el-tag size="small" :type="platformTagType(a.platform)">{{ platformLabel(a.platform) }}</el-tag>
                  </template>
                </el-table-column>
                <el-table-column :label="t('packages.version')" width="195">
                  <template #default="{ row: a }">
                    <span class="mono">v{{ a.version }}</span>
                    <el-tag
                      size="small"
                      :type="a.channel === 'beta' ? 'warning' : a.channel === 'canary' ? 'danger' : 'success'"
                      effect="plain"
                      style="margin-left: 4px"
                    >
                      {{ a.channel === 'beta' ? t('packages.channelBeta') : a.channel === 'canary' ? t('packages.channelCanary') : t('packages.channelStable') }}
                    </el-tag>
                    <el-tag v-if="a.is_forced" size="small" type="danger" effect="plain" style="margin-left: 4px">!</el-tag>
                    <el-tag
                      v-if="(a.rollout_weight ?? 100) < 100"
                      size="small"
                      type="primary"
                      effect="plain"
                      style="margin-left: 4px"
                    >
                      {{ a.rollout_weight }}%
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column :label="t('packages.arch')" width="96" prop="arch" />
                <el-table-column :label="t('packages.source')" min-width="240">
                  <template #default="{ row: a }">
                    <div class="source-cell">
                      <el-tag
                        size="small"
                        effect="plain"
                        :type="a.storage_type === 's3' ? 'primary' : a.storage_type === 'local' ? 'success' : 'info'"
                      >
                        {{ a.storage_type === 's3' ? 'S3/R2/OSS' : a.storage_type === 'local' ? t('packages.localFile') : t('packages.externalUrl') }}
                      </el-tag>
                      <span class="mono file-text" :title="a.storage_type === 'external' ? a.external_url : a.file_name">
                        {{ a.storage_type === 'external' ? a.external_url : a.file_name }}
                      </span>
                    </div>
                    <div v-if="a.sha256" class="sha-mini mono" :title="a.sha256">
                      SHA256: {{ a.sha256.slice(0, 16) }}…
                    </div>
                  </template>
                </el-table-column>
                <el-table-column :label="t('packages.size')" width="96" align="right">
                  <template #default="{ row: a }">
                    <span class="tabular-nums">{{ formatBytes(a.file_size) }}</span>
                  </template>
                </el-table-column>
                <el-table-column :label="t('packages.downloads')" width="90" align="right">
                  <template #default="{ row: a }">
                    <span class="tabular-nums">{{ a.downloads.toLocaleString() }}</span>
                  </template>
                </el-table-column>
                <el-table-column :label="t('common.status')" width="84" align="center">
                  <template #default="{ row: a }">
                    <el-switch :model-value="a.is_active" size="small" @change="toggleAssetActive(a)" />
                  </template>
                </el-table-column>
                <el-table-column :label="t('common.actions')" width="146" align="center">
                  <template #default="{ row: a }">
                    <el-popconfirm :title="t('packages.promoteConfirm')" @confirm="promoteAsset(a)">
                      <template #reference>
                        <span>
                          <el-tooltip :content="t('packages.promoteOrRollback')">
                            <el-button size="small" text type="warning" :icon="Top" />
                          </el-tooltip>
                        </span>
                      </template>
                    </el-popconfirm>
                    <el-button size="small" text type="primary" :icon="Download" @click="openDirectDownload(row, a)" />
                    <el-popconfirm :title="t('packages.deleteAssetConfirm')" @confirm="deleteAsset(a.id)">
                      <template #reference>
                        <el-button size="small" text type="danger" :icon="Delete" />
                      </template>
                    </el-popconfirm>
                  </template>
                </el-table-column>
              </el-table>
              <div v-else class="empty-assets">{{ t('packages.noAssetsYet') }}</div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('packages.appName')" min-width="220">
          <template #default="{ row }">
            <div class="app-cell app-cell-clickable" @click="openWorkspace(row, 'releases')">
              <img v-if="row.icon_url" :src="row.icon_url" class="app-thumb" alt="" />
              <div v-else class="app-thumb-fallback">{{ (row.name || 'A').slice(0, 1).toUpperCase() }}</div>
              <div class="app-meta-col">
                <div class="app-name ellipsis" :title="row.name">{{ row.name }}</div>
                <div class="app-summary ellipsis" :title="row.summary || row.bundle_id || ''">{{ row.summary || row.bundle_id || '-' }}</div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('packages.distUrl')" min-width="210">
          <template #default="{ row }">
            <div class="url-col">
              <div class="url-top">
                <a :href="buildDistUrl(row.slug)" target="_blank" rel="noopener" class="dist-link mono">
                  /d/{{ row.slug }}
                </a>
                <CopyButton :text="buildDistUrl(row.slug)" />
              </div>
              <div class="url-tags">
                <span class="micro-pill">{{ row.download_mode === 'direct' ? t('packages.modeDirect') : t('packages.modePage') }}</span>
                <span v-if="row.pixel_task_id" class="micro-pill accent clickable-tag" @click="openWorkspace(row, 'pixel')">
                  {{ t('packages.pixelBound') }}
                </span>
                <span v-if="row.access_code" class="micro-pill warn">{{ t('packages.locked') }}</span>
                <span v-if="row.cloak_group_id" class="micro-pill danger">{{ cloakGroupName(row.cloak_group_id) }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('packages.platforms')" width="150">
          <template #default="{ row }">
            <div class="platform-badges">
              <span v-for="p in uniquePlatforms(row.assets)" :key="p" class="micro-pill">
                {{ platformLabel(p) }}
              </span>
              <span v-if="!row.assets.length" class="hint">-</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('packages.metrics')" width="128" align="right">
          <template #default="{ row }">
            <div class="tabular-nums" style="font-weight: 600; color: var(--nc-text-strong)">
              {{ row.total_downloads.toLocaleString() }}
              <span v-if="row.max_downloads > 0" class="hint">/ {{ row.max_downloads }}</span>
            </div>
            <div class="hint tabular-nums" style="font-size: 11.5px">{{ row.total_views.toLocaleString() }} {{ t('packages.views') }}</div>
          </template>
        </el-table-column>

        <el-table-column :label="t('common.status')" width="84" align="center">
          <template #default="{ row }">
            <span class="status-dot-pill" :class="row.status === 'active' ? 'active' : 'paused'">
              <i />{{ row.status === 'active' ? t('links.active') : t('links.paused') }}
            </span>
          </template>
        </el-table-column>

        <el-table-column :label="t('common.actions')" width="196" align="right" fixed="right">
          <template #default="{ row }">
            <div class="row-action-group">
              <el-button size="small" type="primary" plain @click="openWorkspace(row, 'releases')">
                工作台
              </el-button>
              <el-button size="small" @click="openWorkspace(row, 'app-screen')">
                大屏
              </el-button>
              <el-dropdown trigger="click" @command="(cmd: string) => handleRowAction(cmd, row)">
                <el-button size="small" class="more-icon-btn" :icon="MoreFilled" />
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="publish" :icon="Upload">{{ t('packages.publishRelease') }}</el-dropdown-item>
                    <el-dropdown-item command="install-logs" :icon="DataLine">安装数据明细</el-dropdown-item>
                    <el-dropdown-item command="updater" :icon="DocumentCopy">{{ t('packages.tabUpdater') }}</el-dropdown-item>
                    <el-dropdown-item command="qr" :icon="Grid">{{ t('common.qrCode') }}</el-dropdown-item>
                    <el-dropdown-item command="edit" :icon="Edit">{{ t('common.edit') }}</el-dropdown-item>
                    <el-dropdown-item command="delete" :icon="Delete" divided style="color: #dc2626">{{ t('common.delete') }}</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- Create / Edit App Dialog -->
    <el-dialog v-model="appDialogOpen" :title="editingAppId ? t('packages.editApp') : t('packages.createApp')" width="620px">
      <el-form :model="appForm" label-position="top" class="compact-grid-form">
        <div class="form-row-2">
          <el-form-item :label="t('packages.appName')" required>
            <el-input v-model="appForm.name" :placeholder="t('packages.appNamePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('packages.slug')">
            <el-input v-model="appForm.slug" :placeholder="t('packages.slugPlaceholder')">
              <template #prepend>/d/</template>
            </el-input>
          </el-form-item>
        </div>
        <div class="form-row-2">
          <el-form-item :label="t('packages.bundleId')">
            <el-input v-model="appForm.bundle_id" placeholder="com.example.app (iOS OTA)" />
          </el-form-item>
          <el-form-item :label="t('packages.iconUrl')">
            <el-input v-model="appForm.icon_url" placeholder="https://..." />
          </el-form-item>
        </div>
        <div class="form-row-2">
          <el-form-item :label="t('packages.downloadMode')">
            <el-radio-group v-model="appForm.download_mode">
              <el-radio-button value="page">{{ t('packages.modePage') }}</el-radio-button>
              <el-radio-button value="direct">{{ t('packages.modeDirect') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="落地页模板">
            <el-select v-model="appForm.landing_template" style="width: 100%">
              <el-option value="minimal" label="极简白瓷 (TestFlight / Linear)" />
              <el-option value="obsidian" label="暗夜碳墨 (Obsidian Dark)" />
              <el-option value="editorial" label="瑞士报刊 (Warm Editorial)" />
              <el-option value="store" label="原生应用商店 (App Store)" />
            </el-select>
          </el-form-item>
        </div>
        <el-form-item :label="t('packages.summary')">
          <I18nTextField
            v-model="appForm.summary"
            v-model:i18n-json="appForm.summary_i18n"
            :placeholder="t('packages.summaryPlaceholder')"
          />
        </el-form-item>
        <div class="form-row-2">
          <el-form-item :label="t('packages.accessCode')">
            <el-input v-model="appForm.access_code" :placeholder="t('packages.accessCodePlaceholder')" clearable />
          </el-form-item>
          <el-form-item :label="t('packages.maxDownloads')">
            <div class="inline-num-wrap">
              <el-input-number v-model="appForm.max_downloads" :min="0" :max="10000000" />
              <span class="unit">0 = {{ t('packages.unlimited') }}</span>
            </div>
          </el-form-item>
        </div>
        <div class="form-row-2">
          <el-form-item :label="t('packages.expiresAt')">
            <el-date-picker
              v-model="appForm.expires_at"
              type="datetime"
              :placeholder="t('packages.expiresAtPlaceholder')"
              clearable
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item :label="t('links.cloakGroup')">
            <el-select
              v-model="appForm.cloak_group_id"
              clearable
              :placeholder="t('links.cloakGroupPlaceholder')"
              style="width: 100%"
            >
              <el-option v-for="g in cloakStore.groups" :key="g.id" :label="g.name" :value="Number(g.id)" />
            </el-select>
          </el-form-item>
        </div>
        <el-form-item :label="t('common.status')">
          <el-radio-group v-model="appForm.status">
            <el-radio-button value="active">{{ t('links.active') }}</el-radio-button>
            <el-radio-button value="paused">{{ t('links.paused') }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('packages.description')">
          <I18nTextField
            v-model="appForm.description"
            v-model:i18n-json="appForm.description_i18n"
            textarea
            :rows="3"
            placeholder="可选安装步骤或环境说明"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="appDialogOpen = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="savingApp" @click="submitApp">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>

    <!-- Upload Local / S3 / Add External Asset Dialog -->
    <el-dialog
      v-model="assetDialogOpen"
      :title="assetMode === 'external' ? t('packages.addExternal') : t('packages.uploadLocal')"
      width="620px"
    >
      <el-form :model="assetForm" label-position="top" class="compact-grid-form">
        <el-form-item :label="t('packages.storageMode')">
          <el-radio-group v-model="assetMode">
            <el-radio-button value="local">{{ t('packages.localFile') }}</el-radio-button>
            <el-radio-button value="s3">S3 / R2 / OSS</el-radio-button>
            <el-radio-button value="external">{{ t('packages.externalUrl') }}</el-radio-button>
          </el-radio-group>
          <div v-if="assetMode === 's3' && !s3Ready" class="hint-warn">
            {{ t('packages.s3NotConfigured') }}
            <el-button size="small" type="primary" link @click="router.push({ path: '/settings', query: { tab: 'storage' } })">
              {{ t('packages.goConfigS3') }}
            </el-button>
          </div>
        </el-form-item>

        <el-form-item v-if="assetMode !== 'external'" :label="t('packages.selectFile')" required>
          <input ref="fileInputRef" type="file" class="file-input" @change="onFilePicked" />
          <div v-if="pickedFile" class="picked-meta">
            <span class="mono">{{ pickedFile.name }}</span> ({{ formatBytes(pickedFile.size) }})
            <el-tag v-if="parsingApk" size="small" type="info" style="margin-left: 6px">{{ t('packages.parsingApk') }}</el-tag>
            <el-tag v-else-if="parsedApkPackage" size="small" type="success" style="margin-left: 6px">
              APK: {{ parsedApkPackage }}
            </el-tag>
          </div>
          <el-progress v-if="uploading && uploadPercent > 0" :percentage="uploadPercent" style="width: 100%; margin-top: 8px" />
        </el-form-item>

        <el-form-item v-else :label="t('packages.externalUrl')" required>
          <el-input v-model="assetForm.external_url" placeholder="https://cdn.example.com/app-v2.0.apk" />
        </el-form-item>

        <div class="form-row-2">
          <el-form-item :label="t('packages.platform')" required>
            <el-select v-model="assetForm.platform" style="width: 100%">
              <el-option value="android" label="Android (.apk)" />
              <el-option value="ios" label="iOS (.ipa / App Store / TestFlight)" />
              <el-option value="windows" label="Windows (.exe / .msi)" />
              <el-option value="macos" label="macOS (.dmg / .pkg)" />
              <el-option value="linux" label="Linux (.deb / .rpm / .AppImage)" />
              <el-option value="other" label="Other (.zip / .gz)" />
            </el-select>
          </el-form-item>

          <el-form-item :label="t('packages.arch')">
            <el-select v-model="assetForm.arch" style="width: 100%">
              <el-option value="universal" :label="t('packages.archUniversal')" />
              <el-option value="arm64" label="ARM64 / Apple Silicon" />
              <el-option value="x64" label="x64 / amd64" />
              <el-option value="x86" label="x86" />
            </el-select>
          </el-form-item>
        </div>

        <div class="form-row-2">
          <el-form-item :label="t('packages.version')" required>
            <el-input v-model="assetForm.version" placeholder="2.1.0 (APK 可自动解析)" />
          </el-form-item>

          <el-form-item :label="t('packages.versionCode')">
            <el-input-number v-model="assetForm.version_code" :min="0" style="width: 100%" />
          </el-form-item>
        </div>

        <div class="form-row-2">
          <el-form-item :label="t('packages.channel')">
            <el-radio-group v-model="assetForm.channel">
              <el-radio-button value="stable">{{ t('packages.channelStable') }}</el-radio-button>
              <el-radio-button value="beta">{{ t('packages.channelBeta') }}</el-radio-button>
              <el-radio-button value="canary">{{ t('packages.channelCanary') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>

          <el-form-item :label="t('packages.minSupportedCode')">
            <el-input-number v-model="assetForm.min_supported_code" :min="0" style="width: 100%" />
          </el-form-item>
        </div>

        <div class="form-row-2 switch-cards-row">
          <div class="switch-card">
            <div class="sc-info">
              <div class="sc-title">{{ t('packages.releaseStrategy') }}</div>
              <div class="sc-sub">{{ t('packages.replaceExisting') }}</div>
            </div>
            <el-switch v-model="assetForm.replace_existing" />
          </div>
          <div class="switch-card">
            <div class="sc-info">
              <div class="sc-title">{{ t('packages.isForced') }}</div>
              <div class="sc-sub">低版本客户端强制升级提示</div>
            </div>
            <el-switch v-model="assetForm.is_forced" />
          </div>
        </div>

        <el-form-item v-if="!assetForm.replace_existing" :label="t('packages.rolloutWeight')">
          <el-slider v-model="assetForm.rollout_weight" :min="1" :max="100" show-input style="width: 100%" />
          <div class="hint">{{ t('packages.rolloutWeightHint') }}</div>
        </el-form-item>

        <el-form-item :label="t('packages.changelog')">
          <I18nTextField
            v-model="assetForm.changelog"
            v-model:i18n-json="assetForm.changelog_i18n"
            textarea
            :rows="3"
            placeholder="默认更新说明（可点击下方配置 39 国语种覆盖文案）"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="assetDialogOpen = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="uploading" @click="submitAsset">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- QR Code Dialog -->
    <QrCodeDialog
      v-model="qrOpen"
      :url="qrUrl"
      :title="qrTitle"
      :filename="qrFilename"
    />

    <!-- 一站式 App 分发工作台抽屉（版本发布/回滚 · 更新检测 · 像素归因 · 落地页与短链） -->
    <PackageWorkspaceDrawer
      ref="workspaceDrawerRef"
      v-model="workspaceOpen"
      :app-id="workspaceAppId"
      :initial-tab="workspaceInitialTab"
      @changed="loadApps"
      @publish-release="(app) => app && openAssetDialog(app, s3Ready ? 's3' : 'local')"
      @add-external="(app) => app && openAssetDialog(app, 'external')"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Plus, Refresh, Search, Box, View, Download, Upload, Delete, Edit, Grid, Link as LinkIcon, DocumentCopy, Top, DataLine, MoreFilled,
} from '@element-plus/icons-vue'
import http from '@/admin/services/http'
import { useCloakStore } from '@/admin/stores/cloak'
import PageHero from '@/admin/components/PageHero.vue'
import StatCard from '@/admin/components/StatCard.vue'
import CopyButton from '@/admin/components/CopyButton.vue'
import QrCodeDialog from '@/admin/components/QrCodeDialog.vue'
import I18nTextField from '@/admin/components/I18nTextField.vue'
import PackageWorkspaceDrawer from './PackageWorkspaceDrawer.vue'
import type { AppDistribution, AppPackageAsset, PackagePlatform, PackageArch, PackageChannel } from '@/types'

const { t } = useI18n()
const router = useRouter()
const cloakStore = useCloakStore()

const loading = ref(false)
const error = ref('')
const apps = ref<AppDistribution[]>([])
const s3Ready = ref(false)
const keyword = ref('')
const statusFilter = ref<'all' | 'active' | 'paused'>('all')
let searchTimer: ReturnType<typeof setTimeout> | null = null
let appsSeq = 0
let storageSeq = 0
let apkParseSeq = 0
let unmounted = false

const totalViews = computed(() => apps.value.reduce((s, a) => s + (a.total_views || 0), 0))
const totalDownloads = computed(() => apps.value.reduce((s, a) => s + (a.total_downloads || 0), 0))
const totalLocalBytes = computed(() => apps.value.reduce((s, a) => s + (a.total_local_bytes || 0), 0))
const totalAssets = computed(() => apps.value.reduce((s, a) => s + (a.assets?.length || 0), 0))

const appDialogOpen = ref(false)
const editingAppId = ref<number | null>(null)
const savingApp = ref(false)
const appForm = reactive({
  name: '',
  slug: '',
  bundle_id: '',
  summary: '',
  summary_i18n: '',
  description: '',
  description_i18n: '',
  icon_url: '',
  download_mode: 'page' as 'page' | 'direct',
  landing_template: 'minimal',
  status: 'active' as 'active' | 'paused',
  access_code: '',
  max_downloads: 0,
  expires_at: null as Date | null,
  cloak_group_id: null as number | null,
  pixel_task_id: null as number | null,
})

const assetDialogOpen = ref(false)
const assetTargetApp = ref<AppDistribution | null>(null)
const assetMode = ref<'local' | 's3' | 'external'>('local')
const uploading = ref(false)
const uploadPercent = ref(0)
const parsingApk = ref(false)
const parsedApkPackage = ref('')
const pickedFile = ref<File | null>(null)
const fileInputRef = ref<HTMLInputElement | null>(null)
const assetForm = reactive({
  platform: 'android' as PackagePlatform,
  arch: 'universal' as PackageArch,
  channel: 'stable' as PackageChannel,
  version: '',
  version_code: 1,
  min_supported_code: 0,
  rollout_weight: 100,
  replace_existing: true,
  changelog: '',
  changelog_i18n: '',
  external_url: '',
  is_forced: false,
})

const workspaceOpen = ref(false)
const workspaceAppId = ref<number | null>(null)
const workspaceInitialTab = ref('releases')
const workspaceDrawerRef = ref<InstanceType<typeof PackageWorkspaceDrawer> | null>(null)

function openWorkspace(app: AppDistribution, tab = 'releases') {
  workspaceAppId.value = app.id
  workspaceInitialTab.value = tab
  workspaceOpen.value = true
}

function handleRowAction(cmd: string, row: AppDistribution) {
  if (cmd === 'publish') {
    openAssetDialog(row, s3Ready.value ? 's3' : 'local')
  } else if (cmd === 'install-logs') {
    openWorkspace(row, 'install-logs')
  } else if (cmd === 'updater') {
    openWorkspace(row, 'updater')
  } else if (cmd === 'qr') {
    openQr(row)
  } else if (cmd === 'edit') {
    openEditApp(row)
  } else if (cmd === 'delete') {
    ElMessageBox.confirm(t('packages.deleteAppConfirm'), t('common.delete'), {
      type: 'warning',
      confirmButtonText: t('common.delete'),
      cancelButtonText: t('common.cancel'),
    })
      .then(() => deleteApp(row.id))
      .catch(() => {})
  }
}

const qrOpen = ref(false)
const qrUrl = ref('')
const qrTitle = ref('')
const qrFilename = ref('')

function buildDistUrl(slug: string) {
  return `${window.location.origin}/d/${slug}`
}

function formatBytes(n: number) {
  if (!n || n <= 0) return '-'
  const units = ['B', 'KB', 'MB', 'GB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

function platformLabel(p: string) {
  const map: Record<string, string> = {
    android: 'Android',
    ios: 'iOS',
    windows: 'Windows',
    macos: 'macOS',
    linux: 'Linux',
    other: 'Other',
  }
  return map[p] || p
}

function platformTagType(p: string): any {
  const map: Record<string, string> = {
    android: 'success',
    ios: 'primary',
    windows: 'warning',
    macos: 'info',
    linux: 'danger',
  }
  return map[p] || 'info'
}

function uniquePlatforms(assets: AppPackageAsset[]) {
  return Array.from(new Set((assets || []).filter((a) => a.is_active).map((a) => a.platform)))
}

async function loadApps() {
  const seq = ++appsSeq
  loading.value = true
  error.value = ''
  try {
    const res: any = await http.get('/admin/packages', {
      params: {
        keyword: keyword.value || undefined,
        status: statusFilter.value !== 'all' ? statusFilter.value : undefined,
      },
    })
    if (unmounted || seq !== appsSeq) return
    apps.value = res.data?.list || []
  } catch (e: any) {
    if (unmounted || seq !== appsSeq) return
    error.value = e?.message || '加载失败'
  } finally {
    if (!unmounted && seq === appsSeq) loading.value = false
  }
}

function onSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => loadApps(), 280)
}

function cloakGroupName(id: number | null) {
  if (!id) return ''
  const g = cloakStore.groups.find((x) => Number(x.id) === Number(id))
  return g ? g.name : `Cloak #${id}`
}

function openCreateApp() {
  editingAppId.value = null
  Object.assign(appForm, {
    name: '',
    slug: '',
    bundle_id: '',
    summary: '',
    summary_i18n: '',
    description: '',
    description_i18n: '',
    icon_url: '',
    download_mode: 'page',
    landing_template: 'minimal',
    status: 'active',
    access_code: '',
    max_downloads: 0,
    expires_at: null,
    cloak_group_id: null,
    pixel_task_id: null,
  })
  appDialogOpen.value = true
}

function openEditApp(app: AppDistribution) {
  editingAppId.value = app.id
  Object.assign(appForm, {
    name: app.name,
    slug: app.slug,
    bundle_id: app.bundle_id,
    summary: app.summary,
    summary_i18n: app.summary_i18n || '',
    description: app.description,
    description_i18n: app.description_i18n || '',
    icon_url: app.icon_url,
    download_mode: app.download_mode,
    landing_template: app.landing_template || 'minimal',
    status: app.status,
    access_code: app.access_code,
    max_downloads: app.max_downloads,
    expires_at: app.expires_at ? new Date(app.expires_at) : null,
    cloak_group_id: app.cloak_group_id ?? null,
    pixel_task_id: app.pixel_task_id ?? null,
  })
  appDialogOpen.value = true
}

async function submitApp() {
  if (!appForm.name.trim()) {
    ElMessage.warning(t('packages.appNameRequired'))
    return
  }
  savingApp.value = true
  try {
    const payload = {
      ...appForm,
      expires_at: appForm.expires_at instanceof Date ? appForm.expires_at.toISOString() : '',
    }
    if (editingAppId.value) {
      await http.put(`/admin/packages/${editingAppId.value}`, payload)
    } else {
      await http.post('/admin/packages', payload)
    }
    ElMessage.success(t('common.saveSuccess'))
    appDialogOpen.value = false
    await loadApps()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    savingApp.value = false
  }
}

async function deleteApp(id: number) {
  try {
    await http.delete(`/admin/packages/${id}`)
    ElMessage.success(t('common.success'))
    await loadApps()
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  }
}

function openAssetDialog(app: AppDistribution | null | undefined, mode: 'local' | 's3' | 'external') {
  if (!app || !app.id) return
  assetTargetApp.value = app
  assetMode.value = mode
  pickedFile.value = null
  parsedApkPackage.value = ''
  parsingApk.value = false
  uploadPercent.value = 0
  if (fileInputRef.value) fileInputRef.value.value = ''
  Object.assign(assetForm, {
    platform: 'android',
    arch: 'universal',
    channel: 'stable',
    version: '',
    version_code: (app.assets?.length || 0) + 1,
    min_supported_code: 0,
    rollout_weight: 100,
    replace_existing: true,
    changelog: '',
    changelog_i18n: '',
    external_url: '',
    is_forced: false,
  })
  assetDialogOpen.value = true
}

async function onFilePicked(ev: Event) {
  const input = ev.target as HTMLInputElement
  const f = input.files?.[0] || null
  pickedFile.value = f
  parsedApkPackage.value = ''
  const seq = ++apkParseSeq
  if (!f) {
    parsingApk.value = false
    return
  }
  const low = f.name.toLowerCase()
  if (low.endsWith('.apk')) {
    assetForm.platform = 'android'
    // 自动解析 AndroidManifest.xml 回填版本号与版本码(带代次守卫防快选覆盖)
    parsingApk.value = true
    try {
      const fd = new FormData()
      fd.append('file', f)
      const res: any = await http.post('/admin/packages/parse-apk', fd, {
        headers: { 'Content-Type': 'multipart/form-data' },
        timeout: 0,
      })
      if (unmounted || seq !== apkParseSeq) return
      const meta = res.data
      if (meta?.version_name && !assetForm.version) assetForm.version = meta.version_name
      if (meta?.version_code > 0) assetForm.version_code = meta.version_code
      if (meta?.package_name) parsedApkPackage.value = meta.package_name
    } catch {
      // 解析失败不阻断,允许用户手填
    } finally {
      if (!unmounted && seq === apkParseSeq) parsingApk.value = false
    }
  } else if (low.endsWith('.ipa')) assetForm.platform = 'ios'
  else if (low.endsWith('.exe') || low.endsWith('.msi')) assetForm.platform = 'windows'
  else if (low.endsWith('.dmg') || low.endsWith('.pkg')) assetForm.platform = 'macos'
  else if (low.endsWith('.deb') || low.endsWith('.rpm') || low.endsWith('.appimage')) assetForm.platform = 'linux'
}

async function submitAsset() {
  if (!assetTargetApp.value) return
  if (!assetForm.version.trim() && !(pickedFile.value && pickedFile.value.name.toLowerCase().endsWith('.apk'))) {
    ElMessage.warning(t('packages.versionRequired'))
    return
  }

  uploading.value = true
  uploadPercent.value = 0
  try {
    if (assetMode.value !== 'external') {
      if (!pickedFile.value) {
        ElMessage.warning(t('packages.fileRequired'))
        return
      }
      const fd = new FormData()
      fd.append('file', pickedFile.value)
      fd.append('storage_type', assetMode.value)
      fd.append('platform', assetForm.platform)
      fd.append('arch', assetForm.arch)
      fd.append('channel', assetForm.channel)
      fd.append('version', assetForm.version.trim())
      fd.append('version_code', String(assetForm.version_code || 0))
      fd.append('min_supported_code', String(assetForm.min_supported_code || 0))
      fd.append('rollout_weight', String(assetForm.replace_existing ? 100 : (assetForm.rollout_weight || 100)))
      fd.append('replace_existing', assetForm.replace_existing ? 'true' : 'false')
      fd.append('changelog', assetForm.changelog)
      fd.append('changelog_i18n', assetForm.changelog_i18n || '')
      fd.append('is_forced', assetForm.is_forced ? 'true' : 'false')

      await http.post(`/admin/packages/${assetTargetApp.value.id}/assets`, fd, {
        headers: { 'Content-Type': 'multipart/form-data' },
        timeout: 0,
        onUploadProgress: (ev: any) => {
          if (ev.total) uploadPercent.value = Math.round((ev.loaded / ev.total) * 100)
        },
      })
    } else {
      if (!assetForm.external_url.trim()) {
        ElMessage.warning(t('packages.externalUrlRequired'))
        return
      }
      await http.post(`/admin/packages/${assetTargetApp.value.id}/assets`, {
        platform: assetForm.platform,
        arch: assetForm.arch,
        channel: assetForm.channel,
        version: assetForm.version.trim(),
        version_code: assetForm.version_code,
        min_supported_code: assetForm.min_supported_code,
        rollout_weight: assetForm.replace_existing ? 100 : assetForm.rollout_weight,
        replace_existing: assetForm.replace_existing,
        changelog: assetForm.changelog,
        changelog_i18n: assetForm.changelog_i18n || '',
        external_url: assetForm.external_url.trim(),
        is_forced: assetForm.is_forced,
      })
    }
    ElMessage.success(t('common.success'))
    assetDialogOpen.value = false
    await loadApps()
    if (workspaceOpen.value) {
      await workspaceDrawerRef.value?.reload()
    }
  } catch (e: any) {
    ElMessage.error(e?.message || '上传失败')
  } finally {
    uploading.value = false
  }
}

async function toggleAssetActive(asset: AppPackageAsset) {
  try {
    await http.put(`/admin/packages/assets/${asset.id}`, { is_active: !asset.is_active })
    asset.is_active = !asset.is_active
  } catch (e: any) {
    ElMessage.error(e?.message || '操作失败')
  }
}

async function promoteAsset(asset: AppPackageAsset) {
  try {
    await http.post(`/admin/packages/assets/${asset.id}/promote`)
    ElMessage.success(t('packages.promoteSuccess'))
    await loadApps()
    if (workspaceOpen.value) {
      await workspaceDrawerRef.value?.reload()
    }
  } catch (e: any) {
    ElMessage.error(e?.message || '操作失败')
  }
}

async function deleteAsset(assetId: number) {
  try {
    await http.delete(`/admin/packages/assets/${assetId}`)
    ElMessage.success(t('common.success'))
    await loadApps()
    if (workspaceOpen.value) {
      await workspaceDrawerRef.value?.reload()
    }
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  }
}

function openDirectDownload(app: AppDistribution, asset: AppPackageAsset) {
  const code = app.access_code ? `?code=${encodeURIComponent(app.access_code)}` : ''
  window.open(`/d/${app.slug}/download/${asset.id}${code}`, '_blank', 'noopener')
}

function openQr(app: AppDistribution) {
  qrTitle.value = app.name
  qrUrl.value = buildDistUrl(app.slug)
  qrFilename.value = `app-${app.slug}`
  qrOpen.value = true
}

async function loadStorageStatus() {
  const seq = ++storageSeq
  try {
    const res: any = await http.get('/admin/system/storage/config')
    if (unmounted || seq !== storageSeq) return
    s3Ready.value = !!res.data?.s3_ready
  } catch {
    if (unmounted || seq !== storageSeq) return
    s3Ready.value = false
  }
}

onMounted(() => {
  loadApps()
  cloakStore.loadGroups()
  loadStorageStatus()
})

onUnmounted(() => {
  unmounted = true
  appsSeq++
  storageSeq++
  apkParseSeq++
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<style scoped lang="scss">
.page-subtitle {
  font-size: 13px;
  color: var(--nc-text-secondary);
  margin-top: 3px;
}

.header-actions {
  display: flex;
  gap: 8px;
}

.storage-card {
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius);
  padding: 18px 20px;
  box-shadow: var(--nc-shadow);
  display: flex;
  flex-direction: column;
  justify-content: center;

  .storage-label { font-size: 13px; color: var(--nc-text-secondary); }
  .storage-val { font-size: 26px; font-weight: 700; color: var(--nc-text-strong); margin: 8px 0 4px; }
  .storage-meta { font-size: 12px; color: var(--nc-text-muted); }
}

.filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.app-cell {
  display: flex;
  align-items: center;
  gap: 11px;
  min-width: 0;
}

.app-meta-col {
  min-width: 0;
  flex: 1;
}

.ellipsis {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.url-col {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.url-top {
  display: flex;
  align-items: center;
  gap: 4px;
}

.url-tags {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}

.micro-pill {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 7px;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 500;
  color: var(--nc-text-secondary);
  background: var(--nc-bg-muted);
  border: 1px solid var(--nc-border);

  &.accent {
    color: var(--nc-primary-text);
    background: var(--nc-primary-soft);
    border-color: var(--nc-primary-border);
  }
  &.warn {
    color: var(--nc-warning-text);
    background: var(--nc-warning-soft);
    border-color: var(--nc-warning-border);
  }
  &.danger {
    color: var(--nc-danger-text);
    background: var(--nc-danger-soft);
    border-color: var(--nc-danger-border);
  }
}

.status-dot-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 500;

  i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    display: inline-block;
  }

  &.active {
    color: var(--nc-success-dark);
    i { background: var(--nc-success); }
  }
  &.paused {
    color: var(--nc-warning-dark);
    i { background: var(--nc-warning); }
  }
}

.row-action-group {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: nowrap;
}

.more-icon-btn {
  padding: 0 7px !important;
}

.app-cell-clickable {
  cursor: pointer;

  &:hover .app-name {
    color: var(--nc-primary);
  }
}

.clickable-tag {
  cursor: pointer;
}

.app-thumb,
.app-thumb-fallback {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  flex-shrink: 0;
}

.app-thumb {
  object-fit: cover;
  border: 1px solid var(--nc-border);
}

.app-thumb-fallback {
  background: #18181b;
  color: #fafafa;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
  font-size: 14px;
}

.app-name {
  font-weight: 600;
  color: var(--nc-text-strong);
}

.app-summary {
  font-size: 12px;
  color: var(--nc-text-secondary);
  margin-top: 2px;
}

.url-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.dist-link {
  font-size: 13px;
  font-weight: 600;
  color: var(--nc-primary);
}

.platform-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.assets-panel {
  padding: 12px 18px;
  background: var(--nc-bg-subtle);
}

.assets-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 10px;

  .assets-title {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .bundle-pill {
    font-size: 11px;
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--nc-bg-card);
    border: 1px solid var(--nc-border);
    color: var(--nc-text-secondary);
  }

  .assets-actions {
    display: flex;
    gap: 8px;
  }
}

.source-cell {
  display: flex;
  align-items: center;
  gap: 6px;

  .file-text {
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 220px;
  }
}

.sha-mini {
  font-size: 11px;
  color: var(--nc-text-muted);
  margin-top: 2px;
}

.empty-assets {
  text-align: center;
  padding: 18px;
  color: var(--nc-text-muted);
  font-size: 13px;
}

.file-input {
  width: 100%;
  font-size: 13px;
  color: var(--nc-text);
}

.picked-meta {
  font-size: 12px;
  color: var(--nc-text-secondary);
  margin-top: 6px;
}

.unit {
  margin-left: 8px;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.hint {
  font-size: 12px;
  color: var(--nc-text-muted);
}

.hint-warn {
  width: 100%;
  margin-top: 6px;
  font-size: 12px;
  color: var(--nc-warning);
}

.compact-grid-form {
  :deep(.el-form-item) {
    margin-bottom: 14px;
  }

  :deep(.el-form-item__label) {
    padding-bottom: 5px;
    line-height: 1.35;
  }
}

.form-row-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;

  @media (max-width: 600px) {
    grid-template-columns: 1fr;
    gap: 0;
  }
}

.inline-num-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
}

.switch-cards-row {
  margin-bottom: 14px;
}

.switch-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 13px;
  border-radius: 9px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
}

.sc-info {
  min-width: 0;
}

.sc-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--nc-text-strong);
  line-height: 1.35;
}

.sc-sub {
  margin-top: 2px;
  font-size: 11.5px;
  color: var(--nc-text-muted);
  line-height: 1.35;
}
</style>
