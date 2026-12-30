<template>
  <div class="page-container">
    <PageHero
      :title="t('cloak.title')"
      subtitle="按地域、运营商、IP 类型、爬虫与设备条件精准识别审核流量与真实用户"
      :badge="`${store.groups.length} ${t('cloak.groups')}`"
      :icon="Umbrella"
      accent="rose"
    >
      <template #actions>
        <el-button plain :icon="Search" @click="openSimulator">
          {{ t('cloak.simulatorBtn') }}
        </el-button>
        <el-button type="primary" :icon="Plus" @click="openCreateGroupDialog">
          {{ t('cloak.createGroup') }}
        </el-button>
      </template>
    </PageHero>

    <!-- 斗篷 2.0 命中与拦截实时看板 -->
    <div class="card cloak-analytics-bar" v-loading="store.analyticsLoading">
      <div class="ca-head">
        <div class="ca-title">
          <strong>{{ t('cloak.analyticsTitle') }}</strong>
          <span class="ca-sub">{{ t('cloak.analyticsSub') }}</span>
        </div>
        <div class="ca-controls">
          <el-radio-group :model-value="store.analyticsRange" size="small" @change="(v: any) => store.loadAnalytics(v)">
            <el-radio-button value="24h">{{ t('cloak.range24h') }}</el-radio-button>
            <el-radio-button value="7d">{{ t('cloak.range7d') }}</el-radio-button>
            <el-radio-button value="30d">{{ t('cloak.range30d') }}</el-radio-button>
            <el-radio-button value="all">{{ t('cloak.rangeAll') }}</el-radio-button>
          </el-radio-group>
        </div>
      </div>

      <div v-if="store.analyticsError" class="error-retry-bar" role="alert" style="margin-top: 10px">
        <span>{{ store.analyticsError }}</span>
        <el-button size="small" type="danger" plain @click="store.loadAnalytics()">{{ t('common.retry') }}</el-button>
      </div>

      <div v-else-if="store.analytics" class="ca-metrics">
        <div class="ca-stat">
          <span class="ca-k">{{ t('cloak.analyticsTotalClicks') }}</span>
          <strong class="ca-v tabular-nums">{{ Number(store.analytics.total_clicks || 0).toLocaleString() }}</strong>
        </div>
        <div class="ca-stat">
          <span class="ca-k">{{ t('cloak.analyticsPassedClicks') }}</span>
          <strong class="ca-v tabular-nums green">{{ Number(store.analytics.passed_clicks || 0).toLocaleString() }}</strong>
        </div>
        <div class="ca-stat">
          <span class="ca-k">{{ t('cloak.analyticsCloakedClicks') }}</span>
          <strong class="ca-v tabular-nums rose">{{ Number(store.analytics.cloaked_clicks || 0).toLocaleString() }}</strong>
        </div>
        <div class="ca-stat">
          <span class="ca-k">{{ t('cloak.analyticsInterceptRate') }}</span>
          <strong class="ca-v tabular-nums">{{ Number(store.analytics.intercept_rate || 0).toFixed(2) }}%</strong>
        </div>
        <div v-if="(store.analytics.top_rules || []).length > 0" class="ca-top-pills">
          <span class="ca-k">{{ t('cloak.topRulesLabel') }}</span>
          <el-tag
            v-for="tr in store.analytics.top_rules.slice(0, 4)"
            :key="tr.rule_id"
            size="small"
            effect="plain"
            :type="tr.is_intercept === false ? 'success' : 'danger'"
          >
            {{ tr.rule_name || `#${tr.rule_id}` }} · {{ Number(tr.hits || 0).toLocaleString() }}
          </el-tag>
        </div>
      </div>
    </div>

    <div class="card hint-card">
      {{ t('cloak.rootHint') }}
    </div>

    <div class="layout" v-loading="store.loading">
      <!-- Left: groups -->
      <div class="groups-pane card">
        <div class="pane-head">
          <span>{{ t('cloak.groupList') }}</span>
        </div>

        <div v-if="store.groups.length === 0" class="empty-state">
          {{ t('cloak.emptyGroups') }}
        </div>

        <div v-else class="groups-list">
          <div
            v-for="g in store.groups"
            :key="g.id"
            class="group-item"
            :class="{ active: store.currentGroupId === g.id, inactive: !g.isActive }"
            @click="store.selectGroup(g.id)"
          >
            <span class="dot" :style="{ background: g.color || '#94a3b8' }" />
            <div class="info">
              <div class="name-row">
                <span class="name">{{ g.name }}</span>
                <el-tag v-if="g.isGlobal" type="warning" size="small" round>
                  {{ t('cloak.global') }}
                </el-tag>
              </div>
              <div class="meta">
                {{ g.ruleCount }} {{ t('cloak.rules') }} · {{ g.linkCount }} {{ t('cloak.links') }} · P{{ g.priority }}
              </div>
            </div>
            <el-switch
              :model-value="g.isActive"
              size="small"
              @click.stop
              @change="store.toggleGroup(g.id)"
            />
          </div>
        </div>
      </div>

      <!-- Right: rules in current group -->
      <div class="rules-pane card">
        <div v-if="!store.currentGroup" class="empty-state big">
          {{ t('cloak.selectGroupHint') }}
        </div>

        <template v-else>
          <div class="pane-head group-head">
            <div class="group-title">
              <span class="dot" :style="{ background: store.currentGroup.color || '#94a3b8' }" />
              <span class="name">{{ store.currentGroup.name }}</span>
              <el-tag v-if="store.currentGroup.isGlobal" type="warning" size="small" round>
                {{ t('cloak.global') }}
              </el-tag>
            </div>
            <div class="group-actions">
              <el-button :icon="Edit" size="small" @click="openEditGroupDialog(store.currentGroup)">
                {{ t('cloak.editGroup') }}
              </el-button>
              <el-popconfirm
                :title="t('cloak.deleteGroupConfirm', { name: store.currentGroup.name })"
                @confirm="store.deleteGroup(store.currentGroup!.id)"
              >
                <template #reference>
                  <el-button :icon="Delete" size="small" type="danger" plain>
                    {{ t('common.delete') }}
                  </el-button>
                </template>
              </el-popconfirm>
              <el-button type="primary" :icon="Plus" size="small" @click="openCreateRuleDialog">
                {{ t('cloak.addRule') }}
              </el-button>
            </div>
          </div>

          <div v-if="store.currentGroup.description" class="group-desc">
            {{ store.currentGroup.description }}
          </div>

          <!-- Presets shortcut -->
          <div class="presets-row">
            <div
              v-for="preset in presets"
              :key="preset.name"
              class="preset-card"
              @click="applyPreset(preset)"
            >
              <el-icon :size="16"><Lock /></el-icon>
              <div>
                <div class="preset-name">{{ preset.name }}</div>
                <div class="preset-desc">{{ preset.description }}</div>
              </div>
            </div>
          </div>

          <el-input
            v-model="store.searchKeyword"
            :placeholder="t('common.search')"
            :prefix-icon="Search"
            clearable
            style="width: 280px; margin-top: 12px"
          />

          <div v-if="store.filteredRules.length === 0" class="empty-state">
            {{ t('cloak.noRules') }}
          </div>

          <div v-else class="rules-grid">
            <div
              v-for="rule in store.filteredRules"
              :key="rule.id"
              class="rule-card"
              :class="{ inactive: !rule.isActive }"
            >
              <div class="rule-top">
                <div class="rule-title-row">
                  <span class="rule-name">{{ rule.name }}</span>
                  <el-tag :type="rule.isActive ? 'success' : 'info'" size="small" round>
                    {{ rule.isActive ? t('cloak.active') : t('cloak.inactive') }}
                  </el-tag>
                </div>
                <span class="rule-priority">P{{ rule.priority }}</span>
              </div>

              <div class="conditions-section">
                <div v-for="cond in rule.conditions" :key="cond.id" class="condition-tag">
                  <span class="cond-type">{{ t(`cloak.conditionTypes.${cond.type}`) }}</span>
                  <span class="cond-op" :class="cond.operator">{{ t(`cloak.operators.${cond.operator}`) }}</span>
                  <span class="cond-values">{{ valuesText(cond.type, cond.values) }}</span>
                </div>
              </div>

              <div class="rule-bottom">
                <div class="action-badge" :class="rule.action">
                  {{ t(`cloak.actions.${rule.action}`) }}
                </div>
                <span class="match-count">{{ rule.matchCount.toLocaleString() }} {{ t('cloak.matchCount') }}</span>
              </div>

              <div class="rule-actions">
                <el-switch
                  :model-value="rule.isActive"
                  size="small"
                  @change="store.toggleRule(rule.id)"
                />
                <el-button :icon="Edit" size="small" text @click="openEditRuleDialog(rule)" />
                <el-popconfirm :title="t('cloak.deleteConfirm')" @confirm="store.deleteRule(rule.id)">
                  <template #reference>
                    <el-button :icon="Delete" size="small" text type="danger" />
                  </template>
                </el-popconfirm>
              </div>
            </div>
          </div>
        </template>
      </div>
    </div>

    <!-- Group dialog -->
    <el-dialog
      v-model="groupDialogVisible"
      :title="isGroupEdit ? t('cloak.editGroup') : t('cloak.createGroup')"
      width="520px"
      destroy-on-close
    >
      <el-form :model="groupForm" label-width="100px">
        <el-form-item :label="t('cloak.groupName')">
          <el-input v-model="groupForm.name" :placeholder="t('cloak.groupNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('cloak.description')">
          <el-input
            v-model="groupForm.description"
            type="textarea"
            :rows="2"
            :placeholder="t('cloak.groupDescPlaceholder')"
          />
        </el-form-item>
        <el-form-item :label="t('cloak.color')">
          <el-color-picker v-model="groupForm.color" />
        </el-form-item>
        <el-form-item :label="t('cloak.global')">
          <el-switch v-model="groupForm.isGlobal" />
          <span class="form-hint">{{ t('cloak.globalHint') }}</span>
        </el-form-item>
        <el-form-item :label="t('cloak.priority')">
          <el-input-number v-model="groupForm.priority" :min="1" :max="999" />
          <span class="form-hint">{{ t('cloak.priorityHint') }}</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="groupDialogVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="handleSaveGroup">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- Rule dialog -->
    <el-dialog
      v-model="ruleDialogVisible"
      :title="isRuleEdit ? t('cloak.editRule') : t('cloak.createRule')"
      width="720px"
      destroy-on-close
    >
      <!-- 实时翻译条:把当前规则用大白话讲一遍 -->
      <div class="live-preview" :class="actionMeta(ruleForm.action).variant">
        <div class="lp-icon">
          <el-icon :size="20"><component :is="actionMeta(ruleForm.action).icon" /></el-icon>
        </div>
        <div class="lp-text">
          <div class="lp-title">{{ t('cloak.previewTitle') }}</div>
          <div class="lp-body">
            <span>{{ t('cloak.previewWhen') }}</span>
            <strong v-if="ruleForm.conditions.length === 0" class="lp-warn">
              {{ t('cloak.previewNoConditions') }}
            </strong>
            <strong v-else class="lp-cond">{{ conditionsToText(ruleForm.conditions) }}</strong>
            <span>,</span>
            <strong class="lp-action">{{ actionToText(ruleForm) }}</strong>
          </div>
        </div>
      </div>

      <el-form :model="ruleForm" label-width="100px" style="margin-top: 16px">
        <el-form-item :label="t('cloak.ruleName')">
          <el-input v-model="ruleForm.name" :placeholder="t('cloak.ruleNamePlaceholder')" />
        </el-form-item>

        <el-form-item :label="t('cloak.priority')">
          <el-input-number v-model="ruleForm.priority" :min="1" :max="99" />
          <span class="form-hint">{{ t('cloak.rulePriorityHint') }}</span>
        </el-form-item>

        <!-- 视觉化 action 选择器 -->
        <el-form-item :label="t('cloak.action')">
          <div class="action-cards">
            <div
              v-for="opt in actionOptions"
              :key="opt.value"
              class="action-card"
              :class="[opt.variant, { active: ruleForm.action === opt.value }]"
              @click="ruleForm.action = opt.value"
            >
              <el-icon :size="18" class="ac-icon">
                <component :is="opt.icon" />
              </el-icon>
              <div class="ac-body">
                <div class="ac-name">{{ t(`cloak.actions.${opt.value}`) }}</div>
                <div class="ac-desc">{{ t(`cloak.actions.${opt.value}_desc`) }}</div>
              </div>
            </div>
          </div>
        </el-form-item>

        <!-- URL 字段:按 action 动态显示 -->
        <el-form-item v-if="ruleForm.action === 'show_safe'" :label="t('cloak.safePage')">
          <el-input v-model="ruleForm.safePageUrl" placeholder="https://example.com/safe" />
          <span class="form-hint">{{ t('cloak.safePageHint') }}</span>
        </el-form-item>

        <el-form-item v-if="ruleForm.action === 'redirect'" :label="t('cloak.targetUrl')">
          <el-input v-model="ruleForm.offerPageUrl" placeholder="https://example.com/destination" />
          <span class="form-hint">{{ t('cloak.targetUrlHint') }}</span>
        </el-form-item>

        <el-form-item :label="t('cloak.description')">
          <el-input
            v-model="ruleForm.description"
            type="textarea"
            :rows="2"
            :placeholder="t('cloak.ruleDescPlaceholder')"
          />
        </el-form-item>

        <el-divider>{{ t('cloak.conditions') }}</el-divider>

        <!-- AND-logic banner -->
        <div class="and-banner">
          <el-icon><InfoFilled /></el-icon>
          <span>{{ t('cloak.conditionsAndHint') }}</span>
        </div>

        <div v-if="ruleForm.conditions.length === 0" class="conditions-empty">
          {{ t('cloak.conditionsEmpty') }}
        </div>

        <div v-for="(cond, idx) in ruleForm.conditions" :key="idx" class="condition-form-row">
          <span class="cond-idx">{{ idx + 1 }}</span>
          <el-select
            v-model="cond.type"
            style="width: 130px"
            size="small"
            @change="onConditionTypeChange(cond)"
          >
            <el-option
              v-for="ct in conditionTypes"
              :key="ct"
              :value="ct"
              :label="t(`cloak.conditionTypes.${ct}`)"
            />
          </el-select>
          <el-select
            v-model="cond.operator"
            style="width: 108px"
            size="small"
            @change="onConditionOperatorChange(cond)"
          >
            <el-option
              v-for="op in getOperatorsForType(cond.type)"
              :key="op"
              :value="op"
              :label="t(`cloak.operators.${op}`)"
            />
          </el-select>

          <!-- 非 url_param 的 exists / missing 为一元空值判断，无需输入匹配值 -->
          <span v-if="isUnaryNoValue(cond)" class="cond-unary-hint">
            {{ t('cloak.condUnaryHint') }}
          </span>

          <!-- 国家:全球 ISO 库 + 国旗 + 中文名 -->
          <CountryMultiSelect
            v-else-if="cond.type === 'country'"
            v-model="cond.values"
            class="cond-values-grow"
          />

          <!-- 地区:级联选国家 → 该国所有州/省 -->
          <RegionMultiSelect
            v-else-if="cond.type === 'region'"
            v-model="cond.values"
            class="cond-values-grow"
          />

          <!-- 城市:级联国家 → 州 → 城市 -->
          <CityMultiSelect
            v-else-if="cond.type === 'city'"
            v-model="cond.values"
            class="cond-values-grow"
          />

          <!-- 运营商:从已分类的 ISP 数据库挑选(无数据时显示空状态引导) -->
          <IspConditionSelect
            v-else-if="cond.type === 'isp'"
            v-model="cond.values"
            class="cond-values-grow"
          />

          <!-- 设备型号:从已分类的设备指纹库挑选 -->
          <DeviceModelSelect
            v-else-if="cond.type === 'device_model'"
            v-model="cond.values"
            class="cond-values-grow"
          />

          <!-- 系统版本:按 OS 分组展示(Android 13/14/15 / iOS 17.0 / Windows 11 等) -->
          <OsVersionSelect
            v-else-if="cond.type === 'os_version'"
            v-model="cond.values"
            class="cond-values-grow"
          />

          <!-- 其它类型:维持原本的 enum 选择器 -->
          <el-select
            v-else
            v-model="cond.values"
            multiple
            filterable
            allow-create
            default-first-option
            style="flex: 1"
            size="small"
            :placeholder="t('cloak.valuesPlaceholder')"
          >
            <el-option
              v-for="v in getConditionOptions(cond.type)"
              :key="v"
              :label="valueLabel(cond.type, v)"
              :value="v"
            />
          </el-select>

          <el-button
            :icon="Delete"
            size="small"
            text
            type="danger"
            @click="ruleForm.conditions.splice(idx, 1)"
          />
        </div>
        <el-button :icon="Plus" size="small" text type="primary" @click="addConditionToForm">
          {{ t('cloak.addCondition') }}
        </el-button>
      </el-form>
      <template #footer>
        <el-button @click="ruleDialogVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="savingRule" @click="handleSaveRule">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <!-- 斗篷 2.0 实时调试沙箱抽屉（0 副作用） -->
    <el-drawer v-model="simDrawerOpen" :title="t('cloak.simulatorTitle')" size="620px" destroy-on-close @close="onSimulatorClose">
      <div class="sim-pane">
        <div class="hint-card" style="margin-bottom: 14px">{{ t('cloak.simulatorHint') }}</div>
        <el-form :model="simForm" label-position="top" size="small" class="sim-form-grid">
          <div class="sim-row-2">
            <el-form-item :label="t('cloak.simShortCodeLabel')">
              <el-input v-model="simForm.short_code" :placeholder="t('cloak.simShortCodePlaceholder')" clearable />
            </el-form-item>
            <el-form-item :label="t('cloak.simGroupLabel')">
              <el-select v-model="simForm.cloak_group_id" clearable :placeholder="t('cloak.simGroupPlaceholder')" style="width: 100%">
                <el-option v-for="g in store.groups" :key="g.id" :value="Number(g.id)" :label="`${g.name}${g.isGlobal ? t('cloak.simGroupGlobalTag') : ''}`" />
              </el-select>
            </el-form-item>
          </div>
          <div class="sim-row-3">
            <el-form-item :label="t('cloak.simIpLabel')">
              <el-input v-model="simForm.ip" placeholder="66.249.66.1" clearable />
            </el-form-item>
            <el-form-item :label="t('cloak.simCountryLabel')">
              <el-input v-model="simForm.country" :placeholder="t('cloak.simCountryPlaceholder')" clearable />
            </el-form-item>
            <el-form-item :label="t('cloak.simAsnLabel')">
              <el-input v-model="simForm.asn" placeholder="AS15169" clearable />
            </el-form-item>
          </div>
          <div class="sim-row-3">
            <el-form-item :label="t('cloak.simIpTypeLabel')">
              <el-select v-model="simForm.ip_type" clearable :placeholder="t('cloak.simIpTypePlaceholder')" style="width: 100%">
                <el-option v-for="it in conditionOptionMap.ip_type" :key="it" :value="it" :label="valueLabel('ip_type', it)" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('cloak.simPriceTierLabel')">
              <el-select v-model="simForm.device_price_tier" clearable :placeholder="t('cloak.simPriceTierPlaceholder')" style="width: 100%">
                <el-option v-for="pt in conditionOptionMap.device_price_tier" :key="pt" :value="pt" :label="valueLabel('device_price_tier', pt)" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('cloak.simUtcHourLabel')">
              <el-input-number v-model="simForm.utc_hour" :min="0" :max="23" style="width: 100%" />
            </el-form-item>
          </div>
          <el-form-item :label="t('cloak.simUaLabel')">
            <el-input v-model="simForm.user_agent" :placeholder="t('cloak.simUaPlaceholder')" clearable />
          </el-form-item>
          <el-form-item :label="t('cloak.simQueryLabel')">
            <el-input v-model="simForm.query_string" :placeholder="t('cloak.simQueryPlaceholder')" clearable />
          </el-form-item>
          <el-button type="primary" :loading="simRunning" @click="runSimulation" style="width: 100%">
            {{ t('cloak.simulatorRun') }}
          </el-button>
        </el-form>

        <div v-if="simError" class="error-retry-bar" role="alert" style="margin-top: 12px">
          <span>{{ simError }}</span>
        </div>

        <div v-if="simResult" class="sim-result-box">
          <el-alert
            v-if="simResult.short_code_found === false"
            type="warning"
            :closable="false"
            show-icon
            :title="t('cloak.simShortCodeNotFound', { code: simForm.short_code })"
          />
          <div class="sim-verdict" :class="simResult.result?.matched && simResult.result?.action !== 'show_offer' ? 'hit' : 'pass'">
            <div class="sv-head">
              <strong>
                {{
                  !simResult.result?.matched
                    ? t('cloak.simVerdictPass')
                    : simResult.result?.action === 'show_offer'
                      ? t('cloak.simVerdictOffer', { name: simResult.result.matched_rule_name })
                      : t('cloak.simVerdictHit', { name: simResult.result.matched_rule_name })
                }}
              </strong>
              <el-tag
                v-if="simResult.result?.matched"
                size="small"
                :type="simResult.result?.action === 'show_offer' ? 'success' : 'danger'"
                effect="dark"
              >
                {{ t(`cloak.actions.${simResult.result.action}`) }}
              </el-tag>
              <el-tag v-else size="small" type="success" effect="dark">{{ t('cloak.simPassTag') }}</el-tag>
            </div>
            <div v-if="simResult.result?.target_url" class="sv-url mono">→ {{ simResult.result.target_url }}</div>
          </div>

          <div class="sim-profile-pills">
            <span v-if="simResult.visitor?.country" class="sp-pill">{{ t('cloak.simLabelCountry') }}: {{ simResult.visitor.country }}</span>
            <span v-if="simResult.visitor?.asn" class="sp-pill mono">{{ simResult.visitor.asn }}</span>
            <span v-if="simResult.visitor?.ip_type" class="sp-pill">{{ t('cloak.simLabelIpType') }}: {{ valueLabel('ip_type', simResult.visitor.ip_type) }}</span>
            <span v-if="simResult.visitor?.device_model" class="sp-pill">{{ t('cloak.simLabelModel') }}: {{ simResult.visitor.device_model }}</span>
            <span v-if="simResult.visitor?.device_price_tier" class="sp-pill">{{ t('cloak.simLabelTier') }}: {{ valueLabel('device_price_tier', simResult.visitor.device_price_tier) }}</span>
            <span class="sp-pill mono">UTC {{ String(simResult.visitor?.utc_hour ?? 0).padStart(2, '0') }}:00</span>
          </div>

          <div v-if="(simResult.result?.evaluated || []).length > 0" class="sim-eval-list">
            <div
              v-for="ev in simResult.result.evaluated"
              :key="ev.rule_id"
              class="sim-eval-card"
              :class="{ matched: ev.matched && ev.action !== 'show_offer', 'matched-offer': ev.matched && ev.action === 'show_offer' }"
            >
              <div class="sec-head">
                <span><strong>{{ ev.group_name }}</strong> / {{ ev.rule_name }}</span>
                <el-tag
                  size="small"
                  :type="!ev.matched ? 'info' : ev.action === 'show_offer' ? 'success' : 'danger'"
                  effect="plain"
                >
                  {{ ev.matched ? t('cloak.simMatched') : t('cloak.simMissed') }}
                </el-tag>
              </div>
              <div v-for="(c, idx) in ev.conditions" :key="idx" class="sec-cond">
                <span :class="c.matched ? 'c-ok' : 'c-miss'">{{ c.matched ? '✓' : '✕' }}</span>
                <span>{{ t(`cloak.conditionTypes.${c.type}`) }} {{ t(`cloak.operators.${c.operator}`) }} [{{ (c.values || []).join(', ') }}]</span>
                <span class="c-actual mono">{{ t('cloak.simActual') }}: {{ c.actual_value || t('cloak.simEmpty') }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Plus, Search, Edit, Delete, Lock,
  Umbrella, CircleCheck, Promotion, CircleClose, InfoFilled,
} from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useCloakStore, CLOAK_PRESETS } from '@/admin/stores/cloak'
import { countryName, flagEmoji } from '@/admin/composables/useCountries'
import { cnProvinceName, cnCityName } from '@/admin/composables/cnLocalNames'
import PageHero from '@/admin/components/PageHero.vue'
import CountryMultiSelect from '@/admin/components/CountryMultiSelect.vue'
import RegionMultiSelect from '@/admin/components/RegionMultiSelect.vue'
import CityMultiSelect from '@/admin/components/CityMultiSelect.vue'
import IspConditionSelect from '@/admin/components/IspConditionSelect.vue'
import DeviceModelSelect from '@/admin/components/DeviceModelSelect.vue'
import OsVersionSelect from '@/admin/components/OsVersionSelect.vue'
import type { CloakGroup, CloakRule, CloakConditionType, CloakOperator, CloakAction, CloakPreset } from '@/types'

const { t, locale } = useI18n()
const store = useCloakStore()

onMounted(() => {
  store.loadGroups()
  store.loadAnalytics()
})

const presets = CLOAK_PRESETS

// === Action 元数据(图标 / 颜色 / 描述) ===
interface ActionMeta {
  value: CloakAction
  icon: any
  variant: 'safe' | 'offer' | 'redirect' | 'block'
}

const actionOptions: ActionMeta[] = [
  { value: 'show_safe', icon: Umbrella, variant: 'safe' },
  { value: 'show_offer', icon: CircleCheck, variant: 'offer' },
  { value: 'redirect', icon: Promotion, variant: 'redirect' },
  { value: 'block', icon: CircleClose, variant: 'block' },
]

function actionMeta(action: CloakAction | string): ActionMeta {
  return actionOptions.find((a) => a.value === action) || actionOptions[0]
}

// 把 conditions 数组拼成大白话
function conditionsToText(
  conditions: { type: string; operator: string; values: string[] }[],
): string {
  return conditions
    .filter((c) => (c.values && c.values.length > 0) || c.operator === 'exists' || c.operator === 'missing')
    .map((c) => {
      const typeName = t(`cloak.conditionTypes.${c.type}`)
      const op = t(`cloak.operators.${c.operator}`)
      const values = c.values?.length ? valuesText(c.type, c.values) : ''
      return `${typeName} ${op}${values ? ' ' + values : ''}`
    })
    .join(t('cloak.andJoin'))
}

// 把 action + 关联 URL 拼成大白话
function actionToText(form: typeof ruleForm): string {
  const action = form.action
  if (action === 'show_safe') {
    return form.safePageUrl
      ? `${t('cloak.previewActionSafe')} ${form.safePageUrl}`
      : t('cloak.previewActionSafeNoUrl')
  }
  if (action === 'show_offer') return t('cloak.previewActionOffer')
  if (action === 'redirect') {
    return form.offerPageUrl
      ? `${t('cloak.previewActionRedirect')} ${form.offerPageUrl}`
      : t('cloak.previewActionRedirectNoUrl')
  }
  if (action === 'block') return t('cloak.previewActionBlock')
  return ''
}

const conditionTypes: CloakConditionType[] = [
  'country', 'region', 'city',
  'isp', 'asn', 'ip_type', 'ip_cidr',
  'browser', 'device', 'device_brand', 'device_model', 'device_price_tier', 'os', 'os_version',
  'crawler', 'url_param', 'schedule_hour', 'user_agent', 'language', 'referer',
]
const conditionOptionMap: Record<string, string[]> = {
  country: ['CN', 'US', 'JP', 'DE', 'GB', 'KR', 'FR', 'CA', 'AU', 'SG', 'HK', 'TW', 'IN', 'BR'],
  region: [],
  isp: [],
  asn: ['AS15169', 'AS32934', 'AS16509', 'AS8075', 'AS14061', 'AS13335', 'AS20940'],
  ip_type: ['residential', 'mobile', 'hosting', 'business', 'vpn', 'proxy'],
  ip_cidr: ['66.249.64.0/19', '157.240.0.0/16'],
  browser: ['Chrome', 'Firefox', 'Safari', 'Edge', 'Opera'],
  device: ['mobile', 'desktop', 'tablet', 'bot'],
  device_brand: [
    'Apple', 'Samsung', 'vivo', 'Xiaomi', 'OPPO', 'OnePlus', 'realme',
    'Motorola', 'Google', 'Nothing', 'TECNO', 'Infinix', 'HONOR', 'Huawei',
    'HMD Global', 'Lava', 'Lenovo', 'itel', 'AIPLUS', 'ASUS', 'Sony',
  ],
  device_price_tier: ['ultra', 'flagship', 'upper_mid', 'mid', 'entry'],
  crawler: ['googlebot', 'bingbot', 'facebookbot', 'twitterbot', 'other'],
  os: ['Windows', 'macOS', 'iOS', 'Android', 'Linux'],
  url_param: ['gclid', 'fbclid', 'ttclid', 'utm_source', 'utm_campaign', 'wbraid', 'gbraid'],
  schedule_hour: ['00-06', '09-18', '18-23', '22-06'],
  user_agent: ['HeadlessChrome', 'Playwright', 'Selenium', 'AdsBot', 'facebookexternalhit'],
  language: ['zh-CN', 'en', 'ja', 'ko', 'de', 'fr', 'es', 'pt'],
  referer: [],
}

function getOperatorsForType(type: string): CloakOperator[] {
  switch (type) {
    case 'ip_cidr':
      return ['cidr', 'exclude']
    case 'schedule_hour':
      return ['include', 'exclude']
    case 'url_param':
      return ['exists', 'missing', 'include', 'exclude', 'exact', 'regex']
    case 'device_price_tier':
    case 'asn':
      return ['exact', 'include', 'exclude']
    default:
      return ['include', 'exclude', 'exact', 'regex', 'exists', 'missing']
  }
}
function getConditionOptions(type: string) {
  return conditionOptionMap[type] || []
}

// 根据条件类型 + 原始值返回本地化标签
// - country: 走 i18n-iso-countries(全球 250 国 + 国旗)
// - region/city: zh locale 下尝试中文化(尽力 best-effort,失败回退原值)
// - 其它: 走静态 i18n key,缺失则回退原值
function valueLabel(type: string, value: string): string {
  if (type === 'country') {
    const lang = locale.value.startsWith('zh') ? 'zh' : 'en'
    const name = countryName(value, lang)
    return `${flagEmoji(value)} ${name}`
  }
  if (type === 'region' && locale.value.startsWith('zh')) {
    const cn = cnProvinceName(value)
    if (cn) return cn
  }
  if (type === 'city' && locale.value.startsWith('zh')) {
    const cn = cnCityName(value)
    if (cn) return cn
  }
  const key = `cloak.values.${type}.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

function valuesText(type: string, values: string[]): string {
  return values.map((v) => valueLabel(type, v)).join(' / ')
}

// 切换条件类型时清空原值并自动匹配最合适默认操作符
function onConditionTypeChange(cond: { type: string; operator: CloakOperator; values: string[] }) {
  cond.values = []
  if (cond.type === 'ip_cidr') cond.operator = 'cidr'
  else if (cond.type === 'url_param') cond.operator = 'missing'
  else if (cond.type === 'device_price_tier') cond.operator = 'exact'
  else cond.operator = 'include'
}

// 非 url_param 的 exists / missing 为一元空值判断，无需输入 values
function isUnaryNoValue(cond: { type: string; operator: string }): boolean {
  return cond.type !== 'url_param' && (cond.operator === 'exists' || cond.operator === 'missing')
}

function onConditionOperatorChange(cond: { type: string; operator: CloakOperator; values: string[] }) {
  if (isUnaryNoValue(cond)) {
    cond.values = []
  }
}

// === Group dialog ===
const groupDialogVisible = ref(false)
const isGroupEdit = ref(false)
const groupEditId = ref<string | null>(null)

const groupForm = reactive({
  name: '',
  description: '',
  color: '#3b82f6',
  isGlobal: false,
  priority: 100,
})

function resetGroupForm() {
  groupForm.name = ''
  groupForm.description = ''
  groupForm.color = '#3b82f6'
  groupForm.isGlobal = false
  groupForm.priority = 100
}

function openCreateGroupDialog() {
  resetGroupForm()
  isGroupEdit.value = false
  groupEditId.value = null
  groupDialogVisible.value = true
}

function openEditGroupDialog(g: CloakGroup) {
  isGroupEdit.value = true
  groupEditId.value = g.id
  groupForm.name = g.name
  groupForm.description = g.description
  groupForm.color = g.color || '#3b82f6'
  groupForm.isGlobal = g.isGlobal
  groupForm.priority = g.priority
  groupDialogVisible.value = true
}

async function handleSaveGroup() {
  if (!groupForm.name.trim()) {
    ElMessage.warning(t('cloak.groupNameRequired'))
    return
  }
  if (isGroupEdit.value && groupEditId.value) {
    await store.updateGroup(groupEditId.value, { ...groupForm })
  } else {
    await store.createGroup({ ...groupForm })
  }
  groupDialogVisible.value = false
}

// === Rule dialog ===
const ruleDialogVisible = ref(false)
const isRuleEdit = ref(false)
const ruleEditId = ref<string | null>(null)

const ruleForm = reactive({
  name: '',
  priority: 1,
  action: 'show_safe' as CloakAction,
  safePageUrl: '',
  offerPageUrl: '',
  description: '',
  conditions: [] as {
    id?: string
    type: CloakConditionType
    operator: CloakOperator
    values: string[]
  }[],
})

function resetRuleForm() {
  ruleForm.name = ''
  ruleForm.priority = 1
  ruleForm.action = 'show_safe'
  ruleForm.safePageUrl = ''
  ruleForm.offerPageUrl = ''
  ruleForm.description = ''
  ruleForm.conditions = []
}

function openCreateRuleDialog() {
  if (!store.currentGroup) {
    ElMessage.warning(t('cloak.selectGroupFirst'))
    return
  }
  resetRuleForm()
  isRuleEdit.value = false
  ruleEditId.value = null
  ruleDialogVisible.value = true
}

function openEditRuleDialog(rule: CloakRule) {
  isRuleEdit.value = true
  ruleEditId.value = rule.id
  ruleForm.name = rule.name
  ruleForm.priority = rule.priority
  ruleForm.action = rule.action
  ruleForm.safePageUrl = rule.safePageUrl
  ruleForm.offerPageUrl = rule.offerPageUrl
  ruleForm.description = rule.description
  ruleForm.conditions = rule.conditions.map((c) => ({
    id: c.id,
    type: c.type,
    operator: c.operator,
    values: [...c.values],
  }))
  ruleDialogVisible.value = true
}

function addConditionToForm() {
  ruleForm.conditions.push({ type: 'country', operator: 'include', values: [] })
}

function applyPreset(preset: CloakPreset) {
  if (!store.currentGroup) {
    ElMessage.warning(t('cloak.selectGroupFirst'))
    return
  }
  resetRuleForm()
  ruleForm.name = preset.name
  ruleForm.description = preset.description
  ruleForm.conditions = preset.conditions.map((c) => ({
    type: c.type,
    operator: c.operator,
    values: [...c.values],
  }))
  if (preset.action) ruleForm.action = preset.action
  if (preset.safePageUrl) ruleForm.safePageUrl = preset.safePageUrl
  if (preset.offerPageUrl) ruleForm.offerPageUrl = preset.offerPageUrl
  isRuleEdit.value = false
  ruleEditId.value = null
  ruleDialogVisible.value = true
}

const savingRule = ref(false)
async function handleSaveRule() {
  if (!store.currentGroup) return
  if (!ruleForm.name.trim()) {
    ElMessage.warning(t('cloak.ruleNameRequired'))
    return
  }
  if (ruleForm.conditions.length === 0) {
    ElMessage.warning(t('cloak.conditionsRequired'))
    return
  }
  const normalizedConditions = []
  for (const c of ruleForm.conditions) {
    const unary = isUnaryNoValue(c)
    const vals = unary ? [] : (c.values || []).map((v) => String(v).trim()).filter(Boolean)
    if (!unary && vals.length === 0) {
      ElMessage.warning(t('cloak.condValuesRequired'))
      return
    }
    normalizedConditions.push({
      id: c.id || '',
      type: c.type,
      operator: c.operator,
      values: vals,
    })
  }
  const payload: Partial<CloakRule> = {
    name: ruleForm.name.trim(),
    priority: ruleForm.priority,
    action: ruleForm.action,
    safePageUrl: ruleForm.safePageUrl,
    offerPageUrl: ruleForm.offerPageUrl,
    description: ruleForm.description,
    conditions: normalizedConditions,
  }
  savingRule.value = true
  try {
    const ok = isRuleEdit.value && ruleEditId.value
      ? await store.updateRule(ruleEditId.value, payload)
      : await store.createRule(store.currentGroup.id, payload)
    if (ok) {
      ruleDialogVisible.value = false
    }
  } finally {
    savingRule.value = false
  }
}

// === Cloak 2.0 调试沙箱 ===
const simDrawerOpen = ref(false)
const simRunning = ref(false)
const simError = ref('')
const simResult = ref<any>(null)
let simSeq = 0
const simForm = reactive({
  short_code: '',
  cloak_group_id: undefined as number | undefined,
  ip: '8.8.8.8',
  country: '',
  asn: '',
  ip_type: '',
  device_price_tier: '',
  user_agent: 'Mozilla/5.0 (Linux; Android 13; SM-S918B) AppleWebKit/537.36 Mobile Safari/537.36',
  query_string: '',
  utc_hour: new Date().getUTCHours(),
})

function openSimulator() {
  simSeq++
  simRunning.value = false
  simForm.cloak_group_id = store.currentGroupId ? Number(store.currentGroupId) : undefined
  simError.value = ''
  simResult.value = null
  simDrawerOpen.value = true
}

function onSimulatorClose() {
  simSeq++
  simRunning.value = false
}

async function runSimulation() {
  const seq = ++simSeq
  simRunning.value = true
  simError.value = ''
  try {
    const data = await store.simulate({ ...simForm })
    if (seq !== simSeq) return
    simResult.value = data
  } catch (e: any) {
    if (seq !== simSeq) return
    simError.value = e?.message || t('cloak.simFailed')
  } finally {
    if (seq === simSeq) simRunning.value = false
  }
}
</script>

<style scoped lang="scss">
.cloak-analytics-bar {
  margin-bottom: 16px;
  padding: 14px 16px;
}
.ca-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.ca-title {
  display: flex;
  align-items: baseline;
  gap: 10px;
  flex-wrap: wrap;
}
.ca-sub { font-size: 12px; color: var(--nc-text-secondary); }
.ca-metrics {
  display: flex;
  align-items: center;
  gap: 24px;
  flex-wrap: wrap;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--el-border-color-lighter);
}
.ca-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  .ca-k { font-size: 11.5px; color: var(--nc-text-secondary); }
  .ca-v {
    font-size: 18px;
    font-weight: 700;
    color: var(--nc-text);
    &.green { color: var(--nc-success); }
    &.rose { color: var(--nc-danger); }
  }
}
.ca-top-pills {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin-left: auto;
  .ca-k { font-size: 11.5px; color: var(--nc-text-secondary); }
}
.sim-row-2 { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.sim-row-3 { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 10px; }
.sim-result-box { margin-top: 16px; display: flex; flex-direction: column; gap: 12px; }
.sim-verdict {
  padding: 12px 14px;
  border-radius: var(--nc-radius);
  border: 1px solid var(--el-border-color-lighter);
  &.hit { background: rgba(244, 63, 94, 0.08); border-color: rgba(244, 63, 94, 0.35); }
  &.pass { background: rgba(16, 185, 129, 0.08); border-color: rgba(16, 185, 129, 0.35); }
  .sv-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .sv-url { margin-top: 6px; font-size: 12px; color: var(--nc-text-secondary); word-break: break-all; }
}
.sim-profile-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  .sp-pill {
    font-size: 11.5px;
    padding: 3px 8px;
    border-radius: 999px;
    background: var(--nc-bg);
    border: 1px solid var(--el-border-color-lighter);
    color: var(--nc-text-secondary);
  }
}
.sim-eval-list { display: flex; flex-direction: column; gap: 8px; }
.sim-eval-card {
  padding: 10px 12px;
  border-radius: var(--nc-radius-sm);
  border: 1px solid var(--el-border-color-lighter);
  background: var(--nc-bg);
  &.matched { border-color: rgba(244, 63, 94, 0.45); }
  &.matched-offer { border-color: rgba(16, 185, 129, 0.45); }
  .sec-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; font-size: 12.5px; }
  .sec-cond {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 11.5px;
    line-height: 1.6;
    color: var(--nc-text-secondary);
    .c-ok { color: var(--nc-success); font-weight: 700; }
    .c-miss { color: var(--nc-text-muted); }
    .c-actual { margin-left: auto; font-size: 11px; color: var(--nc-text-muted); }
  }
}
.cond-unary-hint {
  flex: 1;
  font-size: 12px;
  color: var(--nc-text-muted);
  padding: 0 8px;
}
.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.hint-card {
  padding: 10px 14px;
  background: var(--nc-primary-soft);
  border-left: 3px solid var(--nc-primary);
  font-size: 12px;
  line-height: 1.7;
  color: var(--nc-text-secondary);
}

.layout {
  display: grid;
  grid-template-columns: 340px 1fr;
  gap: var(--nc-space-4);
  margin-top: var(--nc-space-4);

  // grid 子项默认 min-width:auto,内容一宽就把轨道顶开,
  // 于是 1fr 变成「比容器还宽」。归零才能真正跟随容器收缩。
  > * { min-width: 0; }
}

// 窄屏:分组列表和规则列表改上下堆叠。
// 改造前这里是写死的 340px + 1fr,390px 视口下光左栏就占掉 87%,
// 右侧规则区被挤到屏外。
@media (max-width: 900px) {
  .layout {
    grid-template-columns: 1fr;
  }
}

.pane-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  // 标题 + 一排操作按钮,窄屏挤不下就换行,不要顶出容器
  flex-wrap: wrap;
  gap: var(--nc-space-2);
  margin-bottom: var(--nc-space-3);
  font-size: 13px;
  font-weight: 600;
  color: var(--nc-text);
}

// === Groups pane ===
.groups-pane {
  padding: 14px;
}

.groups-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.group-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg);
  cursor: pointer;
  transition: all .15s;

  &:hover {
    background: var(--nc-bg-subtle);
  }

  &.active {
    background: var(--nc-primary-soft);
    box-shadow: inset 2px 0 0 var(--nc-primary);
  }

  &.inactive {
    opacity: .55;
  }

  .dot {
    width: 10px;
    height: 10px;
    border-radius: var(--nc-radius-full);
    flex-shrink: 0;
  }

  .info {
    flex: 1;
    min-width: 0;
  }

  .name-row {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .name {
    font-size: 13px;
    font-weight: 500;
    color: var(--nc-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .meta {
    font-size: 11px;
    color: var(--nc-text-secondary);
    margin-top: 2px;
  }
}

// === Rules pane ===
.rules-pane {
  padding: 14px;
  min-height: 400px;
}

.group-head {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.group-title {
  display: flex;
  align-items: center;
  gap: 10px;

  .dot {
    width: 10px;
    height: 10px;
    border-radius: var(--nc-radius-full);
  }

  .name {
    font-size: 15px;
    font-weight: 600;
    color: var(--nc-text);
  }
}

.group-actions {
  display: flex;
  gap: 8px;
}

.group-desc {
  margin: 10px 0 14px;
  font-size: 12px;
  color: var(--nc-text-secondary);
  line-height: 1.7;
}

.empty-state {
  padding: 40px 0;
  text-align: center;
  font-size: 13px;
  color: var(--nc-text-secondary);

  &.big {
    padding: 100px 0;
    font-size: 14px;
  }
}

.presets-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: var(--nc-space-2);
  margin-top: var(--nc-space-3);
}

@media (max-width: 1100px) {
  .presets-row { grid-template-columns: repeat(2, 1fr); }
}

@media (max-width: 560px) {
  .presets-row { grid-template-columns: 1fr; }
}

.preset-card {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--nc-radius-md);
  background: var(--nc-bg);
  border: 1px dashed var(--el-border-color);
  cursor: pointer;
  transition: all .15s;

  &:hover {
    border-color: var(--nc-primary);
    background: var(--nc-primary-soft);
  }

  .preset-name {
    font-size: 12px;
    font-weight: 600;
    color: var(--nc-text);
  }

  .preset-desc {
    font-size: 11px;
    color: var(--nc-text-secondary);
    margin-top: 2px;
  }
}

.rules-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: 12px;
  margin-top: 16px;
}

.rule-card {
  padding: 12px 14px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--nc-radius);
  background: var(--nc-bg-card);
  position: relative;
  transition: all .15s;

  &:hover {
    border-color: var(--nc-primary);
    box-shadow: var(--nc-shadow-md);
  }

  &.inactive {
    opacity: .55;
  }
}

.rule-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.rule-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--nc-text);
}

.rule-priority {
  font-size: 11px;
  color: var(--nc-text-secondary);
  padding: 2px 6px;
  background: var(--nc-bg-subtle);
  border-radius: var(--nc-radius-sm);
}

.conditions-section {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 8px 0;
}

.condition-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  background: var(--nc-bg-subtle);
  border-radius: var(--nc-radius-sm);
  font-size: 11px;

  .cond-type {
    font-weight: 600;
    color: var(--nc-text);
  }

  .cond-op.include {
    color: var(--nc-success);
  }

  .cond-op.exclude {
    color: var(--nc-danger);
  }

  .cond-values {
    color: var(--nc-text-secondary);
  }
}

.rule-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px dashed var(--el-border-color-lighter);
}

.action-badge {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: var(--nc-radius-sm);
  font-weight: 600;

  &.show_safe { background: var(--nc-primary-soft-2); color: var(--nc-primary-text); }
  &.show_offer { background: var(--nc-success-soft-2); color: var(--nc-success-text); }
  &.redirect { background: var(--nc-warning-soft-2); color: var(--nc-warning-text); }
  &.block { background: var(--nc-danger-soft-2); color: var(--nc-danger-text); }
}

.match-count {
  font-size: 11px;
  color: var(--nc-text-secondary);
}

.rule-actions {
  display: flex;
  gap: 6px;
  justify-content: flex-end;
  margin-top: 8px;
}

.condition-form-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 8px;

  .cond-idx {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    font-size: 11px;
    font-weight: 600;
    color: var(--nc-text-secondary);
    background: var(--nc-bg-subtle);
    border-radius: var(--nc-radius-full);
    flex-shrink: 0;
  }

  .cond-values-grow {
    flex: 1;
    min-width: 0;
  }
}

.form-hint {
  margin-left: 12px;
  font-size: 12px;
  color: var(--nc-text-secondary);
}

// === Live preview banner ===
.live-preview {
  display: flex;
  gap: 12px;
  padding: 14px 16px;
  border-radius: var(--nc-radius);
  border-left: 4px solid;
  background: var(--nc-bg);

  &.safe   { border-color: var(--nc-indigo); background: var(--nc-indigo-soft); }
  &.offer  { border-color: var(--nc-success); background: var(--nc-success-soft); }
  &.redirect { border-color: var(--nc-primary); background: var(--nc-primary-soft); }
  &.block  { border-color: var(--nc-danger); background: var(--nc-danger-soft); }

  .lp-icon {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    border-radius: var(--nc-radius-md);
    background: var(--nc-bg-card);
  }

  .lp-text {
    flex: 1;
    min-width: 0;
  }

  .lp-title {
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.4px;
    color: var(--nc-text-secondary);
    margin-bottom: 4px;
  }

  .lp-body {
    font-size: 13px;
    line-height: 1.7;
    color: var(--nc-text);
  }

  .lp-cond {
    color: var(--nc-primary-text);
    font-weight: 600;
  }

  .lp-action {
    color: var(--nc-success-text);
    font-weight: 600;
    margin-left: 2px;
  }

  &.block .lp-action { color: var(--nc-danger-text); }
  &.redirect .lp-action { color: var(--nc-primary-text); }
  &.safe .lp-action { color: var(--nc-indigo-text); }

  .lp-warn {
    color: var(--nc-warning-dark);
    font-weight: 600;
  }
}

// === Action cards ===
.action-cards {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: var(--nc-space-2);
  width: 100%;
}

@media (max-width: 560px) {
  .action-cards { grid-template-columns: 1fr; }
}

.action-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--nc-radius-md);
  border: 1.5px solid var(--el-border-color);
  background: var(--nc-bg-card);
  cursor: pointer;
  transition: all .15s;

  &:hover {
    border-color: var(--nc-primary);
    background: var(--nc-bg);
  }

  &.active {
    border-width: 1.5px;
    box-shadow: var(--nc-ring-indigo);
  }

  &.safe.active   { border-color: var(--nc-indigo); background: var(--nc-indigo-soft); }
  &.offer.active  { border-color: var(--nc-success); background: var(--nc-success-soft); }
  &.redirect.active { border-color: var(--nc-primary); background: var(--nc-primary-soft); }
  &.block.active  { border-color: var(--nc-danger); background: var(--nc-danger-soft); }

  .ac-icon {
    flex-shrink: 0;
    margin-top: 2px;
  }

  &.safe .ac-icon   { color: var(--nc-indigo); }
  &.offer .ac-icon  { color: var(--nc-success); }
  &.redirect .ac-icon { color: var(--nc-primary); }
  &.block .ac-icon  { color: var(--nc-danger); }

  .ac-body {
    flex: 1;
    min-width: 0;
  }

  .ac-name {
    font-size: 13px;
    font-weight: 600;
    color: var(--nc-text);
    margin-bottom: 2px;
  }

  .ac-desc {
    font-size: 11px;
    line-height: 1.5;
    color: var(--nc-text-secondary);
  }
}

// === Conditions banner + empty ===
.and-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  margin-bottom: 12px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--nc-text-secondary);
  background: var(--nc-bg-subtle);
  border-radius: var(--nc-radius-md);

  .el-icon {
    color: var(--nc-primary);
  }
}

.conditions-empty {
  padding: 16px;
  text-align: center;
  font-size: 12px;
  color: var(--nc-text-secondary);
  background: var(--nc-bg);
  border: 1px dashed var(--el-border-color);
  border-radius: var(--nc-radius-md);
  margin-bottom: 12px;
}
</style>
