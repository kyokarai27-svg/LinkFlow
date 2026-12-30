<template>
  <div class="stat-card" :class="{ 'is-loading': loading }">
    <template v-if="loading">
      <div class="skeleton-row">
        <div class="sk-box sk-lbl" />
        <div class="sk-box sk-icon" />
      </div>
      <div class="sk-box sk-val" />
    </template>
    <template v-else>
      <div class="stat-top">
        <span class="stat-label">{{ label }}</span>
        <span class="stat-icon" aria-hidden="true">
          <el-icon :size="15"><component :is="icon" /></el-icon>
        </span>
      </div>
      <div class="stat-main">
        <div class="stat-value tabular-nums" :title="exactTooltip">{{ formattedValue }}</div>
        <span
          v-if="trend !== undefined && trend !== 0"
          class="stat-trend tabular-nums"
          :class="(trend ?? 0) > 0 ? 'up' : 'down'"
        >
          <el-icon :size="11"><CaretTop v-if="(trend ?? 0) > 0" /><CaretBottom v-else /></el-icon>
          <span>{{ Math.abs(trend ?? 0) }}%</span>
        </span>
      </div>
      <div v-if="subtitle" class="stat-subtitle">{{ subtitle }}</div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { CaretTop, CaretBottom } from '@element-plus/icons-vue'

const props = defineProps<{
  icon: any
  label: string
  value: number
  trend?: number
  prefix?: string
  suffix?: string
  subtitle?: string
  iconBg?: string
  iconColor?: string
  loading?: boolean
}>()

const exactTooltip = computed(() => {
  const val = props.value ?? 0
  if (props.suffix === '%') return `${val.toFixed(2)}%`
  return `${props.prefix ?? ''}${val.toLocaleString()}${props.suffix ?? ''}`
})

const formattedValue = computed(() => {
  const val = props.value ?? 0
  if (props.suffix === '%') return val.toFixed(1) + '%'
  const prefix = props.prefix ?? ''
  if (val >= 10000) return prefix + (val / 10000).toFixed(1) + '万'
  if (val >= 1000) return prefix + (val / 1000).toFixed(1) + 'k'
  return prefix + val.toLocaleString()
})
</script>

<style scoped lang="scss">
.stat-card {
  background: var(--nc-bg-card);
  border: 1px solid var(--nc-border);
  border-radius: var(--nc-radius);
  padding: 18px 20px;
  box-shadow: var(--nc-shadow);
  transition: background-color 0.14s ease, border-color 0.14s ease;

  &:hover:not(.is-loading) {
    background: var(--nc-bg-subtle);
  }
}

.stat-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
}

.stat-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--nc-text-muted);
  letter-spacing: 0.01em;
}

.stat-icon {
  color: var(--nc-text-muted);
  opacity: 0.72;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.stat-main {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
}

.stat-value {
  font-size: 28px;
  font-weight: 700;
  letter-spacing: -0.035em;
  color: var(--nc-text-strong);
  line-height: 1.15;
}

.stat-trend {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  font-size: 11.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: 5px;

  &.up {
    color: var(--nc-success-dark);
    background: var(--nc-success-soft);
  }
  &.down {
    color: var(--nc-danger-dark);
    background: var(--nc-danger-soft);
  }
}

.stat-subtitle {
  font-size: 12px;
  color: var(--nc-text-muted);
  margin-top: 4px;
}

.skeleton-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.sk-box {
  background: var(--nc-bg-muted);
  border-radius: 5px;
  animation: skPulse 1.4s ease-in-out infinite;
}
.sk-icon { width: 18px; height: 18px; }
.sk-val  { width: 88px; height: 28px; }
.sk-lbl  { width: 96px; height: 14px; }

@keyframes skPulse {
  0%, 100% { opacity: 0.9; }
  50% { opacity: 0.45; }
}
</style>
