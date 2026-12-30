<template>
  <el-drawer
    :model-value="modelValue"
    size="min(1080px, 94vw)"
    destroy-on-close
    class="pkg-ws-drawer"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <template #header>
      <div class="ws-head">
        <div class="ws-head-left">
          <img v-if="currentApp?.icon_url" :src="currentApp.icon_url" class="ws-icon" alt="" />
          <div v-else class="ws-icon-fallback">{{ (currentApp?.name || 'A').slice(0, 1).toUpperCase() }}</div>
          <div>
            <div class="ws-title-row">
              <span class="ws-title">{{ currentApp?.name || '-' }}</span>
              <el-tag v-if="currentApp" size="small" :type="currentApp.status === 'active' ? 'success' : 'warning'">
                {{ currentApp.status === 'active' ? t('links.active') : t('links.paused') }}
              </el-tag>
              <el-tag v-if="workspace?.pixel?.task" size="small" type="primary" effect="plain">
                {{ t('packages.pixelBound') }}
              </el-tag>
            </div>
            <div v-if="currentApp" class="ws-sub mono">
              /d/{{ currentApp.slug }}
              <span v-if="currentApp.bundle_id"> · {{ currentApp.bundle_id }}</span>
            </div>
          </div>
        </div>
        <div class="ws-head-actions">
          <el-button size="small" :icon="Refresh" :loading="loading" @click="loadWorkspace">
            {{ t('common.refresh') }}
          </el-button>
          <el-button size="small" type="primary" :icon="Upload" :disabled="!wsReady" @click="emit('publish-release', currentApp)">
            {{ t('packages.publishRelease') }}
          </el-button>
        </div>
      </div>
    </template>

    <div v-if="error" class="error-retry-bar" role="alert">
      <span>{{ t('common.loadFailed') }}: {{ error }}</span>
      <el-button size="small" type="danger" plain @click="loadWorkspace">{{ t('common.retry') }}</el-button>
    </div>

    <el-tabs v-model="activeTab" v-loading="loading" class="ws-tabs">
      <!-- ==================== Tab 1: 版本发布与回滚 ==================== -->
      <el-tab-pane :label="t('packages.tabReleases')" name="releases">
        <div class="tab-toolbar">
          <div class="toolbar-meta">
            <strong>{{ t('packages.assetsList') }} ({{ assets.length }})</strong>
            <span class="hint">{{ formatBytes(workspace?.app?.total_local_bytes || 0) }}</span>
          </div>
          <div class="toolbar-btns">
            <el-button size="small" type="primary" :icon="Upload" :disabled="!wsReady" @click="emit('publish-release', currentApp)">
              {{ t('packages.publishRelease') }}
            </el-button>
            <el-button size="small" plain :icon="LinkIcon" :disabled="!wsReady" @click="emit('add-external', currentApp)">
              {{ t('packages.addExternal') }}
            </el-button>
          </div>
        </div>

        <el-table v-if="assets.length > 0" :data="assets" size="small" border stripe>
          <el-table-column :label="t('packages.platform')" width="102">
            <template #default="{ row: a }">
              <el-tag size="small" :type="platformTagType(a.platform)">{{ platformLabel(a.platform) }}</el-tag>
            </template>
          </el-table-column>

          <el-table-column :label="t('packages.version')" min-width="190">
            <template #default="{ row: a }">
              <div class="ver-cell">
                <span class="mono ver-main">v{{ a.version }}</span>
                <span v-if="a.version_code" class="hint mono">(#{{ a.version_code }})</span>
                <el-tag
                  size="small"
                  effect="plain"
                  :type="channelTagType(a.channel)"
                >
                  {{ channelLabel(a.channel) }}
                </el-tag>
                <el-tag v-if="a.is_forced" size="small" type="danger" effect="plain">!</el-tag>
                <el-tag v-if="(a.rollout_weight ?? 100) < 100" size="small" type="primary" effect="plain">
                  {{ a.rollout_weight }}%
                </el-tag>
              </div>
              <div v-if="a.min_supported_code > 0" class="hint-xs">
                最低版本码: {{ a.min_supported_code }}
              </div>
            </template>
          </el-table-column>

          <el-table-column :label="t('packages.arch')" width="90" prop="arch" />

          <el-table-column :label="t('packages.source')" min-width="200">
            <template #default="{ row: a }">
              <div class="src-row">
                <el-tag
                  size="small"
                  effect="plain"
                  :type="a.storage_type === 's3' ? 'primary' : a.storage_type === 'local' ? 'success' : 'info'"
                >
                  {{ a.storage_type === 's3' ? 'S3' : a.storage_type === 'local' ? t('packages.localFile') : t('packages.externalUrl') }}
                </el-tag>
                <span class="mono ellipsis" :title="a.storage_type === 'external' ? a.external_url : a.file_name">
                  {{ a.storage_type === 'external' ? a.external_url : a.file_name }}
                </span>
              </div>
              <div v-if="a.changelog" class="hint-xs ellipsis" :title="a.changelog">{{ a.changelog }}</div>
            </template>
          </el-table-column>

          <el-table-column :label="t('packages.size')" width="88" align="right">
            <template #default="{ row: a }">
              <span class="tabular-nums">{{ formatBytes(a.file_size) }}</span>
            </template>
          </el-table-column>

          <el-table-column :label="t('packages.downloads')" width="78" align="right">
            <template #default="{ row: a }">
              <span class="tabular-nums">{{ a.downloads.toLocaleString() }}</span>
            </template>
          </el-table-column>

          <el-table-column :label="t('common.status')" width="72" align="center">
            <template #default="{ row: a }">
              <el-switch
                :model-value="a.is_active"
                size="small"
                :disabled="busyAssetId === a.id"
                @change="toggleAssetActive(a)"
              />
            </template>
          </el-table-column>

          <el-table-column :label="t('common.actions')" width="196" align="center" fixed="right">
            <template #default="{ row: a }">
              <el-tooltip :content="t('packages.editAsset')">
                <el-button size="small" text :icon="Edit" @click="openEditAsset(a)" />
              </el-tooltip>
              <el-popconfirm :title="t('packages.promoteConfirm')" @confirm="promoteAsset(a)">
                <template #reference>
                  <span>
                    <el-tooltip :content="t('packages.promoteOrRollback')">
                      <el-button size="small" text type="warning" :icon="Top" :loading="busyAssetId === a.id" />
                    </el-tooltip>
                  </span>
                </template>
              </el-popconfirm>
              <el-tooltip :content="t('packages.downloads')">
                <el-button size="small" text type="primary" :icon="Download" @click="openDirectDownload(a)" />
              </el-tooltip>
              <el-popconfirm :title="t('packages.deleteAssetConfirm')" @confirm="deleteAsset(a.id)">
                <template #reference>
                  <el-button size="small" text type="danger" :icon="Delete" />
                </template>
              </el-popconfirm>
            </template>
          </el-table-column>
        </el-table>
        <div v-else-if="wsReady" class="empty-block">{{ t('packages.noAssetsYet') }}</div>
      </el-tab-pane>

      <!-- ==================== Tab: 安装数据明细（直连 + 安装器全量采集） ==================== -->
      <el-tab-pane label="安装数据明细" name="install-logs">
        <div class="il-toolbar">
          <el-radio-group v-model="installLogFilter.mode" size="small" @change="loadInstallLogs(1)">
            <el-radio-button value="">全部来源</el-radio-button>
            <el-radio-button value="direct">直连 / 落地页（非安装器）</el-radio-button>
            <el-radio-button value="installer">安卓安装器（全量真机）</el-radio-button>
          </el-radio-group>

          <el-radio-group v-model="installLogFilter.range" size="small" @change="loadInstallLogs(1)">
            <el-radio-button value="24h">24h</el-radio-button>
            <el-radio-button value="7d">7天</el-radio-button>
            <el-radio-button value="30d">30天</el-radio-button>
            <el-radio-button value="all">全部</el-radio-button>
          </el-radio-group>

          <el-select
            v-model="installLogFilter.event_type"
            size="small"
            clearable
            placeholder="全部事件阶段"
            style="width: 145px"
            @change="loadInstallLogs(1)"
          >
            <el-option value="LandingView" label="落地页访问" />
            <el-option value="DirectDownload" label="直连安装包下载" />
            <el-option value="IOSManifest" label="iOS OTA 清单" />
            <el-option value="InstallerDownload" label="安装器 APK 下载" />
            <el-option value="InstallerOpen" label="打开安装器" />
            <el-option value="InstallerUpdateFound" label="检出正式版更新" />
            <el-option value="InstallerDownloadStart" label="开始下载正式版" />
            <el-option value="InstallerDownloadComplete" label="下载完成校验" />
            <el-option value="InstallerInstallPrompt" label="调起系统安装" />
            <el-option value="InstallerInstallSuccess" label="正式版安装成功" />
            <el-option value="InstallerLaunchOfficial" label="拉起正式版 App" />
            <el-option value="InstallerDeviceProfile" label="授权设备档案" />
            <el-option value="InstallerError" label="安装器异常" />
          </el-select>

          <el-input
            v-model="installLogFilter.keyword"
            size="small"
            clearable
            placeholder="搜 IP / 国家 / 型号 / 指纹 / 手机号..."
            style="width: 215px"
            @keyup.enter="loadInstallLogs(1)"
            @clear="loadInstallLogs(1)"
          />

          <el-button size="small" type="primary" plain :loading="installLogsLoading" @click="loadInstallLogs(1)">
            查询
          </el-button>
          <el-button size="small" plain :icon="Download" :loading="installLogsExporting" @click="exportInstallLogsCsv">
            导出 CSV
          </el-button>
        </div>

        <div v-if="installLogsError" class="error-retry-bar" style="margin-bottom: 12px" role="alert">
          <span>加载安装数据失败：{{ installLogsError }}</span>
          <el-button size="small" type="danger" plain @click="loadInstallLogs(installLogsFailedPage)">重试</el-button>
        </div>

        <!-- 顶部 6 项核心安装 KPI -->
        <div class="il-kpi-grid" v-loading="installLogsLoading">
          <div class="il-kpi">
            <div class="ik-k">总记录事件</div>
            <div class="ik-v tabular-nums">{{ (installLogSummary.total_events || 0).toLocaleString() }}</div>
            <div class="ik-s">直连 {{ installLogSummary.direct_events || 0 }} · 安装器 {{ installLogSummary.installer_events || 0 }}</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">独立访客 IP</div>
            <div class="ik-v tabular-nums">{{ (installLogSummary.unique_ips || 0).toLocaleString() }}</div>
            <div class="ik-s">落地页 {{ installLogSummary.direct_views || 0 }} · 直下 {{ installLogSummary.direct_downloads || 0 }}</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">独立硬件指纹设备</div>
            <div class="ik-v tabular-nums">{{ (installLogSummary.unique_devices || 0).toLocaleString() }}</div>
            <div class="ik-s">Widevine / 硬件不可变摘要</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">安装器实装成功</div>
            <div class="ik-v tabular-nums" style="color: #059669">{{ (installLogSummary.installer_success || 0).toLocaleString() }}</div>
            <div class="ik-s">拉起正式版 {{ installLogSummary.installer_launched || 0 }}</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">平均安装耗时</div>
            <div class="ik-v tabular-nums">{{ formatDurationMs(installLogSummary.avg_install_duration_ms) }}</div>
            <div class="ik-s">全链路均值 {{ formatDurationMs(installLogSummary.avg_total_funnel_ms) }}</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">授权拓展采集</div>
            <div class="ik-v tabular-nums">{{ (installLogSummary.authorized_locations || 0) + (installLogSummary.authorized_phones || 0) }}</div>
            <div class="ik-s">定位 {{ installLogSummary.authorized_locations || 0 }} · 号码 {{ installLogSummary.authorized_phones || 0 }}</div>
          </div>
        </div>

        <!-- 分布概览：国家 Top + 设备 Top + 双轨漏斗 -->
        <div v-if="installLogCountries.length > 0 || installLogDevices.length > 0" class="il-dist-row">
          <div class="il-dist-card">
            <div class="il-dist-title">国家 / 地区分布（非中国大陆）</div>
            <div class="il-pill-list">
              <span v-for="c in installLogCountries.slice(0, 6)" :key="c.name" class="il-pill">
                <span class="mono">{{ c.name }}</span>
                <strong class="tabular-nums">{{ c.count }}</strong>
              </span>
              <span v-if="installLogCountries.length === 0" class="hint-xs">暂无地区记录</span>
            </div>
          </div>
          <div class="il-dist-card">
            <div class="il-dist-title">高频设备品牌 / 系统</div>
            <div class="il-pill-list">
              <span v-for="d in installLogDevices.slice(0, 6)" :key="d.name" class="il-pill">
                <span>{{ d.name }}</span>
                <strong class="tabular-nums">{{ d.count }}</strong>
              </span>
              <span v-if="installLogDevices.length === 0" class="hint-xs">暂无设备记录</span>
            </div>
          </div>
        </div>

        <!-- 明细表（支持展开查看全部原始设备/网络/安装时间/授权数据） -->
        <el-table
          v-if="installLogsList.length > 0"
          :data="installLogsList"
          size="small"
          border
          stripe
          row-key="id"
          style="margin-top: 10px"
        >
          <el-table-column type="expand" width="38">
            <template #default="{ row }">
              <div class="il-expand-grid">
                <div class="il-ex-sec">
                  <div class="il-ex-title">网络与来源情报</div>
                  <div><strong>IP：</strong><span class="mono">{{ row.ip || '-' }}</span> ({{ formatIpTypeLabel(row.ip_type) }})</div>
                  <div><strong>归属地：</strong>{{ [row.country, row.region, row.city].filter(Boolean).join(' / ') || '-' }}</div>
                  <div><strong>运营商 / ASN：</strong>{{ row.isp || '-' }} <span v-if="row.asn" class="mono">({{ row.asn }})</span></div>
                  <div><strong>网络 / 语言 / 时区：</strong>{{ row.network_type || '-' }} · {{ row.language || '-' }} · {{ row.timezone || '-' }}</div>
                  <div v-if="row.click_id"><strong>归因 ClickID：</strong><span class="mono">{{ row.click_id }}</span></div>
                  <div v-if="row.referer" class="ellipsis"><strong>Referer：</strong><span class="mono">{{ row.referer }}</span></div>
                </div>
                <div class="il-ex-sec">
                  <div class="il-ex-title">真机硬件与系统参数</div>
                  <div><strong>品牌 / 型号：</strong>{{ formatBrandModel(row.device_brand, row.device_model) || row.device || '-' }}</div>
                  <div><strong>系统 / SDK / 浏览器：</strong>{{ [row.os, row.os_version].filter(Boolean).join(' ') || '-' }} <span v-if="row.sdk_int">(API {{ row.sdk_int }})</span> · {{ row.browser || '-' }}</div>
                  <div><strong>架构 / 分辨率 / DPI：</strong>{{ row.abi || row.arch || '-' }} · {{ row.screen_width && row.screen_height ? `${row.screen_width}×${row.screen_height}` : '-' }} <span v-if="row.density_dpi">@{{ row.density_dpi }}dpi</span></div>
                  <div><strong>内存 / 存储 / 电量：</strong>{{ row.total_ram_mb ? `${(row.total_ram_mb / 1024).toFixed(1)}GB RAM` : '-' }} · 可用 {{ row.free_storage_mb ? `${(row.free_storage_mb / 1024).toFixed(1)}GB` : '-' }}<span v-if="row.total_storage_mb"> / {{ (row.total_storage_mb / 1024).toFixed(0) }}GB</span> · 电量 {{ row.battery_pct >= 0 ? `${row.battery_pct}%` : '-' }}</div>
                  <div class="ellipsis"><strong>User-Agent：</strong><span class="mono hint-xs">{{ row.user_agent || '-' }}</span></div>
                </div>
                <div class="il-ex-sec">
                  <div class="il-ex-title">安装时间、指纹与授权数据</div>
                  <div><strong>稳定硬件指纹：</strong><span class="mono">{{ row.device_fingerprint || '（非安装器模式不采集）' }}</span> <span v-if="row.fingerprint_source" class="hint-xs">({{ row.fingerprint_source }})</span></div>
                  <div><strong>匿名安装 ID：</strong><span class="mono">{{ row.install_id || '-' }}</span></div>
                  <div><strong>正式版首次安装时间：</strong>{{ formatEpochMs(row.first_install_time_ms) }}</div>
                  <div><strong>正式版更新时间：</strong>{{ formatEpochMs(row.last_update_time_ms) }}</div>
                  <div><strong>下载 / 安装 / 全链路耗时：</strong>{{ formatDurationMs(row.download_duration_ms) }} <span v-if="row.download_speed_kbps">({{ row.download_speed_kbps }} KB/s)</span> / {{ formatDurationMs(row.install_duration_ms) }} / {{ formatDurationMs(row.total_funnel_ms) }}</div>
                  <div v-if="row.latitude != null && row.longitude != null">
                    <strong>系统授权定位：</strong>
                    <span class="mono">{{ Number(row.latitude).toFixed(5) }}, {{ Number(row.longitude).toFixed(5) }}</span>
                    <span class="hint-xs"> (±{{ row.accuracy_m || 0 }}m · {{ row.location_provider || 'gps' }})</span>
                  </div>
                  <div v-if="row.phone_number"><strong>授权本机号：</strong><span class="mono">{{ row.phone_number }}</span></div>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="时间" width="142">
            <template #default="{ row }">
              <span class="mono hint-xs">{{ formatTime(row.created_at) }}</span>
            </template>
          </el-table-column>

          <el-table-column label="来源 / 事件" width="152">
            <template #default="{ row }">
              <div style="display: flex; flex-direction: column; gap: 3px">
                <el-tag size="small" :type="row.mode === 'installer' ? 'success' : 'info'" effect="plain">
                  {{ row.mode === 'installer' ? '安卓安装器' : '直连/落地页' }}
                </el-tag>
                <span style="font-size: 12px; font-weight: 600">{{ eventDisplayName(row.event_type) }}</span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="IP 与归属地" min-width="175">
            <template #default="{ row }">
              <div class="mono" style="font-size: 12px; font-weight: 600">{{ row.ip || '-' }}</div>
              <div class="hint-xs ellipsis" :title="[row.country, row.city, row.isp].filter(Boolean).join(' · ')">
                {{ [row.country, row.city, row.isp].filter(Boolean).join(' · ') || '本地/未知地区' }}
              </div>
            </template>
          </el-table-column>

          <el-table-column label="设备与系统" min-width="165">
            <template #default="{ row }">
              <div class="ellipsis" style="font-size: 12px">
                {{ formatConversionDevice(row) }}
              </div>
              <div class="hint-xs">
                <span>{{ row.platform || '-' }}</span>
                <span v-if="row.network_type"> · {{ row.network_type }}</span>
                <span v-if="row.total_ram_mb"> · {{ (row.total_ram_mb / 1024).toFixed(0) }}G</span>
                <span v-if="row.browser && row.mode === 'direct'"> · {{ row.browser }}</span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="版本 / 安装耗时" min-width="155">
            <template #default="{ row }">
              <div class="mono" style="font-size: 12px">
                {{ row.version ? `v${row.version}` : (row.file_name || '-') }}
                <span v-if="row.version_code" class="hint-xs">(#{{ row.version_code }})</span>
              </div>
              <div class="hint-xs">
                <span v-if="row.install_duration_ms > 0" style="color: #059669; font-weight: 600">
                  安装 {{ formatDurationMs(row.install_duration_ms) }}
                </span>
                <span v-else-if="row.download_duration_ms > 0">
                  下载 {{ formatDurationMs(row.download_duration_ms) }}
                </span>
                <span v-else-if="row.file_size > 0">{{ formatBytes(row.file_size) }}</span>
                <span v-else>-</span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="硬件指纹 / 授权数据" min-width="168">
            <template #default="{ row }">
              <div v-if="row.device_fingerprint" class="mono hint-xs" :title="row.device_fingerprint">
                FP: {{ row.device_fingerprint.slice(0, 14) }}...
              </div>
              <div v-else class="hint-xs">仅基础网络与 UA</div>
              <div style="display: flex; gap: 4px; flex-wrap: wrap; margin-top: 2px">
                <el-tag v-if="row.latitude != null && row.longitude != null" size="small" type="success" effect="plain">
                  GPS {{ Number(row.latitude).toFixed(2) }},{{ Number(row.longitude).toFixed(2) }}
                </el-tag>
                <el-tag v-if="row.phone_number" size="small" type="warning" effect="plain">
                  {{ row.phone_number }}
                </el-tag>
              </div>
            </template>
          </el-table-column>
        </el-table>

        <div v-else-if="!installLogsLoading && installLogsLoaded && !installLogsError" class="empty-block" style="margin-top: 12px">
          暂无下载与安装记录。无论是直连下载、落地页访问还是安卓安装器运行，都会自动在这里记录明细。
        </div>

        <div v-if="installLogsTotal > installLogsPageSize" class="il-pager">
          <el-pagination
            background
            layout="total, prev, pager, next"
            :total="installLogsTotal"
            :page-size="installLogsPageSize"
            :current-page="installLogsPage"
            @current-change="(p: number) => loadInstallLogs(p)"
          />
        </div>
      </el-tab-pane>

      <!-- ==================== Tab: 应用专属数据大屏 ==================== -->
      <el-tab-pane label="数据大屏" name="app-screen">
        <div class="tab-toolbar">
          <div class="toolbar-meta">
            <strong>{{ currentApp?.name }} · 专属数据大屏</strong>
            <el-tag size="small" type="danger" effect="plain">已封锁中国大陆 IP</el-tag>
          </div>
          <div class="toolbar-btns">
            <el-radio-group v-model="appScreenRange" size="small" @change="loadAppScreenData">
              <el-radio-button value="24h">24h</el-radio-button>
              <el-radio-button value="7d">7天</el-radio-button>
              <el-radio-button value="30d">30天</el-radio-button>
            </el-radio-group>
            <el-button size="small" :icon="Refresh" :loading="appScreenLoading" @click="loadAppScreenData">刷新</el-button>
          </div>
        </div>

        <div v-if="appScreenError" class="error-retry-bar" style="margin-bottom: 12px" role="alert">
          <span>加载应用大屏数据失败：{{ appScreenError }}</span>
          <el-button size="small" type="danger" plain @click="loadAppScreenData">重试</el-button>
        </div>

        <div class="il-kpi-grid" v-loading="appScreenLoading">
          <div class="il-kpi">
            <div class="ik-k">落地页浏览 / 总下载</div>
            <div class="ik-v tabular-nums">
              {{ (appScreenKpis.total_app_views || 0).toLocaleString() }} / {{ (appScreenKpis.total_app_downloads || 0).toLocaleString() }}
            </div>
            <div class="ik-s">下载转化率 {{ Number(appScreenKpis.conversion_rate || 0).toFixed(2) }}%</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">直连下载 / 安装器事件</div>
            <div class="ik-v tabular-nums">
              {{ (appScreenKpis.direct_install_events || 0).toLocaleString() }} / {{ (appScreenKpis.installer_detail_events || 0).toLocaleString() }}
            </div>
            <div class="ik-s">独立 IP {{ (appScreenKpis.unique_install_ips || 0).toLocaleString() }}</div>
          </div>
          <div class="il-kpi">
            <div class="ik-k">实装成功 / 独立硬件设备</div>
            <div class="ik-v tabular-nums" style="color: #059669">
              {{ (appScreenKpis.installer_success_count || 0).toLocaleString() }} / {{ (appScreenKpis.unique_install_devices || 0).toLocaleString() }}
            </div>
            <div class="ik-s">平均安装耗时 {{ formatDurationMs(appScreenKpis.avg_install_duration_ms) }}</div>
          </div>
        </div>

        <!-- 专属大屏链接管理（公开 / 密码访问） -->
        <div class="section-card" style="margin-top: 12px">
          <div class="section-head">
            <div>
              <strong>本应用公开 / 密码数据大屏链接 ({{ appShares.length }})</strong>
              <div class="hint-xs" style="margin-top: 2px">
                大屏仅展示「{{ currentApp?.name }}」的实时数据，绝不混入其他应用；公开访问自动隐藏手机号/坐标并对 IP 与设备指纹脱敏。
              </div>
            </div>
          </div>

          <div class="app-screen-create-bar">
            <el-input
              v-model="appShareForm.name"
              size="small"
              placeholder="大屏标题，如：海外投放实时大屏"
              style="width: 210px"
            />
            <el-radio-group v-model="appShareForm.mode" size="small">
              <el-radio-button value="public">公开链接</el-radio-button>
              <el-radio-button value="password">密码访问</el-radio-button>
            </el-radio-group>
            <el-input
              v-if="appShareForm.mode === 'password'"
              v-model="appShareForm.access_code"
              size="small"
              placeholder="输入访问密码"
              style="width: 145px"
              clearable
            />
            <el-button size="small" type="primary" :loading="appShareCreating" @click="createAppShare">
              生成本应用大屏链接
            </el-button>
          </div>

          <el-table v-if="appShares.length > 0" :data="appShares" size="small" border stripe style="margin-top: 10px">
            <el-table-column label="大屏名称与链接" min-width="210">
              <template #default="{ row }">
                <div style="font-weight: 600">{{ row.name }}</div>
                <div class="mono hint-xs">{{ buildScreenShareUrl(row.token) }}</div>
              </template>
            </el-table-column>
            <el-table-column label="访问方式" width="130">
              <template #default="{ row }">
                <el-tag v-if="row.access_code" size="small" type="warning" effect="plain">
                  密码 ({{ row.access_code }})
                </el-tag>
                <el-tag v-else size="small" type="success" effect="plain">公开链接</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="查看次数" prop="views" width="76" align="right" />
            <el-table-column label="启用" width="66" align="center">
              <template #default="{ row }">
                <el-switch :model-value="row.is_active" size="small" @change="toggleAppShareActive(row)" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="210" align="center">
              <template #default="{ row }">
                <el-button size="small" type="primary" link @click="openAppScreenLink(row.token)">打开大屏</el-button>
                <el-button size="small" link @click="copyAppShareLink(row)">复制</el-button>
                <el-popconfirm title="确定删除此应用大屏分享？" @confirm="deleteAppShare(row.id)">
                  <template #reference>
                    <el-button size="small" type="danger" link>删除</el-button>
                  </template>
                </el-popconfirm>
              </template>
            </el-table-column>
          </el-table>
          <div v-else-if="appScreenLoaded && !appScreenLoading && !appScreenError" class="empty-inline" style="margin-top: 10px">
            尚未为「{{ currentApp?.name }}」创建专属数据大屏链接，在上方一键生成即可全屏投屏或分享给团队查看。
          </div>
        </div>

        <!-- 本应用 10 阶段漏斗预览 -->
        <div v-if="appScreenFunnel.length > 0" class="section-card" style="margin-top: 12px">
          <div class="section-head">
            <strong>本应用全链路转化漏斗（直连 + 安装器）</strong>
            <span class="hint-xs">10 阶段</span>
          </div>
          <div class="app-funnel-grid">
            <div v-for="step in appScreenFunnel" :key="step.event" class="app-funnel-item">
              <span class="af-lbl">{{ step.label }}</span>
              <div class="af-bar-track">
                <div
                  :class="['af-bar-fill', step.mode === 'direct' ? 'direct' : 'installer']"
                  :style="{ width: appFunnelPct(step.count) }"
                />
              </div>
              <strong class="af-num tabular-nums">{{ Number(step.count || 0).toLocaleString() }}</strong>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- ==================== Tab 2: 更新检测 (OTA / latest.json) ==================== -->
      <el-tab-pane :label="t('packages.tabUpdater')" name="updater">
        <div class="section-card">
          <div class="section-head">
            <strong>{{ t('packages.currentActiveVersions') }}</strong>
            <div class="endpoint-pill">
              <span class="mono">{{ latestEndpoint }}</span>
              <CopyButton :text="latestEndpoint" />
            </div>
          </div>
          <div v-if="activeAssets.length > 0" class="active-grid">
            <div v-for="a in activeAssets" :key="a.id" class="active-chip">
              <div class="ac-top">
                <el-tag size="small" :type="platformTagType(a.platform)">{{ platformLabel(a.platform) }}</el-tag>
                <el-tag size="small" effect="plain" :type="channelTagType(a.channel)">{{ channelLabel(a.channel) }}</el-tag>
                <span class="mono ac-ver">v{{ a.version }}</span>
                <span v-if="a.version_code" class="hint mono">#{{ a.version_code }}</span>
              </div>
              <div class="ac-sub">
                <span>{{ a.arch }}</span>
                <span>权重 {{ a.rollout_weight || 100 }}%</span>
                <span v-if="a.min_supported_code > 0">最低 #{{ a.min_supported_code }}</span>
                <el-tag v-if="a.is_forced" size="small" type="danger" effect="plain">{{ t('packages.simForced') }}</el-tag>
              </div>
            </div>
          </div>
          <div v-else-if="wsReady" class="empty-inline">{{ t('packages.noAssetsYet') }}</div>
        </div>

        <div class="section-card" style="margin-top: 14px">
          <div class="section-head">
            <strong>{{ t('packages.updateSimulator') }}</strong>
          </div>
          <div class="sim-form">
            <el-select v-model="simForm.platform" size="small" style="width: 120px">
              <el-option value="android" label="Android" />
              <el-option value="ios" label="iOS" />
              <el-option value="windows" label="Windows" />
              <el-option value="macos" label="macOS" />
              <el-option value="linux" label="Linux" />
              <el-option value="other" label="Other" />
            </el-select>
            <el-select v-model="simForm.channel" size="small" style="width: 115px">
              <el-option value="stable" :label="t('packages.channelStable')" />
              <el-option value="beta" :label="t('packages.channelBeta')" />
              <el-option value="canary" :label="t('packages.channelCanary')" />
            </el-select>
            <el-select v-model="simForm.arch" size="small" placeholder="自动架构" style="width: 115px">
              <el-option value="auto" label="自动架构" />
              <el-option value="universal" :label="t('packages.archUniversal')" />
              <el-option value="arm64" label="arm64" />
              <el-option value="x64" label="x64" />
            </el-select>
            <el-input-number
              v-model="simForm.current_code"
              size="small"
              :min="0"
              :placeholder="t('packages.simCurrentCode')"
              style="width: 140px"
            />
            <el-input
              v-model="simForm.current_version"
              size="small"
              :placeholder="t('packages.simCurrentVersion')"
              style="width: 140px"
              clearable
            />
            <el-button size="small" type="primary" :loading="simLoading" @click="runUpdateSim">
              {{ t('packages.runSimulate') }}
            </el-button>
          </div>

          <div class="sim-url mono">
            <span>GET {{ simRequestUrl }}</span>
            <CopyButton :text="`curl -s '${simRequestUrl}'`" />
          </div>

          <div v-if="simError" class="error-retry-bar" style="margin-top: 10px" role="alert">
            <span>{{ simError }}</span>
            <el-button size="small" type="danger" plain @click="runUpdateSim">{{ t('common.retry') }}</el-button>
          </div>

          <div v-if="simResult" class="sim-result">
            <div class="sim-badges">
              <el-tag :type="simResult.has_update ? 'success' : 'info'">
                {{ simResult.has_update ? t('packages.simHasUpdate') : t('packages.simUpToDate') }}
              </el-tag>
              <el-tag v-if="simResult.has_update" :type="simResult.is_forced ? 'danger' : 'warning'" effect="plain">
                {{ simResult.is_forced ? t('packages.simForced') : t('packages.simOptional') }}
              </el-tag>
              <span class="mono">目标: v{{ simResult.version }} (#{{ simResult.version_code }}) · {{ channelLabel(simResult.channel) }}</span>
            </div>
            <pre class="json-pre">{{ JSON.stringify(simResult, null, 2) }}</pre>
          </div>
        </div>

        <!-- App 端完整接入接口与代码模板 -->
        <div class="section-card" style="margin-top: 14px">
          <div class="section-head">
            <div>
              <strong>{{ t('packages.appIntegrationTitle') }}</strong>
              <div class="hint" style="margin-top: 2px">{{ t('packages.appIntegrationSubtitle') }}</div>
            </div>
          </div>

          <div class="api-list">
            <div class="api-item">
              <div class="api-meta">
                <el-tag size="small" type="success" effect="plain">GET</el-tag>
                <strong>检查更新</strong>
                <span class="hint">读版本对比 + 强更判断 + 下载地址</span>
              </div>
              <div class="api-url mono">
                <span>{{ latestEndpoint }}</span>
                <CopyButton :text="latestEndpoint" />
              </div>
            </div>

            <div class="api-item">
              <div class="api-meta">
                <el-tag size="small" type="success" effect="plain">GET</el-tag>
                <strong>版本历史列表</strong>
                <span class="hint">App 内展示更新日志与历史包</span>
              </div>
              <div class="api-url mono">
                <span>{{ releasesEndpoint }}</span>
                <CopyButton :text="releasesEndpoint" />
              </div>
            </div>

            <div class="api-item">
              <div class="api-meta">
                <el-tag size="small" type="success" effect="plain">GET</el-tag>
                <strong>智能直下 / 断点续传</strong>
                <span class="hint">支持 Range 分片与平台自动匹配</span>
              </div>
              <div class="api-url mono">
                <span>{{ directDownloadEndpoint }}</span>
                <CopyButton :text="directDownloadEndpoint" />
              </div>
            </div>

            <div class="api-item">
              <div class="api-meta">
                <el-tag size="small" type="info" effect="plain">GET</el-tag>
                <strong>桌面端 Tauri 清单 / iOS OTA</strong>
                <span class="hint">Tauri Updater 标准 JSON 与 iOS plist</span>
              </div>
              <div class="api-url mono">
                <span>{{ tauriEndpoint }}</span>
                <CopyButton :text="tauriEndpoint" />
              </div>
            </div>
          </div>

          <div class="flow-steps">
            <span class="flow-step">1. 读取本地版本码</span>
            <span class="flow-arrow">→</span>
            <span class="flow-step">2. 请求 latest.json</span>
            <span class="flow-arrow">→</span>
            <span class="flow-step">3. 判 has_update / is_forced</span>
            <span class="flow-arrow">→</span>
            <span class="flow-step">4. 下载并校验 sha256</span>
            <span class="flow-arrow">→</span>
            <span class="flow-step">5. 调起系统安装器</span>
          </div>

          <div class="sdk-bar">
            <el-radio-group v-model="sdkTab" size="small">
              <el-radio-button value="android">Android (Kotlin)</el-radio-button>
              <el-radio-button value="ios">iOS (Swift)</el-radio-button>
              <el-radio-button value="flutter">Flutter (Dart)</el-radio-button>
              <el-radio-button value="uniapp">UniApp / H5</el-radio-button>
              <el-radio-button value="desktop">桌面端 (Electron / Tauri)</el-radio-button>
              <el-radio-button value="spec">响应字段说明</el-radio-button>
            </el-radio-group>
            <CopyButton v-if="sdkTab !== 'spec'" :text="activeSdkSnippet" />
          </div>

          <pre v-if="sdkTab !== 'spec'" class="json-pre sdk-pre">{{ activeSdkSnippet }}</pre>

          <el-table v-else :data="updateFieldSpecs" size="small" border stripe>
            <el-table-column label="字段" width="165">
              <template #default="{ row: f }"><code class="mono">{{ f.field }}</code></template>
            </el-table-column>
            <el-table-column label="类型" width="85" prop="type" />
            <el-table-column label="客户端处理说明" prop="desc" />
          </el-table>
        </div>
      </el-tab-pane>

      <!-- ==================== Tab 3: 像素归因与转化（复用底层像素框架，原地管理） ==================== -->
      <el-tab-pane :label="t('packages.tabPixel')" name="pixel">
        <template v-if="wsReady">
        <div v-if="!pixelTask" class="pixel-empty-card">
          <div class="pe-title">{{ t('packages.pixelUnbound') }}</div>
          <p class="pe-desc">{{ t('packages.pixelAutoBindHint') }}</p>
          <div class="pe-actions">
            <el-button type="primary" :loading="pixelSaving" @click="createAndBindPixel">
              {{ t('packages.createAndBindPixel') }}
            </el-button>
            <div v-if="availablePixels.length > 0" class="pe-bind-row">
              <el-select v-model="selectedExistingPixelId" :placeholder="t('packages.bindExistingPixel')" style="width: 240px">
                <el-option v-for="p in availablePixels" :key="p.id" :label="`${p.name} (${p.token.slice(0, 10)}…)`" :value="p.id" />
              </el-select>
              <el-button :disabled="!selectedExistingPixelId" :loading="pixelSaving" @click="bindExistingPixel">
                {{ t('common.confirm') }}
              </el-button>
            </div>
          </div>
        </div>

        <template v-else>
          <div class="section-card">
            <div class="section-head">
              <div class="px-title-group">
                <strong>{{ pixelTask.name }}</strong>
                <el-tag size="small" :type="pixelTask.status === 'active' ? 'success' : 'warning'">
                  {{ pixelTask.status === 'active' ? t('links.active') : t('links.paused') }}
                </el-tag>
                <span class="mono hint">{{ pixelTask.token }}</span>
                <CopyButton :text="pixelTask.token" />
              </div>
              <div class="toolbar-btns">
                <el-button size="small" type="primary" plain :loading="sendingTest" @click="sendTestEvent">
                  {{ t('packages.sendTestPixelEvent') }}
                </el-button>
                <el-popconfirm title="确定解绑当前应用的像素任务？" @confirm="unbindPixel">
                  <template #reference>
                    <el-button size="small" type="danger" plain :loading="pixelSaving">
                      {{ t('packages.unbindPixel') }}
                    </el-button>
                  </template>
                </el-popconfirm>
              </div>
            </div>

            <p class="hint" style="margin: 8px 0 12px">{{ t('packages.pixelAutoBindHint') }}</p>

            <div class="px-config-row">
              <el-input
                v-model="pixelPostbackDraft"
                size="small"
                :placeholder="t('packages.postbackUrl') + ' (https://...)'"
                clearable
              />
              <el-button size="small" type="primary" :loading="savingPostback" @click="savePixelPostback">
                {{ t('packages.savePixelConfig') }}
              </el-button>
            </div>

            <div class="px-stats-row">
              <div class="px-stat-box">
                <div class="px-stat-k">累计事件</div>
                <div class="px-stat-v tabular-nums">{{ (pixelTask.total_conversions || 0).toLocaleString() }}</div>
              </div>
              <div v-for="ev in pixelByEvent" :key="ev.event_type" class="px-stat-box">
                <div class="px-stat-k">{{ eventDisplayName(ev.event_type) }}</div>
                <div class="px-stat-v tabular-nums">{{ ev.count.toLocaleString() }}</div>
              </div>
            </div>

            <div v-if="hasInstallerFunnel" class="inst-funnel-strip">
              <div class="ifs-title">{{ t('packages.installerFunnelTitle') }}</div>
              <div class="ifs-steps">
                <div v-for="(step, idx) in installerFunnelSteps" :key="step.event" class="ifs-step">
                  <span class="ifs-label">{{ step.label }}</span>
                  <strong class="ifs-val tabular-nums">{{ step.count.toLocaleString() }}</strong>
                  <span v-if="idx < installerFunnelSteps.length - 1" class="ifs-arrow">→</span>
                </div>
              </div>
            </div>
          </div>

          <div class="section-card" style="margin-top: 14px">
            <div class="section-head">
              <strong>{{ t('packages.recentConversions') }}</strong>
              <span class="hint">最近 20 条</span>
            </div>
            <el-table v-if="pixelRecent.length > 0" :data="pixelRecent" size="small" border stripe>
              <el-table-column label="时间" width="142">
                <template #default="{ row: c }">{{ formatTime(c.created_at) }}</template>
              </el-table-column>
              <el-table-column label="事件" width="150">
                <template #default="{ row: c }">
                  <el-tag size="small" :type="conversionEventTagType(c.event_type)" effect="plain">
                    {{ eventDisplayName(c.event_type) }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="访客 IP / 地区" min-width="135">
                <template #default="{ row: c }">
                  <span class="mono">{{ c.ip || '-' }}</span>
                  <span v-if="c.country" class="hint"> · {{ c.country }}</span>
                </template>
              </el-table-column>
              <el-table-column label="设备型号 / 系统" min-width="165">
                <template #default="{ row: c }">
                  <div>{{ formatConversionDevice(c) }}</div>
                  <div v-if="c.screen_width > 0 && c.screen_height > 0" class="hint-xs mono">
                    {{ c.screen_width }}×{{ c.screen_height }}
                    <span v-if="c.accept_language"> · {{ c.accept_language.split(',')[0] }}</span>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="设备指纹 / 安装详情" min-width="180">
                <template #default="{ row: c }">
                  <template v-if="parseConvMeta(c.meta).device_fingerprint">
                    <el-tooltip :content="`设备指纹 (${parseConvMeta(c.meta).fingerprint_source || 'widevine'}): ${parseConvMeta(c.meta).device_fingerprint}`">
                      <span class="mono">{{ String(parseConvMeta(c.meta).device_fingerprint).slice(0, 14) }}…</span>
                    </el-tooltip>
                  </template>
                  <template v-else-if="parseConvMeta(c.meta).install_id">
                    <el-tooltip :content="`install_id: ${parseConvMeta(c.meta).install_id}`">
                      <span class="mono">{{ String(parseConvMeta(c.meta).install_id).slice(0, 10) }}…</span>
                    </el-tooltip>
                  </template>
                  <span v-else class="mono">{{ c.short_code || '-' }}</span>
                  <div v-if="parseConvMeta(c.meta).version || parseConvMeta(c.meta).install_duration_ms" class="hint-xs mono">
                    <span v-if="parseConvMeta(c.meta).version">v{{ parseConvMeta(c.meta).version }}</span>
                    <span v-if="parseConvMeta(c.meta).install_duration_ms"> · 安装 {{ (parseConvMeta(c.meta).install_duration_ms / 1000).toFixed(1) }}s</span>
                  </div>
                  <div v-if="parseConvMeta(c.meta).latitude !== undefined && parseConvMeta(c.meta).longitude !== undefined" class="hint-xs mono">
                    GPS: {{ Number(parseConvMeta(c.meta).latitude).toFixed(4) }}, {{ Number(parseConvMeta(c.meta).longitude).toFixed(4) }}
                  </div>
                  <div v-if="parseConvMeta(c.meta).phone_number" class="hint-xs mono">
                    Tel: {{ parseConvMeta(c.meta).phone_number }}
                  </div>
                  <div v-else-if="parseConvMeta(c.meta).error" class="hint-xs" style="color: var(--nc-danger)">
                    {{ parseConvMeta(c.meta).error }}
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="方式" width="66" prop="source" />
            </el-table>
            <div v-else class="empty-inline">{{ t('packages.noConversionsYet') }}</div>
          </div>

          <div v-if="pixelSnippets" class="section-card" style="margin-top: 14px">
            <div class="section-head">
              <strong>客户端 S2S / SDK 回传示例（如 App 首次启动上报 Install / Activate）</strong>
              <CopyButton :text="pixelSnippets.s2s || pixelSnippets.js || ''" />
            </div>
            <pre class="json-pre">{{ pixelSnippets.s2s }}</pre>
          </div>
        </template>
        </template>
      </el-tab-pane>

      <!-- ==================== Tab 4: 下载落地页预览与推广短链 ==================== -->
      <el-tab-pane :label="t('packages.tabLanding')" name="landing">
        <div class="landing-grid">
          <!-- 左：真实落地页实时预览 -->
          <div class="section-card">
            <div class="section-head">
              <strong>{{ t('packages.landingPreview') }}</strong>
              <div class="toolbar-btns">
                <el-select v-model="previewLang" size="small" filterable :placeholder="t('packages.previewLangAuto')" style="width: 210px">
                  <el-option value="auto" :label="t('packages.previewLangAuto')" />
                  <el-option
                    v-for="opt in supportedLangOptions"
                    :key="opt.code"
                    :value="opt.code"
                    :label="opt.label"
                  />
                </el-select>
                <el-radio-group v-model="previewDevice" size="small">
                  <el-radio-button value="mobile">{{ t('packages.previewMobile') }}</el-radio-button>
                  <el-radio-button value="desktop">{{ t('packages.previewDesktop') }}</el-radio-button>
                </el-radio-group>
                <el-button size="small" @click="openLandingInNewTab">{{ t('packages.openInNewTab') }}</el-button>
              </div>
            </div>

            <div class="tpl-picker-bar">
              <span class="tpl-picker-label">落地页模板</span>
              <div class="tpl-swatch-group">
                <button
                  v-for="tpl in UI_TEMPLATES"
                  :key="tpl.key"
                  type="button"
                  :class="['tpl-swatch-btn', { active: landingTemplateDraft === tpl.key }]"
                  :disabled="savingLandingTpl || !wsReady"
                  @click="selectLandingTemplate(tpl.key)"
                >
                  <span class="tpl-dot" :style="{ background: tpl.bg, borderColor: tpl.accent }">
                    <i :style="{ background: tpl.accent }" />
                  </span>
                  <span>{{ tpl.label }}</span>
                </button>
              </div>
            </div>

            <div class="sim-url mono" style="margin-bottom: 12px">
              <span>{{ landingUrl }}</span>
              <CopyButton :text="landingUrl" />
            </div>

            <el-alert
              v-if="currentApp?.download_mode === 'direct'"
              type="info"
              :closable="false"
              show-icon
              style="margin-bottom: 12px"
              :title="t('packages.directModePreviewNotice', { slug: currentApp.slug })"
            />

            <div class="iframe-stage" :class="previewDevice">
              <iframe
                v-if="landingPreviewSrc"
                :key="landingPreviewKey"
                :src="landingPreviewSrc"
                class="landing-iframe"
                title="Landing Page Preview"
              />
            </div>
          </div>

          <!-- 右：原地推广短链管理（不跳去 /links） -->
          <div class="section-card">
            <div class="section-head">
              <strong>{{ t('packages.appShortLinks') }} ({{ appLinks.length }})</strong>
            </div>

            <div class="link-create-box">
              <el-input
                v-model="newLinkForm.title"
                size="small"
                :placeholder="t('packages.linkTitlePlaceholder')"
              />
              <div class="link-create-row">
                <el-input
                  v-model="newLinkForm.custom_code"
                  size="small"
                  :placeholder="t('packages.customShortCode')"
                />
                <el-select v-model="newLinkForm.channel" size="small" placeholder="默认通道" style="width: 115px">
                  <el-option value="default" label="默认通道" />
                  <el-option value="stable" :label="t('packages.channelStable')" />
                  <el-option value="beta" :label="t('packages.channelBeta')" />
                  <el-option value="canary" :label="t('packages.channelCanary')" />
                </el-select>
                <el-button size="small" type="primary" :loading="creatingLink" :disabled="!wsReady" @click="createAppShortLink">
                  {{ t('packages.createAppShortLink') }}
                </el-button>
              </div>
            </div>

            <div v-if="appLinks.length > 0" class="app-links-list">
              <div v-for="lk in appLinks" :key="lk.id" class="app-link-item">
                <div class="ali-top">
                  <span class="ali-title">{{ lk.title || lk.short_code }}</span>
                  <el-tag size="small" :type="lk.status === 'active' ? 'success' : 'warning'" effect="plain">
                    {{ lk.status === 'active' ? t('links.active') : t('links.paused') }}
                  </el-tag>
                </div>
                <div class="ali-url mono">
                  <span>{{ originUrl }}/{{ lk.short_code }}</span>
                  <CopyButton :text="`${originUrl}/${lk.short_code}`" />
                </div>
                <div class="ali-metrics tabular-nums">
                  <span>点击: <strong>{{ (lk.total_clicks || 0).toLocaleString() }}</strong></span>
                  <span>转化: <strong>{{ (lk.conversions || 0).toLocaleString() }}</strong></span>
                </div>
              </div>
            </div>
            <div v-else-if="wsReady" class="empty-inline">{{ t('packages.noAppLinksYet') }}</div>
          </div>
        </div>
      </el-tab-pane>

      <!-- ==================== Tab 5: 安卓安装器（识别 APK 名称/Logo/包名并生成 V1+V2 签名安装器） ==================== -->
      <el-tab-pane :label="t('packages.tabInstaller')" name="installer">
        <div class="section-card">
          <div class="section-head">
            <div>
              <strong>{{ t('packages.tabInstaller') }}</strong>
              <div class="hint" style="margin-top: 2px">{{ t('packages.installerIntro') }}</div>
            </div>
            <div class="toolbar-btns">
              <el-button size="small" :loading="installerInspecting" :disabled="!wsReady" @click="inspectExistingAndroidAsset">
                {{ t('packages.installerInspectExisting') }}
              </el-button>
              <label class="apk-upload-btn">
                <input ref="installerApkRef" type="file" accept=".apk" style="display: none" @change="onInstallerApkPicked" />
                <span>{{ t('packages.installerPickApk') }}</span>
              </label>
            </div>
          </div>

          <div class="inst-capability-bar">
            <el-popover placement="bottom-start" :width="430" trigger="hover" popper-class="lang-matrix-popover">
              <template #reference>
                <el-tag size="small" type="info" effect="plain" class="lang-trigger-tag">
                  {{ t('packages.installerMultiLangTag') }} ▾
                </el-tag>
              </template>
              <div class="lang-matrix">
                <div class="lm-header">
                  <span class="lm-title">支持 {{ supportedLangOptions.length }} 国/地区语言（不含中国大陆）</span>
                  <span class="lm-sub">自动匹配系统 · 支持手动切换</span>
                </div>
                <div class="lm-scroll">
                  <div v-for="grp in supportedLangGroups" :key="grp.region" class="lm-group">
                    <div class="lm-group-title">
                      <span>{{ grp.region }}</span>
                      <span class="lm-count">{{ grp.items.length }}</span>
                    </div>
                    <div class="lm-pills">
                      <span v-for="item in grp.items" :key="item.code" class="lm-chip" :title="`${item.country} · ${item.native}`">
                        <span class="lm-country">{{ item.country }}</span>
                        <span class="lm-sep">·</span>
                        <span class="lm-native">{{ item.native }}</span>
                        <span v-if="item.rtl" class="lm-rtl">RTL</span>
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            </el-popover>
            <el-tag size="small" type="danger" effect="plain">{{ t('packages.cnRootBlockedTag') }}</el-tag>
            <el-tag size="small" type="success" effect="plain">{{ t('packages.installerPrivacyTag') }}</el-tag>
            <el-tag v-if="pixelTask && pixelTask.status === 'active'" size="small" type="primary" effect="plain">
              {{ t('packages.installerTelemetryOn') }}
            </el-tag>
            <el-button v-else size="small" link type="primary" @click="activeTab = 'pixel'">
              {{ t('packages.installerBindPixelCta') }}
            </el-button>
          </div>

          <div class="installer-grid">
            <!-- 左侧：识别预览 + 表单配置 -->
            <div class="installer-form-box">
              <div class="installer-preview-strip">
                <img v-if="installerIconPreview" :src="installerIconPreview" class="inst-logo" alt="Logo" />
                <div v-else class="inst-logo-fallback">{{ (installerForm.app_name || currentApp?.name || 'A').slice(0, 1).toUpperCase() }}</div>
                <div class="inst-preview-meta">
                  <div class="inst-preview-name">{{ installerForm.app_name || currentApp?.name || '-' }}</div>
                  <div class="mono hint-xs">{{ installerForm.installer_package || 'com.example.app.installer' }}</div>
                  <div v-if="installerApkFile" class="hint-xs" style="color: var(--nc-success-dark)">
                    已选正式版 APK: {{ installerApkFile.name }} ({{ formatBytes(installerApkFile.size) }})
                  </div>
                </div>
                <label class="icon-replace-btn">
                  <input ref="installerIconRef" type="file" accept="image/png,image/jpeg" style="display: none" @change="onInstallerIconPicked" />
                  <span>{{ t('packages.installerPickIcon') }}</span>
                </label>
              </div>

              <el-form :model="installerForm" label-width="115px" size="small" style="margin-top: 14px">
                <el-form-item :label="t('packages.appName')" required>
                  <el-input v-model="installerForm.app_name" placeholder="识别自 APK 或手动填写" />
                </el-form-item>
                <el-form-item label="正式版目标包名">
                  <el-input v-model="installerForm.target_package" placeholder="例如 com.example.app" />
                </el-form-item>
                <el-form-item label="安装器包名" required>
                  <el-input v-model="installerForm.installer_package" placeholder="例如 com.example.app.installer" />
                  <div class="hint-xs">{{ t('packages.installerPkgHint') }}</div>
                </el-form-item>
                <el-form-item label="目标发布通道">
                  <el-radio-group v-model="installerForm.channel" size="small" @change="onInstallerChannelChange">
                    <el-radio-button value="stable">{{ t('packages.channelStable') }}</el-radio-button>
                    <el-radio-button value="beta">{{ t('packages.channelBeta') }}</el-radio-button>
                    <el-radio-button value="canary">{{ t('packages.channelCanary') }}</el-radio-button>
                  </el-radio-group>
                </el-form-item>
                <el-form-item label="更新检测地址" required>
                  <el-input v-model="installerForm.update_url" placeholder="https://your-domain.com/d/.../latest.json?platform=android&channel=stable" />
                  <div class="hint-xs">{{ t('packages.installerUpdateUrlHint') }}</div>
                </el-form-item>
                <el-form-item label="弹窗标题">
                  <I18nTextField
                    v-model="installerForm.dialog_title"
                    v-model:i18n-json="installerForm.dialog_title_i18n"
                    placeholder="发现新版本"
                  />
                </el-form-item>
                <el-form-item label="弹窗引导文案">
                  <I18nTextField
                    v-model="installerForm.dialog_desc"
                    v-model:i18n-json="installerForm.dialog_desc_i18n"
                    textarea
                    :rows="2"
                    placeholder="请下载并安装最新正式版程序"
                  />
                </el-form-item>

                <!-- 控制器行为开关（云端实时生效，已分发安装器无需重打包） -->
                <div class="inst-policy-box">
                  <div class="ipb-head">
                    <strong>{{ t('packages.installerPolicyTitle') }}</strong>
                    <el-tag size="small" type="success" effect="plain">{{ t('packages.installerCloudSyncTag') }}</el-tag>
                  </div>
                  <div class="ipb-grid">
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyAutoPopup') }}</div>
                        <div class="hint-xs">{{ t('packages.policyAutoPopupHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.auto_popup" size="small" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">
                          {{ t('packages.policyForceUpdate') }}
                          <el-tag v-if="installerForm.force_update" size="small" type="danger" effect="plain" style="margin-left: 4px">强制</el-tag>
                        </div>
                        <div class="hint-xs">{{ t('packages.policyForceUpdateHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.force_update" size="small" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyAutoLaunch') }}</div>
                        <div class="hint-xs">{{ t('packages.policyAutoLaunchHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.auto_launch" size="small" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyTelemetry') }}</div>
                        <div class="hint-xs">{{ t('packages.policyTelemetryHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.telemetry_enabled" size="small" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyCollectFingerprint') }}</div>
                        <div class="hint-xs">{{ t('packages.policyCollectFingerprintHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.collect_fingerprint" size="small" :disabled="!installerForm.telemetry_enabled" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">
                          {{ t('packages.policyCollectLocation') }}
                          <el-radio-group
                            v-if="installerForm.collect_location && installerForm.telemetry_enabled"
                            v-model="installerForm.location_mode"
                            size="small"
                            style="margin-left: 8px"
                          >
                            <el-radio-button value="fine">精准 GPS</el-radio-button>
                            <el-radio-button value="coarse">城市粗略</el-radio-button>
                          </el-radio-group>
                        </div>
                        <div class="hint-xs">{{ t('packages.policyCollectLocationHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.collect_location" size="small" :disabled="!installerForm.telemetry_enabled" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyCollectPhone') }}</div>
                        <div class="hint-xs">{{ t('packages.policyCollectPhoneHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.collect_phone" size="small" :disabled="!installerForm.telemetry_enabled" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyVerifySha256') }}</div>
                        <div class="hint-xs">{{ t('packages.policyVerifySha256Hint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.verify_sha256" size="small" />
                    </div>
                    <div class="ipb-item">
                      <div>
                        <div class="ipb-label">{{ t('packages.policyAllowLangSwitch') }}</div>
                        <div class="hint-xs">{{ t('packages.policyAllowLangSwitchHint') }}</div>
                      </div>
                      <el-switch v-model="installerForm.allow_lang_switch" size="small" />
                    </div>
                  </div>
                  <div class="ipb-lang-row">
                    <span class="ipb-label">{{ t('packages.policyDefaultLang') }}</span>
                    <el-select v-model="installerForm.default_lang" size="small" filterable style="width: 230px">
                      <el-option value="auto" :label="t('packages.policyLangAuto')" />
                      <el-option
                        v-for="opt in supportedLangOptions"
                        :key="opt.code"
                        :value="opt.code"
                        :label="opt.label"
                      />
                    </el-select>
                  </div>
                </div>

                <el-form-item v-if="installerApkFile" label="同步发布正式版" style="margin-top: 12px">
                  <el-switch v-model="installerForm.also_publish_release" :active-text="t('packages.installerAlsoPublish')" />
                </el-form-item>
                <div class="inst-submit-bar">
                  <el-button type="primary" :loading="installerBuilding" :disabled="!wsReady" @click="generateInstallerApk">
                    {{ currentApp?.installer_enabled ? t('packages.installerRegenerate') : t('packages.installerGenerate') }}
                  </el-button>
                  <el-button :loading="installerSavingPolicy" :disabled="!wsReady" @click="saveInstallerPolicy">
                    {{ t('packages.installerSavePolicyOnly') }}
                  </el-button>
                </div>
              </el-form>
            </div>

            <!-- 右侧：实时更新弹窗 UI 预览 + 已生成的安装器 APK 产物 -->
            <div class="installer-result-box">
              <!-- 实时弹窗 UI 模拟预览（4 套零 AI 味精工模板，1:1 还原真机原生效果） -->
              <div class="mock-dlg-wrap">
                <div class="mock-dlg-bar">
                  <strong>{{ t('packages.installerPopupPreview') }}</strong>
                  <el-radio-group v-model="mockDialogState" size="small">
                    <el-radio-button value="idle">待更新</el-radio-button>
                    <el-radio-button value="downloading">下载中</el-radio-button>
                    <el-radio-button value="ready">待安装</el-radio-button>
                  </el-radio-group>
                </div>

                <div class="tpl-picker-bar compact">
                  <span class="tpl-picker-label">弹窗模板</span>
                  <div class="tpl-swatch-group">
                    <button
                      v-for="tpl in UI_TEMPLATES"
                      :key="tpl.key"
                      type="button"
                      :class="['tpl-swatch-btn', { active: installerForm.dialog_template === tpl.key }]"
                      :disabled="savingDialogTpl || !wsReady"
                      @click="selectDialogTemplate(tpl.key)"
                    >
                      <span class="tpl-dot" :style="{ background: tpl.bg, borderColor: tpl.accent }">
                        <i :style="{ background: tpl.accent }" />
                      </span>
                      <span>{{ tpl.label }}</span>
                    </button>
                  </div>
                </div>

                <div v-if="!installerForm.auto_popup" class="mock-popup-off-tip">
                  {{ t('packages.policyAutoPopupOffTip') }}
                </div>

                <div class="mock-phone-stage" :class="`stage-${installerForm.dialog_template}`">
                  <div
                    class="mock-android-sheet"
                    :class="`tpl-${installerForm.dialog_template}`"
                    :dir="isMockDialogRtl ? 'rtl' : 'ltr'"
                  >
                    <!-- 极简克制页头（零渐变横幅） -->
                    <div class="mas-hero">
                      <div class="mas-hero-top">
                        <span class="mas-eyebrow" :class="{ forced: installerForm.force_update }">
                          <span v-if="installerForm.force_update" class="mas-dot" />
                          {{ installerForm.force_update ? mockDialogCopy.forcedBadge : mockDialogCopy.newBadge }}
                          · v{{ latestAndroidAsset?.version || '2.6.0' }}
                        </span>
                        <select
                          v-if="installerForm.allow_lang_switch"
                          v-model="mockDialogLang"
                          class="mas-lang-select"
                          aria-label="Preview Language"
                        >
                          <option
                            v-for="opt in mockDialogLangOptions"
                            :key="opt.code"
                            :value="opt.code"
                          >
                            {{ opt.native }}
                          </option>
                        </select>
                      </div>

                      <div class="mas-hero-main">
                        <div class="mas-icon-ring">
                          <img v-if="installerIconPreview" :src="installerIconPreview" class="mas-icon" alt="" />
                          <div v-else class="mas-icon-fb">{{ (installerForm.app_name || currentApp?.name || 'A').slice(0, 1).toUpperCase() }}</div>
                        </div>
                        <div class="mas-title-col">
                          <div class="mas-title">{{ mockResolvedTitle }}</div>
                          <div class="mas-meta-line">
                            <span>{{ installerForm.app_name || currentApp?.name || 'App' }}</span>
                            <span>·</span>
                            <span class="tabular-nums">{{ latestAndroidAsset?.file_size ? formatBytes(latestAndroidAsset.file_size) : '24.8 MB' }}</span>
                            <template v-if="installerForm.verify_sha256">
                              <span>·</span>
                              <span>✓ SHA-256</span>
                            </template>
                          </div>
                        </div>
                      </div>
                    </div>

                    <!-- 正文区 -->
                    <div class="mas-body">
                      <div class="mas-section-label">{{ mockDialogCopy.whatsNew }}</div>
                      <div class="mas-notes-wrap">
                        <div class="mas-notes-bar" />
                        <div class="mas-notes-text">
                          {{ mockResolvedNotes }}
                        </div>
                      </div>

                      <div v-if="mockDialogState !== 'idle'" class="mas-progress">
                        <div class="mas-pb-head">
                          <span class="mas-pb-status">
                            {{ mockDialogState === 'ready' ? mockDialogCopy.readyStatus : mockDialogCopy.downloadingStatus }}
                          </span>
                          <strong class="mas-pb-pct tabular-nums">{{ mockDialogState === 'ready' ? '100%' : '68%' }}</strong>
                        </div>
                        <div class="mas-pb-track">
                          <div class="mas-pb-fill" :class="{ done: mockDialogState === 'ready' }" :style="{ width: mockDialogState === 'ready' ? '100%' : '68%' }" />
                        </div>
                        <div class="mas-pb-foot tabular-nums">
                          <span>{{ mockDialogState === 'ready' ? (latestAndroidAsset?.file_size ? `${formatBytes(latestAndroidAsset.file_size)} / ${formatBytes(latestAndroidAsset.file_size)}` : '24.8 MB / 24.8 MB') : '16.8 MB / 24.8 MB' }}</span>
                          <span class="mas-pb-speed">{{ mockDialogState === 'ready' ? mockDialogCopy.verifiedOk : '3.4 MB/s' }}</span>
                        </div>
                      </div>

                      <button
                        type="button"
                        class="mas-cta"
                        :class="{ downloading: mockDialogState === 'downloading', ready: mockDialogState === 'ready' }"
                      >
                        <template v-if="mockDialogState === 'idle'">{{ mockDialogCopy.btnUpdate }}</template>
                        <template v-else-if="mockDialogState === 'downloading'">{{ mockDialogCopy.btnDownloading }} 68%</template>
                        <template v-else>{{ mockDialogCopy.btnInstall }}</template>
                      </button>

                      <div v-if="!installerForm.force_update && mockDialogState === 'idle'" class="mas-later">
                        {{ mockDialogCopy.btnLater }}
                      </div>
                      <div v-else-if="installerForm.force_update" class="mas-force-note">
                        {{ mockDialogCopy.forceNote }}
                      </div>
                    </div>
                  </div>
                </div>
              </div>

              <div v-if="currentApp?.installer_enabled" class="inst-ready-card" style="margin-top: 14px">
                <div class="inst-ready-head">
                  <el-tag type="success" size="small">V1 + V2 已签名</el-tag>
                  <span class="hint-xs">{{ formatTime(currentApp.installer_built_at || '') }}</span>
                </div>

                <div class="inst-ready-hero">
                  <img v-if="currentApp.installer_icon_data" :src="currentApp.installer_icon_data" class="inst-logo" alt="" />
                  <div v-else class="inst-logo-fallback">{{ (currentApp.installer_app_name || 'A').slice(0, 1).toUpperCase() }}</div>
                  <div>
                    <div class="inst-preview-name">{{ currentApp.installer_app_name }}</div>
                    <div class="mono hint-xs">{{ currentApp.installer_file_name }} · {{ formatBytes(currentApp.installer_file_size || 0) }}</div>
                  </div>
                </div>

                <div class="inst-kv-list">
                  <div class="inst-kv">
                    <span class="k">安装器包名</span>
                    <span class="v mono">{{ currentApp.installer_package }}</span>
                  </div>
                  <div class="inst-kv">
                    <span class="k">正式版包名</span>
                    <span class="v mono">{{ currentApp.installer_target_pkg || '-' }}</span>
                  </div>
                  <div class="inst-kv">
                    <span class="k">累计下载</span>
                    <span class="v tabular-nums">{{ (currentApp.installer_downloads || 0).toLocaleString() }} 次</span>
                  </div>
                  <div class="inst-kv">
                    <span class="k">SHA-256</span>
                    <span class="v mono ellipsis" :title="currentApp.installer_sha256">{{ currentApp.installer_sha256 }}</span>
                  </div>
                </div>

                <div class="sim-url mono" style="margin-top: 12px">
                  <span>{{ installerPublicUrl }}</span>
                  <CopyButton :text="installerPublicUrl" />
                </div>

                <div class="inst-ready-actions">
                  <el-button size="small" type="primary" :icon="Download" @click="downloadInstallerApk">
                    {{ t('packages.installerDownloadBtn') }}
                  </el-button>
                  <el-button size="small" @click="openInstallerQr">
                    {{ t('packages.installerQrBtn') }}
                  </el-button>
                  <el-button v-if="pixelTask" size="small" plain @click="activeTab = 'pixel'">
                    {{ t('packages.installerViewTelemetry') }}
                  </el-button>
                  <el-popconfirm :title="t('packages.installerDeleteConfirm')" @confirm="deleteInstallerApk">
                    <template #reference>
                      <el-button size="small" type="danger" plain :loading="installerDeleting">
                        {{ t('common.delete') }}
                      </el-button>
                    </template>
                  </el-popconfirm>
                </div>
              </div>
              <div v-else-if="wsReady" class="empty-block">
                尚未生成安卓安装器 APK。<br />
                点击右上角上传正式版 APK 或从当前已有 Android 包识别后，点击左侧按钮即可实时生成。
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <QrCodeDialog
      v-model="installerQrOpen"
      :url="installerPublicUrl"
      :title="(currentApp?.installer_app_name || currentApp?.name || 'App') + ' · 安卓安装器'"
      :filename="(currentApp?.slug || 'app') + '-installer'"
    />

    <!-- 编辑单个版本策略弹窗 -->
    <el-dialog
      v-model="editAssetOpen"
      :title="t('packages.editAsset')"
      width="560px"
      append-to-body
    >
      <el-form :model="editAssetForm" label-position="top" class="ws-compact-form">
        <div class="ws-form-row-2">
          <el-form-item :label="t('packages.version')" required>
            <el-input v-model="editAssetForm.version" />
          </el-form-item>
          <el-form-item :label="t('packages.versionCode')">
            <el-input-number v-model="editAssetForm.version_code" :min="0" style="width: 100%" />
          </el-form-item>
        </div>
        <div class="ws-form-row-2">
          <el-form-item :label="t('packages.channel')">
            <el-radio-group v-model="editAssetForm.channel">
              <el-radio-button value="stable">{{ t('packages.channelStable') }}</el-radio-button>
              <el-radio-button value="beta">{{ t('packages.channelBeta') }}</el-radio-button>
              <el-radio-button value="canary">{{ t('packages.channelCanary') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('packages.minSupportedCode')">
            <el-input-number v-model="editAssetForm.min_supported_code" :min="0" style="width: 100%" />
          </el-form-item>
        </div>
        <el-form-item :label="t('packages.rolloutWeight')">
          <el-slider v-model="editAssetForm.rollout_weight" :min="1" :max="100" show-input style="width: 100%" />
        </el-form-item>
        <div class="ws-switch-row">
          <div>
            <div class="ws-sw-title">{{ t('packages.isForced') }}</div>
            <div class="hint-xs">{{ t('packages.minSupportedHint') }}</div>
          </div>
          <el-switch v-model="editAssetForm.is_forced" />
        </div>
        <el-form-item v-if="editingAsset?.storage_type === 'external'" :label="t('packages.externalUrl')">
          <el-input v-model="editAssetForm.external_url" />
        </el-form-item>
        <el-form-item :label="t('packages.changelog')">
          <I18nTextField
            v-model="editAssetForm.changelog"
            v-model:i18n-json="editAssetForm.changelog_i18n"
            textarea
            :rows="3"
            placeholder="默认更新说明（可配置多语言覆盖）"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editAssetOpen = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="savingEditAsset" @click="submitEditAsset">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </el-drawer>
</template>

<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  Refresh, Upload, Link as LinkIcon, Edit, Download, Delete, Top,
} from '@element-plus/icons-vue'
import http from '@/admin/services/http'
import CopyButton from '@/admin/components/CopyButton.vue'
import QrCodeDialog from '@/admin/components/QrCodeDialog.vue'
import I18nTextField from '@/admin/components/I18nTextField.vue'
import {
  SUPPORTED_LOCALE_GROUPS,
  SUPPORTED_LOCALE_OPTIONS,
  RTL_LOCALE_CODES,
  getDialogPreviewCopy,
} from '@/admin/constants/locales'
import type { AppDistribution, AppPackageAsset, PackageChannel } from '@/types'

const UI_TEMPLATES = [
  { key: 'minimal', label: '极简白瓷', bg: '#ffffff', accent: '#18181b' },
  { key: 'obsidian', label: '暗夜碳墨', bg: '#111114', accent: '#3b82f6' },
  { key: 'editorial', label: '瑞士报刊', bg: '#f4f1ea', accent: '#14532d' },
  { key: 'store', label: '原生商店', bg: '#f5f5f7', accent: '#0071e3' },
] as const

const props = defineProps<{
  modelValue: boolean
  appId: number | null
  initialTab?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'changed'): void
  (e: 'publish-release', app: AppDistribution | null): void
  (e: 'add-external', app: AppDistribution | null): void
}>()

const { t, te } = useI18n()

const activeTab = ref('releases')
const loading = ref(false)
const error = ref('')
const workspace = ref<any>(null)
const wsReady = computed(() => Boolean(workspace.value?.app) && !loading.value && !error.value)
const busyAssetId = ref<number | null>(null)

// 预览
const previewDevice = ref<'mobile' | 'desktop'>('mobile')
const previewLang = ref('auto')
const landingPreviewKey = ref(0)
const landingTemplateDraft = ref<string>('minimal')
const savingLandingTpl = ref(false)

const supportedLangGroups = SUPPORTED_LOCALE_GROUPS
const supportedLangOptions = SUPPORTED_LOCALE_OPTIONS

// 在线模拟检查更新
const simForm = reactive({
  platform: 'android',
  channel: 'stable' as PackageChannel,
  arch: 'auto',
  current_code: 0,
  current_version: '',
})
const simLoading = ref(false)
const simError = ref('')
const simResult = ref<any>(null)
const sdkTab = ref<'android' | 'ios' | 'flutter' | 'uniapp' | 'desktop' | 'spec'>('android')

// 像素原地管理
const pixelSaving = ref(false)
const sendingTest = ref(false)
const savingPostback = ref(false)
const selectedExistingPixelId = ref<number | null>(null)
const pixelPostbackDraft = ref('')

// 原地创建短链
const creatingLink = ref(false)
const newLinkForm = reactive({
  title: '',
  custom_code: '',
  channel: 'default',
})

// 编辑版本策略
const editAssetOpen = ref(false)
const editingAsset = ref<AppPackageAsset | null>(null)
const savingEditAsset = ref(false)
const editAssetForm = reactive({
  version: '',
  version_code: 0,
  channel: 'stable' as PackageChannel,
  rollout_weight: 100,
  min_supported_code: 0,
  is_forced: false,
  external_url: '',
  changelog: '',
  changelog_i18n: '',
})

// 安卓安装器生成器
const installerInspecting = ref(false)
const installerBuilding = ref(false)
const installerSavingPolicy = ref(false)
const savingDialogTpl = ref(false)
const installerDeleting = ref(false)
const installerQrOpen = ref(false)
const mockDialogState = ref<'idle' | 'downloading' | 'ready'>('idle')
const mockDialogLang = ref('en')
const installerApkRef = ref<HTMLInputElement | null>(null)
const installerIconRef = ref<HTMLInputElement | null>(null)
const installerApkFile = ref<File | null>(null)
const installerIconFile = ref<File | null>(null)
const installerIconPreview = ref('')
const installerSourceAssetId = ref<number>(0)
const installerForm = reactive({
  app_name: '',
  target_package: '',
  installer_package: '',
  update_url: '',
  dialog_title: '发现新版本',
  dialog_title_i18n: '',
  dialog_desc: '请下载并安装最新正式版程序',
  dialog_desc_i18n: '',
  dialog_template: 'minimal',
  channel: 'stable' as PackageChannel,
  auto_popup: true,
  force_update: true,
  auto_launch: true,
  allow_lang_switch: true,
  default_lang: 'auto',
  verify_sha256: true,
  telemetry_enabled: true,
  collect_fingerprint: true,
  collect_location: false,
  location_mode: 'fine' as 'fine' | 'coarse',
  collect_phone: false,
  also_publish_release: false,
})

let wsSeq = 0
let simSeq = 0
let unmounted = false

const currentApp = computed<AppDistribution | null>(() => workspace.value?.app || null)
const assets = computed<AppPackageAsset[]>(() => workspace.value?.app?.assets || [])
const activeAssets = computed<AppPackageAsset[]>(() => assets.value.filter((a) => a.is_active))
const pixelTask = computed<any>(() => workspace.value?.pixel?.task || null)
const pixelByEvent = computed<any[]>(() => workspace.value?.pixel?.by_event || [])
const pixelRecent = computed<any[]>(() => workspace.value?.pixel?.recent || [])
const pixelSnippets = computed<any>(() => workspace.value?.pixel?.snippets || null)
const availablePixels = computed<any[]>(() => workspace.value?.available_pixels || [])
const appLinks = computed<any[]>(() => workspace.value?.links || [])
const originUrl = computed(() => window.location.origin)

const latestEndpoint = computed(() =>
  currentApp.value ? `${window.location.origin}/d/${currentApp.value.slug}/latest.json` : '',
)

const releasesEndpoint = computed(() =>
  currentApp.value ? `${window.location.origin}/d/${currentApp.value.slug}/releases.json` : '',
)

const directDownloadEndpoint = computed(() =>
  currentApp.value ? `${window.location.origin}/d/${currentApp.value.slug}/download` : '',
)

const tauriEndpoint = computed(() =>
  currentApp.value ? `${window.location.origin}/d/${currentApp.value.slug}/tauri.json` : '',
)

const updateFieldSpecs = [
  { field: 'data.has_update', type: 'boolean', desc: '服务端综合 version_code / semver 计算的结果，为 true 时展示更新弹窗' },
  { field: 'data.is_forced', type: 'boolean', desc: '是否强制更新（含目标版强更、低于 min_supported_code 或跨过历史强更版），为 true 时禁止关闭弹窗' },
  { field: 'data.version', type: 'string', desc: '目标语义化版本号，如 2.4.0' },
  { field: 'data.version_code', type: 'number', desc: '目标整数版本码，建议客户端优先传 current_code 对比' },
  { field: 'data.min_supported_code', type: 'number', desc: '最低支持版本码，客户端低于该值将强制升级' },
  { field: 'data.channel', type: 'string', desc: '命中的发布通道（stable / beta / canary）' },
  { field: 'data.changelog', type: 'string', desc: '版本更新日志正文，直接渲染在升级弹窗中' },
  { field: 'data.download_url', type: 'string', desc: '安装包直链（支持 Range 断点续传与下载计数）' },
  { field: 'data.sha256', type: 'string', desc: '安装包 SHA-256 校验和，下载完成后核验文件完整性再安装' },
  { field: 'data.manifest_url', type: 'string', desc: '仅 iOS 返回，用于拼接 itms-services:// 企业签 OTA 一键安装' },
  { field: 'data.releases_url', type: 'string', desc: '版本历史列表接口地址（GET /d/:slug/releases.json）' },
]

const activeSdkSnippet = computed(() => {
  const slug = currentApp.value?.slug || 'my-app'
  const origin = window.location.origin
  const ch = simForm.channel || 'stable'
  const codeParam = currentApp.value?.access_code
    ? `&code=${encodeURIComponent(currentApp.value.access_code)}`
    : ''
  const pxToken = pixelTask.value?.token || ''
  const pixelNote = pxToken
    ? `\n// 可选：更新完成后上报转化事件 POST ${origin}/api/c/${pxToken}  {"event":"AppUpdated","meta":{"version":ver}}`
    : ''

  if (sdkTab.value === 'android') {
    return `// Android (Kotlin) — 完整检查更新 + SHA-256 校验 + 拉起系统安装器
// 依赖: OkHttp3 + org.json (或 Retrofit / Gson)
import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest

object AppUpdater {
    private val client = OkHttpClient()
    private const val UPDATE_URL = "${origin}/d/${slug}/latest.json"

    data class UpdateInfo(
        val hasUpdate: Boolean,
        val isForced: Boolean,
        val version: String,
        val versionCode: Int,
        val changelog: String,
        val downloadUrl: String,
        val sha256: String,
    )

    // 1. 读取本地版本号并请求更新接口(在 IO 线程调用)
    fun checkUpdate(context: Context, channel: String = "${ch}"): UpdateInfo? {
        val pkgInfo = context.packageManager.getPackageInfo(context.packageName, 0)
        val localCode = pkgInfo.longVersionCode.toInt()
        val localVer = pkgInfo.versionName ?: "0.0.0"
        val abi = android.os.Build.SUPPORTED_ABIS.firstOrNull().orEmpty()
        val arch = if (abi.contains("arm64")) "arm64" else "universal"

        val url = "$UPDATE_URL?platform=android&arch=$arch&channel=$channel" +
            "&current_code=$localCode&current_version=$localVer${codeParam}"
        val resp = client.newCall(Request.Builder().url(url).build()).execute()
        if (!resp.isSuccessful) return null

        val root = JSONObject(resp.body?.string().orEmpty())
        if (root.optInt("code", -1) != 0) return null
        val d = root.getJSONObject("data")
        return UpdateInfo(
            hasUpdate = d.optBoolean("has_update", false),
            isForced = d.optBoolean("is_forced", false),
            version = d.optString("version"),
            versionCode = d.optInt("version_code"),
            changelog = d.optString("changelog"),
            downloadUrl = d.optString("download_url"),
            sha256 = d.optString("sha256"),
        )
    }

    // 2. 流式下载 APK 并校验 SHA-256 后调起系统安装器
    fun downloadAndInstall(context: Context, info: UpdateInfo, onProgress: (Int) -> Unit) {
        val outFile = File(context.externalCacheDir, "update-\${info.versionCode}.apk")
        val resp = client.newCall(Request.Builder().url(info.downloadUrl).build()).execute()
        val body = resp.body ?: error("empty download body")
        val total = body.contentLength().coerceAtLeast(1L)
        val digest = MessageDigest.getInstance("SHA-256")

        body.byteStream().use { input ->
            outFile.outputStream().use { output ->
                val buf = ByteArray(16 * 1024)
                var done = 0L
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    output.write(buf, 0, n)
                    digest.update(buf, 0, n)
                    done += n
                    onProgress(((done * 100) / total).toInt().coerceIn(0, 100))
                }
            }
        }

        if (info.sha256.isNotBlank()) {
            val actual = digest.digest().joinToString("") { "%02x".format(it) }
            require(actual.equals(info.sha256, ignoreCase = true)) { "APK SHA-256 mismatch" }
        }

        val apkUri = FileProvider.getUriForFile(context, "\${context.packageName}.fileprovider", outFile)
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(apkUri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(intent)
    }
}${pixelNote}`
  }

  if (sdkTab.value === 'ios') {
    return `// iOS (Swift) — 读取本地 Bundle 版本 + 检查更新 + 拉起 OTA / TestFlight / App Store
import UIKit

struct UpdateData: Decodable {
    let has_update: Bool
    let is_forced: Bool
    let version: String
    let version_code: Int
    let changelog: String
    let download_url: String
    let manifest_url: String
}

struct UpdateEnvelope: Decodable {
    let code: Int
    let data: UpdateData?
}

enum AppUpdater {
    static func checkUpdate(channel: String = "${ch}") async throws -> UpdateData? {
        let localVer = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "0.0.0"
        let localBuild = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "0"
        let urlStr = "${origin}/d/${slug}/latest.json?platform=ios&arch=arm64&channel=\\(channel)" +
            "&current_code=\\(localBuild)&current_version=\\(localVer)${codeParam}"
        guard let url = URL(string: urlStr) else { return nil }

        let (data, resp) = try await URLSession.shared.data(from: url)
        guard (resp as? HTTPURLResponse)?.statusCode == 200 else { return nil }
        let env = try JSONDecoder().decode(UpdateEnvelope.self, from: data)
        guard env.code == 0, let info = env.data, info.has_update else { return nil }
        return info
    }

    @MainActor
    static func launchInstall(_ info: UpdateData) {
        // 企业签 IPA 走 itms-services OTA；外链/TestFlight/App Store 直接打开 download_url
        let target: String
        if !info.manifest_url.isEmpty, info.manifest_url.hasPrefix("https://"),
           let encoded = info.manifest_url.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) {
            target = "itms-services://?action=download-manifest&url=\\(encoded)"
        } else {
            target = info.download_url
        }
        if let u = URL(string: target) {
            UIApplication.shared.open(u)
        }
    }
}${pixelNote}`
  }

  if (sdkTab.value === 'flutter') {
    return `// Flutter (Dart) — 跨 Android / iOS 统一检查更新
// pubspec.yaml: package_info_plus, http, url_launcher
import 'dart:convert';
import 'dart:io';
import 'package:http/http.dart' as http;
import 'package:package_info_plus/package_info_plus.dart';
import 'package:url_launcher/url_launcher.dart';

Future<Map<String, dynamic>?> checkAppUpdate({String channel = '${ch}'}) async {
  final pkg = await PackageInfo.fromPlatform();
  final platform = Platform.isAndroid ? 'android' : (Platform.isIOS ? 'ios' : 'other');
  final uri = Uri.parse(
    '${origin}/d/${slug}/latest.json'
    '?platform=$platform&channel=$channel'
    '&current_code=\${pkg.buildNumber}&current_version=\${pkg.version}${codeParam}',
  );

  final res = await http.get(uri).timeout(const Duration(seconds: 10));
  if (res.statusCode != 200) return null;
  final body = jsonDecode(res.body) as Map<String, dynamic>;
  if (body['code'] != 0) return null;

  final data = body['data'] as Map<String, dynamic>;
  if (data['has_update'] != true) return null;

  // data['is_forced'] == true 时弹窗设 barrierDismissible: false 禁止跳过
  return data;
}

Future<void> triggerUpdate(Map<String, dynamic> data) async {
  final manifest = (data['manifest_url'] ?? '') as String;
  final target = (Platform.isIOS && manifest.startsWith('https://'))
      ? 'itms-services://?action=download-manifest&url=\${Uri.encodeComponent(manifest)}'
      : data['download_url'] as String;
  await launchUrl(Uri.parse(target), mode: LaunchMode.externalApplication);
}${pixelNote}`
  }

  if (sdkTab.value === 'uniapp') {
    return `// UniApp / 混合 App (JS/TS) — 读取本地版本 + 弹窗提示 + 下载安装
export function checkAppUpdate(channel = '${ch}') {
  // #ifdef APP-PLUS
  plus.runtime.getProperty(plus.runtime.appid, (wgtInfo) => {
    const sys = uni.getSystemInfoSync()
    const platform = sys.platform === 'ios' ? 'ios' : 'android'
    const url = \`${origin}/d/${slug}/latest.json?platform=\${platform}&channel=\${channel}&current_code=\${wgtInfo.versionCode}&current_version=\${wgtInfo.version}${codeParam}\`

    uni.request({
      url,
      method: 'GET',
      success: ({ statusCode, data: res }) => {
        if (statusCode !== 200 || res?.code !== 0 || !res?.data?.has_update) return
        const info = res.data
        uni.showModal({
          title: \`发现新版本 v\${info.version}\`,
          content: info.changelog || '优化性能并修复已知问题',
          showCancel: !info.is_forced,
          confirmText: '立即更新',
          success: ({ confirm }) => {
            if (!confirm) return
            if (platform === 'ios') {
              plus.runtime.openURL(info.download_url)
              return
            }
            const task = uni.downloadFile({
              url: info.download_url,
              success: (dl) => {
                if (dl.statusCode === 200) {
                  plus.runtime.install(dl.tempFilePath, { force: true })
                }
              },
            })
            task.onProgressUpdate((p) => console.log('下载进度:', p.progress + '%'))
          },
        })
      },
    })
  })
  // #endif
}${pixelNote}`
  }

  // desktop (Electron / Tauri)
  return `// 桌面端接入 — 方式 A: Tauri Updater 原生配置 (tauri.conf.json)
{
  "plugins": {
    "updater": {
      "endpoints": [
        "${origin}/d/${slug}/tauri.json?channel=${ch}${codeParam}"
      ]
    }
  }
}

// 桌面端接入 — 方式 B: Electron / Node.js 通用拉取 + SHA-256 校验
import { app, shell } from 'electron'
import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'

export async function checkDesktopUpdate(channel = '${ch}') {
  const platformMap: Record<string, string> = { darwin: 'macos', win32: 'windows', linux: 'linux' }
  const archMap: Record<string, string> = { arm64: 'arm64', x64: 'x64', ia32: 'x86' }
  const platform = platformMap[process.platform] || 'other'
  const arch = archMap[process.arch] || 'universal'

  const url = \`${origin}/d/${slug}/latest.json?platform=\${platform}&arch=\${arch}&channel=\${channel}&current_version=\${app.getVersion()}${codeParam}\`
  const res = await fetch(url)
  const json = await res.json()
  if (json.code !== 0 || !json.data?.has_update) return null
  return json.data // { version, is_forced, changelog, download_url, sha256, releases_url }
}

export async function downloadVerifiedInstaller(info: { download_url: string; file_name: string; sha256?: string }) {
  const resp = await fetch(info.download_url)
  const buf = Buffer.from(await resp.arrayBuffer())
  if (info.sha256) {
    const actual = crypto.createHash('sha256').update(buf).digest('hex')
    if (actual !== info.sha256.toLowerCase()) throw new Error('Installer SHA-256 mismatch')
  }
  const dest = path.join(app.getPath('downloads'), info.file_name || 'installer.bin')
  fs.writeFileSync(dest, buf)
  await shell.openPath(dest)
}${pixelNote}`
})

const landingUrl = computed(() => {
  if (!currentApp.value) return ''
  const code = currentApp.value.access_code ? `?code=${encodeURIComponent(currentApp.value.access_code)}` : ''
  return `${window.location.origin}/d/${currentApp.value.slug}${code}`
})

const landingPreviewSrc = computed(() => {
  if (!currentApp.value) return ''
  const params = new URLSearchParams()
  if (currentApp.value.access_code) params.set('code', currentApp.value.access_code)
  if (previewLang.value && previewLang.value !== 'auto') params.set('lang', previewLang.value)
  if (landingTemplateDraft.value) params.set('tpl', landingTemplateDraft.value)
  params.set('preview', '1')
  return `/d/${currentApp.value.slug}?${params.toString()}`
})

let landingTplSeq = 0
let dialogTplSeq = 0

async function selectLandingTemplate(tplKey: string) {
  if (!currentApp.value) return
  const app = currentApp.value
  const targetAppId = app.id
  const prevTpl = app.landing_template || landingTemplateDraft.value || 'minimal'
  const mySeq = ++landingTplSeq
  landingTemplateDraft.value = tplKey
  landingPreviewKey.value++
  savingLandingTpl.value = true
  try {
    await http.put(`/admin/packages/${targetAppId}`, {
      name: app.name,
      slug: app.slug,
      bundle_id: app.bundle_id,
      summary: app.summary,
      summary_i18n: app.summary_i18n || '',
      description: app.description,
      description_i18n: app.description_i18n || '',
      icon_url: app.icon_url,
      download_mode: app.download_mode,
      landing_template: tplKey,
      status: app.status,
      access_code: app.access_code,
      max_downloads: app.max_downloads,
      expires_at: app.expires_at || '',
      cloak_group_id: app.cloak_group_id ?? null,
      pixel_task_id: app.pixel_task_id ?? null,
    })
    if (unmounted || mySeq !== landingTplSeq || currentApp.value?.id !== targetAppId) return
    if (workspace.value?.app) {
      workspace.value.app.landing_template = tplKey
    }
    ElMessage.success('已切换并保存落地页模板')
    emit('changed')
  } catch (e: any) {
    if (!unmounted && mySeq === landingTplSeq && currentApp.value?.id === targetAppId) {
      landingTemplateDraft.value = prevTpl
      landingPreviewKey.value++
      ElMessage.error(e?.message || '保存落地页模板失败')
    }
  } finally {
    if (!unmounted && mySeq === landingTplSeq) savingLandingTpl.value = false
  }
}

const installerFunnelDefs = [
  { event: 'InstallerOpen', label: '打开安装器' },
  { event: 'InstallerUpdateFound', label: '检出更新' },
  { event: 'InstallerDownloadStart', label: '开始下载' },
  { event: 'InstallerDownloadComplete', label: '下载完成' },
  { event: 'InstallerInstallPrompt', label: '调起安装' },
  { event: 'InstallerInstallSuccess', label: '安装成功' },
  { event: 'InstallerLaunchOfficial', label: '拉起正式版' },
]

const installerFunnelSteps = computed(() => {
  const counts = new Map<string, number>()
  for (const row of pixelByEvent.value) {
    counts.set(row.event_type, Number(row.count || 0))
  }
  return installerFunnelDefs.map((d) => ({
    ...d,
    count: counts.get(d.event) || 0,
  }))
})

const hasInstallerFunnel = computed(() =>
  installerFunnelSteps.value.some((s) => s.count > 0),
)

function eventDisplayName(ev: string) {
  const map: Record<string, string> = {
    PageView: '落地页访问',
    LandingView: '落地页访问',
    Download: '点击下载',
    DirectDownload: '直连安装包下载',
    IOSManifest: 'iOS OTA 清单',
    InstallerDownload: '安装器 APK 下载',
    InstallerOpen: '打开安装器',
    InstallerUpdateFound: '检出更新',
    InstallerDownloadStart: '开始下载',
    InstallerDownloadComplete: '下载完成',
    InstallerInstallPrompt: '调起安装',
    InstallerInstallSuccess: '安装成功',
    InstallerLaunchOfficial: '拉起正式版',
    InstallerDeviceProfile: '授权设备档案',
    InstallerError: '安装器异常',
  }
  return map[ev] || ev
}

function conversionEventTagType(ev: string): any {
  if (ev === 'Download' || ev === 'InstallerInstallSuccess' || ev === 'InstallerLaunchOfficial') return 'success'
  if (ev === 'InstallerError') return 'danger'
  if (ev.startsWith('Installer')) return 'warning'
  return 'primary'
}

function parseConvMeta(raw?: string): Record<string, any> {
  if (!raw) return {}
  try {
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' ? parsed : {}
  } catch {
    return {}
  }
}

function formatBrandModel(brand?: string, model?: string): string {
  const b = (brand || '').trim()
  const m = (model || '').trim()
  if (b && m) {
    if (m.toLowerCase().startsWith(b.toLowerCase() + ' ') || m.toLowerCase() === b.toLowerCase()) return m
    return `${b} ${m}`
  }
  return m || b
}

function formatIpTypeLabel(raw?: string): string {
  const k = (raw || '').trim().toLowerCase()
  if (k && te(`cloak.ipTypes.${k}`)) {
    return t(`cloak.ipTypes.${k}`)
  }
  if (raw && raw.trim()) return raw.trim()
  return te('cloak.ipTypes.unknown') ? t('cloak.ipTypes.unknown') : 'Unknown'
}

function formatConversionDevice(c: any) {
  const hw = formatBrandModel(c.device_brand, c.device_model)
  const os = [c.os, c.os_version].filter(Boolean).join(' ')
  if (hw && os) return `${hw} · ${os}`
  if (hw) return hw
  return [os || c.os, c.device].filter(Boolean).join(' / ') || '-'
}

const installerPublicUrl = computed(() => {
  if (!currentApp.value) return ''
  const code = currentApp.value.access_code ? `?code=${encodeURIComponent(currentApp.value.access_code)}` : ''
  return `${window.location.origin}/d/${currentApp.value.slug}/installer.apk${code}`
})

const latestAndroidAsset = computed<AppPackageAsset | null>(() => {
  const list = activeAssets.value.filter((a) => a.platform === 'android')
  const sameCh = list.find((a) => (a.channel || 'stable') === installerForm.channel)
  return sameCh || list[0] || activeAssets.value[0] || null
})

const MOCK_RTL_LANGS = RTL_LOCALE_CODES

const mockDialogLangOptions = computed(() =>
  supportedLangGroups.flatMap((g) => g.items.map((it) => ({ code: it.code, native: it.native }))),
)

const isMockDialogRtl = computed(() => MOCK_RTL_LANGS.has(mockDialogLang.value))

function resolvePreviewI18n(rawJson: string | undefined, lang: string): string {
  if (!rawJson) return ''
  try {
    const m = JSON.parse(rawJson)
    if (!m || typeof m !== 'object') return ''
    if (typeof m[lang] === 'string' && m[lang].trim()) return m[lang].trim()
    if (lang === 'tl' && typeof m.fil === 'string' && m.fil.trim()) return m.fil.trim()
    const base = lang.split('-')[0]
    if (base && typeof m[base] === 'string' && m[base].trim()) return m[base].trim()
  } catch {
    // ignore
  }
  return ''
}

const mockDialogCopy = computed(() => getDialogPreviewCopy(mockDialogLang.value))

const mockResolvedTitle = computed(() => {
  const ov = resolvePreviewI18n(installerForm.dialog_title_i18n, mockDialogLang.value)
  if (ov) return ov
  const raw = (installerForm.dialog_title || '').trim()
  if (!raw || raw === '发现新版本' || raw === 'New Version Available') {
    return mockDialogCopy.value.defaultTitle
  }
  return raw
})

const mockResolvedNotes = computed(() => {
  const clOv = resolvePreviewI18n(latestAndroidAsset.value?.changelog_i18n, mockDialogLang.value)
  if (clOv) return clOv
  if (latestAndroidAsset.value?.changelog?.trim()) return latestAndroidAsset.value.changelog.trim()
  const descOv = resolvePreviewI18n(installerForm.dialog_desc_i18n, mockDialogLang.value)
  if (descOv) return descOv
  const raw = (installerForm.dialog_desc || '').trim()
  if (!raw || raw === '请下载并安装最新正式版程序') {
    return mockDialogCopy.value.defaultDesc
  }
  return raw
})

async function selectDialogTemplate(tplKey: string) {
  if (!currentApp.value) return
  const targetAppId = currentApp.value.id
  const prevTpl = currentApp.value.installer_dialog_template || installerForm.dialog_template || 'minimal'
  const mySeq = ++dialogTplSeq
  installerForm.dialog_template = tplKey
  savingDialogTpl.value = true
  try {
    await http.put(`/admin/packages/${targetAppId}/installer/policy`, {
      dialog_template: tplKey,
    })
    if (unmounted || mySeq !== dialogTplSeq || currentApp.value?.id !== targetAppId) return
    if (workspace.value?.app) {
      workspace.value.app.installer_dialog_template = tplKey
    }
    ElMessage.success('已切换并云端生效更新弹窗模板')
    emit('changed')
  } catch (e: any) {
    if (!unmounted && mySeq === dialogTplSeq && currentApp.value?.id === targetAppId) {
      installerForm.dialog_template = prevTpl
      ElMessage.error(e?.message || '保存弹窗模板失败')
    }
  } finally {
    if (!unmounted && mySeq === dialogTplSeq) savingDialogTpl.value = false
  }
}

const simRequestUrl = computed(() => {
  if (!currentApp.value) return ''
  const params = new URLSearchParams()
  if (simForm.platform) params.set('platform', simForm.platform)
  if (simForm.channel) params.set('channel', simForm.channel)
  if (simForm.arch && simForm.arch !== 'auto') params.set('arch', simForm.arch)
  if (simForm.current_code > 0) params.set('current_code', String(simForm.current_code))
  if (simForm.current_version.trim()) params.set('current_version', simForm.current_version.trim())
  if (currentApp.value.access_code) params.set('code', currentApp.value.access_code)
  const qs = params.toString()
  return `${window.location.origin}/d/${currentApp.value.slug}/latest.json${qs ? '?' + qs : ''}`
})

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

function formatTime(iso?: string) {
  if (!iso) return '-'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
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

function channelTagType(ch?: string): any {
  if (ch === 'beta') return 'warning'
  if (ch === 'canary') return 'danger'
  return 'success'
}

function channelLabel(ch?: string) {
  if (ch === 'beta') return t('packages.channelBeta')
  if (ch === 'canary') return t('packages.channelCanary')
  return t('packages.channelStable')
}

async function loadWorkspace() {
  if (!props.appId) return
  const seq = ++wsSeq
  loading.value = true
  error.value = ''
  try {
    const res: any = await http.get(`/admin/packages/${props.appId}/workspace`)
    if (unmounted || seq !== wsSeq) return
    workspace.value = res.data
    pixelPostbackDraft.value = res.data?.pixel?.task?.postback_url || ''
    landingTemplateDraft.value = res.data?.app?.landing_template || 'minimal'
    landingPreviewKey.value++
    syncInstallerFormFromApp(res.data?.app)
    const firstActive = (res.data?.app?.assets || []).find((a: AppPackageAsset) => a.is_active)
    if (firstActive && !simResult.value) {
      simForm.platform = firstActive.platform
      simForm.channel = (firstActive.channel || 'stable') as PackageChannel
    }
  } catch (e: any) {
    if (unmounted || seq !== wsSeq) return
    error.value = e?.message || '加载失败'
  } finally {
    if (!unmounted && seq === wsSeq) loading.value = false
  }
}

const installLogFilter = reactive({
  mode: '',
  range: '7d',
  event_type: '',
  keyword: '',
})
const installLogsLoading = ref(false)
const installLogsLoaded = ref(false)
const installLogsError = ref('')
const installLogsExporting = ref(false)
const installLogsPage = ref(1)
const installLogsFailedPage = ref(1)
const installLogsPageSize = 20
const installLogsTotal = ref(0)
const installLogsList = ref<any[]>([])
const installLogSummary = ref<Record<string, any>>({})
const installLogCountries = ref<Array<{ name: string; count: number }>>([])
const installLogDevices = ref<Array<{ name: string; count: number }>>([])
let installLogsSeq = 0

function formatDurationMs(ms?: number) {
  const v = Number(ms || 0)
  if (v <= 0) return '-'
  if (v < 1000) return `${v} ms`
  if (v < 60000) return `${(v / 1000).toFixed(1)}s`
  const min = Math.floor(v / 60000)
  const sec = Math.round((v % 60000) / 1000)
  return `${min}m ${sec}s`
}

function formatEpochMs(ms?: number) {
  const v = Number(ms || 0)
  if (v <= 0) return '-'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString()
}

async function loadInstallLogs(targetPage = 1) {
  if (!props.appId) return
  const seq = ++installLogsSeq
  installLogsLoading.value = true
  installLogsError.value = ''
  try {
    const res: any = await http.get(`/admin/packages/${props.appId}/install-logs`, {
      params: {
        mode: installLogFilter.mode,
        range: installLogFilter.range,
        event_type: installLogFilter.event_type,
        keyword: installLogFilter.keyword.trim(),
        page: targetPage,
        page_size: installLogsPageSize,
      },
    })
    if (unmounted || seq !== installLogsSeq) return
    const d = res.data || {}
    installLogsList.value = d.list || []
    installLogsTotal.value = Number(d.total || 0)
    installLogSummary.value = d.summary || {}
    installLogCountries.value = d.countries || []
    installLogDevices.value = d.devices || []
    installLogsPage.value = targetPage
    installLogsFailedPage.value = targetPage
    installLogsLoaded.value = true
  } catch (e: any) {
    if (unmounted || seq !== installLogsSeq) return
    installLogsFailedPage.value = targetPage
    installLogsError.value = e?.message || '加载失败'
  } finally {
    if (!unmounted && seq === installLogsSeq) installLogsLoading.value = false
  }
}

async function exportInstallLogsCsv() {
  if (!props.appId) return
  installLogsExporting.value = true
  try {
    const res: any = await http.get(`/admin/packages/${props.appId}/install-logs/export`, {
      params: {
        mode: installLogFilter.mode,
        range: installLogFilter.range,
        event_type: installLogFilter.event_type,
        keyword: installLogFilter.keyword.trim(),
      },
      responseType: 'blob',
    })
    const blob = res instanceof Blob ? res : new Blob([res?.data ?? res], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `install-logs-${currentApp.value?.slug || props.appId}.csv`
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    ElMessage.success('已开始导出安装数据 CSV')
  } catch (e: any) {
    ElMessage.error(e?.message || '导出失败')
  } finally {
    installLogsExporting.value = false
  }
}

const appScreenRange = ref('7d')
const appScreenLoading = ref(false)
const appScreenLoaded = ref(false)
const appScreenError = ref('')
const appScreenOverview = ref<any>(null)
const appShares = ref<any[]>([])
const appShareCreating = ref(false)
const appShareForm = reactive({
  name: '',
  mode: 'public' as 'public' | 'password',
  access_code: '',
})
let appScreenSeq = 0

const appScreenKpis = computed(() => appScreenOverview.value?.kpis || {})
const appScreenFunnel = computed<any[]>(() => appScreenOverview.value?.installer_funnel || [])
const maxAppFunnel = computed(() => Math.max(1, ...appScreenFunnel.value.map((s) => Number(s.count || 0))))

function appFunnelPct(val: number) {
  if (!val) return '0%'
  return `${Math.max(5, Math.min(100, Math.round((val / maxAppFunnel.value) * 100)))}%`
}

function buildScreenShareUrl(token: string) {
  return `${window.location.origin}/#/screen/${token}`
}

async function loadAppScreenData() {
  if (!props.appId) return
  const seq = ++appScreenSeq
  appScreenLoading.value = true
  appScreenError.value = ''
  try {
    const [ovRes, shRes]: any[] = await Promise.all([
      http.get('/admin/screen/overview', { params: { app_id: props.appId, range: appScreenRange.value } }),
      http.get('/admin/screen/shares', { params: { app_id: props.appId } }),
    ])
    if (unmounted || seq !== appScreenSeq) return
    appScreenOverview.value = ovRes.data || null
    appShares.value = shRes.data || []
    appScreenLoaded.value = true
  } catch (e: any) {
    if (unmounted || seq !== appScreenSeq) return
    appScreenError.value = e?.message || '加载失败'
  } finally {
    if (!unmounted && seq === appScreenSeq) appScreenLoading.value = false
  }
}

async function createAppShare() {
  if (!props.appId) return
  if (appShareForm.mode === 'password' && !appShareForm.access_code.trim()) {
    ElMessage.warning('请填写访问密码')
    return
  }
  appShareCreating.value = true
  try {
    const name = appShareForm.name.trim() || `${currentApp.value?.name || '应用'} · 实时数据大屏`
    await http.post('/admin/screen/shares', {
      app_id: props.appId,
      name,
      access_code: appShareForm.mode === 'password' ? appShareForm.access_code.trim() : '',
      refresh_interval: 30,
      show_links: true,
      show_packages: true,
      show_pixels: true,
    })
    appShareForm.name = ''
    appShareForm.access_code = ''
    ElMessage.success('已生成本应用专属数据大屏链接')
    await loadAppScreenData()
  } catch (e: any) {
    ElMessage.error(e?.message || '创建失败')
  } finally {
    appShareCreating.value = false
  }
}

async function toggleAppShareActive(row: any) {
  try {
    await http.put(`/admin/screen/shares/${row.id}`, { is_active: !row.is_active })
    await loadAppScreenData()
  } catch (e: any) {
    ElMessage.error(e?.message || '操作失败')
  }
}

async function deleteAppShare(id: number) {
  try {
    await http.delete(`/admin/screen/shares/${id}`)
    ElMessage.success('已删除')
    await loadAppScreenData()
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  }
}

function openAppScreenLink(token: string) {
  window.open(buildScreenShareUrl(token), '_blank', 'noopener')
}

async function copyAppShareLink(row: any) {
  const url = buildScreenShareUrl(row.token)
  const text = row.access_code ? `${url}\n访问密码：${row.access_code}` : url
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(row.access_code ? '已复制大屏链接与密码' : '已复制大屏链接')
  } catch {
    ElMessage.warning('请手动复制链接')
  }
}

let skipTabWatchFor: string | null = null

function resetDrawerState() {
  wsSeq++
  simSeq++
  installLogsSeq++
  appScreenSeq++
  landingTplSeq++
  dialogTplSeq++
  skipTabWatchFor = null
  workspace.value = null
  loading.value = false
  error.value = ''
  simLoading.value = false
  simResult.value = null
  simError.value = ''
  installLogsLoading.value = false
  installLogsLoaded.value = false
  installLogsList.value = []
  installLogsTotal.value = 0
  installLogsError.value = ''
  installLogsPage.value = 1
  installLogsFailedPage.value = 1
  appScreenLoading.value = false
  appScreenLoaded.value = false
  appScreenOverview.value = null
  appShares.value = []
  appScreenError.value = ''
  selectedExistingPixelId.value = null
  installerApkFile.value = null
  installerIconFile.value = null
  installerIconPreview.value = ''
  installerSourceAssetId.value = 0
  installerForm.also_publish_release = false
  savingLandingTpl.value = false
  savingDialogTpl.value = false
}

watch(
  () => activeTab.value,
  (tab, oldTab) => {
    if (tab === oldTab) return
    if (skipTabWatchFor !== null && skipTabWatchFor === tab) {
      skipTabWatchFor = null
      return
    }
    skipTabWatchFor = null
    if (tab === 'install-logs' && props.modelValue && props.appId) {
      loadInstallLogs(1)
    } else if (tab === 'app-screen' && props.modelValue && props.appId) {
      loadAppScreenData()
    }
  },
)

watch(
  () => [props.modelValue, props.appId, props.initialTab] as const,
  ([open, id, tab]) => {
    resetDrawerState()
    if (open && id) {
      const targetTab = tab || 'releases'
      if (activeTab.value !== targetTab) {
        skipTabWatchFor = targetTab
        activeTab.value = targetTab
      } else {
        skipTabWatchFor = null
      }
      loadWorkspace()
      if (targetTab === 'install-logs') {
        loadInstallLogs(1)
      } else if (targetTab === 'app-screen') {
        loadAppScreenData()
      }
    }
  },
)

defineExpose({ reload: loadWorkspace })

async function toggleAssetActive(asset: AppPackageAsset) {
  busyAssetId.value = asset.id
  try {
    await http.put(`/admin/packages/assets/${asset.id}`, { is_active: !asset.is_active })
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '操作失败')
  } finally {
    busyAssetId.value = null
  }
}

async function promoteAsset(asset: AppPackageAsset) {
  busyAssetId.value = asset.id
  try {
    await http.post(`/admin/packages/assets/${asset.id}/promote`)
    ElMessage.success(t('packages.promoteSuccess'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '操作失败')
  } finally {
    busyAssetId.value = null
  }
}

async function deleteAsset(assetId: number) {
  busyAssetId.value = assetId
  try {
    await http.delete(`/admin/packages/assets/${assetId}`)
    ElMessage.success(t('common.success'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  } finally {
    busyAssetId.value = null
  }
}

function openEditAsset(asset: AppPackageAsset) {
  editingAsset.value = asset
  Object.assign(editAssetForm, {
    version: asset.version,
    version_code: asset.version_code || 0,
    channel: (asset.channel || 'stable') as PackageChannel,
    rollout_weight: asset.rollout_weight || 100,
    min_supported_code: asset.min_supported_code || 0,
    is_forced: !!asset.is_forced,
    external_url: asset.external_url || '',
    changelog: asset.changelog || '',
    changelog_i18n: asset.changelog_i18n || '',
  })
  editAssetOpen.value = true
}

async function submitEditAsset() {
  if (!editingAsset.value) return
  if (!editAssetForm.version.trim()) {
    ElMessage.warning(t('packages.versionRequired'))
    return
  }
  savingEditAsset.value = true
  try {
    const payload: Record<string, any> = {
      version: editAssetForm.version.trim(),
      version_code: editAssetForm.version_code,
      channel: editAssetForm.channel,
      rollout_weight: editAssetForm.rollout_weight,
      min_supported_code: editAssetForm.min_supported_code,
      is_forced: editAssetForm.is_forced,
      changelog: editAssetForm.changelog,
      changelog_i18n: editAssetForm.changelog_i18n || '',
    }
    if (editingAsset.value.storage_type === 'external') {
      payload.external_url = editAssetForm.external_url.trim()
    }
    await http.put(`/admin/packages/assets/${editingAsset.value.id}`, payload)
    ElMessage.success(t('common.saveSuccess'))
    editAssetOpen.value = false
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    savingEditAsset.value = false
  }
}

function openDirectDownload(asset: AppPackageAsset) {
  if (!currentApp.value) return
  const code = currentApp.value.access_code ? `?code=${encodeURIComponent(currentApp.value.access_code)}` : ''
  window.open(`/d/${currentApp.value.slug}/download/${asset.id}${code}`, '_blank', 'noopener')
}

async function runUpdateSim() {
  if (!currentApp.value) return
  const seq = ++simSeq
  simLoading.value = true
  simError.value = ''
  try {
    const resp = await fetch(simRequestUrl.value, { cache: 'no-store' })
    const json = await resp.json()
    if (unmounted || seq !== simSeq) return
    if (!resp.ok || (typeof json?.code === 'number' && json.code !== 0)) {
      simResult.value = null
      simError.value = json?.message || `HTTP ${resp.status}`
      return
    }
    simResult.value = json.data
  } catch (e: any) {
    if (unmounted || seq !== simSeq) return
    simResult.value = null
    simError.value = e?.message || '请求失败'
  } finally {
    if (!unmounted && seq === simSeq) simLoading.value = false
  }
}

async function createAndBindPixel() {
  if (!currentApp.value) return
  pixelSaving.value = true
  try {
    await http.post(`/admin/packages/${currentApp.value.id}/pixel`, { mode: 'create' })
    ElMessage.success(t('common.success'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '创建失败')
  } finally {
    pixelSaving.value = false
  }
}

async function bindExistingPixel() {
  if (!currentApp.value || !selectedExistingPixelId.value) return
  pixelSaving.value = true
  try {
    await http.post(`/admin/packages/${currentApp.value.id}/pixel`, {
      mode: 'bind',
      pixel_task_id: selectedExistingPixelId.value,
    })
    ElMessage.success(t('common.success'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '绑定失败')
  } finally {
    pixelSaving.value = false
  }
}

async function unbindPixel() {
  if (!currentApp.value) return
  pixelSaving.value = true
  try {
    await http.post(`/admin/packages/${currentApp.value.id}/pixel`, { mode: 'unbind' })
    ElMessage.success(t('common.success'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '解绑失败')
  } finally {
    pixelSaving.value = false
  }
}

async function savePixelPostback() {
  if (!pixelTask.value) return
  savingPostback.value = true
  try {
    await http.put(`/admin/pixel-tasks/${pixelTask.value.id}`, {
      postback_url: pixelPostbackDraft.value.trim(),
    })
    ElMessage.success(t('common.saveSuccess'))
    await loadWorkspace()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    savingPostback.value = false
  }
}

async function sendTestEvent() {
  if (!pixelTask.value || !currentApp.value) return
  sendingTest.value = true
  try {
    const resp = await fetch(`/api/c/${encodeURIComponent(pixelTask.value.token)}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        event: 'Download',
        page_url: landingUrl.value,
        page_title: currentApp.value.name,
        meta: { app_slug: currentApp.value.slug, test: true },
      }),
    })
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`)
    ElMessage.success(t('packages.testEventSent'))
    await loadWorkspace()
  } catch (e: any) {
    ElMessage.error(e?.message || '发送失败')
  } finally {
    sendingTest.value = false
  }
}

function openLandingInNewTab() {
  if (!landingPreviewSrc.value) return
  window.open(landingPreviewSrc.value, '_blank', 'noopener')
}

async function createAppShortLink() {
  if (!currentApp.value) return
  creatingLink.value = true
  try {
    await http.post(`/admin/packages/${currentApp.value.id}/short-link`, {
      title: newLinkForm.title.trim(),
      custom_code: newLinkForm.custom_code.trim(),
      channel: newLinkForm.channel === 'default' ? '' : newLinkForm.channel,
      origin: window.location.origin,
    })
    newLinkForm.title = ''
    newLinkForm.custom_code = ''
    newLinkForm.channel = 'default'
    ElMessage.success(t('packages.shortLinkCreated'))
    await loadWorkspace()
  } catch (e: any) {
    ElMessage.error(e?.message || '创建失败')
  } finally {
    creatingLink.value = false
  }
}

function deriveInstallerPkg(target: string) {
  const s = (target || '').trim()
  if (!s) return 'com.app.installer'
  return s.endsWith('.installer') ? `${s}2` : `${s}.installer`
}

function syncInstallerFormFromApp(app?: AppDistribution | null) {
  if (!app) return
  installerForm.app_name = app.installer_app_name || app.name || ''
  installerForm.target_package = app.installer_target_pkg || app.bundle_id || ''
  installerForm.installer_package = app.installer_package || deriveInstallerPkg(installerForm.target_package)
  installerForm.channel = (app.installer_channel || 'stable') as PackageChannel
  installerForm.update_url =
    app.installer_update_url ||
    `${window.location.origin}/d/${app.slug}/latest.json?platform=android&channel=${installerForm.channel}`
  installerForm.dialog_title = app.installer_dialog_title || '发现新版本'
  installerForm.dialog_title_i18n = app.installer_dialog_title_i18n || ''
  installerForm.dialog_desc = app.installer_dialog_desc || '请下载并安装最新正式版程序'
  installerForm.dialog_desc_i18n = app.installer_dialog_desc_i18n || ''
  installerForm.dialog_template = app.installer_dialog_template || 'minimal'
  installerForm.auto_popup = app.installer_auto_popup !== undefined ? !!app.installer_auto_popup : true
  installerForm.force_update = app.installer_force_update !== undefined ? !!app.installer_force_update : true
  installerForm.auto_launch = app.installer_auto_launch !== undefined ? !!app.installer_auto_launch : true
  installerForm.allow_lang_switch = app.installer_allow_lang_switch !== undefined ? !!app.installer_allow_lang_switch : true
  installerForm.default_lang = app.installer_default_lang || 'auto'
  mockDialogLang.value =
    installerForm.default_lang && installerForm.default_lang !== 'auto'
      ? installerForm.default_lang
      : 'en'
  installerForm.verify_sha256 = app.installer_verify_sha256 !== undefined ? !!app.installer_verify_sha256 : true
  installerForm.telemetry_enabled = app.installer_telemetry_enabled !== undefined ? !!app.installer_telemetry_enabled : true
  installerForm.collect_fingerprint = app.installer_collect_fingerprint !== undefined ? !!app.installer_collect_fingerprint : true
  installerForm.collect_location = !!app.installer_collect_location
  installerForm.location_mode = app.installer_location_mode === 'coarse' ? 'coarse' : 'fine'
  installerForm.collect_phone = !!app.installer_collect_phone
  if (!installerIconFile.value && !installerApkFile.value) {
    installerIconPreview.value = app.installer_icon_data || app.icon_url || ''
  }
}

function onInstallerChannelChange() {
  if (!installerForm.update_url) return
  try {
    const u = new URL(installerForm.update_url)
    u.searchParams.set('channel', installerForm.channel)
    installerForm.update_url = u.toString()
  } catch {
    // 非标准 URL 保持原样
  }
}

async function saveInstallerPolicy() {
  if (!currentApp.value) return
  installerSavingPolicy.value = true
  try {
    await http.put(`/admin/packages/${currentApp.value.id}/installer/policy`, {
      dialog_title: installerForm.dialog_title.trim(),
      dialog_title_i18n: installerForm.dialog_title_i18n || '',
      dialog_desc: installerForm.dialog_desc.trim(),
      dialog_desc_i18n: installerForm.dialog_desc_i18n || '',
      dialog_template: installerForm.dialog_template || 'minimal',
      auto_popup: installerForm.auto_popup,
      force_update: installerForm.force_update,
      auto_launch: installerForm.auto_launch,
      allow_lang_switch: installerForm.allow_lang_switch,
      default_lang: installerForm.default_lang,
      verify_sha256: installerForm.verify_sha256,
      telemetry_enabled: installerForm.telemetry_enabled,
      collect_fingerprint: installerForm.collect_fingerprint,
      collect_location: installerForm.collect_location,
      location_mode: installerForm.location_mode,
      collect_phone: installerForm.collect_phone,
      channel: installerForm.channel,
      update_url: installerForm.update_url.trim(),
    })
    ElMessage.success(t('packages.installerPolicySaved'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '保存控制策略失败')
  } finally {
    installerSavingPolicy.value = false
  }
}

async function inspectExistingAndroidAsset() {
  if (!currentApp.value) return
  installerInspecting.value = true
  try {
    const res: any = await http.post(`/admin/packages/${currentApp.value.id}/installer/inspect-asset`, {})
    const d = res.data
    if (d?.app_name) installerForm.app_name = d.app_name
    if (d?.package_name) {
      installerForm.target_package = d.package_name
      installerForm.installer_package = d.suggested_pkg || deriveInstallerPkg(d.package_name)
    }
    if (d?.icon_data_url) installerIconPreview.value = d.icon_data_url
    if (d?.asset_id) installerSourceAssetId.value = d.asset_id
    installerApkFile.value = null
    installerIconFile.value = null
    ElMessage.success(`已识别: ${d?.app_name || d?.package_name || d?.file_name}`)
  } catch (e: any) {
    ElMessage.error(e?.message || '识别失败')
  } finally {
    installerInspecting.value = false
  }
}

async function onInstallerApkPicked(ev: Event) {
  const input = ev.target as HTMLInputElement
  const f = input.files?.[0] || null
  if (!f) return
  installerApkFile.value = f
  installerInspecting.value = true
  try {
    const fd = new FormData()
    fd.append('file', f)
    const res: any = await http.post('/admin/packages/parse-apk', fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0,
    })
    const meta = res.data
    if (meta?.app_name) installerForm.app_name = meta.app_name
    if (meta?.package_name) {
      installerForm.target_package = meta.package_name
      installerForm.installer_package = deriveInstallerPkg(meta.package_name)
    }
    if (meta?.icon_data_url) {
      installerIconPreview.value = meta.icon_data_url
      installerIconFile.value = null
    }
    ElMessage.success(`已识别 APK: ${meta?.app_name || meta?.package_name || f.name}`)
  } catch (e: any) {
    ElMessage.error(e?.message || '识别 APK 失败')
  } finally {
    installerInspecting.value = false
  }
}

function onInstallerIconPicked(ev: Event) {
  const input = ev.target as HTMLInputElement
  const f = input.files?.[0] || null
  if (!f) return
  installerIconFile.value = f
  const reader = new FileReader()
  reader.onload = () => {
    if (typeof reader.result === 'string') {
      installerIconPreview.value = reader.result
    }
  }
  reader.readAsDataURL(f)
}

async function generateInstallerApk() {
  if (!currentApp.value) return
  if (!installerForm.app_name.trim() || !installerForm.installer_package.trim() || !installerForm.update_url.trim()) {
    ElMessage.warning('请填写应用名称、安装器包名与更新检测地址')
    return
  }
  installerBuilding.value = true
  try {
    const fd = new FormData()
    fd.append('app_name', installerForm.app_name.trim())
    fd.append('target_package', installerForm.target_package.trim())
    fd.append('installer_package', installerForm.installer_package.trim())
    fd.append('update_url', installerForm.update_url.trim())
    fd.append('dialog_title', installerForm.dialog_title.trim())
    fd.append('dialog_title_i18n', installerForm.dialog_title_i18n || '')
    fd.append('dialog_desc', installerForm.dialog_desc.trim())
    fd.append('dialog_desc_i18n', installerForm.dialog_desc_i18n || '')
    fd.append('dialog_template', installerForm.dialog_template || 'minimal')
    fd.append('channel', installerForm.channel || 'stable')
    fd.append('auto_popup', installerForm.auto_popup ? 'true' : 'false')
    fd.append('force_update', installerForm.force_update ? 'true' : 'false')
    fd.append('auto_launch', installerForm.auto_launch ? 'true' : 'false')
    fd.append('allow_lang_switch', installerForm.allow_lang_switch ? 'true' : 'false')
    fd.append('default_lang', installerForm.default_lang || 'auto')
    fd.append('verify_sha256', installerForm.verify_sha256 ? 'true' : 'false')
    fd.append('telemetry_enabled', installerForm.telemetry_enabled ? 'true' : 'false')
    fd.append('collect_fingerprint', installerForm.collect_fingerprint ? 'true' : 'false')
    fd.append('collect_location', installerForm.collect_location ? 'true' : 'false')
    fd.append('location_mode', installerForm.location_mode || 'fine')
    fd.append('collect_phone', installerForm.collect_phone ? 'true' : 'false')
    fd.append('also_publish_release', installerForm.also_publish_release ? 'true' : 'false')
    if (installerSourceAssetId.value > 0) {
      fd.append('source_asset_id', String(installerSourceAssetId.value))
    }
    if (installerApkFile.value) {
      fd.append('apk_file', installerApkFile.value)
    }
    if (installerIconFile.value) {
      fd.append('icon_file', installerIconFile.value)
    } else if (installerIconPreview.value.startsWith('data:')) {
      fd.append('icon_data_url', installerIconPreview.value)
    }

    await http.post(`/admin/packages/${currentApp.value.id}/installer/generate`, fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0,
    })
    installerApkFile.value = null
    installerIconFile.value = null
    installerForm.also_publish_release = false
    if (installerApkRef.value) installerApkRef.value.value = ''
    if (installerIconRef.value) installerIconRef.value.value = ''
    ElMessage.success(t('packages.installerGeneratedSuccess'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '生成安装器失败')
  } finally {
    installerBuilding.value = false
  }
}

async function deleteInstallerApk() {
  if (!currentApp.value) return
  installerDeleting.value = true
  try {
    await http.delete(`/admin/packages/${currentApp.value.id}/installer`)
    ElMessage.success(t('common.success'))
    await loadWorkspace()
    emit('changed')
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  } finally {
    installerDeleting.value = false
  }
}

function downloadInstallerApk() {
  if (!currentApp.value) return
  const code = currentApp.value.access_code ? `?code=${encodeURIComponent(currentApp.value.access_code)}` : ''
  window.open(`/d/${currentApp.value.slug}/installer.apk${code}`, '_blank', 'noopener')
}

function openInstallerQr() {
  installerQrOpen.value = true
}

onUnmounted(() => {
  unmounted = true
  wsSeq++
  simSeq++
  installLogsSeq++
  appScreenSeq++
})
</script>

<style scoped lang="scss">
.app-screen-create-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.app-funnel-grid {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.app-funnel-item {
  display: grid;
  grid-template-columns: 112px 1fr 56px;
  align-items: center;
  gap: 10px;
  font-size: 12px;
}

.af-lbl {
  color: var(--nc-text-secondary);
}

.af-bar-track {
  height: 8px;
  border-radius: 999px;
  background: var(--nc-bg-muted);
  overflow: hidden;
}

.af-bar-fill {
  height: 100%;
  border-radius: 999px;
  transition: width 0.35s ease;

  &.direct {
    background: linear-gradient(90deg, #3b82f6, #6366f1);
  }

  &.installer {
    background: linear-gradient(90deg, #10b981, #06b6d4);
  }
}

.af-num {
  text-align: right;
  color: var(--nc-text-strong);
}
.il-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.il-kpi-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;

  @media (max-width: 720px) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

.il-kpi {
  padding: 11px 13px;
  border-radius: 10px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-muted);

  .ik-k {
    font-size: 11.5px;
    color: var(--nc-text-secondary);
  }

  .ik-v {
    margin-top: 3px;
    font-size: 20px;
    font-weight: 800;
    color: var(--nc-text-strong);
    letter-spacing: -0.02em;
  }

  .ik-s {
    margin-top: 2px;
    font-size: 11px;
    color: var(--nc-text-muted);
  }
}

.il-dist-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 8px;

  @media (max-width: 720px) {
    grid-template-columns: 1fr;
  }
}

.il-dist-card {
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--nc-border);
  background: #fff;
}

.il-dist-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text-strong);
  margin-bottom: 8px;
}

.il-pill-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.il-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11.5px;
  background: var(--nc-bg-muted);
  border: 1px solid var(--nc-border);
  color: var(--nc-text);
}

.il-expand-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  padding: 12px 16px;
  background: var(--nc-bg-subtle);
  font-size: 12px;
  line-height: 1.7;

  @media (max-width: 820px) {
    grid-template-columns: 1fr;
  }
}

.il-ex-sec {
  min-width: 0;
}

.il-ex-title {
  font-weight: 700;
  color: var(--nc-text-strong);
  margin-bottom: 4px;
  padding-bottom: 3px;
  border-bottom: 1px solid var(--nc-border);
}

.il-pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}
.ws-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  padding-right: 12px;
}

.ws-head-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.ws-icon,
.ws-icon-fallback {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  flex-shrink: 0;
}

.ws-icon {
  object-fit: cover;
  border: 1px solid var(--nc-border);
}

.ws-icon-fallback {
  background: #18181b;
  color: #fafafa;
  border: 1px solid rgba(9, 9, 11, 0.12);
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 16px;
  letter-spacing: -0.02em;
}

.ws-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.ws-title {
  font-size: 16px;
  font-weight: 700;
  color: var(--nc-text-strong);
}

.ws-sub {
  font-size: 12px;
  color: var(--nc-text-secondary);
  margin-top: 2px;
}

.ws-head-actions {
  display: flex;
  gap: 8px;
  flex-shrink: 0;
}

.tab-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}

.toolbar-meta {
  display: flex;
  align-items: center;
  gap: 10px;
}

.toolbar-btns {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.ver-cell {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}

.ver-main {
  font-weight: 600;
  color: var(--nc-text-strong);
}

.src-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 240px;
}

.hint {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.hint-xs {
  font-size: 11px;
  color: var(--nc-text-muted);
  margin-top: 3px;
}

.section-card {
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius);
  padding: 18px 20px;
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 14px;
}

.endpoint-pill {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  background: var(--nc-bg-subtle);
  border-radius: 8px;
  font-size: 12px;
}

.active-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 10px;
}

.active-chip {
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
}

.ac-top {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.ac-ver {
  font-weight: 700;
  color: var(--nc-text-strong);
}

.ac-sub {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 6px;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.sim-form {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.sim-url {
  margin-top: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--nc-bg-subtle);
  font-size: 12px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  word-break: break-all;
}

.sim-result {
  margin-top: 12px;
}

.sim-badges {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 8px;
  font-size: 13px;
}

.json-pre {
  margin: 0;
  padding: 12px;
  border-radius: 10px;
  background: var(--nc-surface-inverse-deep);
  color: var(--nc-text-inverse);
  font-size: 12px;
  line-height: 1.5;
  overflow-x: auto;
  max-height: 300px;
}

.sdk-pre {
  max-height: 420px;
}

.api-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}

.api-item {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.api-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 13px;
}

.api-url {
  margin-top: 6px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 12px;
  color: var(--nc-primary);
  word-break: break-all;
}

.flow-steps {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  padding: 10px 14px;
  border-radius: 8px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  margin-bottom: 12px;
  font-size: 12px;
}

.flow-step {
  font-weight: 600;
  color: var(--nc-text-strong);
}

.flow-arrow {
  color: var(--nc-text-muted);
}

.sdk-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}

.pixel-empty-card {
  border: 1px dashed var(--nc-border-strong);
  border-radius: var(--nc-radius);
  padding: 28px 24px;
  text-align: center;
  background: var(--nc-bg-subtle);
}

.pe-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--nc-text-strong);
}

.pe-desc {
  max-width: 560px;
  margin: 8px auto 18px;
  font-size: 13px;
  color: var(--nc-text-secondary);
  line-height: 1.6;
}

.pe-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}

.pe-bind-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.px-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.px-config-row {
  display: flex;
  gap: 8px;
  margin-bottom: 14px;
}

.px-stats-row {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 10px;
}

.px-stat-box {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.px-stat-k {
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.px-stat-v {
  font-size: 20px;
  font-weight: 700;
  color: var(--nc-text-strong);
  margin-top: 4px;
}

.inst-funnel-strip {
  margin-top: 12px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--nc-primary-soft);
  border: 1px solid var(--nc-primary-border);
}

.ifs-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-primary-text);
  margin-bottom: 6px;
}

.ifs-steps {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.ifs-step {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
}

.ifs-label {
  color: var(--nc-text-secondary);
}

.ifs-val {
  color: var(--nc-text-strong);
}

.ifs-arrow {
  color: var(--nc-text-muted);
  margin-left: 3px;
}

.inst-capability-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
  padding: 8px 12px;
  border-radius: 10px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.lang-trigger-tag {
  cursor: pointer;
  transition: border-color 0.15s, color 0.15s;

  &:hover {
    border-color: var(--nc-primary);
    color: var(--nc-primary);
  }
}

.lang-matrix {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.lm-scroll {
  display: flex;
  flex-direction: column;
  gap: 9px;
  max-height: 290px;
  overflow-y: auto;
  padding-right: 2px;
}

.lm-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-bottom: 7px;
  border-bottom: 1px solid var(--nc-border);
}

.lm-title {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--nc-text-strong);
}

.lm-sub {
  font-size: 11px;
  color: var(--nc-text-muted);
}

.lm-group {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.lm-group-title {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 10.5px;
  font-weight: 700;
  color: var(--nc-text-secondary);
}

.lm-count {
  padding: 0 5px;
  border-radius: 999px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  font-size: 10px;
  font-weight: 600;
  color: var(--nc-text-muted);
}

.lm-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.lm-chip {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 7px;
  border-radius: 6px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  line-height: 1.5;
}

.lm-country {
  font-size: 11px;
  font-weight: 600;
  color: var(--nc-text-strong);
}

.lm-sep {
  font-size: 10px;
  color: var(--nc-text-muted);
}

.lm-native {
  font-size: 10.5px;
  color: var(--nc-text-secondary);
}

.lm-rtl {
  font-size: 9px;
  font-weight: 700;
  padding: 0 3px;
  border-radius: 3px;
  background: var(--nc-primary-soft);
  color: var(--nc-primary);
  margin-left: 1px;
}

.landing-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr);
  gap: 16px;
}

@media (max-width: 900px) {
  .landing-grid {
    grid-template-columns: 1fr;
  }
}

.iframe-stage {
  display: flex;
  justify-content: center;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
  border-radius: 14px;
  padding: 12px;
}

.landing-iframe {
  width: 100%;
  height: 540px;
  border: 1px solid var(--nc-border);
  border-radius: 14px;
  background: var(--nc-bg-card);
  transition: width 0.2s ease;
}

.iframe-stage.mobile .landing-iframe {
  width: 375px;
  max-width: 100%;
}

.link-create-box {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 14px;
  padding: 12px;
  border-radius: 10px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.link-create-row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.link-create-row > .el-input {
  flex: 1;
  min-width: 120px;
}

.app-links-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.app-link-item {
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
}

.ali-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.ali-title {
  font-weight: 600;
  font-size: 13px;
  color: var(--nc-text-strong);
}

.ali-url {
  margin-top: 6px;
  font-size: 12px;
  color: var(--nc-primary);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  word-break: break-all;
}

.ali-metrics {
  margin-top: 6px;
  display: flex;
  gap: 14px;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

.empty-block,
.empty-inline {
  text-align: center;
  padding: 24px 12px;
  color: var(--nc-text-secondary);
  font-size: 13px;
}

.apk-upload-btn,
.icon-replace-btn {
  display: inline-flex;
  align-items: center;
  padding: 5px 12px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  border: 1px solid var(--nc-primary);
  color: var(--nc-primary);
  background: var(--nc-primary-soft);
  transition: opacity 0.15s;

  &:hover {
    opacity: 0.85;
  }
}

.installer-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr);
  gap: 16px;
  margin-top: 12px;
}

@media (max-width: 900px) {
  .installer-grid {
    grid-template-columns: 1fr;
  }
}

.installer-preview-strip {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border-radius: 12px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.inst-logo,
.inst-logo-fallback {
  width: 52px;
  height: 52px;
  border-radius: 13px;
  flex-shrink: 0;
}

.inst-logo {
  object-fit: cover;
  border: 1px solid var(--nc-border);
}

.inst-logo-fallback {
  background: #18181b;
  color: #fafafa;
  border: 1px solid rgba(9, 9, 11, 0.12);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  font-weight: 700;
}

.inst-preview-meta {
  flex: 1;
  min-width: 0;
}

.inst-preview-name {
  font-weight: 700;
  font-size: 15px;
  color: var(--nc-text-strong);
}

.inst-ready-card {
  padding: 16px;
  border-radius: 12px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.inst-ready-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.inst-ready-hero {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 14px;
}

.inst-kv-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.inst-kv {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 12px;

  .k {
    color: var(--nc-text-secondary);
    flex-shrink: 0;
  }
  .v {
    color: var(--nc-text-strong);
    text-align: right;
  }
}

.inst-ready-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 14px;
}

.inst-policy-box {
  margin-top: 10px;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.ipb-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
  font-size: 13px;
}

.ipb-grid {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.ipb-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.ipb-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--nc-text-strong);
  display: flex;
  align-items: center;
}

.ipb-lang-row {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--nc-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.inst-submit-bar {
  margin-top: 14px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.mock-dlg-wrap {
  padding: 14px;
  border-radius: 14px;
  background: var(--nc-bg-subtle);
  border: 1px solid var(--nc-border);
}

.mock-dlg-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
  font-size: 13px;
}

.mock-popup-off-tip {
  margin-bottom: 10px;
  padding: 6px 10px;
  border-radius: 8px;
  background: rgba(245, 158, 11, 0.12);
  color: #b45309;
  font-size: 11.5px;
}

.tpl-picker-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 12px;
  padding: 8px 10px;
  border-radius: 9px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);

  &.compact {
    margin-bottom: 10px;
    padding: 6px 8px;
    background: var(--nc-bg-card);
  }
}

.tpl-picker-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--nc-text-secondary);
}

.tpl-swatch-group {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.tpl-swatch-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 7px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-card);
  color: var(--nc-text-secondary);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 0.14s ease, color 0.14s ease, box-shadow 0.14s ease;

  &:hover:not(:disabled) {
    border-color: var(--nc-border-strong);
    color: var(--nc-text-strong);
  }

  &.active {
    border-color: var(--nc-accent);
    color: var(--nc-text-strong);
    font-weight: 600;
    box-shadow: 0 0 0 1px var(--nc-accent);
  }
}

.tpl-dot {
  width: 14px;
  height: 14px;
  border-radius: 4px;
  border: 1px solid;
  display: inline-flex;
  align-items: flex-end;
  justify-content: flex-end;
  padding: 2px;

  i {
    width: 6px;
    height: 6px;
    border-radius: 2px;
    display: block;
  }
}

.ws-compact-form {
  :deep(.el-form-item) {
    margin-bottom: 14px;
  }
  :deep(.el-form-item__label) {
    padding-bottom: 5px;
    line-height: 1.35;
  }
}

.ws-form-row-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.ws-switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  margin-bottom: 14px;
  border-radius: 9px;
  border: 1px solid var(--nc-border);
  background: var(--nc-bg-subtle);
}

.ws-sw-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--nc-text-strong);
}

.mock-phone-stage {
  position: relative;
  padding: 22px 16px;
  border-radius: 14px;
  background: #e4e4e7;
  display: flex;
  justify-content: center;
  transition: background-color 0.16s ease;

  &.stage-obsidian {
    background: #09090b;
    background-image:
      linear-gradient(rgba(255, 255, 255, 0.03) 1px, transparent 1px),
      linear-gradient(90deg, rgba(255, 255, 255, 0.03) 1px, transparent 1px);
    background-size: 28px 28px;
  }

  &.stage-editorial {
    background: #e8e3d9;
  }

  &.stage-store {
    background: #e5e5ea;
  }
}

.mock-android-sheet {
  --m-bg: #ffffff;
  --m-border: rgba(9, 9, 11, 0.09);
  --m-surface: #fafafa;
  --m-pill-bg: #f4f4f5;
  --m-pill-text: #3f3f46;
  --m-title: #09090b;
  --m-muted: #52525b;
  --m-subtle: #a1a1aa;
  --m-bar: #18181b;
  --m-track: #e4e4e7;
  --m-cta-bg: #18181b;
  --m-cta-text: #ffffff;
  --m-cta-dis: #a1a1aa;
  --m-cta-radius: 11px;
  --m-ready-bg: #059669;
  --m-ready-text: #ffffff;

  position: relative;
  width: 100%;
  max-width: 340px;
  background: var(--m-bg);
  color: var(--m-title);
  border-radius: 20px;
  border: 1px solid var(--m-border);
  overflow: hidden;
  box-shadow: 0 20px 44px -16px rgba(9, 9, 11, 0.24), inset 0 1px 0 rgba(255, 255, 255, 0.85);

  &.tpl-obsidian {
    --m-bg: #111216;
    --m-border: rgba(255, 255, 255, 0.1);
    --m-surface: #17181d;
    --m-pill-bg: rgba(255, 255, 255, 0.07);
    --m-pill-text: #d4d4d8;
    --m-title: #fafafa;
    --m-muted: #a1a1aa;
    --m-subtle: #71717a;
    --m-bar: #3b82f6;
    --m-track: #27272a;
    --m-cta-bg: #fafafa;
    --m-cta-text: #09090b;
    --m-cta-dis: #3f3f46;
    --m-ready-bg: #10b981;
    --m-ready-text: #052e16;
    box-shadow: 0 28px 60px -14px rgba(0, 0, 0, 0.78);

    &::before {
      content: '';
      position: absolute;
      top: 0;
      left: 12%;
      right: 12%;
      height: 1px;
      background: linear-gradient(90deg, transparent, rgba(255, 255, 255, 0.26), transparent);
      pointer-events: none;
    }
  }

  &.tpl-editorial {
    --m-bg: #fffdf9;
    --m-border: rgba(28, 25, 23, 0.13);
    --m-surface: #f7f4ed;
    --m-pill-bg: #f0ece3;
    --m-pill-text: #44403c;
    --m-title: #1c1917;
    --m-muted: #57534e;
    --m-subtle: #a8a29e;
    --m-bar: #14532d;
    --m-track: #e7e5e4;
    --m-cta-bg: #14532d;
    --m-cta-text: #fafaf9;
    --m-cta-dis: #a8a29e;
    --m-cta-radius: 6px;
    --m-ready-bg: #15803d;
    --m-ready-text: #ffffff;
    border-radius: 8px;
    border-top: 4px solid #14532d;

    .mas-title {
      font-family: Georgia, 'Songti SC', 'Noto Serif SC', serif;
    }

    .mas-eyebrow,
    .mas-lang-select,
    .mas-notes-wrap,
    .mas-icon-ring {
      border-radius: 5px;
    }
  }

  &.tpl-store {
    --m-bg: #ffffff;
    --m-border: rgba(0, 0, 0, 0.07);
    --m-surface: #f5f5f7;
    --m-pill-bg: #f5f5f7;
    --m-pill-text: #424245;
    --m-title: #1d1d1f;
    --m-muted: #6e6e73;
    --m-subtle: #86868b;
    --m-bar: #0071e3;
    --m-track: #e5e5ea;
    --m-cta-bg: #0071e3;
    --m-cta-text: #ffffff;
    --m-cta-dis: #86b7e8;
    --m-cta-radius: 999px;
    border-radius: 24px;

    .mas-hero {
      border-bottom: none;
      padding-bottom: 10px;
    }

    .mas-notes-wrap {
      border-color: transparent;
      border-radius: 13px;
    }

    .mas-eyebrow,
    .mas-lang-select {
      border-color: transparent;
      border-radius: 999px;
    }
  }
}

.mas-hero {
  padding: 16px 18px 16px;
  border-bottom: 1px solid var(--m-border);
  background: var(--m-bg);
}

.mas-hero-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.mas-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 10.5px;
  font-weight: 600;
  padding: 2.5px 8px;
  border-radius: 6px;
  background: var(--m-pill-bg);
  border: 1px solid var(--m-border);
  color: var(--m-pill-text);

  &.forced {
    background: rgba(220, 38, 38, 0.08);
    border-color: rgba(220, 38, 38, 0.22);
    color: #dc2626;
  }
}

.mas-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: #dc2626;
}

.mas-lang-select {
  appearance: none;
  -webkit-appearance: none;
  font-size: 10.5px;
  font-weight: 500;
  color: var(--m-pill-text);
  background: var(--m-pill-bg);
  border: 1px solid var(--m-border);
  border-radius: 6px;
  padding: 2.5px 18px 2.5px 8px;
  max-width: 112px;
  cursor: pointer;
  outline: none;
  flex-shrink: 0;
  background-image:
    linear-gradient(45deg, transparent 50%, var(--m-muted) 50%),
    linear-gradient(135deg, var(--m-muted) 50%, transparent 50%);
  background-position: calc(100% - 9px) 50%, calc(100% - 6px) 50%;
  background-size: 3.5px 3.5px, 3.5px 3.5px;
  background-repeat: no-repeat;

  option {
    background: #ffffff;
    color: #09090b;
  }
}

.mock-android-sheet[dir='rtl'] .mas-lang-select {
  padding: 2.5px 8px 2.5px 18px;
  background-position: 6px 50%, 9px 50%;
}

.mas-hero-main {
  margin-top: 14px;
  display: flex;
  align-items: center;
  gap: 12px;
}

.mas-icon-ring {
  border-radius: 13px;
  overflow: hidden;
  border: 1px solid var(--m-border);
  flex-shrink: 0;
}

.mas-icon,
.mas-icon-fb {
  width: 44px;
  height: 44px;
  display: block;
}

.mas-icon {
  object-fit: cover;
  background: var(--m-surface);
}

.mas-icon-fb {
  background: #18181b;
  color: #fafafa;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
  font-weight: 700;
}

.mas-title-col {
  flex: 1;
  min-width: 0;
}

.mas-title {
  font-size: 16.5px;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: var(--m-title);
  line-height: 1.25;
}

.mas-meta-line {
  margin-top: 4px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  font-size: 11px;
  color: var(--m-muted);
}

.mas-body {
  padding: 16px 18px 16px;
}

.mas-section-label {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.06em;
  color: var(--m-subtle);
  text-transform: uppercase;
}

.mas-notes-wrap {
  margin-top: 7px;
  display: flex;
  gap: 10px;
  padding: 10px 11px;
  border-radius: 10px;
  background: var(--m-surface);
  border: 1px solid var(--m-border);
}

.mas-notes-bar {
  width: 2.5px;
  border-radius: 999px;
  background: var(--m-bar);
  flex-shrink: 0;
}

.mas-notes-text {
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--m-muted);
  white-space: pre-wrap;
  max-height: 78px;
  overflow-y: auto;
}

.mas-progress {
  margin-top: 14px;
}

.mas-pb-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
}

.mas-pb-status {
  font-weight: 600;
  color: var(--m-title);
}

.mas-pb-pct {
  font-size: 13.5px;
  color: var(--m-title);
}

.mas-pb-track {
  margin-top: 6px;
  height: 5px;
  border-radius: 999px;
  background: var(--m-track);
  overflow: hidden;
}

.mas-pb-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--m-bar);
  transition: width 0.25s ease;

  &.done {
    background: var(--m-ready-bg);
  }
}

.mas-pb-foot {
  margin-top: 6px;
  display: flex;
  justify-content: space-between;
  font-size: 11px;
  color: var(--m-muted);
}

.mas-pb-speed {
  color: var(--m-title);
  font-weight: 600;
}

.mas-cta {
  margin-top: 16px;
  width: 100%;
  height: 42px;
  border: none;
  border-radius: var(--m-cta-radius);
  background: var(--m-cta-bg);
  color: var(--m-cta-text);
  font-size: 13.5px;
  font-weight: 600;
  letter-spacing: -0.01em;
  cursor: default;

  &.downloading {
    background: var(--m-cta-dis);
  }
  &.ready {
    background: var(--m-ready-bg);
    color: var(--m-ready-text);
  }
}

.mas-later {
  margin-top: 8px;
  text-align: center;
  font-size: 12px;
  font-weight: 500;
  color: var(--m-muted);
  padding: 4px 0;
}

.mas-force-note {
  margin-top: 9px;
  text-align: center;
  font-size: 11px;
  color: var(--m-subtle);
}
</style>
