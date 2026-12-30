<template>
  <div class="chart-card card">
    <div class="chart-header">
      <div class="chart-title-wrap">
        <h3>{{ title }}</h3>
        <span v-if="subtitle" class="chart-subtitle">{{ subtitle }}</span>
      </div>
      <slot name="header-extra" />
    </div>
    <div class="chart-body" :style="{ height: (height || 280) + 'px' }" v-loading="loading">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  title: string
  subtitle?: string
  height?: number
  loading?: boolean
}>()
</script>

<style scoped lang="scss">
.chart-card {
  .chart-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    padding-bottom: 12px;
    margin-bottom: 14px;
    border-bottom: 1px solid var(--nc-border);

    .chart-title-wrap {
      display: flex;
      align-items: baseline;
      gap: 8px;
    }

    h3 {
      font-size: 14.5px;
      font-weight: 600;
      letter-spacing: -0.01em;
      color: var(--nc-text-strong);
      margin: 0;
    }

    .chart-subtitle {
      font-size: 12px;
      color: var(--nc-text-muted);
    }
  }

  .chart-body {
    width: 100%;
    min-height: 200px;
  }
}
</style>
